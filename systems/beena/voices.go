package beena

import "sort"

// Voices: the cartridges keep their speech as Ogg Speex streams
// ("Speex speex-1.0.4", 16 kHz), each a whole .spx file stored in the ROM.
// Hopper finds them, can copy them out (for transcribing), and notices
// which one the game is reading so a subtitle can be shown.

// Voice is one speech stream's place in the cartridge.
type Voice struct {
	Start, End uint32 // offsets in the cartridge
}

// findVoices lists the Ogg streams in a cartridge (big-endian bytes).
func findVoices(c []byte) []Voice {
	var out []Voice
	open := -1
	for i := 0; i+27 <= len(c); {
		if c[i] != 'O' || c[i+1] != 'g' || c[i+2] != 'g' || c[i+3] != 'S' || c[i+4] != 0 {
			i++
			continue
		}
		ht := c[i+5]
		ns := int(c[i+26])
		if i+27+ns > len(c) {
			break
		}
		l := 27 + ns
		for _, s := range c[i+27 : i+27+ns] {
			l += int(s)
		}
		if ht&2 != 0 {
			open = i
		}
		if ht&4 != 0 && open >= 0 {
			out = append(out, Voice{uint32(open), uint32(i + l)})
			open = -1
		}
		i += l
	}
	return out
}

// Voices lists the cartridge's speech streams.
func (m *Machine) Voices() []Voice { return m.voices }

// VoiceData is a copy of one speech stream: a complete Ogg Speex file.
func (m *Machine) VoiceData(i int) []byte {
	v := m.voices[i]
	b := make([]byte, v.End-v.Start)
	for k := range b {
		b[k] = byte(m.mem(offCart+v.Start+uint32(k), 1))
	}
	return b
}

// voiceAt is the stream holding cartridge offset o, or -1.
func (m *Machine) voiceAt(o uint32) int {
	i := sort.Search(len(m.voices), func(i int) bool { return m.voices[i].End > o })
	if i < len(m.voices) && m.voices[i].Start <= o {
		return i
	}
	return -1
}

// voicePage reports a cartridge page that holds speech: those are left to
// the bus, so the reads that play a voice can be seen.
func (m *Machine) voicePage(o uint32) bool {
	i := sort.Search(len(m.voices), func(i int) bool { return m.voices[i].End > o })
	return i < len(m.voices) && m.voices[i].Start < o+4096
}

// noteVoice records that the game read speech stream data at offset o.
func (m *Machine) noteVoice(o uint32) {
	if i := m.voiceAt(o); i >= 0 {
		v := m.voices[i]
		// reading the stream's headers alone (finding or measuring it) is
		// not playing it
		if o-v.Start < 160 {
			return
		}
		start := i != m.VoiceNow || m.Frames-m.VoiceFrame > 30
		m.VoiceNow, m.VoiceFrame = i, m.Frames
		if start && m.OnVoice != nil {
			m.OnVoice(i)
		}
	}
}

// CartVoices finds the speech streams in a cartridge dump as it is on disk
// (each 16-bit word byte-swapped): the cartridge's bytes in order, and the
// streams' places in them (a stream is be[v.Start:v.End]).
func CartVoices(cart []byte) (be []byte, voices []Voice) {
	n := len(cart) &^ 1
	be = make([]byte, n)
	for i := 0; i+1 < n; i += 2 {
		be[i], be[i+1] = cart[i+1], cart[i]
	}
	return be, findVoices(be)
}
