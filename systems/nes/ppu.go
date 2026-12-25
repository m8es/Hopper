package nes

import (
	"encoding/binary"
	"math/bits"
)

// PPU is the 2C02 picture processor. It draws up to the CPU's time
// whenever the CPU or the cartridge changes something it uses, so a
// change in the middle of a line shows from that dot on.
type PPU struct {
	Ctrl, Mask, Status byte
	OAMAddr            byte
	OAM                [256]byte
	NT                 [4][0x400]byte // the console's 2 KB (and a cartridge's other 2 KB for four-screen)
	Pal                [32]byte

	v, t uint16 // the "loopy" VRAM address and its temporary
	x    byte   // fine X scroll
	w    bool   // second write of $2005/$2006
	buf  byte   // $2007's read buffer
	bus  byte   // the last value on the PPU's data bus (open bus)

	time      uint64 // dots run since power-on
	line, dot int    // the next dot to run: 0-261 (241: vertical blank starts, 261: before the picture), 0-340
	odd       bool   // an odd frame, a dot shorter while drawing
	noVBL     bool   // $2002 was read just as the vertical blank came: it is missed
	nmi       bool   // an NMI for the CPU to take
	done      bool   // a picture is finished
	wait      int    // dots until something the CPU can feel

	bg      [34*8 + 8]byte // the line's background: colours by tile, two fetched ahead
	spr     [256]byte      // the line's sprites (sprColour and so on; 0: none)
	anySpr  bool
	zeroSpr bool   // sprite 0 is among them
	bigSlot int8   // the first of the next line's sprites from pattern table 1 (8 x 16), or -1
	a12     bool   // address line 12, as MMC3 sees it
	a12Low  uint64 // when it went low

	Blind bool `state:"-"` // draw nothing (for running ahead fast); sprite 0 still hits

	Frame [256 * 240]byte `state:"-"` // palette indices (6 bits)
	Emph  [240]byte       `state:"-"` // each line's emphasis (the mask's bits 5-7)
}

// what a sprite's pixel in spr holds, over its colour (16-31)
const (
	sprBehind = 0x20
	sprZero   = 0x40
)

// rendering reports whether the background or sprites are on.
func (p *PPU) rendering() bool { return p.Mask&0x18 != 0 }

func (m *Machine) ppuRead(a uint16) byte {
	a &= 0x3FFF
	switch {
	case a < 0x2000:
		return m.Board.readCHR(a)
	case a < 0x3F00:
		if m.Board.Number == 5 {
			v, page, ok := m.Board.ntRead(a)
			if ok {
				return v
			}
			return m.PPU.NT[page][a&0x3FF]
		}
		if v, ok := m.Board.ntROM(a); ok {
			return v
		}
		return m.PPU.NT[m.Board.ntPage(a)][a&0x3FF]
	default:
		return m.PPU.Pal[palIndex(a)]
	}
}

func (m *Machine) ppuWrite(a uint16, v byte) {
	a &= 0x3FFF
	switch {
	case a < 0x2000:
		m.Board.writeCHR(a, v)
	case a < 0x3F00:
		if m.Board.Number == 5 {
			if _, page, ok := m.Board.ntRead(a); !ok {
				m.PPU.NT[page][a&0x3FF] = v
			} else if m.Board.m5[0x05]>>(int(a>>10&3)*2)&3 == 2 && m.Board.m5[0x04] <= 1 {
				m.Board.exram[a&0x3FF] = v
			}
			return
		}
		m.PPU.NT[m.Board.ntPage(a)][a&0x3FF] = v
	default:
		m.PPU.Pal[palIndex(a)] = v & 0x3F
	}
}

// palReset fills the palette with black, as it is not cleared by the console.
func (p *PPU) palReset() {
	for i := range p.Pal {
		p.Pal[i] = 0x0F
	}
	p.line = 0
}

func palIndex(a uint16) int {
	i := int(a & 0x1F)
	if i&0x13 == 0x10 { // $3F10/14/18/1C are $3F00/04/08/0C
		i &^= 0x10
	}
	return i
}

// ppuReadReg reads $2000-$2007.
func (m *Machine) ppuReadReg(r uint16) byte {
	p := &m.PPU
	m.syncPPU()
	switch r & 7 {
	case 2:
		if p.line == 241 {
			switch p.dot {
			case 1: // a dot before the blank: it is not seen, and does not come
				p.noVBL = true
			case 2, 3:
				p.nmi = false
			}
		}
		v := p.Status&0xE0 | p.bus&0x1F
		p.Status &^= 0x80
		p.w = false
		p.bus = v
		return v
	case 4:
		p.bus = p.OAM[p.OAMAddr]
		if p.rendering() && p.line < 240 && p.dot > 0 && p.dot <= 64 {
			p.bus = 0xFF // being cleared for the next line's sprites
		}
	case 7:
		a := p.v & 0x3FFF
		if a >= 0x3F00 {
			p.buf = m.ppuRead(a - 0x1000) // the buffer gets the nametable underneath
			v := m.ppuRead(a)
			if p.Mask&1 != 0 {
				v &= 0x30
			}
			p.bus = v | p.bus&0xC0
		} else {
			p.bus = p.buf
			p.buf = m.ppuRead(a)
		}
		m.afterData()
	}
	return p.bus
}

// afterData moves v on after $2007 was used.
func (m *Machine) afterData() {
	p := &m.PPU
	if p.rendering() && (p.line < 240 || p.line == 261) {
		p.incX()
		p.incY()
		return
	}
	p.incV()
	m.addr12(p.v&0x1000 != 0)
}

// writeOAM is a write to $2004, or a byte of a sprite DMA.
func (p *PPU) writeOAM(v byte) {
	if p.OAMAddr&3 == 2 {
		v &= 0xE3 // the chip lacks these bits
	}
	p.OAM[p.OAMAddr] = v
	p.OAMAddr++
}

func (p *PPU) incV() {
	if p.Ctrl&4 != 0 {
		p.v += 32
	} else {
		p.v++
	}
	p.v &= 0x7FFF
}

// ppuWriteReg writes $2000-$2007.
func (m *Machine) ppuWriteReg(r uint16, v byte) {
	p := &m.PPU
	m.syncPPU()
	p.bus = v
	switch r & 7 {
	case 0:
		was := p.Ctrl
		p.Ctrl = v
		p.t = p.t&^0x0C00 | uint16(v&3)<<10
		if v&0x80 == 0 {
			p.nmi = false
		} else if was&0x80 == 0 && p.Status&0x80 != 0 {
			m.CPU.NMILate = true
		}
	case 1:
		p.Mask = v
	case 3:
		p.OAMAddr = v
	case 4:
		p.writeOAM(v)
	case 5:
		if !p.w {
			p.t = p.t&^0x001F | uint16(v>>3)
			p.x = v & 7
		} else {
			p.t = p.t&^0x73E0 | uint16(v&7)<<12 | uint16(v>>3)<<5
		}
		p.w = !p.w
	case 6:
		if !p.w {
			p.t = p.t&0x00FF | uint16(v&0x3F)<<8
		} else {
			p.t = p.t&0xFF00 | uint16(v)
			m.ppuRun(p.time + addrDelay) // it takes the PPU a moment
			p.v = p.t
			if !p.rendering() || (p.line >= 240 && p.line < 261) {
				m.addr12(p.v&0x1000 != 0)
			}
		}
		p.w = !p.w
	case 7:
		m.ppuWrite(p.v, v)
		m.afterData()
	}
}

// addrDelay is the dots from the second write of $2006 to its effect.
const addrDelay = 3

// addr12 is the PPU's address line 12 going to a level: MMC3 counts its
// rises, but only after it has been low for a while.
func (m *Machine) addr12(high bool) {
	p := &m.PPU
	if high && !p.a12 && p.time-p.a12Low > 9 {
		m.Board.Scanline()
		m.setIRQ()
	}
	if !high && p.a12 {
		p.a12Low = p.time
	}
	p.a12 = high
}

// incY moves v down a line (the PPU does this at dot 256).
func (p *PPU) incY() {
	if p.v&0x7000 != 0x7000 {
		p.v += 0x1000
		return
	}
	p.v &^= 0x7000
	y := p.v >> 5 & 31
	switch y {
	case 29:
		y = 0
		p.v ^= 0x0800
	case 31:
		y = 0
	default:
		y++
	}
	p.v = p.v&^0x03E0 | y<<5
}

func (p *PPU) copyX() { p.v = p.v&^0x041F | p.t&0x041F }
func (p *PPU) copyY() { p.v = p.v&^0x7BE0 | p.t&0x7BE0 }

func (p *PPU) incX() {
	if p.v&0x1F == 31 {
		p.v = p.v&^0x1F ^ 0x0400
	} else {
		p.v++
	}
}

// until is the CPU-bound time (in dots) of the next thing the PPU does
// that the CPU can feel by itself: the vertical blank, or a line's step
// for a cartridge that counts lines.
func (p *PPU) until() uint64 { return p.time + uint64(p.wait) }

// ppuRun runs the PPU up to a time in dots.
func (m *Machine) ppuRun(to uint64) {
	p := &m.PPU
	for p.time < to {
		n := int(min(to-p.time, 341))
		was := p.dot
		end := min(p.dot+n, dotsPerLine)
		switch {
		case p.line < 240 && end-was == dotsPerLine && p.Blind && m.blindLine():
		case p.line < 240:
			m.drawDots(end)
		case p.line == 241:
			if p.dot <= 1 && end > 1 {
				if !p.noVBL {
					p.Status |= 0x80
					p.nmi = p.Ctrl&0x80 != 0
				}
				p.noVBL = false
			}
		case p.line == 261:
			if p.dot <= 1 && end > 1 {
				p.Status &^= 0xE0
				p.nmi = false
			}
			m.drawDots(end)
			if p.odd && p.rendering() && p.dot < 340 && end >= 340 {
				end = dotsPerLine // the short frame's missing dot
				p.time--
			}
		}
		p.time += uint64(end - was)
		p.dot = end
		if end == dotsPerLine {
			p.dot = 0
			p.line++
			switch p.line {
			case 241:
				p.done = true
				m.Board.mmc5Frame()
			case linesPerFrame:
				p.line = 0
				p.odd = !p.odd
			}
		}
	}
	p.plan(m.Board)
}

// blindLine runs a whole line of the picture that nobody sees at once, if
// nothing can come of it but what it leaves behind: false says that it has
// to go dot by dot, for sprite 0 or a cartridge that watches the PPU.
func (m *Machine) blindLine() bool {
	p, b := &m.PPU, m.Board
	if b.countsLines() || b.Number == 5 || b.Number == 9 || b.Number == 10 {
		return false
	}
	if !p.rendering() {
		if p.zeroSpr {
			return false
		}
		p.anySpr = false
		return true
	}
	h := 8
	if p.Ctrl&0x20 != 0 {
		h = 16
	}
	if p.Status&0x40 == 0 && (p.zeroSpr || uint(p.line-int(p.OAM[0])) < uint(h)) {
		return false
	}
	if p.Status&0x20 == 0 {
		n := 0
		for i := 0; i < 256; i += 4 {
			if uint(p.line-int(p.OAM[i])) < uint(h) {
				n++
			}
		}
		if n > 8 {
			p.Status |= 0x20
		}
	}
	p.anySpr, p.zeroSpr = false, false
	p.OAMAddr = 0
	p.incY() // as far down as it would be after the line's tiles,
	p.copyX()
	p.incX() // and the first two of the next line
	p.incX()
	return true
}

// plan works out how long the PPU can be left alone.
func (p *PPU) plan(b *Board) {
	rest := func(line, dot int) int { return (line-p.line)*dotsPerLine + dot - p.dot }
	switch {
	case p.line == 240 || p.line == 241 && p.dot < 2:
		if p.line == 240 {
			p.wait = rest(241, 0)
		} else {
			p.wait = rest(241, 2)
		}
	case p.line > 240 && p.line < 261:
		p.wait = rest(261, 2)
	case p.line == 261 && p.dot < 2:
		p.wait = rest(261, 2)
	case b.countsLines():
		// after the sprites are chosen, and after either rise of address
		// line 12; MMC5 counts at the start of a line
		p.wait = dotsPerLine - p.dot + 2
		for _, d := range [...]int{2, 258, 261, 325} {
			if p.dot < d {
				p.wait = d - p.dot
				break
			}
		}
		if p.dot >= 261 && p.dot < 320 {
			p.wait = 1
		}
	default:
		p.wait = rest(240, 340)
		if p.line == 261 {
			p.wait = 240 * dotsPerLine
		}
	}
}

// drawDots runs the dots of a picture line, or of the one before the
// picture, up to (not including) end.
func (m *Machine) drawDots(end int) {
	p := &m.PPU
	on := p.rendering()
	pre := p.line == 261
	d := p.dot
	if d == 0 && end > 0 {
		d = 1
	}
	if d == 1 && end > 1 && on && !pre {
		m.Board.mmc5Line(p.line)
		m.setIRQ()
	}
	for d < end {
		switch {
		case d <= 256:
			e := min((d-1)&^7+9, end) // to the end of the tile
			if !pre {
				p.pixels(d-1, e-1)
			}
			if e&7 == 1 {
				if on {
					m.fetchTile((e-1)>>3 + 1)
					p.incX()
					if e == 257 {
						p.incY()
					}
				} else {
					clear(p.bg[(e-1)&^7+8 : (e-1)&^7+16])
				}
			}
			d = e
		case d == 257:
			p.anySpr, p.zeroSpr = false, false
			if on {
				p.OAMAddr = 0
				p.copyX()
				if pre {
					clear(p.spr[:])
					p.bigSlot = -1
					if p.Ctrl&0x28 != 0 {
						p.bigSlot = 0
					}
				} else {
					m.nextSprites(p.line)
				}
			}
			d++
		case d < 321:
			if on {
				if p.bigSlot >= 0 && p.Ctrl&0x10 == 0 && d <= 260+8*int(p.bigSlot) && end > 260+8*int(p.bigSlot) {
					m.countLine()
				}
				if pre && (d <= 280 && end > 280 || d <= 304 && end > 304) {
					p.copyY()
				}
			}
			d = min(end, 321)
		case d <= 336:
			if on && p.Ctrl&0x10 != 0 && p.Ctrl&0x28 != 0x08 && d <= 324 && end > 324 {
				m.countLine()
			}
			e := min((d-1)&^7+9, end)
			if e&7 == 1 {
				i := (e-321)>>3 - 1
				if on {
					m.fetchTile(i)
					p.incX()
				} else {
					clear(p.bg[i*8 : i*8+8])
				}
			}
			d = e
		default:
			d = end
		}
	}
}

// countLine is the rise of address line 12 that cartridges count lines by.
func (m *Machine) countLine() {
	m.Board.Scanline()
	m.PPU.a12, m.PPU.a12Low = false, m.PPU.time
	m.setIRQ()
}

// fetchTile fetches the background tile v points at into place i of the line.
func (m *Machine) fetchTile(i int) {
	p := &m.PPU
	if p.Blind && !(p.zeroSpr && p.Status&0x40 == 0) && m.Board.Number != 9 && m.Board.Number != 10 {
		return
	}
	v := p.v
	nt := m.ppuRead(0x2000 | v&0x0FFF)
	at := m.ppuRead(0x23C0 | v&0x0C00 | v>>4&0x38 | v>>2&7)
	pal := (at >> (v>>4&4 | v&2) & 3) << 2
	a := uint16(p.Ctrl&0x10)<<8 | uint16(nt)<<4 | v>>12&7
	var lo, hi byte
	if m.Board.Number == 5 && m.Board.m5[0x04]&3 == 1 {
		// every tile has its own bank and palette
		ex := m.Board.exram[v&0x3FF]
		pal = ex >> 6 << 2
		o := (int(ex&0x3F)|int(m.Board.m5[0x30]&3)<<6)<<12 | int(a&0xFFF)
		o %= len(m.Board.CHR)
		lo, hi = m.Board.CHR[o], m.Board.CHR[(o+8)%len(m.Board.CHR)]
	} else {
		lo, hi = m.ppuRead(a), m.ppuRead(a+8)
	}
	*(*[8]byte)(p.bg[i*8:]) = tileRow(lo, hi, pal)
}

// tileRow is a tile's eight colours from its two bit planes, 0 where it is
// clear and with the palette's number elsewhere.
func tileRow(lo, hi, pal byte) (out [8]byte) {
	w := spread[lo] | spread[hi]<<1
	some := (w | w>>1) & 0x0101010101010101
	binary.LittleEndian.PutUint64(out[:], w|some*uint64(pal))
	return
}

// spread is a byte with each bit in a byte of its own, the top one first.
var spread [256]uint64

func init() {
	for i := range spread {
		for b := 0; b < 8; b++ {
			spread[i] |= uint64(i>>(7-b)&1) << (8 * b)
		}
	}
}

// nextSprites finds the first eight sprites on the line after y and
// fetches their pixels.
func (m *Machine) nextSprites(y int) {
	p := &m.PPU
	h := 8
	if p.Ctrl&0x20 != 0 {
		h = 16
	}
	p.bigSlot = -1
	if h == 8 && p.Ctrl&8 != 0 {
		p.bigSlot = 0
	}
	m.Board.BigSpr = h == 16
	m.Board.SprFetch = true
	n := 0
	for i := 0; i < 64; i++ {
		r := y - int(p.OAM[i*4])
		if r < 0 || r >= h {
			continue
		}
		if n == 8 {
			p.Status |= 0x20
			break
		}
		slot := n
		n++
		if n == 1 {
			clear(p.spr[:])
			p.anySpr = true
		}
		idx, attr, sx := p.OAM[i*4+1], p.OAM[i*4+2], int(p.OAM[i*4+3])
		if attr&0x80 != 0 {
			r = h - 1 - r
		}
		var a uint16
		if h == 8 {
			a = uint16(p.Ctrl&8)<<9 | uint16(idx)<<4 | uint16(r)
		} else {
			a = uint16(idx&1)<<12 | uint16(idx&0xFE)<<4 | uint16(r&7) | uint16(r&8)<<1
			if idx&1 != 0 && p.bigSlot < 0 {
				p.bigSlot = int8(slot)
			}
		}
		lo, hi := m.ppuRead(a), m.ppuRead(a+8)
		if attr&0x40 != 0 {
			lo, hi = bits.Reverse8(lo), bits.Reverse8(hi)
		}
		for b := 0; b < 8 && sx+b < 256; b++ {
			c := lo>>(7-b)&1 | hi>>(7-b)&1<<1
			if c == 0 || p.spr[sx+b] != 0 {
				continue
			}
			c |= 16 | attr&3<<2 | attr&0x20
			if i == 0 {
				c |= sprZero
				p.zeroSpr = true
			}
			p.spr[sx+b] = c
		}
	}
	if h == 16 && p.bigSlot < 0 && n < 8 {
		p.bigSlot = int8(n) // the places left over fetch tile $FF
	}
	m.Board.SprFetch = false
}

// pixels draws x0 up to (not including) x1 of the line.
func (p *PPU) pixels(x0, x1 int) {
	if x0 >= x1 {
		return
	}
	sprites := p.anySpr && p.Mask&0x10 != 0
	if p.Blind && !(sprites && p.zeroSpr && p.Status&0x40 == 0) {
		return
	}
	row := p.Frame[p.line*256 : p.line*256+256]
	p.Emph[p.line] = p.Mask & 0xE0
	grey := byte(0x3F)
	if p.Mask&1 != 0 {
		grey = 0x30
	}
	if !p.rendering() {
		c := p.Pal[0]
		if p.v&0x3F00 == 0x3F00 { // v in the palette: that colour shows
			c = p.Pal[palIndex(p.v)]
		}
		for i := range row[x0:x1] {
			row[x0+i] = c & grey
		}
		return
	}
	back := p.bg[int(p.x):]
	for x := x0; x < x1; x++ {
		b := byte(0)
		if p.Mask&8 != 0 && (x >= 8 || p.Mask&2 != 0) {
			b = back[x]
		}
		if sprites {
			if s := p.spr[x]; s != 0 && (x >= 8 || p.Mask&4 != 0) {
				if b == 0 {
					b = s & 0x1F
				} else {
					if s&sprZero != 0 && x != 255 {
						p.Status |= 0x40
					}
					if s&sprBehind == 0 {
						b = s & 0x1F
					}
				}
			}
		}
		row[x] = p.Pal[b] & grey
	}
}
