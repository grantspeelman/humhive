package fake

import (
	"context"
	"fmt"
	"sync"

	"github.com/grantspeelman/humhive/internal/mcpserver"
)

// StoreAPI is the fake mcpserver.Store, the store as `humhive mcp` sees it.
// Each deployed app is named "App 1", "App 2", ... with the slug app-1,
// app-2, ... at http://localhost:4747/apps/<slug>/. While Err is set, every
// call fails with it. The zero value is an empty store.
type StoreAPI struct {
	mu sync.Mutex
	// Err, when set, is what every call returns.
	Err error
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
		Link: fmt.Sprintf("http://localhost:4747/apps/app-%d/", n),
	}
	s.apps = append(s.apps, app)
	return app, nil
}

// Apps lists the deployed apps, oldest first, or returns Err.
func (s *StoreAPI) Apps(context.Context) ([]mcpserver.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	return append([]mcpserver.App(nil), s.apps...), nil
}
