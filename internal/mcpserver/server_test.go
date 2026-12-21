package mcpserver_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/mcpserver"
	"github.com/grantspeelman/humhive/internal/qrcode"
)

// page is the store page's address the tests start the server with.
const page = "http://store.test:4747"

// connect starts the server over store and returns a client session to it.
func connect(t *testing.T, store mcpserver.Store) *mcp.ClientSession {
	t.Helper()
	serverT, clientT := mcp.NewInMemoryTransports()
	ss, err := mcpserver.New(store, page).Connect(t.Context(), serverT, nil)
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
		"self-contained HTML file", "<title>", "localStorage", "deploy_app", "absolute path", "link", "fix what it says",
		"tailnet", "After every deploy_app call that gives a link, your answer must include the reply's message for the user exactly as given",
		"the QR code in its code block", "the store page's address", "The user can't see tool output",
		"Never redraw, shorten or summarise the QR code", "never draw one yourself", "Paste it as Markdown, not inside a code block of its own, and leave out the note",
		"list_apps and remove_app replies have no QR code", "pass it on to the user",
		"log in to Tailscale", "\"Log in to Tailscale\" link at the top of the store page (the reply gives its address",
		"the login link in the service log: `journalctl --user -u humhive`", "deploy_app with its path and the app's slug", "from the deploy reply or from list_apps",
		"keeps its link", "Called without a slug, deploy_app always adds a new app with its own link",
		"leave the slug out only when the user wants a new app",
		"If deploy_app says there's no app with that slug, call list_apps to find the right slug",
		"don't drop the slug, which would add a second app", "remove_app with its slug", "only when the user asks",
		"If there's no app with that slug, call list_apps for the right one",
		"lists every app with a QR code",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("instructions don't mention %q:\n%s", want, got)
		}
	}
	// The store may be elsewhere (--store), so the instructions give no address.
	if strings.Contains(got, "localhost") {
		t.Errorf("instructions give a store address:\n%s", got)
	}
	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	if strings.Join(names, ",") != "deploy_app,list_apps,remove_app" {
		t.Errorf("tools = %v, want deploy_app, list_apps and remove_app", names)
	}
	deploy, list, remove := tools.Tools[0], tools.Tools[1], tools.Tools[2]
	if d := deploy.Description; !strings.Contains(d, "a note for you") || !strings.Contains(d, "a message for the user") ||
		!strings.Contains(d, "QR code of it in a code block") || !strings.Contains(d, "the store page's address") ||
		!strings.Contains(d, "must include that message exactly as given") || !strings.Contains(d, "not inside a code block of its own") ||
		!strings.Contains(d, "With the slug of an app in Humhive") || !strings.Contains(d, "keeps its link") {
		t.Errorf("deploy_app's description = %q, want it to say the reply's message for the user, with the link, QR code "+
			"and store page, goes into the answer as given, and how a slug updates an app", d)
	}
	if d := list.Description; !strings.Contains(d, "store page's address") || !strings.Contains(d, "no QR codes") {
		t.Errorf("list_apps' description = %q, want the store page and no QR codes", d)
	}
	if a := deploy.Annotations; a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint {
		t.Errorf("deploy_app's annotations = %+v, want it not destructive", a)
	}
	if a := list.Annotations; !a.ReadOnlyHint {
		t.Errorf("list_apps' annotations = %+v, want it read-only", a)
	}
	if a := remove.Annotations; a.ReadOnlyHint || a.DestructiveHint == nil || !*a.DestructiveHint || !a.IdempotentHint ||
		a.OpenWorldHint == nil || *a.OpenWorldHint {
		t.Errorf("remove_app's annotations = %+v, want it destructive, idempotent, not read-only, and closed-world", a)
	}
	if d := remove.Description; !strings.Contains(d, "link stops working") || !strings.Contains(d, "Only call it when the user asks") ||
		!strings.Contains(d, "the store page's address") {
		t.Errorf("remove_app's description = %q, want it to say what removing does, when to call it, and that it gives the store page", d)
	}
	for _, tt := range []struct {
		tool     *mcp.Tool
		property string
		required bool
	}{{deploy, "path", true}, {deploy, "slug", false}, {remove, "slug", true}} {
		schema, _ := json.Marshal(tt.tool.InputSchema)
		var s struct {
			Properties map[string]any `json:"properties"`
			Required   []string       `json:"required"`
		}
		json.Unmarshal(schema, &s)
		if _, ok := s.Properties[tt.property]; !ok || slices.Contains(s.Required, tt.property) != tt.required {
			t.Errorf("%s's input schema = %s, want %s (required: %v)", tt.tool.Name, schema, tt.property, tt.required)
		}
	}
}

// TestToolsReplyWithTextOnly guards ADR 0021: Claude Code hands the model
// only a result's structuredContent when it has one, so the tools must have
// no output schema and their results no structuredContent, or the model
// never sees the text with the QR code and the store page's address.
func TestToolsReplyWithTextOnly(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)

	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 3 {
		t.Fatalf("tools = %d, want 3", len(tools.Tools))
	}
	for _, tool := range tools.Tools {
		raw, _ := json.Marshal(tool)
		if tool.OutputSchema != nil || strings.Contains(string(raw), "outputSchema") {
			t.Errorf("%s has an output schema: %s", tool.Name, raw)
		}
	}

	path := writeFile(t, "<title>Todo</title>")
	for _, step := range []struct {
		tool string
		args any
	}{
		{"list_apps", nil},
		{"deploy_app", map[string]any{"path": path}},
		{"deploy_app", map[string]any{"path": path, "slug": "app-1"}},
		{"list_apps", nil},
		{"remove_app", map[string]any{"slug": "app-1"}},
		{"remove_app", map[string]any{"slug": "app-1"}},
	} {
		res, text := call(t, cs, step.tool, step.args)
		raw, _ := json.Marshal(res)
		if res.StructuredContent != nil || strings.Contains(string(raw), "structuredContent") || text == "" {
			t.Errorf("%s(%v) = %s, want text content only", step.tool, step.args, raw)
		}
	}
	store.NotJoined = true
	for _, step := range []struct {
		tool string
		args any
	}{
		{"deploy_app", map[string]any{"path": path}},
		{"list_apps", nil},
		{"remove_app", map[string]any{"slug": "app-1"}},
	} {
		if res, text := call(t, cs, step.tool, step.args); res.StructuredContent != nil || res.IsError || text == "" {
			t.Errorf("%s(%v) before joining the tailnet = %+v, want a text-only success with text", step.tool, step.args, res)
		}
	}
}

func TestDeployAppUploadsTheFile(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)
	html := "<title>Todo</title><p>hi"

	res, _ := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, html)})

	link := "https://humhive.tail-test.ts.net:8400/"
	code, err := qrcode.Terminal(link)
	if err != nil {
		t.Fatal(err)
	}
	checkDeployReply(t, res, `Deployed "App 1" (slug app-1).`, `**App 1** is on Humhive. Open it on your laptop or phone: `+link, code)
	if len(store.Deployed) != 1 || string(store.Deployed[0]) != html {
		t.Errorf("the store got %q, want the file", store.Deployed)
	}
}

// checkDeployReply checks a deploy_app reply with a link: a note telling the
// assistant to put the message for the user into its answer as it is, then
// that message, in Markdown: first, the app and its link, then the QR code
// in a fenced code block, then the store page's address. deployreply_test.go
// tests deployReply directly for cases the store never gives.
func checkDeployReply(t *testing.T, res *mcp.CallToolResult, done, first, code string) {
	t.Helper()
	if res.IsError || len(res.Content) != 2 {
		t.Fatalf("deploy_app = %+v, want a note for the assistant and a message for the user", res)
	}
	note := done + " The user can't see this tool output, only your answer, so your answer must include " +
		"the message for the user below exactly as it is. Copy it whole, from its first line to its last, " +
		"with the QR code in its code block. Don't redraw, shorten or summarise the QR code. " +
		"Paste it as Markdown, not inside a code block of its own, and don't include this note."
	if got := res.Content[0].(*mcp.TextContent).Text; got != note {
		t.Errorf("deploy_app's note =\n%s\nwant\n%s", got, note)
	}
	msg := first + "\n\nScan this QR code with your phone to open it there:\n\n```\n" + code + "```\n\n" +
		"The store page lists every app with a QR code to scan: https://humhive.tail-test.ts.net/\n"
	if got := res.Content[1].(*mcp.TextContent).Text; got != msg {
		t.Errorf("deploy_app's message for the user =\n%s\nwant\n%s", got, msg)
	}
	if strings.Contains(code, "`") {
		t.Errorf("the QR code has a backtick, which could end its code block early:\n%s", code)
	}
}

func TestDeployAppBeforeJoiningTheTailnet(t *testing.T) {
	cs := connect(t, &fake.StoreAPI{NotJoined: true})

	res, text := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, "<title>Todo</title>")})

	if res.IsError || len(res.Content) != 1 || !strings.HasPrefix(text, `Deployed "App 1" (slug app-1), but it has no link yet: `) ||
		!strings.Contains(text, "log in to Tailscale") || !strings.Contains(text, "list_apps") {
		t.Errorf("deploy_app = %q (error %v), want no link or QR code, and what to do", text, res.IsError)
	}
}

func TestDeployAppWithASlugUpdatesThatApp(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)
	store.Deploy(t.Context(), []byte("one"), "")
	html := "<title>Todo</title><p>new"

	res, _ := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, html), "slug": "app-1"})

	link := "https://humhive.tail-test.ts.net:8400/"
	code, err := qrcode.Terminal(link)
	if err != nil {
		t.Fatal(err)
	}
	checkDeployReply(t, res, `Updated "App 1" (slug app-1).`, `**App 1** is updated, at the same link: `+link, code)
	if v := store.Versions("app-1"); len(v) != 2 || string(v[1]) != html {
		t.Errorf("app-1's versions = %q, want the new file after the first", v)
	}
}

// updateApp1 adds app-1 to store, then has deploy_app update it, and
// returns the client session, the result and its text.
func updateApp1(t *testing.T, store *fake.StoreAPI) (*mcp.ClientSession, *mcp.CallToolResult, string) {
	t.Helper()
	cs := connect(t, store)
	store.Deploy(t.Context(), []byte("one"), "")
	res, text := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, "<title>Todo</title>"), "slug": "app-1"})
	return cs, res, text
}

func TestDeployAppWithASlugBeforeJoiningTheTailnet(t *testing.T) {
	_, res, text := updateApp1(t, &fake.StoreAPI{NotJoined: true})

	want := `Updated "App 1" (slug app-1), but it has no link yet: Humhive hasn't joined the user's tailnet yet. ` +
		"Ask the user to log in to Tailscale with the \"Log in to Tailscale\" link at the top of the store page, http://store.test:4747 " +
		"(or, failing that, the login link in the service log: `journalctl --user -u humhive`; " +
		"if it's not there, `systemctl --user restart humhive` shows it again), then call list_apps for the app's link."
	if res.IsError || len(res.Content) != 1 || text != want {
		t.Errorf("deploy_app = %q (error %v), want %q: no link, store page or QR code, and what to do", text, res.IsError, want)
	}
}

func TestDeployAppWithAnUnknownSlugIsAToolError(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)

	res, text := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, "<title>Todo</title>"), "slug": "nope"})

	want := "no app with that slug; omit slug to create one; if you meant to update an app, call list_apps for its slug; " +
		"leave the slug out only when the user wants a new app"
	if !res.IsError || text != want {
		t.Errorf("deploy_app = %q (error %v), want %q as a tool error", text, res.IsError, want)
	}
}

func TestRemoveApp(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)
	store.Deploy(t.Context(), []byte("one"), "")
	store.Deploy(t.Context(), []byte("two"), "")

	res, text := call(t, cs, "remove_app", map[string]any{"slug": "app-1"})

	if want := `Removed "App 1" (slug app-1). It's gone from Humhive and its link no longer opens. ` +
		`The store page, https://humhive.tail-test.ts.net/, lists the apps left.`; res.IsError || text != want {
		t.Errorf("remove_app = %q (error %v), want %q", text, res.IsError, want)
	}
	if apps, _ := store.Apps(t.Context()); len(apps) != 1 || apps[0].Slug != "app-2" {
		t.Errorf("apps = %+v, want only app-2", apps)
	}

	res, text = call(t, cs, "remove_app", map[string]any{"slug": "app-1"})

	if want := "no app with that slug; call list_apps for the slugs of the apps in Humhive, then remove_app with the right one"; !res.IsError || text != want {
		t.Errorf("remove_app again = %q (error %v), want %q as a tool error", text, res.IsError, want)
	}
}

func TestSomeoneElsesAppIsAToolError(t *testing.T) {
	store := &fake.StoreAPI{Theirs: []string{"app-1"}}

	cs, res, text := updateApp1(t, store)

	want := "that app isn't yours; only its owner or the admin can change it; tell the user the app with slug app-1 " +
		"belongs to someone else, so only its owner or Humhive's admin can update it; nothing was changed, so don't retry; " +
		"only if the user asks, deploy it without the slug, as a separate copy of their own (the original app stays as it is)"
	if !res.IsError || text != want {
		t.Errorf("deploy_app = %q (error %v), want %q as a tool error", text, res.IsError, want)
	}

	res, text = call(t, cs, "remove_app", map[string]any{"slug": "app-1"})

	want = "that app isn't yours; only its owner or the admin can change it; tell the user the app with slug app-1 " +
		"belongs to someone else, so only its owner or Humhive's admin can remove it; nothing was removed, so don't retry"
	if !res.IsError || text != want {
		t.Errorf("remove_app = %q (error %v), want %q as a tool error", text, res.IsError, want)
	}
	if apps, _ := store.Apps(t.Context()); len(apps) != 1 {
		t.Errorf("apps = %+v, want app-1 still there", apps)
	}
}

func TestRemoveAppBeforeJoiningTheTailnet(t *testing.T) {
	store := &fake.StoreAPI{NotJoined: true}
	cs := connect(t, store)
	store.Deploy(t.Context(), []byte("one"), "")

	res, text := call(t, cs, "remove_app", map[string]any{"slug": "app-1"})

	if want := `Removed "App 1" (slug app-1). It's gone from Humhive and its link no longer opens.`; res.IsError || text != want {
		t.Errorf("remove_app = %q (error %v), want %q, with no store page", text, res.IsError, want)
	}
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
	}{
		{"deploy_app", map[string]any{"path": writeFile(t, "<p>")}},
		{"list_apps", map[string]any{}},
		{"remove_app", map[string]any{"slug": "app-1"}},
	} {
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

	store.Deploy(t.Context(), []byte("one"), "")
	store.Deploy(t.Context(), []byte("two"), "")
	res, text = call(t, cs, "list_apps", map[string]any{})

	want := "Humhive has 2 app(s), oldest first:\n" +
		`- "App 1" (slug app-1): https://humhive.tail-test.ts.net:8400/` + "\n" +
		`- "App 2" (slug app-2): https://humhive.tail-test.ts.net:8401/` + "\n" +
		"The store page lists every app with a QR code to scan: https://humhive.tail-test.ts.net/"
	if res.IsError || text != want {
		t.Errorf("list_apps = %q (error %v), want %q", text, res.IsError, want)
	}
}

func TestListAppsBeforeJoiningTheTailnet(t *testing.T) {
	store := &fake.StoreAPI{NotJoined: true}
	cs := connect(t, store)
	store.Deploy(t.Context(), []byte("one"), "")

	res, text := call(t, cs, "list_apps", nil)

	want := "Humhive has 1 app(s), oldest first:\n" +
		`- "App 1" (slug app-1): no link yet` + "\n" +
		"Humhive hasn't joined the user's tailnet yet."
	if res.IsError || !strings.HasPrefix(text, want) || !strings.Contains(text, "log in to Tailscale") ||
		!strings.Contains(text, "top of the store page, http://store.test:4747 (") {
		t.Errorf("list_apps = %q (error %v), want it to start %q and say what to do", text, res.IsError, want)
	}
}

func TestServeOverPipesUntilInputEnds(t *testing.T) {
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()
	done := make(chan error, 1)
	store := &fake.StoreAPI{NotJoined: true}
	go func() { done <- mcpserver.Serve(t.Context(), store, "http://localhost:9999", serverIn, serverOut) }()

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(),
		&mcp.IOTransport{Reader: clientIn, Writer: clientOut}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, text := call(t, cs, "list_apps", nil); text != "Humhive has no apps yet." {
		t.Errorf("list_apps = %q", text)
	}
	// Before the store joins the tailnet, the reply gives the store page it
	// was started with.
	store.Deploy(t.Context(), []byte("one"), "")
	if _, text := call(t, cs, "list_apps", nil); !strings.Contains(text, "top of the store page, http://localhost:9999 (") {
		t.Errorf("list_apps = %q, want the store page it was started with", text)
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
	go func() { done <- mcpserver.Serve(ctx, &fake.StoreAPI{}, page, in, io.Discard) }()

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

// noDomain is the fake store, but it can't say its name on the tailnet.
type noDomain struct{ *fake.StoreAPI }

func (noDomain) Domain(context.Context) (string, error) { return "", errors.New("the store stopped") }

// The store page's address comes from the store's API, not from an app's
// link. A deploy, list or removal that worked still replies when the store
// can't give that address, without it.
func TestRepliesLeaveOutAStorePageTheStoreCantGive(t *testing.T) {
	cs := connect(t, noDomain{&fake.StoreAPI{}})

	_, deployed := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, "<title>Todo</title>")})
	listRes, listed := call(t, cs, "list_apps", nil)
	removeRes, removed := call(t, cs, "remove_app", map[string]any{"slug": "app-1"})

	if !strings.Contains(deployed, "https://humhive.tail-test.ts.net:8400/") || strings.Contains(deployed, "store page") {
		t.Errorf("deploy_app = %q, want the link and no store page", deployed)
	}
	if want := "Humhive has 1 app(s), oldest first:\n" +
		`- "App 1" (slug app-1): https://humhive.tail-test.ts.net:8400/`; listRes.IsError || listed != want {
		t.Errorf("list_apps = %q (error %v), want %q", listed, listRes.IsError, want)
	}
	if want := `Removed "App 1" (slug app-1). It's gone from Humhive and its link no longer opens.`; removeRes.IsError || removed != want {
		t.Errorf("remove_app = %q (error %v), want %q", removed, removeRes.IsError, want)
	}
}
