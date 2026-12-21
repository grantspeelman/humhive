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
// Each new app is named "App <n>" with the slug app-<n>, where n is the
// lowest number no app in the store has: 1, 2, ... and, as in the real
// store, a removed app's slug is free again (D32). Each new app is at
// https://humhive.tail-test.ts.net:<port>/ (TailnetDomain), on the next port
// from 8400 (core.AppPorts) no app has had: as in the real store, a removed
// app's port is never given again. An update keeps the
// app's slug and name (the fake reads no <title>) and its earlier versions,
// like the real store (D30). An unknown slug is mcpserver.ErrNoAppToUpdate
// for an update and mcpserver.ErrNoSuchApp for a removal, as the Store port
// asks, and an app whose slug is in Theirs (someone else's) is
// mcpserver.ErrNotYours for both. While Err is set, every call fails with
// it. The zero value is an empty store that has joined the tailnet.
type StoreAPI struct {
	mu sync.Mutex
	// Err, when set, is what every call returns.
	Err error
	// NotJoined, when set, makes the store one that hasn't joined the
	// tailnet yet, so its apps have no link.
	NotJoined bool
	// Theirs holds the slugs of apps that belong to someone else, which
	// can't be updated or removed.
	Theirs []string
	// Deployed holds each deployed HTML file, updates included, in order.
	Deployed [][]byte
	apps     []storedApp
	// given is how many ports have been given.
	given int
}

// storedApp is an app in the fake, with its port and every version of its
// HTML.
type storedApp struct {
	app      mcpserver.App
	port     int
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
			return mcpserver.App{}, mcpserver.ErrNoAppToUpdate
		}
		if slices.Contains(s.Theirs, slug) {
			return mcpserver.App{}, mcpserver.ErrNotYours
		}
		s.Deployed = append(s.Deployed, html)
		s.apps[i].versions = append(s.apps[i].versions, html)
		return s.linked(s.apps[i]), nil
	}
	s.Deployed = append(s.Deployed, html)
	n := 1
	for s.find(fmt.Sprintf("app-%d", n)) >= 0 {
		n++
	}
	app := mcpserver.App{
		Slug: fmt.Sprintf("app-%d", n),
		Name: fmt.Sprintf("App %d", n),
	}
	stored := storedApp{app: app, port: core.AppPorts.First + s.given, versions: [][]byte{html}}
	s.given++
	s.apps = append(s.apps, stored)
	return s.linked(stored), nil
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
		apps[i] = s.linked(stored)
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
		return mcpserver.App{}, mcpserver.ErrNoSuchApp
	}
	if slices.Contains(s.Theirs, slug) {
		return mcpserver.App{}, mcpserver.ErrNotYours
	}
	stored := s.apps[i]
	s.apps = slices.Delete(s.apps, i, i+1)
	return s.linked(stored), nil
}

// Domain returns the store's name on the tailnet, TailnetDomain, or ""
// while it hasn't joined, or returns Err.
func (s *StoreAPI) Domain(context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return "", s.Err
	}
	if s.NotJoined {
		return "", nil
	}
	return TailnetDomain, nil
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

// linked returns the stored app with its link, or without one while the
// store hasn't joined the tailnet.
func (s *StoreAPI) linked(stored storedApp) mcpserver.App {
	app := stored.app
	if !s.NotJoined {
		app.Link = fmt.Sprintf("https://%s:%d/", TailnetDomain, stored.port)
	}
	return app
}
