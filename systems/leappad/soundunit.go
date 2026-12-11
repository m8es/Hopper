package leappad

// The LeapPad's sound unit on its own, for consoles built on the same chip
// (the iQuest): the other console runs its own processor and hands this
// machine the unit's commands and parameter block. Its CPU never runs.

// NewSoundUnit makes a sound unit that reads base (the console's ROM, at
// address 0) and cart (the cartridge, at bank 0x280, as on the LeapPad). The
// speech codebook comes from base when it has one.
func NewSoundUnit(base, cart []byte) *Machine {
	m := &Machine{Cart: cart, Geom: DefaultGeom, sinceX: 1 << 20, EE: newEEPROM(2048)}
	if len(base) > 0 {
		n := 1
		for n < len(base) {
			n <<= 1
		}
		b := base
		if n != len(base) { // a power of two, so the chip select mirrors it
			b = make([]byte, n)
			copy(b, base)
			for i := len(base); i < n; i++ {
				b[i] = 0xFF
			}
		}
		m.Base, m.realBase = b, true
		if len(base) >= CodebookOffset+CodebookSize && ValidCodebook(base[CodebookOffset:]) {
			m.Codebook = append([]byte(nil), base[CodebookOffset:CodebookOffset+CodebookSize]...)
		}
	}
	return m
}

// SoundCommand gives the unit a command (what the processor writes to FC1C)
// with its parameter block, regs being XRAM F400-F4FF as the processor left it.
func (m *Machine) SoundCommand(v byte, regs []byte) {
	copy(m.XRAM[0xF400:0xF500], regs)
	m.writeReg(0x1C, v)
	m.Cmds = m.Cmds[:0]
	m.ackAt = 0
}

// SoundRun runs the unit for cycles machine cycles at CPUHz, regs being the
// parameter block now (the processor rewrites volumes while voices play).
func (m *Machine) SoundRun(cycles int, regs []byte) {
	copy(m.XRAM[0xF400:0xF500], regs)
	m.soundTick(cycles)
}

// SoundActive is FC1E: one bit per channel still playing.
func (m *Machine) SoundActive() byte { return m.soundActive() }

// SetMute silences the unit (it keeps time).
func (m *Machine) SetMute(on bool) { m.snd.Mute = on }
