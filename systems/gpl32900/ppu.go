package gpl32900

// The PPU (0x93020000-0x93027BFF): GeneralPlus's tile and sprite engine,
// the same design as the GPL16250's (register n here is its register
// 0x7000+n/4), drawing into a frame buffer in memory when FB_GO is set.

const (
	ppuBase = 0x93020000
	ppuSize = 0x8000
	ppuIRQ  = 20
)

type ppu struct {
	r      [ppuSize / 4]uint32
	Frames uint64 // frames drawn
	// the last picture drawn (0xRRGGBB) and where it went, so the display
	// can show it without the trip through YUYV
	pix       []uint32
	w, h      int // its size
	lastFB    uint32
	haveFrame bool
	pending   bool // a frame is drawn and waits for the display's refresh
	// OnDraw, if set, is called at each FB_GO with the register file.
	OnDraw func(r *[ppuSize / 4]uint32)
}

const (
	ppuIrqEn    = 0x188 / 4
	ppuIrqState = 0x18c / 4
	ppuFboAddr  = 0x1e8 / 4
	ppuFbGo     = 0x1f0 / 4
	ppuEnable   = 0x1fc / 4
)

func (m *Machine) ppuRead(off uint32) uint32 {
	p := &m.ppu
	switch off / 4 {
	case ppuFbGo:
		return p.r[ppuFbGo] &^ 1 // never busy: frames are drawn at once
	}
	return p.r[off/4]
}

func (m *Machine) ppuWrite(off, v uint32) {
	p := &m.ppu
	i := off / 4
	switch i {
	case ppuIrqState:
		p.r[i] &^= v
		m.ppuIRQ()
		return
	case ppuIrqEn:
		p.r[i] = v
		m.ppuIRQ()
		return
	case ppuFbGo:
		p.r[i] = v
		if v&1 != 0 {
			m.ppuDraw()
		}
		return
	}
	p.r[i] = v
}

func (m *Machine) ppuIRQ() {
	p := &m.ppu
	m.SetIRQ(ppuIRQ, p.r[ppuIrqEn]&p.r[ppuIrqState] != 0)
}

// ppuDraw draws a frame into the frame buffer and says it is done.
func (m *Machine) ppuDraw() {
	p := &m.ppu
	if p.OnDraw != nil {
		p.OnDraw(&p.r)
	}
	m.renderPPU()
	p.Frames++
	// done at the display's next refresh, as on the console: drawing as
	// fast as the CPU allows would spin the menus hundreds of times a second
	p.pending = true
}

// PPURegs gives the PPU's registers (by word), for debugging.
func (m *Machine) PPURegs() []uint32 { return m.ppu.r[:] }

// PPUFrames counts the frames the PPU has drawn.
func (m *Machine) PPUFrames() uint64 { return m.ppu.Frames }
