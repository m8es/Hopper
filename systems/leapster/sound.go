package leapster

import (
	"encoding/binary"
	"leapemu/systems/leappad"
	"sort"
)

// The sound processor has 8 voices, driven through a command byte at
// 0x01802070; it reports in a halfword at 0x01802078: the low byte has a
// bit for each voice still playing (voices 1-7 are bits 0-6 and voice 0
// is bit 7, by the BaseROM's table at 0x4008F748), bits 8-9 are set while
// a command is being taken. It answers a command with interrupt 29 (bit 18 of the
// pending register) and the end of a voice with interrupt 21 (bit 16).
//
// Commands, by what the BaseROM's music uses them for:
//
//	0x80|n  start voice n
//	0x40|n  stop it at once (before its voice is given to another note)
//	0x10|n  let the note go: it fades and ends
//	0x20|n  hold it: silent and not playing, until
//	0x08|n  it goes on from there
//
// Others are taken without effect here.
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
//	0x01804184+4n       how fast the sound fades when let go (0x7FFF: at
//	                    once), a figure of the instrument, not of the
//	                    note; the music writes the same to 0x01804170+4n.
//	                    Its unit is a guess: that much of the level each ms
//	0x018041E8+4n       the volume to go on with after a hold
//
// The music works a note's pitch out from its frequency and a figure in
// each instrument record (0x8000 over the sample's own pitch when played
// at 8 kHz). A note loops from its loop point (the BaseROM's instrument
// records all give one; one-shot sounds loop over their last byte) until
// it is let go or stopped. When a voice is needed again the music stops it
// and waits for its playing bit to clear: with the bits in another order
// it waited on some other voice, and every game stood still for a moment.
//
// Voices 0-4 play the BaseROM's instruments for the music (8-bit A-law,
// looping from the loop address); voices 5-7 play sound effects and
// speech. Sound effects are A-law at 8 kHz; speech is coded at 8 kbps
// (a sub-band or CELP coder: it starts with a type, 0 or 1, and a mask
// of bands), which is not decoded yet: it is timed but silent.
const (
	sndCmd      = 0x01802070
	sndStatus   = 0x01802078
	volumeRight = 0x018041A4
	volumeKept  = 0x018041E8
	fadeRate    = 0x01804184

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
	held      bool   // stopped for a while: silent, not reported playing
	left      uint64 // cycles from there to endAt
	level     uint32 // how loud it is while fading, against fullLevel
	fade      uint32 // how much the level falls each output sample (0: not fading)
	clip      uint32 // speech: where its stream starts
	pcm       []int16
}

// fullLevel is the level of a voice that isn't fading: the fade register's
// 0x8000, by the output samples in a millisecond.
const fullLevel = 0x8000 * SampleRate / 1000

// playing is voice n's bit in the status register.
func playing(n int) uint32 { return 1 << ((n + 7) & 7) }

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
	case cmd&0xF0 == 0x40:
		if m.snd.v[n].on {
			m.endVoice(n)
		}
	case cmd&0xF0 == 0x10:
		m.releaseVoice(n)
	case cmd&0xF0 == 0x20:
		if v := &m.snd.v[n]; v.on && !v.held {
			v.held = true
			if v.endAt != 0 {
				v.left, v.endAt = v.endAt-min(now, v.endAt), 0
			}
			*m.reg(volumeKept + 4*uint32(n)) = *m.reg(volumeRight + 4*uint32(n))
			m.reportEnd(n)
		}
	case cmd&0xF8 == 0x08:
		if v := &m.snd.v[n]; v.on && v.held {
			v.held = false
			if v.left != 0 {
				v.endAt, v.left = now+v.left, 0
			}
			*m.reg(sndStatus) |= playing(n)
		}
	}
	m.planSound()
}

// releaseVoice lets voice n's note go: it fades, then ends.
func (m *Machine) releaseVoice(n int) {
	v := &m.snd.v[n]
	if !v.on || v.fade != 0 {
		return
	}
	rate := *m.reg(fadeRate + 4*uint32(n)) & 0xFFFF
	if rate == 0 || rate >= 0x7FFF {
		m.endVoice(n)
		return
	}
	v.level, v.fade = fullLevel, rate
	at := m.CPU.Cycles + uint64(fullLevel/rate+1)*(CPUHz/SampleRate)
	if v.endAt == 0 || at < v.endAt {
		v.endAt = at
	}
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
	if !v.celp && !v.looping { // it ends with its sample
		samples := uint64(v.end-start) << 16 / max(v.step, 1)
		v.endAt = m.CPU.Cycles + samples*(CPUHz/SampleRate)
	}
	m.snd.v[n] = v
	*m.reg(sndStatus) |= playing(n)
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
	*m.reg(sndStatus) &^= playing(n)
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
		volR[i] = int32(*m.reg(volumeRight + 4*uint32(i)) & 0x7FFF)
	}
	var b [4]byte
	for s := 0; s < n; s++ {
		var l, r int32
		for i := range m.snd.v {
			v := &m.snd.v[i]
			if !v.on || v.held {
				continue
			}
			vl, vr := volL[i], volR[i]
			if v.fade != 0 {
				vl = int32(uint64(vl) * uint64(v.level) / fullLevel)
				vr = int32(uint64(vr) * uint64(v.level) / fullLevel)
				v.level -= min(v.fade, v.level)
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
					l += x * vl >> 15
					r += x * vr >> 15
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
			l += x * vl >> 15
			r += x * vr >> 15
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
