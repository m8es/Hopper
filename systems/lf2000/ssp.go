package lf2000

// SSP/SPI controller. Nothing answers on the bus yet (LCD panel setup is
// write-only), so reads shift in zeros.
type ssp struct {
	regs [0x80]uint16
	rx   []uint16
}

func (s *ssp) read(off uint32) uint32 {
	switch off &^ 1 {
	case 4:
		if len(s.rx) > 0 {
			v := s.rx[0]
			s.rx = s.rx[1:]
			return uint32(v)
		}
		return 0
	case 6:
		v := uint32(1<<2 | 1<<8)
		if len(s.rx) == 0 {
			v |= 1
		}
		if len(s.rx) >= 8 {
			v |= 2
		}
		return v
	}
	if off&2 != 0 && off >= 0x40 {
		return uint32(s.regs[(off&^3)/2+1])
	}
	if off >= 0x40 {
		return uint32(s.regs[off/2]) | uint32(s.regs[off/2+1])<<16
	}
	return uint32(s.regs[off/2])
}

func (s *ssp) write(off, v uint32, size int) {
	switch off &^ 1 {
	case 4:
		if len(s.rx) < 8 {
			s.rx = append(s.rx, 0)
		}
		return
	case 6:
		return
	}
	s.regs[off/2] = uint16(v)
	if size == 4 {
		s.regs[off/2+1] = uint16(v >> 16)
	}
}
