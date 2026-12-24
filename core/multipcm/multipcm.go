// Package multipcm is Yamaha's YMW-258-F, the "MultiPCM" (Sega's
// 315-5560): 28 voices that play 8- or 12-bit samples from ROM, each with
// an envelope, a glide of its volume, vibrato and tremolo. The samples'
// addresses, loops and envelopes are in a table at the ROM's start.
//
// It makes one stereo sample every 224 clocks.
package multipcm

import "math"

// Clocks is how many of the chip's clocks one sample takes.
const Clocks = 224

const (
	voices = 28
	full   = 0x3FF << 16 // the envelope at its loudest; each 1<<16 is 3/32 dB
	unity  = 1 << 12
)

var (
	attackStep [64]int32
	decayStep  [64]int32
	loud       [0x400]int32      // an envelope as a volume
	levels     [16][128][2]int32 // panning and the total level as volumes
	bend       [8][256]int32     // vibrato
	dip        [8][256]int32     // tremolo
	lfoSpeed   [8]uint16
)

func init() {
	// The envelope's times double every four rates; the fastest is instant
	// in an attack. The times are the published ones, at 44.1 kHz.
	for r := 4; r < 64; r++ {
		ms := max(6222.95/(1+float64(r&3)/4)/math.Exp2(float64(r>>2-1)), 0.45)
		attackStep[r] = int32(0x400 * 65536 / (ms * 44.1))
		decayStep[r] = int32(0x400 * 65536 / (ms * 44.1 * 14.32833))
	}
	attackStep[63] = 0x400 << 16
	db := func(d float64) float64 { return math.Pow(10, d/20) }
	for i := range loud {
		loud[i] = int32(unity * db(float64(i)*96/0x400-96))
	}
	for p := range levels {
		// 1 to 7 turn the left down 3 dB each, 15 to 9 the right; 8 is off
		side := [2]float64{1, 1}
		quiet := func(n int) float64 {
			if n == 7 {
				return 0
			}
			return db(-3 * float64(n))
		}
		switch {
		case p == 8:
			side = [2]float64{}
		case p < 8:
			side[0] = quiet(p)
		default:
			side[1] = quiet(16 - p)
		}
		for l := range levels[p] {
			for s := range side {
				levels[p][l][s] = int32(unity * side[s] * db(-float64(l)*24/64))
			}
		}
	}
	cents := [8]float64{0, 3.378, 5.065, 6.750, 10.114, 20.170, 40.180, 79.307}
	depth := [8]float64{0, 0.4, 0.8, 1.5, 3, 6, 12, 24}
	for n := range bend {
		for i := range bend[n] {
			tri := i // a triangle from 0 up, down below it and back, in 64ths
			switch {
			case i >= 192:
				tri = i - 256
			case i >= 64:
				tri = 128 - i
			}
			bend[n][i] = int32(unity * math.Exp2(cents[n]*float64(tri)/64/1200))
			fall := i
			if i < 128 {
				fall = 127 - i
			} else {
				fall = i - 128
			}
			dip[n][i] = int32(unity * db(-depth[n]*float64(fall)/128))
		}
	}
	hz := [8]float64{0.168, 2.019, 3.196, 4.206, 5.215, 5.888, 6.224, 7.066}
	for i, f := range hz { // of the 65536 in a cycle, each sample at 10 MHz
		lfoSpeed[i] = uint16(f * 65536 * Clocks / 10e6)
	}
}

// The envelope's states.
const (
	attack = iota
	decay1
	decay2
	release
)

type voice struct {
	reg [8]uint8
	on  bool

	// from the sample's table entry
	start, loop, end   uint32
	wide               bool // 12 bits
	ar, d1, d2, dl, rr uint8
	scale              uint8

	pos  uint32 // in the sample, 20.12 bits
	step uint32
	last int32 // the sample before, to interpolate from

	env    int32
	state  uint8
	speed  [4]int32 // by state
	level  int32    // the total level now, 7.12 bits
	target int32
	vib    uint16
	trem   uint16
}

// Chip is the MultiPCM.
type Chip struct {
	// ROM reads the samples' 22-bit address space.
	ROM func(a uint32) uint8

	v           [voices]voice
	cur         int // the voice being written; -1: none
	reg         uint8
	Left, Right int32 // the last sample, 16 bits each
}

func New(rom func(a uint32) uint8) *Chip { return &Chip{ROM: rom} }

// Reset silences every voice.
func (c *Chip) Reset() { *c = Chip{ROM: c.ROM} }

// Write takes a value (0), a voice (1) or a register (2). The voices'
// numbers skip every eighth.
func (c *Chip) Write(a uint32, b uint8) {
	switch a {
	case 0:
		if c.cur >= 0 {
			c.write(&c.v[c.cur], c.reg, b)
		}
	case 1:
		b &= 31
		c.cur = int(b) - int(b>>3)
		if b&7 == 7 {
			c.cur = -1
		}
	case 2:
		c.reg = min(b, 7)
	}
}

func (c *Chip) write(v *voice, r, b uint8) {
	v.reg[r] = b
	switch r {
	case 1:
		c.load(v)
		if v.on {
			v.begin()
		}
	case 2, 3:
		// an octave of 1 plays at the chip's own rate; -8 to 7
		oct := int(int8(v.reg[3]&0xF0)>>4) - 1
		if v.reg[3]>>4 == 8 { // so low that it wraps round
			oct = 7
		}
		v.step = (1024 + v.pitch()) << 2
		if oct >= 0 {
			v.step <<= oct
		} else {
			v.step >>= -oct
		}
	case 4:
		switch {
		case b&0x80 != 0:
			v.on = true
			v.begin()
		case v.on && v.rr == 15:
			v.on = false
		case v.on:
			v.state = release
		}
	case 5: // bit 0: at once, else it glides there
		v.target = int32(b >> 1)
		if b&1 != 0 {
			v.level = v.target << 12
		}
	}
}

// pitch is the ten bits of an octave's fraction.
func (v *voice) pitch() uint32 { return uint32(v.reg[3]&15)<<6 | uint32(v.reg[2]>>2) }

// load reads a sample's entry, twelve bytes.
func (c *Chip) load(v *voice) {
	a := (uint32(v.reg[1]) | uint32(v.reg[2]&1)<<8) * 12
	var b [12]uint32
	for i := range b {
		b[i] = uint32(c.ROM(a + uint32(i)))
	}
	v.start = (b[0]&0x3F)<<16 | b[1]<<8 | b[2]
	v.wide = b[0]&0x40 != 0
	v.loop = b[3]<<8 | b[4]
	v.end = 0x10000 - (b[5]<<8 | b[6])
	v.reg[6], v.reg[7] = uint8(b[7]), uint8(b[11]&15)
	v.ar, v.d1 = uint8(b[8]>>4), uint8(b[8]&15)
	v.dl, v.d2 = uint8(b[9]>>4), uint8(b[9]&15)
	v.scale, v.rr = uint8(b[10]>>4), uint8(b[10]&15)
}

func (v *voice) begin() {
	v.pos, v.last = 0, 0
	v.level = v.target << 12
	v.env, v.state = 0, attack
	key := 0 // higher notes have faster envelopes
	if v.scale != 15 {
		key = (int(int8(v.reg[3]&0xF0)>>4)+int(v.scale))*2 + int(v.pitch()>>9)
	}
	rate := func(r uint8) int {
		switch r {
		case 0:
			return 0
		case 15:
			return 63
		}
		return min(max(4*int(r)+key, 0), 63)
	}
	v.speed = [4]int32{attackStep[rate(v.ar)], decayStep[rate(v.d1)], decayStep[rate(v.d2)], decayStep[rate(v.rr)]}
}

func (v *voice) envelope() int32 {
	s := v.speed[v.state]
	switch v.state {
	case attack:
		if v.env += s; v.env >= full {
			v.env, v.state = full, decay1
		}
	case decay1:
		v.env = max(v.env-s, 0)
		if v.env>>22 <= int32(15-v.dl) {
			v.state = decay2
		}
	case decay2:
		v.env = max(v.env-s, 0)
	case release:
		if v.env = max(v.env-s, 0); v.env == 0 {
			v.on = false
		}
	}
	return loud[v.env>>16]
}

func (c *Chip) sample(v *voice, n uint32) int32 {
	if !v.wide {
		return int32(int8(c.ROM(v.start+n))) << 8
	}
	a := v.start + n>>1*3 // two samples in three bytes
	if n&1 == 0 {
		return int32(int8(c.ROM(a)))<<8 | int32(c.ROM(a+1)&15)<<4
	}
	return int32(int8(c.ROM(a+2)))<<8 | int32(c.ROM(a+1)&0xF0)
}

// Step makes the next sample, in Left and Right.
func (c *Chip) Step() {
	var l, r int32
	for i := range c.v {
		v := &c.v[i]
		if !v.on {
			continue
		}
		n, frac := v.pos>>12, int32(v.pos&(unity-1))
		s := c.sample(v, n)
		out := (s*frac + v.last*(unity-frac)) >> 12
		step := v.step
		lfo := v.reg[6] >> 3 & 7
		if d := v.reg[6] & 7; d != 0 {
			v.vib += lfoSpeed[lfo]
			step = uint32(uint64(step) * uint64(bend[d][v.vib>>8]) >> 12)
		}
		if v.pos += step; v.pos>>12 != n {
			v.last = s
		}
		if v.pos >= v.end<<12 {
			if v.loop < v.end {
				v.pos -= (v.end - v.loop) << 12
			} else {
				v.pos = v.loop << 12
			}
		}
		// the volume glides through its whole range in 78 ms up, 156 down
		switch t := v.target << 12; {
		case v.level > t:
			v.level = max(v.level-152, t)
		case v.level < t:
			v.level = min(v.level+76, t)
		}
		if d := v.reg[7] & 7; d != 0 {
			v.trem += lfoSpeed[lfo]
			out = out * dip[d][v.trem>>8] >> 12
		}
		out = out * v.envelope() >> 12
		g := &levels[v.reg[0]>>4][v.level>>12]
		l += out * g[0] >> 12
		r += out * g[1] >> 12
	}
	c.Left = min(max(l, -32768), 32767)
	c.Right = min(max(r, -32768), 32767)
}
