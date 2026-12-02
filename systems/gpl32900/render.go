package gpl32900

import "math"

// The PPU's drawing: four text layers (tiles or bitmaps, which may be
// rotated) and the sprites, by depth, into a 480x272 picture written to
// the frame buffer as YUYV (or RGB565).
//
// Facts used (from VTech's GPL kernel sources): text control bit 0 bitmap,
// 1 attributes in the register, 2 wallpaper, 3 enable, 5-6 mode (1:
// rotate), 7 high colour; attribute bits 0-1 colour, 2-3 flip, 4-5/6-7
// tile size, 8-11 palette, 12-13 depth, 14-16 layer size. A bitmap layer's
// number array holds one 32-bit address per line. Sine and cosine are
// 12-bit two's complement with 0x400 = 1.0. Sprites: 16 bytes each at
// 0x2000 (character number, X with rotation in bits 10-15, Y with zoom in
// bits 10-15, attribute 0, attribute 1 with the character number's high
// byte), positions measured from the middle of the screen with Y upward.

const (
	ppuW = ScreenW
	ppuH = ScreenH
)

// renderPPU draws one frame.
func (m *Machine) renderPPU() {
	p := &m.ppu
	r := &p.r
	en := r[ppuEnable]
	if en&1 == 0 {
		return
	}
	if len(p.pix) != ppuW*ppuH {
		p.pix = make([]uint32, ppuW*ppuH)
	}
	pix := p.pix
	clear(pix)
	for depth := uint32(0); depth < 4; depth++ {
		for l := 0; l < 4; l++ {
			m.drawText(pix, l, depth)
		}
		m.drawSprites(pix, depth)
	}
	p.lastFB = r[ppuFboAddr]
	p.haveFrame = true
	m.writeFB(pix, r[ppuFboAddr], en)
}

// textRegs gives the register numbers of text layer l (0-3 = text 1-4).
type textRegs struct{ x, y, attr, ctrl, num, attrPtr, seg, cos, sin uint32 }

var textLayers = [4]textRegs{
	{0x40 / 4, 0x44 / 4, 0x48 / 4, 0x4c / 4, 0x50 / 4, 0x54 / 4, 0x80 / 4, 0x348 / 4, 0x34c / 4},
	{0x58 / 4, 0x5c / 4, 0x60 / 4, 0x64 / 4, 0x68 / 4, 0x6c / 4, 0x84 / 4, 0x358 / 4, 0x35c / 4},
	{0x00 / 4, 0x04 / 4, 0x10 / 4, 0x14 / 4, 0x18 / 4, 0x1c / 4, 0x8c / 4, 0x800 / 4, 0x804 / 4},
	{0x20 / 4, 0x24 / 4, 0x30 / 4, 0x34 / 4, 0x38 / 4, 0x3c / 4, 0x90 / 4, 0xa0 / 4, 0xa4 / 4},
}

// trig turns a sine or cosine register into a value scaled by 1024.
func trig(v uint32) int {
	x := int(v & 0xfff)
	if x&0x800 != 0 {
		x -= 0x1000
	}
	if v&0x1000 != 0 {
		x <<= 6
	}
	return x
}

func (m *Machine) word(a uint32) uint32 {
	if a+4 > uint32(len(m.RAM)) {
		return 0
	}
	return uint32(m.RAM[a]) | uint32(m.RAM[a+1])<<8 | uint32(m.RAM[a+2])<<16 | uint32(m.RAM[a+3])<<24
}

func (m *Machine) drawText(pix []uint32, l int, depth uint32) {
	r := &m.ppu.r
	t := textLayers[l]
	ctrl, attr := r[t.ctrl], r[t.attr]
	if ctrl&8 == 0 || attr>>12&3 != depth {
		return
	}
	if ctrl&1 == 0 {
		m.drawTiles(pix, t, ctrl, attr)
		return
	}
	size := attr >> 14 & 7
	lw := uint32(512) << ((size + 1) / 2) // 512x256, 512x512, 1024x512, ...
	lh := uint32(256) << (size / 2)
	if size == 0 {
		lw, lh = 512, 256
	}
	xpos, ypos := int(int32(r[t.x]<<20)>>20), int(int32(r[t.y]<<20)>>20)
	rotate := ctrl>>5&3 == 1
	cs, sn := 1024, 0
	if rotate {
		cs, sn = trig(r[t.cos]), trig(r[t.sin])
	}
	rgba := m.ppu.r[0x1f8/4]&4 != 0
	hi := ctrl&0x80 != 0
	color := attr & 3
	bpp := uint32(2)
	if hi && color == 2 && rgba {
		bpp = 4
	}
	if !hi {
		return // palette bitmaps: not used yet
	}
	num := r[t.num]
	for sy := 0; sy < ppuH; sy++ {
		row := pix[sy*ppuW : (sy+1)*ppuW]
		for sx := 0; sx < ppuW; sx++ {
			var lx, ly int
			if rotate {
				// about pixel centres
				lx = xpos + (cs*(2*sx+1)+sn*(2*sy+1))>>11
				ly = ypos + (-sn*(2*sx+1)+cs*(2*sy+1))>>11
			} else {
				lx, ly = sx+xpos, sy+ypos
			}
			ux, uy := uint32(lx)&(lw-1), uint32(ly)&(lh-1)
			line := m.word(num + uy*4)
			a := line + ux*bpp
			var c uint32
			if bpp == 4 {
				v := m.word(a)
				al := v & 0xff
				if al == 0 {
					continue
				}
				c = rgbaColor(v)
				if al < 0xff {
					c = blend(row[sx], c, al)
				}
			} else {
				if a+2 > uint32(len(m.RAM)) {
					continue
				}
				v := uint32(m.RAM[a]) | uint32(m.RAM[a+1])<<8
				switch color {
				case 0: // RGB1555
					if v&0x8000 == 0 {
						continue
					}
					c = rgb555(v)
				default:
					c = rgb565(v)
				}
			}
			row[sx] = c
		}
	}
}

// rgbaColor turns a PPU RGBA word (alpha in the low byte) into 0xRRGGBB.
func rgbaColor(v uint32) uint32 {
	return v >> 8
}

func blend(dst, src, a uint32) uint32 {
	var out uint32
	for s := uint(0); s < 24; s += 8 {
		d, c := dst>>s&0xff, src>>s&0xff
		out |= (d*(255-a) + c*a) / 255 << s
	}
	return out
}

func (m *Machine) drawSprites(pix []uint32, depth uint32) {
	r := &m.ppu.r
	ctrl := r[0x108/4]
	if ctrl&1 == 0 {
		return
	}
	rgba := r[0x1f8/4]&8 != 0
	seg := r[0x88/4]
	rotOn, zoomOn := ctrl&0x40 != 0, ctrl&0x80 != 0
	count := int(ctrl>>8&0xff) * 4 // the count is in fours
	if count == 0 {
		count = 1024
	}
	for i := 0; i < min(count, 1024); i++ {
		base := 0x2000/4 + i*4
		w0, w1, w2 := r[base], r[base+1], r[base+2]
		if w0 == 0 && w1 == 0 && w2 == 0 {
			continue
		}
		a0, a1 := w1>>16, w2&0xffff
		if a0>>12&3 != depth {
			continue
		}
		cn := (a1&0x7f)<<16 | w0&0xffff // bit 7 of a1 picks the palette bank
		if cn == 0 && ctrl&0x10 == 0 {
			continue
		}
		px, py := w0>>16, w1&0xffff
		x := int(int32(px<<22) >> 22)
		y := int(int32(py<<22) >> 22)
		w := 8 << (a0 >> 4 & 3)
		h := 8 << (a0 >> 6 & 3)
		// the extended attribute (a word a sprite at 0x6000): bit 18 picks
		// the large sizes, 32 to 256
		if ctrl&(1<<20) != 0 && r[0x6000/4+i]>>18&1 != 0 {
			w, h = 32<<(a0>>4&3), 32<<(a0>>6&3)
		}
		rot, zoom := 0, 0
		if rotOn {
			rot = int(px >> 10)
		}
		if zoomOn {
			zoom = int(py >> 10)
		}
		color := a0 & 3
		bpp := []int{2, 4, 6, 8}[color]
		if color == 3 && rgba {
			bpp = 32
		}
		src := seg + cn*16
		bank := (a0>>15&1)<<1 | (a1 >> 7 & 1)
		palOff := uint32(0)
		if bpp < 8 {
			palOff = (a0 >> 8 & 0xf) << 4
		}
		pal := r[0x1000/4+bank*256:]
		// The flip bits read inverted: VTech's menus set both on every
		// sprite, and their pictures are stored the right way up for the
		// screen ("Yes" and "No" in the Guest box, unrotated, show so only
		// unflipped; quarter-turned text agrees).
		flipX, flipY := a0&4 == 0, a0&8 == 0
		// where the sprite's middle lands on the screen
		cx := float64(ppuW/2) + float64(x)
		// The vertical middle is line 128, not 136: the clock screen's
		// 272-line panel (16 + 4x64 lines of sprites) fills the screen
		// exactly only so, while its widths fill 0-480 from x = 240.
		cy := 127 - float64(y)
		ang := float64(rot) * 2 * math.Pi / 64 // steps of 1/64 turn
		sin, cos := math.Sincos(ang)
		scale := 1.0
		if zoom != 0 {
			scale = float64(zoom) / 32
		}
		sp := spr{src: src, w: w, h: h, bpp: bpp, pal: pal, palOff: palOff}
		if (zoom == 0 || zoom == 32) && rot%16 == 0 && !generalSprites {
			// a quarter turn at full size, as the menus use: whole pixels
			m.spriteQuarter(pix, &sp, int(cx), int(cy), rot/16%4, flipX, flipY)
			continue
		}
		ext := int(float64(max(w, h))*scale*0.75) + 2
		for sy := max(0, int(cy)-ext); sy < min(ppuH, int(cy)+ext); sy++ {
			for sx := max(0, int(cx)-ext); sx < min(ppuW, int(cx)+ext); sx++ {
				dx, dy := float64(sx)+0.5-cx, float64(sy)+0.5-cy
				// back from the screen into the sprite
				ux := (cos*dx + sin*dy) / scale
				uy := (-sin*dx + cos*dy) / scale
				tx, ty := int(ux+float64(w)/2), int(uy+float64(h)/2)
				if ux+float64(w)/2 < 0 || uy+float64(h)/2 < 0 || tx >= w || ty >= h {
					continue
				}
				if flipX {
					tx = w - 1 - tx
				}
				if flipY {
					ty = h - 1 - ty
				}
				m.spritePixel(&pix[sy*ppuW+sx], &sp, tx, ty)
			}
		}
	}
}

// writeFB stores the picture in the frame buffer: YUYV when the PPU is set
// for it (as the InnoTab's menus are), otherwise RGB565.
func (m *Machine) writeFB(pix []uint32, fb, en uint32) {
	yuv := en>>8&1 != 0
	for i := 0; i < ppuW*ppuH; i += 2 {
		a := fb + uint32(i)*2
		if a+4 > uint32(len(m.RAM)) {
			return
		}
		c0, c1 := pix[i], pix[i+1]
		if !yuv {
			v0, v1 := to565(c0), to565(c1)
			m.RAM[a], m.RAM[a+1], m.RAM[a+2], m.RAM[a+3] = byte(v0), byte(v0>>8), byte(v1), byte(v1>>8)
			continue
		}
		y0, u0, v0 := toYUV(c0)
		y1, u1, v1 := toYUV(c1)
		m.RAM[a], m.RAM[a+1], m.RAM[a+2], m.RAM[a+3] = y0, byte((int(u0)+int(u1))/2), y1, byte((int(v0)+int(v1))/2)
	}
}

func to565(c uint32) uint32 {
	return (c>>19&31)<<11 | (c>>10&63)<<5 | c>>3&31
}

func toYUV(c uint32) (y, u, v byte) {
	r, g, b := int(c>>16&0xff), int(c>>8&0xff), int(c&0xff)
	yy := (77*r + 150*g + 29*b) >> 8
	uu := ((-43*r - 85*g + 128*b) >> 8) + 128
	vv := ((128*r - 107*g - 21*b) >> 8) + 128
	return byte(yy), byte(min(max(uu, 0), 255)), byte(min(max(vv, 0), 255))
}

// ReplayPPU loads PPU registers saved earlier and draws a frame from them
// (with RAM as it is), for testing the drawing on its own.
func (m *Machine) ReplayPPU(regs []uint32) {
	copy(m.ppu.r[:], regs)
	m.renderPPU()
}

// ShowPPU points the display at the PPU's last frame (for ReplayPPU).
func (m *Machine) ShowPPU() {
	m.disp.r[0x10/4] = m.ppu.lastFB
	m.disp.r[0xfc/4] = 2 << 30
	m.disp.r[0xf0/4] = 4
	m.disp.r[0x14/4] = ppuW * 2
	m.disp.r[0x18/4] = ppuW<<16 | ppuH
}

// spr is a sprite being drawn: its pixels and colours.
type spr struct {
	src       uint32
	w, h, bpp int
	pal       []uint32
	palOff    uint32
}

// spritePixel draws the sprite's pixel (tx, ty) over *d.
func (m *Machine) spritePixel(d *uint32, sp *spr, tx, ty int) {
	if sp.bpp == 32 {
		v := m.word(sp.src + uint32(ty*sp.w+tx)*4)
		al := v & 0xff
		if al == 0 {
			return
		}
		c := rgbaColor(v)
		if al < 0xff {
			c = blend(*d, c, al)
		}
		*d = c
		return
	}
	// palette pixels, packed from the top bit of each byte
	bit := uint32(ty*sp.w+tx) * uint32(sp.bpp)
	a := sp.src + bit/8
	if a+2 > uint32(len(m.RAM)) {
		return
	}
	word := uint32(m.RAM[a])<<8 | uint32(m.RAM[a+1])
	idx := word >> (16 - uint32(sp.bpp) - bit%8) & (1<<sp.bpp - 1)
	pv := sp.pal[(sp.palOff+idx)&0xff]
	if pv&0x8000 != 0 {
		return // transparent
	}
	*d = rgb555(pv)
}

// spriteQuarter draws a full-size sprite turned q quarter turns (the
// rotation field / 16) about its middle (cx, cy), the same pixels
// the general path picks, without its arithmetic.
func (m *Machine) spriteQuarter(pix []uint32, sp *spr, cx, cy, q int, flipX, flipY bool) {
	w, h := sp.w, sp.h
	sw, sh := w, h
	if q&1 != 0 {
		sw, sh = h, w
	}
	x0, y0 := cx-sw/2, cy-sh/2
	for sy := max(0, y0); sy < min(ppuH, y0+sh); sy++ {
		dy := sy - cy // screen offset from the middle (pixel centres are +0.5)
		for sx := max(0, x0); sx < min(ppuW, x0+sw); sx++ {
			dx := sx - cx
			var tx, ty int
			switch q {
			case 0:
				tx, ty = dx+w/2, dy+h/2
			case 1:
				tx, ty = dy+w/2, -dx-1+h/2
			case 2:
				tx, ty = -dx-1+w/2, -dy-1+h/2
			default:
				tx, ty = -dy-1+w/2, dx+h/2
			}
			if uint(tx) >= uint(w) || uint(ty) >= uint(h) {
				continue
			}
			if flipX {
				tx = w - 1 - tx
			}
			if flipY {
				ty = h - 1 - ty
			}
			m.spritePixel(&pix[sy*ppuW+sx], sp, tx, ty)
		}
	}
}

// generalSprites makes every sprite take the general (rotating) path; the
// tests compare the two.
var generalSprites bool

// drawTiles draws a text layer in tile mode. Its map (the number register)
// holds each tile's address as a 32-bit word, 16 to a row (TMNT's sewers:
// 32 x 32 tiles of 8-bit palette pixels, palette bank 0, bit 15 of a
// colour meaning see-through); a zero entry is an empty tile. The layer
// turns as the bitmap layers do (ctrl bits 5-6 = 1, with its cos/sin).
func (m *Machine) drawTiles(pix []uint32, t textRegs, ctrl, attr uint32) {
	r := &m.ppu.r
	tw, th := 8<<(attr>>4&3), 8<<(attr>>6&3)
	bpp := []int{2, 4, 6, 8}[attr&3]
	palOff := uint32(0)
	if bpp < 8 {
		palOff = (attr >> 8 & 0xf) << 4
	}
	sp := spr{w: tw, h: th, bpp: bpp, pal: r[0x1000/4:], palOff: palOff}
	const cols, rows = 16, 64
	lw, lh := cols*tw, rows*th
	num := r[t.num]
	xpos, ypos := int(int32(r[t.x]<<20)>>20), int(int32(r[t.y]<<20)>>20)
	rotate := ctrl>>5&3 == 1
	cs, sn := 1024, 0
	if rotate {
		cs, sn = trig(r[t.cos]), trig(r[t.sin])
	}
	// layer position of pixel centre (sx, sy), times 2048: stepped along
	// each row (the same sums as the bitmap layers' turned path)
	if !rotate {
		cs, sn = 1024, 0
	}
	pal := sp.pal
	for sy := 0; sy < ppuH; sy++ {
		row := pix[sy*ppuW : (sy+1)*ppuW]
		fx := xpos<<11 + cs + sn*(2*sy+1)
		fy := ypos<<11 - sn + cs*(2*sy+1)
		lastKey, tile := -1, uint32(0)
		for sx := 0; sx < ppuW; sx++ {
			lx, ly := (fx>>11)&(lw-1), (fy>>11)&(lh-1)
			fx += 2 * cs
			fy -= 2 * sn
			if key := (ly/th)*cols + lx/tw; key != lastKey {
				lastKey, tile = key, m.word(num+uint32(key)*4)
			}
			if tile == 0 {
				continue
			}
			tx, ty := lx&(tw-1), ly&(th-1)
			if bpp == 8 {
				a := tile + uint32(ty*tw+tx)
				if a >= uint32(len(m.RAM)) {
					continue
				}
				pv := pal[m.RAM[a]]
				if pv&0x8000 == 0 {
					row[sx] = rgb555(pv)
				}
				continue
			}
			sp.src = tile
			m.spritePixel(&row[sx], &sp, tx, ty)
		}
	}
}
