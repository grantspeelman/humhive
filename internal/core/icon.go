package core

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// iconSizes are the icon sizes, in pixels, an app has (D19).
var iconSizes = []int{192, 512}

// iconPalette are the icons' background colours, all dark enough for white
// text (a contrast of at least 4.5:1).
var iconPalette = []color.RGBA{
	{0x1d, 0x4e, 0xd8, 0xff}, // blue
	{0xb9, 0x1c, 0x1c, 0xff}, // red
	{0x04, 0x78, 0x57, 0xff}, // green
	{0x7e, 0x22, 0xce, 0xff}, // purple
	{0xc2, 0x41, 0x0c, 0xff}, // orange
	{0x0f, 0x76, 0x6e, 0xff}, // teal
	{0xbe, 0x18, 0x5d, 0xff}, // pink
	{0x43, 0x38, 0xca, 0xff}, // indigo
}

// letterHeight is how much of the icon's height the letter fills.
const letterHeight = 0.58

// capHeight is Go Bold's capital letter height, in ems.
const capHeight = 0.73

// boldFont is Go Bold, which the icons' letters are drawn in. It's built in
// and known to parse; a failure would show at the first icon render, and the
// tests render one.
var boldFont, _ = opentype.Parse(gobold.TTF)

// iconColor is the app's icon colour: one from iconPalette, picked by a
// hash of the slug, so it stays the same for the app.
func iconColor(slug string) color.RGBA {
	h := fnv.New32a()
	h.Write([]byte(slug))
	return iconPalette[h.Sum32()%uint32(len(iconPalette))]
}

// hexColor writes c as CSS does, like #1d4ed8.
func hexColor(c color.RGBA) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// iconLetter is the letter on the app's icon: the slug's first, upper-cased.
// A slug is never empty, and is ASCII letters and digits.
func iconLetter(slug string) string {
	return strings.ToUpper(slug[:1])
}

// icon draws the app's icon as a size×size PNG: the slug's first letter in
// white, centred on the slug's colour, edge to edge (iOS rounds the
// corners).
func icon(slug string, size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), image.NewUniform(iconColor(slug)), image.Point{}, draw.Src)

	// The options are valid, so this can't fail.
	face, _ := opentype.NewFace(boldFont, &opentype.FaceOptions{
		Size:    float64(size) * letterHeight / capHeight,
		DPI:     72,
		Hinting: font.HintingNone,
	})
	defer face.Close()
	d := &font.Drawer{Dst: img, Src: image.White, Face: face}
	letter := iconLetter(slug)
	b, _ := d.BoundString(letter)
	// Centre the letter's ink, not its advance box.
	half := fixed.I(size) / 2
	d.Dot = fixed.Point26_6{X: half - (b.Min.X+b.Max.X)/2, Y: half - (b.Min.Y+b.Max.Y)/2}
	d.DrawString(letter)

	var buf bytes.Buffer
	// Writing to a buffer can't fail.
	png.Encode(&buf, img)
	return buf.Bytes()
}
