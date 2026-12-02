package gpl32900

// The SAR ADC (0x9301F000): the touch panel (auto mode, a sample every few
// milliseconds while pressed) and the auxiliary inputs (battery and
// others). Register and bit names are from reg_adc.h; interrupt line 59.

const (
	adcBase   = 0x9301F000
	irqADC    = 59
	adcIntAux = 0x08
	adcIntPnl = 0x04
	adcIntUp  = 0x02
	adcIntDn  = 0x01
)

type adc struct {
	ctrl, condly, autodly, debtime, inten, intf uint32
	// Aux holds what each auxiliary channel reads (10 bits).
	Aux [9]uint32
	// the pen: down, and where (raw panel readings)
	pen        bool
	penX, penY uint32
	wasDown    bool
	manual     bool   // a manual panel conversion is under way
	next       uint64 // when the next panel sample is due
}

func (m *Machine) adcRead(off uint32) uint32 {
	a := &m.adc
	switch off {
	case 0x00:
		return a.ctrl
	case 0x04:
		return a.condly
	case 0x08:
		return a.autodly
	case 0x0c:
		return a.debtime
	case 0x10:
		// X in the low half, Y in the high (as VTech's touch driver reads
		// it, whatever reg_adc.h calls the halves)
		return a.penY<<16 | a.penX
	case 0x14:
		ch := a.ctrl >> 2 & 7
		if a.ctrl>>22&1 != 0 {
			ch = 8
		}
		return a.Aux[ch]
	case 0x18:
		return a.inten
	case 0x1c:
		v := a.intf // reading takes the flags
		a.intf = 0
		m.adcIRQ()
		return v
	}
	return 0
}

func (m *Machine) adcWrite(off, v uint32) {
	a := &m.adc
	switch off {
	case 0x00:
		a.ctrl = v
		if v&2 != 0 {
			if v>>5&3 >= 2 { // a manual touch-panel conversion: a sample shortly
				a.manual = true
				a.next = m.NowNS + 1000000
			} else { // an auxiliary input: done at once
				a.intf |= adcIntAux
			}
		}
	case 0x04:
		a.condly = v
	case 0x08:
		a.autodly = v
	case 0x0c:
		a.debtime = v
	case 0x18:
		a.inten = v
	case 0x1c:
		a.intf &^= v
	}
	m.adcIRQ()
}

func (m *Machine) adcIRQ() {
	m.SetIRQ(irqADC, m.adc.inten&m.adc.intf != 0)
}

// adcTick takes a panel sample now and then while the pen is down, and
// notes the pen going up.
func (m *Machine) adcTick() {
	a := &m.adc
	if m.NowNS < a.next {
		return
	}
	a.next = m.NowNS + 1000000 // 1000 samples a second: the driver averages ten per point
	// The panel is sampled while pressed in auto mode, in manual touch
	// mode, and whenever the sample interrupt is on: VTech's driver starts
	// auto mode once, at load, and the battery readings and its own
	// pen-down handling clear the mode bits, yet the next touch must work.
	sampling := a.ctrl&1 != 0 || a.manual || (a.ctrl&2 != 0 && a.ctrl>>5&3 >= 2) || a.inten&adcIntPnl != 0
	if a.pen && sampling {
		a.intf |= adcIntPnl
		a.wasDown = true
		a.manual = false
	} else if !a.pen && a.wasDown {
		a.manual = false
		a.intf |= adcIntUp
		a.wasDown = false
	}
	m.adcIRQ()
}

// SetPen presses (down) or lifts the stylus; x and y are raw panel
// readings.
func (m *Machine) SetPen(down bool, x, y uint32) {
	a := &m.adc
	a.pen = down
	if down {
		a.penX, a.penY = x, y
		if !a.wasDown {
			a.intf |= adcIntDn // samples follow (auto mode, or the conversion the driver starts)
			a.next = m.NowNS + 2000000
		}
	}
	m.adcIRQ()
}
