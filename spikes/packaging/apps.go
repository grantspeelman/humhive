package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

//go:embed static
var staticFS embed.FS

type server struct {
	cfg  config
	logs *logs
	apps appSet
	// caFingerprint is the CA's SHA-256, printed for the phone run.
	caFingerprint string
}

type app struct {
	name       string                  // host label, from the file name
	doc        []byte                  // the downloaded HTML, unchanged
	packed     []byte                  // doc after the packager (pack.go): libraries rewritten
	libs       map[string]*vendoredLib // vendored libraries this app uses, by vendorPath()
	title      string
	themeColor string
	icons      map[int][]byte // PNG by size
}

type appSet map[string]*app

func (a appSet) names() []string {
	var out []string
	for n := range a {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

var (
	titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	themeRe = regexp.MustCompile(`(?is)<meta\s+name=["']theme-color["']\s+content=["'](#[0-9a-f]{6})["']`)
	headRe  = regexp.MustCompile(`(?i)</head>`)
	labelRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// loadApps reads every <name>.html in the given directories. The name
// becomes the host label: <name>.spike.test and <name>-app.spike.test.
func loadApps(dirs []string) (appSet, error) {
	apps := appSet{}
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		files, err := filepath.Glob(filepath.Join(dir, "*.html"))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			name := strings.ToLower(strings.TrimSuffix(filepath.Base(f), ".html"))
			if !labelRe.MatchString(name) {
				return nil, fmt.Errorf("%s: name is not a valid host label", f)
			}
			if _, dup := apps[name]; dup {
				return nil, fmt.Errorf("%s: duplicate app name %q", f, name)
			}
			doc, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			a := &app{name: name, doc: doc, title: name, themeColor: "#3b6ea5"}
			if m := titleRe.FindSubmatch(doc); m != nil {
				if t := strings.TrimSpace(html.UnescapeString(string(m[1]))); t != "" {
					a.title = t
				}
			}
			if m := themeRe.FindSubmatch(doc); m != nil {
				a.themeColor = strings.ToLower(string(m[1]))
			}
			a.icons = map[int][]byte{192: solidPNG(192, a.themeColor), 512: solidPNG(512, a.themeColor)}
			apps[name] = a
		}
	}
	if len(apps) == 0 {
		return nil, fmt.Errorf("no .html files in %v", dirs)
	}
	return apps, nil
}

// frameSetup is the frame setup and extra sandbox tokens chosen for one page
// load, from the query string: setup=a|b|none and tokens=forms,modals.
type frameSetup struct {
	name   string   // "a", "b" or "none" (control: no sandbox, no CSP)
	tokens []string // extra sandbox tokens, without the "allow-" prefix
	harden []string // mitigations to try on the app document, beyond the plan
	unpack bool     // pack=off: serve the downloaded document unpackaged
	csp    string   // csp=enforce (default), report-only or hash (see cspModes)
}

// cspModes are the app CSP variants for question 2: the plan's policy
// enforced; the same policy report-only (to find what an unpackaged app
// loads at run time); and the plan's policy with 'unsafe-inline' in
// script-src replaced by the hashes of the app's inline scripts.
var cspModes = map[string]bool{"enforce": true, "report-only": true, "hash": true}

// extraTokens are the only tokens that may be added. The plan never uses
// allow-popups, allow-popups-to-escape-sandbox, allow-top-navigation*,
// or allow-downloads.
var extraTokens = map[string]bool{"forms": true, "modals": true}

// hardening are optional mitigations for the app document, chosen with
// harden=<name>,...: webrtc-block adds CSP "webrtc 'block'", and
// dns-prefetch-off sends "X-DNS-Prefetch-Control: off".
var hardening = map[string]bool{"webrtc-block": true, "dns-prefetch-off": true}

func parseSetup(r *http.Request) (frameSetup, error) {
	q := r.URL.Query()
	fs := frameSetup{name: q.Get("setup")}
	if fs.name == "" {
		fs.name = "b"
	}
	if fs.name != "a" && fs.name != "b" && fs.name != "none" {
		return fs, fmt.Errorf("setup must be a, b or none")
	}
	if t := q.Get("tokens"); t != "" {
		for _, tok := range strings.Split(t, ",") {
			if !extraTokens[tok] {
				return fs, fmt.Errorf("token %q is not allowed (only forms, modals)", tok)
			}
			fs.tokens = append(fs.tokens, tok)
		}
	}
	switch q.Get("pack") {
	case "", "on":
	case "off":
		fs.unpack = true
	default:
		return fs, fmt.Errorf("pack must be on or off")
	}
	fs.csp = q.Get("csp")
	if fs.csp == "" {
		fs.csp = "enforce"
	}
	if !cspModes[fs.csp] {
		return fs, fmt.Errorf("csp must be enforce, report-only or hash")
	}
	if h := q.Get("harden"); h != "" {
		for _, m := range strings.Split(h, ",") {
			if !hardening[m] {
				return fs, fmt.Errorf("harden %q is not known (webrtc-block, dns-prefetch-off)", m)
			}
			fs.harden = append(fs.harden, m)
		}
	}
	return fs, nil
}

func (fs frameSetup) hardened(m string) bool { return slices.Contains(fs.harden, m) }

func (fs frameSetup) sandbox() string {
	parts := []string{"allow-scripts"}
	if fs.name == "b" {
		parts = append(parts, "allow-same-origin")
	}
	for _, t := range fs.tokens {
		parts = append(parts, "allow-"+t)
	}
	return strings.Join(parts, " ")
}

func (s *server) origin(label string) string {
	if s.cfg.httpsPort == "443" {
		return "https://" + label + ".spike.test"
	}
	return "https://" + label + ".spike.test:" + s.cfg.httpsPort
}

// appCSP is the app document's policy from the plan, word for word.
func appCSP(wrapperOrigin string) string {
	return "default-src 'none'; " +
		"script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; " +
		"form-action 'none'; base-uri 'none'; object-src 'none'; frame-src 'none'; " +
		"frame-ancestors " + wrapperOrigin + "; report-uri /csp-report"
}

// wrapperCSP is the wrapper page's policy from the plan, word for word.
func wrapperCSP(frameOrigin string) string {
	return "default-src 'none'; " +
		"script-src 'self'; style-src 'self'; img-src 'self'; manifest-src 'self'; " +
		"worker-src 'self'; connect-src 'self'; frame-src " + frameOrigin + "; " +
		"form-action 'none'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'"
}

func hostOnly(hostport string) string {
	h, _, err := net.SplitHostPort(hostport)
	if err != nil {
		h = hostport
	}
	return strings.ToLower(strings.TrimSuffix(h, "."))
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := hostOnly(r.Host)
	if isAttackerHost(host) || net.ParseIP(host) != nil {
		s.serveAttacker(w, r, "https")
		return
	}

	s.logs.write("requests", map[string]any{
		"method": r.Method, "host": r.Host, "path": r.URL.Path, "query": r.URL.RawQuery,
		"referer": r.Referer(), "secFetchDest": r.Header.Get("Sec-Fetch-Dest"), "secFetchSite": r.Header.Get("Sec-Fetch-Site"),
	})

	if r.URL.Path == "/csp-report" {
		s.serveCSPReport(w, r)
		return
	}
	if host == "spike.test" {
		// The iPhone run's smoke check and index of test links (phone.go):
		// GET / only.
		if r.URL.Path != "/" || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.NotFound(w, r)
			return
		}
		commonHeaders(w)
		s.servePhoneIndex(w, true)
		return
	}
	label, ok := strings.CutSuffix(host, ".spike.test")
	if !ok || strings.Contains(label, ".") {
		http.NotFound(w, r)
		return
	}
	if a := s.apps[label]; a != nil {
		s.serveWrapperHost(w, r, a)
		return
	}
	if name, ok := strings.CutSuffix(label, "-app"); ok && s.apps[name] != nil {
		s.serveFrameHost(w, r, s.apps[name])
		return
	}
	http.NotFound(w, r)
}

func commonHeaders(w http.ResponseWriter) {
	w.Header().Set("Origin-Agent-Cluster", "?1")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

var wrapperTmpl = template.Must(template.New("wrapper").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<link rel="manifest" href="{{.ManifestHref}}">
<link rel="apple-touch-icon" href="/__snug/icon-192.png">
<meta name="theme-color" content="{{.ThemeColor}}">
<link rel="stylesheet" href="/__snug/wrapper.css">
<script src="/__snug/wrapper.js" defer></script>
</head>
<body data-app="{{.Name}}" data-setup="{{.Setup}}" data-frame-origin="{{.FrameOrigin}}">
<iframe id="app" title="{{.Title}}" sandbox="{{.Sandbox}}" src="{{.FrameSrc}}"></iframe>
</body>
</html>
`))

// serveWrapperHost serves <app>.spike.test: the wrapper page, its files,
// the manifest, icons and service worker, and in setup (a) the app
// document itself under /app/.
func (s *server) serveWrapperHost(w http.ResponseWriter, r *http.Request, a *app) {
	commonHeaders(w)
	wrapperOrigin := s.origin(a.name)
	switch r.URL.Path {
	case "/":
		fs, err := parseSetup(r)
		if err != nil || fs.name == "none" {
			http.Error(w, "bad setup: use setup=a or setup=b (setup=none is served on the frame host)", http.StatusBadRequest)
			return
		}
		frameOrigin, frameSrc := wrapperOrigin, "/app/?"+r.URL.RawQuery
		if fs.name == "b" {
			frameOrigin = s.origin(a.name + "-app")
			frameSrc = frameOrigin + "/?" + r.URL.RawQuery
		}
		w.Header().Set("Content-Security-Policy", wrapperCSP(frameOrigin))
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var buf bytes.Buffer
		if err := wrapperTmpl.Execute(&buf, map[string]any{
			"Title": a.title, "ThemeColor": a.themeColor, "Name": a.name, "Setup": fs.name,
			"FrameOrigin": frameOrigin, "Sandbox": fs.sandbox(), "FrameSrc": template.URL(frameSrc),
			"ManifestHref": template.URL(withQuery("/manifest.webmanifest", r.URL.RawQuery)),
		}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Write(buf.Bytes())
	case "/app/":
		s.serveAppDocument(w, r, a, wrapperOrigin, false)
	case "/manifest.webmanifest":
		// The installed app opens the configuration it was installed from:
		// start_url carries the wrapper page's whole query (setup, tokens,
		// csp and so on), as the manifest link passes it on. With only
		// setup=, an app installed from the chosen configuration would open
		// without allow-forms and allow-modals. The store itself has no such
		// query: its start_url is "/". id is fixed to "/" so the app's
		// identity does not depend on the query.
		fs, err := parseSetup(r)
		if err != nil || fs.name == "none" {
			http.Error(w, "bad setup", http.StatusBadRequest)
			return
		}
		short := []rune(a.title)
		if len(short) > 12 {
			short = short[:12] // placeholder rule; the real one is still open
		}
		w.Header().Set("Content-Type", "application/manifest+json")
		json.NewEncoder(w).Encode(map[string]any{
			"id": "/", "name": a.title, "short_name": strings.TrimSpace(string(short)),
			"start_url": withQuery("/", r.URL.RawQuery), "scope": "/", "display": "standalone",
			"theme_color": a.themeColor, "background_color": "#ffffff",
			"icons": []map[string]string{
				{"src": "/__snug/icon-192.png", "sizes": "192x192", "type": "image/png"},
				{"src": "/__snug/icon-512.png", "sizes": "512x512", "type": "image/png"},
			},
		})
	case "/__snug/icon-192.png", "/__snug/icon-512.png":
		size, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/__snug/icon-"), ".png"))
		w.Header().Set("Content-Type", "image/png")
		w.Write(a.icons[size])
	case "/sw.js":
		s.serveServiceWorker(w, r, a, "static/sw.js", true)
	case "/__snug/wrapper.js":
		serveStatic(w, "static/wrapper.js", "text/javascript")
	case "/__snug/wrapper.css":
		serveStatic(w, "static/wrapper.css", "text/css")
	case "/__snug/log":
		s.serveWrapperLog(w, r, a)
	default:
		// Setup (a): the app's vendored libraries, next to its document.
		if p, ok := strings.CutPrefix(r.URL.Path, "/app/"); ok {
			s.serveVendored(w, r, a, p, true)
			return
		}
		http.NotFound(w, r)
	}
}

// serveFrameHost serves <app>-app.spike.test: the app document for setup
// (b), and for the control (setup=none) with no CSP at all.
func (s *server) serveFrameHost(w http.ResponseWriter, r *http.Request, a *app) {
	commonHeaders(w)
	switch r.URL.Path {
	case "/":
		s.serveAppDocument(w, r, a, s.origin(a.name), true)
	case "/app-sw.js":
		s.serveServiceWorker(w, r, a, "static/app-sw.js", false)
	case "/__snug/app-sw-register.js":
		serveStatic(w, "static/app-sw-register.js", "text/javascript")
	case "/__test/attachment":
		// A same-origin response that asks to be saved, for the backup
		// run's "the frame cannot download" checks: the wrapper's
		// frame-src allows navigating the frame here, so only the sandbox
		// stands between it and a download. It stands in for any
		// same-origin response an app could get served as an attachment.
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="evil.exe"`)
		io.WriteString(w, "MZ not really a program\n")
	default:
		s.serveVendored(w, r, a, strings.TrimPrefix(r.URL.Path, "/"), false)
	}
}

func (s *server) serveAppDocument(w http.ResponseWriter, r *http.Request, a *app, wrapperOrigin string, frameHost bool) {
	fs, err := parseSetup(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// Setup (a) is only served from the wrapper host, (b) and the control
	// only from the frame host.
	if (fs.name == "a") == frameHost {
		http.Error(w, "this setup is not served on this host", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	doc := a.doc
	if fs.name != "none" && !fs.unpack {
		doc = a.packed
	}
	if fs.name == "b" {
		// The wrapper's service worker cannot control a cross-origin frame,
		// so the frame registers its own (see the plan).
		doc = injectBeforeHead(doc, `<script src="/__snug/app-sw-register.js"></script>`)
	}
	if fs.name != "none" {
		csp := appCSP(wrapperOrigin)
		if fs.hardened("webrtc-block") {
			csp += "; webrtc 'block'"
		}
		header := "Content-Security-Policy"
		switch fs.csp {
		case "report-only":
			header = "Content-Security-Policy-Report-Only"
		case "hash":
			// Computed at serve time over the document served. The
			// injected service worker script is external, so it needs
			// no hash: 'self' covers it.
			csp = strings.Replace(csp, "script-src 'self' 'unsafe-inline'",
				strings.Join(append([]string{"script-src 'self'"}, inlineScriptHashes(doc)...), " "), 1)
		}
		w.Header().Set(header, csp)
	}
	if fs.hardened("dns-prefetch-off") {
		w.Header().Set("X-DNS-Prefetch-Control", "off")
	}
	w.Write(doc)
}

// injectBeforeHead inserts snippet before the first </head>, or at the
// start of the document if it has none.
func injectBeforeHead(doc []byte, snippet string) []byte {
	if loc := headRe.FindIndex(doc); loc != nil {
		out := append([]byte{}, doc[:loc[0]]...)
		out = append(out, snippet...)
		return append(out, doc[loc[0]:]...)
	}
	return append([]byte(snippet), doc...)
}

// serveVendored serves a library copy made by the packager, only for an
// app that uses it. On the wrapper host (setup (a)) it adds
// Access-Control-Allow-Origin: the app's <script integrity crossorigin>
// fetches it in CORS mode, and the frame's opaque origin makes that a
// cross-origin request. In (b) the fetch is same-origin and needs none.
// Cross-Origin-Resource-Policy keeps other sites from loading it.
func (s *server) serveVendored(w http.ResponseWriter, r *http.Request, a *app, p string, wrapperHost bool) {
	lib := a.libs[p]
	if lib == nil {
		http.NotFound(w, r)
		return
	}
	ct := mime.TypeByExtension(path.Ext(p))
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-site")
	if wrapperHost {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	w.Write(lib.body)
}

// withQuery appends a query string to p, if there is one.
func withQuery(p, rawQuery string) string {
	if rawQuery == "" {
		return p
	}
	return p + "?" + rawQuery
}

// precacheList is what a service worker caches at install. The worker is
// registered with the query of the page that registered it, which is also
// the configuration (setup, tokens, csp) that page was opened with, so the
// cached documents are the ones that configuration gets.
//
//   - The wrapper's (wrapperHost): the wrapper page, its manifest, script,
//     style and icons. In setup (a) also the app document and its vendored
//     files, which sit on the wrapper's host (whether the worker may serve
//     them to the opaque-origin frame is what the control checks).
//   - The frame's, setup (b): the app document, the injected script that
//     registers the worker, and the app's vendored files.
func (s *server) precacheList(a *app, fs frameSetup, rawQuery string, wrapperHost bool) []string {
	var out []string
	vendored := func(prefix string) {
		if fs.unpack {
			return
		}
		var paths []string
		for p := range a.libs {
			paths = append(paths, prefix+p)
		}
		sort.Strings(paths)
		out = append(out, paths...)
	}
	if wrapperHost {
		out = append(out, withQuery("/", rawQuery), withQuery("/manifest.webmanifest", rawQuery),
			"/__snug/wrapper.js", "/__snug/wrapper.css", "/__snug/icon-192.png", "/__snug/icon-512.png")
		if fs.name == "a" {
			out = append(out, withQuery("/app/", rawQuery))
			vendored("/app/")
		}
		return out
	}
	out = append(out, withQuery("/", rawQuery), "/__snug/app-sw-register.js")
	vendored("/")
	return out
}

// serveServiceWorker serves a service worker script with its precache list
// and network timeout filled in (the "__PRECACHE__" and
// "__NETWORK_TIMEOUT_MS__" placeholders), as the store would generate it at
// upload.
func (s *server) serveServiceWorker(w http.ResponseWriter, r *http.Request, a *app, name string, wrapperHost bool) {
	fs, err := parseSetup(r)
	// The frame host only serves setup (b).
	if err != nil || fs.name == "none" || (!wrapperHost && fs.name != "b") {
		http.Error(w, "bad setup", http.StatusBadRequest)
		return
	}
	b, err := staticFS.ReadFile(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// sw-timeout=<ms>: fall back to the cache when the network has not
	// answered by then (a variant tried in Q3; 0, the default, waits for
	// the fetch to fail).
	timeout := 0
	if v := r.URL.Query().Get("sw-timeout"); v != "" {
		if timeout, err = strconv.Atoi(v); err != nil || timeout < 0 || timeout > 60000 {
			http.Error(w, "sw-timeout must be 0 to 60000 (ms)", http.StatusBadRequest)
			return
		}
	}
	list, _ := json.Marshal(s.precacheList(a, fs, r.URL.RawQuery, wrapperHost))
	b = bytes.Replace(b, []byte("__PRECACHE__"), list, 1)
	b = bytes.Replace(b, []byte("__NETWORK_TIMEOUT_MS__"), []byte(strconv.Itoa(timeout)), 1)
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Write(b)
}

func serveStatic(w http.ResponseWriter, name, contentType string) {
	b, err := staticFS.ReadFile(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType+"; charset=utf-8")
	w.Write(b)
}

// serveWrapperLog records what the wrapper's message handler saw and did,
// so the scripts can check the backup rules.
func (s *server) serveWrapperLog(w http.ResponseWriter, r *http.Request, a *app) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	var entry any
	if json.Unmarshal(body, &entry) != nil {
		entry = string(body)
	}
	s.logs.write("wrapper", map[string]any{"app": a.name, "entry": entry})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) serveCSPReport(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	var report any
	if json.Unmarshal(body, &report) != nil {
		report = string(body)
	}
	s.logs.write("csp", map[string]any{"host": r.Host, "contentType": r.Header.Get("Content-Type"), "report": report})
	w.WriteHeader(http.StatusNoContent)
}

func solidPNG(size int, hex string) []byte {
	c := color.RGBA{0x3b, 0x6e, 0xa5, 0xff}
	if v, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32); err == nil {
		c = color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff}
	}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}
