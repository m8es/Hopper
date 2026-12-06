// Package overlayfont draws text onto RGBA pictures, for overlays such as
// translations drawn over a console's own picture.
package overlayfont

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"strings"
	"sync"
)

//go:embed strong15.png
var atlasPNG []byte

// Glyph is one character's place in the atlas: X, Y, W, H, offsets, advance.
type Glyph struct{ X, Y, W, H, OX, OY, Adv int }

type metrics struct {
	Ascent, Descent int
	Glyphs          map[rune]Glyph
}

var (
	once  sync.Once
	alpha []byte
	aw    int
)

func load() {
	img, err := png.Decode(bytes.NewReader(atlasPNG))
	if err != nil {
		panic(err)
	}
	g := img.(*image.Gray)
	alpha, aw = g.Pix, g.Stride
}

// LineHeight is the height of a line of text.
func LineHeight() int { return met.Ascent + met.Descent }

// Width is the width of s.
func Width(s string) int {
	w := 0
	for _, r := range s {
		g, ok := met.Glyphs[r]
		if !ok {
			g = met.Glyphs['?']
		}
		w += g.Adv
	}
	return w
}

// Wrap breaks s into lines no wider than w (explicit "\n" breaks too).
func Wrap(s string, w int) []string {
	var out []string
	for _, para := range strings.Split(s, `\n`) {
		line := ""
		for _, word := range strings.Fields(para) {
			try := word
			if line != "" {
				try = line + " " + word
			}
			if Width(try) > w && line != "" {
				out = append(out, line)
				line = word
			} else {
				line = try
			}
		}
		out = append(out, line)
	}
	return out
}

// Draw writes s with its top left at (x, y) onto pix (RGBA, w x h) in
// colour (r, g, b).
func Draw(pix []byte, w, h, x, y int, s string, r, g, b byte) {
	once.Do(load)
	for _, ch := range s {
		gl, ok := met.Glyphs[ch]
		if !ok {
			gl = met.Glyphs['?']
		}
		for j := 0; j < gl.H; j++ {
			py := y + gl.OY + j
			if py < 0 || py >= h {
				continue
			}
			row := alpha[(gl.Y+j)*aw+gl.X:]
			for i := 0; i < gl.W; i++ {
				a := int(row[i])
				px := x + gl.OX + i
				if a == 0 || px < 0 || px >= w {
					continue
				}
				o := (py*w + px) * 4
				pix[o] = byte((int(r)*a + int(pix[o])*(255-a)) / 255)
				pix[o+1] = byte((int(g)*a + int(pix[o+1])*(255-a)) / 255)
				pix[o+2] = byte((int(b)*a + int(pix[o+2])*(255-a)) / 255)
			}
		}
		x += gl.Adv
	}
}
