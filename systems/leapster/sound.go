package leapster

import (
	"encoding/binary"
	"leapemu/systems/leappad"
	"sort"
)

// The sound processor has 8 voices, driven through a command byte at
// 0x01802070; it reports in a halfword at 0x01802078: the low byte has a
// bit for each voice still playing, bits 8-9 are set while a command is
// being taken. It answers a command with interrupt 29 (bit 18 of the
// pending register) and the end of a voice with interrupt 21 (bit 16).
//
// Commands: 0x80|n starts voice n, 0x10|n and 0x40|n stop it; others are
// taken without effect here.
//
// Voice n's registers:
//
//	0x018040C4+8n, +4   start address, high and low halves
//	0x01804104+8n, +4   voices 0-4: the low halves of the end and loop
//	                    addresses (the high half is the start's);
//	                    voices 5-7: the end address, high and low halves
//	0x0180413C+4n       left volume (0x7FFF full)
//	0x018041A4+4n       right volume
//	0x0180415C+4n       voices 0-4: the note's pitch (0x8000 plays the
//	                    sample at 8 kHz; equal-tempered ratios such as
//	                    0x8000·2^(4/12) = 0xA145)
//	0x01804184+4n       voices 0-4: how long the note sounds, in ms
//	                    (0x7FFF: until stopped); the music writes the
//	                    same value to 0x01804170+4n
//
// The music works a note's pitch out from its frequency and a figure in
// each instrument record (0x8000 over the sample's own pitch when played
// at 8 kHz). A note loops from its loop point (the BaseROM's instrument
// records all give one; one-shot sounds loop over their last byte) for
// its length, then ends, clearing its playing bit with interrupt 21: the
// music waits on that bit before going on. A note with no length reports
// its end after one pass through its sample and sounds on until stopped.
//
// Voices 0-4 play the BaseROM's instruments for the music (8-bit A-law,
// looping from the loop address); voices 5-7 play sound effects and
// speech. Sound effects are A-law at 8 kHz; speech is coded at 8 kbps
// (a sub-band or CELP coder: it starts with a type, 0 or 1, and a mask
// of bands), which is not decoded yet: it is timed but silent.
const (
	sndCmd     = 0x01802070
	sndStatus  = 0x01802078
	sndCmdIRQ  = 29
	sndDoneIRQ = 21

	sndCmdCycles = 2000 // time to take a command

	// SampleRate is the rate of the sound Machine.TakeAudio gives
	// (16-bit stereo).
	SampleRate = 32000
)

type voice struct {
	on        bool
	celp      bool
	pos       uint64 // read position: address << 16
	end, loop uint32
	looping   bool
	step      uint64 // position advance per output sample (16.16 bytes)
	n         int
	endAt     uint64 // cycle at which a voice that does not loop ends
	timed     bool   // a music note that ends at endAt
	clip      uint32 // speech: where its stream starts
	pcm       []int16
}

type sound struct {
	cmdAt uint64 // cycle at which the pending command is taken (0: none)
	v     [8]voice
	next  uint64 // earliest event (0: none)

	out     []byte // mixed sound not yet taken
	mixedAt uint64 // cycle up to which sound has been mixed
}

func (m *Machine) soundCommand(cmd uint32) {
	m.mixTo(m.CPU.Cycles)
	now := m.CPU.Cycles
	*m.reg(sndStatus) |= 0x300
	m.snd.cmdAt = now + sndCmdCycles
	n := int(cmd & 7)
	switch {
	case cmd&0x80 != 0:
		m.startVoice(n)
	case cmd&0xF0 == 0x10, cmd&0xF0 == 0x40:
		switch {
		case !m.snd.v[n].on:
		case *m.reg(sndStatus)&(1<<n) == 0: // already reported ended
			m.snd.v[n].on = false
		default:
			m.endVoice(n)
		}
	}
	m.planSound()
}

func (m *Machine) startVoice(n int) {
	r := func(a uint32) uint32 { return *m.reg(a) & 0xFFFF }
	start := r(0x018040C4+8*uint32(n))<<16 | r(0x018040C8+8*uint32(n))
	v := voice{on: true, n: n, pos: uint64(start) << 16}
	if n < 5 {
		hi := start & 0xFFFF0000
		v.end = hi | r(0x01804104+8*uint32(n))
		v.loop = hi | r(0x01804108+8*uint32(n))
		v.looping = v.loop < v.end && v.loop >= start
		// the note's pitch: 0x8000 plays the sample at 8 kHz; the music
		// works the ratio out from the note's frequency and a figure in
		// each instrument record, 0x8000 over the sample's own pitch at
		// 8 kHz
		ratio := uint64(r(0x0180415C + 4*uint32(n)))
		if ratio == 0 {
			ratio = 0x8000
		}
		v.step = ratio * 8000 << 16 / 0x8000 / SampleRate
		// how long the note sounds, in milliseconds (0x7FFF: until stopped)
		if d := uint64(r(0x01804184 + 4*uint32(n))); d != 0 && d < 0x7FFF {
			v.endAt = m.CPU.Cycles + d*CPUHz/1000
			v.timed = true
		}
	} else {
		v.end = r(0x01804104+8*uint32(n))<<16 | r(0x01804108+8*uint32(n))
		v.step = 8000 << 16 / SampleRate
		if t := m.Read16(start); t <= 2 { // coded speech
			v.celp = true
			v.end = start
			v.clip = start
			v.pos = 0
			v.pcm = m.decodeSpeech(start)
			if v.pcm != nil {
				v.endAt = m.CPU.Cycles + uint64(len(v.pcm))*CPUHz/8000
			} else {
				v.endAt = m.CPU.Cycles + uint64(m.speechLength(start))*CPUHz/1000
			}
		}
	}
	if v.end <= start && !v.celp {
		v.end = start + 1
	}
	if !v.celp && !(v.timed && v.looping) { // the end of the first pass through the sample
		samples := uint64(v.end-start) << 16 / max(v.step, 1)
		if at := m.CPU.Cycles + samples*(CPUHz/SampleRate); v.endAt == 0 || at < v.endAt {
			v.endAt = at
		}
	}
	m.snd.v[n] = v
	*m.reg(sndStatus) |= 1 << n
}

// speechGain is the speech's level against the A-law sounds.
const speechGain = 1

// decodeSpeech decodes the LFC speech stream at a with the BaseROM's
// codebook (nil without one, or if a holds no stream).
func (m *Machine) decodeSpeech(a uint32) []int16 {
	cb := m.codebook()
	if cb == nil {
		return nil
	}
	p := a
	limit := a + m.speechLength(a) + 0x1000
	return leappad.DecodeLFC(cb, func() (uint16, bool) {
		if p+1 >= limit {
			return 0, false
		}
		w := m.Read16(p)
		p += 2
		return w, true
	})
}

// codebook is the LFC speech codebook in the BaseROM (the LeapPad's sound
// unit keeps the same one at the same place).
func (m *Machine) codebook() []byte {
	if m.cbChecked {
		return m.cb
	}
	m.cbChecked = true
	const off, n = leappad.CodebookOffset, leappad.CodebookSize
	if len(m.BIOS) >= off+n && leappad.ValidCodebook(m.BIOS[off:]) {
		m.cb = m.BIOS[off : off+n]
	}
	return m.cb
}

// speechLength gives a coded speech clip's length in bytes (at 8 kbps,
// one byte is a millisecond). A clip is taken to run to the next clip
// header (a type, 0 or 1, and an odd mask of at least two bits), A-law
// clip (D5 D5 D5 D5) or address that a table of pointers in the
// cartridge (or BaseROM) points at, whichever comes first. Clips lie end
// to end, and while speech is not decoded a clip taken short only makes
// the game go on a little early, where one taken long holds it up.
func (m *Machine) speechLength(start uint32) uint32 {
	most := uint32(60000)
	if t := m.tableTargets(start); t != nil {
		i := sort.Search(len(t), func(i int) bool { return t[i] > start })
		if i < len(t) && t[i]-start < most {
			most = t[i] - start
		}
	}
	for a := start + 4; a < start+most; a += 2 {
		t, k := m.Read16(a), m.Read16(a+2)
		if t == 0xD5D5 && k == 0xD5D5 {
			return a - start
		}
		if t <= 1 && k <= 0xFFF && k&1 != 0 && k&(k-1) != 0 {
			return a - start
		}
	}
	return most
}

// tableTargets lists (sorted) the addresses in the image holding a that
// tables in that image point at: words that hold an address in the image
// next to another such word. It is worked out once per image.
func (m *Machine) tableTargets(a uint32) []uint32 {
	var img []byte
	var base uint32
	var cache *[]uint32
	switch {
	case a >= cartBase && a-cartBase < uint32(len(m.Cart)):
		img, base, cache = m.Cart, cartBase, &m.cartTargets
	case a >= biosBase && a-biosBase < uint32(len(m.BIOS)):
		img, base, cache = m.BIOS, biosBase, &m.biosTargets
	default:
		return nil
	}
	if *cache != nil {
		return *cache
	}
	in := func(o int) (uint32, bool) {
		if o < 0 || o+4 > len(img) {
			return 0, false
		}
		v := binary.LittleEndian.Uint32(img[o:])
		return v, v >= base && v-base < uint32(len(img))
	}
	seen := map[uint32]bool{}
	for o := 0; o+4 <= len(img); o += 4 {
		v, ok := in(o)
		if !ok {
			continue
		}
		if _, p := in(o - 4); !p {
			if _, n := in(o + 4); !n {
				continue
			}
		}
		seen[v] = true
	}
	t := make([]uint32, 0, len(seen))
	for v := range seen {
		t = append(t, v)
	}
	sort.Slice(t, func(i, j int) bool { return t[i] < t[j] })
	*cache = t
	return t
}

func (m *Machine) endVoice(n int) {
	m.snd.v[n].on = false
	m.reportEnd(n)
}

// reportEnd clears voice n's playing bit and raises the voice interrupt.
func (m *Machine) reportEnd(n int) {
	*m.reg(sndStatus) &^= 1 << n
	*m.reg(blk80) |= 1 << 16
	m.CPU.Raise(sndDoneIRQ, true)
}

func (m *Machine) planSound() {
	m.snd.next = m.snd.cmdAt
	for _, v := range m.snd.v {
		if v.on && v.endAt != 0 && (m.snd.next == 0 || v.endAt < m.snd.next) {
			m.snd.next = v.endAt
		}
	}
}

func (m *Machine) updateSound() {
	now := m.CPU.Cycles
	m.mixTo(now)
	if m.snd.cmdAt != 0 && now >= m.snd.cmdAt {
		m.snd.cmdAt = 0
		*m.reg(sndStatus) &^= 0x300
		*m.reg(blk80) |= 1 << 18
		m.CPU.Raise(sndCmdIRQ, true)
	}
	for n, v := range m.snd.v {
		if v.on && v.endAt != 0 && now >= v.endAt {
			if v.looping && !v.timed {
				// a looping note goes on sounding until it is
				// stopped, but reports the end of its first pass
				m.snd.v[n].endAt = 0
				m.reportEnd(n)
				continue
			}
			m.endVoice(n)
		}
	}
	m.planSound()
}

// mixTo mixes the voices' sound up to cycle c.
func (m *Machine) mixTo(c uint64) {
	const cyclesPerSample = CPUHz / SampleRate
	if m.snd.mixedAt == 0 || c < m.snd.mixedAt {
		m.snd.mixedAt = c
		return
	}
	n := int((c - m.snd.mixedAt) / cyclesPerSample)
	if n <= 0 {
		return
	}
	m.snd.mixedAt += uint64(n) * cyclesPerSample
	if len(m.snd.out) > SampleRate*4 { // nobody is taking it
		m.snd.out = m.snd.out[:0]
	}
	var volL, volR [8]int32
	for i := range m.snd.v {
		volL[i] = int32(*m.reg(0x0180413C + 4*uint32(i)) & 0x7FFF)
		volR[i] = int32(*m.reg(0x018041A4 + 4*uint32(i)) & 0x7FFF)
	}
	var b [4]byte
	for s := 0; s < n; s++ {
		var l, r int32
		for i := range m.snd.v {
			v := &m.snd.v[i]
			if !v.on {
				continue
			}
			if v.celp {
				i8k := int(v.pos >> 16)
				if i8k < len(v.pcm) {
					// between the 8 kHz samples, a straight line
					x := int32(v.pcm[i8k])
					if i8k+1 < len(v.pcm) {
						x += int32(int64(int32(v.pcm[i8k+1])-x) * int64(v.pos&0xFFFF) >> 16)
					}
					x *= speechGain
					l += x * volL[i] >> 15
					r += x * volR[i] >> 15
					v.pos += v.step
				}
				continue
			}
			a := uint32(v.pos >> 16)
			if a >= v.end {
				if !v.looping {
					continue
				}
				v.pos = uint64(v.loop)<<16 | v.pos&0xFFFF
				a = v.loop
			}
			x := alaw[m.Read8(a)]
			// between samples, a straight line to the next (the loop
			// start after the end)
			if f := int64(v.pos & 0xFFFF); f != 0 {
				nx := a + 1
				if nx >= v.end && v.looping {
					nx = v.loop
				}
				if nx < v.end || v.looping {
					x += int32(int64(alaw[m.Read8(nx)]-x) * f >> 16)
				}
			}
			l += x * volL[i] >> 15
			r += x * volR[i] >> 15
			v.pos += v.step
		}
		binary.LittleEndian.PutUint16(b[:], uint16(clamp16(l)))
		binary.LittleEndian.PutUint16(b[2:], uint16(clamp16(r)))
		m.snd.out = append(m.snd.out, b[:]...)
	}
}

func clamp16(x int32) int16 {
	return int16(max(-32768, min(32767, x)))
}

// TakeAudio gives the sound made since the last call (SampleRate,
// 16-bit stereo, little-endian).
func (m *Machine) TakeAudio() []byte {
	m.mixTo(m.CPU.Cycles)
	out := m.snd.out
	m.snd.out = nil
	return out
}

// alaw decodes G.711 A-law.
var alaw = func() (t [256]int32) {
	for i := range t {
		a := i ^ 0x55
		mant := int32(a & 0x0F)
		exp := (a >> 4) & 7
		var s int32
		if exp == 0 {
			s = mant<<4 + 8
		} else {
			s = (mant<<4 + 0x108) << (exp - 1)
		}
		if a&0x80 == 0 {
			s = -s
		}
		t[i] = s
	}
	return
}()
