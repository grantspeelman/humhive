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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
	"github.com/grantspeelman/humhive/internal/storetest"
)

const appsQuery = `{"query":"{ apps { slug } }"}`

func newStore(t *testing.T) (*core.Service, *sqlite.Store) {
	t.Helper()
	return storetest.NewService(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), fake.NewTailnet(fake.TailnetDomain))
}

func newHandler(t *testing.T) (http.Handler, *core.Service) {
	t.Helper()
	service, _ := newStore(t)
	return Loopback(storeHandler(service, testPage)), service
}

// newAppHandler returns the handler of the app on port 8400, the first
// app deployed, with the laptop's caller, and its store.
func newAppHandler(t *testing.T) (http.Handler, *core.Service) {
	t.Helper()
	service, _ := newStore(t)
	return Loopback(NewAppHandler(service, 8400)), service
}

// deploy adds an app from doc, as the MCP server does on the laptop.
func deploy(t *testing.T, service *core.Service, doc string) {
	t.Helper()
	_, err := service.Deploy(onLaptop(t), []byte(doc))
	require.NoError(t, err, "Deploy(%q)", doc)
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
		assert.True(t, allowedHost(host, domain), "allowedHost(%q, %q)", host, domain)
	}
	for _, host := range []string{
		"", "evil.example", "evil.example:4747", "localhost.evil.example", "127.0.0.1.nip.io:4747",
		"[::1]:4747", "0.0.0.0:4747", "192.168.1.10:4747", "humhive.other.ts.net", "humhive",
		domain + ".evil.example", "evil." + domain, domain + ".", ":443",
	} {
		assert.False(t, allowedHost(host, domain), "allowedHost(%q, %q)", host, domain)
	}
	// Before the store has joined the tailnet it has no name there, and an
	// empty Host mustn't match it.
	for _, host := range []string{"", ":443", domain} {
		assert.False(t, allowedHost(host, ""), "allowedHost(%q, \"\")", host)
	}
}

func TestAPIAcceptsLocalHostsWithTheHeader(t *testing.T) {
	h, _ := newHandler(t)
	for _, host := range []string{"localhost", "localhost:4747", "127.0.0.1", "127.0.0.1:4747"} {
		w := serve(h, apiRequest(host, true))

		assert.Equal(t, http.StatusOK, w.Code, "Host %q", host)
		assert.Equal(t, `{"data":{"apps":[]}}`, w.Body.String(), "Host %q", host)
	}
}

// The store's name on the tailnet is a Host it answers to, with or without
// the port, once it has joined (S4), on the store's listener and an app's.
func TestAPIAndAppsAcceptTheTailnetName(t *testing.T) {
	service := samsTodo(t)
	h, app := as(sam, storeHandler(service, testPage)), as(sam, NewAppHandler(service, 8400))
	for _, host := range []string{domain, domain + ":443"} {
		w := serve(h, apiRequest(host, true))
		assert.Equal(t, http.StatusOK, w.Code, "API with Host %q", host)
		assert.Contains(t, w.Body.String(), `"slug":"todo"`, "API with Host %q", host)
	}
	for _, host := range []string{domain, domain + ":8400"} {
		r := httptest.NewRequest(http.MethodGet, "https://"+host+"/", nil)
		assert.Equal(t, http.StatusOK, serve(app, r).Code, "GET https://%s/ on the app's port", host)
	}
}

func TestTheTailnetNameIsRejectedBeforeJoining(t *testing.T) {
	store, err := sqlite.Memory(t.Context())
	require.NoError(t, err)
	defer store.Close()
	h := Loopback(NewHandler(core.NewService(store, &fake.Clock{}, &fake.IDs{}, fake.NewTailnet(""))))

	assert.Equal(t, http.StatusMisdirectedRequest, serve(h, apiRequest(domain, true)).Code, "Host %q before joining", domain)
	assert.Equal(t, http.StatusOK, serve(h, apiRequest("localhost:4747", true)).Code, "Host localhost:4747 before joining")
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

		assert.Equal(t, http.StatusMisdirectedRequest, w.Code, "Host %q", host)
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

		assert.Equal(t, http.StatusForbidden, w.Code, "%s header", name)
		assert.Contains(t, w.Body.String(), "X-Humhive: 1", "%s header", name)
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

	assert.Equal(t, http.StatusForbidden, w.Code, "upload without the header")
	apps, _ := service.Apps(t.Context())
	assert.Empty(t, apps, "the upload added apps")
}

// appPaths are the paths an app's own listener serves.
var appPaths = []string{"/", "/manifest.webmanifest", "/icon-192.png", "/icon-512.png"}

func TestAppsGetTheHostCheckToo(t *testing.T) {
	service := samsTodo(t)
	h := as(sam, NewAppHandler(service, 8400))
	for _, path := range appPaths {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "evil.example:8400"

		assert.Equal(t, http.StatusMisdirectedRequest, serve(h, r).Code, "GET %s with Host evil.example", path)
	}
}

func TestServesAnAppAtTheRootOfItsPort(t *testing.T) {
	service, _ := newStore(t)
	_, err := service.Deploy(core.WithCaller(t.Context(), sam), []byte("<!doctype html><title>Todo</title><h1>Todo</h1>"))
	require.NoError(t, err)
	h := as(sam, NewAppHandler(service, 8400))

	w := serve(h, httptest.NewRequest(http.MethodGet, "https://"+domain+":8400/", nil))

	// The page, with the Home Screen tags injected.
	want := `<!doctype html><link rel="manifest" href="manifest.webmanifest">` +
		`<link rel="apple-touch-icon" href="icon-192.png"><title>Todo</title><h1>Todo</h1>`
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, want, w.Body.String())
	for k, want := range map[string]string{
		"Content-Type":           "text/html; charset=utf-8",
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-cache",
	} {
		assert.Equal(t, want, w.Header().Get(k), k)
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

		assert.Equal(t, http.StatusNotFound, serve(h, r).Code, "GET %s on the app's port", path)
	}
	// The API can't be used there, header or not.
	w := serve(h, apiRequest(domain+":8400", true))
	assert.Equal(t, http.StatusNotFound, w.Code, "POST /graphql on the app's port: %q", w.Body)
	w = serve(h, httptest.NewRequest(http.MethodPost, "https://"+domain+":8400/", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code, "POST / on the app's port")
}

// A port finds its app by the port, never by a slug: once the app is
// removed its port serves nothing, even when a new app has its slug.
func TestAPortWhoseAppWasRemovedServesNothing(t *testing.T) {
	service := samsTodo(t)
	sams := core.WithCaller(t.Context(), sam)
	_, err := service.Remove(sams, "todo")
	require.NoError(t, err)
	_, err = service.Deploy(sams, []byte("<title>Todo</title><p>again"))
	require.NoError(t, err)

	for _, path := range appPaths {
		r := httptest.NewRequest(http.MethodGet, "https://"+domain+":8400"+path, nil)
		w := serve(as(sam, NewAppHandler(service, 8400)), r)
		assert.Equal(t, http.StatusNotFound, w.Code, "GET %s on the removed app's port", path)
	}
	w := serve(as(sam, NewAppHandler(service, 8401)), httptest.NewRequest(http.MethodGet, "https://"+domain+":8401/", nil))
	assert.Equal(t, http.StatusOK, w.Code, "GET / on the new app's port")
	assert.Contains(t, w.Body.String(), "<p>again", "GET / on the new app's port, want the new app")
}

func TestServesAnAppsManifestAndIcons(t *testing.T) {
	service := samsTodo(t)
	h := as(sam, NewAppHandler(service, 8400))
	manifest, err := service.Manifest(core.WithCaller(t.Context(), sam), 8400)
	require.NoError(t, err)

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

		assert.Equal(t, http.StatusOK, w.Code, "GET %s", path)
		for k, v := range map[string]string{
			"Content-Type":           want.contentType,
			"X-Content-Type-Options": "nosniff",
			"Cache-Control":          want.cacheControl,
		} {
			assert.Equal(t, v, w.Header().Get(k), "GET %s: %s", path, k)
		}
		if want.size == 0 {
			assert.Equal(t, string(manifest), w.Body.String(), "GET %s", path)
			continue
		}
		cfg, err := png.DecodeConfig(w.Body)
		assert.NoError(t, err, "GET %s", path)
		assert.Equal(t, want.size, cfg.Width, "GET %s", path)
		assert.Equal(t, want.size, cfg.Height, "GET %s", path)
	}
}

func TestStoreFailureIs500(t *testing.T) {
	service, store := newStore(t)
	app := Loopback(NewAppHandler(service, 8400))
	h := Loopback(NewHandler(service))
	store.Close()
	for _, path := range append(slices.Clone(appPaths), "/__inline/"+strings.Repeat("0", 64)+".js") {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "localhost"

		assert.Equal(t, http.StatusInternalServerError, serve(app, r).Code, "GET %s with a closed store", path)
	}
	r := httptest.NewRequest(http.MethodGet, "/apps/todo/", nil)
	r.Host = "localhost"
	assert.Equal(t, http.StatusInternalServerError, serve(h, r).Code, "GET /apps/todo/ with a closed store")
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

		assert.Equal(t, http.StatusFound, w.Code, "GET %s", path)
		assert.Equal(t, want, w.Header().Get("Location"), "GET %s", path)
		assert.Equal(t, "no-store", w.Header().Get("Cache-Control"), "GET %s", path)
	}
	for _, path := range []string{"/apps/nope/", "/apps/nope", "/apps/nope/manifest.webmanifest", "/apps/"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "localhost"

		assert.Equal(t, http.StatusNotFound, serve(h, r).Code, "GET %s", path)
	}
}

// Before the store has joined the tailnet, an old link has nowhere to go.
func TestOldLinksBeforeJoiningSayWhereTheAppWillBe(t *testing.T) {
	service, _ := storetest.NewService(t, time.Time{}, fake.NewTailnet(""))
	deploy(t, service, "<title>Todo</title>")
	r := httptest.NewRequest(http.MethodGet, "/apps/todo/", nil)
	r.Host = "localhost:4747"

	w := serve(Loopback(NewHandler(service)), r)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code, "GET /apps/todo/ before joining")
	assert.Equal(t, "humhive: this app opens at its own address on your tailnet, once the store has joined it. "+
		"Log in to Tailscale from the store page here first.\n", w.Body.String(), "GET /apps/todo/ before joining")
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
			assert.Equal(t, http.StatusForbidden, api.Code, "%s, Host %s: API", name, host)
			assert.Equal(t, "application/json", api.Header().Get("Content-Type"), "%s, Host %s: API", name, host)
			assert.Equal(t, `{"errors":[{"message":"the store can't tell who you are"}]}`+"\n", api.Body.String(),
				"%s, Host %s: API, want the GraphQL error", name, host)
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
				assert.Equal(t, http.StatusForbidden, w.Code, "%s, Host %s: GET %s", name, host, route.path)
				assert.Equal(t, "humhive: the store can't tell who you are. "+
					"Sign in to Tailscale on this device as yourself, or ask the store's admin.\n", w.Body.String(),
					"%s, Host %s: GET %s", name, host, route.path)
			}
		}
	}
}

var (
	sam = core.Caller{Person: core.Person{Login: "sam@example.com", Name: "Sam"}}
	kim = core.Caller{Person: core.Person{Login: "kim@example.com", Name: "Kim"}}
)

// samsScript is the file of the inline script in samsTodo's page, on the
// app's port.
var samsScript = "/__inline/" + hexSHA("go()") + ".js"

// samsTodo returns a store with an app titled Todo, on port 8400, that Sam
// deployed from the tailnet: Just me, as every new app is. Its page has an
// inline script, served as samsScript.
func samsTodo(t *testing.T) *core.Service {
	t.Helper()
	service, _ := newStore(t)
	_, err := service.Deploy(core.WithCaller(t.Context(), sam), []byte("<title>Todo</title><script>go()</script>"))
	require.NoError(t, err)
	return service
}

// A tailnet caller WhoIs identified gets the store, like the laptop's, and
// an old link sends them on to the app.
func TestATailnetCallerGetsTheStore(t *testing.T) {
	service := samsTodo(t)
	h := as(sam, storeHandler(service, testPage))

	w := serve(h, apiRequest(domain, true))
	assert.Equal(t, http.StatusOK, w.Code, "API")
	assert.Contains(t, w.Body.String(), `"slug":"todo"`, "API, want the apps")
	r := httptest.NewRequest(http.MethodGet, "https://"+domain+"/apps/todo/", nil)
	w = serve(h, r)
	assert.Equal(t, http.StatusFound, w.Code, "GET /apps/todo/")
	assert.Equal(t, "https://"+domain+":8400/", w.Header().Get("Location"), "GET /apps/todo/, want the app's port")
}

func TestLoopbackCallersAreOnTheLaptop(t *testing.T) {
	var got core.Caller
	var err error
	h := Loopback(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got, err = core.CallerOf(r.Context()) }))

	serve(h, httptest.NewRequest(http.MethodGet, "/", nil))

	require.NoError(t, err)
	assert.Equal(t, core.Caller{Loopback: true}, got, "caller, want the laptop's")
}

// An app that isn't shared with the caller is a plain 403 that says so, and
// names no one, on its port and at its old link; shared with the family, it
// opens. The inline scripts moved out of its page are its own code, so
// they get the same 403 as the page, even at a name that isn't one of
// them, and on the app's port the 403 carries the app headers' checklist
// with the locked CSP, like every response there.
func TestAnAppNotSharedWithTheCallerIsForbidden(t *testing.T) {
	service := samsTodo(t)
	app, h := as(kim, NewAppHandler(service, 8400)), as(kim, storeHandler(service, testPage))
	port := "https://" + domain + ":8400"
	routes := []struct {
		h       http.Handler
		address string
	}{
		{app, port + "/"},
		{app, port + samsScript},
		{app, port + "/manifest.webmanifest"},
		{app, port + "/icon-192.png"},
		{app, port + "/icon-512.png"},
		{app, port + "/__inline/" + hexSHA("other()") + ".js"},
		{app, port + "/__inline/not-a-script"},
		{h, "https://" + domain + "/apps/todo/"},
	}

	for _, route := range routes {
		w := serve(route.h, httptest.NewRequest(http.MethodGet, route.address, nil))

		want := "humhive: that app is not shared with you. If you need it, ask whoever made it to share it with the family.\n"
		assert.Equal(t, http.StatusForbidden, w.Code, "GET %s as Kim", route.address)
		assert.Equal(t, want, w.Body.String(), "GET %s as Kim", route.address)
		for k, v := range map[string]string{
			"Content-Type":           "text/plain; charset=utf-8",
			"X-Content-Type-Options": "nosniff",
			"Cache-Control":          "no-store",
		} {
			assert.Equal(t, v, w.Header().Get(k), "GET %s as Kim: %s", route.address, k)
		}
		if strings.HasPrefix(route.address, port) {
			checkAppHeaders(t, "GET "+route.address+" as Kim", w, lockedCSP)
		}
	}

	_, err := service.Share(core.WithCaller(t.Context(), sam), "todo", core.Family)
	require.NoError(t, err)
	for _, route := range routes[:5] {
		w := serve(route.h, httptest.NewRequest(http.MethodGet, route.address, nil))
		assert.Equal(t, http.StatusOK, w.Code, "GET %s as Kim once shared: %q", route.address, w.Body)
	}
}

// A caller the store can't tell gets the unidentified 403 on an app's
// routes, even for an app shared with the family: Family is everyone the
// store can tell, not anyone at all.
func TestACallerTheStoreCantTellCantOpenAFamilyApp(t *testing.T) {
	service := samsTodo(t)
	_, err := service.Share(core.WithCaller(t.Context(), sam), "todo", core.Family)
	require.NoError(t, err)
	h := as(core.Caller{}, NewAppHandler(service, 8400))

	for _, path := range append(slices.Clone(appPaths), samsScript) {
		w := serve(h, httptest.NewRequest(http.MethodGet, "https://"+domain+":8400"+path, nil))

		want := "humhive: the store can't tell who you are. " + unidentifiedHelp + "\n"
		assert.Equal(t, http.StatusForbidden, w.Code, "GET %s unidentified", path)
		assert.Equal(t, want, w.Body.String(), "GET %s unidentified", path)
		checkAppHeaders(t, "GET "+path+" unidentified", w, lockedCSP)
	}
}
