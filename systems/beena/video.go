package beena

import "encoding/binary"

// The picture: 704 x 480 (or 352 x 240 doubled), from back to front a
// direct bitmap (its place set by register 0x10 bits 12-13), the
// background and foreground tile layers, sprites, the layers' "overlay"
// tiles, overlay sprites, and a fade over everything.
//
// Memory:
//   0xC0000000 bitmap, 16-bit colours
//   0xC00C6000 x scroll (16-bit entries), 0x40030000 y scroll
//   0xC00C8000 foreground map, 0xC00CA000 background map: 64 x 64 16-bit
//   0xC0100000 layer tiles, 0xC0180000 sprite tiles: 16 x 16, 8 bits a pixel
//   0x40010000 sprites (8 bytes each), 0x40020000 palette (256 colours)

func (m *Machine) be16(b []byte, i int) uint32 {
	return uint32(b[i*2])<<8 | uint32(b[i*2+1])
}

func sext10(v uint32) int { return int(int32(v<<22) >> 22) }

func (m *Machine) color(y int, px byte) uint32 {
	if l := y / m.scale; l >= 0 && l < lines {
		return m.palFor[l][px]
	}
	return m.palCur[px]
}

// linePalettes works out each line's palette for drawing: the palette as it
// ends the frame, with the colours written during that line over it.
func (m *Machine) linePalettes() {
	for l := range m.palFor {
		if !m.palDirty[l] {
			m.palFor[l] = &m.palCur
			continue
		}
		p := &m.linePal[l]
		for i, c := range m.palLine[l] {
			if c != 0 {
				p[i] = c &^ 0xff000000
			} else {
				p[i] = m.palCur[i]
			}
		}
		m.palFor[l] = p
	}
}

func (m *Machine) scrollX(x, i int) int {
	x -= sext10(m.H(0xc6000 + uint32(i%0x480)*2))
	if x > 0x2c0+0xa0 {
		x -= 0x2c0 + 0xa0*2
	}
	if x < -0xa0 {
		x += 0x2c0 + 0xa0*2
	}
	return x
}

func (m *Machine) scrollY(y, i int) int {
	e := m.be16(m.vram[0x20000:0x20300], i%0x180)
	if e&0xfc00 == 0xfc00 && y <= 224 {
		return y
	}
	y += sext10(e)
	if y > 0x400-0x20-0x10 {
		y -= 0x400
	}
	if y < -0x20 {
		y += 0x400
	}
	return y
}

// tile draws a 16 x 16 tile with its top left at (dx, dy) on the screen,
// each pixel scale x scale; base is the tile data's offset in main memory.
func (m *Machine) tile(base uint32, idx int, flipX, flipY bool, dx, dy, scale int) {
	if dx <= -16*scale || dy <= -16*scale || dx >= ScreenW || dy >= ScreenH {
		return
	}
	t := m.ram[offMain+base+uint32(idx&0x7ff)*256:]
	t = t[:256]
	inside := dx >= 0 && dx+16*scale <= ScreenW
	for ty := 0; ty < 16; ty++ {
		sy := ty
		if flipY {
			sy = 15 - ty
		}
		src := t[sy*16 : sy*16+16] // a row's bytes are swapped in fours (index ^3)
		for yy := 0; yy < scale; yy++ {
			y := dy + ty*scale + yy
			if y < 0 || y >= ScreenH {
				continue
			}
			pal := m.palFor[y/scale]
			row := m.Frame[y*ScreenW : y*ScreenW+ScreenW]
			if scale == 1 && inside {
				row = row[dx : dx+16]
				// four pixels at a time: each word of the row holds four,
				// the first in its top byte; empty words are skipped
				for g := 0; g < 4; g++ {
					w := binary.LittleEndian.Uint32(src[g*4:])
					if w == 0 {
						continue
					}
					for k := 0; k < 4; k++ {
						px := byte(w >> (24 - 8*k))
						if px == 0 {
							continue
						}
						tx := g*4 + k
						if flipX {
							tx = 15 - tx
						}
						row[tx] = pal[px]
					}
				}
				continue
			}
			for tx := 0; tx < 16; tx++ {
				sx := tx
				if flipX {
					sx = 15 - tx
				}
				px := src[sx^3]
				if px == 0 {
					continue
				}
				c := pal[px]
				for xx := 0; xx < scale; xx++ {
					if x := dx + tx*scale + xx; x >= 0 && x < ScreenW {
						row[x] = c
					}
				}
			}
		}
	}
}

func (m *Machine) layer(mapOff int, sidx int, overlay bool) {
	ctl := m.vregs[0x10/4]
	if ctl&0x30 == 0x30 {
		m.layerLines(mapOff, sidx, overlay)
		return
	}
	for off := 0; off < 0x1000; off++ {
		y := (off/64 - 2) * 16
		x := (off%64 - 10) * 16
		xi, yi := sidx, sidx
		if y >= 0 && y < 0x90/4*16 && ctl&0x20 != 0 {
			xi += y / 16 * 2
		}
		if x >= 0 && x < 0xb4/4*16 && ctl&0x40 != 0 {
			yi += x / 16 * 2
		}
		x = m.scrollX(x, xi)
		y = m.scrollY(y, yi)
		t := m.H(uint32(mapOff + off*2))
		if (t&0x4000 != 0) != overlay {
			continue
		}
		data := uint32(0x100000)
		if t&0x800 != 0 {
			data = 0x180000
		}
		m.tile(data, int(t), t&0x1000 != 0, t&0x2000 != 0, x*m.scale, y*m.scale, m.scale)
	}
}

func (m *Machine) sprites(overlay bool) {
	sp := m.vram[0:0x400]
	data := uint32(0x180000)
	var dx, dy int
	switch m.vregs[0x38/4] & 0xff {
	case 0x2c:
		dx, dy = 14*16, 7*16
	case 0x20:
		dx, dy = 6*16, -1*16
	}
	for off := 0x200 - 4; off >= 0; off -= 4 {
		e0, e1, e2 := m.be16(sp, off), m.be16(sp, off+1), m.be16(sp, off+2)
		if (e1&0xff != 0) != overlay {
			continue
		}
		pos := e0<<16 | e1
		y := int(pos >> 20 & 0x7ff)
		x := int(pos >> 8 & 0x7ff)
		fy := pos>>20&0x800 != 0
		fx := pos>>8&0x800 != 0
		idx := int(e2 & 0x7ff)
		if idx == 0 && x == 0 && y == 0 {
			continue
		}
		pl := int(e2 >> 12)
		w, h := pl%4+1, pl/4+1
		i := 0
		for py := 0; py < h; py++ {
			ty := py
			if fy {
				ty = h - 1 - py
			}
			for px := 0; px < w; px++ {
				tx := px
				if fx {
					tx = w - 1 - px
				}
				m.tile(data, idx+i, fx, fy, (x+tx*16)*m.scale-0x2c0/2+dx, (y+ty*16)*m.scale-0x1e0/2+dy, m.scale)
				i++
			}
		}
	}
}

func (m *Machine) bitmap() {
	r20 := m.vregs[0x20/4]
	if r20&1 == 0 {
		return
	}
	fw := int(r20>>8&0xff) << 4
	fh := int(r20>>16&0xff) << 4
	ox, oy := int(m.vregs[0x24/4]&0x3ff), int(m.vregs[0x24/4]>>16&0x3ff)
	sx, sy := int(m.vregs[0x28/4]&0x3ff), int(m.vregs[0x28/4]>>16&0x3ff)
	cw, ch := int(m.vregs[0x2c/4]&0x3ff), int(m.vregs[0x2c/4]>>16&0x3ff)
	s := m.scale
	const end = 0xc6000 / 2 // the bitmap stops before the scroll table
	w := min(fw, cw)        // the columns drawn of each row
	for y := 0; y < min(fh, ch); y++ {
		row := (oy+y)*fw + ox // the row's first pixel, counted in pixels
		if row >= end {
			return
		}
		if (y+sy)*s >= ScreenH {
			continue
		}
		n := min(w, end-row)
		for yy := 0; yy < s; yy++ {
			Y := (y+sy)*s + yy
			if Y >= ScreenH {
				continue
			}
			out := m.Frame[Y*ScreenW : Y*ScreenW+ScreenW]
			for x := 0; x < n; x++ {
				c := m.H(uint32(row+x) * 2)
				if c == 0 {
					continue
				}
				rgb := rgb555tab[c&0x7fff]
				X := (x + sx) * s
				if s == 1 {
					if X < ScreenW {
						out[X] = rgb
					}
					continue
				}
				for xx := 0; xx < s; xx++ {
					if X+xx < ScreenW {
						out[X+xx] = rgb
					}
				}
			}
		}
	}
}

// rgb555tab is rgb555 for every 15-bit colour.
var rgb555tab = func() (t [0x8000]uint32) {
	for i := range t {
		t[i] = rgb555(uint32(i))
	}
	return
}()

func alphaStep(step uint32) uint32 {
	if step < 0x20 {
		return uint32(rescale(int(step), 0, 0x1f, 0xff, 0))
	}
	return uint32(rescale(int(step), 0x20, 0x3f, 0, 0xff))
}

func (m *Machine) fade() {
	r := m.vregs[0x30/4]
	rs, gs, bs := r&0x3f, r>>8&0x3f, r>>16&0x3f
	if rs == 0 && gs == 0 && bs == 0 {
		return
	}
	// as MAME has it: the red step sets green's level and the green step red's
	lr, lg, lb := alphaStep(gs), alphaStep(rs), alphaStep(bs)
	tr, tg, tb := uint32(0), uint32(0), uint32(0)
	if rs < 0x20 {
		tr = 0xff
	}
	if gs < 0x20 {
		tg = 0xff
	}
	if bs < 0x20 {
		tb = 0xff
	}
	mix := func(p, t, l uint32) uint32 { return (p*l + t*(256-l)) >> 8 }
	for i, p := range m.Frame {
		m.Frame[i] = mix(p>>16&0xff, tr, lr)<<16 | mix(p>>8&0xff, tg, lg)<<8 | mix(p&0xff, tb, lb)
	}
}

func (m *Machine) render() {
	m.linePalettes()
	bg := m.palCur[0]
	for i := range m.Frame {
		m.Frame[i] = bg
	}
	ctl := m.vregs[0x10/4]
	if ctl&1 == 0 {
		m.fade()
		return
	}
	pri := ctl & 0x3000
	after := m.vregs[0x20/4]&0x10 != 0
	if pri == 0x3000 {
		m.bitmap()
	}
	if ctl&4 != 0 {
		m.layer(0xca000, 1, false)
	}
	if pri == 0x2000 {
		m.bitmap()
	}
	if ctl&2 != 0 {
		m.layer(0xc8000, 0, false)
	}
	if pri == 0x1000 && !after {
		m.bitmap()
	}
	m.sprites(false)
	if ctl&4 != 0 {
		m.layer(0xca000, 1, true)
	}
	if pri == 0 && !after {
		m.bitmap()
	}
	if ctl&2 != 0 {
		m.layer(0xc8000, 0, true)
	}
	if pri == 0x1000 && after {
		m.bitmap()
	}
	m.sprites(true)
	if pri == 0 && after {
		m.bitmap()
	}
	m.fade()
}

// layerLines draws a layer scrolled sideways line by line (register 0x10
// bits 4 and 5 both set): the tiles, scrolled up and down by column, are
// drawn into a 1024 x 512 picture, and each of its lines is then moved by
// its own x scroll.
func (m *Machine) layerLines(mapOff int, sidx int, overlay bool) {
	const cw, ch = 1024, 512
	if m.lineBuf == nil {
		m.lineBuf = make([]byte, cw*ch)
	}
	buf := m.lineBuf
	clear(buf)
	ctl := m.vregs[0x10/4]
	for off := 0; off < 0x1000; off++ {
		y := (off/64 - 2) * 16
		x := (off%64 - 10) * 16
		t := m.H(uint32(mapOff + off*2))
		if (t&0x4000 != 0) != overlay {
			continue
		}
		yi := sidx
		if x >= 0 && x < 0xb4/4*16 && ctl&0x40 != 0 {
			yi += x / 16 * 2
		}
		y = m.scrollY(y, yi)
		x += 10 * 16
		base := uint32(0x100000)
		if t&0x800 != 0 {
			base = 0x180000
		}
		td := m.ram[offMain+base+uint32(t&0x7ff)*256:]
		fx, fy := t&0x1000 != 0, t&0x2000 != 0
		for ty := 0; ty < 16; ty++ {
			py := y + ty
			if py < 0 || py >= ch {
				continue
			}
			sy := ty
			if fy {
				sy = 15 - ty
			}
			for tx := 0; tx < 16; tx++ {
				px := x + tx
				if px < 0 || px >= cw {
					continue
				}
				sx := tx
				if fx {
					sx = 15 - tx
				}
				if p := td[(sy*16+sx)^3]; p != 0 {
					buf[py*cw+px] = p
				}
			}
		}
	}
	sc := m.scale
	for y := 0; y < 32/sc*16; y++ {
		xi := sidx
		if y < 0x90/4*16 {
			xi += y * 2
		}
		for x := 0; x < cw; x++ {
			p := buf[y*cw+x]
			if p == 0 {
				continue
			}
			dx := m.scrollX(x, xi) - 10*16
			if dx < 0 || dx*sc >= ScreenW || y*sc >= ScreenH {
				continue
			}
			for yy := 0; yy < sc; yy++ {
				Y := y*sc + yy
				c := m.color(Y, p)
				for xx := 0; xx < sc; xx++ {
					if X := dx*sc + xx; X < ScreenW {
						m.Frame[Y*ScreenW+X] = c
					}
				}
			}
		}
	}
}
