package gpl32900

// Screen size of the InnoTab 2 panel.
const (
	ScreenW = 480
	ScreenH = 272
)

// Frame draws what the display controller shows into pix (ScreenW x
// ScreenH, 0xRRGGBB): the primary layer (RGB565/555/888 or YCbCr 4:2:2)
// with the two OSD layers (16-bit) over it.
func (m *Machine) Frame(pix []uint32) {
	r := &m.disp.r
	ctrl := r[0xfc/4]
	switch {
	case ctrl>>30 == 0:
		clear(pix)
	case m.ppu.haveFrame && r[0x10/4] == m.ppu.lastFB && len(m.ppu.pix) == len(pix):
		copy(pix, m.ppu.pix) // the PPU's own picture, at full colour
	default:
		m.drawPrimary(pix)
	}
	for l := 0; l < 2; l++ {
		m.drawOSD(pix, l)
	}
}

func clampByte(v int32) uint32 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint32(v)
}

func yuv(y, u, v int32) uint32 {
	c, d, e := y, u-128, v-128
	return clampByte(c+(359*e)>>8)<<16 | clampByte(c-(88*d+183*e)>>8)<<8 | clampByte(c+(454*d)>>8)
}

func rgb565(p uint32) uint32 {
	r, g, b := p>>11&31, p>>5&63, p&31
	return (r<<3|r>>2)<<16 | (g<<2|g>>4)<<8 | (b<<3 | b>>2)
}

func rgb555(p uint32) uint32 {
	r, g, b := p>>10&31, p>>5&31, p&31
	return (r<<3|r>>2)<<16 | (g<<3|g>>2)<<8 | (b<<3 | b>>2)
}

func (m *Machine) drawPrimary(pix []uint32) {
	r := &m.disp.r
	addr, pitch := r[0x10/4], r[0x14/4]&0xffff
	w, h := int(r[0x18/4]>>16&0xfff), int(r[0x18/4]&0xfff)
	fmtReg := r[0xf0/4]
	yc := fmtReg>>2&1 != 0
	typ := fmtReg & 3
	ram := m.RAM
	flip := r[0x98/4] // bit 0: upside down (OpenVG draws bottom-up), bit 1: mirrored
	for y := 0; y < ScreenH; y++ {
		row := pix[y*ScreenW : (y+1)*ScreenW]
		if y >= h {
			clear(row)
			continue
		}
		sy := y
		if flip&1 != 0 {
			sy = h - 1 - y
		}
		o := addr + uint32(sy)*pitch
		for x := 0; x < ScreenW; x++ {
			if x >= w {
				row[x] = 0
				continue
			}
			var c uint32
			switch {
			case yc: // Y0 Cb Y1 Cr
				q := o + uint32(x&^1)*2
				if uint64(q)+4 > uint64(len(ram)) {
					break
				}
				yy := ram[q+uint32(x&1)*2]
				c = yuv(int32(yy), int32(ram[q+1]), int32(ram[q+3]))
			case typ == 2: // RGB888
				q := o + uint32(x)*3
				if uint64(q)+3 > uint64(len(ram)) {
					break
				}
				c = uint32(ram[q+2])<<16 | uint32(ram[q+1])<<8 | uint32(ram[q])
			default:
				q := o + uint32(x)*2
				if uint64(q)+2 > uint64(len(ram)) {
					break
				}
				p := uint32(ram[q]) | uint32(ram[q+1])<<8
				if typ == 1 {
					c = rgb555(p)
				} else {
					c = rgb565(p)
				}
			}
			row[x] = c
		}
		if flip&2 != 0 {
			for i, j := 0, min(w, ScreenW)-1; i < j; i, j = i+1, j-1 {
				row[i], row[j] = row[j], row[i]
			}
		}
	}
}

// drawOSD lays OSD layer l over pix: 16-bit pixels at the layer's place,
// with a colour key, a constant alpha or both.
func (m *Machine) drawOSD(pix []uint32, l int) {
	r := &m.disp.r
	base := uint32(0x30 / 4)
	if l == 1 {
		base = 0x50 / 4
	}
	fmtReg, ctrl := r[0x40/4], r[0x44/4]
	if l == 1 {
		fmtReg, ctrl = r[0x48/4], r[0x4c/4]
	}
	if ctrl>>31 == 0 || ctrl>>12&3 != 0 { // off, or not 16 bits a pixel
		return
	}
	addr, pitch := r[base], r[base+1]&0xffff
	w, h := int(r[base+2]>>16&0xfff), int(r[base+2]&0xfff)
	ox, oy := int(r[base+3]>>16&0xfff), int(r[base+3]&0xfff)
	pf := fmtReg >> 30
	key := fmtReg & 0xffff
	mode := fmtReg >> 24 & 3 // 0 per pixel, 1 colour key, 2 both
	constA := fmtReg>>27&1 != 0
	alpha := fmtReg >> 16 & 0xff
	useKey := mode == 1 || mode == 2
	blend := constA && alpha < 0x40
	ram := m.RAM
	for y := 0; y < h; y++ {
		sy := oy + y
		if sy >= ScreenH {
			break
		}
		o := addr + uint32(y)*pitch
		for x := 0; x < w; x++ {
			sx := ox + x
			if sx >= ScreenW {
				break
			}
			q := o + uint32(x)*2
			if uint64(q)+2 > uint64(len(ram)) {
				return
			}
			p := uint32(ram[q]) | uint32(ram[q+1])<<8
			if useKey && p == key {
				continue
			}
			var c uint32
			switch pf {
			case 1: // RGB5515: bit 5 is transparency
				if p&0x20 != 0 && mode != 1 {
					continue
				}
				c = rgb565(p &^ 0x20)
			case 2: // RGB1555
				if p&0x8000 == 0 && mode != 1 {
					continue
				}
				c = rgb555(p)
			default:
				c = rgb565(p)
			}
			d := &pix[sy*ScreenW+sx]
			if blend { // alpha out of 64
				*d = mix(*d, c, alpha)
			} else {
				*d = c
			}
		}
	}
}

func mix(a, b, k uint32) uint32 {
	var out uint32
	for s := uint(0); s < 24; s += 8 {
		x, y := a>>s&0xff, b>>s&0xff
		out |= (x*(64-k) + y*k) >> 6 << s
	}
	return out
}
