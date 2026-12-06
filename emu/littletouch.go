package emu

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
)

// The LittleTouch LeapPad (2004), LeapFrog's LeapPad for babies and
// toddlers, behind the same Session as the LeapPad: the same kind of
// cartridge and machine, but it starts from its own base ROM (the
// cartridge's code is launched by the base's kernel) and has no pen. The
// book lies on a grid of touch switches, 12 columns across the open book
// by 5 rows; touching the page presses the switch under the finger. GO is
// the switch in the book's outer column, one row further down on each
// spread: rows 0-4 of the left edge for the first five spreads, of the
// right edge for the next five.

const (
	ltCols, ltRows = 12, 5
	// the tray the book lies in: LittleTouch books are wide (about 2.4:1)
	ltTrayL, ltTrayT, ltTrayR, ltTrayB = 104, 292, padW - 104, 974
)

// isLittleTouchCart: the cartridge names its kernel "LTLeapPad".
func isLittleTouchCart(b []byte) bool {
	return len(b) > 0x80 && bytes.Contains(b[0x30:0x80], []byte("LTLeapPad"))
}

// FindLittleTouchBase looks through dir (Firmware\LittleTouch) for the
// LittleTouch LeapPad's base ROM: the file whose kernel names itself
// "LTLeapPad FullBase".
func FindLittleTouchBase(dir string) []byte { return findLTBase(dir, true) }

// findLTBase finds the base ROM: all of it (whole) or just its start.
func findLTBase(dir string, whole bool) []byte {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Size() < 0x20000 || info.Size() > 16<<20 {
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		head := make([]byte, 0x20000)
		n, _ := io.ReadFull(f, head)
		f.Close()
		if bytes.Contains(head[:n], []byte("LTLeapPad FullBase")) {
			if !whole {
				return head[:n]
			}
			if b, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil {
				return b
			}
		}
	}
	return nil
}

// LittleTouchBaseThere reports whether FindLittleTouchBase would find the
// base ROM in dir, reading only the start of each file.
func LittleTouchBaseThere(dir string) bool {
	return findLTBase(dir, false) != nil
}

// LittleTouchCartOK reports whether the file at path is a LittleTouch book
// cartridge.
func LittleTouchCartOK(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 0x100)
	n, _ := io.ReadFull(f, b)
	return isLittleTouchCart(b[:n])
}

// The LittleTouch console, drawn: a wide, rounded body in bright toddler
// colours with a carrying handle, the book lying in a recess across its
// middle, and big round buttons along the front: power, volume and the
// speaker.
var (
	ltOnce  sync.Once
	ltImg   *image.RGBA
	ltLit   *image.RGBA
	ltLitR  image.Rectangle
	ltSpk   = struct{ x, y, r float64 }{padW - 300, 1080, 74}
	ltPower = struct{ x, y, r float64 }{300, 1080, 52}
	ltVolDn = struct{ x, y, r float64 }{padW/2 - 90, 1086, 40}
	ltVolUp = struct{ x, y, r float64 }{padW/2 + 90, 1086, 40}
)

var (
	ltBody   = [3]float64{64, 150, 222}
	ltBodyLo = [3]float64{38, 112, 186}
	ltRim    = [3]float64{24, 80, 140}
	ltTrim   = [3]float64{250, 204, 40}
	ltGreen  = [3]float64{122, 196, 64}
)

func ltBodyImg() (*image.RGBA, *image.RGBA, image.Rectangle) {
	ltOnce.Do(func() {
		ltImg = drawLTBody()
		s := ltSpk
		ltLitR = image.Rect(int(s.x-s.r-12), int(s.y-s.r-12), int(s.x+s.r+12), int(s.y+s.r+12))
		ltLit = image.NewRGBA(ltLitR)
		draw.Draw(ltLit, ltLitR, ltImg, ltLitR.Min, draw.Src)
		drawLTSpeaker(ltLit, true)
	})
	return ltImg, ltLit, ltLitR
}

func drawLTBody() *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, padW, padH))
	draw.Draw(dst, dst.Rect, image.NewUniform(color.RGBA{uint8(padTable[0]), uint8(padTable[1]), uint8(padTable[2]), 255}), image.Point{}, draw.Src)
	all := dst.Rect
	const bx0, by0, bx1, by1, br = 24.0, 200.0, padW - 24.0, padH - 24.0, 150.0
	// carrying handle: a thick rounded arch above the body, with its hole
	shape(dst, all, 40, rrect(560, 64, padW-560, 270, 90), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{0, 0, 0}, 0.35
	})
	shape(dst, all, 1.5, rrect(560, 40, padW-560, 260, 90), func(x, y, d float64) ([3]float64, float64) {
		c := mix(scale3(ltTrim, 1.05), scale3(ltTrim, 0.85), (y-40)/220)
		if d > -10 {
			c = scale3(c, 0.92)
		}
		return c, 1
	})
	shape(dst, all, 1.5, rrect(640, 92, padW-640, 196, 52), flat(padTable))
	// body: shadow, rim, moulding with a bevel lit from above
	shape(dst, all, 50, rrect(bx0+6, by0+20, bx1-6, by1+10, br), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{0, 0, 0}, 0.55
	})
	shape(dst, all, 1.5, rrect(bx0, by0, bx1, by1, br), flat(ltRim))
	shape(dst, all, 1.5, rrect(bx0+6, by0+5, bx1-6, by1-9, br-6), func(x, y, d float64) ([3]float64, float64) {
		c := mix(scale3(ltBody, 1.12), ltBodyLo, (y-by0)/(by1-by0))
		if d > -18 {
			t := (d + 18) / 18
			c = mix(c, scale3(c, 1.15), t*math.Max(0, 1-(y-by0)/(by1-by0)*1.8))
		}
		return c, 1
	})
	shape(dst, all, 70, rrect(bx0+80, by0+12, bx1-80, by0+110, 50), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{255, 255, 255}, 0.10
	})
	// a yellow band around the book's recess, then the recess
	const tl, tt, tr, tb = ltTrayL, ltTrayT, ltTrayR, ltTrayB
	shape(dst, all, 1.5, rrect(tl-30, tt-30, tr+30, tb+30, 64), func(x, y, d float64) ([3]float64, float64) {
		return mix(scale3(ltTrim, 1.04), scale3(ltTrim, 0.86), (y-tt+30)/(tb-tt+60)), 1
	})
	shape(dst, all, 1.5, rrect(tl, tt, tr, tb, 40), func(x, y, d float64) ([3]float64, float64) {
		c := mix(scale3(ltBodyLo, 0.95), scale3(ltBodyLo, 0.82), (y-tt)/(tb-tt))
		wall := math.Max(0, 1+d/24)
		c = scale3(c, 1-0.30*wall*wall)
		return c, 1
	})
	// the front: power, volume down and up, the speaker
	for _, b := range []struct {
		x, y, r float64
		c       [3]float64
	}{{ltPower.x, ltPower.y, ltPower.r, ltGreen}, {ltVolDn.x, ltVolDn.y, ltVolDn.r, ltTrim}, {ltVolUp.x, ltVolUp.y, ltVolUp.r, ltTrim}} {
		b := b
		shape(dst, all, 1.5, circle(b.x, b.y+4, b.r+8), flat(scale3(ltRim, 1.05)))
		shape(dst, all, 1.5, circle(b.x, b.y, b.r), func(x, y, d float64) ([3]float64, float64) {
			return mix(scale3(b.c, 1.12), scale3(b.c, 0.8), (y-b.y+b.r)/(2*b.r)), 1
		})
	}
	dark := scale3(ltRim, 0.8)
	// power symbol
	shape(dst, all, 1.5, func(x, y float64) float64 {
		p := ltPower
		ring := math.Abs(math.Hypot(x-p.x, y-p.y)-20) - 4
		if y < p.y-6 && math.Abs(x-p.x) < 9 {
			ring = math.Max(ring, 9-math.Abs(x-p.x))
		}
		bar := math.Max(math.Abs(x-p.x)-4, math.Abs(y-(p.y-16))-13)
		return math.Min(ring, bar)
	}, flat(dark))
	// minus and plus
	shape(dst, all, 1.5, rrect(ltVolDn.x-18, ltVolDn.y-5, ltVolDn.x+18, ltVolDn.y+5, 4), flat(dark))
	shape(dst, all, 1.5, rrect(ltVolUp.x-18, ltVolUp.y-5, ltVolUp.x+18, ltVolUp.y+5, 4), flat(dark))
	shape(dst, all, 1.5, rrect(ltVolUp.x-5, ltVolUp.y-18, ltVolUp.x+5, ltVolUp.y+18, 4), flat(dark))
	drawLTSpeaker(dst, false)
	return dst
}

// drawLTSpeaker paints the speaker grille: rows of holes in a round green
// boss; lit, a little brighter (the book is speaking).
func drawLTSpeaker(dst *image.RGBA, lit bool) {
	s := ltSpk
	all := dst.Rect
	shape(dst, all, 1.5, circle(s.x, s.y+5, s.r+9), flat(scale3(ltRim, 1.05)))
	shape(dst, all, 1.5, circle(s.x, s.y, s.r), func(x, y, d float64) ([3]float64, float64) {
		c := mix(scale3(ltGreen, 1.1), scale3(ltGreen, 0.78), (y-s.y+s.r)/(2*s.r))
		if lit {
			c = mix(c, [3]float64{220, 250, 170}, 0.4*(1-math.Hypot(x-s.x, y-s.y)/s.r))
		}
		return c, 1
	})
	for gy := -3; gy <= 3; gy++ {
		for gx := -3; gx <= 3; gx++ {
			hx, hy := s.x+float64(gx)*17, s.y+float64(gy)*17
			if math.Hypot(hx-s.x, hy-s.y) > s.r-14 {
				continue
			}
			shape(dst, boxOf(hx, hy, hx, hy, 8), 1.2, circle(hx, hy, 4.5), flat(scale3(ltGreen, 0.45)))
		}
	}
}

func ltTrayRect() image.Rectangle { return image.Rect(ltTrayL, ltTrayT, ltTrayR, ltTrayB) }

func onCircle(x, y int, c struct{ x, y, r float64 }) bool {
	return math.Hypot(float64(x)-c.x, float64(y)-c.y) <= c.r+4
}

// ltSwitchAt is the switch under (u, v) of the open book (fractions of its
// picture), or false off the book.
func ltSwitchAt(u, v float64) (row, col int, ok bool) {
	if u < 0 || u >= 1 || v < 0 || v >= 1 {
		return 0, 0, false
	}
	return int(v * ltRows), int(u * ltCols), true
}

// ltGoSwitch is where GO is for the spread whose left page is page n: the
// first five spreads after the opening have it down the left edge, the next
// five down the right.
func ltGoSwitch(n int) (row, col int, ok bool) {
	i := n/2 - 1 // pages 2-3 are the first spread
	switch {
	case i >= 0 && i < ltRows:
		return i, 0, true
	case i >= ltRows && i < 2*ltRows:
		return i - ltRows, ltCols - 1, true
	}
	return 0, 0, false
}

// drawLTGrid outlines the switches on the book (Show touch areas).
func drawLTGrid(dst *image.RGBA, r image.Rectangle) {
	col := color.RGBA{0xFF, 0x30, 0x30, 255}
	for c := 0; c <= ltCols; c++ {
		x := r.Min.X + c*r.Dx()/ltCols
		padLine(dst, x, r.Min.Y, x, r.Max.Y, col)
	}
	for rw := 0; rw <= ltRows; rw++ {
		y := r.Min.Y + rw*r.Dy()/ltRows
		padLine(dst, r.Min.X, y, r.Max.X, y, col)
	}
}

// drawFinger marks where the book is touched: a soft fingertip.
func drawFinger(dst *image.RGBA, x, y float64, down bool) {
	a := 0.35
	if !down {
		a = 0.18
	}
	shape(dst, boxOf(x, y, x, y, 46), 6, circle(x, y, 34), func(px, py, d float64) ([3]float64, float64) {
		return [3]float64{255, 236, 214}, a
	})
	shape(dst, boxOf(x, y, x, y, 46), 1.5, func(px, py float64) float64 {
		return math.Abs(math.Hypot(px-x, py-y)-34) - 2
	}, func(px, py, d float64) ([3]float64, float64) { return [3]float64{200, 120, 90}, 0.8 })
}
