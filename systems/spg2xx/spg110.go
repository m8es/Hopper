package spg2xx

import (
	"encoding/binary"
	"math"
)

// The SPG110: SunPlus's earlier, smaller TV-game chip (JAKKS' Thomas the
// Tank Engine, Blue's Room, SpongeBob and Disney games). The same u'nSP
// processor, I/O block, timers and sound unit as the SPG2xx, moved about,
// and its own picture unit:
//
//	0x0000-0x0fff  RAM
//	0x2000-0x22ff  picture unit registers (and its line scroll and
//	               horizontal compression tables)
//	0x3000-0x307f  sound channels (8), 0x3080-0x30ff their phases,
//	0x3100-0x310f  sound control
//	0x3200-0x322f  I/O (the SPG2xx's 0x3d00 block)
//	0x4000-        ROM
//
// The picture unit has its own memory, filled by DMA from the processor's:
// tile and attribute maps (words 0x0000-0x17ff), sprites (0x2000 tile
// numbers, 0x2100 positions, 0x2200 attributes) and the palette (0x4000,
// 256 colours given as luminance, saturation and hue). Tile pixels come
// straight from ROM. Register layout and behaviour as MAME's spg110 device
// documents them (BSD-3-Clause, David Haywood).
type spg110 struct {
	Reg  [0x300]uint16  // 0x2000-0x22ff
	VRAM [0x4100]uint16 // picture memory, by word
	rgb  [256]uint32    // the palette, converted
}

// UseSPG110 wires the machine as an SPG110 board.
func (m *Machine) UseSPG110() {
	m.s110 = &spg110{}
	m.CPU.Reset()
}

// IsSPG110 reports an SPG110 board.
func (m *Machine) IsSPG110() bool { return m.s110 != nil }

// s110Map turns an SPG110 address into the SPG2xx one that does the same
// job (sound, I/O), or reports that the SPG110's own picture unit has it.
func s110Map(addr uint32) (uint32, bool) {
	switch {
	case addr >= 0x2000 && addr < 0x2300:
		return addr, true
	case addr >= 0x3000 && addr < 0x3080:
		return addr, false
	case addr >= 0x3080 && addr < 0x3100:
		return 0x3200 + addr - 0x3080, false
	case addr >= 0x3100 && addr < 0x3110:
		return 0x3400 + addr - 0x3100, false
	case addr >= 0x3200 && addr < 0x3300:
		return 0x3d00 + addr - 0x3200, false
	case addr >= 0x1000 && addr < 0x4000:
		return 0x3fff00, false // nothing there
	}
	return addr, false
}

func (m *Machine) s110Read(addr uint32) uint16 {
	s := m.s110
	r := addr - 0x2000
	switch r {
	case 0x62: // DMA: never busy
		return 0x1fff
	case 0x63:
		return s.Reg[0x63]&0x3f | 0x0600
	case 0x65:
		return s.VRAM[s.vaddr(uint32(s.Reg[0x60]))]
	}
	return s.Reg[r]
}

func (m *Machine) s110Write(addr uint32, v uint16) {
	s := m.s110
	r := addr - 0x2000
	switch r {
	case 0x63: // interrupt enables (bits 0, 2, 4); 1s in bits 1, 3, 5 clear those flags
		s.Reg[0x63] = s.Reg[0x63]&0x2a&^(v&0x2a) | v&0x15
		m.updateIRQ()
		return
	case 0x62: // DMA from the processor's memory into the picture unit's
		n := uint32(v & 0x1fff)
		src := uint32(s.Reg[0x67])<<16 | uint32(s.Reg[0x66])
		dst := uint32(s.Reg[0x60])
		sstep, dstep := uint32(s.Reg[0x68]), uint32(s.Reg[0x64])
		for i := uint32(0); i < n; i++ {
			s.vwrite(dst, m.Read(src&0x3fffff))
			src += sstep
			dst += dstep
		}
		// the addresses move on; both segments go back to 0 (Blue's Room
		// copies its sprites from RAM setting only the low source word,
		// after copies from ROM segment 2)
		s.Reg[0x60], s.Reg[0x66] = uint16(dst), uint16(src)
		s.Reg[0x61], s.Reg[0x67] = 0, 0
		s.Reg[0x63] |= 0x02 // finished
		m.updateIRQ()
		return
	case 0x65: // one word, no stepping
		s.vwrite(uint32(s.Reg[0x60]), v)
		return
	}
	s.Reg[r] = v
}

// vaddr is where picture-unit word a is kept (the palette's 256 words
// repeat through 0x4000-0x7fff).
func (s *spg110) vaddr(a uint32) uint32 {
	a &= 0x7fff
	if a&0x4000 != 0 {
		return 0x4000 | a&0xff
	}
	if a >= 0x4000 {
		return 0
	}
	return a
}

func (s *spg110) vwrite(a uint32, v uint16) {
	i := s.vaddr(a)
	s.VRAM[i] = v
	if i >= 0x4000 {
		s.rgb[i&0xff] = hslRGB(v)
	}
}

// hslRGB converts a palette word: luminance in bits 10-15, saturation in
// 7-9, hue (88 steps round the colour wheel) in 0-6.
func hslRGB(v uint16) uint32 {
	l := float64(v>>10) / 63
	sat := float64(v>>7&7) / 7
	h := int(v & 0x7f)
	if h >= 88 {
		h -= 88
	}
	hue := math.Mod(float64(h)/88*6+1, 6) // hue 0 is a sixth of the way round from red
	c := (1 - math.Abs(2*l-1)) * sat
	x := c * (1 - math.Abs(math.Mod(hue, 2)-1))
	var r, g, b float64
	switch int(hue) {
	case 0:
		r, g = c, x
	case 1:
		r, g = x, c
	case 2:
		g, b = c, x
	case 3:
		g, b = x, c
	case 4:
		r, b = x, c
	default:
		r, b = c, x
	}
	mo := l - c/2
	cv := func(f float64) uint32 { return uint32(math.Max(0, math.Min(255, (f+mo)*255+0.5))) }
	return cv(r)<<16 | cv(g)<<8 | cv(b)
}

// s110Line runs the picture unit's end of a screen line: draw it, and the
// blanking and raster interrupts.
func (m *Machine) s110Line(line int) {
	s := m.s110
	if line >= 1 && line <= ScreenH {
		m.s110Render(line - 1)
	}
	if line == ScreenH {
		s.Reg[0x63] |= 0x08 // vertical blanking
	}
	if s.Reg[0x37] < 320 && s.Reg[0x36] < 240 && uint16(line) == s.Reg[0x36] {
		s.Reg[0x63] |= 0x20
	}
}

// s110IRQ reports the picture unit's interrupt (IRQ 0).
func (m *Machine) s110IRQ() bool {
	r := m.s110.Reg[0x63]
	return r&0x01 != 0 && r&0x02 != 0 || r&0x04 != 0 && r&0x08 != 0 || r&0x10 != 0 && r&0x20 != 0
}

func (m *Machine) s110Render(y int) {
	s := m.s110
	var line [ScreenW]uint32
	bg := s.rgb[0]
	for i := range line {
		line[i] = bg
	}
	for pri := uint16(0); pri < 4; pri++ {
		m.s110Page(&line, y, 0x10, pri)
		m.s110Page(&line, y, 0x16, pri)
		m.s110Sprites(&line, y, pri)
	}
	o := y * ScreenW * 4
	dst := m.frame[o : o+ScreenW*4]
	for x, c := range line {
		dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = byte(c>>16), byte(c>>8), byte(c), 255
	}
}

// transparent reports whether pen (palette index; v the tile's own colour
// number) is see-through: its bank's control word (0x2050 + bank) names
// one of its colours as clear, or, naming none, colour 0 of a tile is.
func (s *spg110) transparent(pen uint32, v uint32) bool {
	c := s.Reg[0x50+(pen>>4&0xf)]
	if c&0x10 == 0 { // none named: the tile's colour 0 is
		return v == 0
	}
	return pen&0xf == uint32(c&0xf)
}

// s110Tile draws row row of a tile at x.
func (m *Machine) s110Tile(line *[ScreenW]uint32, x int, tile uint32, row int, attr uint16, pal uint32, flipX, flipY bool) {
	s := m.s110
	bpp := uint32(attr&3)*2 + 2
	tw := 8 << (attr >> 4 & 3)
	th := 8 << (attr >> 6 & 3)
	if flipY {
		row = th - 1 - row
	}
	wordsPerRow := bpp * uint32(tw) / 16
	base := uint32(s.Reg[0x20]) * 0x40

	addr := base + tile*wordsPerRow*uint32(th) + wordsPerRow*uint32(row)
	bank := pal << 4
	if bpp == 8 {
		bank = 0
	}
	var bits, nbits uint32
	for i := 0; i < tw; i++ {
		if nbits < bpp {
			w := m.Read(addr & 0x3fffff) // not byte-swapped, unlike the SPG2xx
			addr++
			bits |= uint32(w) << (16 - nbits)
			nbits += 16
		}
		v := bits >> (32 - bpp)
		bits <<= bpp
		nbits -= bpp
		px := x + i
		if flipX {
			px = x + tw - 1 - i
		}
		if px < 0 || px >= ScreenW {
			continue
		}
		pen := (bank + v) & 0xff
		if !s.transparent(pen, v) {
			line[px] = s.rgb[pen]
		}
	}
}

func (m *Machine) s110Page(line *[ScreenW]uint32, y int, reg int, pri uint16) {
	s := m.s110
	r := s.Reg[reg : reg+6]
	attr, ctrl := r[2], r[3]
	if ctrl&8 == 0 {
		return
	}
	regset := ctrl&2 != 0
	if regset && attr>>12&3 != pri {
		return
	}
	tw := 8 << (attr >> 4 & 3)
	th := 8 << (attr >> 6 & 3)
	tilesX := 512 / tw
	by := (y + int(r[1]&0xff)) & 0xff
	y0, row := by/th, by%th
	xs := int(r[0] & 0x1ff)
	for t := 0; t <= ScreenW/tw+1; t++ {
		bx := (xs + t*tw) & 0x1ff
		x0 := bx / tw
		idx := uint32(y0*tilesX + x0)
		if ctrl&4 != 0 { // wallpaper: the first entry everywhere
			idx = 0
		}
		tile := uint32(s.VRAM[s.vaddr(uint32(r[4])+idx)])
		if tile == 0 {
			continue
		}
		a, pal := attr, uint32(attr>>8&0xf)
		flipX, flipY := attr&4 != 0, attr&8 != 0
		if !regset { // each tile's own byte in the attribute map
			w := s.VRAM[s.vaddr(uint32(r[5])+idx/2)]
			b := w >> 8 // even tiles the high byte, odd the low
			if idx&1 != 0 {
				b = w & 0xff
			}
			if b>>4&3 != pri {
				continue
			}
			pal = uint32(b & 0xf)
			flipX, flipY = b&0x40 != 0, b&0x80 != 0
		}
		x := t*tw - (xs & (tw - 1))
		m.s110Tile(line, x, tile, row, a, pal, flipX, flipY)
	}
}

func (m *Machine) s110Sprites(line *[ScreenW]uint32, y int, pri uint16) {
	s := m.s110
	for i := 0; i < 256; i++ {
		tile := uint32(s.VRAM[0x2000+i])
		if tile == 0 {
			continue
		}
		a1, a2 := s.VRAM[0x2100+i], s.VRAM[0x2200+i]
		if a2>>12&3 != pri {
			continue
		}
		tw := 8 << (a2 >> 4 & 3)
		th := 8 << (a2 >> 6 & 3)
		sx, sy := int(a1>>8), int(a1&0xff)
		if a2&0x8000 == 0 {
			sy += 0x100
		}
		if a2&0x4000 == 0 {
			sx += 0x100
		}
		sy = 0x1ff - sy - 127
		sx -= 96
		sx = (sx - tw/2) & 0x1ff
		sy = (sy - th/2) & 0x1ff
		row := (y - sy) & 0x1ff
		if row >= th {
			continue
		}
		if sx >= 0x100+ScreenW/2 { // wrapped: off the left edge
			sx -= 0x200
		}
		m.s110Tile(line, sx, tile, row, a2, uint32(a2>>8&0xf), a2&4 != 0, a2&8 != 0)
	}
}

// s110Save appends the picture unit to a state; s110Load reads it back.
func (s *spg110) save(dst []byte) []byte {
	dst = append(dst, "S110"...)
	for _, w := range s.Reg {
		dst = binary.LittleEndian.AppendUint16(dst, w)
	}
	for _, w := range s.VRAM {
		dst = binary.LittleEndian.AppendUint16(dst, w)
	}
	return dst
}

const s110StateLen = 4 + 2*(0x300+0x4100)

func (s *spg110) load(b []byte) {
	b = b[4:]
	for i := range s.Reg {
		s.Reg[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	b = b[2*len(s.Reg):]
	for i := range s.VRAM {
		s.VRAM[i] = binary.LittleEndian.Uint16(b[2*i:])
		if i >= 0x4000 {
			s.rgb[i&0xff] = hslRGB(s.VRAM[i])
		}
	}
}
