package core

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInjectHomeScreenTags(t *testing.T) {
	const tags = homeScreenTags
	tests := []struct {
		name, doc, want string
	}{
		{"after head",
			`<!doctype html><html><head><title>T</title></head><body></body></html>`,
			`<!doctype html><html><head>` + tags + `<title>T</title></head><body></body></html>`},
		{"upper case head",
			`<HTML><HEAD><TITLE>T</TITLE></HEAD></HTML>`,
			`<HTML><HEAD>` + tags + `<TITLE>T</TITLE></HEAD></HTML>`},
		{"head with attributes",
			`<html><head lang="en" data-x='>'><title>T</title></head></html>`,
			`<html><head lang="en" data-x='>'>` + tags + `<title>T</title></head></html>`},
		{"only a title",
			`<title>T</title><h1>T</h1>`,
			tags + `<title>T</title><h1>T</h1>`},
		{"doctype and html, no head",
			"<!DOCTYPE html>\n<html lang=\"en\">\n<meta charset=\"utf-8\"/>\n<title>T</title>",
			"<!DOCTYPE html>\n<html lang=\"en\">\n" + tags + "<meta charset=\"utf-8\"/>\n<title>T</title>"},
		{"comments before",
			"<!-- made by Claude -->\n<!-- <head> -->\n<title>T</title>",
			"<!-- made by Claude -->\n<!-- <head> -->\n" + tags + "<title>T</title>"},
		{"head after another tag",
			`<meta charset="utf-8"><head><title>T</title></head>`,
			tags + `<meta charset="utf-8"><head><title>T</title></head>`},
		{"only html", `<html>`, `<html>` + tags},
		{"no tags", "just text", tags + "just text"},
		{"empty", "", tags},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := []byte(tt.doc)
			got := injectHomeScreenTags(doc)
			assert.Equal(t, tt.want, string(got))
			assert.Equal(t, tt.doc, string(doc), "injectHomeScreenTags changed its argument")
		})
	}
}

func TestShortName(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"short", "Todo", "Todo"},
		{"exactly 12", "Shopping lis", "Shopping lis"},
		{"cut", "Monthly Budget Tracker", "Monthly Budg"},
		{"characters, not bytes", "Café crème brûlée", "Café crème b"},
		{"emoji count as one", "🐝🐝🐝🐝🐝🐝🐝🐝🐝🐝🐝🐝🐝", "🐝🐝🐝🐝🐝🐝🐝🐝🐝🐝🐝🐝"},
		{"no space left at the end", "Weekly meal planner", "Weekly meal"},
		// "Café crème b" with each accent as a separate combining mark: 14
		// runes before normalising, 12 after, so the é stays whole.
		{"decomposed accents", "Cafe\u0301 cre\u0300me brûlée", "Café crème b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, shortName(tt.in))
		})
	}
}

func TestAppManifest(t *testing.T) {
	var m manifest
	require.NoError(t, json.Unmarshal(appManifest(App{Slug: "budget", Name: "Monthly Budget Tracker"}), &m))

	color := hexColor(iconColor("budget"))
	want := manifest{
		ID:              "/apps/budget/",
		Name:            "Monthly Budget Tracker",
		ShortName:       "Monthly Budg",
		StartURL:        "/apps/budget/",
		Scope:           "/apps/budget/",
		Display:         "standalone",
		BackgroundColor: color,
		ThemeColor:      color,
		Icons: []manifestIcon{
			{Src: "icon-192.png", Sizes: "192x192", Type: "image/png"},
			{Src: "icon-512.png", Sizes: "512x512", Type: "image/png"},
		},
	}
	assert.Equal(t, want, m)
}

// contrast is the WCAG contrast ratio of c against white.
func contrast(c color.RGBA) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	l := 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
	return 1.05 / (l + 0.05)
}

func TestPaletteIsDarkEnoughForWhiteText(t *testing.T) {
	for _, c := range iconPalette {
		assert.GreaterOrEqual(t, contrast(c), 4.5, "%s's contrast with white", hexColor(c))
	}
	// The low branch of the sRGB curve, which no palette colour reaches.
	assert.InDelta(t, 21, contrast(color.RGBA{0, 0, 0, 0xff}), 0.01, "black's contrast with white")
}

func TestIconColorIsPickedBySlug(t *testing.T) {
	assert.Equal(t, iconColor("budget"), iconColor("budget"), "the same slug got two colours")
	seen := map[color.RGBA]bool{}
	for _, slug := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "todo", "budget", "notes", "app"} {
		c := iconColor(slug)
		assert.Contains(t, iconPalette, c, "iconColor(%q)", slug)
		seen[c] = true
	}
	assert.GreaterOrEqual(t, len(seen), 3, "colours for 12 slugs, want them spread over the palette")
}

func TestHexColor(t *testing.T) {
	assert.Equal(t, "#1d4e08", hexColor(color.RGBA{0x1d, 0x4e, 0x08, 0xff}))
}

func TestIconLetter(t *testing.T) {
	for slug, want := range map[string]string{"todo": "T", "app": "A", "2048-game": "2"} {
		assert.Equal(t, want, iconLetter(slug), "iconLetter(%q)", slug)
	}
}

func TestIcon(t *testing.T) {
	for _, size := range iconSizes {
		for _, slug := range []string{"todo", "monthly-budget", "2048"} {
			img, err := png.Decode(bytes.NewReader(icon(slug, size)))
			require.NoError(t, err, "icon(%q, %d) isn't a PNG", slug, size)
			assert.Equal(t, image.Rect(0, 0, size, size), img.Bounds(), "icon(%q, %d)", slug, size)
			bg := iconColor(slug)
			for _, p := range []image.Point{{0, 0}, {size - 1, 0}, {0, size - 1}, {size - 1, size - 1}} {
				assert.Equal(t, bg, color.RGBAModel.Convert(img.At(p.X, p.Y)), "icon(%q, %d) at %v, want the background", slug, size, p)
			}
			checkLetter(t, img, slug, size)
		}
	}
}

// checkLetter checks the icon has a white letter, centred, about
// letterHeight of the icon high.
func checkLetter(t *testing.T, img image.Image, slug string, size int) {
	t.Helper()
	ink := image.Rectangle{}
	for y := range size {
		for x := range size {
			if r, g, b, _ := img.At(x, y).RGBA(); r > 0xf000 && g > 0xf000 && b > 0xf000 {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	require.False(t, ink.Empty(), "icon(%q, %d) has no white", slug, size)
	h := float64(ink.Dy()) / float64(size)
	assert.GreaterOrEqual(t, h, 0.5, "icon(%q, %d): the letter's height, as a share of the icon's (about %.2f)", slug, size, letterHeight)
	assert.LessOrEqual(t, h, 0.65, "icon(%q, %d): the letter's height, as a share of the icon's (about %.2f)", slug, size, letterHeight)
	c := ink.Min.Add(ink.Max).Div(2)
	d := c.Sub(image.Pt(size/2, size/2))
	assert.LessOrEqual(t, abs(d.X), size/50+1, "icon(%q, %d): the letter's centre %v is off the middle across", slug, size, c)
	assert.LessOrEqual(t, abs(d.Y), size/50+1, "icon(%q, %d): the letter's centre %v is off the middle down", slug, size, c)
}

func abs(n int) int { return max(n, -n) }
