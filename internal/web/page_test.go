package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
)

// testPage stands in for the store page's web build in the tests, so they
// don't depend on whether the page has been built into internal/storepage.
var testPage = fstest.MapFS{
	"index.html":               {Data: []byte("<!doctype html><title>Humhive</title>")},
	"flutter_bootstrap.js":     {Data: []byte("load();")},
	"main.dart.js":             {Data: []byte("main();")},
	"manifest.json":            {Data: []byte("{}")},
	"canvaskit/canvaskit.wasm": {Data: []byte("\x00asm")},
	"icons/Icon-192.png":       {Data: []byte("\x89PNG")},
	"assets/fonts/x.otf":       {Data: []byte("OTTO")},
	"assets/fonts/y.ttf":       {Data: []byte("\x00\x01")},
	"assets/NOTICES":           {Data: []byte("licences")},
	"assets/shaders/a.frag":    {Data: []byte("shader")},
	"version.txt":              {Data: []byte("1")},
	"placeholder.txt":          {Data: []byte("build the page")},
}

func get(h http.Handler, path string, host string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Host = host
	return serve(h, r)
}

func TestServesTheStorePage(t *testing.T) {
	h, _ := newHandler(t)
	for path, want := range map[string]struct{ body, contentType string }{
		"/":                         {"<!doctype html><title>Humhive</title>", "text/html; charset=utf-8"},
		"/index.html":               {"<!doctype html><title>Humhive</title>", "text/html; charset=utf-8"},
		"/flutter_bootstrap.js":     {"load();", "text/javascript; charset=utf-8"},
		"/main.dart.js":             {"main();", "text/javascript; charset=utf-8"},
		"/manifest.json":            {"{}", "application/json"},
		"/canvaskit/canvaskit.wasm": {"\x00asm", "application/wasm"},
		"/icons/Icon-192.png":       {"\x89PNG", "image/png"},
		"/assets/fonts/x.otf":       {"OTTO", "font/otf"},
		"/assets/fonts/y.ttf":       {"\x00\x01", "font/ttf"},
		"/assets/NOTICES":           {"licences", "application/octet-stream"},
		"/assets/shaders/a.frag":    {"shader", "application/octet-stream"},
		"/version.txt":              {"1", "text/plain; charset=utf-8"},
	} {
		// On localhost and on the tailnet alike.
		for _, host := range []string{"localhost:4747", domain} {
			w := get(h, path, host)

			assert.Equal(t, http.StatusOK, w.Code, "GET %s on %s", path, host)
			assert.Equal(t, want.body, w.Body.String(), "GET %s on %s", path, host)
			for k, want := range map[string]string{
				"Content-Type":            want.contentType,
				"X-Content-Type-Options":  "nosniff",
				"Cache-Control":           "no-cache",
				"X-Frame-Options":         "DENY",
				"Content-Security-Policy": "frame-ancestors 'none'",
			} {
				assert.Equal(t, want, w.Header().Get(k), "GET %s on %s: %s", path, host, k)
			}
			etag := w.Header().Get("ETag")
			assert.Len(t, etag, 34, "GET %s on %s: ETag, want a quoted hash", path, host)
			assert.True(t, strings.HasPrefix(etag, `"`), "GET %s on %s: ETag %q, want a quoted hash", path, host, etag)
		}
	}
}

func TestTheStorePageRevalidates(t *testing.T) {
	h, _ := newHandler(t)
	etag := get(h, "/main.dart.js", "localhost").Header().Get("ETag")

	r := httptest.NewRequest(http.MethodGet, "/main.dart.js", nil)
	r.Host = "localhost"
	r.Header.Set("If-None-Match", etag)
	w := serve(h, r)
	assert.Equal(t, http.StatusNotModified, w.Code, "GET with the ETag")
	assert.Empty(t, w.Body.String(), "GET with the ETag")
	other := get(h, "/flutter_bootstrap.js", "localhost").Header().Get("ETag")
	assert.NotEqual(t, etag, other, "two different files have the same ETag")

	r = httptest.NewRequest(http.MethodHead, "/", nil)
	r.Host = "localhost"
	w = serve(h, r)
	assert.Equal(t, http.StatusOK, w.Code, "HEAD /")
	assert.Empty(t, w.Body.String(), "HEAD /")
}

func TestTheStorePageGetsTheHostCheck(t *testing.T) {
	h, _ := newHandler(t)
	for _, path := range []string{"/", "/main.dart.js"} {
		assert.Equal(t, http.StatusMisdirectedRequest, get(h, path, "evil.example").Code, "GET %s with Host evil.example", path)
	}
}

func TestTheStorePageNotFound(t *testing.T) {
	h, _ := newHandler(t)
	for _, path := range []string{"/nope.js", "/canvaskit/", "/canvaskit", "/graphql/x", "/placeholder.txt"} {
		w := get(h, path, "localhost")
		assert.Equal(t, http.StatusNotFound, w.Code, "GET %s", path)
		assert.NotContains(t, w.Body.String(), "rake build", "GET %s, want a plain 404", path)
		assert.Equal(t, "DENY", w.Header().Get("X-Frame-Options"), "GET %s", path)
	}
}

func TestABuildWithoutTheStorePage(t *testing.T) {
	service, _ := newStore(t)
	h := Loopback(storeHandler(service, fstest.MapFS{"placeholder.txt": {Data: []byte("build the page")}}))

	w := get(h, "/", "localhost")

	assert.Equal(t, http.StatusNotFound, w.Code, "GET / without a build")
	assert.Contains(t, w.Body.String(), "rake build", "GET / without a build, want how to build it")
}

func TestNewHandlerServesTheEmbeddedBuild(t *testing.T) {
	service, _ := newStore(t)
	h := Loopback(NewHandler(service))

	// The page, when it was built before go test, or else the 404 that
	// says to build it: either way, the embedded build.
	w := get(h, "/", "localhost")
	built := w.Code == http.StatusOK && strings.Contains(w.Body.String(), "flutter_bootstrap.js")
	unbuilt := w.Code == http.StatusNotFound && strings.Contains(w.Body.String(), "rake build")
	// Either outcome is right, so no one specific assertion fits.
	assert.True(t, built || unbuilt, "GET / = %d %q, want the store page or the 404 saying how to build it", w.Code, w.Body)
	// The placeholder is in every build, but isn't served.
	assert.Equal(t, http.StatusNotFound, get(h, "/placeholder.txt", "localhost").Code, "GET /placeholder.txt")
}

func TestOtherMethodsOnThePageAreRefused(t *testing.T) {
	h, _ := newHandler(t)
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("x"))
	r.Host = "localhost"

	w := serve(h, r)

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	assert.Equal(t, "GET, HEAD", w.Header().Get("Allow"))
	assert.Equal(t, "frame-ancestors 'none'", w.Header().Get("Content-Security-Policy"))
}
