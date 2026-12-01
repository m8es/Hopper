package w55va91

// The iXL's display engine at 0xFFF04000 ("gpu" in its kernel): up to four
// picture layers, each read from RAM and laid over the ones below. Found
// from how the iXL's menu program (TVP) drives it:
//
//	+0x00 bit 0 on; bits 8-11 show layers 0-3
//	layer n at +0x40 + n*0x20:
//	  +0x00 format (0x600: 15-bit colour, top bit set = see-through)
//	  +0x08 picture address >> 8
//	  +0x0C, +0x10 width and height in 8-pixel units, less one
//	  +0x14, +0x18 position
//
// Layer 3 is at the back and layer 0 in front. When the engine is on, it
// is what the panel shows, not the LCD controller's frame buffer. The
// V.Reader never turns it on.
const gpuReg = 0xfff04000

func (m *Machine) gpuOn() bool { return m.regs[gpuReg]&1 != 0 && m.regs[gpuReg]&0xf00 != 0 }

// gpuScreen composes the layers into dst (Panel.W x Panel.H, 0xRRGGBB).
func (m *Machine) gpuScreen(dst []uint32) {
	p := Panel
	clear(dst)
	ctl := m.regs[gpuReg]
	for n := 3; n >= 0; n-- {
		if ctl&(0x100<<n) == 0 {
			continue
		}
		b := uint32(gpuReg + 0x40 + n*0x20)
		addr := int(m.regs[b+8]) << 8
		w := int(m.regs[b+0xc]+1) * 8
		h := int(m.regs[b+0x10]+1) * 8
		x0, y0 := int(m.regs[b+0x14]), int(m.regs[b+0x18])
		if addr == 0 || addr+w*h*2 > len(m.RAM) {
			continue
		}
		for y := 0; y < h; y++ {
			sy := y0 + y
			if sy < 0 || sy >= p.H {
				continue
			}
			row := m.RAM[addr+y*w*2:]
			out := dst[sy*p.W:]
			for x := 0; x < w; x++ {
				sx := x0 + x
				if sx < 0 || sx >= p.W {
					continue
				}
				v := uint32(row[2*x]) | uint32(row[2*x+1])<<8
				if v&0x8000 != 0 {
					continue
				}
				r := (v >> 10 & 31) << 3
				g := (v >> 5 & 31) << 3
				bl := (v & 31) << 3
				out[sx] = (r|r>>5)<<16 | (g|g>>5)<<8 | bl | bl>>5
			}
		}
	}
}

// The engine's frame interrupt (19) on the iXL: a flag in +0x44 of the
// block at 0xFFF0B000, set at the end of each frame and cleared by writing
// its bit to +0x48. The menu program waits on it before each new picture.
const (
	IRQGPU      = 19
	gpuFlagReg  = 0xfff0b044
	gpuClearReg = 0xfff0b048
	gpuFrameBit = 1 << 8
)

func (m *Machine) gpuIRQ() bool { return IXL && m.regs[gpuFlagReg]&gpuFrameBit != 0 }
