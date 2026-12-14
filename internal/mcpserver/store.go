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

// Store is the Humhive store as the MCP server sees it. The real one is
// internal/storeclient, a GraphQL client of the running store (`humhive
// serve`); the fake is in internal/fake. Errors are shown to the assistant
// as they are, so they say what to do next.
type Store interface {
	// Deploy adds a new app from its HTML file or, given the slug of an app
	// in the store, updates that app, which keeps its slug and link (D12).
	// slug is "" for a new app. A slug no app has is an error wrapping
	// ErrNoAppToUpdate.
	Deploy(ctx context.Context, html []byte, slug string) (App, error)
	// Apps lists every app, oldest first.
	Apps(ctx context.Context) ([]App, error)
	// Remove removes the app with the slug, and returns it as it was. A
	// slug no app has is an error wrapping ErrNoSuchApp.
	Remove(ctx context.Context, slug string) (App, error)
}

// App is an app as the store reports it.
type App struct {
	// Slug is the last part of the app's address, unique in the store.
	Slug string `json:"slug" jsonschema:"the app's short name in its address, unique in the store"`
	// Name is the app's <title>.
	Name string `json:"name" jsonschema:"the app's name, from its <title>"`
	// Link is where the app opens, on the tailnet, or "" until the store has
	// joined it.
	Link string `json:"link,omitempty" jsonschema:"where the app opens, on the user's tailnet; give it to the user. Missing until Humhive has joined the tailnet"`
}
