package gba

import "encoding/binary"

var le = binary.LittleEndian

// How long memory takes: the first access of a run (N) and those that follow
// on (S). The cartridge's times are set by WAITCNT, and while the processor
// is busy elsewhere the cartridge's next instructions are read ahead.

func (m *Machine) idle(n int) {
	m.Clock += uint64(n)
	if m.WaitCnt&0x4000 == 0 {
		m.Seq = false // without reading ahead, the cartridge has to start over
	}
}

func (m *Machine) setWaits() {
	for i := range m.cost16 {
		m.cost16[i], m.cost16s[i], m.cost32[i], m.cost32s[i] = 1, 1, 1, 1
	}
	m.cost16[2], m.cost16s[2], m.cost32[2], m.cost32s[2] = 3, 3, 6, 6
	for _, i := range [2]int{5, 6} {
		m.cost32[i], m.cost32s[i] = 2, 2
	}
	w := m.WaitCnt
	first := [4]uint64{5, 4, 3, 9}
	for i := 0; i < 3; i++ {
		n := first[w>>(2+3*i)&3]
		s := [3][2]uint64{{3, 2}, {5, 2}, {9, 2}}[i][w>>(4+3*i)&1]
		for r := 8 + 2*i; r < 10+2*i; r++ {
			m.cost16[r], m.cost16s[r], m.cost32[r], m.cost32s[r] = n, s, n+s, 2*s
		}
	}
	n := first[w&3]
	for r := 14; r < 16; r++ {
		m.cost16[r], m.cost16s[r], m.cost32[r], m.cost32s[r] = n, n, n, n
	}
}

// takes lets the time of a data access pass.
func (m *Machine) takes(a uint32, first, next *[16]uint64, follows bool) {
	r := a >> 24
	if r > 15 {
		m.Clock++
		return
	}
	if r >= 8 {
		if m.PfOn {
			m.PfOn = false
			if s := m.cost16s[m.PfAddr>>24&15]; m.Clock < m.PfReady && m.PfReady-m.Clock == 1 || m.Clock >= m.PfReady && m.Clock-m.PfReady < 7*s && (m.Clock-m.PfReady)%s == s-1 {
				m.Clock++ // a halfword that has almost arrived is waited for
			}
		}
		if follows && a&0x1FFFF != 0 {
			m.Clock += next[r]
		} else {
			m.Clock += first[r]
		}
		m.Seq = false
		return
	}
	m.Clock += first[r]
	if m.WaitCnt&0x4000 == 0 {
		m.Seq = false
	}
}

// romFetch is the time of reading an instruction of n halfwords from the
// cartridge.
func (m *Machine) romFetch(a uint32, n uint64) {
	r := a >> 24
	s := m.cost16s[r]
	if m.PfOn && a == m.PfAddr {
		m.PfReady += (n - 1) * s
		if m.Clock+1 > m.PfReady {
			m.Clock++
		} else {
			m.Clock = m.PfReady
		}
		// the next is on its way, unless the eight that can be kept were full
		m.PfReady += s
		if full := m.PfReady + (8-n)*s; full < m.Clock+s {
			m.PfReady = m.Clock - (8-n)*s + s
		}
		m.PfAddr = a + uint32(n)*2
		return
	}
	first := m.cost16[r]
	if m.Seq && a&0x1FFFF != 0 {
		first = s
	}
	m.Clock += first + (n-1)*s
	m.Seq = true
	m.PfOn = m.WaitCnt&0x4000 != 0
	m.PfAddr = a + uint32(n)*2
	m.PfReady = m.Clock + s
}

func (m *Machine) fetch16(a uint32) uint32 {
	switch a >> 24 {
	case 3:
		m.Clock++
		return uint32(le.Uint16(m.IWRAM[a&0x7FFE:]))
	case 2:
		m.Clock += 3
		return uint32(le.Uint16(m.EWRAM[a&0x3FFFE:]))
	case 8, 9, 10, 11, 12, 13:
		m.romFetch(a, 1)
		return m.romHalf(a)
	case 0:
		m.Clock++
		if a < 0x4000 {
			m.Latch = le.Uint32(m.bios[a&0x3FFC:])
			return m.Latch >> (a & 2 * 8) & 0xFFFF
		}
	}
	m.takes(a, &m.cost16, &m.cost16s, false)
	return uint32(m.half(a &^ 1))
}

func (m *Machine) fetch32(a uint32) uint32 {
	switch a >> 24 {
	case 3:
		m.Clock++
		return le.Uint32(m.IWRAM[a&0x7FFC:])
	case 2:
		m.Clock += 6
		return le.Uint32(m.EWRAM[a&0x3FFFC:])
	case 8, 9, 10, 11, 12, 13:
		m.romFetch(a, 2)
		return m.romWord(a)
	case 0:
		m.Clock++
		if a < 0x4000 {
			m.Latch = le.Uint32(m.bios[a&0x3FFC:])
			return m.Latch
		}
	}
	m.takes(a, &m.cost32, &m.cost32s, false)
	return m.word(a &^ 3)
}

func (m *Machine) read8(a uint32) byte {
	m.takes(a, &m.cost16, &m.cost16s, false)
	return m.byteAt(a)
}

func (m *Machine) read16(a uint32) uint16 {
	m.takes(a, &m.cost16, &m.cost16s, false)
	if a>>25 == 7 {
		return uint16(m.pakRead(a)) * 0x101
	}
	return m.half(a &^ 1)
}

func (m *Machine) read32(a uint32) uint32 {
	m.takes(a, &m.cost32, &m.cost32s, false)
	if a>>25 == 7 {
		return uint32(m.pakRead(a)) * 0x01010101
	}
	return m.word(a &^ 3)
}

func (m *Machine) readBlock(a uint32, first bool) uint32 {
	m.takes(a, &m.cost32, &m.cost32s, !first)
	return m.word(a &^ 3)
}

func (m *Machine) write8(a uint32, v byte) {
	m.takes(a, &m.cost16, &m.cost16s, false)
	m.Seq = false
	m.poke8(a, v)
}

func (m *Machine) write16(a uint32, v uint16) {
	m.takes(a, &m.cost16, &m.cost16s, false)
	m.Seq = false
	if a>>25 == 7 {
		m.pakWrite(a, byte(v>>(a&1*8)))
		return
	}
	m.poke16(a&^1, v)
}

func (m *Machine) write32(a, v uint32) {
	m.takes(a, &m.cost32, &m.cost32s, false)
	m.Seq = false
	if a>>25 == 7 {
		m.pakWrite(a, byte(v>>(a&3*8)))
		return
	}
	m.poke32(a&^3, v)
}

func (m *Machine) writeBlock(a, v uint32, first bool) {
	m.takes(a, &m.cost32, &m.cost32s, !first)
	m.Seq = false
	m.poke32(a&^3, v)
}

// vramAt is where an address is in the video memory, whose last 32K are
// there twice.
func vramAt(a uint32) uint32 {
	a &= 0x1FFFF
	if a >= 0x18000 {
		a -= 0x8000
	}
	return a
}

// nobody is what is read where there is nothing: what was last on the bus.
func (m *Machine) nobody(a uint32) uint32 {
	if m.InDMA {
		return m.BusValue
	}
	if !m.T {
		return m.Pipe[1]
	}
	v := m.Pipe[1] & 0xFFFF
	switch m.R[15] >> 24 {
	case 0, 7:
		if m.R[15]&2 != 0 {
			return v<<16 | m.Pipe[0]&0xFFFF
		}
		return v | m.Pipe[0]<<16
	case 3:
		if m.R[15]&2 != 0 {
			return v<<16 | m.Pipe[0]&0xFFFF
		}
		return m.Pipe[0]<<16 | v
	}
	return v | v<<16
}

func (m *Machine) biosWord(a uint32) uint32 {
	if a >= 0x4000 {
		return m.nobody(a)
	}
	if m.R[15] < 0x4000 && !m.InDMA {
		return le.Uint32(m.bios[a&^3:])
	}
	return m.Latch // it can only be read from inside
}

func (m *Machine) word(a uint32) uint32 {
	switch a >> 24 {
	case 0:
		return m.biosWord(a)
	case 2:
		return le.Uint32(m.EWRAM[a&0x3FFFC:])
	case 3:
		return le.Uint32(m.IWRAM[a&0x7FFC:])
	case 4:
		return uint32(m.readIO(a)) | uint32(m.readIO(a+2))<<16
	case 5:
		return le.Uint32(m.PAL[a&0x3FC:])
	case 6:
		return le.Uint32(m.VRAM[vramAt(a):])
	case 7:
		return le.Uint32(m.OAM[a&0x3FC:])
	case 8, 9, 10, 11, 12:
		return m.romWord(a)
	case 13:
		if m.eepromAt(a) {
			return uint32(m.half(a)) | uint32(m.half(a+2))<<16
		}
		return m.romWord(a)
	case 14, 15:
		return uint32(m.pakRead(a)) * 0x01010101
	}
	return m.nobody(a)
}

func (m *Machine) half(a uint32) uint16 {
	switch a >> 24 {
	case 2:
		return le.Uint16(m.EWRAM[a&0x3FFFE:])
	case 3:
		return le.Uint16(m.IWRAM[a&0x7FFE:])
	case 4:
		return m.readIO(a)
	case 5:
		return le.Uint16(m.PAL[a&0x3FE:])
	case 6:
		return le.Uint16(m.VRAM[vramAt(a):])
	case 7:
		return le.Uint16(m.OAM[a&0x3FE:])
	case 8, 9, 10, 11, 12:
		return uint16(m.romHalf(a))
	case 13:
		if m.eepromAt(a) {
			return m.eepromGet()
		}
		return uint16(m.romHalf(a))
	case 14, 15:
		return uint16(m.pakRead(a)) * 0x101
	}
	return uint16(m.word(a&^3) >> (a & 2 * 8))
}

func (m *Machine) byteAt(a uint32) byte {
	switch a >> 24 {
	case 2:
		return m.EWRAM[a&0x3FFFF]
	case 3:
		return m.IWRAM[a&0x7FFF]
	case 14, 15:
		return m.pakRead(a)
	}
	return byte(m.half(a&^1) >> (a & 1 * 8))
}

func (m *Machine) poke32(a, v uint32) {
	m.stirs++
	switch a >> 24 {
	case 2:
		le.PutUint32(m.EWRAM[a&0x3FFFC:], v)
	case 3:
		le.PutUint32(m.IWRAM[a&0x7FFC:], v)
	case 4:
		if a&0xFFFFFF == 0xA0 || a&0xFFFFFF == 0xA4 {
			m.fifoPut(int(a>>2&1), v)
			return
		}
		m.writeIO(a, uint16(v))
		m.writeIO(a+2, uint16(v>>16))
	case 5:
		le.PutUint32(m.PAL[a&0x3FC:], v)
	case 6:
		le.PutUint32(m.VRAM[vramAt(a):], v)
	case 7:
		le.PutUint32(m.OAM[a&0x3FC:], v)
	case 14, 15:
		m.pakWrite(a, byte(v))
	default:
		m.poke16(a, uint16(v))
		m.poke16(a+2, uint16(v>>16))
	}
}

func (m *Machine) poke16(a uint32, v uint16) {
	m.stirs++
	switch a >> 24 {
	case 2:
		le.PutUint16(m.EWRAM[a&0x3FFFE:], v)
	case 3:
		le.PutUint16(m.IWRAM[a&0x7FFE:], v)
	case 4:
		m.writeIO(a, v)
	case 5:
		le.PutUint16(m.PAL[a&0x3FE:], v)
	case 6:
		le.PutUint16(m.VRAM[vramAt(a):], v)
	case 7:
		le.PutUint16(m.OAM[a&0x3FE:], v)
	case 8:
		m.gpioWrite(a&0x1FFFFFF, v)
	case 13:
		if m.eepromAt(a) {
			m.eepromSend(v)
		}
	case 14, 15:
		m.pakWrite(a, byte(v))
	}
}

func (m *Machine) poke8(a uint32, v byte) {
	m.stirs++
	switch a >> 24 {
	case 2:
		m.EWRAM[a&0x3FFFF] = v
	case 3:
		m.IWRAM[a&0x7FFF] = v
	case 4:
		m.writeIO8(a, v)
	case 5: // the video memories take only halfwords, so it lands twice
		le.PutUint16(m.PAL[a&0x3FE:], uint16(v)*0x101)
	case 6:
		at := vramAt(a)
		edge := uint32(0x10000)
		if m.IO[0]&7 >= 3 {
			edge = 0x14000
		}
		if at < edge {
			le.PutUint16(m.VRAM[at&^1:], uint16(v)*0x101)
		}
	case 14, 15:
		m.pakWrite(a, v)
	}
}

// Peek reads a byte as the processor would, taking no time and changing
// nothing.
func (m *Machine) Peek(a uint32) byte {
	switch a >> 24 {
	case 0:
		return 0
	case 5:
		return m.PAL[a&0x3FF]
	case 6:
		return m.VRAM[vramAt(a)]
	case 7:
		return m.OAM[a&0x3FF]
	case 2, 3:
		return m.byteAt(a)
	case 8, 9, 10, 11, 12, 13:
		if n := a & 0x1FFFFFF; int(n) < len(m.Cart.ROM) {
			return m.Cart.ROM[n]
		}
	}
	return 0
}
