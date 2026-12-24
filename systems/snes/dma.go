package snes

// B-bus address offsets for each transfer pattern
var dmaPattern = [8][]byte{
	{0}, {0, 1}, {0, 0}, {0, 0, 1, 1}, {0, 1, 2, 3}, {0, 1, 0, 1}, {0, 0}, {0, 0, 1, 1},
}

func (m *Machine) dmaRead(off uint16) byte {
	d := &m.dma[off>>4&7]
	switch off & 0xF {
	case 0:
		return d.Ctrl
	case 1:
		return d.BAddr
	case 2:
		return byte(d.A1T)
	case 3:
		return byte(d.A1T >> 8)
	case 4:
		return d.A1B
	case 5:
		return byte(d.DAS)
	case 6:
		return byte(d.DAS >> 8)
	case 7:
		return d.DASB
	case 8:
		return byte(d.A2A)
	case 9:
		return byte(d.A2A >> 8)
	case 0xA:
		return d.NLTR
	}
	return d.Unused
}

func (m *Machine) dmaWrite(off uint16, v byte) {
	d := &m.dma[off>>4&7]
	switch off & 0xF {
	case 0:
		d.Ctrl = v
	case 1:
		d.BAddr = v
	case 2:
		d.A1T = d.A1T&0xFF00 | uint16(v)
	case 3:
		d.A1T = d.A1T&0x00FF | uint16(v)<<8
	case 4:
		d.A1B = v
	case 5:
		d.DAS = d.DAS&0xFF00 | uint16(v)
	case 6:
		d.DAS = d.DAS&0x00FF | uint16(v)<<8
	case 7:
		d.DASB = v
	case 8:
		d.A2A = d.A2A&0xFF00 | uint16(v)
	case 9:
		d.A2A = d.A2A&0x00FF | uint16(v)<<8
	case 0xA:
		d.NLTR = v
	default:
		d.Unused = v
	}
}

// busRead reads the A bus for DMA (no CPU timing).
func (m *Machine) busRead(bank byte, off uint16) byte {
	if bank&0x40 == 0 && off >= 0x2100 && off < 0x2200 {
		return 0 // the B bus is not reachable through the A bus
	}
	v, ok := m.read(bank, off)
	if !ok {
		return m.mdr
	}
	return v
}

func (m *Machine) busWrite(bank byte, off uint16, v byte) {
	if bank&0x40 == 0 && off >= 0x2100 && off < 0x2200 {
		return
	}
	m.write(bank, off, v)
}

// transfer moves one byte between the A bus and B-bus register b.
func (m *Machine) transfer(toB bool, bank byte, a uint16, b byte) {
	if toB {
		m.writeB(b, m.busRead(bank, a))
	} else {
		v, ok := m.readB(b)
		if !ok {
			v = m.mdr
		}
		m.busWrite(bank, a, v)
	}
	m.clock += 8
}

// runDMA runs the general-purpose DMA on the channels in mask.
func (m *Machine) runDMA(mask byte) {
	m.clock += 8
	for i := 0; i < 8; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		d := &m.dma[i]
		m.clock += 8
		pat := dmaPattern[d.Ctrl&7]
		n := int(d.DAS)
		if n == 0 {
			n = 0x10000
		}
		toB := d.Ctrl&0x80 == 0
		for k := 0; k < n; k++ {
			m.transfer(toB, d.A1B, d.A1T, d.BAddr+pat[k%len(pat)])
			switch d.Ctrl >> 3 & 3 {
			case 0:
				d.A1T++
			case 2:
				d.A1T--
			}
		}
		d.DAS = 0
	}
}

// hdmaInit starts the enabled HDMA channels at the top of a frame. The
// others can still be enabled further down, by a game that has set their
// table address and line counter itself (the floor of Aladdin's last fight).
func (m *Machine) hdmaInit() {
	for i := 0; i < 8; i++ {
		d := &m.dma[i]
		d.hdmaDone, d.hdmaDo = false, false
		if m.hdmaen&(1<<i) == 0 {
			continue
		}
		d.A2A = d.A1T
		m.hdmaLoad(d)
	}
}

// hdmaLoad reads a table entry's line count (and indirect address).
func (m *Machine) hdmaLoad(d *DMAChannel) {
	d.NLTR = m.busRead(d.A1B, d.A2A)
	d.A2A++
	if d.NLTR == 0 {
		d.hdmaDone = true
		return
	}
	if d.Ctrl&0x40 != 0 {
		lo := m.busRead(d.A1B, d.A2A)
		hi := m.busRead(d.A1B, d.A2A+1)
		d.DAS = uint16(lo) | uint16(hi)<<8
		d.A2A += 2
	}
	d.hdmaDo = true
	m.clock += 8
}

// hdmaLine runs the HDMA transfers in a line's horizontal blank.
func (m *Machine) hdmaLine() {
	for i := 0; i < 8; i++ {
		d := &m.dma[i]
		if m.hdmaen&(1<<i) == 0 || d.hdmaDone {
			continue
		}
		if d.hdmaDo {
			pat := dmaPattern[d.Ctrl&7]
			toB := d.Ctrl&0x80 == 0
			for _, o := range pat {
				if d.Ctrl&0x40 != 0 {
					m.transfer(toB, d.DASB, d.DAS, d.BAddr+o)
					d.DAS++
				} else {
					m.transfer(toB, d.A1B, d.A2A, d.BAddr+o)
					d.A2A++
				}
			}
		}
		d.NLTR--
		d.hdmaDo = d.NLTR&0x80 != 0
		if d.NLTR&0x7F == 0 {
			m.hdmaLoad(d)
		}
	}
}
