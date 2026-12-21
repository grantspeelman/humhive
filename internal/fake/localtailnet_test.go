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

// serveInBackground runs node.Serve, serving nothing on the store's
// addresses and echoing who calls on the apps', and recording no one, until
// the returned cancel; Serve's error comes on served.
func serveInBackground(t *testing.T, node *LocalTailnet) (cancel context.CancelFunc, served chan error) {
	ctx, cancel := context.WithCancel(t.Context())
	served = make(chan error, 1)
	go func() {
		served <- node.Serve(ctx, http.NotFoundHandler(), echoApp, func(context.Context, core.Person) error { return nil })
	}()
	return cancel, served
}

// echoApp is the handler of the app on the port: it answers with the port
// and who is calling.
func echoApp(port int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := core.CallerOf(r.Context())
		fmt.Fprintf(w, "app %d to %s", port, c.Login)
	})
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
		}), echoApp, joined)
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

	err := node.Serve(t.Context(), http.NotFoundHandler(), echoApp, func(context.Context, core.Person) error { return boom })

	if want := "record who joined the store: boom"; err == nil || err.Error() != want || node.Domain() != "" {
		t.Errorf("Serve = %v with Domain() %q, want %q and not joined", err, node.Domain(), want)
	}
}

// appAddresses waits for the line that says where the app port is, and
// returns the owner's address of it and the family member's.
func appAddresses(t *testing.T, out *syncBuffer, port int) (owner, family string) {
	t.Helper()
	line := regexp.MustCompile(fmt.Sprintf(`(?m)^humhive: on the local test tailnet; app port %d is at https://(127\.0\.0\.1:\d+)/, `+
		`and a family member, Sam, has it at https://(127\.0\.0\.1:\d+)/$`, port))
	waitFor(t, fmt.Sprintf("app port %d's line", port), func() bool { return line.MatchString(out.String()) })
	m := line.FindStringSubmatch(out.String())
	return m[1], m[2]
}

// getApp fetches / at the address, or says why it couldn't.
func getApp(t *testing.T, address string) string {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	defer client.CloseIdleConnections()
	res, err := client.Get("https://" + address + "/")
	if err != nil {
		return "error: " + err.Error()
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return string(body)
}

// Each app port asked for gets a loopback port for the owner and one for
// the family member, opened once it serves, closed when stopped (keeping the address it had).
func TestLocalTailnetServesEachAppPortForTheOwnerAndTheFamily(t *testing.T) {
	var out syncBuffer
	node := NewLocalTailnet(&out, noEnv)
	node.ServeApp(8400)
	node.StopApp(8402)
	if got := node.AppHost(8400); got != "" {
		t.Errorf("AppHost(8400) before serving = %q, want none", got)
	}
	cancel, served := serveInBackground(t, node)

	owner, family := appAddresses(t, &out, 8400)
	if owner == family || node.AppHost(8400) != owner {
		t.Fatalf("app port 8400 is at %s and %s, AppHost(8400) = %q; want two addresses, the owner's its host",
			owner, family, node.AppHost(8400))
	}
	if got := getApp(t, owner); got != "app 8400 to gman@example.com" {
		t.Errorf("app port 8400 for the owner = %q, want the app, to Gman", got)
	}
	if got := getApp(t, family); got != "app 8400 to sam@example.com" {
		t.Errorf("app port 8400 for the family = %q, want the app, to Sam", got)
	}

	// A port asked for while it serves opens at once, once.
	node.ServeApp(8401)
	node.ServeApp(8401)
	owner1, _ := appAddresses(t, &out, 8401)
	if got := getApp(t, owner1); got != "app 8401 to gman@example.com" {
		t.Errorf("app port 8401 = %q, want the app", got)
	}
	if n := strings.Count(out.String(), "app port 8401 is at"); n != 1 {
		t.Errorf("app port 8401 was opened %d times, want once", n)
	}

	// A stopped port keeps the address it had, for the removed app's link.
	node.StopApp(8400)
	if got := node.AppHost(8400); got != owner {
		t.Errorf("AppHost(8400) once stopped = %q, want the address it had, %s", got, owner)
	}
	for _, address := range []string{owner, family} {
		if got := getApp(t, address); !strings.HasPrefix(got, "error: ") {
			t.Errorf("app port 8400 at %s once stopped = %q, want nothing listening", address, got)
		}
	}

	cancel()
	if err := <-served; !errors.Is(err, context.Canceled) {
		t.Errorf("Serve = %v, want context.Canceled", err)
	}
	if got := node.AppHost(8401); got != "" {
		t.Errorf("AppHost(8401) after Serve = %q, want none", got)
	}
	if got := getApp(t, owner1); !strings.HasPrefix(got, "error: ") {
		t.Errorf("app port 8401 after Serve = %q, want nothing listening", got)
	}

	// Served again, it opens the ports it still has, and not the stopped one.
	out = syncBuffer{}
	cancel, served = serveInBackground(t, node)
	again, _ := appAddresses(t, &out, 8401)
	if got := getApp(t, again); got != "app 8401 to gman@example.com" {
		t.Errorf("app port 8401 served again = %q, want the app", got)
	}
	cancel()
	<-served
	if strings.Contains(out.String(), "app port 8400") {
		t.Errorf("served again, it said %q, want app port 8400 left closed", out.String())
	}
}
