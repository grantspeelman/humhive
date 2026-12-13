package mcpserver

import "context"

// Store is the Humhive store as the MCP server sees it. The real one is
// internal/storeclient, a GraphQL client of the running store (`humhive
// serve`); the fake is in internal/fake. Errors are shown to the assistant
// as they are, so they say what to do next.
type Store interface {
	// Deploy adds a new app from its HTML file.
	Deploy(ctx context.Context, html []byte) (App, error)
	// Apps lists every app, oldest first.
	Apps(ctx context.Context) ([]App, error)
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
