package ppc

import (
	"math"
	"math/bits"
)

func (c *CPU) op31(insn, cur uint32) {
	rd := insn >> 21 & 31
	ra := insn >> 16 & 31
	rb := insn >> 11 & 31
	rc := insn&1 != 0
	oe := insn&0x400 != 0
	xo := insn >> 1 & 1023
	a, b := c.R[ra], c.R[rb]
	// XO-form arithmetic: nine bits of extended opcode, OE above them
	switch xo & 511 {
	case 8, 10, 40, 104, 136, 138, 200, 202, 232, 234, 235, 266, 459, 491, 11, 75:
		c.arith(xo&511, rd, a, b, rc, oe)
		return
	}
	idx := func() uint32 {
		if ra == 0 {
			return b
		}
		return a + b
	}
	switch xo {
	case 0: // cmp
		c.cmp(rd>>2, uint64(int64(int32(a))), uint64(int64(int32(b))), true)
	case 32: // cmpl
		c.cmp(rd>>2, uint64(a), uint64(b), false)
	case 4: // tw
		if c.trap(rd, a, b) {
			c.program(cur, 0x00020000)
		}
	case 19: // mfcr
		c.R[rd] = c.CR
	case 144: // mtcrf
		crm := insn >> 12 & 0xFF
		var m uint32
		for i := uint32(0); i < 8; i++ {
			if crm&(0x80>>i) != 0 {
				m |= 0xF0000000 >> (i * 4)
			}
		}
		c.CR = c.CR&^m | c.R[rd]&m
	case 512: // mcrxr
		c.setCR(rd>>2, c.XER>>28)
		c.XER &^= 0xF0000000
	case 20: // lwarx
		ea := idx()
		if v, ok := c.rd32(ea); ok {
			c.R[rd] = v
			c.reserve, c.reserveAdr = true, ea
		}
	case 150: // stwcx.
		ea := idx()
		f := c.XER >> 31 & 1
		if c.reserve {
			if !c.wr32(ea, c.R[rd]) {
				return
			}
			f |= 2
		}
		c.reserve = false
		c.setCR(0, f)
	case 23, 55: // lwzx, lwzux
		ea := idx()
		if v, ok := c.rd32(ea); ok {
			c.R[rd] = v
			if xo == 55 {
				c.R[ra] = ea
			}
		}
	case 87, 119: // lbzx, lbzux
		ea := idx()
		if v, ok := c.rd8(ea); ok {
			c.R[rd] = uint32(v)
			if xo == 119 {
				c.R[ra] = ea
			}
		}
	case 279, 311: // lhzx, lhzux
		ea := idx()
		if v, ok := c.rd16(ea); ok {
			c.R[rd] = uint32(v)
			if xo == 311 {
				c.R[ra] = ea
			}
		}
	case 343, 375: // lhax, lhaux
		ea := idx()
		if v, ok := c.rd16(ea); ok {
			c.R[rd] = uint32(int32(int16(v)))
			if xo == 375 {
				c.R[ra] = ea
			}
		}
	case 151, 183: // stwx, stwux
		ea := idx()
		if c.wr32(ea, c.R[rd]) && xo == 183 {
			c.R[ra] = ea
		}
	case 215, 247: // stbx, stbux
		ea := idx()
		if c.wr8(ea, uint8(c.R[rd])) && xo == 247 {
			c.R[ra] = ea
		}
	case 407, 439: // sthx, sthux
		ea := idx()
		if c.wr16(ea, uint16(c.R[rd])) && xo == 439 {
			c.R[ra] = ea
		}
	case 534: // lwbrx
		if v, ok := c.rd32(idx()); ok {
			c.R[rd] = bits.ReverseBytes32(v)
		}
	case 662: // stwbrx
		c.wr32(idx(), bits.ReverseBytes32(c.R[rd]))
	case 790: // lhbrx
		if v, ok := c.rd16(idx()); ok {
			c.R[rd] = uint32(bits.ReverseBytes16(v))
		}
	case 918: // sthbrx
		c.wr16(idx(), bits.ReverseBytes16(uint16(c.R[rd])))
	case 597, 533: // lswi, lswx
		ea := idx()
		n := rb
		if xo == 597 {
			ea = c.ea(ra, 0)
			if n == 0 {
				n = 32
			}
		} else {
			n = c.XER & 0x7F
		}
		r := rd - 1
		for i := uint32(0); i < n; i++ {
			if i%4 == 0 {
				r = (r + 1) & 31
				c.R[r] = 0
			}
			v, ok := c.rd8(ea)
			if !ok {
				return
			}
			c.R[r] |= uint32(v) << (24 - (i%4)*8)
			ea++
		}
	case 725, 661: // stswi, stswx
		ea := idx()
		n := rb
		if xo == 725 {
			ea = c.ea(ra, 0)
			if n == 0 {
				n = 32
			}
		} else {
			n = c.XER & 0x7F
		}
		r := rd - 1
		for i := uint32(0); i < n; i++ {
			if i%4 == 0 {
				r = (r + 1) & 31
			}
			if !c.wr8(ea, uint8(c.R[r]>>(24-(i%4)*8))) {
				return
			}
			ea++
		}
	case 535, 567: // lfsx, lfsux
		if !c.fpOK(cur) {
			return
		}
		ea := idx()
		if v, ok := c.rd32(ea); ok {
			c.F[rd] = float64(math.Float32frombits(v))
			if xo == 567 {
				c.R[ra] = ea
			}
		}
	case 599, 631: // lfdx, lfdux
		if !c.fpOK(cur) {
			return
		}
		ea := idx()
		if v, ok := c.rd64(ea); ok {
			c.F[rd] = math.Float64frombits(v)
			if xo == 631 {
				c.R[ra] = ea
			}
		}
	case 663, 695: // stfsx, stfsux
		if !c.fpOK(cur) {
			return
		}
		ea := idx()
		if c.wr32(ea, math.Float32bits(float32(c.F[rd]))) && xo == 695 {
			c.R[ra] = ea
		}
	case 727, 759: // stfdx, stfdux
		if !c.fpOK(cur) {
			return
		}
		ea := idx()
		if c.wr64(ea, math.Float64bits(c.F[rd])) && xo == 759 {
			c.R[ra] = ea
		}
	case 983: // stfiwx
		if !c.fpOK(cur) {
			return
		}
		c.wr32(idx(), uint32(math.Float64bits(c.F[rd])))
	case 24: // slw
		n := b & 63
		if n > 31 {
			c.R[ra] = 0
		} else {
			c.R[ra] = c.R[rd] << n
		}
		c.rcAt(ra, rc)
	case 536: // srw
		n := b & 63
		if n > 31 {
			c.R[ra] = 0
		} else {
			c.R[ra] = c.R[rd] >> n
		}
		c.rcAt(ra, rc)
	case 792: // sraw
		n := b & 63
		s := int32(c.R[rd])
		if n > 31 {
			c.R[ra] = uint32(s >> 31)
			c.setCA(s < 0)
		} else {
			c.R[ra] = uint32(s >> n)
			c.setCA(s < 0 && uint32(s)<<(32-n) != 0 && n != 0)
		}
		c.rcAt(ra, rc)
	case 824: // srawi
		n := rb
		s := int32(c.R[rd])
		c.R[ra] = uint32(s >> n)
		c.setCA(s < 0 && n != 0 && uint32(s)<<(32-n) != 0)
		c.rcAt(ra, rc)
	case 26: // cntlzw
		c.R[ra] = uint32(bits.LeadingZeros32(c.R[rd]))
		c.rcAt(ra, rc)
	case 28: // and
		c.R[ra] = c.R[rd] & b
		c.rcAt(ra, rc)
	case 60: // andc
		c.R[ra] = c.R[rd] &^ b
		c.rcAt(ra, rc)
	case 124: // nor
		c.R[ra] = ^(c.R[rd] | b)
		c.rcAt(ra, rc)
	case 284: // eqv
		c.R[ra] = ^(c.R[rd] ^ b)
		c.rcAt(ra, rc)
	case 316: // xor
		c.R[ra] = c.R[rd] ^ b
		c.rcAt(ra, rc)
	case 412: // orc
		c.R[ra] = c.R[rd] | ^b
		c.rcAt(ra, rc)
	case 444: // or
		c.R[ra] = c.R[rd] | b
		c.rcAt(ra, rc)
	case 476: // nand
		c.R[ra] = ^(c.R[rd] & b)
		c.rcAt(ra, rc)
	case 922: // extsh
		c.R[ra] = uint32(int32(int16(c.R[rd])))
		c.rcAt(ra, rc)
	case 954: // extsb
		c.R[ra] = uint32(int32(int8(c.R[rd])))
		c.rcAt(ra, rc)
	case 83: // mfmsr
		c.R[rd] = c.MSR
	case 146: // mtmsr
		c.setMSR(c.R[rd])
	case 339: // mfspr
		c.R[rd] = c.mfspr(rb<<5 | ra)
	case 371: // mftb
		c.side++
		n := rb<<5 | ra
		if n == sprTBUr {
			c.R[rd] = uint32(c.TB >> 32)
		} else {
			c.R[rd] = uint32(c.TB)
		}
	case 467: // mtspr
		c.mtspr(rb<<5|ra, c.R[rd])
	case 595: // mfsr
		c.R[rd] = c.SR[ra&15]
	case 659: // mfsrin
		c.R[rd] = c.SR[b>>28]
	case 210: // mtsr
		c.SR[ra&15] = c.R[rd]
		c.gen++
	case 242: // mtsrin
		c.SR[b>>28] = c.R[rd]
		c.gen++
	case 1014: // dcbz: zeroes the 32-byte cache block
		ea := idx() &^ 31
		for i := uint32(0); i < 32; i += 8 {
			if !c.wr64(ea+i, 0) {
				return
			}
		}
	case 978, 1010: // tlbld, tlbli
		if c.SoftTLB {
			c.tlbLoad(b, xo == 978)
		}
		c.gen++
	case 306: // tlbie
		if c.SoftTLB {
			c.tlbInvalidate(b)
		}
		c.gen++
	case 370: // tlbia
		if c.SoftTLB {
			c.tlb = [2][32][2]tlbEntry{}
		}
		c.gen++
	case 54, 86, 246, 278, 470, 982, 598, 854, 566:
		// dcbst dcbf dcbtst dcbt dcbi icbi sync eieio tlbie tlbia tlbld
		// tlbli tlbsync: no caches to keep; the translation caches go
		c.gen++
	case 310, 438: // eciwx, ecowx: external control, not wired
	default:
		c.illegal(cur)
	}
}

func (c *CPU) rcAt(ra uint32, rc bool) {
	if rc {
		c.cr0(c.R[ra])
	}
}

// arith runs the XO-form integer arithmetic (xo without OE).
func (c *CPU) arith(xo, rd, a, b uint32, rc, oe bool) {
	var r uint32
	ov := false
	switch xo {
	case 266: // add
		r = a + b
		ov = (a^b)&0x80000000 == 0 && (a^r)&0x80000000 != 0
	case 10: // addc
		r = a + b
		c.setCA(r < a)
		ov = (a^b)&0x80000000 == 0 && (a^r)&0x80000000 != 0
	case 138: // adde
		s := uint64(a) + uint64(b) + uint64(c.ca())
		r = uint32(s)
		c.setCA(s > 0xFFFFFFFF)
		ov = (a^b)&0x80000000 == 0 && (a^r)&0x80000000 != 0
	case 202: // addze
		s := uint64(a) + uint64(c.ca())
		r = uint32(s)
		c.setCA(s > 0xFFFFFFFF)
		ov = a&0x80000000 == 0 && r&0x80000000 != 0
	case 234: // addme
		s := uint64(a) + uint64(c.ca()) + 0xFFFFFFFF
		r = uint32(s)
		c.setCA(s > 0xFFFFFFFF)
		ov = a&0x80000000 != 0 && r&0x80000000 == 0
	case 40: // subf: b - a
		r = b - a
		ov = (a^b)&0x80000000 != 0 && (b^r)&0x80000000 != 0
	case 8: // subfc
		r = b - a
		c.setCA(b >= a)
		ov = (a^b)&0x80000000 != 0 && (b^r)&0x80000000 != 0
	case 136: // subfe: ~a + b + CA
		s := uint64(^a) + uint64(b) + uint64(c.ca())
		r = uint32(s)
		c.setCA(s > 0xFFFFFFFF)
		ov = (a^b)&0x80000000 != 0 && (b^r)&0x80000000 != 0
	case 200: // subfze
		s := uint64(^a) + uint64(c.ca())
		r = uint32(s)
		c.setCA(s > 0xFFFFFFFF)
		ov = ^a&0x80000000 == 0 && r&0x80000000 != 0
	case 232: // subfme
		s := uint64(^a) + uint64(c.ca()) + 0xFFFFFFFF
		r = uint32(s)
		c.setCA(s > 0xFFFFFFFF)
		ov = ^a&0x80000000 != 0 && r&0x80000000 == 0
	case 104: // neg
		r = -a
		ov = a == 0x80000000
	case 235: // mullw
		p := int64(int32(a)) * int64(int32(b))
		r = uint32(p)
		ov = p != int64(int32(p))
	case 75: // mulhw
		r = uint32(uint64(int64(int32(a))*int64(int32(b))) >> 32)
	case 11: // mulhwu
		r = uint32(uint64(a) * uint64(b) >> 32)
	case 459: // divwu
		if b == 0 {
			r, ov = 0, true
		} else {
			r = a / b
		}
	case 491: // divw
		if b == 0 || a == 0x80000000 && b == 0xFFFFFFFF {
			ov = true
			if int32(a) < 0 && b == 0 {
				r = 0xFFFFFFFF
			}
		} else {
			r = uint32(int32(a) / int32(b))
		}
	}
	c.R[rd] = r
	if oe {
		c.setOV(ov)
	}
	if rc {
		c.cr0(r)
	}
}

func (c *CPU) mfspr(n uint32) uint32 {
	switch n {
	case sprXER:
		return c.XER
	case sprLR:
		return c.LR
	case sprCTR:
		return c.CTR
	case sprDEC:
		c.side++
		return c.DEC
	case sprTBLr:
		c.side++
		return uint32(c.TB)
	case sprTBUr:
		c.side++
		return uint32(c.TB >> 32)
	case sprPVR:
		return c.PVR
	}
	return c.SPR[n&1023]
}

func (c *CPU) mtspr(n, v uint32) {
	switch n {
	case sprXER:
		c.XER = v & 0xE000FF7F
	case sprLR:
		c.LR = v
	case sprCTR:
		c.CTR = v
	case sprDEC:
		if c.DEC&0x80000000 == 0 && v&0x80000000 != 0 {
			c.decPending = true
		}
		c.DEC = v
	case sprTBLw:
		c.TB = c.TB&0xFFFFFFFF00000000 | uint64(v)
	case sprTBUw:
		c.TB = c.TB&0xFFFFFFFF | uint64(v)<<32
	case sprPVR:
	default:
		c.SPR[n&1023] = v
		if n >= 528 && n <= 543 || n == 25 { // BATs, SDR1
			c.gen++
		}
	}
}

// --- floating point ---

// round32 rounds to single precision.
func round32(v float64) float64 { return float64(float32(v)) }

func (c *CPU) fpResult(fd uint32, v float64, single bool, rc bool) {
	if single {
		v = round32(v)
	}
	c.F[fd] = v
	c.fprf(v)
	if rc {
		c.setCR(1, c.FPSCR>>28)
	}
}

// fprf sets FPSCR's result class and condition bits for v.
func (c *CPU) fprf(v float64) {
	var f uint32
	switch {
	case math.IsNaN(v):
		f = 0x11
	case math.IsInf(v, 1):
		f = 0x05
	case math.IsInf(v, -1):
		f = 0x09
	case v == 0:
		if math.Signbit(v) {
			f = 0x12
		} else {
			f = 0x02
		}
	case v < 0:
		f = 0x08
	default:
		f = 0x04
	}
	c.FPSCR = c.FPSCR&^(0x1F<<12) | f<<12
}

func (c *CPU) op59(insn, cur uint32) {
	fd := insn >> 21 & 31
	fa := insn >> 16 & 31
	fb := insn >> 11 & 31
	fc := insn >> 6 & 31
	rc := insn&1 != 0
	a, b, cc := c.F[fa], c.F[fb], c.F[fc]
	switch insn >> 1 & 31 {
	case 18:
		c.fpResult(fd, a/b, true, rc)
	case 20:
		c.fpResult(fd, a-b, true, rc)
	case 21:
		c.fpResult(fd, a+b, true, rc)
	case 22:
		c.fpResult(fd, math.Sqrt(b), true, rc)
	case 24: // fres
		c.fpResult(fd, 1/b, true, rc)
	case 25:
		c.fpResult(fd, a*cc, true, rc)
	case 28:
		c.fpResult(fd, a*cc-b, true, rc)
	case 29:
		c.fpResult(fd, a*cc+b, true, rc)
	case 30:
		c.fpResult(fd, -(a*cc - b), true, rc)
	case 31:
		c.fpResult(fd, -(a*cc + b), true, rc)
	default:
		c.illegal(cur)
	}
}

func (c *CPU) op63(insn, cur uint32) {
	fd := insn >> 21 & 31
	fa := insn >> 16 & 31
	fb := insn >> 11 & 31
	fc := insn >> 6 & 31
	rc := insn&1 != 0
	a, b, cc := c.F[fa], c.F[fb], c.F[fc]
	switch insn >> 1 & 31 {
	case 18:
		c.fpResult(fd, a/b, false, rc)
		return
	case 20:
		c.fpResult(fd, a-b, false, rc)
		return
	case 21:
		c.fpResult(fd, a+b, false, rc)
		return
	case 22:
		c.fpResult(fd, math.Sqrt(b), false, rc)
		return
	case 23: // fsel
		if a >= 0 {
			c.F[fd] = cc
		} else {
			c.F[fd] = b
		}
		if rc {
			c.setCR(1, c.FPSCR>>28)
		}
		return
	case 25:
		c.fpResult(fd, a*cc, false, rc)
		return
	case 26: // frsqrte
		c.fpResult(fd, 1/math.Sqrt(b), false, rc)
		return
	case 28:
		c.fpResult(fd, a*cc-b, false, rc)
		return
	case 29:
		c.fpResult(fd, a*cc+b, false, rc)
		return
	case 30:
		c.fpResult(fd, -(a*cc - b), false, rc)
		return
	case 31:
		c.fpResult(fd, -(a*cc + b), false, rc)
		return
	}
	switch insn >> 1 & 1023 {
	case 0, 32: // fcmpu, fcmpo
		var f uint32
		switch {
		case math.IsNaN(a) || math.IsNaN(b):
			f = 1
		case a < b:
			f = 8
		case a > b:
			f = 4
		default:
			f = 2
		}
		c.setCR(fd>>2, f)
		c.FPSCR = c.FPSCR&^(0xF<<12) | f<<12
	case 12: // frsp
		c.fpResult(fd, b, true, rc)
	case 14, 15: // fctiw, fctiwz
		mode := c.FPSCR & 3
		if insn>>1&1023 == 15 {
			mode = 1
		}
		var v float64
		switch mode {
		case 0:
			v = math.RoundToEven(b)
		case 1:
			v = math.Trunc(b)
		case 2:
			v = math.Ceil(b)
		default:
			v = math.Floor(b)
		}
		var i uint32
		switch {
		case math.IsNaN(v) || v < -2147483648:
			i = 0x80000000
		case v > 2147483647:
			i = 0x7FFFFFFF
		default:
			i = uint32(int32(v))
		}
		c.F[fd] = math.Float64frombits(0xFFF8000000000000 | uint64(i))
		if rc {
			c.setCR(1, c.FPSCR>>28)
		}
	case 40: // fneg
		c.F[fd] = math.Float64frombits(math.Float64bits(b) ^ 1<<63)
		c.fpRc(rc)
	case 72: // fmr
		c.F[fd] = b
		c.fpRc(rc)
	case 136: // fnabs
		c.F[fd] = math.Float64frombits(math.Float64bits(b) | 1<<63)
		c.fpRc(rc)
	case 264: // fabs
		c.F[fd] = math.Float64frombits(math.Float64bits(b) &^ (1 << 63))
		c.fpRc(rc)
	case 38: // mtfsb1
		c.FPSCR |= 0x80000000 >> fd
		c.fpRc(rc)
	case 70: // mtfsb0
		c.FPSCR &^= 0x80000000 >> fd
		c.fpRc(rc)
	case 64: // mcrfs
		sh := (7 - fa>>2) * 4
		c.setCR(fd>>2, c.FPSCR>>sh&0xF)
		c.FPSCR &^= (0xF << sh) & 0x9FF80700
	case 134: // mtfsfi
		sh := (7 - fd>>2) * 4
		c.FPSCR = c.FPSCR&^(0xF<<sh) | (insn>>12&0xF)<<sh
		c.fpRc(rc)
	case 583: // mffs
		c.F[fd] = math.Float64frombits(0xFFF8000000000000 | uint64(c.FPSCR))
		c.fpRc(rc)
	case 711: // mtfsf
		fm := insn >> 17 & 0xFF
		v := uint32(math.Float64bits(b))
		var m uint32
		for i := uint32(0); i < 8; i++ {
			if fm&(0x80>>i) != 0 {
				m |= 0xF0000000 >> (i * 4)
			}
		}
		c.FPSCR = c.FPSCR&^m | v&m
		c.fpRc(rc)
	default:
		c.illegal(cur)
	}
}

func (c *CPU) fpRc(rc bool) {
	if rc {
		c.setCR(1, c.FPSCR>>28)
	}
}
