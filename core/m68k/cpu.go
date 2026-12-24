// Package m68k is a Motorola 68000 processor core, written from the
// MC68000 programmer's reference manual: the full user and supervisor
// instruction set, all fourteen addressing modes, exceptions and
// autovectored interrupts. Timing is approximate: four clocks a bus word
// (instruction fetches included) plus each instruction's documented
// internal time for the slow ones (multiply, divide, shifts).
package m68k

// Bus is the memory the processor sees (24-bit addresses; words at even
// addresses).
type Bus interface {
	Read8(a uint32) uint8
	Read16(a uint32) uint16
	Write8(a uint32, v uint8)
	Write16(a uint32, v uint16)
}

// Status register bits.
const (
	FlagC = 1 << 0
	FlagV = 1 << 1
	FlagZ = 1 << 2
	FlagN = 1 << 3
	FlagX = 1 << 4
	FlagS = 1 << 13
	FlagT = 1 << 15
)

// CPU is a 68000.
type CPU struct {
	D       [8]uint32
	A       [8]uint32 // A[7] is the stack pointer of the current mode
	PC      uint32
	SR      uint16
	OtherSP uint32 // the user stack pointer in supervisor mode, and the reverse
	Cycles  uint64
	IPL     int  // the interrupt level the board asks for (0-7)
	Stopped bool // after STOP, until an interrupt
	Bad     uint64

	// Ack, if set, is told when an interrupt of a level is taken, and may
	// return a vector number (or -1 for the autovector).
	Ack func(level int) int

	bus     Bus
	cyc     int // this instruction's clocks
	lastNMI bool

	// Code, if set, reads the words the processor marks as program: opcodes,
	// their extension words and what is read relative to the program
	// counter. Boards whose program is encrypted need it.
	Code func(a uint32) uint16

	// Cmpi and Rte, if set, are told of a CMPI.L with a data register and of
	// an RTE: Hitachi's FD1094, a 68000 that decrypts its program, changes
	// keys with them.
	Cmpi func(reg, v uint32)
	Rte  func()
}

// New makes a processor on bus; call Reset before running.
func New(bus Bus) *CPU { return &CPU{bus: bus} }

// SetBus reconnects the bus (after a state is restored).
func (c *CPU) SetBus(b Bus) { c.bus = b }

// Reset loads the stack pointer and program counter from the vectors.
func (c *CPU) Reset() {
	c.SR = 0x2700
	c.A[7] = c.code16(0)<<16 | c.code16(2) // read as program, not data
	c.PC = c.code16(4)<<16 | c.code16(6)
	c.Stopped = false
}

// --- bus access (each word costs four clocks) ---

func (c *CPU) read8(a uint32) uint32 {
	c.cyc += 4
	return uint32(c.bus.Read8(a & 0xFFFFFF))
}

func (c *CPU) read16(a uint32) uint32 {
	c.cyc += 4
	return uint32(c.bus.Read16(a & 0xFFFFFE))
}

func (c *CPU) read32(a uint32) uint32 {
	return c.read16(a)<<16 | c.read16(a+2)
}

func (c *CPU) write8(a uint32, v uint32) {
	c.cyc += 4
	c.bus.Write8(a&0xFFFFFF, uint8(v))
}

func (c *CPU) write16(a uint32, v uint32) {
	c.cyc += 4
	c.bus.Write16(a&0xFFFFFE, uint16(v))
}

func (c *CPU) write32(a uint32, v uint32) {
	c.write16(a, v>>16)
	c.write16(a+2, v)
}

func (c *CPU) fetch16() uint32 {
	v := c.code16(c.PC)
	c.PC += 2
	return v
}

// code16 reads a word of the program.
func (c *CPU) code16(a uint32) uint32 {
	if c.Code == nil {
		return c.read16(a)
	}
	c.cyc += 4
	return uint32(c.Code(a & 0xFFFFFE))
}

func (c *CPU) fetch32() uint32 {
	v := c.fetch16() << 16
	return v | c.fetch16()
}

func (c *CPU) push16(v uint32) { c.A[7] -= 2; c.write16(c.A[7], v) }
func (c *CPU) push32(v uint32) { c.A[7] -= 4; c.write32(c.A[7], v) }
func (c *CPU) pop16() uint32   { v := c.read16(c.A[7]); c.A[7] += 2; return v }
func (c *CPU) pop32() uint32   { v := c.read32(c.A[7]); c.A[7] += 4; return v }

// --- sizes ---

func mask(sz int) uint32 {
	switch sz {
	case 1:
		return 0xFF
	case 2:
		return 0xFFFF
	}
	return 0xFFFFFFFF
}

func msb(sz int) uint32 { return 1 << (uint(sz)*8 - 1) }

func sext(v uint32, sz int) uint32 {
	switch sz {
	case 1:
		return uint32(int32(int8(v)))
	case 2:
		return uint32(int32(int16(v)))
	}
	return v
}

// size decodes the usual two-bit size field (00 byte, 01 word, 10 long).
func size(f uint32) int {
	switch f & 3 {
	case 0:
		return 1
	case 1:
		return 2
	case 2:
		return 4
	}
	return 0
}

// --- the status register ---

func (c *CPU) setSR(v uint16) {
	v &= 0xA71F
	if (v^c.SR)&FlagS != 0 {
		c.A[7], c.OtherSP = c.OtherSP, c.A[7]
	}
	c.SR = v
}

func (c *CPU) flag(f uint16) bool { return c.SR&f != 0 }

func (c *CPU) setFlag(f uint16, on bool) {
	if on {
		c.SR |= f
	} else {
		c.SR &^= f
	}
}

// setNZ sets N and Z from a result and clears V and C.
func (c *CPU) setNZ(v uint32, sz int) {
	c.SR &^= FlagN | FlagZ | FlagV | FlagC
	if v&mask(sz) == 0 {
		c.SR |= FlagZ
	}
	if v&msb(sz) != 0 {
		c.SR |= FlagN
	}
}

func (c *CPU) cond(cc uint32) bool {
	n, z, v, cf := c.flag(FlagN), c.flag(FlagZ), c.flag(FlagV), c.flag(FlagC)
	switch cc & 15 {
	case 0:
		return true
	case 1:
		return false
	case 2:
		return !cf && !z
	case 3:
		return cf || z
	case 4:
		return !cf
	case 5:
		return cf
	case 6:
		return !z
	case 7:
		return z
	case 8:
		return !v
	case 9:
		return v
	case 10:
		return !n
	case 11:
		return n
	case 12:
		return n == v
	case 13:
		return n != v
	case 14:
		return !z && n == v
	}
	return z || n != v
}

// --- effective addresses ---

type opKind uint8

const (
	okD opKind = iota // a data register
	okA               // an address register
	okM               // memory
	okI               // an immediate
)

type operand struct {
	kind opKind
	code bool // memory read relative to the program counter
	reg  int
	addr uint32
	imm  uint32
}

// index reads a brief extension word: displacement plus an index register.
func (c *CPU) index(base uint32) uint32 {
	ext := c.fetch16()
	r := int(ext >> 12 & 7)
	var x uint32
	if ext&0x8000 != 0 {
		x = c.A[r]
	} else {
		x = c.D[r]
	}
	if ext&0x800 == 0 {
		x = sext(x, 2)
	}
	c.cyc += 2
	return base + x + sext(ext&0xFF, 1)
}

// ea decodes an effective address (mode, reg) of an operand of sz bytes,
// doing its increments and fetching its extension words.
func (c *CPU) ea(mode, reg uint32, sz int) operand {
	r := int(reg & 7)
	switch mode & 7 {
	case 0:
		return operand{kind: okD, reg: r}
	case 1:
		return operand{kind: okA, reg: r}
	case 2:
		return operand{kind: okM, addr: c.A[r]}
	case 3:
		a := c.A[r]
		step := uint32(sz)
		if sz == 1 && r == 7 {
			step = 2
		}
		c.A[r] += step
		return operand{kind: okM, addr: a}
	case 4:
		step := uint32(sz)
		if sz == 1 && r == 7 {
			step = 2
		}
		c.A[r] -= step
		c.cyc += 2
		return operand{kind: okM, addr: c.A[r]}
	case 5:
		base := c.A[r]
		return operand{kind: okM, addr: base + sext(c.fetch16(), 2)}
	case 6:
		return operand{kind: okM, addr: c.index(c.A[r])}
	}
	switch r {
	case 0:
		return operand{kind: okM, addr: sext(c.fetch16(), 2)}
	case 1:
		return operand{kind: okM, addr: c.fetch32()}
	case 2:
		base := c.PC
		return operand{kind: okM, code: true, addr: base + sext(c.fetch16(), 2)}
	case 3:
		return operand{kind: okM, code: true, addr: c.index(c.PC)}
	case 4:
		switch sz {
		case 1:
			return operand{kind: okI, imm: c.fetch16() & 0xFF}
		case 2:
			return operand{kind: okI, imm: c.fetch16()}
		}
		return operand{kind: okI, imm: c.fetch32()}
	}
	c.Bad++
	return operand{kind: okI}
}

func (c *CPU) rd(o operand, sz int) uint32 {
	switch o.kind {
	case okD:
		return c.D[o.reg] & mask(sz)
	case okA:
		return c.A[o.reg] & mask(sz)
	case okI:
		return o.imm & mask(sz)
	}
	if o.code && c.Code != nil {
		switch sz {
		case 1:
			return c.code16(o.addr) >> (8 * (^o.addr & 1)) & 0xFF
		case 2:
			return c.code16(o.addr)
		}
		return c.code16(o.addr)<<16 | c.code16(o.addr+2)
	}
	switch sz {
	case 1:
		return c.read8(o.addr)
	case 2:
		return c.read16(o.addr)
	}
	return c.read32(o.addr)
}

func (c *CPU) wr(o operand, sz int, v uint32) {
	switch o.kind {
	case okD:
		m := mask(sz)
		c.D[o.reg] = c.D[o.reg]&^m | v&m
	case okA:
		c.A[o.reg] = sext(v, sz)
	case okM:
		switch sz {
		case 1:
			c.write8(o.addr, v)
		case 2:
			c.write16(o.addr, v)
		default:
			c.write32(o.addr, v)
		}
	}
}

// --- exceptions ---

// Exception vectors.
const (
	VecIllegal   = 4
	VecZeroDiv   = 5
	VecCHK       = 6
	VecTRAPV     = 7
	VecPrivilege = 8
	VecTrace     = 9
	VecLineA     = 10
	VecLineF     = 11
	VecSpurious  = 24
	VecTrap0     = 32
)

func (c *CPU) exception(vec int) {
	sr := c.SR
	c.setSR((sr | FlagS) &^ FlagT)
	c.push32(c.PC)
	c.push16(uint32(sr))
	c.PC = c.read32(uint32(vec) * 4)
	c.cyc += 18
}

func (c *CPU) privileged() bool {
	if c.SR&FlagS == 0 {
		c.PC -= 2
		c.exception(VecPrivilege)
		return false
	}
	return true
}

// Step runs one instruction (or takes an interrupt) and returns its clocks.
func (c *CPU) Step() int {
	c.cyc = 0
	level := c.IPL
	mask := int(c.SR >> 8 & 7)
	nmi := level == 7 && !c.lastNMI
	c.lastNMI = level == 7
	if level > mask || nmi {
		c.Stopped = false
		vec := VecSpurious + level
		if c.Ack != nil {
			if v := c.Ack(level); v >= 0 {
				vec = v
			}
		}
		sr := c.SR
		c.exception(vec)
		c.SR = c.SR&^0x0700 | uint16(level)<<8
		_ = sr
		c.cyc += 10
		c.Cycles += uint64(c.cyc)
		return c.cyc
	}
	if c.Stopped {
		c.Cycles += 4
		return 4
	}
	trace := c.SR&FlagT != 0
	op := c.fetch16()
	c.exec(op)
	if trace {
		c.exception(VecTrace)
	}
	c.Cycles += uint64(c.cyc)
	return c.cyc
}

// --- arithmetic helpers ---

func (c *CPU) add(d, s uint32, sz int, x uint32, keepZ bool) uint32 {
	m := mask(sz)
	r := (d + s + x) & m
	hi := msb(sz)
	carry := ((s & d) | (^r & (s | d))) & hi
	over := ((s ^ r) & (d ^ r)) & hi
	z := c.SR & FlagZ
	c.SR &^= FlagX | FlagN | FlagZ | FlagV | FlagC
	if carry != 0 {
		c.SR |= FlagC | FlagX
	}
	if over != 0 {
		c.SR |= FlagV
	}
	if r&hi != 0 {
		c.SR |= FlagN
	}
	if keepZ {
		if r == 0 {
			c.SR |= z
		}
	} else if r == 0 {
		c.SR |= FlagZ
	}
	return r
}

// sub computes d - s - x; setX false for CMP (X is left alone).
func (c *CPU) sub(d, s uint32, sz int, x uint32, keepZ, setX bool) uint32 {
	m := mask(sz)
	r := (d - s - x) & m
	hi := msb(sz)
	borrow := ((s &^ d) | (r &^ d) | (s & r)) & hi
	over := ((s ^ d) & (r ^ d)) & hi
	z := c.SR & FlagZ
	clr := uint16(FlagN | FlagZ | FlagV | FlagC)
	if setX {
		clr |= FlagX
	}
	c.SR &^= clr
	if borrow != 0 {
		c.SR |= FlagC
		if setX {
			c.SR |= FlagX
		}
	}
	if over != 0 {
		c.SR |= FlagV
	}
	if r&hi != 0 {
		c.SR |= FlagN
	}
	if keepZ {
		if r == 0 {
			c.SR |= z
		}
	} else if r == 0 {
		c.SR |= FlagZ
	}
	return r
}

func (c *CPU) xbit() uint32 {
	if c.SR&FlagX != 0 {
		return 1
	}
	return 0
}

func (c *CPU) abcd(d, s uint32) uint32 {
	x := c.xbit()
	lo := (s & 0xF) + (d & 0xF) + x
	r := (s & 0xF0) + (d & 0xF0) + lo
	if lo > 9 {
		r += 6
	}
	carry := r > 0x99
	if carry {
		r -= 0xA0
	}
	r &= 0xFF
	c.setFlag(FlagC|FlagX, carry)
	if r != 0 {
		c.SR &^= FlagZ
	}
	c.setFlag(FlagN, r&0x80 != 0)
	return r
}

func (c *CPU) sbcd(d, s uint32) uint32 {
	x := int32(c.xbit())
	lo := int32(d&0xF) - int32(s&0xF) - x
	r := int32(d&0xF0) - int32(s&0xF0) + lo
	if lo < 0 {
		r -= 6
	}
	borrow := r < 0
	if borrow {
		r -= 0x60
	}
	v := uint32(r) & 0xFF
	c.setFlag(FlagC|FlagX, borrow)
	if v != 0 {
		c.SR &^= FlagZ
	}
	c.setFlag(FlagN, v&0x80 != 0)
	return v
}

// --- the instructions ---

func (c *CPU) exec(op uint32) {
	switch op >> 12 {
	case 0:
		c.line0(op)
	case 1, 2, 3:
		c.move(op)
	case 4:
		c.line4(op)
	case 5:
		c.line5(op)
	case 6:
		c.branch(op)
	case 7:
		if op&0x100 != 0 {
			c.illegal()
			return
		}
		v := sext(op&0xFF, 1)
		c.D[op>>9&7] = v
		c.setNZ(v, 4)
	case 8:
		c.line8(op)
	case 9, 0xD:
		c.addSub(op)
	case 0xA:
		c.PC -= 2
		c.exception(VecLineA)
	case 0xB:
		c.lineB(op)
	case 0xC:
		c.lineC(op)
	case 0xE:
		c.shift(op)
	case 0xF:
		c.PC -= 2
		c.exception(VecLineF)
	}
}

func (c *CPU) illegal() {
	c.Bad++
	c.PC -= 2
	c.exception(VecIllegal)
}

func (c *CPU) line0(op uint32) {
	mode, reg := op>>3&7, op&7
	if op&0x100 != 0 {
		if mode == 1 { // MOVEP
			c.movep(op)
			return
		}
		c.bitOp(op>>6&3, c.D[op>>9&7], mode, reg)
		return
	}
	kind := op >> 9 & 7
	if kind == 4 { // static bit operation
		bit := c.fetch16()
		c.bitOp(op>>6&3, bit, mode, reg)
		return
	}
	sz := size(op >> 6)
	if sz == 0 {
		c.illegal()
		return
	}
	// to CCR / SR
	if mode == 7 && reg == 4 && (kind == 0 || kind == 1 || kind == 5) {
		imm := c.fetch16()
		var v uint16
		if sz == 1 {
			v = uint16(imm & 0xFF)
		} else {
			if !c.privileged() {
				return
			}
			v = uint16(imm)
		}
		cur := c.SR
		if sz == 1 {
			cur &= 0xFF
		}
		var r uint16
		switch kind {
		case 0:
			r = cur | v
		case 1:
			r = cur & v
		default:
			r = cur ^ v
		}
		if sz == 1 {
			c.SR = c.SR&0xFF00 | r&0x1F
		} else {
			c.setSR(r)
		}
		c.cyc += 8
		return
	}
	var imm uint32
	if sz == 4 {
		imm = c.fetch32()
	} else {
		imm = c.fetch16() & mask(sz)
	}
	o := c.ea(mode, reg, sz)
	d := c.rd(o, sz)
	switch kind {
	case 0:
		r := d | imm
		c.setNZ(r, sz)
		c.wr(o, sz, r)
	case 1:
		r := d & imm
		c.setNZ(r, sz)
		c.wr(o, sz, r)
	case 2:
		c.wr(o, sz, c.sub(d, imm, sz, 0, false, true))
	case 3:
		c.wr(o, sz, c.add(d, imm, sz, 0, false))
	case 5:
		r := d ^ imm
		c.setNZ(r, sz)
		c.wr(o, sz, r)
	case 6:
		c.sub(d, imm, sz, 0, false, false)
		if c.Cmpi != nil && sz == 4 && mode == 0 {
			c.Cmpi(reg, imm)
		}
	default:
		c.illegal()
	}
	if o.kind == okD && sz == 4 {
		c.cyc += 4
	}
}

// bitOp runs BTST/BCHG/BCLR/BSET (t) on bit of the operand at (mode, reg).
func (c *CPU) bitOp(t, bit, mode, reg uint32) {
	if mode == 0 {
		b := bit & 31
		v := c.D[reg]
		c.setFlag(FlagZ, v>>b&1 == 0)
		switch t {
		case 1:
			v ^= 1 << b
		case 2:
			v &^= 1 << b
		case 3:
			v |= 1 << b
		}
		c.D[reg] = v
		if t != 0 {
			c.cyc += 4
		}
		return
	}
	b := bit & 7
	o := c.ea(mode, reg, 1)
	v := c.rd(o, 1)
	c.setFlag(FlagZ, v>>b&1 == 0)
	switch t {
	case 0:
		return
	case 1:
		v ^= 1 << b
	case 2:
		v &^= 1 << b
	case 3:
		v |= 1 << b
	}
	c.wr(o, 1, v)
}

func (c *CPU) movep(op uint32) {
	dn := op >> 9 & 7
	a := c.A[op&7] + sext(c.fetch16(), 2)
	switch op >> 6 & 7 {
	case 4: // word, memory to register
		v := c.read8(a)<<8 | c.read8(a+2)
		c.D[dn] = c.D[dn]&0xFFFF0000 | v
	case 5: // long, memory to register
		c.D[dn] = c.read8(a)<<24 | c.read8(a+2)<<16 | c.read8(a+4)<<8 | c.read8(a+6)
	case 6:
		v := c.D[dn]
		c.write8(a, v>>8)
		c.write8(a+2, v)
	case 7:
		v := c.D[dn]
		c.write8(a, v>>24)
		c.write8(a+2, v>>16)
		c.write8(a+4, v>>8)
		c.write8(a+6, v)
	}
}

func (c *CPU) move(op uint32) {
	var sz int
	switch op >> 12 {
	case 1:
		sz = 1
	case 3:
		sz = 2
	default:
		sz = 4
	}
	src := c.ea(op>>3&7, op&7, sz)
	v := c.rd(src, sz)
	dmode := op >> 6 & 7
	if dmode == 1 { // MOVEA
		c.A[op>>9&7] = sext(v, sz)
		return
	}
	dst := c.ea(dmode, op>>9&7, sz)
	c.setNZ(v, sz)
	c.wr(dst, sz, v)
}

func (c *CPU) line4(op uint32) {
	mode, reg := op>>3&7, op&7
	if op&0x1C0 == 0x1C0 { // LEA
		o := c.ea(mode, reg, 4)
		c.A[op>>9&7] = o.addr
		return
	}
	if op&0x1C0 == 0x180 { // CHK.W
		o := c.ea(mode, reg, 2)
		bound := int16(c.rd(o, 2))
		v := int16(c.D[op>>9&7])
		c.cyc += 6
		if v < 0 {
			c.SR |= FlagN
			c.exception(VecCHK)
		} else if v > bound {
			c.SR &^= FlagN
			c.exception(VecCHK)
		}
		return
	}
	switch op >> 8 & 0xF {
	case 0x0: // NEGX / MOVE from SR
		if op&0xC0 == 0xC0 {
			o := c.ea(mode, reg, 2)
			c.wr(o, 2, uint32(c.SR))
			return
		}
		sz := size(op >> 6)
		o := c.ea(mode, reg, sz)
		c.wr(o, sz, c.sub(0, c.rd(o, sz), sz, c.xbit(), true, true))
		return
	case 0x2: // CLR
		sz := size(op >> 6)
		if sz == 0 {
			c.illegal()
			return
		}
		o := c.ea(mode, reg, sz)
		if o.kind == okM {
			c.rd(o, sz) // the 68000 reads before clearing
		}
		c.wr(o, sz, 0)
		c.setNZ(0, sz)
		return
	case 0x4: // NEG / MOVE to CCR
		if op&0xC0 == 0xC0 {
			o := c.ea(mode, reg, 2)
			c.SR = c.SR&0xFF00 | uint16(c.rd(o, 2))&0x1F
			return
		}
		sz := size(op >> 6)
		o := c.ea(mode, reg, sz)
		c.wr(o, sz, c.sub(0, c.rd(o, sz), sz, 0, false, true))
		return
	case 0x6: // NOT / MOVE to SR
		if op&0xC0 == 0xC0 {
			if !c.privileged() {
				return
			}
			o := c.ea(mode, reg, 2)
			c.setSR(uint16(c.rd(o, 2)))
			return
		}
		sz := size(op >> 6)
		o := c.ea(mode, reg, sz)
		r := ^c.rd(o, sz) & mask(sz)
		c.setNZ(r, sz)
		c.wr(o, sz, r)
		return
	case 0x8:
		switch op >> 6 & 3 {
		case 0: // NBCD
			o := c.ea(mode, reg, 1)
			v := c.rd(o, 1)
			c.wr(o, 1, c.sbcd(0, v))
		case 1:
			if mode == 0 { // SWAP
				v := c.D[reg]
				v = v<<16 | v>>16
				c.D[reg] = v
				c.setNZ(v, 4)
				return
			}
			o := c.ea(mode, reg, 4) // PEA
			c.push32(o.addr)
		case 2, 3:
			if mode == 0 { // EXT
				if op&0x40 == 0 {
					v := sext(c.D[reg]&0xFF, 1) & 0xFFFF
					c.D[reg] = c.D[reg]&0xFFFF0000 | v
					c.setNZ(v, 2)
				} else {
					v := sext(c.D[reg]&0xFFFF, 2)
					c.D[reg] = v
					c.setNZ(v, 4)
				}
				return
			}
			c.movemOut(op)
		}
		return
	case 0xA:
		if op == 0x4AFC {
			c.illegal()
			return
		}
		if op&0xC0 == 0xC0 { // TAS
			o := c.ea(mode, reg, 1)
			v := c.rd(o, 1)
			c.setNZ(v, 1)
			c.wr(o, 1, v|0x80)
			return
		}
		sz := size(op >> 6) // TST
		o := c.ea(mode, reg, sz)
		c.setNZ(c.rd(o, sz), sz)
		return
	case 0xC:
		if op&0x80 != 0 {
			c.movemIn(op)
			return
		}
		c.illegal()
		return
	case 0xE:
		c.line4E(op)
		return
	}
	c.illegal()
}

func (c *CPU) line4E(op uint32) {
	mode, reg := op>>3&7, op&7
	switch {
	case op&0xFFF0 == 0x4E40: // TRAP
		c.exception(VecTrap0 + int(op&15))
	case op&0xFFF8 == 0x4E50: // LINK
		disp := sext(c.fetch16(), 2)
		c.push32(c.A[reg])
		c.A[reg] = c.A[7]
		c.A[7] += disp
	case op&0xFFF8 == 0x4E58: // UNLK
		c.A[7] = c.A[reg]
		c.A[reg] = c.pop32()
	case op&0xFFF8 == 0x4E60: // MOVE An,USP
		if c.privileged() {
			c.OtherSP = c.A[reg]
		}
	case op&0xFFF8 == 0x4E68: // MOVE USP,An
		if c.privileged() {
			c.A[reg] = c.OtherSP
		}
	case op == 0x4E70: // RESET
		if c.privileged() {
			c.cyc += 128
		}
	case op == 0x4E71: // NOP
	case op == 0x4E72: // STOP
		if c.privileged() {
			v := c.fetch16()
			c.setSR(uint16(v))
			c.Stopped = true
		}
	case op == 0x4E73: // RTE
		if c.privileged() {
			sr := c.pop16()
			c.PC = c.pop32()
			c.setSR(uint16(sr))
			if c.Rte != nil {
				c.Rte()
			}
		}
	case op == 0x4E75: // RTS
		c.PC = c.pop32()
	case op == 0x4E76: // TRAPV
		if c.SR&FlagV != 0 {
			c.exception(VecTRAPV)
		}
	case op == 0x4E77: // RTR
		ccr := c.pop16()
		c.SR = c.SR&0xFF00 | uint16(ccr)&0x1F
		c.PC = c.pop32()
	case op&0xFFC0 == 0x4E80: // JSR
		o := c.ea(mode, reg, 4)
		c.push32(c.PC)
		c.PC = o.addr
	case op&0xFFC0 == 0x4EC0: // JMP
		o := c.ea(mode, reg, 4)
		c.PC = o.addr
	default:
		c.illegal()
	}
}

// movemOut is MOVEM registers to memory.
func (c *CPU) movemOut(op uint32) {
	sz := 2
	if op&0x40 != 0 {
		sz = 4
	}
	list := c.fetch16()
	mode, reg := op>>3&7, op&7
	if mode == 4 { // -(An): the list is reversed, stored downwards
		a := c.A[reg]
		for i := 0; i < 16; i++ {
			if list>>uint(i)&1 == 0 {
				continue
			}
			r := 15 - i // bit 0 is A7
			var v uint32
			if r >= 8 {
				v = c.A[r-8]
			} else {
				v = c.D[r]
			}
			a -= uint32(sz)
			if sz == 2 {
				c.write16(a, v)
			} else {
				c.write32(a, v)
			}
		}
		c.A[reg] = a
		return
	}
	o := c.ea(mode, reg, sz)
	a := o.addr
	for i := 0; i < 16; i++ {
		if list>>uint(i)&1 == 0 {
			continue
		}
		var v uint32
		if i >= 8 {
			v = c.A[i-8]
		} else {
			v = c.D[i]
		}
		if sz == 2 {
			c.write16(a, v)
		} else {
			c.write32(a, v)
		}
		a += uint32(sz)
	}
}

// movemIn is MOVEM memory to registers (words are sign-extended).
func (c *CPU) movemIn(op uint32) {
	sz := 2
	if op&0x40 != 0 {
		sz = 4
	}
	list := c.fetch16()
	mode, reg := op>>3&7, op&7
	var a uint32
	read := c.read16
	if mode == 3 {
		a = c.A[reg]
	} else {
		o := c.ea(mode, reg, sz)
		a = o.addr
		if o.code {
			read = c.code16
		}
	}
	for i := 0; i < 16; i++ {
		if list>>uint(i)&1 == 0 {
			continue
		}
		var v uint32
		if sz == 2 {
			v = sext(read(a), 2)
		} else {
			v = read(a)<<16 | read(a+2)
		}
		if i >= 8 {
			c.A[i-8] = v
		} else {
			c.D[i] = v
		}
		a += uint32(sz)
	}
	read(a) // the 68000 reads one word more
	if mode == 3 {
		c.A[reg] = a
	}
}

func (c *CPU) line5(op uint32) {
	mode, reg := op>>3&7, op&7
	if op&0xC0 == 0xC0 {
		cc := op >> 8 & 15
		if mode == 1 { // DBcc
			disp := sext(c.fetch16(), 2)
			if c.cond(cc) {
				c.cyc += 4
				return
			}
			v := (c.D[reg] - 1) & 0xFFFF
			c.D[reg] = c.D[reg]&0xFFFF0000 | v
			if v != 0xFFFF {
				c.PC = c.PC - 2 + disp
				c.cyc += 2
			} else {
				c.cyc += 6
			}
			return
		}
		o := c.ea(mode, reg, 1) // Scc
		var v uint32
		if c.cond(cc) {
			v = 0xFF
			if mode == 0 {
				c.cyc += 2
			}
		}
		c.wr(o, 1, v)
		return
	}
	sz := size(op >> 6)
	q := op >> 9 & 7
	if q == 0 {
		q = 8
	}
	if mode == 1 { // to an address register: whole register, no flags
		if op&0x100 != 0 {
			c.A[reg] -= q
		} else {
			c.A[reg] += q
		}
		c.cyc += 4
		return
	}
	o := c.ea(mode, reg, sz)
	d := c.rd(o, sz)
	if op&0x100 != 0 {
		c.wr(o, sz, c.sub(d, q, sz, 0, false, true))
	} else {
		c.wr(o, sz, c.add(d, q, sz, 0, false))
	}
	if o.kind == okD && sz == 4 {
		c.cyc += 4
	}
}

func (c *CPU) branch(op uint32) {
	cc := op >> 8 & 15
	base := c.PC
	disp := sext(op&0xFF, 1)
	if op&0xFF == 0 {
		disp = sext(c.fetch16(), 2)
	}
	switch cc {
	case 1: // BSR
		c.push32(c.PC)
		c.PC = base + disp
		c.cyc += 2
		return
	}
	if c.cond(cc) {
		c.PC = base + disp
		c.cyc += 2
	} else if op&0xFF != 0 {
		c.cyc += 4
	}
}

// line8 is OR, DIVU, DIVS and SBCD.
func (c *CPU) line8(op uint32) {
	mode, reg := op>>3&7, op&7
	dn := op >> 9 & 7
	opmode := op >> 6 & 7
	switch opmode {
	case 3:
		c.divu(dn, c.rd(c.ea(mode, reg, 2), 2))
		return
	case 7:
		c.divs(dn, c.rd(c.ea(mode, reg, 2), 2))
		return
	}
	if opmode == 4 && mode <= 1 { // SBCD
		if mode == 0 {
			c.D[dn] = c.D[dn]&^0xFF | c.sbcd(c.D[dn]&0xFF, c.D[reg]&0xFF)
		} else {
			c.A[reg] -= stepFor(reg)
			s := c.read8(c.A[reg])
			c.A[dn] -= stepFor(dn)
			d := c.read8(c.A[dn])
			c.write8(c.A[dn], c.sbcd(d, s))
		}
		return
	}
	c.logic(op, func(a, b uint32) uint32 { return a | b })
}

func stepFor(r uint32) uint32 {
	if r == 7 {
		return 2
	}
	return 1
}

// logic runs OR/AND (op's opmode picks the direction and size).
func (c *CPU) logic(op uint32, f func(a, b uint32) uint32) {
	mode, reg := op>>3&7, op&7
	dn := op >> 9 & 7
	sz := size(op >> 6)
	if op&0x100 == 0 { // <ea> op Dn -> Dn
		s := c.rd(c.ea(mode, reg, sz), sz)
		r := f(c.D[dn]&mask(sz), s)
		c.setNZ(r, sz)
		c.D[dn] = c.D[dn]&^mask(sz) | r&mask(sz)
		if sz == 4 {
			c.cyc += 4
		}
		return
	}
	o := c.ea(mode, reg, sz)
	r := f(c.rd(o, sz), c.D[dn]&mask(sz))
	c.setNZ(r, sz)
	c.wr(o, sz, r)
}

func (c *CPU) divu(dn, src uint32) {
	src &= 0xFFFF
	if src == 0 {
		c.exception(VecZeroDiv)
		return
	}
	c.cyc += 136
	d := c.D[dn]
	q := d / src
	if q > 0xFFFF {
		c.SR |= FlagV
		c.SR &^= FlagC
		return
	}
	rem := d % src
	c.D[dn] = rem<<16 | q
	c.setNZ(q, 2)
}

func (c *CPU) divs(dn, src uint32) {
	s := int32(int16(src))
	if s == 0 {
		c.exception(VecZeroDiv)
		return
	}
	c.cyc += 154
	d := int32(c.D[dn])
	if d == -0x80000000 && s == -1 {
		c.SR |= FlagV
		c.SR &^= FlagC
		return
	}
	q := d / s
	if q > 32767 || q < -32768 {
		c.SR |= FlagV
		c.SR &^= FlagC
		return
	}
	rem := d % s
	c.D[dn] = uint32(rem)<<16 | uint32(q)&0xFFFF
	c.setNZ(uint32(q), 2)
}

// addSub is ADD/ADDA/ADDX (line D) and SUB/SUBA/SUBX (line 9).
func (c *CPU) addSub(op uint32) {
	isAdd := op>>12 == 0xD
	mode, reg := op>>3&7, op&7
	rn := op >> 9 & 7
	opmode := op >> 6 & 7
	if opmode == 3 || opmode == 7 { // ADDA/SUBA
		sz := 2
		if opmode == 7 {
			sz = 4
		}
		s := sext(c.rd(c.ea(mode, reg, sz), sz), sz)
		if isAdd {
			c.A[rn] += s
		} else {
			c.A[rn] -= s
		}
		c.cyc += 4
		return
	}
	sz := size(opmode)
	if opmode >= 4 && mode <= 1 { // ADDX/SUBX
		var s, d uint32
		if mode == 0 {
			s, d = c.D[reg]&mask(sz), c.D[rn]&mask(sz)
		} else {
			c.A[reg] -= stepSize(reg, sz)
			s = c.rd(operand{kind: okM, addr: c.A[reg]}, sz)
			c.A[rn] -= stepSize(rn, sz)
			d = c.rd(operand{kind: okM, addr: c.A[rn]}, sz)
		}
		var r uint32
		if isAdd {
			r = c.add(d, s, sz, c.xbit(), true)
		} else {
			r = c.sub(d, s, sz, c.xbit(), true, true)
		}
		if mode == 0 {
			c.D[rn] = c.D[rn]&^mask(sz) | r
		} else {
			c.wr(operand{kind: okM, addr: c.A[rn]}, sz, r)
		}
		return
	}
	if opmode < 4 { // <ea> op Dn -> Dn
		s := c.rd(c.ea(mode, reg, sz), sz)
		d := c.D[rn] & mask(sz)
		var r uint32
		if isAdd {
			r = c.add(d, s, sz, 0, false)
		} else {
			r = c.sub(d, s, sz, 0, false, true)
		}
		c.D[rn] = c.D[rn]&^mask(sz) | r
		if sz == 4 {
			c.cyc += 4
		}
		return
	}
	o := c.ea(mode, reg, sz)
	d := c.rd(o, sz)
	s := c.D[rn] & mask(sz)
	if isAdd {
		c.wr(o, sz, c.add(d, s, sz, 0, false))
	} else {
		c.wr(o, sz, c.sub(d, s, sz, 0, false, true))
	}
}

func stepSize(r uint32, sz int) uint32 {
	if sz == 1 && r == 7 {
		return 2
	}
	return uint32(sz)
}

// lineB is CMP, CMPA, CMPM and EOR.
func (c *CPU) lineB(op uint32) {
	mode, reg := op>>3&7, op&7
	rn := op >> 9 & 7
	opmode := op >> 6 & 7
	switch {
	case opmode == 3 || opmode == 7: // CMPA
		sz := 2
		if opmode == 7 {
			sz = 4
		}
		s := sext(c.rd(c.ea(mode, reg, sz), sz), sz)
		c.sub(c.A[rn], s, 4, 0, false, false)
		c.cyc += 2
	case opmode < 3: // CMP
		sz := size(opmode)
		s := c.rd(c.ea(mode, reg, sz), sz)
		c.sub(c.D[rn]&mask(sz), s, sz, 0, false, false)
		if sz == 4 {
			c.cyc += 2
		}
	case mode == 1: // CMPM
		sz := size(opmode)
		s := c.rd(c.ea(3, reg, sz), sz)
		d := c.rd(c.ea(3, rn, sz), sz)
		c.sub(d, s, sz, 0, false, false)
	default: // EOR
		sz := size(opmode)
		o := c.ea(mode, reg, sz)
		r := c.rd(o, sz) ^ c.D[rn]&mask(sz)
		c.setNZ(r, sz)
		c.wr(o, sz, r)
		if o.kind == okD && sz == 4 {
			c.cyc += 4
		}
	}
}

// lineC is AND, MULU, MULS, ABCD and EXG.
func (c *CPU) lineC(op uint32) {
	mode, reg := op>>3&7, op&7
	rn := op >> 9 & 7
	opmode := op >> 6 & 7
	switch {
	case opmode == 3: // MULU
		s := c.rd(c.ea(mode, reg, 2), 2)
		r := (c.D[rn] & 0xFFFF) * s
		c.D[rn] = r
		c.setNZ(r, 4)
		c.cyc += 38 + 2*popcount16(s)
		return
	case opmode == 7: // MULS
		s := c.rd(c.ea(mode, reg, 2), 2)
		r := uint32(int32(int16(c.D[rn])) * int32(int16(s)))
		c.D[rn] = r
		c.setNZ(r, 4)
		c.cyc += 38 + 2*popcount16(s^(s<<1))
		return
	case opmode == 4 && mode <= 1: // ABCD
		if mode == 0 {
			c.D[rn] = c.D[rn]&^0xFF | c.abcd(c.D[rn]&0xFF, c.D[reg]&0xFF)
		} else {
			c.A[reg] -= stepFor(reg)
			s := c.read8(c.A[reg])
			c.A[rn] -= stepFor(rn)
			d := c.read8(c.A[rn])
			c.write8(c.A[rn], c.abcd(d, s))
		}
		return
	case opmode == 5 && mode == 0: // EXG Dx,Dy
		c.D[rn], c.D[reg] = c.D[reg], c.D[rn]
		c.cyc += 2
		return
	case opmode == 5 && mode == 1: // EXG Ax,Ay
		c.A[rn], c.A[reg] = c.A[reg], c.A[rn]
		c.cyc += 2
		return
	case opmode == 6 && mode == 1: // EXG Dx,Ay
		c.D[rn], c.A[reg] = c.A[reg], c.D[rn]
		c.cyc += 2
		return
	}
	c.logic(op, func(a, b uint32) uint32 { return a & b })
}

func popcount16(v uint32) int {
	n := 0
	for v &= 0xFFFF; v != 0; v &= v - 1 {
		n++
	}
	return n
}

// shift runs the shifts and rotates (register and memory forms).
func (c *CPU) shift(op uint32) {
	var sz, cnt int
	var o operand
	var v uint32
	kind := op >> 3 & 3
	left := op&0x100 != 0
	if op&0xC0 == 0xC0 { // memory: one place, a word
		kind = op >> 9 & 3
		sz, cnt = 2, 1
		o = c.ea(op>>3&7, op&7, 2)
		v = c.rd(o, 2)
	} else {
		sz = size(op >> 6)
		if op&0x20 != 0 {
			cnt = int(c.D[op>>9&7] & 63)
		} else {
			cnt = int(op >> 9 & 7)
			if cnt == 0 {
				cnt = 8
			}
		}
		o = operand{kind: okD, reg: int(op & 7)}
		v = c.D[op&7] & mask(sz)
		c.cyc += 2 + 2*cnt
		if sz == 4 {
			c.cyc += 2
		}
	}
	m := mask(sz)
	hi := msb(sz)
	bits := uint(sz * 8)
	x := c.SR&FlagX != 0
	carry := false
	over := false
	switch kind {
	case 0, 1: // AS, LS
		if cnt == 0 {
			break
		}
		if left {
			for i := 0; i < cnt; i++ {
				carry = v&hi != 0
				nv := (v << 1) & m
				if kind == 0 && (nv^v)&hi != 0 {
					over = true
				}
				v = nv
			}
		} else {
			for i := 0; i < cnt; i++ {
				carry = v&1 != 0
				if kind == 0 {
					v = (v >> 1) | (v & hi)
				} else {
					v >>= 1
				}
			}
		}
		x = carry
	case 3: // RO
		if cnt == 0 {
			break
		}
		n := uint(cnt) % bits
		if left {
			v = (v<<n | v>>(bits-n)) & m
			carry = v&1 != 0
		} else {
			v = (v>>n | v<<(bits-n)) & m
			carry = v&hi != 0
		}
	case 2: // ROX
		for i := 0; i < cnt; i++ {
			if left {
				out := v&hi != 0
				v = (v << 1) & m
				if x {
					v |= 1
				}
				x = out
			} else {
				out := v&1 != 0
				v >>= 1
				if x {
					v |= hi
				}
				x = out
			}
		}
		carry = x
	}
	c.SR &^= FlagN | FlagZ | FlagV | FlagC
	if v&hi != 0 {
		c.SR |= FlagN
	}
	if v&m == 0 {
		c.SR |= FlagZ
	}
	if over {
		c.SR |= FlagV
	}
	if carry {
		c.SR |= FlagC
	}
	if kind != 3 && (cnt != 0 || kind == 2) {
		c.setFlag(FlagX, x)
	}
	c.wr(o, sz, v)
}
