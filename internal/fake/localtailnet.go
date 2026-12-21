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
// self-signed certificate, and joins as that address (127.0.0.1:<port>). The
// apps' links are then https://127.0.0.1:<port>/apps/<slug>/, which a
// browser on this machine can open (ignoring the certificate), as the
// owner's phone opens the ts.net ones. The Host check accepts 127.0.0.1 with
// any port.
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
// the Host header nor the address does. The apps' links still lead to the
// owner's address, so a test opens an app as FamilyMember at its path on
// the family member's address.
type LocalTailnet struct {
	*Tailnet
	out        io.Writer
	needsLogin bool
}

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
	t := &LocalTailnet{Tailnet: NewTailnet(""), out: out, needsLogin: getenv(LoginEnv) == "1"}
	t.AddPeer("127.0.0.1", Owner)
	return t
}

// Serve serves handler until ctx ends, then returns ctx's error. Like the
// real one, it says how it joins, waits for the login if it needs one,
// reports that it joined as Owner to joined (failing with joined's error),
// then joins, then says where the store page is, for Owner and for
// FamilyMember. Each request's caller on the owner's address is who WhoIs
// finds at its address (Identify), and on the family member's address
// FamilyMember.
func (t *LocalTailnet) Serve(ctx context.Context, handler http.Handler, joined func(context.Context, core.Person) error) error {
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
	<-ctx.Done()
	return ctx.Err()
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
