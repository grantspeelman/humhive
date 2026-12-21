package core

import (
	"context"
	"time"
)

// Store keeps the apps. The real one is SQLite (internal/sqlite), with an
// in-memory mode for tests.
type Store interface {
	// Add saves a new app, with its sharing. It returns ErrSlugTaken, and
	// saves nothing, when another app already has the slug.
	Add(ctx context.Context, app App) error
	// List returns every app, oldest first, without their HTML. Who may
	// see which is the Service's to decide.
	List(ctx context.Context) ([]App, error)
	// Get returns the app with the slug, HTML included, or ErrNotFound.
	Get(ctx context.Context, slug string) (App, error)
	// Replace gives the app with app.Slug app's name and HTML, keeping the
	// version it replaces, with the time it was replaced (at), for a later
	// restore (D30), its owner and its sharing. It does so only if
	// by.MayChange the app's owner, checked in the same step as the change,
	// so nothing can change hands in between. It returns the app as now
	// stored, or ErrNotFound for an unknown slug, or ErrNotYours, and
	// changes nothing.
	Replace(ctx context.Context, app App, at time.Time, by Me) (App, error)
	// Remove deletes the app with the slug and every version kept of it
	// (D32), if by.MayChange its owner (checked in the same step), and
	// returns it without its HTML. It returns ErrNotFound for an unknown
	// slug, or ErrNotYours, and changes nothing.
	Remove(ctx context.Context, slug string, by Me) (App, error)
	// Share shares the app with the slug as sharing (JustMe or Family), if
	// by.MayChange its owner, checked in the same step as the change, as in
	// Replace. It returns the app as now stored, without its HTML, or
	// ErrNotFound for an unknown slug, or ErrNotYours, and changes nothing.
	Share(ctx context.Context, slug string, sharing Sharing, by Me) (App, error)
	// Admin returns the store's admin: the login that first joined the
	// store to the tailnet, or an empty Person until one has (D9).
	Admin(ctx context.Context) (Person, error)
	// RecordAdmin records p as the admin unless there already is one (the
	// admin never changes), then gives every app without an owner to the
	// admin, in one step. An empty p records no one. It returns the admin
	// as recorded.
	RecordAdmin(ctx context.Context, p Person) (Person, error)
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

// Who is calling (the identity port) comes with each request instead of
// through a method: the adapter that takes the request puts the Caller in
// its context with WithCaller. The loopback listener's is internal/web's
// Loopback; on the tailnet it's the node, through Tailscale's WhoIs
// (internal/tailnet), and the fakes' (internal/fake) in tests. The node also
// reports who it joined the tailnet as, each time it comes up, through
// Service.Joined.
