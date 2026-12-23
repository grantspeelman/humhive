// Package web is the store's HTTP side. Which handler answers is decided by
// the listener a request arrived on, never by its Host header (ADRs 0024
// and 0028):
//
//   - NewHandler is the store's, on the tailnet node's port 443 and on the
//     loopback listener: the store page at / (the Flutter web build, see
//     internal/storepage) and the GraphQL API at /graphql. Apps are never
//     served there. An old app link, /apps/<slug>/ and anything under it,
//     redirects to the app's own address (302, as a slug can later belong to
//     another app), if the caller may open the app.
//   - NewAppHandler is one app's, on that app's own port of the tailnet node
//     (ADR 0025): its page at /, the inline scripts moved out of it, its web
//     manifest and its icons, and nothing else, so neither the store page
//     nor the API is found there. It finds its app by the port, never by a
//     slug, so a removed app's port serves nothing, whatever app has its
//     slug now.
//
// Every response on an app's port carries a strict set of headers, the
// named checklist appHeaderChecklist (appheaders.go), its guards' refusals
// included: a Content-Security-Policy that lets an app's page run scripts
// only from its own origin and reach only its own origin, the app's port,
// so not the store's API either, and headers against sniffing, framing,
// referrers and openers. As the store serves a page it moves the page's
// inline scripts into files of their own on the app's port, at
// /__inline/<hash>.js (inlinescripts.go; ADR 0031). The old-link answers
// under /apps/ on the store's own listeners don't carry the checklist:
// they're the store's responses on the store's origin, a redirect or a
// plain-text refusal, never an app's bytes.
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
//
// The store keeps nothing in cookies (S7 of plans/family-security-layers.md,
// ADR 0029). Cookies ignore ports, so every app on the store's node, and,
// through Domain=, every app on the tailnet, can read, set and overwrite the
// cookies the store's origin gets. So the store sets none, and both handlers
// drop a request's Cookie header before anything else sees it
// (dropCookies): nothing in the store can sign anyone in, keep a session or
// decide anything from a cookie an app could have planted. An app can still
// fill the browser's cookie jar, which every request to the store and to
// every app then carries. The store's servers keep Go's default 1 MiB header
// limit (http.DefaultMaxHeaderBytes), which holds a full Chromium or Firefox
// jar of about 720 KiB; WebKit was seen to keep more cookies than fit, which
// ADR 0037 accepts.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"regexp"
	"strings"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/gql"
	"github.com/grantspeelman/humhive/internal/storepage"
)

// Header is the custom header every GraphQL request needs, set to "1".
const Header = "X-Humhive"

// NewHandler returns the store's HTTP handler, the same on localhost and on
// the tailnet's port 443, with the store page built into the binary.
func NewHandler(service *core.Service) http.Handler {
	return storeHandler(service, storepage.Files())
}

// storeHandler is NewHandler with page as the store page's web build.
func storeHandler(service *core.Service, page fs.FS) http.Handler {
	mux := http.NewServeMux()
	// The store page, and its files; the routes below are more specific, so
	// they win. Anything else under / that isn't one of the page's files is
	// 404. It has no method in its pattern, which would conflict with
	// /graphql's; servePage answers 405 to anything but GET and HEAD.
	mux.Handle("/", servePage(page))
	mux.Handle("/graphql", requireHeader(gql.NewHandler(service)))
	mux.Handle("GET /apps/{slug}", redirectOldLink(service))
	mux.Handle("GET /apps/{slug}/{rest...}", redirectOldLink(service))
	return wrapStore(service, mux)
}

// wrapStore returns the store's routes behind the guards (guarded).
func wrapStore(service *core.Service, routes http.Handler) http.Handler {
	return guarded(service, routes)
}

// NewAppHandler returns the handler of the app on the port, for that port's
// own listener on the tailnet (the node mounts it there; never on the
// loopback listener). The app is looked up by the port on every request.
// Every response carries the app headers (withAppHeaders), the guards'
// refusals, 404s and 405s included.
func NewAppHandler(service *core.Service, port int) http.Handler {
	return wrapApp(service, appRoutes(service, port))
}

// wrapApp returns an app's routes behind the guards (guarded), with the app
// headers on every response (withAppHeaders).
func wrapApp(service *core.Service, routes http.Handler) http.Handler {
	return withAppHeaders(guarded(service, routes))
}

// guarded returns routes behind the guards both handlers share: no
// cookies (dropCookies), a Host the store answers to (checkHost) and a
// caller it can tell (requireCaller).
func guarded(service *core.Service, routes http.Handler) http.Handler {
	return dropCookies(checkHost(service, requireCaller(routes)))
}

// dropCookies returns next with every request's Cookie header removed, so
// nothing in the store reads a cookie, which any app could have set.
func dropCookies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.Clone(r.Context())
		r.Header.Del("Cookie")
		next.ServeHTTP(w, r)
	})
}

// appRoutes serves the app on the port, at the root of its own origin: its
// page at /, the inline scripts moved out of it (under /__inline/, where
// the page's relative src="__inline/..." resolves), its web manifest and
// its icons. Anything else is 404, the store page and /graphql included, or
// 405 for a method other than GET or HEAD on one of those.
func appRoutes(service *core.Service, port int) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", serveApp(service, port))
	mux.Handle("GET /"+inlineDir+"{file}", serveInlineScript(service, port))
	mux.Handle("GET /manifest.webmanifest", serveManifest(service, port))
	mux.Handle("GET /icon-192.png", serveIcon(service, port, 192))
	mux.Handle("GET /icon-512.png", serveIcon(service, port, 512))
	return mux
}

// notJoinedHelp is the answer to an old app link before the store has
// joined the tailnet, when the app has no address to send the caller on to.
// Until then only the loopback listener answers, so the store page is at
// this same address.
const notJoinedHelp = "humhive: this app opens at its own address on your tailnet, once the store has joined it. " +
	"Log in to Tailscale from the store page here first."

// redirectOldLink sends an old app link, /apps/<slug> or /apps/<slug>/<rest>,
// on to the app's own address, with the rest of the path and the query: 302
// Found, not a permanent redirect, since a removed app's slug can be given
// to another app, on another port. The app is looked up through core, so
// an unknown slug is 404 and an app the caller may not open the plain 403
// serveBytes gives. Before the store has joined the tailnet there's no
// address to send them to: 503, saying so.
func redirectOldLink(service *core.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app, err := service.App(r.Context(), r.PathValue("slug"))
		if refused(w, r, err) {
			return
		}
		link := service.Link(app)
		if link == "" {
			http.Error(w, notJoinedHelp, http.StatusServiceUnavailable)
			return
		}
		// The path after /apps/<slug>/, as the caller escaped it.
		_, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.EscapedPath(), "/apps/"), "/")
		if r.URL.RawQuery != "" {
			rest += "?" + r.URL.RawQuery
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, link+rest, http.StatusFound)
	})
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

// serveApp serves the page of the app on the port, with the Home Screen
// tags, its inline scripts moved into files (externalise) and its own
// Content-Security-Policy.
func serveApp(service *core.Service, port int) http.Handler {
	return serveBytes("text/html; charset=utf-8", noCache, appDocumentCSP, func(ctx context.Context) ([]byte, error) {
		page, err := service.Page(ctx, port)
		if err != nil {
			return nil, err
		}
		return externalise(page).doc, nil
	})
}

// scriptFileName matches the name of an externalised script's file: a hex
// SHA-256, then .js.
var scriptFileName = regexp.MustCompile(`^[0-9a-f]{64}\.js$`)

// serveInlineScript serves one of the inline scripts moved out of the page
// of the app on the port, by its file name, from the page as it is now:
// what serveApp sends is worked out from the same bytes. It's 404 for a
// name that isn't one of them, and for a request with a Service-Worker
// header, which a browser sends when it fetches a service worker's script:
// no file an app controls may become a worker, even from a page without the
// app's CSP (whose worker-src 'none' blocks it first). The files are the
// app's own code, so they're shared as its page is: the page is read
// (service.Page, which checks sharing, S3) before the name is even looked
// at, so a caller the app isn't shared with gets the page's 403 "not shared
// with you" for every file under __inline/, whether or not it exists. Who
// may open the app can change, and so can the page, so like the page it's
// no-cache.
func serveInlineScript(service *core.Service, port int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Service-Worker") != "" {
			http.NotFound(w, r)
			return
		}
		file := r.PathValue("file")
		serveBytes("text/javascript; charset=utf-8", noCache, "", func(ctx context.Context) ([]byte, error) {
			page, err := service.Page(ctx, port)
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

// serveManifest serves the web manifest of the app on the port.
func serveManifest(service *core.Service, port int) http.Handler {
	return serveBytes("application/manifest+json", noCache, "", func(ctx context.Context) ([]byte, error) {
		return service.Manifest(ctx, port)
	})
}

// serveIcon serves the size×size icon of the app on the port. It depends
// only on the app's slug, which never changes, so it can be kept for a
// week.
func serveIcon(service *core.Service, port, size int) http.Handler {
	return serveBytes("image/png", weekLong, "", func(ctx context.Context) ([]byte, error) {
		return service.Icon(ctx, port, size)
	})
}

// notSharedHelp is the next step for someone opening an app that isn't
// shared with them, on its plain 403. It names no one: not the owner, whom
// the caller can't see.
const notSharedHelp = "If you need it, ask whoever made it to share it with the family."

// serveBytes serves what get returns, as contentType with cacheControl, or
// refuses as refused says. A csp other than "" replaces the
// Content-Security-Policy withAppHeaders set, as the app's page does
// (appDocumentCSP); the other app headers come from withAppHeaders. A
// refusal (404, the 403 "not shared with you", 500) keeps withAppHeaders'
// locked CSP (default-src 'none'): it's plain text with no scripts, styles
// or anything else to load, so the locked policy takes nothing away from
// it.
func serveBytes(contentType, cacheControl, csp string, get func(ctx context.Context) ([]byte, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := get(r.Context())
		if refused(w, r, err) {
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

// refused answers a request for an app that core turned down with err, and
// reports whether it did (false for a nil err): 404 when there's no such
// app, a plain 403 saying it's not shared with them for an app the caller
// may not open (core decides), which no cache keeps, and 500 for anything
// else.
func refused(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, core.ErrNotFound):
		http.NotFound(w, r)
	case errors.Is(err, core.ErrNotShared):
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "humhive: "+err.Error()+". "+notSharedHelp, http.StatusForbidden)
	default:
		http.Error(w, "humhive: couldn't read the app", http.StatusInternalServerError)
	}
	return true
}
