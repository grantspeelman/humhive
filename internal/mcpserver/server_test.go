package mcpserver_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/mcpserver"
	"github.com/grantspeelman/humhive/internal/qrcode"
)

// connect starts the server over store and returns a client session to it.
func connect(t *testing.T, store mcpserver.Store) *mcp.ClientSession {
	t.Helper()
	serverT, clientT := mcp.NewInMemoryTransports()
	ss, err := mcpserver.New(store).Connect(t.Context(), serverT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, tool string, args any) (*mcp.CallToolResult, string) {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	var text []string
	for _, c := range res.Content {
		text = append(text, c.(*mcp.TextContent).Text)
	}
	return res, strings.Join(text, "\n")
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.html")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInstructionsAndTools(t *testing.T) {
	cs := connect(t, &fake.StoreAPI{})

	got := cs.InitializeResult().Instructions
	for _, want := range []string{
		"self-contained HTML file", "<title>", "localStorage", "deploy_app", "absolute path", "link", "fix what it says", "new link",
		"tailnet", "QR code", "exactly as it is, in a code block", "never draw one yourself", "For apps from list_apps, give the link",
		"log in to Tailscale", "store page", "lists every app with a QR code",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("instructions don't mention %q:\n%s", want, got)
		}
	}
	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	if strings.Join(names, ",") != "deploy_app,list_apps" {
		t.Errorf("tools = %v, want deploy_app and list_apps", names)
	}
	if d := tools.Tools[0].Description; !strings.Contains(d, "when there's a link, a QR code") || !strings.Contains(d, "code block") {
		t.Errorf("deploy_app's description = %q, want it to say to show the QR code, when there's a link, in a code block", d)
	}
}

func TestDeployAppUploadsTheFile(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)
	html := "<title>Todo</title><p>hi"

	res, _ := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, html)})

	link := "https://humhive.tail-test.ts.net/apps/app-1/"
	code, err := qrcode.Terminal(link)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || len(res.Content) != 2 {
		t.Fatalf("deploy_app = %+v, want the message and a QR code", res)
	}
	if text := res.Content[0].(*mcp.TextContent).Text; text != `Deployed "App 1" (slug app-1). It opens at `+link+
		` on the user's tailnet. The store page, https://humhive.tail-test.ts.net/, lists every app with a QR code for the phone. `+
		`Here's a QR code of the link, to open it on their phone:` {
		t.Errorf("deploy_app's message = %q, want the app's name, slug and link and the store page", text)
	}
	if got := res.Content[1].(*mcp.TextContent).Text; got != code {
		t.Errorf("deploy_app's QR code =\n%s\nwant\n%s", got, code)
	}
	want := map[string]any{"slug": "app-1", "name": "App 1", "link": link}
	if got, _ := res.StructuredContent.(map[string]any); !equal(got, want) {
		t.Errorf("structured result = %v, want %v", res.StructuredContent, want)
	}
	if len(store.Deployed) != 1 || string(store.Deployed[0]) != html {
		t.Errorf("the store got %q, want the file", store.Deployed)
	}
}

func TestDeployAppBeforeJoiningTheTailnet(t *testing.T) {
	cs := connect(t, &fake.StoreAPI{NotJoined: true})

	res, text := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, "<title>Todo</title>")})

	if res.IsError || len(res.Content) != 1 || !strings.HasPrefix(text, `Deployed "App 1" (slug app-1), but it has no link yet: `) ||
		!strings.Contains(text, "log in to Tailscale") || !strings.Contains(text, "list_apps") {
		t.Errorf("deploy_app = %q (error %v), want no link or QR code, and what to do", text, res.IsError)
	}
	if got, _ := res.StructuredContent.(map[string]any); !equal(got, map[string]any{"slug": "app-1", "name": "App 1"}) {
		t.Errorf("structured result = %v, want no link", res.StructuredContent)
	}
}

func equal(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range b {
		if a[k] != v {
			return false
		}
	}
	return true
}

func TestDeployAppErrorsSayWhatToFix(t *testing.T) {
	dir := t.TempDir()
	notADir := writeFile(t, "<title>x</title>")
	big := filepath.Join(dir, "big.html")
	if err := os.WriteFile(big, make([]byte, mcpserver.MaxFileSize+1), 0o600); err != nil {
		t.Fatal(err)
	}
	dirHTML := filepath.Join(dir, "folder.html")
	fifo := filepath.Join(dir, "fifo.html")
	if err := os.Mkdir(dirHTML, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, path, want string
	}{
		{"relative path", "app.html", `path "app.html" isn't absolute`},
		{"not HTML", filepath.Join(dir, "app.txt"), "isn't an .html file: save the app as one .html file"},
		{"no file", filepath.Join(dir, "missing.html"), "there's no file at " + filepath.Join(dir, "missing.html") + ": write the app's HTML file to disk first"},
		{"can't stat", filepath.Join(notADir, "app.html"), "can't read " + filepath.Join(notADir, "app.html")},
		{"a directory", dirHTML, dirHTML + " isn't a regular file: save the app as one .html file"},
		{"a FIFO", fifo, fifo + " isn't a regular file"},
		{"too big", big, "over Humhive's limit of 8 MiB"},
	}
	store := &fake.StoreAPI{}
	cs := connect(t, store)
	for _, tt := range tests {
		res, text := call(t, cs, "deploy_app", map[string]any{"path": tt.path})

		if !res.IsError || !strings.Contains(text, tt.want) {
			t.Errorf("%s: deploy_app = %q (error %v), want a tool error with %q", tt.name, text, res.IsError, tt.want)
		}
	}
	if len(store.Deployed) != 0 {
		t.Errorf("deployed %d apps, want none", len(store.Deployed))
	}
}

func TestDeployAppTakesHTMFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "APP.HTM")
	if err := os.WriteFile(path, []byte("<title>x</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	cs := connect(t, &fake.StoreAPI{})

	if res, text := call(t, cs, "deploy_app", map[string]any{"path": path}); res.IsError {
		t.Errorf("deploy_app on a .HTM file = %q, want it deployed", text)
	}
}

func TestStoreErrorsAreToolErrors(t *testing.T) {
	store := &fake.StoreAPI{Err: errors.New("the HTML has no <title>")}
	cs := connect(t, store)

	for _, tool := range []struct {
		name string
		args any
	}{{"deploy_app", map[string]any{"path": writeFile(t, "<p>")}}, {"list_apps", map[string]any{}}} {
		res, text := call(t, cs, tool.name, tool.args)

		if !res.IsError || text != "the HTML has no <title>" {
			t.Errorf("%s = %q (error %v), want the store's error as a tool error", tool.name, text, res.IsError)
		}
	}
}

func TestListApps(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)

	res, text := call(t, cs, "list_apps", nil)
	if res.IsError || text != "Humhive has no apps yet." {
		t.Errorf("list_apps on an empty store = %q (error %v)", text, res.IsError)
	}
	if got, _ := res.StructuredContent.(map[string]any); len(got["apps"].([]any)) != 0 {
		t.Errorf("structured result = %v, want no apps", res.StructuredContent)
	}

	store.Deploy(t.Context(), []byte("one"))
	store.Deploy(t.Context(), []byte("two"))
	res, text = call(t, cs, "list_apps", map[string]any{})

	want := "Humhive has 2 app(s), oldest first:\n" +
		`- "App 1" (slug app-1): https://humhive.tail-test.ts.net/apps/app-1/` + "\n" +
		`- "App 2" (slug app-2): https://humhive.tail-test.ts.net/apps/app-2/` + "\n" +
		"The store page, https://humhive.tail-test.ts.net/, lists them all with a QR code for the phone."
	if res.IsError || text != want {
		t.Errorf("list_apps = %q (error %v), want %q", text, res.IsError, want)
	}
	if got, _ := res.StructuredContent.(map[string]any); len(got["apps"].([]any)) != 2 {
		t.Errorf("structured result = %v, want two apps", res.StructuredContent)
	}
}

func TestListAppsBeforeJoiningTheTailnet(t *testing.T) {
	store := &fake.StoreAPI{NotJoined: true}
	cs := connect(t, store)
	store.Deploy(t.Context(), []byte("one"))

	res, text := call(t, cs, "list_apps", nil)

	want := "Humhive has 1 app(s), oldest first:\n" +
		`- "App 1" (slug app-1): no link yet` + "\n" +
		"Humhive hasn't joined the user's tailnet yet."
	if res.IsError || !strings.HasPrefix(text, want) || !strings.Contains(text, "log in to Tailscale") {
		t.Errorf("list_apps = %q (error %v), want it to start %q and say what to do", text, res.IsError, want)
	}
}

func TestServeOverPipesUntilInputEnds(t *testing.T) {
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- mcpserver.Serve(t.Context(), &fake.StoreAPI{}, serverIn, serverOut) }()

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(),
		&mcp.IOTransport{Reader: clientIn, Writer: clientOut}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, text := call(t, cs, "list_apps", nil); text != "Humhive has no apps yet." {
		t.Errorf("list_apps = %q", text)
	}
	cs.Close()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve = %v after the input ended, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve didn't stop when its input ended")
	}
}

func TestServeStopsWhenCancelled(t *testing.T) {
	in, w := io.Pipe()
	t.Cleanup(func() { w.Close() })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- mcpserver.Serve(ctx, &fake.StoreAPI{}, in, io.Discard) }()

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Serve = %v after cancel, want context.Canceled", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve didn't stop when cancelled")
	}
}
