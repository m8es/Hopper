package pico

// VDP is the Mega Drive's video chip (mode 5, as the Pico uses it): 64 KB
// of video RAM, 64 colours, vertical scroll RAM, two scrolling planes, a
// window and 80 sprites, drawn a line at a time. Written from the public
// descriptions of the chip.
type VDP struct {
	VRAM  [0x10000]byte
	CRAM  [64]uint16
	VSRAM [40]uint16
	Reg   [24]uint8

	addr    uint32
	code    uint8
	pending bool // the control port holds the first word of a command
	fill    bool // a DMA fill waits for its data word

	vint, hint bool // interrupts pending
	hcount     int  // the H interrupt counter
	vblank     bool
	line       int

	readBuf uint16
}

func (v *VDP) reset() {
	*v = VDP{}
	v.Reg[12] = 0x81 // H40 until a game says otherwise
}

func (v *VDP) h40() bool  { return v.Reg[12]&0x81 != 0 }
func (v *VDP) width() int { return map[bool]int{true: 320, false: 256}[v.h40()] }

// status is the control port's read value.
func (v *VDP) status() uint16 {
	s := uint16(0x3600) // FIFO empty, plus the fixed bits
	if v.vint {
		s |= 0x80
	}
	if v.vblank || v.Reg[1]&0x40 == 0 {
		s |= 0x08
	}
	v.pending = false
	return s
}

// writeControl takes a word written to the control port; dma runs a DMA
// from the 68000's memory when one is started.
func (v *VDP) writeControl(w uint16, dma func(src uint32) uint16) {
	if v.pending {
		v.pending = false
		v.addr = v.addr&0x3FFF | uint32(w&3)<<14
		v.code = v.code&3 | uint8(w>>2&0x3C)
		if v.code&0x20 != 0 && v.Reg[1]&0x10 != 0 {
			v.startDMA(dma)
		}
		return
	}
	if w&0xC000 == 0x8000 {
		r := w >> 8 & 0x1F
		if r < 24 {
			v.Reg[r] = uint8(w)
		}
		return
	}
	v.pending = true
	v.addr = v.addr&0xC000 | uint32(w&0x3FFF)
	v.code = v.code&0x3C | uint8(w>>14)
}

func (v *VDP) inc() uint32 { return uint32(v.Reg[15]) }

func (v *VDP) dmaLen() uint32 {
	n := uint32(v.Reg[20])<<8 | uint32(v.Reg[19])
	if n == 0 {
		n = 0x10000
	}
	return n
}

func (v *VDP) startDMA(dma func(src uint32) uint16) {
	switch v.Reg[23] >> 6 {
	case 0, 1: // from the 68000's memory
		src := uint32(v.Reg[23]&0x7F)<<17 | uint32(v.Reg[22])<<9 | uint32(v.Reg[21])<<1
		n := v.dmaLen()
		for i := uint32(0); i < n; i++ {
			v.store(dma(src))
			src = src&0xFE0000 | (src+2)&0x1FFFE
		}
		v.Reg[19], v.Reg[20] = 0, 0
		v.Reg[21], v.Reg[22] = uint8(src>>1), uint8(src>>9)
		v.code &^= 0x20
	case 2: // fill: waits for the data word
		v.fill = true
	case 3: // VRAM copy
		src := uint32(v.Reg[22])<<8 | uint32(v.Reg[21])
		n := v.dmaLen()
		for i := uint32(0); i < n; i++ {
			v.VRAM[v.addr&0xFFFF] = v.VRAM[src&0xFFFF]
			src++
			v.addr += v.inc()
		}
		v.Reg[19], v.Reg[20] = 0, 0
		v.Reg[21], v.Reg[22] = uint8(src), uint8(src>>8)
		v.code &^= 0x20
	}
}

// store writes a word to the memory the code selects, then steps.
func (v *VDP) store(w uint16) {
	switch v.code & 0xF {
	case 1:
		a := v.addr & 0xFFFF
		if a&1 != 0 {
			w = w<<8 | w>>8
		}
		v.VRAM[a&^1] = uint8(w >> 8)
		v.VRAM[a|1] = uint8(w)
	case 3:
		v.CRAM[v.addr>>1&0x3F] = w & 0xEEE
	case 5:
		if i := v.addr >> 1 & 0x3F; i < 40 {
			v.VSRAM[i] = w & 0x7FF
		}
	}
	v.addr += v.inc()
}

func (v *VDP) writeData(w uint16) {
	v.pending = false
	if v.fill {
		v.fill = false
		v.store(w)
		n := v.dmaLen()
		for i := uint32(0); i < n; i++ {
			if v.code&0xF == 1 {
				v.VRAM[(v.addr^1)&0xFFFF] = uint8(w >> 8)
			} else {
				v.store(w)
				continue
			}
			v.addr += v.inc()
		}
		v.Reg[19], v.Reg[20] = 0, 0
		v.code &^= 0x20
		return
	}
	v.store(w)
}

func (v *VDP) readData() uint16 {
	v.pending = false
	var w uint16
	switch v.code & 0xF {
	case 0:
		a := v.addr & 0xFFFE
		w = uint16(v.VRAM[a])<<8 | uint16(v.VRAM[a|1])
	case 8:
		w = v.CRAM[v.addr>>1&0x3F]
	case 4:
		if i := v.addr >> 1 & 0x3F; i < 40 {
			w = v.VSRAM[i]
		}
	}
	v.addr += v.inc()
	return w
}

// --- drawing ---

// rgb turns a colour RAM entry into RGBA.
func rgb(c uint16) [4]byte {
	s := func(n uint16) byte { return byte(n * 255 / 7) }
	return [4]byte{s(c >> 1 & 7), s(c >> 5 & 7), s(c >> 9 & 7), 255}
}

// planeSize is the scroll planes' size in cells.
func (v *VDP) planeSize() (w, h int) {
	dim := func(f uint8) int {
		switch f & 3 {
		case 1:
			return 64
		case 3:
			return 128
		}
		return 32
	}
	return dim(v.Reg[16]), dim(v.Reg[16] >> 4)
}

// pixel layers: 0 transparent; else palette index | priority<<7
type lineBuf [320]uint8

// tilePixel reads one pixel of a 4bpp tile.
func (v *VDP) tilePixel(tile uint32, px, py int) uint8 {
	a := (tile*32 + uint32(py)*4 + uint32(px>>1)) & 0xFFFF
	b := v.VRAM[a]
	if px&1 == 0 {
		return b >> 4
	}
	return b & 15
}

// drawPlane draws scroll plane base for the line into out.
func (v *VDP) drawPlane(out *lineBuf, base uint32, hs, plane int, line, width int, winFrom, winTo int) {
	pw, ph := v.planeSize()
	for x := 0; x < width; x++ {
		if x >= winFrom && x < winTo {
			continue
		}
		var vs int
		if v.Reg[11]&4 != 0 { // per two-cell column
			col := ((x - hs&15) >> 4) // approximate the column under the pixel
			if col < 0 {
				col = 0
			}
			if col > 19 {
				col = 19
			}
			vs = int(v.VSRAM[col*2+plane])
		} else {
			vs = int(v.VSRAM[plane])
		}
		px := (x - hs) & (pw*8 - 1)
		py := (line + vs) & (ph*8 - 1)
		e := uint32(base) + uint32((py>>3)*pw+(px>>3))*2
		ent := uint16(v.VRAM[e&0xFFFF])<<8 | uint16(v.VRAM[(e+1)&0xFFFF])
		tx, ty := px&7, py&7
		if ent&0x800 != 0 {
			tx = 7 - tx
		}
		if ent&0x1000 != 0 {
			ty = 7 - ty
		}
		c := v.tilePixel(uint32(ent&0x7FF), tx, ty)
		if c == 0 {
			continue
		}
		out[x] = uint8(ent>>13&3)<<4 | c | uint8(ent>>15)<<7 | 0x40
	}
}

// drawLine draws one line into dst (RGBA, the line's start).
func (v *VDP) drawLine(dst []byte, line int) {
	width := v.width()
	bg := rgb(v.CRAM[v.Reg[7]&0x3F])
	if v.Reg[1]&0x40 == 0 { // display off
		for x := 0; x < width; x++ {
			copy(dst[x*4:], bg[:])
		}
		return
	}
	var a, b, s lineBuf
	hsBase := uint32(v.Reg[13]&0x3F) << 10
	var hidx uint32
	switch v.Reg[11] & 3 {
	case 2:
		hidx = uint32(line &^ 7)
	case 3:
		hidx = uint32(line)
	}
	ha := uint32(hsBase + hidx*4)
	hsA := int(uint16(v.VRAM[ha&0xFFFF])<<8|uint16(v.VRAM[(ha+1)&0xFFFF])) & 0x3FF
	hsB := int(uint16(v.VRAM[(ha+2)&0xFFFF])<<8|uint16(v.VRAM[(ha+3)&0xFFFF])) & 0x3FF
	if hsA >= 0x200 {
		hsA -= 0x400
	}
	if hsB >= 0x200 {
		hsB -= 0x400
	}
	// the window: whole lines above/below reg 18's split, or columns
	winFrom, winTo := 0, 0
	wv := int(v.Reg[18]&0x1F) * 8
	if (v.Reg[18]&0x80 == 0 && line < wv) || (v.Reg[18]&0x80 != 0 && line >= wv) {
		winFrom, winTo = 0, width
	} else {
		wh := int(v.Reg[17]&0x1F) * 16
		if v.Reg[17]&0x80 == 0 {
			winFrom, winTo = 0, wh
		} else {
			winFrom, winTo = wh, width
		}
	}
	planeA := uint32(v.Reg[2]&0x38) << 10
	planeB := uint32(v.Reg[4]&7) << 13
	v.drawPlane(&b, planeB, hsB, 1, line, width, 0, 0)
	v.drawPlane(&a, planeA, hsA, 0, line, width, winFrom, winTo)
	if winTo > winFrom {
		v.drawWindow(&a, line, width, winFrom, winTo)
	}
	v.drawSprites(&s, line, width)
	for x := 0; x < width; x++ {
		c := uint8(0)
		switch {
		case s[x]&0x80 != 0:
			c = s[x]
		case a[x]&0x80 != 0:
			c = a[x]
		case b[x]&0x80 != 0:
			c = b[x]
		case s[x] != 0:
			c = s[x]
		case a[x] != 0:
			c = a[x]
		case b[x] != 0:
			c = b[x]
		}
		var col [4]byte
		if c == 0 {
			col = bg
		} else {
			col = rgb(v.CRAM[c&0x3F])
		}
		copy(dst[x*4:], col[:])
	}
}

func (v *VDP) drawWindow(out *lineBuf, line, width, from, to int) {
	base := uint32(v.Reg[3]&0x3E) << 10
	cols := 32
	if v.h40() {
		base &= 0xF000
		cols = 64
	}
	for x := from; x < to && x < width; x++ {
		e := base + uint32((line>>3)*cols+(x>>3))*2
		ent := uint16(v.VRAM[e&0xFFFF])<<8 | uint16(v.VRAM[(e+1)&0xFFFF])
		tx, ty := x&7, line&7
		if ent&0x800 != 0 {
			tx = 7 - tx
		}
		if ent&0x1000 != 0 {
			ty = 7 - ty
		}
		c := v.tilePixel(uint32(ent&0x7FF), tx, ty)
		out[x] = 0
		if c != 0 {
			out[x] = uint8(ent>>13&3)<<4 | c | uint8(ent>>15)<<7 | 0x40
		}
	}
}

func (v *VDP) drawSprites(out *lineBuf, line, width int) {
	base := uint32(v.Reg[5]&0x7F) << 9
	max, perLine := 64, 16
	if v.h40() {
		base &^= 0x3FF
		max, perLine = 80, 20
	}
	idx, shown := 0, 0
	for n := 0; n < max; n++ {
		e := base + uint32(idx)*8
		rd := func(o uint32) uint16 {
			a := (e + o) & 0xFFFF
			return uint16(v.VRAM[a])<<8 | uint16(v.VRAM[a|1])
		}
		y := int(rd(0)&0x3FF) - 128
		sz := rd(2)
		link := int(sz & 0x7F)
		attr := rd(4)
		x := int(rd(6)&0x1FF) - 128
		w, h := int(sz>>10&3)+1, int(sz>>8&3)+1
		if line >= y && line < y+h*8 {
			shown++
			if shown > perLine {
				break
			}
			sy := line - y
			if attr&0x1000 != 0 {
				sy = h*8 - 1 - sy
			}
			for px := 0; px < w*8; px++ {
				sx := x + px
				if sx < 0 || sx >= width || out[sx] != 0 {
					continue
				}
				tx := px
				if attr&0x800 != 0 {
					tx = w*8 - 1 - px
				}
				tile := uint32(attr&0x7FF) + uint32((tx>>3)*h+(sy>>3))
				c := v.tilePixel(tile, tx&7, sy&7)
				if c != 0 {
					out[sx] = uint8(attr>>13&3)<<4 | c | uint8(attr>>15)<<7 | 0x40
				}
			}
		}
		if link == 0 || link >= max {
			break
		}
		idx = link
	}
}
