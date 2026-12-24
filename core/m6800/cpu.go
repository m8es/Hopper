// Package m6800 is a Motorola 6800 processor (also the 6802 and 6808,
// which add only a clock and RAM).
package m6800

// Bus is the processor's memory.
type Bus interface {
	Read(a uint16) uint8
	Write(a uint16, v uint8)
}

// Condition code bits. The top two always read as set.
const (
	FlagC = 1 << iota
	FlagV
	FlagZ
	FlagN
	FlagI // IRQ mask
	FlagH
)

// CPU is a 6800.
type CPU struct {
	A, B uint8
	X, S uint16
	PC   uint16
	CC   uint8

	// The interrupt lines: IRQ is a level, NMI is taken on a rising edge.
	IRQ, NMI bool

	Bad   uint64 // undefined opcodes run
	BadAt uint16 // where the last one was

	bus     Bus
	nmiLast bool
	waiting bool // WAI: state pushed, waiting for an interrupt
}

// New makes a processor on bus; call Reset before running.
func New(bus Bus) *CPU { return &CPU{bus: bus} }

// Reset loads the program counter from the reset vector.
func (c *CPU) Reset() {
	c.CC = FlagI
	c.waiting = false
	c.nmiLast = c.NMI
	c.PC = c.r16(0xFFFE)
}

func (c *CPU) r16(a uint16) uint16 {
	return uint16(c.bus.Read(a))<<8 | uint16(c.bus.Read(a+1))
}

func (c *CPU) w16(a uint16, v uint16) {
	c.bus.Write(a, uint8(v>>8))
	c.bus.Write(a+1, uint8(v))
}

func (c *CPU) fetch() uint8 {
	v := c.bus.Read(c.PC)
	c.PC++
	return v
}

func (c *CPU) fetch16() uint16 {
	v := c.r16(c.PC)
	c.PC += 2
	return v
}

func (c *CPU) push(v uint8) {
	c.bus.Write(c.S, v)
	c.S--
}

func (c *CPU) pull() uint8 {
	c.S++
	return c.bus.Read(c.S)
}

func (c *CPU) push16(v uint16) {
	c.push(uint8(v))
	c.push(uint8(v >> 8))
}

func (c *CPU) pull16() uint16 {
	hi := c.pull()
	return uint16(hi)<<8 | uint16(c.pull())
}

func (c *CPU) pushAll() {
	c.push16(c.PC)
	c.push16(c.X)
	c.push(c.A)
	c.push(c.B)
	c.push(c.CC | 0xC0)
}

func (c *CPU) flag(f uint8, on bool) {
	if on {
		c.CC |= f
	} else {
		c.CC &^= f
	}
}

func (c *CPU) nz(v uint8) {
	c.flag(FlagN, v&0x80 != 0)
	c.flag(FlagZ, v == 0)
}

// logic sets the flags of a load, a store or a logical operation.
func (c *CPU) logic(v uint8) uint8 {
	c.nz(v)
	c.CC &^= FlagV
	return v
}

func (c *CPU) logic16(v uint16) {
	c.flag(FlagN, v&0x8000 != 0)
	c.flag(FlagZ, v == 0)
	c.CC &^= FlagV
}

func (c *CPU) add(a, b, carry uint8) uint8 {
	r := uint16(a) + uint16(b) + uint16(carry)
	v := uint8(r)
	c.flag(FlagH, (a^b^v)&0x10 != 0)
	c.flag(FlagC, r&0x100 != 0)
	c.flag(FlagV, (a^v)&(b^v)&0x80 != 0)
	c.nz(v)
	return v
}

func (c *CPU) sub(a, b, borrow uint8) uint8 {
	r := uint16(a) - uint16(b) - uint16(borrow)
	v := uint8(r)
	c.flag(FlagC, r&0x100 != 0)
	c.flag(FlagV, (a^b)&(a^v)&0x80 != 0)
	c.nz(v)
	return v
}

// interrupt goes through a vector; the state may be on the stack already.
func (c *CPU) interrupt(vector uint16) int {
	n := 12
	if c.waiting {
		n = 4
	} else {
		c.pushAll()
	}
	c.waiting = false
	c.CC |= FlagI
	c.PC = c.r16(vector)
	return n
}

// Step runs one instruction (or takes an interrupt) and returns its clock
// cycles.
func (c *CPU) Step() int {
	nmi := c.NMI && !c.nmiLast
	c.nmiLast = c.NMI
	switch {
	case nmi:
		return c.interrupt(0xFFFC)
	case c.IRQ && c.CC&FlagI == 0:
		return c.interrupt(0xFFF8)
	case c.waiting:
		return 1
	}
	op := c.fetch()
	switch {
	case op >= 0x80:
		return c.alu(op)
	case op >= 0x40:
		return c.modify(op)
	case op >= 0x20 && op < 0x30:
		off := uint16(int16(int8(c.fetch())))
		if op != 0x21 && c.cond(op) {
			c.PC += off
		} else if op == 0x21 { // there is no BRN
			c.bad()
		}
		return 4
	}
	return c.inherent(op)
}

func (c *CPU) bad() {
	c.Bad++
	c.BadAt = c.PC - 1
}

func (c *CPU) cond(op uint8) bool {
	n, z := c.CC&FlagN != 0, c.CC&FlagZ != 0
	v, cy := c.CC&FlagV != 0, c.CC&FlagC != 0
	var on bool
	switch op >> 1 & 7 {
	case 0: // BRA
		return true
	case 1: // BHI, BLS
		on = !cy && !z
	case 2: // BCC, BCS
		on = !cy
	case 3: // BNE, BEQ
		on = !z
	case 4: // BVC, BVS
		on = !v
	case 5: // BPL, BMI
		on = !n
	case 6: // BGE, BLT
		on = n == v
	case 7: // BGT, BLE
		on = !z && n == v
	}
	return on == (op&1 == 0)
}

func (c *CPU) inherent(op uint8) int {
	switch op {
	case 0x01: // NOP
	case 0x06: // TAP
		c.CC = c.A & 0x3F
	case 0x07: // TPA
		c.A = c.CC | 0xC0
	case 0x08: // INX
		c.X++
		c.flag(FlagZ, c.X == 0)
		return 4
	case 0x09: // DEX
		c.X--
		c.flag(FlagZ, c.X == 0)
		return 4
	case 0x0A, 0x0B: // CLV, SEV
		c.flag(FlagV, op&1 != 0)
	case 0x0C, 0x0D: // CLC, SEC
		c.flag(FlagC, op&1 != 0)
	case 0x0E, 0x0F: // CLI, SEI
		c.flag(FlagI, op&1 != 0)
	case 0x10: // SBA
		c.A = c.sub(c.A, c.B, 0)
	case 0x11: // CBA
		c.sub(c.A, c.B, 0)
	case 0x16: // TAB
		c.B = c.logic(c.A)
	case 0x17: // TBA
		c.A = c.logic(c.B)
	case 0x19: // DAA
		c.daa()
	case 0x1B: // ABA
		c.A = c.add(c.A, c.B, 0)
	case 0x30: // TSX
		c.X = c.S + 1
		return 4
	case 0x31: // INS
		c.S++
		return 4
	case 0x32: // PULA
		c.A = c.pull()
		return 4
	case 0x33: // PULB
		c.B = c.pull()
		return 4
	case 0x34: // DES
		c.S--
		return 4
	case 0x35: // TXS
		c.S = c.X - 1
		return 4
	case 0x36: // PSHA
		c.push(c.A)
		return 4
	case 0x37: // PSHB
		c.push(c.B)
		return 4
	case 0x39: // RTS
		c.PC = c.pull16()
		return 5
	case 0x3B: // RTI
		c.CC = c.pull() & 0x3F
		c.B = c.pull()
		c.A = c.pull()
		c.X = c.pull16()
		c.PC = c.pull16()
		return 10
	case 0x3E: // WAI
		c.pushAll()
		c.waiting = true
		return 9
	case 0x3F: // SWI
		c.pushAll()
		c.CC |= FlagI
		c.PC = c.r16(0xFFFA)
		return 12
	default:
		c.bad()
	}
	return 2
}

func (c *CPU) daa() {
	a, adj := c.A, uint8(0)
	carry := c.CC&FlagC != 0
	if a&0x0F > 9 || c.CC&FlagH != 0 {
		adj = 0x06
	}
	if a > 0x99 || carry {
		adj |= 0x60
		carry = true
	}
	c.A = c.logic(a + adj)
	c.flag(FlagC, carry)
}

// modify is the operations on A (4x), B (5x), or memory indexed (6x) or
// extended (7x).
func (c *CPU) modify(op uint8) int {
	var a uint16
	var v uint8
	cyc := 2
	switch op >> 4 {
	case 4:
		v = c.A
	case 5:
		v = c.B
	case 6:
		a = c.X + uint16(c.fetch())
		cyc = 7
	case 7:
		a = c.fetch16()
		cyc = 6
	}
	if op&15 == 0xE && op >= 0x60 { // JMP
		c.PC = a
		return cyc - 3
	}
	if op >= 0x60 {
		v = c.bus.Read(a)
	}
	shift := func(r uint8, out bool) uint8 {
		c.nz(r)
		c.flag(FlagC, out)
		c.flag(FlagV, out != (r&0x80 != 0))
		return r
	}
	carry := c.CC & FlagC
	switch op & 15 {
	case 0x0: // NEG
		v = c.sub(0, v, 0)
	case 0x3: // COM
		v = c.logic(^v)
		c.CC |= FlagC
	case 0x4: // LSR
		v = shift(v>>1, v&1 != 0)
	case 0x6: // ROR
		v = shift(v>>1|carry<<7, v&1 != 0)
	case 0x7: // ASR
		v = shift(v>>1|v&0x80, v&1 != 0)
	case 0x8: // ASL
		v = shift(v<<1, v&0x80 != 0)
	case 0x9: // ROL
		v = shift(v<<1|carry, v&0x80 != 0)
	case 0xA: // DEC
		c.flag(FlagV, v == 0x80)
		v--
		c.nz(v)
	case 0xC: // INC
		c.flag(FlagV, v == 0x7F)
		v++
		c.nz(v)
	case 0xD: // TST
		c.logic(v)
		c.CC &^= FlagC
		return cyc
	case 0xF: // CLR
		v = c.logic(0)
		c.CC &^= FlagC
	default:
		c.bad()
		return cyc
	}
	switch op >> 4 {
	case 4:
		c.A = v
	case 5:
		c.B = v
	default:
		c.bus.Write(a, v)
	}
	return cyc
}

// alu is the operations between A (8x-Bx) or B (Cx-Fx) and an operand:
// immediate, direct, indexed or extended.
func (c *CPU) alu(op uint8) int {
	reg := &c.A
	second := op&0x40 != 0
	if second {
		reg = &c.B
	}
	mode, fn := op>>4&3, op&15
	if op == 0x8D { // BSR
		off := uint16(int16(int8(c.fetch())))
		c.push16(c.PC)
		c.PC += off
		return 8
	}
	wide := fn == 0xC || fn == 0xE
	store := fn == 0x7 || fn == 0xF
	if fn == 0xD && (second || mode < 2) || fn == 0xC && second || fn == 0x3 || store && mode == 0 {
		c.bad()
		return 2
	}
	var a uint16
	cyc := 2
	switch mode {
	case 0:
		a = c.PC
		c.PC++
		if wide {
			c.PC++
		}
	case 1:
		a = uint16(c.fetch())
		cyc = 3
	case 2:
		a = c.X + uint16(c.fetch())
		cyc = 5
	case 3:
		a = c.fetch16()
		cyc = 4
	}
	switch fn {
	case 0x7: // STA
		c.bus.Write(a, c.logic(*reg))
		return cyc + 1
	case 0xC: // CPX: the carry is left alone, N and V are the high bytes'
		m := c.r16(a)
		carry, half := c.CC&FlagC, c.CC&FlagH
		c.sub(uint8(c.X>>8), uint8(m>>8), 0)
		c.CC = c.CC&^(FlagC|FlagH) | carry | half
		c.flag(FlagZ, c.X == m)
		return cyc + 1
	case 0xD: // JSR
		c.push16(c.PC)
		c.PC = a
		if mode == 2 {
			return 8
		}
		return 9
	case 0xE: // LDS, LDX
		v := c.r16(a)
		c.logic16(v)
		if second {
			c.X = v
		} else {
			c.S = v
		}
		return cyc + 1
	case 0xF: // STS, STX
		v := c.S
		if second {
			v = c.X
		}
		c.logic16(v)
		c.w16(a, v)
		return cyc + 2
	}
	m := c.bus.Read(a)
	switch fn {
	case 0x0: // SUB
		*reg = c.sub(*reg, m, 0)
	case 0x1: // CMP
		c.sub(*reg, m, 0)
	case 0x2: // SBC
		*reg = c.sub(*reg, m, c.CC&FlagC)
	case 0x4: // AND
		*reg = c.logic(*reg & m)
	case 0x5: // BIT
		c.logic(*reg & m)
	case 0x6: // LDA
		*reg = c.logic(m)
	case 0x8: // EOR
		*reg = c.logic(*reg ^ m)
	case 0x9: // ADC
		*reg = c.add(*reg, m, c.CC&FlagC)
	case 0xA: // ORA
		*reg = c.logic(*reg | m)
	case 0xB: // ADD
		*reg = c.add(*reg, m, 0)
	}
	return cyc
}
