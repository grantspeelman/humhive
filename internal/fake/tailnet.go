package fake

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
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
//
// It keeps the devices on the tailnet (AddDevice: a join), and whether the
// tailnet gives out HTTPS certificates (TurnHTTPSOff turns them off).
//
// It records the app ports the store asks it to serve (ServeApp, StopApp),
// and Serves says whether a port is open: one asked for, once the store has
// joined. An app is at <domain>:<port> (AppHost), as on the real node.
type Tailnet struct {
	mu        sync.Mutex
	domain    string
	loginLink string
	// owner is who the node joined as; empty when tagged.
	owner core.Person
	// peers are who is signed in at each address, by IP; an empty Person
	// is a tagged device.
	peers map[string]core.Person
	// apps are the app ports asked for, and not stopped since.
	apps map[int]bool
	// devices are the devices on the tailnet, other than the store's node,
	// in the order they joined.
	devices []core.Device
	// httpsLink is the link to turn on HTTPS certificates, once they're off
	// (httpsOff).
	httpsLink string
	httpsOff  bool
	// Err, when set, is what Serve fails with at once.
	Err error
	// DevicesErr and HTTPSErr, when set, are what Devices and HTTPSOff
	// fail with.
	DevicesErr, HTTPSErr error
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
func (t *Tailnet) Serve(ctx context.Context, _ http.Handler, _ func(port int) http.Handler,
	joined func(context.Context, core.Person) error) error {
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

// AppHost returns <domain>:<port>, where the app on the port opens, or ""
// before the store has joined.
func (t *Tailnet) AppHost(port int) string {
	domain := t.Domain()
	if domain == "" {
		return ""
	}
	return domain + ":" + strconv.Itoa(port)
}

// ServeApp records that the app on the port is to be served.
func (t *Tailnet) ServeApp(port int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.apps == nil {
		t.apps = map[int]bool{}
	}
	t.apps[port] = true
}

// StopApp records that the app on the port is no longer served.
func (t *Tailnet) StopApp(port int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.apps, port)
}

// Serves reports whether something listens on the port for an app: the
// store asked for it (ServeApp) and hasn't stopped it, and the store has
// joined the tailnet.
func (t *Tailnet) Serves(port int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.apps[port] && t.domain != ""
}

// AddDevice puts d on the tailnet, as when someone's device joins it (or
// Tailscale lets it in once the admin approves them).
func (t *Tailnet) AddDevice(d core.Device) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.devices = append(t.devices, d)
}

// onTailnet reports whether the store's node is on the tailnet: it has
// joined, so it has a name there, or it has joined and waits for HTTPS
// certificates, which are off. It's called with mu held.
func (t *Tailnet) onTailnet() bool {
	return t.domain != "" || t.httpsOff
}

// Devices returns the devices on the tailnet, in the order they joined, or
// DevicesErr when that's set, or core.ErrNotOnTailnet while the store's
// node isn't on the tailnet.
func (t *Tailnet) Devices(context.Context) ([]core.Device, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.DevicesErr != nil {
		return nil, t.DevicesErr
	}
	if !t.onTailnet() {
		return nil, core.ErrNotOnTailnet
	}
	return slices.Clone(t.devices), nil
}

// TurnHTTPSOff makes the tailnet give out no HTTPS certificates, with link
// as Tailscale's link to turn them on ("" for none). The store's node is on
// the tailnet then, even without a name there, as the real one is while it
// waits for certificates.
func (t *Tailnet) TurnHTTPSOff(link string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.httpsOff, t.httpsLink = true, link
}

// HTTPSOff reports whether TurnHTTPSOff has turned HTTPS certificates
// off, with the link it gave; or fails with HTTPSErr when that's set, or
// with core.ErrNotOnTailnet while the store's node isn't on the tailnet.
func (t *Tailnet) HTTPSOff(context.Context) (bool, string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.HTTPSErr != nil {
		return false, "", t.HTTPSErr
	}
	if !t.onTailnet() {
		return false, "", core.ErrNotOnTailnet
	}
	return t.httpsOff, t.httpsLink, nil
}
