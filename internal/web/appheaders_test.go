package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The app headers' checklist (appHeaderChecklist), written out again here
// so the tests don't trust the table they check.
const (
	lockedCSP = "default-src 'none'; frame-ancestors 'none'"
	// The app page's CSP, the same for every app: scripts only from its own
	// origin, with no hash sources (ADR 0031).
	documentCSP = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; manifest-src 'self'; " +
		"worker-src 'none'; form-action 'none'; base-uri 'none'; object-src 'none'; frame-src 'none'; " +
		"frame-ancestors 'none'"
)

var checklist = []struct{ name, value string }{
	{"Content-Security-Policy", ""}, // lockedCSP, or the page's own
	{"X-Content-Type-Options", "nosniff"},
	{"Origin-Agent-Cluster", "?1"},
	{"Referrer-Policy", "no-referrer"},
	{"X-Frame-Options", "DENY"},
	{"Cross-Origin-Opener-Policy", "same-origin"},
}

// The checklist above names the same headers as appHeaderChecklist, so a
// header added there without a test here fails.
func TestTheChecklistNamesEveryAppHeader(t *testing.T) {
	var got, want []string
	for _, rule := range appHeaderChecklist {
		got = append(got, rule.name)
	}
	for _, rule := range checklist {
		want = append(want, rule.name)
	}
	assert.Equal(t, want, got, "the test's checklist, appHeaderChecklist")
}

// checkAppHeaders checks every rule of the checklist on w, with csp as the
// Content-Security-Policy.
func checkAppHeaders(t *testing.T, what string, w *httptest.ResponseRecorder, csp string) {
	t.Helper()
	for _, rule := range checklist {
		want := rule.value
		if rule.name == "Content-Security-Policy" {
			want = csp
		}
		assert.Equal(t, []string{want}, w.Header().Values(rule.name), "%s: %s", what, rule.name)
	}
}

// Every response on an app's port follows the checklist: the page with its
// own CSP, everything else with the locked one.
func TestEveryAppResponseFollowsTheChecklist(t *testing.T) {
	service, _ := newStore(t)
	deploy(t, service, "<!doctype html><title>Todo</title><script>go()</script>")
	h := Loopback(NewAppHandler(service, 8400))
	page := documentCSP
	script := "/__inline/" + hexSHA("go()") + ".js"
	for _, route := range []struct {
		method, path string
		code         int
		csp          string
	}{
		{http.MethodGet, "/", http.StatusOK, page},
		{http.MethodHead, "/", http.StatusOK, page},
		{http.MethodGet, script, http.StatusOK, lockedCSP},
		{http.MethodHead, script, http.StatusOK, lockedCSP},
		{http.MethodGet, "/__inline/" + hexSHA("other()") + ".js", http.StatusNotFound, lockedCSP},
		{http.MethodGet, "/manifest.webmanifest", http.StatusOK, lockedCSP},
		{http.MethodGet, "/icon-192.png", http.StatusOK, lockedCSP},
		{http.MethodGet, "/icon-512.png", http.StatusOK, lockedCSP},
		{http.MethodGet, "/other.js", http.StatusNotFound, lockedCSP},
		{http.MethodGet, "/graphql", http.StatusNotFound, lockedCSP},
		{http.MethodGet, "/apps/todo/", http.StatusNotFound, lockedCSP},
		{http.MethodPost, "/", http.StatusMethodNotAllowed, lockedCSP},
		{http.MethodPost, script, http.StatusMethodNotAllowed, lockedCSP},
	} {
		r := httptest.NewRequest(route.method, route.path, nil)
		r.Host = "localhost:8400"

		w := serve(h, r)

		what := route.method + " " + route.path
		assert.Equal(t, route.code, w.Code, what)
		checkAppHeaders(t, what, w, route.csp)
	}
	// A removed app's port serves nothing, with the headers.
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "localhost:8401"
	w := serve(Loopback(NewAppHandler(service, 8401)), r)
	assert.Equal(t, http.StatusNotFound, w.Code, "GET / on a port with no app")
	checkAppHeaders(t, "GET / on a port with no app", w, lockedCSP)
}

// The guards' refusals and a store that fails carry the headers too.
func TestAppRefusalsAndErrorsFollowTheChecklist(t *testing.T) {
	service, store := newStore(t)
	deploy(t, service, "<title>Todo</title>")
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "localhost:8400"

	w := serve(NewAppHandler(service, 8400), r)
	assert.Equal(t, http.StatusForbidden, w.Code, "no caller")
	checkAppHeaders(t, "no caller", w, lockedCSP)
	h := Loopback(NewAppHandler(service, 8400))
	r.Host = "evil.example:8400"
	w = serve(h, r)
	assert.Equal(t, http.StatusMisdirectedRequest, w.Code, "Host evil.example")
	checkAppHeaders(t, "Host evil.example", w, lockedCSP)
	store.Close()
	r.Host = "localhost:8400"
	w = serve(h, r)
	assert.Equal(t, http.StatusInternalServerError, w.Code, "closed store")
	checkAppHeaders(t, "closed store", w, lockedCSP)
}

// The store's own listener keeps its own headers: the store page, the API
// and the old app links, which are the store's answers on its own origin
// and serve no app.
func TestTheAppHeadersStayOnTheAppsPorts(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title>")
	for what, w := range map[string]*httptest.ResponseRecorder{
		"GET /": get(h, "/", "localhost"), "GET /apps/todo/": get(h, "/apps/todo/", "localhost"),
		"GET /apps/nope/": get(h, "/apps/nope/", "localhost"), "the API": serve(h, apiRequest("localhost", true)),
	} {
		assert.Empty(t, w.Header().Get("Cross-Origin-Opener-Policy"), "%s: Cross-Origin-Opener-Policy", what)
	}
	assert.Equal(t, "frame-ancestors 'none'", get(h, "/", "localhost").Header().Get("Content-Security-Policy"),
		"the store page's CSP")
}
