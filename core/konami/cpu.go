// Package konami is Konami's own 8-bit processor (the 052001, 052526 and
// 053248): a 6809 with other opcodes, 16-bit shifts and arithmetic, block
// moves, a wider multiply, a divide, and eight lines that an instruction
// sets, which boards use to bank their program.
package konami

// Bus is the processor's memory.
type Bus interface {
	Read(a uint16) uint8
	Write(a uint16, v uint8)
	// Lines is told what SETLINES puts on the eight output lines.
	Lines(v uint8)
}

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

	nzv  = FlagN | FlagZ | FlagV
	nzvc = nzv | FlagC
)

// CPU is one processor.
type CPU struct {
	A, B       uint8
	X, Y, U, S uint16
	PC         uint16
	DP, CC     uint8

	IRQ, FIRQ bool // the interrupt lines (level)

	Bad   uint64 // undefined opcodes run
	BadAt uint16 // where the last one was

	bus Bus
	cyc int
}

// New makes a processor on bus; call Reset before running.
func New(bus Bus) *CPU { return &CPU{bus: bus} }

// Reset loads the program counter from the reset vector.
func (c *CPU) Reset() {
	c.DP = 0
	c.CC |= FlagI | FlagF
	c.PC = c.r16(0xFFFE)
}

// --- the bus: a clock for each byte ---

func (c *CPU) r8(a uint16) uint8 {
	c.cyc++
	return c.bus.Read(a)
}

func (c *CPU) w8(a uint16, v uint8) {
	c.cyc++
	c.bus.Write(a, v)
}

func (c *CPU) r16(a uint16) uint16 {
	hi := c.r8(a)
	return uint16(hi)<<8 | uint16(c.r8(a+1))
}

func (c *CPU) w16(a, v uint16) {
	c.w8(a, uint8(v>>8))
	c.w8(a+1, uint8(v))
}

func (c *CPU) fetch() uint8 {
	c.PC++
	return c.r8(c.PC - 1)
}

func (c *CPU) fetch16() uint16 {
	hi := c.fetch()
	return uint16(hi)<<8 | uint16(c.fetch())
}

// D is A:B.
func (c *CPU) D() uint16     { return uint16(c.A)<<8 | uint16(c.B) }
func (c *CPU) setD(v uint16) { c.A, c.B = uint8(v>>8), uint8(v) }

// --- flags ---

func (c *CPU) flag(f uint8, on bool) {
	if on {
		c.CC |= f
	} else {
		c.CC &^= f
	}
}

// flags sets those in mask from r = a+b or a-b, which hi is the sign bit of.
func (c *CPU) flags(mask uint8, hi, a, b, r uint32) {
	c.CC &^= mask
	f := uint8(0)
	if (a^b^r)&0x10 != 0 {
		f |= FlagH
	}
	if r&hi != 0 {
		f |= FlagN
	}
	if r&(2*hi-1) == 0 {
		f |= FlagZ
	}
	if (a^b^r^r>>1)&hi != 0 {
		f |= FlagV
	}
	if r&(2*hi) != 0 {
		f |= FlagC
	}
	c.CC |= f & mask
}

func (c *CPU) carry() uint32 { return uint32(c.CC & FlagC) }

// --- the stack ---

const (
	whole   = 0xFF
	partial = 0x81
)

// push stacks the registers in set, on S or U.
func (c *CPU) push(sp, other *uint16, set uint8) {
	put := func(v uint8) { *sp--; c.w8(*sp, v) }
	put16 := func(v uint16) { put(uint8(v)); put(uint8(v >> 8)) }
	if set&0x80 != 0 {
		put16(c.PC)
	}
	if set&0x40 != 0 {
		put16(*other)
	}
	if set&0x20 != 0 {
		put16(c.Y)
	}
	if set&0x10 != 0 {
		put16(c.X)
	}
	if set&0x08 != 0 {
		put(c.DP)
	}
	if set&0x04 != 0 {
		put(c.B)
	}
	if set&0x02 != 0 {
		put(c.A)
	}
	if set&0x01 != 0 {
		put(c.CC)
	}
}

func (c *CPU) pull(sp, other *uint16, set uint8) {
	get := func() uint8 { *sp++; return c.r8(*sp - 1) }
	get16 := func() uint16 { hi := get(); return uint16(hi)<<8 | uint16(get()) }
	if set&0x01 != 0 {
		c.CC = get()
	}
	if set&0x02 != 0 {
		c.A = get()
	}
	if set&0x04 != 0 {
		c.B = get()
	}
	if set&0x08 != 0 {
		c.DP = get()
	}
	if set&0x10 != 0 {
		c.X = get16()
	}
	if set&0x20 != 0 {
		c.Y = get16()
	}
	if set&0x40 != 0 {
		*other = get16()
	}
	if set&0x80 != 0 {
		c.PC = get16()
	}
	c.cyc++
}

func (c *CPU) interrupt() bool {
	var vector uint16
	c.cyc += 3
	switch {
	case c.FIRQ && c.CC&FlagF == 0:
		c.CC &^= FlagE
		c.push(&c.S, &c.U, partial)
		c.CC |= FlagI | FlagF
		vector = 0xFFF6
	case c.IRQ && c.CC&FlagI == 0:
		c.CC |= FlagE
		c.push(&c.S, &c.U, whole)
		c.CC |= FlagI
		vector = 0xFFF8
	default:
		c.cyc = 0
		return false
	}
	c.PC = c.r16(vector)
	c.cyc += 2
	return true
}

// Step runs one instruction (or takes an interrupt) and returns its clock
// cycles. The block instructions run to their end.
func (c *CPU) Step() int {
	c.cyc = 0
	if !c.interrupt() {
		c.exec(c.fetch())
	}
	return c.cyc
}

// --- addressing ---

// indexed works out the address that a postbyte asks for.
func (c *CPU) indexed() uint16 {
	post := c.fetch()
	var a uint16
	switch post & 0xF7 {
	case 0x07:
		a = c.fetch16()
		c.cyc++
	case 0xC4:
		a = uint16(c.DP)<<8 | uint16(c.fetch())
		c.cyc++
	default:
		var r *uint16
		switch post & 0x70 {
		case 0x20:
			r = &c.X
		case 0x30:
			r = &c.Y
		case 0x50:
			r = &c.U
		case 0x60:
			r = &c.S
		case 0x70:
			r = &c.PC
		default:
			c.bad(c.PC - 1)
			return 0
		}
		a = *r
		c.cyc += 2
		switch post & 0x87 {
		case 0x00:
			*r++
		case 0x01:
			*r += 2
			c.cyc++
		case 0x02:
			*r--
			a = *r
		case 0x03:
			*r -= 2
			a = *r
			c.cyc++
		case 0x04:
			a += uint16(int8(c.fetch()))
		case 0x05:
			a += c.fetch16()
		case 0x06:
			c.cyc--
		case 0x80:
			a += uint16(int8(c.A))
		case 0x81:
			a += uint16(int8(c.B))
		case 0x87:
			a += c.D()
		default:
			c.bad(c.PC - 1)
			return 0
		}
	}
	if post&8 != 0 { // indirect
		a = c.r16(a)
		c.cyc++
	}
	return a
}

func (c *CPU) bad(at uint16) { c.Bad++; c.BadAt = at }

// reg is the register that a transfer names.
func (c *CPU) reg(n uint8) uint16 {
	switch n & 7 {
	case 0:
		return uint16(c.A)
	case 1:
		return uint16(c.B)
	case 2:
		return c.X
	case 3:
		return c.Y
	case 4:
		return c.S
	case 5:
		return c.U
	}
	return 0xFF
}

func (c *CPU) setReg(n uint8, v uint16) {
	switch n & 7 {
	case 0:
		c.A = uint8(v)
	case 1:
		c.B = uint8(v)
	case 2:
		c.X = v
	case 3:
		c.Y = v
	case 4:
		c.S = v
	case 5:
		c.U = v
	}
}

// --- the instructions ---

func (c *CPU) exec(op uint8) {
	switch {
	case op >= 0x10 && op < 0x38: // A and B with a byte: in fours
		r := &c.A
		if op&1 != 0 {
			r = &c.B
		}
		var v uint8
		if op&2 == 0 {
			v = c.fetch()
		} else {
			v = c.r8(c.indexed())
		}
		c.alu8(op>>2-4, r, v)
	case op >= 0x40 && op < 0x58:
		c.alu16(op)
	case op >= 0x60 && op < 0x80:
		c.branch(op&8 != 0, c.cond(op))
	case op >= 0x80 && op < 0xA3 && op != 0x8F && op != 0x9F: // in threes
		n := op - 0x80
		if op > 0x9F {
			n -= 2
		} else if op > 0x8F {
			n--
		}
		switch n % 3 {
		case 0:
			c.A = c.rmw8(n/3, c.A)
		case 1:
			c.B = c.rmw8(n/3, c.B)
		case 2:
			a := c.indexed()
			v := c.r8(a)
			v = c.rmw8(n/3, v)
			if n/3 == 5 { // TST only reads
				c.cyc++
			} else {
				c.w8(a, v)
			}
		}
	case op >= 0xA3 && op <= 0xA7:
		a := c.indexed()
		v := c.shift16(op-0xA3, c.r16(a))
		c.cyc++
		c.w16(a, v)
	case op >= 0xB8 && op <= 0xC1:
		c.shiftMany(op)
	case op >= 0xC2 && op <= 0xCB:
		c.rmw16(op)
	default:
		c.other(op)
	}
}

func (c *CPU) alu8(op uint8, r *uint8, v uint8) {
	a, b := uint32(*r), uint32(v)
	res, mask, keep := uint32(0), uint8(nzvc), true
	switch op {
	case 0: // LD
		res, mask = b, nzv
		a, b = 0, res
	case 1: // ADD
		res, mask = a+b, nzvc|FlagH
	case 2: // ADC
		res, mask = a+b+c.carry(), nzvc|FlagH
	case 3: // SUB
		res = a - b
	case 4: // SBC
		res = a - b - c.carry()
	case 5, 6: // AND, BIT
		res, mask, keep = a&b, nzv, op == 5
		a, b = 0, res
	case 7: // EOR
		res, mask = a^b, nzv
		a, b = 0, res
	case 8: // OR
		res, mask = a|b, nzv
		a, b = 0, res
	case 9: // CMP
		res, keep = a-b, false
	}
	c.flags(mask, 0x80, a, b, res)
	if mask == nzv {
		c.CC &^= FlagV
	}
	if keep {
		*r = uint8(res)
	}
}

// alu16 is 40 to 57: LD, CMP, ADD and SUB with a word.
func (c *CPU) alu16(op uint8) {
	var v uint16
	if op&1 == 0 {
		v = c.fetch16()
	} else {
		v = c.r16(c.indexed())
	}
	var r uint16
	set := func(uint16) {}
	at := func(p *uint16) { r, set = *p, func(v uint16) { *p = v } }
	which := op >> 1 & 0x1F
	if which < 5 || which >= 10 { // LD D X Y U S, ADD D, SUB D
		switch which {
		case 0, 10, 11:
			r, set = c.D(), c.setD
		case 1:
			at(&c.X)
		case 2:
			at(&c.Y)
		case 3:
			at(&c.U)
		case 4:
			at(&c.S)
		}
	} else { // CMP D X Y U S
		r = [5]uint16{c.D(), c.X, c.Y, c.U, c.S}[which-5]
	}
	if which < 5 {
		set(v)
		c.load16(v)
		return
	}
	c.cyc++
	res := uint32(r) - uint32(v)
	if which == 10 {
		res = uint32(r) + uint32(v)
	}
	c.flags(nzvc, 0x8000, uint32(r), uint32(v), res)
	if which >= 10 {
		set(uint16(res))
	}
}

// load16 sets the flags for a word loaded or stored.
func (c *CPU) load16(v uint16) {
	c.flag(FlagN, v&0x8000 != 0)
	c.flag(FlagZ, v == 0)
	c.CC &^= FlagV
}

// cond is whether a branch is taken; 8 of them, and with 10h their
// opposites.
func (c *CPU) cond(op uint8) bool {
	n, z, v, cy := c.CC&FlagN != 0, c.CC&FlagZ != 0, c.CC&FlagV != 0, c.CC&FlagC != 0
	var on bool
	switch op & 7 {
	case 0:
		on = true
	case 1:
		on = !cy && !z
	case 2:
		on = !cy
	case 3:
		on = !z
	case 4:
		on = !v
	case 5:
		on = !n
	case 6:
		on = n == v
	case 7:
		on = n == v && !z
	}
	return on == (op&0x10 == 0)
}

func (c *CPU) branch(long, taken bool) {
	var d uint16
	if long {
		d = c.fetch16()
		if taken {
			c.cyc++
		}
	} else {
		d = uint16(int8(c.fetch()))
	}
	c.cyc++
	if taken {
		c.PC += d
	}
}

// rmw8 is 80 to A2.
func (c *CPU) rmw8(op, v uint8) uint8 {
	c.cyc++
	x := uint32(v)
	var r uint32
	switch op {
	case 0: // CLR
		c.flags(nzvc, 0x80, 0, 0, 0)
	case 1: // COM
		r = uint32(^v)
		c.nz(0x80, r)
		c.CC = c.CC&^FlagV | FlagC
	case 2: // NEG
		r = -x
		c.flags(nzvc, 0x80, 0, x, r)
	case 3: // INC
		r = x + 1
		c.flags(nzv, 0x80, x, 1, r)
	case 4: // DEC
		r = x - 1
		c.flags(nzv, 0x80, x, 1, r)
	case 5: // TST
		c.nz(0x80, x)
		c.CC &^= FlagV
		return v
	default: // LSR ROR ASR ASL ROL
		r = c.shift(op-6, 0x80, x)
	}
	return uint8(r)
}

func (c *CPU) nz(hi, r uint32) {
	c.flag(FlagN, r&hi != 0)
	c.flag(FlagZ, r&(2*hi-1) == 0)
}

// shift moves v, whose sign bit is hi, by one: LSR, ROR, ASR, ASL, ROL.
func (c *CPU) shift(op uint8, hi, v uint32) uint32 {
	was := c.carry()
	if op >= 3 {
		r := v << 1
		if op == 4 {
			r |= was
		}
		c.flags(nzvc, hi, v, v, r)
		return r & (2*hi - 1)
	}
	r := v >> 1
	switch op {
	case 1:
		r |= was * hi
	case 2:
		r |= v & hi
	}
	c.nz(hi, r)
	c.flag(FlagC, v&1 != 0)
	return r
}

func (c *CPU) shift16(op uint8, v uint16) uint16 {
	return uint16(c.shift(op, 0x8000, uint32(v)))
}

// shiftMany shifts D by a count that follows, or a word in memory by A.
func (c *CPU) shiftMany(op uint8) {
	kind := [5]uint8{0, 1, 2, 3, 4}[(op-0xB8)>>1]
	n := c.A
	v, a := c.D(), uint16(0)
	if op&1 == 0 {
		n = c.fetch()
	} else {
		a = c.indexed()
		v = c.r16(a)
	}
	for ok := true; ok; ok = n != 0 { // a count of 0 is 256
		v = c.shift16(kind, v)
		c.cyc++
		n--
	}
	if op&1 == 0 {
		c.setD(v)
	} else {
		c.w16(a, v)
	}
}

// rmw16 is C2 to CB: CLR, NEG, INC, DEC and TST of a word.
func (c *CPU) rmw16(op uint8) {
	what := (op - 0xC2) >> 1
	v, a := c.D(), uint16(0)
	if op&1 != 0 {
		a = c.indexed()
		if what != 0 {
			v = c.r16(a)
		}
	}
	c.cyc++
	x := uint32(v)
	var r uint32
	switch what {
	case 0:
		c.flags(nzvc, 0x8000, 0, 0, 0)
	case 1:
		r = -x
		c.flags(nzvc, 0x8000, 0, x, r)
	case 2:
		r = x + 1
		c.flags(nzvc, 0x8000, x, 1, r)
	case 3:
		r = x - 1
		c.flags(nzvc, 0x8000, x, 1, r)
	case 4:
		c.load16(v)
		if op&1 != 0 {
			c.cyc++
		}
		return
	}
	if op&1 != 0 {
		c.w16(a, uint16(r))
	} else {
		c.setD(uint16(r))
	}
}

func (c *CPU) call(a uint16) {
	c.S -= 2
	c.w16(c.S, c.PC)
	c.PC = a
}

func (c *CPU) other(op uint8) {
	switch op {
	case 0x08, 0x09: // LEAX, LEAY
		a := c.indexed()
		if op == 0x08 {
			c.X = a
		} else {
			c.Y = a
		}
		c.flag(FlagZ, a == 0)
		c.cyc++
	case 0x0A:
		c.U = c.indexed()
		c.cyc++
	case 0x0B:
		c.S = c.indexed()
		c.cyc++
	case 0x0C, 0x0D: // PSHS, PSHU
		set := c.fetch()
		c.cyc += 3
		if op == 0x0C {
			c.push(&c.S, &c.U, set)
		} else {
			c.push(&c.U, &c.S, set)
		}
	case 0x0E, 0x0F: // PULS, PULU
		set := c.fetch()
		c.cyc += 2
		if op == 0x0E {
			c.pull(&c.S, &c.U, set)
		} else {
			c.pull(&c.U, &c.S, set)
		}
	case 0x38:
		c.bus.Lines(c.fetch())
	case 0x39:
		c.bus.Lines(c.r8(c.indexed()))
	case 0x3A, 0x3B: // STA, STB
		a, v := c.indexed(), c.A
		if op == 0x3B {
			v = c.B
		}
		c.nz(0x80, uint32(v))
		c.CC &^= FlagV
		c.w8(a, v)
	case 0x3C:
		c.CC &= c.fetch()
		c.cyc++
	case 0x3D:
		c.CC |= c.fetch()
		c.cyc++
	case 0x3E: // EXG
		n := c.fetch()
		a, b := c.reg(n), c.reg(n>>4)
		c.setReg(n, b)
		c.setReg(n>>4, a)
		c.cyc += 3
	case 0x3F: // TFR
		n := c.fetch()
		c.setReg(n>>4, c.reg(n))
		c.cyc += 2
	case 0x58, 0x59, 0x5A, 0x5B, 0x5C: // STD STX STY STU STS
		a := c.indexed()
		v := [5]uint16{c.D(), c.X, c.Y, c.U, c.S}[op-0x58]
		c.w16(a, v)
		c.load16(v)
	case 0x8F: // RTS
		c.cyc++
		c.pull(&c.S, &c.U, 0x80)
	case 0x9F: // RTI
		c.cyc++
		c.pull(&c.S, &c.U, 0x01)
		if c.CC&FlagE != 0 {
			c.pull(&c.S, &c.U, whole&^1)
		} else {
			c.pull(&c.S, &c.U, partial&^1)
		}
		c.cyc--
	case 0xA8: // JMP
		c.PC = c.indexed()
	case 0xA9: // JSR
		a := c.indexed()
		c.cyc += 2
		c.call(a)
	case 0xAA: // BSR
		d := uint16(int8(c.fetch()))
		c.cyc += 3
		c.call(c.PC + d)
	case 0xAB: // LBSR
		d := c.fetch16()
		c.cyc += 4
		c.call(c.PC + d)
	case 0xAC: // DECB; BNE
		r := uint32(c.B) - 1
		c.flags(nzv, 0x80, uint32(c.B), 1, r)
		c.B = uint8(r)
		c.cyc++
		c.branch(false, c.B != 0)
	case 0xAD: // DECX; BNE
		r := uint32(c.X) - 1
		c.flags(nzv, 0x8000, uint32(c.X), 1, r)
		c.X = uint16(r)
		c.cyc++
		c.branch(false, c.X != 0)
	case 0xAE: // NOP
		c.cyc++
	case 0xB0: // ABX
		c.X += uint16(c.B)
		c.cyc += 2
	case 0xB1:
		c.daa()
	case 0xB2: // SEX
		c.setD(uint16(int8(c.B)))
		c.nz(0x8000, uint32(c.D()))
		c.cyc++
	case 0xB3: // MUL
		c.setD(uint16(c.A) * uint16(c.B))
		c.flag(FlagZ, c.D() == 0)
		c.flag(FlagC, c.B&0x80 != 0)
		c.cyc += 10
	case 0xB4: // X times Y, in X:Y
		r := uint32(c.X) * uint32(c.Y)
		c.X, c.Y = uint16(r>>16), uint16(r)
		c.flag(FlagZ, r == 0)
		c.flag(FlagC, r&0x8000 != 0)
		c.cyc += 21
	case 0xB5: // X by B, the remainder in B
		var q, r uint16
		if d := uint16(c.B); d != 0 {
			q, r = c.X/d, c.X%d
		}
		c.X, c.B = q, uint8(r)
		c.flag(FlagZ, q == 0)
		c.flag(FlagC, q&0x80 != 0)
		c.cyc += 10
	case 0xB6: // U bytes from Y to X
		for c.U != 0 {
			c.move()
		}
	case 0xB7:
		c.move()
	case 0xCC, 0xCD: // ABSA, ABSB
		r := &c.A
		if op == 0xCD {
			r = &c.B
		}
		x := uint32(*r)
		y := x
		if x&0x80 != 0 {
			y = -x
		}
		c.flags(nzvc, 0x80, 0, x, y)
		*r = uint8(y)
	case 0xCE: // ABSD
		x := uint32(c.D())
		y := x
		if x&0x8000 != 0 {
			y = -x
		}
		c.flags(nzvc, 0x8000, 0, x, y)
		c.setD(uint16(y))
	case 0xCF, 0xD0: // fill U bytes at X with A, or words with D
		for ; c.U != 0; c.U-- {
			c.cyc++
			c.w8(c.X, c.A)
			c.X++
			if op == 0xD0 {
				c.w8(c.X, c.B)
				c.X++
			}
		}
	default:
		c.bad(c.PC - 1)
		c.cyc++
	}
}

func (c *CPU) move() {
	c.w8(c.X, c.r8(c.Y))
	c.X++
	c.Y++
	c.U--
}

func (c *CPU) daa() {
	hi, lo := c.A&0xF0, c.A&0x0F
	add := uint16(0)
	if lo > 9 || c.CC&FlagH != 0 {
		add |= 0x06
	}
	if hi > 0x90 || hi > 0x80 && lo > 9 || c.CC&FlagC != 0 {
		add |= 0x60
	}
	r := uint16(c.A) + add
	c.CC &^= FlagV
	if r&0x100 != 0 {
		c.CC |= FlagC
	}
	c.A = uint8(r)
	c.nz(0x80, uint32(c.A))
	c.cyc++
}
