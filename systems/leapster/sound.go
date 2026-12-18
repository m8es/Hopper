package leapster

import "encoding/binary"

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
//	0x01804184+4n       voices 0-4: pitch (0x400 plays at 8 kHz)
//	0x0180415C+4n       voices 0-4: the note's length (taken to be in
//	                    8 kHz samples)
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
		if m.snd.v[n].on {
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
		pitch := uint64(r(0x01804184 + 4*uint32(n)))
		v.step = pitch * 8000 << 16 / 0x400 / SampleRate
		// the note's length, in 8 kHz samples (taken to be: notes the
		// music leaves running end by themselves)
		if d := uint64(r(0x0180415C + 4*uint32(n))); d != 0 {
			v.endAt = m.CPU.Cycles + d*CPUHz/8000
		}
	} else {
		v.end = r(0x01804104+8*uint32(n))<<16 | r(0x01804108+8*uint32(n))
		v.step = 8000 << 16 / SampleRate
		if t := m.Read16(start); t <= 1 { // coded speech
			v.celp = true
			v.end = start
			v.endAt = m.CPU.Cycles + uint64(m.speechLength(start))*CPUHz/1000
		}
	}
	if v.end <= start && !v.celp {
		v.end = start + 1
	}
	if !v.looping && !v.celp {
		samples := uint64(v.end-start) << 16 / max(v.step, 1)
		if at := m.CPU.Cycles + samples*(CPUHz/SampleRate); v.endAt == 0 || at < v.endAt {
			v.endAt = at
		}
	}
	m.snd.v[n] = v
	*m.reg(sndStatus) |= 1 << n
}

// speechLength guesses a coded speech clip's length in bytes (at 8 kbps,
// one byte is a millisecond). A clip starts with a type (0 or 1) and a
// 12-bit mask of the bands it codes (always odd, at least two bits); the
// clip is taken to run to the next such header or A-law clip (D5 D5 D5 D5)
// in the cartridge, which is right for three clips in four and short for
// the rest.
func (m *Machine) speechLength(start uint32) uint32 {
	for a := start + 4; a < start+60000; a += 2 {
		t, k := m.Read16(a), m.Read16(a+2)
		if t == 0xD5D5 && k == 0xD5D5 {
			return a - start
		}
		if t <= 1 && k <= 0xFFF && k&1 != 0 && k&(k-1) != 0 {
			return a - start
		}
	}
	return 60000
}

func (m *Machine) endVoice(n int) {
	m.snd.v[n].on = false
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
			if !v.on || v.celp {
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
