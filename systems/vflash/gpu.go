package vflash

// The 2D graphics processor at 0xA8000000. The system sends it display
// lists (0x28 = a list's address; it answers "done" through its status).
// Each list starts with a header word, then commands:
//
//	0x09 addr     call a sub-list, 0x04 return; 0x1400FD01 end of list
//	0x08 a b      a block of commands from a (b: its end)
//	0xD3 + 3      fill a rectangle: y<<16|x, h<<16|w, colour
//	0xC8 + 5      sprite: ?, y<<16|x (signed, from the screen's centre),
//	              h<<16|w, v<<16|u in the texture, tint
//	0x87          texture position y<<12|x; 0x8F (or 0x92) the CLUT's;
//	              0x86 format
//	0x96          flush: the frame is finished (see vblank)
//	0x20nnnnnn    register writes (n 16-bit values follow)
//	0x0A / 0x40 / 0x44   vertex buffer, strips and triangle lists (3D: see
//	              gpu3d.go)
//
// Texture memory is 2048 bytes a line (1024 16-bit pixels), in tiles of 64
// bytes by 8 lines, held in RAM from 0x0FFD0000 on.

type gpu struct {
	ram          []byte
	fb           [ScreenW * ScreenH]uint16
	shot         [ScreenW * ScreenH]uint16 // the last finished frame
	texX, texY   uint32
	texFmt       uint32
	clutX, clutY uint32
	frames       int
	drawn        int // sprites since the last finished frame
	// screens drawn without sprites (fills and 3D only, as Spider-Man's Game
	// Zone): video frames since a frame with sprites was finished, and
	// whether a frame without them was finished since
	spriteAge int
	plain     bool
	// 3D (gpu3d.go): its registers and depth buffer (not kept in save
	// states: games set the registers again each frame)
	g3 *gpu3D
}

// vblank is called once a video frame. Frames are normally shown when a
// list with sprites finishes, since games finish their background clears
// separately; a screen with no sprites for half a second is shown as it
// stands instead.
func (g *gpu) vblank() {
	if g.spriteAge < 30 {
		g.spriteAge++
		return
	}
	if g.plain {
		g.shot = g.fb
		if d := g.g3; d != nil && len(d.plainShot) == len(g.shot) {
			copy(g.shot[:], d.plainShot)
			d.plainShot = d.plainShot[:0]
		}
		g.frames++
		g.plain = false
	}
}

func newGPU(ram []byte) *gpu { return &gpu{ram: ram} }

func (g *gpu) rd(a uint32) uint32 {
	o := (a - ramBase) & (ramSize - 4)
	return uint32(g.ram[o]) | uint32(g.ram[o+1])<<8 | uint32(g.ram[o+2])<<16 | uint32(g.ram[o+3])<<24
}

func (g *gpu) vbyte(xb, y uint32) byte {
	a := 0x0ffd0000 + ((y/8)*32+(xb&2047)/64)*512 + (y%8)*64 + xb%64
	o := a - ramBase
	if a < ramBase || o >= uint32(len(g.ram)) {
		return 0
	}
	return g.ram[o]
}

func (g *gpu) vram16(x, y uint32) uint16 {
	return uint16(g.vbyte(x*2, y)) | uint16(g.vbyte(x*2+1, y))<<8
}

// texel is a sprite's texel as a BGR555 colour and an alpha 0..15 (0: not
// drawn). Format bits 9-10 give the depth (0 16 bpp, 1 8 bpp, 2 4 bpp,
// both CLUT); bit 8 means 4444 colours, alpha in the top nibble.
func (g *gpu) texel(u, v uint32) (uint16, int) {
	var p uint16
	switch (g.texFmt >> 9) & 3 {
	case 0:
		p = g.vram16(g.texX+u, g.texY+v)
	case 1:
		i := uint32(g.vbyte(g.texX*2+u, g.texY+v))
		p = g.vram16(g.clutX+i, g.clutY)
	default:
		b := g.vbyte(g.texX*2+u/2, g.texY+v)
		i := uint32(b>>(4*(u&1))) & 15
		p = g.vram16(g.clutX+i, g.clutY)
	}
	if g.texFmt&0x100 != 0 {
		r, gg, b := p&15, p>>4&15, p>>8&15
		c := r<<1 | r>>3 | (gg<<1|gg>>3)<<5 | (b<<1|b>>3)<<10
		return c, int(p >> 12)
	}
	if p == 0 {
		return 0, 0
	}
	if p&0x8000 != 0 {
		return p & 0x7fff, 8 // semi-transparent
	}
	return p & 0x7fff, 15
}

func blend(dst, src uint16, a int) uint16 {
	if a >= 15 {
		return src
	}
	var out uint16
	for sh := uint(0); sh < 15; sh += 5 {
		d, s := int(dst>>sh&31), int(src>>sh&31)
		out |= uint16((s*a+d*(15-a))/15) << sh
	}
	return out
}

// gpuTrace, when set (by tests), sees each command word.
var gpuTrace func(g *gpu, a, w uint32)

func (g *gpu) run(a uint32, depth int) {
	if depth > 4 {
		return
	}
	a += 4 // the first word is the list's header
	for n := 0; n < 4000; n++ {
		w := g.rd(a)
		op := w >> 24
		if gpuTrace != nil {
			gpuTrace(g, a, w)
		}
		a += 4
		switch {
		case w == 0x1400fd01, op == 0x04:
			return
		case op == 0x0a:
			g.d3().vb = g.rd(a)
			a += 4
		case op == 0x44 || op == 0x40:
			g.applyFill()
			// 0x40 a strip, 0x44 a list; bit 22: n halfword indices into
			// the vertex buffer, else n vertices inline (5 words each)
			k := w & 0xffff
			strip := op == 0x40
			if w&0x400000 != 0 {
				g.indexed(a, k, strip)
			} else {
				g.inline(a, k, strip)
				k *= 10
			}
			a += 4 * ((k + 1) / 2)
		case op == 0x09:
			g.run(g.rd(a)-4, depth+1)
			a += 4
		case op == 0x08:
			// a block: where its commands start, then where it ends (seen
			// only with the commands straight after: Shrek, Bratz)
			a = g.rd(a)
		case op == 0xd3:
			// Held back until the next drawing: a fill that is the last
			// thing before a frame is finished (0x96) clears for the next
			// frame, so it is done after the finished frame is kept.
			// Bratz and Wacky Race end every frame with a whole-screen
			// fill (Bratz's green, Wacky Race's black).
			g.applyFill()
			d := g.d3()
			d.pend = [3]uint32{g.rd(a), g.rd(a + 4), g.rd(a + 8)}
			d.havePend = true
			a += 12
		case op == 0xc8:
			g.applyFill()
			cnt := w & 0xff
			if cnt >= 5 {
				g.sprite(g.rd(a+4), g.rd(a+8), g.rd(a+12))
			}
			a += 4 * cnt
		case op == 0x87:
			g.texX, g.texY = w&0xfff, w>>12&0xfff
		case op == 0x86:
			g.texFmt = w & 0xffffff
		case op == 0x8f, op == 0x92: // 0x92: Wacky Race's form
			g.clutX, g.clutY = w&0xfff, w>>12&0xfff
		case op == 0x96:
			d := g.d3()
			d.clearDepth()
			if g.drawn > 0 {
				g.shot = g.fb
				g.frames++
				g.drawn = 0
				g.spriteAge = 0
			} else {
				g.plain = true
				if d.havePend {
					// the frame as finished, for vblank
					d.plainShot = append(d.plainShot[:0], g.fb[:]...)
				}
			}
			g.applyFill()
		case op == 0x20:
			k := w & 0xffff
			g.reg3D(w>>16&0xff, a, k)
			a += 4 * ((k + 1) / 2)
		case op >= 0x80 && op <= 0x95, op == 0x1c, op == 0x1d, op == 0x1e:
		default:
			return // not known: the rest of the list can't be followed
		}
	}
}

// applyFill does the fill held back by 0xD3, if any.
func (g *gpu) applyFill() {
	d := g.d3()
	if !d.havePend {
		return
	}
	d.havePend = false
	p, s, c := d.pend[0], d.pend[1], d.pend[2]
	g.fill(int(p&0xffff), int(p>>16), int(s&0xffff), int(s>>16), uint16(c))
	if p == 0 && int(s&0xffff) >= ScreenW && int(s>>16) >= ScreenH {
		d.clearDepth() // a whole-screen clear starts a frame
	}
}

func (g *gpu) fill(x, y, w, h int, c uint16) {
	g.d3().work += max(0, min(x+w, ScreenW)-max(x, 0)) * max(0, min(y+h, ScreenH)-max(y, 0))
	for j := max(y, 0); j < y+h && j < ScreenH; j++ {
		for i := max(x, 0); i < x+w && i < ScreenW; i++ {
			g.fb[j*ScreenW+i] = c
		}
	}
}

func (g *gpu) sprite(pos, size, uv uint32) {
	g.drawn++
	x0, y0 := int(int16(pos))+ScreenW/2, int(int16(pos>>16))+ScreenH/2
	w, h := int(size&0xffff), int(size>>16)
	u0, v0 := uv&0xffff, uv>>16
	g.d3().work += max(0, min(x0+w, ScreenW)-max(x0, 0)) * max(0, min(y0+h, ScreenH)-max(y0, 0))
	for j := max(0, -y0); j < h && y0+j < ScreenH; j++ {
		for i := max(0, -x0); i < w && x0+i < ScreenW; i++ {
			p, a := g.texel(u0+uint32(i), v0+uint32(j))
			if a == 0 {
				continue
			}
			o := (y0+j)*ScreenW + x0 + i
			g.fb[o] = blend(g.fb[o], p, a)
		}
	}
}

// Screen gives the last finished frame as RGBA into dst (ScreenW×ScreenH×4).
func (m *Machine) Screen(dst []byte) {
	for i, p := range m.gpu.shot {
		r, gr, b := uint8(p&31), uint8(p>>5&31), uint8(p>>10&31) // BGR555
		dst[4*i], dst[4*i+1], dst[4*i+2], dst[4*i+3] = r<<3|r>>2, gr<<3|gr>>2, b<<3|b>>2, 255
	}
}

// Frames counts the frames the graphics processor has finished.
func (m *Machine) Frames() int { return m.gpu.frames }
