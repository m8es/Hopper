package pixter

import "encoding/binary"

// The colour LCD controller at 0xffff4000 (PL110-like): Timing0 0x00
// (pixels per line = (bits 7:2 + 1) * 16), Timing1 0x04 (lines = bits
// 9:0 + 1), Timing2 0x08, UPBASE 0x10, LPBASE 0x14, INTREN 0x18, CTRL
// 0x1c (bit 0 enable, bits 3:1 log2 bits per pixel, bit 11 power),
// STATUS 0x20, INTERRUPT 0x24, the palette at 0x200 (two 16-bit
// entries a word: red 4:0, green 9:5, blue 14:10).

const (
	ScreenW = 160
	ScreenH = 160
)

type lcd struct {
	reg [0x40]uint32
	pal [256]uint16

	cplStride bool // line length from TIMING2's CPL (LH79524)
}

func (l *lcd) reset() { *l = lcd{cplStride: l.cplStride} }

func (l *lcd) read(o uint32) uint32 {
	if o >= 0x200 && o < 0x400 {
		i := (o - 0x200) / 2 &^ 1
		return uint32(l.pal[i]) | uint32(l.pal[i+1])<<16
	}
	if o < 0x100 {
		return l.reg[o/4]
	}
	return 0
}

func (l *lcd) write(o, v uint32) {
	if o >= 0x200 && o < 0x400 {
		i := (o - 0x200) / 2 &^ 1
		l.pal[i] = uint16(v)
		l.pal[i+1] = uint16(v >> 16)
		return
	}
	if o < 0x100 {
		switch o {
		case 0x20: // STATUS: write 1 to clear
			l.reg[0x20/4] &^= v
		default:
			l.reg[o/4] = v
		}
	}
}

func (l *lcd) size() (w, h int) {
	w = int(l.reg[0]>>2&0x3f+1) * 16
	h = int(l.reg[1]&0x3ff) + 1
	return
}

// Frame renders the screen as RGBA (ScreenW x ScreenH).
func (m *Color) Frame(dst []byte) { m.lcd.render(dst, ScreenW, ScreenH, m.read8, m.read16) }

// render draws the panel (sw x sh of it) as RGBA, reading video memory
// through rd8 and rd16.
func (l *lcd) render(dst []byte, ScreenW, ScreenH int, rd8 func(uint32) byte, rd16 func(uint32) uint16) {
	for i := range dst {
		dst[i] = 0
	}
	if l.reg[0x1c/4]&1 == 0 {
		return
	}
	w, h := l.size()
	if w > ScreenW {
		w = ScreenW
	}
	if h > ScreenH {
		h = ScreenH
	}
	bpp := uint(1) << (l.reg[0x1c/4] >> 1 & 7)
	base := l.reg[0x10/4]
	var rgb [256][3]byte
	for i, c := range l.pal {
		r, g, b := c&31, c>>5&31, c>>10&31
		rgb[i] = [3]byte{byte(r<<3 | r>>2), byte(g<<3 | g>>2), byte(b<<3 | b>>2)}
	}
	fw, _ := l.size()
	if l.reg[0x1c/4]&0x20 != 0 && l.cplStride {
		// TFT: each line is CPL+1 (TIMING2 bits 25:16) pixels long; the
		// Pixter Multimedia sets 162 for a 160-pixel panel.
		if c := int(l.reg[2]>>16&0x3ff) + 1; c > fw {
			fw = c
		}
	}
	stride := uint32(fw) * uint32(bpp) / 8
	for y := 0; y < h; y++ {
		row := base + uint32(y)*stride
		for x := 0; x < w; x++ {
			o := (y*ScreenW + x) * 4
			switch bpp {
			case 16:
				v := rd16(row + uint32(x)*2)
				r, g, b := v&31, v>>5&31, v>>10&31
				dst[o], dst[o+1], dst[o+2] = byte(r<<3|r>>2), byte(g<<3|g>>2), byte(b<<3|b>>2)
			default:
				bit := uint32(x) * uint32(bpp)
				by := rd8(row + bit/8)
				// PL110 packs little-endian pixels within a byte.
				idx := by >> (bit & 7) & (1<<bpp - 1)
				c := rgb[idx]
				dst[o], dst[o+1], dst[o+2] = c[0], c[1], c[2]
			}
			dst[o+3] = 255
		}
	}
}

func (m *Color) read8(a uint32) byte {
	if o, ok := m.pageMap(a, false); ok {
		return m.ram[o]
	}
	return 0
}

func (m *Color) read16(a uint32) uint16 {
	if o, ok := m.pageMap(a, false); ok && int(o)+1 < len(m.ram) {
		return binary.LittleEndian.Uint16(m.ram[o:])
	}
	return 0
}
