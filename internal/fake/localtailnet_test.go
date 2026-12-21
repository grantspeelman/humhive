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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	require.Eventually(t, cond, 10*time.Second, 10*time.Millisecond, "timed out waiting for %s", what)
}

func TestLocalTailnetServesOverHTTPSAtItsDomain(t *testing.T) {
	var out syncBuffer
	node := NewLocalTailnet(&out, noEnv)
	require.Empty(t, node.Domain(), "Domain() before serving")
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
	require.Regexp(t, `^127\.0\.0\.1:\d+$`, domain)
	// Then the family member's address, on a port of its own.
	lines := regexp.MustCompile(`^humhive: joining a local test tailnet on 127\.0\.0\.1 \(the e2e build\), not Tailscale\n` +
		`humhive: on the local test tailnet; the store page is at https://` + regexp.QuoteMeta(domain) + `/\n` +
		`humhive: on the local test tailnet; a family member, Sam, has the store page at https://(127\.0\.0\.1:\d+)/\n$`)
	for !lines.MatchString(out.String()) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	m := lines.FindStringSubmatch(out.String())
	require.NotNil(t, m, "output = %q, want where the store page is for the owner and for Sam", out.String())
	family := m[1]
	require.NotEqual(t, domain, family, "Sam's address, want a port of its own")

	// A client that doesn't trust the certificate makes a handshake error,
	// which isn't logged.
	_, err := http.Get("https://" + domain + "/")
	assert.Error(t, err, "GET without trusting the certificate")

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	get := func(address, host string) string {
		t.Helper()
		r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+address+"/", nil)
		require.NoError(t, err)
		r.Host = host
		res, err := client.Do(r)
		require.NoError(t, err)
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		return string(body)
	}
	// Every caller on its address is Owner, the login it joined as, and on
	// the family member's, Sam, whatever Host either names.
	assert.Equal(t, "hello from "+domain+" to gman@example.com <nil>", get(domain, domain), "GET /, want the handler's reply to Owner")
	assert.Equal(t, "hello from "+family+" to sam@example.com <nil>", get(family, family), "GET / on the family member's address, want the handler's reply to Sam")
	assert.Equal(t, "hello from "+domain+" to sam@example.com <nil>", get(family, domain), "GET / on the family member's address, naming the owner's, want the handler's reply to Sam")
	assert.Equal(t, "hello from "+family+" to gman@example.com <nil>", get(domain, family), "GET / naming the family member's address, want the handler's reply to Owner")
	client.CloseIdleConnections()
	owner, _ := joinedAs.Load("owner")
	assert.Equal(t, Owner, owner, "joined as")
	assert.Equal(t, Owner, node.Owner())

	cancel()
	assert.ErrorIs(t, <-served, context.Canceled, "Serve")
	assert.NotContains(t, out.String(), "on the local tailnet:", "the server logged an error")
}

func TestLocalTailnetLogsOtherServerErrors(t *testing.T) {
	var out bytes.Buffer
	w := withoutHandshakeErrors{&out}

	w.Write([]byte("x: http: TLS handshake error from 127.0.0.1:1: remote error\n"))
	n, err := w.Write([]byte("x: http: panic serving\n"))
	require.NoError(t, err)
	assert.Equal(t, 23, n)

	assert.Equal(t, "x: http: panic serving\n", out.String(), "logged, want only the other error")
}

func TestLocalTailnetNeedsALoginOnlyWithLoginEnvSetTo1(t *testing.T) {
	for value, want := range map[string]bool{"1": true, "": false, "0": false, "yes": false} {
		assert.Equal(t, want, NewLocalTailnet(io.Discard, env(value)).needsLogin, "needsLogin with %s=%q", LoginEnv, value)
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
	require.Regexp(t, `^http://127\.0\.0\.1:\d+/login$`, link)
	want := "humhive: joining a local test tailnet on 127.0.0.1 (the e2e build), not Tailscale\n" +
		"humhive: to put the store on your tailnet, open this link and log in to Tailscale: " + link + "\n"
	waitFor(t, "the login line", func() bool { return out.String() == want })
	// It waits for the login.
	time.Sleep(50 * time.Millisecond)
	require.Empty(t, node.Domain(), "before the login, want it still waiting")
	require.Equal(t, want, out.String(), "before the login, want it still waiting")

	res, err := http.Get(link)
	require.NoError(t, err)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	assert.Contains(t, string(body), "Logged in", "the login page")
	assert.Equal(t, "text/html; charset=utf-8", res.Header.Get("Content-Type"), "the login page")

	waitFor(t, "the join", func() bool { return node.Domain() != "" })
	assert.Empty(t, node.LoginLink(), "LoginLink() after joining")
	where := "humhive: on the local test tailnet; the store page is at https://" + node.Domain() + "/\n"
	waitFor(t, "where the store page is", func() bool {
		return strings.HasPrefix(out.String(), want+where) && strings.Contains(out.String(), "a family member, Sam, has the store page")
	})
	// The login page stays up, and a second visit is harmless.
	res, err = http.Get(link)
	require.NoError(t, err)
	res.Body.Close()

	cancel()
	assert.ErrorIs(t, <-served, context.Canceled, "Serve")
	_, err = http.Get(link)
	assert.Error(t, err, "the login page answered after Serve returned, want it closed")
}

func TestLocalTailnetStoppedBeforeTheLoginDoesntJoin(t *testing.T) {
	node := NewLocalTailnet(io.Discard, env("1"))
	cancel, served := serveInBackground(t, node)
	waitFor(t, "the login link", func() bool { return node.LoginLink() != "" })

	cancel()

	assert.ErrorIs(t, <-served, context.Canceled, "Serve")
	assert.Empty(t, node.LoginLink(), "LoginLink() after Serve")
	assert.Empty(t, node.Domain(), "Domain() after Serve")
}

// It records who joined before it serves; when that fails, it doesn't.
func TestLocalTailnetFailsWhenItCantRecordWhoJoined(t *testing.T) {
	boom := errors.New("boom")
	node := NewLocalTailnet(io.Discard, noEnv)

	err := node.Serve(t.Context(), http.NotFoundHandler(), func(context.Context, core.Person) error { return boom })

	assert.EqualError(t, err, "record who joined the store: boom", "Serve")
	assert.Empty(t, node.Domain(), "Domain(), want not joined")
}
