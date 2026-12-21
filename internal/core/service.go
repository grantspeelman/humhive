package core

import (
	"context"
	"errors"
	"slices"
)

// Service is what the store does, for every client (GraphQL today).
type Service struct {
	store   Store
	clock   Clock
	ids     IDs
	tailnet Tailnet
}

// NewService returns a Service using the given ports.
func NewService(store Store, clock Clock, ids IDs, tailnet Tailnet) *Service {
	return &Service{store: store, clock: clock, ids: ids, tailnet: tailnet}
}

// Deploy adds a new app from its HTML, owned by the caller in ctx (a
// caller on the laptop deploys as the admin); a caller the store can't tell
// gets ErrUnidentified. The name is the HTML's <title> (ErrNoTitle without
// one) and the slug comes from the name, made unique with a -2, -3, ...
// suffix. A new app is Just me (the family plan's D10) until its owner
// shares it. The HTML is stored as uploaded; Page adds the Home Screen tags
// when it's served (D4).
func (s *Service) Deploy(ctx context.Context, doc []byte) (App, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return App{}, err
	}
	name := title(doc)
	if name == "" {
		return App{}, ErrNoTitle
	}
	app := App{ID: s.ids.NewID(), Name: name, HTML: doc, CreatedAt: s.clock.Now(), Owner: owner, Sharing: JustMe}
	base := slugify(name)
	for n := 1; ; n++ {
		app.Slug = candidate(base, n)
		err := s.store.Add(ctx, app)
		if err == nil {
			return app, nil
		}
		if !errors.Is(err, ErrSlugTaken) {
			return App{}, err
		}
	}
}

// Update replaces the HTML of the app with the slug, which keeps its slug,
// its link, its owner and its place in the list (D12). Only the app's owner
// or the admin may update it (the family plan's D5); anyone else gets
// ErrNotYours, and a caller the store can't tell ErrUnidentified. Its name
// becomes the new HTML's <title> (ErrNoTitle without one), and the version
// it replaces is kept for a later restore (D30). An unknown slug is
// ErrNoAppToUpdate. The checks go in that order: who's calling, the title,
// then the slug, then the owner, since an app that isn't there has no owner
// to check.
func (s *Service) Update(ctx context.Context, slug string, doc []byte) (App, error) {
	by, err := s.Me(ctx)
	if err != nil {
		return App{}, err
	}
	name := title(doc)
	if name == "" {
		return App{}, ErrNoTitle
	}
	app, err := s.store.Replace(ctx, App{Slug: slug, Name: name, HTML: doc}, s.clock.Now(), by)
	if errors.Is(err, ErrNotFound) {
		return App{}, ErrNoAppToUpdate
	}
	return app, err
}

// Remove removes the app with the slug, and the versions kept of it (D32),
// so it's gone from the list and its link no longer opens. It returns the
// removed app, without its HTML. As with Update, only the app's owner or the
// admin may remove it: a caller the store can't tell gets ErrUnidentified,
// an unknown slug ErrNotFound, and anyone else ErrNotYours.
func (s *Service) Remove(ctx context.Context, slug string) (App, error) {
	by, err := s.Me(ctx)
	if err != nil {
		return App{}, err
	}
	return s.store.Remove(ctx, slug, by)
}

// Share shares the app with the slug with sharing: Family, so everyone on
// the tailnet may open it, or JustMe, so only its owner and the admin may.
// It returns the app, without its HTML. Only the app's owner or the admin
// may change who it's shared with (the family plan's D5): a caller the store
// can't tell gets ErrUnidentified, a sharing other than those two
// ErrNoSuchSharing, an unknown slug ErrNotFound, and anyone else
// ErrNotYours, and nothing changes.
func (s *Service) Share(ctx context.Context, slug string, sharing Sharing) (App, error) {
	by, err := s.Me(ctx)
	if err != nil {
		return App{}, err
	}
	if sharing != JustMe && sharing != Family {
		return App{}, ErrNoSuchSharing
	}
	return s.store.Share(ctx, slug, sharing, by)
}

// Apps lists the apps the caller in ctx may open (Me.MayOpen), oldest
// first, without their HTML: their own, those shared with the family, and,
// for the admin, every app. A caller the store can't tell gets
// ErrUnidentified.
func (s *Service) Apps(ctx context.Context) ([]App, error) {
	me, err := s.Me(ctx)
	if err != nil {
		return nil, err
	}
	apps, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(apps, func(app App) bool { return !me.MayOpen(app) }), nil
}

// App returns the app with the slug, if the caller in ctx may open it. Its
// HTML is as uploaded, without the injected Home Screen tags, for clients
// that need the original. It returns ErrUnidentified for a caller the store
// can't tell, ErrNotFound for an unknown slug, and ErrNotShared for an app
// the caller may not open.
func (s *Service) App(ctx context.Context, slug string) (App, error) {
	me, err := s.Me(ctx)
	if err != nil {
		return App{}, err
	}
	app, err := s.store.Get(ctx, slug)
	if err != nil {
		return App{}, err
	}
	if !me.MayOpen(app) {
		return App{}, ErrNotShared
	}
	return app, nil
}

// Page returns the page of the app with the slug, as served: its HTML with
// links to its web manifest and icon, so it can be added to a phone's Home
// Screen (D4). Like App, it returns ErrNotFound for an unknown slug and
// ErrNotShared for an app the caller in ctx may not open.
func (s *Service) Page(ctx context.Context, slug string) ([]byte, error) {
	app, err := s.App(ctx, slug)
	if err != nil {
		return nil, err
	}
	return injectHomeScreenTags(app.HTML), nil
}

// Manifest returns the web manifest of the app with the slug, as JSON, with
// App's errors.
func (s *Service) Manifest(ctx context.Context, slug string) ([]byte, error) {
	app, err := s.App(ctx, slug)
	if err != nil {
		return nil, err
	}
	return appManifest(app), nil
}

// Icon returns the icon of the app with the slug, as a size×size PNG. It
// returns ErrNoIconSize for a size other than 192 or 512, and otherwise
// App's errors.
func (s *Service) Icon(ctx context.Context, slug string, size int) ([]byte, error) {
	if !slices.Contains(iconSizes, size) {
		return nil, ErrNoIconSize
	}
	app, err := s.App(ctx, slug)
	if err != nil {
		return nil, err
	}
	return icon(app.Slug, size), nil
}

// Domain returns the store's name on the tailnet, like
// humhive.tail1234.ts.net, or "" until the store has joined it.
func (s *Service) Domain() string {
	return s.tailnet.Domain()
}

// LoginLink returns the link the owner opens to log in to Tailscale, while
// the store waits for that login to join the tailnet, or "" when it isn't
// waiting for one (D39).
func (s *Service) LoginLink() string {
	return s.tailnet.LoginLink()
}

// Link returns where the app with the slug opens: on the tailnet, at
// https://<domain>/apps/<slug>/ (ADR 0013). Until the store has joined the
// tailnet there's no link to give, so it returns "". It doesn't check that
// the app exists.
func (s *Service) Link(slug string) string {
	domain := s.tailnet.Domain()
	if domain == "" {
		return ""
	}
	return "https://" + domain + "/apps/" + slug + "/"
}
