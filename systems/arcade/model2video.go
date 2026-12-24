package arcade

import (
	"encoding/binary"
	"runtime"
	"sync"
)

// Model 2's 2D: the System 24 tile generator's four 64x64 maps of 8x8
// 4-bit characters, with a scroll each, a per-line scroll table, and a
// mask that hides 8-pixel columns line by line; and the palette, whose
// 15-bit colours go through the colour tables and the monitor's curve.

// m2Gamma is the monitor's response: black up to 64, then linear.
var m2Gamma = func() (t [256]uint8) {
	for i := range t {
		v := (float64(i) - 64) * 255 / 191
		if v < 0 {
			v = 0
		}
		t[i] = uint8(v)
	}
	return
}()

func (g *model2) tileWord(i int) uint16 { return binary.LittleEndian.Uint16(g.tile[(i&0x7FFF)*2:]) }

// palRGB is a palette entry as red, green, blue.
func (g *model2) palRGB(i int) (r, gr, b uint8) {
	c := binary.LittleEndian.Uint16(g.pal[(i&0x1FFF)*2:])
	x := func(base int, v uint16) uint8 {
		return m2Gamma[g.xlat[((base/2+int(v&0x1F)*0x100)*2)%len(g.xlat)]]
	}
	return x(0x0080, c), x(0x4080, c>>5), x(0x8080, c>>10)
}

// drawTiles draws tile map tm's pixels of priority category cat into dst
// (palette indices; 0 is see-through). Opaque draws every pixel.
func (g *model2) drawTiles(dst []uint16, tm int, cat uint16, opaque bool) {
	bands := m2Bands()
	var wg sync.WaitGroup
	for k := 0; k < bands; k++ {
		wg.Add(1)
		go func(y0, y1 int) {
			defer wg.Done()
			g.drawTileRows(dst, tm, cat, opaque, y0, y1)
		}(m2H*k/bands, m2H*(k+1)/bands)
	}
	wg.Wait()
}

func (g *model2) drawTileRows(dst []uint16, tm int, cat uint16, opaque bool, y0, y1 int) {
	hscr := g.tileWord(0x5000 + tm)
	vscr := g.tileWord(0x5004 + tm)
	if vscr&0x8000 != 0 { // the map is off
		return
	}
	maskBase := 0x6000
	if tm >= 2 {
		maskBase = 0x6800
	}
	win := tm&1 != 0
	base := tm * 0x1000
	// A pair of maps can be joined into one plane, drawn in the even map's
	// place without the mask: 1 stacks them, 2 and 3 put them side by side.
	join := g.tileWord(0x5004+tm&^1) >> 13 & 3
	if join != 0 && win {
		return
	}
	for y := y0; y < y1; y++ {
		sx := int(-hscr) & 0x3FF
		if hscr&0x8000 != 0 { // a scroll a line
			sx = int(-g.tileWord(0x4000+0x200*tm+y)) & 0x3FF
		}
		sy := (int(vscr) + y) & 0x3FF
		if join == 1 {
			base = (tm + sy>>9) * 0x1000
		}
		sy &= 0x1FF
		row := dst[y*m2W : (y+1)*m2W]
		for x := 0; x < m2W; x++ {
			if join == 0 {
				m := g.tileWord(maskBase + y*4 + x/128)
				if win {
					m = ^m
				}
				if m&(0x8000>>(x%128/8)) != 0 {
					continue
				}
			} else if join >= 2 {
				base = (tm + (sx+x)>>9&1) * 0x1000
			}
			mx := (sx + x) & 0x1FF
			e := g.tileWord(base + (sy/8)*64 + mx/8)
			if e>>15 != cat && !opaque {
				continue
			}
			t := int(e & 0x3FFF)
			px, py := mx&7, sy&7
			b := g.char[((t*32+py*4+px/2)^1)%len(g.char)]
			p := b >> 4
			if px&1 != 0 {
				p = b & 0xF
			}
			if p == 0 && !opaque {
				continue
			}
			row[x] = uint16(e>>7&0xFF)<<4 | uint16(p)
		}
	}
}

// compose builds the picture: the back maps, the 3D, then the maps'
// high-priority tiles.
func (g *model2) compose() {
	n := m2W * m2H
	if len(g.pix) < n*4 {
		g.pix = make([]byte, n*4)
	}
	var lut [0x2000][3]uint8
	for i := range lut {
		r, gr, b := g.palRGB(i)
		lut[i] = [3]uint8{r, gr, b}
	}
	put := func(i int, c [3]uint8) {
		g.pix[i*4], g.pix[i*4+1], g.pix[i*4+2], g.pix[i*4+3] = c[0], c[1], c[2], 0xFF
	}
	for i := 0; i < n; i++ {
		put(i, lut[0])
	}
	layer := make([]uint16, n)
	for tm := 3; tm >= 2; tm-- {
		g.drawTiles(layer, tm, 0, true)
	}
	for tm := 1; tm >= 0; tm-- {
		g.drawTiles(layer, tm, 0, false)
	}
	for i, v := range layer {
		if v != 0 {
			put(i, lut[v&0x1FFF])
		}
	}
	rgb := make([]uint32, n)
	fill := make([]bool, n)
	g.render3D(rgb, fill)
	for i, f := range fill {
		if f {
			c := rgb[i]
			g.pix[i*4], g.pix[i*4+1], g.pix[i*4+2] = uint8(c), uint8(c>>8), uint8(c>>16)
		}
	}
	clear(layer)
	for tm := 3; tm >= 0; tm-- {
		g.drawTiles(layer, tm, 1, false)
	}
	for i, v := range layer {
		if v != 0 {
			put(i, lut[v&0x1FFF])
		}
	}
	if g.cab == nil || g.cab.guns != nil {
		g.drawCrosshair()
	}
}

// drawCrosshair marks player 1's aim.
func (g *model2) drawCrosshair() {
	cx, cy := int(g.gunX*(m2W-1)), int(g.gunY*(m2H-1))
	dot := func(x, y int, c uint8) {
		if x >= 0 && x < m2W && y >= 0 && y < m2H {
			o := (y*m2W + x) * 4
			g.pix[o], g.pix[o+1], g.pix[o+2] = c, c/4, c/4
		}
	}
	for d := -7; d <= 7; d++ {
		if d > -3 && d < 3 {
			continue
		}
		for _, w := range []int{0, 1} {
			dot(cx+d, cy+w, 0xFF)
			dot(cx+w, cy+d, 0xFF)
		}
	}
}

// m2Bands is how many horizontal bands the picture is drawn in at once.
func m2Bands() int {
	if m2OneBand {
		return 1
	}
	return min(runtime.NumCPU(), 8)
}

var m2OneBand bool // debugging: draw in one piece
