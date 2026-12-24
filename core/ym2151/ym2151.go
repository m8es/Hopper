// Package ym2151 is Yamaha's YM2151 (OPM): eight FM voices of four operators
// each, pitched by note rather than by frequency, with noise for the last
// operator, an LFO of four shapes and two timers.
//
// It makes one stereo sample every 64 clocks.
package ym2151

import "math"

// Clocks is how many of the chip's clocks one sample takes.
const Clocks = 64

// The sine and power functions work on logarithms, as the chip does: a
// quarter sine as 4.8 bits of attenuation, and 2^-x for a fraction x/256.
var (
	logSin [256]uint16
	exp2   [256]uint16
	// pitch is the phase step in the top octave, for each 64th of a
	// semitone; the chip keeps it in multiples of 32.
	pitch [768]uint32
)

func init() {
	for i := range logSin {
		s := math.Sin(float64(2*i+1) / 1024 * math.Pi)
		logSin[i] = uint16(math.Round(-math.Log2(s) * 256))
		exp2[i] = uint16(math.Round(math.Exp2(1-float64(i+1)/256)*1024)) << 2
	}
	for i := range pitch {
		pitch[i] = uint32(1299*math.Exp2(float64(i)/768)) * 32
	}
}

// detune is what the four fine detune settings add to the phase step, by key.
var detune = [32][4]uint8{
	{0, 0, 1, 2}, {0, 0, 1, 2}, {0, 0, 1, 2}, {0, 0, 1, 2},
	{0, 1, 2, 2}, {0, 1, 2, 3}, {0, 1, 2, 3}, {0, 1, 2, 3},
	{0, 1, 2, 4}, {0, 1, 3, 4}, {0, 1, 3, 4}, {0, 1, 3, 5},
	{0, 2, 4, 5}, {0, 2, 4, 6}, {0, 2, 4, 6}, {0, 2, 5, 7},
	{0, 2, 5, 8}, {0, 3, 6, 8}, {0, 3, 6, 9}, {0, 3, 7, 10},
	{0, 4, 8, 11}, {0, 4, 8, 12}, {0, 4, 9, 13}, {0, 5, 10, 14},
	{0, 5, 11, 16}, {0, 6, 12, 17}, {0, 6, 13, 19}, {0, 7, 14, 20},
	{0, 8, 16, 22}, {0, 8, 16, 22}, {0, 8, 16, 22}, {0, 8, 16, 22},
}

// coarse is the second detune, in 64ths of a semitone: 6, 7.8 and 9.5
// semitones up.
var coarse = [4]int32{0, 384, 500, 608}

const (
	attack = iota
	decay
	sustain
	release
)

const silent = 0x3FF // the envelope's 96 dB

type op struct {
	// registers
	dt1, dt2, mul, tl, ks, ar, dr, sr, sl, rr uint8
	am                                        bool

	phase uint32
	env   uint32 // attenuation, 0 to silent
	state uint8
	key   bool // as the key register has it
	csm   bool // held by timer A
}

type voice struct {
	op          [4]op // in the order they feed one another
	code, frac  uint8 // the octave and note, and 64ths of a semitone
	alg, fb     uint8
	ams, pms    uint8
	left, right bool
	last        [2]int32 // operator 1's last two outputs
}

// Chip is the YM2151.
type Chip struct {
	v    [8]voice
	addr uint8

	lfoRate, lfoWave uint8
	amd, pmd         uint8
	lfoHold          bool
	lfoCount         uint32
	lfoNoise         uint8

	noiseOn    bool
	noiseRate  uint8
	noiseCount uint8
	noise      uint32
	noiseBit   bool

	envCount    uint32
	envDiv      uint8
	timerA      uint16
	timerB      uint8
	countA      int
	countB      int
	control     uint8 // register 0x14
	status      uint8
	Port        uint8 // the CT1 and CT2 pins, bits 0 and 1
	Left, Right int32 // the last sample, 16 bits each
}

// New makes a chip that has been reset.
func New() *Chip {
	c := &Chip{}
	c.Reset()
	return c
}

func (c *Chip) Reset() {
	*c = Chip{noise: 1}
	for i := range c.v {
		for j := range c.v[i].op {
			o := &c.v[i].op[j]
			o.env, o.state = silent, release
		}
	}
}

// Read is the status: bits 0 and 1 are timers A and B; it is never busy.
func (c *Chip) Read() uint8 { return c.status }

// IRQ is the interrupt pin.
func (c *Chip) IRQ() bool { return c.status != 0 }

// Write takes the chip's two addresses: a register's number, then its value.
func (c *Chip) Write(a uint16, b uint8) {
	if a&1 == 0 {
		c.addr = b
		return
	}
	r := c.addr
	v := &c.v[r&7]
	o := &v.op[[4]int{0, 2, 1, 3}[r>>3&3]]
	switch r >> 5 {
	case 0:
		c.writeCommon(r, b)
	case 1:
		switch r >> 3 & 3 {
		case 0:
			v.right, v.left = b&0x80 != 0, b&0x40 != 0
			v.fb, v.alg = b>>3&7, b&7
		case 1:
			v.code = b & 0x7F
		case 2:
			v.frac = b >> 2
		case 3:
			v.pms, v.ams = b>>4&7, b&3
		}
	case 2:
		o.dt1, o.mul = b>>4&7, b&15
	case 3:
		o.tl = b & 0x7F
	case 4:
		o.ks, o.ar = b>>6, b&31
	case 5:
		o.am, o.dr = b&0x80 != 0, b&31
	case 6:
		o.dt2, o.sr = b>>6, b&31
	case 7:
		o.sl, o.rr = b>>4, b&15
	}
}

func (c *Chip) writeCommon(r, b uint8) {
	switch r {
	case 0x01:
		c.lfoHold = b&2 != 0
	case 0x08:
		v := &c.v[b&7]
		for i := range v.op {
			o := &v.op[i]
			o.setKey(b>>(3+i)&1 != 0, o.csm, v.code>>2)
		}
	case 0x0F:
		c.noiseOn, c.noiseRate = b&0x80 != 0, b&31^31
	case 0x10:
		c.timerA = c.timerA&3 | uint16(b)<<2
	case 0x11:
		c.timerA = c.timerA&^3 | uint16(b&3)
	case 0x12:
		c.timerB = b
	case 0x14:
		if b&1 != 0 && c.control&1 == 0 {
			c.countA = 1024 - int(c.timerA)
		}
		if b&2 != 0 && c.control&2 == 0 {
			c.countB = 16 * (256 - int(c.timerB))
		}
		c.status &^= b >> 4 & 3
		c.control = b
	case 0x18:
		c.lfoRate = b
	case 0x19:
		if b&0x80 != 0 {
			c.pmd = b & 0x7F
		} else {
			c.amd = b
		}
	case 0x1B:
		c.Port, c.lfoWave = b>>6, b&3
	}
}

func (o *op) setKey(key, csm bool, code uint8) {
	was := o.key || o.csm
	o.key, o.csm = key, csm
	switch on := key || csm; {
	case on && !was:
		o.phase = 0
		o.state = attack
		if o.rate(code) >= 62 {
			o.env = 0
		}
	case !on && was:
		o.state = release
	}
}

// rate is the current state's, 0 to 63, faster for higher keys.
func (o *op) rate(key uint8) uint32 {
	var r uint32
	switch o.state {
	case attack:
		r = uint32(o.ar) * 2
	case decay:
		r = uint32(o.dr) * 2
	case sustain:
		r = uint32(o.sr) * 2
	case release:
		r = uint32(o.rr)*4 + 2
	}
	if r == 0 {
		return 0
	}
	return min(r+uint32(key>>(3-o.ks)), 63)
}

// increment is how much the envelope moves on the step'th of a rate's
// eight steps.
func increment(rate, step uint32) uint32 {
	bit := func(m [4]uint32) uint32 { return m[rate&3] >> step & 1 }
	switch {
	case rate < 2:
		return 0
	case rate < 6:
		return 0xAA >> step & 1
	case rate < 8:
		return 0xEE >> step & 1
	case rate < 48:
		return bit([4]uint32{0xAA, 0xBA, 0xEE, 0xFE})
	case rate < 60:
		return 1 << (rate>>2 - 12) << bit([4]uint32{0, 0x88, 0xAA, 0xEE})
	}
	return 8
}

func (o *op) stepEnvelope(count uint32, key uint8) {
	if o.state == attack && o.env == 0 {
		o.state = decay
	}
	if o.state == decay {
		level := uint32(o.sl) << 5
		if o.sl == 15 {
			level = 31 << 5
		}
		if o.env >= level {
			o.state = sustain
		}
	}
	rate := o.rate(key)
	sh := rate >> 2
	count <<= sh
	if count&0x7FF != 0 {
		return
	}
	inc := increment(rate, count>>max(sh, 11)&7)
	if o.state == attack {
		if rate < 62 {
			o.env = uint32(int32(o.env) + int32(^o.env)*int32(inc)>>4)
		}
		return
	}
	o.env = min(o.env+inc, silent)
}

// stepPhase moves the operator on by a sample; bend is the LFO's, in 64ths
// of a semitone.
func (o *op) stepPhase(code, frac uint8, bend int32) {
	// a note's number skips every fourth value
	n := int32(code>>4)*768 + int32(code&15-code>>2&3)<<6 + int32(frac)
	n = min(max(n+coarse[o.dt2]+bend, 0), 8*768-1)
	step := pitch[n%768] >> (7 - n/768)
	d := uint32(detune[code>>2][o.dt1&3])
	if o.dt1&4 != 0 {
		d = -d
	}
	step = (step + d) & 0x1FFFF
	if o.mul == 0 {
		o.phase += step >> 1
	} else {
		o.phase += step * uint32(o.mul)
	}
}

// level is the operator's attenuation, 0 to silent.
func (o *op) level(tremolo uint32) uint32 {
	att := o.env + uint32(o.tl)<<3
	if o.am {
		att += tremolo
	}
	return min(att, silent)
}

// out is the operator's 14-bit output with its phase shifted by mod.
func (o *op) out(mod int32, tremolo uint32) int32 {
	p := o.phase>>10 + uint32(mod)
	i := p & 0xFF
	if p&0x100 != 0 {
		i ^= 0xFF
	}
	a := uint32(logSin[i]) + o.level(tremolo)<<2
	r := int32(exp2[a&0xFF] >> (a >> 8))
	if p&0x200 != 0 {
		return -r
	}
	return r
}

// sample is the voice's output, 16 bits signed. The last voice's last
// operator can be noise.
func (c *Chip) sample(v *voice, tremolo uint32, noise bool) int32 {
	var fb int32
	if v.fb != 0 {
		fb = (v.last[0] + v.last[1]) >> (10 - v.fb)
	}
	o1 := v.op[0].out(fb, tremolo)
	v.last[0], v.last[1] = v.last[1], o1
	f := func(i int, mod int32) int32 {
		if i == 3 && noise {
			r := int32(v.op[3].level(tremolo)^silent) << 1
			if c.noiseBit {
				return -r
			}
			return r
		}
		return v.op[i].out(mod>>1, tremolo)
	}
	var r int32
	switch v.alg {
	case 0:
		r = f(3, f(2, f(1, o1)))
	case 1:
		r = f(3, f(2, o1+f(1, 0)))
	case 2:
		r = f(3, o1+f(2, f(1, 0)))
	case 3:
		r = f(3, f(1, o1)+f(2, 0))
	case 4:
		r = f(1, o1) + f(3, f(2, 0))
	case 5:
		r = f(1, o1) + f(2, o1) + f(3, o1)
	case 6:
		r = f(1, o1) + f(2, 0) + f(3, 0)
	case 7:
		r = o1 + f(1, 0) + f(2, 0) + f(3, 0)
	}
	return min(max(r, -32768), 32767)
}

func (c *Chip) stepTimers() {
	fired := false
	if c.control&1 != 0 {
		if c.countA--; c.countA <= 0 {
			c.countA = 1024 - int(c.timerA)
			c.status |= c.control >> 2 & 1
			fired = c.control&0x80 != 0
		}
	}
	if c.control&2 != 0 {
		if c.countB--; c.countB <= 0 {
			c.countB = 16 * (256 - int(c.timerB))
			c.status |= c.control >> 2 & 2
		}
	}
	// CSM: timer A strikes every key, for one sample
	for i := range c.v {
		v := &c.v[i]
		for j := range v.op {
			if o := &v.op[j]; o.csm || fired {
				o.setKey(o.key, false, v.code>>2)
				o.setKey(o.key, fired, v.code>>2)
			}
		}
	}
}

// stepLFO moves the noise and the LFO on, and gives the LFO's swing for the
// volume (0 to 255) and the pitch (-128 to 127), at their depths.
func (c *Chip) stepLFO() (am uint32, pm int32) {
	for range 2 {
		c.noise = c.noise<<1 | (c.noise>>17^c.noise>>14^1)&1
		if c.noiseCount++; c.noiseCount > c.noiseRate {
			c.noiseCount = 0
			c.noiseBit = c.noise>>17&1 != 0
		}
	}
	was := c.lfoCount >> 22
	c.lfoCount += uint32(16|c.lfoRate&15) << (c.lfoRate >> 4)
	if c.lfoHold {
		c.lfoCount = 0
	}
	if c.lfoCount>>22 != was {
		c.lfoNoise = uint8(c.noise >> 17)
	}
	i := uint8(c.lfoCount >> 22)
	var a uint8
	var p int8
	switch c.lfoWave {
	case 0: // a saw
		a, p = ^i, int8(i)
	case 1: // a square
		if i < 0x80 {
			a = 0xFF
		}
		p = int8(a ^ 0x80)
	case 2: // a triangle
		if a = i << 1; i < 0x80 {
			a = ^i << 1
		}
		if p = int8(a); i&0x40 == 0 {
			p = int8(^a)
		}
	case 3:
		a, p = c.lfoNoise, int8(c.lfoNoise)
	}
	return uint32(a) * uint32(c.amd) >> 7, int32(p) * int32(c.pmd) >> 7
}

// Step makes the next sample, in Left and Right.
func (c *Chip) Step() {
	c.stepTimers()
	am, pm := c.stepLFO()
	if c.envDiv++; c.envDiv == 3 {
		c.envDiv = 0
		c.envCount++
	}
	c.Left, c.Right = 0, 0
	for i := range c.v {
		v := &c.v[i]
		busy := false
		var bend int32
		switch {
		case v.pms == 0:
		case v.pms < 6:
			bend = pm >> (6 - v.pms)
		default:
			bend = pm << (v.pms - 5)
		}
		for j := range v.op {
			o := &v.op[j]
			if o.state == release && o.env == silent {
				continue
			}
			busy = true
			if c.envDiv == 0 {
				o.stepEnvelope(c.envCount, v.code>>2)
			}
			o.stepPhase(v.code, v.frac, bend)
		}
		if !busy {
			v.last = [2]int32{}
			continue
		}
		var tremolo uint32
		if v.ams != 0 {
			tremolo = am << (v.ams - 1)
		}
		s := c.sample(v, tremolo, i == 7 && c.noiseOn)
		if v.left {
			c.Left += s
		}
		if v.right {
			c.Right += s
		}
	}
	c.Left = min(max(c.Left, -32768), 32767)
	c.Right = min(max(c.Right, -32768), 32767)
}
