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
	ltTrayL, ltTrayT, ltTrayR, ltTrayB = 160, 480, padW - 160, 1079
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

// The LittleTouch console, drawn as the books' own pictures show it: a
// royal-blue body, waisted along its top and bottom edges, with a carrying
// handle; a pearl-white frame round the book, whose top band holds the
// fan of speaker slots, the two green volume buttons and the green ON/OFF.
var (
	ltOnce  sync.Once
	ltImg   *image.RGBA
	ltLit   *image.RGBA
	ltLitR  image.Rectangle
	ltSpk   = struct{ x, y, r float64 }{padW / 2, 446, 92}
	ltVolDn = struct{ x, y, r float64 }{padW/2 + 250, 404, 30}
	ltVolUp = struct{ x, y, r float64 }{padW/2 + 318, 404, 30}
	ltPower = struct{ x, y, r float64 }{padW/2 + 470, 418, 26}
)

var (
	ltBody   = [3]float64{46, 86, 190}
	ltBodyHi = [3]float64{92, 136, 226}
	ltBodyLo = [3]float64{26, 52, 138}
	ltPearl  = [3]float64{240, 242, 246}
	ltPearlL = [3]float64{206, 212, 224}
	ltGreen  = [3]float64{70, 172, 72}
	ltSlot   = [3]float64{150, 156, 170}
)

func ltBodyImg() (*image.RGBA, *image.RGBA, image.Rectangle) {
	ltOnce.Do(func() {
		ltImg = drawLTBody()
		s := ltSpk
		ltLitR = image.Rect(int(s.x-s.r-12), int(s.y-s.r-12), int(s.x+s.r+12), int(s.y+12))
		ltLit = image.NewRGBA(ltLitR)
		draw.Draw(ltLit, ltLitR, ltImg, ltLitR.Min, draw.Src)
		drawLTSpeaker(ltLit, true)
	})
	return ltImg, ltLit, ltLitR
}

// waisted bends a rounded rectangle's top and bottom edges inwards towards
// the middle (by dip), the LittleTouch's bow-tie outline.
func waisted(x0, y0, x1, y1, r, dip float64) func(x, y float64) float64 {
	base := rrect(x0, y0, x1, y1, r)
	cx, hw := (x0+x1)/2, (x1-x0)/2
	return func(x, y float64) float64 {
		t := (x - cx) / hw
		k := dip * math.Max(0, math.Cos(t*math.Pi/1.6))
		top, bot := y0+k, y1-k
		ym := y0 + (y-top)/(bot-top)*(y1-y0)
		return base(x, ym)
	}
}

func drawLTBody() *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, padW, padH))
	draw.Draw(dst, dst.Rect, image.NewUniform(color.RGBA{uint8(padTable[0]), uint8(padTable[1]), uint8(padTable[2]), 255}), image.Point{}, draw.Src)
	all := dst.Rect
	const bx0, by0, bx1, by1, br, dip = 28.0, 206.0, padW - 28.0, padH - 34.0, 170.0, 46.0
	blue := func(y0, y1 float64) func(x, y, d float64) ([3]float64, float64) {
		return func(x, y, d float64) ([3]float64, float64) {
			t := (y - y0) / (y1 - y0)
			c := mix(ltBodyHi, ltBodyLo, math.Min(1, t*1.1))
			if d > -16 { // a rounded lip catching the light
				c = mix(c, scale3(c, 1.18), (d+16)/16*math.Max(0, 1-t*1.6))
			}
			return c, 1
		}
	}
	// carrying handle: a thick blue arch with its hole
	shape(dst, all, 40, rrect(470, 54, padW-470, 330, 120), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{0, 0, 0}, 0.35
	})
	shape(dst, all, 1.5, rrect(470, 30, padW-470, 320, 120), blue(30, 320))
	shape(dst, all, 1.5, rrect(556, 98, padW-556, 290, 70), func(x, y, d float64) ([3]float64, float64) {
		c := padTable
		if d > -10 { // the hole's inner wall
			c = mix(c, scale3(ltBodyLo, 0.8), (d+10)/10)
		}
		return c, 1
	})
	// body: shadow, dark rim, moulding
	shape(dst, all, 50, waisted(bx0+8, by0+24, bx1-8, by1+16, br, dip), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{0, 0, 0}, 0.55
	})
	shape(dst, all, 1.5, waisted(bx0, by0, bx1, by1, br, dip), flat(scale3(ltBodyLo, 0.75)))
	shape(dst, all, 1.5, waisted(bx0+6, by0+5, bx1-6, by1-9, br-6, dip), blue(by0, by1))
	// the pearl-white frame round the book, its top band wider
	const tl, tt, tr, tb = ltTrayL, ltTrayT, ltTrayR, ltTrayB
	const fl, ft, fr, fb = tl - 54, 330.0, tr + 54, tb + 50
	shape(dst, all, 30, waisted(fl, ft+14, fr, fb+12, 90, dip*0.6), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{0, 0, 0}, 0.35
	})
	shape(dst, all, 1.5, waisted(fl, ft, fr, fb, 90, dip*0.6), func(x, y, d float64) ([3]float64, float64) {
		c := mix(ltPearl, ltPearlL, (y-ft)/(fb-ft))
		if d > -12 {
			c = scale3(c, 1-0.10*(d+12)/12)
		}
		return c, 1
	})
	// the recess the book lies in
	shape(dst, all, 1.5, rrect(tl, tt, tr, tb, 30), func(x, y, d float64) ([3]float64, float64) {
		c := mix(scale3(ltPearlL, 0.92), scale3(ltPearlL, 0.80), (y-tt)/(tb-tt))
		wall := math.Max(0, 1+d/22)
		return scale3(c, 1-0.30*wall*wall), 1
	})
	// volume (two ovals side by side) and ON/OFF
	for _, b := range []struct{ x, y, r float64 }{ltVolDn, ltVolUp} {
		b := b
		oval := func(x, y float64) float64 {
			return (math.Hypot((x-b.x)/1.25, y-b.y) - b.r*0.8)
		}
		shape(dst, all, 6, func(x, y float64) float64 { return oval(x, y-4) - 3 }, func(x, y, d float64) ([3]float64, float64) {
			return [3]float64{0, 0, 0}, 0.3
		})
		shape(dst, all, 1.5, oval, func(x, y, d float64) ([3]float64, float64) {
			return mix(scale3(ltGreen, 1.25), scale3(ltGreen, 0.8), (y-b.y+b.r)/(2*b.r)), 1
		})
	}
	p := ltPower
	shape(dst, all, 6, circle(p.x, p.y+4, p.r+3), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{0, 0, 0}, 0.3
	})
	shape(dst, all, 1.5, circle(p.x, p.y, p.r), func(x, y, d float64) ([3]float64, float64) {
		return mix(scale3(ltGreen, 1.25), scale3(ltGreen, 0.78), (y-p.y+p.r)/(2*p.r)), 1
	})
	drawLTSpeaker(dst, false)
	return dst
}

// drawLTSpeaker paints the speaker: a fan of slots opening upwards from the
// middle of the frame's top band; lit, they glow (the book is speaking).
func drawLTSpeaker(dst *image.RGBA, lit bool) {
	s := ltSpk
	c := ltSlot
	if lit {
		c = [3]float64{120, 200, 250}
	}
	for i := 0; i < 13; i++ {
		a := math.Pi * (0.14 + 0.72*float64(i)/12)
		ca, sa := math.Cos(a), -math.Sin(a)
		x0, y0 := s.x+ca*s.r*0.42, s.y+sa*s.r*0.42
		x1, y1 := s.x+ca*s.r*0.9, s.y+sa*s.r*0.9
		seg := func(x, y float64) float64 { // a capsule from (x0,y0) to (x1,y1)
			dx, dy := x1-x0, y1-y0
			t := math.Max(0, math.Min(1, ((x-x0)*dx+(y-y0)*dy)/(dx*dx+dy*dy)))
			return math.Hypot(x-x0-t*dx, y-y0-t*dy) - 4
		}
		shape(dst, boxOf(math.Min(x0, x1), math.Min(y0, y1), math.Max(x0, x1), math.Max(y0, y1), 10), 1.2, seg, func(x, y, d float64) ([3]float64, float64) {
			return c, 1
		})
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

// ltVolSteps is how many steps the volume buttons turn the sound down,
// each about 4.5 dB.
const ltVolSteps = 5

// ltScale turns 16-bit sound (pcm) down by steps of the volume buttons.
func ltScale(pcm []byte, steps int) {
	g := int32(65536 * math.Pow(0.6, float64(steps)))
	for i := 0; i+1 < len(pcm); i += 2 {
		v := int32(int16(uint16(pcm[i])|uint16(pcm[i+1])<<8)) * g >> 16
		pcm[i], pcm[i+1] = byte(v), byte(v>>8)
	}
}
