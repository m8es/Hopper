package pixter

// The Classic's sound: two 8-bit PWM/DAC channels (0x12/0x13 and
// 0x16/0x17; control bit 7 enables, bit 6 selects tone mode, which
// toggles the output on each overflow of the channel's timer) and two
// 16-bit timers (0x10/0x11 and 0x14/0x15: the reload, loaded when the
// high byte is written; they count up and reload on overflow, raising
// TM0/TM1). Timer clocks come from 0x0f: bits 6:5 timer 0's (1 = the RC
// oscillator, 2 = 32768 Hz), bits 1:0 timer 1's. The firmware's ADPCM
// player runs from the timer interrupts at about 8 kHz.
//
// The console's melody chip takes the same commands as the Pixter
// Color's, on port D bits 2 (data) and 3 (clock), and reports playing on
// bit 4. The cartridge's is reached through the bus expander, register
// 0x20 bits 5 (data) and 4 (clock), and reports playing on port D bit 6.

type clTimer struct {
	reload uint16
	count  uint32
	frac   uint64
	tone   bool // tone-mode output phase
}

type clSound struct {
	tm       [2]clTimer
	acc      int64
	accT     uint64
	nextSamp uint64
	t        uint64
	pcm      []int16
	melody   melodyChip
	cartMel  melodyChip
}

func (m *Classic) timerClock(i int) (num, den uint64) {
	src := m.io[0x0f] >> 5 & 3
	if i == 1 {
		src = m.io[0x0f] & 3
	}
	switch src {
	case 1:
		return 1, 1 // the oscillator itself
	case 2:
		return 32768, ClassicOsc
	}
	return 0, 1
}

// soundRun advances timers and sound by d oscillator ticks.
func (m *Classic) soundRun(d uint64) {
	s := &m.snd
	for i := range s.tm {
		num, den := m.timerClock(i)
		if num == 0 {
			continue
		}
		t := &s.tm[i]
		t.frac += d * num
		n := t.frac / den
		t.frac -= n * den
		for n > 0 {
			left := uint64(0x10000 - t.count)
			if n < left {
				t.count += uint32(n)
				break
			}
			n -= left
			t.count = uint32(t.reload)
			m.irqF |= 0x10 << i
			t.tone = !t.tone
		}
	}
	lvl := int64(m.dacOut(0, 0x12, 0x13)) + int64(m.dacOut(1, 0x16, 0x17))
	for d > 0 {
		end := (s.nextSamp + 1) * ClassicOsc / OutRate
		step := end - s.t
		if step > d {
			s.t += d
			s.acc += lvl * int64(d)
			s.accT += d
			return
		}
		s.t += step
		d -= step
		s.acc += lvl * int64(step)
		s.accT += step
		s.nextSamp++
		v := int32(0)
		if s.accT > 0 {
			v = int32(s.acc * 100 / int64(s.accT))
		}
		s.acc, s.accT = 0, 0
		v += (s.melody.next() + s.cartMel.next()) * 16
		v = min(max(v, -32768), 32767)
		if len(s.pcm) < OutRate {
			s.pcm = append(s.pcm, int16(v))
		}
	}
}

// dacOut is a channel's output, -128..127.
func (m *Classic) dacOut(ch int, ctl, val uint16) int {
	c := m.io[ctl]
	if c&0x80 == 0 {
		return 0
	}
	v := int(m.io[val]) - 128
	if c&0x40 != 0 && !m.snd.tm[ch].tone { // tone: a square wave
		return -v
	}
	return v
}

// PCM takes the samples made since the last call.
func (m *Classic) PCM() []int16 {
	p := m.snd.pcm
	m.snd.pcm = m.snd.pcm[:0:0]
	return p
}

func (m *Classic) timerWrite(a uint16, v byte) {
	i := 0
	if a >= 0x14 {
		i = 1
	}
	t := &m.snd.tm[i]
	if a&1 == 0 {
		t.reload = t.reload&0xff00 | uint16(v)
	} else {
		t.reload = t.reload&0xff | uint16(v)<<8
		t.count = uint32(t.reload)
	}
}

func (m *Classic) timerRead(a uint16) byte {
	i := 0
	if a >= 0x14 {
		i = 1
	}
	c := m.snd.tm[i].count
	if a&1 == 0 {
		return byte(c)
	}
	return byte(c >> 8)
}
