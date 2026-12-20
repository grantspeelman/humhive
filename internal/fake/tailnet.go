package fake

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"

	"github.com/grantspeelman/humhive/internal/core"
)

// TailnetDomain is the store's name on the fake tailnet, as on the test
// control server the real adapter's tests use.
const TailnetDomain = "humhive.tail-test.ts.net"

// Tailnet is the fake core.Tailnet: the store's node on a tailnet that
// exists only in memory. It has joined the tailnet once Join or JoinAs has
// given it a name; until then, ShowLoginLink can make it wait for the
// owner's login with a link, as the real one does. Serve, which `humhive
// serve` runs, serves nothing: it fails with Err when that's set, and
// otherwise reports who it joined as and waits for its context to end.
//
// It is also the fake of Tailscale's WhoIs (the identity port): AddPeer
// signs someone in at an address, and Identify gives each request the
// caller WhoIs finds at its remote address, as the real node does. An
// address it doesn't know, or a tagged device, gives no caller.
type Tailnet struct {
	mu        sync.Mutex
	domain    string
	loginLink string
	// owner is who the node joined as; empty when tagged.
	owner core.Person
	// peers are who is signed in at each address, by IP; an empty Person
	// is a tagged device.
	peers map[string]core.Person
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
// same step, so no one sees the store joined and still waiting. Who it
// joined as (Owner) stays as it was.
func (t *Tailnet) Join(domain string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.domain = domain
	t.loginLink = ""
}

// JoinAs is Join, with owner as the login the node joined as.
func (t *Tailnet) JoinAs(domain string, owner core.Person) {
	t.Join(domain)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.owner = owner
}

// Tag makes the node a tagged one, as the owner does in the Tailscale admin
// console: it then belongs to no login, so Owner is empty.
func (t *Tailnet) Tag() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.owner = core.Person{}
}

// Owner returns who the node joined the tailnet as: the login that owns it,
// or an empty Person before it has joined as anyone, or once it's tagged.
func (t *Tailnet) Owner() core.Person {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.owner
}

// AddPeer signs p in on a device at the IP address ip, so WhoIs finds them
// there. An empty p is a tagged device, which belongs to no login.
func (t *Tailnet) AddPeer(ip string, p core.Person) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.peers == nil {
		t.peers = map[string]core.Person{}
	}
	t.peers[ip] = p
}

// WhoIs returns who is signed in on the device at remoteAddr (an IP, with
// or without a port), as Tailscale's WhoIs does, or false when it can't
// tell: there's no device at that address (WhoIs fails), or it's a tagged
// one with no login.
func (t *Tailnet) WhoIs(remoteAddr string) (core.Person, bool) {
	ip, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		ip = remoteAddr
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	p := t.peers[ip]
	return p, p.Login != ""
}

// Identify returns next with each request's caller set to who WhoIs finds
// at its remote address, as the real node does for requests on the tailnet.
// A request WhoIs can't tell gets no caller, so the store turns it away.
// The Host header plays no part.
func (t *Tailnet) Identify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := t.WhoIs(r.RemoteAddr); ok {
			r = r.WithContext(core.WithCaller(r.Context(), core.Caller{Person: p}))
		}
		next.ServeHTTP(w, r)
	})
}

// Serve returns Err when it's set. Otherwise, once the store has joined,
// it reports who it joined as (Owner) to joined, as the real one does each
// time it comes up, and returns joined's error if it fails; then it waits
// until ctx ends and returns ctx's error. Like the real one, it never
// returns nil.
func (t *Tailnet) Serve(ctx context.Context, _ http.Handler, joined func(context.Context, core.Person) error) error {
	if t.Err != nil {
		return t.Err
	}
	if t.Domain() != "" {
		if err := joined(ctx, t.Owner()); err != nil {
			return fmt.Errorf("record who joined the store: %w", err)
		}
	}
	<-ctx.Done()
	return ctx.Err()
}
