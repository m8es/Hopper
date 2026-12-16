package arm

import (
	"encoding/binary"
	"math"
	"math/bits"
)

// Advanced SIMD (NEON), as iOS apps compiled for armv7 use it. Integer and
// single-precision forms of the common instructions; the decoder follows
// the ARM ARM's A7.4 tables. Floating point here runs flush-to-zero and
// round-to-nearest like the hardware's "standard FPSCR value".

// element access on the 64-bit D registers
func (c *CPU) nGet(d uint32, size uint32, i uint32) uint64 {
	w := uint32(8) << size
	if w == 64 {
		return c.D[d&31]
	}
	return c.D[d&31] >> (i * w) & (1<<w - 1)
}

func (c *CPU) nSet(d uint32, size uint32, i uint32, v uint64) {
	w := uint32(8) << size
	if w == 64 {
		c.D[d&31] = v
		return
	}
	mask := uint64(1<<w-1) << (i * w)
	c.D[d&31] = c.D[d&31]&^mask | v<<(i*w)&mask
}

func sext(v uint64, w uint32) int64 { return int64(v<<(64-w)) >> (64 - w) }

func f32(v uint64) float32 { return math.Float32frombits(uint32(v)) }
func u32f(f float32) uint64 {
	b := math.Float32bits(f)
	if b&0x7f800000 == 0 { // flush denormals to zero
		b &= 0x80000000
	}
	return uint64(b)
}

// neonData executes an Advanced SIMD data-processing instruction in its ARM
// encoding (Thumb callers convert first). It reports false if the
// instruction isn't implemented.
func (c *CPU) neonData(insn uint32) bool {
	u := insn >> 24 & 1
	a := insn >> 19 & 31
	b := insn >> 8 & 15
	cc := insn >> 4 & 15
	switch {
	case a&0x10 == 0:
		return c.neon3Same(insn)
	case a&0x17 == 0x10 && cc&9 == 1:
		return c.neonImm(insn)
	case cc&1 == 1 && (a&0x17 != 0x10 || cc&8 != 0):
		return c.neonShift(insn)
	case u == 0 && a&0x16 == 0x16 && cc&1 == 0:
		return c.neonExt(insn)
	case u == 1 && a&0x16 == 0x16 && cc&1 == 0:
		switch {
		case b&8 == 0:
			return c.neon2Misc(insn)
		case b&0xc == 8:
			return c.neonTbl(insn)
		case b == 12 && cc&9 == 0:
			return c.neonDupScalar(insn)
		}
		return false
	case a&0x14 != 0x14 || a&0x16 != 0x16:
		if cc&5 == 0 {
			return c.neon3Diff(insn)
		}
		if cc&5 == 4 {
			return c.neonScalar(insn)
		}
	}
	return false
}

func nRegs(insn uint32) (d, n, m uint32) {
	d = insn>>12&15 | insn>>18&16
	n = insn>>16&15 | insn>>3&16
	m = insn&15 | insn>>1&16
	return
}

// lanes runs f over every element of a D or Q operation.
func (c *CPU) lanes(q bool, size uint32, f func(r, i uint32)) {
	regs := uint32(1)
	if q {
		regs = 2
	}
	per := 64 >> (3 + size)
	for r := uint32(0); r < regs; r++ {
		for i := uint32(0); i < uint32(per); i++ {
			f(r, i)
		}
	}
}

func satS(v int64, w uint32) (int64, bool) {
	lo, hi := -(int64(1) << (w - 1)), int64(1)<<(w-1)-1
	if v < lo {
		return lo, true
	}
	if v > hi {
		return hi, true
	}
	return v, false
}

func satU(v int64, w uint32) (uint64, bool) {
	if v < 0 {
		return 0, true
	}
	if w < 64 && v > int64(1)<<w-1 {
		return 1<<w - 1, true
	}
	return uint64(v), false
}

func (c *CPU) neon3Same(insn uint32) bool {
	d, n, m := nRegs(insn)
	q := insn&(1<<6) != 0
	u := insn>>24&1 == 1
	size := insn >> 20 & 3
	opc := insn >> 8 & 15
	bb := insn>>4&1 == 1
	w := uint32(8) << size
	// snapshot operands (destination may overlap)
	regs := uint32(1)
	if q {
		regs = 2
	}
	var vn, vm, vd [2]uint64
	for r := uint32(0); r < regs; r++ {
		vn[r], vm[r], vd[r] = c.D[(n+r)&31], c.D[(m+r)&31], c.D[(d+r)&31]
	}
	// the float arithmetic games' maths is made of, worked directly
	// (VADD, VSUB, VMLA, VMLS and VMUL .F32)
	if opc == 13 && (!u || bb && size&2 == 0) && !noNeonFast {
		sub := size&2 != 0
		for r := uint32(0); r < regs; r++ {
			x0, x1 := f32(vn[r]&0xffffffff), f32(vn[r]>>32)
			y0, y1 := f32(vm[r]&0xffffffff), f32(vm[r]>>32)
			var o0, o1 float32
			switch {
			case u: // VMUL
				o0, o1 = x0*y0, x1*y1
			case !bb && !sub:
				o0, o1 = x0+y0, x1+y1
			case !bb:
				o0, o1 = x0-y0, x1-y1
			case !sub:
				a0, a1 := f32(vd[r]&0xffffffff), f32(vd[r]>>32)
				o0, o1 = a0+x0*y0, a1+x1*y1
			default:
				a0, a1 := f32(vd[r]&0xffffffff), f32(vd[r]>>32)
				o0, o1 = a0-x0*y0, a1-x1*y1
			}
			c.D[(d+r)&31] = u32f(o0) | u32f(o1)<<32
		}
		return true
	}
	// VSHL by register (libpng and image code shift bytes this way),
	// worked lane by lane without the closures below
	if opc == 4 && !bb && w < 64 && !noNeonFast {
		mask := uint64(1)<<w - 1
		for r := uint32(0); r < regs; r++ {
			var o uint64
			for i := uint32(0); i < 64; i += w {
				x := vm[r] >> i & mask
				sh := int64(int8(vn[r] >> i))
				var v uint64
				switch {
				case sh >= int64(w) || -sh >= int64(w) && u:
				case sh >= 0:
					v = x << sh & mask
				case u:
					v = x >> -sh
				default:
					v = uint64(sext(x, w)>>min(-sh, int64(w)-1)) & mask
				}
				o |= v << i
			}
			c.D[(d+r)&31] = o
		}
		return true
	}
	get := func(src *[2]uint64, r, i uint32) uint64 {
		if w == 64 {
			return src[r]
		}
		return src[r] >> (i * w) & (1<<w - 1)
	}
	ints := func(f func(x, y, acc uint64) uint64) bool {
		c.lanes(q, size, func(r, i uint32) {
			c.nSet(d+r, size, i, f(get(&vn, r, i), get(&vm, r, i), get(&vd, r, i))&(1<<w-1|^uint64(0)*b2u64(w == 64)))
		})
		return true
	}
	floats := func(f func(x, y, acc float32) uint64) bool {
		if size&2 != 0 && opc != 13 && opc != 14 && opc != 15 {
			return false
		}
		c.lanes(q, 2, func(r, i uint32) {
			x, y, acc := f32(get32(vn[r], i)), f32(get32(vm[r], i)), f32(get32(vd[r], i))
			c.nSet(d+r, 2, i, f(x, y, acc))
		})
		return true
	}
	sx := func(v uint64) int64 { return sext(v, w) }
	switch opc {
	case 0: // VHADD / VQADD
		if !bb {
			return ints(func(x, y, _ uint64) uint64 {
				if u {
					return (x + y) >> 1
				}
				return uint64((sx(x) + sx(y)) >> 1)
			})
		}
		return ints(func(x, y, _ uint64) uint64 {
			if u {
				r, sat := satU(int64(x)+int64(y), w)
				if w == 64 {
					s, carry := bits.Add64(x, y, 0)
					r, sat = s, carry != 0
					if sat {
						r = ^uint64(0)
					}
				}
				if sat {
					c.FPSCR |= 1 << 27
				}
				return r
			}
			r, sat := satS(sx(x)+sx(y), w)
			if sat {
				c.FPSCR |= 1 << 27
			}
			return uint64(r)
		})
	case 1:
		if !bb { // VRHADD
			return ints(func(x, y, _ uint64) uint64 {
				if u {
					return (x + y + 1) >> 1
				}
				return uint64((sx(x) + sx(y) + 1) >> 1)
			})
		}
		// logic: size and U select the operation
		op := size | (insn>>24&1)<<2
		logic := func(f func(x, y, dd uint64) uint64) bool {
			for r := uint32(0); r < regs; r++ {
				c.D[(d+r)&31] = f(vn[r], vm[r], vd[r])
			}
			return true
		}
		switch op {
		case 0:
			return logic(func(x, y, _ uint64) uint64 { return x & y })
		case 1:
			return logic(func(x, y, _ uint64) uint64 { return x &^ y })
		case 2:
			return logic(func(x, y, _ uint64) uint64 { return x | y })
		case 3:
			return logic(func(x, y, _ uint64) uint64 { return x | ^y })
		case 4:
			return logic(func(x, y, _ uint64) uint64 { return x ^ y })
		case 5: // VBSL
			return logic(func(x, y, dd uint64) uint64 { return x&dd | y&^dd })
		case 6: // VBIT
			return logic(func(x, y, dd uint64) uint64 { return x&y | dd&^y })
		case 7: // VBIF
			return logic(func(x, y, dd uint64) uint64 { return dd&y | x&^y })
		}
	case 2: // VHSUB / VQSUB
		if !bb {
			return ints(func(x, y, _ uint64) uint64 {
				if u {
					return uint64((int64(x) - int64(y)) >> 1)
				}
				return uint64((sx(x) - sx(y)) >> 1)
			})
		}
		return ints(func(x, y, _ uint64) uint64 {
			if u {
				if y > x {
					c.FPSCR |= 1 << 27
					return 0
				}
				return x - y
			}
			r, sat := satS(sx(x)-sx(y), w)
			if sat {
				c.FPSCR |= 1 << 27
			}
			return uint64(r)
		})
	case 3: // VCGT / VCGE (integer)
		return ints(func(x, y, _ uint64) uint64 {
			var t bool
			if u {
				t = x > y || bb && x == y
			} else {
				t = sx(x) > sx(y) || bb && sx(x) == sx(y)
			}
			if t {
				return ^uint64(0)
			}
			return 0
		})
	case 4: // VSHL / VQSHL (register)
		// the value to shift is in Vm and the shift count in Vn
		return ints(func(y, x, _ uint64) uint64 {
			sh := int64(int8(y))
			if sh >= 0 {
				if sh >= int64(w) {
					return 0
				}
				return x << sh
			}
			sh = -sh
			if u {
				if sh >= int64(w) {
					return 0
				}
				return x >> sh
			}
			if sh >= int64(w) {
				sh = int64(w) - 1
			}
			return uint64(sx(x) >> sh)
		})
	case 5: // VRSHL / VQRSHL
		return ints(func(y, x, _ uint64) uint64 {
			sh := int64(int8(y))
			if sh >= 0 {
				if sh >= int64(w) {
					return 0
				}
				return x << sh
			}
			sh = -sh
			if sh > int64(w) {
				return 0
			}
			if u {
				return (x + 1<<(sh-1)) >> sh
			}
			return uint64((sx(x) + 1<<(sh-1)) >> sh)
		})
	case 6: // VMAX / VMIN
		return ints(func(x, y, _ uint64) uint64 {
			var xgt bool
			if u {
				xgt = x > y
			} else {
				xgt = sx(x) > sx(y)
			}
			if xgt != bb {
				return x
			}
			return y
		})
	case 7: // VABD / VABA
		return ints(func(x, y, acc uint64) uint64 {
			var diff uint64
			if u {
				if x > y {
					diff = x - y
				} else {
					diff = y - x
				}
			} else {
				dd := sx(x) - sx(y)
				if dd < 0 {
					dd = -dd
				}
				diff = uint64(dd)
			}
			if bb {
				return acc + diff
			}
			return diff
		})
	case 8:
		if !bb { // VADD / VSUB
			return ints(func(x, y, _ uint64) uint64 {
				if u {
					return x - y
				}
				return x + y
			})
		}
		return ints(func(x, y, _ uint64) uint64 { // VTST / VCEQ
			t := x&y != 0
			if u {
				t = x == y
			}
			if t {
				return ^uint64(0)
			}
			return 0
		})
	case 9:
		if !bb { // VMLA / VMLS
			return ints(func(x, y, acc uint64) uint64 {
				if u {
					return acc - x*y
				}
				return acc + x*y
			})
		}
		if u { // VMUL.P8
			return ints(func(x, y, _ uint64) uint64 {
				var r uint64
				for k := uint32(0); k < w; k++ {
					if y>>k&1 != 0 {
						r ^= x << k
					}
				}
				return r
			})
		}
		return ints(func(x, y, _ uint64) uint64 { return x * y })
	case 10: // VPMAX / VPMIN (D only)
		per := 64 / w
		var out uint64
		pick := func(x, y uint64) uint64 {
			var xgt bool
			if u {
				xgt = x > y
			} else {
				xgt = sx(x) > sx(y)
			}
			if xgt != bb {
				return x
			}
			return y
		}
		for i := uint32(0); i < per; i++ {
			src := vn[0]
			j := i * 2
			if i >= per/2 {
				src = vm[0]
				j = (i - per/2) * 2
			}
			e := pick(src>>(j*w)&(1<<w-1), src>>((j+1)*w)&(1<<w-1))
			out |= e << (i * w)
		}
		c.D[d] = out
		return true
	case 11:
		if !bb { // VQDMULH / VQRDMULH
			return ints(func(x, y, _ uint64) uint64 {
				p := 2 * sx(x) * sx(y)
				if u {
					p += 1 << (w - 1)
				}
				r, sat := satS(p>>w, w)
				if sat {
					c.FPSCR |= 1 << 27
				}
				return uint64(r)
			})
		}
		// VPADD (integer, D only)
		per := 64 / w
		var out uint64
		for i := uint32(0); i < per; i++ {
			src := vn[0]
			j := i * 2
			if i >= per/2 {
				src = vm[0]
				j = (i - per/2) * 2
			}
			e := (src>>(j*w) + src>>((j+1)*w)) & (1<<w - 1)
			out |= e << (i * w)
		}
		c.D[d] = out
		return true
	case 13:
		sub := size&2 != 0
		switch {
		case !u && !bb: // VADD / VSUB .F32
			return floats(func(x, y, _ float32) uint64 {
				if sub {
					return u32f(x - y)
				}
				return u32f(x + y)
			})
		case !u && bb: // VMLA / VMLS .F32
			return floats(func(x, y, acc float32) uint64 {
				if sub {
					return u32f(acc - x*y)
				}
				return u32f(acc + x*y)
			})
		case u && !bb && !sub: // VPADD.F32
			out := u32f(f32(vn[0])+f32(vn[0]>>32)) | u32f(f32(vm[0])+f32(vm[0]>>32))<<32
			c.D[d] = out
			return true
		case u && !bb && sub: // VABD.F32
			return floats(func(x, y, _ float32) uint64 { return u32f(float32(math.Abs(float64(x - y)))) })
		case u && bb && !sub: // VMUL.F32
			return floats(func(x, y, _ float32) uint64 { return u32f(x * y) })
		}
	case 14:
		if bb { // VACGE / VACGT
			gt := size&2 != 0
			return floats(func(x, y, _ float32) uint64 {
				ax, ay := float32(math.Abs(float64(x))), float32(math.Abs(float64(y)))
				if ax > ay || !gt && ax == ay {
					return 0xffffffff
				}
				return 0
			})
		}
		return floats(func(x, y, _ float32) uint64 {
			var t bool
			switch {
			case !u && size&2 == 0:
				t = x == y
			case u && size&2 == 0:
				t = x >= y
			case u && size&2 != 0:
				t = x > y
			}
			if t {
				return 0xffffffff
			}
			return 0
		})
	case 15:
		if !bb {
			min := size&2 != 0
			if u { // VPMAX / VPMIN .F32
				pick := func(x, y float32) float32 {
					if (x > y) != min {
						return x
					}
					return y
				}
				c.D[d] = u32f(pick(f32(vn[0]), f32(vn[0]>>32))) | u32f(pick(f32(vm[0]), f32(vm[0]>>32)))<<32
				return true
			}
			return floats(func(x, y, _ float32) uint64 {
				if (x > y) != min {
					return u32f(x)
				}
				return u32f(y)
			})
		}
		if !u {
			if size&2 == 0 { // VRECPS
				return floats(func(x, y, _ float32) uint64 { return u32f(2 - x*y) })
			}
			return floats(func(x, y, _ float32) uint64 { return u32f((3 - x*y) / 2) }) // VRSQRTS
		}
	}
	return false
}

func get32(v uint64, i uint32) uint64 { return v >> (i * 32) & 0xffffffff }

func b2u64(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// expandImm gives the 64-bit value of a NEON modified immediate.
func expandImm(op, cmode, imm8 uint32) (uint64, bool) {
	i := uint64(imm8)
	rep32 := func(v uint64) uint64 { return v | v<<32 }
	rep16 := func(v uint64) uint64 { return v | v<<16 | v<<32 | v<<48 }
	switch cmode >> 1 {
	case 0:
		return rep32(i), true
	case 1:
		return rep32(i << 8), true
	case 2:
		return rep32(i << 16), true
	case 3:
		return rep32(i << 24), true
	case 4:
		return rep16(i), true
	case 5:
		return rep16(i << 8), true
	case 6:
		if cmode&1 == 0 {
			return rep32(i<<8 | 0xff), true
		}
		return rep32(i<<16 | 0xffff), true
	case 7:
		if cmode&1 == 0 && op == 0 {
			v := i * 0x0101010101010101
			return v, true
		}
		if cmode&1 == 0 && op == 1 {
			var v uint64
			for k := 0; k < 8; k++ {
				if imm8>>k&1 != 0 {
					v |= 0xff << (8 * k)
				}
			}
			return v, true
		}
		if cmode&1 == 1 && op == 0 { // float
			a := imm8 >> 7 & 1
			b := imm8 >> 6 & 1
			cd := imm8 & 0x3f
			nb := uint32(0)
			if b == 0 {
				nb = 1
			}
			e := nb<<7 | b*0x7c | cd>>4
			f := a<<31 | e<<23 | (cd&15)<<19
			return rep32(uint64(f)), true
		}
	}
	return 0, false
}

func (c *CPU) neonImm(insn uint32) bool {
	d := insn>>12&15 | insn>>18&16
	q := insn&(1<<6) != 0
	op := insn >> 5 & 1
	cmode := insn >> 8 & 15
	imm8 := insn>>24&1<<7 | insn>>16&7<<4 | insn&15
	v, ok := expandImm(op, cmode, imm8)
	if !ok {
		return false
	}
	regs := uint32(1)
	if q {
		regs = 2
	}
	for r := uint32(0); r < regs; r++ {
		dr := (d + r) & 31
		switch {
		case op == 0 && (cmode&9 == 1 || cmode&13 == 9): // VORR
			c.D[dr] |= v
		case op == 1 && (cmode&9 == 1 || cmode&13 == 9): // VBIC
			c.D[dr] &^= v
		case op == 1 && cmode != 14: // VMVN
			c.D[dr] = ^v
		default: // VMOV
			c.D[dr] = v
		}
	}
	return true
}

func (c *CPU) neonShift(insn uint32) bool {
	d, _, m := nRegs(insn)
	q := insn&(1<<6) != 0
	u := insn>>24&1 == 1
	l := insn >> 7 & 1
	imm6 := insn >> 16 & 63
	opc := insn >> 8 & 15
	// element size from L:imm6
	var size uint32
	switch {
	case l == 1:
		size = 3
	case imm6&0x20 != 0:
		size = 2
	case imm6&0x10 != 0:
		size = 1
	case imm6&0x08 != 0:
		size = 0
	default:
		return false
	}
	w := uint32(8) << size
	esize := uint32(8) << size
	var shR, shL uint32
	if l == 1 {
		shR = 64 - imm6
		shL = imm6
	} else {
		shR = 2*esize - imm6
		shL = imm6 - esize
	}
	regs := uint32(1)
	if q {
		regs = 2
	}
	var vm, vd [2]uint64
	for r := uint32(0); r < regs; r++ {
		vm[r], vd[r] = c.D[(m+r)&31], c.D[(d+r)&31]
	}
	get := func(src *[2]uint64, r, i uint32) uint64 {
		if w == 64 {
			return src[r]
		}
		return src[r] >> (i * w) & (1<<w - 1)
	}
	mask := uint64(1)<<w - 1
	if w == 64 {
		mask = ^uint64(0)
	}
	shr := func(x uint64, s uint32, signed, round bool) uint64 {
		if signed {
			v := sext(x, w)
			if round {
				v += 1 << (s - 1)
			}
			if s >= 64 {
				return uint64(v >> 63)
			}
			return uint64(v >> s)
		}
		if round {
			x += 1 << (s - 1)
		}
		if s >= 64 {
			return 0
		}
		return x >> s
	}
	each := func(f func(x, acc uint64) uint64) bool {
		c.lanes(q, size, func(r, i uint32) {
			c.nSet(d+r, size, i, f(get(&vm, r, i), get(&vd, r, i))&mask)
		})
		return true
	}
	switch opc {
	case 0: // VSHR
		return each(func(x, _ uint64) uint64 { return shr(x, shR, !u, false) })
	case 1: // VSRA
		return each(func(x, acc uint64) uint64 { return acc + shr(x, shR, !u, false) })
	case 2: // VRSHR
		return each(func(x, _ uint64) uint64 { return shr(x, shR, !u, true) })
	case 3: // VRSRA
		return each(func(x, acc uint64) uint64 { return acc + shr(x, shR, !u, true) })
	case 4: // VSRI
		if !u {
			return false
		}
		keep := mask &^ (mask >> shR)
		return each(func(x, acc uint64) uint64 { return acc&keep | x>>shR })
	case 5:
		if !u { // VSHL imm
			return each(func(x, _ uint64) uint64 { return x << shL })
		}
		keep := (uint64(1)<<shL - 1) // VSLI
		return each(func(x, acc uint64) uint64 { return acc&keep | x<<shL })
	case 6, 7: // VQSHLU / VQSHL imm
		return each(func(x, _ uint64) uint64 {
			if opc == 6 || !u { // signed input
				v := sext(x, w)
				if w < 64 {
					p := v << shL
					if opc == 6 {
						r, sat := satU(p, w)
						if sat {
							c.FPSCR |= 1 << 27
						}
						return r
					}
					r, sat := satS(p, w)
					if sat {
						c.FPSCR |= 1 << 27
					}
					return uint64(r)
				}
				return uint64(v << shL)
			}
			if w < 64 {
				r, sat := satU(int64(x<<shL), w)
				if x<<shL>>shL != x {
					sat = true
					r = mask
				}
				if sat {
					c.FPSCR |= 1 << 27
				}
				return r
			}
			return x << shL
		})
	case 8, 9: // VSHRN / VRSHRN / VQSHRN / VQSHRUN (narrowing: source is Q)
		if l == 1 {
			return false
		}
		srcSize := size + 1
		sw := uint32(8) << srcSize
		shR = 2*esize - imm6 // relative to the destination size
		round := insn>>6&1 == 1
		var src [2]uint64
		src[0], src[1] = c.D[m&31], c.D[(m+1)&31]
		var out uint64
		n := 64 / esize
		for i := uint32(0); i < n; i++ {
			reg := i / (n / 2)
			idx := i % (n / 2)
			x := src[reg] >> (idx * sw)
			if sw < 64 {
				x &= 1<<sw - 1
			}
			var v uint64
			switch {
			case opc == 8 && !u: // VSHRN / VRSHRN
				if round {
					x += 1 << (shR - 1)
				}
				v = x >> shR
			case opc == 8 && u: // VQSHRUN / VQRSHRUN (signed in, unsigned out)
				s := sext(x, sw)
				if round {
					s += 1 << (shR - 1)
				}
				r, sat := satU(s>>shR, esize)
				if sat {
					c.FPSCR |= 1 << 27
				}
				v = r
			case opc == 9 && !u: // VQSHRN.S
				s := sext(x, sw)
				if round {
					s += 1 << (shR - 1)
				}
				r, sat := satS(s>>shR, esize)
				if sat {
					c.FPSCR |= 1 << 27
				}
				v = uint64(r)
			default: // VQSHRN.U
				if round {
					x += 1 << (shR - 1)
				}
				r, sat := satU(int64(x>>shR), esize)
				if sat {
					c.FPSCR |= 1 << 27
				}
				v = r
			}
			out |= (v & (1<<esize - 1)) << (i * esize)
		}
		c.D[d&31] = out
		return true
	case 10: // VSHLL / VMOVL (widening: destination is Q)
		if l == 1 {
			return false
		}
		src := c.D[m&31]
		n := 64 / esize
		dw := esize * 2
		var out [2]uint64
		for i := uint32(0); i < n; i++ {
			x := src >> (i * esize) & (1<<esize - 1)
			var v uint64
			if u {
				v = x
			} else {
				v = uint64(sext(x, esize))
			}
			v <<= shL
			if dw < 64 {
				v &= 1<<dw - 1
			}
			reg := i / (n / 2)
			idx := i % (n / 2)
			out[reg] |= v << (idx * dw)
		}
		c.D[d&31], c.D[(d+1)&31] = out[0], out[1]
		return true
	case 14, 15: // VCVT between float and fixed point
		fbits := 64 - imm6
		toFixed := opc == 15
		scale := math.Ldexp(1, int(fbits))
		c.lanes(q, 2, func(r, i uint32) {
			x := get32(vm[r], i)
			var v uint64
			if toFixed {
				f := float64(f32(x)) * scale
				if u {
					v = uint64(f2i(f, false, 32))
				} else {
					v = uint64(f2i(f, true, 32))
				}
			} else {
				var f float64
				if u {
					f = float64(uint32(x))
				} else {
					f = float64(int32(uint32(x)))
				}
				v = u32f(float32(f / scale))
			}
			c.nSet(d+r, 2, i, v)
		})
		return true
	}
	return false
}

func (c *CPU) neon3Diff(insn uint32) bool {
	d, n, m := nRegs(insn)
	u := insn>>24&1 == 1
	size := insn >> 20 & 3
	opc := insn >> 8 & 15
	if size == 3 {
		return false
	}
	w := uint32(8) << size
	dw := w * 2
	cnt := 64 / w
	wide := func(v uint64, signed bool) int64 {
		if signed {
			return sext(v, w)
		}
		return int64(v)
	}
	srcN := [2]uint64{c.D[n&31], c.D[(n+1)&31]}
	srcM := c.D[m&31]
	dst := [2]uint64{c.D[d&31], c.D[(d+1)&31]}
	narrowOut := uint64(0)
	var out [2]uint64
	for i := uint32(0); i < cnt; i++ {
		reg, idx := i/(cnt/2), i%(cnt/2)
		y := srcM >> (i * w) & (1<<w - 1)
		acc := dst[reg] >> (idx * dw)
		if dw < 64 {
			acc &= 1<<dw - 1
		}
		var r int64
		switch opc {
		case 0, 1, 2, 3: // VADDL/VADDW/VSUBL/VSUBW
			var x int64
			if opc&1 == 0 {
				x = wide(srcN[0]>>(i*w)&(1<<w-1), !u)
			} else {
				xv := srcN[reg] >> (idx * dw)
				if dw < 64 {
					xv &= 1<<dw - 1
				}
				x = int64(xv)
			}
			if opc < 2 {
				r = x + wide(y, !u)
			} else {
				r = x - wide(y, !u)
			}
		case 4, 6: // VADDHN / VSUBHN (and rounding forms when U)
			xv := srcN[reg] >> (idx * dw)
			yv := c.D[(m+reg)&31] >> (idx * dw)
			if dw < 64 {
				xv &= 1<<dw - 1
				yv &= 1<<dw - 1
			}
			var s uint64
			if opc == 4 {
				s = xv + yv
			} else {
				s = xv - yv
			}
			if u {
				s += 1 << (w - 1)
			}
			narrowOut |= (s >> w & (1<<w - 1)) << (i * w)
			continue
		case 5, 7: // VABAL / VABDL
			x := wide(srcN[0]>>(i*w)&(1<<w-1), !u)
			df := x - wide(y, !u)
			if df < 0 {
				df = -df
			}
			r = df
			if opc == 5 {
				r += int64(acc)
			}
		case 8, 10: // VMLAL / VMLSL
			x := wide(srcN[0]>>(i*w)&(1<<w-1), !u)
			p := x * wide(y, !u)
			if opc == 8 {
				r = int64(acc) + p
			} else {
				r = int64(acc) - p
			}
		case 12: // VMULL
			x := wide(srcN[0]>>(i*w)&(1<<w-1), !u)
			r = x * wide(y, !u)
		case 14: // VMULL.P8
			x := srcN[0] >> (i * w) & (1<<w - 1)
			var p uint64
			for k := uint32(0); k < w; k++ {
				if y>>k&1 != 0 {
					p ^= x << k
				}
			}
			r = int64(p)
		case 9, 11, 13: // VQDMLAL / VQDMLSL / VQDMULL
			x := sext(srcN[0]>>(i*w)&(1<<w-1), w)
			p, sat := satS(2*x*sext(y, w), dw)
			if sat {
				c.FPSCR |= 1 << 27
			}
			switch opc {
			case 9:
				r, sat = satS(sext(acc, dw)+p, dw)
			case 11:
				r, sat = satS(sext(acc, dw)-p, dw)
			default:
				r = p
			}
			if sat {
				c.FPSCR |= 1 << 27
			}
		default:
			return false
		}
		v := uint64(r)
		if dw < 64 {
			v &= 1<<dw - 1
		}
		out[reg] |= v << (idx * dw)
	}
	if opc == 4 || opc == 6 {
		c.D[d&31] = narrowOut
		return true
	}
	c.D[d&31], c.D[(d+1)&31] = out[0], out[1]
	return true
}

func (c *CPU) neonScalar(insn uint32) bool {
	d, n, m := nRegs(insn)
	q := insn>>24&1 == 1 // for scalar forms the Q bit is bit 24 (U)
	size := insn >> 20 & 3
	opc := insn >> 8 & 15
	f := opc&1 == 1 && (opc == 1 || opc == 5 || opc == 9)
	var scalar uint64
	var sidx uint32
	switch size {
	case 1:
		sidx = m>>3&1 | insn>>4&2
		scalar = c.nGet(m&7, 1, sidx)
	case 2:
		sidx = insn >> 5 & 1
		scalar = c.nGet(m&15, 2, sidx)
	default:
		return false
	}
	w := uint32(8) << size
	regs := uint32(1)
	if q {
		regs = 2
	}
	switch opc {
	case 0, 1, 4, 5, 8, 9: // VMLA, VMLS, VMUL by scalar (D/Q forms)
		var vn, vd [2]uint64
		for r := uint32(0); r < regs; r++ {
			vn[r], vd[r] = c.D[(n+r)&31], c.D[(d+r)&31]
		}
		if f && size == 2 && !noNeonFast { // the float forms, worked directly
			sc := f32(scalar)
			for r := uint32(0); r < regs; r++ {
				p0, p1 := f32(vn[r]&0xffffffff)*sc, f32(vn[r]>>32)*sc
				switch opc {
				case 1:
					p0, p1 = f32(vd[r]&0xffffffff)+p0, f32(vd[r]>>32)+p1
				case 5:
					p0, p1 = f32(vd[r]&0xffffffff)-p0, f32(vd[r]>>32)-p1
				}
				c.D[(d+r)&31] = u32f(p0) | u32f(p1)<<32
			}
			return true
		}
		c.lanes(q, size, func(r, i uint32) {
			x := vn[r] >> (i * w) & (1<<w - 1)
			acc := vd[r] >> (i * w) & (1<<w - 1)
			var v uint64
			if f {
				p := f32(x) * f32(scalar)
				switch opc {
				case 1:
					v = u32f(f32(acc) + p)
				case 5:
					v = u32f(f32(acc) - p)
				default:
					v = u32f(p)
				}
			} else {
				p := x * scalar
				switch opc {
				case 0:
					v = acc + p
				case 4:
					v = acc - p
				default:
					v = p
				}
			}
			c.nSet(d+r, size, i, v&(1<<w-1))
		})
		return true
	case 2, 6, 10: // VMLAL, VMLSL, VMULL by scalar
		u := insn>>24&1 == 1
		src := c.D[n&31]
		dw := w * 2
		cnt := 64 / w
		dst := [2]uint64{c.D[d&31], c.D[(d+1)&31]}
		var out [2]uint64
		for i := uint32(0); i < cnt; i++ {
			reg, idx := i/(cnt/2), i%(cnt/2)
			x := src >> (i * w) & (1<<w - 1)
			var p int64
			if u {
				p = int64(x * scalar)
			} else {
				p = sext(x, w) * sext(scalar, w)
			}
			acc := dst[reg] >> (idx * dw) & (1<<dw - 1)
			var r int64
			switch opc {
			case 2:
				r = int64(acc) + p
			case 6:
				r = int64(acc) - p
			default:
				r = p
			}
			out[reg] |= uint64(r) & (1<<dw - 1) << (idx * dw)
		}
		c.D[d&31], c.D[(d+1)&31] = out[0], out[1]
		return true
	}
	return false
}

func (c *CPU) neonExt(insn uint32) bool {
	d, n, m := nRegs(insn)
	q := insn&(1<<6) != 0
	imm := insn >> 8 & 15
	var buf [32]byte
	src := buf[:0]
	regs := uint32(1)
	if q {
		regs = 2
	}
	for _, base := range [2]uint32{n, m} {
		for r := uint32(0); r < regs; r++ {
			v := c.D[(base+r)&31]
			for k := 0; k < 8; k++ {
				src = append(src, byte(v>>(8*k)))
			}
		}
	}
	for r := uint32(0); r < regs; r++ {
		var v uint64
		for k := uint32(0); k < 8; k++ {
			v |= uint64(src[imm+r*8+k]) << (8 * k)
		}
		c.D[(d+r)&31] = v
	}
	return true
}

func (c *CPU) neonTbl(insn uint32) bool {
	d, n, m := nRegs(insn)
	length := insn>>8&3 + 1
	tbx := insn&(1<<6) != 0
	var table []byte
	for r := uint32(0); r < length; r++ {
		v := c.D[(n+r)&31]
		for k := 0; k < 8; k++ {
			table = append(table, byte(v>>(8*k)))
		}
	}
	idx := c.D[m&31]
	old := c.D[d&31]
	var out uint64
	for k := uint32(0); k < 8; k++ {
		i := byte(idx >> (8 * k))
		var b byte
		if int(i) < len(table) {
			b = table[i]
		} else if tbx {
			b = byte(old >> (8 * k))
		}
		out |= uint64(b) << (8 * k)
	}
	c.D[d&31] = out
	return true
}

func (c *CPU) neonDupScalar(insn uint32) bool {
	d, _, m := nRegs(insn)
	q := insn&(1<<6) != 0
	imm4 := insn >> 16 & 15
	var size, idx uint32
	switch {
	case imm4&1 != 0:
		size, idx = 0, imm4>>1
	case imm4&3 == 2:
		size, idx = 1, imm4>>2
	case imm4&7 == 4:
		size, idx = 2, imm4>>3
	default:
		return false
	}
	v := c.nGet(m, size, idx)
	c.lanes(q, size, func(r, i uint32) { c.nSet(d+r, size, i, v) })
	return true
}

func (c *CPU) neon2Misc(insn uint32) bool {
	d, _, m := nRegs(insn)
	q := insn&(1<<6) != 0
	size := insn >> 18 & 3
	a := insn >> 16 & 3
	b := insn >> 6 & 31
	w := uint32(8) << size
	regs := uint32(1)
	if q {
		regs = 2
	}
	var vm, vd [2]uint64
	for r := uint32(0); r < regs; r++ {
		vm[r], vd[r] = c.D[(m+r)&31], c.D[(d+r)&31]
	}
	get := func(src *[2]uint64, r, i uint32) uint64 {
		if w == 64 {
			return src[r]
		}
		return src[r] >> (i * w) & (1<<w - 1)
	}
	mask := uint64(1)<<w - 1
	if w == 64 {
		mask = ^uint64(0)
	}
	each := func(f func(x uint64) uint64) bool {
		c.lanes(q, size, func(r, i uint32) { c.nSet(d+r, size, i, f(get(&vm, r, i))&mask) })
		return true
	}
	op := b >> 1 // bits 10:7
	switch a {
	case 0:
		switch op {
		case 0, 1, 2: // VREV64 / VREV32 / VREV16
			group := uint32(64) >> op
			if w >= group {
				return false
			}
			per := group / w
			c.lanes(q, size, func(r, i uint32) {
				base := i / per * per
				j := base + (per - 1 - i%per)
				c.nSet(d+r, size, i, get(&vm, r, j))
			})
			return true
		case 4, 5: // VPADDL
			return c.neonPairwiseLong(insn, op == 5, false)
		case 8: // VCLS
			return each(func(x uint64) uint64 {
				s := sext(x, w)
				if s < 0 {
					s = ^s
				}
				return uint64(bits.LeadingZeros64(uint64(s))) - uint64(64-w) - 1
			})
		case 9: // VCLZ
			return each(func(x uint64) uint64 { return uint64(bits.LeadingZeros64(x)) - uint64(64-w) })
		case 10: // VCNT
			return each(func(x uint64) uint64 { return uint64(bits.OnesCount64(x)) })
		case 11: // VMVN
			for r := uint32(0); r < regs; r++ {
				c.D[(d+r)&31] = ^vm[r]
			}
			return true
		case 12, 13: // VPADAL
			return c.neonPairwiseLong(insn, op == 13, true)
		case 14, 15: // VQABS / VQNEG
			return each(func(x uint64) uint64 {
				s := sext(x, w)
				if op == 14 && s < 0 || op == 15 {
					s = -s
				}
				r, sat := satS(s, w)
				if sat {
					c.FPSCR |= 1 << 27
				}
				return uint64(r)
			})
		}
	case 1:
		f := op&8 != 0
		switch op & 7 {
		case 0, 1, 2, 3, 4: // VCGT, VCGE, VCEQ, VCLE, VCLT against zero
			return each(func(x uint64) uint64 {
				var v float64
				if f {
					v = float64(f32(x))
				} else {
					v = float64(sext(x, w))
				}
				var t bool
				switch op & 7 {
				case 0:
					t = v > 0
				case 1:
					t = v >= 0
				case 2:
					t = v == 0
				case 3:
					t = v <= 0
				case 4:
					t = v < 0
				}
				if t {
					return mask
				}
				return 0
			})
		case 6: // VABS
			return each(func(x uint64) uint64 {
				if f {
					return x &^ 0x80000000
				}
				s := sext(x, w)
				if s < 0 {
					s = -s
				}
				return uint64(s)
			})
		case 7: // VNEG
			return each(func(x uint64) uint64 {
				if f {
					return x ^ 0x80000000
				}
				return uint64(-sext(x, w))
			})
		}
	case 2:
		switch op {
		case 0: // VSWP
			for r := uint32(0); r < regs; r++ {
				c.D[(d+r)&31], c.D[(m+r)&31] = vm[r], vd[r]
			}
			return true
		case 1: // VTRN
			c.lanes(q, size, func(r, i uint32) {
				if i&1 == 0 {
					x0, x1 := get(&vd, r, i+1), get(&vm, r, i)
					c.nSet(d+r, size, i+1, x1)
					c.nSet(m+r, size, i, x0)
				}
			})
			return true
		case 2, 3: // VUZP / VZIP
			per := uint32(64/w) * regs
			var ed, em []uint64
			for r := uint32(0); r < regs; r++ {
				for i := uint32(0); i < 64/w; i++ {
					ed = append(ed, get(&vd, r, i))
					em = append(em, get(&vm, r, i))
				}
			}
			all := append(ed, em...)
			var nd, nm []uint64
			if op == 2 { // unzip: even lanes to d, odd to m
				for i := uint32(0); i < 2*per; i += 2 {
					nd = append(nd, all[i])
					nm = append(nm, all[i+1])
				}
			} else { // zip: interleave
				var z []uint64
				for i := uint32(0); i < per; i++ {
					z = append(z, ed[i], em[i])
				}
				nd, nm = z[:per], z[per:]
			}
			for k := uint32(0); k < per; k++ {
				r, i := k/(64/w), k%(64/w)
				c.nSet(d+r, size, i, nd[k])
				c.nSet(m+r, size, i, nm[k])
			}
			return true
		case 4, 5: // VMOVN / VQMOVUN / VQMOVN
			sw := w * 2
			src := [2]uint64{c.D[m&31], c.D[(m+1)&31]}
			cnt := 64 / w
			var out uint64
			for i := uint32(0); i < cnt; i++ {
				reg, idx := i/(cnt/2), i%(cnt/2)
				x := src[reg] >> (idx * sw)
				if sw < 64 {
					x &= 1<<sw - 1
				}
				var v uint64
				switch b & 3 {
				case 0: // VMOVN (op 4, b bit 6 = 0)
					v = x
				case 1: // VQMOVUN
					r, sat := satU(sext(x, sw), w)
					if sat {
						c.FPSCR |= 1 << 27
					}
					v = r
				case 2: // VQMOVN.S
					r, sat := satS(sext(x, sw), w)
					if sat {
						c.FPSCR |= 1 << 27
					}
					v = uint64(r)
				case 3: // VQMOVN.U
					r, sat := satU(int64(x), w)
					if x>>w != 0 {
						r, sat = 1<<w-1, true
					}
					if sat {
						c.FPSCR |= 1 << 27
					}
					v = r
				}
				out |= (v & (1<<w - 1)) << (i * w)
			}
			c.D[d&31] = out
			return true
		case 6: // VSHLL (maximum shift)
			src := c.D[m&31]
			cnt := 64 / w
			dw := w * 2
			var out [2]uint64
			for i := uint32(0); i < cnt; i++ {
				x := src >> (i * w) & (1<<w - 1)
				reg, idx := i/(cnt/2), i%(cnt/2)
				out[reg] |= (x << w) & (1<<dw - 1) << (idx * dw)
			}
			c.D[d&31], c.D[(d+1)&31] = out[0], out[1]
			return true
		case 12, 14: // VCVT f16<->f32
			return false
		}
	case 3:
		switch {
		// op is bits 10:7: 1,0,F,0 VRECPE and 1,0,F,1 VRSQRTE (F: float)
		case op&0xd == 8: // VRECPE
			return each(func(x uint64) uint64 {
				if op&2 == 0 { // unsigned 0.32 fixed point: 1/x in 1.31
					if x < 0x80000000 {
						return 0xffffffff
					}
					return min(uint64(1)<<63/x, 0xffffffff)
				}
				return u32f(1 / f32(x))
			})
		case op&0xd == 9: // VRSQRTE
			return each(func(x uint64) uint64 {
				if op&2 == 0 { // unsigned 0.32 fixed point: 1/sqrt(x) in 1.31
					if x < 0x40000000 {
						return 0xffffffff
					}
					return min(uint64(float64(uint64(1)<<47)/math.Sqrt(float64(x))), 0xffffffff)
				}
				return u32f(float32(1 / math.Sqrt(float64(f32(x)))))
			})
		case op&0xc == 12: // VCVT between float and integer
			toInt := op&2 != 0
			uns := op&1 != 0
			return each(func(x uint64) uint64 {
				if toInt {
					return uint64(f2i(float64(f32(x)), !uns, 32))
				}
				if uns {
					return u32f(float32(uint32(x)))
				}
				return u32f(float32(int32(uint32(x))))
			})
		}
	}
	return false
}

func (c *CPU) neonPairwiseLong(insn uint32, unsigned, accumulate bool) bool {
	d, _, m := nRegs(insn)
	q := insn&(1<<6) != 0
	size := insn >> 18 & 3
	w := uint32(8) << size
	dw := w * 2
	regs := uint32(1)
	if q {
		regs = 2
	}
	for r := uint32(0); r < regs; r++ {
		src := c.D[(m+r)&31]
		acc := c.D[(d+r)&31]
		var out uint64
		for i := uint32(0); i < 64/dw; i++ {
			x := src >> (2 * i * w) & (1<<w - 1)
			y := src >> ((2*i + 1) * w) & (1<<w - 1)
			var s int64
			if unsigned {
				s = int64(x + y)
			} else {
				s = sext(x, w) + sext(y, w)
			}
			if accumulate {
				a := acc >> (i * dw)
				if dw < 64 {
					a &= 1<<dw - 1
				}
				s += int64(a)
			}
			v := uint64(s)
			if dw < 64 {
				v &= 1<<dw - 1
			}
			out |= v << (i * dw)
		}
		c.D[(d+r)&31] = out
	}
	return true
}

// neonMem executes VLDn/VSTn (ARM encoding 1111 0100 ...).
func (c *CPU) neonMem(insn uint32) bool {
	load := insn&(1<<21) != 0
	rn := int(insn >> 16 & 15)
	rm := int(insn & 15)
	d := insn>>12&15 | insn>>18&16
	addr := c.R[rn]
	if rn == 15 {
		return false
	}
	var total uint32
	rd := func(a uint32, size uint32) (uint64, bool) {
		switch size {
		case 0:
			v, ok := c.Read8(a)
			return uint64(v), ok
		case 1:
			v, ok := c.Read16(a)
			return uint64(v), ok
		case 2:
			v, ok := c.Read32(a)
			return uint64(v), ok
		}
		lo, ok := c.Read32(a)
		if !ok {
			return 0, false
		}
		hi, ok := c.Read32(a + 4)
		return uint64(lo) | uint64(hi)<<32, ok
	}
	wr := func(a uint32, size uint32, v uint64) bool {
		switch size {
		case 0:
			return c.Write8(a, uint32(v))
		case 1:
			return c.Write16(a, uint32(v))
		case 2:
			return c.Write32(a, uint32(v))
		}
		if !c.Write32(a, uint32(v)) {
			return false
		}
		return c.Write32(a+4, uint32(v>>32))
	}
	if insn&(1<<23) == 0 {
		// multiple structures
		typ := insn >> 8 & 15
		size := insn >> 6 & 3
		var nregs, inc, ilv uint32 // registers, register spacing, interleave (structure size)
		switch typ {
		case 7:
			nregs, inc, ilv = 1, 1, 1
		case 10:
			nregs, inc, ilv = 2, 1, 1
		case 6:
			nregs, inc, ilv = 3, 1, 1
		case 2:
			nregs, inc, ilv = 4, 1, 1
		case 8:
			nregs, inc, ilv = 2, 1, 2
		case 9:
			nregs, inc, ilv = 2, 2, 2
		case 3:
			nregs, inc, ilv = 4, 1, 2 // VLD2 with two register pairs
		case 4:
			nregs, inc, ilv = 3, 1, 3
		case 5:
			nregs, inc, ilv = 3, 2, 3
		case 0:
			nregs, inc, ilv = 4, 1, 4
		case 1:
			nregs, inc, ilv = 4, 2, 4
		default:
			return false
		}
		esize := uint32(1) << size
		per := 8 / esize
		if ilv == 1 && d+nregs <= 32 && c.neonSpan(load, addr, d, nregs) {
			// whole registers straight from or to RAM (little-endian:
			// the element size makes no difference)
			total = nregs * 8
		} else if ilv == 1 {
			// VLD1/VST1: registers in order
			a := addr
			for r := uint32(0); r < nregs; r++ {
				for i := uint32(0); i < per; i++ {
					if load {
						v, ok := rd(a, size)
						if !ok {
							return true
						}
						c.nSet(d+r, size, i, v)
					} else if !wr(a, size, c.nGet(d+r, size, i)) {
						return true
					}
					a += esize
				}
			}
			total = nregs * 8
		} else {
			// interleaved structures; typ 3 is VLD2 over two pairs: the
			// structure's first member is in d and d+1, its second in
			// d+2 and d+3 (two Q registers, as a stereo mixer keeps left
			// and right)
			groups := uint32(1)
			if typ == 3 {
				groups, inc = 2, 2
			}
			a := addr
			for g := uint32(0); g < groups; g++ {
				base := d + g
				for i := uint32(0); i < per; i++ {
					for e := uint32(0); e < ilv; e++ {
						reg := base + e*inc
						if load {
							v, ok := rd(a, size)
							if !ok {
								return true
							}
							c.nSet(reg, size, i, v)
						} else if !wr(a, size, c.nGet(reg, size, i)) {
							return true
						}
						a += esize
					}
				}
			}
			total = a - addr
		}
	} else {
		size := insn >> 10 & 3
		nst := insn>>8&3 + 1 // structure elements: VLD1..VLD4
		if size == 3 {
			// to all lanes
			if !load {
				return false
			}
			size = insn >> 6 & 3
			if size == 3 && nst == 4 {
				// VLD4 all lanes: size 0b11 (with a=1) means 32-bit
				// elements aligned to 128 bits
				size = 2
			}
			t := insn >> 5 & 1
			inc := uint32(1)
			regsPer := uint32(1)
			if nst == 1 {
				regsPer = t + 1
			} else if t == 1 {
				inc = 2
			}
			esize := uint32(1) << size
			a := addr
			for e := uint32(0); e < nst; e++ {
				v, ok := rd(a, size)
				if !ok {
					return true
				}
				for r := uint32(0); r < regsPer; r++ {
					reg := d + e*inc + r
					for i := uint32(0); i < 8/esize; i++ {
						c.nSet(reg, size, i, v)
					}
				}
				a += esize
			}
			total = nst * esize
		} else {
			idxAlign := insn >> 4 & 15
			var idx, inc uint32
			switch size {
			case 0:
				idx, inc = idxAlign>>1, 1
			case 1:
				idx, inc = idxAlign>>2, 1+idxAlign>>1&1
			case 2:
				idx, inc = idxAlign>>3, 1+idxAlign>>2&1
			}
			esize := uint32(1) << size
			a := addr
			for e := uint32(0); e < nst; e++ {
				reg := d + e*inc
				if load {
					v, ok := rd(a, size)
					if !ok {
						return true
					}
					c.nSet(reg, size, idx, v)
				} else if !wr(a, size, c.nGet(reg, size, idx)) {
					return true
				}
				a += esize
			}
			total = nst * esize
		}
	}
	switch rm {
	case 15:
	case 13:
		c.R[rn] = addr + total
	default:
		c.R[rn] = addr + c.R[rm]
	}
	return true
}

// neonSpan moves n whole D registers from d between RAM at addr and the
// registers, when that is one stretch of RAM within a page; false if not
// (the caller goes element by element).
func (c *CPU) neonSpan(load bool, addr, d, n uint32) bool {
	tlb := &c.tlbW
	if load {
		tlb = &c.tlbR
	} else if c.journalOn {
		return false // element by element, through the stores that are noted
	}
	span := c.ramSpan(tlb, addr, n*2)
	if span == nil {
		return false
	}
	for r := uint32(0); r < n; r++ {
		if load {
			c.D[d+r] = binary.LittleEndian.Uint64(span[r*8:])
		} else {
			binary.LittleEndian.PutUint64(span[r*8:], c.D[d+r])
		}
	}
	return true
}

// noNeonFast turns the directly worked float forms off (tests compare).
var noNeonFast bool
