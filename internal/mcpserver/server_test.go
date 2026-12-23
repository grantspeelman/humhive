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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	require.NoError(t, err)
	t.Cleanup(func() { ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), clientT, nil)
	require.NoError(t, err)
	t.Cleanup(func() { cs.Close() })
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, tool string, args any) (*mcp.CallToolResult, string) {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	require.NoError(t, err, tool)
	var text []string
	for _, c := range res.Content {
		text = append(text, c.(*mcp.TextContent).Text)
	}
	return res, strings.Join(text, "\n")
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.html")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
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
		"log in to Tailscale", "Ask the user to open the store page (the reply gives its address)",
		"\"Log in to Tailscale\" link while Humhive waits for the login",
		"\"Turn on HTTPS\" link while it waits for HTTPS certificates",
		"If the page shows neither link, check `journalctl --user -u humhive`, the service log, which has the same link", "deploy_app with its path and the app's slug", "from the deploy reply or from list_apps",
		"keeps its link", "Called without a slug, deploy_app always adds a new app with its own link",
		"leave the slug out only when the user wants a new app",
		"If deploy_app says there's no app with that slug, call list_apps to find the right slug",
		"don't drop the slug, which would add a second app", "remove_app with its slug", "only when the user asks",
		"If there's no app with that slug, call list_apps for the right one",
		"lists every app with a QR code",
	} {
		assert.Contains(t, got, want)
	}
	// The store may be elsewhere (--store), so the instructions give no address.
	assert.NotContains(t, got, "localhost", "the instructions give a store address")
	tools, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	require.Equal(t, []string{"deploy_app", "list_apps", "remove_app"}, names)
	deploy, list, remove := tools.Tools[0], tools.Tools[1], tools.Tools[2]
	// deploy_app says the reply's message for the user, with the link, QR
	// code and store page, goes into the answer as given, and how a slug
	// updates an app.
	for _, want := range []string{
		"a note for you", "a message for the user", "QR code of it in a code block", "the store page's address",
		"must include that message exactly as given", "not inside a code block of its own",
		"With the slug of an app in Humhive", "keeps its link",
	} {
		assert.Contains(t, deploy.Description, want, "deploy_app's description")
	}
	assert.Contains(t, list.Description, "store page's address", "list_apps' description")
	assert.Contains(t, list.Description, "no QR codes", "list_apps' description")
	// deploy_app isn't destructive.
	assert.False(t, deploy.Annotations.ReadOnlyHint, "deploy_app's ReadOnlyHint")
	assert.Equal(t, new(false), deploy.Annotations.DestructiveHint, "deploy_app's DestructiveHint")
	assert.True(t, list.Annotations.ReadOnlyHint, "list_apps' ReadOnlyHint")
	// remove_app is destructive, idempotent, not read-only, and closed-world.
	assert.False(t, remove.Annotations.ReadOnlyHint, "remove_app's ReadOnlyHint")
	assert.Equal(t, new(true), remove.Annotations.DestructiveHint, "remove_app's DestructiveHint")
	assert.True(t, remove.Annotations.IdempotentHint, "remove_app's IdempotentHint")
	assert.Equal(t, new(false), remove.Annotations.OpenWorldHint, "remove_app's OpenWorldHint")
	// remove_app says what removing does, when to call it, and that it gives
	// the store page.
	for _, want := range []string{"link stops working", "Only call it when the user asks", "the store page's address"} {
		assert.Contains(t, remove.Description, want, "remove_app's description")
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
		assert.Contains(t, s.Properties, tt.property, "%s's input schema", tt.tool.Name)
		assert.Equal(t, tt.required, slices.Contains(s.Required, tt.property),
			"%s's input schema = %s: is %s required?", tt.tool.Name, schema, tt.property)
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
	require.NoError(t, err)
	require.Len(t, tools.Tools, 3)
	for _, tool := range tools.Tools {
		raw, _ := json.Marshal(tool)
		assert.Nil(t, tool.OutputSchema, "%s's output schema", tool.Name)
		assert.NotContains(t, string(raw), "outputSchema", tool.Name)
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
		assert.Nil(t, res.StructuredContent, "%s(%v)", step.tool, step.args)
		assert.NotContains(t, string(raw), "structuredContent", "%s(%v)", step.tool, step.args)
		assert.NotEmpty(t, text, "%s(%v)", step.tool, step.args)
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
		res, text := call(t, cs, step.tool, step.args)
		assert.Nil(t, res.StructuredContent, "%s(%v) before joining the tailnet", step.tool, step.args)
		assert.False(t, res.IsError, "%s(%v) before joining the tailnet = %q", step.tool, step.args, text)
		assert.NotEmpty(t, text, "%s(%v) before joining the tailnet", step.tool, step.args)
	}
}

func TestDeployAppUploadsTheFile(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)
	html := "<title>Todo</title><p>hi"

	res, _ := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, html)})

	link := "https://humhive.tail-test.ts.net:8400/"
	code, err := qrcode.Terminal(link)
	require.NoError(t, err)
	checkDeployReply(t, res, `Deployed "App 1" (slug app-1).`, `**App 1** is on Humhive. Open it on your laptop or phone: `+link, code)
	require.Len(t, store.Deployed, 1)
	assert.Equal(t, html, string(store.Deployed[0]))
}

// checkDeployReply checks a deploy_app reply with a link: a note telling the
// assistant to put the message for the user into its answer as it is, then
// that message, in Markdown: first, the app and its link, then the QR code
// in a fenced code block, then the store page's address. deployreply_test.go
// tests deployReply directly for cases the store never gives.
func checkDeployReply(t *testing.T, res *mcp.CallToolResult, done, first, code string) {
	t.Helper()
	require.False(t, res.IsError, "deploy_app = %+v", res)
	require.Len(t, res.Content, 2, "want a note for the assistant and a message for the user")
	note := done + " The user can't see this tool output, only your answer, so your answer must include " +
		"the message for the user below exactly as it is. Copy it whole, from its first line to its last, " +
		"with the QR code in its code block. Don't redraw, shorten or summarise the QR code. " +
		"Paste it as Markdown, not inside a code block of its own, and don't include this note."
	assert.Equal(t, note, res.Content[0].(*mcp.TextContent).Text, "deploy_app's note")
	msg := first + "\n\nScan this QR code with your phone to open it there:\n\n```\n" + code + "```\n\n" +
		"The store page lists every app with a QR code to scan: https://humhive.tail-test.ts.net/\n"
	assert.Equal(t, msg, res.Content[1].(*mcp.TextContent).Text, "deploy_app's message for the user")
	assert.NotContains(t, code, "`", "a backtick in the QR code could end its code block early")
}

func TestDeployAppBeforeJoiningTheTailnet(t *testing.T) {
	cs := connect(t, &fake.StoreAPI{NotJoined: true})

	res, text := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, "<title>Todo</title>")})

	// No link or QR code, and what to do.
	assert.False(t, res.IsError, text)
	assert.Len(t, res.Content, 1)
	assert.True(t, strings.HasPrefix(text, `Deployed "App 1" (slug app-1), but it has no link yet: `), "deploy_app = %q", text)
	assert.Contains(t, text, "log in to Tailscale")
	assert.Contains(t, text, "list_apps")
}

func TestDeployAppWithASlugUpdatesThatApp(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)
	store.Deploy(t.Context(), []byte("one"), "")
	html := "<title>Todo</title><p>new"

	res, _ := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, html), "slug": "app-1"})

	link := "https://humhive.tail-test.ts.net:8400/"
	code, err := qrcode.Terminal(link)
	require.NoError(t, err)
	checkDeployReply(t, res, `Updated "App 1" (slug app-1).`, `**App 1** is updated, at the same link: `+link, code)
	v := store.Versions("app-1")
	require.Len(t, v, 2)
	assert.Equal(t, html, string(v[1]), "want the new file after the first")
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

	want := `Updated "App 1" (slug app-1), but it has no link yet: Humhive isn't serving on the user's tailnet yet. ` +
		"It waits for the user to log in to Tailscale, or, once it has joined, for HTTPS certificates to be turned on in their tailnet. " +
		"Ask the user to open the store page, http://store.test:4747: at the top it shows a \"Log in to Tailscale\" link " +
		"while Humhive waits for the login, or a \"Turn on HTTPS\" link while it waits for HTTPS certificates. " +
		"If the page shows neither link, check `journalctl --user -u humhive`, the service log, which has the same link; " +
		"if it's not there, `systemctl --user restart humhive` shows it again. Then call list_apps for the app's link."
	// No link, store page or QR code, and what to do.
	assert.False(t, res.IsError, text)
	assert.Len(t, res.Content, 1)
	assert.Equal(t, want, text)
}

func TestDeployAppWithAnUnknownSlugIsAToolError(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)

	res, text := call(t, cs, "deploy_app", map[string]any{"path": writeFile(t, "<title>Todo</title>"), "slug": "nope"})

	want := "no app with that slug; omit slug to create one; if you meant to update an app, call list_apps for its slug; " +
		"leave the slug out only when the user wants a new app"
	assert.True(t, res.IsError, "want a tool error")
	assert.Equal(t, want, text)
}

// removeApp1 removes app-1 through remove_app, wanting it to succeed, and
// returns the reply.
func removeApp1(t *testing.T, cs *mcp.ClientSession) string {
	t.Helper()
	res, text := call(t, cs, "remove_app", map[string]any{"slug": "app-1"})
	assert.False(t, res.IsError, text)
	return text
}

func TestRemoveApp(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)
	store.Deploy(t.Context(), []byte("one"), "")
	store.Deploy(t.Context(), []byte("two"), "")

	text := removeApp1(t, cs)

	assert.Equal(t, `Removed "App 1" (slug app-1). It's gone from Humhive and its link no longer opens. `+
		`The store page, https://humhive.tail-test.ts.net/, lists the apps left.`, text)
	apps, _ := store.Apps(t.Context())
	if assert.Len(t, apps, 1, "want only app-2") {
		assert.Equal(t, "app-2", apps[0].Slug)
	}

	res, text := call(t, cs, "remove_app", map[string]any{"slug": "app-1"})

	assert.True(t, res.IsError, "remove_app again should be a tool error")
	assert.Equal(t, "no app with that slug; call list_apps for the slugs of the apps in Humhive, then remove_app with the right one", text)
}

func TestSomeoneElsesAppIsAToolError(t *testing.T) {
	store := &fake.StoreAPI{Theirs: []string{"app-1"}}

	cs, res, text := updateApp1(t, store)

	want := "that app isn't yours; only its owner or the admin can change it; tell the user the app with slug app-1 " +
		"belongs to someone else, so only its owner or Humhive's admin can update it; nothing was changed, so don't retry; " +
		"only if the user asks, deploy it without the slug, as a separate copy of their own (the original app stays as it is)"
	assert.True(t, res.IsError, "deploy_app, want a tool error")
	assert.Equal(t, want, text, "deploy_app")

	res, text = call(t, cs, "remove_app", map[string]any{"slug": "app-1"})

	want = "that app isn't yours; only its owner or the admin can change it; tell the user the app with slug app-1 " +
		"belongs to someone else, so only its owner or Humhive's admin can remove it; nothing was removed, so don't retry"
	assert.True(t, res.IsError, "remove_app, want a tool error")
	assert.Equal(t, want, text, "remove_app")
	apps, _ := store.Apps(t.Context())
	assert.Len(t, apps, 1, "apps, want app-1 still there")
}

func TestRemoveAppBeforeJoiningTheTailnet(t *testing.T) {
	store := &fake.StoreAPI{NotJoined: true}
	cs := connect(t, store)
	store.Deploy(t.Context(), []byte("one"), "")

	text := removeApp1(t, cs)

	assert.Equal(t, `Removed "App 1" (slug app-1). It's gone from Humhive and its link no longer opens.`, text, "want no store page")
}

func TestDeployAppErrorsSayWhatToFix(t *testing.T) {
	dir := t.TempDir()
	notADir := writeFile(t, "<title>x</title>")
	big := filepath.Join(dir, "big.html")
	require.NoError(t, os.WriteFile(big, make([]byte, mcpserver.MaxFileSize+1), 0o600))
	dirHTML := filepath.Join(dir, "folder.html")
	fifo := filepath.Join(dir, "fifo.html")
	require.NoError(t, os.Mkdir(dirHTML, 0o700))
	require.NoError(t, syscall.Mkfifo(fifo, 0o600))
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

		assert.True(t, res.IsError, "%s: want a tool error", tt.name)
		assert.Contains(t, text, tt.want, tt.name)
	}
	assert.Empty(t, store.Deployed)
}

func TestDeployAppTakesHTMFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "APP.HTM")
	require.NoError(t, os.WriteFile(path, []byte("<title>x</title>"), 0o600))
	cs := connect(t, &fake.StoreAPI{})

	res, text := call(t, cs, "deploy_app", map[string]any{"path": path})
	assert.False(t, res.IsError, "deploy_app on a .HTM file = %q, want it deployed", text)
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

		assert.True(t, res.IsError, "%s: want the store's error as a tool error", tool.name)
		assert.Equal(t, "the HTML has no <title>", text, tool.name)
	}
}

func TestListApps(t *testing.T) {
	store := &fake.StoreAPI{}
	cs := connect(t, store)

	res, text := call(t, cs, "list_apps", nil)
	assert.False(t, res.IsError, text)
	assert.Equal(t, "Humhive has no apps yet.", text, "list_apps on an empty store")

	store.Deploy(t.Context(), []byte("one"), "")
	store.Deploy(t.Context(), []byte("two"), "")
	res, text = call(t, cs, "list_apps", map[string]any{})

	want := "Humhive has 2 app(s), oldest first:\n" +
		`- "App 1" (slug app-1): https://humhive.tail-test.ts.net:8400/` + "\n" +
		`- "App 2" (slug app-2): https://humhive.tail-test.ts.net:8401/` + "\n" +
		"The store page lists every app with a QR code to scan: https://humhive.tail-test.ts.net/"
	assert.False(t, res.IsError, text)
	assert.Equal(t, want, text)
}

func TestListAppsBeforeJoiningTheTailnet(t *testing.T) {
	store := &fake.StoreAPI{NotJoined: true}
	cs := connect(t, store)
	store.Deploy(t.Context(), []byte("one"), "")

	res, text := call(t, cs, "list_apps", nil)

	want := "Humhive has 1 app(s), oldest first:\n" +
		`- "App 1" (slug app-1): no link yet` + "\n" +
		"Humhive isn't serving on the user's tailnet yet"
	assert.False(t, res.IsError, text)
	assert.True(t, strings.HasPrefix(text, want), "list_apps = %q, want it to start %q", text, want)
	assert.Contains(t, text, "log in to Tailscale")
	assert.Contains(t, text, "open the store page, http://store.test:4747: ")
}

func TestServeOverPipesUntilInputEnds(t *testing.T) {
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()
	done := make(chan error, 1)
	store := &fake.StoreAPI{NotJoined: true}
	go func() { done <- mcpserver.Serve(t.Context(), store, "http://localhost:9999", serverIn, serverOut) }()

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(),
		&mcp.IOTransport{Reader: clientIn, Writer: clientOut}, nil)
	require.NoError(t, err)
	_, text := call(t, cs, "list_apps", nil)
	assert.Equal(t, "Humhive has no apps yet.", text)
	// Before the store joins the tailnet, the reply gives the store page it
	// was started with.
	store.Deploy(t.Context(), []byte("one"), "")
	_, text = call(t, cs, "list_apps", nil)
	assert.Contains(t, text, "open the store page, http://localhost:9999: ")
	cs.Close()

	select {
	case err := <-done:
		assert.NoError(t, err, "Serve after the input ended")
	case <-time.After(10 * time.Second):
		require.Fail(t, "Serve didn't stop when its input ended")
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
		assert.ErrorIs(t, err, context.Canceled, "Serve after cancel")
	case <-time.After(10 * time.Second):
		require.Fail(t, "Serve didn't stop when cancelled")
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

	assert.Contains(t, deployed, "https://humhive.tail-test.ts.net:8400/")
	assert.NotContains(t, deployed, "store page")
	assert.False(t, listRes.IsError, "list_apps = %q, want no tool error", listed)
	assert.Equal(t, "Humhive has 1 app(s), oldest first:\n"+
		`- "App 1" (slug app-1): https://humhive.tail-test.ts.net:8400/`, listed)
	assert.False(t, removeRes.IsError, "remove_app = %q, want no tool error", removed)
	assert.Equal(t, `Removed "App 1" (slug app-1). It's gone from Humhive and its link no longer opens.`, removed)
}
