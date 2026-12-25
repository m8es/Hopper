package gba

import "math/bits"

func (m *Machine) thumb(op uint32) {
	switch op >> 11 {
	case 0, 1, 2: // LSL, LSR, ASR by a number
		v, c := m.shiftImm(m.R[op>>3&7], op>>11, op>>6&31)
		m.R[op&7] = v
		m.nz(v)
		m.C = c
	case 3:
		a, b := m.R[op>>3&7], op>>6&7
		if op&0x400 == 0 {
			b = m.R[b]
		}
		if op&0x200 == 0 {
			m.R[op&7] = m.add(a, b)
		} else {
			m.R[op&7] = m.sub(a, b)
		}
	case 4:
		v := op & 0xFF
		m.R[op>>8&7] = v
		m.nz(v)
	case 5:
		m.sub(m.R[op>>8&7], op&0xFF)
	case 6:
		r := &m.R[op>>8&7]
		*r = m.add(*r, op&0xFF)
	case 7:
		r := &m.R[op>>8&7]
		*r = m.sub(*r, op&0xFF)
	case 8:
		if op&0x400 == 0 {
			m.thumbALU(op)
			return
		}
		rs, rd := op>>3&15, op&7|op>>4&8
		v := m.R[rs]
		switch op >> 8 & 3 {
		case 0:
			v += m.R[rd]
		case 1:
			m.sub(m.R[rd], v)
			return
		case 3:
			m.T = v&1 != 0
			m.jump(v)
			return
		}
		if rd == 15 {
			m.jump(v)
			return
		}
		m.R[rd] = v
	case 9: // LDR from near the instruction
		v := m.read32(m.R[15]&^3 + op&0xFF*4)
		m.idle(1)
		m.R[op>>8&7] = v
	case 10, 11:
		a := m.R[op>>3&7] + m.R[op>>6&7]
		rd := &m.R[op&7]
		switch op >> 9 & 7 {
		case 0:
			m.write32(a, *rd)
			return
		case 1:
			m.write16(a, uint16(*rd))
			return
		case 2:
			m.write8(a, byte(*rd))
			return
		case 3:
			*rd = uint32(int32(int8(m.read8(a))))
		case 4:
			*rd = bits.RotateLeft32(m.read32(a), -int(a&3)*8)
		case 5:
			*rd = m.loadHalf(a)
		case 6:
			*rd = uint32(m.read8(a))
		case 7:
			*rd = m.loadSigned(a)
		}
		m.idle(1)
	case 12:
		m.write32(m.R[op>>3&7]+op>>4&0x7C, m.R[op&7])
	case 13:
		a := m.R[op>>3&7] + op>>4&0x7C
		v := bits.RotateLeft32(m.read32(a), -int(a&3)*8)
		m.idle(1)
		m.R[op&7] = v
	case 14:
		m.write8(m.R[op>>3&7]+op>>6&31, byte(m.R[op&7]))
	case 15:
		v := uint32(m.read8(m.R[op>>3&7] + op>>6&31))
		m.idle(1)
		m.R[op&7] = v
	case 16:
		m.write16(m.R[op>>3&7]+op>>5&0x3E, uint16(m.R[op&7]))
	case 17:
		v := m.loadHalf(m.R[op>>3&7] + op>>5&0x3E)
		m.idle(1)
		m.R[op&7] = v
	case 18:
		m.write32(m.R[13]+op&0xFF*4, m.R[op>>8&7])
	case 19:
		a := m.R[13] + op&0xFF*4
		v := bits.RotateLeft32(m.read32(a), -int(a&3)*8)
		m.idle(1)
		m.R[op>>8&7] = v
	case 20:
		m.R[op>>8&7] = m.R[15]&^3 + op&0xFF*4
	case 21:
		m.R[op>>8&7] = m.R[13] + op&0xFF*4
	case 22, 23:
		m.thumbStack(op)
	case 24, 25:
		m.thumbBlock(op)
	case 26, 27:
		n := op >> 8 & 15
		if n == 15 {
			m.exception(modeSVC, 8, m.R[15]-2)
			return
		}
		if n == 14 {
			m.undefined()
			return
		}
		if m.cond(n) {
			m.jump(m.R[15] + uint32(int32(int8(op)))*2)
			if op&0x80 != 0 {
				m.waits()
			}
		}
	case 28:
		m.jump(m.R[15] + uint32(int32(op<<21)>>20))
		if op&0x400 != 0 {
			m.waits()
		}
	case 30:
		m.R[14] = m.R[15] + uint32(int32(op<<21)>>9)
	case 31:
		to := m.R[14] + op&0x7FF*2
		m.R[14] = (m.R[15] - 2) | 1
		m.jump(to)
	default:
		m.undefined()
	}
}

func (m *Machine) thumbALU(op uint32) {
	rd := &m.R[op&7]
	a, b := *rd, m.R[op>>3&7]
	switch op >> 6 & 15 {
	case 0:
		*rd = a & b
		m.nz(*rd)
	case 1:
		*rd = a ^ b
		m.nz(*rd)
	case 2, 3, 4, 7:
		kind := op>>6&15 - 2
		if kind == 5 {
			kind = 3
		}
		m.idle(1)
		v, c := m.shiftReg(a, kind, b&0xFF)
		*rd = v
		m.nz(v)
		m.C = c
	case 5:
		*rd = m.adc(a, b, b2u(m.C))
	case 6:
		*rd = m.adc(a, ^b, b2u(m.C))
	case 8:
		m.nz(a & b)
	case 9:
		*rd = m.sub(0, b)
	case 10:
		m.sub(a, b)
	case 11:
		m.add(a, b)
	case 12:
		*rd = a | b
		m.nz(*rd)
	case 13:
		m.idle(mulTime(a, true))
		*rd = a * b
		m.nz(*rd)
	case 14:
		*rd = a &^ b
		m.nz(*rd)
	case 15:
		*rd = ^b
		m.nz(*rd)
	}
}

// thumbStack is PUSH, POP and moving the stack pointer.
func (m *Machine) thumbStack(op uint32) {
	switch {
	case op&0xF00 == 0:
		n := op & 0x7F * 4
		if op&0x80 != 0 {
			n = -n
		}
		m.R[13] += n
	case op&0xE00 == 0x400:
		list := op & 0xFF
		if op&0x100 != 0 {
			list |= 1 << 14
		}
		n := uint32(bits.OnesCount32(list)) * 4
		empty := list == 0
		if empty {
			n = 0x40
		}
		a := m.R[13] - n
		m.R[13] = a
		if empty {
			m.write32(a, m.R[15]+2)
			return
		}
		first := true
		for ; list != 0; list &= list - 1 {
			m.writeBlock(a, m.R[bits.TrailingZeros32(list)], first)
			first = false
			a += 4
		}
	case op&0xE00 == 0xC00:
		list := op & 0xFF
		if op&0x100 != 0 {
			list |= 1 << 15
		}
		a := m.R[13]
		if list == 0 {
			m.R[13] += 0x40
			v := m.read32(a)
			m.idle(1)
			m.jump(v)
			return
		}
		m.R[13] = a + uint32(bits.OnesCount32(list))*4
		first := true
		for ; list != 0; list &= list - 1 {
			v := m.readBlock(a, first)
			first = false
			a += 4
			if r := bits.TrailingZeros32(list); r == 15 {
				m.idle(1)
				m.jump(v)
				return
			} else {
				m.R[r] = v
			}
		}
		m.idle(1)
	default:
		m.undefined()
	}
}

// thumbBlock is LDMIA and STMIA.
func (m *Machine) thumbBlock(op uint32) {
	rn := op >> 8 & 7
	list := op & 0xFF
	a := m.R[rn]
	load := op&0x800 != 0
	if list == 0 {
		m.R[rn] = a + 0x40
		if load {
			v := m.read32(a)
			m.idle(1)
			m.jump(v)
		} else {
			m.write32(a, m.R[15]+2)
		}
		return
	}
	end := a + uint32(bits.OnesCount32(list))*4
	first := true
	if load {
		m.R[rn] = end
		for ; list != 0; list &= list - 1 {
			m.R[bits.TrailingZeros32(list)] = m.readBlock(a, first)
			first = false
			a += 4
		}
		m.idle(1)
		return
	}
	for ; list != 0; list &= list - 1 {
		m.writeBlock(a, m.R[bits.TrailingZeros32(list)], first)
		if first {
			m.R[rn] = end
		}
		first = false
		a += 4
	}
}
