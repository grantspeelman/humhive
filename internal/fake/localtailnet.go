package fake

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"github.com/grantspeelman/humhive/internal/core"
)

// LocalTailnet is the tailnet of the end-to-end test build (`go build -tags
// e2e`, D29 in plans/first-workflow-skeleton.md): a fake Tailnet whose Serve
// really serves, over HTTPS on a port of 127.0.0.1 with httptest's
// self-signed certificate, and joins as that address (127.0.0.1:<port>).
// Each app port the store asks for (ServeApp) gets a free port of 127.0.0.1
// of its own, served the same way with that app's handler, so the apps'
// links are https://127.0.0.1:<its port>/, which a browser on this machine
// can open (ignoring the certificate), as the owner's phone opens the
// ts.net ones: AppHost maps the stored port to it. The Host check accepts
// 127.0.0.1 with any port.
//
// Only the e2e build uses it (internal/cli/tailnet_e2e.go), so a released
// humhive, which doesn't import this package, can't be pointed at it. It
// isn't behind the tag itself, as gobco type-checks the e2e build's files
// against untagged packages.
//
// With LoginEnv set to 1 it needs a login first (D40), as the real one does
// on its first start: it serves a fake login page over HTTP on another port
// of 127.0.0.1, shows that page's address as the login link (printed as the
// real one prints it, and through LoginLink), and joins only once something
// has opened the page. Until then the store page is only on the `--listen`
// address.
//
// It joins as Owner, and every caller on its address, all on 127.0.0.1, is
// Owner too: WhoIs finds Owner there. So in the e2e build Owner is the
// admin, whether the browser comes in on the local tailnet or the loopback
// listener.
//
// A second family member's device can't have an address of its own on one
// machine (every caller comes from 127.0.0.1), so it has a listener of its
// own instead: once joined, the local tailnet also serves the store over
// HTTPS on a second free port of 127.0.0.1, where every caller is
// FamilyMember, as if WhoIs had found them on their phone. The listener a
// request arrives on decides who it's from, as on the real node; neither
// the Host header nor the address does. Each app port has a second
// listener too, where every caller is FamilyMember. The apps' links lead to
// the owner's listeners, so it prints both addresses of each app port as it
// opens them (appLine), and a test opens an app as FamilyMember at the
// family member's address of its port.
//
// Owner's laptop and FamilyMember's phone are on it from the start
// (Devices). Someone else's device can join it, as when a family member
// the owner invited is let in: once joined, it serves a page over HTTP on
// another port of 127.0.0.1, prints its address (joinLine), and a form
// posted there with a name, a login and a device's name puts that person's
// device on the tailnet (AddDevice).
type LocalTailnet struct {
	*Tailnet
	out        io.Writer
	needsLogin bool

	mu sync.Mutex
	// apps are the app ports asked for, each with its listeners once open
	// (nil until then).
	apps map[int]*appListeners
	// stopped holds the owner's address of each app port StopApp closed,
	// which AppHost still gives, as the real node gives a removed app's
	// address: the store answers a removal with the app as it was.
	stopped map[int]string
	// appHandler is the handler of the app on a port, while Serve serves;
	// nil otherwise, when ServeApp only records the port.
	appHandler func(port int) http.Handler
}

// appListeners are an app port's two listeners: the owner's, and the
// family member's.
type appListeners struct {
	owner, family *httptest.Server
}

// appLine is the line Serve prints for each app port it opens: the port as
// stored, the owner's address of it, the family member's name and their
// address of it.
const appLine = "humhive: on the local test tailnet; app port %d is at %s/, and a family member, %s, has it at %s/\n"

// joinLine is the line Serve prints with the address a device joins the
// tailnet at.
const joinLine = "humhive: on the local test tailnet; a device joins it when a form with its owner's name and login and its own name is posted to %s/join\n"

// LoginEnv is the environment variable that, set to 1, makes the local
// tailnet wait for a login on a fake login page before it joins.
const LoginEnv = "HUMHIVE_E2E_LOGIN"

// Owner is who the local tailnet joins as, and who every caller on it is:
// the e2e build's admin.
var Owner = core.Person{Login: "gman@example.com", Name: "Gman"}

// FamilyMember is who every caller on the local tailnet's second address
// is: someone on the owner's tailnet who isn't the admin.
var FamilyMember = core.Person{Login: "sam@example.com", Name: "Sam"}

// NewLocalTailnet returns a local tailnet that hasn't joined yet. It tells
// the owner where it serves on out, as the real one does. getenv reads the
// environment, for LoginEnv.
func NewLocalTailnet(out io.Writer, getenv func(string) string) *LocalTailnet {
	t := &LocalTailnet{Tailnet: NewTailnet(""), out: out, needsLogin: getenv(LoginEnv) == "1", apps: map[int]*appListeners{}, stopped: map[int]string{}}
	t.AddPeer("127.0.0.1", Owner)
	t.AddDevice(core.Device{ID: "local-laptop", Name: "laptop", Owner: Owner})
	t.AddDevice(core.Device{ID: "local-phone", Name: "phone", Owner: FamilyMember})
	return t
}

// Serve serves handler until ctx ends, then returns ctx's error. Like the
// real one, it says how it joins, waits for the login if it needs one,
// reports that it joined as Owner to joined (failing with joined's error),
// then joins, then says where the store page is, for Owner and for
// FamilyMember, then opens the app ports asked for, with apps' handlers.
// Each request's caller on the owner's addresses is who WhoIs finds at its
// address (Identify), and on the family member's addresses FamilyMember.
// When it returns, it closes the app ports, but remembers them for the
// next Serve.
func (t *LocalTailnet) Serve(ctx context.Context, handler http.Handler, apps func(port int) http.Handler,
	joined func(context.Context, core.Person) error) error {
	fmt.Fprintln(t.out, "humhive: joining a local test tailnet on 127.0.0.1 (the e2e build), not Tailscale")
	if t.needsLogin {
		login, opened := loginPage()
		// The page stays up after the login, for whoever still has it open.
		defer login.Close()
		link := login.URL + "/login"
		t.ShowLoginLink(link)
		// The same line as the real one's.
		fmt.Fprintf(t.out, "humhive: to put the store on your tailnet, open this link and log in to Tailscale: %s\n", link)
		select {
		case <-ctx.Done():
			t.ShowLoginLink("")
			return ctx.Err()
		case <-opened:
		}
	}
	if err := joined(ctx, Owner); err != nil {
		return fmt.Errorf("record who joined the store: %w", err)
	}
	srv := t.serveTLS(t.Identify(handler))
	defer srv.Close()
	domain := strings.TrimPrefix(srv.URL, "https://")
	t.JoinAs(domain, Owner)
	fmt.Fprintf(t.out, "humhive: on the local test tailnet; the store page is at https://%s/\n", domain)
	family := t.serveTLS(as(FamilyMember, handler))
	defer family.Close()
	fmt.Fprintf(t.out, "humhive: on the local test tailnet; a family member, %s, has the store page at %s/\n",
		FamilyMember.Name, family.URL)
	join := httptest.NewServer(t.joinPage())
	defer join.Close()
	fmt.Fprintf(t.out, joinLine, join.URL)
	t.serveApps(apps)
	defer t.serveApps(nil)
	<-ctx.Done()
	return ctx.Err()
}

// serveApps opens every app port asked for with apps' handlers, or, with
// nil, closes them all, keeping the ports for the next time.
func (t *LocalTailnet) serveApps(apps func(port int) http.Handler) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.appHandler = apps
	for port, l := range t.apps {
		if apps == nil {
			// Every port is open while Serve serves.
			l.close()
			t.apps[port] = nil
		} else {
			t.openApp(port)
		}
	}
}

// AppHost returns the owner's address of the app port, 127.0.0.1:<its
// port>, once it's open, or the address it had if StopApp closed it, or ""
// otherwise.
func (t *LocalTailnet) AppHost(port int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if l := t.apps[port]; l != nil {
		return strings.TrimPrefix(l.owner.URL, "https://")
	}
	return t.stopped[port]
}

// ServeApp opens the app port, while Serve serves, unless it's open already;
// otherwise it records it for Serve to open.
func (t *LocalTailnet) ServeApp(port int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.appHandler != nil {
		t.openApp(port)
		return
	}
	// Nothing is open while Serve doesn't serve.
	t.apps[port] = nil
}

// StopApp closes the app port, if it's open, and forgets it but for the
// address it had.
func (t *LocalTailnet) StopApp(port int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if l := t.apps[port]; l != nil {
		t.stopped[port] = strings.TrimPrefix(l.owner.URL, "https://")
		l.close()
	}
	delete(t.apps, port)
}

// openApp opens the app port's two listeners, with its handler, unless
// they're open already, and prints where they are. It's called with mu held,
// while Serve serves.
func (t *LocalTailnet) openApp(port int) {
	if t.apps[port] != nil {
		return
	}
	app := t.appHandler(port)
	l := &appListeners{owner: t.serveTLS(t.Identify(app)), family: t.serveTLS(as(FamilyMember, app))}
	t.apps[port] = l
	fmt.Fprintf(t.out, appLine, port, l.owner.URL, FamilyMember.Name, l.family.URL)
}

// close closes both listeners.
func (l *appListeners) close() {
	l.owner.Close()
	l.family.Close()
}

// serveTLS starts serving handler over HTTPS on a free port of 127.0.0.1,
// with httptest's self-signed certificate, logging the server's errors to
// out but for handshake errors.
func (t *LocalTailnet) serveTLS(handler http.Handler) *httptest.Server {
	srv := httptest.NewUnstartedServer(handler)
	srv.Config.ErrorLog = log.New(withoutHandshakeErrors{t.out}, "humhive: on the local tailnet: ", 0)
	srv.StartTLS()
	return srv
}

// as returns next with every request's caller set to p, whatever its
// address or headers: for a listener only p's device reaches.
func as(p core.Person, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(core.WithCaller(r.Context(), core.Caller{Person: p})))
	})
}

// withoutHandshakeErrors writes the server's log lines to out, but for its
// "TLS handshake error" ones: a browser that doesn't yet trust httptest's
// certificate makes one on each first connection, which is only noise here.
// log.Logger writes each line in one call.
type withoutHandshakeErrors struct{ out io.Writer }

func (w withoutHandshakeErrors) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("TLS handshake error")) {
		return len(p), nil
	}
	return w.out.Write(p)
}

// loginPage starts the fake login page, on a free port of 127.0.0.1, and
// returns it with a channel closed once the first request has been
// answered: opening any address on it is the login.
func loginPage() (*httptest.Server, <-chan struct{}) {
	opened := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, "<!doctype html><title>Logged in</title><h1>Logged in to the local test tailnet</h1>")
		once.Do(func() { close(opened) })
	}))
	return srv, opened
}

// joinPage answers a form posted to /join, with its owner's name and login
// and its own name (name, login and device), by putting that device on the
// tailnet, with an ID of its own. Nothing else is there.
func (t *LocalTailnet) joinPage() http.Handler {
	joined := 0
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("POST /join", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		joined++
		id := fmt.Sprintf("local-joined-%d", joined)
		mu.Unlock()
		owner := core.Person{Login: r.PostFormValue("login"), Name: r.PostFormValue("name")}
		t.AddDevice(core.Device{ID: id, Name: r.PostFormValue("device"), Owner: owner})
		io.WriteString(w, "joined\n")
	})
	return mux
}
