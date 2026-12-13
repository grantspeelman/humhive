package core

import (
	"bytes"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"
)

// maxSlugLen keeps addresses short enough to read and type.
const maxSlugLen = 40

// fallbackSlug is the slug of an app whose name has no letters or digits that
// fit in an address (for example "!!!" or "日本語").
const fallbackSlug = "app"

// title returns the text of the document's first <title>, with runs of white
// space made single spaces, or "" when there's none.
func title(doc []byte) string {
	z := html.NewTokenizer(bytes.NewReader(doc))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken:
			if name, _ := z.TagName(); string(name) == "title" {
				// The tokenizer reads a title's content as one text token,
				// with entities decoded.
				if z.Next() != html.TextToken {
					return ""
				}
				return strings.Join(strings.Fields(string(z.Text())), " ")
			}
		}
	}
}

// latin spells out the Latin letters that NFKD doesn't split into a base
// letter and an accent. It runs after NFKD, so an accented form ("ǽ") is
// spelled out too.
var latin = strings.NewReplacer("ß", "ss", "æ", "ae", "œ", "oe", "ø", "o")

// slugify makes an address-safe slug from a name: lower-case ASCII letters
// and digits, with a single "-" for each run of anything else. Accents are
// dropped ("Café" becomes "cafe"), compatibility forms are unfolded ("ﬁle"
// becomes "file") and a few letters are spelled out ("Straße" becomes
// "strasse"). It's cut to maxSlugLen, and is fallbackSlug when nothing is
// left.
func slugify(name string) string {
	var b strings.Builder
	gap := false
	for _, r := range latin.Replace(norm.NFKD.String(strings.ToLower(name))) {
		switch {
		case unicode.Is(unicode.Mn, r):
			// An accent, split off its letter by NFKD.
		case 'a' <= r && r <= 'z', '0' <= r && r <= '9':
			if gap && b.Len() > 0 {
				b.WriteByte('-')
			}
			gap = false
			b.WriteRune(r)
		default:
			gap = true
		}
	}
	slug := b.String()
	if len(slug) > maxSlugLen {
		slug = strings.TrimRight(slug[:maxSlugLen], "-")
	}
	if slug == "" {
		return fallbackSlug
	}
	return slug
}

// candidate is the nth slug to try for a base slug: the base itself, then
// base-2, base-3 and so on.
func candidate(base string, n int) string {
	if n == 1 {
		return base
	}
	return base + "-" + strconv.Itoa(n)
}
