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

//go:embed strong1.png
var atlasSmallPNG []byte

// Glyph is one character's place in the atlas: X, Y, W, H, offsets, advance.
type Glyph struct{ X, Y, W, H, OX, OY, Adv int }

type metrics struct {
	Ascent, Descent int
	Glyphs          map[rune]Glyph
}

// Face is one size of the text.
type Face struct {
	met   *metrics
	png   []byte
	once  sync.Once
	alpha []byte
	aw    int
}

// Big and Small are the two sizes.
var (
	Big   = &Face{met: &met, png: atlasPNG}
	Small = &Face{met: &metSmall, png: atlasSmallPNG}
)

func (f *Face) load() {
	img, err := png.Decode(bytes.NewReader(f.png))
	if err != nil {
		panic(err)
	}
	g := img.(*image.Gray)
	f.alpha, f.aw = g.Pix, g.Stride
}

// LineHeight is the height of a line of text in the big face.
func LineHeight() int { return Big.LineHeight() }

// Width is the width of s in the big face.
func Width(s string) int { return Big.Width(s) }

// Wrap breaks s into lines of the big face.
func Wrap(s string, w int) []string { return Big.Wrap(s, w) }

// Draw writes s in the big face.
func Draw(pix []byte, w, h, x, y int, s string, r, g, b byte) { Big.Draw(pix, w, h, x, y, s, r, g, b) }

// LineHeight is the height of a line of text.
func (f *Face) LineHeight() int { return f.met.Ascent + f.met.Descent }

// Width is the width of s.
func (f *Face) Width(s string) int {
	w := 0
	for _, r := range s {
		g, ok := f.met.Glyphs[r]
		if !ok {
			g = f.met.Glyphs['?']
		}
		w += g.Adv
	}
	return w
}

// Wrap breaks s into lines no wider than w (explicit "\n" breaks too).
func (f *Face) Wrap(s string, w int) []string {
	var out []string
	for _, para := range strings.Split(s, `\n`) {
		line := ""
		for _, word := range strings.Fields(para) {
			try := word
			if line != "" {
				try = line + " " + word
			}
			if f.Width(try) > w && line != "" {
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
func (f *Face) Draw(pix []byte, w, h, x, y int, s string, r, g, b byte) {
	f.once.Do(f.load)
	alpha, aw := f.alpha, f.aw
	for _, ch := range s {
		gl, ok := f.met.Glyphs[ch]
		if !ok {
			gl = f.met.Glyphs['?']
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
