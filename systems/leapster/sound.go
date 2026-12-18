package leapster

// The sound processor is driven through a command byte at 0x01802070 and
// reports in a halfword at 0x01802078: the low byte has a bit for each of
// the 8 voices that is still playing, bits 8-9 are set while a command is
// being taken. It answers a command with interrupt 29 (bit 18 of the
// pending register) and the end of a voice with interrupt 21 (bit 16).
// Command 0x80|n starts voice n. The voice registers (0x018040C4 on) are
// not decoded yet, so a voice is taken to play for sndVoiceCycles.
const (
	sndCmd     = 0x01802070
	sndStatus  = 0x01802078
	sndCmdIRQ  = 29
	sndDoneIRQ = 21

	sndCmdCycles   = 2000     // time to take a command
	sndVoiceCycles = 48000000 // half a second
)

// voiceCycles is how long a voice is taken to play (a variable so tests
// can change it).
var voiceCycles uint64 = sndVoiceCycles

type sound struct {
	cmdAt   uint64    // cycle at which the pending command is taken (0: none)
	voiceAt [8]uint64 // cycle at which each playing voice ends (0: silent)
	next    uint64    // earliest of the above (0: none)
}

func (m *Machine) soundCommand(v uint32) {
	now := m.CPU.Cycles
	(*m.reg(sndStatus)) |= 0x300
	m.snd.cmdAt = now + sndCmdCycles
	if v&0x80 != 0 {
		n := v & 7
		(*m.reg(sndStatus)) |= 1 << n
		m.snd.voiceAt[n] = now + voiceCycles
	}
	m.planSound()
}

func (m *Machine) planSound() {
	m.snd.next = m.snd.cmdAt
	for _, t := range m.snd.voiceAt {
		if t != 0 && (m.snd.next == 0 || t < m.snd.next) {
			m.snd.next = t
		}
	}
}

func (m *Machine) updateSound() {
	now := m.CPU.Cycles
	if m.snd.cmdAt != 0 && now >= m.snd.cmdAt {
		m.snd.cmdAt = 0
		(*m.reg(sndStatus)) &^= 0x300
		(*m.reg(blk80)) |= 1 << 18
		m.CPU.Raise(sndCmdIRQ, true)
	}
	for n, t := range m.snd.voiceAt {
		if t != 0 && now >= t {
			m.snd.voiceAt[n] = 0
			(*m.reg(sndStatus)) &^= 1 << n
			(*m.reg(blk80)) |= 1 << 16
			m.CPU.Raise(sndDoneIRQ, true)
		}
	}
	m.planSound()
}
