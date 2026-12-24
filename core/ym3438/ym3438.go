// Package ym3438 is Yamaha's YM3438 (OPN2C), the CMOS version of the
// YM2612: six FM voices of four operators each, two timers and a direct
// 8-bit output in place of the sixth voice.
//
// It makes one stereo sample every 144 clocks. The CSM mode, in which
// timer A keys the third voice, isn't here.
package ym3438

import "math"

// Clocks is how many of the chip's clocks one sample takes.
const Clocks = 144

// The sine and power functions work on logarithms, as the chip does: a
// quarter sine as 4.8 bits of attenuation, and 2^-x for a fraction x/256.
var (
	logSin [256]uint16
	exp2   [256]uint16
)

func init() {
	for i := range logSin {
		s := math.Sin(float64(2*i+1) / 1024 * math.Pi)
		logSin[i] = uint16(math.Round(-math.Log2(s) * 256))
		exp2[i] = uint16(math.Round(math.Exp2(1-float64(i+1)/256)*1024)) << 2
	}
}

// detune is what the four detune settings add to the phase step, by key.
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

// vibrato is how far the LFO bends the pitch at each eighth of its swing,
// in quarters of the frequency's top seven bits; settings 6 and 7 are two
// and four times setting 5.
var vibrato = [6][8]uint8{
	{}, {0, 0, 0, 0, 1, 1, 1, 1}, {0, 0, 0, 1, 1, 1, 2, 2},
	{0, 0, 1, 1, 2, 2, 3, 3}, {0, 0, 1, 2, 2, 2, 3, 4}, {0, 0, 2, 3, 4, 4, 5, 6},
}

// lfoPeriod is how many samples each of the LFO's 128 steps lasts.
var lfoPeriod = [8]int{108, 77, 71, 67, 62, 44, 8, 5}

const (
	attack = iota
	decay
	sustain
	release
)

const silent = 0x3FF // the envelope's 96 dB

type op struct {
	// registers
	dt, mul, tl, ks, ar, dr, sr, sl, rr uint8
	am                                  bool
	ssg                                 uint8

	phase  uint32
	env    uint32 // attenuation, 0 to silent
	state  uint8
	key    bool
	invert bool // the SSG envelope is upside down
}

type voice struct {
	op          [4]op // in the order they feed one another
	freq        uint16
	alg, fb     uint8
	ams, pms    uint8
	left, right bool
	last        [2]int32 // operator 1's last two outputs
}

// Chip is the YM3438.
type Chip struct {
	v       [6]voice
	addr    [2]uint8
	latch   [2]uint8  // the high frequency bits, held until the low are written
	freq3   [3]uint16 // operators 1 to 3 of the third voice, when it has them apart
	latch3  uint8
	special bool

	lfoOn       bool
	lfoRate     uint8
	lfoCount    int
	lfoStep     uint8
	dacOn       bool
	dac         uint8
	envCount    uint32
	envDiv      uint8
	timerA      uint16
	timerB      uint8
	countA      int
	countB      int
	control     uint8 // register 0x27
	status      uint8
	Left, Right int32 // the last sample, 16 bits each
}

// New makes a chip that has been reset.
func New() *Chip {
	c := &Chip{}
	c.Reset()
	return c
}

func (c *Chip) Reset() {
	*c = Chip{}
	for i := range c.v {
		v := &c.v[i]
		v.left, v.right = true, true
		for j := range v.op {
			v.op[j].env, v.op[j].state = silent, release
		}
	}
}

// Read is the status: bits 0 and 1 are timers A and B; it is never busy.
func (c *Chip) Read(uint32) uint8 { return c.status }

// IRQ is the interrupt pin.
func (c *Chip) IRQ() bool { return c.status != 0 }

// Write takes the chip's four addresses: a register's number then its
// value, for voices 1 to 3 and then for 4 to 6.
func (c *Chip) Write(a uint32, b uint8) {
	bank := a >> 1 & 1
	if a&1 == 0 {
		c.addr[bank] = b
		return
	}
	r := c.addr[bank]
	if r < 0x30 {
		if bank == 0 {
			c.writeCommon(r, b)
		}
		return
	}
	n := r & 3
	if n == 3 {
		return
	}
	v := &c.v[uint32(n)+3*bank]
	if r < 0xA0 {
		o := &v.op[[4]int{0, 2, 1, 3}[r>>2&3]]
		switch r >> 4 {
		case 3:
			o.dt, o.mul = b>>4&7, b&15
		case 4:
			o.tl = b & 0x7F
		case 5:
			o.ks, o.ar = b>>6, b&31
		case 6:
			o.am, o.dr = b&0x80 != 0, b&31
		case 7:
			o.sr = b & 31
		case 8:
			o.sl, o.rr = b>>4, b&15
		case 9:
			o.ssg = b & 15
		}
		return
	}
	switch r >> 2 {
	case 0xA0 >> 2:
		v.freq = uint16(c.latch[bank])<<8 | uint16(b)
	case 0xA4 >> 2:
		c.latch[bank] = b & 0x3F
	case 0xA8 >> 2: // operators 3, 1 and 2 of the third voice
		if bank == 0 {
			c.freq3[[3]int{2, 0, 1}[n]] = uint16(c.latch3)<<8 | uint16(b)
		}
	case 0xAC >> 2:
		if bank == 0 {
			c.latch3 = b & 0x3F
		}
	case 0xB0 >> 2:
		v.fb, v.alg = b>>3&7, b&7
	case 0xB4 >> 2:
		v.left, v.right = b&0x80 != 0, b&0x40 != 0
		v.ams, v.pms = b>>4&3, b&7
	}
}

func (c *Chip) writeCommon(r, b uint8) {
	switch r {
	case 0x22:
		c.lfoOn, c.lfoRate = b&8 != 0, b&7
		if !c.lfoOn {
			c.lfoStep, c.lfoCount = 0, 0
		}
	case 0x24:
		c.timerA = c.timerA&3 | uint16(b)<<2
	case 0x25:
		c.timerA = c.timerA&^3 | uint16(b&3)
	case 0x26:
		c.timerB = b
	case 0x27:
		if b&1 != 0 && c.control&1 == 0 {
			c.countA = 1024 - int(c.timerA)
		}
		if b&2 != 0 && c.control&2 == 0 {
			c.countB = 16 * (256 - int(c.timerB))
		}
		c.status &^= b >> 4 & 3
		c.special = b&0xC0 != 0
		c.control = b
	case 0x28:
		if b&3 == 3 {
			return
		}
		v := &c.v[b&3+b>>2&1*3]
		for i := range v.op {
			c.keyOp(v, i, b>>(4+i)&1 != 0)
		}
	case 0x2A:
		c.dac = b
	case 0x2B:
		c.dacOn = b&0x80 != 0
	}
}

func (c *Chip) keyOp(v *voice, i int, on bool) {
	o := &v.op[i]
	if on == o.key {
		return
	}
	o.key = on
	if on {
		o.phase = 0
		o.invert = o.ssg&0xC == 0xC
		o.begin(keyCode(c.opFreq(v, i)))
		return
	}
	if o.invert {
		o.env = (0x200 - o.env) & silent
		o.invert = false
	}
	o.state = release
}

func (o *op) begin(key uint8) {
	o.state = attack
	if o.rate(key) >= 62 {
		o.env = 0
	}
}

// opFreq is an operator's block (3 bits) and frequency (11).
func (c *Chip) opFreq(v *voice, i int) uint16 {
	if c.special && v == &c.v[2] && i < 3 {
		return c.freq3[i]
	}
	return v.freq
}

// keyCode is the block and two bits telling the quarter of the octave.
func keyCode(f uint16) uint8 {
	k := uint8(f>>11&7)<<2 | uint8(f>>10&1)<<1
	switch top := f >> 7 & 15; {
	case top == 7 || top >= 9:
		k |= 1
	}
	return k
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
	switch {
	case o.state == attack:
		if rate < 62 {
			o.env = uint32(int32(o.env) + int32(^o.env)*int32(inc)>>4)
		}
		return
	case o.ssg&8 == 0:
		o.env += inc
	case o.env < 0x200:
		o.env += 4 * inc
	}
	o.env = min(o.env, silent)
}

// stepSSG repeats, turns round or holds an SSG envelope that has run down.
func (o *op) stepSSG(key uint8) {
	if o.env < 0x200 {
		return
	}
	if o.ssg&1 != 0 { // hold
		o.invert = o.ssg>>2&1 != o.ssg>>1&1
		if o.state != attack {
			o.env = silent
			if o.invert {
				o.env = 0x200
			}
		}
	} else {
		if o.ssg&2 != 0 {
			o.invert = !o.invert
		} else {
			o.phase = 0
		}
		if o.state == decay || o.state == sustain {
			o.begin(key)
		}
	}
	if o.state == release {
		o.env = silent
	}
}

func (o *op) stepPhase(f uint16, pms uint8, lfo int32, key uint8) {
	fnum := int32(f&0x7FF) << 1
	if pms != 0 && lfo != 0 {
		top, by := int32(f>>4&0x7F), lfo
		if by < 0 {
			by = -by
		}
		q := vibrato[min(pms, 5)][by]
		var bend int32
		if q&4 != 0 {
			bend += top
		}
		if q&2 != 0 {
			bend += top >> 1
		}
		if q&1 != 0 {
			bend += top >> 2
		}
		if pms > 5 {
			bend <<= pms - 5
		}
		bend >>= 2
		if lfo < 0 {
			bend = -bend
		}
		fnum = (fnum + bend) & 0xFFF
	}
	step := fnum << (f >> 11 & 7) >> 2
	d := int32(detune[key&31][o.dt&3])
	if o.dt&4 != 0 {
		d = -d
	}
	step = (step + d) & 0x1FFFF
	if o.mul == 0 {
		o.phase += uint32(step >> 1)
	} else {
		o.phase += uint32(step) * uint32(o.mul)
	}
}

// out is the operator's 14-bit output with its phase shifted by mod.
func (o *op) out(mod int32, tremolo uint32) int32 {
	att := o.env
	if o.invert {
		att = (0x200 - att) & silent
	}
	if o.am {
		att += tremolo
	}
	att = min(att+uint32(o.tl)<<3, silent)
	p := o.phase>>10 + uint32(mod)
	i := p & 0xFF
	if p&0x100 != 0 {
		i ^= 0xFF
	}
	a := uint32(logSin[i]) + att<<2
	r := int32(exp2[a&0xFF] >> (a >> 8))
	if p&0x200 != 0 {
		return -r
	}
	return r
}

// sample is the voice's output, 14 bits signed.
func (v *voice) sample(tremolo uint32) int32 {
	var fb int32
	if v.fb != 0 {
		fb = (v.last[0] + v.last[1]) >> (10 - v.fb)
	}
	o1 := v.op[0].out(fb, tremolo)
	v.last[0], v.last[1] = v.last[1], o1
	f := func(i int, mod int32) int32 { return v.op[i].out(mod>>1, tremolo) }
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
	return min(max(r, -8192), 8191)
}

func (c *Chip) stepTimers() {
	if c.control&1 != 0 {
		if c.countA--; c.countA <= 0 {
			c.countA = 1024 - int(c.timerA)
			c.status |= c.control >> 2 & 1
		}
	}
	if c.control&2 != 0 {
		if c.countB--; c.countB <= 0 {
			c.countB = 16 * (256 - int(c.timerB))
			c.status |= c.control >> 2 & 2
		}
	}
}

// Step makes the next sample, in Left and Right.
func (c *Chip) Step() { c.step(5) } // the converter has nine bits

// StepOPNB makes the next sample as the YM2610's FM part does: the same
// voices, 13 bits each, summed whole. Left and Right are the sums.
func (c *Chip) StepOPNB() { c.step(1) }

func (c *Chip) step(shift uint) {
	c.stepTimers()

	// the LFO is a triangle for the volume and, at a quarter of its height,
	// a wave to either side for the pitch
	var pitch int32
	tremolo := uint32(63)
	if c.lfoOn {
		if c.lfoCount++; c.lfoCount >= lfoPeriod[c.lfoRate] {
			c.lfoCount = 0
			c.lfoStep = (c.lfoStep + 1) & 0x7F
		}
		tremolo = uint32(c.lfoStep & 0x3F)
		if c.lfoStep&0x40 == 0 {
			tremolo ^= 0x3F
		}
		pitch = int32(c.lfoStep >> 2 & 7)
		if c.lfoStep&0x20 != 0 {
			pitch ^= 7
		}
		if c.lfoStep&0x40 != 0 {
			pitch = -pitch
		}
	}

	if c.envDiv++; c.envDiv == 3 {
		c.envDiv = 0
		c.envCount++
	}
	var l, r int32
	for i := range c.v {
		v := &c.v[i]
		var keys [4]uint8
		busy := false
		for j := range v.op {
			o := &v.op[j]
			if o.state == release && o.env == silent {
				continue
			}
			busy = true
			f := c.opFreq(v, j)
			keys[j] = keyCode(f)
			if o.ssg&8 != 0 {
				o.stepSSG(keys[j])
			} else {
				o.invert = false
			}
			if c.envDiv == 0 {
				o.stepEnvelope(c.envCount, keys[j])
			}
			o.stepPhase(f, v.pms, pitch, keys[j])
		}
		var s int32
		switch {
		case i == 5 && c.dacOn:
			s = (int32(c.dac) - 0x80) << 6
		case busy:
			s = v.sample(tremolo << 1 >> (1<<(3-v.ams) - 1))
		default:
			v.last = [2]int32{}
		}
		s >>= shift
		if v.left {
			l += s
		}
		if v.right {
			r += s
		}
	}
	if shift == 1 {
		c.Left, c.Right = l, r
		return
	}
	c.Left, c.Right = l*128/6, r*128/6
}
