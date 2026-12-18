package snes

// The OBC1 (Itchy & Scratchy) is 8 KB of battery RAM at $6000-$7FFF in
// banks $00-$3F and $80-$BF that also helps build the PPU's OAM: $7FF0-
// $7FF3 are the four bytes of the object chosen at $7FF6 in a table at
// $1C00 (or $1800 when bit 0 of $7FF5 is set), and $7FF4 its two bits in
// the high table that follows. The RAM is Machine.SRAM.

func (m *Machine) obcTable() uint16 {
	if m.SRAM[0x1FF5]&1 != 0 {
		return 0x1800
	}
	return 0x1C00
}

func (m *Machine) obcRead(a uint16) byte {
	a &= 0x1FFF
	base, i := m.obcTable(), uint16(m.SRAM[0x1FF6]&0x7F)
	switch a {
	case 0x1FF0, 0x1FF1, 0x1FF2, 0x1FF3:
		return m.SRAM[base+i*4+a-0x1FF0]
	case 0x1FF4:
		return m.SRAM[base+0x200+i/4]
	}
	return m.SRAM[a]
}

func (m *Machine) obcWrite(a uint16, v byte) {
	a &= 0x1FFF
	base, i := m.obcTable(), uint16(m.SRAM[0x1FF6]&0x7F)
	m.SRAMDirty = true
	switch a {
	case 0x1FF0, 0x1FF1, 0x1FF2, 0x1FF3:
		m.SRAM[base+i*4+a-0x1FF0] = v
	case 0x1FF4:
		p := base + 0x200 + i/4
		sh := (i & 3) * 2
		m.SRAM[p] = m.SRAM[p]&^(3<<sh) | (v&3)<<sh
	default:
		m.SRAM[a] = v
	}
}
