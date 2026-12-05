package arm

import "math"

const (
	fpsid = 0x410330c3
	mvfr0 = 0x11110222
	mvfr1 = 0x00000011
)

func (c *CPU) getS(n uint32) uint32 { return uint32(c.D[n>>1] >> ((n & 1) * 32)) }
func (c *CPU) setS(n uint32, v uint32) {
	sh := (n & 1) * 32
	c.D[n>>1] = c.D[n>>1]&^(uint64(0xffffffff)<<sh) | uint64(v)<<sh
}
func (c *CPU) getF(n uint32) float32     { return math.Float32frombits(c.getS(n)) }
func (c *CPU) setF(n uint32, f float32)  { c.setS(n, math.Float32bits(f)) }
func (c *CPU) getDf(n uint32) float64    { return math.Float64frombits(c.D[n]) }
func (c *CPU) setDf(n uint32, f float64) { c.D[n] = math.Float64bits(f) }

func (c *CPU) fpRound(f float64) float64 {
	switch (c.FPSCR >> 22) & 3 {
	case 0:
		return math.RoundToEven(f)
	case 1:
		return math.Ceil(f)
	case 2:
		return math.Floor(f)
	}
	return math.Trunc(f)
}

func f2i(f float64, signed bool, bitsN uint) uint32 {
	if f != f {
		return 0
	}
	if signed {
		max := float64(int64(1)<<(bitsN-1)) - 1
		min := -float64(int64(1) << (bitsN - 1))
		if f >= max {
			return uint32(int64(max))
		}
		if f <= min {
			return uint32(int64(min))
		}
		return uint32(int64(f))
	}
	max := float64(uint64(1)<<bitsN) - 1
	if f >= max {
		return uint32(uint64(max))
	}
	if f <= 0 {
		return 0
	}
	return uint32(uint64(f))
}

func (c *CPU) fcmp(a, b float64) {
	var f uint32
	switch {
	case a != a || b != b:
		f = 3
	case a == b:
		f = 6
	case a < b:
		f = 8
	default:
		f = 2
	}
	c.FPSCR = c.FPSCR&0x0fffffff | f<<28
}

func (c *CPU) vfp(insn uint32) {
	// access checks
	acc := (c.CPACR >> 20) & 3
	if acc == 0 || (acc == 1 && c.priv == 0) {
		c.undef(insn)
		return
	}
	isSys := insn&0x0fe00f10 == 0x0ee00a10 // VMRS/VMSR
	if c.FPEXC&(1<<30) == 0 {
		if !(isSys && c.priv != 0) {
			c.undef(insn)
			return
		}
		reg := (insn >> 16) & 15
		if reg == 1 {
			c.undef(insn)
			return
		}
	}
	dbl := insn&0x100 != 0
	vd := (insn >> 12) & 15
	vn := (insn >> 16) & 15
	vm := insn & 15
	D := (insn >> 22) & 1
	N := (insn >> 7) & 1
	M := (insn >> 5) & 1
	var d, n, m uint32
	if dbl {
		d, n, m = D<<4|vd, N<<4|vn, M<<4|vm
	} else {
		d, n, m = vd<<1|D, vn<<1|N, vm<<1|M
	}
	switch (insn >> 24) & 15 {
	case 14:
		if insn&0x10 != 0 {
			c.vfpXfer(insn)
			return
		}
		op := (insn>>20)&8 | (insn>>20)&3 // p q r
		s := insn&0x40 != 0
		if op == 11 {
			if !s { // VMOV imm
				imm := vn<<4 | vm
				if dbl {
					v := uint64(imm>>7)<<63 | uint64(^imm>>6&1)<<62 | uint64(imm&0x3f)<<48
					if imm&0x40 != 0 {
						v |= 0xff << 54
					}
					c.D[d] = v
				} else {
					v := (imm>>7)<<31 | (^imm>>6&1)<<30 | (imm&0x3f)<<19
					if imm&0x40 != 0 {
						v |= 0x1f << 25
					}
					c.setS(d, v)
				}
				return
			}
			c.vfpExt(insn, dbl, d, m, vn, N)
			return
		}
		if dbl {
			a, b, acc := c.getDf(n), c.getDf(m), c.getDf(d)
			var r float64
			switch op {
			case 0:
				p := a * b
				if s {
					r = acc - p
				} else {
					r = acc + p
				}
			case 1:
				p := a * b
				if s {
					r = -acc - p
				} else {
					r = -acc + p
				}
			case 2:
				r = a * b
				if s {
					r = -r
				}
			case 3:
				if s {
					r = a - b
				} else {
					r = a + b
				}
			case 8:
				r = a / b
			default:
				c.undef(insn)
				return
			}
			c.setDf(d, r)
		} else {
			a, b, acc := c.getF(n), c.getF(m), c.getF(d)
			var r float32
			switch op {
			case 0:
				p := float32(a * b)
				if s {
					r = acc - p
				} else {
					r = acc + p
				}
			case 1:
				p := float32(a * b)
				if s {
					r = -acc - p
				} else {
					r = -acc + p
				}
			case 2:
				r = float32(a * b)
				if s {
					r = -r
				}
			case 3:
				if s {
					r = a - b
				} else {
					r = a + b
				}
			case 8:
				r = a / b
			default:
				c.undef(insn)
				return
			}
			c.setF(d, r)
		}
	case 12, 13:
		c.vfpMem(insn, dbl, d)
	default:
		c.undef(insn)
	}
}

func (c *CPU) vfpExt(insn uint32, dbl bool, d, m, opc2, o7 uint32) {
	switch opc2 {
	case 0:
		if o7 == 0 {
			if dbl {
				c.D[d] = c.D[m]
			} else {
				c.setS(d, c.getS(m))
			}
		} else if dbl {
			c.D[d] = c.D[m] &^ (1 << 63)
		} else {
			c.setS(d, c.getS(m)&0x7fffffff)
		}
	case 1:
		if o7 == 0 {
			if dbl {
				c.D[d] = c.D[m] ^ (1 << 63)
			} else {
				c.setS(d, c.getS(m)^0x80000000)
			}
		} else if dbl {
			c.setDf(d, math.Sqrt(c.getDf(m)))
		} else {
			c.setF(d, float32(math.Sqrt(float64(c.getF(m)))))
		}
	case 4, 5:
		var a, b float64
		if dbl {
			a = c.getDf(d)
			if opc2 == 4 {
				b = c.getDf(m)
			}
		} else {
			a = float64(c.getF(d))
			if opc2 == 4 {
				b = float64(c.getF(m))
			}
		}
		c.fcmp(a, b)
	case 7:
		if o7 == 0 {
			c.undef(insn)
			return
		}
		D := (insn >> 22) & 1
		vd := (insn >> 12) & 15
		if dbl { // double -> single: dest is single
			c.setF(vd<<1|D, float32(c.getDf(m)))
		} else {
			c.setDf(D<<4|vd, float64(c.getF(m)))
		}
	case 8:
		// int (in Sm) -> fp
		M := (insn >> 5) & 1
		sm := (insn&15)<<1 | M
		iv := c.getS(sm)
		var f float64
		if o7 != 0 {
			f = float64(int32(iv))
		} else {
			f = float64(iv)
		}
		if dbl {
			c.setDf(d, f)
		} else {
			if o7 != 0 {
				c.setF(d, float32(int32(iv)))
			} else {
				c.setF(d, float32(iv))
			}
		}
	case 12, 13:
		var f float64
		if dbl {
			f = c.getDf(m)
		} else {
			f = float64(c.getF(m))
		}
		if o7 != 0 {
			f = math.Trunc(f)
		} else {
			f = c.fpRound(f)
		}
		D := (insn >> 22) & 1
		vd := (insn >> 12) & 15
		c.setS(vd<<1|D, f2i(f, opc2 == 13, 32))
	case 10, 11, 14, 15:
		// fixed point; operand and dest are Vd
		unsigned := opc2&1 != 0
		size := uint32(16)
		if o7 != 0 {
			size = 32
		}
		imm := (insn&15)<<1 | (insn>>5)&1
		frac := int(size) - int(imm)
		scale := math.Ldexp(1, frac)
		if opc2&4 != 0 { // to fixed
			var f float64
			if dbl {
				f = c.getDf(d)
			} else {
				f = float64(c.getF(d))
			}
			f = math.Trunc(f * scale)
			r := f2i(f, !unsigned, uint(size))
			if size == 16 {
				if unsigned {
					r &= 0xffff
				} else {
					r = uint32(int32(int16(r)))
				}
			}
			if dbl {
				if unsigned {
					c.D[d] = uint64(r)
				} else {
					c.D[d] = uint64(int64(int32(r)))
				}
			} else {
				c.setS(d, r)
			}
		} else {
			var iv uint32
			if dbl {
				iv = uint32(c.D[d])
			} else {
				iv = c.getS(d)
			}
			var f float64
			if size == 16 {
				if unsigned {
					f = float64(iv & 0xffff)
				} else {
					f = float64(int16(iv))
				}
			} else if unsigned {
				f = float64(iv)
			} else {
				f = float64(int32(iv))
			}
			f /= scale
			if dbl {
				c.setDf(d, f)
			} else {
				c.setF(d, float32(f))
			}
		}
	default:
		c.undef(insn)
	}
}

func (c *CPU) vfpXfer(insn uint32) {
	l := insn&(1<<20) != 0
	a := (insn >> 21) & 7
	rt := (insn >> 12) & 15
	vn := (insn >> 16) & 15
	N := (insn >> 7) & 1
	if insn&0x100 == 0 {
		switch a {
		case 0:
			sn := vn<<1 | N
			if l {
				c.R[rt] = c.getS(sn)
			} else {
				c.setS(sn, c.R[rt])
			}
		case 7:
			if l {
				var v uint32
				switch vn {
				case 0:
					v = fpsid
				case 1:
					v = c.FPSCR
				case 6:
					v = mvfr1
				case 7:
					v = mvfr0
				case 8:
					v = c.FPEXC
				default:
					c.undef(insn)
					return
				}
				if vn != 1 && c.priv == 0 {
					c.undef(insn)
					return
				}
				c.setRegMRC(int(rt), v)
			} else {
				switch vn {
				case 0:
				case 1:
					c.FPSCR = c.R[rt]
				case 8:
					if c.priv == 0 {
						c.undef(insn)
						return
					}
					c.FPEXC = c.R[rt] & 0x40000000
				default:
					c.undef(insn)
				}
			}
		default:
			c.undef(insn)
		}
		return
	}
	dn := N<<4 | vn
	opc1 := (insn >> 21) & 3
	opc2 := (insn >> 5) & 3
	// VDUP from a core register
	if insn&(1<<23) != 0 && !l {
		be := (insn>>21)&2 | (insn>>5)&1
		q := insn&(1<<21) != 0
		var size uint32
		switch be {
		case 0:
			size = 2
		case 1:
			size = 1
		case 2:
			size = 0
		default:
			c.undef(insn)
			return
		}
		regs := uint32(1)
		if q {
			regs = 2
		}
		for r := uint32(0); r < regs; r++ {
			for i := uint32(0); i < 64>>(3+size); i++ {
				c.nSet(dn+r, size, i, uint64(c.R[rt])&(1<<(8<<size)-1))
			}
		}
		return
	}
	// scalar <-> core: 8-, 16- and 32-bit lanes
	var size, idx uint32
	switch {
	case opc1&2 != 0:
		size, idx = 0, (opc1&1)<<2|opc2
	case opc2&1 != 0:
		size, idx = 1, (opc1&1)<<1|opc2>>1
	case opc2&2 == 0:
		size, idx = 2, opc1&1
	default:
		c.undef(insn)
		return
	}
	if l {
		v := c.nGet(dn, size, idx)
		if insn&(1<<23) == 0 && size < 2 { // signed
			v = uint64(sext(v, 8<<size))
		}
		c.R[rt] = uint32(v)
	} else {
		c.nSet(dn, size, idx, uint64(c.R[rt])&(1<<(8<<size)-1))
	}
}

func (c *CPU) vfpMem(insn uint32, dbl bool, d uint32) {
	rn := (insn >> 16) & 15
	l := insn&(1<<20) != 0
	if insn&0x0fe00000 == 0x0c400000 { // 64-bit transfer
		rt := (insn >> 12) & 15
		rt2 := rn
		m := insn & 15
		M := (insn >> 5) & 1
		if insn&0xd0 != 0x10 {
			c.undef(insn)
			return
		}
		if dbl {
			dm := M<<4 | m
			if l {
				c.R[rt], c.R[rt2] = uint32(c.D[dm]), uint32(c.D[dm]>>32)
			} else {
				c.D[dm] = uint64(c.R[rt2])<<32 | uint64(c.R[rt])
			}
		} else {
			sm := m<<1 | M
			if l {
				c.R[rt], c.R[rt2] = c.getS(sm), c.getS(sm+1)
			} else {
				c.setS(sm, c.R[rt])
				c.setS(sm+1, c.R[rt2])
			}
		}
		return
	}
	p := insn&(1<<24) != 0
	u := insn&(1<<23) != 0
	w := insn&(1<<21) != 0
	imm := insn & 0xff
	base := c.R[rn]
	if rn == 15 {
		base &^= 3
	}
	if p && !w { // VLDR/VSTR
		addr := base + imm<<2
		if !u {
			addr = base - imm<<2
		}
		if l {
			lo, ok := c.Read32(addr)
			if !ok {
				return
			}
			if dbl {
				hi, ok := c.Read32(addr + 4)
				if !ok {
					return
				}
				c.D[d] = uint64(hi)<<32 | uint64(lo)
			} else {
				c.setS(d, lo)
			}
		} else if dbl {
			if c.Write32(addr, uint32(c.D[d])) {
				c.Write32(addr+4, uint32(c.D[d]>>32))
			}
		} else {
			c.Write32(addr, c.getS(d))
		}
		return
	}
	if p == u {
		c.undef(insn)
		return
	}
	addr := base
	if !u {
		addr = base - imm<<2
	}
	wbv := base + imm<<2
	if !u {
		wbv = addr
	}
	var cnt uint32
	if dbl {
		cnt = imm >> 1
	} else {
		cnt = imm
	}
	if l {
		// read all first so a fault leaves state untouched
		words := imm &^ 0
		if dbl {
			words = cnt * 2
		}
		var buf [64]uint32
		for i := uint32(0); i < words && i < 64; i++ {
			v, ok := c.Read32(addr + i*4)
			if !ok {
				return
			}
			buf[i] = v
		}
		for i := uint32(0); i < cnt; i++ {
			if dbl {
				if d+i < 32 {
					c.D[d+i] = uint64(buf[2*i+1])<<32 | uint64(buf[2*i])
				}
			} else if d+i < 64 {
				c.setS(d+i, buf[i])
			}
		}
	} else {
		for i := uint32(0); i < cnt; i++ {
			if dbl {
				if d+i >= 32 {
					break
				}
				if !c.Write32(addr+i*8, uint32(c.D[d+i])) || !c.Write32(addr+i*8+4, uint32(c.D[d+i]>>32)) {
					return
				}
			} else {
				if d+i >= 64 {
					break
				}
				if !c.Write32(addr+i*4, c.getS(d+i)) {
					return
				}
			}
		}
	}
	if w {
		c.R[rn] = wbv
	}
}
