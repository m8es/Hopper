package sharc

import (
	"math"
	"math/bits"
)

func f2u(f float32) uint32 { return math.Float32bits(f) }
func u2f(u uint32) float32 { return math.Float32frombits(u) }

func isNaN(u uint32) bool  { return u&0x7FFFFFFF > 0x7F800000 }
func isZero(u uint32) bool { return u&0x7F800000 == 0 } // denormals count as zero

// flush gives a float result's bits; the chip has no denormals.
func flush(f float32) uint32 {
	u := f2u(f)
	if isZero(u) {
		return u & 0x80000000
	}
	return u
}

// The chip's starting guesses for 1/x and 1/sqrt(x): seven bits of mantissa,
// looked up by the top bits of x.
var recipSeed, rsqrtSeed [128]uint32

func init() {
	for i := range recipSeed {
		recipSeed[i] = uint32(256*128/(128+i)-128) << 16
	}
	recipSeed[0] = 0x7F8000
	for i := range rsqrtSeed {
		x := 2 * (1 + float64(i)/64) // an odd exponent
		if i >= 64 {
			x = 1 + float64(i-64)/64
		}
		rsqrtSeed[i] = uint32(256/math.Sqrt(x)-128) << 16
	}
	rsqrtSeed[64] = 0x7F8000
}

// intFlags sets the ALU's flags from an integer result.
func (c *CPU) intFlags(r, more uint32) {
	s := c.ASTAT&^(aluFlags|fAF) | more
	if r == 0 {
		s |= fAZ
	}
	if int32(r) < 0 {
		s |= fAN
	}
	c.ASTAT = s
}

// floatFlags sets the ALU's flags from a float result of x and y.
func (c *CPU) floatFlags(r, x, y uint32) {
	s := c.ASTAT&^aluFlags | fAF
	if isNaN(x) || isNaN(y) || isNaN(r) {
		s |= fAI
		c.STKY |= 1 << 5
	} else {
		if isZero(r) {
			s |= fAZ
		} else if int32(r) < 0 {
			s |= fAN
		}
		if r&0x7FFFFFFF == 0x7F800000 && x&0x7F800000 != 0x7F800000 && y&0x7F800000 != 0x7F800000 {
			s |= fAV
		}
	}
	c.ASTAT = s
}

// add is x+y+carry with its flags; a subtraction is x + ^y + 1.
func (c *CPU) add(x, y, carry uint32) uint32 {
	r, out := bits.Add32(x, y, carry)
	f := uint32(0)
	if out != 0 {
		f |= fAC
	}
	if int32(^(x^y)&(x^r)) < 0 {
		f |= fAV
		if c.MODE1&m1ALUSAT != 0 {
			r = 0x7FFFFFFF + x>>31
		}
	}
	c.intFlags(r, f)
	return r
}

func (c *CPU) fadd(x, y uint32) uint32 {
	r := flush(u2f(x) + u2f(y))
	c.floatFlags(r, x, y)
	return r
}

func (c *CPU) fsub(x, y uint32) uint32 {
	r := flush(u2f(x) - u2f(y))
	c.floatFlags(r, x, y)
	return r
}

func (c *CPU) logic(r uint32) uint32 {
	c.intFlags(r, 0)
	return r
}

func (c *CPU) fresult(r, x, y uint32) uint32 {
	c.floatFlags(r, x, y)
	return r
}

// compared sets the flags of a comparison and shifts it into the history of
// the last eight.
func (c *CPU) compared(eq, less, float, invalid bool) {
	s := c.ASTAT &^ (aluFlags | fAF)
	acc := s >> 25 << 24
	if eq {
		s |= fAZ
	}
	if less {
		s |= fAN
	}
	if !eq && !less {
		acc |= 1 << 31
	}
	if float {
		s |= fAF
	}
	if invalid {
		s |= fAI
	}
	c.ASTAT = s&0xFFFFFF | acc
}

// scalb is x with n added to its exponent.
func scalb(x, n uint32) uint32 {
	if isZero(x) {
		return x & 0x80000000
	}
	if x&0x7F800000 == 0x7F800000 {
		return x
	}
	e := int64(x>>23&0xFF) + int64(int32(n))
	switch {
	case e > 254:
		return x&0x80000000 | 0x7F800000
	case e < 1:
		return x & 0x80000000
	}
	return x&0x807FFFFF | uint32(e)<<23
}

// fix is float x as an integer.
func (c *CPU) fix(x uint32, trunc bool) uint32 {
	f := float64(u2f(x))
	if trunc || c.MODE1&m1TRUNC != 0 {
		f = math.Trunc(f)
	} else {
		f = math.RoundToEven(f)
	}
	over := false
	r := uint32(0)
	switch {
	case f != f:
		r = 0xFFFFFFFF
	case f > math.MaxInt32:
		r, over = 0x7FFFFFFF, true
	case f < math.MinInt32:
		r, over = 0x80000000, true
	default:
		r = uint32(int32(f))
	}
	c.intFlags(r, 0)
	c.ASTAT |= fAF
	if over {
		c.ASTAT |= fAV
	}
	if isNaN(x) {
		c.ASTAT |= fAI
	}
	return r
}

func (c *CPU) float(x, scale uint32) uint32 {
	r := scalb(f2u(float32(int32(x))), scale)
	c.floatFlags(r, 0, 0)
	return r
}

func fmax(x, y uint32) uint32 {
	if u2f(x) > u2f(y) {
		return x
	}
	return y
}

func fmin(x, y uint32) uint32 {
	if u2f(x) < u2f(y) {
		return x
	}
	return y
}

func (c *CPU) fmul(x, y uint32) uint32 {
	r := flush(u2f(x) * u2f(y))
	s := c.ASTAT &^ mulFlags
	if int32(r) < 0 {
		s |= fMN
	}
	switch {
	case isNaN(r):
		s |= fMI
	case r&0x7FFFFFFF == 0x7F800000:
		s |= fMV
	case isZero(r) && !isZero(x) && !isZero(y):
		s |= fMU
	}
	c.ASTAT = s
	return r
}

// compute runs the 23-bit computation field.
func (c *CPU) compute(op uint32) {
	if op == 0 {
		return
	}
	if op>>22&1 != 0 {
		c.multi(op)
		return
	}
	n, x, y := op>>8&0xF, c.R[op>>4&0xF], c.R[op&0xF]
	switch f := op >> 12 & 0xFF; op >> 20 & 3 {
	case 0:
		c.alu(f, n, x, y)
	case 1:
		c.multiply(f, n, x, y)
	case 2:
		s := y & 0xFF
		if f>>2 >= 0x30 { // bit operations look at the whole register
			s = y
		}
		c.shift(f>>2, n, x, s, y&0x3F, y>>6&0x3F)
	default:
		c.bad()
	}
}

func (c *CPU) alu(f, n, x, y uint32) {
	carry := c.ASTAT >> 3 & 1
	r := uint32(0)
	switch f {
	case 0x01:
		r = c.add(x, y, 0)
	case 0x02:
		r = c.add(x, ^y, 1)
	case 0x05:
		r = c.add(x, y, carry)
	case 0x06:
		r = c.add(x, ^y, carry)
	case 0x09:
		r = c.logic(uint32((int64(int32(x)) + int64(int32(y))) >> 1))
	case 0x0A:
		c.compared(x == y, int32(x) < int32(y), false, false)
		return
	case 0x21:
		r = c.logic(x)
	case 0x22:
		r = c.add(0, ^x, 1)
	case 0x25:
		r = c.add(x, 0, carry)
	case 0x26:
		r = c.add(x, 0xFFFFFFFF, carry)
	case 0x29:
		r = c.add(x, 1, 0)
	case 0x2A:
		r = c.add(x, 0xFFFFFFFF, 0)
	case 0x30:
		if r = x; int32(x) < 0 {
			r = -x
		}
		c.logic(r)
	case 0x40:
		r = c.logic(x & y)
	case 0x41:
		r = c.logic(x | y)
	case 0x42:
		r = c.logic(x ^ y)
	case 0x43:
		r = c.logic(^x)
	case 0x61:
		r = c.logic(uint32(min(int32(x), int32(y))))
	case 0x62:
		r = c.logic(uint32(max(int32(x), int32(y))))
	case 0x81:
		r = c.fadd(x, y)
	case 0x82:
		r = c.fsub(x, y)
	case 0x89:
		r = c.fresult(flush((u2f(x)+u2f(y))/2), x, y)
	case 0x8A:
		fx, fy := u2f(x), u2f(y)
		c.compared(fx == fy, fx < fy, true, isNaN(x) || isNaN(y))
		return
	case 0x91:
		r = c.fresult(flush(u2f(x)+u2f(y))&0x7FFFFFFF, x, y)
	case 0x92:
		r = c.fresult(flush(u2f(x)-u2f(y))&0x7FFFFFFF, x, y)
	case 0xA1:
		r = c.fresult(x, x, 0)
	case 0xA2:
		r = c.fresult(x^0x80000000, x, 0)
	case 0xB0:
		r = c.fresult(x&0x7FFFFFFF, x, 0)
	case 0xBD:
		r = c.fresult(scalb(x, y), x, 0)
	case 0xC1:
		c.logb(n, x)
		return
	case 0xC4:
		r = c.recips(x)
	case 0xC5:
		r = c.rsqrts(x)
	case 0xC9, 0xCD:
		r = c.fix(x, f == 0xCD)
	case 0xCA:
		r = c.float(x, 0)
	case 0xD9, 0xDD:
		r = c.fix(scalb(x, y), f == 0xDD)
	case 0xDA:
		r = c.float(x, y)
	case 0xE0:
		r = c.fresult(x&0x7FFFFFFF|y&0x80000000, x, y)
	case 0xE1:
		r = c.fresult(fmin(x, y), x, y)
	case 0xE2:
		r = c.fresult(fmax(x, y), x, y)
	case 0xE3:
		if r = x; u2f(x&0x7FFFFFFF) >= u2f(y&0x7FFFFFFF) {
			r = y&0x7FFFFFFF | x&0x80000000
		}
		c.floatFlags(r, x, y)
	default:
		s := f & 0xF
		switch f >> 4 {
		case 7: // both the sum and the difference
			a := c.add(x, y, 0)
			first := c.ASTAT & aluFlags
			c.R[s] = c.add(x, ^y, 1)
			c.ASTAT |= first
			c.R[n] = a
		case 0xF:
			a, d := c.sumDiff(x, y)
			c.R[s] = d
			c.R[n] = a
		default:
			c.bad()
		}
		return
	}
	c.R[n] = r
}

// sumDiff is x+y and x-y as floats, with the flags of both.
func (c *CPU) sumDiff(x, y uint32) (uint32, uint32) {
	a := c.fadd(x, y)
	first := c.ASTAT & aluFlags
	d := c.fsub(x, y)
	c.ASTAT |= first
	return a, d
}

func (c *CPU) logb(n, x uint32) {
	s := c.ASTAT&^aluFlags | fAF
	switch {
	case isNaN(x):
		c.R[n] = 0xFFFFFFFF
		s |= fAI
	case isZero(x):
		c.R[n] = 0xFF800000
		s |= fAV
	case x&0x7FFFFFFF == 0x7F800000:
		c.R[n] = 0x7F800000
		s |= fAV
	default:
		r := x>>23&0xFF - 127
		c.R[n] = r
		if r == 0 {
			s |= fAZ
		}
		if int32(r) < 0 {
			s |= fAN
		}
	}
	c.ASTAT = s
}

func (c *CPU) recips(x uint32) uint32 {
	if isNaN(x) {
		return c.fresult(0xFFFFFFFF, x, 0)
	}
	if isZero(x) {
		r := x&0x80000000 | 0x7F800000
		c.floatFlags(r, x, 0) // AV: the result is infinite
		return r
	}
	r := x & 0x80000000
	if e := 253 - int32(x>>23&0xFF); e > 0 { // else too small
		r |= uint32(e)<<23 | recipSeed[x>>16&0x7F]
	}
	return c.fresult(r, x, 0)
}

func (c *CPU) rsqrts(x uint32) uint32 {
	switch {
	case isNaN(x), x > 0x80000000:
		return c.fresult(0xFFFFFFFF, x, 0)
	case isZero(x):
		return c.fresult(x&0x80000000|0x7F800000, x, 0)
	case x == 0x7F800000:
		return c.fresult(0, x, 0)
	}
	e := int32(x>>23&0xFF) - 127
	r := uint32(126-e>>1)<<23 | rsqrtSeed[x>>17&0x7F]
	return c.fresult(r, x, 0)
}

// multiply runs a multiplier operation: op bits 7-6 say what to do with the
// product, 5-4 which of y and x are signed, 3 that they are fractions, 2-1
// which accumulator is meant, and 0 that the result is rounded.
func (c *CPU) multiply(f, n, x, y uint32) {
	if f == 0x30 {
		c.R[n] = c.fmul(x, y)
		return
	}
	acc := &c.MRF
	if f>>1&1 != 0 {
		acc = &c.MRB
	}
	if f>>6 == 0 {
		switch f {
		case 0x14, 0x16: // clear
			*acc = 0
			c.ASTAT &^= mulFlags
		default:
			c.bad()
		}
		return
	}
	p := product(x, y, f>>4&1 != 0, f>>5&1 != 0)
	fract := f>>3&1 != 0
	if fract {
		p <<= 1
	}
	switch f >> 6 {
	case 2:
		p = *acc + p
	case 3:
		p = *acc - p
	}
	if f&1 != 0 {
		p += 1 << 31
	}
	c.mulFlagsOf(p, fract)
	if f>>2&1 != 0 { // the result stays in an accumulator
		*acc = p
		return
	}
	if fract {
		c.R[n] = uint32(p >> 32)
	} else {
		c.R[n] = uint32(p)
	}
}

func product(x, y uint32, xSigned, ySigned bool) int64 {
	a, b := int64(x), int64(y)
	if xSigned {
		a = int64(int32(x))
	}
	if ySigned {
		b = int64(int32(y))
	}
	return a * b
}

func (c *CPU) mulFlagsOf(p int64, fract bool) {
	s := c.ASTAT &^ mulFlags
	if p < 0 {
		s |= fMN
	}
	if !fract && p != int64(int32(p)) {
		s |= fMV
	}
	c.ASTAT = s
}

func mask(n uint32) uint32 {
	if n >= 32 {
		return 0xFFFFFFFF
	}
	return 1<<n - 1
}

// shift runs a shifter operation on x: by s places or on bit s, or on the
// field of n bits at bit.
func (c *CPU) shift(f, d, x, s, bit, n uint32) {
	st := c.ASTAT &^ shfFlags
	by := int8(s)
	r := uint32(0)
	switch f {
	case 0x00, 0x08, 0x01, 0x09, 0x02:
		if by > 0 {
			st |= fSV
		}
		switch {
		case f == 2:
			r = bits.RotateLeft32(x, int(by))
		case by >= 0:
			r = x << uint(by)
		case f&1 != 0:
			r = uint32(int32(x) >> uint(-int(by)))
		default:
			r = x >> uint(-int(by))
		}
		if f&8 != 0 {
			r |= c.R[d]
		}
	case 0x10, 0x12, 0x11, 0x13, 0x19, 0x1B:
		if bit+n > 32 {
			st |= fSV
		}
		n = min(n, 32)
		signed := f&2 != 0
		if f&1 == 0 { // extract
			if r = x >> bit & mask(n); signed && n > 0 {
				r = sext(x>>bit, n)
			}
		} else { // deposit
			if r = x & mask(n) << bit; signed && n > 0 {
				r = sext(x, n) << bit
			}
			if f&8 != 0 {
				r |= c.R[d]
			}
		}
	case 0x20: // exponent: the redundant sign bits, negated
		v := x
		if int32(v) < 0 {
			v = ^v
			st |= fSS
		}
		r = -uint32(bits.LeadingZeros32(v) - 1)
	case 0x22, 0x23: // leading zeros, leading ones
		if f == 0x23 {
			x = ^x
		}
		r = uint32(bits.LeadingZeros32(x))
		if r == 32 {
			st |= fSV
		}
	case 0x30, 0x31, 0x32, 0x33:
		b := uint32(0)
		if s < 32 {
			b = 1 << s
		} else {
			st |= fSV
		}
		switch f {
		case 0x30:
			r = x | b
		case 0x31:
			r = x &^ b
		case 0x32:
			r = x ^ b
		case 0x33:
			if x&b == 0 {
				st |= fSZ
			}
			c.ASTAT = st
			return
		}
	default:
		c.bad()
		return
	}
	if r == 0 {
		st |= fSZ
	}
	c.ASTAT = st
	c.R[d] = r
}

// shiftImm is a shift whose amount is in the instruction.
func (c *CPU) shiftImm(op uint64) {
	v := uint32(op)
	data := v >> 8 & 0xFF
	c.shift(v>>16&0x3F, v>>4&0xF, c.R[v&0xF], data, data&0x3F, data>>6|v>>27<<2&0x3C)
}

// multi runs a multiplier operation together with an ALU one. Their inputs
// come from fixed quarters of the register file.
func (c *CPU) multi(op uint32) {
	f := op >> 16 & 0x3F
	if f < 2 {
		c.moveMR(op, f == 1)
		return
	}
	m, a := op>>12&0xF, op>>8&0xF
	mx, my := c.R[op>>6&3], c.R[4+op>>4&3]
	x, y := c.R[8+op>>2&3], c.R[12+op&3]
	if f >= 4 && f < 0x10 { // fixed point: a rounded fraction
		p := product(mx, my, true, true)<<1 + 1<<31
		c.mulFlagsOf(p, true)
		r := uint32(0)
		switch f {
		case 4:
			r = c.add(x, y, 0)
		case 5:
			r = c.add(x, ^y, 1)
		case 6:
			r = c.logic(uint32((int64(int32(x)) + int64(int32(y))) >> 1))
		default:
			c.bad()
			return
		}
		c.R[m], c.R[a] = uint32(p>>32), r
		return
	}
	if f < 0x18 || f >= 0x20 && f < 0x30 {
		c.bad()
		return
	}
	p := c.fmul(mx, my)
	r := uint32(0)
	switch f {
	case 0x18:
		r = c.fadd(x, y)
	case 0x19:
		r = c.fsub(x, y)
	case 0x1A:
		r = c.float(x, y)
	case 0x1B:
		r = c.fix(scalb(x, y), false)
	case 0x1C:
		r = c.fresult(flush((u2f(x)+u2f(y))/2), x, y)
	case 0x1D:
		r = c.fresult(x&0x7FFFFFFF, x, 0)
	case 0x1E:
		r = c.fresult(fmax(x, y), x, y)
	case 0x1F:
		r = c.fresult(fmin(x, y), x, y)
	default: // sum and difference
		s, d := c.sumDiff(x, y)
		c.R[f&0xF] = d
		r = s
	}
	c.R[m], c.R[a] = p, r
}

// moveMR moves between a register and part of an accumulator.
func (c *CPU) moveMR(op uint32, toMR bool) {
	acc := &c.MRF
	k := op >> 12 & 0xF
	if k >= 4 {
		acc = &c.MRB
		k -= 4
	}
	r := &c.R[op>>8&0xF]
	c.ASTAT &^= mulFlags
	switch {
	case k == 0 && toMR:
		*acc = *acc&^0xFFFFFFFF | int64(*r)
	case k == 1 && toMR:
		*acc = int64(int32(*r))<<32 | *acc&0xFFFFFFFF
	case k == 0:
		*r = uint32(*acc)
	case k == 1:
		*r = uint32(*acc >> 32)
	case k == 2: // the 16 bits above 64, kept only as the sign
		if !toMR {
			*r = uint32(*acc >> 63)
		}
	default:
		c.bad()
	}
}
