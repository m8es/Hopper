package leapster

// The ADC at 0x01800090 has four channels. Each channel's register
// (0x01800090 + 4n) holds a rate in bits 0-2, a mode in bits 16-17 and,
// in bit 15, whether it is converting. A converting channel puts a sample
// in the FIFO at 0x018000A0 (bits 16-17 the channel, the 11-bit value in
// bits 5-15) every so often; bit 8 of 0x018000A8 says the FIFO is empty,
// and a sample waiting raises interrupt 16 (bit 8 of the pending
// register). Channel 0 is the touch screen, which the BaseROM measures
// by driving GPIO bits 20-23 (stylus mask 0xF00000) between samples;
// channel 3 is the battery.
const (
	adcBase  = 0x01800090
	adcFIFO  = 0x018000A0
	adcState = 0x018000A8
	adcIRQ   = 16
)

type adc struct {
	fifo []uint32
	next [4]uint64 // cycle of each channel's next sample (0: stopped)
	at   uint64    // earliest of next
}

// adcPeriod is the cycles between samples at a rate setting.
func adcPeriod(rate uint32) uint64 { return 12000 * uint64(rate+1) }

func (m *Machine) adcWrite(ch int, v uint32) {
	on := v&0x8000 != 0
	switch {
	case on && m.adc.next[ch] == 0:
		m.adc.next[ch] = m.CPU.Cycles + adcPeriod(v&7)
	case !on:
		m.adc.next[ch] = 0
	}
	m.planADC()
}

func (m *Machine) planADC() {
	m.adc.at = 0
	for _, t := range m.adc.next {
		if t != 0 && (m.adc.at == 0 || t < m.adc.at) {
			m.adc.at = t
		}
	}
}

func (m *Machine) updateADC() {
	now := m.CPU.Cycles
	for ch, t := range m.adc.next {
		if t == 0 || now < t {
			continue
		}
		cfg := *m.reg(adcBase + uint32(ch)*4)
		if len(m.adc.fifo) < 16 {
			m.adc.fifo = append(m.adc.fifo, uint32(ch)<<16|uint32(m.adcValue(ch)&0x7FF)<<5)
		}
		if cfg>>16&3 == 1 { // one conversion
			m.adc.next[ch] = 0
			*m.reg(adcBase + uint32(ch)*4) &^= 0x8000
		} else {
			m.adc.next[ch] = now + adcPeriod(cfg&7)
		}
	}
	if len(m.adc.fifo) > 0 {
		*m.reg(blk80) |= 1 << 8
		m.CPU.Raise(adcIRQ, true)
	}
	m.planADC()
}

// adcValue is what a channel reads now.
func (m *Machine) adcValue(ch int) uint16 {
	switch ch {
	case 0:
		return m.touchValue()
	case 3:
		return 1900 // a full battery
	}
	return 1024
}

func (m *Machine) adcPop() uint32 {
	if len(m.adc.fifo) == 0 {
		return 0
	}
	v := m.adc.fifo[0]
	m.adc.fifo = m.adc.fifo[1:]
	return v
}

// touchValue is the touch channel's reading for the way the BaseROM is
// driving the panel's lines (GPIO bits 20-23: output enables at
// 0x01800048, levels at 0x01800040) now. Lines 20 and 22 are the ends of
// one layer, 21 and 23 of the other: driving 20-22 measures X on the
// other layer, 21-23 measures Y. Driving 22-23 or 20-21 (across the
// layers) checks for the pen: with nothing touching the reading is full
// scale (the BaseROM takes readings above 2032 as no pen).
func (m *Machine) touchValue() uint16 {
	oe, lv := *m.reg(0x01800048)>>20&15, *m.reg(0x01800040)>>20&15
	if m.TouchProbe != nil {
		return m.TouchProbe(oe, lv)
	}
	if !m.Pen.Down {
		return 2047
	}
	// the BaseROM takes the reading with lines 0x5 driven as the
	// screen's Y and the one with lines 0xA driven as its X
	switch oe {
	case 0x5:
		return touchRaw(m.Pen.Y, LCDHeight, touchYInv)
	case 0xA:
		return touchRaw(m.Pen.X, LCDWidth, touchXInv)
	}
	return 600 // pen on the panel
}

// touchRaw turns a screen position into a reading (64 to 1990).
func touchRaw(p, size int, inv bool) uint16 {
	p = max(0, min(size-1, p))
	if inv {
		p = size - 1 - p
	}
	return uint16(64 + (2*p+1)*960/(size-1)) // the middle of the pixel
}

var touchXInv, touchYInv = false, false

// Pen is the stylus on the touch screen, in screen pixels.
type Pen struct {
	X, Y int
	Down bool
}
