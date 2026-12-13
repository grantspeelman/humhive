package core

import (
	"strings"
	"testing"
)

func TestTitle(t *testing.T) {
	tests := []struct {
		name, doc, want string
	}{
		{"in head", `<!doctype html><html><head><title>Todo list</title></head><body>x</body></html>`, "Todo list"},
		{"without html or head", `<title>Budget</title><h1>Budget</h1>`, "Budget"},
		{"white space folded", "<title>\n  My   \t budget\n</title>", "My budget"},
		{"entities decoded", `<title>Fish &amp; chips</title>`, "Fish & chips"},
		{"tags inside are text", `<title>a <b>bold</b> move</title>`, "a <b>bold</b> move"},
		{"upper case tag", `<TITLE>Shout</TITLE>`, "Shout"},
		{"the first one", `<title>One</title><title>Two</title>`, "One"},
		{"after other tags", `<meta charset="utf-8"><link rel="icon" href="x.png"><title>Late</title>`, "Late"},
		{"none", `<html><head></head><body><h1>Hi</h1></body></html>`, ""},
		{"empty", `<title></title>`, ""},
		{"only spaces", `<title>   </title>`, ""},
		{"never closed", `<title>`, ""},
		{"not HTML", "just some text", ""},
		{"empty file", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := title([]byte(tt.doc)); got != tt.want {
				t.Errorf("title(%q) = %q, want %q", tt.doc, got, tt.want)
			}
		})
	}
}

func TestSlugify(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"words", "Todo list", "todo-list"},
		{"digits kept", "Budget 2027", "budget-2027"},
		{"punctuation is one dash", "Fish & chips!", "fish-chips"},
		{"no dash at the ends", "  --Hello, world--  ", "hello-world"},
		{"accents dropped", "Café crème", "cafe-creme"},
		{"ligatures unfolded", "My ﬁle", "my-file"},
		{"full-width letters unfolded", "Ｔｏｄｏ", "todo"},
		{"sharp s spelled out", "Straße", "strasse"},
		{"capital sharp s spelled out", "STRAẞE", "strasse"},
		{"other letters spelled out", "Ærø Œuvre", "aero-oeuvre"},
		{"accented ones too", "Ǽ ǿ", "ae-o"},
		{"other scripts dropped", "Notes 日本語 v2", "notes-v2"},
		{"nothing usable", "!!!", fallbackSlug},
		{"only another script", "日本語", fallbackSlug},
		{"cut to length", strings.Repeat("a", 50), strings.Repeat("a", maxSlugLen)},
		{"no dash left by the cut", strings.Repeat("a", maxSlugLen-1) + " b", strings.Repeat("a", maxSlugLen-1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := slugify(tt.in); got != tt.want {
				t.Errorf("slugify(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestCandidate(t *testing.T) {
	for n, want := range map[int]string{1: "todo", 2: "todo-2", 3: "todo-3", 10: "todo-10"} {
		if got := candidate("todo", n); got != want {
			t.Errorf("candidate(todo, %d) = %q, want %q", n, got, want)
		}
	}
}
