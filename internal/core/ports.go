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
