package zippity

// The Zippity's sprites (read from how its system software builds them):
// 512 entries of 32 bytes at PPU 0x2000, with sprite control at PPU 0x108
// (bit 0 on, bits 8-15 the count in fours of entries). An entry:
//
//	+0   halfword: picture address bits 0-15 (a byte address in RAM)
//	+2   halfword: left edge  } from the corner unit (see corners)
//	+4   halfword: top edge   }
//	+6   halfword: b0-1 colour depth (3: 8 bits a pixel), b2-3 flips,
//	     b4-5 width and b6-7 height (8 << n), b8-11 palette, b12-13 depth,
//	     b15 palette bit 5
//	+8   byte: b0-6 picture address bits 16-22, b7 palette bit 4
//	+9   byte: b0-5 opacity (63 solid)
//	+10, +12, +14: right and bottom edges (corners)
//
// The software hands the PPU each sprite's four corners at 0x300-0x31C
// (x from -320 to 320 left to right, y upward) and reads five halfwords
// back from 0x320-0x330 into the entry. What the real unit returns there is
// not known; Hopper returns the screen rectangle the corners span, and
// draws sprites into it.

const (
	ppuCorners = 0x300
	ppuCornOut = 0x320
)

// corners works out the rectangle of the corners written to 0x300-0x31C.
func (m *Machine) corners() {
	var x, y [4]int
	for k := 0; k < 4; k++ {
		x[k] = int(int16(m.ppu[ppuCorners/4+2*k])) + ScreenW/2
		y[k] = 255 - int(int16(m.ppu[ppuCorners/4+2*k+1]))
	}
	x0, y0, x1, y1 := x[0], y[0], x[0], y[0]
	for k := 1; k < 4; k++ {
		x0, x1 = min(x0, x[k]), max(x1, x[k])
		y0, y1 = min(y0, y[k]), max(y1, y[k])
	}
	o := ppuCornOut / 4
	m.ppu[o], m.ppu[o+1], m.ppu[o+2], m.ppu[o+3], m.ppu[o+4] = uint32(x0)&0xFFFF, uint32(y0)&0xFFFF, uint32(x1)&0xFFFF, uint32(y1)&0xFFFF, 0
}

func rgb555(v uint32) uint32 {
	r, g, b := v>>10&31, v>>5&31, v&31
	return (r<<3|r>>2)<<16 | (g<<3|g>>2)<<8 | (b<<3 | b>>2)
}

// drawSprites draws the sprites of one depth into pix (w wide).
func (m *Machine) drawSprites(pix []uint32, w int, depth uint32) {
	ctrl := m.ppu[0x108/4]
	if ctrl&1 == 0 {
		return
	}
	h := len(pix) / w
	n := int(ctrl>>8&0xFF) * 4
	if n == 0 || n > 512 {
		n = 512
	}
	for i := 0; i < n; i++ {
		e := m.ppu[0x2000/4+8*i : 0x2000/4+8*i+8]
		a0 := e[1] >> 16
		if a0>>12&3 != depth {
			continue
		}
		addr := e[0]&0xFFFF | (e[2]&0x7F)<<16
		if addr == 0 {
			continue
		}
		alpha := e[2] >> 8 & 63
		if alpha == 0 {
			continue
		}
		sw, sh := 8<<(a0>>4&3), 8<<(a0>>6&3)
		x0, y0 := int(int16(e[0]>>16)), int(int16(e[1]))
		x1, y1 := int(int16(e[2]>>16)), int(int16(e[3]))
		if x1 < x0 || y1 < y0 {
			continue
		}
		bpp := []int{2, 4, 6, 8}[a0&3]
		// the palette, in 16-colour steps: a0 bits 8-11, with bit 4 from
		// +8 bit 7 and bit 5 from a0 bit 15
		palBase := int(a0>>8&15|(e[2]>>7&1)<<4|(a0>>15&1)<<5) * 16
		if bpp == 8 {
			palBase = int(a0>>8&1) * 256
		}
		if bpp < 8 {
			palBase = int(a0>>8&15) << bpp
		}
		flipX, flipY := a0&4 != 0, a0&8 != 0
		dw, dh := x1-x0+1, y1-y0+1
		for dy := 0; dy < dh; dy++ {
			sy := y0 + dy
			if sy < 0 || sy >= h {
				continue
			}
			ty := dy * sh / dh
			if flipY {
				ty = sh - 1 - ty
			}
			for dx := 0; dx < dw; dx++ {
				sx := x0 + dx
				if sx < 0 || sx >= w {
					continue
				}
				tx := dx * sw / dw
				if flipX {
					tx = sw - 1 - tx
				}
				bit := (ty*sw + tx) * bpp
				o := memAt(addr + uint32(bit>>3))
				if int(o) >= len(m.mem) {
					continue
				}
				var idx int
				if bpp == 8 {
					idx = int(m.mem[o])
				} else {
					v := int(m.mem[o])
					if o+1 < uint32(len(m.mem)) {
						v |= int(m.mem[o+1]) << 8
					}
					idx = v >> (bit & 7) & (1<<bpp - 1)
				}
				pe := palBase + idx
				pv := m.ppu[0x1000/4+pe/2] >> (16 * (pe & 1)) & 0xFFFF
				if pv&0x8000 != 0 {
					continue
				}
				c := rgb555(pv)
				if alpha < 63 {
					c = blend(pix[sy*w+sx], c, alpha)
				}
				pix[sy*w+sx] = c
			}
		}
	}
}

func blend(dst, src, a uint32) uint32 {
	var out uint32
	for sh := uint32(0); sh < 24; sh += 8 {
		d, s := dst>>sh&0xFF, src>>sh&0xFF
		out |= (d*(63-a) + s*a) / 63 << sh
	}
	return out
}
