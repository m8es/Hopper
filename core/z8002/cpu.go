// Package z8002 is a Zilog Z8002 processor core, the Z8000 without
// segments: 16-bit, 64 KB of memory. Written from Zilog's CPU technical
// manual; the clock counts are the manual's.
package z8002

import "math/bits"

// Bus is what the processor is wired to. Words are big-endian and at even
// addresses; ReadW and WriteW are never given an odd one.
type Bus interface {
	ReadW(a uint16) uint16
	WriteW(a, v uint16)
	WriteB(a uint16, v byte)
	In(port uint16) uint16
	Out(port, v uint16)
}

// Bits of FCW, the flags and control word.
const (
	FlagH  = 0x0004 // half carry (bytes)
	FlagDA = 0x0008 // the last byte sum was a subtraction
	FlagV  = 0x0010 // overflow, or even parity
	FlagS  = 0x0020
	FlagZ  = 0x0040
	FlagC  = 0x0080
	NVIE   = 0x0800 // non-vectored interrupts on
	VIE    = 0x1000 // vectored interrupts on
	EPA    = 0x2000 // there is an extended processing unit
	System = 0x4000 // system, not normal, mode

	fcwMask = 0x78FC
)

// The program status area's entries: an FCW and a PC each.
const (
	psReset = 0x00
	psEPU   = 0x04
	psPriv  = 0x08
	psCall  = 0x0C
	psNMI   = 0x14
	psNVI   = 0x18
	psVI    = 0x1C
)

// CPU is a Z8002.
type CPU struct {
	R       [16]uint16
	PC, FCW uint16
	NSP     uint16 // the stack pointer of the mode it isn't in
	PSAP    uint16 // where the program status area is
	Refresh uint16
	Halted  bool

	// NVI and VI are the levels of the two interrupt lines; Vector is
	// what the device puts on the bus. NMI is taken once, and cleared.
	NVI, VI, NMI bool
	Vector       uint16

	cyc int
	bus Bus
}

// New makes a processor on bus and resets it.
func New(bus Bus) *CPU {
	c := &CPU{bus: bus}
	c.Reset()
	return c
}

// Reset is the /RESET line: FCW and PC come from addresses 2 and 4.
func (c *CPU) Reset() {
	c.Halted, c.NMI = false, false
	c.PSAP = 0
	c.Refresh &= 0x7FFF
	c.setFCW(c.bus.ReadW(2))
	c.PC = c.bus.ReadW(4) &^ 1
}

// --- registers ---

func (c *CPU) rb(n uint16) byte {
	if n&8 != 0 {
		return byte(c.R[n&7])
	}
	return byte(c.R[n&7] >> 8)
}

func (c *CPU) setB(n uint16, v byte) {
	r := &c.R[n&7]
	if n&8 != 0 {
		*r = *r&0xFF00 | uint16(v)
	} else {
		*r = *r&0x00FF | uint16(v)<<8
	}
}

func (c *CPU) rl(n uint16) uint32 { return uint32(c.R[n&14])<<16 | uint32(c.R[n&14|1]) }

func (c *CPU) setL(n uint16, v uint32) { c.R[n&14], c.R[n&14|1] = uint16(v>>16), uint16(v) }

func (c *CPU) rq(n uint16) uint64 { return uint64(c.rl(n&12))<<32 | uint64(c.rl(n&12|2)) }

func (c *CPU) setQ(n uint16, v uint64) {
	c.setL(n&12, uint32(v>>32))
	c.setL(n&12|2, uint32(v))
}

// setFCW changes FCW, and the stack pointer with the mode.
func (c *CPU) setFCW(v uint16) {
	if (v^c.FCW)&System != 0 {
		c.R[15], c.NSP = c.NSP, c.R[15]
	}
	c.FCW = v & fcwMask
}

// --- memory ---

func (c *CPU) fetch() uint16 {
	v := c.bus.ReadW(c.PC)
	c.PC += 2
	return v
}

func (c *CPU) read(a uint16) uint16 { return c.bus.ReadW(a &^ 1) }
func (c *CPU) write(a, v uint16)    { c.bus.WriteW(a&^1, v) }

func (c *CPU) readB(a uint16) byte {
	v := c.bus.ReadW(a &^ 1)
	if a&1 != 0 {
		return byte(v)
	}
	return byte(v >> 8)
}

func (c *CPU) readL(a uint16) uint32 {
	h := c.read(a)
	return uint32(h)<<16 | uint32(c.read(a+2))
}

func (c *CPU) writeL(a uint16, v uint32) {
	c.write(a, uint16(v>>16))
	c.write(a+2, uint16(v))
}

func (c *CPU) push(sp, v uint16) {
	c.R[sp] -= 2
	c.write(c.R[sp], v)
}

func (c *CPU) pop(sp uint16) uint16 {
	v := c.read(c.R[sp])
	c.R[sp] += 2
	return v
}

// size of an operand.
const (
	sizeB = 1
	sizeW = 2
	sizeL = 4
)

func (c *CPU) load(a uint16, size int) uint32 {
	switch size {
	case sizeB:
		return uint32(c.readB(a))
	case sizeW:
		return uint32(c.read(a))
	}
	return c.readL(a)
}

func (c *CPU) store(a uint16, size int, v uint32) {
	switch size {
	case sizeB:
		c.bus.WriteB(a, byte(v))
	case sizeW:
		c.write(a, uint16(v))
	default:
		c.writeL(a, v)
	}
}

func (c *CPU) reg(n uint16, size int) uint32 {
	switch size {
	case sizeB:
		return uint32(c.rb(n))
	case sizeW:
		return uint32(c.R[n])
	}
	return c.rl(n)
}

func (c *CPU) setReg(n uint16, size int, v uint32) {
	switch size {
	case sizeB:
		c.setB(n, byte(v))
	case sizeW:
		c.R[n] = uint16(v)
	default:
		c.setL(n, v)
	}
}

// The top two bits of an instruction are how its operand is found. The
// register is in bits 4 to 7; 0 there means there is none.
const (
	modeInd  = 0 // at the address in a register, or immediate
	modeAddr = 1 // at an address, or that and a register
	modeReg  = 2 // in a register
)

// ea is the operand's address; da and x are the clocks an address, and an
// indexed one, take over a register's.
func (c *CPU) ea(op uint16, da, x int) uint16 {
	f := op >> 4 & 15
	if op>>14 == modeInd {
		return c.R[f]
	}
	a := c.fetch()
	if f == 0 {
		c.cyc += da
		return a
	}
	c.cyc += x
	return a + c.R[f]
}

// src is the operand of an instruction that only reads it. A register
// takes r clocks fewer than memory.
func (c *CPU) src(op uint16, size, da, r int) uint32 {
	f := op >> 4 & 15
	switch {
	case op>>14 == modeReg:
		c.cyc -= r
		return c.reg(f, size)
	case op>>14 == modeInd && f == 0:
		return c.imm(size)
	}
	return c.load(c.ea(op, da, da+1), size)
}

func (c *CPU) imm(size int) uint32 {
	switch size {
	case sizeB:
		return uint32(byte(c.fetch()))
	case sizeW:
		return uint32(c.fetch())
	}
	h := c.fetch()
	return uint32(h)<<16 | uint32(c.fetch())
}

// change replaces an operand, in memory or a register, with what f makes
// of it.
func (c *CPU) change(op uint16, size, r int, f func(uint32) uint32) {
	if op>>14 == modeReg {
		c.cyc -= r
		n := op >> 4 & 15
		c.setReg(n, size, f(c.reg(n, size)))
		return
	}
	a := c.ea(op, 3, 4)
	c.store(a, size, f(c.load(a, size)))
}

// --- flags ---

func (c *CPU) flags(clear uint16, set uint16) { c.FCW = c.FCW&^clear | set }

func bit(on bool, f uint16) uint16 {
	if on {
		return f
	}
	return 0
}

func top(size int) uint32 { return 1 << (8*size - 1) }
func all(size int) uint32 { return uint32(1<<(8*size) - 1) }

func zs(v uint32, size int) uint16 {
	return bit(v&all(size) == 0, FlagZ) | bit(v&top(size) != 0, FlagS)
}

// logic sets the flags of a logical instruction; P is only for bytes.
func (c *CPU) logic(v uint32, size int) uint32 {
	if size == sizeB {
		c.flags(FlagZ|FlagS|FlagV, zs(v, size)|bit(bits.OnesCount8(byte(v))&1 == 0, FlagV))
	} else {
		c.flags(FlagZ|FlagS, zs(v, size))
	}
	return v
}

const czsv = FlagC | FlagZ | FlagS | FlagV

func (c *CPU) add(a, b, carry uint32, size int) uint32 {
	r64 := uint64(a) + uint64(b) + uint64(carry)
	r := uint32(r64) & all(size)
	c.flags(czsv, zs(r, size)|bit(r64 > uint64(all(size)), FlagC)|bit((a^r)&(b^r)&top(size) != 0, FlagV))
	if size == sizeB {
		c.flags(FlagDA|FlagH, bit(a&15+b&15+carry > 15, FlagH))
	}
	return r
}

func (c *CPU) cmp(a, b, borrow uint32, size int) uint32 {
	r := (a - b - borrow) & all(size)
	c.flags(czsv, zs(r, size)|bit(uint64(a) < uint64(b)+uint64(borrow), FlagC)|bit((a^b)&(a^r)&top(size) != 0, FlagV))
	return r
}

func (c *CPU) sub(a, b, borrow uint32, size int) uint32 {
	r := c.cmp(a, b, borrow, size)
	if size == sizeB {
		c.flags(FlagH, FlagDA|bit(a&15 < b&15+borrow, FlagH))
	}
	return r
}

func (c *CPU) carry() uint32 { return uint32(c.FCW >> 7 & 1) }

// cond is whether condition code n holds.
func (c *CPU) cond(n uint16) bool {
	f := c.FCW
	z, carry := f&FlagZ != 0, f&FlagC != 0
	lt := (f&FlagS != 0) != (f&FlagV != 0)
	r := false
	switch n & 7 {
	case 1:
		r = lt
	case 2:
		r = z || lt
	case 3:
		r = z || carry
	case 4:
		r = f&FlagV != 0
	case 5:
		r = f&FlagS != 0
	case 6:
		r = z
	case 7:
		r = carry
	}
	return r != (n&8 != 0)
}

// --- running ---

// trap changes to the program status at entry e, saving the old one with
// id, a word that says why.
func (c *CPU) trap(e, id uint16) {
	fcw := c.FCW
	c.setFCW(fcw | System)
	c.push(15, c.PC)
	c.push(15, fcw)
	c.push(15, id)
	c.setFCW(c.read(c.PSAP + e))
	if e == psVI {
		c.PC = c.read(c.PSAP+e+2+2*(id&0xFF)) &^ 1
	} else {
		c.PC = c.read(c.PSAP+e+2) &^ 1
	}
}

// Step runs one instruction, or takes an interrupt, and is the clocks it
// took.
func (c *CPU) Step() int {
	e := uint16(0)
	switch {
	case c.NMI:
		c.NMI = false
		e = psNMI
	case c.VI && c.FCW&VIE != 0:
		e = psVI
	case c.NVI && c.FCW&NVIE != 0:
		e = psNVI
	}
	if e != 0 {
		c.Halted = false
		c.trap(e, c.Vector)
		return 33
	}
	if c.Halted {
		return 4
	}
	c.cyc = 0
	op := c.fetch()
	c.exec(op)
	return c.cyc
}

// system is whether a privileged instruction may run; if not it traps.
func (c *CPU) system(op uint16) bool {
	if c.FCW&System != 0 {
		return true
	}
	c.cyc = 33
	c.trap(psPriv, op)
	return false
}
