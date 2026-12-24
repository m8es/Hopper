package sharc

// exec runs one instruction. An instruction's moves use its registers as
// they were before its computation, and the address generators' as they were
// before its modifies.
func (c *CPU) exec(op uint64) {
	hi := uint32(op >> 40)    // the top byte says what it is
	top := uint32(op >> 32)   // and the rest of the top half how
	imm := uint32(op)         // 32-bit data or address
	compute := imm & 0x7FFFFF // the computation alongside
	cc := uint32(op>>33) & 31
	i := uint32(op>>41) & 7
	m := uint32(op>>38) & 7

	switch hi >> 5 {
	case 1: // compute, data memory <-> register, program memory <-> register
		c.dualMove(op, compute)
		return
	case 6, 7: // jump, or else compute with data memory <-> register
		if c.cond(cc) {
			if hi>>5 == 6 {
				c.jump(c.pmTarget(op), false)
			} else {
				c.jump(c.near(op), false)
			}
			return
		}
		c.moveReg(uint32(op>>23)&0xF, i, c.D[i].I, c.D[m].M, true, op>>44&1 != 0, false, compute)
		return
	}

	switch hi >> 4 {
	case 4, 5: // compute, memory <-> any register, modify before or after
		if !c.cond(cc) {
			return
		}
		pm := op>>32&1 != 0
		if pm {
			i, m = i+8, m+8
		}
		mod := c.D[m].M
		if hi>>4 == 4 {
			c.moveReg(uint32(op>>23)&0xFF, i, c.D[i].I+mod, 0, false, op>>31&1 != 0, pm, compute)
		} else {
			c.moveReg(uint32(op>>23)&0xFF, i, c.D[i].I, mod, true, op>>31&1 != 0, pm, compute)
		}
		return
	case 6: // compute, memory <-> register, 6-bit modify
		if !c.cond(cc) {
			return
		}
		pm := op>>40&1 != 0
		if pm {
			i += 8
		}
		mod := sext(uint32(op>>27)&0x3F, 6)
		if op>>38&1 != 0 {
			c.moveReg(uint32(op>>23)&0xF, i, c.D[i].I, mod, true, op>>39&1 != 0, pm, compute)
		} else {
			c.moveReg(uint32(op>>23)&0xF, i, c.D[i].I+mod, 0, false, op>>39&1 != 0, pm, compute)
		}
		return
	case 7: // compute, register to register
		if c.cond(uint32(op>>31) & 31) {
			v := c.ureg(uint32(op>>36) & 0xFF)
			c.compute(compute)
			c.setUreg(uint32(op>>23)&0xFF, v)
		}
		return
	case 8: // immediate shift, memory <-> register
		if !c.cond(cc) {
			return
		}
		pm := op>>32&1 != 0
		if pm {
			i, m = i+8, m+8
		}
		write := op>>31&1 != 0
		a := c.D[i].I
		if c.wait(a, write) {
			return
		}
		r := uint32(op>>23) & 0xF
		v := c.R[r]
		c.shiftImm(op)
		if write {
			c.dataWrite(a, v, pm)
		} else {
			c.R[r] = c.dataRead(a, pm)
		}
		c.bump(i, c.D[m].M)
		return
	case 9: // immediate data to memory
		pm := op>>37&1 != 0
		if pm {
			i, m = i+8, m+8
		}
		a := c.D[i].I
		if c.wait(a, true) {
			return
		}
		c.dataWrite(a, imm, pm)
		c.bump(i, c.D[m].M)
		return
	case 0xA: // data memory <-> any register, 32-bit offset
		c.moveUreg(top&0xFF, c.D[i].I+imm, hi&1 != 0, false)
		return
	case 0xB: // program memory <-> any register, 24-bit offset
		c.moveUreg(top&0xFF, c.D[8+i].I+sext(imm, 24), hi&1 != 0, true)
		return
	}

	second := op>>39&1 != 0 // the second of the two forms of an opcode
	delayed := op>>26&1 != 0
	switch hi {
	case 0x00:
		c.idle = second
	case 0x01:
		if c.cond(cc) {
			c.compute(compute)
		}
	case 0x02:
		if c.cond(cc) {
			c.shiftImm(op)
		}
	case 0x04:
		if c.cond(cc) {
			c.compute(compute)
			i, m := imm>>30|top<<2&4, imm>>27&7
			if op>>38&1 != 0 {
				i, m = i+8, m+8
			}
			c.bump(i, c.D[m].M)
		}
	case 0x06, 0x07: // direct and relative jump and call
		if !c.cond(cc) {
			return
		}
		a := imm & 0xFFFFFF
		if hi == 7 {
			a = c.PC + sext(a, 24)
		}
		if second {
			c.call(a, delayed)
			return
		}
		if f := cc & 0xF; f >= 9 && f <= 12 && c.PC-a < 2 {
			c.spin = true // waiting for a flag, which the host changes
		}
		c.leave(op)
		c.jump(a, delayed)
	case 0x08, 0x09: // indirect and relative jump and call, with a compute
		a := uint32(0)
		if hi == 8 {
			a = c.pmTarget(op)
		} else {
			a = c.near(op)
		}
		if c.branchElse(op, cc, compute) {
			if second {
				c.call(a, delayed)
			} else {
				c.leave(op)
				c.jump(a, delayed)
			}
		}
	case 0x0A: // return from subroutine
		if c.branchElse(op, cc, compute) {
			c.jump(c.popPC(), delayed)
		}
	case 0x0B: // return from interrupt
		if c.branchElse(op, cc, compute) {
			c.jump(c.popPC(), delayed)
			c.endIRQ()
		}
	case 0x0C, 0x0D: // loop until the counter expires
		if hi == 0x0C {
			c.LCNTR = uint32(op>>24) & 0xFFFF
		} else {
			c.LCNTR = c.ureg(top & 0xFF)
		}
		if c.LCNTR == 0 { // no loop: the instructions run once
			return
		}
		c.pushPC(c.PC + 1)
		c.pushLoop(loop{c.PC + sext(imm, 24), untilLCE, c.LCNTR})
	case 0x0E: // loop until a condition
		c.pushPC(c.PC + 1)
		c.pushLoop(loop{c.PC + sext(imm, 24), cc, 0})
	case 0x0F:
		c.setUreg(top&0xFF, imm)
	case 0x10, 0x11:
		c.moveUreg(top&0xFF, imm, hi&1 != 0, false)
	case 0x12, 0x13:
		c.moveUreg(top&0xFF, imm, hi&1 != 0, true)
	case 0x14:
		c.bitOp(uint32(op>>37)&7, 0x70|top&0xF, imm)
	case 0x16:
		i := top & 7
		if op>>38&1 != 0 {
			i += 8
		}
		if second { // the address, reversed
			c.D[i].I = reverse(c.D[i].I + imm)
			if i >= 8 {
				c.D[i].I >>= 8
			}
			return
		}
		c.bump(i, imm)
	case 0x17:
		c.stacks(op)
	default:
		c.bad()
	}
}

// pmTarget is an indirect branch's address: a program address register plus
// a modify register.
func (c *CPU) pmTarget(op uint64) uint32 {
	return c.D[8+op>>30&7].I + c.D[8+op>>27&7].M
}

// near is a relative branch's address when it is only six bits.
func (c *CPU) near(op uint64) uint32 { return c.PC + sext(uint32(op>>27)&0x3F, 6) }

// branchElse does the computation that comes with a branch, and is whether
// to branch: "if cond branch, compute" or "if cond branch, else compute".
func (c *CPU) branchElse(op uint64, cc, compute uint32) bool {
	take := c.cond(cc)
	if take != (op>>25&1 != 0) {
		c.compute(compute)
	}
	return take
}

// leave is a jump's loop abort and interrupt clear.
func (c *CPU) leave(op uint64) {
	if op>>24&1 != 0 {
		c.endIRQ()
	}
	if op>>38&1 != 0 {
		c.popPC()
		c.popLoop()
	}
}

// moveReg computes while moving a register (any, by its number) to or from
// address a, and then modifies address register i by mod if post is set.
func (c *CPU) moveReg(r, i, a, mod uint32, post, write, pm bool, compute uint32) {
	if c.wait(a, write) {
		return
	}
	if r == regPX && pm { // always all 48 bits
		c.compute(compute)
		if write {
			c.write48(a, c.PX)
		} else {
			c.PX = c.read48(a)
		}
	} else if write {
		v := c.ureg(r)
		c.compute(compute)
		c.dataWrite(a, v, pm)
	} else {
		c.compute(compute)
		c.setUreg(r, c.dataRead(a, pm))
	}
	if post {
		c.bump(i, mod)
	}
}

func (c *CPU) moveUreg(r, a uint32, write, pm bool) {
	c.moveReg(r, 0, a, 0, false, write, pm, 0)
}

// dualMove is a computation with one move on each bus.
func (c *CPU) dualMove(op uint64, compute uint32) {
	di, dm := uint32(op>>41)&7, uint32(op>>38)&7
	pi, pm := uint32(op>>30)&7+8, uint32(op>>27)&7+8
	dw, pw := op>>44&1 != 0, op>>37&1 != 0
	dr, pr := uint32(op>>33)&0xF, uint32(op>>23)&0xF
	da, pa := c.D[di].I, c.D[pi].I
	if c.wait(da, dw) || c.wait(pa, pw) {
		return
	}
	dv, pv := c.R[dr], c.R[pr]
	c.compute(compute)
	if pw {
		c.pmWrite(pa, pv)
	} else {
		pv = c.pmRead(pa)
	}
	if dw {
		c.write32(da, dv)
	} else {
		c.R[dr] = c.read32(da)
	}
	if !pw {
		c.R[pr] = pv
	}
	c.bump(di, c.D[dm].M)
	c.bump(pi, c.D[pm].M)
}

// bitOp sets, clears, toggles or tests bits of a system register.
func (c *CPU) bitOp(kind, r, bits uint32) {
	v := c.ureg(r)
	test := func(ok bool) {
		c.ASTAT &^= fBTF
		if ok {
			c.ASTAT |= fBTF
		}
	}
	switch kind {
	case 0:
		c.setUreg(r, v|bits)
	case 1:
		c.setUreg(r, v&^bits)
	case 2:
		c.setUreg(r, v^bits)
	case 4:
		test(v&bits == bits)
	case 5:
		test(v == bits)
	default:
		c.bad()
	}
}

// stacks pushes and pops the loop, status and PC stacks.
func (c *CPU) stacks(op uint64) {
	if op>>39&1 != 0 {
		c.pushLoop(loop{})
	}
	if op>>38&1 != 0 {
		c.popLoop()
	}
	if op>>37&1 != 0 {
		c.pushStatus()
	}
	if op>>36&1 != 0 {
		c.popStatus()
	}
	if op>>35&1 != 0 {
		c.pushPC(c.pcs[c.pcsp])
	}
	if op>>34&1 != 0 {
		c.popPC()
	}
}

func reverse(v uint32) uint32 {
	r := uint32(0)
	for i := 0; i < 32; i++ {
		r = r<<1 | v&1
		v >>= 1
	}
	return r
}
