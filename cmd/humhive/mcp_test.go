package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
	"github.com/grantspeelman/humhive/internal/web"
)

// runMain is set in the environment of a copy of this test binary that
// should run main (as the humhive command) instead of the tests.
const runMain = "HUMHIVE_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMain) == "1" {
		// os.Args are the command's, as for the real binary.
		main()
		return
	}
	os.Exit(m.Run())
}

// TestClaudeCodeDeploysThroughHumhiveMCP starts `humhive mcp` as its own
// process, the way Claude Code does once `humhive install` has registered
// it, and talks MCP to it over the process's stdin and stdout.
func TestClaudeCodeDeploysThroughHumhiveMCP(t *testing.T) {
	db, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := core.NewService(db, &fake.Clock{T: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)}, &fake.IDs{},
		fake.NewTailnet(fake.TailnetDomain))
	store := httptest.NewServer(web.Loopback(web.NewHandler(service)))
	defer store.Close()

	cmd := exec.Command(os.Args[0], "mcp")
	cmd.Env = append(os.Environ(), runMain+"=1", "HUMHIVE_URL="+store.URL)
	cmd.Stderr = os.Stderr
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "claude-code"}, nil).Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	path := filepath.Join(t.TempDir(), "todo.html")
	if err := os.WriteFile(path, []byte("<title>Todo list</title><p>hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed := filepath.Join(t.TempDir(), "chores.html")
	if err := os.WriteFile(changed, []byte("<title>Chores</title><p>hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	note := "The user can't see this tool output, only your answer, so your answer must include the message for the user " +
		"below exactly as it is. Copy it whole, from its first line to its last, with the QR code in its code block. " +
		"Don't redraw, shorten or summarise the QR code. " +
		"Paste it as Markdown, not inside a code block of its own, and don't include this note.\n"
	for _, step := range []struct {
		tool    string
		args    map[string]any
		want    string
		isError bool
	}{
		// deploy_app's reply is a note for the assistant, then the message
		// for the user, which starts with the link and ends with the store
		// page.
		{"deploy_app", map[string]any{"path": path}, `Deployed "Todo list" (slug todo-list). ` + note +
			`**Todo list** is on Humhive. Open it on your laptop or phone: https://humhive.tail-test.ts.net/apps/todo-list/` + "\n\n" +
			"Scan this QR code with your phone to open it there:\n\n```\n", false},
		{"list_apps", nil, `- "Todo list" (slug todo-list): https://humhive.tail-test.ts.net/apps/todo-list/` +
			"\nThe store page lists every app with a QR code to scan: https://humhive.tail-test.ts.net/", false},
		{"deploy_app", map[string]any{"path": changed, "slug": "todo-list"}, `Updated "Chores" (slug todo-list). ` + note +
			`**Chores** is updated, at the same link: https://humhive.tail-test.ts.net/apps/todo-list/` + "\n\n" +
			"Scan this QR code with your phone to open it there:\n\n```\n", false},
		{"remove_app", map[string]any{"slug": "todo-list"},
			`Removed "Chores" (slug todo-list). It's gone from Humhive and its link no longer opens. ` +
				`The store page, https://humhive.tail-test.ts.net/, lists the apps left.`, false},
		{"list_apps", nil, "Humhive has no apps yet.", false},
		// The removed app's slug is unknown now: the errors say how to find
		// the right one.
		{"deploy_app", map[string]any{"path": changed, "slug": "todo-list"},
			"the Humhive store said: no app with that slug; omit slug to create one; if you meant to update an app, " +
				"call list_apps for its slug; leave the slug out only when the user wants a new app", true},
		{"remove_app", map[string]any{"slug": "todo-list"},
			"the Humhive store said: no app with that slug; call list_apps for the slugs of the apps in Humhive", true},
	} {
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: step.tool, Arguments: step.args})
		if err != nil {
			t.Fatalf("%s: %v", step.tool, err)
		}
		var blocks []string
		for _, c := range res.Content {
			blocks = append(blocks, c.(*mcp.TextContent).Text)
		}
		if text := strings.Join(blocks, "\n"); res.IsError != step.isError || !strings.Contains(text, step.want) {
			t.Errorf("%s = %q (error %v), want %q (error %v)", step.tool, text, res.IsError, step.want, step.isError)
		}
	}
}
