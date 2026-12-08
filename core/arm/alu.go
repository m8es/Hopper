package arm

import "math/bits"

func ror32(v uint32, n uint32) uint32 { return bits.RotateLeft32(v, -int(n&31)) }

// shiftImm implements Shift_C with DecodeImmShift semantics.
func (c *CPU) shiftImm(v, typ, imm uint32) (uint32, bool) {
	switch typ {
	case 0:
		if imm == 0 {
			return v, c.C
		}
		return v << imm, v>>(32-imm)&1 != 0
	case 1:
		if imm == 0 {
			return 0, v>>31 != 0
		}
		return v >> imm, v>>(imm-1)&1 != 0
	case 2:
		if imm == 0 {
			return uint32(int32(v) >> 31), v>>31 != 0
		}
		return uint32(int32(v) >> imm), v>>(imm-1)&1 != 0
	}
	if imm == 0 { // RRX
		return b2u(c.C)<<31 | v>>1, v&1 != 0
	}
	return ror32(v, imm), v>>(imm-1)&1 != 0
}

// shiftReg: register-specified shift amount (low byte of rs).
func (c *CPU) shiftReg(v, typ, amt uint32) (uint32, bool) {
	amt &= 0xff
	if amt == 0 {
		return v, c.C
	}
	switch typ {
	case 0:
		if amt < 32 {
			return v << amt, v>>(32-amt)&1 != 0
		}
		if amt == 32 {
			return 0, v&1 != 0
		}
		return 0, false
	case 1:
		if amt < 32 {
			return v >> amt, v>>(amt-1)&1 != 0
		}
		if amt == 32 {
			return 0, v>>31 != 0
		}
		return 0, false
	case 2:
		if amt < 32 {
			return uint32(int32(v) >> amt), v>>(amt-1)&1 != 0
		}
		return uint32(int32(v) >> 31), v>>31 != 0
	}
	r := ror32(v, amt)
	return r, r>>31 != 0
}

func addc(a, b uint32, cin bool) (r uint32, co, vo bool) {
	s := uint64(a) + uint64(b) + uint64(b2u(cin))
	r = uint32(s)
	co = s>>32 != 0
	vo = (^(a^b)&(a^r))>>31 != 0
	return
}

// addFlags is a + b + cin, setting N, Z, C and V when s (ADD, and SUB/CMP
// as a + ^b + 1).
func (c *CPU) addFlags(a, b uint32, cin bool, s bool) uint32 {
	r, co, vo := addc(a, b, cin)
	if s {
		c.N, c.Z, c.C, c.V = int32(r) < 0, r == 0, co, vo
	}
	return r
}

func (c *CPU) setNZ(r uint32) {
	c.N = int32(r) < 0
	c.Z = r == 0
}

// dp performs ARM-numbered data processing op. Returns result and whether to write Rd.
func (c *CPU) dp(op, a, b uint32, shc bool, s bool) (uint32, bool) {
	var r uint32
	var co, vo bool
	arith := false
	switch op {
	case 0, 8:
		r = a & b
	case 1, 9:
		r = a ^ b
	case 2, 10:
		r, co, vo = addc(a, ^b, true)
		arith = true
	case 3:
		r, co, vo = addc(^a, b, true)
		arith = true
	case 4, 11:
		r, co, vo = addc(a, b, false)
		arith = true
	case 5:
		r, co, vo = addc(a, b, c.C)
		arith = true
	case 6:
		r, co, vo = addc(a, ^b, c.C)
		arith = true
	case 7:
		r, co, vo = addc(^a, b, c.C)
		arith = true
	case 12:
		r = a | b
	case 13:
		r = b
	case 14:
		r = a &^ b
	case 15:
		r = ^b
	case 16: // ORN (thumb)
		r = a | ^b
	}
	if s {
		c.setNZ(r)
		if arith {
			c.C, c.V = co, vo
		} else {
			c.C = shc
		}
	}
	return r, op < 8 || op >= 12
}

func sat(v int64, n uint) (int32, bool) { // signed saturate to n bits
	max := int64(1)<<(n-1) - 1
	min := -(int64(1) << (n - 1))
	if v > max {
		return int32(max), true
	}
	if v < min {
		return int32(min), true
	}
	return int32(v), false
}
func usat(v int64, n uint) (uint32, bool) {
	max := int64(1)<<n - 1
	if v > max {
		return uint32(max), true
	}
	if v < 0 {
		return 0, true
	}
	return uint32(v), false
}

// parallel add/sub. kind: 1 signed (GE), 2 saturating, 3 halving ; unsigned flag.
// op: 0 ADD16, 1 ASX, 2 SAX, 3 SUB16, 4 ADD8, 7 SUB8
func (c *CPU) parallel(unsigned bool, kind, op, a, b uint32) (uint32, bool) {
	var res, ge uint32
	do := func(x, y int64, sub bool, w uint, pos uint, gemask uint32) {
		var r int64
		if sub {
			r = x - y
		} else {
			r = x + y
		}
		mask := uint32(1)<<w - 1
		switch kind {
		case 1:
			if unsigned {
				if sub {
					if r >= 0 {
						ge |= gemask
					}
				} else if r >= int64(1)<<w {
					ge |= gemask
				}
			} else if r >= 0 {
				ge |= gemask
			}
			res |= (uint32(r) & mask) << pos
		case 2:
			if unsigned {
				v, _ := usat(r, w)
				res |= (v & mask) << pos
			} else {
				v, _ := sat(r, w)
				res |= (uint32(v) & mask) << pos
			}
		case 3:
			res |= (uint32(r>>1) & mask) << pos
		}
	}
	ext := func(v uint32, w uint) int64 {
		if unsigned {
			return int64(v & (1<<w - 1))
		}
		if w == 8 {
			return int64(int8(v))
		}
		return int64(int16(v))
	}
	switch op {
	case 0:
		do(ext(a, 16), ext(b, 16), false, 16, 0, 3)
		do(ext(a>>16, 16), ext(b>>16, 16), false, 16, 16, 12)
	case 1:
		do(ext(a, 16), ext(b>>16, 16), true, 16, 0, 3)
		do(ext(a>>16, 16), ext(b, 16), false, 16, 16, 12)
	case 2:
		do(ext(a, 16), ext(b>>16, 16), false, 16, 0, 3)
		do(ext(a>>16, 16), ext(b, 16), true, 16, 16, 12)
	case 3:
		do(ext(a, 16), ext(b, 16), true, 16, 0, 3)
		do(ext(a>>16, 16), ext(b>>16, 16), true, 16, 16, 12)
	case 4, 7:
		for i := uint(0); i < 4; i++ {
			do(ext(a>>(8*i), 8), ext(b>>(8*i), 8), op == 7, 8, 8*i, 1<<i)
		}
	default:
		return 0, false
	}
	if kind == 1 {
		c.GE = ge
	}
	return res, true
}

func (c *CPU) sel(a, b uint32) uint32 {
	var m uint32
	for i := uint(0); i < 4; i++ {
		if c.GE>>i&1 != 0 {
			m |= 0xff << (8 * i)
		}
	}
	return a&m | b&^m
}

func (c *CPU) qadd(a, b int32, sub, dbl bool) uint32 {
	bb := int64(b)
	if dbl {
		d, q := sat(bb*2, 32)
		if q {
			c.Q = true
		}
		bb = int64(d)
	}
	var r int64
	if sub {
		r = int64(a) - bb
	} else {
		r = int64(a) + bb
	}
	v, q := sat(r, 32)
	if q {
		c.Q = true
	}
	return uint32(v)
}

// dual 16x16 multiplies: op 0: SMLAD/SMUAD, 1: SMLSD/SMUSD ; swap = M bit
func (c *CPU) smlad(rn, rm, acc uint32, sub, swap bool) uint32 {
	if swap {
		rm = ror32(rm, 16)
	}
	p1 := int64(int16(rn)) * int64(int16(rm))
	p2 := int64(int16(rn>>16)) * int64(int16(rm>>16))
	var r int64
	if sub {
		r = p1 - p2 + int64(int32(acc))
	} else {
		r = p1 + p2 + int64(int32(acc))
	}
	if r != int64(int32(r)) {
		c.Q = true
	}
	return uint32(r)
}
func (c *CPU) smlald(rn, rm uint32, acc uint64, sub, swap bool) uint64 {
	if swap {
		rm = ror32(rm, 16)
	}
	p1 := int64(int16(rn)) * int64(int16(rm))
	p2 := int64(int16(rn>>16)) * int64(int16(rm>>16))
	if sub {
		return uint64(p1 - p2 + int64(acc))
	}
	return uint64(p1 + p2 + int64(acc))
}

func usad8(a, b uint32) uint32 {
	var s uint32
	for i := uint(0); i < 32; i += 8 {
		x, y := int32(a>>i&0xff), int32(b>>i&0xff)
		if x > y {
			s += uint32(x - y)
		} else {
			s += uint32(y - x)
		}
	}
	return s
}

func rev16(v uint32) uint32 { return (v&0xff00ff00)>>8 | (v&0x00ff00ff)<<8 }
func revsh(v uint32) uint32 { return uint32(int32(int16(uint16(v>>8&0xff | v<<8&0xff00)))) }
