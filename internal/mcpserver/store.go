package mcpserver

import (
	"context"
	"errors"
)

// ErrNoAppToUpdate is what Store.Deploy returns, wrapped, for an update of a
// slug no app has, so deploy_app can tell the assistant how to find the
// right one. Its message is the store's.
var ErrNoAppToUpdate = errors.New("no app with that slug; omit slug to create one")

// ErrNoSuchApp is what Store.Remove returns, wrapped, for a slug no app
// has, so remove_app can tell the assistant how to find the right one. Its
// message is the store's.
var ErrNoSuchApp = errors.New("no app with that slug")

// ErrNotYours is what Store.Deploy and Store.Remove return, wrapped, when
// the app with the slug belongs to someone else: only its owner or the
// store's admin may update or remove it, so deploy_app and remove_app can
// tell the assistant what to say. Its message is the store's.
var ErrNotYours = errors.New("that app isn't yours; only its owner or the admin can change it")

// Store is the Humhive store as the MCP server sees it. The real one is
// internal/storeclient, a GraphQL client of the running store (`humhive
// serve`); the fake is in internal/fake. Errors are shown to the assistant
// as they are, so they say what to do next.
type Store interface {
	// Deploy adds a new app from its HTML file or, given the slug of an app
	// in the store, updates that app, which keeps its slug and link (D12).
	// slug is "" for a new app. A slug no app has is an error wrapping
	// ErrNoAppToUpdate, and an app the caller may not change one wrapping
	// ErrNotYours.
	Deploy(ctx context.Context, html []byte, slug string) (App, error)
	// Apps lists the apps the caller may open, oldest first: every app,
	// since the MCP server calls the store as the admin, on its laptop.
	Apps(ctx context.Context) ([]App, error)
	// Remove removes the app with the slug, and returns it as it was. A
	// slug no app has is an error wrapping ErrNoSuchApp, and an app the
	// caller may not change one wrapping ErrNotYours.
	Remove(ctx context.Context, slug string) (App, error)
	// Domain returns the store's name on the tailnet, like
	// humhive.tail1234.ts.net, or "" until the store has joined it. The
	// store page is at its root.
	Domain(ctx context.Context) (string, error)
}

// App is an app as the store reports it.
type App struct {
	// Slug is the app's short name, unique in the store.
	Slug string `json:"slug"`
	// Name is the app's <title>.
	Name string `json:"name"`
	// Link is where the app opens, on the tailnet, or "" until the store has
	// joined it.
	Link string `json:"link"`
}
