package nes

// APU is the 2A03's sound: two pulse channels, a triangle, noise and the
// delta-modulation (DMC) sample channel, with the frame counter that
// clocks their envelopes, sweeps and length counters. It runs from one
// change of its output to the next, and each change goes into the 32 kHz
// sound as a band-limited step (blip.go).
type APU struct {
	Pulse [2]Pulse
	Tri   Triangle
	Noise Noise
	DMC   DMC

	frameMode5  bool
	frameIRQOff bool
	FrameIRQ    bool
	frameCycle  int

	Mute bool `state:"-"` // make no sound (the channels' counters still run)

	out     float64 // the mixer's output now
	blip    blip
	samples []int16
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
	*a = APU{Mute: a.Mute}
	a.Noise.lfsr = 1
	a.Pulse[1].second = true
	a.Noise.period = noisePeriods[0]
	a.DMC.rate = dmcRates[0]
	a.DMC.timer = a.DMC.rate
	a.DMC.bits = 8
	a.DMC.silence = true
	a.DMC.length = 1
	a.DMC.addr = 0xC000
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
		a.frameCycle = -3 // it starts again a few cycles later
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

// sweepTarget is the period the sweep unit works out; going down it stops
// at 0.
func (p *Pulse) sweepTarget() uint16 {
	d := p.period >> p.shift
	if p.sweepNeg {
		if !p.second {
			d++
		}
		if d > p.period {
			return 0
		}
		return p.period - d
	}
	return p.period + d
}

func (p *Pulse) muted(target uint16) bool { return p.period < 8 || target > 0x7FF }

// SampleBus is the memory the delta-modulation channel reads, holding up
// the CPU for a few cycles.
type SampleBus interface {
	ReadSample(a uint16) byte
}

// frameSteps are the frame counter's steps (NTSC, in CPU cycles).
var frameSteps = [5]int{7457, 14913, 22371, 29829, 37281}

// never is longer than anything waits.
const never = 1 << 30

// Until is the number of cycles to the next thing the CPU can feel: the
// frame counter's interrupt, or a sample byte fetched.
func (a *APU) Until() int {
	n := never
	if !a.frameMode5 && !a.frameIRQOff {
		n = 29829 - a.frameCycle
		if n <= 0 {
			n += 29830
		}
	}
	if a.DMC.left > 0 {
		if !a.DMC.bufFull {
			return 1
		}
		if k := int(a.DMC.timer) + int(a.DMC.bits-1)*int(a.DMC.rate); k < n {
			n = k
		}
	}
	return n
}

// Step runs the APU for one CPU cycle.
func (a *APU) Step(bus SampleBus) { a.Run(bus, 1) }

// count moves a timer of the given period on by n cycles and reports how
// many times it ran out.
func count(timer *uint16, period, n int) int {
	t := int(*timer)
	if n < t {
		*timer = uint16(t - n)
		return 0
	}
	n -= t
	*timer = uint16(period - n%period)
	return 1 + n/period
}

// Run runs the APU for n CPU cycles.
func (a *APU) Run(bus SampleBus, n int) {
	a.dmcFill(bus)
	for n > 0 {
		k := n
		// up to the frame counter's next step
		wrap := 29830
		if a.frameMode5 {
			wrap = 37282
		}
		step := 0
		for step < 4 && a.frameCycle >= frameSteps[step] {
			step++
		}
		next := frameSteps[step]
		if a.frameCycle >= next || next > wrap {
			next = wrap
		}
		if d := next - a.frameCycle; d < k {
			k = d
		}
		if d := int(a.DMC.timer); d < k && (a.DMC.left > 0 || !a.DMC.silence || a.DMC.bufFull) {
			k = d
		}
		// up to the next step of a channel that can be heard
		if !a.Mute {
			for i := range a.Pulse {
				p := &a.Pulse[i]
				if d := int(p.timer); d < k && p.length > 0 && !p.muted(p.sweepTarget()) {
					k = d
				}
			}
			if d := int(a.Noise.timer); d < k && a.Noise.length > 0 {
				k = d
			}
			if d := int(a.Tri.timer); d < k && a.Tri.running() {
				k = d
			}
		}
		if k < 1 {
			k = 1
		}
		n -= k
		a.blip.at += int64(k) * AudioRate

		a.frameCycle += k
		if a.frameCycle == next {
			a.frameStep(next)
		}
		for i := range a.Pulse {
			p := &a.Pulse[i]
			p.step = (p.step + byte(count(&p.timer, 2*(int(p.period)+1), k))) & 7
		}
		if s := count(&a.Tri.timer, int(a.Tri.period)+1, k); s > 0 && a.Tri.running() {
			a.Tri.step = (a.Tri.step + byte(s&31)) & 31
		}
		if s := count(&a.Noise.timer, int(a.Noise.period), k); !a.Mute {
			for ; s > 0; s-- {
				a.Noise.clock()
			}
		}
		for s := count(&a.DMC.timer, int(a.DMC.rate), k); s > 0; s-- {
			a.dmcClock(bus)
		}
		if !a.Mute {
			if o := a.mix(); o != a.out {
				a.blip.add(o - a.out)
				a.out = o
			}
		}
	}
}

// frameStep is the frame counter reaching one of its steps.
func (a *APU) frameStep(at int) {
	switch at {
	case 7457, 22371:
		a.quarter()
	case 14913, 37281:
		a.quarter()
		a.half()
	case 29829:
		if !a.frameMode5 {
			a.quarter()
			a.half()
			if !a.frameIRQOff {
				a.FrameIRQ = true
			}
		}
	default:
		a.frameCycle = 0
	}
}

func (t *Triangle) running() bool { return t.length > 0 && t.linear > 0 && t.period > 1 }

func (n *Noise) clock() {
	bit := uint16(1)
	if n.mode {
		bit = 6
	}
	fb := (n.lfsr ^ n.lfsr>>bit) & 1
	n.lfsr = n.lfsr>>1 | fb<<14
}

// mix is the output for the channels' levels now (0 to 1).
func (a *APU) mix() float64 {
	pulses := 0
	for i := range a.Pulse {
		p := &a.Pulse[i]
		if p.length > 0 && dutyTable[p.duty][p.step] != 0 && !p.muted(p.sweepTarget()) {
			pulses += int(p.env.out())
		}
	}
	no := 0
	if a.Noise.length > 0 && a.Noise.lfsr&1 == 0 {
		no = int(a.Noise.env.out())
	}
	return pulseMix[pulses] + tndMix[int(triTable[a.Tri.step])<<11|no<<7|int(a.DMC.level)]
}

// The mixer is two resistor networks: the pulses, and the other three.
var (
	pulseMix [31]float64
	tndMix   [16 << 11]float64
)

func init() {
	for i := range pulseMix {
		if i > 0 {
			pulseMix[i] = 95.88 / (8128/float64(i) + 100)
		}
	}
	for i := range tndMix {
		if s := float64(i>>11)/8227 + float64(i>>7&15)/12241 + float64(i&127)/22638; s > 0 {
			tndMix[i] = 159.79 / (1/s + 100)
		}
	}
}

// TakeSamples is the sound since the last call, 32 kHz; it is good until
// the next one.
func (a *APU) TakeSamples() []int16 {
	a.samples = a.blip.take(a.samples[:0])
	return a.samples
}

// dmcFill fetches the next byte of the sample when the buffer is empty.
func (a *APU) dmcFill(bus SampleBus) {
	d := &a.DMC
	if d.bufFull || d.left == 0 {
		return
	}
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

// dmcClock plays the sample's next bit.
func (a *APU) dmcClock(bus SampleBus) {
	d := &a.DMC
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
	if d.bits == 0 {
		d.bits = 8
		if d.bufFull {
			d.shift, d.bufFull, d.silence = d.buf, false, false
			a.dmcFill(bus)
		} else {
			d.silence = true
		}
	}
}
