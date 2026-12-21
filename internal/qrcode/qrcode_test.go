package qrcode

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
			require.Contains(t, glyphs[:], r, "in line %q", line)
			i := slices.Index(glyphs[:], r)
			top = append(top, i&2 != 0)
			bottom = append(bottom, i&1 != 0)
		}
		rows = append(rows, top, bottom)
	}
	return rows
}

func TestTerminalDrawsTheCode(t *testing.T) {
	drawn, err := Terminal(link)
	require.NoError(t, err)
	code, err := qr.Encode(link, qr.L)
	require.NoError(t, err)
	size := code.Size + 2*quietZone

	rows := modules(t, drawn)

	// Two rows of modules to a line; an odd last row is padded with light.
	require.Len(t, rows, size+1)
	for y, row := range rows {
		require.Len(t, row, size, "row %d", y)
		for x, light := range row {
			cx, cy := x-quietZone, y-quietZone
			inCode := 0 <= cx && cx < code.Size && 0 <= cy && cy < code.Size
			require.Equal(t, !inCode || !code.Black(cx, cy), light, "module %d,%d is light", x, y)
		}
	}
}

func TestTerminalIsCompact(t *testing.T) {
	drawn, err := Terminal(link)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSuffix(drawn, "\n"), "\n")

	// A link this long is a version 3 code: 29 modules, 37 with the margin,
	// so 19 lines of two rows.
	assert.Len(t, lines, 19, "the code:\n%s", drawn)
	assert.Equal(t, 37, utf8.RuneCountInString(lines[0]), "characters in a line of the code:\n%s", drawn)
}

func TestTerminalFailsForTooMuchText(t *testing.T) {
	_, err := Terminal(strings.Repeat("a", 5000))
	assert.Error(t, err)
}
