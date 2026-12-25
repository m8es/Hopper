package gba

// PPU is what the picture needs besides its registers and memory.
type PPU struct {
	Next  uint64
	Line  uint16
	Blank bool     // in the horizontal blank
	Ref   [4]int32 // where BG2 and BG3 have got to: X and Y of each
	Win   [2]bool  // the line is within the window
}

// lineWork is room to draw a line in. A pixel is its colour, or none.
type lineWork struct {
	bg   [4][Width]uint16
	obj  [Width]uint16
	prio [Width]uint8
	semi [Width]bool
	mos  [Width]bool
	win  [Width]bool  // the window made of objects
	on   [Width]uint8 // the layers let through, and bit 5 for the effects
}

const none = 0x8000

func (m *Machine) ppuReset() {
	m.IO[rDISPCNT>>1] = 0x80
	m.IO[rBG2PA>>1], m.IO[(rBG2PA+6)>>1] = 0x100, 0x100
	m.IO[(rBG2PA+16)>>1], m.IO[(rBG2PA+22)>>1] = 0x100, 0x100
	m.IO[rRCNT>>1] = 0x8000
	m.PPU.Line = 0x7E // about where the start-up picture leaves it
	m.PPU.Next = hblankAt
}

func (m *Machine) dispstat() uint16 {
	v := m.reg(rDISPSTAT) & 0xFF38
	p := &m.PPU
	if p.Line >= Height && p.Line < frameLines-1 {
		v |= 1
	}
	if p.Blank {
		v |= 2
	}
	if p.Line == v>>8 {
		v |= 4
	}
	return v
}

func (m *Machine) vcountCheck(irq bool) {
	if s := m.reg(rDISPSTAT); irq && s&0x20 != 0 && m.PPU.Line == s>>8 {
		m.raise(irqVCount, m.Clock)
	}
}

// refWrite is a write to where BG2 or BG3 begins: it goes on from there.
func (m *Machine) refWrite(r int) {
	n := (r>>4-2)*2 + r>>2&1
	m.PPU.Ref[n] = m.refAt(n)
}

func (m *Machine) refAt(n int) int32 {
	i := (rBG2X + n>>1*16 + n&1*4) >> 1
	return int32((uint32(m.IO[i])|uint32(m.IO[i+1])<<16)<<4) >> 4
}

func (m *Machine) ppuEvent() {
	p := &m.PPU
	at := p.Next
	stat := m.reg(rDISPSTAT)
	if !p.Blank {
		p.Blank = true
		p.Next = at + lineClocks - hblankAt
		if p.Line < Height {
			if !m.quiet {
				m.drawLine(int(p.Line))
			}
			for n := 0; n < 2; n++ {

				p.Ref[n*2] += int32(int16(m.reg(rBG2PA + n*16 + 2)))
				p.Ref[n*2+1] += int32(int16(m.reg(rBG2PA + n*16 + 6)))

			}
		}
		if stat&0x10 != 0 {
			m.raise(irqHBlank, at)
		}
		if p.Line < Height {
			m.dmaOn(2, at)
		}
		if c := m.DMA[3].Ctl; c&0xB000 == 0xB000 && p.Line >= 2 && p.Line < Height+2 {
			if p.Line == Height+1 {
				m.DMA[3].Ctl &^= 0x200 // the last of them
			}
			m.dmaBegin(3, at)
		}
		return
	}
	p.Blank = false
	p.Next = at + hblankAt
	if p.Line++; p.Line == frameLines {
		p.Line = 0
	}
	for n := range p.Win {
		v := m.reg(rWIN0V + n*2)
		if p.Line == v>>8 {
			p.Win[n] = true
		}
		if p.Line == v&0xFF {
			p.Win[n] = false
		}
	}
	if p.Line == Height {
		m.VBlanked = true
		if !m.quiet {
			m.Picture = m.draw
		}
		for n := range p.Ref {
			p.Ref[n] = m.refAt(n)
		}
		if stat&8 != 0 {
			m.raise(irqVBlank, at)
		}
		m.dmaOn(1, at)
	}
	if stat&0x20 != 0 && p.Line == stat>>8 {
		m.raise(irqVCount, at)
	}
}

func (m *Machine) color(n int) uint16 { return le.Uint16(m.PAL[n*2:]) & 0x7FFF }

func (m *Machine) drawLine(y int) {
	out := m.draw[y*Width : (y+1)*Width]
	cnt := m.reg(rDISPCNT)
	if cnt&0x80 != 0 {
		for x := range out {
			out[x] = 0x7FFF
		}
		return
	}
	on := cnt >> 8 & 15
	mode := cnt & 7
	switch mode {
	case 0:
	case 1:
		on &= 7
	case 2:
		on &= 12
	case 3, 4, 5:
		on &= 4
	default:
		on = 0
	}
	for n := 0; n < 4; n++ {
		if on>>n&1 == 0 {
			continue
		}
		switch {
		case mode == 0 || mode == 1 && n < 2:
			m.textLine(n, y)
		case mode < 3:
			m.affineLine(n)
		default:
			m.bitmapLine(int(mode))
		}
	}
	objs := cnt&0x1000 != 0
	if objs {
		m.objLine(y, mode >= 3)
	}
	windows := cnt&0xE000 != 0
	if windows {
		m.windowLine(cnt, objs)
	}
	m.mix(out, on, objs, windows)
}

func (m *Machine) textLine(n, y int) {
	c := m.reg(rBG0CNT + n*2)
	out := &m.line.bg[n]
	sx, sy := int(m.reg(rBG0HOFS+n*4)&0x1FF), int(m.reg(rBG0HOFS+n*4+2)&0x1FF)
	mos := c&0x40 != 0
	if mos {
		y -= y % (int(m.reg(rMOSAIC)>>4&15) + 1)
	}
	y += sy
	chars := int(c>>2&3) << 14
	base := int(c>>8&31) << 11
	size := c >> 14
	row := base + y>>3&31*64
	if size&2 != 0 && y&0x100 != 0 {
		row += 0x800
		if size == 3 {
			row += 0x800
		}
	}
	wide := size&1 != 0
	fine := y & 7
	for x := -(sx & 7); x < Width; x += 8 {
		tx := (x + sx) >> 3
		at := row + tx&31*2
		if wide && tx&32 != 0 {
			at += 0x800
		}
		var e uint16
		if at < 0x10000 {
			e = le.Uint16(m.VRAM[at:])
		}
		line := fine
		if e&0x800 != 0 {
			line = 7 - fine
		}
		flip := e&0x400 != 0
		if c&0x80 == 0 {
			t := chars + int(e&0x3FF)*32 + line*4
			var bits uint32
			if t < 0x10000 {
				bits = le.Uint32(m.VRAM[t:])
			}
			pal := int(e>>12) * 16
			if x >= 0 && x <= Width-8 {
				o := out[x : x+8 : x+8]
				if bits == 0 {
					for i := range o {
						o[i] = none
					}
					continue
				}
				for i := range o {
					s := i
					if flip {
						s = 7 - i
					}
					if v := int(bits >> (s * 4) & 15); v != 0 {
						o[i] = m.color(pal + v)
					} else {
						o[i] = none
					}
				}
				continue
			}
			for i := 0; i < 8; i++ {
				if x+i < 0 || x+i >= Width {
					continue
				}
				s := i
				if flip {
					s = 7 - i
				}
				out[x+i] = none
				if v := int(bits >> (s * 4) & 15); v != 0 {
					out[x+i] = m.color(pal + v)
				}
			}
			continue
		}
		t := chars + int(e&0x3FF)*64 + line*8
		for i := 0; i < 8; i++ {
			if x+i < 0 || x+i >= Width {
				continue
			}
			s := i
			if flip {
				s = 7 - i
			}
			out[x+i] = none
			if t+s < 0x10000 {
				if v := int(m.VRAM[t+s]); v != 0 {
					out[x+i] = m.color(v)
				}
			}
		}
	}
	if mos {
		m.mosaicLine(out)
	}
}

func (m *Machine) mosaicLine(out *[Width]uint16) {
	h := int(m.reg(rMOSAIC)&15) + 1
	if h == 1 {
		return
	}
	for x := range out {
		out[x] = out[x-x%h]
	}
}

// affineFrom gives where a turned background's line begins, with the steps
// along it.
func (m *Machine) affineFrom(n int, mos bool) (x, y, dx, dy int32) {
	i := n - 2
	r := rBG2PA + i*16
	dx, dy = int32(int16(m.reg(r))), int32(int16(m.reg(r+4)))
	x, y = m.PPU.Ref[i*2], m.PPU.Ref[i*2+1]
	if mos {
		back := int32(int(m.PPU.Line) % (int(m.reg(rMOSAIC)>>4&15) + 1))
		x -= back * int32(int16(m.reg(r+2)))
		y -= back * int32(int16(m.reg(r+6)))
	}
	return
}

func (m *Machine) affineLine(n int) {
	c := m.reg(rBG0CNT + n*2)
	out := &m.line.bg[n]
	mos := c&0x40 != 0
	px, py, dx, dy := m.affineFrom(n, mos)
	chars := int(c>>2&3) << 14
	base := int(c>>8&31) << 11
	size := 128 << (c >> 14)
	wrap := c&0x2000 != 0
	for i := range out {
		x, y := int(px>>8), int(py>>8)
		px += dx
		py += dy
		out[i] = none
		if wrap {
			x &= size - 1
			y &= size - 1
		} else if uint(x) >= uint(size) || uint(y) >= uint(size) {
			continue
		}
		at := base + y>>3*(size>>3) + x>>3
		if at >= 0x10000 {
			continue
		}
		t := chars + int(m.VRAM[at])*64 + y&7*8 + x&7
		if t >= 0x10000 {
			continue
		}
		if v := int(m.VRAM[t]); v != 0 {
			out[i] = m.color(v)
		}
	}
	if mos {
		m.mosaicLine(out)
	}
}

func (m *Machine) bitmapLine(mode int) {
	c := m.reg(rBG0CNT + 4)
	out := &m.line.bg[2]
	mos := c&0x40 != 0
	px, py, dx, dy := m.affineFrom(2, mos)
	page := 0
	if m.reg(rDISPCNT)&0x10 != 0 && mode != 3 {
		page = 0xA000
	}
	w, h := Width, Height
	if mode == 5 {
		w, h = 160, 128
	}
	for i := range out {
		x, y := int(px>>8), int(py>>8)
		px += dx
		py += dy
		out[i] = none
		if uint(x) >= uint(w) || uint(y) >= uint(h) {
			continue
		}
		if mode == 4 {
			if v := int(m.VRAM[page+y*w+x]); v != 0 {
				out[i] = m.color(v)
			}
			continue
		}
		out[i] = le.Uint16(m.VRAM[page+(y*w+x)*2:]) & 0x7FFF
	}
	if mos {
		m.mosaicLine(out)
	}
}

var objSizes = [3][4][2]int{
	{{8, 8}, {16, 16}, {32, 32}, {64, 64}},
	{{16, 8}, {32, 8}, {32, 16}, {64, 32}},
	{{8, 16}, {8, 32}, {16, 32}, {32, 64}},
}

func (m *Machine) objLine(line int, bitmap bool) {
	w := &m.line
	for x := range w.obj {
		w.obj[x] = none
		w.prio[x] = 4
	}
	clear(w.semi[:])
	clear(w.mos[:])
	clear(w.win[:])
	cnt := m.reg(rDISPCNT)
	time := 1210 // the clocks there are to draw objects in
	if cnt&0x20 != 0 {
		time = 954
	}
	oneD := cnt&0x40 != 0
	mosV := int(m.reg(rMOSAIC)>>12&15) + 1
	for n := 0; n < 128 && time > 0; n++ {
		a0, a1, a2 := le.Uint16(m.OAM[n*8:]), le.Uint16(m.OAM[n*8+2:]), le.Uint16(m.OAM[n*8+4:])
		affine := a0&0x100 != 0
		if !affine && a0&0x200 != 0 || a0>>14 == 3 {
			continue
		}
		kind := a0 >> 10 & 3
		if kind == 3 {
			continue
		}
		size := objSizes[a0>>14][a1>>14]
		ow, oh := size[0], size[1]
		bw, bh := ow, oh
		if affine && a0&0x200 != 0 {
			bw, bh = 2*ow, 2*oh
		}
		top := int(a0 & 0xFF)
		if top+bh > 256 {
			top -= 256
		}
		if line < top || line >= top+bh {
			continue
		}
		left := int(a1 & 0x1FF)
		if left >= Width {
			left -= 512
		}
		if affine {
			time -= 10 + 2*bw
		} else {
			time -= bw
		}
		if left+bw <= 0 {
			continue
		}
		tile := int(a2 & 0x3FF)
		if bitmap && tile < 512 {
			continue
		}
		mos := a0&0x1000 != 0
		row := line - top
		if mos {
			if row = line - line%mosV - top; row < 0 {
				row = 0
			}
		}
		prio := uint8(a2 >> 10 & 3)
		deep := a0&0x2000 != 0
		pal := 256
		if !deep {
			pal += int(a2>>12) * 16
		}
		stride := 32 // tiles from one row of them to the next
		if oneD {
			stride = ow >> 3
			if deep {
				stride *= 2
			}
		} else if deep {
			tile &^= 1
		}
		var pa, pb, pc, pd int
		var fx, fy int
		if affine {
			g := int(a1>>9&31) * 32
			pa = int(int16(le.Uint16(m.OAM[g+6:])))
			pb = int(int16(le.Uint16(m.OAM[g+14:])))
			pc = int(int16(le.Uint16(m.OAM[g+22:])))
			pd = int(int16(le.Uint16(m.OAM[g+30:])))
			fx = pa*(-bw/2) + pb*(row-bh/2) + ow<<7
			fy = pc*(-bw/2) + pd*(row-bh/2) + oh<<7
		} else if a1&0x2000 != 0 {
			row = oh - 1 - row
		}
		for i := 0; i < bw; i++ {
			x := left + i
			var tx, ty int
			if affine {
				tx, ty = fx>>8, fy>>8
				fx += pa
				fy += pc
				if x < 0 || x >= Width || uint(tx) >= uint(ow) || uint(ty) >= uint(oh) {
					continue
				}
			} else {
				if x < 0 || x >= Width {
					continue
				}
				tx, ty = i, row
				if a1&0x1000 != 0 {
					tx = ow - 1 - i
				}
			}
			var v int
			if deep {
				t := (tile + ty>>3*stride + tx>>3*2) & 0x3FF
				if t == 0x3FF { // its second half would lie past the end
					continue
				}
				v = int(m.VRAM[0x10000+t*32+ty&7*8+tx&7])
			} else {
				t := (tile + ty>>3*stride + tx>>3) & 0x3FF
				v = int(m.VRAM[0x10000+t*32+ty&7*4+tx&7>>1]) >> (tx & 1 * 4) & 15
			}
			if kind == 2 {
				if v != 0 {
					w.win[x] = true
				}
				continue
			}
			if w.obj[x] != none && prio >= w.prio[x] {
				continue
			}
			if v != 0 {
				w.obj[x] = m.color(pal + v)
				w.prio[x] = prio
				w.semi[x] = kind == 1
				w.mos[x] = mos
			} else if w.obj[x] != none {
				w.prio[x] = prio // even a clear pixel moves the one there forward
				w.mos[x] = mos
			}
		}
	}
	if h := int(m.reg(rMOSAIC)>>8&15) + 1; h > 1 {
		for x := range w.obj {
			if from := x - x%h; w.mos[x] && w.mos[from] {
				w.obj[x], w.prio[x], w.semi[x] = w.obj[from], w.prio[from], w.semi[from]
			}
		}
	}
}

// windowLine works out which layers show at each place.
func (m *Machine) windowLine(cnt uint16, objs bool) {
	w := &m.line
	in, out := m.reg(rWININ), m.reg(rWINOUT)
	for x := range w.on {
		w.on[x] = uint8(out & 0x3F)
	}
	if cnt&0x8000 != 0 && objs {
		v := uint8(out >> 8 & 0x3F)
		for x, is := range w.win {
			if is {
				w.on[x] = v
			}
		}
	}
	for n := 1; n >= 0; n-- {
		if cnt&(0x2000<<n) == 0 || !m.PPU.Win[n] {
			continue
		}
		h := m.reg(rWIN0H + n*2)
		l, r := int(h>>8), int(h&0xFF)
		v := uint8(in >> (8 * n) & 0x3F)
		if l > r { // open at the end of a line, it still is as the next begins
			for x := 0; x < min(r, Width); x++ {
				w.on[x] = v
			}
			r = Width
		}
		for x := l; x < min(r, Width); x++ {
			w.on[x] = v
		}
	}
}

// mix puts the layers together.
func (m *Machine) mix(out []uint16, on uint16, objs, windows bool) {
	w := &m.line
	var order [4]int // the backgrounds, front to back
	var prios [4]uint8
	n := 0
	for p := uint16(0); p < 4; p++ {
		for b := 0; b < 4; b++ {
			if on>>b&1 != 0 && m.reg(rBG0CNT+b*2)&3 == p {
				order[n], prios[n] = b, uint8(p)
				n++
			}
		}
	}
	back := m.color(0)
	bld := m.reg(rBLDCNT)
	effect := bld >> 6 & 3
	ab := m.reg(rBLDALPHA)
	eva, evb := min(int(ab&31), 16), min(int(ab>>8&31), 16)
	evy := min(int(m.reg(rBLDY)&31), 16)
	anySemi := objs
	for x := range out {
		let := uint8(0x3F)
		if windows {
			let = w.on[x]
		}
		obj, op := uint16(none), uint8(4)
		if objs && let&0x10 != 0 {
			obj, op = w.obj[x], w.prio[x]
		}
		top, below := back, uint16(none)
		tl, bl := 5, 5
		found := false
		need2 := effect == 1 && let&0x20 != 0 || anySemi && obj != none && w.semi[x]
		for i := 0; i < n; i++ {
			if obj != none && op <= prios[i] {
				if !found {
					top, tl, found = obj, 4, true
					if !need2 {
						break
					}
				} else {
					below, bl = obj, 4
					break
				}
				obj = none
			}
			b := order[i]
			c := w.bg[b][x]
			if c == none || let>>b&1 == 0 {
				continue
			}
			if !found {
				top, tl, found = c, b, true
				if !need2 {
					break
				}
				continue
			}
			below, bl = c, b
			break
		}
		if obj != none && below == none && !(found && !need2) {
			if !found {
				top, tl, found = obj, 4, true
			} else {
				below, bl = obj, 4
			}
		}
		if found && below == none {
			below, bl = back, 5
		}
		first := bld>>tl&1 != 0
		semi := tl == 4 && w.semi[x]
		switch {
		case semi && bld>>(8+bl)&1 != 0:
			top = blend(top, below, eva, evb)
		case !first || let&0x20 == 0:
		case effect == 1 && found && bld>>(8+bl)&1 != 0:
			top = blend(top, below, eva, evb)
		case effect == 2:
			top = blend(top, 0x7FFF, 16-evy, evy)
		case effect == 3:
			top = blend(top, 0, 16-evy, 0)
		}
		out[x] = top
	}
}

func blend(a, b uint16, ea, eb int) uint16 {
	r := min((int(a&31)*ea+int(b&31)*eb)>>4, 31)
	g := min((int(a>>5&31)*ea+int(b>>5&31)*eb)>>4, 31)
	l := min((int(a>>10&31)*ea+int(b>>10&31)*eb)>>4, 31)
	return uint16(r | g<<5 | l<<10)
}

// Screen is the last whole picture as RGBA.
func (m *Machine) Screen(dst []byte) ([]byte, int, int) {
	if len(dst) != Width*Height*4 {
		dst = make([]byte, Width*Height*4)
	}
	for i, c := range m.Picture {
		r, g, b := byte(c&31), byte(c>>5&31), byte(c>>10&31)
		o := dst[i*4 : i*4+4 : i*4+4]
		o[0], o[1], o[2], o[3] = r<<3|r>>2, g<<3|g>>2, b<<3|b>>2, 255
	}
	return dst, Width, Height
}
