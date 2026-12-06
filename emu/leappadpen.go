package emu

import (
	"image"
	"image/color"
	"math"
)

// The LeapPad pen, drawn where the picture is touched: a lime-green body
// with a darker grip, a purple tip and its cord, leaning to the lower right
// the way a right hand holds it.

type penPt struct{ x, y float64 }

// fillPoly paints a convex polygon with 4×4 supersampled edges.
func fillPoly(dst *image.RGBA, pts []penPt, col color.RGBA) {
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		minX, minY = math.Min(minX, p.x), math.Min(minY, p.y)
		maxX, maxY = math.Max(maxX, p.x), math.Max(maxY, p.y)
	}
	inside := func(x, y float64) bool {
		sign := 0.0
		for i := range pts {
			a, b := pts[i], pts[(i+1)%len(pts)]
			c := (b.x-a.x)*(y-a.y) - (b.y-a.y)*(x-a.x)
			if c != 0 {
				if sign == 0 {
					sign = c
				} else if (c > 0) != (sign > 0) {
					return false
				}
			}
		}
		return true
	}
	r := dst.Rect
	for py := int(minY); py <= int(maxY)+1; py++ {
		for px := int(minX); px <= int(maxX)+1; px++ {
			if !(image.Point{px, py}).In(r) {
				continue
			}
			n := 0
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					if inside(float64(px)+(float64(sx)+0.5)/4, float64(py)+(float64(sy)+0.5)/4) {
						n++
					}
				}
			}
			if n == 0 {
				continue
			}
			a := float64(n) / 16 * float64(col.A) / 255
			o := dst.PixOffset(px, py)
			for k, v := range [3]uint8{col.R, col.G, col.B} {
				dst.Pix[o+k] = uint8(float64(dst.Pix[o+k])*(1-a) + float64(v)*a + 0.5)
			}
		}
	}
}

// drawPen draws the pen with its tip at (x, y); scale 1 suits a 1600-wide
// picture of the book.
func drawPen(dst *image.RGBA, x, y float64, down bool) {
	const ang = 0.62                       // radians from straight down, towards the right
	dx, dy := math.Sin(ang), math.Cos(ang) // along the pen, tip → end
	nx, ny := -dy, dx                      // across it
	const k = 1.3                          // size
	at := func(along, across float64) penPt {
		along, across = along*k, across*k*1.25
		return penPt{x + dx*along + nx*across, y + dy*along + ny*across}
	}
	quad := func(a0, a1, w0, w1 float64) []penPt {
		return []penPt{at(a0, -w0), at(a1, -w1), at(a1, w1), at(a0, w0)}
	}
	lift := 0.0
	if !down {
		lift = 10 // hovering just above the page after a touch
	}
	sh := func(p []penPt) []penPt {
		q := make([]penPt, len(p))
		for i, v := range p {
			q[i] = penPt{v.x + 7 + lift*0.6, v.y + 9 + lift}
		}
		return q
	}
	mv := func(p []penPt) []penPt {
		q := make([]penPt, len(p))
		for i, v := range p {
			q[i] = penPt{v.x - lift*0.25, v.y - lift}
		}
		return q
	}
	// soft shadow on the page
	shadow := color.RGBA{0, 0, 0, 70}
	fillPoly(dst, sh(quad(4, 200, 3, 15)), shadow)
	// cord leaving the end of the pen
	cord := color.RGBA{0x4A, 0x8C, 0x2A, 255}
	prev := at(206, 0)
	for i := 1; i <= 24; i++ {
		t := float64(i) / 24
		p := at(206+t*120, 30*math.Sin(t*math.Pi*1.2))
		seg := []penPt{{prev.x - 2.5, prev.y}, {p.x - 2.5, p.y}, {p.x + 2.5, p.y}, {prev.x + 2.5, prev.y}}
		fillPoly(dst, mv(seg), cord)
		prev = p
	}
	purple, purpleHi := color.RGBA{0x55, 0x2D, 0x8C, 255}, color.RGBA{0x8A, 0x5C, 0xC8, 255}
	lime, limeHi, limeDk := color.RGBA{0x9C, 0xD6, 0x2A, 255}, color.RGBA{0xC9, 0xF0, 0x6E, 255}, color.RGBA{0x5E, 0x9E, 0x1C, 255}
	// tip: a short dark point, then the purple collar
	fillPoly(dst, mv(quad(0, 10, 1.2, 4)), color.RGBA{0x30, 0x24, 0x40, 255})
	fillPoly(dst, mv(quad(10, 34, 4, 10)), purple)
	fillPoly(dst, mv(quad(12, 32, 1, 3)), purpleHi)
	// body
	fillPoly(dst, mv(quad(34, 196, 11, 14)), lime)
	fillPoly(dst, mv(quad(34, 196, -7, -2)), limeHi)
	// grip rings
	for _, a := range []float64{48, 60, 72, 84} {
		fillPoly(dst, mv(quad(a, a+5, 11.3, 11.6)), limeDk)
	}
	// end cap
	fillPoly(dst, mv(quad(196, 208, 14, 9)), limeDk)
}
