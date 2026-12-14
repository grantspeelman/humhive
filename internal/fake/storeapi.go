package fake

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/mcpserver"
)

// StoreAPI is the fake mcpserver.Store, the store as `humhive mcp` sees it.
// Each new app is named "App 1", "App 2", ... with the slug app-1, app-2,
// ... at https://humhive.tail-test.ts.net/apps/<slug>/ (TailnetDomain); the
// numbers count every app ever added, so a removed app's slug isn't given
// again. An update keeps the app's slug and name (the fake reads no
// <title>) and its earlier versions, like the real store (D30). An unknown
// slug is core.ErrNoAppToUpdate for an update and core.ErrNotFound for a
// removal, the errors the real store gives. While Err is set, every call
// fails with it. The zero value is an empty store that has joined the
// tailnet.
type StoreAPI struct {
	mu sync.Mutex
	// Err, when set, is what every call returns.
	Err error
	// NotJoined, when set, makes the store one that hasn't joined the
	// tailnet yet, so its apps have no link.
	NotJoined bool
	// Deployed holds each deployed HTML file, updates included, in order.
	Deployed [][]byte
	apps     []storedApp
	added    int
}

// storedApp is an app in the fake, with every version of its HTML.
type storedApp struct {
	app      mcpserver.App
	versions [][]byte
}

var _ mcpserver.Store = (*StoreAPI)(nil)

// Deploy adds an app for html, or updates the app with the slug, or
// returns Err.
func (s *StoreAPI) Deploy(_ context.Context, html []byte, slug string) (mcpserver.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return mcpserver.App{}, s.Err
	}
	if slug != "" {
		i := s.find(slug)
		if i < 0 {
			return mcpserver.App{}, core.ErrNoAppToUpdate
		}
		s.Deployed = append(s.Deployed, html)
		s.apps[i].versions = append(s.apps[i].versions, html)
		return s.linked(s.apps[i].app), nil
	}
	s.Deployed = append(s.Deployed, html)
	s.added++
	app := mcpserver.App{
		Slug: fmt.Sprintf("app-%d", s.added),
		Name: fmt.Sprintf("App %d", s.added),
	}
	s.apps = append(s.apps, storedApp{app: app, versions: [][]byte{html}})
	return s.linked(app), nil
}

// Apps lists the apps, oldest first, or returns Err.
func (s *StoreAPI) Apps(context.Context) ([]mcpserver.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	apps := make([]mcpserver.App, len(s.apps))
	for i, stored := range s.apps {
		apps[i] = s.linked(stored.app)
	}
	return apps, nil
}

// Remove removes the app with the slug, and its versions, or returns Err.
func (s *StoreAPI) Remove(_ context.Context, slug string) (mcpserver.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return mcpserver.App{}, s.Err
	}
	i := s.find(slug)
	if i < 0 {
		return mcpserver.App{}, core.ErrNotFound
	}
	app := s.apps[i].app
	s.apps = slices.Delete(s.apps, i, i+1)
	return s.linked(app), nil
}

// Versions returns every HTML file deployed as the app with the slug,
// oldest first (the last is the one it has now), or nil for an unknown
// slug.
func (s *StoreAPI) Versions(slug string) [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.find(slug)
	if i < 0 {
		return nil
	}
	return slices.Clone(s.apps[i].versions)
}

// find returns the index of the app with the slug, or -1.
func (s *StoreAPI) find(slug string) int {
	return slices.IndexFunc(s.apps, func(stored storedApp) bool { return stored.app.Slug == slug })
}

// linked returns app with its link, or without one while the store hasn't
// joined the tailnet.
func (s *StoreAPI) linked(app mcpserver.App) mcpserver.App {
	if !s.NotJoined {
		app.Link = "https://" + TailnetDomain + "/apps/" + app.Slug + "/"
	}
	return app
}
