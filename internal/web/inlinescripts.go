package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/encoding/unicode"
)

// An app's page reaches the browser with no inline scripts that run: when
// the store serves it, each one moves into a file of its own next to the
// page, __inline/<hex sha256 of its text>.js, and the page's
// Content-Security-Policy allows scripts from the app's own origin only
// (script-src 'self', with no hash sources; ADR 0031, which superseded ADR
// 0009). Hash sources let a page load a script from anywhere: under CSP3 a
// <script src> to any address is allowed when its integrity attribute names
// one of the listed hashes, so an app could send its data out in the URL
// of a script "with the hash of" one of its own inline scripts, and the
// request leaves even when the bytes don't match.
//
// The rewrite splices the page's own bytes: only each externalised script
// element, from its start tag to its end tag, is replaced, by
// <script src="__inline/<name>.js" …></script>; everything else is sent as
// the app wrote it. (Rendering x/net/html's tree instead would re-quote
// attributes, re-escape text, add the implied <html>, <head> and <body>
// tags and rewrite misnested markup, and Render's own documentation says
// parsing its output again may not give the same tree.)
//
// The scripts to replace are found with x/net/html's tokenizer, which gives
// their byte offsets, but only the parser builds the tree the browser does
// (a <script> in <svg> is an SVG script, not an HTML one, and an HTML
// integration point inside <svg> holds HTML again). So the tokenizer pass
// leaves alone everything inside <svg> and <math>, and the rewrite is then
// checked against the parser: the page as rewritten must parse to exactly
// the tree the page as written parses to, but with some of its HTML
// scripts that run (htmlScript) each replaced by its external form, with no
// children. If it doesn't, the store serves the page as written, with every
// inline script blocked by the CSP: the app breaks but nothing runs that
// shouldn't. The files served are those of the scripts the check matched,
// with the text the parser gave them, so they hold what the browser would
// have run inline.
//
// Externalised (scriptKind):
//
//   - a classic script: no type (or an empty one), or a JavaScript MIME
//     type, or no type and a language that makes one;
//   - a module script, type="module";
//
// each with no src attribute (the browser ignores the text of one that has
// it), closed by its end tag (one cut off at the end of the file never
// runs), in the HTML namespace, wherever the parser puts it: in <head>,
// <body>, a table or a <template> (cloned into the page it now runs once
// loaded, rather than at once, as any script added by code does).
//
// Left as written, where the CSP blocks any that runs:
//
//   - data blocks (application/json, text/template and other types the
//     browser doesn't run): the CSP has nothing to block, and the app's
//     code reads them from the page;
//   - import maps (type="importmap") and speculation rules: they can only
//     be inline, so the CSP blocks them. No sample app uses one; an app
//     imports by full path instead;
//   - <script> in <svg> or <math>, even in an HTML integration point
//     (foreignObject, desc, title, mi …) where the parser makes it an HTML
//     script again;
//   - anything the parser check refuses.
//
// Inline event handlers (on*= attributes) and javascript: URLs stay
// blocked, as they were under hashes.

// inlineDir is the directory of a page's externalised scripts, relative to
// the page, so it resolves under /apps/<slug>/ today and on the app's own
// origin once each app has its port (S5). The page's CSP has base-uri
// 'none', so a <base> can't send it elsewhere.
const inlineDir = "__inline/"

// utf8BOM is the UTF-8 byte order mark. A browser strips it and decodes
// the page as UTF-8, so the store does the same before parsing. (A UTF-16
// one makes the browser decode the page as UTF-16; the store reads it as
// UTF-8, finds no scripts and leaves the page alone, so its scripts stay
// inline and blocked.)
var utf8BOM = []byte("\xEF\xBB\xBF")

// externalised is an app's page with its inline scripts moved into files.
type externalised struct {
	doc   []byte            // the page as served
	files map[string]string // file name (<hex sha256>.js) → script text
}

// externalise returns page, an app's page as stored with its Home Screen
// tags, as served: its inline scripts that run moved into files.
func externalise(page []byte) externalised {
	page = bytes.TrimPrefix(page, utf8BOM)
	out := spliceScripts(page)
	files := map[string]string{}
	if !sameButExternalised(parseHTML(page), parseHTML(out), files) {
		return externalised{doc: page, files: map[string]string{}}
	}
	return externalised{doc: out, files: files}
}

// spliceScripts returns doc with each <script> element that runs and that
// the tokenizer sees outside <svg> and <math> replaced by its external
// form (externalTag).
func spliceScripts(doc []byte) []byte {
	z := html.NewTokenizer(bytes.NewReader(doc))
	var out bytes.Buffer
	copied, offset := 0, 0
	foreign := 0 // how deep in <svg> and <math>
	open := -1   // where the <script> being read starts, or -1
	var attrs []html.Attribute
	var text []byte
	for {
		// As the parser does: CDATA sections only in foreign content.
		z.AllowCDATA(foreign > 0)
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		raw := len(z.Raw())
		tok := z.Token()
		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			// The parser ignores the slash of <script/> in HTML.
			if tok.DataAtom == atom.Script && foreign == 0 {
				open, attrs, text = offset, tok.Attr, nil
			}
			if isForeignRoot(tok.DataAtom) && tt == html.StartTagToken {
				foreign++
			}
			if foreign > 0 {
				// As the parser does: no raw text in foreign content (an
				// SVG <style> or <title> holds markup).
				z.NextIsNotRawText()
			}
		case html.TextToken:
			if open >= 0 {
				// Script data: CRLF and CR already LF, NUL already U+FFFD.
				text = append(text, tok.Data...)
			}
		case html.EndTagToken:
			if tok.DataAtom == atom.Script && open >= 0 {
				if tag, ok := externalTag(attrs, string(decodeUTF8(text))); ok {
					out.Write(doc[copied:open])
					out.WriteString(tag)
					copied = offset + raw
				}
				open = -1
			}
			if isForeignRoot(tok.DataAtom) && foreign > 0 {
				foreign--
			}
		}
		offset += raw
	}
	out.Write(doc[copied:])
	return out.Bytes()
}

// isForeignRoot reports whether a is <svg> or <math>, whose content isn't
// HTML.
func isForeignRoot(a atom.Atom) bool {
	return a == atom.Svg || a == atom.Math
}

// externalTag returns the external form of a <script> with attrs and text,
// as markup, and whether it has one: whether the script runs (htmlScript).
func externalTag(attrs []html.Attribute, text string) (string, bool) {
	ext, ok := externalAttrs(attrs, text)
	if !ok {
		return "", false
	}
	var b strings.Builder
	b.WriteString("<script")
	for _, a := range ext {
		b.WriteString(" " + a.Key + `="` + html.EscapeString(a.Val) + `"`)
	}
	b.WriteString("></script>")
	return b.String(), true
}

// externalAttrs returns the attributes of the external form of a <script>
// with attrs and text, and whether it has one: src, its file; type="module"
// for a module; and the attributes that still mean the same on a script
// with a src. Dropped:
//
//   - type and language: the file is served as JavaScript;
//   - async and defer on a classic script: the browser ignores them on an
//     inline one, so keeping them would change the order scripts run in.
//     A module keeps async, which the browser honours inline too; defer
//     changes nothing on a module;
//   - integrity, nonce, crossorigin, referrerpolicy, fetchpriority,
//     blocking, charset and attributionsrc: they had no effect inline and
//     would change how the file is fetched (an integrity would have to match
//     too).
//
// The rest stay, nomodule and for/event (which stop a classic script
// either way) among them, and id, class and data-* for the app's own code.
func externalAttrs(attrs []html.Attribute, text string) ([]html.Attribute, bool) {
	kind := scriptKind(attrs)
	if kind == notRun || hasAttr(attrs, "src") {
		return nil, false
	}
	ext := []html.Attribute{{Key: "src", Val: inlineDir + scriptFile(text)}}
	if kind == module {
		ext = append(ext, html.Attribute{Key: "type", Val: "module"})
	}
	for _, a := range attrs {
		switch a.Key {
		case "type", "language", "defer", "integrity", "nonce", "crossorigin",
			"referrerpolicy", "fetchpriority", "blocking", "charset", "attributionsrc":
			continue
		case "async":
			if kind == classic {
				continue
			}
		}
		ext = append(ext, a)
	}
	return ext, true
}

// scriptFile is the file name of a script with text: the hex SHA-256 of its
// text in UTF-8, then .js.
func scriptFile(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:]) + ".js"
}

// runKind is how a script runs, from its type and language attributes.
type runKind int

const (
	notRun runKind = iota // a data block, an import map or speculation rules
	classic
	module
)

// scriptKind returns the kind of a <script> with attrs, by the HTML
// standard's "prepare the script element": an empty type, or no type and an
// empty language, or neither, is classic; else the type, or "text/" and the
// language, trimmed of ASCII whitespace, must match a JavaScript MIME type
// or "module", ignoring ASCII case only.
func scriptKind(attrs []html.Attribute) runKind {
	var s string
	if typ, ok := attrValue(attrs, "type"); ok {
		s = typ
	} else if lang, ok := attrValue(attrs, "language"); ok {
		s = "text/" + lang
		if lang == "" {
			s = ""
		}
	}
	if s == "" {
		return classic
	}
	s = asciiLower(strings.Trim(s, "\t\n\f\r "))
	if slices.Contains(javaScriptTypes, s) {
		return classic
	}
	if s == "module" {
		return module
	}
	return notRun
}

// javaScriptTypes are the HTML standard's JavaScript MIME type essences.
var javaScriptTypes = []string{
	"application/ecmascript", "application/javascript", "application/x-ecmascript",
	"application/x-javascript", "text/ecmascript", "text/javascript", "text/javascript1.0",
	"text/javascript1.1", "text/javascript1.2", "text/javascript1.3", "text/javascript1.4",
	"text/javascript1.5", "text/jscript", "text/livescript", "text/x-ecmascript",
	"text/x-javascript",
}

// asciiLower is s with A–Z in lower case and nothing else changed (unlike
// strings.ToLower, which would turn the Kelvin sign into a k).
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// attrValue returns the value of the attribute called key, in no namespace,
// and whether there is one.
func attrValue(attrs []html.Attribute, key string) (string, bool) {
	i := slices.IndexFunc(attrs, func(a html.Attribute) bool { return a.Namespace == "" && a.Key == key })
	if i < 0 {
		return "", false
	}
	return attrs[i].Val, true
}

// hasAttr reports whether attrs has one called key, in no namespace.
func hasAttr(attrs []html.Attribute, key string) bool {
	_, ok := attrValue(attrs, key)
	return ok
}

// sameButExternalised reports whether r, the tree of the page as
// rewritten, is o, the tree of the page as written, with some of o's HTML
// scripts that run replaced by their external form, and adds those
// scripts' files to files.
func sameButExternalised(o, r *html.Node, files map[string]string) bool {
	if ext, text, ok := htmlScript(o); ok && isExternalForm(r, ext) {
		files[scriptFile(text)] = text
		return true
	}
	if o.Type != r.Type || o.DataAtom != r.DataAtom || o.Data != r.Data || o.Namespace != r.Namespace ||
		!slices.Equal(o.Attr, r.Attr) {
		return false
	}
	oc, rc := o.FirstChild, r.FirstChild
	for oc != nil && rc != nil {
		if !sameButExternalised(oc, rc, files) {
			return false
		}
		oc, rc = oc.NextSibling, rc.NextSibling
	}
	return oc == nil && rc == nil
}

// htmlScript returns, for n an HTML <script> that runs, the attributes of
// its external form and its text: its own text children, as the browser's
// "child text content" (the parser has made CRLF and CR LF, and NUL
// U+FFFD). ok is false for anything else.
func htmlScript(n *html.Node) (ext []html.Attribute, text string, ok bool) {
	if n.Type != html.ElementNode || n.DataAtom != atom.Script || n.Namespace != "" {
		return nil, "", false
	}
	var b strings.Builder
	for c := range n.ChildNodes() {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	text = b.String()
	ext, ok = externalAttrs(n.Attr, text)
	return ext, text, ok
}

// isExternalForm reports whether n is an HTML <script> with attributes ext
// and no children.
func isExternalForm(n *html.Node, ext []html.Attribute) bool {
	return n.Type == html.ElementNode && n.DataAtom == atom.Script && n.Namespace == "" &&
		n.FirstChild == nil && slices.Equal(n.Attr, ext)
}

// parseHTML parses doc, an HTML page served as UTF-8, as a browser does:
// each bad byte sequence becomes U+FFFD by the WHATWG rules, and scripting
// is on (<noscript> holds only text).
func parseHTML(doc []byte) *html.Node {
	// Parse fails only when reading fails, which a bytes.Reader never does.
	root, _ := html.Parse(bytes.NewReader(decodeUTF8(doc)))
	return root
}

// decodeUTF8 returns b decoded as a browser decodes UTF-8: each bad byte
// sequence becomes U+FFFD by the WHATWG rules (x/text's decoder).
func decodeUTF8(b []byte) []byte {
	if utf8.Valid(b) {
		return b
	}
	// The UTF-8 decoder never fails: it replaces what it can't decode.
	b, _ = unicode.UTF8.NewDecoder().Bytes(b)
	return b
}
