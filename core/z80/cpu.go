// Package z80 is a Zilog Z80 processor core, with the undocumented
// instructions and flags (bits 3 and 5 of F, the internal WZ register and
// the Q latch), written from Zilog's user manual and the public
// descriptions of the chip's undocumented behaviour. Cycle counts are the
// manual's T-states.
package z80

// Bus is what the processor is wired to: memory and I/O ports. Port
// addresses are 16 bits (the high byte is A or B on the address bus).
type Bus interface {
	Read(a uint16) byte
	Write(a uint16, v byte)
	In(port uint16) byte
	Out(port uint16, v byte)
}

// Flag bits of F.
const (
	FlagC = 1 << iota
	FlagN
	FlagPV
	FlagX // bit 3, undocumented
	FlagH
	FlagY // bit 5, undocumented
	FlagZ
	FlagS
)

// CPU is a Z80.
type CPU struct {
	A, F, B, C, D, E, H, L byte
	A2, F2, B2, C2, D2, E2 byte // the alternate set
	H2, L2                 byte
	IX, IY, SP, PC, WZ     uint16
	I, R                   byte
	IFF1, IFF2             bool
	IM                     byte
	Halted                 bool
	Cycles                 uint64

	// IRQ is the level of the /INT line; IRQData is the byte the
	// interrupting device puts on the data bus (the vector in IM 2, the
	// instruction in IM 0). NMI is set by the board and taken (and
	// cleared) before the next instruction.
	IRQ     bool
	IRQData byte
	NMI     bool

	eiDelay bool // EI was the last instruction: no interrupt before the next
	q       byte // F if the last instruction set the flags, else 0
	qSet    bool

	bus Bus

	// Opcode, if set, reads the bytes the processor marks as opcodes, on a
	// board whose program is encrypted.
	Opcode func(a uint16) byte
}

// New makes a processor on bus. It starts reset.
func New(bus Bus) *CPU {
	c := &CPU{bus: bus}
	c.Reset()
	return c
}

// SetBus reconnects the bus (after a state is restored).
func (c *CPU) SetBus(b Bus) { c.bus = b }

// Reset is the /RESET line: PC, I and R to zero, interrupts off, IM 0.
// The other registers read FF on a real chip after power-up.
func (c *CPU) Reset() {
	c.PC, c.I, c.R = 0, 0, 0
	c.IFF1, c.IFF2, c.IM = false, false, 0
	c.Halted, c.eiDelay = false, false
	c.A, c.F = 0xFF, 0xFF
	c.SP = 0xFFFF
}

var sz53, sz53p [256]byte

func init() {
	for i := 0; i < 256; i++ {
		v := byte(i)
		f := v & (FlagS | FlagY | FlagX)
		if v == 0 {
			f |= FlagZ
		}
		sz53[i] = f
		p := byte(0)
		for b := v; b != 0; b >>= 1 {
			p ^= b & 1
		}
		if p == 0 {
			f |= FlagPV
		}
		sz53p[i] = f
	}
}

func (c *CPU) rd(a uint16) byte    { return c.bus.Read(a) }
func (c *CPU) wr(a uint16, v byte) { c.bus.Write(a, v) }
func (c *CPU) rd16(a uint16) uint16 {
	return uint16(c.rd(a)) | uint16(c.rd(a+1))<<8
}
func (c *CPU) wr16(a uint16, v uint16) {
	c.wr(a, byte(v))
	c.wr(a+1, byte(v>>8))
}
func (c *CPU) fetch() byte {
	v := c.rd(c.PC)
	c.PC++
	return v
}

// fetchOp fetches an opcode, or its prefix.
func (c *CPU) fetchOp() byte {
	if c.Opcode == nil {
		return c.fetch()
	}
	v := c.Opcode(c.PC)
	c.PC++
	return v
}
func (c *CPU) fetch16() uint16 {
	v := c.rd16(c.PC)
	c.PC += 2
	return v
}
func (c *CPU) push(v uint16) {
	c.SP -= 2
	c.wr16(c.SP, v)
}
func (c *CPU) pop() uint16 {
	v := c.rd16(c.SP)
	c.SP += 2
	return v
}

// incR counts an opcode fetch (M1) in the low seven bits of R.
func (c *CPU) incR() { c.R = c.R&0x80 | (c.R+1)&0x7F }

func (c *CPU) BC() uint16 { return uint16(c.B)<<8 | uint16(c.C) }
func (c *CPU) DE() uint16 { return uint16(c.D)<<8 | uint16(c.E) }
func (c *CPU) HL() uint16 { return uint16(c.H)<<8 | uint16(c.L) }
func (c *CPU) AF() uint16 { return uint16(c.A)<<8 | uint16(c.F) }

func (c *CPU) SetBC(v uint16) { c.B, c.C = byte(v>>8), byte(v) }
func (c *CPU) SetDE(v uint16) { c.D, c.E = byte(v>>8), byte(v) }
func (c *CPU) SetHL(v uint16) { c.H, c.L = byte(v>>8), byte(v) }
func (c *CPU) SetAF(v uint16) { c.A, c.F = byte(v>>8), byte(v) }

// setF sets the flags and notes it for SCF and CCF.
func (c *CPU) setF(f byte) {
	c.F = f
	c.qSet = true
}

// Step runs one instruction (or takes an interrupt) and returns its
// T-states.
func (c *CPU) Step() int {
	if c.NMI {
		c.NMI = false
		c.Halted = false
		c.incR()
		c.IFF1 = false
		c.push(c.PC)
		c.PC = 0x66
		c.WZ = c.PC
		c.q = 0
		c.Cycles += 11
		return 11
	}
	if c.IRQ && c.IFF1 && !c.eiDelay {
		return c.interrupt()
	}
	c.eiDelay = false
	if c.Halted {
		c.incR() // HALT keeps fetching NOPs
		c.Cycles += 4
		return 4
	}
	c.qSet = false
	n := c.exec()
	if c.qSet {
		c.q = c.F
	} else {
		c.q = 0
	}
	c.Cycles += uint64(n)
	return n
}

func (c *CPU) interrupt() int {
	c.Halted = false
	c.IFF1, c.IFF2 = false, false
	c.incR()
	c.q = 0
	var n int
	switch c.IM {
	case 2:
		c.push(c.PC)
		c.PC = c.rd16(uint16(c.I)<<8 | uint16(c.IRQData))
		n = 19
	case 1:
		c.push(c.PC)
		c.PC = 0x38
		n = 13
	default: // IM 0: the device's byte runs as an instruction; RST is all boards use
		c.push(c.PC)
		if c.IRQData&0xC7 == 0xC7 {
			c.PC = uint16(c.IRQData & 0x38)
		} else {
			c.PC = 0x38
		}
		n = 13
	}
	c.WZ = c.PC
	c.Cycles += uint64(n)
	return n
}

// --- arithmetic ---

func (c *CPU) add8(v byte, carry byte) {
	a := c.A
	r := uint16(a) + uint16(v) + uint16(carry)
	b := byte(r)
	f := sz53[b] | (a^v^b)&FlagH
	if r > 0xFF {
		f |= FlagC
	}
	if (a^v)&0x80 == 0 && (a^b)&0x80 != 0 {
		f |= FlagPV
	}
	c.A = b
	c.setF(f)
}

func (c *CPU) sub8(v byte, carry byte) byte {
	a := c.A
	r := uint16(a) - uint16(v) - uint16(carry)
	b := byte(r)
	f := sz53[b] | (a^v^b)&FlagH | FlagN
	if r > 0xFF {
		f |= FlagC
	}
	if (a^v)&0x80 != 0 && (a^b)&0x80 != 0 {
		f |= FlagPV
	}
	c.setF(f)
	return b
}

func (c *CPU) alu(op int, v byte) {
	switch op {
	case 0:
		c.add8(v, 0)
	case 1:
		c.add8(v, c.F&FlagC)
	case 2:
		c.A = c.sub8(v, 0)
	case 3:
		c.A = c.sub8(v, c.F&FlagC)
	case 4:
		c.A &= v
		c.setF(sz53p[c.A] | FlagH)
	case 5:
		c.A ^= v
		c.setF(sz53p[c.A])
	case 6:
		c.A |= v
		c.setF(sz53p[c.A])
	case 7: // CP: bits 3 and 5 come from the operand
		c.sub8(v, 0)
		c.F = c.F&^(FlagX|FlagY) | v&(FlagX|FlagY)
	}
}

func (c *CPU) inc8(v byte) byte {
	r := v + 1
	f := c.F&FlagC | sz53[r] | (v^r)&FlagH
	if r == 0x80 {
		f |= FlagPV
	}
	c.setF(f)
	return r
}

func (c *CPU) dec8(v byte) byte {
	r := v - 1
	f := c.F&FlagC | sz53[r] | (v^1^r)&FlagH | FlagN
	if r == 0x7F {
		f |= FlagPV
	}
	c.setF(f)
	return r
}

func (c *CPU) add16(a, b uint16) uint16 {
	r := uint32(a) + uint32(b)
	f := c.F&(FlagS|FlagZ|FlagPV) | byte(r>>8)&(FlagX|FlagY) | byte((uint32(a)^uint32(b)^r)>>8)&FlagH
	if r > 0xFFFF {
		f |= FlagC
	}
	c.setF(f)
	c.WZ = a + 1
	return uint16(r)
}

func (c *CPU) adc16(b uint16) {
	a := c.HL()
	r := uint32(a) + uint32(b) + uint32(c.F&FlagC)
	v := uint16(r)
	f := byte(v>>8)&(FlagS|FlagX|FlagY) | byte((uint32(a)^uint32(b)^r)>>8)&FlagH
	if v == 0 {
		f |= FlagZ
	}
	if r > 0xFFFF {
		f |= FlagC
	}
	if (a^b)&0x8000 == 0 && (a^v)&0x8000 != 0 {
		f |= FlagPV
	}
	c.setF(f)
	c.WZ = a + 1
	c.SetHL(v)
}

func (c *CPU) sbc16(b uint16) {
	a := c.HL()
	r := uint32(a) - uint32(b) - uint32(c.F&FlagC)
	v := uint16(r)
	f := byte(v>>8)&(FlagS|FlagX|FlagY) | byte((uint32(a)^uint32(b)^r)>>8)&FlagH | FlagN
	if v == 0 {
		f |= FlagZ
	}
	if r > 0xFFFF {
		f |= FlagC
	}
	if (a^b)&0x8000 != 0 && (a^v)&0x8000 != 0 {
		f |= FlagPV
	}
	c.setF(f)
	c.WZ = a + 1
	c.SetHL(v)
}

// rot is the CB-prefixed rotate or shift op (0 RLC ... 7 SRL) of v.
func (c *CPU) rot(op int, v byte) byte {
	var r, cy byte
	switch op {
	case 0: // RLC
		cy = v >> 7
		r = v<<1 | cy
	case 1: // RRC
		cy = v & 1
		r = v>>1 | cy<<7
	case 2: // RL
		cy = v >> 7
		r = v<<1 | c.F&FlagC
	case 3: // RR
		cy = v & 1
		r = v>>1 | (c.F&FlagC)<<7
	case 4: // SLA
		cy = v >> 7
		r = v << 1
	case 5: // SRA
		cy = v & 1
		r = v>>1 | v&0x80
	case 6: // SLL (undocumented: shifts in a 1)
		cy = v >> 7
		r = v<<1 | 1
	default: // SRL
		cy = v & 1
		r = v >> 1
	}
	c.setF(sz53p[r] | cy)
	return r
}

func (c *CPU) daa() {
	a := c.A
	f := c.F
	var diff byte
	cy := f & FlagC
	if f&FlagH != 0 || a&0x0F > 9 {
		diff = 6
	}
	if cy != 0 || a > 0x99 {
		diff |= 0x60
		cy = FlagC
	}
	var r byte
	if f&FlagN != 0 {
		r = a - diff
	} else {
		r = a + diff
	}
	nf := sz53p[r] | cy | f&FlagN | (a^r)&FlagH
	c.A = r
	c.setF(nf)
}

// --- the main decoder ---

// idx: 0 for HL, 1 for IX, 2 for IY (the prefix in force).

func (c *CPU) getHL(idx int) uint16 {
	switch idx {
	case 1:
		return c.IX
	case 2:
		return c.IY
	}
	return c.HL()
}

func (c *CPU) setHLx(idx int, v uint16) {
	switch idx {
	case 1:
		c.IX = v
	case 2:
		c.IY = v
	default:
		c.SetHL(v)
	}
}

// reg8 reads register r (0 B, 1 C, 2 D, 3 E, 4 H, 5 L, 7 A); with a
// prefix, H and L are the index register's halves. 6 is not handled here.
func (c *CPU) reg8(r int, idx int) byte {
	switch r {
	case 0:
		return c.B
	case 1:
		return c.C
	case 2:
		return c.D
	case 3:
		return c.E
	case 4:
		switch idx {
		case 1:
			return byte(c.IX >> 8)
		case 2:
			return byte(c.IY >> 8)
		}
		return c.H
	case 5:
		switch idx {
		case 1:
			return byte(c.IX)
		case 2:
			return byte(c.IY)
		}
		return c.L
	}
	return c.A
}

func (c *CPU) setReg8(r int, idx int, v byte) {
	switch r {
	case 0:
		c.B = v
	case 1:
		c.C = v
	case 2:
		c.D = v
	case 3:
		c.E = v
	case 4:
		switch idx {
		case 1:
			c.IX = c.IX&0xFF | uint16(v)<<8
		case 2:
			c.IY = c.IY&0xFF | uint16(v)<<8
		default:
			c.H = v
		}
	case 5:
		switch idx {
		case 1:
			c.IX = c.IX&0xFF00 | uint16(v)
		case 2:
			c.IY = c.IY&0xFF00 | uint16(v)
		default:
			c.L = v
		}
	default:
		c.A = v
	}
}

// memAddr is the address of (HL), or of (IX+d)/(IY+d) (fetching d).
func (c *CPU) memAddr(idx int) uint16 {
	if idx == 0 {
		return c.HL()
	}
	d := int8(c.fetch())
	a := c.getHL(idx) + uint16(int16(d))
	c.WZ = a
	return a
}

func (c *CPU) rp(p int, idx int) uint16 {
	switch p {
	case 0:
		return c.BC()
	case 1:
		return c.DE()
	case 2:
		return c.getHL(idx)
	}
	return c.SP
}

func (c *CPU) setRP(p int, idx int, v uint16) {
	switch p {
	case 0:
		c.SetBC(v)
	case 1:
		c.SetDE(v)
	case 2:
		c.setHLx(idx, v)
	default:
		c.SP = v
	}
}

// rp2 is rp with AF in place of SP (PUSH and POP).
func (c *CPU) rp2(p int, idx int) uint16 {
	if p == 3 {
		return c.AF()
	}
	return c.rp(p, idx)
}

func (c *CPU) setRP2(p int, idx int, v uint16) {
	if p == 3 {
		c.SetAF(v)
		return
	}
	c.setRP(p, idx, v)
}

func (c *CPU) cond(y int) bool {
	switch y {
	case 0:
		return c.F&FlagZ == 0
	case 1:
		return c.F&FlagZ != 0
	case 2:
		return c.F&FlagC == 0
	case 3:
		return c.F&FlagC != 0
	case 4:
		return c.F&FlagPV == 0
	case 5:
		return c.F&FlagPV != 0
	case 6:
		return c.F&FlagS == 0
	}
	return c.F&FlagS != 0
}

func (c *CPU) exec() int {
	op := c.fetchOp()
	c.incR()
	idx := 0
	extra := 0
	for op == 0xDD || op == 0xFD {
		if op == 0xDD {
			idx = 1
		} else {
			idx = 2
		}
		extra += 4
		op = c.fetchOp()
		c.incR()
	}
	switch op {
	case 0xCB:
		if idx != 0 {
			return extra + c.execIndexCB(idx)
		}
		return c.execCB()
	case 0xED:
		return extra + c.execED()
	}
	return extra + c.execMain(op, idx)
}

func (c *CPU) execMain(op byte, idx int) int {
	x, y, z := int(op>>6), int(op>>3&7), int(op&7)
	p, q := y>>1, y&1
	switch x {
	case 0:
		switch z {
		case 0:
			switch y {
			case 0:
				return 4
			case 1:
				c.A, c.A2 = c.A2, c.A
				c.F, c.F2 = c.F2, c.F
				return 4
			case 2: // DJNZ
				d := int8(c.fetch())
				c.B--
				if c.B != 0 {
					c.PC += uint16(int16(d))
					c.WZ = c.PC
					return 13
				}
				return 8
			case 3: // JR
				d := int8(c.fetch())
				c.PC += uint16(int16(d))
				c.WZ = c.PC
				return 12
			default: // JR cc
				d := int8(c.fetch())
				if c.cond(y - 4) {
					c.PC += uint16(int16(d))
					c.WZ = c.PC
					return 12
				}
				return 7
			}
		case 1:
			if q == 0 {
				c.setRP(p, idx, c.fetch16())
				return 10
			}
			c.setHLx(idx, c.add16(c.getHL(idx), c.rp(p, idx)))
			return 11
		case 2:
			switch y {
			case 0: // LD (BC),A
				a := c.BC()
				c.wr(a, c.A)
				c.WZ = uint16(c.A)<<8 | (a+1)&0xFF
				return 7
			case 1: // LD A,(BC)
				a := c.BC()
				c.A = c.rd(a)
				c.WZ = a + 1
				return 7
			case 2:
				a := c.DE()
				c.wr(a, c.A)
				c.WZ = uint16(c.A)<<8 | (a+1)&0xFF
				return 7
			case 3:
				a := c.DE()
				c.A = c.rd(a)
				c.WZ = a + 1
				return 7
			case 4: // LD (nn),HL
				a := c.fetch16()
				c.wr16(a, c.getHL(idx))
				c.WZ = a + 1
				return 16
			case 5:
				a := c.fetch16()
				c.setHLx(idx, c.rd16(a))
				c.WZ = a + 1
				return 16
			case 6: // LD (nn),A
				a := c.fetch16()
				c.wr(a, c.A)
				c.WZ = uint16(c.A)<<8 | (a+1)&0xFF
				return 13
			default:
				a := c.fetch16()
				c.A = c.rd(a)
				c.WZ = a + 1
				return 13
			}
		case 3:
			if q == 0 {
				c.setRP(p, idx, c.rp(p, idx)+1)
			} else {
				c.setRP(p, idx, c.rp(p, idx)-1)
			}
			return 6
		case 4, 5:
			if y == 6 {
				a := c.memAddr(idx)
				v := c.rd(a)
				if z == 4 {
					v = c.inc8(v)
				} else {
					v = c.dec8(v)
				}
				c.wr(a, v)
				if idx != 0 {
					return 19
				}
				return 11
			}
			v := c.reg8(y, idx)
			if z == 4 {
				v = c.inc8(v)
			} else {
				v = c.dec8(v)
			}
			c.setReg8(y, idx, v)
			return 4
		case 6:
			if y == 6 {
				a := c.memAddr(idx)
				c.wr(a, c.fetch())
				if idx != 0 {
					return 15
				}
				return 10
			}
			c.setReg8(y, idx, c.fetch())
			return 7
		default:
			c.execAcc(y)
			return 4
		}
	case 1:
		if y == 6 && z == 6 { // HALT
			c.Halted = true
			return 4
		}
		if y == 6 { // LD (HL),r: r is never an index half
			a := c.memAddr(idx)
			c.wr(a, c.reg8(z, 0))
			if idx != 0 {
				return 15
			}
			return 7
		}
		if z == 6 {
			a := c.memAddr(idx)
			c.setReg8(y, 0, c.rd(a))
			if idx != 0 {
				return 15
			}
			return 7
		}
		c.setReg8(y, idx, c.reg8(z, idx))
		return 4
	case 2:
		if z == 6 {
			a := c.memAddr(idx)
			c.alu(y, c.rd(a))
			if idx != 0 {
				return 15
			}
			return 7
		}
		c.alu(y, c.reg8(z, idx))
		return 4
	}
	// x == 3
	switch z {
	case 0: // RET cc
		if c.cond(y) {
			c.PC = c.pop()
			c.WZ = c.PC
			return 11
		}
		return 5
	case 1:
		if q == 0 {
			c.setRP2(p, idx, c.pop())
			return 10
		}
		switch p {
		case 0:
			c.PC = c.pop()
			c.WZ = c.PC
			return 10
		case 1: // EXX
			c.B, c.B2 = c.B2, c.B
			c.C, c.C2 = c.C2, c.C
			c.D, c.D2 = c.D2, c.D
			c.E, c.E2 = c.E2, c.E
			c.H, c.H2 = c.H2, c.H
			c.L, c.L2 = c.L2, c.L
			return 4
		case 2: // JP (HL)
			c.PC = c.getHL(idx)
			return 4
		default:
			c.SP = c.getHL(idx)
			return 6
		}
	case 2: // JP cc,nn
		a := c.fetch16()
		c.WZ = a
		if c.cond(y) {
			c.PC = a
		}
		return 10
	case 3:
		switch y {
		case 0:
			c.PC = c.fetch16()
			c.WZ = c.PC
			return 10
		case 2: // OUT (n),A
			n := c.fetch()
			c.bus.Out(uint16(c.A)<<8|uint16(n), c.A)
			c.WZ = uint16(c.A)<<8 | uint16(n+1)
			return 11
		case 3: // IN A,(n)
			n := c.fetch()
			port := uint16(c.A)<<8 | uint16(n)
			c.A = c.bus.In(port)
			c.WZ = port + 1
			return 11
		case 4: // EX (SP),HL
			v := c.rd16(c.SP)
			c.wr16(c.SP, c.getHL(idx))
			c.setHLx(idx, v)
			c.WZ = v
			return 19
		case 5: // EX DE,HL (never IX)
			c.D, c.H = c.H, c.D
			c.E, c.L = c.L, c.E
			return 4
		case 6:
			c.IFF1, c.IFF2 = false, false
			return 4
		default:
			c.IFF1, c.IFF2 = true, true
			c.eiDelay = true
			return 4
		}
	case 4: // CALL cc,nn
		a := c.fetch16()
		c.WZ = a
		if c.cond(y) {
			c.push(c.PC)
			c.PC = a
			return 17
		}
		return 10
	case 5:
		if q == 0 {
			c.push(c.rp2(p, idx))
			return 11
		}
		// p == 0 (CALL); DD, ED and FD are handled before here
		a := c.fetch16()
		c.WZ = a
		c.push(c.PC)
		c.PC = a
		return 17
	case 6:
		c.alu(y, c.fetch())
		return 7
	}
	// RST
	c.push(c.PC)
	c.PC = uint16(y * 8)
	c.WZ = c.PC
	return 11
}

// execAcc is the x=0 z=7 group: rotates of A, DAA, CPL, SCF and CCF.
func (c *CPU) execAcc(y int) {
	a := c.A
	f := c.F
	switch y {
	case 0: // RLCA
		cy := a >> 7
		c.A = a<<1 | cy
		c.setF(f&(FlagS|FlagZ|FlagPV) | c.A&(FlagX|FlagY) | cy)
	case 1: // RRCA
		cy := a & 1
		c.A = a>>1 | cy<<7
		c.setF(f&(FlagS|FlagZ|FlagPV) | c.A&(FlagX|FlagY) | cy)
	case 2: // RLA
		cy := a >> 7
		c.A = a<<1 | f&FlagC
		c.setF(f&(FlagS|FlagZ|FlagPV) | c.A&(FlagX|FlagY) | cy)
	case 3: // RRA
		cy := a & 1
		c.A = a>>1 | (f&FlagC)<<7
		c.setF(f&(FlagS|FlagZ|FlagPV) | c.A&(FlagX|FlagY) | cy)
	case 4:
		c.daa()
	case 5: // CPL
		c.A = ^a
		c.setF(f&(FlagS|FlagZ|FlagPV|FlagC) | c.A&(FlagX|FlagY) | FlagH | FlagN)
	case 6: // SCF: bits 3 and 5 are (Q xor F) or A
		c.setF(f&(FlagS|FlagZ|FlagPV) | ((c.q^f)|a)&(FlagX|FlagY) | FlagC)
	default: // CCF
		nf := f&(FlagS|FlagZ|FlagPV) | ((c.q^f)|a)&(FlagX|FlagY)
		if f&FlagC != 0 {
			nf |= FlagH
		} else {
			nf |= FlagC
		}
		c.setF(nf)
	}
}

// bitFlags sets the flags of BIT n,v; xy supplies bits 3 and 5.
func (c *CPU) bitFlags(n int, v byte, xy byte) {
	f := c.F&FlagC | FlagH | xy&(FlagX|FlagY)
	if v&(1<<n) == 0 {
		f |= FlagZ | FlagPV
	} else if n == 7 {
		f |= FlagS
	}
	c.setF(f)
}

func (c *CPU) execCB() int {
	op := c.fetchOp()
	c.incR()
	x, y, z := int(op>>6), int(op>>3&7), int(op&7)
	if z == 6 {
		a := c.HL()
		v := c.rd(a)
		switch x {
		case 0:
			c.wr(a, c.rot(y, v))
		case 1:
			c.bitFlags(y, v, byte(c.WZ>>8))
			return 12
		case 2:
			c.wr(a, v&^(1<<y))
		default:
			c.wr(a, v|1<<y)
		}
		return 15
	}
	v := c.reg8(z, 0)
	switch x {
	case 0:
		c.setReg8(z, 0, c.rot(y, v))
	case 1:
		c.bitFlags(y, v, v)
	case 2:
		c.setReg8(z, 0, v&^(1<<y))
	default:
		c.setReg8(z, 0, v|1<<y)
	}
	return 8
}

// execIndexCB is DD CB d op / FD CB d op: the result also goes to the
// register in the low bits (undocumented) unless they are 6.
func (c *CPU) execIndexCB(idx int) int {
	d := int8(c.fetch())
	op := c.fetch()
	a := c.getHL(idx) + uint16(int16(d))
	c.WZ = a
	x, y, z := int(op>>6), int(op>>3&7), int(op&7)
	v := c.rd(a)
	var r byte
	switch x {
	case 0:
		r = c.rot(y, v)
	case 1:
		c.bitFlags(y, v, byte(a>>8))
		return 16
	case 2:
		r = v &^ (1 << y)
	default:
		r = v | 1<<y
	}
	c.wr(a, r)
	if z != 6 {
		c.setReg8(z, 0, r)
	}
	return 19
}

func (c *CPU) execED() int {
	op := c.fetchOp()
	c.incR()
	x, y, z := int(op>>6), int(op>>3&7), int(op&7)
	p, q := y>>1, y&1
	if x == 1 {
		switch z {
		case 0: // IN r,(C)
			port := c.BC()
			v := c.bus.In(port)
			c.WZ = port + 1
			if y != 6 {
				c.setReg8(y, 0, v)
			}
			c.setF(c.F&FlagC | sz53p[v])
			return 12
		case 1: // OUT (C),r
			port := c.BC()
			v := byte(0)
			if y != 6 {
				v = c.reg8(y, 0)
			}
			c.bus.Out(port, v)
			c.WZ = port + 1
			return 12
		case 2:
			if q == 0 {
				c.sbc16(c.rp(p, 0))
			} else {
				c.adc16(c.rp(p, 0))
			}
			return 15
		case 3:
			a := c.fetch16()
			if q == 0 {
				c.wr16(a, c.rp(p, 0))
			} else {
				c.setRP(p, 0, c.rd16(a))
			}
			c.WZ = a + 1
			return 20
		case 4: // NEG
			v := c.A
			c.A = 0
			c.A = c.sub8(v, 0)
			return 8
		case 5: // RETN, RETI
			c.PC = c.pop()
			c.WZ = c.PC
			c.IFF1 = c.IFF2
			return 14
		case 6:
			c.IM = [8]byte{0, 0, 1, 2, 0, 0, 1, 2}[y]
			return 8
		}
		switch y {
		case 0:
			c.I = c.A
			return 9
		case 1:
			c.R = c.A
			return 9
		case 2, 3: // LD A,I / LD A,R
			if y == 2 {
				c.A = c.I
			} else {
				c.A = c.R
			}
			f := c.F&FlagC | sz53[c.A]
			if c.IFF2 {
				f |= FlagPV
			}
			c.setF(f)
			return 9
		case 4: // RRD
			a := c.HL()
			m := c.rd(a)
			c.wr(a, c.A<<4|m>>4)
			c.A = c.A&0xF0 | m&0x0F
			c.setF(c.F&FlagC | sz53p[c.A])
			c.WZ = a + 1
			return 18
		case 5: // RLD
			a := c.HL()
			m := c.rd(a)
			c.wr(a, m<<4|c.A&0x0F)
			c.A = c.A&0xF0 | m>>4
			c.setF(c.F&FlagC | sz53p[c.A])
			c.WZ = a + 1
			return 18
		}
		return 8
	}
	if x == 2 && y >= 4 && z <= 3 {
		return c.block(y, z)
	}
	return 8 // the rest of ED is a two-byte NOP
}

// block runs LDI/CPI/INI/OUTI and their D and repeating forms.
func (c *CPU) block(y, z int) int {
	dec := y&1 != 0
	rep := y >= 6
	step := uint16(1)
	if dec {
		step = 0xFFFF
	}
	switch z {
	case 0: // LD
		v := c.rd(c.HL())
		c.wr(c.DE(), v)
		c.SetHL(c.HL() + step)
		c.SetDE(c.DE() + step)
		c.SetBC(c.BC() - 1)
		n := v + c.A
		f := c.F&(FlagS|FlagZ|FlagC) | n&FlagX | (n<<4)&FlagY
		if c.BC() != 0 {
			f |= FlagPV
		}
		c.setF(f)
		if rep && c.BC() != 0 {
			c.PC -= 2
			c.WZ = c.PC + 1
			return 21
		}
		return 16
	case 1: // CP
		v := c.rd(c.HL())
		r := c.A - v
		c.SetHL(c.HL() + step)
		c.SetBC(c.BC() - 1)
		c.WZ += step
		h := (c.A ^ v ^ r) & FlagH
		n := r
		if h != 0 {
			n--
		}
		f := c.F&FlagC | sz53[r]&(FlagS|FlagZ) | h | FlagN | n&FlagX | (n<<4)&FlagY
		if c.BC() != 0 {
			f |= FlagPV
		}
		c.setF(f)
		if rep && c.BC() != 0 && r != 0 {
			c.PC -= 2
			c.WZ = c.PC + 1
			return 21
		}
		return 16
	case 2: // IN
		v := c.bus.In(c.BC())
		c.WZ = c.BC() + step
		c.wr(c.HL(), v)
		c.B--
		c.SetHL(c.HL() + step)
		k := uint16(v) + uint16(c.C+byte(step))
		c.ioFlags(v, k)
	default: // OUT
		v := c.rd(c.HL())
		c.B--
		c.bus.Out(c.BC(), v)
		c.SetHL(c.HL() + step)
		c.WZ = c.BC() + step
		k := uint16(v) + uint16(c.L)
		c.ioFlags(v, k)
	}
	if rep && c.B != 0 {
		c.PC -= 2
		return 21
	}
	return 16
}

func (c *CPU) ioFlags(v byte, k uint16) {
	f := sz53[c.B]
	if v&0x80 != 0 {
		f |= FlagN
	}
	if k > 0xFF {
		f |= FlagH | FlagC
	}
	f |= sz53p[byte(k)&7^c.B] & FlagPV
	c.setF(f)
}
