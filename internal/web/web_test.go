package web

import (
	"bytes"
	"context"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
)

const appsQuery = `{"query":"{ apps { slug } }"}`

func newStore(t *testing.T) (*core.Service, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return core.NewService(store, &fake.Clock{T: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)}, &fake.IDs{},
		fake.NewTailnet(fake.TailnetDomain)), store
}

func newHandler(t *testing.T) (http.Handler, *core.Service) {
	t.Helper()
	service, _ := newStore(t)
	return Loopback(storeHandler(service, testPage)), service
}

// deploy adds an app from doc, as the MCP server does on the laptop.
func deploy(t *testing.T, service *core.Service, doc string) {
	t.Helper()
	_, err := service.Deploy(onLaptop(t), []byte(doc))
	if err != nil {
		t.Fatalf("Deploy(%q): %v", doc, err)
	}
}

// onLaptop is the test's context with a caller on the store's laptop.
func onLaptop(t *testing.T) context.Context {
	return core.WithCaller(t.Context(), core.Caller{Loopback: true})
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func apiRequest(host string, header bool) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(appsQuery))
	r.Host = host
	r.Header.Set("Content-Type", "application/json")
	if header {
		r.Header.Set("X-Humhive", "1")
	}
	return r
}

const domain = "humhive.tail-test.ts.net"

func TestAllowedHosts(t *testing.T) {
	for _, host := range []string{
		"localhost", "localhost:4747", "LocalHost:4747", "127.0.0.1", "127.0.0.1:4747", "127.0.0.1:9999",
		domain, domain + ":443", "HumHive.Tail-Test.ts.net",
	} {
		if !allowedHost(host, domain) {
			t.Errorf("allowedHost(%q, %q) = false, want true", host, domain)
		}
	}
	for _, host := range []string{
		"", "evil.example", "evil.example:4747", "localhost.evil.example", "127.0.0.1.nip.io:4747",
		"[::1]:4747", "0.0.0.0:4747", "192.168.1.10:4747", "humhive.other.ts.net", "humhive",
		domain + ".evil.example", "evil." + domain, domain + ".", ":443",
	} {
		if allowedHost(host, domain) {
			t.Errorf("allowedHost(%q, %q) = true, want false", host, domain)
		}
	}
	// Before the store has joined the tailnet it has no name there, and an
	// empty Host mustn't match it.
	for _, host := range []string{"", ":443", domain} {
		if allowedHost(host, "") {
			t.Errorf("allowedHost(%q, \"\") = true, want false", host)
		}
	}
}

func TestAPIAcceptsLocalHostsWithTheHeader(t *testing.T) {
	h, _ := newHandler(t)
	for _, host := range []string{"localhost", "localhost:4747", "127.0.0.1", "127.0.0.1:4747"} {
		w := serve(h, apiRequest(host, true))

		if w.Code != http.StatusOK || w.Body.String() != `{"data":{"apps":[]}}` {
			t.Errorf("Host %q: %d %q, want 200 and the apps", host, w.Code, w.Body)
		}
	}
}

// The store's name on the tailnet is a Host it answers to, with or without
// the port, once it has joined (S4).
func TestAPIAndAppsAcceptTheTailnetName(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title>")
	for _, host := range []string{domain, domain + ":443"} {
		if w := serve(h, apiRequest(host, true)); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"slug":"todo"`) {
			t.Errorf("API with Host %q: %d %q, want 200 and the apps", host, w.Code, w.Body)
		}
		r := httptest.NewRequest(http.MethodGet, "https://"+host+"/apps/todo/", nil)
		if w := serve(h, r); w.Code != http.StatusOK {
			t.Errorf("GET https://%s/apps/todo/ = %d, want 200", host, w.Code)
		}
	}
}

func TestTheTailnetNameIsRejectedBeforeJoining(t *testing.T) {
	store, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	h := Loopback(NewHandler(core.NewService(store, &fake.Clock{}, &fake.IDs{}, fake.NewTailnet(""))))

	if w := serve(h, apiRequest(domain, true)); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("Host %q before joining: %d, want 421", domain, w.Code)
	}
	if w := serve(h, apiRequest("localhost:4747", true)); w.Code != http.StatusOK {
		t.Errorf("Host localhost:4747 before joining: %d, want 200", w.Code)
	}
}

func TestAPIRejectsOtherHosts(t *testing.T) {
	h, _ := newHandler(t)
	for _, host := range []string{
		"evil.example", "evil.example:4747", "attacker.test:4747",
		// Names that start like an allowed one, or resolve to it, but aren't it.
		"localhost.evil.com", "localhost.evil.com:4747", "127.0.0.1.nip.io", "127.0.0.1.nip.io:4747",
		"localhost.", "localhost.:4747", "[::1]", "[::1]:4747", "",
	} {
		w := serve(h, apiRequest(host, true))

		if w.Code != http.StatusMisdirectedRequest {
			t.Errorf("Host %q: %d, want 421", host, w.Code)
		}
	}
}

func TestAPIRejectsAMissingOrWrongHeader(t *testing.T) {
	h, _ := newHandler(t)
	wrong := apiRequest("localhost:4747", false)
	wrong.Header.Set("X-Humhive", "yes")

	for name, r := range map[string]*http.Request{
		"missing": apiRequest("localhost:4747", false),
		"wrong":   wrong,
	} {
		w := serve(h, r)

		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "X-Humhive: 1") {
			t.Errorf("%s header: %d %q, want 403 naming the header", name, w.Code, w.Body)
		}
	}
}

// What a cross-site form could send: a multipart upload without the header.
func TestUploadWithoutTheHeaderIsRejected(t *testing.T) {
	h, service := newHandler(t)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("operations", `{"query":"mutation($f: Upload!) { deployApp(file: $f) { slug } }","variables":{"f":null}}`)
	mw.WriteField("map", `{"0":["variables.f"]}`)
	part, _ := mw.CreateFormFile("0", "app.html")
	io.WriteString(part, "<title>Sneaky</title>")
	mw.Close()
	r := httptest.NewRequest(http.MethodPost, "/graphql", &body)
	r.Host = "localhost:4747"
	r.Header.Set("Content-Type", mw.FormDataContentType())

	w := serve(h, r)

	if w.Code != http.StatusForbidden {
		t.Errorf("upload without the header: %d, want 403", w.Code)
	}
	if apps, _ := service.Apps(t.Context()); len(apps) != 0 {
		t.Errorf("the upload added %+v", apps)
	}
}

func TestAppsGetTheHostCheckToo(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title>")
	r := httptest.NewRequest(http.MethodGet, "/apps/todo/", nil)
	r.Host = "evil.example"

	if w := serve(h, r); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("app with Host evil.example: %d, want 421", w.Code)
	}
}

func TestServesAnApp(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<!doctype html><title>Todo</title><h1>Todo</h1>")
	r := httptest.NewRequest(http.MethodGet, "/apps/todo/", nil)
	r.Host = "localhost:4747"

	w := serve(h, r)

	// The page, with the Home Screen tags injected.
	want := `<!doctype html><link rel="manifest" href="manifest.webmanifest">` +
		`<link rel="apple-touch-icon" href="icon-192.png"><title>Todo</title><h1>Todo</h1>`
	if w.Code != http.StatusOK || w.Body.String() != want {
		t.Errorf("GET /apps/todo/ = %d %q, want 200 and %q", w.Code, w.Body, want)
	}
	for k, want := range map[string]string{
		"Content-Type":           "text/html; charset=utf-8",
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-cache",
	} {
		if got := w.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestAppWithoutTheSlashRedirects(t *testing.T) {
	h, _ := newHandler(t)
	r := httptest.NewRequest(http.MethodGet, "/apps/todo", nil)
	r.Host = "localhost"

	w := serve(h, r)

	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/apps/todo/" {
		t.Errorf("GET /apps/todo = %d to %q, want 301 to /apps/todo/", w.Code, w.Header().Get("Location"))
	}
}

func TestNotFound(t *testing.T) {
	h, _ := newHandler(t)
	for _, path := range []string{
		"/apps/nope/", "/apps/nope/other.js", "/apps/",
		"/apps/nope/manifest.webmanifest", "/apps/nope/icon-192.png", "/apps/nope/icon-512.png", "/apps/nope/icon-180.png",
	} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "localhost"

		if w := serve(h, r); w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, w.Code)
		}
	}
}

func TestServesAnAppsManifestAndIcons(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title>")
	manifest, err := service.Manifest(onLaptop(t), "todo")
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]struct {
		contentType, cacheControl string
		size                      int // of the icon; 0 for the manifest
	}{
		// The manifest follows the app's name; the icons only its slug.
		"/apps/todo/manifest.webmanifest": {"application/manifest+json", "no-cache", 0},
		"/apps/todo/icon-192.png":         {"image/png", "public, max-age=604800", 192},
		"/apps/todo/icon-512.png":         {"image/png", "public, max-age=604800", 512},
	} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "localhost:4747"

		w := serve(h, r)

		if w.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, w.Code)
		}
		for k, v := range map[string]string{
			"Content-Type":           want.contentType,
			"X-Content-Type-Options": "nosniff",
			"Cache-Control":          want.cacheControl,
		} {
			if got := w.Header().Get(k); got != v {
				t.Errorf("GET %s: %s = %q, want %q", path, k, got, v)
			}
		}
		if want.size == 0 {
			if w.Body.String() != string(manifest) {
				t.Errorf("GET %s = %q, want %q", path, w.Body, manifest)
			}
			continue
		}
		cfg, err := png.DecodeConfig(w.Body)
		if err != nil || cfg.Width != want.size || cfg.Height != want.size {
			t.Errorf("GET %s = a %dx%d PNG, %v; want %dx%d", path, cfg.Width, cfg.Height, err, want.size, want.size)
		}
	}
}

func TestManifestAndIconsGetTheHostCheckToo(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title>")
	for _, path := range []string{"/apps/todo/manifest.webmanifest", "/apps/todo/icon-192.png", "/apps/todo/icon-512.png"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "evil.example"

		if w := serve(h, r); w.Code != http.StatusMisdirectedRequest {
			t.Errorf("GET %s with Host evil.example: %d, want 421", path, w.Code)
		}
	}
}

func TestStoreFailureIs500(t *testing.T) {
	service, store := newStore(t)
	h := Loopback(NewHandler(service))
	store.Close()
	for _, path := range []string{
		"/apps/todo/", "/apps/todo/__inline/" + strings.Repeat("0", 64) + ".js",
		"/apps/todo/manifest.webmanifest", "/apps/todo/icon-192.png", "/apps/todo/icon-512.png",
	} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "localhost"

		if w := serve(h, r); w.Code != http.StatusInternalServerError {
			t.Errorf("GET %s with a closed store = %d, want 500", path, w.Code)
		}
	}
}

// as returns next with every request's caller set to c, as the tailnet node
// sets it.
func as(c core.Caller, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(core.WithCaller(r.Context(), c)))
	})
}

// Without a caller the store can tell, every route says so and serves
// nothing, whatever the Host: a Host of localhost doesn't make a caller.
func TestACallerTheStoreCantTellGetsNothing(t *testing.T) {
	service, _ := newStore(t)
	deploy(t, service, "<title>Todo</title>")
	for name, h := range map[string]http.Handler{
		"no caller":                          storeHandler(service, testPage),
		"a tailnet caller WhoIs gave no one": as(core.Caller{}, storeHandler(service, testPage)),
		"a tagged device":                    as(core.Caller{Person: core.Person{Name: "tagged-devices"}}, storeHandler(service, testPage)),
	} {
		for _, host := range []string{"localhost:4747", "127.0.0.1", domain} {
			api := serve(h, apiRequest(host, true))
			if api.Code != http.StatusForbidden || api.Header().Get("Content-Type") != "application/json" ||
				api.Body.String() != `{"errors":[{"message":"the store can't tell who you are"}]}`+"\n" {
				t.Errorf("%s, Host %s: API = %d %s %q, want 403 and the GraphQL error", name, host, api.Code,
					api.Header().Get("Content-Type"), api.Body)
			}
			for _, path := range []string{"/", "/main.dart.js", "/apps/todo/", "/apps/todo/manifest.webmanifest", "/apps/todo/icon-192.png", "/nope"} {
				r := httptest.NewRequest(http.MethodGet, path, nil)
				r.Host = host
				w := serve(h, r)
				if w.Code != http.StatusForbidden || w.Body.String() != "humhive: the store can't tell who you are. "+
					"Sign in to Tailscale on this device as yourself, or ask the store's admin.\n" {
					t.Errorf("%s, Host %s: GET %s = %d %q, want 403 saying so", name, host, path, w.Code, w.Body)
				}
			}
		}
	}
}

var (
	sam = core.Caller{Person: core.Person{Login: "sam@example.com", Name: "Sam"}}
	kim = core.Caller{Person: core.Person{Login: "kim@example.com", Name: "Kim"}}
)

// samsScript is the file of the inline script in samsTodo's page.
var samsScript = "/apps/todo/__inline/" + hexSHA("go()") + ".js"

// samsTodo returns a store with an app titled Todo that Sam deployed from
// the tailnet: Just me, as every new app is. Its page has an inline script,
// served as samsScript.
func samsTodo(t *testing.T) *core.Service {
	t.Helper()
	service, _ := newStore(t)
	if _, err := service.Deploy(core.WithCaller(t.Context(), sam), []byte("<title>Todo</title><script>go()</script>")); err != nil {
		t.Fatal(err)
	}
	return service
}

// A tailnet caller WhoIs identified gets the store, like the laptop's.
func TestATailnetCallerGetsTheStore(t *testing.T) {
	service := samsTodo(t)
	h := as(sam, storeHandler(service, testPage))

	if w := serve(h, apiRequest(domain, true)); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"slug":"todo"`) {
		t.Errorf("API = %d %q, want 200 and the apps", w.Code, w.Body)
	}
	r := httptest.NewRequest(http.MethodGet, "https://"+domain+"/apps/todo/", nil)
	if w := serve(h, r); w.Code != http.StatusOK {
		t.Errorf("GET /apps/todo/ = %d, want 200", w.Code)
	}
}

func TestLoopbackCallersAreOnTheLaptop(t *testing.T) {
	var got core.Caller
	var err error
	h := Loopback(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got, err = core.CallerOf(r.Context()) }))

	serve(h, httptest.NewRequest(http.MethodGet, "/", nil))

	if err != nil || got != (core.Caller{Loopback: true}) {
		t.Errorf("caller = %+v, %v; want the laptop's", got, err)
	}
}

// An app that isn't shared with the caller is a plain 403 that says so, and
// names no one; shared with the family, it opens. The inline scripts moved
// out of its page are its own code, so they get the same 403 as the page,
// even at a name that isn't one of them, and the 403 carries the app
// headers' checklist with the locked CSP, like every response under /apps/.
func TestAnAppNotSharedWithTheCallerIsForbidden(t *testing.T) {
	service := samsTodo(t)
	h := as(kim, storeHandler(service, testPage))
	paths := []string{"/apps/todo/", samsScript, "/apps/todo/manifest.webmanifest", "/apps/todo/icon-192.png", "/apps/todo/icon-512.png"}
	refused := append(slices.Clone(paths), "/apps/todo/__inline/"+hexSHA("other()")+".js", "/apps/todo/__inline/not-a-script")

	for _, path := range refused {
		w := serve(h, httptest.NewRequest(http.MethodGet, "https://"+domain+path, nil))

		want := "humhive: that app is not shared with you. If you need it, ask whoever made it to share it with the family.\n"
		if w.Code != http.StatusForbidden || w.Body.String() != want {
			t.Errorf("GET %s as Kim = %d %q, want 403 %q", path, w.Code, w.Body, want)
		}
		for k, v := range map[string]string{
			"Content-Type":           "text/plain; charset=utf-8",
			"X-Content-Type-Options": "nosniff",
			"Cache-Control":          "no-store",
		} {
			if got := w.Header().Get(k); got != v {
				t.Errorf("GET %s as Kim: %s = %q, want %q", path, k, got, v)
			}
		}
		checkAppHeaders(t, "GET "+path+" as Kim", w, lockedCSP)
	}

	if _, err := service.Share(core.WithCaller(t.Context(), sam), "todo", core.Family); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if w := serve(h, httptest.NewRequest(http.MethodGet, "https://"+domain+path, nil)); w.Code != http.StatusOK {
			t.Errorf("GET %s as Kim once shared = %d %q, want 200", path, w.Code, w.Body)
		}
	}
}

// A caller the store can't tell gets the unidentified 403 on an app's
// routes, even for an app shared with the family: Family is everyone the
// store can tell, not anyone at all.
func TestACallerTheStoreCantTellCantOpenAFamilyApp(t *testing.T) {
	service := samsTodo(t)
	if _, err := service.Share(core.WithCaller(t.Context(), sam), "todo", core.Family); err != nil {
		t.Fatal(err)
	}
	h := as(core.Caller{}, storeHandler(service, testPage))

	for _, path := range []string{"/apps/todo/", samsScript, "/apps/todo/manifest.webmanifest", "/apps/todo/icon-192.png", "/apps/todo/icon-512.png"} {
		w := serve(h, httptest.NewRequest(http.MethodGet, "https://"+domain+path, nil))

		want := "humhive: the store can't tell who you are. " + unidentifiedHelp + "\n"
		if w.Code != http.StatusForbidden || w.Body.String() != want {
			t.Errorf("GET %s unidentified = %d %q, want 403 %q", path, w.Code, w.Body, want)
		}
	}
}
