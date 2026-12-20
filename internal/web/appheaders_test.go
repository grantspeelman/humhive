package web

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The app headers' checklist (appHeaderChecklist), written out again here
// so the tests don't trust the table they check.
const (
	lockedCSP = "default-src 'none'; frame-ancestors 'none'"
	// The app page's CSP, with %s for its scripts' hash sources.
	documentCSP = "default-src 'none'; script-src 'self'%s; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; manifest-src 'self'; " +
		"form-action 'none'; base-uri 'none'; object-src 'none'; frame-src 'none'; frame-ancestors 'none'"
)

var checklist = []struct{ name, value string }{
	{"Content-Security-Policy", ""}, // lockedCSP, or the page's own
	{"X-Content-Type-Options", "nosniff"},
	{"Origin-Agent-Cluster", "?1"},
	{"Referrer-Policy", "no-referrer"},
	{"X-Frame-Options", "DENY"},
	{"Cross-Origin-Opener-Policy", "same-origin"},
}

// sha is the CSP hash source of text.
func sha(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// withHashes is documentCSP with the hash sources.
func withHashes(hashes ...string) string {
	var sources string
	for _, h := range hashes {
		sources += " " + h
	}
	return strings.Replace(documentCSP, "%s", sources, 1)
}

// checkAppHeaders checks every rule of the checklist on w, with csp as the
// Content-Security-Policy.
func checkAppHeaders(t *testing.T, what string, w *httptest.ResponseRecorder, csp string) {
	t.Helper()
	for _, rule := range checklist {
		want := rule.value
		if rule.name == "Content-Security-Policy" {
			want = csp
		}
		if got := w.Header().Values(rule.name); len(got) != 1 || got[0] != want {
			t.Errorf("%s: %s = %q, want just %q", what, rule.name, got, want)
		}
	}
}

func TestEveryAppResponseFollowsTheChecklist(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<!doctype html><title>Todo</title><script>go()</script>")
	page := withHashes(sha("go()"))
	for _, route := range []struct {
		method, path string
		code         int
		csp          string
	}{
		{http.MethodGet, "/apps/todo/", http.StatusOK, page},
		{http.MethodHead, "/apps/todo/", http.StatusOK, page},
		{http.MethodGet, "/apps/todo/manifest.webmanifest", http.StatusOK, lockedCSP},
		{http.MethodGet, "/apps/todo/icon-192.png", http.StatusOK, lockedCSP},
		{http.MethodGet, "/apps/todo/icon-512.png", http.StatusOK, lockedCSP},
		{http.MethodGet, "/apps/todo", http.StatusMovedPermanently, lockedCSP},
		{http.MethodGet, "/apps/nope/", http.StatusNotFound, lockedCSP},
		{http.MethodGet, "/apps/nope/manifest.webmanifest", http.StatusNotFound, lockedCSP},
		{http.MethodGet, "/apps/nope/icon-192.png", http.StatusNotFound, lockedCSP},
		{http.MethodGet, "/apps/nope", http.StatusMovedPermanently, lockedCSP},
		{http.MethodGet, "/apps/todo/other.js", http.StatusNotFound, lockedCSP},
		{http.MethodGet, "/apps/", http.StatusNotFound, lockedCSP},
		{http.MethodPost, "/apps/todo/", http.StatusMethodNotAllowed, lockedCSP},
	} {
		r := httptest.NewRequest(route.method, route.path, nil)
		r.Host = "localhost:4747"

		w := serve(h, r)

		what := route.method + " " + route.path
		if w.Code != route.code {
			t.Errorf("%s = %d, want %d", what, w.Code, route.code)
		}
		checkAppHeaders(t, what, w, route.csp)
	}
}

// The guards' refusals and a store that fails carry the headers too.
func TestAppRefusalsAndErrorsFollowTheChecklist(t *testing.T) {
	service, store := newStore(t)
	deploy(t, service, "<title>Todo</title>")
	r := httptest.NewRequest(http.MethodGet, "/apps/todo/", nil)
	r.Host = "localhost"

	if w := serve(storeHandler(service, testPage), r); w.Code != http.StatusForbidden {
		t.Errorf("no caller: %d, want 403", w.Code)
	} else {
		checkAppHeaders(t, "no caller", w, lockedCSP)
	}
	h := Loopback(storeHandler(service, testPage))
	r.Host = "evil.example"
	if w := serve(h, r); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("Host evil.example: %d, want 421", w.Code)
	} else {
		checkAppHeaders(t, "Host evil.example", w, lockedCSP)
	}
	store.Close()
	r.Host = "localhost"
	if w := serve(h, r); w.Code != http.StatusInternalServerError {
		t.Errorf("closed store: %d, want 500", w.Code)
	} else {
		checkAppHeaders(t, "closed store", w, lockedCSP)
	}
}

// The store page and the API keep their own headers.
func TestTheAppHeadersStayUnderApps(t *testing.T) {
	h, _ := newHandler(t)
	for _, w := range []*httptest.ResponseRecorder{
		get(h, "/", "localhost"), get(h, "/apps", "localhost"), serve(h, apiRequest("localhost", true)),
	} {
		if got := w.Header().Get("Cross-Origin-Opener-Policy"); got != "" {
			t.Errorf("a response outside /apps/ has Cross-Origin-Opener-Policy %q", got)
		}
	}
	if got := get(h, "/", "localhost").Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
		t.Errorf("the store page's CSP = %q, want its own", got)
	}
}

// scriptTag is an HTML <script> element, its attributes and its text, as
// the sample apps write them (no "</script" in a script, no <svg>).
var scriptTag = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)

// Every sample app's served page lists a hash for each of its inline
// scripts, worked out here from the file: its CRLF line endings become LF,
// as in the browser.
func TestTheSampleAppsInlineScriptsAreHashed(t *testing.T) {
	files, err := filepath.Glob("../../testdata/sample-apps/*.html")
	if err != nil || len(files) != 15 {
		t.Fatalf("the sample apps: %v, %v; want 15", files, err)
	}
	h, service := newHandler(t)
	for _, file := range files {
		doc, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		app, err := service.Deploy(onLaptop(t), doc)
		if err != nil {
			t.Fatalf("Deploy(%s): %v", file, err)
		}
		var hashes []string
		for _, m := range scriptTag.FindAllStringSubmatch(string(doc), -1) {
			if strings.Contains(strings.ToLower(m[1]), "src=") {
				continue
			}
			text := strings.ReplaceAll(strings.ReplaceAll(m[2], "\r\n", "\n"), "\r", "\n")
			hashes = append(hashes, sha(text))
		}
		if len(hashes) == 0 || !strings.Contains(string(doc), "\r\n") {
			t.Errorf("%s: %d inline scripts and CRLF %v; want some of each", file, len(hashes), strings.Contains(string(doc), "\r\n"))
		}

		w := get(h, "/apps/"+app.Slug+"/", "localhost")

		if got, want := w.Header().Get("Content-Security-Policy"), withHashes(hashes...); got != want {
			t.Errorf("%s: CSP = %q, want %q", file, got, want)
		}
	}
}

func TestInlineScriptHashes(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		want      []string // the texts hashed
	}{
		{"none", "<!doctype html><title>x</title><p>hi", nil},
		{"one", "<script>go()</script>", []string{"go()"}},
		{"CRLF", "<script>\r\na()\r\nb()\r\n</script>", []string{"\na()\nb()\n"}},
		{"lone CR", "<script>a()\rb()\r</script>", []string{"a()\nb()\n"}},
		{"CR at the end of a CRLF run", "<script>a()\r\r\nb()</script>", []string{"a()\n\nb()"}},
		{"empty", "<script></script>", []string{""}},
		{"in order, each once", "<script>a()</script><script>b()</script><script>a()</script><script></script><script></script>",
			[]string{"a()", "b()", ""}},
		{"src, with text", `<script src="x.js">ignored()</script><script SRC=y.js></script><script>in()</script>`, []string{"in()"}},
		{"a src-like attribute isn't src", `<script data-src="x.js">a()</script>`, []string{"a()"}},
		{"in head and body", "<html><head><script>h()</script></head><body><script>b()</script>", []string{"h()", "b()"}},
		{"entities stay as written", "<script>a &amp;&amp; b</script>", []string{"a &amp;&amp; b"}},
		{"markup inside", "<script>s = '<b>x</b>'; t = '<!-- <script>y</script> -->'</script>",
			[]string{"s = '<b>x</b>'; t = '<!-- <script>y</script> -->'"}},
		{"upper case", "<SCRIPT>up()</SCRIPT>", []string{"up()"}},
		{"end tag with spaces", "<script>a()</script \n>", []string{"a()"}},
		{"in a template", "<template><script>t()</script></template>", []string{"t()"}},
		{"in noscript, only text", "<noscript><script>n()</script></noscript><script>s()</script>", []string{"s()"}},
		{"in a title or textarea, only text", "<title><script>x()</script></title><textarea><script>y()</script></textarea>", nil},
		{"in svg, markup", "<svg><script>a &amp;&amp; b<![CDATA[ c < d ]]></script></svg>", []string{"a && b c < d "}},
		{"in svg, only its own text", "<svg><script>a()<!-- c --><g>x()</g>b()</script></svg>", []string{"a()b()"}},
		{"in svg, self-closing", "<svg><script/></svg><script>s()</script>", []string{"", "s()"}},
		{"in svg, with href", `<svg><script href="x.js">h()</script></svg>`, []string{"h()"}},
		{"a data block", `<script type="application/json">{"a":1}</script>`, []string{`{"a":1}`}},
		{"cut off at the end", "<script>half(", []string{"half("}},
		{"NUL", "<script>a\x00b</script>", []string{"a\uFFFDb"}},
		{"bad UTF-8", "<script>a\xffb\xe2\x82c\xed\xa0\x80d é</script>", []string{"a\uFFFDb\uFFFDc\uFFFD\uFFFD\uFFFDd é"}},
		{"UTF-8", "<script>s = 'Café ✅ 日本'</script>", []string{"s = 'Café ✅ 日本'"}},
	} {
		var want []string
		for _, text := range tc.want {
			want = append(want, strings.Trim(sha(text), "'"))
		}

		got := inlineScriptHashes([]byte(tc.doc))

		if !slices.Equal(got, want) {
			t.Errorf("%s: inlineScriptHashes(%q) = %q, want %q (of %q)", tc.name, tc.doc, got, want, tc.want)
		}
	}
}

// The page's CSP is worked out from the page as served, after the Home
// Screen tags went in, and follows the app's updates.
func TestTheAppPagesCSPFollowsItsUpdates(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title><script>one()</script>")
	if got, want := get(h, "/apps/todo/", "localhost").Header().Get("Content-Security-Policy"), withHashes(sha("one()")); got != want {
		t.Errorf("CSP = %q, want %q", got, want)
	}
	if _, err := service.Update(onLaptop(t), "todo", []byte("<title>Todo</title><script>two()</script><script>\r\n</script>")); err != nil {
		t.Fatal(err)
	}

	w := get(h, "/apps/todo/", "localhost")

	if got, want := w.Header().Get("Content-Security-Policy"), withHashes(sha("two()"), sha("\n")); got != want {
		t.Errorf("CSP after the update = %q, want %q", got, want)
	}
	if !strings.Contains(w.Body.String(), `<link rel="manifest"`) {
		t.Errorf("the page has no Home Screen tags: %q", w.Body)
	}
}
