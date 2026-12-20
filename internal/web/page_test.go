package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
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

			if w.Code != http.StatusOK || w.Body.String() != want.body {
				t.Errorf("GET %s on %s = %d %q, want 200 %q", path, host, w.Code, w.Body, want.body)
			}
			for k, want := range map[string]string{
				"Content-Type":            want.contentType,
				"X-Content-Type-Options":  "nosniff",
				"Cache-Control":           "no-cache",
				"X-Frame-Options":         "DENY",
				"Content-Security-Policy": "frame-ancestors 'none'",
			} {
				if got := w.Header().Get(k); got != want {
					t.Errorf("GET %s: %s = %q, want %q", path, k, got, want)
				}
			}
			if etag := w.Header().Get("ETag"); len(etag) != 34 || !strings.HasPrefix(etag, `"`) {
				t.Errorf("GET %s: ETag = %q, want a quoted hash", path, etag)
			}
		}
	}
}

func TestTheStorePageRevalidates(t *testing.T) {
	h, _ := newHandler(t)
	etag := get(h, "/main.dart.js", "localhost").Header().Get("ETag")

	r := httptest.NewRequest(http.MethodGet, "/main.dart.js", nil)
	r.Host = "localhost"
	r.Header.Set("If-None-Match", etag)
	if w := serve(h, r); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("GET with the ETag = %d %q, want 304 and no body", w.Code, w.Body)
	}
	if other := get(h, "/flutter_bootstrap.js", "localhost").Header().Get("ETag"); other == etag {
		t.Errorf("two different files have the same ETag %s", etag)
	}

	r = httptest.NewRequest(http.MethodHead, "/", nil)
	r.Host = "localhost"
	if w := serve(h, r); w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Errorf("HEAD / = %d %q, want 200 and no body", w.Code, w.Body)
	}
}

func TestTheStorePageGetsTheHostCheck(t *testing.T) {
	h, _ := newHandler(t)
	for _, path := range []string{"/", "/main.dart.js"} {
		if w := get(h, path, "evil.example"); w.Code != http.StatusMisdirectedRequest {
			t.Errorf("GET %s with Host evil.example: %d, want 421", path, w.Code)
		}
	}
}

func TestTheStorePageNotFound(t *testing.T) {
	h, _ := newHandler(t)
	for _, path := range []string{"/nope.js", "/canvaskit/", "/canvaskit", "/graphql/x", "/placeholder.txt"} {
		w := get(h, path, "localhost")
		if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "rake build") {
			t.Errorf("GET %s = %d %q, want a plain 404", path, w.Code, w.Body)
		}
		if w.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("GET %s: X-Frame-Options = %q, want DENY", path, w.Header().Get("X-Frame-Options"))
		}
	}
}

func TestABuildWithoutTheStorePage(t *testing.T) {
	service, _ := newStore(t)
	h := Loopback(storeHandler(service, fstest.MapFS{"placeholder.txt": {Data: []byte("build the page")}}))

	w := get(h, "/", "localhost")

	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "rake build") {
		t.Errorf("GET / without a build = %d %q, want 404 saying how to build it", w.Code, w.Body)
	}
}

func TestNewHandlerServesTheEmbeddedBuild(t *testing.T) {
	service, _ := newStore(t)
	h := Loopback(NewHandler(service))

	// The page, when it was built before go test, or else the 404 that
	// says to build it: either way, the embedded build.
	w := get(h, "/", "localhost")
	built := w.Code == http.StatusOK && strings.Contains(w.Body.String(), "flutter_bootstrap.js")
	unbuilt := w.Code == http.StatusNotFound && strings.Contains(w.Body.String(), "rake build")
	if !built && !unbuilt {
		t.Errorf("GET / = %d %q, want the store page or the 404 saying how to build it", w.Code, w.Body)
	}
	// The placeholder is in every build, but isn't served.
	if w := get(h, "/placeholder.txt", "localhost"); w.Code != http.StatusNotFound {
		t.Errorf("GET /placeholder.txt = %d, want 404", w.Code)
	}
}

func TestOtherMethodsOnThePageAreRefused(t *testing.T) {
	h, _ := newHandler(t)
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("x"))
	r.Host = "localhost"

	if w := serve(h, r); w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, HEAD" ||
		w.Header().Get("Content-Security-Policy") != "frame-ancestors 'none'" {
		t.Errorf("POST / = %d %v, want 405, allowing GET and HEAD, and no framing", w.Code, w.Header())
	}
}
