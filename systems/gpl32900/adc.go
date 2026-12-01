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
		return a.penX<<16 | a.penY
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
		if v&2 != 0 && v>>5&3 == 1 { // a manual AUX conversion: done at once
			a.intf |= adcIntAux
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
	a.next = m.NowNS + 10000000 // 100 samples a second
	if a.pen && a.ctrl&1 != 0 {
		a.intf |= adcIntPnl
		a.wasDown = true
	} else if !a.pen && a.wasDown {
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
			a.intf |= adcIntDn
			a.next = 0
		}
	}
	m.adcIRQ()
}
