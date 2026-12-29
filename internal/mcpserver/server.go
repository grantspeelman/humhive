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
2. Give it a <title>. It becomes the app's name.
3. Keep the app's data in localStorage.
4. Write the file to disk, then call deploy_app with the file's absolute path. Called without a slug, deploy_app always adds a new app with its own link; leave the slug out only when the user wants a new app.
5. After every deploy_app call that gives a link, your answer must include the reply's message for the user exactly as given: the link, the QR code in its code block, and the store page's address. Paste it as Markdown, not inside a code block of its own, and leave out the note before it. The user can't see tool output, only your answer. Never redraw, shorten or summarise the QR code, and never draw one yourself.
6. list_apps and remove_app replies have no QR code. When they give the store page's address, pass it on to the user: the store page lists every app with a QR code to scan.

If deploy_app returns an error, fix what it says and call it again.

To change an app that's already in Humhive, update it: write the whole new HTML file, then call deploy_app with its path and the app's slug. You get the slug from the deploy reply or from list_apps. The app keeps its link, so the user's Home Screen icon and the app's data keep working; its name follows the new <title>. If deploy_app says there's no app with that slug, call list_apps to find the right slug and try again; don't drop the slug, which would add a second app instead of updating this one.

To remove an app, call remove_app with its slug, only when the user asks for that. Its link then stops working. If there's no app with that slug, call list_apps for the right one.

Until Humhive serves on the user's tailnet, apps have no link yet: the reply says so. Humhive first waits for the user to log in to Tailscale, then, if HTTPS certificates are off in their tailnet, for those to be turned on. Ask the user to open the store page (the reply gives its address): at the top it shows a "Log in to Tailscale" link while Humhive waits for the login, or a "Turn on HTTPS" link while it waits for HTTPS certificates. If the page shows neither link, check ` + "`journalctl --user -u humhive`" + `, the service log, which has the same link; if it's not there, ` + "`systemctl --user restart humhive`" + ` shows it again. Then call list_apps for the links.

list_apps lists the apps already in Humhive, with their slugs and links.`

const deployDescription = `Deploys an app to Humhive from the HTML file at path. ` +
	`The file must be one self-contained HTML file (inline CSS and JavaScript, no outside requests) with a <title>, ` +
	`which names the app. Without a slug, each call adds a new app with a new link. ` +
	`With the slug of an app in Humhive (from a deploy reply or list_apps), it updates that app, which keeps its link; ` +
	`its name follows the new <title>. The reply starts with a note for you, with the app's slug. ` +
	`When the app has a link, a message for the user follows, in Markdown: the link, a QR code of it in a code block, ` +
	`and the store page's address. Your answer must include that message exactly as given, ` +
	`pasted as Markdown, not inside a code block of its own, and without the note: ` +
	`the user can't see tool output, only your answer.`

const listDescription = `Lists the apps in Humhive, oldest first, with their slugs, names and links, and the store page's address. It has no QR codes.`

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

// New returns the MCP server, with its tools calling store.
//
// The tools reply with text only (ADR 0021,
// docs/adr/0021-mcp-tools-reply-with-text-only.md): their handlers' output
// type is any and they return nil for it, so the SDK gives them no output
// schema and their results no structuredContent. Claude Code hands the model
// only the structuredContent when a result has it, which would drop the text
// with the QR code and the store page's address.
//
// page is the store page's local address, the store `humhive mcp` calls,
// which the replies give while the store hasn't joined the tailnet.
func New(store Store, page string) *mcp.Server {
	noLink := notJoined(page)
	server := mcp.NewServer(&mcp.Implementation{Name: "humhive", Version: Version}, &mcp.ServerOptions{Instructions: Instructions})
	no, yes := false, true
	mcp.AddTool(server, &mcp.Tool{
		Name:        "deploy_app",
		Description: deployDescription,
		Annotations: &mcp.ToolAnnotations{Title: "Deploy an app", DestructiveHint: &no, OpenWorldHint: &no},
	}, deployApp(store, noLink))
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_apps",
		Description: listDescription,
		Annotations: &mcp.ToolAnnotations{Title: "List the apps", ReadOnlyHint: true, OpenWorldHint: &no},
	}, listApps(store, noLink))
	mcp.AddTool(server, &mcp.Tool{
		Name:        "remove_app",
		Description: removeDescription,
		// Removing an app twice leaves the store as removing it once does.
		Annotations: &mcp.ToolAnnotations{Title: "Remove an app", DestructiveHint: &yes, IdempotentHint: true, OpenWorldHint: &no},
	}, removeApp(store))
	return server
}

// Serve runs the MCP server over in and out (stdin and stdout for `humhive
// mcp`) until in ends or ctx is cancelled. page is as for New.
func Serve(ctx context.Context, store Store, page string, in io.Reader, out io.Writer) error {
	return New(store, page).Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(in), Writer: nopCloser{out}})
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

func deployApp(store Store, noLink string) mcp.ToolHandlerFor[DeployInput, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in DeployInput) (*mcp.CallToolResult, any, error) {
		html, err := readApp(in.Path)
		if err != nil {
			return nil, nil, err
		}
		app, err := store.Deploy(ctx, html, in.Slug)
		if errors.Is(err, ErrNoAppToUpdate) {
			return nil, nil, fmt.Errorf("%w; if you meant to update an app, call list_apps for its slug; "+
				"leave the slug out only when the user wants a new app", err)
		}
		if errors.Is(err, ErrNotYours) {
			return nil, nil, fmt.Errorf("%w; tell the user the app with slug %s belongs to someone else, so only its owner or "+
				"Humhive's admin can update it; nothing was changed, so don't retry; only if the user asks, deploy it "+
				"without the slug, as a separate copy of their own (the original app stays as it is)", err, in.Slug)
		}
		if err != nil {
			return nil, nil, err
		}
		return deployReply(ctx, store, app, in.Slug != "", noLink), nil, nil
	}
}

// deployReply is deploy_app's reply for app, which was just added, or updated
// when updated is true. With a link, it's two text blocks (ADR 0021): a note
// for the assistant saying to put the second into its answer as it is, since
// the user can't see tool output, then that message for the user, in
// Markdown, with the link, a QR code of it in a fenced code block, and the
// store page's address, which store gives. Without a link (D23), it's one
// block saying what to do (noLink). A link too long for a QR code
// (thousands of characters, which a store's links never are) gets no QR
// code.
func deployReply(ctx context.Context, store Store, app App, updated bool, noLink string) *mcp.CallToolResult {
	done, ready := "Deployed", "is on Humhive. Open it on your laptop or phone"
	if updated {
		done, ready = "Updated", "is updated, at the same link"
	}
	if app.Link == "" {
		return textResult(fmt.Sprintf("%s %q (slug %s), but it has no link yet: %s", done, app.Name, app.Slug, noLink))
	}
	var msg strings.Builder
	fmt.Fprintf(&msg, "**%s** %s: %s\n", markdownText(app.Name), ready, app.Link)
	keep := "Copy it whole, from its first line to its last."
	// The QR code is only spaces and half blocks, never a backtick, so the
	// fence can't end early.
	if code, err := qrcode.Terminal(app.Link); err == nil {
		fmt.Fprintf(&msg, "\nScan this QR code with your phone to open it there:\n\n```\n%s```\n", code)
		keep = "Copy it whole, from its first line to its last, with the QR code in its code block. " +
			"Don't redraw, shorten or summarise the QR code."
	}
	msg.WriteString(storePageNote(ctx, store, "\nThe store page lists every app with a QR code to scan: %s\n"))
	note := fmt.Sprintf("%s %q (slug %s). The user can't see this tool output, only your answer, "+
		"so your answer must include the message for the user below exactly as it is. %s "+
		"Paste it as Markdown, not inside a code block of its own, and don't include this note.", done, app.Name, app.Slug, keep)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: note}, &mcp.TextContent{Text: msg.String()}}}
}

func removeApp(store Store) mcp.ToolHandlerFor[RemoveInput, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in RemoveInput) (*mcp.CallToolResult, any, error) {
		app, err := store.Remove(ctx, in.Slug)
		if errors.Is(err, ErrNoSuchApp) {
			return nil, nil, fmt.Errorf("%w; call list_apps for the slugs of the apps in Humhive, then remove_app with the right one", err)
		}
		if errors.Is(err, ErrNotYours) {
			return nil, nil, fmt.Errorf("%w; tell the user the app with slug %s belongs to someone else, so only its owner or "+
				"Humhive's admin can remove it; nothing was removed, so don't retry", err, in.Slug)
		}
		if err != nil {
			return nil, nil, err
		}
		text := fmt.Sprintf("Removed %q (slug %s). It's gone from Humhive and its link no longer opens.", app.Name, app.Slug) +
			storePageNote(ctx, store, " The store page, %s, lists the apps left.")
		return textResult(text), nil, nil
	}
}

// markdownEscaper backslash-escapes the characters that would change how
// text renders in Markdown, so an app's name shows as it is.
var markdownEscaper = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", `*`, `\*`, `_`, `\_`, `[`, `\[`, `]`, `\]`, `<`, `\<`, `>`, `\>`, `~`, `\~`, `|`, `\|`)

// markdownText returns text with Markdown's special characters escaped.
func markdownText(text string) string { return markdownEscaper.Replace(text) }

// notJoined tells the assistant what to do when the store doesn't serve on
// the tailnet yet, so its apps have no links: it waits for the user's
// Tailscale login, or for HTTPS certificates to be turned on, and the store
// page at page, the store's local address, gives the link for whichever.
func notJoined(page string) string {
	return "Humhive isn't serving on the user's tailnet yet. It waits for the user to log in to Tailscale, or, " +
		"once it has joined, for HTTPS certificates to be turned on in their tailnet. Ask the user to open the store page, " +
		page + ": at the top it shows a \"Log in to Tailscale\" link while Humhive waits for the login, or a " +
		"\"Turn on HTTPS\" link while it waits for HTTPS certificates. If the page shows neither link, check " +
		"`journalctl --user -u humhive`, the service log, which has the same link; if it's not there, " +
		"`systemctl --user restart humhive` shows it again. Then call list_apps for the app's link."
}

func listApps(store Store, noLink string) mcp.ToolHandlerFor[struct{}, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		apps, err := store.Apps(ctx)
		if err != nil {
			return nil, nil, err
		}
		if len(apps) == 0 {
			return textResult("Humhive has no apps yet."), nil, nil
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
			b.WriteString("\n" + noLink)
		} else {
			b.WriteString(storePageNote(ctx, store, "\nThe store page lists every app with a QR code to scan: %s"))
		}
		return textResult(b.String()), nil, nil
	}
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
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
