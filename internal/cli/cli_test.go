package cli

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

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
		if code != tt.code || !strings.Contains(out, "humhive serve") || !strings.Contains(out, "humhive mcp") {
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

func TestDataDir(t *testing.T) {
	tests := []struct {
		vars map[string]string
		want string
	}{
		{map[string]string{"XDG_DATA_HOME": "/data", "HOME": "/home/me"}, "/data/humhive"},
		{map[string]string{"HOME": "/home/me"}, "/home/me/.local/share/humhive"},
		// The XDG spec says to ignore a relative path.
		{map[string]string{"XDG_DATA_HOME": "data", "HOME": "/home/me"}, "/home/me/.local/share/humhive"},
	}
	for _, tt := range tests {
		got, err := dataDir(env(tt.vars))

		if err != nil || got != tt.want {
			t.Errorf("dataDir(%v) = %q, %v; want %q", tt.vars, got, err, tt.want)
		}
	}
	for _, vars := range []map[string]string{nil, {"HOME": "relative"}} {
		if _, err := dataDir(env(vars)); err == nil {
			t.Errorf("dataDir(%v): no error", vars)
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
		{"can't make the data directory", map[string]string{"XDG_DATA_HOME": file}, nil, "not a directory"},
		{"can't open the database", map[string]string{"XDG_DATA_HOME": dbIsDir}, nil, "open " + filepath.Join(dbIsDir, "humhive", "humhive.db")},
		{"can't listen", map[string]string{"XDG_DATA_HOME": tmp}, []string{"--listen", taken.Addr().String()}, "address already in use"},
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
	data := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	stderr := syncBuffer{make(chan string, 10)}
	done := make(chan int)
	go func() {
		done <- Run(ctx, []string{"serve", "--listen", "127.0.0.1:0"}, env(map[string]string{"XDG_DATA_HOME": data}), nil, io.Discard, stderr)
	}()

	var line string
	select {
	case line = <-stderr.ch:
	case <-time.After(10 * time.Second):
		t.Fatal("serve didn't start")
	}
	m := regexp.MustCompile(`serving on (http://localhost:\d+) \(apps stored in (.*)\)`).FindStringSubmatch(line)
	if m == nil || m[2] != filepath.Join(data, "humhive", "humhive.db") {
		t.Fatalf("serve said %q, want its address and the database path", line)
	}
	resp, err := http.Get(m[1] + "/apps/nope/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET an unknown app = %d, want 404", resp.StatusCode)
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

	code := run(t.Context(), ln, http.NotFoundHandler(), &stderr)

	if code != 1 || !strings.Contains(stderr.String(), "closed") {
		t.Errorf("run on a closed listener: exit %d, stderr %q; want 1 and the error", code, &stderr)
	}
}
