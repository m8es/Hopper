package snes

// PPU is the SNES's two picture chips (5C77 and 5C78), drawn a line at a
// time from the registers as they stand at the line's start (HDMA writes
// for a line land before it is drawn).
type PPU struct {
	VRAM  [0x8000]uint16
	CGRAM [256]uint16
	OAM   [544]byte

	inidisp, obsel, bgmode, mosaic byte
	bgsc                           [4]byte
	bgnba                          [2]byte
	hofs, vofs                     [4]uint16
	ofsLatch, hofsLatch            byte
	m7hofs, m7vofs                 int16
	m7                             [6]int16 // A B C D X Y
	m7Latch                        byte
	m7sel                          byte
	vmain                          byte
	vaddr                          uint16
	vbuf                           uint16 // VRAM read prefetch
	cgaddr                         uint16 // byte address 0-511
	cgLatch                        byte
	oamaddr, oamReload             uint16 // byte address
	oamLatch                       byte
	oamPrio                        bool
	w12sel, w34sel, wobjsel        byte
	wh                             [4]byte
	wbglog, wobjlog                byte
	tm, ts, tmw, tsw               byte
	cgwsel, cgadsub                byte
	fixed                          uint16 // fixed colour (BGR555)
	setini                         byte

	hLatch, vLatch byte // which half of $213C/$213D comes next
	latchH, latchV uint16
	counterLatched bool
	mpy            int32
	mdr2           byte // PPU2's bus: the last value read from $213B-$213F
	obsRange       bool // STAT77 flags
	obsTime        bool

	Frame [512 * 239]uint32 // RGBA (0xAABBGGRR) as drawn, in half-pixels
}

// --- registers ---

func (p *PPU) vramStep() uint16 {
	return [4]uint16{1, 32, 128, 128}[p.vmain&3]
}

// vramAddr applies VMAIN's address remapping.
func (p *PPU) vramAddr() uint16 {
	a := p.vaddr
	switch p.vmain >> 2 & 3 {
	case 1:
		a = a&0xFF00 | a<<3&0xF8 | a>>5&7
	case 2:
		a = a&0xFE00 | a<<3&0x1F8 | a>>6&7
	case 3:
		a = a&0xFC00 | a<<3&0x3F8 | a>>7&7
	}
	return a & 0x7FFF
}

func (p *PPU) write(r byte, v byte) {
	switch r {
	case 0x00:
		p.inidisp = v
	case 0x01:
		p.obsel = v
	case 0x02:
		p.oamReload = p.oamReload&0x200 | uint16(v)<<1 // what was written last, not where it has got to
		p.oamaddr = p.oamReload
	case 0x03:
		p.oamReload = p.oamReload&0x1FE | uint16(v&1)<<9
		p.oamPrio = v&0x80 != 0
		p.oamaddr = p.oamReload
	case 0x04:
		a := oamAt(p.oamaddr)
		if a >= 512 {
			p.OAM[a] = v
		} else if a&1 == 0 {
			p.oamLatch = v
		} else {
			p.OAM[a-1], p.OAM[a] = p.oamLatch, v
		}
		p.oamaddr = (p.oamaddr + 1) & 0x3FF
	case 0x05:
		p.bgmode = v
	case 0x06:
		p.mosaic = v
	case 0x07, 0x08, 0x09, 0x0A:
		p.bgsc[r-7] = v
	case 0x0B, 0x0C:
		p.bgnba[r-0x0B] = v
	case 0x0D, 0x0F, 0x11, 0x13:
		n := (r - 0x0D) / 2
		p.hofs[n] = uint16(v)<<8 | uint16(p.ofsLatch)&^7 | uint16(p.hofsLatch)&7
		p.ofsLatch, p.hofsLatch = v, v
		if n == 0 {
			p.m7hofs = sext13(uint16(v)<<8 | uint16(p.m7Latch))
			p.m7Latch = v
		}
	case 0x0E, 0x10, 0x12, 0x14:
		n := (r - 0x0E) / 2
		p.vofs[n] = uint16(v)<<8 | uint16(p.ofsLatch)
		p.ofsLatch = v
		if n == 0 {
			p.m7vofs = sext13(uint16(v)<<8 | uint16(p.m7Latch))
			p.m7Latch = v
		}
	case 0x15:
		p.vmain = v
	case 0x16:
		p.vaddr = p.vaddr&0xFF00 | uint16(v)
		p.vbuf = p.VRAM[p.vramAddr()]
	case 0x17:
		p.vaddr = p.vaddr&0x00FF | uint16(v)<<8
		p.vbuf = p.VRAM[p.vramAddr()]
	case 0x18:
		a := p.vramAddr()
		p.VRAM[a] = p.VRAM[a]&0xFF00 | uint16(v)
		if p.vmain&0x80 == 0 {
			p.vaddr += p.vramStep()
		}
	case 0x19:
		a := p.vramAddr()
		p.VRAM[a] = p.VRAM[a]&0x00FF | uint16(v)<<8
		if p.vmain&0x80 != 0 {
			p.vaddr += p.vramStep()
		}
	case 0x1A:
		p.m7sel = v
	case 0x1B, 0x1C, 0x1D, 0x1E:
		p.m7[r-0x1B] = int16(uint16(v)<<8 | uint16(p.m7Latch))
		p.m7Latch = v
		p.mpy = int32(p.m7[0]) * int32(int8(p.m7[1]>>8))
	case 0x1F, 0x20:
		p.m7[r-0x1B] = sext13(uint16(v)<<8 | uint16(p.m7Latch))
		p.m7Latch = v
	case 0x21:
		p.cgaddr = uint16(v) << 1
	case 0x22:
		if p.cgaddr&1 == 0 {
			p.cgLatch = v
		} else {
			p.CGRAM[p.cgaddr>>1&0xFF] = (uint16(v)<<8 | uint16(p.cgLatch)) & 0x7FFF
		}
		p.cgaddr = (p.cgaddr + 1) & 0x1FF
	case 0x23:
		p.w12sel = v
	case 0x24:
		p.w34sel = v
	case 0x25:
		p.wobjsel = v
	case 0x26, 0x27, 0x28, 0x29:
		p.wh[r-0x26] = v
	case 0x2A:
		p.wbglog = v
	case 0x2B:
		p.wobjlog = v
	case 0x2C:
		p.tm = v
	case 0x2D:
		p.ts = v
	case 0x2E:
		p.tmw = v
	case 0x2F:
		p.tsw = v
	case 0x30:
		p.cgwsel = v
	case 0x31:
		p.cgadsub = v
	case 0x32:
		c := uint16(v & 0x1F)
		if v&0x20 != 0 {
			p.fixed = p.fixed&^0x001F | c
		}
		if v&0x40 != 0 {
			p.fixed = p.fixed&^0x03E0 | c<<5
		}
		if v&0x80 != 0 {
			p.fixed = p.fixed&^0x7C00 | c<<10
		}
	case 0x33:
		p.setini = v
	}
}

// oamAt is the byte of the OAM an address means: the high table repeats
// from 0x220 on, it doesn't go round to the first sprites.
func oamAt(a uint16) uint16 {
	if a&0x200 != 0 {
		return a & 0x21F
	}
	return a
}

func sext13(v uint16) int16 { return int16(v<<3) >> 3 }

func (p *PPU) read(r byte, open byte) byte {
	v := p.read2(r, open)
	if r >= 0x3B && r <= 0x3F {
		p.mdr2 = v
	}
	return v
}

// read2 reads a PPU register. The bits $213B-$213F do not drive come from
// PPU2's own bus, which holds the last value read from it (not the CPU's
// open bus): a second read of $213D gives the low byte's top seven bits
// with bit 8 of the line, so a game comparing both bytes with 128 waits
// for line 0 or 1 (Natsume Championship Wrestling does).
func (p *PPU) read2(r byte, open byte) byte {
	switch r {
	case 0x34:
		return byte(p.mpy)
	case 0x35:
		return byte(p.mpy >> 8)
	case 0x36:
		return byte(p.mpy >> 16)
	case 0x38:
		a := oamAt(p.oamaddr)
		v := p.OAM[a]
		p.oamaddr = (p.oamaddr + 1) & 0x3FF
		return v
	case 0x39:
		v := byte(p.vbuf)
		if p.vmain&0x80 == 0 {
			p.vbuf = p.VRAM[p.vramAddr()]
			p.vaddr += p.vramStep()
		}
		return v
	case 0x3A:
		v := byte(p.vbuf >> 8)
		if p.vmain&0x80 != 0 {
			p.vbuf = p.VRAM[p.vramAddr()]
			p.vaddr += p.vramStep()
		}
		return v
	case 0x3B:
		c := p.CGRAM[p.cgaddr>>1&0xFF]
		var v byte
		if p.cgaddr&1 == 0 {
			v = byte(c)
		} else {
			v = byte(c>>8)&0x7F | p.mdr2&0x80
		}
		p.cgaddr = (p.cgaddr + 1) & 0x1FF
		return v
	case 0x3C:
		p.hLatch ^= 1
		if p.hLatch == 1 {
			return byte(p.latchH)
		}
		return byte(p.latchH>>8)&1 | p.mdr2&0xFE
	case 0x3D:
		p.vLatch ^= 1
		if p.vLatch == 1 {
			return byte(p.latchV)
		}
		return byte(p.latchV>>8)&1 | p.mdr2&0xFE
	case 0x3E:
		v := byte(1) // 5C77 version
		if p.obsTime {
			v |= 0x80
		}
		if p.obsRange {
			v |= 0x40
		}
		return v
	case 0x3F:
		v := byte(3) // 5C78 version 3, NTSC
		if p.counterLatched {
			v |= 0x40
		}
		p.counterLatched = false
		p.hLatch, p.vLatch = 0, 0
		return v
	}
	return open
}

// --- drawing ---

// layer pixels: colour index or 15-bit colour, with its layer and priority
type px struct {
	color  uint16 // BGR555
	layer  byte   // 0-3 BG1-4, 4 OBJ, 5 backdrop
	prio   byte
	opaque bool
	math   bool // OBJ: takes part in colour math (palettes 4-7)
}

type lineBuf [256]px

// depth of each BG (bits per pixel) per mode (0: none)
var bgDepth = [8][4]int{
	{2, 2, 2, 2}, {4, 4, 2, 0}, {4, 4, 0, 0}, {8, 4, 0, 0},
	{8, 2, 0, 0}, {4, 2, 0, 0}, {4, 0, 0, 0}, {8, 0, 0, 0},
}

// drawBG draws BG n of line y into out (only opaque pixels set). In the
// hi-res modes (5 and 6) half picks the even (0) or odd (1) half-pixels
// of the 512-wide line; elsewhere it is -1.
func (p *PPU) drawBG(n, y, half int, out *lineBuf) {
	mode := p.bgmode & 7
	depth := bgDepth[mode][n]
	if depth == 0 {
		return
	}
	big := p.bgmode&(0x10<<n) != 0
	tsz := 8
	if big {
		tsz = 16
	}
	tw := tsz // tile width
	if half >= 0 {
		tw = 16
	}
	sc := p.bgsc[n]
	mapBase := uint16(sc&0xFC) << 8
	wide, tall := sc&1 != 0, sc&2 != 0
	chrBase := uint16(p.bgnba[n/2]>>(4*(n&1))&0x0F) << 12
	palBase := uint16(0)
	if mode == 0 {
		palBase = uint16(n) * 32
	}
	mosaic := 1
	if p.mosaic&(1<<n) != 0 {
		mosaic = int(p.mosaic>>4) + 1
		y -= y % mosaic
	}
	hofs, vofs := int(p.hofs[n]&0x3FF), int(p.vofs[n]&0x3FF)
	if half >= 0 {
		hofs <<= 1
	}
	yy := y + 1 + vofs // the first line of a picture is line 1: 0 isn't shown
	var cachedTile = -1
	var row [8]byte
	var entry uint16
	for x := 0; x < 256; x++ {
		sx := x
		if mosaic > 1 {
			sx -= sx % mosaic
		}
		xx := sx + hofs
		if half >= 0 {
			xx = 2*sx + half + hofs
		}
		tx, ty := xx/tw, yy/tsz
		// tilemap entry
		mx, my := tx&31, ty&31
		scr := uint16(0)
		if wide && tx&32 != 0 {
			scr++
		}
		if tall && ty&32 != 0 {
			if wide {
				scr += 2
			} else {
				scr++
			}
		}
		entry = p.VRAM[(mapBase+scr*0x400+uint16(my*32+mx))&0x7FFF]
		tile := int(entry & 0x3FF)
		fx, fy := xx%tw, yy%tsz
		if entry&0x4000 != 0 {
			fx = tw - 1 - fx
		}
		if entry&0x8000 != 0 {
			fy = tsz - 1 - fy
		}
		tile += fx / 8
		if big {
			tile += fy / 8 * 16
		}
		key := tile<<3 | fy&7
		if key != cachedTile {
			cachedTile = key
			p.tileRow(chrBase, tile&0x3FF, fy&7, depth, &row)
		}
		c := row[fx&7]
		if c == 0 {
			continue
		}
		pal := uint16(entry >> 10 & 7)
		var col uint16
		if depth == 8 {
			if p.cgwsel&1 != 0 { // direct colour
				col = uint16(c&7)<<2 | uint16(c>>3&7)<<7 | uint16(c>>6)<<13 | (pal&1)<<1 | (pal>>1&1)<<6 | (pal>>2)<<12
			} else {
				col = p.CGRAM[c]
			}
		} else {
			col = p.CGRAM[(palBase+pal<<depth+uint16(c))&0xFF]
		}
		prio := byte(entry >> 13 & 1)
		out[x] = px{color: col, layer: byte(n), prio: prio, opaque: true}
	}
}

// tileRow decodes row r of a tile into colour numbers.
func (p *PPU) tileRow(base uint16, tile, r, depth int, out *[8]byte) {
	words := uint16(depth * 4) // words per tile
	a := base + uint16(tile)*words + uint16(r)
	var planes [8]byte
	for i := 0; i < depth/2; i++ {
		w := p.VRAM[(a+uint16(i*8))&0x7FFF]
		planes[i*2], planes[i*2+1] = byte(w), byte(w>>8)
	}
	for x := 0; x < 8; x++ {
		var c byte
		bit := 7 - uint(x)
		for i := 0; i < depth; i++ {
			c |= (planes[i] >> bit & 1) << i
		}
		out[x] = c
	}
}

// drawMode7 draws BG1 (or, for EXTBG, BG2) of mode 7.
func (p *PPU) drawMode7(y int, out *lineBuf, ext bool) {
	a, b, c, d := int32(p.m7[0]), int32(p.m7[1]), int32(p.m7[2]), int32(p.m7[3])
	cx, cy := int32(p.m7[4]), int32(p.m7[5])
	clip := func(v int32) int32 {
		if v&0x2000 != 0 {
			return v | ^0x3FF
		}
		return v & 0x3FF
	}
	ox := clip(int32(p.m7hofs) - cx)
	oy := clip(int32(p.m7vofs) - cy)
	yy := int32(y) + 1
	if p.m7sel&2 != 0 {
		yy = 255 - yy
	}
	for x := 0; x < 256; x++ {
		xx := int32(x)
		if p.m7sel&1 != 0 {
			xx = 255 - xx
		}
		X := (a*(ox+xx) + b*(oy+yy) + cx<<8) >> 8
		Y := (c*(ox+xx) + d*(oy+yy) + cy<<8) >> 8
		var tile uint16
		if X < 0 || X > 1023 || Y < 0 || Y > 1023 {
			switch p.m7sel >> 6 {
			case 2:
				continue
			case 3:
				tile = 0
				X, Y = X&7, Y&7
			default:
				X, Y = X&1023, Y&1023
				tile = p.VRAM[(Y>>3)*128+(X>>3)] & 0xFF
			}
		} else {
			tile = p.VRAM[(Y>>3)*128+(X>>3)] & 0xFF
		}
		col := byte(p.VRAM[tile*64+uint16(Y&7)*8+uint16(X&7)] >> 8)
		if ext {
			prio := col >> 7
			col &= 0x7F
			if col == 0 {
				continue
			}
			out[x] = px{color: p.CGRAM[col], layer: 1, prio: prio, opaque: true}
			continue
		}
		if col == 0 {
			continue
		}
		cc := p.CGRAM[col]
		if p.cgwsel&1 != 0 {
			cc = uint16(col&7)<<2 | uint16(col>>3&7)<<7 | uint16(col>>6)<<13
		}
		out[x] = px{color: cc, layer: 0, opaque: true}
	}
}

var objSizes = [8][2][2]int{
	{{8, 8}, {16, 16}}, {{8, 8}, {32, 32}}, {{8, 8}, {64, 64}}, {{16, 16}, {32, 32}},
	{{16, 16}, {64, 64}}, {{32, 32}, {64, 64}}, {{16, 32}, {32, 64}}, {{16, 32}, {32, 32}},
}

// drawOBJ draws the sprites on line y.
func (p *PPU) drawOBJ(y int, out *lineBuf) {
	base := uint16(p.obsel&7) << 13
	gap := uint16(p.obsel>>3&3+1) << 12
	sizes := objSizes[p.obsel>>5]
	first := 0
	if p.oamPrio {
		first = int(p.oamReload>>2) & 127
	}
	count := 0
	var drawn [256]bool
	for k := 0; k < 128; k++ {
		i := (first + k) & 127
		o := p.OAM[i*4 : i*4+4]
		hi := p.OAM[512+i/4] >> (uint(i&3) * 2)
		x := int(o[0]) | int(hi&1)<<8
		if x >= 256 {
			x -= 512
		}
		sz := sizes[hi>>1&1]
		w, h := sz[0], sz[1]
		row := (y - int(o[1])) & 0xFF
		if row >= h {
			continue
		}
		if x+w <= 0 || x >= 256 {
			continue
		}
		count++
		if count > 32 {
			p.obsRange = true
			break
		}
		attr := o[3]
		if attr&0x80 != 0 {
			row = h - 1 - row
		}
		tile := uint16(o[2]) | uint16(attr&1)<<8
		pal := uint16(attr>>1&7)*16 + 128
		prio := attr >> 4 & 3
		for c := 0; c < w; c++ {
			sx := x + c
			if sx < 0 || sx >= 256 || drawn[sx] {
				continue
			}
			col := c
			if attr&0x40 != 0 {
				col = w - 1 - col
			}
			// tiles of a big sprite: across within the 16-tile row, down by rows of 16
			t := tile&0x100 | (tile&0xF0+uint16(row/8)*16)&0xF0 | (tile+uint16(col/8))&0x0F
			a := base + (t&0xFF)*16
			if t&0x100 != 0 {
				a = base + gap + (t&0xFF)*16
			}
			a += uint16(row & 7)
			w0, w1 := p.VRAM[a&0x7FFF], p.VRAM[(a+8)&0x7FFF]
			bit := 7 - uint(col&7)
			v := byte(w0)>>bit&1 | byte(w0>>8)>>bit&1<<1 | byte(w1)>>bit&1<<2 | byte(w1>>8)>>bit&1<<3
			if v == 0 {
				continue
			}
			drawn[sx] = true
			out[sx] = px{color: p.CGRAM[pal+uint16(v)], layer: 4, prio: prio, opaque: true, math: attr&0x08 != 0}
		}
	}
}

// window reports, for layer bit l (0-3 BGs, 4 OBJ, 5 colour), whether x
// is inside the layer's combined window.
func (p *PPU) windowMask(l int, out *[256]bool) {
	var sel, logic byte
	switch {
	case l < 2:
		sel = p.w12sel >> (4 * uint(l))
		logic = p.wbglog >> (2 * uint(l))
	case l < 4:
		sel = p.w34sel >> (4 * uint(l-2))
		logic = p.wbglog >> (2 * uint(l))
	case l == 4:
		sel = p.wobjsel
		logic = p.wobjlog
	default:
		sel = p.wobjsel >> 4
		logic = p.wobjlog >> 2
	}
	e1, i1, e2, i2 := sel&2 != 0, sel&1 != 0, sel&8 != 0, sel&4 != 0
	for x := 0; x < 256; x++ {
		in1 := x >= int(p.wh[0]) && x <= int(p.wh[1])
		in2 := x >= int(p.wh[2]) && x <= int(p.wh[3])
		if i1 {
			in1 = !in1
		}
		if i2 {
			in2 = !in2
		}
		var r bool
		switch {
		case e1 && e2:
			switch logic & 3 {
			case 0:
				r = in1 || in2
			case 1:
				r = in1 && in2
			case 2:
				r = in1 != in2
			case 3:
				r = in1 == in2
			}
		case e1:
			r = in1
		case e2:
			r = in2
		}
		out[x] = r
	}
}

// layer order, front to back, per mode: (layer, priority); layer 4 is OBJ
type slot struct{ layer, prio byte }

func (p *PPU) order() []slot {
	switch p.bgmode & 7 {
	case 0:
		return []slot{{4, 3}, {0, 1}, {1, 1}, {4, 2}, {0, 0}, {1, 0}, {4, 1}, {2, 1}, {3, 1}, {4, 0}, {2, 0}, {3, 0}}
	case 1:
		if p.bgmode&8 != 0 {
			return []slot{{2, 1}, {4, 3}, {0, 1}, {1, 1}, {4, 2}, {0, 0}, {1, 0}, {4, 1}, {4, 0}, {2, 0}}
		}
		return []slot{{4, 3}, {0, 1}, {1, 1}, {4, 2}, {0, 0}, {1, 0}, {4, 1}, {2, 1}, {4, 0}, {2, 0}}
	case 7:
		return []slot{{4, 3}, {4, 2}, {1, 1}, {4, 1}, {0, 0}, {4, 0}, {1, 0}}
	}
	return []slot{{4, 3}, {0, 1}, {4, 2}, {1, 1}, {4, 1}, {0, 0}, {4, 0}, {1, 0}}
}

// renderLine draws visible line y (0-based) into Frame. Every line is
// drawn in half-pixels (512 across): the hi-res modes fill them in pairs
// from the sub screen (even) and the main screen (odd); the others draw
// each pixel twice.
func (p *PPU) renderLine(y int) {
	row := p.Frame[y*512 : y*512+512]
	if p.inidisp&0x80 != 0 {
		for i := range row {
			row[i] = 0xFF000000
		}
		return
	}
	var layers, even [5]lineBuf
	mode := p.bgmode & 7
	used := p.tm | p.ts
	hires := mode == 5 || mode == 6
	pseudo := p.setini&8 != 0 && !hires
	if mode == 7 {
		if used&1 != 0 {
			p.drawMode7(y, &layers[0], false)
		}
		if used&2 != 0 && p.setini&0x40 != 0 {
			p.drawMode7(y, &layers[1], true)
		}
	} else {
		for n := 0; n < 4; n++ {
			if used&(1<<n) == 0 {
				continue
			}
			if hires {
				// the main screen shows the odd half-pixels, the sub
				// screen the even ones
				p.drawBG(n, y, 1, &layers[n])
				p.drawBG(n, y, 0, &even[n])
			} else {
				p.drawBG(n, y, -1, &layers[n])
			}
		}
	}
	if used&0x10 != 0 {
		p.drawOBJ(y, &layers[4])
		even[4] = layers[4]
	}
	if !hires {
		even = layers
	}
	var winMain, winSub [5][256]bool
	for l := 0; l < 5; l++ {
		if p.tmw&(1<<l) != 0 || p.tsw&(1<<l) != 0 {
			var m [256]bool
			p.windowMask(l, &m)
			if p.tmw&(1<<l) != 0 {
				winMain[l] = m
			}
			if p.tsw&(1<<l) != 0 {
				winSub[l] = m
			}
		}
	}
	var colWin [256]bool
	if p.cgwsel&0xF0 != 0 {
		p.windowMask(5, &colWin)
	}
	ord := p.order()
	back := px{color: p.CGRAM[0], layer: 5, opaque: true}
	bright := uint32(p.inidisp & 15)
	rgb := func(c uint16) uint32 {
		r := uint32(c&31) * bright / 15
		g := uint32(c>>5&31) * bright / 15
		b := uint32(c>>10&31) * bright / 15
		return 0xFF000000 | (b<<3|b>>2)<<16 | (g<<3|g>>2)<<8 | (r<<3 | r>>2)
	}
	for x := 0; x < 256; x++ {
		c := rgb(p.mainColor(&layers, ord, back, &winMain, &winSub, &colWin, x))
		e := c
		if hires || pseudo {
			if hires && p.ts == 0 {
				e = rgb(p.mainColor(&even, ord, back, &winMain, &winSub, &colWin, x))
			} else {
				e = rgb(p.pickFrom(&even, ord, back, x, p.ts, &winSub).color)
			}
		}
		row[2*x], row[2*x+1] = e, c
	}
}

// pickFrom finds the frontmost opaque pixel of the layers on screen.
func (p *PPU) pickFrom(layers *[5]lineBuf, ord []slot, back px, x int, screen byte, win *[5][256]bool) px {
	for _, s := range ord {
		if screen&(1<<s.layer) == 0 {
			continue
		}
		q := layers[s.layer][x]
		if !q.opaque || q.prio != s.prio || win[s.layer][x] {
			continue
		}
		return q
	}
	return back
}

// mainColor is the main screen's colour at x, after colour math.
func (p *PPU) mainColor(layers *[5]lineBuf, ord []slot, back px, winMain, winSub *[5][256]bool, colWin *[256]bool, x int) uint16 {
	m := p.pickFrom(layers, ord, back, x, p.tm, winMain)
	c := m.color
	inWin := colWin[x]
	clip := false
	switch p.cgwsel >> 6 {
	case 1:
		clip = !inWin
	case 2:
		clip = inWin
	case 3:
		clip = true
	}
	if clip {
		c = 0
	}
	prevent := false
	switch p.cgwsel >> 4 & 3 {
	case 1:
		prevent = !inWin
	case 2:
		prevent = inWin
	case 3:
		prevent = true
	}
	enabled := p.cgadsub&(1<<m.layer) != 0
	if m.layer == 4 && !m.math {
		enabled = false
	}
	if enabled && !prevent {
		other := p.fixed
		half := p.cgadsub&0x40 != 0
		if p.cgwsel&2 != 0 {
			s := p.pickFrom(layers, ord, back, x, p.ts, winSub)
			if s.layer != 5 {
				other = s.color
			} else {
				half = false
			}
		}
		if clip {
			half = false
		}
		c = mathColor(c, other, p.cgadsub&0x80 != 0, half)
	}
	return c
}

func mathColor(a, b uint16, sub, half bool) uint16 {
	var out uint16
	for s := uint(0); s < 15; s += 5 {
		x, y := int(a>>s&31), int(b>>s&31)
		var r int
		if sub {
			r = x - y
			if r < 0 {
				r = 0
			}
		} else {
			r = x + y
		}
		if half {
			r >>= 1
		}
		if r > 31 {
			r = 31
		}
		out |= uint16(r) << s
	}
	return out
}
