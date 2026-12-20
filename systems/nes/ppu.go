package nes

// PPU is the 2C02 picture processor, drawn a scanline at a time: each
// visible line is drawn from the registers as they stand at its start
// (writes during a line show from the next one), with sprite 0's hit
// flag raised at the CPU cycle its pixel is reached.
type PPU struct {
	Ctrl, Mask, Status byte
	OAMAddr            byte
	OAM                [256]byte
	NT                 [4][0x400]byte // the console's 2 KB (and a cartridge's other 2 KB for four-screen)
	Pal                [32]byte

	v, t   uint16 // the "loopy" VRAM address and its temporary
	x      byte   // fine X scroll
	w      bool   // second write of $2005/$2006
	buf    byte   // $2007's read buffer
	bus    byte   // the last value on the PPU's data bus (open bus)
	hitAt  uint64 // CPU cycle at which sprite 0's hit shows (0: none this frame)
	nmiOut bool   // NMI line

	Frame [256 * 240]byte // palette indices (6 bits) with emphasis in bits 6-8 dropped
}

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

func palIndex(a uint16) int {
	i := int(a & 0x1F)
	if i&0x13 == 0x10 { // $3F10/14/18/1C are $3F00/04/08/0C
		i &^= 0x10
	}
	return i
}

// readReg reads $2000-$2007.
func (m *Machine) ppuReadReg(r uint16) byte {
	p := &m.PPU
	switch r & 7 {
	case 2:
		if p.hitAt != 0 && m.CPU.Cycles >= p.hitAt {
			p.Status |= 0x40
		}
		v := p.Status&0xE0 | p.bus&0x1F
		p.Status &^= 0x80
		p.w = false
		p.bus = v
		return v
	case 4:
		p.bus = p.OAM[p.OAMAddr]
	case 7:
		a := p.v & 0x3FFF
		if a >= 0x3F00 {
			p.buf = m.ppuRead(a - 0x1000) // the buffer gets the nametable underneath
			p.bus = m.ppuRead(a) | p.bus&0xC0
		} else {
			p.bus = p.buf
			p.buf = m.ppuRead(a)
		}
		p.incV()
	}
	return p.bus
}

func (p *PPU) incV() {
	if p.Ctrl&4 != 0 {
		p.v += 32
	} else {
		p.v++
	}
	p.v &= 0x7FFF
}

// writeReg writes $2000-$2007.
func (m *Machine) ppuWriteReg(r uint16, v byte) {
	p := &m.PPU
	p.bus = v
	switch r & 7 {
	case 0:
		was := p.Ctrl
		p.Ctrl = v
		p.t = p.t&^0x0C00 | uint16(v&3)<<10
		if v&0x80 != 0 && was&0x80 == 0 && p.Status&0x80 != 0 {
			m.CPU.NMIPending = true
		}
	case 1:
		p.Mask = v
	case 3:
		p.OAMAddr = v
	case 4:
		p.OAM[p.OAMAddr] = v
		p.OAMAddr++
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
			p.v = p.t
		}
		p.w = !p.w
	case 7:
		m.ppuWrite(p.v, v)
		p.incV()
	}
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

// renderLine draws scanline y into Frame and works out sprite 0's hit;
// lineStart is the CPU cycle the line began at.
func (m *Machine) renderLine(y int, lineStart uint64) {
	p := &m.PPU
	row := p.Frame[y*256 : y*256+256]
	var bg [256 + 16]byte // background colour indices (0: transparent), with 2 bits of palette
	if !p.rendering() {
		c := p.Pal[0]
		if p.v&0x3F00 == 0x3F00 { // rendering off and v in the palette: it shows
			c = p.Pal[palIndex(p.v)]
		}
		for i := range row {
			row[i] = c
		}
		return
	}
	m.Board.BigSpr = p.Ctrl&0x20 != 0
	m.Board.mmc5Line(y)
	if p.Mask&8 != 0 {
		v := p.v
		fineY := v >> 12 & 7
		table := uint16(p.Ctrl&0x10) << 8
		for tile := 0; tile < 33; tile++ {
			nt := m.ppuRead(0x2000 | v&0x0FFF)
			at := m.ppuRead(0x23C0 | v&0x0C00 | v>>4&0x38 | v>>2&7)
			shift := (v>>4)&4 | v&2
			pal := (at >> shift & 3) << 2
			a := table | uint16(nt)<<4 | fineY
			lo, hi := m.ppuRead(a), m.ppuRead(a+8)
			for b := 0; b < 8; b++ {
				c := (lo>>(7-b))&1 | (hi>>(7-b))&1<<1
				if c != 0 {
					c |= pal
				}
				bg[tile*8+b] = c
			}
			// next tile across, into the next nametable at the edge
			if v&0x1F == 31 {
				v &^= 0x1F
				v ^= 0x0400
			} else {
				v++
			}
		}
	}
	bgAt := func(x int) byte {
		if p.Mask&8 == 0 || (x < 8 && p.Mask&2 == 0) {
			return 0
		}
		return bg[x+int(p.x)]
	}

	// sprites on this line: the first 8 in OAM order
	var spr [256]byte   // colour index + 16 (0: none)
	var front [256]bool // in front of the background
	var zero [256]bool  // sprite 0's pixels
	if p.Mask&0x10 != 0 {
		m.Board.SprFetch = true
		defer func() { m.Board.SprFetch = false }()
		h := 8
		if p.Ctrl&0x20 != 0 {
			h = 16
		}
		n := 0
		for i := 0; i < 64; i++ {
			sy := int(p.OAM[i*4]) + 1
			r := y - sy
			if r < 0 || r >= h {
				continue
			}
			if n == 8 {
				p.Status |= 0x20 // overflow
				break
			}
			n++
			idx, attr, sx := p.OAM[i*4+1], p.OAM[i*4+2], int(p.OAM[i*4+3])
			if attr&0x80 != 0 {
				r = h - 1 - r
			}
			var a uint16
			if h == 8 {
				a = uint16(p.Ctrl&8)<<9 | uint16(idx)<<4 | uint16(r)
			} else {
				a = uint16(idx&1)<<12 | uint16(idx&0xFE)<<4 | uint16(r&7)
				if r >= 8 {
					a += 16
				}
			}
			lo, hi := m.ppuRead(a), m.ppuRead(a+8)
			for b := 0; b < 8; b++ {
				x := sx + b
				if x > 255 {
					break
				}
				bit := 7 - b
				if attr&0x40 != 0 {
					bit = b
				}
				c := (lo>>bit)&1 | (hi>>bit)&1<<1
				if c == 0 || spr[x] != 0 || (x < 8 && p.Mask&4 == 0) {
					continue
				}
				spr[x] = 16 | (attr&3)<<2 | c
				front[x] = attr&0x20 == 0
				zero[x] = i == 0
			}
		}
	}
	hit := -1
	for x := 0; x < 256; x++ {
		b := bgAt(x)
		s := spr[x]
		c := b
		if s != 0 {
			if zero[x] && b != 0 && x != 255 && hit < 0 && p.Status&0x40 == 0 {
				hit = x
			}
			if b == 0 || front[x] {
				c = s
			}
		}
		if c&3 == 0 {
			c = 0
		}
		row[x] = p.Pal[c&0x1F]
	}
	if hit >= 0 && p.hitAt == 0 {
		p.hitAt = lineStart + uint64(hit+2)/3
	}
}
