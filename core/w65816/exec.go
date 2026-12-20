package w65816

// ea is an effective address; bank0 marks direct-page and stack
// addresses, whose second byte wraps within bank 0.
type ea struct {
	a     uint32
	bank0 bool
}

func (c *CPU) next(e ea) uint32 {
	if e.bank0 {
		return uint32(uint16(e.a + 1))
	}
	return (e.a + 1) & 0xFFFFFF
}

// --- addressing modes ---

func (c *CPU) dpBase() uint16 {
	o := c.fetch()
	if c.D&0xFF != 0 {
		c.io()
	}
	return c.D + uint16(o)
}

func (c *CPU) dp() ea { return ea{uint32(c.dpBase()), true} }

func (c *CPU) dpIdx(r uint16) ea {
	o := c.fetch()
	if c.D&0xFF != 0 {
		c.io()
	}
	c.io()
	if c.E && c.D&0xFF == 0 {
		return ea{uint32(c.D | uint16(byte(o+byte(r)))), true}
	}
	return ea{uint32(c.D + uint16(o) + r), true}
}

func (c *CPU) ptr16(a uint16) uint16 {
	return uint16(c.rd(uint32(a))) | uint16(c.rd(uint32(a+1)))<<8
}

func (c *CPU) dpInd() ea { // (dp)
	p := c.dpBase()
	return ea{uint32(c.DB)<<16 | uint32(c.ptr16(p)), false}
}

func (c *CPU) dpIndX() ea { // (dp,x)
	o := c.fetch()
	if c.D&0xFF != 0 {
		c.io()
	}
	c.io()
	p := c.D + uint16(o) + c.X
	return ea{uint32(c.DB)<<16 | uint32(c.ptr16(p)), false}
}

func (c *CPU) dpIndY(write bool) ea { // (dp),y
	p := c.dpBase()
	base := uint32(c.DB)<<16 | uint32(c.ptr16(p))
	a := (base + uint32(c.Y)) & 0xFFFFFF
	if write || !c.x8() || base&0xFF00 != a&0xFF00 {
		c.io()
	}
	return ea{a, false}
}

func (c *CPU) dpLong() ea { // [dp]
	p := c.dpBase()
	return ea{uint32(c.ptr16(p)) | uint32(c.rd(uint32(p+2)))<<16, false}
}

func (c *CPU) dpLongY() ea { // [dp],y
	p := c.dpBase()
	base := uint32(c.ptr16(p)) | uint32(c.rd(uint32(p+2)))<<16
	return ea{(base + uint32(c.Y)) & 0xFFFFFF, false}
}

func (c *CPU) abs() ea { return ea{uint32(c.DB)<<16 | uint32(c.fetch16()), false} }

func (c *CPU) absIdx(r uint16, write bool) ea {
	base := uint32(c.DB)<<16 | uint32(c.fetch16())
	a := (base + uint32(r)) & 0xFFFFFF
	if write || !c.x8() || base&0xFF00 != a&0xFF00 {
		c.io()
	}
	return ea{a, false}
}

func (c *CPU) long() ea {
	lo := c.fetch16()
	return ea{uint32(lo) | uint32(c.fetch())<<16, false}
}

func (c *CPU) longX() ea {
	e := c.long()
	e.a = (e.a + uint32(c.X)) & 0xFFFFFF
	return e
}

func (c *CPU) sr() ea { // sr,s
	o := c.fetch()
	c.io()
	return ea{uint32(c.S + uint16(o)), true}
}

func (c *CPU) srIndY() ea { // (sr,s),y
	o := c.fetch()
	c.io()
	p := c.S + uint16(o)
	base := uint32(c.DB)<<16 | uint32(c.ptr16(p))
	c.io()
	return ea{(base + uint32(c.Y)) & 0xFFFFFF, false}
}

// --- data at an address, 8 or 16 bits ---

func (c *CPU) read(e ea, wide bool) uint16 {
	lo := uint16(c.rd(e.a))
	if !wide {
		return lo
	}
	return lo | uint16(c.rd(c.next(e)))<<8
}

func (c *CPU) write(e ea, v uint16, wide bool) {
	c.wr(e.a, byte(v))
	if wide {
		c.wr(c.next(e), byte(v>>8))
	}
}

func (c *CPU) imm(wide bool) uint16 {
	if wide {
		return c.fetch16()
	}
	return uint16(c.fetch())
}

// --- the accumulator's operations ---

func (c *CPU) setA(v uint16) {
	if c.m8() {
		c.A = c.A&0xFF00 | v&0xFF
		c.nz8(byte(v))
	} else {
		c.A = v
		c.nz16(v)
	}
}

func (c *CPU) adc(v uint16) {
	carry := uint32(c.P & FlagC)
	if c.m8() {
		a := uint32(c.A & 0xFF)
		b := uint32(v & 0xFF)
		var r uint32
		if c.P&FlagD != 0 {
			r = (a & 0x0F) + (b & 0x0F) + carry
			if r > 0x09 {
				r += 0x06
			}
			carry = 0
			if r > 0x0F {
				carry = 0x10
			}
			r = (a & 0xF0) + (b & 0xF0) + carry + (r & 0x0F)
		} else {
			r = a + b + carry
		}
		c.setV(^(a^b)&(a^r)&0x80 != 0)
		if c.P&FlagD != 0 && r > 0x9F {
			r += 0x60
		}
		c.setC(r > 0xFF)
		c.A = c.A&0xFF00 | uint16(r&0xFF)
		c.nz8(byte(r))
		return
	}
	a := uint32(c.A)
	b := uint32(v)
	var r uint32
	if c.P&FlagD != 0 {
		r = (a & 0x000F) + (b & 0x000F) + carry
		if r > 0x0009 {
			r += 0x0006
		}
		carry = 0
		if r > 0x000F {
			carry = 0x10
		}
		r = (a & 0x00F0) + (b & 0x00F0) + carry + (r & 0x000F)
		if r > 0x009F {
			r += 0x0060
		}
		carry = 0
		if r > 0x00FF {
			carry = 0x100
		}
		r = (a & 0x0F00) + (b & 0x0F00) + carry + (r & 0x00FF)
		if r > 0x09FF {
			r += 0x0600
		}
		carry = 0
		if r > 0x0FFF {
			carry = 0x1000
		}
		r = (a & 0xF000) + (b & 0xF000) + carry + (r & 0x0FFF)
	} else {
		r = a + b + carry
	}
	c.setV(^(a^b)&(a^r)&0x8000 != 0)
	if c.P&FlagD != 0 && r > 0x9FFF {
		r += 0x6000
	}
	c.setC(r > 0xFFFF)
	c.A = uint16(r)
	c.nz16(c.A)
}

func (c *CPU) sbc(v uint16) {
	if c.P&FlagD == 0 {
		if c.m8() {
			c.adc(^v & 0xFF)
		} else {
			c.adc(^v)
		}
		return
	}
	borrow := int32(1 - int32(c.P&FlagC))
	if c.m8() {
		a := int32(c.A & 0xFF)
		b := int32(v & 0xFF)
		bin := a - b - borrow
		r := (a & 0x0F) - (b & 0x0F) - borrow
		if r < 0 {
			r = ((r - 0x06) & 0x0F) - 0x10
		}
		r = (a & 0xF0) - (b & 0xF0) + r
		if r < 0 {
			r -= 0x60
		}
		c.setV((a^b)&(a^bin)&0x80 != 0)
		c.setC(bin >= 0)
		c.A = c.A&0xFF00 | uint16(r&0xFF)
		c.nz8(byte(r))
		return
	}
	a := int32(c.A)
	b := int32(v)
	bin := a - b - borrow
	r := (a & 0x000F) - (b & 0x000F) - borrow
	if r < 0 {
		r = ((r - 0x0006) & 0x000F) - 0x0010
	}
	r = (a & 0x00F0) - (b & 0x00F0) + r
	if r < 0 {
		r = ((r - 0x0060) & 0x00FF) - 0x0100
	}
	r = (a & 0x0F00) - (b & 0x0F00) + r
	if r < 0 {
		r = ((r - 0x0600) & 0x0FFF) - 0x1000
	}
	r = (a & 0xF000) - (b & 0xF000) + r
	if r < 0 {
		r -= 0x6000
	}
	c.setV((a^b)&(a^bin)&0x8000 != 0)
	c.setC(bin >= 0)
	c.A = uint16(r)
	c.nz16(c.A)
}

func (c *CPU) cmp(r, v uint16, wide bool) {
	if !wide {
		r, v = r&0xFF, v&0xFF
		d := byte(r - v)
		c.nz8(d)
	} else {
		c.nz16(r - v)
	}
	c.setC(r >= v)
}

func (c *CPU) bit(v uint16, immediate bool) {
	if c.m8() {
		c.P &^= FlagZ
		if byte(c.A)&byte(v) == 0 {
			c.P |= FlagZ
		}
		if !immediate {
			c.P = c.P&^(FlagN|FlagV) | byte(v)&(FlagN|FlagV)
		}
		return
	}
	c.P &^= FlagZ
	if c.A&v == 0 {
		c.P |= FlagZ
	}
	if !immediate {
		c.P = c.P&^(FlagN|FlagV) | byte(v>>8)&(FlagN|FlagV)
	}
}

// alu runs one of the eight accumulator operations on an operand.
func (c *CPU) alu(op byte, e ea, imm bool) {
	w := !c.m8()
	if op>>5 == 4 { // STA
		c.write(e, c.A, w)
		return
	}
	var v uint16
	if imm {
		v = c.imm(w)
	} else {
		v = c.read(e, w)
	}
	switch op >> 5 {
	case 0:
		c.setA(c.A | v)
	case 1:
		c.setA(c.A & v)
	case 2:
		c.setA(c.A ^ v)
	case 3:
		c.adc(v)
	case 5:
		c.setA(v)
	case 6:
		c.cmp(c.A, v, w)
	case 7:
		c.sbc(v)
	}
}

// rmw reads, changes and writes back (memory or the accumulator).
func (c *CPU) rmw(e ea, acc bool, f func(v uint16, wide bool) uint16) {
	w := !c.m8()
	if acc {
		c.io()
		if w {
			c.A = f(c.A, true)
		} else {
			c.A = c.A&0xFF00 | f(c.A&0xFF, false)&0xFF
		}
		return
	}
	v := c.read(e, w)
	c.io()
	c.write(e, f(v, w), w)
}

func (c *CPU) nzw(v uint16, wide bool) {
	if wide {
		c.nz16(v)
	} else {
		c.nz8(byte(v))
	}
}

func (c *CPU) asl(v uint16, w bool) uint16 {
	top := uint16(0x80)
	if w {
		top = 0x8000
	}
	c.setC(v&top != 0)
	v <<= 1
	if !w {
		v &= 0xFF
	}
	c.nzw(v, w)
	return v
}

func (c *CPU) lsr(v uint16, w bool) uint16 {
	c.setC(v&1 != 0)
	v >>= 1
	c.nzw(v, w)
	return v
}

func (c *CPU) rol(v uint16, w bool) uint16 {
	top := uint16(0x80)
	if w {
		top = 0x8000
	}
	in := uint16(c.P & FlagC)
	c.setC(v&top != 0)
	v = v<<1 | in
	if !w {
		v &= 0xFF
	}
	c.nzw(v, w)
	return v
}

func (c *CPU) ror(v uint16, w bool) uint16 {
	top := uint16(0x80)
	if w {
		top = 0x8000
	}
	in := c.P&FlagC != 0
	c.setC(v&1 != 0)
	v >>= 1
	if in {
		v |= top
	}
	c.nzw(v, w)
	return v
}

func (c *CPU) inc(v uint16, w bool) uint16 {
	v++
	if !w {
		v &= 0xFF
	}
	c.nzw(v, w)
	return v
}

func (c *CPU) dec(v uint16, w bool) uint16 {
	v--
	if !w {
		v &= 0xFF
	}
	c.nzw(v, w)
	return v
}

func (c *CPU) tsb(v uint16, w bool) uint16 {
	a := c.A
	if !w {
		a &= 0xFF
	}
	c.P &^= FlagZ
	if a&v == 0 {
		c.P |= FlagZ
	}
	return v | a
}

func (c *CPU) trb(v uint16, w bool) uint16 {
	a := c.A
	if !w {
		a &= 0xFF
	}
	c.P &^= FlagZ
	if a&v == 0 {
		c.P |= FlagZ
	}
	return v &^ a
}

func (c *CPU) branch(cond bool) {
	o := int8(c.fetch())
	if !cond {
		return
	}
	c.io()
	t := uint16(int(c.PC) + int(o))
	if c.E && t&0xFF00 != c.PC&0xFF00 {
		c.io()
	}
	c.PC = t
}

// setX and setY load an index register (8 or 16 bits by the X flag).
func (c *CPU) setIdx(r *uint16, v uint16) {
	if c.x8() {
		*r = v & 0xFF
		c.nz8(byte(v))
	} else {
		*r = v
		c.nz16(v)
	}
}

func (c *CPU) loadIdx(r *uint16, e ea) { c.setIdx(r, c.read(e, !c.x8())) }

// transfer to A (8 or 16 bits by M)
func (c *CPU) toA(v uint16) {
	c.io()
	c.setA(v)
}

func (c *CPU) blockMove(step uint16) {
	dst := c.fetch()
	src := c.fetch()
	c.DB = dst
	v := c.rd(uint32(src)<<16 | uint32(c.X))
	c.wr(uint32(dst)<<16|uint32(c.Y), v)
	c.io()
	c.io()
	c.X += step
	c.Y += step
	if c.x8() {
		c.X &= 0xFF
		c.Y &= 0xFF
	}
	c.A--
	if c.A != 0xFFFF {
		c.PC -= 3
	}
}

func (c *CPU) exec(op byte) {
	// the eight accumulator operations in their regular addressing modes
	if op&0x1F != 0x10 && op&3 != 0 && op&3 != 2 || op&0x1F == 0x12 {
		switch {
		case op&0x1F == 0x12: // (dp)
			c.alu(op, c.dpInd(), false)
			return
		case op&3 == 1:
			switch op >> 2 & 7 {
			case 0:
				c.alu(op, c.dpIndX(), false)
			case 1:
				c.alu(op, c.dp(), false)
			case 2:
				if op == 0x89 { // BIT #imm
					c.bit(c.imm(!c.m8()), true)
					return
				}
				c.alu(op, ea{}, true)
			case 3:
				c.alu(op, c.abs(), false)
			case 4:
				c.alu(op, c.dpIndY(op>>5 == 4), false)
			case 5:
				c.alu(op, c.dpIdx(c.X), false)
			case 6:
				c.alu(op, c.absIdx(c.Y, op>>5 == 4), false)
			case 7:
				c.alu(op, c.absIdx(c.X, op>>5 == 4), false)
			}
			return
		case op&3 == 3:
			switch op >> 2 & 7 {
			case 0:
				c.alu(op, c.sr(), false)
			case 1:
				c.alu(op, c.dpLong(), false)
			case 3:
				c.alu(op, c.long(), false)
			case 4:
				c.alu(op, c.srIndY(), false)
			case 5:
				c.alu(op, c.dpLongY(), false)
			case 7:
				c.alu(op, c.longX(), false)
			default:
				c.misc(op)
			}
			return
		}
	}
	c.misc(op)
}
