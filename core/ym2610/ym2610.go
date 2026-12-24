// Package ym2610 is Yamaha's YM2610 (OPNB), the sound chip of SNK's Neo
// Geo: four FM voices of the YM2612's kind, the three square waves, noise
// and envelope of the YM2149 (SSG), six ADPCM voices at a fixed 18.5 kHz
// (ADPCM-A) and one of any pitch (ADPCM-B), and two timers. The ADPCM
// voices play from ROM.
//
// It makes one stereo sample every 144 clocks (55.6 kHz at 8 MHz).
package ym2610

import "leapemu/core/ym3438"

// Clocks is how many of the chip's clocks one sample takes.
const Clocks = ym3438.Clocks

// Chip is the YM2610.
type Chip struct {
	RomA, RomB []byte // the samples of the two kinds of ADPCM

	fm   *ym3438.Chip
	addr uint16 // the register chosen; bit 8 is the second bank

	ssg  ssg
	a    [6]voiceA
	aVol uint8 // all of ADPCM-A's volume, 0 to 63
	b    voiceB
	tick uint8 // counts three samples for ADPCM-A

	ended    uint8 // voices that played to their end: bits 0-5 A, 7 B
	endedOff uint8 // those the program doesn't want to hear of

	Left, Right int32 // the last sample; it can go a little over 16 bits
}

// New makes a chip that has been reset.
func New(romA, romB []byte) *Chip {
	c := &Chip{RomA: romA, RomB: romB, fm: ym3438.New()}
	c.Reset()
	return c
}

func (c *Chip) Reset() {
	c.fm.Reset()
	*c = Chip{RomA: c.RomA, RomB: c.RomB, fm: c.fm}
	c.ssg.noise = 1
	c.b.step = stepMinB
}

// IRQ is the interrupt pin: the timers'.
func (c *Chip) IRQ() bool { return c.fm.IRQ() }

// Read takes the chip's four addresses.
func (c *Chip) Read(a uint32) uint8 {
	switch a & 3 {
	case 0:
		return c.fm.Read(0)
	case 1:
		switch {
		case c.addr < 0x0E:
			return c.ssg.r[c.addr]
		case c.addr < 0x10:
			return 0xFF
		case c.addr == 0xFF:
			return 1 // the chip's name
		}
	case 2:
		return c.ended &^ c.endedOff
	}
	return 0
}

// Write takes the chip's four addresses: a register's number then its
// value, for the first bank and then for the second.
func (c *Chip) Write(a uint32, v uint8) {
	bank := uint16(a>>1&1) << 8
	if a&1 == 0 {
		c.addr = bank | uint16(v)
		return
	}
	if c.addr&0x100 != bank {
		return
	}
	switch r := c.addr; {
	case r < 0x0E:
		c.ssg.write(uint8(r), v)
	case r < 0x10:
	case r < 0x1C:
		c.writeB(uint8(r&15), v)
	case r == 0x1C:
		c.endedOff = v & 0xBF
		c.ended &^= v & 0xBF
	case r >= 0x100 && r < 0x130:
		c.writeA(uint8(r), v)
	case r == 0x28 && v&3 == 0: // the YM2612's voices 1 and 4 aren't there
	case r == 0x22, r >= 0x24 && r <= 0x28, r&0xFF >= 0x30:
		c.fm.Write(a&2, uint8(r))
		c.fm.Write(a&2|1, v)
	}
}

// Step makes the next sample, in Left and Right.
func (c *Chip) Step() {
	c.fm.StepOPNB()
	l, r := c.fm.Left, c.fm.Right

	if c.tick++; c.tick == 3 {
		c.tick = 0
		for i := range c.a {
			if c.a[i].on && c.a[i].clock(c.RomA) {
				c.ended |= 1 << i
			}
		}
	}
	for i := range c.a {
		v := &c.a[i]
		if !v.on {
			continue
		}
		// 0.75 dB a step: six bits of shift and three of fraction
		att := uint32(v.vol^31) + uint32(c.aVol^63)
		if att >= 63 {
			continue
		}
		s := int32(int16(v.level<<4)) * int32(15-att&7) >> (5 + att>>3) &^ 3
		if v.left {
			l += s
		}
		if v.right {
			r += s
		}
	}

	if c.b.clock(c.RomB) {
		c.ended |= 0x80
	}
	s := c.b.out()
	if c.b.pan&0x80 != 0 {
		l += s
	}
	if c.b.pan&0x40 != 0 {
		r += s
	}
	q := c.ssg.sample()
	c.Left, c.Right = l+q, r+q
}

// --- ADPCM-A ---

var stepsA = [49]int32{
	16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45, 50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143, 157,
	173, 190, 209, 230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658, 724, 796, 876, 963, 1060,
	1166, 1282, 1411, 1552,
}

var nextA = [8]int8{-1, -1, -1, -1, 2, 5, 7, 9}

type voiceA struct {
	start, end  uint16 // in 256 bytes; the end is played too
	vol         uint8
	left, right bool

	on    bool
	pos   uint32 // in nibbles
	level uint16 // 12 bits, which wrap
	step  int8
}

func (c *Chip) writeA(r, v uint8) {
	if r == 0 {
		for i := range c.a {
			if v>>i&1 == 0 {
				continue
			}
			a := &c.a[i]
			*a = voiceA{start: a.start, end: a.end, vol: a.vol, left: a.left, right: a.right,
				on: v&0x80 == 0, pos: uint32(a.start) << 9}
		}
		return
	}
	if r == 1 {
		c.aVol = v & 63
		return
	}
	if r < 8 || r&7 > 5 {
		return
	}
	a := &c.a[r&7]
	switch r >> 3 {
	case 1:
		a.left, a.right, a.vol = v&0x80 != 0, v&0x40 != 0, v&31
	case 2:
		a.start = a.start&0xFF00 | uint16(v)
	case 3:
		a.start = a.start&0xFF | uint16(v)<<8
	case 4:
		a.end = a.end&0xFF00 | uint16(v)
	case 5:
		a.end = a.end&0xFF | uint16(v)<<8
	}
}

// clock plays the next nibble. It reports the sample's end.
func (a *voiceA) clock(rom []byte) bool {
	// only 20 bits of the address are compared with the end
	if a.pos&1 == 0 && (a.pos>>1^(uint32(a.end)+1)<<8)&0xFFFFF == 0 {
		a.on, a.level = false, 0
		return true
	}
	n := nibble(rom, a.pos)
	a.pos++
	d := (2*int32(n&7) + 1) * stepsA[a.step] / 8
	if n&8 != 0 {
		d = -d
	}
	a.level = uint16(int32(a.level)+d) & 0xFFF
	a.step = min(max(a.step+nextA[n&7], 0), 48)
	return false
}

// nibble is one of the ROM's, the high one of a byte first.
func nibble(rom []byte, pos uint32) uint8 {
	i := int(pos >> 1)
	if i >= len(rom) {
		return 0
	}
	if pos&1 == 0 {
		return rom[i] >> 4
	}
	return rom[i] & 15
}

// --- ADPCM-B ---

const (
	stepMinB = 127
	stepMaxB = 24576
)

// scaleB is how each nibble changes the step, in 64ths.
var scaleB = [8]int32{57, 57, 57, 57, 77, 102, 128, 153}

type voiceB struct {
	start, end uint16 // in 256 bytes; the end is played too
	pitch      uint16
	vol, pan   uint8
	repeat     bool

	on        bool
	pos       uint32 // in nibbles
	frac      uint16 // between two samples
	was, next int32
	step      int32
}

func (c *Chip) writeB(r, v uint8) {
	b := &c.b
	switch r {
	case 0:
		b.repeat = v&0x10 != 0
		b.on = false
		if v&0x80 != 0 && v&1 == 0 {
			b.restart()
			b.on = true
		}
		if v&1 != 0 {
			b.restart()
		}
	case 1:
		b.pan = v
	case 2:
		b.start = b.start&0xFF00 | uint16(v)
	case 3:
		b.start = b.start&0xFF | uint16(v)<<8
	case 4:
		b.end = b.end&0xFF00 | uint16(v)
	case 5:
		b.end = b.end&0xFF | uint16(v)<<8
	case 9:
		b.pitch = b.pitch&0xFF00 | uint16(v)
	case 10:
		b.pitch = b.pitch&0xFF | uint16(v)<<8
	case 11:
		b.vol = v
	}
}

func (b *voiceB) restart() {
	b.pos, b.frac, b.was, b.next, b.step = uint32(b.start)<<9, 0, 0, 0, stepMinB
}

// clock moves on by a sample's time. It reports the sample's end.
func (b *voiceB) clock(rom []byte) bool {
	if !b.on {
		return false
	}
	f := uint32(b.frac) + uint32(b.pitch)
	b.frac = uint16(f)
	if f < 0x10000 {
		return false
	}
	n := nibble(rom, b.pos)
	b.pos++
	if b.pos == (uint32(b.end)+1)<<9 {
		if !b.repeat {
			b.on, b.was, b.next = false, 0, 0
			return true
		}
		b.restart()
	} else {
		b.pos &= 1<<25 - 1
	}
	b.was = b.next
	d := (2*int32(n&7) + 1) * b.step / 8
	if n&8 != 0 {
		d = -d
	}
	b.next = min(max(b.next+d, -32768), 32767)
	b.step = min(max(b.step*scaleB[n&7]/64, stepMinB), stepMaxB)
	return false
}

func (b *voiceB) out() int32 {
	if !b.on {
		return 0
	}
	s := int32((int64(b.was)*(0x10000-int64(b.frac)) + int64(b.next)*int64(b.frac)) >> 16)
	return s * int32(b.vol) >> 9
}

// --- SSG ---

// levels are the SSG's volumes: 1.5 dB a step, 15 of the volume register
// being the envelope's 31.
var levels = [32]int32{
	0, 32, 78, 141, 178, 222, 262, 306, 369, 441, 509, 585, 701, 836, 965, 1112,
	1334, 1595, 1853, 2146, 2576, 3081, 3576, 4135, 5000, 6006, 7023, 8155, 9963, 11976, 14132, 16382,
}

type ssg struct {
	r        [14]uint8
	count    [3]uint16
	high     [3]bool
	noise    uint32
	noiseCnt uint16
	envCnt   uint32
	env      uint32 // 32 steps, then 32 of the envelope's second half
	half     bool   // four and a half clocks a sample
	dc       int32  // the mean of the output, which the board's capacitors block
}

func (s *ssg) write(r, v uint8) {
	s.r[r] = v
	if r == 13 {
		s.env, s.envCnt = 0, 0
	}
}

func (s *ssg) clock() {
	for i := range s.count {
		s.count[i]++
		if s.count[i] >= uint16(s.r[2*i])|uint16(s.r[2*i+1]&15)<<8 {
			s.count[i] = 0
			s.high[i] = !s.high[i]
		}
	}
	s.noiseCnt++
	if s.noiseCnt >= 2*max(uint16(s.r[6]&31), 1) {
		s.noiseCnt = 0
		s.noise = s.noise>>1 | (s.noise^s.noise>>3)&1<<16
	}
	s.envCnt++
	if s.envCnt >= uint32(s.r[11])|uint32(s.r[12])<<8 {
		s.envCnt = 0
		if s.env++; s.env == 64 {
			s.env = 0
		}
		if s.env == 32 && (s.r[13]&8 == 0 || s.r[13]&1 != 0) {
			s.env = 100 // it holds
		}
		s.env = min(s.env, 100)
	}
}

func (s *ssg) envelope() uint8 {
	shape := s.r[13]
	up := shape&4 != 0
	if s.env >= 64 {
		if shape&8 != 0 && up != (shape&2 != 0) {
			return 31
		}
		return 0
	}
	if s.env >= 32 && shape&2 != 0 {
		up = !up
	}
	if up {
		return uint8(s.env & 31)
	}
	return uint8(31 - s.env&31)
}

func (s *ssg) sum() (t int32) {
	mix := s.r[7]
	for i := range s.count {
		vol := s.r[8+i]
		if vol&31 == 0 || !s.high[i] && mix>>i&1 == 0 || s.noise&1 == 0 && mix>>(3+i)&1 == 0 {
			continue
		}
		if vol&16 != 0 {
			t += levels[s.envelope()]
		} else {
			t += levels[(vol&15)*2+1]
		}
	}
	return
}

// sample is the output over one of the chip's samples.
func (s *ssg) sample() int32 {
	n := int32(4)
	if s.half = !s.half; s.half {
		n = 5
	}
	var t int32
	for range n {
		s.clock()
		t += s.sum()
	}
	// the three together reach about 9200 beside ADPCM-A's 15000 a voice
	t = t / n * 3 / 16
	s.dc += t<<8/1024 - s.dc/1024
	return t - s.dc>>8
}
