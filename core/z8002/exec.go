package z8002

import "math/bits"

// exec runs the instruction op.
func (c *CPU) exec(op uint16) {
	lo, f := op&15, op>>4&15
	if op>>14 == 3 {
		c.short(op)
		return
	}
	k := op >> 8 & 0x3F
	switch {
	case k < 0x0C: // two operands, bytes at even codes
		size := sizeB + int(k&1)
		c.cyc = 7
		b := c.src(op, size, 2, 3)
		a := c.reg(lo, size)
		switch k >> 1 {
		case 0:
			a = c.add(a, b, 0, size)
		case 1:
			a = c.sub(a, b, 0, size)
		case 2:
			a = c.logic(a|b, size)
		case 3:
			a = c.logic(a&b, size)
		case 4:
			a = c.logic(a^b, size)
		case 5:
			c.cmp(a, b, 0, size)
			return
		}
		c.setReg(lo, size, a)
		return
	case k < 0x0E:
		c.single(op, sizeB+int(k&1))
		return
	case k < 0x10:
		c.epu(op)
		return
	case k >= 0x22 && k < 0x28:
		c.bitOp(op)
		return
	case k >= 0x28 && k < 0x2C: // INC, DEC
		size := sizeB + int(k&1)
		n := uint32(lo) + 1
		c.cyc = 11
		c.change(op, size, 7, func(v uint32) uint32 {
			keep := c.FCW & (FlagC | FlagDA | FlagH)
			if k < 0x2A {
				v = c.add(v, n, 0, size)
			} else {
				v = c.cmp(v, n, 0, size)
			}
			c.flags(FlagC|FlagDA|FlagH, keep)
			return v
		})
		return
	}
	switch op >> 14 {
	case modeReg:
		if k >= 0x30 {
			c.regOnly(op)
			return
		}
	case modeInd:
		if k >= 0x30 {
			c.relative(op)
			return
		}
	case modeAddr:
		if k >= 0x30 {
			c.indexed(op)
			return
		}
	}
	switch k {
	case 0x10: // CPL
		c.cyc = 14
		c.cmp(c.rl(lo), c.src(op, sizeL, 1, 6), 0, sizeL)
	case 0x12: // SUBL
		c.cyc = 14
		b := c.src(op, sizeL, 1, 6)
		c.setL(lo, c.sub(c.rl(lo), b, 0, sizeL))
	case 0x16: // ADDL
		c.cyc = 14
		b := c.src(op, sizeL, 1, 6)
		c.setL(lo, c.add(c.rl(lo), b, 0, sizeL))
	case 0x14: // LDL
		c.cyc = 11
		c.setL(lo, c.src(op, sizeL, 1, 6))
	case 0x11, 0x13: // PUSHL, PUSH: the stack is in bits 4-7, the source in 0-3
		size, long := sizeW, k == 0x11
		if long {
			size = sizeL
		}
		c.cyc = [2][4]int{{13, 14, 9}, {20, 21, 12}}[b2i(long)][op>>14]
		v := c.src(op&0xFF00|lo<<4|1, size, 0, 0) // counted above
		if op>>14 == modeAddr && lo != 0 {
			c.cyc-- // both kinds of address take the same here
		}
		if long {
			c.R[f] -= 4
			c.writeL(c.R[f], v)
		} else {
			c.push(f, uint16(v))
		}
	case 0x15, 0x17: // POPL, POP
		size, long := sizeW, k == 0x15
		if long {
			size = sizeL
		}
		c.cyc = [2][4]int{{12, 16, 8}, {19, 23, 12}}[b2i(long)][op>>14]
		if op>>14 == modeReg {
			v := c.load(c.R[f], size)
			c.R[f] += uint16(size)
			c.setReg(lo, size, v)
			return
		}
		a := c.ea(op&0xFF00|lo<<4, 0, 0)
		v := c.load(c.R[f], size)
		c.R[f] += uint16(size)
		c.store(a, size, v)
	case 0x18: // MULTL
		c.cyc = 282
		c.multL(lo, c.src(op, sizeL, 1, 0))
	case 0x19: // MULT
		c.cyc = 70
		b := int32(int16(c.src(op, sizeW, 1, 0)))
		if b == 0 {
			c.cyc -= 52
		}
		r := int32(int16(c.R[lo|1])) * b
		c.setL(lo, uint32(r))
		c.flags(czsv, zs(uint32(r), sizeL)|bit(r != int32(int16(r)), FlagC))
	case 0x1A: // DIVL
		c.cyc = 744
		c.divL(lo, c.src(op, sizeL, 1, 0))
	case 0x1B: // DIV
		c.cyc = 107
		c.divW(lo, uint16(c.src(op, sizeW, 1, 0)))
	case 0x1C:
		c.multiple(op)
	case 0x1D: // LDL to memory; in registers, not an instruction
		if op>>14 == modeReg {
			c.bad()
			return
		}
		c.cyc = 11
		c.writeL(c.ea(op, 3, 4), c.rl(lo))
	case 0x1E: // JP; RET
		if op>>14 == modeReg {
			c.cyc = 7
			if c.cond(lo) {
				c.cyc = 10
				c.PC = c.pop(15) &^ 1
			}
			return
		}
		c.cyc = 7
		a := c.R[f]
		if op>>14 == modeAddr {
			a = c.ea(op, 0, 1)
		}
		if c.cond(lo) {
			if op>>14 == modeInd {
				c.cyc = 10
			}
			c.PC = a &^ 1
		}
	case 0x1F: // CALL
		if op>>14 == modeReg {
			c.bad()
			return
		}
		c.cyc = 10
		a := c.ea(op, 2, 3)
		c.push(15, c.PC)
		c.PC = a &^ 1
	case 0x20, 0x21: // LD
		size := sizeB + int(k&1)
		c.cyc = 7
		c.setReg(lo, size, c.src(op, size, 2, 4))
	case 0x2C, 0x2D: // EX
		size := sizeB + int(k&1)
		c.cyc = 12
		r := c.reg(lo, size)
		if op>>14 == modeReg {
			c.cyc = 6
			v := c.reg(f, size)
			c.setReg(f, size, r)
			c.setReg(lo, size, v)
			return
		}
		a := c.ea(op, 3, 4)
		c.setReg(lo, size, c.load(a, size))
		c.store(a, size, r)
	case 0x2E, 0x2F: // LD to memory; TCC
		size := sizeB + int(k&1)
		if op>>14 == modeReg {
			c.cyc = 5
			if c.cond(lo) {
				c.setReg(f, size, c.reg(f, size)|1)
			}
			return
		}
		c.cyc = 8
		c.store(c.ea(op, 3, 4), size, c.reg(lo, size))
	default:
		c.bad()
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// bad is a code that isn't an instruction. What the chip does is not
// documented; here it does nothing.
func (c *CPU) bad() { c.cyc = max(c.cyc, 10) }

// epu is an instruction for the extended processing unit, which isn't
// there: FCW says whether to trap or to leave it to the unit.
func (c *CPU) epu(op uint16) {
	c.cyc = 10
	if c.FCW&EPA == 0 {
		c.cyc = 33
		c.trap(psEPU, op)
	}
}

// single is the group 0C, 0D: one operand, and what to do in bits 0-3.
func (c *CPU) single(op uint16, size int) {
	f, reg := op>>4&15, op>>14 == modeReg
	c.cyc = 12
	switch lo := op & 15; {
	case lo == 0: // COM
		c.change(op, size, 5, func(v uint32) uint32 { return c.logic(^v&all(size), size) })
	case lo == 2: // NEG
		c.change(op, size, 5, func(v uint32) uint32 {
			r := -v & all(size)
			c.flags(czsv, zs(r, size)|bit(r != 0, FlagC)|bit(r == top(size), FlagV))
			return r
		})
	case lo == 4: // TEST
		c.cyc = 8
		v := uint32(0)
		if reg {
			c.cyc = 7
			v = c.reg(f, size)
		} else {
			v = c.load(c.ea(op, 3, 4), size)
		}
		c.logic(v, size)
	case lo == 6: // TSET
		c.cyc = 11
		c.change(op, size, 4, func(v uint32) uint32 {
			c.flags(FlagS, bit(v&top(size) != 0, FlagS))
			return all(size)
		})
	case lo == 8: // CLR
		c.cyc = 8
		if reg {
			c.cyc = 7
			c.setReg(f, size, 0)
		} else {
			c.store(c.ea(op, 3, 4), size, 0)
		}
	case reg && size == sizeB && lo == 1: // LDCTLB from the flags
		c.cyc = 7
		c.setB(f, byte(c.FCW&0xFC))
	case reg && size == sizeB && lo == 9: // and to them
		c.cyc = 7
		c.flags(0xFC, uint16(c.rb(f))&0xFC)
	case reg && size == sizeW && lo&1 != 0 && lo < 8:
		c.cyc = 7
		switch lo {
		case 1: // SETFLG
			c.FCW |= op & 0xF0
		case 3: // RESFLG
			c.FCW &^= op & 0xF0
		case 5: // COMFLG
			c.FCW ^= op & 0xF0
		} // 7: NOP
	case !reg && lo == 1: // CP immediate
		c.cyc = 11
		v := c.load(c.ea(op, 3, 4), size)
		c.cmp(v, c.imm(size), 0, size)
	case !reg && lo == 5: // LD immediate
		c.cyc = 11
		a := c.ea(op, 3, 4)
		c.store(a, size, c.imm(size))
	case op>>14 == modeInd && size == sizeW && lo == 9: // PUSH immediate
		v := c.fetch()
		c.push(f, v)
	default:
		c.bad()
	}
}

// bitOp is RES, SET and BIT, with the bit in the instruction or, in the
// place of immediate operands, in a register.
func (c *CPU) bitOp(op uint16) {
	k := op >> 8 & 0x3F
	size := sizeB + int(k&1)
	n := op & 15
	c.cyc = 11
	if op>>14 == modeInd && op>>4&15 == 0 {
		op2 := c.fetch()
		n = c.R[n]
		op = op2>>4&0xF0 | modeReg<<14
		c.cyc = 10 + 7
	} else if op>>14 == modeReg {
		c.cyc = 4 + 7
	}
	m := uint32(1) << (n & uint16(8*size-1))
	switch k >> 1 {
	case 0x11:
		c.change(op, size, 7, func(v uint32) uint32 { return v &^ m })
	case 0x12:
		c.change(op, size, 7, func(v uint32) uint32 { return v | m })
	default: // it only reads
		v := uint32(0)
		if op>>14 == modeReg {
			c.cyc -= 7
			v = c.reg(op>>4&15, size)
		} else {
			c.cyc = 8
			v = c.load(c.ea(op, 2, 3), size)
		}
		c.flags(FlagZ, bit(v&m == 0, FlagZ))
	}
}

func (c *CPU) multL(d uint16, v uint32) {
	a := int32(c.rl(d&12 | 2))
	r := int64(a) * int64(int32(v))
	if v == 0 {
		c.cyc -= 252
	} else {
		if a < 0 {
			a = -a
		}
		c.cyc += 7 * bits.OnesCount32(uint32(a))
	}
	c.setQ(d, uint64(r))
	c.flags(czsv, bit(r == 0, FlagZ)|bit(r < 0, FlagS)|bit(r != int64(int32(r)), FlagC))
}

// divided is the flags of a division: whether the quotient q fits in bits
// bits, or would in one more. If it does neither, the dividend is left.
func (c *CPU) divided(q int64, bits uint) bool {
	lim := int64(1) << (bits - 1)
	switch {
	case q >= -lim && q < lim:
		c.flags(czsv, bit(q == 0, FlagZ)|bit(q < 0, FlagS))
	case q >= -2*lim && q < 2*lim:
		c.flags(czsv, FlagV|FlagC|bit(q < 0, FlagS))
	default:
		c.flags(czsv, FlagV)
		return false
	}
	return true
}

func (c *CPU) divW(d, v uint16) {
	if v == 0 {
		c.cyc -= 94
		c.flags(czsv, FlagZ|FlagV)
		return
	}
	a, b := int64(int32(c.rl(d))), int64(int16(v))
	if c.divided(a/b, 16) {
		c.setL(d, uint32(a%b)<<16|uint32(uint16(a/b)))
	} else {
		c.cyc -= 82
	}
}

func (c *CPU) divL(d uint16, v uint32) {
	if v == 0 {
		c.cyc -= 714
		c.flags(czsv, FlagZ|FlagV)
		return
	}
	a, b := int64(c.rq(d)), int64(int32(v))
	if a == -1<<63 { // its quotient by -1 doesn't fit even here
		c.flags(czsv, FlagV)
		return
	}
	if c.divided(a/b, 32) {
		c.setQ(d, uint64(a%b)<<32|uint64(uint32(a/b)))
	} else {
		c.cyc -= 693
	}
}

// multiple is LDM, and TESTL.
func (c *CPU) multiple(op uint16) {
	switch lo := op & 15; {
	case lo == 8:
		c.cyc = 13
		v := uint32(0)
		if op>>14 == modeReg {
			v = c.rl(op >> 4 & 15)
		} else {
			v = c.readL(c.ea(op, 3, 4))
		}
		c.logic(v, sizeL)
	case op>>14 != modeReg && (lo == 1 || lo == 9):
		w := c.fetch()
		n := int(w&15) + 1
		c.cyc = 11 + 3*n
		a := c.ea(op, 3, 4)
		for r := w >> 8 & 15; n > 0; n-- {
			if lo == 1 {
				c.R[r] = c.read(a)
			} else {
				c.write(a, c.R[r])
			}
			a += 2
			r = (r + 1) & 15
		}
	default:
		c.bad()
	}
}

// sized gives the size of the loads and stores 30-37 and 70-77.
func sized(k uint16) int {
	switch k & 7 {
	case 0, 2:
		return sizeB
	case 1, 3:
		return sizeW
	}
	return sizeL
}

// relative is the instructions 30 to 3F.
func (c *CPU) relative(op uint16) {
	k, f, lo := op>>8&0x3F, op>>4&15, op&15
	switch k {
	case 0x30, 0x31, 0x32, 0x33, 0x34, 0x35, 0x37: // based on a register, or the PC
		a := c.fetch()
		if f != 0 {
			a += c.R[f]
		} else {
			a += c.PC
		}
		c.moved(k, a, lo)
	case 0x39:
		c.loadPS(op)
	case 0x3A, 0x3B:
		c.ports(op)
	case 0x3C, 0x3D:
		c.cyc = 10
		if c.system(op) {
			c.setReg(lo, sizeB+int(k&1), c.in(c.R[f], sizeB+int(k&1)))
		}
	case 0x3E, 0x3F:
		c.cyc = 10
		if c.system(op) {
			c.out(c.R[f], sizeB+int(k&1), c.reg(lo, sizeB+int(k&1)))
		}
	default:
		c.bad()
	}
}

// moved is LD to or from address a, or LDA.
func (c *CPU) moved(k, a, r uint16) {
	c.cyc = 14
	size := sized(k)
	if size == sizeL {
		c.cyc = 17
	}
	switch k & 7 {
	case 4:
		c.cyc = 15
		c.R[r] = a
	case 0, 1, 5:
		c.setReg(r, size, c.load(a, size))
	default:
		c.store(a, size, c.reg(r, size))
	}
}

// indexed is the instructions 70 to 7F: a register indexed by another,
// and the control of the processor.
func (c *CPU) indexed(op uint16) {
	k, f, lo := op>>8&0x3F, op>>4&15, op&15
	switch k {
	case 0x30, 0x31, 0x32, 0x33, 0x34, 0x35, 0x37:
		x := c.fetch() >> 8 & 15
		c.moved(k, c.R[f]+c.R[x], lo)
	case 0x36: // LDA
		c.cyc = 12
		c.R[lo] = c.ea(op, 0, 1)
	case 0x39:
		c.loadPS(op)
	case 0x3A: // HALT
		c.cyc = 8
		if c.system(op) {
			c.Halted = true
		}
	case 0x3B:
		c.cyc = 7
		if !c.system(op) {
			return
		}
		switch {
		case op&0xFF == 0: // IRET
			c.cyc = 13
			c.R[15] += 2
			fcw := c.pop(15)
			pc := c.pop(15)
			c.setFCW(fcw)
			c.PC = pc &^ 1
		case op&0xFF == 0x0A: // MBIT: no other processor asks for the bus
			c.flags(FlagS, 0)
		case lo == 0x0D: // MREQ: and it isn't granted
			c.cyc = 12
			c.flags(FlagZ|FlagS, FlagZ)
		} // MSET, MRES
	case 0x3C: // DI, EI: a 0 in bit 0 or 1 picks the kind
		c.cyc = 7
		if c.system(op) {
			m := (^op & 3) << 11
			if op&4 != 0 {
				c.FCW |= m
			} else {
				c.FCW &^= m
			}
		}
	case 0x3D: // LDCTL
		c.cyc = 7
		if !c.system(op) {
			return
		}
		switch lo {
		case 2:
			c.R[f] = c.FCW
		case 3:
			c.R[f] = c.Refresh
		case 5:
			c.R[f] = c.PSAP
		case 7:
			c.R[f] = c.NSP
		case 10:
			c.setFCW(c.R[f])
		case 11:
			c.Refresh = c.R[f] &^ 1
		case 13:
			c.PSAP = c.R[f] &^ 0xFF
		case 15:
			c.NSP = c.R[f]
		}
	case 0x3F: // SC
		c.cyc = 33
		c.trap(psCall, op)
	default:
		c.bad()
	}
}

func (c *CPU) loadPS(op uint16) {
	c.cyc = 12
	if c.system(op) {
		a := c.ea(op, 4, 5)
		fcw := c.read(a)
		pc := c.read(a + 2)
		c.setFCW(fcw)
		c.PC = pc &^ 1
	}
}

// --- ports ---

// in reads a port. Byte ports at even addresses are on the high half of
// the bus.
func (c *CPU) in(p uint16, size int) uint32 {
	v := c.bus.In(p)
	if size == sizeB && p&1 == 0 {
		v >>= 8
	}
	return uint32(v) & all(size)
}

func (c *CPU) out(p uint16, size int, v uint32) {
	if size == sizeB {
		v = v & 0xFF * 0x101
	}
	c.bus.Out(p, uint16(v))
}

// ports is the group 3A, 3B. Special I/O, the odd ones, is the same here.
func (c *CPU) ports(op uint16) {
	size := sizeB + int(op>>8&1)
	f, lo := op>>4&15, op&15
	c.cyc = 10
	w := c.fetch()
	if !c.system(op) {
		return
	}
	switch {
	case lo&0xE == 4:
		c.setReg(f, size, c.in(w, size))
		return
	case lo&0xE == 6:
		c.cyc = 12
		c.out(w, size, c.reg(f, size))
		return
	case lo >= 12:
		c.bad()
		return
	}
	step := uint16(size)
	if lo&8 != 0 {
		step = -step
	}
	n, d := w>>8&15, w>>4&15
	if lo&2 == 0 { // in
		c.store(c.R[d], size, c.in(c.R[f], size))
		c.R[d] += step
	} else {
		c.out(c.R[d], size, c.load(c.R[f], size))
		c.R[f] += step
	}
	c.counted(n, w&8 == 0, false)
}

// counted ends a turn of a block instruction: it counts down R[n], and if
// the instruction repeats and there is more, it runs again.
func (c *CPU) counted(n uint16, repeat, found bool) {
	c.R[n]--
	c.flags(FlagV, bit(c.R[n] == 0, FlagV))
	if repeat && c.R[n] != 0 && !found {
		c.PC -= 4
		c.cyc = 9
	} else {
		c.cyc = 20
	}
}

// --- in registers only ---

// regOnly is the instructions B0 to BF.
func (c *CPU) regOnly(op uint16) {
	k, f, lo := op>>8&0x3F, op>>4&15, op&15
	switch k {
	case 0x30: // DAB
		c.cyc = 5
		c.decimal(f)
	case 0x31:
		c.cyc = 11
		switch lo {
		case 0: // EXTSB
			c.R[f] = uint16(int8(c.R[f]))
		case 7: // EXTSL
			c.setQ(f, uint64(int32(c.rl(f&12|2))))
		case 10: // EXTS
			c.setL(f, uint32(int16(c.R[f|1])))
		}
	case 0x32, 0x33:
		c.shift(op)
	case 0x34, 0x35, 0x36, 0x37: // ADC, SBC
		c.cyc = 5
		size := sizeB + int(k&1)
		a, b := c.reg(lo, size), c.reg(f, size)
		if k < 0x36 {
			a = c.add(a, b, c.carry(), size)
		} else {
			a = c.sub(a, b, c.carry(), size)
		}
		c.setReg(lo, size, a)
	case 0x38:
		c.translate(op)
	case 0x3A, 0x3B:
		c.block(op)
	case 0x3C, 0x3E: // RRDB, RLDB: a digit through two registers
		c.cyc = 9
		s, l := c.rb(f), c.rb(lo)
		if k == 0x3C {
			s, l = l<<4|s>>4, l&0xF0|s&15
		} else {
			s, l = s<<4|l&15, l&0xF0|s>>4
		}
		c.setB(f, s)
		c.setB(lo, l)
		c.flags(FlagZ|FlagS, zs(uint32(l), sizeB))
	case 0x3D: // LDK
		c.cyc = 5
		c.R[f] = lo
	default:
		c.bad()
	}
}

func (c *CPU) decimal(r uint16) {
	v := c.rb(r)
	fix, carry := byte(0), c.FCW&FlagC != 0
	if c.FCW&FlagDA != 0 {
		if c.FCW&FlagH != 0 {
			fix = 6
		}
		if carry {
			fix += 0x60
		}
		v -= fix
	} else {
		if c.FCW&FlagH != 0 || v&15 > 9 {
			fix = 6
		}
		if carry || v > 0x99 {
			fix += 0x60
			carry = true
		}
		v += fix
	}
	c.setB(r, v)
	c.flags(FlagC|FlagZ|FlagS, zs(uint32(v), sizeB)|bit(carry, FlagC))
}

// shift is the group B2, B3: rotations by one or two, and shifts by a
// number, positive to the left.
func (c *CPU) shift(op uint16) {
	size, r, lo := sizeB+int(op>>8&1), op>>4&15, op&15
	if lo&1 == 0 {
		c.cyc = 6
		if lo&2 != 0 {
			c.cyc = 7
		}
		c.rotate(r, size, lo)
		return
	}
	if lo&4 != 0 { // B3 has long ones too
		if size == sizeB {
			c.bad()
			return
		}
		size = sizeL
	}
	w := c.fetch()
	c.cyc = 13
	if lo&2 != 0 {
		c.cyc = 15
		w = c.R[w>>8&15]
	}
	n := int(int16(w))
	if size == sizeB {
		n = int(int8(w))
	}
	v, arith, width := c.reg(r, size), lo&8 != 0, 8*size
	carry, over := false, false
	if n >= 0 {
		n = min(n, width+1)
		c.cyc += 3 * n
		for ; n > 0; n-- {
			carry = v&top(size) != 0
			v = v << 1 & all(size)
			over = over || carry != (v&top(size) != 0)
		}
	} else {
		n = min(-n, width+1)
		c.cyc += 3 * n
		sign := bit(arith && v&top(size) != 0, 1)
		for ; n > 0; n-- {
			carry = v&1 != 0
			v = v>>1 | uint32(sign)<<(width-1)
		}
	}
	c.setReg(r, size, v)
	c.flags(FlagC|FlagZ|FlagS, zs(v, size)|bit(carry, FlagC))
	if arith { // after a logical shift V means nothing
		c.flags(FlagV, bit(over, FlagV))
	}
}

func (c *CPU) rotate(r uint16, size int, lo uint16) {
	v, width := c.reg(r, size), 8*size
	carry, over := c.carry(), false
	for n := 0; n <= int(lo>>1&1); n++ {
		was := v
		if lo&4 == 0 { // left
			out := v >> (width - 1)
			if lo&8 != 0 {
				v = v<<1 | carry
			} else {
				v = v<<1 | out
			}
			carry = out
		} else {
			out := v & 1
			if lo&8 != 0 {
				v = v>>1 | carry<<(width-1)
			} else {
				v = v>>1 | out<<(width-1)
			}
			carry = out
		}
		v &= all(size)
		over = over || (v^was)&top(size) != 0
	}
	c.setReg(r, size, v)
	c.flags(czsv, zs(v, size)|bit(carry != 0, FlagC)|bit(over, FlagV))
}

// translate is TRIB and its kind: bytes looked up in a table.
func (c *CPU) translate(op uint16) {
	d, lo := op>>4&15, op&15
	if lo&1 != 0 {
		c.bad()
		return
	}
	w := c.fetch()
	n, s := w>>8&15, w>>4&15
	v := c.readB(c.R[s] + uint16(c.readB(c.R[d])))
	c.setB(1, v) // RH1 is lost either way
	step := uint16(1)
	if lo&8 != 0 {
		step = 0xFFFF
	}
	if lo&2 == 0 { // TRIB, TRDB: put it back; TRTIB, TRTDB only test it
		c.bus.WriteB(c.R[d], v)
		c.R[d] += step
		c.counted(n, lo&4 != 0, false)
		if c.cyc == 9 {
			c.cyc = 14
		} else {
			c.cyc = 25
		}
		return
	}
	c.flags(FlagZ, bit(v == 0, FlagZ))
	c.R[d] += step
	c.counted(n, lo&4 != 0, v != 0)
	if c.cyc == 9 {
		c.cyc = 14
	} else {
		c.cyc = 25
	}
}

// block is the group BA, BB: LDI, CPI, CPSI and their kind.
func (c *CPU) block(op uint16) {
	size := sizeB + int(op>>8&1)
	s, lo := op>>4&15, op&15
	w := c.fetch()
	n, d := w>>8&15, w>>4&15
	step := uint16(size)
	if lo&8 != 0 {
		step = -step
	}
	switch lo & 7 {
	case 1: // LDI
		c.store(c.R[d], size, c.load(c.R[s], size))
		c.R[d] += step
		c.R[s] += step
		c.counted(n, w&8 == 0, false)
	case 0, 2, 4, 6: // CPI; CPSI, between two places in memory
		b := c.load(c.R[s], size)
		a := uint32(0)
		if lo&2 != 0 {
			a = c.load(c.R[d], size)
			c.R[d] += step
		} else {
			a = c.reg(d, size)
		}
		c.R[s] += step
		c.cmp(a, b, 0, size)
		found := c.cond(w & 15)
		c.flags(FlagZ, bit(found, FlagZ))
		c.counted(n, lo&4 != 0, found)
		if lo&2 != 0 && c.cyc == 9 {
			c.cyc = 14
		} else if lo&2 != 0 {
			c.cyc = 25
		}
	default:
		c.bad()
	}
}

// --- the short forms ---

// short is the instructions C0 to FF.
func (c *CPU) short(op uint16) {
	r := op >> 8 & 15
	switch op >> 12 {
	case 0xC: // LDB immediate
		c.cyc = 5
		c.setB(r, byte(op))
	case 0xD: // CALR
		c.cyc = 10
		c.push(15, c.PC)
		c.PC -= uint16(int16(op<<4) >> 3)
	case 0xE: // JR
		c.cyc = 6
		if c.cond(r) {
			c.PC += uint16(int8(op)) * 2
		}
	case 0xF: // DJNZ
		c.cyc = 11
		left := false
		if op&0x80 != 0 {
			c.R[r]--
			left = c.R[r] != 0
		} else {
			c.setB(r, c.rb(r)-1)
			left = c.rb(r) != 0
		}
		if left {
			c.PC -= op & 0x7F * 2
		}
	}
}
