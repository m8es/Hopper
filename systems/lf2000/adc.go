package lf2000

// 10-bit ADC. Channels carry the resistive touch panel, battery sense, etc.
type adc struct {
	m       *Machine
	con     uint16
	data    uint16
	intenb  uint16
	pend    uint16
	clkenb  uint32
	Channel [8]uint16 // current analog values (0..1023)
}

func (a *adc) read(off uint32) uint32 {
	switch off &^ 1 {
	case 0x00:
		return uint32(a.con)
	case 0x04:
		return uint32(a.data)
	case 0x08:
		return uint32(a.intenb)
	case 0x0c:
		return uint32(a.pend)
	case 0x40:
		return a.clkenb
	}
	return 0
}

func (a *adc) write(off, v uint32) {
	switch off &^ 1 {
	case 0x00:
		a.con = uint16(v)
		if v&1 != 0 {
			ch := (v >> 3) & 7
			a.data = a.m.sampleADC(int(ch))
			a.con &^= 1
			a.pend |= 1
		}
	case 0x08:
		a.intenb = uint16(v)
	case 0x0c:
		a.pend &^= uint16(v)
	case 0x40:
		a.clkenb = v
	}
	a.m.SetIRQ(25, a.pend&a.intenb&1 != 0)
}

func (m *Machine) sampleADC(ch int) uint16 {
	if ch >= 4 { // channels 4..7 are the touch panel wires
		return m.touchADC(ch - 4)
	}
	return m.adc.Channel[ch]
}
