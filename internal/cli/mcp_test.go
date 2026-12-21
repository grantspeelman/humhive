package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/qrcode"
	"github.com/grantspeelman/humhive/internal/sqlite"
	"github.com/grantspeelman/humhive/internal/web"
)

// startStore runs the real store (its HTTP handler over in-memory SQLite, on
// a fake tailnet it has joined as fake.TailnetDomain) and returns its local
// URL. Its links are on the tailnet.
func startStore(t *testing.T) string {
	t.Helper()
	return startStoreOn(t, fake.TailnetDomain)
}

// startStoreOn is startStore on a fake tailnet joined as domain, or not
// joined yet when domain is "".
func startStoreOn(t *testing.T, domain string) string {
	t.Helper()
	db, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	service := core.NewService(db, &fake.Clock{T: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)}, &fake.IDs{},
		fake.NewTailnet(domain))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "http://" + ln.Addr().String()
	srv := httptest.NewUnstartedServer(web.Loopback(web.NewHandler(service)))
	srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)
	return url
}

// startMCP runs `humhive mcp` with args and env through Run, as Claude Code
// would start it, and connects to it as an MCP client over its stdin and
// stdout. It returns the session and a channel with Run's exit code.
func startMCP(t *testing.T, args []string, vars map[string]string) (*mcp.ClientSession, <-chan int, *bytes.Buffer) {
	t.Helper()
	stdin, toServer := io.Pipe()
	fromServer, stdout := io.Pipe()
	var stderr bytes.Buffer
	code := make(chan int, 1)
	go func() {
		code <- Run(t.Context(), append([]string{"mcp"}, args...), env(vars), stdin, stdout, &stderr)
		stdout.Close()
	}()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "claude-code"}, nil).Connect(t.Context(),
		&mcp.IOTransport{Reader: fromServer, Writer: toServer}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return cs, code, &stderr
}

// callTool calls a tool and returns its text blocks, joined by newlines,
// and whether it's a tool error.
func callTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var text []string
	for _, c := range res.Content {
		text = append(text, c.(*mcp.TextContent).Text)
	}
	return strings.Join(text, "\n"), res.IsError
}

func writeHTML(t *testing.T, html string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.html")
	if err := os.WriteFile(path, []byte(html), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMCPDeploysAndListsAppsOverStdio(t *testing.T) {
	store := startStore(t)
	cs, code, stderr := startMCP(t, []string{"--store", store}, nil)

	if got := cs.InitializeResult().Instructions; !strings.Contains(got, "deploy_app") {
		t.Errorf("instructions = %q, want how to deploy", got)
	}
	text, isErr := callTool(t, cs, "deploy_app", map[string]any{"path": writeHTML(t, "<title>Todo list</title><p>hi")})
	link := "https://" + fake.TailnetDomain + ":8400/"
	if isErr || !strings.HasPrefix(text, `Deployed "Todo list" (slug todo-list). `) || !strings.Contains(text, link) {
		t.Errorf("deploy_app = %q (error %v), want the app's slug, name and link", text, isErr)
	}
	text, isErr = callTool(t, cs, "list_apps", nil)
	if isErr || !strings.Contains(text, `- "Todo list" (slug todo-list): `+link) {
		t.Errorf("list_apps = %q (error %v), want the app", text, isErr)
	}
	text, isErr = callTool(t, cs, "deploy_app", map[string]any{"path": writeHTML(t, "<h1>No title</h1>")})
	if !isErr || !strings.Contains(text, "the HTML has no <title>: add one") {
		t.Errorf("deploy_app without a <title> = %q (error %v), want a tool error asking for one", text, isErr)
	}

	// The assistant quitting closes stdin, which ends humhive mcp.
	cs.Close()
	select {
	case c := <-code:
		if c != 0 || stderr.Len() != 0 {
			t.Errorf("humhive mcp exited %d, stderr %q; want 0 and nothing", c, stderr)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("humhive mcp didn't stop when stdin closed")
	}
}

// Before the store joins the tailnet, the replies point to the login link on
// the store page at the address humhive mcp was given, without its final /.
func TestMCPNoLinkReplyGivesTheStorePageItCalls(t *testing.T) {
	store := startStoreOn(t, "")
	cs, _, _ := startMCP(t, []string{"--store", store + "/"}, nil)
	defer cs.Close()

	text, isErr := callTool(t, cs, "deploy_app", map[string]any{"path": writeHTML(t, "<title>Todo list</title>")})
	want := "\"Log in to Tailscale\" link at the top of the store page, " + store + " ("
	if isErr || !strings.Contains(text, "it has no link yet") || !strings.Contains(text, want) {
		t.Errorf("deploy_app = %q (error %v), want no link and %q", text, isErr, want)
	}
}

// The S4 done check: deploy_app's reply has the app's ts.net link, on the
// app's own port, and a QR code of it, and the store page's address; the
// store answers at its name, with or without the port, and sends an old
// link on to the app's own.
func TestMCPRepliesWithTheTailnetLinkAndAQRCode(t *testing.T) {
	store := startStore(t)
	cs, _, _ := startMCP(t, []string{"--store", store}, nil)
	defer cs.Close()

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "deploy_app",
		Arguments: map[string]any{"path": writeHTML(t, "<title>Todo list</title><p>hi")}})
	if err != nil {
		t.Fatal(err)
	}

	link := "https://humhive.tail-test.ts.net:8400/"
	code, err := qrcode.Terminal(link)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || len(res.Content) != 2 {
		t.Fatalf("deploy_app = %+v, want a note for the assistant and a message for the user", res.Content)
	}
	if note := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(note, "your answer must include the message for the user below exactly as it is") {
		t.Errorf("deploy_app's note = %q, want it to tell the assistant to pass the message on as it is", note)
	}
	msg := res.Content[1].(*mcp.TextContent).Text
	if !strings.HasPrefix(msg, `**Todo list** is on Humhive. Open it on your laptop or phone: `+link+"\n") || strings.Contains(msg, "localhost") {
		t.Errorf("deploy_app's message for the user = %q, want it to start with the ts.net link only", msg)
	}
	if !strings.Contains(msg, "\n```\n"+code+"```\n") {
		t.Errorf("deploy_app's message for the user =\n%s\nwant the link's QR code in a code block:\n%s", msg, code)
	}
	if !strings.HasSuffix(msg, "The store page lists every app with a QR code to scan: https://humhive.tail-test.ts.net/\n") {
		t.Errorf("deploy_app's message for the user = %q, want it to end with the store page", msg)
	}
	noRedirects := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, host := range []string{"humhive.tail-test.ts.net", "humhive.tail-test.ts.net:443"} {
		req, _ := http.NewRequest(http.MethodGet, store+"/apps/todo-list/", nil)
		req.Host = host
		resp, err := noRedirects.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != link {
			t.Errorf("GET the app's old link with Host %s = %d %q to %q, want 302 to %s", host, resp.StatusCode, body,
				resp.Header.Get("Location"), link)
		}
	}
}

func TestMCPFindsTheStoreThroughHUMHIVE_URL(t *testing.T) {
	cs, _, _ := startMCP(t, nil, map[string]string{"HUMHIVE_URL": startStore(t)})
	defer cs.Close()

	if text, isErr := callTool(t, cs, "list_apps", nil); isErr || text != "Humhive has no apps yet." {
		t.Errorf("list_apps = %q (error %v), want the empty store", text, isErr)
	}
}

func TestMCPSaysWhenTheStoreIsntRunning(t *testing.T) {
	// Nothing listens on port 1.
	url := "http://127.0.0.1:1"
	// --store wins over HUMHIVE_URL.
	cs, _, _ := startMCP(t, []string{"--store", url}, map[string]string{"HUMHIVE_URL": "http://localhost:1"})
	defer cs.Close()

	text, isErr := callTool(t, cs, "deploy_app", map[string]any{"path": writeHTML(t, "<title>x</title>")})

	if !isErr || !strings.Contains(text, "the Humhive store isn't running at "+url) || !strings.Contains(text, "`humhive serve`") {
		t.Errorf("deploy_app with no store = %q (error %v), want the not-running error", text, isErr)
	}
}

func TestMCPFlags(t *testing.T) {
	tests := []struct {
		args []string
		vars map[string]string
		code int
		want string
	}{
		{[]string{"-h"}, nil, 0, "-store url"},
		{[]string{"--bogus"}, nil, 2, "flag provided but not defined"},
		{[]string{"extra"}, nil, 2, `unexpected argument "extra"`},
		{[]string{"--store", "localhost:4747"}, nil, 2, `the store's URL "localhost:4747" isn't an http:// or https:// URL`},
		{[]string{"-h"}, nil, 0, `(default "http://127.0.0.1:4747")`},
		{[]string{"-h"}, map[string]string{"HUMHIVE_URL": "http://localhost:9"}, 0, `(default "http://localhost:9")`},
		{nil, map[string]string{"HUMHIVE_URL": "nope"}, 2, `the store's URL "nope"`},
	}
	for _, tt := range tests {
		var stderr bytes.Buffer

		code := Run(t.Context(), append([]string{"mcp"}, tt.args...), env(tt.vars), strings.NewReader(""), io.Discard, &stderr)

		if code != tt.code || !strings.Contains(stderr.String(), tt.want) {
			t.Errorf("mcp %q: exit %d, stderr %q; want exit %d and %q", tt.args, code, &stderr, tt.code, tt.want)
		}
	}
}

func TestMCPStopsWhenCancelled(t *testing.T) {
	stdin, w := io.Pipe()
	t.Cleanup(func() { w.Close() })
	ctx, cancel := context.WithCancel(t.Context())
	code := make(chan int, 1)
	go func() { code <- Run(ctx, []string{"mcp"}, env(nil), stdin, io.Discard, io.Discard) }()

	cancel()

	select {
	case c := <-code:
		if c != 0 {
			t.Errorf("humhive mcp exited %d after cancel, want 0", c)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("humhive mcp didn't stop when cancelled")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("stdin broke") }

func TestMCPReportsABrokenStdin(t *testing.T) {
	var stderr bytes.Buffer

	code := Run(t.Context(), []string{"mcp"}, env(nil), failingReader{}, io.Discard, &stderr)

	if code != 1 || !strings.Contains(stderr.String(), "stdin broke") {
		t.Errorf("humhive mcp on a broken stdin: exit %d, stderr %q; want 1 and the error", code, &stderr)
	}
}
