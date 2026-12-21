package web

import (
	"bytes"
	"context"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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
// the port, once it has joined (S4), on the store's listener and an app's.
func TestAPIAndAppsAcceptTheTailnetName(t *testing.T) {
	service := samsTodo(t)
	h, app := as(sam, storeHandler(service, testPage)), as(sam, NewAppHandler(service, 8400))
	for _, host := range []string{domain, domain + ":443"} {
		if w := serve(h, apiRequest(host, true)); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"slug":"todo"`) {
			t.Errorf("API with Host %q: %d %q, want 200 and the apps", host, w.Code, w.Body)
		}
	}
	for _, host := range []string{domain, domain + ":8400"} {
		r := httptest.NewRequest(http.MethodGet, "https://"+host+"/", nil)
		if w := serve(app, r); w.Code != http.StatusOK {
			t.Errorf("GET https://%s/ on the app's port = %d, want 200", host, w.Code)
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

// appPaths are the paths an app's own listener serves.
var appPaths = []string{"/", "/manifest.webmanifest", "/icon-192.png", "/icon-512.png"}

func TestAppsGetTheHostCheckToo(t *testing.T) {
	service := samsTodo(t)
	h := as(sam, NewAppHandler(service, 8400))
	for _, path := range appPaths {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "evil.example:8400"

		if w := serve(h, r); w.Code != http.StatusMisdirectedRequest {
			t.Errorf("GET %s with Host evil.example: %d, want 421", path, w.Code)
		}
	}
}

func TestServesAnAppAtTheRootOfItsPort(t *testing.T) {
	service, _ := newStore(t)
	if _, err := service.Deploy(core.WithCaller(t.Context(), sam), []byte("<!doctype html><title>Todo</title><h1>Todo</h1>")); err != nil {
		t.Fatal(err)
	}
	h := as(sam, NewAppHandler(service, 8400))

	w := serve(h, httptest.NewRequest(http.MethodGet, "https://"+domain+":8400/", nil))

	// The page, with the Home Screen tags injected.
	want := `<!doctype html><link rel="manifest" href="manifest.webmanifest">` +
		`<link rel="apple-touch-icon" href="icon-192.png"><title>Todo</title><h1>Todo</h1>`
	if w.Code != http.StatusOK || w.Body.String() != want {
		t.Errorf("GET / = %d %q, want 200 and %q", w.Code, w.Body, want)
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

// An app's port serves the app and nothing else: not the store page, not
// the API, not another app's old path.
func TestAnAppsPortServesNothingElse(t *testing.T) {
	service := samsTodo(t)
	h := as(sam, NewAppHandler(service, 8400))
	for _, path := range []string{
		"/graphql", "/main.dart.js", "/index.html", "/nope", "/other.js", "/icon-180.png",
		"/apps/todo/", "/apps/todo", "/manifest.webmanifest/", "/__inline/x.js",
	} {
		r := httptest.NewRequest(http.MethodGet, "https://"+domain+":8400"+path, nil)

		if w := serve(h, r); w.Code != http.StatusNotFound {
			t.Errorf("GET %s on the app's port = %d, want 404", path, w.Code)
		}
	}
	// The API can't be used there, header or not.
	api := apiRequest(domain+":8400", true)
	if w := serve(h, api); w.Code != http.StatusNotFound {
		t.Errorf("POST /graphql on the app's port = %d %q, want 404", w.Code, w.Body)
	}
	if w := serve(h, httptest.NewRequest(http.MethodPost, "https://"+domain+":8400/", nil)); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST / on the app's port = %d, want 405", w.Code)
	}
}

// A port finds its app by the port, never by a slug: once the app is
// removed its port serves nothing, even when a new app has its slug.
func TestAPortWhoseAppWasRemovedServesNothing(t *testing.T) {
	service := samsTodo(t)
	sams := core.WithCaller(t.Context(), sam)
	if _, err := service.Remove(sams, "todo"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Deploy(sams, []byte("<title>Todo</title><p>again")); err != nil {
		t.Fatal(err)
	}

	for _, path := range appPaths {
		r := httptest.NewRequest(http.MethodGet, "https://"+domain+":8400"+path, nil)
		if w := serve(as(sam, NewAppHandler(service, 8400)), r); w.Code != http.StatusNotFound {
			t.Errorf("GET %s on the removed app's port = %d, want 404", path, w.Code)
		}
	}
	w := serve(as(sam, NewAppHandler(service, 8401)), httptest.NewRequest(http.MethodGet, "https://"+domain+":8401/", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<p>again") {
		t.Errorf("GET / on the new app's port = %d %q, want the new app", w.Code, w.Body)
	}
}

func TestServesAnAppsManifestAndIcons(t *testing.T) {
	service := samsTodo(t)
	h := as(sam, NewAppHandler(service, 8400))
	manifest, err := service.Manifest(core.WithCaller(t.Context(), sam), 8400)
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]struct {
		contentType, cacheControl string
		size                      int // of the icon; 0 for the manifest
	}{
		// The manifest follows the app's name; the icons only its slug.
		"/manifest.webmanifest": {"application/manifest+json", "no-cache", 0},
		"/icon-192.png":         {"image/png", "public, max-age=604800", 192},
		"/icon-512.png":         {"image/png", "public, max-age=604800", 512},
	} {
		w := serve(h, httptest.NewRequest(http.MethodGet, "https://"+domain+":8400"+path, nil))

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

func TestStoreFailureIs500(t *testing.T) {
	service, store := newStore(t)
	app := Loopback(NewAppHandler(service, 8400))
	h := Loopback(NewHandler(service))
	store.Close()
	for _, path := range appPaths {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "localhost"

		if w := serve(app, r); w.Code != http.StatusInternalServerError {
			t.Errorf("GET %s with a closed store = %d, want 500", path, w.Code)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/apps/todo/", nil)
	r.Host = "localhost"
	if w := serve(h, r); w.Code != http.StatusInternalServerError {
		t.Errorf("GET /apps/todo/ with a closed store = %d, want 500", w.Code)
	}
}

// Old app links on the store's listener send the caller on to the app's own
// address, with the rest of the path and the query; they serve no app.
func TestOldLinksRedirectToTheAppsOwnAddress(t *testing.T) {
	service := samsTodo(t)
	h := Loopback(storeHandler(service, testPage))
	for path, want := range map[string]string{
		"/apps/todo":                       "https://" + domain + ":8400/",
		"/apps/todo/":                      "https://" + domain + ":8400/",
		"/apps/todo/manifest.webmanifest":  "https://" + domain + ":8400/manifest.webmanifest",
		"/apps/todo/a%20b/c%2Fd?x=1&y=%20": "https://" + domain + ":8400/a%20b/c%2Fd?x=1&y=%20",
	} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "localhost:4747"

		w := serve(h, r)

		if w.Code != http.StatusFound || w.Header().Get("Location") != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s = %d to %q (Cache-Control %q), want 302 to %q, no-store", path, w.Code,
				w.Header().Get("Location"), w.Header().Get("Cache-Control"), want)
		}
	}
	for _, path := range []string{"/apps/nope/", "/apps/nope", "/apps/nope/manifest.webmanifest", "/apps/"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "localhost"

		if w := serve(h, r); w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, w.Code)
		}
	}
}

// Before the store has joined the tailnet, an old link has nowhere to go.
func TestOldLinksBeforeJoiningSayWhereTheAppWillBe(t *testing.T) {
	store, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := core.NewService(store, &fake.Clock{}, &fake.IDs{}, fake.NewTailnet(""))
	deploy(t, service, "<title>Todo</title>")
	r := httptest.NewRequest(http.MethodGet, "/apps/todo/", nil)
	r.Host = "localhost:4747"

	w := serve(Loopback(NewHandler(service)), r)

	want := "humhive: this app opens at its own address on your tailnet, once the store has joined it. " +
		"Log in to Tailscale from the store page here first.\n"
	if w.Code != http.StatusServiceUnavailable || w.Body.String() != want {
		t.Errorf("GET /apps/todo/ before joining = %d %q, want 503 %q", w.Code, w.Body, want)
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
	service := samsTodo(t)
	for name, wrap := range map[string]func(http.Handler) http.Handler{
		"no caller":                          func(h http.Handler) http.Handler { return h },
		"a tailnet caller WhoIs gave no one": func(h http.Handler) http.Handler { return as(core.Caller{}, h) },
		"a tagged device": func(h http.Handler) http.Handler {
			return as(core.Caller{Person: core.Person{Name: "tagged-devices"}}, h)
		},
	} {
		h, app := wrap(storeHandler(service, testPage)), wrap(NewAppHandler(service, 8400))
		for _, host := range []string{"localhost:4747", "127.0.0.1", domain} {
			api := serve(h, apiRequest(host, true))
			if api.Code != http.StatusForbidden || api.Header().Get("Content-Type") != "application/json" ||
				api.Body.String() != `{"errors":[{"message":"the store can't tell who you are"}]}`+"\n" {
				t.Errorf("%s, Host %s: API = %d %s %q, want 403 and the GraphQL error", name, host, api.Code,
					api.Header().Get("Content-Type"), api.Body)
			}
			for _, route := range []struct {
				h    http.Handler
				path string
			}{
				{h, "/"}, {h, "/main.dart.js"}, {h, "/apps/todo/"}, {h, "/nope"},
				{app, "/"}, {app, "/manifest.webmanifest"}, {app, "/icon-192.png"}, {app, "/nope"},
			} {
				r := httptest.NewRequest(http.MethodGet, route.path, nil)
				r.Host = host
				w := serve(route.h, r)
				if w.Code != http.StatusForbidden || w.Body.String() != "humhive: the store can't tell who you are. "+
					"Sign in to Tailscale on this device as yourself, or ask the store's admin.\n" {
					t.Errorf("%s, Host %s: GET %s = %d %q, want 403 saying so", name, host, route.path, w.Code, w.Body)
				}
			}
		}
	}
}

var (
	sam = core.Caller{Person: core.Person{Login: "sam@example.com", Name: "Sam"}}
	kim = core.Caller{Person: core.Person{Login: "kim@example.com", Name: "Kim"}}
)

// samsTodo returns a store with an app titled Todo, on port 8400, that Sam
// deployed from the tailnet: Just me, as every new app is.
func samsTodo(t *testing.T) *core.Service {
	t.Helper()
	service, _ := newStore(t)
	if _, err := service.Deploy(core.WithCaller(t.Context(), sam), []byte("<title>Todo</title>")); err != nil {
		t.Fatal(err)
	}
	return service
}

// A tailnet caller WhoIs identified gets the store, like the laptop's, and
// an old link sends them on to the app.
func TestATailnetCallerGetsTheStore(t *testing.T) {
	service := samsTodo(t)
	h := as(sam, storeHandler(service, testPage))

	if w := serve(h, apiRequest(domain, true)); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"slug":"todo"`) {
		t.Errorf("API = %d %q, want 200 and the apps", w.Code, w.Body)
	}
	r := httptest.NewRequest(http.MethodGet, "https://"+domain+"/apps/todo/", nil)
	if w := serve(h, r); w.Code != http.StatusFound || w.Header().Get("Location") != "https://"+domain+":8400/" {
		t.Errorf("GET /apps/todo/ = %d to %q, want 302 to the app's port", w.Code, w.Header().Get("Location"))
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
// names no one, on its port and at its old link; shared with the family, it
// opens.
func TestAnAppNotSharedWithTheCallerIsForbidden(t *testing.T) {
	service := samsTodo(t)
	app, h := as(kim, NewAppHandler(service, 8400)), as(kim, storeHandler(service, testPage))
	routes := []struct {
		h       http.Handler
		address string
	}{
		{app, "https://" + domain + ":8400/"},
		{app, "https://" + domain + ":8400/manifest.webmanifest"},
		{app, "https://" + domain + ":8400/icon-192.png"},
		{app, "https://" + domain + ":8400/icon-512.png"},
		{h, "https://" + domain + "/apps/todo/"},
	}

	for _, route := range routes {
		w := serve(route.h, httptest.NewRequest(http.MethodGet, route.address, nil))

		want := "humhive: that app is not shared with you. If you need it, ask whoever made it to share it with the family.\n"
		if w.Code != http.StatusForbidden || w.Body.String() != want {
			t.Errorf("GET %s as Kim = %d %q, want 403 %q", route.address, w.Code, w.Body, want)
		}
		for k, v := range map[string]string{
			"Content-Type":           "text/plain; charset=utf-8",
			"X-Content-Type-Options": "nosniff",
			"Cache-Control":          "no-store",
		} {
			if got := w.Header().Get(k); got != v {
				t.Errorf("GET %s as Kim: %s = %q, want %q", route.address, k, got, v)
			}
		}
	}

	if _, err := service.Share(core.WithCaller(t.Context(), sam), "todo", core.Family); err != nil {
		t.Fatal(err)
	}
	for _, route := range routes[:4] {
		if w := serve(route.h, httptest.NewRequest(http.MethodGet, route.address, nil)); w.Code != http.StatusOK {
			t.Errorf("GET %s as Kim once shared = %d %q, want 200", route.address, w.Code, w.Body)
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
	h := as(core.Caller{}, NewAppHandler(service, 8400))

	for _, path := range appPaths {
		w := serve(h, httptest.NewRequest(http.MethodGet, "https://"+domain+":8400"+path, nil))

		want := "humhive: the store can't tell who you are. " + unidentifiedHelp + "\n"
		if w.Code != http.StatusForbidden || w.Body.String() != want {
			t.Errorf("GET %s unidentified = %d %q, want 403 %q", path, w.Code, w.Body, want)
		}
	}
}
