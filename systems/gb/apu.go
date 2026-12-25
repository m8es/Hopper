package gb

import "encoding/binary"

// APU is the four sound channels: two square waves, a wave from RAM and
// noise. It is brought up to the present when the game writes to it and at
// the end of every picture.
type APU struct {
	Reg    [0x30]byte // as written, FF10 to FF3F (the wave is the last 16)
	On     bool
	Seen   uint64 // the clock it has come up to
	SeqAt  uint64 // when the 512 Hz step is due
	Seq    byte
	Ch     [4]Channel
	Shadow uint16 // the sweep
	SwpT   byte
	SwpOn  bool
	SwpNeg bool

	SumL, SumR int64 // what has been heard of the present sample
	Phase      uint64
	SmpAt      uint64 // when that ends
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

const seqClocks = ClockHz / 512

var duties = [4]byte{0b10000000, 0b10000001, 0b11100001, 0b01111110} // step 0 is the lowest bit

func (m *Machine) apuReset() {
	a := &m.APU
	a.Seen = m.Clock
	a.SeqAt = m.Clock + seqClocks
	a.SmpAt = m.Clock + ClockHz/AudioRate
	a.On = true
	a.Reg[0x14], a.Reg[0x15] = 0x77, 0xF3
	for i := 0x20; i < 0x30; i += 2 {
		a.Reg[i+1] = 0xFF
	}
	if !m.Color {
		copy(a.Reg[0x20:], firstWave[:])
		// the first channel has just played the start-up program's chime,
		// and some games go on with its settings (Wheel of Fortune)
		a.Reg[0], a.Reg[1], a.Reg[2] = 0x80, 0xBF, 0xF3
		a.Ch[0] = Channel{On: true, DAC: true, Freq: 0x7C1, Timer: 1, Len: 1}
	}
}

// unread are the bits that always read as 1.
var unread = [0x20]byte{0x80, 0x3F, 0x00, 0xFF, 0xBF, 0xFF, 0x3F, 0x00, 0xFF, 0xBF, 0x7F, 0xFF, 0x9F, 0xFF, 0xBF, 0xFF,
	0xFF, 0x00, 0x00, 0xBF, 0x00, 0x00, 0x70, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}

func (m *Machine) apuRead(at uint16) byte {
	m.apuSync()
	a := &m.APU
	switch at {
	case 0xFF26:
		v := byte(0x70)
		if a.On {
			v |= 0x80
		}
		for i := range a.Ch {
			if a.Ch[i].On {
				v |= 1 << i
			}
		}
		return v
	case 0xFF76:
		return byte(a.Ch[0].Out | a.Ch[1].Out<<4)
	case 0xFF77:
		return byte(a.Ch[2].Out | a.Ch[3].Out<<4)
	}
	r := at - 0xFF10
	if r >= 0x20 {
		if c := &a.Ch[2]; c.On {
			if !m.Color && !a.waveOpen() {
				return 0xFF
			}
			return a.Reg[0x20+c.Pos>>1&15]
		}
		return a.Reg[r]
	}
	return a.Reg[r] | unread[r]
}

func (m *Machine) apuWrite(at uint16, v byte) {
	m.apuSync()
	a := &m.APU
	r := at - 0xFF10
	if r >= 0x20 {
		if c := &a.Ch[2]; c.On {
			if !m.Color && !a.waveOpen() {
				return
			}
			r = 0x20 + uint16(c.Pos>>1&15)
		}
		a.Reg[r] = v
		return
	}
	if r == 0x16 {
		on := v&0x80 != 0
		if a.On && !on {
			clear(a.Reg[:0x16])
			for i := range a.Ch {
				n := a.Ch[i].Len
				a.Ch[i] = Channel{}
				if !m.Color {
					a.Ch[i].Len = n
				}
			}
			a.SwpOn = false
		} else if !a.On && on {
			a.Seq = 0
		}
		a.On = on
		return
	}
	if !a.On {
		if n := r / 5; !m.Color && r%5 == 1 && n < 4 { // the original still takes the lengths
			if n == 2 {
				a.Ch[n].Len = 256 - uint16(v)
			} else {
				a.Ch[n].Len = 64 - uint16(v&63)
			}
		}
		return
	}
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
			if !m.Color && c.On {
				c.nudge(old, v)
			}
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
			if n == 2 && !m.Color {
				a.waveClash()
			}
			a.trigger(int(n))
		}
	}
	a.level(int(n))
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
		c.Timer += 6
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
		return int32(2048-a.Ch[2].Freq) * 2
	case 3:
		v := a.Reg[0x12]
		d := int32(v&7) * 16
		if d == 0 {
			d = 8
		}
		return d << (v >> 4)
	}
	return int32(2048-a.Ch[n].Freq) * 4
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
		v := a.Reg[0x20+int(c.Pos>>1&15)]
		if c.Pos&1 == 0 {
			v >>= 4
		}
		if s := a.Reg[0xC] >> 5 & 3; s > 0 {
			c.Out = int32(v & 15 >> (s - 1))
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
			c.Pos = (c.Pos + 1) & 31
		case 3:
			b := (c.LFSR ^ c.LFSR>>1) & 1
			c.LFSR = c.LFSR>>1 | b<<14
			if a.Reg[0x12]&8 != 0 {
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

// apuSync brings the sound up to the present.
func (m *Machine) apuSync() {
	a := &m.APU
	for a.Seen < m.Clock {
		to := min(m.Clock, a.SeqAt)
		if m.quiet { // only what the game could notice
			a.SmpAt = max(a.SmpAt, to+1)
		} else {
			to = min(to, a.SmpAt)
			n := int32(to - a.Seen)
			pan := a.Reg[0x15]
			for i := range a.Ch {
				v := a.run(i, n)
				if a.Ch[i].DAC {
					v = v*2 - 15*int64(n) // both ways from the middle
				}
				if pan>>(4+i)&1 != 0 {
					a.SumL += v
				}
				if pan>>i&1 != 0 {
					a.SumR += v
				}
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

// sample ends a sample: the sum since the last, by volume, with what
// doesn't change taken out as the console's capacitors do.
func (m *Machine) sample() {
	a := &m.APU
	// The sample that ends here was a clock longer than most if the last call
	// made it so, which leaves the phase this low. Without this a channel at
	// rest gives a spike there, 2300 a second: a faint whistle.
	long := float64(ClockHz / AudioRate)
	if a.Phase < 2*(ClockHz%AudioRate) {
		long++
	}
	v := a.Reg[0x14]
	l := float64(a.SumL) / long * float64(v>>4&7+1)
	r := float64(a.SumR) / long * float64(v&7+1)
	a.SumL, a.SumR = 0, 0
	const keep = 0.9987 // a cut at about 7 Hz
	outL, outR := l-a.CapL, r-a.CapR
	a.CapL += outL * (1 - keep)
	a.CapR += outR * (1 - keep)
	const loud = 32767.0 / (4 * 15 * 8) * 0.6
	m.samples = append(m.samples, clip(outL*loud), clip(outR*loud))
	n := ClockHz / AudioRate
	if a.Phase >= AudioRate { // 131.072 clocks a sample
		a.Phase -= AudioRate
		n++
	}
	a.Phase += ClockHz % AudioRate
	a.SmpAt += uint64(n)
}

func clip(v float64) int16 { return int16(max(min(v, 32767), -32768)) }

// TakeAudio is the sound since the last call: 32 kHz 16-bit stereo.
func (m *Machine) TakeAudio() []byte {
	out := make([]byte, len(m.samples)*2)
	for i, v := range m.samples {
		binary.LittleEndian.PutUint16(out[i*2:], uint16(v))
	}
	m.samples = m.samples[:0]
	return out
}
