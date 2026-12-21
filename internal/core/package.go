package core

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"
)

// homeScreenTags are the tags injected into every app's page when it's
// served, so a phone can add it to the Home Screen with its own name and
// icon (D4). The addresses are relative to the page, at the root of the
// app's own port.
const homeScreenTags = `<link rel="manifest" href="manifest.webmanifest">` +
	`<link rel="apple-touch-icon" href="icon-192.png">`

// maxShortName is how many characters of the name a Home Screen label gets
// (D15).
const maxShortName = 12

// injectHomeScreenTags returns a copy of doc with homeScreenTags right after
// its <head> tag or, without one, where the head would start: before the
// first tag other than <html>. Everything else is left as it was.
//
// The hrefs are relative to the page, so an app with its own <base href>
// would point them elsewhere. That's rare in single-file apps, and accepted.
func injectHomeScreenTags(doc []byte) []byte {
	at := headStart(doc)
	out := make([]byte, 0, len(doc)+len(homeScreenTags))
	out = append(out, doc[:at]...)
	out = append(out, homeScreenTags...)
	return append(out, doc[at:]...)
}

// headStart returns the offset in doc where the head's content starts: just
// after <head>, or else just before the first tag other than <html>, or else
// just after <html>, or else 0. Doctypes, comments and text before are
// skipped.
func headStart(doc []byte) int {
	z := html.NewTokenizer(bytes.NewReader(doc))
	offset, at := 0, 0
	for {
		tt := z.Next()
		raw := len(z.Raw())
		switch tt {
		case html.ErrorToken:
			return at
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "head":
				return offset + raw
			case "html":
				at = offset + raw
			default:
				return offset
			}
		}
		offset += raw
	}
}

// shortName is the name cut to maxShortName characters, without a space
// left at the end by the cut (D15). The name is NFC-normalised first, so an
// accent written as a separate combining mark counts with its letter.
func shortName(name string) string {
	name = norm.NFC.String(name)
	r := []rune(name)
	if len(r) <= maxShortName {
		return name
	}
	return strings.TrimRight(string(r[:maxShortName]), " ")
}

// manifest is an app's web manifest.
type manifest struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	ShortName       string         `json:"short_name"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	Display         string         `json:"display"`
	BackgroundColor string         `json:"background_color"`
	ThemeColor      string         `json:"theme_color"`
	Icons           []manifestIcon `json:"icons"`
}

// manifestIcon is one of a manifest's icons.
type manifestIcon struct {
	Src   string `json:"src"`
	Sizes string `json:"sizes"`
	Type  string `json:"type"`
}

// appManifest returns the web manifest of the app, as JSON. The app is the
// whole of its own origin (its own port), so it starts at, and its scope
// is, the root. The icons' addresses are relative, so they resolve against
// the manifest's own, /manifest.webmanifest.
func appManifest(app App) []byte {
	const path = "/"
	color := hexColor(iconColor(app.Slug))
	m := manifest{
		ID:              path,
		Name:            app.Name,
		ShortName:       shortName(app.Name),
		StartURL:        path,
		Scope:           path,
		Display:         "standalone",
		BackgroundColor: color,
		ThemeColor:      color,
	}
	for _, size := range iconSizes {
		s := strconv.Itoa(size)
		m.Icons = append(m.Icons, manifestIcon{
			Src:   "icon-" + s + ".png",
			Sizes: s + "x" + s,
			Type:  "image/png",
		})
	}
	// A struct of strings can't fail to encode.
	b, _ := json.Marshal(m)
	return b
}
