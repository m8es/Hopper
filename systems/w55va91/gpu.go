package w55va91

// The iXL's display engine ("gpu" in its kernel). Found from how the iXL's
// menu program (TVP) drives it. Its layer registers are at 0xFFF04000:
//
//	+0x00 bit 0 on; bits 8-11 use layers 0-3
//	layer n at +0x40 + n*0x20:
//	  +0x00 format (0x600: 15-bit colour, top bit set = see-through)
//	  +0x08 picture address >> 8
//	  +0x0C, +0x10 width and height in 8-pixel units, less one
//	  +0x14, +0x18 position
//
// and its control block at 0xFFF0B000: +0x14 the address of the picture it
// makes (RGB565, the frame buffer's back buffer, 0x480000), +0x10 bit 0
// starts it, +0x44 bit 8 says it is done (interrupt 19), cleared by writing
// the bit to +0x48. Layer 3 is at the back and layer 0 in front; white
// (0x7FFF) is see-through as well. The frame buffer driver then copies the
// picture to the one on show, so the panel always shows the LCD frame
// buffer: the menu through the engine, Flash games drawn straight into it.
// The V.Reader never uses it.
const (
	gpuReg      = 0xfff04000
	gpuCtlReg   = 0xfff0b000
	gpuStartReg = gpuCtlReg + 0x10
	gpuDestReg  = gpuCtlReg + 0x14
	gpuFlagReg  = gpuCtlReg + 0x44
	gpuClearReg = gpuCtlReg + 0x48
	gpuFrameBit = 1 << 8
	IRQGPU      = 19
	gpuKey      = 0x7fff
)

func (m *Machine) gpuIRQ() bool { return IXL && m.regs[gpuFlagReg]&gpuFrameBit != 0 }

// gpuStart composes the layers into the destination picture at once.
func (m *Machine) gpuStart(v uint32) {
	m.regs[gpuStartReg] = v
	if v&1 == 0 || !IXL {
		return
	}
	p := Panel
	dest := int(m.regs[gpuDestReg] & ramMask)
	if dest+p.W*p.H*2 > len(m.RAM) {
		return
	}
	out := m.RAM[dest : dest+p.W*p.H*2]
	clear(out)
	ctl := m.regs[gpuReg]
	if ctl&1 != 0 {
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
				for x := 0; x < w; x++ {
					sx := x0 + x
					if sx < 0 || sx >= p.W {
						continue
					}
					v := uint16(row[2*x]) | uint16(row[2*x+1])<<8
					if v&0x8000 != 0 || v == gpuKey {
						continue
					}
					// 15-bit to the frame buffer's 16-bit colour
					c := v&0x7c00<<1 | v&0x3e0<<1 | v&0x1f
					c |= c >> 5 & 0x20 // the green's low bit from its high bit
					o := 2 * (sy*p.W + sx)
					out[o], out[o+1] = byte(c), byte(c>>8)
				}
			}
		}
	}
	m.regs[gpuFlagReg] |= gpuFrameBit
	m.aic.update()
}
