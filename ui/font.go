package ui

import (
	"bytes"
	"image"
	"image/png"
)

type glyph struct{ X, Y, W, H, OX, OY, Adv int }

type fontMetrics struct {
	Ascent, Descent int
	Glyphs          map[rune]glyph
}

// Font is a pre-rasterised alpha atlas.
type Font struct {
	met   fontMetrics
	alpha []byte
	w     int
}

func loadFont(pngData []byte, met fontMetrics) *Font {
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		panic(err)
	}
	g := img.(*image.Gray)
	return &Font{met: met, alpha: g.Pix, w: g.Stride}
}

func (f *Font) Height() int { return f.met.Ascent + f.met.Descent }

func (f *Font) Width(s string) int {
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

// Text draws s with its top-left at (x, y) and returns the advance width.
func (c *Canvas) Text(f *Font, x, y int, s string, col Color) int {
	x0 := x
	for _, r := range s {
		g, ok := f.met.Glyphs[r]
		if !ok {
			g = f.met.Glyphs['?']
		}
		for j := 0; j < g.H; j++ {
			py := y + g.OY + j
			if py < 0 || py >= c.H {
				continue
			}
			row := f.alpha[(g.Y+j)*f.w+g.X:]
			for i := 0; i < g.W; i++ {
				if a := row[i]; a != 0 {
					c.blend(x+g.OX+i, py, col, int(a))
				}
			}
		}
		x += g.Adv
	}
	return x - x0
}

// FontSet is the set of faces for one display scale.
type FontSet struct{ Body, Strong, Small, Title, Mono *Font }

// Fonts returns the faces for a display scale (1, 1.5 or 2).
func Fonts(scale float64) *FontSet {
	switch {
	case scale >= 1.9:
		return &FontSet{loadFont(pngBody2, metBody2), loadFont(pngStrong2, metStrong2), loadFont(pngSmall2, metSmall2), loadFont(pngTitle2, metTitle2), loadFont(pngMono2, metMono2)}
	case scale >= 1.4:
		return &FontSet{loadFont(pngBody15, metBody15), loadFont(pngStrong15, metStrong15), loadFont(pngSmall15, metSmall15), loadFont(pngTitle15, metTitle15), loadFont(pngMono15, metMono15)}
	}
	return &FontSet{loadFont(pngBody1, metBody1), loadFont(pngStrong1, metStrong1), loadFont(pngSmall1, metSmall1), loadFont(pngTitle1, metTitle1), loadFont(pngMono1, metMono1)}
}
