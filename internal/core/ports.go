package core

import (
	"context"
	"time"
)

// Store keeps the apps. The real one is SQLite (internal/sqlite), with an
// in-memory mode for tests.
type Store interface {
	// Add saves a new app. It returns ErrSlugTaken, and saves nothing, when
	// another app already has the slug.
	Add(ctx context.Context, app App) error
	// List returns every app, oldest first, without their HTML.
	List(ctx context.Context) ([]App, error)
	// Get returns the app with the slug, HTML included, or ErrNotFound.
	Get(ctx context.Context, slug string) (App, error)
	// Replace gives the app with app.Slug app's name and HTML, keeping the
	// version it replaces, with the time it was replaced (at), for a later
	// restore (D30). It returns the app as now stored, or ErrNotFound and
	// changes nothing.
	Replace(ctx context.Context, app App, at time.Time) (App, error)
	// Remove deletes the app with the slug and every version kept of it
	// (D32), and returns it without its HTML, or ErrNotFound.
	Remove(ctx context.Context, slug string) (App, error)
}

// Clock tells the time. The real one is internal/system; the fake is
// internal/fake.
type Clock interface {
	Now() time.Time
}

// IDs makes new, unique app IDs. The real one is internal/system; the fake
// is internal/fake.
type IDs interface {
	NewID() string
}

// Tailnet is the store's node on the owner's tailnet, which the apps' links
// lead to (ADR 0013). The real one is internal/tailnet (tsnet); the fake is
// internal/fake.
type Tailnet interface {
	// Domain returns the store's name on the tailnet, like
	// humhive.tail1234.ts.net, or "" until the store has joined it (the
	// owner hasn't logged in to Tailscale yet, or it's still starting).
	Domain() string
	// LoginLink returns the link the owner opens to log in to Tailscale and
	// put the store on their tailnet, while the store is first joining it and
	// waits for that login, or "" when it isn't waiting for one (it has
	// joined, or is still starting).
	LoginLink() string
}
