package vflash

import "encoding/binary"

// The sound unit at 0xB0000000: 64 voices playing 16-bit PCM samples
// (little-endian) from RAM, mixed by the hardware; the ARM sequences the
// music itself. Found by following Spider-Man's sound driver (0x10A39xxx):
//
//	+0x40×n    voice n: +0 start, +4 end, +8 loop point, +0xC mode (bit 4:
//	           loop; 0x1E0: a stream another part fills, see below), +0x10
//	           pitch (0x1000 = one sample per output sample at 44.1 kHz;
//	           sound effects use 0x800), +0x20 volume (two bytes, left and
//	           right), +0x34 status (bits 16-18 while playing)
//	0x1010/14  start voices 0-31 / 32-63 (a bit each)
//	0x1018/1C  stop voices 0-31 / 32-63
//	0x1188     master volume (two 15-bit halves)
//
// The interrupt (bit 9) and the other control registers are not modelled.
// Voices in stream mode (Spider-Man's voice 0, a 20 KB ring) play what the
// DSP decodes, which is not emulated: they are kept silent.

// OutRate is the sample rate Hopper mixes the sound at.
const OutRate = 32000

const (
	spuBase    = 0xb0000000
	spuVoices  = 64
	spuRefRate = 44100
)

type spuVoice struct {
	On  bool
	Pos uint64 // byte address in RAM, 32.32 fixed point
}

type spu struct {
	V      [spuVoices]spuVoice
	Played uint64 // output samples made so far
	out    []int16
}

func (m *Machine) spuReg(n int, off uint32) uint32 { return m.regs[spuBase+uint32(n)<<6+off] }

// spuWrite handles the start and stop registers.
func (m *Machine) spuWrite(a, v uint32) {
	switch a {
	case spuBase + 0x1010, spuBase + 0x1014:
		first := 0
		if a == spuBase+0x1014 {
			first = 32
		}
		for i := 0; i < 32; i++ {
			if v>>i&1 != 0 {
				n := first + i
				m.spu.V[n] = spuVoice{On: true, Pos: uint64(m.spuReg(n, 0)) << 32}
			}
		}
	case spuBase + 0x1018, spuBase + 0x101c:
		first := 0
		if a == spuBase+0x101c {
			first = 32
		}
		for i := 0; i < 32; i++ {
			if v>>i&1 != 0 {
				m.spu.V[first+i].On = false
			}
		}
	}
}

// spuStatus is a voice's status register.
func (m *Machine) spuStatus(n int) uint32 {
	if m.spu.V[n].On {
		return 0x10000
	}
	return 0
}

// mixSound makes the sound up to the CPU's present time.
func (m *Machine) mixSound() {
	want := m.CPU.Insns * OutRate / (60 * FrameInsns)
	if want <= m.spu.Played {
		return
	}
	n := int(min(want-m.spu.Played, OutRate))
	m.spu.Played = want
	master := m.regs[spuBase+0x1188]
	ml, mr := int64(master&0x7fff), int64(master>>16&0x7fff)
	if master == 0 {
		ml, mr = 0x7fff, 0x7fff
	}
	start := len(m.spu.out)
	m.spu.out = append(m.spu.out, make([]int16, 2*n)...)
	acc := make([]int64, 2*n)
	for k := range m.spu.V {
		v := &m.spu.V[k]
		if !v.On {
			continue
		}
		end := uint64(m.spuReg(k, 4)) << 32
		loop := uint64(m.spuReg(k, 8)) << 32
		mode := m.spuReg(k, 0xc)
		stream := mode&0x1e0 != 0 // filled by the DSP: kept silent, but it runs and ends
		looping := mode&0x10 != 0
		step := uint64(m.spuReg(k, 0x10)&0xffff) << 32 / 4096 * spuRefRate / OutRate * 2 // bytes
		vol := m.spuReg(k, 0x20)
		vl, vr := int64(vol&0xff), int64(vol>>8&0xff)
		for i := 0; i < n && v.On; i++ {
			a := uint32(v.Pos>>32) &^ 1
			var s int64
			if !stream && a >= ramBase && a+2 <= ramBase+ramSize {
				s = int64(int16(binary.LittleEndian.Uint16(m.ram[a-ramBase:])))
			}
			acc[2*i] += s * vl
			acc[2*i+1] += s * vr
			v.Pos += step
			if v.Pos >= end {
				if looping && loop < end {
					v.Pos = loop + (v.Pos - end)
				} else {
					v.On = false
				}
			}
		}
	}
	for i, s := range acc {
		mv := ml
		if i&1 == 1 {
			mv = mr
		}
		s = s * mv / 255 / 0x7fff
		m.spu.out[start+i] = int16(max(-32768, min(32767, s)))
	}
}

// TakeSound gives the sound made since the last call: 16-bit stereo at
// OutRate.
func (m *Machine) TakeSound() []int16 {
	m.mixSound()
	out := m.spu.out
	m.spu.out = m.spu.out[len(out):]
	if cap(m.spu.out) > 1<<16 {
		m.spu.out = nil
	}
	return out
}
