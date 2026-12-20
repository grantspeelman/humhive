package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/encoding/unicode"
)

// appHeaderChecklist is the checklist of strict headers on every response
// under /apps/: the app's page, its manifest and icons, the redirect to the
// page and every 404 and error there (S6 of plans/family-security-layers.md;
// docs/spike-findings.md, "App document headers"). withAppHeaders sets them
// all; the app's page then swaps in its own Content-Security-Policy
// (appDocumentCSP), with its inline scripts' hashes. Each rule, and why:
//
//   - Content-Security-Policy: appLockedCSP: what isn't the page needs
//     nothing at all, and nothing may frame it.
//   - X-Content-Type-Options: nosniff: the browser uses the Content-Type the
//     store sends, so a manifest, icon or error is never run as a script or
//     shown as a page.
//   - Origin-Agent-Cluster: ?1: the app gets an agent cluster of its own,
//     so it can't share memory with another page through document.domain.
//     (Until S5 apps share the store page's origin, and a browser keeps the
//     choice the origin's first page made.)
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

// appLockedCSP is the Content-Security-Policy of every response under /apps/
// but the app's page: it may load nothing and nothing may frame it.
const appLockedCSP = "default-src 'none'; frame-ancestors 'none'"

// The app's page's Content-Security-Policy, around the hashes of its inline
// scripts (docs/spike-findings.md, "App document headers"; ADR 0009). Its
// own origin's scripts, styles, images, fonts and manifest, inline styles,
// data: and blob: images, and requests to its own origin; nothing else: no
// outside scripts or requests, no forms sent anywhere, no <base>, plugins
// or frames, and no 'unsafe-inline', 'unsafe-eval' or 'unsafe-hashes' for
// scripts (ADR 0009). manifest-src is for the Home Screen tags' manifest
// link (core's injectHomeScreenTags); their apple-touch-icon is an image of
// the app's own. frame-ancestors is 'none', with no report-uri, until the
// wrapper and a report endpoint arrive (D16).
const (
	appCSPBeforeHashes = "default-src 'none'; script-src 'self'"
	appCSPAfterHashes  = "; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; " +
		"connect-src 'self'; manifest-src 'self'; form-action 'none'; base-uri 'none'; object-src 'none'; " +
		"frame-src 'none'; frame-ancestors 'none'"
)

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

// appDocumentCSP returns the Content-Security-Policy of an app's page, doc,
// as the store serves it: its inline scripts are allowed by their hashes.
func appDocumentCSP(doc []byte) string {
	var b strings.Builder
	b.WriteString(appCSPBeforeHashes)
	for _, hash := range inlineScriptHashes(doc) {
		b.WriteString(" '" + hash + "'")
	}
	b.WriteString(appCSPAfterHashes)
	return b.String()
}

// inlineScriptHashes returns the CSP hash sources (sha256-<base64>) of the
// inline scripts in doc, an HTML page served as UTF-8, each once, in the
// order they first appear.
//
// It hashes what the browser hashes, a script's text after parsing:
//
//   - doc is decoded as the browser decodes UTF-8, each bad byte sequence
//     becoming U+FFFD by the WHATWG rules (x/text's decoder);
//   - the HTML parser (x/net/html's, as the browser's) turns CRLF and lone
//     CR into LF and NUL into U+FFFD, and builds the tree the browser does:
//     a <script> in <svg> is parsed as markup (its entities and CDATA
//     decoded), and one in <noscript>, <title> or <textarea> is only text,
//     as with scripting on.
//   - a script's text is its own text children only, as the browser's
//     "child text content": not the comments or elements an <svg> script
//     can hold.
//
// Every <script> element without a src attribute counts, empty ones
// included (the hash of ""), wherever it is: in a <template> it runs once
// cloned into the page; one that never runs (a data block, one in <math>,
// one cut off at the end of the file) adds a hash that does no harm, while
// a missing hash would stop a script that should run. A <script src> is
// left out: the browser ignores its text.
func inlineScriptHashes(doc []byte) []string {
	if !utf8.Valid(doc) {
		// The UTF-8 decoder never fails: it replaces what it can't decode.
		doc, _ = unicode.UTF8.NewDecoder().Bytes(doc)
	}
	// Parse fails only when reading fails, which a bytes.Reader never does.
	root, _ := html.Parse(bytes.NewReader(doc))
	var hashes []string
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || n.DataAtom != atom.Script || hasAttr(n, "src") {
			continue
		}
		var text strings.Builder
		for c := range n.ChildNodes() {
			if c.Type == html.TextNode {
				text.WriteString(c.Data)
			}
		}
		sum := sha256.Sum256([]byte(text.String()))
		hash := "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
		if !slices.Contains(hashes, hash) {
			hashes = append(hashes, hash)
		}
	}
	return hashes
}

// hasAttr reports whether n has an attribute called key, in no namespace.
func hasAttr(n *html.Node, key string) bool {
	return slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Namespace == "" && a.Key == key })
}
