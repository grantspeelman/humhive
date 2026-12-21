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
// the port, once it has joined (S4).
func TestAPIAndAppsAcceptTheTailnetName(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title>")
	for _, host := range []string{domain, domain + ":443"} {
		w := serve(h, apiRequest(host, true))
		assert.Equal(t, http.StatusOK, w.Code, "API with Host %q", host)
		assert.Contains(t, w.Body.String(), `"slug":"todo"`, "API with Host %q", host)
		r := httptest.NewRequest(http.MethodGet, "https://"+host+"/apps/todo/", nil)
		assert.Equal(t, http.StatusOK, serve(h, r).Code, "GET https://%s/apps/todo/", host)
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

func TestAppsGetTheHostCheckToo(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title>")
	r := httptest.NewRequest(http.MethodGet, "/apps/todo/", nil)
	r.Host = "evil.example"

	assert.Equal(t, http.StatusMisdirectedRequest, serve(h, r).Code, "app with Host evil.example")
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

func TestAppWithoutTheSlashRedirects(t *testing.T) {
	h, _ := newHandler(t)
	r := httptest.NewRequest(http.MethodGet, "/apps/todo", nil)
	r.Host = "localhost"

	w := serve(h, r)

	assert.Equal(t, http.StatusMovedPermanently, w.Code)
	assert.Equal(t, "/apps/todo/", w.Header().Get("Location"))
}

func TestNotFound(t *testing.T) {
	h, _ := newHandler(t)
	for _, path := range []string{
		"/apps/nope/", "/apps/nope/other.js", "/apps/",
		"/apps/nope/manifest.webmanifest", "/apps/nope/icon-192.png", "/apps/nope/icon-512.png", "/apps/nope/icon-180.png",
	} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "localhost"

		assert.Equal(t, http.StatusNotFound, serve(h, r).Code, "GET %s", path)
	}
}

func TestServesAnAppsManifestAndIcons(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title>")
	manifest, err := service.Manifest(onLaptop(t), "todo")
	require.NoError(t, err)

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

func TestManifestAndIconsGetTheHostCheckToo(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title>")
	for _, path := range []string{"/apps/todo/manifest.webmanifest", "/apps/todo/icon-192.png", "/apps/todo/icon-512.png"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "evil.example"

		assert.Equal(t, http.StatusMisdirectedRequest, serve(h, r).Code, "GET %s with Host evil.example", path)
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

		assert.Equal(t, http.StatusInternalServerError, serve(h, r).Code, "GET %s with a closed store", path)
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
			assert.Equal(t, http.StatusForbidden, api.Code, "%s, Host %s: API", name, host)
			assert.Equal(t, "application/json", api.Header().Get("Content-Type"), "%s, Host %s: API", name, host)
			assert.Equal(t, `{"errors":[{"message":"the store can't tell who you are"}]}`+"\n", api.Body.String(),
				"%s, Host %s: API, want the GraphQL error", name, host)
			for _, path := range []string{"/", "/main.dart.js", "/apps/todo/", "/apps/todo/manifest.webmanifest", "/apps/todo/icon-192.png", "/nope"} {
				r := httptest.NewRequest(http.MethodGet, path, nil)
				r.Host = host
				w := serve(h, r)
				assert.Equal(t, http.StatusForbidden, w.Code, "%s, Host %s: GET %s", name, host, path)
				assert.Equal(t, "humhive: the store can't tell who you are. "+
					"Sign in to Tailscale on this device as yourself, or ask the store's admin.\n", w.Body.String(),
					"%s, Host %s: GET %s", name, host, path)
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
	_, err := service.Deploy(core.WithCaller(t.Context(), sam), []byte("<title>Todo</title><script>go()</script>"))
	require.NoError(t, err)
	return service
}

// A tailnet caller WhoIs identified gets the store, like the laptop's.
func TestATailnetCallerGetsTheStore(t *testing.T) {
	service := samsTodo(t)
	h := as(sam, storeHandler(service, testPage))

	w := serve(h, apiRequest(domain, true))
	assert.Equal(t, http.StatusOK, w.Code, "API")
	assert.Contains(t, w.Body.String(), `"slug":"todo"`, "API, want the apps")
	r := httptest.NewRequest(http.MethodGet, "https://"+domain+"/apps/todo/", nil)
	assert.Equal(t, http.StatusOK, serve(h, r).Code, "GET /apps/todo/")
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
		assert.Equal(t, http.StatusForbidden, w.Code, "GET %s as Kim", path)
		assert.Equal(t, want, w.Body.String(), "GET %s as Kim", path)
		for k, v := range map[string]string{
			"Content-Type":           "text/plain; charset=utf-8",
			"X-Content-Type-Options": "nosniff",
			"Cache-Control":          "no-store",
		} {
			assert.Equal(t, v, w.Header().Get(k), "GET %s as Kim: %s", path, k)
		}
		checkAppHeaders(t, "GET "+path+" as Kim", w, lockedCSP)
	}

	_, err := service.Share(core.WithCaller(t.Context(), sam), "todo", core.Family)
	require.NoError(t, err)
	for _, path := range paths {
		w := serve(h, httptest.NewRequest(http.MethodGet, "https://"+domain+path, nil))
		assert.Equal(t, http.StatusOK, w.Code, "GET %s as Kim once shared: %q", path, w.Body)
	}
}

// A caller the store can't tell gets the unidentified 403 on an app's
// routes, even for an app shared with the family: Family is everyone the
// store can tell, not anyone at all.
func TestACallerTheStoreCantTellCantOpenAFamilyApp(t *testing.T) {
	service := samsTodo(t)
	_, err := service.Share(core.WithCaller(t.Context(), sam), "todo", core.Family)
	require.NoError(t, err)
	h := as(core.Caller{}, storeHandler(service, testPage))

	for _, path := range []string{"/apps/todo/", samsScript, "/apps/todo/manifest.webmanifest", "/apps/todo/icon-192.png", "/apps/todo/icon-512.png"} {
		w := serve(h, httptest.NewRequest(http.MethodGet, "https://"+domain+path, nil))

		want := "humhive: the store can't tell who you are. " + unidentifiedHelp + "\n"
		assert.Equal(t, http.StatusForbidden, w.Code, "GET %s unidentified", path)
		assert.Equal(t, want, w.Body.String(), "GET %s unidentified", path)
	}
}
