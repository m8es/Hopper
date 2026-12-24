// Package mb86235 is Fujitsu's MB86235 "TGPx4" geometry processor, as on
// Sega's Model 2C boards: a DSP with 64-bit instructions, an ALU and a
// multiplier working alongside one or two data transfers, two 1K-word
// internal RAMs (the A and B buses), an external bus, and FIFOs to and
// from the host. Written from the behaviour documented by MAME's
// interpreter (BSD-3-Clause; Angelo Salese, ElSemi, Matthew Daniels),
// as facts: this is our own code.
package mb86235

import (
	"math"
)

// Bus is the external bus (24-bit word addresses).
type Bus interface {
	Read32(a uint32) uint32
	Write32(a uint32, v uint32)
}

// FIFOs are the host's FIFOs: in (to the DSP) and out (from it).
type FIFOs interface {
	Pop() uint32 // only called when InEmpty is false
	Push(v uint32)
	InEmpty() bool
	InFull() bool
	OutEmpty() bool
	OutFull() bool
	ClearIn()
	ClearOut()
}

// Status bits.
const (
	stAD  = 1 << 0
	stAU  = 1 << 1
	stAV  = 1 << 2
	stAZ  = 1 << 3
	stAN  = 1 << 4
	stZC  = 1 << 8
	stIL  = 1 << 9
	stNR  = 1 << 10
	stZD  = 1 << 11
	stRP  = 1 << 14
	stLP  = 1 << 15
	stMD  = 1 << 16
	stMU  = 1 << 17
	stMV  = 1 << 18
	stMZ  = 1 << 19
	stMN  = 1 << 20
	stOFF = 1 << 24
	stOFE = 1 << 25
	stIFF = 1 << 26
	stIFE = 1 << 27
	stF0  = 1 << 28
	stF1  = 1 << 29
	stF2  = 1 << 30
)

// CPU is the processor.
type CPU struct {
	Prog [4096]uint64 // program memory
	A, B [1024]uint32 // internal RAMs

	PC, ppc        uint32
	delayPC        uint32
	delay          bool
	AA, AB, MA, MB [8]uint32
	AR             [8]uint32
	SP, EB, EO     uint32
	RPC, LPC       uint32
	PRP, PWP       uint32
	PR             [24]uint32
	Mod, ST        uint32
	PDR, DDR       uint32
	pcs            [4]uint32
	pcp            uint32
	Halted         bool
	Stalled        bool // waiting on an empty input FIFO
	Cycles         uint64
	Bad            int
	BadAt          uint32
	bus            Bus
	fifo           FIFOs
}

// New makes a processor; it starts halted, at address 0.
func New(bus Bus, f FIFOs) *CPU {
	return &CPU{bus: bus, fifo: f, Halted: true}
}

// Reset restarts at address 0.
func (c *CPU) Reset() {
	c.PC, c.ppc, c.delayPC, c.delay = 0, 0, 0, false
	c.Stalled = false
}

func f2u(f float32) uint32 { return math.Float32bits(f) }
func u2f(u uint32) float32 { return math.Float32frombits(u) }

// Run runs up to n instructions; it stops early when halted or waiting on
// the input FIFO. It reports how many ran.
func (c *CPU) Run(n int) int {
	i := 0
	for ; i < n && !c.Halted; i++ {
		op := c.Prog[c.PC&0xFFF]
		if c.popsFIFO(op) && c.fifo.InEmpty() {
			c.Stalled = true
			return i
		}
		c.Stalled = false
		c.ppc = c.PC
		if c.delay {
			c.PC = c.delayPC
			c.delay = false
		} else if c.ST&stRP != 0 { // a repeated instruction stays put
			c.RPC--
			if c.RPC == 1 {
				c.ST &^= stRP
			}
		} else {
			c.PC++
		}
		c.PC &= 0xFFF
		c.exec(op)
		c.Cycles++
	}
	return i
}

// popsFIFO is whether op reads the input FIFO (transfer source FI).
func (c *CPU) popsFIFO(op uint64) bool {
	const fi = 0x31
	switch op >> 61 & 7 {
	case 1:
		if op>>26&1 != 0 {
			return op>>25&1 == 0 && op>>12&0x7F == fi
		}
		return op>>19&0x7F == fi
	case 5:
		if op>>38&1 != 0 {
			return op>>37&1 == 0 && op>>24&0x7F == fi
		}
		return op>>31&0x7F == fi
	case 2, 6:
		return op>>22&0x1F == 0x04 && (op&0xFFFF)>>6&0x3F == fi
	}
	return false
}

func (c *CPU) exec(op uint64) {
	switch op >> 61 & 7 {
	case 0:
		c.alu2Trans2(op)
	case 1:
		c.alu2Trans1(op)
	case 4:
		c.alu1Trans2(op)
	case 5:
		c.alu1Trans1(op)
	case 2, 6:
		c.control(op)
	case 7:
		c.trans3(op)
	default:
		c.bad()
	}
}

func (c *CPU) bad() {
	c.Bad++
	c.BadAt = c.ppc
}

// --- addressing ---

func (c *CPU) ea(mode uint32, rx, ry uint32, disp uint32, bbus bool) uint32 {
	ar := &c.AR
	step := func(r uint32, d uint32) { ar[r] = (ar[r] + d) & 0x3FFF }
	bitrev := func(r uint32) uint32 { // a circular buffer's size from the mode register
		sh := c.Mod >> 12 & 7
		if bbus {
			sh = c.Mod >> 8 & 7
		}
		return ar[r] & (0x1FF >> (7 - sh))
	}
	switch mode {
	case 0:
		return ar[rx]
	case 1:
		v := ar[rx]
		step(rx, 1)
		return v
	case 2:
		v := ar[rx]
		step(rx, 0xFFFFFFFF)
		return v
	case 3:
		v := ar[rx]
		step(rx, disp)
		return v
	case 4:
		return ar[rx] + ar[ry]
	case 5:
		v := ar[ry]
		step(ry, 1)
		return ar[rx] + v
	case 6:
		v := ar[ry]
		step(ry, 0xFFFFFFFF)
		return ar[rx] + v
	case 7:
		v := ar[ry]
		step(ry, disp)
		return ar[rx] + v
	case 8:
		if bbus {
			return ar[rx] + ar[ry]&0x7F
		}
		return ar[rx] + ar[ry]>>7
	case 9:
		if bbus {
			return ar[rx] + ar[ry]>>7
		}
		return ar[rx] + ar[ry]&0x7F
	case 10:
		return ar[rx] + disp
	case 11:
		return ar[rx] + ar[ry] + disp
	case 13:
		v := bitrev(ry)
		step(ry, 1)
		return ar[rx] + v
	case 14:
		v := bitrev(ry)
		step(ry, 0xFFFFFFFF)
		return ar[rx] + v
	case 15:
		v := bitrev(ry)
		step(ry, disp)
		return ar[rx] + v
	}
	c.bad()
	return 0
}

func (c *CPU) readA(a uint32) uint32 {
	if a&0x3FFF >= 0x400 {
		return c.bus.Read32(a&0x3FFF + c.EB&0xFFC000)
	}
	return c.A[a&0x3FF]
}

func (c *CPU) writeA(a, v uint32) {
	if a&0x3FFF >= 0x400 {
		c.bus.Write32(a&0x3FFF+c.EB&0xFFC000, v)
		return
	}
	c.A[a&0x3FF] = v
}

func (c *CPU) readB(a uint32) uint32 { return c.B[a&0x3FF] }
func (c *CPU) writeB(a, v uint32)    { c.B[a&0x3FF] = v }
func (c *CPU) readBus(a uint32, b bool) uint32 {
	if b {
		return c.readB(a)
	}
	return c.readA(a)
}
func (c *CPU) writeBus(a, v uint32, b bool) {
	if b {
		c.writeB(a, v)
	} else {
		c.writeA(a, v)
	}
}

// --- the ALU and multiplier ---

func (c *CPU) flagsD(v uint32) {
	c.ST &^= stAN | stAZ
	if v&0x80000000 != 0 {
		c.ST |= stAN
	}
	if v == 0 {
		c.ST |= stAZ
	}
}

func (c *CPU) flagsF(f float32) {
	c.ST &^= stAN | stAZ
	if f < 0 {
		c.ST |= stAN
	}
	if f == 0 {
		c.ST |= stAZ
	}
}

func (c *CPU) flagsI(v int32) {
	c.ST &^= stAN | stAZ
	if v < 0 {
		c.ST |= stAN
	}
	if v == 0 {
		c.ST |= stAZ
	}
}

func (c *CPU) prx(which uint32) uint32 {
	v := c.PR[c.PRP]
	switch which & 7 {
	case 1:
		c.PRP++
		if c.PRP >= 24 {
			c.PRP = 0
		}
	case 2:
		if c.PRP == 0 {
			c.PRP = 24
		}
		c.PRP--
	case 3:
		c.PRP = 0
	}
	return v
}

var constF = [8]float32{-1, 0, 0.5, 1, 1.5, 2, 3, 5}

func constI(w uint32) uint32 {
	switch w & 7 {
	case 1:
		return 1
	case 2:
		return 0xFFFFFFFF
	}
	return 0
}

func (c *CPU) aluReg(w uint32, float bool) uint32 {
	switch w >> 3 {
	case 0:
		return c.AA[w&7]
	case 1:
		return c.AB[w&7]
	case 2:
		return c.prx(w)
	}
	if float {
		return f2u(constF[w&7])
	}
	return constI(w)
}

func (c *CPU) mulReg(w uint32, float bool) uint32 {
	switch w >> 3 {
	case 0:
		return c.MA[w&7]
	case 1:
		return c.MB[w&7]
	case 2:
		return c.prx(w)
	}
	if float {
		return f2u(constF[w&7])
	}
	return constI(w)
}

// setResult writes an ALU or multiplier result: MA, MB, AA or AB.
func (c *CPU) setResult(w, v uint32) {
	switch w >> 3 & 3 {
	case 0:
		c.MA[w&7] = v
	case 1:
		c.MB[w&7] = v
	case 2:
		c.AA[w&7] = v
	case 3:
		c.AB[w&7] = v
	}
}

func (c *CPU) aluOp(op, s1, s2, imm, dst uint32) {
	switch op {
	case 0x00, 0x01, 0x02, 0x03: // FADD, FADDZ, FSUB, FSUBZ
		f1, f2 := u2f(s1), u2f(s2)
		var d float32
		if op&2 != 0 {
			d = f2 - f1
		} else {
			d = f1 + f2
		}
		if op&1 != 0 {
			c.ST &^= stZC
			if d < 0 {
				c.ST |= stZC
				d = 0
			}
		}
		c.flagsF(d)
		c.setResult(dst, f2u(d))
	case 0x04: // FCMP
		c.flagsF(u2f(s2) - u2f(s1))
	case 0x06: // FABC
		c.flagsF(abs32(u2f(s2)) - abs32(u2f(s1)))
	case 0x05: // FABS
		d := abs32(u2f(s1))
		c.flagsF(d)
		c.setResult(dst, f2u(d))
	case 0x07: // NOP
	case 0x08, 0x09: // FEA, FES: add to or take from the exponent
		e := s1 >> 23 & 0xFF
		if op&1 != 0 {
			e -= imm
		} else {
			e += imm
		}
		v := s1&^0x7F800000 | (e&0xFF)<<23
		c.flagsD(v)
		c.setResult(dst, v)
	case 0x0A: // FRCP
		f := u2f(s1)
		c.ST &^= stZD
		if f == 0 {
			c.ST |= stZD
		}
		f = 1 / f
		c.flagsF(f)
		c.setResult(dst, f2u(f))
	case 0x0B: // FRSQ
		f := u2f(s1)
		c.ST &^= stNR
		if f <= 0 {
			c.ST |= stNR
		}
		f = float32(1 / math.Sqrt(float64(f)))
		c.flagsF(f)
		c.setResult(dst, f2u(f))
	case 0x0C: // FLOG (base 2)
		f := u2f(s1)
		c.ST &^= stIL
		if f <= 0 {
			c.ST |= stIL
		}
		f = float32(math.Log2(float64(f)))
		c.flagsF(f)
		c.setResult(dst, f2u(f))
	case 0x0D: // CIF
		f := float32(int32(s1))
		c.flagsF(f)
		c.setResult(dst, f2u(f))
	case 0x0E: // CFI
		v := f2i(u2f(s1))
		c.flagsI(v)
		c.setResult(dst, uint32(v))
	case 0x0F: // CFIB: to a byte, clamped
		f := u2f(s1)
		var r uint32
		if f < 0 {
			c.ST |= stAU
		} else if f >= 4294967296 {
			r = 0xFFFFFFFF
		} else {
			r = uint32(f)
		}
		c.ST &^= stAZ
		if r == 0 {
			c.ST |= stAZ
		}
		if r > 0xFF {
			c.ST |= stAV
			r = 0xFF
		}
		c.setResult(dst, r)
	case 0x10, 0x11, 0x12, 0x13: // ADD, ADDZ, SUB, SUBZ
		v1, v2 := int32(s1), int32(s2)
		var r int32
		if op&2 != 0 {
			r = v2 - v1
		} else {
			r = v1 + v2
		}
		if op&1 != 0 {
			c.ST &^= stZC
			if r < 0 {
				c.ST |= stZC
				r = 0
			}
		}
		c.flagsI(r)
		c.setResult(dst, uint32(r))
	case 0x14: // CMP
		c.flagsI(int32(s2) - int32(s1))
	case 0x15: // ABS (Top Skater takes the size of a difference of angles)
		v := int32(s1)
		if v < 0 {
			v = -v
		}
		c.flagsI(v)
		c.setResult(dst, uint32(v))
	case 0x16, 0x17: // ATR, ATRZ
		if op&1 != 0 {
			c.ST &^= stZC
			if s1&0x80000000 != 0 {
				c.ST |= stZC
				s1 = 0
			}
		}
		c.setResult(dst, s1)
	case 0x18:
		c.logic(s1&s2, dst)
	case 0x19:
		c.logic(s1|s2, dst)
	case 0x1A:
		c.logic(s1^s2, dst)
	case 0x1B:
		c.logic(^s1, dst)
	case 0x1C: // LSR
		c.logic(s1>>imm, dst)
	case 0x1D: // LSL
		c.logic(s1<<imm, dst)
	case 0x1E: // ASR
		r := int32(s1) >> imm
		c.flagsI(r)
		c.setResult(dst, uint32(r))
	case 0x1F: // ASL
		r := int32(s1) << imm
		c.flagsI(r)
		c.setResult(dst, uint32(r))
	}
}

func (c *CPU) logic(v, dst uint32) {
	c.flagsD(v)
	c.setResult(dst, v)
}

func abs32(f float32) float32 { return float32(math.Abs(float64(f))) }

func f2i(f float32) int32 {
	switch {
	case f != f:
		return math.MinInt32
	case f >= 2147483648:
		return math.MaxInt32
	case f < -2147483648:
		return math.MinInt32
	}
	return int32(f)
}

func (c *CPU) mulOp(float bool, s1, s2, dst uint32) {
	if float {
		r := u2f(s1) * u2f(s2)
		c.ST &^= stMN | stMZ | stMD
		if r < 0 {
			c.ST |= stMN
		}
		if r == 0 {
			c.ST |= stMZ
		}
		if math.IsInf(float64(r), 0) {
			c.ST |= stMV
		}
		if abs32(r) < 1.17549435e-38 {
			c.ST |= stMU
		}
		if r != r {
			c.ST |= stMD
		}
		c.setResult(dst, f2u(r))
		return
	}
	r := int32(s1) * int32(s2)
	c.ST &^= stMN | stMZ
	if r < 0 {
		c.ST |= stMN
	}
	if r == 0 {
		c.ST |= stMZ
	}
	c.setResult(dst, uint32(r))
}

// secondSrc is whether an ALU op reads its second operand.
func secondSrc(op uint32) bool {
	switch {
	case op&0x1C == 0x1C, op&0x1E == 0x16, op&0x0F == 0x05, op&0x18 == 0x08:
		return false
	}
	return true
}

func (c *CPU) alu1(op uint64) {
	aop := uint32(op>>56) & 0x1F
	i1, i2, o := uint32(op>>52)&0xF, uint32(op>>47)&0x1F, uint32(op>>42)&0x1F
	if op>>41&1 != 0 { // the ALU
		s1 := c.aluReg(i1, false)
		var s2 uint32
		if secondSrc(aop) {
			s2 = c.aluReg(i2, aop&0x10 == 0)
		}
		c.aluOp(aop, s1, s2, i2, o)
		return
	}
	fm := aop != 0 // the multiplier
	s1 := c.mulReg(i1, false)
	s2 := c.mulReg(i2, fm)
	c.mulOp(fm, s1, s2, o)
}

func (c *CPU) alu2(op uint64) {
	aop := uint32(op>>56) & 0x1F
	i1, i2, o := uint32(op>>52)&0xF, uint32(op>>47)&0x1F, uint32(op>>42)&0x1F
	s1 := c.aluReg(i1, false)
	var s2 uint32
	if secondSrc(aop) {
		s2 = c.aluReg(i2, aop&0x10 == 0)
	}
	fm := op>>41&1 != 0
	m1 := c.mulReg(uint32(op>>37)&0xF, false)
	m2 := c.mulReg(uint32(op>>32)&0x1F, fm)
	c.aluOp(aop, s1, s2, i2, o)
	c.mulOp(fm, m1, m2, uint32(op>>27)&0x1F)
}

// --- transfers ---

func (c *CPU) getReg(w uint32) uint32 {
	switch w >> 3 {
	case 0:
		return c.MA[w&7]
	case 1:
		return c.AA[w&7]
	case 2:
		switch w & 7 {
		case 0:
			return c.EB
		case 1:
			return c.EB >> 14
		case 2:
			return c.EB & 0x3FFF
		case 3:
			return c.EO
		case 4:
			return c.SP
		case 5:
			return c.ST
		case 6:
			return c.Mod
		case 7:
			return c.LPC
		}
	case 3:
		return c.AR[w&7]
	case 4:
		return c.MB[w&7]
	case 5:
		return c.AB[w&7]
	case 6:
		switch w & 7 {
		case 0:
			return c.PR[c.PRP]
		case 1: // FI
			return c.fifo.Pop()
		case 4:
			return c.PDR
		case 5:
			return c.DDR
		case 6:
			return c.PRP
		case 7:
			return c.PWP
		}
	}
	c.bad()
	return 0
}

func (c *CPU) setReg(w, v uint32) {
	switch w >> 3 {
	case 0:
		c.MA[w&7] = v
	case 1:
		c.AA[w&7] = v
	case 2:
		switch w & 7 {
		case 0:
			c.EB = v
		case 1:
			c.EB = c.EB&0x3FFF | v<<14
		case 2:
			c.EB = c.EB&0xFFC000 | v<<14
		case 3:
			c.EO = v
		case 4:
			c.SP = v
		case 5:
			c.ST = v
		case 6:
			c.Mod = v
		case 7:
			c.LPC = v
		}
	case 3:
		c.AR[w&7] = v & 0x3FFF
	case 4:
		c.MB[w&7] = v
	case 5:
		c.AB[w&7] = v
	case 6:
		switch w & 7 {
		case 0:
			c.PR[c.PWP] = v
			c.PWP++
			if c.PWP >= 24 {
				c.PWP = 0
			}
		case 2, 3: // FO
			c.fifo.Push(v)
		case 4:
			c.PDR = v
		case 5:
			c.DDR = v
		case 6:
			c.PRP = v % 24
		case 7:
			c.PWP = v % 24
		default:
			c.bad()
		}
	default:
		c.bad()
	}
}

func sext6(v uint32) uint32 {
	v &= 0x3F
	if v&0x20 != 0 {
		v -= 0x40
	}
	return v
}

// double transfer, type 1 (with both ALU and multiplier)
func (c *CPU) alu2Trans2(op uint64) {
	sd := uint32(op>>25) & 3
	mode := uint32(op) & 0xF
	var a, b uint32
	switch sd {
	case 0, 1:
		a = c.getReg(uint32(op>>20) & 0x1F)
		b = c.getReg(uint32(op>>10)&0xF | 0x20)
	case 2:
		a = c.readA(c.ea(mode, uint32(op>>17)&7, uint32(op>>14)&7, 0, false))
		b = c.readB(c.ea(mode, uint32(op>>7)&7, uint32(op>>4)&7, 0, true))
	default:
		c.bad()
	}
	c.alu2(op)
	switch sd {
	case 0, 2:
		c.setReg(uint32(op>>20)&0x1F, a)
		c.setReg(uint32(op>>10)&0xF|0x20, b)
	case 1:
		c.writeA(c.ea(mode, uint32(op>>17)&7, uint32(op>>14)&7, 0, false), a)
		c.writeB(c.ea(mode, uint32(op>>7)&7, uint32(op>>4)&7, 0, true), b)
	}
}

// transfer, type 1 (with both ALU and multiplier)
func (c *CPU) alu2Trans1(op uint64) {
	mode := uint32(op) & 0xF
	ry := uint32(op>>4) & 7
	disp := uint32(op>>7) & 0x1F
	if op>>26&1 != 0 { // the external bus
		if op>>25&1 != 0 { // external to internal
			v := c.bus.Read32(c.EB + c.EO)
			c.alu2(op)
			dr := uint32(op>>12) & 0x7F
			if dr&0x40 != 0 {
				bb := dr&0x20 != 0
				c.writeBus(c.ea(mode, dr&7, ry, disp, bb)&0x3FF, v, bb)
			} else {
				c.setReg(dr, v)
			}
		} else {
			sr := uint32(op>>12) & 0x7F
			var v uint32
			if sr&0x40 != 0 {
				bb := sr&0x20 != 0
				v = c.readBus(c.ea(mode, sr&7, ry, disp, bb)&0x3FF, bb)
			} else {
				v = c.getReg(sr)
			}
			c.alu2(op)
			c.bus.Write32(c.EB+c.EO, v)
		}
		c.EO += sext6(uint32(op >> 19))
		return
	}
	sr := uint32(op>>19) & 0x7F
	var v uint32
	switch {
	case sr == 0x58:
		v = uint32(op) & 0xFFF
	case sr&0x40 != 0:
		bb := sr&0x20 != 0
		v = c.readBus(c.ea(mode, sr&7, ry, disp, bb), bb)
	default:
		v = c.getReg(sr)
	}
	c.alu2(op)
	dr := uint32(op>>12) & 0x7F
	if dr&0x40 != 0 {
		bb := dr&0x20 != 0
		c.writeBus(c.ea(mode, dr&7, ry, disp, bb), v, bb)
	} else {
		c.setReg(dr, v)
	}
}

// double transfer, type 2 (ALU or multiplier)
func (c *CPU) alu1Trans2(op uint64) {
	sda, sdb := uint32(op>>38)&3, uint32(op>>18)&3
	amode := uint32(op>>20) & 0xF
	bmode := uint32(op) & 0xF
	var a, b uint32
	switch sda {
	case 0, 1:
		a = c.getReg(uint32(op>>33) & 0x1F)
	case 2:
		a = c.readA(c.ea(amode, uint32(op>>30)&7, uint32(op>>27)&7, uint32(op>>24)&7, false))
	default:
		c.bad()
	}
	switch sdb {
	case 0, 1:
		b = c.getReg(uint32(op>>13)&0x1F | 0x20)
	case 2:
		b = c.readB(c.ea(bmode, uint32(op>>10)&7, uint32(op>>7)&7, uint32(op>>4)&7, true))
	default:
		c.bad()
	}
	c.alu1(op)
	switch sda {
	case 0, 2:
		c.setReg(uint32(op>>28)&0x1F, a)
	case 1:
		c.writeA(c.ea(amode, uint32(op>>30)&7, uint32(op>>27)&7, uint32(op>>24)&7, false), a)
	}
	switch sdb {
	case 0, 2:
		c.setReg(uint32(op>>8)&0x1F|0x20, b)
	case 1:
		c.writeB(c.ea(bmode, uint32(op>>10)&7, uint32(op>>7)&7, uint32(op>>4)&7, true), b)
	}
}

// transfer, type 2 (ALU or multiplier)
func (c *CPU) alu1Trans1(op uint64) {
	mode := uint32(op) & 0xF
	ry := uint32(op>>4) & 7
	disp := uint32(op>>7) & 0x3FFF
	if op>>38&1 != 0 { // the external bus
		if op>>37&1 != 0 {
			v := c.bus.Read32(c.EB + c.EO)
			c.alu1(op)
			dr := uint32(op>>24) & 0x7F
			if dr&0x40 != 0 {
				bb := dr&0x20 != 0
				c.writeBus(c.ea(mode, dr&7, ry, disp, bb)&0x3FF, v, bb)
			} else {
				c.setReg(dr, v)
			}
		} else {
			sr := uint32(op>>24) & 0x7F
			var v uint32
			switch {
			case sr == 0x58:
				v = uint32(op) & 0xFFFFFF
			case sr&0x40 != 0:
				bb := sr&0x20 != 0
				v = c.readBus(c.ea(mode, sr&7, ry, disp, bb)&0x3FF, bb)
			default:
				v = c.getReg(sr)
			}
			c.alu1(op)
			c.bus.Write32(c.EB+c.EO, v)
		}
		c.EO += sext6(uint32(op >> 31))
		return
	}
	sr := uint32(op>>31) & 0x7F
	var v uint32
	switch {
	case sr == 0x58:
		v = uint32(op) & 0xFFFFFF
	case sr&0x40 != 0:
		bb := sr&0x20 != 0
		v = c.readBus(c.ea(mode, sr&7, ry, disp, bb), bb)
	default:
		v = c.getReg(sr)
	}
	c.alu1(op)
	dr := uint32(op>>24) & 0x7F
	if dr&0x40 != 0 {
		bb := dr&0x20 != 0
		c.writeBus(c.ea(mode, dr&7, ry, disp, bb), v, bb)
	} else {
		c.setReg(dr, v)
	}
}

// transfer, type 3: an immediate
func (c *CPU) trans3(op uint64) {
	dr := uint32(op>>19) & 0x7F
	imm := uint32(op >> 27)
	if dr&0x40 != 0 {
		bb := dr&0x20 != 0
		c.writeBus(c.ea(uint32(op)&0xF, dr&7, uint32(op>>4)&7, uint32(op>>7)&0xFFF, bb), imm, bb)
		return
	}
	c.setReg(dr, imm)
}

// --- control ---

func (c *CPU) push(v uint32) {
	c.pcs[c.pcp&3] = v
	c.pcp = (c.pcp + 1) & 3
}

func (c *CPU) pop() uint32 {
	c.pcp = (c.pcp - 1) & 3
	return c.pcs[c.pcp]
}

func (c *CPU) target(op uint64) uint32 {
	var a uint32
	r := uint32(op>>6) & 7
	switch op >> 13 & 7 {
	case 0:
		a = uint32(op) & 0xFFF
	case 1:
		a = c.AR[r]
	case 2:
		if op>>11&1 != 0 {
			a = c.AB[r]
		} else {
			a = c.AA[r]
		}
	case 3:
		if op>>11&1 != 0 {
			a = c.MB[r]
		} else {
			a = c.MA[r]
		}
	case 4:
		a = c.readA(uint32(op) & 0x3FF)
	case 5:
		a = c.readB(uint32(op) & 0x3FF)
	case 6:
		a = c.readA(c.AR[r])
	case 7:
		a = c.readB(c.AR[r])
	}
	if op>>12&1 != 0 { // relative
		return (c.PC + a) & 0xFFF
	}
	return a & 0xFFF
}

func (c *CPU) cond(w uint32) bool {
	table := [19]uint32{stMN, stMZ, stMV, stMU, stZD, stNR, stIL, stZC, stAN, stAZ,
		stAV, stAU, stMD, stAD, 0, 0, stF0, stF1, stF2}
	if w < 19 {
		return c.ST&table[w] != 0
	}
	switch w {
	case 20:
		return c.fifo.InFull()
	case 21:
		return c.fifo.InEmpty()
	case 22:
		return c.fifo.OutFull()
	case 23:
		return c.fifo.OutEmpty()
	}
	return false
}

func (c *CPU) jump(a uint32) {
	c.delay = true
	c.delayPC = a
}

func (c *CPU) control(op uint64) {
	cop := uint32(op>>22) & 0x1F
	ef1 := uint32(op>>16) & 0x3F
	ef2 := uint32(op) & 0xFFFF
	switch cop {
	case 0x00: // NOP
	case 0x01: // REP
		if ef1 == 0x3F {
			c.RPC = c.AR[ef2>>13&7]
		} else {
			c.RPC = ef2
		}
		c.ST |= stRP
	case 0x02: // SETL
		if ef1 == 0x3F {
			c.LPC = c.AR[ef2>>13&7]
		} else {
			c.LPC = ef2
		}
		c.ST |= stLP
	case 0x03: // CLRF
		if ef1&1 != 0 {
			c.fifo.ClearIn()
		}
		if ef1&2 != 0 {
			c.fifo.ClearOut()
		}
	case 0x04: // PUSH
		c.SP = (c.SP - 1) & 0x3FF
		c.B[c.SP] = c.getReg(ef2 >> 6 & 0x3F)
	case 0x05: // POP: after the ALU, below
	case 0x08:
		c.Mod = ef2
	case 0x09:
		c.Mod = c.Mod&^0x7000 | ef2
	case 0x0A:
		c.Mod = c.Mod&^0x0E00 | ef2
	case 0x0B:
		c.Mod = c.Mod&^0x0080 | ef2
	case 0x0C:
		c.Mod = c.Mod&^0x0010 | ef2
	case 0x0D:
		c.Mod = c.Mod&^0x0007 | ef2
	case 0x10: // DBcc
		if c.cond(ef1) {
			c.jump(c.target(op))
		}
	case 0x11: // DBNcc
		if !c.cond(ef1) {
			c.jump(c.target(op))
		}
	case 0x12: // DJMP
		c.jump(c.target(op))
	case 0x13: // DBLP
		if c.ST&stLP != 0 {
			c.jump((c.PC + uint32(op)&0xFFF) & 0xFFF)
		}
		c.LPC--
		if c.LPC == 1 {
			c.ST &^= stLP
		}
	case 0x14, 0x15: // DBBC, DBBS
		set := c.AR[op>>13&7]&(1<<(op>>16&0xF)) != 0
		if set == (cop == 0x15) {
			c.jump((c.PC + uint32(op)&0xFFF) & 0xFFF)
		}
	case 0x18: // DCcc
		if c.cond(ef1) {
			c.jump(c.target(op))
			c.push(c.PC + 1)
		}
	case 0x19: // DCNcc
		if !c.cond(ef1) {
			c.jump(c.target(op))
			c.push(c.PC + 1)
		}
	case 0x1A: // DCALL
		c.jump(c.target(op))
		c.push(c.PC + 1)
	case 0x1B: // DRET
		c.jump(c.pop())
	default:
		c.bad()
	}
	if op>>63 != 0 {
		c.alu1(op)
	} else {
		c.alu2(op)
	}
	if cop == 0x05 {
		c.setReg(ef2>>6&0x3F, c.B[c.SP&0x3FF])
		c.SP = (c.SP + 1) & 0x3FF
	}
}
