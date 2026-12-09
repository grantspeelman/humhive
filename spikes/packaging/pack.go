package main

// The throwaway packager for question 2: at serve time it scans each app for
// outside URLs, rewrites approved libraries to local copies with SRI, and
// computes the hashes of the app's inline scripts for the hash-based CSP
// variant. The fixture on disk is never changed; the packaged document is
// kept in memory and, for evidence, written to <logdir>/packaged/.

import (
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// vendoredLib is one approved library with its local copy, from
// .vendor/manifest.json (written by scripts/vendor.js).
type vendoredLib struct {
	URL    string `json:"url"`
	Path   string `json:"path"` // relative to the vendor directory
	SHA384 string `json:"sha384"`
	From   string `json:"from"`
	body   []byte
}

// vendorPath is where the app document refers to the copy: relative, so it
// resolves to /app/__vendor/... in setup (a) and /__vendor/... in (b).
func (v *vendoredLib) vendorPath() string { return "__vendor/" + v.Path }

// loadVendored reads the manifest and checks every file against its hash.
// A missing manifest is not an error: nothing is rewritten then.
func loadVendored(dir string) (map[string]*vendoredLib, error) {
	out := map[string]*vendoredLib{}
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var m struct {
		Libraries []*vendoredLib `json:"libraries"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	for _, l := range m.Libraries {
		if strings.Contains(l.Path, "..") {
			return nil, fmt.Errorf("manifest: bad path %q", l.Path)
		}
		body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(l.Path)))
		if err != nil {
			return nil, err
		}
		sum := sha512.Sum384(body)
		if got := "sha384-" + base64.StdEncoding.EncodeToString(sum[:]); got != l.SHA384 {
			return nil, fmt.Errorf("%s: hash %s, manifest says %s", l.Path, got, l.SHA384)
		}
		l.body = body
		out[l.URL] = l
	}
	return out, nil
}

// foundURL is one outside URL in an app, from the static scan.
type foundURL struct {
	URL  string `json:"url"`
	Kind string `json:"kind"` // "load" (src/href/url()/@import) or "mention" (anywhere else)
}

var (
	loadAttrRe = regexp.MustCompile(`(?i)\b(?:src|href|action|formaction|poster|data|ping|srcset)\s*=\s*["']?\s*((?:https?:)?//[^"'\s>]+)`)
	cssLoadRe  = regexp.MustCompile(`(?i)(?:url\(\s*["']?|@import\s+["'])((?:https?:)?//[^"')\s]+)`)
	anyURLRe   = regexp.MustCompile(`(?i)\bhttps?://[^\s"'<>\x60)\\]+`)
	tagRe      = regexp.MustCompile(`(?is)<(script|link)\b[^>]*>`)
	sriAttrRe  = regexp.MustCompile(`(?i)\s(?:integrity|crossorigin)(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+))?`)
	appSRIRe   = regexp.MustCompile(`(?i)\sintegrity\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	inlineRe   = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)
	srcAttrRe  = regexp.MustCompile(`(?i)\ssrc\s*=`)
)

// scanURLs lists every outside URL in the document: in a src/href-like
// attribute or CSS url()/@import ("load"), or anywhere else ("mention",
// e.g. in a script or a comment, which may or may not be requested).
func scanURLs(doc []byte) []foundURL {
	seen := map[string]string{}
	for _, re := range []*regexp.Regexp{loadAttrRe, cssLoadRe} {
		for _, m := range re.FindAllSubmatch(doc, -1) {
			seen[html.UnescapeString(string(m[1]))] = "load"
		}
	}
	for _, m := range anyURLRe.FindAll(doc, -1) {
		u := html.UnescapeString(string(m))
		if _, ok := seen[u]; !ok {
			seen[u] = "mention"
		}
	}
	var out []foundURL
	for u, k := range seen {
		out = append(out, foundURL{URL: u, Kind: k})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].URL < out[j].URL })
	return out
}

// packResult is what the packager did to one app.
type packResult struct {
	OutsideURLs []foundURL `json:"outsideURLs"`
	Rewritten   []string   `json:"rewritten"`   // "<url> -> <local path> (<integrity>)"
	NotVendored []string   `json:"notVendored"` // outside loads left as they are (the CSP blocks them)
	// AppIntegrity notes any integrity attribute the app itself gave a
	// rewritten tag, and whether it matches the vendored copy (it is
	// replaced either way; a mismatch means the app expected other bytes).
	AppIntegrity []string                `json:"appIntegrity"`
	libs         map[string]*vendoredLib // the libraries this app uses, by vendorPath()
	doc          []byte
}

// packApp rewrites every <script src> or <link href> whose URL is an
// approved library to the local copy, adding integrity and crossorigin
// (needed in setup (a), where the opaque-origin frame fetches the copy
// cross-origin). Other outside URLs are left alone and listed.
func packApp(doc []byte, libs map[string]*vendoredLib) packResult {
	res := packResult{OutsideURLs: scanURLs(doc), libs: map[string]*vendoredLib{}}
	done := map[string]bool{}
	res.doc = tagRe.ReplaceAllFunc(doc, func(tag []byte) []byte {
		for u, lib := range libs {
			for _, q := range []string{`"`, `'`} {
				attrVal := q + u + q
				if !strings.Contains(string(tag), attrVal) {
					continue
				}
				if m := appSRIRe.FindStringSubmatch(string(tag)); m != nil {
					given := m[1] + m[2] + m[3]
					verdict := "MISMATCH: the app expected other bytes"
					if strings.Contains(" "+given+" ", " "+lib.SHA384+" ") {
						verdict = "matches the vendored copy"
					}
					res.AppIntegrity = append(res.AppIntegrity, u+": app gave integrity "+given+"; "+verdict)
				}
				t := sriAttrRe.ReplaceAllString(string(tag), "")
				t = strings.Replace(t, attrVal, `"`+lib.vendorPath()+`"`, 1)
				end := strings.LastIndex(t, ">")
				t = t[:end] + ` integrity="` + lib.SHA384 + `" crossorigin="anonymous"` + t[end:]
				done[u] = true
				res.libs[lib.vendorPath()] = lib
				res.Rewritten = append(res.Rewritten, u+" -> "+lib.vendorPath()+" ("+lib.SHA384+")")
				return []byte(t)
			}
		}
		return tag
	})
	for _, f := range res.OutsideURLs {
		if f.Kind == "load" && !done[f.URL] {
			res.NotVendored = append(res.NotVendored, f.URL)
		}
	}
	return res
}

// inlineScriptHashes returns the CSP hash source of every inline <script>
// in doc. The HTML parser turns CRLF and lone CR into LF before the script
// text exists, so the hash is over the normalised text (the sample apps all
// have CRLF line endings).
func inlineScriptHashes(doc []byte) []string {
	var out []string
	for _, m := range inlineRe.FindAllSubmatch(doc, -1) {
		if srcAttrRe.Match(m[1]) {
			continue
		}
		text := strings.ReplaceAll(string(m[2]), "\r\n", "\n")
		text = strings.ReplaceAll(text, "\r", "\n")
		sum := sha256.Sum256([]byte(text))
		out = append(out, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	return out
}

// packAll packages every app, logs what it did and writes the packaged
// documents to <logdir>/packaged/ for evidence.
func (s *server) packAll(libs map[string]*vendoredLib) error {
	dir := filepath.Join(s.cfg.logDir, "packaged")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range s.apps.names() {
		a := s.apps[name]
		res := packApp(a.doc, libs)
		a.packed = res.doc
		a.libs = res.libs
		s.logs.write("packager", map[string]any{
			"app": name, "outsideURLs": res.OutsideURLs, "rewritten": res.Rewritten, "notVendored": res.NotVendored,
			"appIntegrity":  res.AppIntegrity,
			"inlineScripts": len(inlineScriptHashes(a.packed)), "scriptHashes": inlineScriptHashes(a.packed),
		})
		if err := os.WriteFile(filepath.Join(dir, name+".html"), a.packed, 0o644); err != nil {
			return err
		}
	}
	return nil
}
