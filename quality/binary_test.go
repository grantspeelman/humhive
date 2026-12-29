package quality

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/cucumber/godog"
)

// runFor runs bin with args and env until it exits, or for at most limit,
// when it's stopped, and returns how it finished.
func runFor(limit time.Duration, bin string, env []string, args ...string) (*finished, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = env
	out := &output{}
	cmd.Stdout, cmd.Stderr = out, out
	start := time.Now()
	err := cmd.Run()
	run := &finished{output: out.String(), took: time.Since(start)}
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("%s %s was still running after %v:\n%s", filepath.Base(bin), strings.Join(args, " "), limit, run.output)
	case errors.As(err, &exit):
		run.failed, run.code = true, exit.ExitCode()
	case err != nil:
		return nil, err
	}
	return run, nil
}

// freePort is a port of 127.0.0.1 nothing listens on.
func freePort() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer ln.Close()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port, nil
}

// recordingProxy is an HTTP proxy that refuses every connection, recording
// the host each one was for.
type recordingProxy struct {
	address string
	mu      sync.Mutex
	hosts   []string
}

func (p *recordingProxy) record(host string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.hosts = append(p.hosts, host)
}

func (p *recordingProxy) seen() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.hosts...)
}

// startProxy starts a recording proxy for the scenario.
func (w *world) startProxy() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	p := &recordingProxy{address: "http://" + ln.Addr().String()}
	srv := &http.Server{Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		p.record(host)
		http.Error(rw, "refused by the quality suite's proxy", http.StatusBadGateway)
	}), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	w.cleanups = append(w.cleanups, func() { srv.Close() })
	w.proxy = p
	return nil
}

// symbols lists the Go symbols in the binary at bin, one per line.
func symbols(bin string) ([]string, error) {
	out, err := exec.Command("go", "tool", "nm", bin).Output()
	if err != nil {
		return nil, fmt.Errorf("go tool nm %s: %w", bin, err)
	}
	var names []string
	s := bufio.NewScanner(strings.NewReader(string(out)))
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		if fields := strings.Fields(s.Text()); len(fields) >= 3 {
			names = append(names, fields[len(fields)-1])
		}
	}
	return names, s.Err()
}

// codeFrom reports the symbols of the package at path (or below, for a
// path ending in /) among names.
func codeFrom(names []string, path string) []string {
	var found []string
	for _, name := range names {
		if strings.HasPrefix(name, path+".") || (strings.HasSuffix(path, "/") && strings.HasPrefix(name, path)) {
			found = append(found, name)
		}
	}
	return found
}

// module is the store's Go module path, for naming its packages.
const module = "github.com/grantspeelman/humhive/"

func (w *world) binarySteps(sc *godog.ScenarioContext) {
	var listenPort string
	sc.When(`^the store is started to listen on every network address of the laptop$`, func() error {
		bin, err := release.binary()
		if err != nil {
			return err
		}
		home, err := w.temp("home")
		if err != nil {
			return err
		}
		if listenPort, err = freePort(); err != nil {
			return err
		}
		w.run, err = runFor(10*time.Second, bin, serveEnv(home), "serve", "--listen", "0.0.0.0:"+listenPort)
		return err
	})
	sc.Then(`^it refuses to start, exiting with code (\d+), and nothing listens there$`, func(code int) error {
		if !w.run.failed || w.run.code != code {
			return fmt.Errorf("humhive serve exited with code %d, want %d:\n%s", w.run.code, code, w.run.output)
		}
		if conn, err := net.DialTimeout("tcp", "127.0.0.1:"+listenPort, time.Second); err == nil {
			conn.Close()
			return fmt.Errorf("something listens on port %s", listenPort)
		}
		return nil
	})

	sc.Given(`^the store can't keep its Tailscale state$`, func() error {
		home, err := w.temp("home")
		if err != nil {
			return err
		}
		// The directory for its state is a file, so it can't make it.
		w.home = home
		return writeFile(filepath.Join(home, "state"), "not a directory")
	})
	sc.When(`^the store starts$`, func() error {
		bin, err := release.binary()
		if err != nil {
			return err
		}
		w.run, err = runFor(60*time.Second, bin, serveEnv(w.home, "XDG_STATE_HOME="+filepath.Join(w.home, "state"),
			// Nothing reaches Tailscale from the suite.
			"HTTPS_PROXY=http://127.0.0.1:1", "HTTP_PROXY=http://127.0.0.1:1"),
			"serve", "--listen", "127.0.0.1:0")
		return err
	})
	sc.Then(`^it stops within (\d+) seconds with exit code (\d+), saying "([^"]*)"$`, func(seconds, code int, says string) error {
		return w.stoppedSaying(seconds, code, func(output string) bool { return strings.Contains(output, says) }, says)
	})
	sc.Then(`^it stops within (\d+) seconds with exit code (\d+), saying the tailnet failed$`, func(seconds, code int) error {
		// Its last line, the error it stopped with: the earlier ones say
		// it's joining the tailnet.
		return w.stoppedSaying(seconds, code, func(output string) bool {
			lines := strings.Split(strings.TrimSpace(output), "\n")
			return strings.Contains(strings.ToLower(lines[len(lines)-1]), "tailnet")
		}, "that the tailnet failed")
	})

	var released []string
	sc.Given(`^humhive is built for release$`, func() error {
		_, err := release.binary()
		return err
	})
	sc.When(`^its code is listed$`, func() error {
		bin, err := release.binary()
		if err != nil {
			return err
		}
		released, err = symbols(bin)
		return err
	})
	sc.Then(`^it has no code from any of these packages:$`, func(table *godog.Table) error {
		// The end-to-end build has the fakes and httptest, so the check can
		// see them where they are.
		bin, err := e2e.binary()
		if err != nil {
			return err
		}
		tested, err := symbols(bin)
		if err != nil {
			return err
		}
		if len(codeFrom(tested, module+"internal/fake")) == 0 || len(codeFrom(tested, "net/http/httptest")) == 0 {
			return errors.New("the check finds no fakes or httptest even in the end-to-end build, so it can't be trusted")
		}
		var errs []error
		for _, row := range table.Rows {
			path := strings.Replace(row.Cells[0].Value, "humhive/", module, 1)
			if found := codeFrom(released, path); len(found) > 0 {
				errs = append(errs, fmt.Errorf("the release build has %d symbols from %s, like %s", len(found), path, found[0]))
			}
		}
		return errors.Join(errs...)
	})

	var started time.Time
	// Only what the store sends through the proxy is recorded: it's told
	// to use it, as Tailscale's code does for every connection it makes to
	// Tailscale, but nothing stops a direct connection.
	sc.Given(`^the laptop has a proxy to the internet that records where each connection through it goes$`, w.startProxy)
	sc.When(`^the store starts and tries to join Tailscale for (\d+) seconds$`, func(seconds int) error {
		bin, err := release.binary()
		if err != nil {
			return err
		}
		home, err := w.temp("home")
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "serve", "--listen", "127.0.0.1:0")
		cmd.Env = serveEnv(home, "HTTPS_PROXY="+w.proxy.address, "HTTP_PROXY="+w.proxy.address)
		out := &output{}
		cmd.Stdout, cmd.Stderr = out, out
		started = time.Now()
		err = cmd.Run()
		if ctx.Err() == nil {
			return fmt.Errorf("humhive serve stopped before %ds (%v):\n%s", seconds, err, out)
		}
		return nil
	})
	sc.Then(`^it has tried Tailscale's control server, "([^"]*)", but never "([^"]*)"$`, func(control, logs string) error {
		seen := w.proxy.seen()
		var tried bool
		for _, host := range seen {
			if host == logs {
				return fmt.Errorf("humhive serve connected to %s within %v (it connected to %v)", logs, time.Since(started), seen)
			}
			tried = tried || host == control
		}
		if !tried {
			return fmt.Errorf("humhive serve never tried %s, so the check can't be trusted (it connected to %v)", control, seen)
		}
		return nil
	})
}

// stoppedSaying checks the last command stopped within seconds with the
// exit code, and that its output passes says (described by what).
func (w *world) stoppedSaying(seconds, code int, says func(string) bool, what string) error {
	if !w.run.failed || w.run.code != code || !says(w.run.output) {
		return fmt.Errorf("humhive exited with code %d, want %d saying %s:\n%s", w.run.code, code, what, w.run.output)
	}
	if limit := time.Duration(seconds) * time.Second; w.run.took > limit {
		return fmt.Errorf("humhive took %v to stop, want at most %v", w.run.took, limit)
	}
	return nil
}
