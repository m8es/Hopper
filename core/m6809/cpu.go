// Package m6809 is a Motorola 6809 (6809E) processor.
package m6809

// Bus is the processor's memory.
type Bus interface {
	Read(a uint16) uint8
	Write(a uint16, v uint8)
}

// Interrupt lines, for Taken.
const (
	LineIRQ = iota
	LineFIRQ
	LineNMI
)

// Condition code bits.
const (
	FlagC = 1 << iota
	FlagV
	FlagZ
	FlagN
	FlagI // IRQ mask
	FlagH
	FlagF // FIRQ mask
	FlagE // entire state on the stack
)

// CPU is a 6809.
type CPU struct {
	A, B   uint8
	X, Y   uint16
	U, S   uint16
	PC     uint16
	DP, CC uint8

	// The interrupt lines (level): IRQ and FIRQ; NMI is taken on a rising
	// edge (and only after S has been loaded).
	IRQ, FIRQ, NMI bool

	Cycles uint64
	Bad    uint64 // undefined opcodes run
	BadAt  uint16 // where the last one was

	// Taken, if set, is told when an interrupt is taken (LineIRQ,
	// LineFIRQ or LineNMI): a board holding a line until acknowledged
	// lets it go then.
	Taken func(line int)

	bus     Bus
	cyc     int
	nmiLast bool
	nmiArm  bool
	waiting bool // CWAI: state pushed, waiting for an interrupt
	syncing bool // SYNC
}

// New makes a processor on bus; call Reset before running.
func New(bus Bus) *CPU { return &CPU{bus: bus} }

// Reset loads the program counter from the reset vector.
func (c *CPU) Reset() {
	c.DP = 0
	c.CC = FlagI | FlagF
	c.PC = c.r16(0xFFFE)
	c.nmiArm = false
	c.waiting, c.syncing = false, false
}

func (c *CPU) r8(a uint16) uint8 { return c.bus.Read(a) }
func (c *CPU) w8(a uint16, v uint8) {
	c.bus.Write(a, v)
}
func (c *CPU) r16(a uint16) uint16    { return uint16(c.r8(a))<<8 | uint16(c.r8(a+1)) }
func (c *CPU) w16(a uint16, v uint16) { c.w8(a, uint8(v>>8)); c.w8(a+1, uint8(v)) }

func (c *CPU) fetch() uint8 {
	v := c.r8(c.PC)
	c.PC++
	return v
}

func (c *CPU) fetch16() uint16 {
	v := c.r16(c.PC)
	c.PC += 2
	return v
}

// D is A:B.
func (c *CPU) D() uint16     { return uint16(c.A)<<8 | uint16(c.B) }
func (c *CPU) setD(v uint16) { c.A, c.B = uint8(v>>8), uint8(v) }

func (c *CPU) flag(f uint8, on bool) {
	if on {
		c.CC |= f
	} else {
		c.CC &^= f
	}
}

func (c *CPU) nz8(v uint8) {
	c.flag(FlagN, v&0x80 != 0)
	c.flag(FlagZ, v == 0)
}

func (c *CPU) nz16(v uint16) {
	c.flag(FlagN, v&0x8000 != 0)
	c.flag(FlagZ, v == 0)
}

func (c *CPU) push8(sp *uint16, v uint8) {
	*sp--
	c.w8(*sp, v)
}

func (c *CPU) push16(sp *uint16, v uint16) {
	c.push8(sp, uint8(v))
	c.push8(sp, uint8(v>>8))
}

func (c *CPU) pull8(sp *uint16) uint8 {
	v := c.r8(*sp)
	*sp++
	return v
}

func (c *CPU) pull16(sp *uint16) uint16 {
	hi := c.pull8(sp)
	return uint16(hi)<<8 | uint16(c.pull8(sp))
}

// pushAll stacks the entire state on S (E set).
func (c *CPU) pushAll() {
	c.CC |= FlagE
	c.push16(&c.S, c.PC)
	c.push16(&c.S, c.U)
	c.push16(&c.S, c.Y)
	c.push16(&c.S, c.X)
	c.push8(&c.S, c.DP)
	c.push8(&c.S, c.B)
	c.push8(&c.S, c.A)
	c.push8(&c.S, c.CC)
}

// interrupt takes a pending interrupt; it reports whether it did.
func (c *CPU) interrupt() bool {
	nmi := c.NMI && !c.nmiLast && c.nmiArm
	c.nmiLast = c.NMI
	line := -1
	defer func() {
		if line >= 0 && c.Taken != nil {
			c.Taken(line)
		}
	}()
	switch {
	case nmi:
		if !c.waiting {
			c.pushAll()
		}
		c.CC |= FlagI | FlagF
		c.PC = c.r16(0xFFFC)
		c.cyc += 19
		line = LineNMI
	case c.FIRQ && c.CC&FlagF == 0:
		if !c.waiting {
			c.CC &^= FlagE
			c.push16(&c.S, c.PC)
			c.push8(&c.S, c.CC)
			c.cyc += 10
		}
		c.CC |= FlagI | FlagF
		c.PC = c.r16(0xFFF6)
		line = LineFIRQ
	case c.IRQ && c.CC&FlagI == 0:
		if !c.waiting {
			c.pushAll()
			c.cyc += 19
		}
		c.CC |= FlagI
		c.PC = c.r16(0xFFF8)
		line = LineIRQ
	default:
		return false
	}
	c.waiting, c.syncing = false, false
	return true
}

// Step runs one instruction (or takes an interrupt) and returns its
// clock cycles.
func (c *CPU) Step() int {
	c.cyc = 0
	if c.syncing {
		if c.IRQ || c.FIRQ || c.NMI && !c.nmiLast {
			c.syncing = false
		} else {
			c.Cycles++
			return 1
		}
	}
	if c.interrupt() {
		c.Cycles += uint64(c.cyc)
		return c.cyc
	}
	if c.waiting {
		c.Cycles++
		return 1
	}
	at := c.PC
	bad := c.Bad
	defer func() {
		if c.Bad != bad {
			c.BadAt = at
		}
	}()
	op := c.fetch()
	switch op {
	case 0x10:
		c.page2(c.fetch())
	case 0x11:
		c.page3(c.fetch())
	default:
		c.exec(op)
	}
	if c.cyc == 0 {
		c.cyc = 2
	}
	c.Cycles += uint64(c.cyc)
	return c.cyc
}

// --- addressing ---

func (c *CPU) direct() uint16 { return uint16(c.DP)<<8 | uint16(c.fetch()) }
func (c *CPU) extended() uint16 {
	return c.fetch16()
}

func (c *CPU) indexReg(n uint8) *uint16 {
	switch n & 3 {
	case 0:
		return &c.X
	case 1:
		return &c.Y
	case 2:
		return &c.U
	}
	return &c.S
}

// indexed decodes an indexed postbyte and returns the effective address.
func (c *CPU) indexed() uint16 {
	pb := c.fetch()
	r := c.indexReg(pb >> 5)
	var ea uint16
	if pb&0x80 == 0 { // 5-bit offset
		off := int16(int8(pb<<3) >> 3)
		c.cyc++
		return *r + uint16(off)
	}
	switch pb & 0x0F {
	case 0x0: // ,R+
		ea = *r
		*r++
		c.cyc += 2
	case 0x1: // ,R++
		ea = *r
		*r += 2
		c.cyc += 3
	case 0x2: // ,-R
		*r--
		ea = *r
		c.cyc += 2
	case 0x3: // ,--R
		*r -= 2
		ea = *r
		c.cyc += 3
	case 0x4:
		ea = *r
	case 0x5:
		ea = *r + uint16(int16(int8(c.B)))
		c.cyc++
	case 0x6:
		ea = *r + uint16(int16(int8(c.A)))
		c.cyc++
	case 0x8:
		ea = *r + uint16(int16(int8(c.fetch())))
		c.cyc++
	case 0x9:
		ea = *r + c.fetch16()
		c.cyc += 4
	case 0xB:
		ea = *r + c.D()
		c.cyc += 4
	case 0xC:
		off := int16(int8(c.fetch()))
		ea = c.PC + uint16(off)
		c.cyc++
	case 0xD:
		off := c.fetch16()
		ea = c.PC + off
		c.cyc += 5
	case 0xF: // [n16]
		ea = c.fetch16()
		c.cyc += 2
	default:
		ea = *r
	}
	if pb&0x10 != 0 { // indirect
		ea = c.r16(ea)
		c.cyc += 3
	}
	return ea
}

// ea is the effective address of a memory operand by the opcode's mode
// (column bits 4-5: 0x10 direct, 0x20 indexed, 0x30 extended).
func (c *CPU) ea(op uint8) uint16 {
	switch op & 0x30 {
	case 0x10:
		c.cyc += 2
		return c.direct()
	case 0x20:
		c.cyc += 2
		return c.indexed()
	}
	c.cyc += 3
	return c.extended()
}

// operand8 is the 8-bit operand (immediate when column 0x00).
func (c *CPU) operand8(op uint8) uint8 {
	if op&0x30 == 0 {
		return c.fetch()
	}
	return c.r8(c.ea(op))
}

func (c *CPU) operand16(op uint8) uint16 {
	if op&0x30 == 0 {
		c.cyc++
		return c.fetch16()
	}
	c.cyc++
	return c.r16(c.ea(op))
}

// --- arithmetic ---

func (c *CPU) add8(a, b, carry uint8) uint8 {
	r := uint16(a) + uint16(b) + uint16(carry)
	v := uint8(r)
	c.flag(FlagH, (a^b^v)&0x10 != 0)
	c.flag(FlagC, r&0x100 != 0)
	c.flag(FlagV, (a^v)&(b^v)&0x80 != 0)
	c.nz8(v)
	return v
}

func (c *CPU) sub8(a, b, borrow uint8) uint8 {
	r := uint16(a) - uint16(b) - uint16(borrow)
	v := uint8(r)
	c.flag(FlagC, r&0x100 != 0)
	c.flag(FlagV, (a^b)&(a^v)&0x80 != 0)
	c.nz8(v)
	return v
}

func (c *CPU) add16(a, b uint16) uint16 {
	r := uint32(a) + uint32(b)
	v := uint16(r)
	c.flag(FlagC, r&0x10000 != 0)
	c.flag(FlagV, (a^v)&(b^v)&0x8000 != 0)
	c.nz16(v)
	return v
}

func (c *CPU) sub16(a, b uint16) uint16 {
	r := uint32(a) - uint32(b)
	v := uint16(r)
	c.flag(FlagC, r&0x10000 != 0)
	c.flag(FlagV, (a^b)&(a^v)&0x8000 != 0)
	c.nz16(v)
	return v
}

func (c *CPU) carry() uint8 { return c.CC & FlagC }

// rmw does the read-modify-write ops (NEG, COM, LSR, ROR, ASR, ASL, ROL,
// DEC, INC, TST, CLR) on v by the opcode's low nibble.
func (c *CPU) rmw(lo uint8, v uint8) (uint8, bool) {
	// the undocumented ones act as their neighbours (games run into them)
	switch lo {
	case 0x1:
		lo = 0x0
	case 0x2: // COM with the carry set, else NEG
		if c.CC&FlagC != 0 {
			lo = 0x3
		} else {
			lo = 0x0
		}
	case 0x5:
		lo = 0x4
	case 0xB:
		lo = 0xA
	case 0xE: // (only A and B reach here: 0x4E, 0x5E)
		lo = 0xF
	}
	switch lo {
	case 0x0: // NEG
		return c.sub8(0, v, 0), true
	case 0x3: // COM
		v = ^v
		c.nz8(v)
		c.flag(FlagV, false)
		c.flag(FlagC, true)
		return v, true
	case 0x4: // LSR
		c.flag(FlagC, v&1 != 0)
		v >>= 1
		c.nz8(v)
		return v, true
	case 0x6: // ROR
		cin := c.CC & FlagC
		c.flag(FlagC, v&1 != 0)
		v = v>>1 | cin<<7
		c.nz8(v)
		return v, true
	case 0x7: // ASR
		c.flag(FlagC, v&1 != 0)
		v = uint8(int8(v) >> 1)
		c.nz8(v)
		return v, true
	case 0x8: // ASL
		c.flag(FlagC, v&0x80 != 0)
		c.flag(FlagV, (v^v<<1)&0x80 != 0)
		v <<= 1
		c.nz8(v)
		return v, true
	case 0x9: // ROL
		cin := c.CC & FlagC
		c.flag(FlagC, v&0x80 != 0)
		c.flag(FlagV, (v^v<<1)&0x80 != 0)
		v = v<<1 | cin
		c.nz8(v)
		return v, true
	case 0xA: // DEC
		c.flag(FlagV, v == 0x80)
		v--
		c.nz8(v)
		return v, true
	case 0xC: // INC
		c.flag(FlagV, v == 0x7F)
		v++
		c.nz8(v)
		return v, true
	case 0xD: // TST
		c.nz8(v)
		c.flag(FlagV, false)
		return v, false
	case 0xF: // CLR
		c.CC &^= FlagN | FlagV | FlagC
		c.CC |= FlagZ
		return 0, true
	}
	c.Bad++
	return v, false
}

// --- registers by number (TFR/EXG) ---

func (c *CPU) getReg(n uint8) uint16 {
	switch n {
	case 0:
		return c.D()
	case 1:
		return c.X
	case 2:
		return c.Y
	case 3:
		return c.U
	case 4:
		return c.S
	case 5:
		return c.PC
	case 8:
		return 0xFF00 | uint16(c.A)
	case 9:
		return 0xFF00 | uint16(c.B)
	case 0xA:
		return 0xFF00 | uint16(c.CC)
	case 0xB:
		return 0xFF00 | uint16(c.DP)
	}
	return 0xFFFF
}

func (c *CPU) setReg(n uint8, v uint16) {
	switch n {
	case 0:
		c.setD(v)
	case 1:
		c.X = v
	case 2:
		c.Y = v
	case 3:
		c.U = v
	case 4:
		c.S = v
		c.nmiArm = true
	case 5:
		c.PC = v
	case 8:
		c.A = uint8(v)
	case 9:
		c.B = uint8(v)
	case 0xA:
		c.CC = uint8(v)
	case 0xB:
		c.DP = uint8(v)
	}
}

func (c *CPU) branch(cond bool, long bool) {
	var off uint16
	if long {
		off = c.fetch16()
		c.cyc += 5
		if cond {
			c.cyc++
		}
	} else {
		off = uint16(int16(int8(c.fetch())))
		c.cyc += 3
	}
	if cond {
		c.PC += off
	}
}

func (c *CPU) cond(n uint8) bool {
	cc := c.CC
	z, n1, v, cy := cc&FlagZ != 0, cc&FlagN != 0, cc&FlagV != 0, cc&FlagC != 0
	switch n & 0xF {
	case 0x0:
		return true
	case 0x1:
		return false
	case 0x2: // HI
		return !cy && !z
	case 0x3: // LS
		return cy || z
	case 0x4: // CC
		return !cy
	case 0x5: // CS
		return cy
	case 0x6: // NE
		return !z
	case 0x7: // EQ
		return z
	case 0x8: // VC
		return !v
	case 0x9: // VS
		return v
	case 0xA: // PL
		return !n1
	case 0xB: // MI
		return n1
	case 0xC: // GE
		return n1 == v
	case 0xD: // LT
		return n1 != v
	case 0xE: // GT
		return !z && n1 == v
	}
	return z || n1 != v // LE
}

// pshpul does PSHS/PULS/PSHU/PULU: the postbyte picks the registers.
func (c *CPU) pshpul(op uint8) {
	pb := c.fetch()
	c.cyc += 5
	sp, other := &c.S, &c.U
	if op&2 != 0 {
		sp, other = &c.U, &c.S
	}
	if op&1 == 0 { // push: PC, U/S, Y, X, DP, B, A, CC
		if pb&0x80 != 0 {
			c.push16(sp, c.PC)
			c.cyc += 2
		}
		if pb&0x40 != 0 {
			c.push16(sp, *other)
			c.cyc += 2
		}
		if pb&0x20 != 0 {
			c.push16(sp, c.Y)
			c.cyc += 2
		}
		if pb&0x10 != 0 {
			c.push16(sp, c.X)
			c.cyc += 2
		}
		if pb&0x08 != 0 {
			c.push8(sp, c.DP)
			c.cyc++
		}
		if pb&0x04 != 0 {
			c.push8(sp, c.B)
			c.cyc++
		}
		if pb&0x02 != 0 {
			c.push8(sp, c.A)
			c.cyc++
		}
		if pb&0x01 != 0 {
			c.push8(sp, c.CC)
			c.cyc++
		}
		return
	}
	if pb&0x01 != 0 {
		c.CC = c.pull8(sp)
		c.cyc++
	}
	if pb&0x02 != 0 {
		c.A = c.pull8(sp)
		c.cyc++
	}
	if pb&0x04 != 0 {
		c.B = c.pull8(sp)
		c.cyc++
	}
	if pb&0x08 != 0 {
		c.DP = c.pull8(sp)
		c.cyc++
	}
	if pb&0x10 != 0 {
		c.X = c.pull16(sp)
		c.cyc += 2
	}
	if pb&0x20 != 0 {
		c.Y = c.pull16(sp)
		c.cyc += 2
	}
	if pb&0x40 != 0 {
		*other = c.pull16(sp)
		c.cyc += 2
	}
	if pb&0x80 != 0 {
		c.PC = c.pull16(sp)
		c.cyc += 2
	}
	if op&2 == 0 {
		c.nmiArm = true
	}
}

func (c *CPU) exec(op uint8) {
	switch {
	case op < 0x10, op >= 0x40 && op < 0x80: // read-modify-write
		lo := op & 0x0F
		switch op & 0xF0 {
		case 0x40:
			c.A, _ = c.rmw(lo, c.A)
			return
		case 0x50:
			c.B, _ = c.rmw(lo, c.B)
			return
		}
		if lo == 0xE { // JMP
			var a uint16
			switch op & 0xF0 {
			case 0x00:
				a = c.direct()
				c.cyc = 3
			case 0x60:
				c.cyc = 1
				a = c.indexed()
				c.cyc += 2
			default:
				a = c.extended()
				c.cyc = 4
			}
			c.PC = a
			return
		}
		var a uint16
		switch op & 0xF0 {
		case 0x00:
			a = c.direct()
			c.cyc = 6
		case 0x60:
			c.cyc = 4
			a = c.indexed()
			c.cyc += 2
		default:
			a = c.extended()
			c.cyc = 7
		}
		v, write := c.rmw(lo, c.r8(a))
		if write {
			c.w8(a, v)
		}
		return
	case op >= 0x20 && op < 0x30:
		c.branch(c.cond(op), false)
		return
	case op >= 0x80:
		c.alu(op)
		return
	}
	switch op {
	case 0x12: // NOP
	case 0x13: // SYNC
		c.syncing = true
		c.cyc = 4
	case 0x16: // LBRA
		c.PC += c.fetch16()
		c.cyc = 5
	case 0x17: // LBSR
		off := c.fetch16()
		c.push16(&c.S, c.PC)
		c.PC += off
		c.cyc = 9
	case 0x19: // DAA
		a := c.A
		var adj uint8
		cy := c.CC&FlagC != 0
		if a&0x0F > 9 || c.CC&FlagH != 0 {
			adj |= 0x06
		}
		if a > 0x99 || cy || a&0xF0 > 0x80 && a&0x0F > 9 {
			adj |= 0x60
			cy = true
		}
		r := uint16(a) + uint16(adj)
		c.A = uint8(r)
		c.nz8(c.A)
		c.flag(FlagC, cy || r&0x100 != 0)
		c.flag(FlagV, false)
	case 0x1A: // ORCC
		c.CC |= c.fetch()
		c.cyc = 3
	case 0x1C: // ANDCC
		c.CC &= c.fetch()
		c.cyc = 3
	case 0x1D: // SEX
		if c.B&0x80 != 0 {
			c.A = 0xFF
		} else {
			c.A = 0
		}
		c.nz16(c.D())
		c.flag(FlagV, false)
	case 0x1E, 0x1F: // EXG, TFR
		pb := c.fetch()
		s, d := pb>>4, pb&0xF
		if op == 0x1E {
			vs, vd := c.getReg(s), c.getReg(d)
			c.setReg(s, vd)
			c.setReg(d, vs)
			c.cyc = 8
		} else {
			c.setReg(d, c.getReg(s))
			c.cyc = 6
		}
	case 0x30, 0x31: // LEAX, LEAY
		c.cyc = 4
		a := c.indexed()
		if op == 0x30 {
			c.X = a
		} else {
			c.Y = a
		}
		c.flag(FlagZ, a == 0)
	case 0x32: // LEAS
		c.cyc = 4
		c.S = c.indexed()
		c.nmiArm = true
	case 0x33: // LEAU
		c.cyc = 4
		c.U = c.indexed()
	case 0x34, 0x35, 0x36, 0x37:
		c.pshpul(op)
	case 0x39: // RTS
		c.PC = c.pull16(&c.S)
		c.cyc = 5
	case 0x3A: // ABX
		c.X += uint16(c.B)
		c.cyc = 3
	case 0x3B: // RTI
		c.CC = c.pull8(&c.S)
		c.cyc = 6
		if c.CC&FlagE != 0 {
			c.A = c.pull8(&c.S)
			c.B = c.pull8(&c.S)
			c.DP = c.pull8(&c.S)
			c.X = c.pull16(&c.S)
			c.Y = c.pull16(&c.S)
			c.U = c.pull16(&c.S)
			c.cyc += 9
		}
		c.PC = c.pull16(&c.S)
	case 0x3C: // CWAI
		c.CC &= c.fetch()
		c.pushAll()
		c.waiting = true
		c.cyc = 20
	case 0x3D: // MUL
		r := uint16(c.A) * uint16(c.B)
		c.setD(r)
		c.flag(FlagZ, r == 0)
		c.flag(FlagC, r&0x80 != 0)
		c.cyc = 11
	case 0x3F: // SWI
		c.pushAll()
		c.CC |= FlagI | FlagF
		c.PC = c.r16(0xFFFA)
		c.cyc = 19
	default:
		c.Bad++
	}
}

// alu does the 0x80-0xFF accumulator and 16-bit register ops.
func (c *CPU) alu(op uint8) {
	b := op&0x40 != 0 // B side
	acc := &c.A
	if b {
		acc = &c.B
	}
	c.cyc = 2
	switch op & 0x0F {
	case 0x0: // SUB
		*acc = c.sub8(*acc, c.operand8(op), 0)
	case 0x1: // CMP
		c.sub8(*acc, c.operand8(op), 0)
	case 0x2: // SBC
		*acc = c.sub8(*acc, c.operand8(op), c.carry())
	case 0x3: // SUBD / ADDD
		v := c.operand16(op)
		if b {
			c.setD(c.add16(c.D(), v))
		} else {
			c.setD(c.sub16(c.D(), v))
		}
		c.cyc++
	case 0x4: // AND
		*acc &= c.operand8(op)
		c.nz8(*acc)
		c.flag(FlagV, false)
	case 0x5: // BIT
		c.nz8(*acc & c.operand8(op))
		c.flag(FlagV, false)
	case 0x6: // LD
		*acc = c.operand8(op)
		c.nz8(*acc)
		c.flag(FlagV, false)
	case 0x7: // ST
		if op&0x30 == 0 {
			c.Bad++
			return
		}
		c.w8(c.ea(op), *acc)
		c.nz8(*acc)
		c.flag(FlagV, false)
	case 0x8: // EOR
		*acc ^= c.operand8(op)
		c.nz8(*acc)
		c.flag(FlagV, false)
	case 0x9: // ADC
		*acc = c.add8(*acc, c.operand8(op), c.carry())
	case 0xA: // OR
		*acc |= c.operand8(op)
		c.nz8(*acc)
		c.flag(FlagV, false)
	case 0xB: // ADD
		*acc = c.add8(*acc, c.operand8(op), 0)
	case 0xC: // CMPX / LDD
		v := c.operand16(op)
		if b {
			c.setD(v)
			c.nz16(v)
			c.flag(FlagV, false)
		} else {
			c.sub16(c.X, v)
			c.cyc++
		}
	case 0xD: // BSR, JSR / STD
		if b {
			if op&0x30 == 0 {
				c.Bad++
				return
			}
			c.cyc++
			c.w16(c.ea(op), c.D())
			c.nz16(c.D())
			c.flag(FlagV, false)
			return
		}
		if op == 0x8D { // BSR
			off := uint16(int16(int8(c.fetch())))
			c.push16(&c.S, c.PC)
			c.PC += off
			c.cyc = 7
			return
		}
		a := c.ea(op)
		c.push16(&c.S, c.PC)
		c.PC = a
		c.cyc += 3
	case 0xE: // LDX / LDU
		v := c.operand16(op)
		if b {
			c.U = v
		} else {
			c.X = v
		}
		c.nz16(v)
		c.flag(FlagV, false)
	case 0xF: // STX / STU
		if op&0x30 == 0 {
			c.Bad++
			return
		}
		v := c.X
		if b {
			v = c.U
		}
		c.cyc++
		c.w16(c.ea(op), v)
		c.nz16(v)
		c.flag(FlagV, false)
	}
}

// page2 is the 0x10 prefix: long branches, SWI2, CMPD, CMPY, LDY, STY,
// LDS, STS.
func (c *CPU) page2(op uint8) {
	c.cyc = 1
	switch {
	case op >= 0x21 && op < 0x30:
		c.branch(c.cond(op), true)
		return
	case op == 0x3F: // SWI2
		c.pushAll()
		c.PC = c.r16(0xFFF4)
		c.cyc = 20
		return
	}
	switch op & 0xCF {
	case 0x83: // CMPD
		c.cyc += 3
		c.sub16(c.D(), c.operand16(op))
	case 0x8C: // CMPY
		c.cyc += 3
		c.sub16(c.Y, c.operand16(op))
	case 0x8E: // LDY
		c.cyc += 2
		c.Y = c.operand16(op)
		c.nz16(c.Y)
		c.flag(FlagV, false)
	case 0x8F: // STY
		if op&0x30 == 0 {
			c.Bad++
			return
		}
		c.cyc += 3
		c.w16(c.ea(op), c.Y)
		c.nz16(c.Y)
		c.flag(FlagV, false)
	case 0xCE: // LDS
		c.cyc += 2
		c.S = c.operand16(op)
		c.nz16(c.S)
		c.flag(FlagV, false)
		c.nmiArm = true
	case 0xCF: // STS
		if op&0x30 == 0 {
			c.Bad++
			return
		}
		c.cyc += 3
		c.w16(c.ea(op), c.S)
		c.nz16(c.S)
		c.flag(FlagV, false)
	default:
		c.Bad++
	}
}

// page3 is the 0x11 prefix: SWI3, CMPU, CMPS.
func (c *CPU) page3(op uint8) {
	c.cyc = 1
	if op == 0x3F { // SWI3
		c.pushAll()
		c.PC = c.r16(0xFFF2)
		c.cyc = 20
		return
	}
	switch op & 0xCF {
	case 0x83: // CMPU
		c.cyc += 3
		c.sub16(c.U, c.operand16(op))
	case 0x8C: // CMPS
		c.cyc += 3
		c.sub16(c.S, c.operand16(op))
	default:
		c.Bad++
	}
}
