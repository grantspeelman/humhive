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
// name; until then, ShowLoginLink can make it wait for the owner's login
// with a link, as the real one does. Serve, which `humhive serve` runs,
// serves nothing: it fails with Err when that's set, and otherwise waits for
// its context to end.
type Tailnet struct {
	mu        sync.Mutex
	domain    string
	loginLink string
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

// LoginLink returns the link to log in with while the store waits for the
// owner's login, or "" when it isn't waiting.
func (t *Tailnet) LoginLink() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.loginLink
}

// ShowLoginLink makes the store wait for the owner to log in with link, as
// the real one does before its first join ("" for no link).
func (t *Tailnet) ShowLoginLink(link string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.loginLink = link
}

// Join makes the store join the tailnet as domain, as the real one does once
// the owner has logged in to Tailscale. The login link goes with it, in the
// same step, so no one sees the store joined and still waiting.
func (t *Tailnet) Join(domain string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.domain = domain
	t.loginLink = ""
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
