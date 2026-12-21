package fake

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
)

// syncBuffer is a bytes.Buffer safe to write from Serve's goroutine while
// the test reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// serveInBackground runs node.Serve, serving nothing and recording no
// one, until the returned cancel; Serve's error comes on served.
func serveInBackground(t *testing.T, node *LocalTailnet) (cancel context.CancelFunc, served chan error) {
	ctx, cancel := context.WithCancel(t.Context())
	served = make(chan error, 1)
	go func() {
		served <- node.Serve(ctx, http.NotFoundHandler(), func(context.Context, core.Person) error { return nil })
	}()
	return cancel, served
}

// noEnv is an empty environment.
func noEnv(string) string { return "" }

// env is an environment with only LoginEnv, set to value.
func env(value string) func(string) string {
	return func(name string) string {
		if name == LoginEnv {
			return value
		}
		return ""
	}
}

// waitFor waits up to 10 s for cond, failing the test with what.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLocalTailnetServesOverHTTPSAtItsDomain(t *testing.T) {
	var out syncBuffer
	node := NewLocalTailnet(&out, noEnv)
	if node.Domain() != "" {
		t.Fatalf("Domain() = %q before serving, want none", node.Domain())
	}
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	var joinedAs sync.Map
	joined := func(_ context.Context, p core.Person) error {
		joinedAs.Store("owner", p)
		return nil
	}
	go func() {
		served <- node.Serve(ctx, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := core.CallerOf(r.Context())
			io.WriteString(w, "hello from "+r.Host+" to "+c.Login+" "+fmt.Sprint(err))
		}), joined)
	}()

	deadline := time.Now().Add(10 * time.Second)
	for node.Domain() == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	domain := node.Domain()
	if !regexp.MustCompile(`^127\.0\.0\.1:\d+$`).MatchString(domain) {
		t.Fatalf("Domain() = %q, want 127.0.0.1:<port>", domain)
	}
	// Then the family member's address, on a port of its own.
	lines := regexp.MustCompile(`^humhive: joining a local test tailnet on 127\.0\.0\.1 \(the e2e build\), not Tailscale\n` +
		`humhive: on the local test tailnet; the store page is at https://` + regexp.QuoteMeta(domain) + `/\n` +
		`humhive: on the local test tailnet; a family member, Sam, has the store page at https://(127\.0\.0\.1:\d+)/\n$`)
	for !lines.MatchString(out.String()) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	m := lines.FindStringSubmatch(out.String())
	if m == nil || m[1] == domain {
		t.Fatalf("output = %q, want where the store page is for the owner and, on another port, for Sam", out.String())
	}
	family := m[1]

	// A client that doesn't trust the certificate makes a handshake error,
	// which isn't logged.
	if _, err := http.Get("https://" + domain + "/"); err == nil {
		t.Error("GET without trusting the certificate worked, want an error")
	}

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	get := func(address, host string) string {
		t.Helper()
		r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+address+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Host = host
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		return string(body)
	}
	// Every caller on its address is Owner, the login it joined as, and on
	// the family member's, Sam, whatever Host either names.
	if got := get(domain, domain); got != "hello from "+domain+" to gman@example.com <nil>" {
		t.Errorf("GET / = %q, want the handler's reply to Owner", got)
	}
	if got := get(family, family); got != "hello from "+family+" to sam@example.com <nil>" {
		t.Errorf("GET / on the family member's address = %q, want the handler's reply to Sam", got)
	}
	if got := get(family, domain); got != "hello from "+domain+" to sam@example.com <nil>" {
		t.Errorf("GET / on the family member's address, naming the owner's = %q, want the handler's reply to Sam", got)
	}
	if got := get(domain, family); got != "hello from "+family+" to gman@example.com <nil>" {
		t.Errorf("GET / naming the family member's address = %q, want the handler's reply to Owner", got)
	}
	client.CloseIdleConnections()
	if owner, _ := joinedAs.Load("owner"); owner != Owner || node.Owner() != Owner {
		t.Errorf("joined as %+v, Owner() = %+v; want %+v", owner, node.Owner(), Owner)
	}

	cancel()
	if err := <-served; !errors.Is(err, context.Canceled) {
		t.Errorf("Serve = %v, want context.Canceled", err)
	}
	if strings.Contains(out.String(), "on the local tailnet:") {
		t.Errorf("the server logged an error: %s", out.String())
	}
}

func TestLocalTailnetLogsOtherServerErrors(t *testing.T) {
	var out bytes.Buffer
	w := withoutHandshakeErrors{&out}

	w.Write([]byte("x: http: TLS handshake error from 127.0.0.1:1: remote error\n"))
	if n, err := w.Write([]byte("x: http: panic serving\n")); n != 23 || err != nil {
		t.Errorf("Write = %d, %v", n, err)
	}

	if out.String() != "x: http: panic serving\n" {
		t.Errorf("logged %q, want only the other error", out.String())
	}
}

func TestLocalTailnetNeedsALoginOnlyWithLoginEnvSetTo1(t *testing.T) {
	for value, want := range map[string]bool{"1": true, "": false, "0": false, "yes": false} {
		if got := NewLocalTailnet(io.Discard, env(value)).needsLogin; got != want {
			t.Errorf("with %s=%q: needsLogin = %v, want %v", LoginEnv, value, got, want)
		}
	}
}

// With LoginEnv=1, it shows a fake login link, as the real one does on a
// first start, and joins once that page has been opened.
func TestLocalTailnetJoinsOnceItsLoginPageIsOpened(t *testing.T) {
	var out syncBuffer
	node := NewLocalTailnet(&out, env("1"))
	cancel, served := serveInBackground(t, node)

	waitFor(t, "the login link", func() bool { return node.LoginLink() != "" })
	link := node.LoginLink()
	if !regexp.MustCompile(`^http://127\.0\.0\.1:\d+/login$`).MatchString(link) {
		t.Fatalf("LoginLink() = %q, want http://127.0.0.1:<port>/login", link)
	}
	want := "humhive: joining a local test tailnet on 127.0.0.1 (the e2e build), not Tailscale\n" +
		"humhive: to put the store on your tailnet, open this link and log in to Tailscale: " + link + "\n"
	waitFor(t, "the login line", func() bool { return out.String() == want })
	// It waits for the login.
	time.Sleep(50 * time.Millisecond)
	if node.Domain() != "" || out.String() != want {
		t.Fatalf("before the login: Domain() = %q, output %q; want it still waiting", node.Domain(), out.String())
	}

	res, err := http.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(body), "Logged in") || res.Header.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Errorf("the login page = %q (%s), want an HTML page saying it's logged in", body, res.Header.Get("Content-Type"))
	}

	waitFor(t, "the join", func() bool { return node.Domain() != "" })
	if got := node.LoginLink(); got != "" {
		t.Errorf("LoginLink() after joining = %q, want none", got)
	}
	where := "humhive: on the local test tailnet; the store page is at https://" + node.Domain() + "/\n"
	waitFor(t, "where the store page is", func() bool {
		return strings.HasPrefix(out.String(), want+where) && strings.Contains(out.String(), "a family member, Sam, has the store page")
	})
	// The login page stays up, and a second visit is harmless.
	res, err = http.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	cancel()
	if err := <-served; !errors.Is(err, context.Canceled) {
		t.Errorf("Serve = %v, want context.Canceled", err)
	}
	if _, err := http.Get(link); err == nil {
		t.Error("the login page answered after Serve returned, want it closed")
	}
}

func TestLocalTailnetStoppedBeforeTheLoginDoesntJoin(t *testing.T) {
	node := NewLocalTailnet(io.Discard, env("1"))
	cancel, served := serveInBackground(t, node)
	waitFor(t, "the login link", func() bool { return node.LoginLink() != "" })

	cancel()

	if err := <-served; !errors.Is(err, context.Canceled) {
		t.Errorf("Serve = %v, want context.Canceled", err)
	}
	if node.LoginLink() != "" || node.Domain() != "" {
		t.Errorf("after Serve: LoginLink() = %q, Domain() = %q; want neither", node.LoginLink(), node.Domain())
	}
}

// It records who joined before it serves; when that fails, it doesn't.
func TestLocalTailnetFailsWhenItCantRecordWhoJoined(t *testing.T) {
	boom := errors.New("boom")
	node := NewLocalTailnet(io.Discard, noEnv)

	err := node.Serve(t.Context(), http.NotFoundHandler(), func(context.Context, core.Person) error { return boom })

	if want := "record who joined the store: boom"; err == nil || err.Error() != want || node.Domain() != "" {
		t.Errorf("Serve = %v with Domain() %q, want %q and not joined", err, node.Domain(), want)
	}
}
