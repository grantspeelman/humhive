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
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/mcpserver"
	"github.com/grantspeelman/humhive/internal/sqlite"
	"github.com/grantspeelman/humhive/internal/storeclient"
	"github.com/grantspeelman/humhive/internal/system"
	"github.com/grantspeelman/humhive/internal/web"
)

// DefaultListen is where `humhive serve` listens unless told otherwise.
const DefaultListen = "127.0.0.1:4747"

const usage = `Humhive: a private, safe home for the apps you build with AI.

Usage:
  humhive serve [--listen address]   run the store
  humhive mcp [--store url]          run the MCP server for an AI assistant,
                                     over stdin and stdout; add it to Claude
                                     Code with: claude mcp add humhive -- humhive mcp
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

	dir, err := dataDir(getenv)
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
	// Links use localhost and the port actually listened on (which differs
	// from --listen for port 0).
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	baseURL := "http://localhost:" + port
	service := core.NewService(store, system.Clock{}, system.IDs{})
	fmt.Fprintf(stderr, "humhive: serving on %s (apps stored in %s)\n", baseURL, db)
	return run(ctx, ln, web.NewHandler(service, baseURL), stderr)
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
	if err := mcpserver.Serve(ctx, client, stdin, stdout); err != nil && ctx.Err() == nil {
		fmt.Fprintf(stderr, "humhive mcp: %v\n", err)
		return 1
	}
	return 0
}

// run serves on ln until ctx is cancelled, then shuts down gracefully.
func run(ctx context.Context, ln net.Listener, handler http.Handler, stderr io.Writer) int {
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// Waits for requests in flight; past the timeout they're cut off.
		srv.Shutdown(shutdown)
		return 0
	case err := <-served:
		fmt.Fprintf(stderr, "humhive serve: %v\n", err)
		return 1
	}
}

// loopbackOnly refuses a listen address other than localhost, 127.0.0.1 or
// ::1: this machine's loopback, at the addresses the links (localhost) and
// the Host check reach. The store trusts every caller as its
// owner, so until callers are identified (Tailscale WhoIs, from S4) it mustn't
// be reachable from the network; the tailnet gets its own listener then.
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
		"as it lets every caller deploy apps", addr)
}

// dataDir is where the store keeps its data: $XDG_DATA_HOME/humhive, or
// ~/.local/share/humhive when XDG_DATA_HOME isn't set to an absolute path
// (as the XDG Base Directory spec says).
func dataDir(getenv func(string) string) (string, error) {
	if base := getenv("XDG_DATA_HOME"); filepath.IsAbs(base) {
		return filepath.Join(base, "humhive"), nil
	}
	home := getenv("HOME")
	if !filepath.IsAbs(home) {
		return "", errors.New("can't find the data directory: set XDG_DATA_HOME or HOME to an absolute path")
	}
	return filepath.Join(home, ".local", "share", "humhive"), nil
}
