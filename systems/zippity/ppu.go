package zippity

import "leapemu/systems/gpl32900"

const (
	ppuStatus = 0x18C // b0 frame done, b11 vertical blank; write 1 to clear
	ppuDMASrc = 0x1C0 // PPU DMA: words from RAM into the PPU's registers
	ppuDMADst = 0x1C4
	ppuDMAGo  = 0x1C8 // write the word count less one to start
	ppuFBGo   = 0x1F0
)

func (m *Machine) ppuRead(off uint32) uint32 {
	switch off {
	case ppuStatus:
		return m.ppuStat
	case ppuDMAGo:
		return 0
	case ppuFBGo: // b0 go, b14 busy: frames are drawn at once
		return m.ppu[off/4] &^ 0x4001
	}
	return m.ppu[off/4]
}

func (m *Machine) ppuWrite(off, v uint32) {
	switch off {
	case ppuStatus:
		if m.ppuStat &^= v; m.ppuStat == 0 {
			m.lower(irqPPU)
		}
		return
	case ppuDMAGo:
		src, dst := m.ppu[ppuDMASrc/4], m.ppu[ppuDMADst/4]
		for i := uint32(0); i <= v; i++ {
			w := m.Read(src+4*i, 4)
			if d := dst + 4*i; d>>15 == 0xD0500000>>15 {
				m.ppu[(d&0x7FFF)/4] = w
			}
		}
		return
	}
	m.ppu[off/4] = v
	if off == ppuCorners+0x1C {
		m.corners()
	}
}

// vblank ends a frame: the picture is drawn and the software told.
func (m *Machine) vblank() {
	if m.render == nil {
		m.render = gpl32900.NewRenderer(m.mem, memAt)
		m.render.SetRenderMode(ScreenW, ScreenH, true)
		m.render.OnDepth = m.drawSprites
	}
	if pix, w, h := m.render.RenderFrame(m.ppu[:]); pix != nil {
		if len(m.pix) != w*h {
			m.pix = make([]uint32, w*h)
		}
		copy(m.pix, pix)
		m.pw, m.ph = w, h
	}
	m.ppuStat |= 0x801
	m.raise(irqPPU)
}

// Picture returns the last frame drawn (0xRRGGBB) and its size; nil before
// the software has switched the PPU on.
func (m *Machine) Picture() ([]uint32, int, int) { return m.pix, m.pw, m.ph }
