// Package qsound is Capcom's QSound chip (DL-1425, a DSP16 with its program
// inside): sixteen voices of 8-bit samples, each at its own pitch and place
// between the speakers, and one echo.
//
// The chip's own ROM, which isn't here, holds the filters that widen the
// stereo past the speakers and its exact panning tables; a voice's place is
// a constant-power balance in their stead. Its three ADPCM voices, which no
// known game plays, are silent.
package qsound

import "math"

// Clocks is how many of the chip's 60 MHz clocks one sample takes.
const Clocks = 2 * 1248

// pan is the volume of the nearer speaker at each of 33 places.
var pan [33]int32

func init() {
	for i := range pan {
		pan[i] = int32(math.Round(math.Sqrt(float64(i)/32) * 0x4000))
	}
}

type voice struct {
	bank, addr, phase uint16
	rate, loop, end   uint16
	volume, echo      int16
	pan               uint16
}

// Chip is the QSound chip.
type Chip struct {
	Rom []byte

	v     [16]voice
	data  uint16
	ready bool

	feedback int16
	echoEnd  uint16
	echoLast int32
	echoAt   int
	line     [1024]int16

	Left, Right int32 // the last sample, 16 bits each
}

// New makes a chip with its samples.
func New(rom []byte) *Chip {
	c := &Chip{Rom: rom}
	c.Reset()
	return c
}

const echoBase = 0x554 // where the echo's delay line starts in the chip's RAM

func (c *Chip) Reset() {
	*c = Chip{Rom: c.Rom, echoEnd: echoBase + 6}
	for i := range c.v {
		c.v[i].bank, c.v[i].pan = 0x8000, 0x120
	}
}

// Ready is whether the chip has taken the last register written.
func (c *Chip) Ready() bool { return c.ready }

// Write takes the chip's three addresses: the high and the low half of a
// value, then the number of the register it goes to.
func (c *Chip) Write(a uint16, b uint8) {
	switch a {
	case 0:
		c.data = c.data&0xFF | uint16(b)<<8
	case 1:
		c.data = c.data&0xFF00 | uint16(b)
	case 2:
		c.set(b, c.data)
		c.ready = false
	}
}

func (c *Chip) set(r uint8, d uint16) {
	switch {
	case r < 0x80:
		v := &c.v[r>>3]
		switch r & 7 {
		case 0:
			c.v[(r>>3+1)&15].bank = d // it is the next voice's
		case 1:
			v.addr = d
		case 2:
			v.rate = d
		case 3:
			v.phase = d
		case 4:
			v.loop = d
		case 5:
			v.end = d
		case 6:
			v.volume = int16(d)
		}
	case r < 0x90:
		c.v[r&15].pan = d
	case r == 0x93:
		c.feedback = int16(d)
	case r >= 0xBA && r < 0xCA:
		c.v[r-0xBA].echo = int16(d)
	case r == 0xD9:
		c.echoEnd = d
	}
}

// Step makes the next sample, in Left and Right.
func (c *Chip) Step() {
	c.ready = true
	var l, r int64
	var echo int32
	for i := range c.v {
		v := &c.v[i]
		var s int32
		if a := int(v.bank&0x7FFF)<<16 | int(v.addr); a < len(c.Rom) {
			s = int32(int8(c.Rom[a])) << 8
		}
		s = int32(int16(s * int32(v.volume) >> 14))
		echo += s * int32(v.echo) << 2

		at := int32(int16(v.addr))<<12 | int32(v.phase>>4)
		at += int32(v.rate)
		if at>>12 >= int32(int16(v.end)) {
			at -= int32(int16(v.loop)) << 12
		}
		at = min(max(at, -0x8000000), 0x7FFFFFF)
		v.addr, v.phase = uint16(at>>12), uint16(at<<4)

		p := min(max(int(v.pan)-0x110, 0), 32)
		l += int64(s * pan[32-p])
		r += int64(s * pan[p])
	}

	// the echo: a delay line that feeds back, its output smoothed
	old := int32(c.line[c.echoAt])
	was := c.echoLast
	c.echoLast = old
	old = (old + was) >> 1
	c.line[c.echoAt] = int16((echo + old*int32(c.feedback)<<2) >> 16)
	if c.echoAt++; c.echoAt >= min(max(int(c.echoEnd)-echoBase, 0), len(c.line)) {
		c.echoAt = 0
	}

	c.Left = int32(min(max(l>>14-int64(old), -32767), 32767))
	c.Right = int32(min(max(r>>14-int64(old), -32767), 32767))
}
