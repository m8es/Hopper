package lf2000

// DesignWare-style SD/MMC host ("NX_SDHC"). The LeapPad 2 has no card slot
// populated, so this models an empty slot: commands complete with a response
// timeout.
type sdhc struct {
	m    *Machine
	irq  int
	regs map[uint32]uint32
}

func (s *sdhc) read(off uint32) uint32 {
	switch off {
	case 0x00:
		return s.regs[0] &^ 7
	case 0x2c:
		return s.regs[0x2c] &^ (1 << 31)
	case 0x40:
		return s.regs[0x44] & s.regs[0x24]
	case 0x48:
		return 1<<2 | 1<<1 // FIFO empty
	case 0x50:
		return 1 // no card
	}
	return s.regs[off]
}

func (s *sdhc) write(off, v uint32) {
	switch off {
	case 0x2c:
		s.regs[off] = v
		if v&(1<<31) != 0 && v&(1<<21) == 0 {
			s.regs[0x44] |= 1<<2 | 1<<8
		}
	case 0x44:
		s.regs[0x44] &^= v
	default:
		s.regs[off] = v
	}
	if s.irq != 0 {
		s.m.SetIRQ(s.irq, s.regs[0]&(1<<4) != 0 && s.regs[0x44]&s.regs[0x24] != 0)
	}
}
