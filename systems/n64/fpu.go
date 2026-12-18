package n64

import "math"

// The VR4300's floating-point unit (CP1). With Status.FR clear, its 32
// registers are 16 64-bit pairs: an odd single is the upper half of the
// even register before it.

func (c *CPU) fr() bool { return c.CP0[cp0Status]&stFR != 0 }

func (c *CPU) fs(n uint32) uint32 {
	if c.fr() {
		return uint32(c.FPR[n])
	}
	if n&1 != 0 {
		return uint32(c.FPR[n&^1] >> 32)
	}
	return uint32(c.FPR[n])
}

func (c *CPU) setFS(n uint32, v uint32) {
	if c.fr() {
		c.FPR[n] = c.FPR[n]&0xFFFFFFFF00000000 | uint64(v)
		return
	}
	if n&1 != 0 {
		c.FPR[n&^1] = c.FPR[n&^1]&0xFFFFFFFF | uint64(v)<<32
	} else {
		c.FPR[n] = c.FPR[n]&0xFFFFFFFF00000000 | uint64(v)
	}
}

func (c *CPU) fd(n uint32) uint64 {
	if c.fr() {
		return c.FPR[n]
	}
	return c.FPR[n&^1]
}

func (c *CPU) setFD(n uint32, v uint64) {
	if c.fr() {
		c.FPR[n] = v
	} else {
		c.FPR[n&^1] = v
	}
}

func (c *CPU) f32(n uint32) float32       { return math.Float32frombits(c.fs(n)) }
func (c *CPU) f64(n uint32) float64       { return math.Float64frombits(c.fd(n)) }
func (c *CPU) setF32(n uint32, v float32) { c.setFS(n, math.Float32bits(v)) }
func (c *CPU) setF64(n uint32, v float64) { c.setFD(n, math.Float64bits(v)) }

// round rounds v to an integer by FCR31's rounding mode (or the given one).
func roundMode(v float64, mode uint32) float64 {
	switch mode & 3 {
	case 0:
		return math.RoundToEven(v)
	case 1:
		return math.Trunc(v)
	case 2:
		return math.Ceil(v)
	}
	return math.Floor(v)
}

func (c *CPU) cop1(insn uint32) {
	fmt := insn >> 21 & 31
	ft := insn >> 16 & 31
	fs := insn >> 11 & 31
	fdn := insn >> 6 & 31
	switch fmt {
	case 0x00: // MFC1
		c.R[ft] = sext32(c.fs(fs))
		return
	case 0x01: // DMFC1
		c.R[ft] = c.fd(fs)
		return
	case 0x02: // CFC1
		switch fs {
		case 0:
			c.R[ft] = 0xA00
		case 31:
			c.R[ft] = sext32(c.FCR31)
		}
		return
	case 0x04: // MTC1
		c.setFS(fs, uint32(c.R[ft]))
		return
	case 0x05: // DMTC1
		c.setFD(fs, c.R[ft])
		return
	case 0x06: // CTC1
		if fs == 31 {
			c.FCR31 = uint32(c.R[ft]) & 0x0183FFFF
		}
		return
	case 0x08: // BC1
		cond := c.FCR31&(1<<23) != 0
		target := c.cur + 4 + uint64(int64(int16(insn)))<<2
		switch ft & 3 {
		case 0:
			c.branch(!cond, target)
		case 1:
			c.branch(cond, target)
		case 2:
			c.branchLikely(!cond, target)
		case 3:
			c.branchLikely(cond, target)
		}
		return
	}
	fn := insn & 63
	switch fmt {
	case 0x10: // S
		a, b := c.f32(fs), c.f32(ft)
		switch fn {
		case 0x00:
			c.setF32(fdn, a+b)
		case 0x01:
			c.setF32(fdn, a-b)
		case 0x02:
			c.setF32(fdn, a*b)
		case 0x03:
			c.setF32(fdn, a/b)
		case 0x04:
			c.setF32(fdn, float32(math.Sqrt(float64(a))))
		case 0x05:
			c.setF32(fdn, float32(math.Abs(float64(a))))
		case 0x06:
			c.setFS(fdn, c.fs(fs))
		case 0x07:
			c.setF32(fdn, -a)
		default:
			if fn >= 0x30 {
				c.fcompare(fn, float64(a), float64(b))
			} else {
				c.fcvt(fn, float64(a), fdn)
			}
		}
	case 0x11: // D
		a, b := c.f64(fs), c.f64(ft)
		switch fn {
		case 0x00:
			c.setF64(fdn, a+b)
		case 0x01:
			c.setF64(fdn, a-b)
		case 0x02:
			c.setF64(fdn, a*b)
		case 0x03:
			c.setF64(fdn, a/b)
		case 0x04:
			c.setF64(fdn, math.Sqrt(a))
		case 0x05:
			c.setF64(fdn, math.Abs(a))
		case 0x06:
			c.setFD(fdn, c.fd(fs))
		case 0x07:
			c.setF64(fdn, -a)
		default:
			if fn >= 0x30 {
				c.fcompare(fn, a, b)
			} else {
				c.fcvt(fn, a, fdn)
			}
		}
	case 0x14: // W
		v := float64(int32(c.fs(fs)))
		switch fn {
		case 0x20:
			c.setF32(fdn, float32(v))
		case 0x21:
			c.setF64(fdn, v)
		}
	case 0x15: // L
		v := float64(int64(c.fd(fs)))
		switch fn {
		case 0x20:
			c.setF32(fdn, float32(v))
		case 0x21:
			c.setF64(fdn, v)
		}
	}
	_ = ft
}

// fcvt handles the conversions and comparisons of an S or D value a (fn is
// the function field).
func (c *CPU) fcvt(fn uint32, a float64, fdn uint32) {
	mode := c.FCR31 & 3
	switch fn {
	case 0x08, 0x09, 0x0A, 0x0B: // ROUND TRUNC CEIL FLOOR .L
		c.setFD(fdn, uint64(int64(roundMode(a, fn-0x08))))
	case 0x0C, 0x0D, 0x0E, 0x0F: // .W
		c.setFS(fdn, uint32(int32(clampW(roundMode(a, fn-0x0C)))))
	case 0x20: // CVT.S
		c.setF32(fdn, float32(a))
	case 0x21: // CVT.D
		c.setF64(fdn, a)
	case 0x24: // CVT.W
		c.setFS(fdn, uint32(int32(clampW(roundMode(a, mode)))))
	case 0x25: // CVT.L
		c.setFD(fdn, uint64(int64(roundMode(a, mode))))
	}
}

func clampW(v float64) float64 {
	if v > math.MaxInt32 || v < math.MinInt32 || math.IsNaN(v) {
		return math.MinInt32
	}
	return v
}

// fcompare is C.cond.fmt: bit 0 of the condition is "unordered", bit 1
// "equal", bit 2 "less than"; the result goes to FCR31 bit 23.
func (c *CPU) fcompare(fn uint32, a, b float64) {
	cond := fn & 15
	var res bool
	if math.IsNaN(a) || math.IsNaN(b) {
		res = cond&1 != 0
	} else {
		res = cond&2 != 0 && a == b || cond&4 != 0 && a < b
	}
	if res {
		c.FCR31 |= 1 << 23
	} else {
		c.FCR31 &^= 1 << 23
	}
}
