package w55va91

// The screen: a 4.3-inch 480x272 panel. The kernel's frame buffer driver puts
// the start of the picture in the LCD controller at +0x50 (0x00580000), as
// RGB565 with rows of 640 pixels (1280 bytes), of which the first 480 show.
const (
	lcdReg  = 0xfff06000 // the LCD controller
	lcdInt  = lcdReg + 8 // bit 17 frame interrupt enable; bits 7-0 flags, bit 1 frame done; written 0 to clear
	IRQLCD  = 8
	frameNS = 16666667 // a 60th of a second
	ScreenW = 480      // the V.Reader's panel
	ScreenH = 272
	lcdFB   = lcdReg + 0x50
	// lcdCtl: bit 0 on, bit 1 the picture's colour on the iXL (set: RGB565,
	// for Flash games and stories; clear: 15-bit, for its menu)
	lcdCtl = lcdReg
)

// PanelSize is a console's screen: its size in pixels and the length of a
// frame buffer row in bytes.
type PanelSize struct {
	W, H, Stride int
	// TouchFlipY: the touch panel's Y runs from the bottom (the iXL's
	// driver reports 240 - Y*240/1024).
	TouchFlipY bool
}

// VReaderPanel is the V.Reader's 4.3-inch panel; IXLPanel the iXL's 2.4-inch
// one, a plain 320x240 frame buffer.
var (
	VReaderPanel = PanelSize{ScreenW, ScreenH, 1280, false}
	IXLPanel     = PanelSize{320, 240, 640, true}
)

// Panel is the screen of the console being run (one at a time).
var Panel = VReaderPanel

// Screen draws the current picture into dst as 0xRRGGBB pixels, Panel.W x
// Panel.H. It reports false while the screen has not been set up.
func (m *Machine) Screen(dst []uint32) bool {
	fb := m.regs[lcdFB]
	p := Panel
	if fb == 0 || int(fb)+p.Stride*p.H > len(m.RAM) {
		return false
	}
	is15 := IXL && m.regs[lcdCtl]&3 == 1
	for y := 0; y < p.H; y++ {
		row := m.RAM[int(fb)+y*p.Stride:]
		out := dst[y*p.W : (y+1)*p.W]
		for x := range out {
			v := uint32(row[2*x]) | uint32(row[2*x+1])<<8
			if is15 {
				// to 16-bit, the green's low bit from its high bit
				v = v&0x7fe0<<1 | v&0x1f | v>>4&0x20
			}
			r := (v >> 11 & 31) << 3
			g := (v >> 5 & 63) << 2
			b := (v & 31) << 3
			out[x] = (r|r>>5)<<16 | (g|g>>6)<<8 | b | b>>5
		}
	}
	return true
}

// lcd keeps the controller's interrupt flags; its other registers are only
// remembered.
type lcd struct {
	flags uint32
	next  uint64 // when the next frame ends
}

func (m *Machine) lcdRead() uint32 { return m.regs[lcdInt]&^0xff | m.lcd.flags }

func (m *Machine) lcdWrite(v uint32) {
	m.lcd.flags &= v & 0xff
	m.regs[lcdInt] = v &^ 0xff
	m.aic.update()
}

func (m *Machine) lcdIRQ() bool { return m.lcd.flags&2 != 0 && m.regs[lcdInt]&(1<<17) != 0 }

// lcdTick ends a frame every 60th of a second.
func (m *Machine) lcdTick() {
	if m.NowNS < m.lcd.next {
		return
	}
	m.lcd.next = m.NowNS - m.NowNS%frameNS + frameNS
	m.lcd.flags |= 2
	if m.lcdIRQ() || m.gpuIRQ() {
		m.aic.update()
	}
}
