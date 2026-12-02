package gpl32900

import "math/bits"

// The sound unit (SPU): the GPL16250's 32-channel SPU, one register to a
// 32-bit word.
//
//   - Channel registers at 0x9300C000: the GPL16250's 0x3000-0x33FF (16
//     attribute words per channel, then 16 phase words per channel from
//     word 0x200).
//   - Control at 0x9300BE00 (channels 0-15) and 0x9300BE80 (16-31): the
//     GPL16250's 0x7B80 and 0x7BA0 blocks.
//
// Addresses are 29-bit physical byte addresses, held as word addresses over
// three registers (VTech's spu_module, Spu_setAddresses): the wave's in
// attribute 0 (bits 1-16), the low 6 bits of attribute 1 (bits 17-22) and
// the low 6 bits of attribute 0x0E (bits 23-28); the loop's in attribute 2,
// attribute 1 bits 6-11 and 0x0E bits 6-11; the envelope's in attribute 8,
// attribute 7 and attribute 0x0F. The rest works as the MobiGo's (Hopper's
// gpl16250 audio.go, from which the channel logic is taken). It raises
// IRQ 51 for finished channels (the FIQ status, control 3) and the beat
// counter (control 5 bit 14, the MIDI tempo).

const (
	spuChBase   = 0x9300C000
	spuCtrlBase = 0x9300BE00
	spuIRQ      = 51
	spuRate     = 48000  // mixed at
	spuService  = 281250 // the channels' clock
	spuPhaseOne = 1 << 19
)

type spuVoice struct {
	Playing        bool
	WaveAddr       uint32 // word address
	EnvelopeAddr   uint32
	RateAccum      uint64
	ServiceAccum   uint64
	EnvelopeFrames uint32
	RampdownFrames uint32
	SampleShift    uint8
	Previous       uint16
	Current        uint16
	IMASignal      int
	IMAStep        int
	A36Header      uint16
	A36Remaining   uint8
	A36Prev        [2]int16
	StartSeq       uint32
}

type spu struct {
	Reg      [0x400]uint16 // channel attributes and phases
	Ctrl     [2][0x20]uint16
	StartSeq [32]uint32
	V        [32]spuVoice
	Active   uint32
	FrameNS  uint64 // ns not yet mixed (scaled by spuRate)
	BeatNS   uint64 // ns towards the beat counter's next tick (scaled)
	BeatTick uint64
	out      []int16 // mixed, waiting for TakeAudio
}

func newVoice() spuVoice { return spuVoice{EnvelopeFrames: 4, Previous: 0x8000, Current: 0x8000} }

func (s *spu) ch(i, off uint32) *uint16    { return &s.Reg[i*0x10+off] }
func (s *spu) phase(i, off uint32) *uint16 { return &s.Reg[0x200+i*0x10+off] }
func (s *spu) ctl(i, off uint32) *uint16   { return &s.Ctrl[i>>4][off] }
func (s *spu) chBit(i, off uint32) bool    { return s.Ctrl[i>>4][off]&(1<<(i&15)) != 0 }

func (s *spu) waveAddr(i uint32) uint32 {
	return uint32(*s.ch(i, 0)) | uint32(*s.ch(i, 1)&0x3f)<<16 | uint32(*s.ch(i, 0x0e)&0x3f)<<22
}

func (s *spu) loopAddr(i uint32) uint32 {
	return uint32(*s.ch(i, 2)) | uint32(*s.ch(i, 1)>>6&0x3f)<<16 | uint32(*s.ch(i, 0x0e)>>6&0x3f)<<22
}

func (s *spu) storeWaveAddr(i, a uint32) {
	*s.ch(i, 0) = uint16(a)
	m := s.ch(i, 1)
	*m = *m&^0x3f | uint16(a>>16)&0x3f
	e := s.ch(i, 0x0e)
	*e = *e&^0x3f | uint16(a>>22)&0x3f
}

// spuWord reads the 16-bit word at word address a.
func (m *Machine) spuWord(a uint32) uint16 {
	b := a * 2
	if uint64(b)+2 > uint64(len(m.RAM)) {
		return 0xffff // past RAM: an end marker
	}
	return uint16(m.RAM[b]) | uint16(m.RAM[b+1])<<8
}

func (m *Machine) spuRead(addr uint32) uint32 {
	s := &m.spu
	if addr >= spuChBase {
		return uint32(s.Reg[(addr-spuChBase)/4])
	}
	o := (addr - spuCtrlBase) / 4
	return uint32(s.Ctrl[o>>5][o&0x1f])
}

func (m *Machine) spuWrite(addr, v uint32) {
	s := &m.spu
	if addr >= spuChBase {
		s.Reg[(addr-spuChBase)/4] = uint16(v)
		return
	}
	o := (addr - spuCtrlBase) / 4
	bank, off := o>>5, o&0x1f
	reg := &s.Ctrl[bank][off]
	w := uint16(v)
	switch off {
	case 0x00: // channel enable: a rising bit (re)starts the channel
		rising := w &^ *reg
		*reg = w
		for b := uint32(0); b < 16; b++ {
			if rising&(1<<b) != 0 {
				s.StartSeq[bank*16+b]++
			}
		}
	case 0x0b: // stop status: writing ones clears them, and the enables
		*reg &^= w
		s.Ctrl[bank][0] &^= w
		s.Ctrl[bank][0x0f] &^= w
	case 0x03, 0x17: // write one to clear
		*reg &^= w
	case 0x0f: // busy: read only
	case 0x04:
		*reg = w & 0x07ff
		s.BeatNS, s.BeatTick = 0, 0
	case 0x05:
		st := *reg & 0x4000
		*reg = w&^0x4000 | st&^w
		s.BeatNS, s.BeatTick = 0, 0
	default:
		*reg = w
	}
	m.spuSync()
	m.spuIRQ()
}

func (m *Machine) spuIRQ() {
	s := &m.spu
	on := s.Ctrl[0][3]&s.Ctrl[0][2] != 0 || s.Ctrl[1][3]&s.Ctrl[1][2] != 0 || s.Ctrl[0][5]&0x4000 != 0
	m.SetIRQ(spuIRQ, on)
}

// spuSync starts and stops channels as their enable bits say.
func (m *Machine) spuSync() {
	s := &m.spu
	en := uint32(s.Ctrl[0][0]) | uint32(s.Ctrl[1][0])<<16
	rem := en | s.Active
	for rem != 0 {
		i := uint32(bits.TrailingZeros32(rem))
		rem &= rem - 1
		on := en&(1<<i) != 0
		switch {
		case !on:
			if s.V[i].Playing {
				m.spuStop(i, false)
			}
		case !s.chBit(i, 0x0b) && (!s.V[i].Playing || s.V[i].StartSeq != s.StartSeq[i]):
			m.spuStart(i)
		}
	}
}

func (m *Machine) spuStart(i uint32) {
	s := &m.spu
	v := &s.V[i]
	*v = newVoice()
	v.Playing = true
	v.StartSeq = s.StartSeq[i]
	v.WaveAddr = s.waveAddr(i)
	v.EnvelopeAddr = uint32(*s.ch(i, 8)) | uint32(*s.ch(i, 7)&0x3f)<<16 | uint32(*s.ch(i, 0x0f)&0x3f)<<22
	v.Previous = *s.ch(i, 9)
	v.Current = *s.ch(i, 0x0b)
	s.Active |= 1 << i
	*s.ctl(i, 0x0f) |= 1 << (i & 15)
}

func (m *Machine) spuStop(i uint32, natural bool) {
	s := &m.spu
	s.V[i].Playing = false
	s.Active &^= 1 << i
	b := uint16(1) << (i & 15)
	if !natural {
		*s.ctl(i, 0) &^= b
	}
	*s.ctl(i, 0x0f) &^= b
	if natural {
		*s.ctl(i, 0x03) |= b
		*s.ctl(i, 0x0b) |= b
		m.spuIRQ()
	}
}

var spuIMASteps = [89]int{
	7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45,
	50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143, 157, 173, 190, 209,
	230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658, 724, 796,
	876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499,
	2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845,
	8630, 9493, 10442, 11487, 12635, 13899, 15289, 16818, 18500, 20350,
	22385, 24623, 27086, 29794, 32767,
}
var spuIMAIndex = [16]int{-1, -1, -1, -1, 2, 4, 6, 8, -1, -1, -1, -1, 2, 4, 6, 8}

var spuA36Filters = [32][2]int{
	{0, 0}, {60, 0}, {115, -52}, {98, -55}, {122, -60}, {127, -64},
	{64, 0}, {-64, 0}, {-75, -36}, {63, -6}, {6, 19}, {54, -12},
	{-24, -32}, {73, -21}, {-42, -15}, {65, -3}, {23, -7}, {75, -14},
	{10, -30}, {85, -34}, {65, -33}, {97, -47}, {-9, -12}, {86, -26},
	{39, 15}, {79, -47}, {41, -27}, {98, -38}, {38, -50}, {111, -52},
	{0, 0}, {0, 0},
}

func spuUnsigned(v int) uint16 { return uint16(int16(max(-32768, min(32767, v)))) ^ 0x8000 }

func (v *spuVoice) ima(n uint8) uint16 {
	ds := spuIMASteps[v.IMAStep]
	d := ds >> 3
	if n&1 != 0 {
		d += ds >> 2
	}
	if n&2 != 0 {
		d += ds >> 1
	}
	if n&4 != 0 {
		d += ds
	}
	if n&8 != 0 {
		v.IMASignal -= d
	} else {
		v.IMASignal += d
	}
	v.IMASignal = max(-32768, min(32767, v.IMASignal))
	v.IMAStep = max(0, min(88, v.IMAStep+spuIMAIndex[n&15]))
	return spuUnsigned(v.IMASignal)
}

func (v *spuVoice) a36(n uint8) uint16 {
	shift := uint(v.A36Header & 0x0f)
	f := spuA36Filters[v.A36Header>>4&0x1f]
	x := int(int16(uint16(n)<<12))>>shift + int(v.A36Prev[0])*f[0]/64 + int(v.A36Prev[1])*f[1]/64
	x = max(-32768, min(32767, x))
	v.A36Prev[1], v.A36Prev[0] = v.A36Prev[0], int16(x)
	return spuUnsigned(x)
}

// spuEnd handles a wave's end marker: one-shot waves stop, others go back
// to their loop point.
func (m *Machine) spuEnd(i uint32, tone uint16) bool {
	s := &m.spu
	if tone == 1 {
		m.spuStop(i, true)
		return false
	}
	v := &s.V[i]
	v.WaveAddr = s.loopAddr(i)
	v.SampleShift, v.A36Remaining = 0, 0
	*s.ch(i, 1) &^= 0x8000
	s.storeWaveAddr(i, v.WaveAddr)
	return true
}

func (m *Machine) spuFetch(i uint32) bool {
	s := &m.spu
	v := &s.V[i]
	mode := s.ch(i, 1)
	tone := *mode >> 12 & 3
	v.Previous = v.Current
	*s.ch(i, 9) = v.Previous
	if tone == 0 {
		v.Current = *s.ch(i, 0x0b)
		return true
	}
	for try := 0; try < 2; try++ {
		comp := *mode&0x8000 != 0
		a36 := comp && *s.ch(i, 0x0d)&0x8000 != 0
		if a36 && v.A36Remaining == 0 {
			v.A36Header = m.spuWord(v.WaveAddr)
			if v.A36Header == 0xffff {
				if !m.spuEnd(i, tone) {
					return false
				}
				continue
			}
			v.WaveAddr++
			v.SampleShift = 0
			v.A36Remaining = uint8(v.A36Header>>9&0x1f + 1)
		}
		raw := m.spuWord(v.WaveAddr)
		pcm8 := !comp && *mode&0x4000 == 0
		var end bool
		if pcm8 {
			end = uint8(raw>>v.SampleShift) == 0xff
		} else {
			end = !a36 && raw == 0xffff && v.SampleShift == 0
		}
		if end {
			if !m.spuEnd(i, tone) {
				return false
			}
			continue
		}
		switch {
		case comp:
			n := uint8(raw >> v.SampleShift & 0x0f)
			if a36 {
				v.Current = v.a36(n)
				v.A36Remaining--
			} else {
				v.Current = v.ima(n)
			}
			v.SampleShift += 4
			if v.SampleShift == 16 || (a36 && v.A36Remaining == 0) {
				v.SampleShift = 0
				v.WaveAddr++
			}
		case *mode&0x4000 != 0:
			v.Current = raw
			v.WaveAddr++
		default:
			v.Current = uint16(uint8(raw>>v.SampleShift)) * 0x0101
			v.SampleShift ^= 8
			if v.SampleShift == 0 {
				v.WaveAddr++
			}
		}
		*s.ch(i, 9) = v.Previous
		*s.ch(i, 0x0b) = v.Current
		s.storeWaveAddr(i, v.WaveAddr)
		return true
	}
	return false
}

var spuEnvCounts = [16]uint32{4, 8, 16, 32, 64, 128, 256, 512, 1024, 2048, 4096, 8192, 8192, 8192, 8192, 8192}
var spuRampCounts = [8]uint32{13 * 4, 13 * 16, 13 * 64, 13 * 256, 13 * 1024, 13 * 4096, 13 * 8192, 13 * 8192}

func (m *Machine) spuEnvelopeTick(i uint32) {
	s := &m.spu
	data := s.ch(i, 5)
	count := uint8(*data >> 8)
	if count != 0 {
		count--
	}
	if count != 0 {
		*data = uint16(count)<<8 | *data&0x007f
		return
	}
	env0 := *s.ch(i, 4)
	target, inc, level := uint8(env0>>8&0x7f), uint8(env0&0x7f), uint8(*data&0x7f)
	if level != target {
		if env0&0x0080 != 0 {
			if inc > level {
				level = 0
			} else {
				level -= inc
			}
			level = max(level, target)
			if level == 0 {
				m.spuStop(i, true)
				return
			}
		} else {
			level = uint8(min(uint(target), uint(level)+uint(inc)))
		}
	}
	env1 := s.ch(i, 6)
	v := &s.V[i]
	if level == target {
		load := func() {
			*s.ch(i, 4) = m.spuWord(v.EnvelopeAddr)
			*s.ch(i, 6) = m.spuWord(v.EnvelopeAddr + 1)
			v.EnvelopeAddr += 2
		}
		if *env1&0x0100 != 0 {
			rep := *env1 >> 9 & 0x7f
			if rep != 0 {
				rep--
			}
			*env1 = *env1&0x01ff | rep<<9
			if rep == 0 {
				load()
				*s.ch(i, 0x0a) = m.spuWord(v.EnvelopeAddr)
				v.EnvelopeAddr++
			}
		} else {
			load()
		}
	}
	*data = uint16(uint8(*env1))<<8 | uint16(level)
}

func (m *Machine) spuServiceEnvelope(i uint32) {
	s := &m.spu
	v := &s.V[i]
	v.ServiceAccum += spuService
	for v.ServiceAccum >= spuRate*4 {
		v.ServiceAccum -= spuRate * 4
		switch {
		case s.chBit(i, 0x0a): // ramping down
			if v.RampdownFrames != 0 {
				v.RampdownFrames--
			}
			if v.RampdownFrames == 0 {
				dec := uint(*s.ch(i, 0x0a) >> 9 & 0x7f)
				env := s.ch(i, 5)
				level := uint(*env & 0x7f)
				next := uint(0)
				if dec < level {
					next = level - dec
				}
				*env = *env&0xff00 | uint16(next)
				if next == 0 {
					m.spuStop(i, true)
					return
				}
				v.RampdownFrames = spuRampCounts[*s.phase(i, 3)&7]
			}
		case !s.chBit(i, 0x15):
			if v.EnvelopeFrames != 0 {
				v.EnvelopeFrames--
			}
			if v.EnvelopeFrames == 0 {
				m.spuEnvelopeTick(i)
				sel := s.Ctrl[i>>4][0x06+(i&15)/4]
				v.EnvelopeFrames = spuEnvCounts[sel>>((i&3)*4)&0x0f]
			}
		}
	}
}

// spuMix mixes n frames of 48 kHz stereo onto s.out.
func (m *Machine) spuMix(n int) {
	s := &m.spu
	ctl := s.Ctrl[0][0x0d]
	interp := ctl&0x0200 == 0
	shift := [4]int{4, 2, 0, -1}[ctl>>6&3]
	sat := ctl&0x8000 != 0
	main := int32(s.Ctrl[0][1] & 0x7f)
	const den = uint64(spuRate) * spuPhaseOne
	for f := 0; f < n; f++ {
		var l, r int32
		rem := s.Active
		for rem != 0 {
			i := uint32(bits.TrailingZeros32(rem))
			rem &= rem - 1
			v := &s.V[i]
			pitch := uint64(*s.phase(i, 0)&7)<<16 | uint64(*s.phase(i, 4))
			v.RateAccum += pitch * spuService
			for v.RateAccum >= den && v.Playing {
				v.RateAccum -= den
				if !m.spuFetch(i) {
					break
				}
			}
			if !v.Playing {
				continue
			}
			x := int32(int16(v.Current ^ 0x8000))
			if interp {
				p := int32(int16(v.Previous ^ 0x8000))
				k := int32(min(256, v.RateAccum*256/den))
				x = (p*(256-k) + x*k) >> 8
			}
			x = x * int32(*s.ch(i, 5)&0x7f) >> 7
			vol, pan := int32(*s.ch(i, 3)&0x7f), int32(*s.ch(i, 3)>>8&0x7f)
			lg, rg := 0x7f*vol, pan*2*vol
			if pan >= 0x40 {
				lg, rg = (0x7f-pan)*2*vol, 0x7f*vol
			}
			l += x * lg >> 14
			r += x * rg >> 14
			m.spuServiceEnvelope(i)
		}
		if shift >= 0 {
			l, r = l>>uint(shift), r>>uint(shift)
		} else {
			l, r = l*2, r*2
		}
		l, r = l*main>>7, r*main>>7
		if sat {
			l, r = max(-32768, min(32767, l)), max(-32768, min(32767, r))
		}
		s.out = append(s.out, int16(l), int16(r))
	}
}

// spuTick moves the sound unit on by elapsed ns: the beat counter, and the
// mix (only while channels play, so a silent SPU costs nothing).
func (m *Machine) spuTick(elapsed uint64) {
	s := &m.spu
	if c := s.Ctrl[0][5]; c&0x8000 != 0 && c&0x4000 == 0 && s.Ctrl[0][4] != 0 {
		s.BeatNS += elapsed * spuService
		s.BeatTick += s.BeatNS / 1e9
		s.BeatNS %= 1e9
		count := uint64(c & 0x3fff)
		if count == 0 {
			count = 1
		}
		if s.BeatTick >= uint64(s.Ctrl[0][4])*count*4 {
			s.Ctrl[0][5] |= 0x4000
			s.BeatTick = 0
			m.spuIRQ()
		}
	} else {
		s.BeatNS, s.BeatTick = 0, 0
	}
	if s.Active == 0 {
		s.FrameNS = 0
		return
	}
	s.FrameNS += elapsed * spuRate
	n := int(s.FrameNS / 1e9)
	s.FrameNS %= 1e9
	if n > 0 && len(s.out) < 1<<20 {
		m.spuMix(n)
	}
}
