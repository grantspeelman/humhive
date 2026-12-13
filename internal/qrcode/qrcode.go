// Package qrcode draws QR codes as text, for a terminal: the MCP server puts
// one of each app's link in its replies, so the owner can scan it with their
// phone. The codes come from rsc.io/qr.
package qrcode

import (
	"strings"

	"rsc.io/qr"
)

// quietZone is how many modules of light margin go around the code: the 4
// the QR spec asks for, which phone cameras need to find the code, and which
// keeps an inverted code (on a light terminal) apart from the text around it.
const quietZone = 4

// glyphs draws two modules, one above the other, as one character: the
// index is 2 for a light top module plus 1 for a light bottom one.
var glyphs = [4]rune{' ', '▄', '▀', '█'}

// Terminal returns a QR code of text in half-block characters, two rows of
// modules to a line, with a quiet zone around it. Light modules are drawn
// and dark ones are left blank, so the code reads the right way round on a
// terminal with a dark background (light text on dark), as Claude Code's is
// by default; on a light background it's inverted, which most phone cameras
// still read. It uses the lowest error correction (L), for the smallest
// code. It fails only for text too long for a QR code (about 2,900 bytes).
func Terminal(text string) (string, error) {
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return "", err
	}
	// light reports whether the module at x, y (counted from the quiet
	// zone's corner) is light. Past the code's edges it's the quiet zone.
	light := func(x, y int) bool { return !code.Black(x-quietZone, y-quietZone) }
	size := code.Size + 2*quietZone
	var b strings.Builder
	for y := 0; y < size; y += 2 {
		for x := 0; x < size; x++ {
			i := 0
			if light(x, y) {
				i += 2
			}
			if light(x, y+1) {
				i++
			}
			b.WriteRune(glyphs[i])
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}
