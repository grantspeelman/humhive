package web

import "net/http"

// appHeaderChecklist is the checklist of strict headers on every response
// on an app's port (NewAppHandler): the app's page, its inline scripts'
// files, its manifest and icons, and every refusal, 404, 405 and error
// there (S6 of plans/family-security-layers.md;
// docs/spike-findings.md, "App document headers"). withAppHeaders sets them
// all; the app's page then swaps in its own Content-Security-Policy
// (appDocumentCSP). Each rule, and why:
//
//   - Content-Security-Policy: appLockedCSP: what isn't the page needs
//     nothing at all, and nothing may frame it.
//   - X-Content-Type-Options: nosniff: the browser uses the Content-Type the
//     store sends, so a manifest, icon or error is never run as a script or
//     shown as a page.
//   - Origin-Agent-Cluster: ?1: the app gets an agent cluster of its own,
//     so it can't share memory with another page through document.domain.
//     (Each app is on its own port, so its origin's first page, whose
//     choice the browser keeps, is always one of the app's own.)
//   - Referrer-Policy: no-referrer: the app's address doesn't go to anyone
//     its page links to or loads from.
//   - X-Frame-Options: DENY: frame-ancestors 'none' for browsers too old to
//     know it, as the store page sends. Both stay until the wrapper arrives
//     (D16).
//   - Cross-Origin-Opener-Policy: same-origin: a pop-up the app opens, or a
//     page that opened the app, gets no handle on the other window. Browsers
//     ignore it on a document in a frame, so it won't get in the way of the
//     later sandboxed frame and its wrapper.
var appHeaderChecklist = []struct{ name, value string }{
	{"Content-Security-Policy", appLockedCSP},
	{"X-Content-Type-Options", "nosniff"},
	{"Origin-Agent-Cluster", "?1"},
	{"Referrer-Policy", "no-referrer"},
	{"X-Frame-Options", "DENY"},
	{"Cross-Origin-Opener-Policy", "same-origin"},
}

// appLockedCSP is the Content-Security-Policy of every response on an app's
// port but its page: it may load nothing and nothing may frame it.
const appLockedCSP = "default-src 'none'; frame-ancestors 'none'"

// appDocumentCSP is the Content-Security-Policy of every app's page
// (docs/spike-findings.md, "App document headers"; ADR 0031): its own
// origin's scripts, styles, images, fonts and manifest, inline styles,
// data: and blob: images, and requests to its own origin; nothing else: no
// outside scripts or requests, no forms sent anywhere, no <base>, plugins,
// frames or workers. Scripts come only from the app's own origin: the store
// moves the page's inline scripts into files there as it serves it
// (inlinescripts.go), so there are no hash sources, which would let a
// <script src> with a matching integrity load from anywhere, and no
// 'unsafe-inline', 'unsafe-eval' or 'unsafe-hashes'. worker-src is 'none'
// because without it a worker falls back to script-src 'self': an app could
// register one of its own __inline/ files as a service worker, then
// navigate into its scope to pages the worker makes up, with no CSP at all
// (serveInlineScript refuses worker fetches too). worker-src 'none' blocks
// every kind of worker, dedicated and shared ones as well as service
// workers, so an app can't start any. manifest-src is for the
// Home Screen tags' manifest link (core's injectHomeScreenTags); their
// apple-touch-icon is an image of the app's own. frame-ancestors is 'none',
// with no report-uri, until the wrapper and a report endpoint arrive (D16).
// 'self' is the app's own port origin (S5, ADR 0028), so connect-src 'self'
// doesn't reach the store's API, which answers only on the store's own
// origin.
const appDocumentCSP = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; manifest-src 'self'; " +
	"worker-src 'none'; form-action 'none'; base-uri 'none'; object-src 'none'; frame-src 'none'; " +
	"frame-ancestors 'none'"

// withAppHeaders returns next with appHeaderChecklist's headers on every
// response. They're set before next runs, so they're on its errors and
// redirects too, and next can replace one (as serveApp does the CSP).
func withAppHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		for _, rule := range appHeaderChecklist {
			h.Set(rule.name, rule.value)
		}
		next.ServeHTTP(w, r)
	})
}
