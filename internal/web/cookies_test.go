package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/storetest"
)

// A browser's full Chromium or Firefox jar fits under Go's default 1 MiB
// header limit, which the store's servers keep (ADR 0037), with room for
// 64 KiB of other headers.
func TestAFullJarFitsGosDefaultHeaderLimit(t *testing.T) {
	jar := len("Cookie: " + storetest.FullCookieJar())

	assert.Greater(t, jar, 720*1024, "a full jar's Cookie header")
	assert.Less(t, jar+64*1024, http.DefaultMaxHeaderBytes, "a full jar's Cookie header with 64 KiB of other headers")
}

// cookieRequest is a request the store or an app answers, as Sam, on the
// store's name on the tailnet.
type cookieRequest struct {
	method, target string
	header         bool // X-Humhive: 1
}

// Every route of the store, and of an app, answers a request carrying a
// browser's full cookie jar just as it answers one without cookies, and
// sets no cookie either way (S7, ADR 0029).
func TestEveryRouteIgnoresAFullCookieJarAndSetsNoCookies(t *testing.T) {
	service := samsTodo(t)
	for name, tc := range map[string]struct {
		handler  http.Handler
		host     string
		requests []cookieRequest
	}{
		"the store": {
			handler: as(sam, storeHandler(service, testPage)),
			host:    domain,
			requests: []cookieRequest{
				{http.MethodGet, "/", false},
				{http.MethodGet, "/index.html", false},
				{http.MethodGet, "/main.dart.js", false},
				{http.MethodHead, "/", false},
				{http.MethodGet, "/nope", false},
				{http.MethodPost, "/", false},
				{http.MethodPost, "/graphql", true},
				{http.MethodPost, "/graphql", false},
				{http.MethodGet, "/apps/todo", false},
				{http.MethodGet, "/apps/todo/notes?day=1", false},
				{http.MethodGet, "/apps/nope/", false},
			},
		},
		"an app": {
			handler: as(sam, NewAppHandler(service, 8400)),
			host:    domain + ":8400",
			requests: []cookieRequest{
				{http.MethodGet, "/", false},
				{http.MethodHead, "/", false},
				{http.MethodGet, samsScript, false},
				{http.MethodHead, samsScript, false},
				{http.MethodGet, "/__inline/" + hexSHA("other()") + ".js", false},
				{http.MethodGet, "/manifest.webmanifest", false},
				{http.MethodGet, "/icon-192.png", false},
				{http.MethodGet, "/icon-512.png", false},
				{http.MethodGet, "/nope", false},
				{http.MethodPost, "/", false},
				{http.MethodPost, "/graphql", true},
			},
		},
		"an app not shared with the caller": {
			handler:  as(kim, NewAppHandler(service, 8400)),
			host:     domain + ":8400",
			requests: []cookieRequest{{http.MethodGet, "/", false}, {http.MethodGet, samsScript, false}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, req := range tc.requests {
				send := func(cookie string) *httptest.ResponseRecorder {
					r := httptest.NewRequest(req.method, "https://"+tc.host+req.target, strings.NewReader(appsQuery))
					r.Header.Set("Content-Type", "application/json")
					if req.header {
						r.Header.Set(Header, "1")
					}
					if cookie != "" {
						r.Header.Set("Cookie", cookie)
					}
					return serve(tc.handler, r)
				}
				without, with := send(""), send(storetest.FullCookieJar())

				what := req.method + " " + req.target
				assert.Equal(t, without.Code, with.Code, what)
				assert.Equal(t, without.Header(), with.Header(), what)
				assert.Equal(t, without.Body.String(), with.Body.String(), what)
				assert.Empty(t, with.Header().Values("Set-Cookie"), what)
				assert.Empty(t, without.Header().Values("Set-Cookie"), what)
			}
		})
	}
}

// Nothing behind dropCookies sees the request's cookies, while the request
// it was given keeps them.
func TestCookiesDontReachTheStore(t *testing.T) {
	var seen *http.Request
	h := dropCookies(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r }))
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Cookie", "session=planted-by-an-app")
	r.Header.Add("Cookie", "other=1")
	r.Header.Set("Accept", "text/html")

	serve(h, r)

	require.NotNil(t, seen)
	assert.Empty(t, seen.Header.Values("Cookie"))
	assert.Empty(t, seen.Cookies())
	assert.Equal(t, "text/html", seen.Header.Get("Accept"), "the other headers")
	assert.Equal(t, []string{"session=planted-by-an-app", "other=1"}, r.Header.Values("Cookie"), "the caller's request")
}

// Both handlers put their routes behind guarded, which drops the Cookie
// header first: the routes never see it.
func TestBothHandlersRoutesGetNoCookies(t *testing.T) {
	service := samsTodo(t)
	for name, tc := range map[string]struct {
		wrap func(*core.Service, http.Handler) http.Handler
		host string
	}{
		"the store": {wrapStore, domain},
		"an app":    {wrapApp, domain + ":8400"},
	} {
		t.Run(name, func(t *testing.T) {
			var seen []string
			routes := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				seen = append(seen, r.Header.Get("Cookie"))
			})
			r := httptest.NewRequest(http.MethodGet, "https://"+tc.host+"/", nil)
			r.Header.Set("Cookie", "session=planted-by-an-app")

			serve(as(sam, tc.wrap(service, routes)), r)

			assert.Equal(t, []string{""}, seen, "the Cookie header the routes saw")
		})
	}
}

// Over a real connection, a server with Go's default header limit takes a
// full jar and turns away a Cookie header past the limit with 431.
func TestADefaultServerTakesAFullJar(t *testing.T) {
	srv := httptest.NewServer(Loopback(NewAppHandler(samsTodo(t), 8400)))
	defer srv.Close() // MaxHeaderBytes unset: Go's default
	send := func(cookie string) (int, string) {
		r, err := http.NewRequest(http.MethodGet, srv.URL+"/", nil)
		require.NoError(t, err)
		r.Header.Set("Cookie", cookie)
		resp, err := srv.Client().Do(r)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.StatusCode, string(body)
	}

	code, body := send(storetest.FullCookieJar())
	assert.Equal(t, http.StatusOK, code, "GET / with a full jar")
	assert.Contains(t, body, "<title>Todo</title>", "GET / with a full jar")

	code, _ = send(strings.Repeat("x", http.DefaultMaxHeaderBytes+8192))
	assert.Equal(t, http.StatusRequestHeaderFieldsTooLarge, code, "GET / with a Cookie header past the limit")
}
