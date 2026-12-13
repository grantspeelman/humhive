// Package mcpserver is `humhive mcp`: the MCP server an assistant like
// Claude Code starts over stdio, with the tools deploy_app and list_apps. It
// is an adapter only: it reaches the store through the Store port, whose real
// adapter is a GraphQL client of the running store, never the core or the
// database directly.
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
5. Give the user the link from the reply.

If deploy_app returns an error, fix what it says and call it again. Each deploy makes a new app with its own link; give the user the new link.

list_apps lists the apps already in Humhive, with their links.`

const deployDescription = `Deploys an app to Humhive from the HTML file at path, and replies with the app's slug, name and link. ` +
	`The file must be one self-contained HTML file (inline CSS and JavaScript, no outside requests) with a <title>, ` +
	`which names the app and its address. Each call adds a new app. Give the user the link.`

const listDescription = `Lists the apps in Humhive, oldest first, with their slugs, names and links.`

// DeployInput is deploy_app's arguments.
type DeployInput struct {
	Path string `json:"path" jsonschema:"the absolute path of the app's HTML file, which you wrote to disk"`
}

// AppList is list_apps' structured result.
type AppList struct {
	Apps []App `json:"apps" jsonschema:"every app, oldest first"`
}

// New returns the MCP server, with its tools calling store.
func New(store Store) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "humhive", Version: Version}, &mcp.ServerOptions{Instructions: Instructions})
	no := false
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
		app, err := store.Deploy(ctx, html)
		if err != nil {
			return nil, App{}, err
		}
		text := fmt.Sprintf("Deployed %q (slug %s). It opens at %s", app.Name, app.Slug, app.Link)
		return textResult(text), app, nil
	}
}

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
		for _, app := range apps {
			fmt.Fprintf(&b, "\n- %q (slug %s): %s", app.Name, app.Slug, app.Link)
		}
		return textResult(b.String()), AppList{Apps: apps}, nil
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
