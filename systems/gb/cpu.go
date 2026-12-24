package gb

// CPU is the SM83, much like a Z80 with fewer registers.
type CPU struct {
	A, F, B, C, D, E, H, L byte
	SP, PC                 uint16
	IME                    bool
	EIWait                 byte // EI takes effect after the next instruction
	Halted                 bool
	HaltBug                bool // the next instruction's first byte is read twice
	Stall                  uint64
}

const (
	fZ = 0x80
	fN = 0x40
	fH = 0x20
	fC = 0x10
)

func (c *CPU) bc() uint16     { return uint16(c.B)<<8 | uint16(c.C) }
func (c *CPU) de() uint16     { return uint16(c.D)<<8 | uint16(c.E) }
func (c *CPU) hl() uint16     { return uint16(c.H)<<8 | uint16(c.L) }
func (c *CPU) setBC(v uint16) { c.B, c.C = byte(v>>8), byte(v) }
func (c *CPU) setDE(v uint16) { c.D, c.E = byte(v>>8), byte(v) }
func (c *CPU) setHL(v uint16) { c.H, c.L = byte(v>>8), byte(v) }

func (c *CPU) setF(f byte, on bool) {
	if on {
		c.F |= f
	} else {
		c.F &^= f
	}
}

func (m *Machine) fetch() byte {
	v := m.read(m.PC)
	m.PC++
	return v
}

func (m *Machine) fetch16() uint16 {
	l := m.fetch()
	return uint16(m.fetch())<<8 | uint16(l)
}

func (m *Machine) push(v uint16) {
	m.tick()
	m.SP--
	m.write(m.SP, byte(v>>8))
	m.SP--
	m.write(m.SP, byte(v))
}

func (m *Machine) pop() uint16 {
	l := m.read(m.SP)
	m.SP++
	h := m.read(m.SP)
	m.SP++
	return uint16(h)<<8 | uint16(l)
}

// step runs one instruction, or an interrupt's beginning.
func (m *Machine) step() {
	if m.Stall > 0 {
		m.Clock += m.Stall
		m.Stall = 0
		if m.Clock >= m.Next {
			m.events()
		}
	}
	if m.Broken {
		m.wait()
		return
	}
	if due := m.IF & m.IE & 0x1F; m.Halted {
		if due == 0 {
			m.wait()
			return
		}
		m.Halted = false
	}
	if m.IME && m.IF&m.IE&0x1F != 0 {
		m.IME = false
		m.tick()
		m.tick()
		m.SP--
		m.write(m.SP, byte(m.PC>>8))
		due := m.IF & m.IE & 0x1F // as it is now: the push may have changed IE
		m.SP--
		m.write(m.SP, byte(m.PC))
		m.PC = 0
		for i := uint16(0); i < 5; i++ {
			if due>>i&1 != 0 {
				m.IF &^= 1 << i
				m.PC = 0x40 + 8*i
				break
			}
		}
		m.tick()
		return
	}
	if m.EIWait > 0 {
		if m.EIWait--; m.EIWait == 0 {
			m.IME = true
		}
	}
	op := m.fetch()
	if m.HaltBug {
		m.HaltBug = false
		m.PC--
	}
	m.exec(op)
}

// wait lets time pass until something happens.
func (m *Machine) wait() {
	n := uint64(4)
	if m.Fast {
		n = 2
	}
	if m.Next != never && m.Next > m.Clock+n {
		m.Clock += (m.Next - m.Clock) / n * n
	}
	m.tick()
}

// get reads register r of an instruction (6 is memory at HL).
func (m *Machine) get(r byte) byte {
	switch r & 7 {
	case 0:
		return m.B
	case 1:
		return m.C
	case 2:
		return m.D
	case 3:
		return m.E
	case 4:
		return m.H
	case 5:
		return m.L
	case 6:
		return m.read(m.hl())
	}
	return m.A
}

func (m *Machine) set(r, v byte) {
	switch r & 7 {
	case 0:
		m.B = v
	case 1:
		m.C = v
	case 2:
		m.D = v
	case 3:
		m.E = v
	case 4:
		m.H = v
	case 5:
		m.L = v
	case 6:
		m.write(m.hl(), v)
	case 7:
		m.A = v
	}
}

// cond is a jump's condition: NZ, Z, NC, C.
func (m *Machine) cond(op byte) bool {
	switch op >> 3 & 3 {
	case 0:
		return m.F&fZ == 0
	case 1:
		return m.F&fZ != 0
	case 2:
		return m.F&fC == 0
	}
	return m.F&fC != 0
}

func (c *CPU) add(v, carry byte) {
	r := uint16(c.A) + uint16(v) + uint16(carry)
	c.F = 0
	c.setF(fH, c.A&0xF+v&0xF+carry > 0xF)
	c.setF(fC, r > 0xFF)
	c.A = byte(r)
	c.setF(fZ, c.A == 0)
}

func (c *CPU) sub(v, carry byte) byte {
	r := int(c.A) - int(v) - int(carry)
	c.F = fN
	c.setF(fH, int(c.A&0xF)-int(v&0xF)-int(carry) < 0)
	c.setF(fC, r < 0)
	c.setF(fZ, byte(r) == 0)
	return byte(r)
}

// alu is one of the eight operations on A.
func (c *CPU) alu(op, v byte) {
	carry := c.F >> 4 & 1
	switch op & 7 {
	case 0:
		c.add(v, 0)
	case 1:
		c.add(v, carry)
	case 2:
		c.A = c.sub(v, 0)
	case 3:
		c.A = c.sub(v, carry)
	case 4:
		c.A &= v
		c.F = fH
		c.setF(fZ, c.A == 0)
	case 5:
		c.A ^= v
		c.F = 0
		c.setF(fZ, c.A == 0)
	case 6:
		c.A |= v
		c.F = 0
		c.setF(fZ, c.A == 0)
	case 7:
		c.sub(v, 0)
	}
}

func (c *CPU) inc(v byte) byte {
	v++
	c.F &= fC
	c.setF(fZ, v == 0)
	c.setF(fH, v&0xF == 0)
	return v
}

func (c *CPU) dec(v byte) byte {
	v--
	c.F = c.F&fC | fN
	c.setF(fZ, v == 0)
	c.setF(fH, v&0xF == 0xF)
	return v
}

func (c *CPU) addHL(v uint16) {
	h := c.hl()
	c.F &= fZ
	c.setF(fH, h&0xFFF+v&0xFFF > 0xFFF)
	c.setF(fC, uint32(h)+uint32(v) > 0xFFFF)
	c.setHL(h + v)
}

// spPlus is SP and a signed byte.
func (m *Machine) spPlus() uint16 {
	d := m.fetch()
	m.F = 0
	m.setF(fH, m.SP&0xF+uint16(d&0xF) > 0xF)
	m.setF(fC, m.SP&0xFF+uint16(d) > 0xFF)
	return m.SP + uint16(int16(int8(d)))
}

func (c *CPU) daa() {
	d := byte(0)
	carry := c.F&fC != 0
	if c.F&fN != 0 {
		if c.F&fH != 0 {
			d += 6
		}
		if carry {
			d += 0x60
		}
		c.A -= d
	} else {
		if c.F&fH != 0 || c.A&0xF > 9 {
			d += 6
		}
		if carry || c.A > 0x99 {
			d += 0x60
			carry = true
		}
		c.A += d
	}
	c.F &= fN
	c.setF(fZ, c.A == 0)
	c.setF(fC, carry)
}

// shift is one of the eight shifts and turns of the CB instructions.
func (c *CPU) shift(op, v byte) byte {
	carry := c.F >> 4 & 1
	var out byte
	switch op & 7 {
	case 0: // RLC
		out = v >> 7
		v = v<<1 | out
	case 1: // RRC
		out = v & 1
		v = v>>1 | out<<7
	case 2: // RL
		out = v >> 7
		v = v<<1 | carry
	case 3: // RR
		out = v & 1
		v = v>>1 | carry<<7
	case 4: // SLA
		out = v >> 7
		v <<= 1
	case 5: // SRA
		out = v & 1
		v = v>>1 | v&0x80
	case 6: // SWAP
		v = v<<4 | v>>4
	case 7: // SRL
		out = v & 1
		v >>= 1
	}
	c.F = out << 4
	c.setF(fZ, v == 0)
	return v
}

func (m *Machine) jr(yes bool) {
	d := m.fetch()
	if yes {
		m.tick()
		m.PC += uint16(int16(int8(d)))
	}
}

func (m *Machine) exec(op byte) {
	switch {
	case op >= 0x40 && op < 0x80:
		if op == 0x76 {
			m.halt()
			return
		}
		m.set(op>>3, m.get(op))
		return
	case op >= 0x80 && op < 0xC0:
		m.alu(op>>3, m.get(op))
		return
	}
	switch op {
	case 0x00:
	case 0x01:
		m.setBC(m.fetch16())
	case 0x11:
		m.setDE(m.fetch16())
	case 0x21:
		m.setHL(m.fetch16())
	case 0x31:
		m.SP = m.fetch16()
	case 0x02:
		m.write(m.bc(), m.A)
	case 0x12:
		m.write(m.de(), m.A)
	case 0x22:
		m.write(m.hl(), m.A)
		m.setHL(m.hl() + 1)
	case 0x32:
		m.write(m.hl(), m.A)
		m.setHL(m.hl() - 1)
	case 0x0A:
		m.A = m.read(m.bc())
	case 0x1A:
		m.A = m.read(m.de())
	case 0x2A:
		m.A = m.read(m.hl())
		m.setHL(m.hl() + 1)
	case 0x3A:
		m.A = m.read(m.hl())
		m.setHL(m.hl() - 1)
	case 0x03:
		m.tick()
		m.setBC(m.bc() + 1)
	case 0x13:
		m.tick()
		m.setDE(m.de() + 1)
	case 0x23:
		m.tick()
		m.setHL(m.hl() + 1)
	case 0x33:
		m.tick()
		m.SP++
	case 0x0B:
		m.tick()
		m.setBC(m.bc() - 1)
	case 0x1B:
		m.tick()
		m.setDE(m.de() - 1)
	case 0x2B:
		m.tick()
		m.setHL(m.hl() - 1)
	case 0x3B:
		m.tick()
		m.SP--
	case 0x09:
		m.tick()
		m.addHL(m.bc())
	case 0x19:
		m.tick()
		m.addHL(m.de())
	case 0x29:
		m.tick()
		m.addHL(m.hl())
	case 0x39:
		m.tick()
		m.addHL(m.SP)
	case 0x04, 0x0C, 0x14, 0x1C, 0x24, 0x2C, 0x34, 0x3C:
		m.set(op>>3, m.inc(m.get(op>>3)))
	case 0x05, 0x0D, 0x15, 0x1D, 0x25, 0x2D, 0x35, 0x3D:
		m.set(op>>3, m.dec(m.get(op>>3)))
	case 0x06, 0x0E, 0x16, 0x1E, 0x26, 0x2E, 0x36, 0x3E:
		m.set(op>>3, m.fetch())
	case 0x07, 0x0F, 0x17, 0x1F:
		m.A = m.shift(op>>3, m.A)
		m.F &= fC
	case 0x08:
		a := m.fetch16()
		m.write(a, byte(m.SP))
		m.write(a+1, byte(m.SP>>8))
	case 0x10:
		m.stop()
	case 0x18:
		m.jr(true)
	case 0x20, 0x28, 0x30, 0x38:
		m.jr(m.cond(op))
	case 0x27:
		m.daa()
	case 0x2F:
		m.A = ^m.A
		m.F |= fN | fH
	case 0x37:
		m.F = m.F&fZ | fC
	case 0x3F:
		m.F = m.F&fZ | ^m.F&fC
	case 0xC0, 0xC8, 0xD0, 0xD8:
		m.tick()
		if m.cond(op) {
			m.PC = m.pop()
			m.tick()
		}
	case 0xC9:
		m.PC = m.pop()
		m.tick()
	case 0xD9:
		m.PC = m.pop()
		m.tick()
		m.IME, m.EIWait = true, 0
	case 0xC1:
		m.setBC(m.pop())
	case 0xD1:
		m.setDE(m.pop())
	case 0xE1:
		m.setHL(m.pop())
	case 0xF1:
		v := m.pop()
		m.A, m.F = byte(v>>8), byte(v)&0xF0
	case 0xC5:
		m.push(m.bc())
	case 0xD5:
		m.push(m.de())
	case 0xE5:
		m.push(m.hl())
	case 0xF5:
		m.push(uint16(m.A)<<8 | uint16(m.F))
	case 0xC2, 0xCA, 0xD2, 0xDA:
		a := m.fetch16()
		if m.cond(op) {
			m.tick()
			m.PC = a
		}
	case 0xC3:
		a := m.fetch16()
		m.tick()
		m.PC = a
	case 0xC4, 0xCC, 0xD4, 0xDC:
		a := m.fetch16()
		if m.cond(op) {
			m.push(m.PC)
			m.PC = a
		}
	case 0xCD:
		a := m.fetch16()
		m.push(m.PC)
		m.PC = a
	case 0xC7, 0xCF, 0xD7, 0xDF, 0xE7, 0xEF, 0xF7, 0xFF:
		m.push(m.PC)
		m.PC = uint16(op & 0x38)
	case 0xC6, 0xCE, 0xD6, 0xDE, 0xE6, 0xEE, 0xF6, 0xFE:
		m.alu(op>>3, m.fetch())
	case 0xCB:
		op := m.fetch()
		v := m.get(op)
		b := byte(1) << (op >> 3 & 7)
		switch op >> 6 {
		case 0:
			m.set(op, m.shift(op>>3, v))
		case 1:
			m.F = m.F&fC | fH
			m.setF(fZ, v&b == 0)
		case 2:
			m.set(op, v&^b)
		case 3:
			m.set(op, v|b)
		}
	case 0xE0:
		m.write(0xFF00|uint16(m.fetch()), m.A)
	case 0xF0:
		m.A = m.read(0xFF00 | uint16(m.fetch()))
	case 0xE2:
		m.write(0xFF00|uint16(m.C), m.A)
	case 0xF2:
		m.A = m.read(0xFF00 | uint16(m.C))
	case 0xEA:
		m.write(m.fetch16(), m.A)
	case 0xFA:
		m.A = m.read(m.fetch16())
	case 0xE8:
		v := m.spPlus()
		m.tick()
		m.tick()
		m.SP = v
	case 0xF8:
		v := m.spPlus()
		m.tick()
		m.setHL(v)
	case 0xE9:
		m.PC = m.hl()
	case 0xF9:
		m.tick()
		m.SP = m.hl()
	case 0xF3:
		m.IME, m.EIWait = false, 0
	case 0xFB:
		if !m.IME && m.EIWait == 0 {
			m.EIWait = 1
		}
	default: // no such instruction: the processor hangs
		m.Broken = true
	}
}

func (m *Machine) halt() {
	if m.IF&m.IE&0x1F != 0 && !m.IME {
		m.HaltBug = true
		return
	}
	m.Halted = true
}

func (m *Machine) stop() {
	m.PC++ // its second byte
	if m.Color && m.Key1&1 != 0 {
		m.switchSpeed()
		return
	}
	// asleep until a button is pressed: as good as HALT, for no game stays here
	m.Halted = true
}
