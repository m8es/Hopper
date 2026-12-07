package spg2xx

// Picture unit: two tile pages and 256 sprites over a 320 x 240 screen,
// colours from a 256-entry RGB555 palette (bit 15 = transparent).
//
// Effects: a page, a single tile (through its attribute byte) or a sprite
// can be blended over what is already drawn, at one of four strengths
// (register 0x2a: 1/4, 1/2, 3/4, all); register 0x30 darkens the whole
// picture by that much per colour channel (fades to black); and a page can be
// compressed vertically (registers 0x1c-0x1e), which is the chip's only kind
// of scaling. The SPG240 has no rotation.

const noPixel = 0x8000 // line buffer: nothing drawn here yet

func (m *Machine) ppuRead(addr uint32) uint16 {
	r := addr - 0x2800
	switch r {
	case 0x38:
		return uint16(m.Line)
	case 0x62, 0x63, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18, 0x19, 0x1a, 0x1b, 0x20, 0x21, 0x22, 0x2a, 0x30, 0x3c, 0x42, 0x70, 0x71, 0x72:
		return m.PPU[r]
	}
	if r < 0x100 {
		m.note("Rppu", addr, m.PPU[r])
	}
	return m.PPU[r]
}

func (m *Machine) ppuWrite(addr uint32, v uint16) {
	r := addr - 0x2800
	switch r {
	case 0x63: // interrupt status: write 1 to clear
		m.PPU[r] &^= v
		m.updateIRQ()
		return
	case 0x62:
		m.PPU[r] = v
		m.updateIRQ()
		return
	case 0x72: // sprite DMA: copy from RAM into sprite memory
		src, dst, n := uint32(m.PPU[0x70]), uint32(m.PPU[0x71]&0x3ff), uint32(v&0x3ff)
		if n == 0 {
			n = 0x400
		}
		for i := uint32(0); i < n; i++ {
			m.PPU[0x400+(dst+i)&0x3ff] = m.Read(src + i)
		}
		m.PPU[0x72] = 0
		m.PPU[0x63] |= 4
		m.updateIRQ()
		return
	}
	if r < 0x100 {
		switch r {
		case 0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18, 0x19, 0x1a, 0x1b, 0x1c, 0x1d, 0x1e, 0x20, 0x21, 0x22, 0x2a, 0x30, 0x36, 0x37, 0x3c, 0x42, 0x70, 0x71:
		default:
			m.note("Wppu", addr, v)
		}
	}
	m.PPU[r] = v
}

// Render copies the last finished frame as RGBA, ScreenW x ScreenH.
func (m *Machine) Render(dst []byte) {
	copy(dst, m.frame[:])
}

// renderLine draws one screen line from the registers as they are now, so
// programs that change the palette or scroll part-way down the picture
// (sky gradients, split screens) come out right.
func (m *Machine) renderLine(y int) {
	var line [ScreenW]uint16 // RGB555 per pixel, noPixel where nothing is drawn
	for i := range line {
		line[i] = noPixel
	}
	for depth := uint16(0); depth < 4; depth++ {
		m.pageLine(&line, y, 0x10, 0x20, depth)
		m.pageLine(&line, y, 0x16, 0x21, depth)
		if m.PPU[0x42]&1 != 0 {
			m.spriteLine(&line, y, depth)
		}
	}
	o := y * ScreenW * 4
	dst := m.frame[o : o+ScreenW*4]
	fade := int(m.PPU[0x30] & 0xff)
	for x, c := range line {
		if c&noPixel != 0 {
			c = 0
		}
		r, g, b := int(c>>10&31), int(c>>5&31), int(c&31)
		r, g, b = r<<3|r>>2, g<<3|g>>2, b<<3|b>>2
		if fade != 0 {
			r, g, b = max(r-fade, 0), max(g-fade, 0), max(b-fade, 0)
		}
		dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = byte(r), byte(g), byte(b), 255
	}
}

// put draws colour c at x, blended over what is there if blend is set and
// something is.
func (m *Machine) put(line *[ScreenW]uint16, x int, c uint16, blend bool) {
	under := line[x]
	if !blend || under&noPixel != 0 {
		line[x] = c
		return
	}
	k := uint16(m.PPU[0x2a]&3+1) * 8 // strength in 32nds
	mix := func(sh uint16) uint16 {
		a, b := under>>sh&31, c>>sh&31
		return ((32-k)*a + k*b) >> 5 << sh
	}
	line[x] = mix(10) | mix(5) | mix(0)
}

// tileRow draws one row of one tile into the line buffer.
func (m *Machine) tileRow(line *[ScreenW]uint16, x int, base uint32, tile uint32, row int, attr uint16, blend bool) {
	bpp := uint32(attr&3)*2 + 2
	tw := 8 << (attr >> 4 & 3)
	th := 8 << (attr >> 6 & 3)
	if attr&8 != 0 {
		row = th - 1 - row
	}
	wordsPerRow := bpp * uint32(tw) / 16
	addr := base + tile*wordsPerRow*uint32(th) + wordsPerRow*uint32(row)
	pal := uint32(attr&0x0f00) >> 4
	pal = pal >> bpp << bpp
	var bits, nbits uint32
	for i := 0; i < tw; i++ {
		if nbits < bpp {
			w := m.Read(addr)
			addr++
			w = w<<8 | w>>8
			bits |= uint32(w) << (16 - nbits)
			nbits += 16
		}
		v := bits >> (32 - bpp)
		bits <<= bpp
		nbits -= bpp
		px := x + i
		if attr&4 != 0 {
			px = x + tw - 1 - i
		}
		if px < 0 || px >= ScreenW {
			continue
		}
		c := m.PPU[0x300+(pal+v)&0xff]
		if c&0x8000 == 0 {
			m.put(line, px, c, blend)
		}
	}
}

func (m *Machine) pageLine(line *[ScreenW]uint16, y int, reg, segReg uint32, depth uint16) {
	attr, ctrl := m.PPU[reg+2], m.PPU[reg+3]
	if ctrl&8 == 0 || attr>>12&3 != depth {
		return
	}
	xscroll, yscroll := int(m.PPU[reg]), int(m.PPU[reg+1])
	tilemap, attrmap := uint32(m.PPU[reg+4]), uint32(m.PPU[reg+5])
	base := uint32(m.PPU[segReg]) << 6
	if ctrl&1 != 0 { // bitmap mode: one line pointer per screen line
		m.bitmapLine(line, y, reg, base)
		return
	}
	src := y
	if ctrl&0x40 != 0 { // vertical compression picks the source line
		var ok bool
		if src, ok = m.vcompLine(y); !ok {
			return
		}
	}
	tw := 8 << (attr >> 4 & 3)
	th := 8 << (attr >> 6 & 3)
	cols, rows := 512/tw, 256/th
	if ctrl&0x10 != 0 { // per-line horizontal scroll
		xscroll += int(int16(m.PPU[0x100+(src+yscroll)&0xff]))
	}
	ry := (src + yscroll) & 0xff
	ty := ry / th % rows
	for sx := -(xscroll & (tw - 1)); sx < ScreenW; sx += tw {
		tx := ((sx + xscroll) & 0x1ff) / tw % cols
		idx := uint32(ty*cols + tx)
		tile := uint32(m.Read(tilemap + idx))
		if ctrl&4 != 0 { // wallpaper: every position shows the first entry
			tile = uint32(m.Read(tilemap))
		}
		if tile == 0 {
			continue
		}
		a, blend := attr, ctrl&0x100 != 0
		if ctrl&2 == 0 { // attributes per tile: flips, palette and blending from the attribute map
			ex := m.Read(attrmap + idx/2)
			if idx&1 != 0 {
				ex >>= 8
			}
			ex &= 0xff
			a = a&^0x000c | ex>>2&0x000c
			a = a&^0x0f00 | ex<<8&0x0f00
			blend = ex&0x40 != 0
		}
		m.tileRow(line, sx, base, tile, ry%th, a, blend)
	}
}

// bitmapLine draws a page in bitmap mode, where the "tilemap" holds the low
// word of each line's pixel address and the attribute map the high bits.
func (m *Machine) bitmapLine(line *[ScreenW]uint16, y int, reg uint32, base uint32) {
	attr, ctrl := m.PPU[reg+2], m.PPU[reg+3]
	tilemap, attrmap := uint32(m.PPU[reg+4]), uint32(m.PPU[reg+5])
	ry := uint32(y+int(m.PPU[reg+1])) & 0xff
	lo := uint32(m.Read(tilemap + ry))
	hi := uint32(m.Read(attrmap + ry/2))
	if ry&1 != 0 {
		hi >>= 8
	}
	addr := base + (hi&0xff)<<16 | lo
	xscroll := int(m.PPU[reg])
	if ctrl&0x80 != 0 { // 16 bits per pixel
		for x := 0; x < ScreenW; x++ {
			c := m.Read(addr + uint32((x+xscroll)&0x1ff))
			if c&0x8000 == 0 {
				line[x] = c & 0x7fff
			}
		}
		return
	}
	bpp := uint32(attr&3)*2 + 2
	pal := uint32(attr&0x0f00) >> 4
	pal = pal >> bpp << bpp
	var bits, nbits uint32
	for x := 0; x < ScreenW; x++ {
		if nbits < bpp {
			w := m.Read(addr)
			addr++
			w = w<<8 | w>>8
			bits |= uint32(w) << (16 - nbits)
			nbits += 16
		}
		v := bits >> (32 - bpp)
		bits <<= bpp
		nbits -= bpp
		if c := m.PPU[0x300+(pal+v)&0xff]; c&0x8000 == 0 {
			line[x] = c
		}
	}
}

func (m *Machine) spriteLine(line *[ScreenW]uint16, y int, depth uint16) {
	base := uint32(m.PPU[0x22]) << 6
	for n := 0; n < 256; n++ {
		s := m.PPU[0x400+n*4 : 0x404+n*4]
		tile, attr := uint32(s[0]), s[3]
		if tile == 0 || attr>>12&3 != depth {
			continue
		}
		tw := 8 << (attr >> 4 & 3)
		th := 8 << (attr >> 6 & 3)
		var x, row int
		if m.PPU[0x42]&2 != 0 {
			// top-left coordinates, 9 bits each, wrapping round the
			// 512-pixel space (a sprite can come in from the left or top)
			x = int(s[1] & 0x1ff)
			if x > 512-tw {
				x -= 512
			}
			row = (y - int(s[2]&0x1ff)) & 0x1ff
		} else {
			x = (160 + int(int16(s[1]<<7)>>7)) - tw/2
			top := (120 - int(int16(s[2]<<7)>>7)) - th/2 + 8
			row = y - top
		}
		if row < 0 || row >= th {
			continue
		}
		m.tileRow(line, x, base, tile, row, attr, attr&0x4000 != 0)
	}
}

// vcompLine gives the page line shown on screen line y under vertical
// compression: nothing above the start line (0x1d); below it a counter gains
// 16 x register 0x1c per screen line, and every 512 moves on one page line
// and changes the gain by the signed amount in register 0x1e.
func (m *Machine) vcompLine(y int) (int, bool) {
	start := int(m.PPU[0x1d])
	if y < start {
		return 0, false
	}
	gain := int(m.PPU[0x1c]) << 4
	step := int(int8(m.PPU[0x1e]))
	src, acc := 0, 0
	for l := start; l < y; l++ {
		acc += gain
		for acc >= 0x200 && src < 256 {
			acc -= 0x200
			src++
			gain += step
		}
		if gain <= 0 && step <= 0 {
			break // no further progress
		}
	}
	return src, src < 256
}
