package gba

import (
	"encoding/binary"
	"math"
)

// APU is the four channels the Game Boy had, and two that play samples the
// game sends through a queue, a timer giving the pace. It is brought up to
// the present when the game writes to it and at the end of every picture.
type APU struct {
	Reg    [0x18]byte // NR10 to NR52, five to a channel as on the Game Boy
	Wave   [2][16]byte
	Ctl    uint16 // SOUNDCNT_H
	Bias   uint16
	On     bool
	Seen   uint64 // the clock it has come up to
	SeqAt  uint64 // when the 512 Hz step is due
	Seq    byte
	Ch     [4]Channel
	Shadow uint16 // the sweep
	SwpT   byte
	SwpOn  bool
	SwpNeg bool
	FIFO   [2]FIFO

	SumL, SumR int64 // what has been heard of the present sample
	Phase      uint64
	SmpAt      uint64 // when that ends
	SmpLen     int64
	CapL, CapR float64
}

// Channel is what the four have in common.
type Channel struct {
	On    bool
	DAC   bool
	Len   uint16
	LenOn bool
	Vol   byte
	Env   byte // its timer
	Freq  uint16
	Timer int32 // clocks to the next step
	Pos   byte
	LFSR  uint16
	Out   int32 // 0 to 15
}

// FIFO is one of the sample channels' queues, with the word being played.
type FIFO struct {
	Q    [8]uint32
	At   uint8
	N    uint8
	Word uint32
	Left uint8 // samples of it still to come
	Out  int8
}

const seqClocks = ClockHz / 512

var duties = [4]byte{0b10000000, 0b10000001, 0b11100001, 0b01111110} // step 0 is the lowest bit

func (m *Machine) apuReset() {
	a := &m.APU
	a.SeqAt = seqClocks
	a.SmpLen = ClockHz / AudioRate
	a.SmpAt = uint64(a.SmpLen)
	a.Bias = 0x200
}

// soundReg turns the address of a byte into the Game Boy's register, or -1.
func soundReg(r uint32) int {
	if r >= 0x90 || r < rSOUND {
		return -1
	}
	return int([48]int8{
		0, -1, 1, 2, 3, 4, -1, -1, // 60
		6, 7, -1, -1, 8, 9, -1, -1, // 68
		10, -1, 11, 12, 13, 14, -1, -1, // 70
		16, 17, -1, -1, 18, 19, -1, -1, // 78
		20, 21, -1, -1, 22, -1, -1, -1, // 80
		-1, -1, -1, -1, -1, -1, -1, -1, // 88
	}[r-rSOUND])
}

// readable are the bits that read back.
var readable = [0x18]byte{0x7F, 0xC0, 0xFF, 0x00, 0x40, 0, 0xC0, 0xFF, 0x00, 0x40, 0xE0, 0x00, 0xE0, 0x00, 0x40, 0,
	0x00, 0xFF, 0xFF, 0x40, 0x77, 0xFF, 0, 0}

func (m *Machine) apuRead(r uint32) (uint16, bool) {
	m.stirs++
	a := &m.APU
	switch {
	case r >= 0x90:
		if r >= 0xA0 {
			return 0, false
		}
		return le.Uint16(a.Wave[a.otherBank()][r&15:]), true
	case r == 0x82:
		return a.Ctl & 0x770F, true
	case r == 0x88:
		return a.Bias, true
	case r == 0x84:
		m.apuSync(m.Clock)
		v := uint16(b2u(a.On)) << 7
		for i := range a.Ch {
			v |= uint16(b2u(a.Ch[i].On)) << i
		}
		return v, true
	case r >= 0x8C:
		return 0, false
	}
	var v uint16
	for i := uint32(0); i < 2; i++ {
		if n := soundReg(r + i); n >= 0 {
			v |= uint16(a.Reg[n]&readable[n]) << (8 * i)
		}
	}
	return v, true
}

// otherBank is the half of the wave memory the game sees: the one that
// isn't playing.
func (a *APU) otherBank() int { return int(a.Reg[10]>>6&1) ^ 1 }

func (m *Machine) apuWrite8(r uint32, v byte) {
	a := &m.APU
	switch {
	case r >= 0x90:
		if r < 0xA0 {
			m.apuSync(m.Clock)
			a.Wave[a.otherBank()][r&15] = v
		}
		return
	case r == 0x82:
		m.apuSync(m.Clock)
		a.Ctl = a.Ctl&0xFF00 | uint16(v)
		return
	case r == 0x83:
		m.apuSync(m.Clock)
		a.Ctl = a.Ctl&0xFF | uint16(v)<<8
		for i := range a.FIFO {
			if v>>(3+4*i)&1 != 0 {
				a.FIFO[i].empty()
			}
		}
		a.Ctl &^= 0x8800
		m.timerSettle(0)
		m.timerSettle(1)
		return
	case r == 0x88:
		a.Bias = a.Bias&0xFF00 | uint16(v&0xFE)
		return
	case r == 0x89:
		a.Bias = a.Bias&0xFF | uint16(v&0xC3)<<8
		return
	}
	n := soundReg(r)
	if n < 0 {
		return
	}
	m.apuSync(m.Clock)
	if n == 22 {
		on := v&0x80 != 0
		if a.On && !on {
			clear(a.Reg[:])
			clear(a.Ch[:])
			a.SwpOn = false
			for i := range a.FIFO {
				a.FIFO[i] = FIFO{}
			}
		} else if !a.On && on {
			a.Seq = 0
		}
		a.On = on
		m.timerSettle(0)
		m.timerSettle(1)
		return
	}
	if !a.On {
		return
	}
	m.soundWrite(n, v)
}

func (m *Machine) soundWrite(r int, v byte) {
	a := &m.APU
	old := a.Reg[r]
	a.Reg[r] = v
	n := r / 5
	if n > 3 {
		return
	}
	c := &a.Ch[n]
	switch r % 5 {
	case 0:
		if n == 2 {
			if c.DAC = v&0x80 != 0; !c.DAC {
				c.On = false
			}
		}
		if n == 0 && a.SwpNeg && old&8 != 0 && v&8 == 0 {
			c.On = false
		}
	case 1:
		if n == 2 {
			c.Len = 256 - uint16(v)
		} else {
			c.Len = 64 - uint16(v&63)
		}
	case 2:
		if n != 2 {
			if c.DAC = v&0xF8 != 0; !c.DAC {
				c.On = false
			}
		}
	case 3:
		c.Freq = c.Freq&0x700 | uint16(v)
	case 4:
		c.Freq = c.Freq&0xFF | uint16(v&7)<<8
		was := c.LenOn
		c.LenOn = v&0x40 != 0
		if !was && c.LenOn && a.Seq&1 != 0 && c.Len > 0 { // half a step late: it counts at once
			if c.Len--; c.Len == 0 && v&0x80 == 0 {
				c.On = false
			}
		}
		if v&0x80 != 0 {
			a.trigger(n)
		}
	}
	a.level(n)
}

func (a *APU) trigger(n int) {
	c := &a.Ch[n]
	c.On = c.DAC
	if c.Len == 0 {
		c.Len = 64
		if n == 2 {
			c.Len = 256
		}
		if c.LenOn && a.Seq&1 != 0 {
			c.Len--
		}
	}
	c.Timer = a.period(n)
	switch n {
	case 2:
		c.Pos = 0
	case 3:
		c.LFSR = 0x7FFF
	}
	if n != 2 {
		e := a.Reg[n*5+2]
		c.Vol, c.Env = e>>4, e&7
	}
	if n == 0 {
		s := a.Reg[0]
		a.Shadow = c.Freq
		a.SwpT = s >> 4 & 7
		a.SwpOn = s&0x77 != 0
		if a.SwpT == 0 {
			a.SwpT = 8
		}
		a.SwpNeg = false
		if s&7 != 0 {
			a.sweep()
		}
	}
}

// sweep works out the next frequency; one too high ends the sound.
func (a *APU) sweep() uint16 {
	s := a.Reg[0]
	d := a.Shadow >> (s & 7)
	f := a.Shadow + d
	if s&8 != 0 {
		f = a.Shadow - d
		a.SwpNeg = true
	}
	if f > 2047 {
		a.Ch[0].On = false
	}
	return f
}

// period is how many clocks a channel's step takes.
func (a *APU) period(n int) int32 {
	switch n {
	case 2:
		return int32(2048-a.Ch[2].Freq) * 8
	case 3:
		v := a.Reg[18]
		d := int32(v&7) * 64
		if d == 0 {
			d = 32
		}
		return d << (v >> 4)
	}
	return int32(2048-a.Ch[n].Freq) * 16
}

// level works out what a channel gives now.
func (a *APU) level(n int) {
	c := &a.Ch[n]
	c.Out = 0
	if !c.On {
		return
	}
	switch n {
	case 2:
		bank := a.Reg[10] >> 6 & 1
		if a.Reg[10]&0x20 != 0 { // both halves, one after the other
			bank ^= c.Pos >> 5 & 1
		}
		v := a.Wave[bank][c.Pos>>1&15]
		if c.Pos&1 == 0 {
			v >>= 4
		}
		v &= 15
		if s := a.Reg[12] >> 5; s&4 != 0 {
			c.Out = int32(v) * 3 / 4
		} else if s > 0 {
			c.Out = int32(v >> (s - 1))
		}
	case 3:
		if c.LFSR&1 == 0 {
			c.Out = int32(c.Vol)
		}
	default:
		if duties[a.Reg[n*5+1]>>6]>>c.Pos&1 != 0 {
			c.Out = int32(c.Vol)
		}
	}
}

// step512 is the 512 Hz step: lengths, the sweep, the envelopes.
func (a *APU) step512() {
	if a.Seq&1 == 0 {
		for i := range a.Ch {
			if c := &a.Ch[i]; c.LenOn && c.Len > 0 {
				if c.Len--; c.Len == 0 {
					c.On = false
				}
			}
		}
	}
	if a.Seq&3 == 2 && a.SwpOn {
		if a.SwpT--; a.SwpT == 0 {
			p := a.Reg[0] >> 4 & 7
			if a.SwpT = p; p == 0 {
				a.SwpT = 8
			} else if f := a.sweep(); f <= 2047 && a.Reg[0]&7 != 0 {
				a.Shadow, a.Ch[0].Freq = f, f
				a.sweep()
			}
		}
	}
	if a.Seq == 7 {
		for _, i := range [3]int{0, 1, 3} {
			c, e := &a.Ch[i], a.Reg[i*5+2]
			if e&7 == 0 || c.Env == 0 {
				continue
			}
			if c.Env--; c.Env == 0 {
				c.Env = e & 7
				if e&8 != 0 && c.Vol < 15 {
					c.Vol++
				} else if e&8 == 0 && c.Vol > 0 {
					c.Vol--
				}
			}
		}
	}
	a.Seq = (a.Seq + 1) & 7
	for i := range a.Ch {
		a.level(i)
	}
}

// run lets channel n sound for so many clocks and returns what it gave,
// its level times the clocks.
func (a *APU) run(n int, clocks int32) (sum int64) {
	c := &a.Ch[n]
	if !c.On {
		return 0
	}
	for c.Timer <= clocks {
		sum += int64(c.Out) * int64(c.Timer)
		clocks -= c.Timer
		c.Timer = a.period(n)
		switch n {
		case 2:
			c.Pos = (c.Pos + 1) & 63
		case 3:
			b := (c.LFSR ^ c.LFSR>>1) & 1
			c.LFSR = c.LFSR>>1 | b<<14
			if a.Reg[18]&8 != 0 {
				c.LFSR = c.LFSR&^0x40 | b<<6
			}
		default:
			c.Pos = (c.Pos + 1) & 7
		}
		a.level(n)
	}
	c.Timer -= clocks
	return sum + int64(c.Out)*int64(clocks)
}

// apuSync brings the sound up to a clock.
func (m *Machine) apuSync(now uint64) {
	a := &m.APU
	for a.Seen < now {
		to := min(now, a.SeqAt)
		if m.quiet { // only what the game could notice
			a.SmpAt = max(a.SmpAt, to+1)
		} else {
			to = min(to, a.SmpAt)
			if a.On {
				n := int32(to - a.Seen)
				pan, vol := a.Reg[21], a.Reg[20]
				var l, r int64
				for i := range a.Ch {
					v := a.run(i, n)
					if pan>>(4+i)&1 != 0 {
						l += v
					}
					if pan>>i&1 != 0 {
						r += v
					}
				}
				// all at 100% a channel gives a quarter of the range of 1024
				l *= int64(vol>>4&7+1) * 8
				r *= int64(vol&7+1) * 8
				l >>= 4 - min(a.Ctl&3, 2)
				r >>= 4 - min(a.Ctl&3, 2)
				for i := range a.FIFO {
					v := int64(a.FIFO[i].Out) * int64(n) * 2
					if a.Ctl>>(2+i)&1 != 0 {
						v *= 2
					}
					if a.Ctl>>(9+4*i)&1 != 0 {
						l += v
					}
					if a.Ctl>>(8+4*i)&1 != 0 {
						r += v
					}
				}
				a.SumL += l
				a.SumR += r
			}
		}
		a.Seen = to
		if to == a.SmpAt {
			m.sample()
		}
		if to == a.SeqAt {
			a.SeqAt += seqClocks
			if a.On {
				a.step512()
			}
		}
	}
}

// sample ends a sample: the sum since the last, within what the output can
// give, and with what doesn't change taken out as the console's capacitors do.
func (m *Machine) sample() {
	a := &m.APU
	n := float64(a.SmpLen)
	bias := float64(a.Bias & 0x3FF)
	l := max(min(float64(a.SumL)/n, 1023-bias), -bias)
	r := max(min(float64(a.SumR)/n, 1023-bias), -bias)
	a.SumL, a.SumR = 0, 0
	const keep = 0.9987 // a cut at about 7 Hz
	outL, outR := l-a.CapL, r-a.CapR
	a.CapL += outL * (1 - keep)
	a.CapR += outR * (1 - keep)
	const loud = 48
	m.samples = append(m.samples, clip(outL*loud), clip(outR*loud))
	a.SmpLen = ClockHz / AudioRate
	a.Phase += ClockHz % AudioRate
	if a.Phase >= AudioRate { // 524.288 clocks a sample
		a.Phase -= AudioRate
		a.SmpLen++
	}
	a.SmpAt += uint64(a.SmpLen)
}

func clip(v float64) int16 { return int16(math.Round(max(min(v, 32767), -32768))) }

// TakeAudio is the sound since the last call: 32 kHz 16-bit stereo.
func (m *Machine) TakeAudio() []byte {
	out := make([]byte, len(m.samples)*2)
	for i, v := range m.samples {
		binary.LittleEndian.PutUint16(out[i*2:], uint16(v))
	}
	m.samples = m.samples[:0]
	return out
}

// --- the sample channels ---

func (f *FIFO) empty() { f.At, f.N, f.Left = 0, 0, 0 }

func (m *Machine) fifoPut(n int, v uint32) {
	m.catchUp()
	f := &m.APU.FIFO[n]
	if f.N == 8 {
		f.empty() // too many, and it begins again
	}
	f.Q[(f.At+f.N)&7] = v
	f.N++
}

// fifoUses reports whether a timer paces a sample channel that is heard.
func (m *Machine) fifoUses(timer int) bool {
	a := &m.APU
	return a.On && (a.Ctl&0x300 != 0 && int(a.Ctl>>10&1) == timer || a.Ctl&0x3000 != 0 && int(a.Ctl>>14&1) == timer)
}

// fifoTimer has the sample channels a timer paces go on to the next sample.
func (m *Machine) fifoTimer(timer int, at uint64) {
	a := &m.APU
	if !m.fifoUses(timer) {
		return
	}
	for i := range a.FIFO {
		if a.Ctl>>(8+4*i)&3 == 0 || int(a.Ctl>>(10+4*i)&1) != timer {
			continue
		}
		f := &a.FIFO[i]
		if f.N < 4 { // half empty: more is asked for
			for n := 1; n < 3; n++ {
				d := &m.DMA[n]
				if d.Ctl&0xB000 == 0xB000 && m.dmaAddr(n, 4)&^3 == uint32(0x04000000+rFIFOA+4*i) && !d.Wait && m.DMARun>>n&1 == 0 {
					m.dmaBegin(n, at)
				}
			}
		}
		if f.Left == 0 && f.N > 0 {
			f.Word, f.Left = f.Q[f.At], 4
			f.At = (f.At + 1) & 7
			f.N--
		}
		if f.Left == 0 {
			continue
		}
		if v := int8(f.Word); v != f.Out {
			m.apuSync(at)
			f.Out = v
		}
		f.Word >>= 8
		f.Left--
	}
}
