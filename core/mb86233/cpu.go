// Package mb86233 runs Fujitsu's MB86233 and MB86234, the "TGP" floating
// point processors of Sega's Model 1, Model 2 and Model 2A boards. The
// instruction set follows the published reverse engineering (MAME's
// description, as facts); only floating point mode is known and used.
package mb86233

import "math"

// Bus is what lies outside the chip.
type Bus interface {
	// ReadIO and WriteIO are the external data bus (16-bit addresses).
	ReadIO(a uint16) uint32
	WriteIO(a uint16, v uint32)
	// ReadRF and WriteRF are the 16 register-file ports (the FIFOs and the
	// bank register on Sega's boards); ReadRF's ok is false when there is
	// nothing to read yet: the instruction is then tried again.
	ReadRF(n uint32) (v uint32, ok bool)
	WriteRF(n uint32, v uint32)
	// Full stops the processor until what it wrote has been taken.
	Full() bool
}

// flags in ST
const (
	stZero = 1 << 1
	stNeg  = 1 << 3
)

// CPU is the processor.
type CPU struct {
	Prog [0x1000]uint32
	RAM  [0x400]uint32 // 000-0FF and 200-3FF

	PC, SP     uint16
	A, B, D, P uint32
	ST         uint32
	B0, B1     uint16
	X0, X1     uint16
	I0, I1     uint16
	C0, C1     uint8
	SFT, VSM   uint8
	RPC        uint8
	Mask, M    uint16
	PCS        [4]uint16
	Rep        uint8   // times the next instruction still runs
	GPIO       [4]bool // the condition pins

	Halted  bool
	Stalled bool // waiting for the input FIFO
	Cycles  uint64
	Bad     int
	BadAt   uint16

	bus Bus
	pp  uint16 // this instruction's address
}

// New makes a processor on bus; it starts halted.
func New(bus Bus) *CPU {
	c := &CPU{bus: bus, Halted: true}
	c.Reset()
	return c
}

// Reset puts the registers in their first state; the memories stay.
func (c *CPU) Reset() {
	c.PC, c.SP = 0, 0
	c.A, c.B, c.D, c.P = 0, 0, 0, 0
	c.ST = stZero
	c.B0, c.B1, c.X0, c.X1, c.I0, c.I1 = 0, 0, 0, 0, 0, 0
	c.C0, c.C1, c.Rep, c.RPC, c.M = 1, 1, 1, 1, 1
	c.SFT, c.VSM, c.Mask = 0, 0, 0
	c.PCS = [4]uint16{}
	c.Stalled = false
}

func f(v uint32) float32 { return math.Float32frombits(v) }
func u(v float32) uint32 { return math.Float32bits(v) }

func sext(v uint32, bits uint) uint32 { return uint32(int32(v<<(32-bits)) >> (32 - bits)) }

func (c *CPU) bad() {
	c.Bad++
	c.BadAt = c.pp
}

// --- the arithmetic unit ---

// result is what an ALU operation will write: it reads the registers as
// they are before the instruction's transfer. Integer results are written
// before the transfer's, floating point ones after.
type result struct {
	d, p         uint32
	setD, setP   bool
	flags, float bool
	st           uint32
}

func intST(v uint32) uint32 {
	switch {
	case v == 0:
		return stZero
	case v>>31 != 0:
		return stNeg
	}
	return 0
}

func fpST(v uint32) uint32 {
	switch {
	case v&0x7FFFFFFF == 0:
		return stZero
	case v>>31 != 0:
		return stNeg
	}
	return 0
}

func (c *CPU) alu(op uint32) (r result) {
	a, b, d, p := c.A, c.B, c.D, c.P
	integer := func(v uint32) result { return result{d: v, setD: true, flags: true, st: intST(v)} }
	float := func(v uint32) result { return result{d: v, setD: true, flags: true, float: true, st: fpST(v)} }
	both := func(v uint32) result {
		r := float(v)
		r.p, r.setP = u(f(a)*f(b)), true
		return r
	}
	switch op {
	case 0x00:
		return
	case 0x01:
		return integer(d & a)
	case 0x02:
		return integer(d | a)
	case 0x03:
		return integer(d ^ a)
	case 0x04:
		return integer(^d)
	case 0x05: // compare
		r = float(u(f(d) - f(a)))
		r.setD = false
		return
	case 0x06:
		return float(u(f(d) + f(a)))
	case 0x07:
		return float(u(f(d) - f(a)))
	case 0x08:
		return result{p: u(f(a) * f(b)), setP: true, float: true}
	case 0x09:
		return both(u(f(d) + f(p)))
	case 0x0A:
		return both(u(f(d) - f(p)))
	case 0x0B:
		return float(d & 0x7FFFFFFF)
	case 0x0C:
		return float(u(f(d) + f(p)))
	case 0x0D:
		return both(p)
	case 0x0E: // integer to float
		return integer(u(float32(int32(d))))
	case 0x0F: // float to integer, rounded as M says
		v := float64(f(d))
		switch c.M >> 1 & 3 {
		case 0:
			v = math.Round(v)
		case 1:
			v = math.Ceil(v)
		case 2:
			v = math.Floor(v)
		default:
			v = math.Trunc(v)
		}
		if v >= 1<<31 || v < -1<<31 || v != v {
			return integer(0x80000000)
		}
		return integer(uint32(int32(v)))
	case 0x10:
		return float(u(f(d) / f(a)))
	case 0x11:
		if d == 0 {
			return float(0)
		}
		return float(d ^ 0x80000000)
	case 0x13:
		return float(u(f(b) + f(a)))
	case 0x14:
		return float(u(f(b) - f(a)))
	case 0x16:
		return integer(d >> c.SFT)
	case 0x17, 0x19:
		return integer(d << c.SFT)
	case 0x18:
		return integer(uint32(int32(d) >> c.SFT))
	case 0x1A:
		return integer(d + a)
	case 0x1B:
		return integer(d - a)
	}
	c.bad()
	return
}

func (c *CPU) commit(r *result) {
	if r.setD {
		c.D = r.d
	}
	if r.setP {
		c.P = r.p
	}
	if r.flags {
		c.ST = c.ST&^(stZero|stNeg) | r.st
	}
}

// --- addressing ---

// ea works out a 9-bit address field against base b and index x.
func (c *CPU) ea(r uint32, b, x uint16) uint16 {
	wrap := uint16(8)<<c.VSM - 1
	switch r & 0x180 {
	case 0:
		return uint16(r & 0x7F)
	case 0x180:
		switch r & 0x60 {
		case 0x00:
			return b + x
		case 0x20:
			return x
		case 0x40:
			return b + x&wrap
		}
		return x & wrap
	}
	return uint16(r&0x7F) + b + x
}

// step moves an index after its use.
func step(r uint32, x *uint16, i uint16) {
	switch {
	case r&0x100 == 0:
	case r&0x80 == 0:
		*x += i
	default:
		*x += uint16(sext(r, 5))
	}
}

func (c *CPU) ea0(r uint32) uint16 { return c.ea(r, c.B0, c.X0) }
func (c *CPU) ea1(r uint32) uint16 { return c.ea(r, c.B1, c.X1) }
func (c *CPU) post0(r uint32)      { step(r, &c.X0, c.I0) }
func (c *CPU) post1(r uint32)      { step(r, &c.X1, c.I1) }

func (c *CPU) mem(a uint16) uint32 {
	if a < 0x100 || a >= 0x200 && a < 0x400 {
		return c.RAM[a]
	}
	return 0
}

func (c *CPU) setMem(a uint16, v uint32) {
	if a < 0x100 || a >= 0x200 && a < 0x400 {
		c.RAM[a] = v
	}
}

// --- registers ---

func expOf(v uint32) uint32 { return v >> 23 & 0xFF }
func mantOf(v uint32) uint32 {
	if v>>31 != 0 {
		return v | 0x7F800000
	}
	return v & 0x807FFFFF
}
func withExp(v, e uint32) uint32  { return v&0x807FFFFF | e&0xFF<<23 }
func withMant(v, m uint32) uint32 { return v&0x7F800000 | m&0x800000<<8 | m&0x7FFFFF }

func (c *CPU) reg(r uint32) (v uint32, ok bool) {
	r &= 0x3F
	if r >= 0x20 && r < 0x30 {
		return c.bus.ReadRF(r & 0xF)
	}
	switch r {
	case 0x00:
		v = uint32(c.B0)
	case 0x01:
		v = uint32(c.B1)
	case 0x02:
		v = uint32(c.X0)
	case 0x03:
		v = uint32(c.X1)
	case 0x0C:
		v = uint32(c.C0)
	case 0x0D:
		v = uint32(c.C1)
	case 0x10:
		v = c.A
	case 0x11:
		v = expOf(c.A)
	case 0x12:
		v = mantOf(c.A)
	case 0x13:
		v = c.B
	case 0x14:
		v = expOf(c.B)
	case 0x15:
		v = mantOf(c.B)
	case 0x19:
		v = c.D
	case 0x1A:
		v = expOf(c.D)
	case 0x1B:
		v = mantOf(c.D)
	case 0x1C:
		v = c.P
	case 0x1D:
		v = expOf(c.P)
	case 0x1E:
		v = mantOf(c.P)
	case 0x1F:
		v = uint32(c.SFT)
	case 0x34:
		v = uint32(c.RPC)
	default:
		c.bad()
	}
	return v, true
}

func (c *CPU) setReg(r, v uint32) {
	r &= 0x3F
	if r >= 0x20 && r < 0x30 {
		c.bus.WriteRF(r&0xF, v)
		return
	}
	switch r {
	case 0x00:
		c.B0 = uint16(v)
	case 0x01:
		c.B1 = uint16(v)
	case 0x02:
		c.X0 = uint16(v)
	case 0x03:
		c.X1 = uint16(v)
	case 0x05:
		c.I0 = uint16(v)
	case 0x06:
		c.I1 = uint16(v)
	case 0x08:
		c.SP = uint16(v)
	case 0x0A:
		c.VSM = uint8(v & 7)
	case 0x0C:
		c.C0 = uint8(v)
	case 0x0D:
		c.C1 = uint8(v)
	case 0x0F:
	case 0x10:
		c.A = v
	case 0x11:
		c.A = withExp(c.A, v)
	case 0x12:
		c.A = withMant(c.A, v)
	case 0x13:
		c.B = v
	case 0x14:
		c.B = withExp(c.B, v)
	case 0x15:
		c.B = withMant(c.B, v)
	case 0x19:
		c.D = v
	case 0x1A:
		c.D = withExp(c.D, v)
	case 0x1B:
		c.D = withMant(c.D, v)
	case 0x1C:
		c.P = v
	case 0x1D:
		c.P = withExp(c.P, v)
	case 0x1E:
		c.P = withMant(c.P, v)
	case 0x1F:
		c.SFT = uint8(v)
	case 0x34:
		c.RPC = uint8(v)
	case 0x3C:
		c.Mask = uint16(v)
	default:
		c.bad()
	}
}

// --- running ---

// Run runs up to n instructions and returns how many ran: fewer when the
// processor is halted, waits for the input FIFO or has filled the output.
func (c *CPU) Run(n int) int {
	ran := 0
	for ran < n && !c.Halted && !c.bus.Full() {
		c.Stalled = false
		if c.step(); c.Stalled {
			break
		}
		ran++
	}
	c.Cycles += uint64(ran)
	return ran
}

// step runs an instruction. One that must wait changes nothing.
func (c *CPU) step() {
	c.pp = c.PC
	op := c.Prog[c.PC&0xFFF]
	c.PC++
	if !c.exec(op) {
		c.PC, c.Stalled = c.pp, true
		return
	}
	if op>>26 == 0x0F && op>>17&7 == 2 { // a repeat count: for the next one
		return
	}
	if c.Rep != 1 {
		c.PC = c.pp
		c.Rep--
	}
}

func (c *CPU) exec(op uint32) bool {
	r1, r2 := op&0x1FF, op>>9&0x1FF
	switch kind := op >> 26; {
	case kind == 0x00: // load A and B
		r := c.alu(op >> 21 & 0x1F)
		a, b := c.ea0(r1), c.ea1(r2)
		var va, vb uint32
		switch op >> 18 & 7 {
		case 0, 1:
			va, vb = c.mem(a), c.bus.ReadIO(b)
		case 3:
			va, vb = c.mem(a), c.mem(b+0x200)
		case 4:
			va, vb = c.mem(a+0x200), c.mem(b)
		default:
			c.bad()
			c.commit(&r)
			return true
		}
		c.post0(r1)
		c.post1(r2)
		c.A, c.B = va, vb
		c.commit(&r)

	case kind == 0x07: // move
		return c.move(op, r1, r2)

	case kind == 0x0D:
		if op>>17&7 == 5 { // the mode: floating point, rounding
			c.M = uint16(op)
		} else {
			c.bad()
		}

	case kind == 0x0E: // 24-bit immediates
		v := sext(op, 24)
		switch op >> 24 & 3 {
		case 0:
			c.P = c.P&0xFF000000 | op&0xFFFFFF
		case 1:
			c.A = v
		case 2:
			c.B = v
		case 3:
			c.D = v
		}

	case kind == 0x0F:
		r := c.alu(op >> 20 & 0x1F)
		switch op >> 17 & 7 {
		case 0:
			if op&4 != 0 {
				c.A = 0
			}
			if op&8 != 0 {
				c.B = 0
			}
			if op&0x10 != 0 {
				c.D = 0
			}
		case 1, 3: // flags and the interrupt enable: not known, not needed
		case 2: // repeat the next instruction
			n := op
			if op&0x8000 != 0 {
				var ok bool
				if n, ok = c.reg(op); !ok {
					return false
				}
			}
			c.Rep = uint8(n)
			return true
		default:
			c.bad()
		}
		if !r.float {
			c.commit(&r)
		}

	case kind >= 0x10 && kind < 0x20:
		c.setReg(op>>24, sext(op, 24))

	case kind == 0x2F || kind == 0x3F:
		return c.branch(op)

	default:
		c.bad()
	}
	return true
}

func (c *CPU) move(op, r1, r2 uint32) bool {
	r := c.alu(op >> 21 & 0x1F)
	var v uint32
	ok := true
	// where the value goes once the integer result is in
	const (
		toIO = iota
		toMem
		toMemHigh
		toReg
	)
	to, at := toMem, r2
	switch sub := op >> 18 & 7; sub {
	case 0, 1:
		v, to = c.mem(c.ea0(r1)), toIO
		c.post0(r1)
	case 2:
		v = c.bus.ReadIO(c.ea0(r1))
		c.post0(r1)
	case 3:
		v, to = c.mem(c.ea0(r1)), toMemHigh
		c.post0(r1)
	case 4:
		v = c.mem(c.ea0(r1) + 0x200)
		c.post0(r1)
	case 5:
		v = c.Prog[c.ea0(r1)&0xFFF]
		c.post0(r1)
	case 7:
		switch r2 >> 6 {
		case 0:
			v, ok = c.reg(r2)
			at = r1
		case 1:
			v, ok = c.reg(r2)
			to, at = toIO, r1
		case 2:
			v, to = c.mem(c.ea1(r1)+0x200), toReg
			c.post1(r1)
		case 3:
			v, to = c.mem(c.ea1(r1)), toReg
			c.post1(r1)
		case 4:
			v, to = c.bus.ReadIO(c.ea1(r1)), toReg
			c.post1(r1)
		case 5:
			v, to = c.Prog[c.ea0(r1)&0xFFF], toReg
			c.post0(r1)
		case 6:
			v, ok = c.reg(r1)
			to = toReg
		default:
			c.bad()
			c.commit(&r)
			return true
		}
	default:
		c.bad()
		c.commit(&r)
		return true
	}
	if !ok {
		return false
	}
	if !r.float {
		c.commit(&r)
	}
	switch to {
	case toIO:
		c.bus.WriteIO(c.ea1(at), v)
		c.post1(at)
	case toMem:
		c.setMem(c.ea1(at), v)
		c.post1(at)
	case toMemHigh:
		c.setMem(c.ea1(at)+0x200, v)
		c.post1(at)
	case toReg:
		c.setReg(at, v)
	}
	if r.float {
		c.commit(&r)
	}
	return true
}

func (c *CPU) branch(op uint32) bool {
	cond, sub := op>>20&0x1F, op>>17&7
	var pass bool
	switch cond {
	case 0x00:
		pass = c.ST&stZero != 0
	case 0x01:
		pass = c.ST&stNeg == 0
	case 0x02:
		pass = c.ST&(stZero|stNeg) != 0
	case 0x0A, 0x0B, 0x0C:
		pass = c.GPIO[cond-0x0A]
	case 0x12:
		pass = c.GPIO[3]
	case 0x10: // the loop counters: not yet at their last round
		pass = c.C0 != 1
	case 0x11:
		pass = c.C1 != 1
	case 0x16:
		pass = true
	default:
		c.bad()
	}
	if op&0x40000000 != 0 {
		pass = !pass
	}
	if pass {
		// an address from a register or memory
		indirect := func() (uint32, bool) {
			if op&0x4000 != 0 {
				return c.reg(op)
			}
			v := c.mem(c.ea0(op))
			c.post0(op)
			return v, true
		}
		push := func() { c.PCS = [4]uint16{c.PC, c.PCS[0], c.PCS[1], c.PCS[2]} }
		switch sub {
		case 0:
			c.PC = uint16(op)
		case 1:
			v, ok := indirect()
			if !ok {
				return false
			}
			c.PC = uint16(v)
		case 2:
			push()
			c.PC = uint16(op)
		case 3:
			v, ok := indirect()
			if !ok {
				return false
			}
			push()
			c.PC = uint16(v)
		case 5: // return
			c.PC = c.PCS[0]
			copy(c.PCS[:], c.PCS[1:])
		case 6: // a conditional load
			v := c.mem(c.ea0(op))
			c.post0(op)
			c.setReg(op>>9, v)
		default:
			c.bad()
		}
	}
	if sub < 2 {
		switch {
		case cond == 0x10 && c.C0 != 1:
			c.C0--
		case cond == 0x11 && c.C1 != 1:
			c.C1--
		}
	}
	return true
}
