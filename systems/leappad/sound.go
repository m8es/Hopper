package leappad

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
	frameSec  = 0.030 // a speech frame (six 40-sample sections)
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
	pcm      []int16 // channel 7: the clip decoded (SpeechGuess)
}

type soundUnit struct {
	v       [8]voice
	samples uint64 // output samples made
	last    int32
	acc     uint64 // CPU cycles toward the next sample
	out     []byte // 16-bit stereo at AudioRate, waiting to be taken
	Mute    bool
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

// mem reads a byte of the 24-bit space for the sound unit. Outside the
// cartridge it reads A-law silence (the base unit's own sounds are not
// available).
func (m *Machine) mem(a uint32) byte {
	c := uint32(CartBank) * 0x8000
	if a < c || a-c >= uint32(len(m.Cart)) {
		return 0xD5
	}
	return m.Cart[a-c]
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
		if m.SpeechGuess > 0 {
			v.pcm = m.decodeSpeech(v.addr, m.SpeechGuess == 2)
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

// speechSamples is the length of the speech clip at a: 30 ms for each of
// its frames up to the next clip. Frames vary in size with their first
// (mask) word; sizes not yet known are found by looking for the next mask.
func (m *Machine) speechSamples(a uint32) int {
	end := m.nextClip(a)
	rate := m.mem(a)
	full := 15
	if rate == 1 {
		full = 21
	}
	word := func(p uint32) int { return int(m.mem(p)) | int(m.mem(p+1))<<8 }
	sizes := speechFrameWords[rate&1]
	frames := 0
	for p := a + 2; p+6 <= end; frames++ {
		mask := word(p)
		n, ok := sizes[mask]
		if !ok {
			n = full
			for k := 3; k < full; k++ {
				if q := word(p + uint32(2*k)); q == 0x0FFF {
					n = k
					break
				}
			}
		}
		p += uint32(2 * n)
	}
	return frames * int(frameSec*SoundRate)
}

// speechFrameWords is the size in words of a speech frame by its mask word,
// at rate 0 and rate 1 (as measured in Finding Nemo).
var speechFrameWords = [2]map[int]int{
	{0xFFF: 15, 0x3CF: 14, 0x2CF: 13, 0x1CF: 13, 0x1C7: 12, 0x0C7: 11, 0x0C3: 10, 0x0FF: 15},
	{0xFFF: 21, 0x3CF: 18, 0x2CF: 16, 0x1CF: 16, 0x1C7: 15, 0x0C3: 12, 0x07F: 20, 0x03F: 18, 0x0CF: 14},
}

// nextClip finds where the clip starting at a ends: the next start in the
// cartridge's sound table, or 2 KB later.
func (m *Machine) nextClip(a uint32) uint32 {
	if m.clips == nil {
		m.clips = soundTable(m.Cart)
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
	// sort
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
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
			mix += int64(v.pcm[i]) * 3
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
	for s.acc >= CPUHz {
		s.acc -= CPUHz
		v := m.soundSample()
		if s.Mute {
			v = 0
		}
		// four host samples per unit sample, straight-line between them
		for i := int32(1); i <= 4; i++ {
			x := s.last + (v-s.last)*i/4
			s.out = append(s.out, byte(x), byte(x>>8), byte(x), byte(x>>8))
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
