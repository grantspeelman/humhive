package cli

import (
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/install"
	"github.com/grantspeelman/humhive/internal/tailnet"
	"github.com/grantspeelman/humhive/internal/web"
)

// realTailnet is the build's own newTailnet (after any init has swapped
// it, as the e2e build's does), which TestMain swaps for a fake so no test
// reaches Tailscale.
var realTailnet func(string, io.Writer) tailnetNode

// The build's own installCommands, installUID and installSleep, which
// TestMain swaps for fakes, so no test runs claude or systemctl or waits,
// and install doesn't refuse to run when the tests run as root.
var (
	realInstallCommands install.Commands
	realInstallUID      func() int
	realInstallSleep    func(time.Duration)
)

func TestMain(m *testing.M) {
	realTailnet = newTailnet
	newTailnet = func(string, io.Writer) tailnetNode { return fake.NewTailnet(fake.TailnetDomain) }
	realInstallCommands, realInstallUID, realInstallSleep = installCommands, installUID, installSleep
	installCommands = &fake.Commands{}
	installUID = func() int { return 1000 }
	installSleep = func(time.Duration) {}
	os.Exit(m.Run())
}

// keepStandardLog puts the standard logger's output back after the test, as
// humhive serve discards it.
func keepStandardLog(t *testing.T) {
	t.Helper()
	out := log.Writer()
	t.Cleanup(func() { log.SetOutput(out) })
}

// useTailnet makes humhive serve use node for the rest of the test, and
// records the state directory it's given.
func useTailnet(t *testing.T, node tailnetNode) *string {
	t.Helper()
	old := newTailnet
	t.Cleanup(func() { newTailnet = old })
	var dir string
	newTailnet = func(d string, _ io.Writer) tailnetNode {
		dir = d
		return node
	}
	return &dir
}

// env returns a getenv for the given variables.
func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestUsage(t *testing.T) {
	tests := []struct {
		args     []string
		code     int
		toStdout bool
	}{
		{nil, 2, false},
		{[]string{"help"}, 0, true},
		{[]string{"--help"}, 0, true},
		{[]string{"-help"}, 0, true},
		{[]string{"-h"}, 0, true},
		{[]string{"frobnicate"}, 2, false},
	}
	for _, tt := range tests {
		var stdout, stderr bytes.Buffer

		code := Run(t.Context(), tt.args, env(nil), nil, &stdout, &stderr)

		out := stderr.String()
		if tt.toStdout {
			out = stdout.String()
		}
		if code != tt.code || !strings.Contains(out, "humhive serve") || !strings.Contains(out, "humhive mcp") ||
			!strings.Contains(out, "humhive install") {
			t.Errorf("humhive %q: exit %d, stdout %q, stderr %q; want exit %d and the usage", tt.args, code, &stdout, &stderr, tt.code)
		}
	}
}

func TestServeFlags(t *testing.T) {
	tests := []struct {
		args []string
		code int
		want string
	}{
		{[]string{"-h"}, 0, "-listen address"},
		{[]string{"--bogus"}, 2, "flag provided but not defined"},
		{[]string{"extra"}, 2, `unexpected argument "extra"`},
	}
	for _, tt := range tests {
		var stderr bytes.Buffer

		code := Run(t.Context(), append([]string{"serve"}, tt.args...), env(nil), nil, io.Discard, &stderr)

		if code != tt.code || !strings.Contains(stderr.String(), tt.want) {
			t.Errorf("serve %q: exit %d, stderr %q; want exit %d and %q", tt.args, code, &stderr, tt.code, tt.want)
		}
	}
}

func TestServeOnlyListensOnLoopback(t *testing.T) {
	for _, addr := range []string{
		"0.0.0.0:4747", ":4747", "192.168.1.10:4747", "[::]:4747", "example.com:4747", "humhive.tailnet.ts.net:443",
		// Loopback, but not where the links (localhost) lead.
		"127.0.0.2:4747", "[::ffff:127.0.0.1]:4747",
	} {
		var stderr bytes.Buffer

		code := Run(t.Context(), []string{"serve", "--listen", addr}, env(nil), nil, io.Discard, &stderr)

		if code != 2 || !strings.Contains(stderr.String(), "only listens on this machine") {
			t.Errorf("serve --listen %s: exit %d, stderr %q; want 2 and the loopback error", addr, code, &stderr)
		}
	}

	var stderr bytes.Buffer
	if code := Run(t.Context(), []string{"serve", "--listen", "4747"}, env(nil), nil, io.Discard, &stderr); code != 2 ||
		!strings.Contains(stderr.String(), "missing port") {
		t.Errorf("serve --listen 4747: exit %d, stderr %q; want 2 and the address error", code, &stderr)
	}
}

func TestLoopbackAddressesAreAllowed(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:4747", "localhost:4747", "LocalHost:0", "[::1]:4747"} {
		if err := loopbackOnly(addr); err != nil {
			t.Errorf("loopbackOnly(%q) = %v, want nil", addr, err)
		}
	}
}

func TestXDGDirs(t *testing.T) {
	tests := []struct {
		kind, variable, fallback string
		vars                     map[string]string
		want                     string
	}{
		{"data", "XDG_DATA_HOME", ".local/share", map[string]string{"XDG_DATA_HOME": "/data", "HOME": "/home/me"}, "/data/humhive"},
		{"data", "XDG_DATA_HOME", ".local/share", map[string]string{"HOME": "/home/me"}, "/home/me/.local/share/humhive"},
		// The XDG spec says to ignore a relative path.
		{"data", "XDG_DATA_HOME", ".local/share", map[string]string{"XDG_DATA_HOME": "data", "HOME": "/home/me"}, "/home/me/.local/share/humhive"},
		{"state", "XDG_STATE_HOME", ".local/state", map[string]string{"XDG_STATE_HOME": "/state", "HOME": "/home/me"}, "/state/humhive"},
		{"state", "XDG_STATE_HOME", ".local/state", map[string]string{"HOME": "/home/me"}, "/home/me/.local/state/humhive"},
	}
	for _, tt := range tests {
		got, err := xdgDir(env(tt.vars), tt.kind, tt.variable, tt.fallback)

		if err != nil || got != tt.want {
			t.Errorf("xdgDir(%v, %s) = %q, %v; want %q", tt.vars, tt.variable, got, err, tt.want)
		}
	}
	for _, vars := range []map[string]string{nil, {"HOME": "relative"}} {
		_, err := xdgDir(env(vars), "state", "XDG_STATE_HOME", ".local/state")
		if err == nil || err.Error() != "can't find the state directory: set XDG_STATE_HOME or HOME to an absolute path" {
			t.Errorf("xdgDir(%v) error = %v, want the state directory error", vars, err)
		}
	}
}

func TestServeFailures(t *testing.T) {
	tmp := t.TempDir()
	file := filepath.Join(tmp, "a-file")
	os.WriteFile(file, nil, 0o600)
	// A directory where the database file should be.
	dbIsDir := filepath.Join(tmp, "db-is-dir")
	os.MkdirAll(filepath.Join(dbIsDir, "humhive", "humhive.db"), 0o700)
	// A port that's taken.
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()

	tests := []struct {
		name string
		vars map[string]string
		args []string
		want string
	}{
		{"no data directory", nil, nil, "can't find the data directory"},
		{"no state directory", map[string]string{"XDG_DATA_HOME": tmp}, nil, "can't find the state directory"},
		{"can't make the data directory", map[string]string{"XDG_DATA_HOME": file, "HOME": tmp}, nil, "not a directory"},
		{"can't open the database", map[string]string{"XDG_DATA_HOME": dbIsDir, "HOME": tmp}, nil, "open " + filepath.Join(dbIsDir, "humhive", "humhive.db")},
		{"can't listen", map[string]string{"XDG_DATA_HOME": tmp, "HOME": tmp}, []string{"--listen", taken.Addr().String()}, "address already in use"},
	}
	for _, tt := range tests {
		var stderr bytes.Buffer

		code := Run(t.Context(), append([]string{"serve"}, tt.args...), env(tt.vars), nil, io.Discard, &stderr)

		if code != 1 || !strings.Contains(stderr.String(), tt.want) {
			t.Errorf("%s: exit %d, stderr %q; want exit 1 and %q", tt.name, code, &stderr, tt.want)
		}
	}
}

// syncBuffer hands each write to the test through a channel.
type syncBuffer struct {
	ch chan string
}

func (b syncBuffer) Write(p []byte) (int, error) {
	b.ch <- string(p)
	return len(p), nil
}

func TestServeServesUntilCancelled(t *testing.T) {
	keepStandardLog(t)
	data, state := t.TempDir(), t.TempDir()
	node := appsTailnet{fake.NewTailnet(""), make(chan func(int) http.Handler, 1)}
	node.JoinAs(fake.TailnetDomain, core.Person{Login: "gman@example.com", Name: "Gman"})
	stateDir := useTailnet(t, node)
	ctx, cancel := context.WithCancel(t.Context())
	stderr := syncBuffer{make(chan string, 10)}
	done := make(chan int)
	vars := map[string]string{"XDG_DATA_HOME": data, "XDG_STATE_HOME": state}
	go func() {
		done <- Run(ctx, []string{"serve", "--listen", "127.0.0.1:0"}, env(vars), nil, io.Discard, stderr)
	}()

	var lines []string
	for len(lines) < 1 {
		select {
		case line := <-stderr.ch:
			lines = append(lines, line)
		case <-time.After(10 * time.Second):
			t.Fatal("serve didn't start")
		}
	}
	m := regexp.MustCompile(`serving on (http://localhost:\d+) \(apps stored in (.*)\)`).FindStringSubmatch(lines[0])
	if m == nil || m[2] != filepath.Join(data, "humhive", "humhive.db") {
		t.Fatalf("serve said %q, want its address and the database path", lines[0])
	}
	if log.Writer() != io.Discard {
		t.Error("serve left the standard logger's output on, want it discarded (Tailscale's diagnostics)")
	}
	tsState := filepath.Join(state, "humhive", "tsnet")
	// The node says how it joins (the fake says nothing).
	if *stateDir != tsState {
		t.Errorf("serve gave the node its state in %q, want %q", *stateDir, tsState)
	}
	resp, err := http.Get(m[1] + "/apps/nope/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET an unknown app = %d, want 404", resp.StatusCode)
	}
	// The node gets each app port's handler: an app's, where the API isn't
	// found.
	apps := <-node.apps
	r := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"{ me { login } }"}`))
	r.Host = fake.TailnetDomain + ":8400"
	r.Header.Set("X-Humhive", "1")
	w := httptest.NewRecorder()
	web.Loopback(apps(8400)).ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Errorf("POST /graphql on an app port = %d %q, want 404", w.Code, w.Body)
	}
	// The node reported who it joined as, so the store has its admin, and a
	// caller on the loopback listener is that admin.
	var me string
	deadline := time.Now().Add(10 * time.Second)
	for me != `{"data":{"me":{"login":"gman@example.com","admin":true}}}` && time.Now().Before(deadline) {
		me = askMe(t, m[1])
	}
	if want := `{"data":{"me":{"login":"gman@example.com","admin":true}}}`; me != want {
		t.Errorf("me on the loopback listener = %s, want %s", me, want)
	}

	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("serve exited %d after cancel, want 0", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve didn't stop when cancelled")
	}
}

func TestRunReportsAServeFailure(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
	var stderr bytes.Buffer

	code := run(t.Context(), ln, http.NotFoundHandler(), nil, fake.NewTailnet(""), nil, &stderr)

	if code != 1 || !strings.Contains(stderr.String(), "closed") {
		t.Errorf("run on a closed listener: exit %d, stderr %q; want 1 and the error", code, &stderr)
	}
}

func TestServeStopsWhenTheTailnetFails(t *testing.T) {
	keepStandardLog(t)
	useTailnet(t, &fake.Tailnet{Err: tailnet.ErrNoCertificates})
	var stderr bytes.Buffer
	vars := map[string]string{"XDG_DATA_HOME": t.TempDir(), "XDG_STATE_HOME": t.TempDir()}

	code := Run(t.Context(), []string{"serve", "--listen", "127.0.0.1:0"}, env(vars), nil, io.Discard, &stderr)

	if code != 1 || !strings.Contains(stderr.String(), "humhive serve: on the tailnet: "+tailnet.ErrNoCertificates.Error()) {
		t.Errorf("serve with a failing tailnet: exit %d, stderr %q; want 1 and the error", code, &stderr)
	}
}

// askMe asks the store at url who is calling.
func askMe(t *testing.T, url string) string {
	t.Helper()
	r, _ := http.NewRequest(http.MethodPost, url+"/graphql", strings.NewReader(`{"query":"{ me { login admin } }"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Humhive", "1")
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return string(body)
}

// appsTailnet is a fake tailnet that hands over the app ports' handlers it's
// given to serve, on apps.
type appsTailnet struct {
	*fake.Tailnet
	apps chan func(int) http.Handler
}

func (a appsTailnet) Serve(ctx context.Context, handler http.Handler, apps func(int) http.Handler,
	joined func(context.Context, core.Person) error) error {
	a.apps <- apps
	return a.Tailnet.Serve(ctx, handler, apps, joined)
}
