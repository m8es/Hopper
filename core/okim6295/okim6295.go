// Package okim6295 is OKI's M6295 speech chip: four voices of 4-bit ADPCM
// samples out of 256 KB of ROM, all at one rate.
package okim6295

import "math"

// steps are the sizes of the quantizer's 49 steps.
var steps [49]int32

func init() {
	for i := range steps {
		steps[i] = int32(16 * math.Pow(1.1, float64(i)))
	}
}

// indexShift is how a nibble moves the step, by its low three bits.
var indexShift = [8]int8{-1, -1, -1, -1, 2, 4, 6, 8}

// volumes are the attenuations a voice can start with, 3 dB apart.
var volumes = [16]uint8{0x20, 0x16, 0x10, 0x0B, 0x08, 0x06, 0x04, 0x03, 0x02}

type voice struct {
	on     bool
	at     uint32 // in nibbles
	left   int    // how many more
	signal int32
	step   int8
	volume uint8
}

// Chip is the M6295.
type Chip struct {
	Rom     []byte
	HighPin bool // pin 7: a sample is 132 clocks when it is high, 165 when low

	v      [4]voice
	phrase int // the phrase chosen, waiting for its voices, or -1
	Out    int32
}

// New makes a chip with its samples.
func New(rom []byte) *Chip {
	c := &Chip{Rom: rom, HighPin: true}
	c.Reset()
	return c
}

func (c *Chip) Reset() {
	c.v = [4]voice{}
	c.phrase, c.Out = -1, 0
}

// Clocks is how many of the chip's clocks one sample takes.
func (c *Chip) Clocks() int {
	if c.HighPin {
		return 132
	}
	return 165
}

func (c *Chip) rom(a uint32) uint32 {
	if a &= 0x3FFFF; int(a) < len(c.Rom) {
		return uint32(c.Rom[a])
	}
	return 0
}

// Read tells which voices play.
func (c *Chip) Read() uint8 {
	r := uint8(0xF0)
	for i := range c.v {
		if c.v[i].on {
			r |= 1 << i
		}
	}
	return r
}

// Write takes a command: a phrase's number and then its voices and volume,
// or the voices to stop.
func (c *Chip) Write(b uint8) {
	switch {
	case c.phrase >= 0:
		at := uint32(c.phrase) * 8
		c.phrase = -1
		addr := func(a uint32) uint32 { return (c.rom(a)<<16 | c.rom(a+1)<<8 | c.rom(a+2)) & 0x3FFFF }
		start, end := addr(at), addr(at+3)
		if start >= end {
			return
		}
		for i := range c.v {
			if v := &c.v[i]; b>>(4+i)&1 != 0 && !v.on {
				*v = voice{on: true, at: 2 * start, left: int(2 * (end - start + 1)), volume: volumes[b&15]}
			}
		}
	case b&0x80 != 0:
		c.phrase = int(b & 0x7F)
	default:
		for i := range c.v {
			if b>>(3+i)&1 != 0 {
				c.v[i].on = false
			}
		}
	}
}

// Step makes the next sample, in Out: 16 bits signed.
func (c *Chip) Step() {
	var sum int32
	for i := range c.v {
		v := &c.v[i]
		if !v.on {
			continue
		}
		n := c.rom(v.at>>1) >> (4 * (^v.at & 1)) & 15
		s := steps[v.step]
		d := s >> 3
		if n&4 != 0 {
			d += s
		}
		if n&2 != 0 {
			d += s >> 1
		}
		if n&1 != 0 {
			d += s >> 2
		}
		if n&8 != 0 {
			d = -d
		}
		v.signal = min(max(v.signal+d, -2048), 2047)
		v.step = min(max(v.step+indexShift[n&7], 0), 48)
		sum += v.signal * int32(v.volume)
		v.at++
		if v.left--; v.left == 0 {
			v.on = false
		}
	}
	c.Out = min(max(sum>>1, -32768), 32767)
}
