package web

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// hexSHA is the hex SHA-256 of text, an externalised script's file name
// without .js.
func hexSHA(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// ext is the external form of a script with text and, after its src, the
// attributes attrs (as markup, each with a leading space).
func ext(text, attrs string) string {
	return `<script src="__inline/` + hexSHA(text) + `.js"` + attrs + `></script>`
}

// files is the files map of scripts with texts.
func files(texts ...string) map[string]string {
	m := map[string]string{}
	for _, text := range texts {
		m[hexSHA(text)+".js"] = text
	}
	return m
}

func TestExternalise(t *testing.T) {
	for _, tc := range []struct {
		name, doc, want string
		files           map[string]string
	}{
		{"no scripts", "<!doctype html><title>x</title><p>hi", "<!doctype html><title>x</title><p>hi", files()},
		{"one", "<!doctype html><title>x</title><script>go()</script><p>hi",
			"<!doctype html><title>x</title>" + ext("go()", "") + "<p>hi", files("go()")},
		{"several, in head and body, each file once",
			"<html><head><script>h()</script></head><body><script>b()</script><script>h()</script></body></html>",
			"<html><head>" + ext("h()", "") + "</head><body>" + ext("b()", "") + ext("h()", "") + "</body></html>",
			files("h()", "b()")},
		{"empty", "<script></script>", ext("", ""), files("")},
		{"CRLF", "<script>\r\na()\r\nb()\r\n</script>\r\n<p>x\r\n", ext("\na()\nb()\n", "") + "\r\n<p>x\r\n", files("\na()\nb()\n")},
		{"lone CR", "<script>a()\rb()\r</script>", ext("a()\nb()\n", ""), files("a()\nb()\n")},
		{"NUL", "<script>a\x00b</script>", ext("a\uFFFDb", ""), files("a\uFFFDb")},
		{"bad UTF-8, kept as it is outside scripts", "<p>\xff<script>a\xffb\xe2\x82c\xed\xa0\x80d é</script>",
			"<p>\xff" + ext("a\uFFFDb\uFFFDc\uFFFD\uFFFD\uFFFDd é", ""), files("a\uFFFDb\uFFFDc\uFFFD\uFFFD\uFFFDd é")},
		{"UTF-8", "<script>s = 'Café ✅ 日本'</script>", ext("s = 'Café ✅ 日本'", ""), files("s = 'Café ✅ 日本'")},
		{"a UTF-8 BOM, dropped", "\xEF\xBB\xBF<!doctype html><script>a()</script>", "<!doctype html>" + ext("a()", ""), files("a()")},
		{"entities and markup stay as written", "<script>a &amp;&amp; b; s = '<b>x</b>'; t = '<!-- <script>y</script> -->'</script>",
			ext("a &amp;&amp; b; s = '<b>x</b>'; t = '<!-- <script>y</script> -->'", ""),
			files("a &amp;&amp; b; s = '<b>x</b>'; t = '<!-- <script>y</script> -->'")},
		{"upper case, end tag with spaces", "<SCRIPT>up()</SCRIPT \n><p>", ext("up()", "") + "<p>", files("up()")},
		{"self-closing slash, which HTML ignores", "<script/>a()</script>", ext("a()", ""), files("a()")},
		{"in a template", "<template><script>t()</script></template>", "<template>" + ext("t()", "") + "</template>", files("t()")},
		{"in a table", "<table><script>t()</script><tr><td>x</table>", "<table>" + ext("t()", "") + "<tr><td>x</table>", files("t()")},
		{"a stray end tag", "</script><script>a()</script>", "</script>" + ext("a()", ""), files("a()")},

		// Attributes.
		{"a module keeps async", `<script type="module" async defer id=m>m()</script>`, ext("m()", ` type="module" async="" id="m"`), files("m()")},
		{"a module, any ASCII case and whitespace", "<script type=\" \tMODULE\n\">m()</script>", ext("m()", ` type="module"`), files("m()")},
		{"a classic script drops what doesn't apply",
			`<script type="text/javascript" async defer nomodule id=c data-x=1 crossorigin integrity="sha256-x" nonce=n ` +
				`referrerpolicy=origin fetchpriority=high blocking=render charset=utf-8 attributionsrc for=window event=onload class=k>c()</script>`,
			ext("c()", ` nomodule="" id="c" data-x="1" for="window" event="onload" class="k"`), files("c()")},
		{"values escaped", `<script id='a"b&amp;c<'>x()</script>`, ext("x()", ` id="a&#34;b&amp;c&lt;"`), files("x()")},
		{"an empty type", `<script type="">a()</script>`, ext("a()", ""), files("a()")},
		{"JavaScript types", `<script type=" TEXT/JavaScript ">a()</script><script type=application/ecmascript>b()</script>`,
			ext("a()", "") + ext("b()", ""), files("a()", "b()")},
		{"a language", `<script language=JavaScript1.2>a()</script><script language="">b()</script>`,
			ext("a()", "") + ext("b()", ""), files("a()", "b()")},
		{"type wins over language", `<script type="" language=vbscript>a()</script>`, ext("a()", ""), files("a()")},

		// Left as written.
		{"src, with text", `<script src="x.js">ignored()</script><script SRC=y.js></script><script src="">e()</script>`,
			`<script src="x.js">ignored()</script><script SRC=y.js></script><script src="">e()</script>`, files()},
		{"a src-like attribute isn't src", `<script data-src="x.js">a()</script>`, ext("a()", ` data-src="x.js"`), files("a()")},
		{"data blocks and types that don't run",
			`<script type="application/json">{"a":1}</script><script type=text/template><b></b></script>` +
				`<script type="text/javascript; charset=utf-8">p()</script><script type=" ">w()</script>` +
				`<script type="text/javaſcript">k()</script><script language=vbscript>v()</script>`,
			`<script type="application/json">{"a":1}</script><script type=text/template><b></b></script>` +
				`<script type="text/javascript; charset=utf-8">p()</script><script type=" ">w()</script>` +
				`<script type="text/javaſcript">k()</script><script language=vbscript>v()</script>`, files()},
		{"an import map and speculation rules",
			`<script type="importmap">{"imports":{}}</script><script type="speculationrules">{}</script>`,
			`<script type="importmap">{"imports":{}}</script><script type="speculationrules">{}</script>`, files()},
		{"in svg and math, even in an HTML integration point",
			"<svg><script>a &amp;&amp; b<![CDATA[ </script> ]]></script><foreignObject><script>f()</script></foreignObject>" +
				"<style><script>s()</script></style></svg><math><script>m()</script></math><script>after()</script>",
			"<svg><script>a &amp;&amp; b<![CDATA[ </script> ]]></script><foreignObject><script>f()</script></foreignObject>" +
				"<style><script>s()</script></style></svg><math><script>m()</script></math>" + ext("after()", ""),
			files("after()")},
		{"after a self-closing svg and a stray </svg>", "<svg/></svg><script>a()</script>", "<svg/></svg>" + ext("a()", ""), files("a()")},
		{"in noscript, a title or a textarea, only text",
			"<noscript><script>n()</script></noscript><title><script>x()</script></title><textarea><script>y()</script></textarea>",
			"<noscript><script>n()</script></noscript><title><script>x()</script></title><textarea><script>y()</script></textarea>", files()},
		{"cut off at the end, which never runs", "<script>a()</script><script>half(", ext("a()", "") + "<script>half(", files("a()")},
		{"a UTF-16 BOM: not UTF-8, so no scripts", "\xFF\xFE<\x00s\x00c\x00r\x00i\x00p\x00t\x00>\x00",
			"\xFF\xFE<\x00s\x00c\x00r\x00i\x00p\x00t\x00>\x00", files()},
		// The tokenizer reads the <style> in foreignObject as markup, so it
		// takes </svg> for the end of the svg and the script for one in
		// HTML; the parser has the HTML <style>'s text. The rewrite doesn't
		// parse to the same tree, so the page goes out as written.
		{"a rewrite the parser disagrees with",
			"<script>first()</script><svg><foreignObject><style></svg><script>a()</script></style></foreignObject></svg>",
			"<script>first()</script><svg><foreignObject><style></svg><script>a()</script></style></foreignObject></svg>", files()},
	} {
		got := externalise([]byte(tc.doc))

		if string(got.doc) != tc.want {
			t.Errorf("%s: externalise(%q) =\n%q, want\n%q", tc.name, tc.doc, got.doc, tc.want)
		}
		if !maps.Equal(got.files, tc.files) {
			t.Errorf("%s: externalise(%q) files = %q, want %q", tc.name, tc.doc, got.files, tc.files)
		}
	}
}

// firstElement returns the first element called name in doc, parsed.
func firstElement(t *testing.T, doc, name string) *html.Node {
	t.Helper()
	for n := range parseHTML([]byte(doc)).Descendants() {
		if n.Type == html.ElementNode && n.Data == name {
			return n
		}
	}
	t.Fatalf("no <%s> in %q", name, doc)
	return nil
}

// The parser check finds each kind of difference between two trees, and
// takes only an HTML script that runs, in its external form, for another.
func TestSameButExternalised(t *testing.T) {
	script := "<script id=s>a()</script>"
	for _, tc := range []struct {
		name, o, r, element string
		same                bool
	}{
		{"the same", "<p id=a>x<b>y</b></p>", "<p id=a>x<b>y</b></p>", "p", true},
		{"a text and a comment", "<p>a</p>", "<p><!--a--></p>", "p", false},
		{"another element", "<p><i>a</i></p>", "<p><b>a</b></p>", "p", false},
		{"another custom element", "<p><x-a>a</x-a></p>", "<p><x-b>a</x-b></p>", "p", false},
		{"another attribute", "<p><i id=a></i></p>", "<p><i id=b></i></p>", "p", false},
		{"another text", "<p>a</p>", "<p>b</p>", "p", false},
		{"a child more", "<p>a<b></b></p>", "<p>a</p>", "p", false},
		{"a child fewer", "<p>a</p>", "<p>a<b></b></p>", "p", false},
		{"externalised", "<p>" + script + "</p>", `<p><script src="__inline/` + hexSHA("a()") + `.js" id="s"></script></p>`, "p", true},
		{"left inline", "<p>" + script + "</p>", "<p>" + script + "</p>", "p", true},
		{"externalised, but with text", "<p>" + script + "</p>", `<p><script src="__inline/` + hexSHA("a()") + `.js" id="s">a()</script></p>`, "p", false},
		{"externalised, but other attributes", "<p>" + script + "</p>", `<p><script src="__inline/` + hexSHA("a()") + `.js"></script></p>`, "p", false},
		{"externalised, but in svg", "<svg>" + script + "</svg>", `<svg><script src="__inline/` + hexSHA("a()") + `.js" id="s"></script></svg>`, "svg", false},
		{"a script for a comment", "<p>" + script + "</p>", "<p><!--a()--></p>", "p", false},
		{"a script for another element", "<p>" + script + "</p>", "<p><b id=s>a()</b></p>", "p", false},
	} {
		o, r := firstElement(t, tc.o, tc.element), firstElement(t, tc.r, tc.element)

		if got := sameButExternalised(o, r, map[string]string{}); got != tc.same {
			t.Errorf("%s: sameButExternalised(%q, %q) = %v, want %v", tc.name, tc.o, tc.r, got, tc.same)
		}
	}
	// An SVG title isn't an HTML one, with the same name.
	o, r := firstElement(t, "<title>x</title>", "title"), firstElement(t, "<svg><title>x</title></svg>", "title")
	if sameButExternalised(o, r, map[string]string{}) {
		t.Errorf("an HTML <title> is the same as an SVG one")
	}
}

// Attributes in a namespace, which only foreign elements have, aren't
// type, language or src.
func TestScriptAttributesInANamespaceDontCount(t *testing.T) {
	attrs := []html.Attribute{{Namespace: "xlink", Key: "type", Val: "application/json"}, {Namespace: "xlink", Key: "src", Val: "x"}}
	if got := scriptKind(attrs); got != classic {
		t.Errorf("scriptKind(%v) = %v, want classic", attrs, got)
	}
	if _, ok := externalAttrs(attrs, ""); !ok {
		t.Errorf("externalAttrs(%v): a src in a namespace stopped it", attrs)
	}
	if _, _, ok := htmlScript(&html.Node{Type: html.ElementNode, DataAtom: atom.Script, Data: "script", Namespace: "svg"}); ok {
		t.Errorf("an SVG script is an HTML one")
	}
}

// A script's text is its own text children only, the browser's "child text
// content". The parser gives an HTML script nothing else, so this one is
// built by hand.
func TestAScriptsTextIsItsTextChildren(t *testing.T) {
	n := &html.Node{Type: html.ElementNode, DataAtom: atom.Script, Data: "script"}
	for _, c := range []*html.Node{
		{Type: html.TextNode, Data: "a()"}, {Type: html.CommentNode, Data: "c"},
		{Type: html.ElementNode, DataAtom: atom.B, Data: "b", FirstChild: &html.Node{Type: html.TextNode, Data: "x()"}},
		{Type: html.TextNode, Data: "b()"},
	} {
		n.AppendChild(c)
	}

	if _, text, ok := htmlScript(n); !ok || text != "a()b()" {
		t.Errorf("htmlScript = %q, %v; want a()b(), true", text, ok)
	}
}

// scriptTag is an HTML <script> element, its attributes and its text, as
// the sample apps write them (no "</script" in a script, no <svg>).
var scriptTag = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)

// Every sample app's page is served with each inline script moved into its
// file, and nothing else changed; each file holds the script's text,
// worked out here from the file: its CRLF line endings become LF, as in the
// browser.
func TestTheSampleAppsInlineScriptsAreExternalised(t *testing.T) {
	samples, err := filepath.Glob("../../testdata/sample-apps/*.html")
	if err != nil || len(samples) != 15 {
		t.Fatalf("the sample apps: %v, %v; want 15", samples, err)
	}
	h, service := newHandler(t)
	for _, sample := range samples {
		doc, err := os.ReadFile(sample)
		if err != nil {
			t.Fatal(err)
		}
		app, err := service.Deploy(onLaptop(t), doc)
		if err != nil {
			t.Fatalf("Deploy(%s): %v", sample, err)
		}
		page, err := service.Page(onLaptop(t), app.Slug)
		if err != nil {
			t.Fatal(err)
		}
		texts := map[string]string{}
		want := scriptTag.ReplaceAllStringFunc(string(page), func(tag string) string {
			m := scriptTag.FindStringSubmatch(tag)
			if strings.Contains(strings.ToLower(m[1]), "src=") {
				return tag
			}
			text := strings.ReplaceAll(strings.ReplaceAll(m[2], "\r\n", "\n"), "\r", "\n")
			texts[hexSHA(text)] = text
			return ext(text, "")
		})
		if len(texts) == 0 || !strings.Contains(string(doc), "\r\n") {
			t.Errorf("%s: %d inline scripts and CRLF %v; want some of each", sample, len(texts), strings.Contains(string(doc), "\r\n"))
		}

		w := get(h, "/apps/"+app.Slug+"/", "localhost")

		if w.Body.String() != want {
			t.Errorf("%s: the page served isn't the page with its scripts externalised", sample)
		}
		if got := w.Header().Get("Content-Security-Policy"); got != documentCSP {
			t.Errorf("%s: CSP = %q, want %q", sample, got, documentCSP)
		}
		for hash, text := range texts {
			path := "/apps/" + app.Slug + "/__inline/" + hash + ".js"
			w := get(h, path, "localhost")
			if w.Code != http.StatusOK || w.Body.String() != text {
				t.Errorf("%s: GET %s = %d, not the script's text", sample, path, w.Code)
			}
		}
	}
}

// An externalised script is served as JavaScript, never kept by a cache,
// with the app headers; any other name under __inline/ is 404.
func TestServesAnExternalisedScript(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title><script>go()</script><script type=application/json>{}</script>")
	path := "/apps/todo/__inline/" + hexSHA("go()") + ".js"

	w := get(h, path, "localhost")

	if w.Code != http.StatusOK || w.Body.String() != "go()" {
		t.Errorf("GET %s = %d %q, want 200 go()", path, w.Code, w.Body)
	}
	for k, want := range map[string]string{
		"Content-Type":  "text/javascript; charset=utf-8",
		"Cache-Control": "no-cache",
	} {
		if got := w.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	checkAppHeaders(t, "GET "+path, w, lockedCSP)
	for _, bad := range []string{
		hexSHA("other()") + ".js",               // no such script
		hexSHA("{}") + ".js",                    // a data block, left inline
		strings.ToUpper(hexSHA("go()")) + ".js", // upper-case hex
		hexSHA("go()"),                          // no .js
		hexSHA("go()") + ".js.map",              // more after
		"x" + hexSHA("go()") + ".js",            // more before
		hexSHA("go()")[:63] + ".js",             // too short
		"go.js",
	} {
		if w := get(h, "/apps/todo/__inline/"+bad, "localhost"); w.Code != http.StatusNotFound {
			t.Errorf("GET /apps/todo/__inline/%s = %d, want 404", bad, w.Code)
		}
	}
	if w := get(h, "/apps/nope/__inline/"+hexSHA("go()")+".js", "localhost"); w.Code != http.StatusNotFound {
		t.Errorf("an unknown app's script = %d, want 404", w.Code)
	}
}

// A browser fetching a service worker's script sends Service-Worker:
// script; __inline/ answers 404, with the app headers, so no app's file can
// become a worker. Any value is refused.
func TestRefusesToServeAnExternalisedScriptAsAWorker(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title><script>go()</script>")
	path := "/apps/todo/__inline/" + hexSHA("go()") + ".js"
	for _, value := range []string{"script", "1"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "localhost"
		r.Header.Set("Service-Worker", value)

		w := serve(h, r)

		if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "go()") {
			t.Errorf("GET %s with Service-Worker: %s = %d %q, want 404", path, value, w.Code, w.Body)
		}
		checkAppHeaders(t, "GET "+path+" as a worker", w, lockedCSP)
	}
}

// The page and its scripts follow the app's updates, and the CSP stays the
// same.
func TestAnAppsScriptsFollowItsUpdates(t *testing.T) {
	h, service := newHandler(t)
	deploy(t, service, "<title>Todo</title><script>one()</script>")
	if _, err := service.Update(onLaptop(t), "todo", []byte("<title>Todo</title><script>two()</script><script>\r\n</script>")); err != nil {
		t.Fatal(err)
	}

	w := get(h, "/apps/todo/", "localhost")

	if got := w.Header().Get("Content-Security-Policy"); got != documentCSP {
		t.Errorf("CSP after the update = %q, want %q", got, documentCSP)
	}
	if !strings.Contains(w.Body.String(), ext("two()", "")+ext("\n", "")) {
		t.Errorf("the page after the update = %q, want its two scripts externalised", w.Body)
	}
	if !strings.Contains(w.Body.String(), `<link rel="manifest"`) {
		t.Errorf("the page has no Home Screen tags: %q", w.Body)
	}
	for text, code := range map[string]int{"one()": http.StatusNotFound, "two()": http.StatusOK, "\n": http.StatusOK} {
		if w := get(h, "/apps/todo/__inline/"+hexSHA(text)+".js", "localhost"); w.Code != code {
			t.Errorf("GET the file of %q after the update = %d, want %d", text, w.Code, code)
		}
	}
}
