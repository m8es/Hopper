package w55va91

// The screen: a 4.3-inch 480x272 panel. The kernel's frame buffer driver puts
// the start of the picture in the LCD controller at +0x50 (0x00580000), as
// RGB565 with rows of 640 pixels (1280 bytes), of which the first 480 show.
const (
	lcdReg    = 0xfff06000 // the LCD controller
	lcdInt    = lcdReg + 8 // bit 17 frame interrupt enable; bits 7-0 flags, bit 1 frame done; written 0 to clear
	IRQLCD    = 8
	frameNS   = 16666667 // a 60th of a second
	ScreenW   = 480
	ScreenH   = 272
	lcdFB     = lcdReg + 0x50
	lcdStride = 1280
)

// Screen draws the current picture into dst as 0xRRGGBB pixels, ScreenW x
// ScreenH. It reports false while the screen has not been set up.
func (m *Machine) Screen(dst []uint32) bool {
	fb := m.regs[lcdFB]
	if fb == 0 || int(fb)+lcdStride*ScreenH > len(m.RAM) {
		return false
	}
	for y := 0; y < ScreenH; y++ {
		row := m.RAM[int(fb)+y*lcdStride:]
		out := dst[y*ScreenW : (y+1)*ScreenW]
		for x := range out {
			v := uint32(row[2*x]) | uint32(row[2*x+1])<<8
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
	if m.lcdIRQ() {
		m.aic.update()
	}
}
