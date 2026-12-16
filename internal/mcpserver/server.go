// Package mcpserver is `humhive mcp`: the MCP server an assistant like
// Claude Code starts over stdio, with the tools deploy_app, list_apps and
// remove_app. It is an adapter only: it reaches the store through the Store
// port, whose real adapter is a GraphQL client of the running store, never
// the core or the database directly.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/grantspeelman/humhive/internal/qrcode"
)

// MaxFileSize caps the HTML file deploy_app uploads. It stays under the
// store's own upload limit (10 MiB for the whole request).
const MaxFileSize = 8 << 20

// Version is the version the server reports to its clients. Humhive has no
// releases yet.
const Version = "0.0.0-dev"

// Instructions tell the assistant how to build an app Humhive can host, and
// how to deploy it.
const Instructions = `Humhive hosts the apps you build for the user, at links they can open.

To make an app:
1. Build it as one self-contained HTML file: all CSS and JavaScript inline, and no requests to other sites (no CDNs, web fonts, remote images or APIs).
2. Give it a <title>. It becomes the app's name and its address.
3. Keep the app's data in localStorage.
4. Write the file to disk, then call deploy_app with the file's absolute path.
5. Give the user the link from the reply. It's on the user's tailnet, so it opens on their laptop and their phone. Called without a slug, deploy_app always adds a new app with its own link; leave the slug out only when the user wants a new app.
6. When deploy_app's reply has a link, it also has a QR code of it, for the user's phone. Tool output is usually collapsed, so the user may not see it: copy the QR code into your answer exactly as it is, in a code block, next to the link. Only deploy_app replies have a QR code; never draw one yourself. For apps from list_apps, give the link.
7. Once Humhive is on the user's tailnet, replies also give the store page's address. Tell the user it: the store page lists every app with a QR code to scan with their phone, so they can open apps there even if they can't see the QR code here.

If deploy_app returns an error, fix what it says and call it again.

To change an app that's already in Humhive, update it: write the whole new HTML file, then call deploy_app with its path and the app's slug. You get the slug from the deploy reply or from list_apps. The app keeps its link, so the user's Home Screen icon and the app's data keep working; its name follows the new <title>. If deploy_app says there's no app with that slug, call list_apps to find the right slug and try again; don't drop the slug, which would add a second app instead of updating this one.

To remove an app, call remove_app with its slug, only when the user asks for that. Its link then stops working. If there's no app with that slug, call list_apps for the right one.

Until Humhive has joined the user's tailnet, apps have no link yet: the reply says so. Ask the user to log in to Tailscale with the link ` + "`humhive serve`" + ` printed, then call list_apps for the links.

list_apps lists the apps already in Humhive, with their slugs and links.`

const deployDescription = `Deploys an app to Humhive from the HTML file at path, and replies with the app's slug, name and link, ` +
	`and, when there's a link, a QR code of it for the user's phone and the store page's address. ` +
	`The file must be one self-contained HTML file (inline CSS and JavaScript, no outside requests) with a <title>, ` +
	`which names the app and its address. Without a slug, each call adds a new app with a new link. ` +
	`With the slug of an app in Humhive (from a deploy reply or list_apps), it updates that app, which keeps its link; ` +
	`its name follows the new <title>. Give the user the link and, when there's one, ` +
	`the QR code copied exactly as it is into a code block: tool output is usually collapsed, so the user may not see it.`

const listDescription = `Lists the apps in Humhive, oldest first, with their slugs, names and links, and the store page's address.`

const removeDescription = `Removes the app with the slug from Humhive, with its earlier versions: its link stops working ` +
	`and it can't be brought back. Only call it when the user asks for the app to be removed. ` +
	`Once Humhive is on the user's tailnet, the reply also gives the store page's address.`

// DeployInput is deploy_app's arguments.
type DeployInput struct {
	Path string `json:"path" jsonschema:"the absolute path of the app's HTML file, which you wrote to disk"`
	Slug string `json:"slug,omitempty" jsonschema:"to update an app already in Humhive, its slug, from a deploy reply or list_apps; leave it out to add a new app"`
}

// RemoveInput is remove_app's arguments.
type RemoveInput struct {
	Slug string `json:"slug" jsonschema:"the slug of the app to remove, from list_apps or a deploy reply"`
}

// AppList is list_apps' structured result.
type AppList struct {
	Apps []App `json:"apps" jsonschema:"every app, oldest first"`
}

// New returns the MCP server, with its tools calling store.
func New(store Store) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "humhive", Version: Version}, &mcp.ServerOptions{Instructions: Instructions})
	no, yes := false, true
	mcp.AddTool(server, &mcp.Tool{
		Name:        "deploy_app",
		Description: deployDescription,
		Annotations: &mcp.ToolAnnotations{Title: "Deploy an app", DestructiveHint: &no, OpenWorldHint: &no},
	}, deployApp(store))
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_apps",
		Description: listDescription,
		Annotations: &mcp.ToolAnnotations{Title: "List the apps", ReadOnlyHint: true, OpenWorldHint: &no},
	}, listApps(store))
	mcp.AddTool(server, &mcp.Tool{
		Name:        "remove_app",
		Description: removeDescription,
		// Removing an app twice leaves the store as removing it once does.
		Annotations: &mcp.ToolAnnotations{Title: "Remove an app", DestructiveHint: &yes, IdempotentHint: true, OpenWorldHint: &no},
	}, removeApp(store))
	return server
}

// Serve runs the MCP server over in and out (stdin and stdout for `humhive
// mcp`) until in ends or ctx is cancelled.
func Serve(ctx context.Context, store Store, in io.Reader, out io.Writer) error {
	return New(store).Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(in), Writer: nopCloser{out}})
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

func deployApp(store Store) mcp.ToolHandlerFor[DeployInput, App] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in DeployInput) (*mcp.CallToolResult, App, error) {
		html, err := readApp(in.Path)
		if err != nil {
			return nil, App{}, err
		}
		app, err := store.Deploy(ctx, html, in.Slug)
		if errors.Is(err, ErrNoAppToUpdate) {
			return nil, App{}, fmt.Errorf("%w; if you meant to update an app, call list_apps for its slug; "+
				"leave the slug out only when the user wants a new app", err)
		}
		if err != nil {
			return nil, App{}, err
		}
		done, opens := "Deployed", "It opens"
		if in.Slug != "" {
			done, opens = "Updated", "It still opens"
		}
		if app.Link == "" {
			text := fmt.Sprintf("%s %q (slug %s), but it has no link yet: %s", done, app.Name, app.Slug, notJoined)
			return textResult(text), app, nil
		}
		text := fmt.Sprintf("%s %q (slug %s). %s at %s on the user's tailnet. ", done, app.Name, app.Slug, opens, app.Link) +
			storePageNote(app.Link, "The store page, %s, lists every app with a QR code for the phone. ") +
			"Here's a QR code of the link, to open it on their phone:"
		return withQRCode(text, app.Link), app, nil
	}
}

func removeApp(store Store) mcp.ToolHandlerFor[RemoveInput, App] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in RemoveInput) (*mcp.CallToolResult, App, error) {
		app, err := store.Remove(ctx, in.Slug)
		if errors.Is(err, ErrNoSuchApp) {
			return nil, App{}, fmt.Errorf("%w; call list_apps for the slugs of the apps in Humhive, then remove_app with the right one", err)
		}
		if err != nil {
			return nil, App{}, err
		}
		text := fmt.Sprintf("Removed %q (slug %s). It's gone from Humhive and its link no longer opens.", app.Name, app.Slug) +
			storePageNote(app.Link, " The store page, %s, lists the apps left.")
		return textResult(text), app, nil
	}
}

// notJoined tells the assistant what to do when the store hasn't joined the
// tailnet yet, so its apps have no links.
const notJoined = "Humhive hasn't joined the user's tailnet yet. Ask the user to log in to Tailscale with the link " +
	"`humhive serve` printed (restart it to see the link again), then call list_apps for the app's link."

func listApps(store Store) mcp.ToolHandlerFor[struct{}, AppList] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, AppList, error) {
		apps, err := store.Apps(ctx)
		if err != nil {
			return nil, AppList{}, err
		}
		if len(apps) == 0 {
			return textResult("Humhive has no apps yet."), AppList{Apps: []App{}}, nil
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Humhive has %d app(s), oldest first:", len(apps))
		linked := true
		for _, app := range apps {
			link := app.Link
			if link == "" {
				link, linked = "no link yet", false
			}
			fmt.Fprintf(&b, "\n- %q (slug %s): %s", app.Name, app.Slug, link)
		}
		if !linked {
			b.WriteString("\n" + notJoined)
		} else {
			b.WriteString(storePageNote(apps[0].Link, "\nThe store page, %s, lists them all with a QR code for the phone."))
		}
		return textResult(b.String()), AppList{Apps: apps}, nil
	}
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// withQRCode returns a result with text and then, as a second text block, a
// QR code of link drawn for the terminal. A link too long for a QR code
// (thousands of characters, which a store's links never are) gets none.
func withQRCode(text, link string) *mcp.CallToolResult {
	result := textResult(text)
	code, err := qrcode.Terminal(link)
	if err != nil {
		return result
	}
	result.Content = append(result.Content, &mcp.TextContent{Text: code})
	return result
}

// openFile opens a file for reading; tests swap it to make opening or
// reading fail, which a regular file the test can stat rarely does. Tests
// that swap it must not run in parallel.
var openFile = func(path string) (io.ReadCloser, error) { return os.Open(path) }

// readApp reads the HTML file at path, with errors that tell the assistant
// what to fix. It only reads regular .html or .htm files, so a FIFO or a
// device can't block it.
func readApp(path string) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("path %q isn't absolute: call deploy_app with the absolute path of the HTML file you wrote", path)
	}
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".html" && ext != ".htm" {
		return nil, fmt.Errorf("%s isn't an .html file: save the app as one .html file and call deploy_app with its path", path)
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("there's no file at %s: write the app's HTML file to disk first, then call deploy_app with its path", path)
	}
	if err != nil {
		return nil, fmt.Errorf("can't read %s (%v): save the app as one .html file and call deploy_app with its path", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s isn't a regular file: save the app as one .html file and call deploy_app with its path", path)
	}
	if info.Size() > MaxFileSize {
		return nil, tooBig(path)
	}
	f, err := openFile(path)
	if err != nil {
		return nil, fmt.Errorf("can't open %s (%v): save the app as one .html file and call deploy_app with its path", path, err)
	}
	defer f.Close()
	// The file may have grown since it was checked.
	html, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("can't read %s (%v): save the app as one .html file and call deploy_app with its path", path, err)
	}
	if len(html) > MaxFileSize {
		return nil, tooBig(path)
	}
	return html, nil
}

func tooBig(path string) error {
	return fmt.Errorf("%s is over Humhive's limit of %d MiB: make the app smaller "+
		"(for example, smaller or fewer inline images)", path, MaxFileSize>>20)
}
