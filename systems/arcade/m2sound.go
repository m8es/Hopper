package arcade

import "leapemu/core/m68k"

// The Model 2 sound board: a 68000 at 11.2896 MHz with one SCSP and its
// 512 KB of RAM, the sound program ROM and the sample ROMs. The main
// board sends MIDI bytes through an i8251 UART; they arrive in the
// SCSP's MIDI input FIFO.
//
// 68000 map: 000000 RAM, 100000 SCSP registers, 400000 control,
// 600000 program ROM, 800000 samples, A00000 samples+200000 (4 MB),
// E00000 samples+600000 (2 MB).

type m2sound struct {
	cpu      *m68k.CPU
	ram      []byte
	prog     []byte
	samples  []byte
	chip     *scsp
	counter  uint32
	debt     int
	out      []int32
	resample float64

	// the music board, if the game has one: with a Z80 (DSB1), or a 68000
	// (DSB2)
	dsb1 *m3dsb1
	dsb2 *m3dsb
}

func newM2Sound(prog, samples []byte) *m2sound {
	s := &m2sound{ram: make([]byte, 0x80000), prog: prog, samples: samples}
	s.chip = newSCSP(s.ram, true, &s.counter)
	s.cpu = m68k.New(s)
	s.chip.irq = func(l int) { s.cpu.IPL = l }
	s.cpu.Ack = func(int) int { return -1 }
	copy(s.ram, prog[:min(16, len(prog))]) // the 68000's vectors
	s.cpu.Reset()
	return s
}

func (s *m2sound) sample(o int) byte {
	if len(s.samples) == 0 {
		return 0
	}
	return s.samples[o%len(s.samples)]
}

func (s *m2sound) Read8(a uint32) uint8 {
	a &= 0xFFFFFF
	switch {
	case a < 0x100000:
		return s.ram[a&0x7FFFF]
	case a < 0x200000:
		return s.chip.read8(a)
	case a >= 0x600000 && a < 0x680000:
		if len(s.prog) > 0 {
			return s.prog[int(a-0x600000)%len(s.prog)]
		}
	case a >= 0x800000 && a < 0xA00000:
		return s.sample(int(a - 0x800000))
	case a >= 0xA00000 && a < 0xE00000:
		return s.sample(int(a-0xA00000) + 0x200000)
	case a >= 0xE00000:
		return s.sample(int(a-0xE00000) + 0x600000)
	}
	return 0
}

func (s *m2sound) Read16(a uint32) uint16 {
	a &= 0xFFFFFE
	if a >= 0x100000 && a < 0x200000 {
		return s.chip.read16(a)
	}
	return uint16(s.Read8(a))<<8 | uint16(s.Read8(a+1))
}

func (s *m2sound) Write8(a uint32, v uint8) {
	a &= 0xFFFFFF
	switch {
	case a < 0x100000:
		s.ram[a&0x7FFFF] = v
	case a < 0x200000:
		s.chip.write8(a, v)
	}
}

func (s *m2sound) Write16(a uint32, v uint16) {
	a &= 0xFFFFFE
	if a >= 0x100000 && a < 0x200000 {
		s.chip.write16(a, v)
		return
	}
	s.Write8(a, uint8(v>>8))
	s.Write8(a+1, uint8(v))
}

// midi passes a byte from the main board; the music board hears it too.
func (s *m2sound) midi(b byte) {
	s.chip.midiIn(b)
	switch {
	case s.dsb1 != nil:
		s.dsb1.send(b)
	case s.dsb2 != nil:
		s.dsb2.send(b)
	}
}

// music is the music board's decoder, or nil.
func (s *m2sound) music() *m3dsb {
	if s.dsb1 != nil {
		return s.dsb1.m3dsb
	}
	return s.dsb2
}

// run makes n samples at 44.1 kHz, running the 68000 between them.
func (s *m2sound) run(n int) {
	for i := 0; i < n; i++ {
		var l, r int32
		for sl := 0; sl < 32; sl++ {
			s.chip.stepSlot(sl, &l, &r)
		}
		s.chip.effects(&l, &r)
		l, r = s.chip.finish(l, r)
		s.out = append(s.out, l, r)
		s.chip.timers(s.counter)
		s.chip.r[0x10] |= 0x400 // the one-sample interrupt
		s.chip.checkIRQ()
		budget := m3SndSlice - s.debt
		ran := 0
		for ran < budget {
			ran += s.cpu.Step()
		}
		s.debt = ran - budget
		s.counter++
	}
	switch {
	case s.dsb1 != nil:
		s.dsb1.runFrame(n)
	case s.dsb2 != nil:
		s.dsb2.runFrame(n)
	}
}

// take returns the sound made since the last call at 32 kHz, 16-bit
// stereo little-endian.
func (s *m2sound) take() []byte {
	in := s.out
	const step = float64(m3SndRate) / 32000
	var b []byte
	dsb := s.music()
	for ; int(s.resample)+1 < len(in)/2; s.resample += step {
		i := int(s.resample)
		f := s.resample - float64(i)
		l := float64(in[2*i])*(1-f) + float64(in[2*i+2])*f
		r := float64(in[2*i+1])*(1-f) + float64(in[2*i+3])*f
		if dsb != nil && len(dsb.out) >= 2 {
			l += float64(dsb.out[0])
			r += float64(dsb.out[1])
			dsb.out = dsb.out[2:]
		}
		li := int16(min(max(l, -32768), 32767))
		ri := int16(min(max(r, -32768), 32767))
		b = append(b, byte(li), byte(li>>8), byte(ri), byte(ri>>8))
	}
	used := int(s.resample)
	s.resample -= float64(used)
	s.out = append(s.out[:0], in[2*used:]...)
	if dsb != nil && len(dsb.out) > 32000 { // never let the music lag
		dsb.out = dsb.out[len(dsb.out)-8000:]
	}
	return b
}
