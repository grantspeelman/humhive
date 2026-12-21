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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/qrcode"
	"github.com/grantspeelman/humhive/internal/storetest"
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
	service, _ := storetest.NewService(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), fake.NewTailnet(domain))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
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
	require.NoError(t, err)
	return cs, code, &stderr
}

// callTool calls a tool and returns its text blocks, joined by newlines,
// and whether it's a tool error.
func callTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err, name)
	var text []string
	for _, c := range res.Content {
		text = append(text, c.(*mcp.TextContent).Text)
	}
	return strings.Join(text, "\n"), res.IsError
}

func writeHTML(t *testing.T, html string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.html")
	require.NoError(t, os.WriteFile(path, []byte(html), 0o600))
	return path
}

func TestMCPDeploysAndListsAppsOverStdio(t *testing.T) {
	store := startStore(t)
	cs, code, stderr := startMCP(t, []string{"--store", store}, nil)

	assert.Contains(t, cs.InitializeResult().Instructions, "deploy_app", "the instructions should say how to deploy")
	text, isErr := callTool(t, cs, "deploy_app", map[string]any{"path": writeHTML(t, "<title>Todo list</title><p>hi")})
	link := "https://" + fake.TailnetDomain + ":8400/"
	assert.False(t, isErr, "deploy_app = %q, want no tool error", text)
	assert.True(t, strings.HasPrefix(text, `Deployed "Todo list" (slug todo-list). `),
		"deploy_app = %q, want it to start with the app's slug and name", text)
	assert.Contains(t, text, link)
	text, isErr = callTool(t, cs, "list_apps", nil)
	assert.False(t, isErr, "list_apps = %q, want no tool error", text)
	assert.Contains(t, text, `- "Todo list" (slug todo-list): `+link)
	text, isErr = callTool(t, cs, "deploy_app", map[string]any{"path": writeHTML(t, "<h1>No title</h1>")})
	assert.True(t, isErr, "deploy_app without a <title> = %q, want a tool error", text)
	assert.Contains(t, text, "the HTML has no <title>: add one")

	// The assistant quitting closes stdin, which ends humhive mcp.
	cs.Close()
	select {
	case c := <-code:
		assert.Equal(t, 0, c, "humhive mcp's exit code")
		assert.Empty(t, stderr.String(), "humhive mcp's stderr")
	case <-time.After(10 * time.Second):
		require.FailNow(t, "humhive mcp didn't stop when stdin closed")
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
	assert.False(t, isErr, "deploy_app = %q, want no tool error", text)
	assert.Contains(t, text, "it has no link yet")
	assert.Contains(t, text, want)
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
	require.NoError(t, err)

	link := "https://humhive.tail-test.ts.net:8400/"
	code, err := qrcode.Terminal(link)
	require.NoError(t, err)
	require.False(t, res.IsError, "deploy_app = %+v, want no tool error", res.Content)
	require.Len(t, res.Content, 2, "want a note for the assistant and a message for the user")
	assert.Contains(t, res.Content[0].(*mcp.TextContent).Text, "your answer must include the message for the user below exactly as it is",
		"deploy_app's note should tell the assistant to pass the message on as it is")
	msg := res.Content[1].(*mcp.TextContent).Text
	assert.True(t, strings.HasPrefix(msg, `**Todo list** is on Humhive. Open it on your laptop or phone: `+link+"\n"),
		"deploy_app's message for the user = %q, want it to start with the ts.net link", msg)
	assert.NotContains(t, msg, "localhost", "deploy_app's message for the user should give the ts.net link only")
	assert.Contains(t, msg, "\n```\n"+code+"```\n", "want the link's QR code in a code block")
	assert.True(t, strings.HasSuffix(msg, "The store page lists every app with a QR code to scan: https://humhive.tail-test.ts.net/\n"),
		"deploy_app's message for the user = %q, want it to end with the store page", msg)
	noRedirects := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, host := range []string{"humhive.tail-test.ts.net", "humhive.tail-test.ts.net:443"} {
		req, _ := http.NewRequest(http.MethodGet, store+"/apps/todo-list/", nil)
		req.Host = host
		resp, err := noRedirects.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusFound, resp.StatusCode, "GET the app's old link with Host %s", host)
		assert.Equal(t, link, resp.Header.Get("Location"), "GET the app's old link with Host %s", host)
	}
}

func TestMCPFindsTheStoreThroughHUMHIVE_URL(t *testing.T) {
	cs, _, _ := startMCP(t, nil, map[string]string{"HUMHIVE_URL": startStore(t)})
	defer cs.Close()

	text, isErr := callTool(t, cs, "list_apps", nil)
	assert.False(t, isErr, "list_apps = %q, want no tool error", text)
	assert.Equal(t, "Humhive has no apps yet.", text)
}

func TestMCPSaysWhenTheStoreIsntRunning(t *testing.T) {
	// Nothing listens on port 1.
	url := "http://127.0.0.1:1"
	// --store wins over HUMHIVE_URL.
	cs, _, _ := startMCP(t, []string{"--store", url}, map[string]string{"HUMHIVE_URL": "http://localhost:1"})
	defer cs.Close()

	text, isErr := callTool(t, cs, "deploy_app", map[string]any{"path": writeHTML(t, "<title>x</title>")})

	assert.True(t, isErr, "deploy_app with no store = %q, want a tool error", text)
	assert.Contains(t, text, "the Humhive store isn't running at "+url)
	assert.Contains(t, text, "`humhive serve`")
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

		assert.Equal(t, tt.code, code, "mcp %q (env %v) exit code", tt.args, tt.vars)
		assert.Contains(t, stderr.String(), tt.want, "mcp %q (env %v)", tt.args, tt.vars)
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
		assert.Equal(t, 0, c, "humhive mcp's exit code after cancel")
	case <-time.After(10 * time.Second):
		require.FailNow(t, "humhive mcp didn't stop when cancelled")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("stdin broke") }

func TestMCPReportsABrokenStdin(t *testing.T) {
	var stderr bytes.Buffer

	code := Run(t.Context(), []string{"mcp"}, env(nil), failingReader{}, io.Discard, &stderr)

	assert.Equal(t, 1, code, "humhive mcp on a broken stdin's exit code")
	assert.Contains(t, stderr.String(), "stdin broke")
}
