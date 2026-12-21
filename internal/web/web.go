// Package web is the store's HTTP side: the store page at / (the Flutter
// web build, see internal/storepage), the GraphQL API at /graphql and the
// apps at /apps/<slug>/ (with their web manifests and icons).
//
// Every response under /apps/ carries a strict set of headers, the named
// checklist appHeaderChecklist (appheaders.go): a Content-Security-Policy
// that lets an app's page run scripts only from its own origin and reach
// only its own origin, and headers against sniffing, framing, referrers and
// openers. As the store serves a page it moves the page's inline scripts
// into files of their own, at /apps/<slug>/__inline/<hash>.js
// (inlinescripts.go; ADR 0031).
//
// Every request needs a caller the store can tell (core.CallerOf): the
// listener it arrived on puts one in its context. Loopback does that for the
// loopback listener, where the caller is whoever is on the store's laptop,
// and the tailnet node does it with Tailscale's WhoIs (internal/tailnet). A
// request without one gets nothing: the API answers only the error "the
// store can't tell who you are", and everything else a 403 saying the same
// and what to do about it (unidentifiedHelp).
// Neither the Host header nor the remote address makes a caller.
//
// Two more guards keep other web pages from reaching the API from the
// laptop's browser:
//
//   - every request must name the store by a Host it answers to (localhost,
//     127.0.0.1 or its name on the tailnet, like humhive.tail1234.ts.net,
//     each with or without a port), which stops DNS rebinding;
//   - every /graphql request must carry the X-Humhive: 1 header, which a page
//     on another site can't send without CORS, which the store doesn't
//     allow. That stops cross-site request forgery, uploads included.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/gql"
	"github.com/grantspeelman/humhive/internal/storepage"
)

// Header is the custom header every GraphQL request needs, set to "1".
const Header = "X-Humhive"

// NewHandler returns the store's HTTP handler, the same on localhost and on
// the tailnet, with the store page built into the binary.
func NewHandler(service *core.Service) http.Handler {
	return storeHandler(service, storepage.Files())
}

// storeHandler is NewHandler with page as the store page's web build.
func storeHandler(service *core.Service, page fs.FS) http.Handler {
	mux := http.NewServeMux()
	// The store page, and its files; /graphql is more specific, so it wins,
	// and /apps/ never gets here (below). Anything else under / that isn't
	// one of the page's files is 404. It has no method in its pattern, which
	// would conflict with /graphql's; servePage answers 405 to anything but
	// GET and HEAD.
	mux.Handle("/", servePage(page))
	mux.Handle("/graphql", requireHeader(gql.NewHandler(service)))
	guarded := checkHost(service, requireCaller(mux))
	// Everything under /apps/ gets the app headers, the guards' refusals
	// included, and goes to the apps' own routes, never the store page's.
	apps := withAppHeaders(checkHost(service, requireCaller(appRoutes(service))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/apps/") {
			apps.ServeHTTP(w, r)
			return
		}
		guarded.ServeHTTP(w, r)
	})
}

// appRoutes serves the apps under /apps/: each app's page, the inline
// scripts moved out of it, its web manifest and icons, and a redirect from
// /apps/<slug> to its page. Anything else there is 404, or 405 for a method
// other than GET or HEAD on one of those.
func appRoutes(service *core.Service) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /apps/{slug}/{$}", serveApp(service))
	mux.Handle("GET /apps/{slug}/"+inlineDir+"{file}", serveInlineScript(service))
	mux.Handle("GET /apps/{slug}/manifest.webmanifest", serveManifest(service))
	mux.Handle("GET /apps/{slug}/icon-192.png", serveIcon(service, 192))
	mux.Handle("GET /apps/{slug}/icon-512.png", serveIcon(service, 512))
	mux.HandleFunc("GET /apps/{slug}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/apps/"+url.PathEscape(r.PathValue("slug"))+"/", http.StatusMovedPermanently)
	})
	return mux
}

// Loopback returns next with every request's caller set to whoever is on
// the store's laptop (core.Caller.Loopback), who is the admin. It's for the
// loopback listener only (humhive serve's --listen, which takes only
// loopback addresses): what arrives there comes from this machine.
func Loopback(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(core.WithCaller(r.Context(), core.Caller{Loopback: true})))
	})
}

// unidentifiedHelp is the next step for a caller the store can't tell, on
// the plain 403 of the routes outside the API.
const unidentifiedHelp = "Sign in to Tailscale on this device as yourself, or ask the store's admin."

// requireCaller turns away a request whose caller the store can't tell, with
// 403 Forbidden: on /graphql as a GraphQL error, so every client shows the
// message, and anywhere else as plain text.
func requireCaller(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := core.CallerOf(r.Context())
		if err == nil {
			next.ServeHTTP(w, r)
			return
		}
		if r.URL.Path != "/graphql" {
			http.Error(w, "humhive: "+err.Error()+". "+unidentifiedHelp, http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		// A map of strings can't fail to encode.
		json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]string{{"message": err.Error()}}})
	})
}

// allowedHost reports whether a request's Host names the store: localhost,
// 127.0.0.1 or domain, the store's name on the tailnet ("" before it has
// joined), each with or without a port.
func allowedHost(hostport, domain string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	return strings.EqualFold(host, "localhost") || host == "127.0.0.1" ||
		(domain != "" && strings.EqualFold(host, domain))
}

// checkHost answers 421 Misdirected Request to a request whose Host isn't
// allowed.
func checkHost(service *core.Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowedHost(r.Host, service.Domain()) {
			http.Error(w, "humhive: open the store at its tailnet name, localhost or 127.0.0.1", http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireHeader answers 403 Forbidden to a request without X-Humhive: 1.
func requireHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(Header) != "1" {
			http.Error(w, "humhive: the API needs the header "+Header+": 1", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Cache-Control values: check for a newer version on every load, or keep it
// for a week.
const (
	noCache  = "no-cache"
	weekLong = "public, max-age=604800"
)

// serveApp serves an app's page, with the Home Screen tags, its inline
// scripts moved into files (externalise) and its own
// Content-Security-Policy.
func serveApp(service *core.Service) http.Handler {
	return serveBytes("text/html; charset=utf-8", noCache, appDocumentCSP, func(ctx context.Context, slug string) ([]byte, error) {
		page, err := service.Page(ctx, slug)
		if err != nil {
			return nil, err
		}
		return externalise(page).doc, nil
	})
}

// scriptFileName matches the name of an externalised script's file: a hex
// SHA-256, then .js.
var scriptFileName = regexp.MustCompile(`^[0-9a-f]{64}\.js$`)

// serveInlineScript serves one of the inline scripts moved out of an app's
// page, by its file name, from the page as it is now: what serveApp sends
// is worked out from the same bytes. It's 404 for a name that isn't one of
// them, and for a request with a Service-Worker header, which a browser
// sends when it fetches a service worker's script: no file an app controls
// may become a worker, even from a page without the app's CSP (whose
// worker-src 'none' blocks it first). The files are the app's own code, so
// they're shared as its page is: the page is read (service.Page, which
// checks sharing, S3) before the name is even looked at, so a caller the app
// isn't shared with gets the page's 403 "not shared with you" for every
// file under __inline/, whether or not it exists. Who may open the app can
// change, and so can the page, so like the page it's no-cache.
func serveInlineScript(service *core.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Service-Worker") != "" {
			http.NotFound(w, r)
			return
		}
		file := r.PathValue("file")
		serveBytes("text/javascript; charset=utf-8", noCache, "", func(ctx context.Context, slug string) ([]byte, error) {
			page, err := service.Page(ctx, slug)
			if err != nil {
				return nil, err
			}
			if !scriptFileName.MatchString(file) {
				return nil, core.ErrNotFound
			}
			text, ok := externalise(page).files[file]
			if !ok {
				return nil, core.ErrNotFound
			}
			return []byte(text), nil
		}).ServeHTTP(w, r)
	})
}

// serveManifest serves an app's web manifest.
func serveManifest(service *core.Service) http.Handler {
	return serveBytes("application/manifest+json", noCache, "", service.Manifest)
}

// serveIcon serves an app's size×size icon. It depends only on the slug, so
// it can be kept for a week.
func serveIcon(service *core.Service, size int) http.Handler {
	return serveBytes("image/png", weekLong, "", func(ctx context.Context, slug string) ([]byte, error) {
		return service.Icon(ctx, slug, size)
	})
}

// notSharedHelp is the next step for someone opening an app that isn't
// shared with them, on its plain 403. It names no one: not the owner, whom
// the caller can't see.
const notSharedHelp = "If you need it, ask whoever made it to share it with the family."

// serveBytes serves what get returns for the request's slug, as
// contentType with cacheControl, or 404 when there's no app with the slug.
// A csp other than "" replaces the Content-Security-Policy withAppHeaders
// set, as the app's page does (appDocumentCSP); the other app headers come
// from withAppHeaders. An app the caller may not open (core decides, in get)
// gets a plain 403 saying it's not shared with them, which no cache keeps.
// That refusal, like the 404 and the 500, keeps withAppHeaders' locked CSP
// (default-src 'none'): it's plain text with no scripts, styles or anything
// else to load, so the locked policy takes nothing away from it.
func serveBytes(contentType, cacheControl, csp string, get func(ctx context.Context, slug string) ([]byte, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := get(r.Context(), r.PathValue("slug"))
		if errors.Is(err, core.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if errors.Is(err, core.ErrNotShared) {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "humhive: "+err.Error()+". "+notSharedHelp, http.StatusForbidden)
			return
		}
		if err != nil {
			http.Error(w, "humhive: couldn't read the app", http.StatusInternalServerError)
			return
		}
		h := w.Header()
		h.Set("Content-Type", contentType)
		h.Set("Cache-Control", cacheControl)
		if csp != "" {
			h.Set("Content-Security-Policy", csp)
		}
		w.Write(body)
	})
}
