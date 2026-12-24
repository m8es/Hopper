// Package mb86234 is Fujitsu's MB86234 "TGP" geometry processor, as on
// Sega's original Model 2 and Model 2A boards: a DSP with 32-bit
// instructions, whose floating-point ALU works alongside one or two data
// moves. Written from the behaviour documented by MAME's interpreter
// (BSD-3-Clause; Ernesto Corvi, Ville Linde, Olivier Galibert), as facts:
// this is our own code.
package mb86234

import "math"

// Bus is what the board wires to the chip.
type Bus interface {
	// ReadIO and WriteIO are the external bus (16-bit word addresses).
	ReadIO(a uint16) uint32
	WriteIO(a uint16, v uint32)
	// ReadRF and WriteRF are the sixteen external registers, among them
	// the FIFOs to and from the host.
	ReadRF(n uint32) uint32
	WriteRF(n uint32, v uint32)
	// Ready is whether register n can be read (or written) now; the
	// processor waits when it can't.
	Ready(n uint32, write bool) bool
	// Pin is input pin GPIO0-GPIO3.
	Pin(n int) bool
}

// Status bits (the ones in use).
const (
	stZRD = 1 << 1  // D is zero
	stSGD = 1 << 3  // D is negative
	stCPD = 1 << 5  // the last comparison
	stOVD = 1 << 7  // overflow
	stDVD = 1 << 11 // division by zero
	stZC0 = 1 << 30 // C0 has counted down to 1
	stZC1 = 1 << 31

	stALU = stZRD | stSGD | stCPD | stOVD | stDVD
)

// CPU is the processor.
type CPU struct {
	Prog [4096]uint32 // program memory
	RAM  [1024]uint32 // 0-0xFF and 0x200-0x3FF

	PC, ppc    uint16
	ST         uint32
	A, B, D, P uint32
	base       [2]uint16 // B0, B1
	index      [2]uint16 // X0, X1
	step       [2]uint16 // I0, I1
	count      [2]uint8  // C0, C1
	SP         uint16
	wrap       uint16 // the ring buffers' index mask
	Mask, Mode uint16
	rep        uint8 // how often the next instruction runs
	RPC        uint8
	shift      uint8
	stack      [4]uint16

	Halted  bool
	Stalled bool // waiting on Bus.Ready
	Cycles  uint64
	Bad     int // instructions not understood
	BadAt   uint16
	bus     Bus
}

// New makes a processor; it starts halted.
func New(bus Bus) *CPU {
	c := &CPU{bus: bus}
	c.Reset()
	c.Halted = true
	return c
}

// Reset restarts at address 0; the memories keep their contents.
func (c *CPU) Reset() {
	*c = CPU{bus: c.bus, Prog: c.Prog, RAM: c.RAM, Halted: c.Halted, Cycles: c.Cycles, Bad: c.Bad, BadAt: c.BadAt}
	// the status starts with every "zero" bit set
	c.ST = 1 | stZRD | 7<<27 | stZC0 | stZC1
	c.rep, c.RPC, c.count, c.Mode, c.wrap = 1, 1, [2]uint8{1, 1}, 1, 7
}

func f2u(f float32) uint32 { return math.Float32bits(f) }
func u2f(u uint32) float32 { return math.Float32frombits(u) }
func s24(v uint32) uint32  { return uint32(int32(v<<8) >> 8) }

func (c *CPU) bad() {
	if c.Bad == 0 {
		c.BadAt = c.ppc
	}
	c.Bad++
}

// Run runs up to n instructions; it stops early when halted or waiting on
// a FIFO. It reports how many ran.
func (c *CPU) Run(n int) int {
	if c.Halted {
		return 0
	}
	for i := 0; i < n; i++ {
		c.ppc = c.PC
		op := c.Prog[c.PC&0xFFF]
		c.PC++
		c.Stalled = false
		started := c.exec(op) // a REP counts the instruction after it
		if c.Stalled {
			c.PC = c.ppc
			return i
		}
		if !started && c.rep != 1 {
			c.PC = c.ppc
			c.rep--
		}
		c.Cycles++
	}
	return n
}

// ---- memory ----

func (c *CPU) read(a uint16) uint32 {
	if a < 0x100 || a >= 0x200 && a < 0x400 {
		return c.RAM[a]
	}
	return 0
}

func (c *CPU) write(a uint16, v uint32) {
	if a < 0x100 || a >= 0x200 && a < 0x400 {
		c.RAM[a] = v
	}
}

// ea is the address that a 9-bit operand means, with index register n.
func (c *CPU) ea(r uint32, n int) uint16 {
	switch r >> 7 & 3 {
	case 0:
		return uint16(r & 0x7F)
	case 1, 2:
		return uint16(r&0x7F) + c.base[n] + c.index[n]
	}
	a := c.index[n]
	if r&0x40 != 0 { // a ring buffer
		a &= c.wrap
	}
	if r&0x20 == 0 {
		a += c.base[n]
	}
	return a
}

// bump steps index register n after the access: by its step register, or
// by the operand's low five bits, signed.
func (c *CPU) bump(r uint32, n int) {
	switch r >> 7 & 3 {
	case 2:
		c.index[n] += c.step[n]
	case 3:
		c.index[n] += uint16(int8(r<<3) >> 3)
	}
}

// ---- registers ----

func expo(v uint32) uint32 { return v >> 23 & 0xFF }

// mant is a float's mantissa as a signed number.
func mant(v uint32) uint32 {
	if v&0x80000000 != 0 {
		return v | 0x7F800000
	}
	return v & 0x807FFFFF
}

func withExpo(v, e uint32) uint32 { return v&0x807FFFFF | e&0xFF<<23 }
func withMant(v, m uint32) uint32 { return v&0x7F800000 | m&0x800000<<8 | m&0x7FFFFF }

// wait stalls the instruction if external register r isn't ready. It must
// be asked before the instruction changes anything.
func (c *CPU) wait(r uint32, write bool) bool {
	if r &= 0x3F; r >= 0x20 && r < 0x30 && !c.bus.Ready(r&0xF, write) {
		c.Stalled = true
	}
	return c.Stalled
}

func (c *CPU) reg(r uint32) uint32 {
	r &= 0x3F
	if r >= 0x20 && r < 0x30 {
		return c.bus.ReadRF(r & 0xF)
	}
	switch r {
	case 0x00, 0x01:
		return uint32(c.base[r])
	case 0x02, 0x03:
		return uint32(c.index[r-2])
	case 0x05, 0x06:
		return uint32(c.step[r-5])
	case 0x08:
		return uint32(c.SP)
	case 0x0C, 0x0D:
		return uint32(c.count[r-0xC])
	case 0x10:
		return c.A
	case 0x11:
		return expo(c.A)
	case 0x12:
		return mant(c.A)
	case 0x13:
		return c.B
	case 0x14:
		return expo(c.B)
	case 0x15:
		return mant(c.B)
	case 0x19:
		return c.D
	case 0x1A:
		return expo(c.D)
	case 0x1B:
		return mant(c.D)
	case 0x1C:
		return c.P
	case 0x1D:
		return expo(c.P)
	case 0x1E:
		return mant(c.P)
	case 0x1F:
		return uint32(c.shift)
	case 0x34:
		return uint32(c.RPC)
	}
	c.bad()
	return 0
}

func (c *CPU) setReg(r, v uint32) {
	r &= 0x3F
	if r >= 0x20 && r < 0x30 {
		c.bus.WriteRF(r&0xF, v)
		return
	}
	switch r {
	case 0x00, 0x01:
		c.base[r] = uint16(v)
	case 0x02, 0x03:
		c.index[r-2] = uint16(v)
	case 0x05, 0x06:
		c.step[r-5] = uint16(v)
	case 0x08:
		c.SP = uint16(v)
	case 0x0A:
		c.wrap = 8<<(v&7) - 1
	case 0x0C, 0x0D:
		c.count[r-0xC] = uint8(v)
		c.counted(r - 0xC)
	case 0x0F:
	case 0x10:
		c.A = v
	case 0x11:
		c.A = withExpo(c.A, v)
	case 0x12:
		c.A = withMant(c.A, v)
	case 0x13:
		c.B = v
	case 0x14:
		c.B = withExpo(c.B, v)
	case 0x15:
		c.B = withMant(c.B, v)
	case 0x19:
		c.setD(v)
	case 0x1A:
		c.setD(withExpo(c.D, v))
	case 0x1B:
		c.setD(withMant(c.D, v))
	case 0x1C:
		c.P = v
	case 0x1D:
		c.P = withExpo(c.P, v)
	case 0x1E:
		c.P = withMant(c.P, v)
	case 0x1F:
		c.shift = uint8(v)
	case 0x34:
		c.RPC = uint8(v)
	case 0x3C:
		c.Mask = uint16(v)
	default:
		c.bad()
	}
}

// counted sets the flag of counter n.
func (c *CPU) counted(n uint32) {
	c.ST &^= stZC0 << n
	if c.count[n] == 1 {
		c.ST |= stZC0 << n
	}
}

func signs(v uint32) uint32 {
	switch {
	case v == 0:
		return stZRD
	case int32(v) < 0:
		return stSGD
	}
	return 0
}

func (c *CPU) setD(v uint32) {
	c.D = v
	c.ST = c.ST&^(stZRD|stSGD) | signs(v)
}

// ---- the ALU ----

// result is what the ALU will change once the instruction's moves are done:
// it works from the registers as they were before them.
type result struct {
	d, p, flags      uint32
	setD, setP, setF bool
}

func (c *CPU) alu(f uint32) (r result) {
	if f == 0 {
		return
	}
	a, b, d, p := u2f(c.A), u2f(c.B), u2f(c.D), u2f(c.P)
	r.setD, r.setF = true, true
	float := true
	mul := func() { r.p, r.setP = f2u(a*b), true }
	switch f {
	case 0x01:
		r.d, float = c.D&c.A, false
	case 0x02:
		r.d, float = c.D|c.A, false
	case 0x03:
		r.d, float = c.D^c.A, false
	case 0x04:
		r.d, float = ^c.D, false
	case 0x05: // compare
		r.d, r.setD = f2u(d-a), false
	case 0x06:
		r.d = f2u(d + a)
	case 0x07:
		r.d = f2u(d - a)
	case 0x08:
		mul()
		r.setD, r.setF = false, false
		return
	case 0x09:
		mul()
		r.d = f2u(d + p)
	case 0x0A:
		mul()
		r.d = f2u(d - p)
	case 0x0B:
		r.d = c.D & 0x7FFFFFFF
	case 0x0C:
		r.d = f2u(d + p)
	case 0x0D:
		mul()
		r.d = c.P
	case 0x0E: // integer to float
		r.d = f2u(float32(int32(c.D)))
	case 0x0F:
		r.d, float = c.round(d), false
	case 0x10:
		r.d = f2u(d / a)
	case 0x11:
		if r.d = c.D; r.d != 0 {
			r.d ^= 0x80000000
		}
	case 0x13:
		r.d = f2u(b + a)
	case 0x14:
		r.d = f2u(b - a)
	case 0x16:
		r.d, float = c.D>>c.shift, false
	case 0x17, 0x19:
		r.d, float = c.D<<c.shift, false
	case 0x18:
		r.d, float = uint32(int32(c.D)>>c.shift), false
	case 0x1A:
		r.d, float = c.D+c.A, false
	case 0x1B:
		r.d, float = c.D-c.A, false
	default:
		c.bad()
		return result{}
	}
	r.flags = signs(r.d)
	if float && r.d&0x7FFFFFFF == 0 {
		r.flags = stZRD
	}
	return
}

// round is a float as an integer, rounded as the mode register says.
func (c *CPU) round(f float32) uint32 {
	v := float64(f)
	switch c.Mode >> 1 & 3 {
	case 0:
		v = math.Round(v)
	case 1:
		v = math.Ceil(v)
	case 2:
		v = math.Floor(v)
	}
	switch {
	case v != v || v < math.MinInt32:
		return 0x80000000
	case v > math.MaxInt32:
		return 0x7FFFFFFF
	}
	return uint32(int32(v))
}

func (c *CPU) finish(r *result) {
	if r.setD {
		c.D = r.d
	}
	if r.setP {
		c.P = r.p
	}
	if r.setF {
		c.ST = c.ST&^stALU | r.flags
	}
}

// ---- instructions ----

// exec runs one instruction, and is whether it was a REP.
func (c *CPU) exec(op uint32) bool {
	r1, r2 := op&0x1FF, op>>9&0x1FF
	switch g := op >> 26; {
	case g == 0x00: // load A and B
		res := c.alu(op >> 21 & 31)
		a1, a2 := c.ea(r1, 0), c.ea(r2, 1)
		var v1, v2 uint32
		switch op >> 18 & 7 {
		case 0, 1:
			v1, v2 = c.read(a1), c.bus.ReadIO(a2)
		case 3:
			v1, v2 = c.read(a1), c.read(a2+0x200)
		case 4:
			v1, v2 = c.read(a1+0x200), c.read(a2)
		default:
			c.bad()
			c.finish(&res)
			return false
		}
		c.bump(r1, 0)
		c.bump(r2, 1)
		c.A, c.B = v1, v2
		c.finish(&res)
	case g == 0x07:
		c.move(op, r1, r2)
	case g == 0x0D:
		if op>>17&7 != 5 {
			c.bad()
			return false
		}
		c.Mode = uint16(op) // bit 0 floating point, 1-2 the rounding
	case g == 0x0E: // 24-bit immediates
		switch op >> 24 & 3 {
		case 0:
			c.P = c.P&0xFF000000 | op&0xFFFFFF
		case 1:
			c.A = s24(op)
		case 2:
			c.B = s24(op)
		case 3:
			c.setD(s24(op))
		}
	case g == 0x0F:
		res := c.alu(op >> 20 & 31)
		switch op >> 17 & 7 {
		case 0: // clear registers
			if op&4 != 0 {
				c.A = 0
			}
			if op&8 != 0 {
				c.B = 0
			}
			if op&16 != 0 {
				c.D = 0
			}
		case 1, 3: // clear and set flags: which is which is not known
		case 2: // repeat
			n := uint8(op)
			if op&0x8000 != 0 {
				if c.wait(op, false) {
					return false
				}
				n = uint8(c.reg(op))
			}
			c.rep = n
			return true
		default:
			c.bad()
		}
		c.finish(&res)
	case g >= 0x10 && g < 0x20: // a 24-bit immediate to a register
		if !c.wait(op>>24, true) {
			c.setReg(op>>24, s24(op))
		}
	case g == 0x2F, g == 0x3F:
		c.branch(op)
	default:
		c.bad()
	}
	return false
}

// move is the moves between memories and registers, with an ALU operation.
func (c *CPU) move(op, r1, r2 uint32) {
	kind := op >> 18 & 7
	if kind == 7 { // with a register: the operand's top bits say which way
		kind = 8 + r2>>6
		// a FIFO not ready holds the whole instruction
		switch kind {
		case 8, 9:
			c.wait(r2, false)
		case 14:
			if !c.wait(r1, false) {
				c.wait(r2, true)
			}
		case 10, 11, 12, 13:
			c.wait(r2, true)
		}
		if c.Stalled {
			return
		}
	}
	res := c.alu(op >> 21 & 31)
	switch kind {
	case 0, 1: // memory to the external bus
		v := c.read(c.ea(r1, 0))
		c.bump(r1, 0)
		c.bus.WriteIO(c.ea(r2, 1), v)
		c.bump(r2, 1)
	case 2: // and back
		v := c.bus.ReadIO(c.ea(r1, 0))
		c.bump(r1, 0)
		c.write(c.ea(r2, 1), v)
		c.bump(r2, 1)
	case 3, 4, 5: // within memory; 5 reads program memory
		var v uint32
		to := uint16(0)
		switch a := c.ea(r1, 0); kind {
		case 3:
			v, to = c.read(a), 0x200
		case 4:
			v = c.read(a + 0x200)
		case 5:
			v = c.Prog[a&0xFFF]
		}
		c.bump(r1, 0)
		c.write(c.ea(r2, 1)+to, v)
		c.bump(r2, 1)
	case 8, 9: // register to memory
		v := c.reg(r2)
		if a := c.ea(r1, 1); kind == 8 {
			c.write(a, v)
		} else {
			c.bus.WriteIO(a, v)
		}
		c.bump(r1, 1)
	case 10, 11, 12: // memory to register
		var v uint32
		switch a := c.ea(r1, 1); kind {
		case 10:
			v = c.read(a + 0x200)
		case 11:
			v = c.read(a)
		case 12:
			v = c.bus.ReadIO(a)
		}
		c.bump(r1, 1)
		c.setReg(r2, v)
	case 13:
		v := c.Prog[c.ea(r1, 0)&0xFFF]
		c.bump(r1, 0)
		c.setReg(r2, v)
	case 14: // register to register
		c.setReg(r2, c.reg(r1))
	default:
		c.bad()
	}
	c.finish(&res)
}

// branch is every conditional instruction: jumps, calls, returns, and a
// register load.
func (c *CPU) branch(op uint32) {
	cond, kind := op>>20&31, op>>17&7
	ok := false
	switch cond {
	case 0x00:
		ok = c.ST&stZRD != 0
	case 0x01:
		ok = c.ST&stSGD == 0
	case 0x02:
		ok = c.ST&(stZRD|stSGD) != 0
	case 0x0A, 0x0B, 0x0C:
		ok = c.bus.Pin(int(cond - 0x0A))
	case 0x10, 0x11: // the counter isn't down to 1 yet
		ok = c.ST&(stZC0<<(cond-0x10)) == 0
	case 0x12:
		ok = c.bus.Pin(3)
	case 0x16:
		ok = true
	default:
		c.bad()
	}
	if ok != (op>>30&1 != 0) {
		to := uint16(op)
		if kind == 1 || kind == 3 { // the address is in a register or memory
			if op&0x4000 != 0 {
				if c.wait(op, false) {
					return
				}
				to = uint16(c.reg(op))
			} else {
				to = uint16(c.read(c.ea(op, 0)))
				c.bump(op, 0)
			}
		}
		switch kind {
		case 0, 1:
			c.PC = to
		case 2, 3:
			copy(c.stack[1:], c.stack[:3])
			c.stack[0] = c.PC
			c.PC = to
		case 5:
			c.PC = c.stack[0]
			copy(c.stack[:3], c.stack[1:])
		case 6:
			if c.wait(op>>9, true) {
				return
			}
			v := c.read(c.ea(op, 0))
			c.bump(op, 0)
			c.setReg(op>>9, v)
		default:
			c.bad()
		}
	}
	if n := cond - 0x10; n < 2 && kind < 2 && c.count[n] != 1 {
		c.count[n]--
		if c.count[n] == 1 {
			c.ST |= stZC0 << n
		}
	}
}
