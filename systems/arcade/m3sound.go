package arcade

import "leapemu/core/m68k"

// The Model 3 sound board: a 68000 at 11.2896 MHz with two SCSPs (master
// and slave, each with 1 MB of RAM), the sound program ROM and 8 MB of
// sample ROM. The main board sends it MIDI bytes, which arrive in the
// master SCSP's MIDI input FIFO.
//
// 68000 map: 000000 master RAM, 100000 master registers, 200000 slave RAM,
// 300000 slave registers, 400001 control (bit 4: the sample ROM bank),
// 600000 program ROM, 800000-FFFFFF sample ROM.

const (
	m3SndRate  = 44100
	m3SndSlice = 11289600 / m3SndRate // 68000 clocks per sample
)

type m3sound struct {
	gain     float64 // turned up by this for a quietly recorded game; 0 is 1
	cpu      *m68k.CPU
	ram1     []byte
	ram2     []byte
	prog     []byte
	samples  []byte
	bank     int
	ctrl     byte
	chip     [2]*scsp
	counter  uint32
	debt     int
	out      []int32 // 44.1 kHz stereo, before clipping
	resample float64

	midiBytes int // bytes received from the main board (debugging)

	dsb   *m3dsb // the music board's decoder, if the game has one
	music interface {
		send(b byte)
		runFrame(n44 int)
	} // the music board: its processor and decoder
}

func newM3Sound(prog, samples []byte) *m3sound {
	s := &m3sound{ram1: make([]byte, 0x100000), ram2: make([]byte, 0x100000), prog: prog, samples: samples}
	s.chip[0] = newSCSP(s.ram1, true, &s.counter)
	s.chip[1] = newSCSP(s.ram2, false, &s.counter)
	s.cpu = m68k.New(s)
	s.chip[0].irq = func(l int) { s.cpu.IPL = l }
	s.cpu.Ack = func(int) int { return -1 }
	copy(s.ram1, prog[:min(16, len(prog))]) // the 68000's vectors
	s.cpu.Reset()
	return s
}

func (s *m3sound) sample(a uint32) byte {
	if len(s.samples) == 0 {
		return 0
	}
	o := (s.bank + int(a&0x7FFFFF)) % len(s.samples)
	return s.samples[o]
}

func (s *m3sound) Read8(a uint32) uint8 {
	a &= 0xFFFFFF
	switch a >> 20 {
	case 0:
		return s.ram1[a]
	case 1:
		return s.chip[0].read8(a)
	case 2:
		return s.ram2[a&0xFFFFF]
	case 3:
		return s.chip[1].read8(a)
	case 6:
		if len(s.prog) > 0 {
			return s.prog[int(a&0x7FFFF)%len(s.prog)]
		}
	case 8, 9, 0xA, 0xB, 0xC, 0xD, 0xE, 0xF:
		return s.sample(a)
	}
	return 0
}

func (s *m3sound) Read16(a uint32) uint16 {
	a &= 0xFFFFFE
	switch a >> 20 {
	case 1:
		return s.chip[0].read16(a)
	case 3:
		return s.chip[1].read16(a)
	}
	return uint16(s.Read8(a))<<8 | uint16(s.Read8(a+1))
}

func (s *m3sound) Write8(a uint32, v uint8) {
	a &= 0xFFFFFF
	switch a >> 20 {
	case 0:
		s.ram1[a] = v
	case 1:
		s.chip[0].write8(a, v)
	case 2:
		s.ram2[a&0xFFFFF] = v
	case 3:
		s.chip[1].write8(a, v)
	case 4:
		if a == 0x400001 {
			s.ctrl = v
			s.bank = 0
			if v&0x10 != 0 {
				s.bank = 0x800000
			}
		}
	}
}

func (s *m3sound) Write16(a uint32, v uint16) {
	a &= 0xFFFFFE
	switch a >> 20 {
	case 1:
		s.chip[0].write16(a, v)
		return
	case 3:
		s.chip[1].write16(a, v)
		return
	}
	s.Write8(a, uint8(v>>8))
	s.Write8(a+1, uint8(v))
}

// midi passes a byte from the main board.
func (s *m3sound) midi(b byte) {
	s.midiBytes++
	s.chip[0].midiIn(b)
	if s.music != nil {
		s.music.send(b)
	}
}

// run makes n samples, running the 68000 between them, and the music
// board's frame.
func (s *m3sound) run(n int) {
	if s.music != nil {
		defer s.music.runFrame(n)
	}
	for i := 0; i < n; i++ {
		var fl, fr, rl, rr int32
		for sl := 0; sl < 32; sl++ {
			s.chip[0].stepSlot(sl, &fl, &fr)
			s.chip[1].stepSlot(sl, &rl, &rr)
		}
		s.chip[0].effects(&fl, &fr)
		s.chip[1].effects(&rl, &rr)
		fl, fr = s.chip[0].finish(fl, fr)
		rl, rr = s.chip[1].finish(rl, rr)
		// front and rear mixed, at half (the 18-bit DAC level runs hot)
		s.out = append(s.out, (fl+rl)/2, (fr+rr)/2)

		m := s.chip[0]
		m.timers(s.counter)
		m.r[0x10] |= 0x400 // the one-sample interrupt
		m.checkIRQ()
		budget := m3SndSlice - s.debt
		ran := 0
		for ran < budget {
			ran += s.cpu.Step()
		}
		s.debt = ran - budget
		s.counter++
	}
}

// take returns the sound made since the last call at 32 kHz, 16-bit
// stereo little-endian.
func (s *m3sound) take() []byte {
	in := s.out
	const step = float64(m3SndRate) / 32000
	var b []byte
	for ; int(s.resample)+1 < len(in)/2; s.resample += step {
		i := int(s.resample)
		f := s.resample - float64(i)
		l := float64(in[2*i])*(1-f) + float64(in[2*i+2])*f
		r := float64(in[2*i+1])*(1-f) + float64(in[2*i+3])*f
		if s.dsb != nil && len(s.dsb.out) >= 2 {
			ml, mr := float64(s.dsb.out[0]), float64(s.dsb.out[1])
			s.dsb.out = s.dsb.out[2:]
			l += ml / 2
			r += mr / 2
		}
		if s.gain > 0 {
			l, r = l*s.gain, r*s.gain
		}
		li := int16(min(max(l, -32768), 32767))
		ri := int16(min(max(r, -32768), 32767))
		b = append(b, byte(li), byte(li>>8), byte(ri), byte(ri>>8))
	}
	used := int(s.resample)
	s.resample -= float64(used)
	s.out = append(s.out[:0], in[2*used:]...)
	if s.dsb != nil && len(s.dsb.out) > 32000 { // never let the music lag
		s.dsb.out = s.dsb.out[len(s.dsb.out)-8000:]
	}
	return b
}
