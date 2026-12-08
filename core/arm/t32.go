package arm

import "math/bits"

func (c *CPU) inIT() bool { return c.IT != 0 }

func (c *CPU) execThumb16(i uint32) {
	sf := c.IT == 0
	switch i >> 11 {
	case 0, 1, 2: // shift imm
		rd, rm := i&7, (i>>3)&7
		r, co := c.shiftImm(c.R[rm], i>>11, (i>>6)&31)
		c.R[rd] = r
		if sf {
			c.setNZ(r)
			c.C = co
		}
	case 3:
		rd, rn := i&7, (i>>3)&7
		b := (i >> 6) & 7
		if i&(1<<10) == 0 {
			b = c.R[b]
		}
		if i&(1<<9) != 0 {
			c.R[rd] = c.addFlags(c.R[rn], ^b, true, sf)
		} else {
			c.R[rd] = c.addFlags(c.R[rn], b, false, sf)
		}
	case 4:
		rd := (i >> 8) & 7
		c.R[rd] = i & 0xff
		if sf {
			c.setNZ(i & 0xff)
		}
	case 5:
		c.addFlags(c.R[(i>>8)&7], ^(i & 0xff), true, true)
	case 6:
		rd := (i >> 8) & 7
		c.R[rd] = c.addFlags(c.R[rd], i&0xff, false, sf)
	case 7:
		rd := (i >> 8) & 7
		c.R[rd] = c.addFlags(c.R[rd], ^(i & 0xff), true, sf)
	case 8:
		if i&(1<<10) == 0 {
			rd, rm := i&7, (i>>3)&7
			a, b := c.R[rd], c.R[rm]
			switch (i >> 6) & 15 {
			case 0:
				c.R[rd], _ = c.dp(0, a, b, c.C, sf)
			case 1:
				c.R[rd], _ = c.dp(1, a, b, c.C, sf)
			case 2, 3, 4, 7:
				typ := [8]uint32{2: 0, 3: 1, 4: 2, 7: 3}[(i>>6)&7]
				r, co := c.shiftReg(a, typ, b)
				c.R[rd] = r
				if sf {
					c.setNZ(r)
					c.C = co
				}
			case 5:
				c.R[rd], _ = c.dp(5, a, b, false, sf)
			case 6:
				c.R[rd], _ = c.dp(6, a, b, false, sf)
			case 8:
				c.dp(8, a, b, c.C, true)
			case 9:
				c.R[rd], _ = c.dp(3, b, 0, false, sf)
			case 10:
				c.dp(10, a, b, false, true)
			case 11:
				c.dp(11, a, b, false, true)
			case 12:
				c.R[rd], _ = c.dp(12, a, b, c.C, sf)
			case 13:
				r := a * b
				c.R[rd] = r
				if sf {
					c.setNZ(r)
				}
			case 14:
				c.R[rd], _ = c.dp(14, a, b, c.C, sf)
			case 15:
				c.R[rd], _ = c.dp(15, a, b, c.C, sf)
			}
			return
		}
		rm := (i >> 3) & 15
		rd := i&7 | (i>>4)&8
		switch (i >> 8) & 3 {
		case 0:
			r := c.R[rd] + c.R[rm]
			if rd == 15 {
				c.branchTo(r)
			} else {
				c.R[rd] = r
			}
		case 1:
			c.dp(10, c.R[rd], c.R[rm], false, true)
		case 2:
			if rd == 15 {
				c.branchTo(c.R[rm])
			} else {
				c.R[rd] = c.R[rm]
			}
		case 3:
			t := c.R[rm]
			if i&0x80 != 0 {
				c.R[14] = (c.R[15] - 2) | 1
			}
			c.bxWrite(t)
		}
	case 9:
		v, ok := c.Read32(c.R[15]&^3 + (i&0xff)<<2)
		if ok {
			c.R[(i>>8)&7] = v
		}
	case 10, 11:
		rt, rn, rm := i&7, (i>>3)&7, (i>>6)&7
		addr := c.R[rn] + c.R[rm]
		switch (i >> 9) & 7 {
		case 0:
			c.Write32(addr, c.R[rt])
		case 1:
			c.Write16(addr, c.R[rt])
		case 2:
			c.Write8(addr, c.R[rt])
		case 3:
			if v, ok := c.Read8(addr); ok {
				c.R[rt] = uint32(int32(int8(v)))
			}
		case 4:
			if v, ok := c.Read32(addr); ok {
				c.R[rt] = v
			}
		case 5:
			if v, ok := c.Read16(addr); ok {
				c.R[rt] = v
			}
		case 6:
			if v, ok := c.Read8(addr); ok {
				c.R[rt] = v
			}
		case 7:
			if v, ok := c.Read16(addr); ok {
				c.R[rt] = uint32(int32(int16(v)))
			}
		}
	case 12:
		c.Write32(c.R[(i>>3)&7]+((i>>6)&31)<<2, c.R[i&7])
	case 13:
		if v, ok := c.Read32(c.R[(i>>3)&7] + ((i>>6)&31)<<2); ok {
			c.R[i&7] = v
		}
	case 14:
		c.Write8(c.R[(i>>3)&7]+(i>>6)&31, c.R[i&7])
	case 15:
		if v, ok := c.Read8(c.R[(i>>3)&7] + (i>>6)&31); ok {
			c.R[i&7] = v
		}
	case 16:
		c.Write16(c.R[(i>>3)&7]+((i>>6)&31)<<1, c.R[i&7])
	case 17:
		if v, ok := c.Read16(c.R[(i>>3)&7] + ((i>>6)&31)<<1); ok {
			c.R[i&7] = v
		}
	case 18:
		c.Write32(c.R[13]+(i&0xff)<<2, c.R[(i>>8)&7])
	case 19:
		if v, ok := c.Read32(c.R[13] + (i&0xff)<<2); ok {
			c.R[(i>>8)&7] = v
		}
	case 20:
		c.R[(i>>8)&7] = c.R[15]&^3 + (i&0xff)<<2
	case 21:
		c.R[(i>>8)&7] = c.R[13] + (i&0xff)<<2
	case 22, 23:
		c.thumbMisc(i)
	case 24:
		rn := int((i >> 8) & 7)
		c.ldmstm(false, true, false, true, false, rn, i&0xff)
	case 25:
		rn := int((i >> 8) & 7)
		c.ldmstm(false, true, false, true, true, rn, i&0xff)
	case 26, 27:
		cond := (i >> 8) & 15
		if cond == 15 {
			c.enterException(excSVC, c.R[15]-2)
			// SVC inside IT block: advance IT in saved state — handled by caller order
			return
		}
		if cond == 14 {
			c.undef(i)
			return
		}
		if c.condPass(cond) {
			c.branchTo(c.R[15] + uint32(int32(int8(i)))<<1)
		}
	case 28:
		c.branchTo(c.R[15] + uint32(int32(i<<21)>>20))
	}
}

func (c *CPU) thumbMisc(i uint32) {
	switch (i >> 8) & 15 {
	case 0:
		if i&0x80 != 0 {
			c.R[13] -= (i & 0x7f) << 2
		} else {
			c.R[13] += (i & 0x7f) << 2
		}
	case 1, 3, 9, 11:
		rn := i & 7
		if (c.R[rn] == 0) != (i&(1<<11) != 0) {
			c.branchTo(c.R[15] + (i>>3)&0x40 + (i>>2)&0x3e)
		}
	case 2:
		rd, rm := i&7, (i>>3)&7
		switch (i >> 6) & 3 {
		case 0:
			c.R[rd] = uint32(int32(int16(c.R[rm])))
		case 1:
			c.R[rd] = uint32(int32(int8(c.R[rm])))
		case 2:
			c.R[rd] = c.R[rm] & 0xffff
		case 3:
			c.R[rd] = c.R[rm] & 0xff
		}
	case 4, 5:
		c.ldmstm(true, false, false, true, false, 13, i&0xff|(i&0x100)<<6)
	case 6:
		if i&0xffe8 == 0xb660 {
			im := uint32(2)
			if i&0x10 != 0 {
				im = 3
			}
			c.cps(im, i&4 != 0, i&2 != 0, i&1 != 0, false, 0)
		} else if i&0xfff7 == 0xb650 {
			c.E = i&8 != 0
		} else {
			c.undef(i)
		}
	case 10:
		rd, rm := i&7, (i>>3)&7
		switch (i >> 6) & 3 {
		case 0:
			c.R[rd] = bits.ReverseBytes32(c.R[rm])
		case 1:
			c.R[rd] = rev16(c.R[rm])
		case 3:
			c.R[rd] = revsh(c.R[rm])
		default:
			c.undef(i)
		}
	case 12, 13:
		c.ldmstm(false, true, false, true, true, 13, i&0xff|(i&0x100)<<7)
	case 14:
		c.IFSR = 2
		c.IFAR = c.R[15] - 4
		c.enterException(excPrefetch, c.R[15])
	case 15:
		if i&15 != 0 {
			c.IT = i & 0xff
			c.itAdv = false
		} else if (i>>4)&15 == 3 {
			c.Halted = true
		}
	default:
		c.undef(i)
	}
}

func thumbExpandImm(imm12 uint32, cin bool) (uint32, bool) {
	if imm12>>10 == 0 {
		b := imm12 & 0xff
		switch (imm12 >> 8) & 3 {
		case 0:
			return b, cin
		case 1:
			return b<<16 | b, cin
		case 2:
			return b<<24 | b<<8, cin
		}
		return b<<24 | b<<16 | b<<8 | b, cin
	}
	v := ror32(0x80|imm12&0x7f, imm12>>7)
	return v, v>>31 != 0
}

var t32dpOp = [16]int{0, 14, 12, 16, 1, -1, -1, -1, 4, -1, 5, 6, -1, 2, 3, -1}

func (c *CPU) t32dp(op uint32, s bool, rn, rd uint32, b uint32, shc bool, insn uint32) {
	aop := t32dpOp[op]
	if aop < 0 {
		c.undef(insn)
		return
	}
	a := c.R[rn]
	if rn == 15 && (op == 2 || op == 3) {
		a = 0
		if op == 3 {
			aop = 15
		} else {
			aop = 13
		}
	}
	if rd == 15 && s {
		switch op {
		case 0:
			c.dp(8, a, b, shc, true)
			return
		case 4:
			c.dp(9, a, b, shc, true)
			return
		case 8:
			c.dp(11, a, b, shc, true)
			return
		case 13:
			c.dp(10, a, b, shc, true)
			return
		}
	}
	r, _ := c.dp(uint32(aop), a, b, shc, s)
	if rd == 15 {
		c.undef(insn)
		return
	}
	c.R[rd] = r
}

func (c *CPU) execThumb32(hw1, hw2 uint32) {
	insn := hw1<<16 | hw2
	rn := hw1 & 15
	switch (hw1 >> 11) & 3 {
	case 1:
		switch {
		case hw1&0x0600 == 0 && hw1&0x40 == 0: // LDM/STM/RFE/SRS
			op := (hw1 >> 7) & 3
			l := hw1&0x10 != 0
			w := hw1&0x20 != 0
			if op == 0 || op == 3 {
				if c.priv == 0 {
					c.undef(insn)
					return
				}
				if l {
					c.rfe(op == 0, op == 3, w, int(rn))
				} else {
					c.srs(op == 0, op == 3, w, hw2&31)
				}
				return
			}
			c.ldmstm(op == 2, op == 1, false, w, l, int(rn), hw2)
		case hw1&0x0600 == 0:
			c.t32Dual(hw1, hw2)
		case hw1&0x0600 == 0x0200: // dp shifted register
			op := (hw1 >> 5) & 15
			s := hw1&0x10 != 0
			rd := (hw2 >> 8) & 15
			imm := (hw2>>10)&0x1c | (hw2>>6)&3
			typ := (hw2 >> 4) & 3
			rm := hw2 & 15
			if op == 6 { // PKH
				sh, _ := c.shiftImm(c.R[rm], typ&2, imm)
				if typ&2 != 0 {
					c.R[rd] = c.R[rn]&0xffff0000 | sh&0xffff
				} else {
					c.R[rd] = c.R[rn]&0xffff | sh&0xffff0000
				}
				return
			}
			b, shc := c.shiftImm(c.R[rm], typ, imm)
			c.t32dp(op, s, rn, rd, b, shc, insn)
		default:
			c.t32Coproc(insn)
		}
	case 2:
		if hw2&0x8000 != 0 {
			c.t32Branch(hw1, hw2)
			return
		}
		rd := (hw2 >> 8) & 15
		imm12 := (hw1&0x400)<<1 | (hw2>>4)&0x700 | hw2&0xff
		if hw1&0x200 == 0 {
			b, shc := thumbExpandImm(imm12, c.C)
			c.t32dp((hw1>>5)&15, hw1&0x10 != 0, rn, rd, b, shc, insn)
			return
		}
		op := (hw1 >> 4) & 31
		imm5 := (hw2>>10)&0x1c | (hw2>>6)&3
		switch op {
		case 0:
			if rn == 15 {
				c.R[rd] = c.R[15]&^3 + imm12
			} else {
				c.R[rd] = c.R[rn] + imm12
			}
		case 10:
			if rn == 15 {
				c.R[rd] = c.R[15]&^3 - imm12
			} else {
				c.R[rd] = c.R[rn] - imm12
			}
		case 4:
			c.R[rd] = rn<<12 | imm12
		case 12:
			c.R[rd] = c.R[rd]&0xffff | (rn<<12|imm12)<<16
		case 16, 18:
			n := uint(hw2&31) + 1
			if op == 18 && imm5 == 0 {
				a, q1 := sat(int64(int16(c.R[rn])), n)
				b, q2 := sat(int64(int16(c.R[rn]>>16)), n)
				c.R[rd] = uint32(a)&0xffff | uint32(b)<<16
				c.Q = c.Q || q1 || q2
				return
			}
			sh, _ := c.shiftImm(c.R[rn], (op&2)<<0, imm5)
			v, q := sat(int64(int32(sh)), n)
			c.R[rd] = uint32(v)
			c.Q = c.Q || q
		case 24, 26:
			n := uint(hw2 & 31)
			if op == 26 && imm5 == 0 {
				a, q1 := usat(int64(int16(c.R[rn])), n)
				b, q2 := usat(int64(int16(c.R[rn]>>16)), n)
				c.R[rd] = a&0xffff | b<<16
				c.Q = c.Q || q1 || q2
				return
			}
			sh, _ := c.shiftImm(c.R[rn], op&2, imm5)
			v, q := usat(int64(int32(sh)), n)
			c.R[rd] = v
			c.Q = c.Q || q
		case 20:
			wm1 := hw2 & 31
			c.R[rd] = uint32(int32(c.R[rn]<<(31-imm5-wm1)) >> (31 - wm1))
		case 28:
			wm1 := hw2 & 31
			c.R[rd] = c.R[rn] << (31 - imm5 - wm1) >> (31 - wm1)
		case 22:
			msb := hw2 & 31
			if msb < imm5 {
				c.undef(insn)
				return
			}
			mask := (uint32(0xffffffff) >> (31 - msb + imm5)) << imm5
			if rn == 15 {
				c.R[rd] &^= mask
			} else {
				c.R[rd] = c.R[rd]&^mask | (c.R[rn]<<imm5)&mask
			}
		default:
			c.undef(insn)
		}
	case 3:
		switch {
		case hw1&0x0700 == 0 || hw1&0x0710 == 0x0100 && false:
			c.t32LoadStore(hw1, hw2)
		case hw1&0x0600 == 0:
			if hw1&0x0110 == 0x0100 { // NEON element/structure load/store
				if !c.neonMem(insn&0x00ffffff | 0xf4000000) {
					c.undef(insn)
				}
				return
			}
			c.t32LoadStore(hw1, hw2)
		case hw1&0x0700 == 0x0200:
			c.t32DPReg(hw1, hw2)
		case hw1&0x0780 == 0x0300:
			c.t32Mul(hw1, hw2)
		case hw1&0x0780 == 0x0380:
			c.t32LongMul(hw1, hw2)
		default:
			c.t32Coproc(insn)
		}
	}
}

func (c *CPU) t32Coproc(insn uint32) {
	cp := (insn >> 8) & 15
	if insn&0xef000000 == 0xef000000 { // NEON data processing
		if !c.neonData(insn&0x00ffffff | 0xf2000000 | (insn>>28&1)<<24) {
			c.undef(insn)
		}
		return
	}
	if cp == 10 || cp == 11 {
		c.vfp(insn&0x0fffffff | 0xe0000000)
		return
	}
	if insn&0x0f000010 == 0x0e000010 {
		if !c.coproc(insn&(1<<20) != 0, cp, (insn>>21)&7, (insn>>16)&15, insn&15, (insn>>5)&7, int((insn>>12)&15)) {
			c.undef(insn)
		}
		return
	}
	c.undef(insn)
}

func (c *CPU) t32Dual(hw1, hw2 uint32) {
	insn := hw1<<16 | hw2
	rn := hw1 & 15
	p := hw1&0x100 != 0
	u := hw1&0x80 != 0
	w := hw1&0x20 != 0
	l := hw1&0x10 != 0
	rt := (hw2 >> 12) & 15
	rt2 := (hw2 >> 8) & 15
	if !p && !w {
		if !u {
			// STREX / LDREX
			addr := c.R[rn] + (hw2&0xff)<<2
			if l {
				c.exclusive(true, 0, addr, int(rt), 0, 0, 0)
			} else {
				c.exclusive(false, 0, addr, int(rt2), int(rt), 0, 0)
			}
			return
		}
		op3 := (hw2 >> 4) & 15
		rd := hw2 & 15
		addr := c.R[rn]
		if l && op3 < 2 { // TBB/TBH
			var off uint32
			var ok bool
			if op3 == 1 {
				off, ok = c.Read16(addr + c.R[hw2&15]<<1)
			} else {
				off, ok = c.Read8(addr + c.R[hw2&15])
			}
			if ok {
				c.branchTo(c.R[15] + off*2)
			}
			return
		}
		var size uint32
		switch op3 {
		case 4:
			size = 2
		case 5:
			size = 3
		case 7:
			size = 1
		default:
			c.undef(insn)
			return
		}
		if l {
			c.exclusive(true, size, addr, int(rt), 0, 0, int(rt2))
		} else {
			c.exclusive(false, size, addr, int(rd), int(rt), int(rt2), 0)
		}
		return
	}
	off := (hw2 & 0xff) << 2
	base := c.R[rn]
	if rn == 15 {
		base &^= 3
	}
	ea := base - off
	if u {
		ea = base + off
	}
	addr := ea
	if !p {
		addr = base
	}
	if l {
		v1, ok := c.Read32(addr)
		if !ok {
			return
		}
		v2, ok := c.Read32(addr + 4)
		if !ok {
			return
		}
		if w {
			c.R[rn] = ea
		}
		c.R[rt], c.R[rt2] = v1, v2
	} else {
		if !c.Write32(addr, c.R[rt]) || !c.Write32(addr+4, c.R[rt2]) {
			return
		}
		if w {
			c.R[rn] = ea
		}
	}
}

func (c *CPU) t32Branch(hw1, hw2 uint32) {
	insn := hw1<<16 | hw2
	s := (hw1 >> 10) & 1
	j1, j2 := (hw2>>13)&1, (hw2>>11)&1
	switch (hw2 >> 12) & 5 {
	case 0:
		if (hw1>>7)&7 != 7 {
			if c.condPass((hw1 >> 6) & 15) {
				imm := s<<20 | j2<<19 | j1<<18 | (hw1&0x3f)<<12 | (hw2&0x7ff)<<1
				c.branchTo(c.R[15] + uint32(int32(imm<<11)>>11))
			}
			return
		}
		op := (hw1 >> 4) & 0x7f
		switch {
		case op&0x7e == 0x38: // MSR
			c.msr(hw1&0x10 != 0, (hw2>>8)&15, c.R[hw1&15])
		case op == 0x3a:
			if hw2&0x0700 == 0 {
				if hw2&0xff == 3 {
					c.Halted = true
				}
			} else {
				c.cps((hw2>>9)&3, hw2&0x80 != 0, hw2&0x40 != 0, hw2&0x20 != 0, hw2&0x100 != 0, hw2&31)
			}
		case op == 0x3b:
			if (hw2>>4)&15 == 2 {
				c.exclValid = false
			}
		case op == 0x3c:
			c.bxWrite(c.R[hw1&15])
		case op == 0x3d:
			c.exceptionReturn(c.R[14] - hw2&0xff)
		case op&0x7e == 0x3e: // MRS
			rd := (hw2 >> 8) & 15
			if hw1&0x10 != 0 {
				c.R[rd] = c.SPSR()
			} else {
				c.R[rd] = c.CPSR() & 0xf8ff03df
			}
		default:
			c.undef(insn)
		}
	case 1, 4, 5:
		i1, i2 := ^(j1^s)&1, ^(j2^s)&1
		imm := s<<24 | i1<<23 | i2<<22 | (hw1&0x3ff)<<12 | (hw2&0x7ff)<<1
		off := uint32(int32(imm<<7) >> 7)
		k := (hw2 >> 12) & 5
		if k != 1 {
			c.R[14] = c.R[15] | 1
		}
		if k == 4 {
			c.T = false
			c.R[15] = (c.R[15]&^3 + off) &^ 3
			c.branch = true
		} else {
			c.branchTo(c.R[15] + off)
		}
	}
}

func (c *CPU) t32LoadStore(hw1, hw2 uint32) {
	insn := hw1<<16 | hw2
	rn := hw1 & 15
	rt := (hw2 >> 12) & 15
	load := hw1&0x10 != 0
	size := (hw1 >> 5) & 3
	sign := hw1&0x100 != 0
	if size == 3 || (!load && sign) {
		c.undef(insn)
		return
	}
	var addr, ea uint32
	wb := false
	user := false
	base := c.R[rn]
	if rn == 15 {
		if !load {
			c.undef(insn)
			return
		}
		base &^= 3
		if hw1&0x80 != 0 {
			addr = base + hw2&0xfff
		} else {
			addr = base - hw2&0xfff
		}
	} else if hw1&0x80 != 0 {
		addr = base + hw2&0xfff
	} else if hw2&0x800 != 0 {
		p := hw2&0x400 != 0
		u := hw2&0x200 != 0
		w := hw2&0x100 != 0
		if !p && !w {
			c.undef(insn)
			return
		}
		off := hw2 & 0xff
		if u {
			ea = base + off
		} else {
			ea = base - off
		}
		addr = ea
		if !p {
			addr = base
		}
		wb = w
		user = p && u && !w
	} else {
		if hw2&0x7c0 != 0 {
			c.undef(insn)
			return
		}
		addr = base + c.R[hw2&15]<<((hw2>>4)&3)
	}
	if load && rt == 15 && size != 2 {
		return // PLD/PLI
	}
	oldpriv := c.priv
	if user {
		c.priv = 0
	}
	var v uint32
	ok := false
	if load {
		switch size {
		case 0:
			v, ok = c.Read8(addr)
			if sign {
				v = uint32(int32(int8(v)))
			}
		case 1:
			v, ok = c.Read16(addr)
			if sign {
				v = uint32(int32(int16(v)))
			}
		case 2:
			v, ok = c.Read32(addr)
		}
	} else {
		switch size {
		case 0:
			ok = c.Write8(addr, c.R[rt])
		case 1:
			ok = c.Write16(addr, c.R[rt])
		case 2:
			ok = c.Write32(addr, c.R[rt])
		}
	}
	if !ok {
		return
	}
	c.priv = oldpriv
	if wb {
		c.R[rn] = ea
	}
	if load {
		if rt == 15 {
			c.bxWrite(v)
		} else {
			c.R[rt] = v
		}
	}
}

func (c *CPU) t32DPReg(hw1, hw2 uint32) {
	insn := hw1<<16 | hw2
	rn := hw1 & 15
	rd := (hw2 >> 8) & 15
	rm := hw2 & 15
	if hw2&0xf000 != 0xf000 {
		c.undef(insn)
		return
	}
	if hw1&0x80 == 0 {
		if hw2&0x80 == 0 {
			if hw2&0xf0 != 0 {
				c.undef(insn)
				return
			}
			r, co := c.shiftReg(c.R[rn], (hw1>>5)&3, c.R[rm])
			c.R[rd] = r
			if hw1&0x10 != 0 {
				c.setNZ(r)
				c.C = co
			}
			return
		}
		v := ror32(c.R[rm], ((hw2>>4)&3)*8)
		add := uint32(0)
		if rn != 15 {
			add = c.R[rn]
		}
		switch (hw1 >> 4) & 7 {
		case 0:
			c.R[rd] = uint32(int32(int16(v))) + add
		case 1:
			c.R[rd] = v&0xffff + add
		case 2:
			lo := uint32(int32(int8(v))) + add
			hi := uint32(int32(int8(v>>16))) + add>>16
			c.R[rd] = lo&0xffff | hi<<16
		case 3:
			lo := v&0xff + add
			hi := (v>>16)&0xff + add>>16
			c.R[rd] = lo&0xffff | hi<<16
		case 4:
			c.R[rd] = uint32(int32(int8(v))) + add
		case 5:
			c.R[rd] = v&0xff + add
		default:
			c.undef(insn)
		}
		return
	}
	if hw2&0x80 == 0 {
		op1 := (hw1 >> 4) & 7
		aop := [8]uint32{4, 0, 1, 99, 7, 3, 2, 99}[op1]
		kind := (hw2>>4)&3 + 1
		if aop == 99 || kind == 4 {
			c.undef(insn)
			return
		}
		r, ok := c.parallel(hw2&0x40 != 0, kind, aop, c.R[rn], c.R[rm])
		if !ok {
			c.undef(insn)
			return
		}
		c.R[rd] = r
		return
	}
	op2 := (hw2 >> 4) & 3
	switch (hw1 >> 4) & 3 {
	case 0:
		c.R[rd] = c.qadd(int32(c.R[rm]), int32(c.R[rn]), op2&2 != 0, op2&1 != 0)
	case 1:
		switch op2 {
		case 0:
			c.R[rd] = bits.ReverseBytes32(c.R[rm])
		case 1:
			c.R[rd] = rev16(c.R[rm])
		case 2:
			c.R[rd] = bits.Reverse32(c.R[rm])
		case 3:
			c.R[rd] = revsh(c.R[rm])
		}
	case 2:
		if op2 == 0 {
			c.R[rd] = c.sel(c.R[rn], c.R[rm])
		} else {
			c.undef(insn)
		}
	case 3:
		if op2 == 0 {
			c.R[rd] = uint32(bits.LeadingZeros32(c.R[rm]))
		} else {
			c.undef(insn)
		}
	}
}

func (c *CPU) t32Mul(hw1, hw2 uint32) {
	insn := hw1<<16 | hw2
	rn := hw1 & 15
	ra := (hw2 >> 12) & 15
	rd := (hw2 >> 8) & 15
	rm := hw2 & 15
	op2 := (hw2 >> 4) & 15
	a, b := c.R[rn], c.R[rm]
	acc := uint32(0)
	if ra != 15 {
		acc = c.R[ra]
	}
	switch (hw1 >> 4) & 7 {
	case 0:
		if op2 == 0 {
			c.R[rd] = a*b + acc
		} else if op2 == 1 {
			c.R[rd] = acc - a*b
		} else {
			c.undef(insn)
		}
	case 1:
		var sa, sb int64
		if op2&2 != 0 {
			sa = int64(int16(a >> 16))
		} else {
			sa = int64(int16(a))
		}
		if op2&1 != 0 {
			sb = int64(int16(b >> 16))
		} else {
			sb = int64(int16(b))
		}
		r := sa*sb + int64(int32(acc))
		if r != int64(int32(r)) {
			c.Q = true
		}
		c.R[rd] = uint32(r)
	case 2:
		c.R[rd] = c.smlad(a, b, acc, false, op2&1 != 0)
	case 3:
		var sb int64
		if op2&1 != 0 {
			sb = int64(int16(b >> 16))
		} else {
			sb = int64(int16(b))
		}
		r := (int64(int32(a))*sb)>>16 + int64(int32(acc))
		if r != int64(int32(r)) {
			c.Q = true
		}
		c.R[rd] = uint32(r)
	case 4:
		c.R[rd] = c.smlad(a, b, acc, true, op2&1 != 0)
	case 5, 6:
		p := int64(int32(a)) * int64(int32(b))
		var r int64
		if (hw1>>4)&7 == 5 {
			r = int64(acc)<<32 + p
		} else {
			r = int64(acc)<<32 - p
		}
		if op2&1 != 0 {
			r += 0x80000000
		}
		c.R[rd] = uint32(uint64(r) >> 32)
	case 7:
		c.R[rd] = usad8(a, b) + acc
	}
}

func (c *CPU) t32LongMul(hw1, hw2 uint32) {
	insn := hw1<<16 | hw2
	rn := hw1 & 15
	lo := (hw2 >> 12) & 15
	hi := (hw2 >> 8) & 15
	rm := hw2 & 15
	op2 := (hw2 >> 4) & 15
	a, b := c.R[rn], c.R[rm]
	acc := uint64(c.R[hi])<<32 | uint64(c.R[lo])
	var r uint64
	switch (hw1 >> 4) & 7 {
	case 0:
		r = uint64(int64(int32(a)) * int64(int32(b)))
	case 2:
		r = uint64(a) * uint64(b)
	case 4:
		switch {
		case op2 == 0:
			r = uint64(int64(int32(a))*int64(int32(b))) + acc
		case op2&12 == 8:
			var sa, sb int64
			if op2&2 != 0 {
				sa = int64(int16(a >> 16))
			} else {
				sa = int64(int16(a))
			}
			if op2&1 != 0 {
				sb = int64(int16(b >> 16))
			} else {
				sb = int64(int16(b))
			}
			r = uint64(sa*sb) + acc
		case op2&14 == 12:
			r = c.smlald(a, b, acc, false, op2&1 != 0)
		default:
			c.undef(insn)
			return
		}
	case 5:
		if op2&14 != 12 {
			c.undef(insn)
			return
		}
		r = c.smlald(a, b, acc, true, op2&1 != 0)
	case 6:
		if op2 == 0 {
			r = uint64(a)*uint64(b) + acc
		} else if op2 == 6 {
			r = uint64(a)*uint64(b) + uint64(c.R[hi]) + uint64(c.R[lo])
		} else {
			c.undef(insn)
			return
		}
	default: // SDIV/UDIV not present on Cortex-A8
		c.undef(insn)
		return
	}
	c.R[lo], c.R[hi] = uint32(r), uint32(r>>32)
}
