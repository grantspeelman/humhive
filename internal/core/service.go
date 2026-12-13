package core

import (
	"context"
	"errors"
)

// Service is what the store does, for every client (GraphQL today).
type Service struct {
	store Store
	clock Clock
	ids   IDs
}

// NewService returns a Service using the given ports.
func NewService(store Store, clock Clock, ids IDs) *Service {
	return &Service{store: store, clock: clock, ids: ids}
}

// Deploy adds a new app from its HTML. The name is the HTML's <title>
// (ErrNoTitle without one) and the slug comes from the name, made unique
// with a -2, -3, ... suffix.
func (s *Service) Deploy(ctx context.Context, doc []byte) (App, error) {
	name := title(doc)
	if name == "" {
		return App{}, ErrNoTitle
	}
	app := App{ID: s.ids.NewID(), Name: name, HTML: doc, CreatedAt: s.clock.Now()}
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

// Apps lists every app, oldest first, without their HTML.
func (s *Service) Apps(ctx context.Context) ([]App, error) {
	return s.store.List(ctx)
}

// App returns the app with the slug, HTML included, or ErrNotFound.
func (s *Service) App(ctx context.Context, slug string) (App, error) {
	return s.store.Get(ctx, slug)
}
