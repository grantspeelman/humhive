package fake

import (
	"context"
	"net/http"
	"sync"

	"github.com/grantspeelman/humhive/internal/core"
)

// TailnetDomain is the store's name on the fake tailnet, as on the test
// control server the real adapter's tests use.
const TailnetDomain = "humhive.tail-test.ts.net"

// Tailnet is the fake core.Tailnet: the store's node on a tailnet that
// exists only in memory. It has joined the tailnet once Join has given it a
// name. Serve, which `humhive serve` runs, serves nothing: it fails with Err
// when that's set, and otherwise waits for its context to end.
type Tailnet struct {
	mu     sync.Mutex
	domain string
	// Err, when set, is what Serve fails with at once.
	Err error
}

var _ core.Tailnet = (*Tailnet)(nil)

// NewTailnet returns a fake tailnet the store has joined as domain, or not
// yet joined when domain is "".
func NewTailnet(domain string) *Tailnet {
	return &Tailnet{domain: domain}
}

// Domain returns the store's name on the tailnet, or "" before it has
// joined.
func (t *Tailnet) Domain() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.domain
}

// Join makes the store join the tailnet as domain, as the real one does once
// the owner has logged in to Tailscale.
func (t *Tailnet) Join(domain string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.domain = domain
}

// Serve returns Err when it's set; otherwise it waits until ctx ends and
// returns ctx's error. Like the real one, it never returns nil.
func (t *Tailnet) Serve(ctx context.Context, _ http.Handler) error {
	if t.Err != nil {
		return t.Err
	}
	<-ctx.Done()
	return ctx.Err()
}
