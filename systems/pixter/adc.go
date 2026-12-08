package pixter

// The LH75411's ADC and touch screen controller (base 0xfffc3000). A
// conversion sequence runs control banks 0..NOC, each choosing the inputs
// to measure; results go into a 16-entry FIFO as value<<6 | bank.

type adc struct {
	reg  [0x40]uint32 // by word offset
	fifo []uint16
	// Sample, if set, gives the 10-bit reading for a control bank's high
	// and low words (the inputs and bias it selects).
	Sample func(hw, lw uint32) uint16
}

const (
	adcRR  = 0x08 / 4
	adcIM  = 0x0c / 4
	adcPC  = 0x10 / 4
	adcGC  = 0x14 / 4
	adcGS  = 0x18 / 4
	adcIS  = 0x1c / 4
	adcFS  = 0x20 / 4
	adcHW0 = 0x24 / 4
	adcLW0 = 0x64 / 4
	adcMIS = 0xac / 4
	adcIC  = 0xb0 / 4
)

func (a *adc) reset() {
	*a = adc{Sample: a.Sample}
}

func (a *adc) read(off uint32) uint32 {
	switch off / 4 {
	case adcRR:
		if len(a.fifo) == 0 {
			return 0
		}
		v := a.fifo[0]
		a.fifo = a.fifo[1:]
		return uint32(v)
	case adcGS:
		return 0x0010 // waiting for a sequence start
	case adcIS:
		return a.status()
	case adcMIS:
		return a.status() & a.reg[adcIM]
	case adcFS:
		v := uint32(len(a.fifo)) << 8
		switch {
		case len(a.fifo) == 0:
			v |= 4
		case len(a.fifo) >= 16:
			v |= 8
		}
		if len(a.fifo) > int(a.reg[adcGC]>>3&15) {
			v |= 1
		}
		return v
	}
	return a.reg[(off/4)&0x3f]
}

// status is the raw interrupt status: end of sequence once results wait.
func (a *adc) status() uint32 {
	var s uint32
	if len(a.fifo) > 0 {
		s |= 4 // end of sequence
		if len(a.fifo) > int(a.reg[adcGC]>>3&15) {
			s |= 2 // watermark
		}
	}
	return s
}

func (a *adc) write(off, v uint32) {
	i := (off / 4) & 0x3f
	switch i {
	case adcIC:
		return
	case adcGC:
		a.reg[i] = v &^ 4
		if v&4 != 0 || v&3 == 3 {
			a.sequence()
		}
		return
	}
	a.reg[i] = v
}

// sequence runs control banks 0..NOC into the FIFO.
func (a *adc) sequence() {
	n := int(a.reg[adcPC]&15) + 1
	for b := 0; b < n; b++ {
		var v uint16 = 0x3ff
		if a.Sample != nil {
			v = a.Sample(a.reg[adcHW0+b], a.reg[adcLW0+b])
		}
		if len(a.fifo) < 16 {
			a.fifo = append(a.fifo, v<<6|uint16(b))
		}
	}
}
