// Package cli is the humhive command line. Run is the whole program; main
// only connects it to the process (arguments, environment, stdin and
// stdout, signals, exit code), so it can be tested in-process.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/install"
	"github.com/grantspeelman/humhive/internal/mcpserver"
	"github.com/grantspeelman/humhive/internal/sqlite"
	"github.com/grantspeelman/humhive/internal/storeclient"
	"github.com/grantspeelman/humhive/internal/system"
	"github.com/grantspeelman/humhive/internal/tailnet"
	"github.com/grantspeelman/humhive/internal/web"
)

// DefaultListen is where `humhive serve` listens unless told otherwise.
const DefaultListen = "127.0.0.1:4747"

const usage = `Humhive: a private, safe home for the apps you build with AI.

Usage:
  humhive install                    install humhive for you: copy it to
                                     ~/.local/bin, add its MCP server and
                                     skill to Claude Code, and run the store
                                     as a systemd user service; run it again
                                     to upgrade
  humhive serve [--listen address]   run the store, on this machine and on
                                     your tailnet (the first time, it prints
                                     a link to log in to Tailscale)
  humhive mcp [--store url]          run the MCP server for an AI assistant,
                                     over stdin and stdout (humhive install
                                     adds it to Claude Code)
  humhive help                       show this help
`

// Run runs the command line args (without the program name) until it's done
// or ctx is cancelled, and returns the exit code. getenv reads the
// environment.
func Run(ctx context.Context, args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "install":
		return runInstall(ctx, args[1:], getenv, stdout, stderr)
	case "serve":
		return serve(ctx, args[1:], getenv, stderr)
	case "mcp":
		return runMCP(ctx, args[1:], getenv, stdin, stdout, stderr)
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "humhive: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

func serve(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) int {
	flags := flag.NewFlagSet("humhive serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	listen := flags.String("listen", DefaultListen, "the `address` to listen on (this machine only: localhost, 127.0.0.1 or [::1])")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "humhive serve: unexpected argument %q\n", flags.Arg(0))
		return 2
	}

	if err := loopbackOnly(*listen); err != nil {
		fmt.Fprintf(stderr, "humhive serve: %v\n", err)
		return 2
	}

	dir, err := xdgDir(getenv, "data", "XDG_DATA_HOME", ".local/share")
	if err != nil {
		fmt.Fprintf(stderr, "humhive serve: %v\n", err)
		return 1
	}
	state, err := xdgDir(getenv, "state", "XDG_STATE_HOME", ".local/state")
	if err != nil {
		fmt.Fprintf(stderr, "humhive serve: %v\n", err)
		return 1
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fmt.Fprintf(stderr, "humhive serve: %v\n", err)
		return 1
	}
	db := filepath.Join(dir, "humhive.db")
	store, err := sqlite.Open(ctx, db)
	if err != nil {
		fmt.Fprintf(stderr, "humhive serve: open %s: %v\n", db, err)
		return 1
	}
	defer store.Close()

	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		fmt.Fprintf(stderr, "humhive serve: %v\n", err)
		return 1
	}
	// The port actually listened on, which differs from --listen for port 0.
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	// Tailscale's code writes its own diagnostics (proxy and control
	// retries) to the standard logger; the owner gets humhive's messages
	// instead, which never go through it.
	log.SetOutput(io.Discard)
	tsState := filepath.Join(state, "tsnet")
	node := newTailnet(tsState, stderr)
	service := core.NewService(store, system.Clock{}, system.IDs{}, node)
	fmt.Fprintf(stderr, "humhive: serving on http://localhost:%s (apps stored in %s)\n", port, db)
	apps := func(port int) http.Handler { return web.NewAppHandler(service, port) }
	return run(ctx, ln, web.NewHandler(service), apps, node, service.Joined, stderr)
}

// tailnetNode is the store's node on the tailnet: the core's Tailnet port,
// and what serves the store there. The real one is internal/tailnet.
type tailnetNode interface {
	core.Tailnet
	// Serve serves handler on the tailnet (on port 443) until ctx ends, and
	// apps(port) on each app port the store asks for (core.Tailnet.ServeApp),
	// setting each request's caller from WhoIs, and reports who the node
	// joined as to joined each time it comes up. It always returns an error.
	Serve(ctx context.Context, handler http.Handler, apps func(port int) http.Handler,
		joined func(context.Context, core.Person) error) error
}

// newTailnet returns the store's node, with its Tailscale state in dir,
// telling the owner what it needs (the login link) on out. The end-to-end
// test build swaps it for a local one (tailnet_e2e.go). Tests swap it for a
// fake, so they never reach Tailscale; they mustn't run in parallel.
var newTailnet = func(dir string, out io.Writer) tailnetNode { return tailnet.New(dir, out) }

// The real programs, running binary, user and pause `humhive install` uses.
// Tests swap them (TestMain does, so no test runs claude or systemctl, or
// waits); they mustn't run in parallel.
var (
	installCommands   install.Commands = install.ExecCommands{}
	installExecutable                  = install.RunningBinary
	installUID                         = os.Geteuid
	installSleep                       = time.Sleep
)

// runInstall is `humhive install`, which installs the running binary for
// the user (internal/install).
func runInstall(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("humhive install", flag.ContinueOnError)
	flags.SetOutput(stderr)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "humhive install: unexpected argument %q\n", flags.Arg(0))
		return 2
	}
	in := install.Installer{
		Files:      install.OSFiles{},
		Commands:   installCommands,
		Getenv:     getenv,
		Executable: installExecutable,
		UID:        installUID,
		Sleep:      installSleep,
		Out:        stdout,
	}
	if err := in.Install(ctx); err != nil {
		fmt.Fprintf(stderr, "humhive install: %v\n", err)
		return 1
	}
	return 0
}

// runMCP is `humhive mcp`: the MCP server over stdin and stdout, calling the
// store at --store, else $HUMHIVE_URL, else where `humhive serve` listens by
// default (DefaultListen).
func runMCP(ctx context.Context, args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("humhive mcp", flag.ContinueOnError)
	flags.SetOutput(stderr)
	def := getenv("HUMHIVE_URL")
	if def == "" {
		def = "http://" + DefaultListen
	}
	storeURL := flags.String("store", def, "the store's `url`; HUMHIVE_URL sets the default")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "humhive mcp: unexpected argument %q\n", flags.Arg(0))
		return 2
	}
	client, err := storeclient.New(*storeURL)
	if err != nil {
		fmt.Fprintf(stderr, "humhive mcp: %v\n", err)
		return 2
	}
	// The session ends when stdin closes (the assistant quit) or ctx is
	// cancelled (a signal); both are a normal end.
	if err := mcpserver.Serve(ctx, client, strings.TrimSuffix(*storeURL, "/"), stdin, stdout); err != nil && ctx.Err() == nil {
		fmt.Fprintf(stderr, "humhive mcp: %v\n", err)
		return 1
	}
	return 0
}

// loopbackServer returns the server of handler on the loopback listener,
// where every caller is whoever is on the laptop, logging its errors to
// stderr. It takes a Cookie header as big as a browser's full jar
// (web.MaxHeaderBytes).
func loopbackServer(handler http.Handler, stderr io.Writer) *http.Server {
	return &http.Server{
		Handler:           web.Loopback(handler),
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    web.MaxHeaderBytes,
		ErrorLog:          log.New(stderr, "humhive serve: ", 0),
	}
}

// run serves handler on ln, and on the tailnet through node, until ctx is
// cancelled or either fails, then shuts both down. The local listener serves
// at once, with every caller there counted as whoever is on the laptop
// (web.Loopback); it serves only the store, never an app (ADR 0028).
// Joining the tailnet (which waits for the owner's Tailscale login the first
// time) goes on in the background; the node serves the store there too, and
// each app on its own port with apps' handler for it, and reports who it
// joined as to joined.
func run(ctx context.Context, ln net.Listener, handler http.Handler, apps func(port int) http.Handler, node tailnetNode,
	joined func(context.Context, core.Person) error, stderr io.Writer) int {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	srv := loopbackServer(handler, stderr)
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	// failed gets the node's error only when it stopped on its own, not
	// because ctx ended.
	failed := make(chan error, 1)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		if err := node.Serve(ctx, handler, apps, joined); ctx.Err() == nil {
			failed <- err
		}
	}()

	code := 0
	select {
	case <-ctx.Done():
	case err := <-served:
		fmt.Fprintf(stderr, "humhive serve: %v\n", err)
		code = 1
	case err := <-failed:
		fmt.Fprintf(stderr, "humhive serve: on the tailnet: %v\n", err)
		code = 1
	}
	cancel()
	shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	// Waits for requests in flight; past the timeout they're cut off.
	srv.Shutdown(shutdown)
	<-stopped
	return code
}

// loopbackOnly refuses a listen address other than localhost, 127.0.0.1 or
// ::1: this machine's loopback, at the addresses the Host check accepts. The
// store counts every caller on this listener as the admin (ADR 0024), so it
// mustn't be reachable from the network; the tailnet has its own listener
// (internal/tailnet), where WhoIs says who each caller is.
func loopbackOnly(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("--listen %q: %v", addr, err)
	}
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return nil
	}
	return fmt.Errorf("--listen %q: the store only listens on this machine (localhost, 127.0.0.1 or [::1]), "+
		"as everyone who reaches it counts as the store's admin", addr)
}

// xdgDir is the store's directory of a kind (data or state), per the XDG
// Base Directory spec: $<variable>/humhive, or ~/<fallback>/humhive when the
// variable isn't set to an absolute path. Data is $XDG_DATA_HOME
// (~/.local/share), state is $XDG_STATE_HOME (~/.local/state).
func xdgDir(getenv func(string) string, kind, variable, fallback string) (string, error) {
	if base := getenv(variable); filepath.IsAbs(base) {
		return filepath.Join(base, "humhive"), nil
	}
	home := getenv("HOME")
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("can't find the %s directory: set %s or HOME to an absolute path", kind, variable)
	}
	return filepath.Join(home, filepath.FromSlash(fallback), "humhive"), nil
}
