// Package tailnet is the real adapter for core.Tailnet: the store joins the
// owner's tailnet as one node, named humhive, through tsnet, and serves the
// store's handler there over HTTPS on port 443 with the node's ts.net
// certificate, and each app on a port of its own (ADRs 0025 and 0028),
// opened and closed while it runs (ServeApp, StopApp), with that app's
// handler. Which handler answers is decided by the listener, never by the
// Host header. Its tests run it against Tailscale's test control server.
//
// Certificates come from an injected source rather than tsnet's ListenTLS,
// so tests can serve with their own certificate and never reach Let's
// Encrypt (docs/spike-findings.md, tsnet spike).
//
// Each request on the tailnet gets its caller from Tailscale's WhoIs on the
// connection's tailnet address (ADR 0024): the login signed in on the
// device it came from, on 443 and the app ports alike. A request WhoIs
// can't tell (it fails, or the device is tagged and belongs to no login)
// gets no caller, and the store turns it away. The Host header plays no
// part, so a peer naming localhost is still only who WhoIs says. Each time
// the node comes up, Serve reports the login it joined as (none once it's
// tagged), so the store records its admin at the first join (D9).
//
// Tailscale's log upload to log.tailscale.com is turned off (ADR 0019):
// Humhive is a private home for the owner's apps.
package tailnet

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/logtail"
	"tailscale.com/tsnet"
	"tailscale.com/types/logger"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/web"
)

// Hostname is the store's machine name on the tailnet, the first label of
// its ts.net name.
const Hostname = "humhive"

// ErrNoCertificates is returned by Serve when the tailnet can't give the
// node an HTTPS certificate: HTTPS certificates (or MagicDNS) are off.
var ErrNoCertificates = errors.New("your tailnet doesn't give out HTTPS certificates: " +
	"turn on MagicDNS and HTTPS certificates in the Tailscale admin console (the DNS page), then restart humhive serve")

// certificates is where the node's HTTPS certificate comes from. The real
// one is the node's LocalClient, which gets it from Let's Encrypt through
// Tailscale; tests use their own.
type certificates interface {
	// GetCertificate gives the certificate for a TLS connection.
	GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error)
	// CertPair fetches the certificate for domain, until ctx ends.
	CertPair(ctx context.Context, domain string) (certPEM, keyPEM []byte, err error)
}

var _ certificates = (*local.Client)(nil)

// whoIs tells who is on the device at a tailnet address. The real one is
// the node's LocalClient; tests use their own too.
type whoIs interface {
	WhoIs(ctx context.Context, remoteAddr string) (*apitype.WhoIsResponse, error)
}

var _ whoIs = (*local.Client)(nil)

// Node is the store's node on the tailnet.
type Node struct {
	server *tsnet.Server
	// certs gives the HTTPS certificate; nil means the node's own, from
	// Tailscale (its LocalClient).
	certs certificates
	// who tells who is calling; nil means the node's own WhoIs (its
	// LocalClient).
	who whoIs
	// out gets the messages for the owner, like the login link.
	out io.Writer

	mu     sync.Mutex
	domain string
	// loginLink is the latest Tailscale login link while Serve waits for
	// the owner's login.
	loginLink string
	// apps are the app ports the store asked for, each with its server once
	// open (nil until then).
	apps map[int]*http.Server
	// openApp opens an app port, while Serve serves; nil otherwise, when
	// ServeApp only records the port.
	openApp func(port int) *http.Server
}

var _ core.Tailnet = (*Node)(nil)

// New returns the store's node, which keeps its Tailscale state in dir
// (created if needed) and tells the owner what it needs, like the login
// link, on out. tsnet's own logs are dropped, and Tailscale's log upload is
// turned off for the whole process.
func New(dir string, out io.Writer) *Node {
	disableLogUpload()
	return &Node{
		server: &tsnet.Server{
			Dir:      dir,
			Hostname: Hostname,
			// The login link is shown by Serve instead, once.
			UserLogf: logger.Discard,
		},
		out: out,
	}
}

// Domain returns the node's ts.net name, like humhive.tail1234.ts.net, once
// Serve has joined the tailnet and serves there, or "" until then.
func (n *Node) Domain() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.domain
}

// disableLogUpload turns off the upload of Tailscale's logs to
// log.tailscale.com for the process: tsnet starts its log uploader whatever
// TS_NO_LOGS_NO_SUPPORT says, so it's turned off in code. The
// no-logs-no-support setting itself isn't used: on a tailnet with network
// flow logs, it stops the node from running at all.
func disableLogUpload() {
	logtail.Disable()
}

// LoginLink returns the latest link the owner opens to log in to Tailscale,
// while Serve is joining the tailnet and waits for that login, or "" when it
// isn't waiting: it has joined, it's still starting, or it has stopped.
// Only the first join is watched; a later re-login (after the node's key
// expires) isn't shown here.
func (n *Node) LoginLink() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.loginLink
}

func (n *Node) setLoginLink(link string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.loginLink = link
}

// setDomain sets the node's ts.net name, and clears the login link in the
// same step: a node with a name has joined, so it waits for no login. (Serve
// has cleared it already, once Up returned.)
func (n *Node) setDomain(domain string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.domain = domain
	n.loginLink = ""
}

// AppHost returns <domain>:<port>, where the app on the port opens, once
// Serve has joined the tailnet and serves there, or "" until then.
func (n *Node) AppHost(port int) string {
	domain := n.Domain()
	if domain == "" {
		return ""
	}
	return domain + ":" + strconv.Itoa(port)
}

// ServeApp opens a listener on the port, if it has none, while Serve serves,
// where the app's handler answers; otherwise it records the port, for
// Serve to open once it serves. A listener that can't be opened is told on
// out.
func (n *Node) ServeApp(port int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.apps == nil {
		n.apps = map[int]*http.Server{}
	}
	srv := n.apps[port]
	if srv == nil && n.openApp != nil {
		srv = n.openApp(port)
	}
	n.apps[port] = srv
}

// StopApp closes the port's listener, if it's open, and forgets the port.
func (n *Node) StopApp(port int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if srv := n.apps[port]; srv != nil {
		srv.Close()
	}
	delete(n.apps, port)
}

// serveApps opens every app port asked for with open, or, with nil,
// closes them all, keeping the ports for the next time Serve serves.
func (n *Node) serveApps(open func(port int) *http.Server) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.openApp = open
	for port, srv := range n.apps {
		if open != nil {
			// None is open while Serve doesn't serve.
			n.apps[port] = open(port)
			continue
		}
		// A port that couldn't be opened has no server.
		if srv != nil {
			srv.Close()
		}
		n.apps[port] = nil
	}
}

// Serve joins the tailnet and serves handler there, over HTTPS on port 443,
// and apps(port) on each app port the store asks for (ServeApp), until ctx
// ends, with each request's caller set from WhoIs. It says on out
// that it's joining, and where the store page is once it has. Until the
// owner has logged in to Tailscale it waits, and shows them the login link
// on out and through LoginLink. Once joined, and before it listens, it
// reports the login the node joined as to joined (an empty Person for a
// tagged node), and stops if that fails; joined is called without the
// node's lock, so it can call ServeApp. An app port that can't be opened is
// told on out, and the rest serve on. It always returns an error: ctx's
// once ctx ends, or why it couldn't join or stopped serving. It closes the
// node when it returns.
func (n *Node) Serve(ctx context.Context, handler http.Handler, apps func(port int) http.Handler,
	joined func(context.Context, core.Person) error) error {
	defer n.server.Close()
	fmt.Fprintf(n.out, "humhive: joining your tailnet as %s (Tailscale state in %s)\n", n.server.Hostname, n.server.Dir)
	// LocalClient starts the node, so a failure to start shows up here (and
	// can be tested) rather than inside Up.
	lc, err := n.server.LocalClient()
	if err != nil {
		return fmt.Errorf("start Tailscale: %w", err)
	}
	certs := n.certs
	if certs == nil {
		certs = lc
	}
	who := n.who
	if who == nil {
		who = lc
	}

	watching, stopWatching := context.WithCancel(ctx)
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		n.showLoginLink(watching, lc)
	}()
	status, err := n.server.Up(ctx)
	stopWatching()
	<-watched
	// Up has returned, so the login is done (or failed, or ctx ended): the
	// used link goes before anything listens on the tailnet, so no peer can
	// read it there.
	n.setLoginLink("")
	if err != nil {
		return fmt.Errorf("join the tailnet: %w", err)
	}
	if err := joined(ctx, owner(status)); err != nil {
		return fmt.Errorf("record who joined the store: %w", err)
	}
	// ListenTLS would check this; with an injected certificate function the
	// check is the node's own.
	if len(status.CertDomains) == 0 {
		return ErrNoCertificates
	}
	domain := status.CertDomains[0]

	ln, err := n.server.Listen("tcp", ":443")
	if err != nil {
		return fmt.Errorf("listen on the tailnet: %w", err)
	}
	tlsConfig := &tls.Config{GetCertificate: certs.GetCertificate}
	srv := n.httpServer(who, handler)
	served := make(chan error, 1)
	go func() { served <- srv.Serve(tls.NewListener(ln, tlsConfig)) }()
	n.serveApps(func(port int) *http.Server {
		ln, err := n.server.Listen("tcp", ":"+strconv.Itoa(port))
		if err != nil {
			fmt.Fprintf(n.out, "humhive: couldn't open the app port %d on the tailnet (%v); it's tried again at the next start\n", port, err)
			return nil
		}
		srv := n.httpServer(who, apps(port))
		go srv.Serve(tls.NewListener(ln, tlsConfig))
		return srv
	})
	defer n.serveApps(nil)
	// Joined before saying so, so whoever reads the line finds the links
	// working.
	n.setDomain(domain)
	fmt.Fprintf(n.out, "humhive: on your tailnet; the store page is at https://%s/\n", domain)

	// The first certificate can take a minute (about 37 s in the spike), so
	// it's fetched now rather than on the first visit. Stopping ends the
	// fetch.
	fetching, stopFetching := context.WithCancel(ctx)
	defer stopFetching()
	fetched := make(chan struct{})
	go func() {
		defer close(fetched)
		n.fetchCertificate(fetching, certs, domain)
	}()

	select {
	case <-ctx.Done():
		err = ctx.Err()
	case err = <-served:
		err = fmt.Errorf("serve on the tailnet: %w", err)
	}
	n.setDomain("")
	stopFetching()
	srv.Close()
	<-fetched
	return err
}

// httpServer returns a server of handler on the tailnet, with each
// request's caller set from who.
func (n *Node) httpServer(who whoIs, handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           identify(who, handler),
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    web.MaxHeaderBytes,
		ErrorLog:          log.New(n.out, "humhive: on the tailnet: ", 0),
	}
}

// showLoginLink shows the owner each new Tailscale login link, from the
// node's notifications, on out and through LoginLink, until ctx ends.
func (n *Node) showLoginLink(ctx context.Context, lc *local.Client) {
	watcher, err := lc.WatchIPNBus(ctx, ipn.NotifyInitialState)
	if err != nil {
		return
	}
	defer watcher.Close()
	shown := ""
	for {
		note, err := watcher.Next()
		if err != nil {
			return
		}
		if link := note.BrowseToURL; link != nil && *link != shown {
			shown = *link
			n.setLoginLink(shown)
			fmt.Fprintf(n.out, "humhive: to put the store on your tailnet, open this link and log in to Tailscale: %s\n", shown)
		}
	}
}

// fetchCertificate gets the certificate for domain, so it's ready for the
// first visit, and tells the owner if that failed (unless ctx has ended,
// which ends the fetch too). A failed fetch is tried again on the first
// visit.
func (n *Node) fetchCertificate(ctx context.Context, certs certificates, domain string) {
	_, _, err := certs.CertPair(ctx, domain)
	if err != nil && ctx.Err() == nil {
		fmt.Fprintf(n.out, "humhive: couldn't get the HTTPS certificate for %s yet (%v); it's tried again on the first visit\n", domain, err)
	}
}

// owner returns who the node joined the tailnet as, from its status once
// it's up: the login that owns it, or an empty Person for a tagged node,
// which belongs to no login.
func owner(status *ipnstate.Status) core.Person {
	self := status.Self
	if self == nil || (self.Tags != nil && self.Tags.Len() > 0) {
		return core.Person{}
	}
	user := status.User[self.UserID]
	return core.Person{Login: user.LoginName, Name: user.DisplayName}
}

// identify returns next with each request's caller set to who WhoIs says is
// on the device at the request's tailnet address. A request WhoIs can't tell
// gets no caller.
func identify(who whoIs, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := person(who.WhoIs(r.Context(), r.RemoteAddr)); ok {
			r = r.WithContext(core.WithCaller(r.Context(), core.Caller{Person: p}))
		}
		next.ServeHTTP(w, r)
	})
}

// person returns who a WhoIs answer names, or false when it names no one:
// WhoIs failed, or the device is tagged (Tailscale gives a tagged device a
// placeholder profile, not a person), or it came without a login.
func person(who *apitype.WhoIsResponse, err error) (core.Person, bool) {
	if err != nil || who.Node == nil || who.Node.IsTagged() || who.UserProfile == nil || who.UserProfile.LoginName == "" {
		return core.Person{}, false
	}
	return core.Person{Login: who.UserProfile.LoginName, Name: who.UserProfile.DisplayName}, true
}
