package fake

import (
	"context"
	"fmt"
	"sync"

	"github.com/grantspeelman/humhive/internal/mcpserver"
)

// StoreAPI is the fake mcpserver.Store, the store as `humhive mcp` sees it.
// Each deployed app is named "App 1", "App 2", ... with the slug app-1,
// app-2, ... at https://humhive.tail-test.ts.net/apps/<slug>/ (TailnetDomain).
// While Err is set, every call fails with it. The zero value is an empty
// store that has joined the tailnet.
type StoreAPI struct {
	mu sync.Mutex
	// Err, when set, is what every call returns.
	Err error
	// NotJoined, when set, makes the store one that hasn't joined the
	// tailnet yet, so its apps have no link.
	NotJoined bool
	// Deployed holds each deployed HTML file, in order.
	Deployed [][]byte
	apps     []mcpserver.App
}

var _ mcpserver.Store = (*StoreAPI)(nil)

// Deploy adds an app for html, or returns Err.
func (s *StoreAPI) Deploy(_ context.Context, html []byte) (mcpserver.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return mcpserver.App{}, s.Err
	}
	s.Deployed = append(s.Deployed, html)
	n := len(s.apps) + 1
	app := mcpserver.App{
		Slug: fmt.Sprintf("app-%d", n),
		Name: fmt.Sprintf("App %d", n),
	}
	s.apps = append(s.apps, app)
	return s.linked(app), nil
}

// Apps lists the deployed apps, oldest first, or returns Err.
func (s *StoreAPI) Apps(context.Context) ([]mcpserver.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	apps := make([]mcpserver.App, len(s.apps))
	for i, app := range s.apps {
		apps[i] = s.linked(app)
	}
	return apps, nil
}

// linked returns app with its link, or without one while the store hasn't
// joined the tailnet.
func (s *StoreAPI) linked(app mcpserver.App) mcpserver.App {
	if !s.NotJoined {
		app.Link = "https://" + TailnetDomain + "/apps/" + app.Slug + "/"
	}
	return app
}
