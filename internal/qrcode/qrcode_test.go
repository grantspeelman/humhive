package qrcode

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"rsc.io/qr"
)

const link = "https://humhive.tail-test.ts.net/apps/todo-list/"

// modules reads a drawn code back into rows of modules, true for light.
func modules(t *testing.T, drawn string) [][]bool {
	t.Helper()
	var rows [][]bool
	for _, line := range strings.Split(strings.TrimSuffix(drawn, "\n"), "\n") {
		top, bottom := []bool{}, []bool{}
		for _, r := range line {
			i := slices.Index(glyphs[:], r)
			if i < 0 {
				t.Fatalf("unexpected character %q in %q", r, line)
			}
			top = append(top, i&2 != 0)
			bottom = append(bottom, i&1 != 0)
		}
		rows = append(rows, top, bottom)
	}
	return rows
}

func TestTerminalDrawsTheCode(t *testing.T) {
	drawn, err := Terminal(link)
	if err != nil {
		t.Fatal(err)
	}
	code, err := qr.Encode(link, qr.L)
	if err != nil {
		t.Fatal(err)
	}
	size := code.Size + 2*quietZone

	rows := modules(t, drawn)

	// Two rows of modules to a line; an odd last row is padded with light.
	if len(rows) != size+1 {
		t.Fatalf("%d rows of modules, want %d", len(rows), size+1)
	}
	for y, row := range rows {
		if len(row) != size {
			t.Fatalf("row %d has %d modules, want %d", y, len(row), size)
		}
		for x, light := range row {
			cx, cy := x-quietZone, y-quietZone
			inCode := 0 <= cx && cx < code.Size && 0 <= cy && cy < code.Size
			if want := !inCode || !code.Black(cx, cy); light != want {
				t.Fatalf("module %d,%d is light=%v, want %v", x, y, light, want)
			}
		}
	}
}

func TestTerminalIsCompact(t *testing.T) {
	drawn, err := Terminal(link)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(drawn, "\n"), "\n")

	// A link this long is a version 3 code: 29 modules, 37 with the margin,
	// so 19 lines of two rows.
	if len(lines) != 19 || utf8.RuneCountInString(lines[0]) != 37 {
		t.Errorf("the code is %d lines of %d characters, want 19 of 37:\n%s", len(lines), utf8.RuneCountInString(lines[0]), drawn)
	}
}

func TestTerminalFailsForTooMuchText(t *testing.T) {
	if _, err := Terminal(strings.Repeat("a", 5000)); err == nil {
		t.Error("Terminal() of 5000 bytes: no error")
	}
}
