package nes

// APU is the 2A03's sound: two pulse channels, a triangle, noise and the
// delta-modulation (DMC) sample channel, with the frame counter that
// clocks their envelopes, sweeps and length counters. It runs a CPU
// cycle at a time and is averaged down to 32 kHz.
type APU struct {
	Pulse [2]Pulse
	Tri   Triangle
	Noise Noise
	DMC   DMC

	frameMode5  bool
	frameIRQOff bool
	FrameIRQ    bool
	frameCycle  int

	acc     float64 // sum of samples since the last output sample
	accN    int
	frac    int64 // output clock against the CPU clock
	samples []int16
	hp      float64 // high-pass state (the console's output capacitor)
	hpIn    float64
}

type envelope struct {
	start         bool
	loop, constV  bool
	vol, div, dec byte
}

func (e *envelope) clock() {
	if e.start {
		e.start, e.dec, e.div = false, 15, e.vol
		return
	}
	if e.div > 0 {
		e.div--
		return
	}
	e.div = e.vol
	if e.dec > 0 {
		e.dec--
	} else if e.loop {
		e.dec = 15
	}
}

func (e *envelope) out() byte {
	if e.constV {
		return e.vol
	}
	return e.dec
}

type Pulse struct {
	env                       envelope
	duty, step                byte
	timer, period             uint16
	length                    byte
	on                        bool
	sweepOn, sweepNeg, reload bool
	sweepPer, sweepDiv, shift byte
	second                    bool // pulse 2 (its sweep negates differently)
}

type Triangle struct {
	control, reload bool
	linear, linLoad byte
	timer, period   uint16
	length          byte
	step            byte
	on              bool
}

type Noise struct {
	env           envelope
	mode          bool
	timer, period uint16
	lfsr          uint16
	length        byte
	on            bool
}

type DMC struct {
	irqOn, loop      bool
	IRQ              bool
	rate, timer      uint16
	level            byte
	addr, length     uint16 // as set
	cur, left        uint16 // the sample being played
	shift, bits      byte
	buf              byte
	bufFull, silence bool
}

var lengthTable = [32]byte{10, 254, 20, 2, 40, 4, 80, 6, 160, 8, 60, 10, 14, 12, 26, 14,
	12, 16, 24, 18, 48, 20, 96, 22, 192, 24, 72, 26, 16, 28, 32, 30}

var dutyTable = [4][8]byte{{0, 1, 0, 0, 0, 0, 0, 0}, {0, 1, 1, 0, 0, 0, 0, 0}, {0, 1, 1, 1, 1, 0, 0, 0}, {1, 0, 0, 1, 1, 1, 1, 1}}

var triTable = [32]byte{15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}

var noisePeriods = [16]uint16{4, 8, 16, 32, 64, 96, 128, 160, 202, 254, 380, 508, 762, 1016, 2034, 4068}

var dmcRates = [16]uint16{428, 380, 340, 320, 286, 254, 226, 214, 190, 160, 142, 128, 106, 84, 72, 54}

// Reset is power-on.
func (a *APU) Reset() {
	*a = APU{}
	a.Noise.lfsr = 1
	a.Pulse[1].second = true
	a.DMC.rate = dmcRates[0]
	a.DMC.silence = true
}

// Write sets register r, 4000-4017.
func (a *APU) Write(r uint16, v byte) {
	switch {
	case r < 0x4008:
		p := &a.Pulse[(r>>2)&1]
		switch r & 3 {
		case 0:
			p.duty = v >> 6
			p.env.loop = v&0x20 != 0
			p.env.constV = v&0x10 != 0
			p.env.vol = v & 15
		case 1:
			p.sweepOn = v&0x80 != 0
			p.sweepPer = v >> 4 & 7
			p.sweepNeg = v&8 != 0
			p.shift = v & 7
			p.reload = true
		case 2:
			p.period = p.period&0x700 | uint16(v)
		case 3:
			p.period = p.period&0xFF | uint16(v&7)<<8
			if p.on {
				p.length = lengthTable[v>>3]
			}
			p.step = 0
			p.env.start = true
		}
	case r == 0x4008:
		a.Tri.control = v&0x80 != 0
		a.Tri.linLoad = v & 0x7F
	case r == 0x400A:
		a.Tri.period = a.Tri.period&0x700 | uint16(v)
	case r == 0x400B:
		a.Tri.period = a.Tri.period&0xFF | uint16(v&7)<<8
		if a.Tri.on {
			a.Tri.length = lengthTable[v>>3]
		}
		a.Tri.reload = true
	case r == 0x400C:
		a.Noise.env.loop = v&0x20 != 0
		a.Noise.env.constV = v&0x10 != 0
		a.Noise.env.vol = v & 15
	case r == 0x400E:
		a.Noise.mode = v&0x80 != 0
		a.Noise.period = noisePeriods[v&15]
	case r == 0x400F:
		if a.Noise.on {
			a.Noise.length = lengthTable[v>>3]
		}
		a.Noise.env.start = true
	case r == 0x4010:
		a.DMC.irqOn = v&0x80 != 0
		a.DMC.loop = v&0x40 != 0
		a.DMC.rate = dmcRates[v&15]
		if !a.DMC.irqOn {
			a.DMC.IRQ = false
		}
	case r == 0x4011:
		a.DMC.level = v & 0x7F
	case r == 0x4012:
		a.DMC.addr = 0xC000 | uint16(v)<<6
	case r == 0x4013:
		a.DMC.length = uint16(v)<<4 | 1
	case r == 0x4015:
		a.Pulse[0].on, a.Pulse[1].on = v&1 != 0, v&2 != 0
		a.Tri.on, a.Noise.on = v&4 != 0, v&8 != 0
		if !a.Pulse[0].on {
			a.Pulse[0].length = 0
		}
		if !a.Pulse[1].on {
			a.Pulse[1].length = 0
		}
		if !a.Tri.on {
			a.Tri.length = 0
		}
		if !a.Noise.on {
			a.Noise.length = 0
		}
		a.DMC.IRQ = false
		if v&0x10 == 0 {
			a.DMC.left = 0
		} else if a.DMC.left == 0 {
			a.DMC.cur, a.DMC.left = a.DMC.addr, a.DMC.length
		}
	case r == 0x4017:
		a.frameMode5 = v&0x80 != 0
		a.frameIRQOff = v&0x40 != 0
		if a.frameIRQOff {
			a.FrameIRQ = false
		}
		a.frameCycle = 0
		if a.frameMode5 {
			a.quarter()
			a.half()
		}
	}
}

// Status reads register 4015.
func (a *APU) Status() byte {
	var v byte
	if a.Pulse[0].length > 0 {
		v |= 1
	}
	if a.Pulse[1].length > 0 {
		v |= 2
	}
	if a.Tri.length > 0 {
		v |= 4
	}
	if a.Noise.length > 0 {
		v |= 8
	}
	if a.DMC.left > 0 {
		v |= 0x10
	}
	if a.FrameIRQ {
		v |= 0x40
	}
	if a.DMC.IRQ {
		v |= 0x80
	}
	a.FrameIRQ = false
	return v
}

func (a *APU) quarter() {
	a.Pulse[0].env.clock()
	a.Pulse[1].env.clock()
	a.Noise.env.clock()
	t := &a.Tri
	if t.reload {
		t.linear = t.linLoad
	} else if t.linear > 0 {
		t.linear--
	}
	if !t.control {
		t.reload = false
	}
}

func (a *APU) half() {
	for i := range a.Pulse {
		p := &a.Pulse[i]
		if p.length > 0 && !p.env.loop {
			p.length--
		}
		// sweep
		target := p.sweepTarget()
		if p.sweepDiv == 0 && p.sweepOn && p.shift > 0 && !p.muted(target) {
			p.period = target
		}
		if p.sweepDiv == 0 || p.reload {
			p.sweepDiv, p.reload = p.sweepPer, false
		} else {
			p.sweepDiv--
		}
	}
	if a.Tri.length > 0 && !a.Tri.control {
		a.Tri.length--
	}
	if a.Noise.length > 0 && !a.Noise.env.loop {
		a.Noise.length--
	}
}

func (p *Pulse) sweepTarget() uint16 {
	d := p.period >> p.shift
	if p.sweepNeg {
		if p.second {
			return p.period - d
		}
		return p.period - d - 1
	}
	return p.period + d
}

func (p *Pulse) muted(target uint16) bool { return p.period < 8 || target > 0x7FF }

// SampleBus is the memory the delta-modulation channel reads, holding up
// the CPU for a few cycles.
type SampleBus interface {
	ReadSample(a uint16) byte
}

// Step runs the APU for one CPU cycle.
func (a *APU) Step(bus SampleBus) {
	// frame counter (NTSC timings in CPU cycles)
	a.frameCycle++
	switch a.frameCycle {
	case 7457:
		a.quarter()
	case 14913:
		a.quarter()
		a.half()
	case 22371:
		a.quarter()
	case 29829:
		if !a.frameMode5 {
			a.quarter()
			a.half()
			if !a.frameIRQOff {
				a.FrameIRQ = true
			}
			a.frameCycle = 0
		}
	case 37281:
		a.quarter()
		a.half()
		a.frameCycle = 0
	}

	// timers
	odd := a.frameCycle&1 == 0
	if odd {
		for i := range a.Pulse {
			p := &a.Pulse[i]
			if p.timer == 0 {
				p.timer = p.period
				p.step = (p.step + 1) & 7
			} else {
				p.timer--
			}
		}
		n := &a.Noise
		if n.timer == 0 {
			n.timer = n.period
			bit := uint16(1)
			if n.mode {
				bit = 6
			}
			fb := (n.lfsr ^ n.lfsr>>bit) & 1
			n.lfsr = n.lfsr>>1 | fb<<14
		} else {
			n.timer--
		}
		d := &a.DMC
		if d.timer == 0 {
			d.timer = d.rate/2 - 1
			a.dmcClock(bus)
		} else {
			d.timer--
		}
	}
	t := &a.Tri
	if t.timer == 0 {
		t.timer = t.period
		if t.length > 0 && t.linear > 0 && t.period > 1 {
			t.step = (t.step + 1) & 31
		}
	} else {
		t.timer--
	}

	// mix
	var p1, p2 float64
	for i := range a.Pulse {
		p := &a.Pulse[i]
		if p.length > 0 && !p.muted(p.sweepTarget()) && dutyTable[p.duty][p.step] != 0 {
			if i == 0 {
				p1 = float64(p.env.out())
			} else {
				p2 = float64(p.env.out())
			}
		}
	}
	tr := float64(triTable[t.step])
	var no float64
	if a.Noise.length > 0 && a.Noise.lfsr&1 == 0 {
		no = float64(a.Noise.env.out())
	}
	dm := float64(a.DMC.level)
	var out float64
	if p1+p2 > 0 {
		out = 95.88 / (8128/(p1+p2) + 100)
	}
	if s := tr/8227 + no/12241 + dm/22638; s > 0 {
		out += 159.79 / (1/s + 100)
	}
	a.acc += out
	a.accN++
	a.frac += AudioRate
	if a.frac >= CPUHz {
		a.frac -= CPUHz
		v := a.acc / float64(a.accN)
		a.acc, a.accN = 0, 0
		// a gentle high-pass takes away the DC (about 37 Hz)
		a.hp = 0.993 * (a.hp + v - a.hpIn)
		a.hpIn = v
		s := a.hp * 40000
		if s > 32767 {
			s = 32767
		} else if s < -32768 {
			s = -32768
		}
		a.samples = append(a.samples, int16(s))
	}
}

// TakeSamples is the sound since the last call, 32 kHz; it is good until
// the next Step.
func (a *APU) TakeSamples() []int16 {
	s := a.samples
	a.samples = a.samples[:0]
	return s
}

func (a *APU) dmcClock(bus SampleBus) {
	d := &a.DMC
	if !d.bufFull && d.left > 0 {
		d.buf = bus.ReadSample(d.cur)
		d.bufFull = true
		d.cur++
		if d.cur == 0 {
			d.cur = 0x8000
		}
		d.left--
		if d.left == 0 {
			if d.loop {
				d.cur, d.left = d.addr, d.length
			} else if d.irqOn {
				d.IRQ = true
			}
		}
	}
	if d.bits == 0 {
		d.bits = 8
		if d.bufFull {
			d.shift, d.bufFull, d.silence = d.buf, false, false
		} else {
			d.silence = true
		}
	}
	if !d.silence {
		if d.shift&1 != 0 {
			if d.level <= 125 {
				d.level += 2
			}
		} else if d.level >= 2 {
			d.level -= 2
		}
		d.shift >>= 1
	}
	d.bits--
}
