package leappad

import (
	"math"
	"sort"
	"sync"
)

// The sound unit.
//
// It plays eight channels and reads its data straight from the 24-bit address
// space. The processor sets a channel up in a parameter block at XRAM
// F462-F4E3 and starts it by writing 0x80 + channel to FC1C; FC1E reads one
// bit per channel that is still playing.
//
// Channels 0-6 play 8-bit A-law samples (the music's instruments and the
// sound effects):
//   - F462 + 4n: start address, high word then low word, each little-endian.
//   - F482 + 4n: loop end then loop start, the low 16 bits of each address
//     (the high word is the start's). Every sample loops; a one-shot sound
//     loops on its last, silent, sample.
//   - F4AE + 2n: pitch, the step per output sample in 1/65536ths.
//   - F49E + 2n: the note's volume (0-0x7FFF); F4D2 + 2n: the level it starts
//     from (the unit slides from one to the other).
//   - F4B8 + 2n: the instrument's level (0x400 = one).
//
// Channel 7 plays LeapFrog's compressed speech. Its format is not known (the
// decoder is inside the chip): Hopper keeps the channel busy for the clip's
// length so the book carries on, but it plays no sound.

const (
	SoundRate = 8000  // the unit's output rate (a guess: speech is 8 kHz)
	AudioRate = 32000 // what Machine hands the host
)

type voice struct {
	on       bool
	addr     uint32 // physical address of the start
	pos      uint64 // voices 0-4: index in the start's 64 KB page, 16.16; 5-6: samples from addr, 16.16
	loopS    uint32 // voices 0-4: loop and end indexes; 5-6: absolute end in loopE
	loopE    uint32
	cur      int32   // release level, 0-0x8000 (0x8000 until released)
	rel      bool    // released: plays out to its end, fading
	speechTo uint64  // channel 7: sample count when the clip ends
	pcm      []int16 // channel 7: the clip decoded
	pcmGain  int64   // channel 7: its level in the mix
}

type soundUnit struct {
	v       [8]voice
	samples uint64 // output samples made
	last    int32
	acc     uint64      // CPU cycles toward the next sample
	out     []byte      // 16-bit stereo at AudioRate, waiting to be taken
	hist    [16]float64 // recent unit samples, for the interpolator
	Mute    bool
	unheard bool // a copy of the machine to try things on: it makes no sound at all
}

func alaw(b byte) int32 {
	b ^= 0x55
	e := int32(b>>4) & 7
	m := int32(b & 15)
	var v int32
	if e == 0 {
		v = m<<4 + 8
	} else {
		v = (m<<4 + 0x108) << (e - 1)
	}
	if b&0x80 != 0 {
		return v
	}
	return -v
}

func (m *Machine) le16(a uint16) uint16 { return uint16(m.XRAM[a]) | uint16(m.XRAM[a+1])<<8 }

// mem reads a byte of the 24-bit space for the sound unit: the cartridge,
// or the base ROM (mirrored in its 4 MB) when Hopper has the real one;
// elsewhere A-law silence.
func (m *Machine) mem(a uint32) byte {
	c := uint32(CartBank) * 0x8000
	if a >= c && a-c < uint32(len(m.Cart)) {
		return m.Cart[a-c]
	}
	if m.realBase && a < 0x400000 {
		return m.Base[a&uint32(len(m.Base)-1)]
	}
	return 0xD5
}

// The sound unit is the Leapster's voice engine (or its ancestor): the
// layout below follows MAME's Leapster sound device (leapster_a.cpp, BSD-3-
// Clause, Alice Shelton and Peter Wilhelmsen) and the LeapPad's kernel.
//
//   - voices 0-4: pitched A-law. The start is a physical address; the end
//     and loop are indexes in the start's 64 KB page (F482/F484); the pitch
//     (F4AE) is in 1/0x8000 samples per 8 kHz output sample. An end less
//     than two samples after the loop plays once.
//   - voices 5-6: plain 8 kHz A-law from the start to an absolute end
//     (F482/F484 for those voices hold it, high word first).
//   - voice 7: speech.
//   - F4D2 is a voice's current volume (the kernel's fades rewrite it while
//     it plays); 10h|n (25h for voice 5) releases a voice: it leaves its
//     loop and plays to its end while its level falls by F4B8/32768 every 25
//     samples; 40h|n stops it.
func (m *Machine) soundStart(ch int) {
	v := &m.snd.v[ch]
	hi := uint32(m.le16(0xF462 + uint16(4*ch)))
	lo := uint32(m.le16(0xF464 + uint16(4*ch)))
	v.addr = hi<<16 | lo
	v.on = true
	v.rel = false
	v.cur = 0x8000
	if ch == 7 {
		v.pos = 0
		v.speechTo = m.snd.samples + uint64(m.speechSamples(v.addr))
		v.pcm = nil
		switch {
		case m.Codebook != nil:
			// the real decoder; voice 7's volume (F4C2+14) is 7FFF
			v.pcm, v.pcmGain = m.decodeLFC(v.addr), 2
		case m.SpeechGuess > 0:
			// Hopper's stand-in codebook, at a steady loudness
			v.pcm, v.pcmGain = normalise(m.decodeLFCWith(v.addr, standInCodebook()), 9000), 3
		}
		if v.pcm != nil {
			v.speechTo = m.snd.samples + uint64(len(v.pcm))
		}
		return
	}
	e1 := uint32(m.le16(0xF482 + uint16(4*ch)))
	e2 := uint32(m.le16(0xF484 + uint16(4*ch)))
	if ch < 5 {
		v.pos = uint64(lo) << 16
		v.loopE, v.loopS = e1, e2
	} else {
		v.pos = 0
		v.loopE = e1<<16 | e2
	}
}

// soundRelease is a voice's key-off.
func (m *Machine) soundRelease(ch int) {
	if ch < 7 && m.snd.v[ch].on {
		m.snd.v[ch].rel = true
	}
}

// speechSamples is the length of the speech clip at a in 8 kHz samples:
// 192 for each LFC record, less the 256 the decoder drops.
func (m *Machine) speechSamples(a uint32) int {
	p, limit := a, m.nextClip(a)+0x1000
	d := &lfcDecoder{cb: make([]byte, 0)}
	d.word = func() uint16 {
		if p+1 >= limit {
			d.end = 2
			return 0xF000
		}
		w := uint16(m.mem(p)) | uint16(m.mem(p+1))<<8
		p += 2
		return w
	}
	if d.mode = int(d.word()); d.mode > 2 {
		return 0
	}
	n := 0
	for n < 2500 && d.parse() {
		n++
	}
	return max(0, n*192-256)
}

// nextClip finds where the clip starting at a ends: the next start in the
// cartridge's sound table, or 2 KB later.
func (m *Machine) nextClip(a uint32) uint32 {
	if m.clips == nil && len(m.Cart) > 0 {
		// the probing copies of the machine share the cartridge: work its
		// table out once
		if t, ok := clipTables.Load(&m.Cart[0]); ok {
			m.clips = t.([]uint32)
		} else {
			m.clips = soundTable(m.Cart)
			clipTables.Store(&m.Cart[0], m.clips)
		}
	}
	lo, hi := 0, len(m.clips)
	for lo < hi {
		mid := (lo + hi) / 2
		if m.clips[mid] <= a {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(m.clips) {
		return m.clips[lo]
	}
	return a + 2048
}

// clipTables keeps each cartridge's sound table, by its first byte.
var clipTables sync.Map

// soundTable lists the physical start addresses of the cartridge's sounds
// (the table the header's sixth entry points to: a 16-bit count, then 32-bit
// offsets from the table).
func soundTable(cart []byte) []uint32 {
	if len(cart) < 0x10120 {
		return []uint32{}
	}
	p := uint32(cart[0x10114])<<24 | uint32(cart[0x10115])<<16 | uint32(cart[0x10116])<<8 | uint32(cart[0x10117])
	base := uint32(CartBank) * 0x8000
	if p < base || p-base+2 > uint32(len(cart)) {
		return []uint32{}
	}
	t := p - base
	n := int(cart[t-2])<<8 | int(cart[t-1])
	var out []uint32
	seen := map[uint32]bool{}
	for i := 0; i < n && int(t)+4*i+4 <= len(cart); i++ {
		o := uint32(cart[int(t)+4*i])<<24 | uint32(cart[int(t)+4*i+1])<<16 | uint32(cart[int(t)+4*i+2])<<8 | uint32(cart[int(t)+4*i+3])
		a := p + o
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// soundActive is FC1E: one bit per channel still playing, channel 0 in bit 7
// and channel n in bit n-1. Wavetable channels never stop by themselves (they
// loop) until the processor stops them with 0x40 + channel.
func (m *Machine) soundActive() byte {
	var b byte
	for i := range m.snd.v {
		if m.snd.v[i].on {
			if i == 0 {
				b |= 0x80
			} else {
				b |= 1 << (i - 1)
			}
		}
	}
	return b
}

// soundSample makes one output sample.
func (m *Machine) soundSample() int32 {
	s := &m.snd
	var mix int64
	for ch := 0; ch < 7; ch++ {
		v := &s.v[ch]
		if !v.on {
			continue
		}
		var a, b uint32
		if ch < 5 {
			idx := uint32(v.pos >> 16)
			if idx >= v.loopE {
				if v.loopE < v.loopS+2 || v.rel {
					v.on = false
					continue
				}
				idx = idx - v.loopE + v.loopS
				v.pos = uint64(idx)<<16 | v.pos&0xFFFF
			}
			page := v.addr &^ 0xFFFF
			a, b = page|idx&0xFFFF, page|(idx+1)&0xFFFF
			if idx+1 >= v.loopE && v.loopE >= v.loopS+2 && !v.rel {
				b = page | v.loopS
			}
			v.pos += uint64(m.le16(0xF4AE+uint16(2*ch))) << 1 // 1/0x8000 → 16.16
		} else {
			a = v.addr + uint32(v.pos>>16)
			if a >= v.loopE {
				v.on = false
				continue
			}
			b = a
			v.pos += 1 << 16
		}
		// straight-line between neighbouring samples (smoother than taking
		// the nearest one when the pitch step isn't whole)
		fr := int64(v.pos & 0xFFFF)
		smp := (int64(alaw(m.mem(a)))*(0x10000-fr) + int64(alaw(m.mem(b)))*fr) >> 16
		vol := int64(m.le16(0xF4D2+uint16(2*ch))) & 0x7FFF
		if v.rel {
			if s.samples%25 == 0 {
				v.cur -= int32(m.le16(0xF4B8 + uint16(2*ch)))
			}
			if v.cur <= 0 {
				v.on = false
				continue
			}
		}
		mix += smp * vol / 0x4000 * int64(v.cur) / 0x8000
	}
	if v := &s.v[7]; v.on {
		if i := len(v.pcm) - int(v.speechTo-s.samples); v.pcm != nil && i >= 0 && i < len(v.pcm) {
			mix += int64(v.pcm[i]) * v.pcmGain
		}
		if s.samples >= v.speechTo {
			v.on = false
		}
	}
	s.samples++
	// the master volume (F4E2, 0x5E35 at the book's starting volume, about
	// 3 dB less for each press of the volume-down button), scaled so the
	// starting volume is as loud as before
	if mv := int64(m.le16(0xF4E2)); mv != 0 {
		mix = mix * mv / (3 * 0x5E35)
	} else {
		mix /= 3
	}
	if mix > 32767 {
		mix = 32767
	} else if mix < -32768 {
		mix = -32768
	}
	return int32(mix)
}

// soundTick runs the unit for k CPU machine cycles, adding host-rate audio.
func (m *Machine) soundTick(k int) {
	s := &m.snd
	s.acc += uint64(k) * SoundRate
	for hz := m.hz(); s.acc >= hz; {
		s.acc -= hz
		v := m.soundSample()
		if s.unheard {
			continue
		}
		if s.Mute {
			v = 0
		}
		// four host samples per unit sample through a 64-tap interpolator
		// (3.9 kHz cutoff; the coefficients are MAME's, leapster_a.cpp):
		// repeating or straight-lining samples leaves mirror images of the
		// speech band at 4-12 kHz that sound harsh and metallic
		copy(s.hist[1:], s.hist[:15])
		s.hist[0] = float64(v)
		for ph := 0; ph < 4; ph++ {
			var x float64
			for j, c := range interp4[ph] {
				x += c * s.hist[j]
			}
			y := int32(math.Max(-32768, math.Min(32767, math.Round(x))))
			s.out = append(s.out, byte(y), byte(y>>8), byte(y), byte(y>>8))
		}
		s.last = v
	}
}

// TakeAudio returns the 16-bit stereo sound made since the last call.
func (m *Machine) TakeAudio() []byte {
	b := m.snd.out
	m.snd.out = nil
	return b
}

// Speaking reports whether a speech clip is playing.
func (m *Machine) Speaking() bool {
	v := &m.snd.v[7]
	return v.on && m.snd.samples < v.speechTo
}

// interp4 is the 4x polyphase interpolation filter of MAME's Leapster sound
// device (leapster_a.cpp, BSD-3-Clause, Alice Shelton and Peter Wilhelmsen):
// a 64-tap Kaiser-windowed sinc (beta 6, 3.9 kHz cutoff), each phase
// normalised to unity gain.
var interp4 = [4][16]float64{
	{-0.0005094, +0.0025431, -0.0068394, +0.0143336, -0.0260942, +0.0440515, -0.0745725, +0.1565483, +0.9505791, -0.0801511, +0.0273811, -0.0095530, +0.0023707, +0.0001665, -0.0006333, +0.0003789},
	{-0.0010008, +0.0042238, -0.0112934, +0.0245213, -0.0474114, +0.0872235, -0.1680786, +0.4713854, +0.7696265, -0.1867429, +0.0869947, -0.0441397, +0.0216283, -0.0095494, +0.0035005, -0.0008878},
	{-0.0008878, +0.0035005, -0.0095494, +0.0216283, -0.0441397, +0.0869947, -0.1867429, +0.7696265, +0.4713854, -0.1680786, +0.0872235, -0.0474114, +0.0245213, -0.0112934, +0.0042238, -0.0010008},
	{+0.0003789, -0.0006333, +0.0001665, +0.0023707, -0.0095530, +0.0273811, -0.0801511, +0.9505791, +0.1565483, -0.0745725, +0.0440515, -0.0260942, +0.0143336, -0.0068394, +0.0025431, -0.0005094},
}
