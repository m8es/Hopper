// Package i960 is an Intel 80960KB processor core, as in Sega's Model 2
// arcade boards: the integer, branch, call and memory instructions, the
// floating-point unit (extended registers kept as float64), the register
// frames, the interrupt table and the interrupt control register. Written
// from Intel's i960 KA/KB programmer's reference.
package i960

import "math"

// Bus is the address space (little-endian).
type Bus interface {
	Read8(a uint32) uint8
	Read16(a uint32) uint16
	Read32(a uint32) uint32
	Write8(a uint32, v uint8)
	Write16(a uint32, v uint16)
	Write32(a uint32, v uint32)
}

// Register numbers: r0-r15 are the local registers, g0-g15 (16-31) the
// global ones.
const (
	rPFP = 0  // previous frame pointer (and return status)
	rSP  = 1  // stack pointer
	rRIP = 2  // return instruction pointer
	rG14 = 30 // bal's link register
	rFP  = 31 // g15, the frame pointer
)

// Process control bits.
const (
	pcSuper       = 1 << 1
	pcInterrupted = 1 << 13
)

// CPU is the processor.
type CPU struct {
	R  [32]uint32
	FP [4]float64 // fp0-fp3 (extended precision, kept as float64)
	IP uint32
	AC uint32 // arithmetic controls (condition code in bits 0-2)
	PC uint32 // process controls (priority in bits 16-20)
	TC uint32

	SAT, PRCB uint32
	ICR       uint32 // the interrupt control register: a vector per pin

	frames  [4]frame // the innermost callers' local registers, kept on the chip
	nframes int

	irq [4]bool // the INT0-INT3 pins (dedicated mode)

	Cycles uint64
	Bad    int    // unknown instructions met
	BadAt  uint32 // the last one's address

	bus Bus
	cur uint32 // the instruction being run

	// Trace, when set, sees each instruction before it runs (debugging).
	Trace func(ip, insn uint32)
}

// New makes a processor on bus; Reset starts it.
func New(bus Bus) *CPU {
	c := &CPU{bus: bus}
	return c
}

// Reset reads the initial memory image at address 0: the system address
// table, the processor control block and the first instruction.
func (c *CPU) Reset() {
	c.SAT = c.bus.Read32(0)
	c.PRCB = c.bus.Read32(4)
	c.IP = c.bus.Read32(12)
	c.PC = 0x001F2002 // priority 31, interrupted state, supervisor
	c.AC = 0
	c.ICR = 0xFF
	c.R = [32]uint32{}
	c.nframes = 0
	c.R[rFP] = c.bus.Read32(c.PRCB + 24) // the interrupt stack
	c.R[rSP] = c.R[rFP] + 64
}

// SetIRQ sets pin n's level (0-3).
func (c *CPU) SetIRQ(n int, on bool) { c.irq[n&3] = on }

// Priority is the current process priority (0-31).
func (c *CPU) Priority() int { return int(c.PC >> 16 & 31) }

// --- registers ---

func (c *CPU) cc() uint32          { return c.AC & 7 }
func (c *CPU) setCC(v uint32)      { c.AC = c.AC&^7 | v&7 }
func (c *CPU) reg(n uint32) uint32 { return c.R[n&31] }

func (c *CPU) setReg(n, v uint32) { c.R[n&31] = v }

// cmp sets the condition code from comparing a with b: less 100, equal
// 010, greater 001.
func (c *CPU) cmpU(a, b uint32) {
	switch {
	case a < b:
		c.setCC(4)
	case a == b:
		c.setCC(2)
	default:
		c.setCC(1)
	}
}

func (c *CPU) cmpS(a, b int32) {
	switch {
	case a < b:
		c.setCC(4)
	case a == b:
		c.setCC(2)
	default:
		c.setCC(1)
	}
}

// cond is whether the condition code meets mask (the low three bits of
// a branch's opcode): any of its bits, or, for mask 0, a code of 0.
func (c *CPU) cond(mask uint32) bool {
	if mask == 0 {
		return c.cc() == 0
	}
	return c.cc()&mask != 0
}

// --- frames ---

// frame is a saved set of local registers and the frame it belongs to.
type frame struct {
	fp uint32
	r  [16]uint32
}

// spill writes the local registers to the current frame in memory, and
// keeps the innermost four sets: Dead or Alive clears the memory its stack is
// in from a subroutine, and returns from it.
func (c *CPU) spill() {
	fp := c.R[rFP] &^ 15
	if c.nframes == len(c.frames) {
		copy(c.frames[:], c.frames[1:])
		c.nframes--
	}
	c.frames[c.nframes] = frame{fp, [16]uint32(c.R[:16])}
	c.nframes++
	for i := uint32(0); i < 16; i++ {
		c.bus.Write32(fp+4*i, c.R[i])
	}
}

// fill reads the local registers of the frame at fp.
func (c *CPU) fill(fp uint32) {
	if c.nframes > 0 {
		c.nframes--
		if f := &c.frames[c.nframes]; f.fp == fp {
			copy(c.R[:16], f.r[:])
			return
		}
		c.nframes = 0 // another stack
	}
	for i := uint32(0); i < 16; i++ {
		c.R[i] = c.bus.Read32(fp + 4*i)
	}
}

// call makes a new frame and goes to target; the caller's next
// instruction is kept in its r2.
func (c *CPU) call(target uint32) {
	c.R[rRIP] = c.IP
	c.spill()
	nfp := (c.R[rSP] + 63) &^ 63
	c.R[rPFP] = c.R[rFP]
	c.R[rFP] = nfp
	c.R[rSP] = nfp + 64
	c.IP = target
}

// ret returns from a frame by its return status (the low bits of pfp).
func (c *CPU) ret() {
	pfp := c.R[rPFP]
	switch pfp & 7 {
	case 7: // from an interrupt: the record is just below the frame
		x := c.R[rFP] - 16
		pc, ac := c.bus.Read32(x), c.bus.Read32(x+4)
		c.popFrame()
		c.AC = ac
		if c.PC&pcSuper != 0 { // only a supervisor may restore PC
			c.PC = pc
		}
	case 1: // from a fault: the record is below too
		x := c.R[rFP] - 16
		pc, ac := c.bus.Read32(x), c.bus.Read32(x+4)
		c.popFrame()
		c.AC = ac
		if c.PC&pcSuper != 0 {
			c.PC = pc
		}
	case 2, 3: // a supervisor return: the trace bit from pfp bit 0
		c.popFrame()
		c.PC &^= pcSuper | 1
		if pfp&1 != 0 {
			c.PC |= 1
		}
	default:
		c.popFrame()
	}
}

func (c *CPU) popFrame() {
	fp := c.R[rPFP] &^ 15
	c.R[rFP] = fp
	c.fill(fp)
	c.IP = c.R[rRIP]
}

// callSystem is calls: the system procedure table's entry n.
func (c *CPU) callSystem(n uint32) {
	tab := c.bus.Read32(c.SAT + 0x78) // the system procedure table (segment 2's base)
	e := c.bus.Read32(tab + 48 + 4*n)
	target := e &^ 3
	c.R[rRIP] = c.IP
	c.spill()
	sp := c.R[rSP]
	rs := uint32(0)
	if e&2 != 0 && c.PC&pcSuper == 0 { // to supervisor: the supervisor stack
		sp = c.bus.Read32(tab + 12)
		rs = 2 | c.PC&1
		c.PC |= pcSuper
	}
	nfp := (sp + 63) &^ 63
	c.R[rPFP] = c.R[rFP] | rs
	c.R[rFP] = nfp
	c.R[rSP] = nfp + 64
	c.IP = target
}

// --- interrupts ---

// interrupt takes vector at its priority (vector/8): a frame on the
// interrupt stack, its record (PC, AC, vector) just below the frame.
func (c *CPU) interrupt(vector uint32) {
	tab := c.bus.Read32(c.PRCB + 20)
	target := c.bus.Read32(tab + 36 + 4*(vector-8))
	c.R[rRIP] = c.IP // the interrupted instruction, for the return
	c.spill()
	sp := c.R[rSP]
	if c.PC&pcInterrupted == 0 {
		sp = c.bus.Read32(c.PRCB + 24)
	}
	sp = (sp + 63) &^ 63
	sp += 128 // room for the record
	c.bus.Write32(sp-16, c.PC)
	c.bus.Write32(sp-12, c.AC)
	c.bus.Write32(sp-8, vector)
	c.R[rPFP] = c.R[rFP] | 7
	c.R[rFP] = sp
	c.R[rSP] = sp + 64
	c.IP = target
	c.PC &^= 0x1F<<16 | 0x700
	c.PC |= (vector >> 3) << 16
	c.PC |= pcInterrupted | pcSuper
}

// pending takes the highest-priority pin whose priority beats the
// process's (priority 31 always does).
func (c *CPU) pending() bool {
	best, bv := -1, uint32(0)
	for n := 0; n < 4; n++ {
		if !c.irq[n] {
			continue
		}
		v := c.ICR >> (8 * n) & 0xFF
		if v < 8 {
			continue
		}
		p := int(v >> 3)
		if p > best {
			best, bv = p, v
		}
	}
	if best < 0 || best <= c.Priority() && best != 31 {
		return false
	}
	c.interrupt(bv)
	return true
}

// --- running ---

// Step runs one instruction (or takes an interrupt).
func (c *CPU) Step() {
	c.Cycles++
	if c.irq != [4]bool{} && c.pending() {
		return
	}
	c.cur = c.IP
	insn := c.bus.Read32(c.IP)
	if c.Trace != nil {
		c.Trace(c.IP, insn)
	}
	c.IP += 4
	switch op := insn >> 24; {
	case op < 0x20:
		c.ctrl(insn)
	case op < 0x40:
		c.cobr(insn)
	case op < 0x80:
		c.regOp(insn)
	default:
		c.mem(insn)
	}
}

func (c *CPU) bad(insn uint32) {
	c.Bad++
	c.BadAt = c.cur
}

// --- CTRL format ---

func (c *CPU) ctrl(insn uint32) {
	disp := uint32(int32(insn<<8) >> 8 &^ 3)
	target := c.cur + disp
	op := insn >> 24
	switch {
	case op == 0x08: // b
		c.IP = target
	case op == 0x09: // call
		c.call(target)
	case op == 0x0A: // ret
		c.ret()
	case op == 0x0B: // bal
		c.R[rG14] = c.IP
		c.IP = target
	case op >= 0x10 && op <= 0x17: // be, bne, ...
		if c.cond(op & 7) {
			c.IP = target
		}
	case op >= 0x18 && op <= 0x1F: // fault on condition: not taken here
		if c.cond(op & 7) {
			c.bad(insn)
		}
	default:
		c.bad(insn)
	}
}

// --- COBR format ---

func (c *CPU) cobr(insn uint32) {
	op := insn >> 24
	s1f := insn >> 19 & 31
	src1 := s1f
	if insn&(1<<13) == 0 {
		src1 = c.reg(s1f)
	}
	src2 := c.reg(insn >> 14 & 31)
	disp := uint32(int32(insn<<19) >> 19 &^ 3)
	target := c.cur + disp
	switch {
	case op >= 0x20 && op <= 0x27: // test: 1 if the condition holds
		v := uint32(0)
		if c.cond(op & 7) {
			v = 1
		}
		c.setReg(s1f, v)
	case op == 0x30 || op == 0x37: // bbc, bbs
		set := src2>>(src1&31)&1 != 0
		if set {
			c.setCC(2)
		} else {
			c.setCC(0)
		}
		if set == (op == 0x37) {
			c.IP = target
		}
	case op >= 0x31 && op <= 0x36: // cmpob*
		c.cmpU(src1, src2)
		if c.cond(op & 7) {
			c.IP = target
		}
	case op >= 0x38: // cmpib*
		c.cmpS(int32(src1), int32(src2))
		if c.cond(op & 7) {
			c.IP = target
		}
	default:
		c.bad(insn)
	}
}

// --- MEM format ---

// ea works out a MEM instruction's effective address, taking its
// displacement word from the instruction stream.
func (c *CPU) ea(insn uint32) uint32 {
	abase := c.reg(insn >> 14 & 31)
	if insn&(1<<12) == 0 { // MEMA
		off := insn & 0xFFF
		if insn&(1<<13) != 0 {
			return abase + off
		}
		return off
	}
	scale := insn >> 7 & 7
	index := c.reg(insn & 31)
	mode := insn >> 10 & 15
	disp := func() uint32 {
		d := c.bus.Read32(c.IP)
		c.IP += 4
		return d
	}
	switch mode {
	case 4:
		return abase
	case 5:
		d := disp()
		return c.cur + 8 + d
	case 7:
		return abase + index<<scale
	case 12:
		return disp()
	case 13:
		return abase + disp()
	case 14:
		return index<<scale + disp()
	case 15:
		return abase + index<<scale + disp()
	}
	c.bad(insn)
	return 0
}

func (c *CPU) mem(insn uint32) {
	op := insn >> 24
	r := insn >> 19 & 31
	a := c.ea(insn)
	b := c.bus
	switch op {
	case 0x80: // ldob
		c.setReg(r, uint32(b.Read8(a)))
	case 0x82: // stob
		b.Write8(a, uint8(c.reg(r)))
	case 0x84: // bx
		c.IP = a
	case 0x85: // balx
		c.setReg(r, c.IP)
		c.IP = a
	case 0x86: // callx
		c.call(a)
	case 0x88: // ldos
		c.setReg(r, uint32(b.Read16(a)))
	case 0x8A: // stos
		b.Write16(a, uint16(c.reg(r)))
	case 0x8C: // lda
		c.setReg(r, a)
	case 0x90: // ld
		c.setReg(r, b.Read32(a))
	case 0x92: // st
		b.Write32(a, c.reg(r))
	case 0x98: // ldl
		for i := uint32(0); i < 2; i++ {
			c.setReg(r+i, b.Read32(a+4*i))
		}
	case 0x9A: // stl
		for i := uint32(0); i < 2; i++ {
			b.Write32(a+4*i, c.reg(r+i))
		}
	case 0xA0: // ldt
		for i := uint32(0); i < 3; i++ {
			c.setReg(r+i, b.Read32(a+4*i))
		}
	case 0xA2: // stt
		for i := uint32(0); i < 3; i++ {
			b.Write32(a+4*i, c.reg(r+i))
		}
	case 0xB0: // ldq
		for i := uint32(0); i < 4; i++ {
			c.setReg(r+i, b.Read32(a+4*i))
		}
	case 0xB2: // stq
		for i := uint32(0); i < 4; i++ {
			b.Write32(a+4*i, c.reg(r+i))
		}
	case 0xC0: // ldib
		c.setReg(r, uint32(int32(int8(b.Read8(a)))))
	case 0xC2: // stib
		b.Write8(a, uint8(c.reg(r)))
	case 0xC8: // ldis
		c.setReg(r, uint32(int32(int16(b.Read16(a)))))
	case 0xCA: // stis
		b.Write16(a, uint16(c.reg(r)))
	default:
		c.bad(insn)
	}
}

// --- REG format ---

// operand fetches src1 or src2: a register, or with its mode bit a
// literal 0-31.
func (c *CPU) operand(f uint32, lit bool) uint32 {
	if lit {
		return f
	}
	return c.reg(f)
}

func (c *CPU) regOp(insn uint32) {
	op := insn>>24<<4 | insn>>7&15
	s1f, s2f, df := insn&31, insn>>14&31, insn>>19&31
	m1, m2, m3 := insn&(1<<11) != 0, insn&(1<<12) != 0, insn&(1<<13) != 0
	if op >= 0x674 && op < 0x700 || op >= 0x780 {
		c.float(op, s1f, s2f, df, m1, m2, m3, insn)
		return
	}
	s1 := c.operand(s1f, m1)
	s2 := c.operand(s2f, m2)
	set := func(v uint32) { c.setReg(df, v) }
	switch op {
	// logic
	case 0x580: // notbit
		set(s2 ^ 1<<(s1&31))
	case 0x581:
		set(s2 & s1)
	case 0x582: // andnot
		set(s2 &^ s1)
	case 0x583: // setbit
		set(s2 | 1<<(s1&31))
	case 0x584: // notand
		set(^s2 & s1)
	case 0x586:
		set(s2 ^ s1)
	case 0x587:
		set(s2 | s1)
	case 0x588: // nor
		set(^(s2 | s1))
	case 0x589: // xnor
		set(^(s2 ^ s1))
	case 0x58A: // not
		set(^s1)
	case 0x58B: // ornot
		set(s2 | ^s1)
	case 0x58C: // clrbit
		set(s2 &^ (1 << (s1 & 31)))
	case 0x58D: // notor
		set(^s2 | s1)
	case 0x58E: // nand
		set(^(s2 & s1))
	case 0x58F: // alterbit
		if c.cc()&2 != 0 {
			set(s2 | 1<<(s1&31))
		} else {
			set(s2 &^ (1 << (s1 & 31)))
		}
	// arithmetic
	case 0x590, 0x591: // addo, addi
		set(s2 + s1)
	case 0x592, 0x593: // subo, subi
		set(s2 - s1)
	case 0x598: // shro
		if s1 >= 32 {
			set(0)
		} else {
			set(s2 >> s1)
		}
	case 0x59A: // shrdi: a division by a power of two, towards zero
		sh := min(s1, 31)
		v := int32(s2) >> sh
		if int32(s2) < 0 && s2&(1<<sh-1) != 0 {
			v++
		}
		set(uint32(v))
	case 0x59B: // shri
		set(uint32(int32(s2) >> min(s1, 31)))
	case 0x59C, 0x59E: // shlo, shli
		if s1 >= 32 {
			set(0)
		} else {
			set(s2 << s1)
		}
	case 0x59D: // rotate
		set(s2<<(s1&31) | s2>>((32-s1)&31))
	case 0x5A0: // cmpo
		c.cmpU(s1, s2)
	case 0x5A1: // cmpi
		c.cmpS(int32(s1), int32(s2))
	case 0x5A2: // concmpo
		if c.cc()&4 == 0 {
			if s1 <= s2 {
				c.setCC(2)
			} else {
				c.setCC(1)
			}
		}
	case 0x5A3: // concmpi
		if c.cc()&4 == 0 {
			if int32(s1) <= int32(s2) {
				c.setCC(2)
			} else {
				c.setCC(1)
			}
		}
	case 0x5A4: // cmpinco
		c.cmpU(s1, s2)
		set(s2 + 1)
	case 0x5A5: // cmpinci
		c.cmpS(int32(s1), int32(s2))
		set(s2 + 1)
	case 0x5A6: // cmpdeco
		c.cmpU(s1, s2)
		set(s2 - 1)
	case 0x5A7: // cmpdeci
		c.cmpS(int32(s1), int32(s2))
		set(s2 - 1)
	case 0x5AC: // scanbyte
		c.setCC(0)
		for i := 0; i < 32; i += 8 {
			if s1>>i&0xFF == s2>>i&0xFF {
				c.setCC(2)
				break
			}
		}
	case 0x5AE: // chkbit
		if s2>>(s1&31)&1 != 0 {
			c.setCC(2)
		} else {
			c.setCC(0)
		}
	case 0x5B0: // addc
		r := uint64(s2) + uint64(s1) + uint64(c.cc()>>1&1)
		v := uint32(r)
		cc := uint32(r>>32) << 1
		if (s1^v)&(s2^v)&0x80000000 != 0 {
			cc |= 1
		}
		c.setCC(cc)
		set(v)
	case 0x5B2: // subc
		r := uint64(s2) + uint64(^s1) + uint64(c.cc()>>1&1)
		v := uint32(r)
		cc := uint32(r>>32) << 1
		if (s2^s1)&(s2^v)&0x80000000 != 0 {
			cc |= 1
		}
		c.setCC(cc)
		set(v)
	case 0x5CC: // mov
		set(s1)
	case 0x5DC: // movl
		c.movN(insn, s1f, df, m1, 2)
	case 0x5EC: // movt
		c.movN(insn, s1f, df, m1, 3)
	case 0x5FC: // movq
		c.movN(insn, s1f, df, m1, 4)
	case 0x600, 0x601, 0x602: // synmov, synmovl, synmovq (src1 address, src2 source)
		n := map[uint32]uint32{0x600: 1, 0x601: 2, 0x602: 4}[op]
		switch {
		case s1 == 0xFF000004: // the interrupt control register
			c.ICR = c.bus.Read32(s2)
		case s1 == 0xFF000010: // an IAC message
			c.iac(s2)
		default:
			for i := uint32(0); i < n; i++ {
				c.bus.Write32(s1+4*i, c.bus.Read32(s2+4*i))
			}
		}
		c.setCC(2)
	case 0x610: // atmod src(address), mask, src/dst
		a := s1 &^ 3
		t := c.bus.Read32(a)
		c.bus.Write32(a, c.reg(df)&s2|t&^s2)
		set(t)
	case 0x612: // atadd
		a := s1 &^ 3
		t := c.bus.Read32(a)
		c.bus.Write32(a, t+s2)
		set(t)
	case 0x615: // synld
		set(c.bus.Read32(s1 &^ 3))
		c.setCC(2)
	case 0x640: // spanbit: the highest clear bit
		c.scan(^s1, df)
	case 0x641: // scanbit: the highest set bit
		c.scan(s1, df)
	case 0x645: // modac mask, src, dst
		old := c.AC
		c.AC = s2&s1 | c.AC&^s1
		set(old)
	case 0x650: // modify mask, src, src/dst
		set(s2&s1 | c.reg(df)&^s1)
	case 0x651: // extract bitpos, len, src/dst
		v := c.reg(df) >> min(s1, 31)
		if s2 < 32 {
			v &= 1<<s2 - 1
		}
		set(v)
	case 0x654: // modtc
		old := c.TC
		c.TC = s2&s1 | c.TC&^s1
		set(old)
	case 0x655: // modpc src, mask, src/dst: the new bits come from src/dst
		old := c.PC
		c.PC = c.reg(df)&s2 | c.PC&^s2
		set(old)
	case 0x660: // calls
		c.callSystem(s1)
	case 0x66D: // flushreg (the frames are always in memory too)
		c.nframes = 0
	case 0x66B, 0x66C, 0x66F: // mark, fmark, syncf
	case 0x670: // emul
		r := uint64(s1) * uint64(s2)
		set(uint32(r))
		c.setReg(df+1, uint32(r>>32))
	case 0x671: // ediv src1, src2 (long), dst (long): remainder, quotient
		n := uint64(c.reg(s2f)) | uint64(c.reg(s2f+1))<<32
		if s1 == 0 {
			c.bad(insn)
			return
		}
		set(uint32(n % uint64(s1)))
		c.setReg(df+1, uint32(n/uint64(s1)))
	case 0x701, 0x741: // mulo, muli
		set(s2 * s1)
	case 0x708: // remo
		if s1 != 0 {
			set(s2 % s1)
		}
	case 0x70B: // divo
		if s1 != 0 {
			set(s2 / s1)
		}
	case 0x748: // remi: the sign of the dividend
		if s1 != 0 {
			set(uint32(int32(s2) % int32(s1)))
		}
	case 0x749: // modi: the sign of the divisor
		if s1 != 0 {
			m := int32(s2) % int32(s1)
			if m != 0 && (m < 0) != (int32(s1) < 0) {
				m += int32(s1)
			}
			set(uint32(m))
		}
	case 0x74B: // divi
		if s1 != 0 && !(int32(s1) == -1 && s2 == 0x80000000) {
			set(uint32(int32(s2) / int32(s1)))
		}
	default:
		c.bad(insn)
	}
}

func (c *CPU) movN(insn, s1f, df uint32, lit bool, n uint32) {
	if lit {
		c.setReg(df, s1f)
		for i := uint32(1); i < n; i++ {
			c.setReg(df+i, 0)
		}
		return
	}
	var t [4]uint32
	for i := uint32(0); i < n; i++ {
		t[i] = c.reg(s1f + i)
	}
	for i := uint32(0); i < n; i++ {
		c.setReg(df+i, t[i])
	}
}

func (c *CPU) scan(v, df uint32) {
	for i := 31; i >= 0; i-- {
		if v>>i&1 != 0 {
			c.setReg(df, uint32(i))
			c.setCC(2)
			return
		}
	}
	c.setReg(df, 0xFFFFFFFF)
	c.setCC(0)
}

// --- floating point ---

// freal reads a real operand: an fp register or a literal (0.0 or 1.0)
// with its mode bit, else a register holding a single (or, long, a
// double in a register pair).
func (c *CPU) freal(f uint32, m, long bool) float64 {
	if m {
		switch {
		case f < 4:
			return c.FP[f]
		case f == 0x10:
			return 0
		case f == 0x16:
			return 1
		}
		return 0
	}
	if long {
		return math.Float64frombits(uint64(c.reg(f)) | uint64(c.reg(f+1))<<32)
	}
	return float64(math.Float32frombits(c.reg(f)))
}

func (c *CPU) fset(f uint32, m, long bool, v float64) {
	if m {
		if f < 4 {
			c.FP[f] = v
		}
		return
	}
	if long {
		b := math.Float64bits(v)
		c.setReg(f, uint32(b))
		c.setReg(f+1, uint32(b>>32))
		return
	}
	c.setReg(f, math.Float32bits(float32(v)))
}

func (c *CPU) fcmp(a, b float64) {
	switch {
	case math.IsNaN(a) || math.IsNaN(b):
		c.setCC(0)
	case a < b:
		c.setCC(4)
	case a == b:
		c.setCC(2)
	default:
		c.setCC(1)
	}
}

func (c *CPU) float(op, s1f, s2f, df uint32, m1, m2, m3 bool, insn uint32) {
	long := op&0x10 != 0 && (op>>4 == 0x69 || op>>4 == 0x79)
	a := func() float64 { return c.freal(s1f, m1, long) }
	b := func() float64 { return c.freal(s2f, m2, long) }
	put := func(v float64) { c.fset(df, m3, long, v) }
	switch op {
	case 0x674: // cvtir: integer to real
		c.fset(df, m3, false, float64(int32(c.operand(s1f, m1))))
	case 0x675: // cvtilr: long integer to real
		v := int64(uint64(c.reg(s1f)) | uint64(c.reg(s1f+1))<<32)
		c.fset(df, m3, true, float64(v))
	case 0x676: // scalerl: src2 (long real) times 2^src1
		c.fset(df, m3, true, math.Ldexp(c.freal(s2f, m2, true), int(int32(c.operand(s1f, m1)))))
	case 0x677: // scaler
		c.fset(df, m3, false, math.Ldexp(c.freal(s2f, m2, false), int(int32(c.operand(s1f, m1)))))
	case 0x680, 0x690: // atanr: atan(src2/src1)
		put(math.Atan2(b(), a()))
	case 0x681, 0x691: // logepr: src2 * log2(src1 + 1)
		put(b() * math.Log2(a()+1))
	case 0x682, 0x692: // logr: src2 * log2(src1)
		put(b() * math.Log2(a()))
	case 0x683, 0x693: // remr
		put(math.Mod(b(), a()))
	case 0x684, 0x685, 0x694, 0x695: // cmpor, cmpr
		c.fcmp(a(), b())
	case 0x688, 0x698: // sqrtr
		put(math.Sqrt(a()))
	case 0x689, 0x699: // expr: 2^src - 1
		put(math.Exp2(a()) - 1)
	case 0x68A, 0x69A: // logbnr
		put(float64(math.Ilogb(a())))
	case 0x68B, 0x69B: // roundr
		put(math.RoundToEven(a()))
	case 0x68C, 0x69C:
		put(math.Sin(a()))
	case 0x68D, 0x69D:
		put(math.Cos(a()))
	case 0x68E, 0x69E:
		put(math.Tan(a()))
	case 0x68F, 0x69F: // classr: a rough class in the condition code
		v := a()
		switch {
		case v == 0:
			c.setCC(0)
		case math.IsInf(v, 0):
			c.setCC(3)
		case math.IsNaN(v):
			c.setCC(4)
		default:
			c.setCC(2)
		}
		if math.Signbit(v) {
			c.AC |= 4
		}
	case 0x6C0, 0x6C2: // cvtri (round), cvtzri (truncate): real to integer
		v := c.freal(s1f, m1, false)
		if m1 && s1f < 4 {
			v = c.FP[s1f]
		}
		if op == 0x6C2 {
			v = math.Trunc(v)
		} else {
			v = math.RoundToEven(v)
		}
		c.setReg(df, uint32(int32(clampI(v, math.MinInt32, math.MaxInt32))))
	case 0x6C1, 0x6C3: // cvtril, cvtzril: real to long integer
		v := c.freal(s1f, m1, false)
		if op == 0x6C3 {
			v = math.Trunc(v)
		} else {
			v = math.RoundToEven(v)
		}
		i := int64(clampI(v, math.MinInt64, math.MaxInt64))
		c.setReg(df, uint32(i))
		c.setReg(df+1, uint32(uint64(i)>>32))
	case 0x6C9: // movr
		c.fset(df, m3, false, c.freal(s1f, m1, false))
	case 0x6D9: // movrl
		c.fset(df, m3, true, c.freal(s1f, m1, true))
	case 0x6E1: // movre: extended (three registers) or fp register
		var v float64
		if m1 {
			v = c.freal(s1f, true, false)
		} else {
			v = fromExtended(c.reg(s1f), c.reg(s1f+1), c.reg(s1f+2))
		}
		if m3 {
			c.fset(df, true, false, v)
		} else {
			lo, mid, hi := toExtended(v)
			c.setReg(df, lo)
			c.setReg(df+1, mid)
			c.setReg(df+2, hi)
		}
	case 0x6E2: // cpysre: src1's magnitude, src2's sign
		put(math.Copysign(math.Abs(a()), b()))
	case 0x6E3: // cpyrsre: src1's magnitude, the opposite of src2's sign
		put(math.Copysign(math.Abs(a()), -b()))
	case 0x78B, 0x79B: // divr: src2 / src1
		put(b() / a())
	case 0x78C, 0x79C:
		put(b() * a())
	case 0x78D, 0x79D: // subr: src2 - src1
		put(b() - a())
	case 0x78F, 0x79F:
		put(b() + a())
	default:
		c.bad(insn)
	}
}

func clampI(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	return math.Max(lo, math.Min(hi, v))
}

// fromExtended and toExtended convert the 80-bit format (a 64-bit
// mantissa with its integer bit, then sign and a 15-bit exponent).
func fromExtended(lo, mid, hi uint32) float64 {
	mant := uint64(mid)<<32 | uint64(lo)
	exp := int(hi & 0x7FFF)
	sign := hi&0x8000 != 0
	if exp == 0 && mant == 0 {
		if sign {
			return math.Copysign(0, -1)
		}
		return 0
	}
	v := math.Ldexp(float64(mant), exp-16383-63)
	if sign {
		v = -v
	}
	return v
}

func toExtended(v float64) (lo, mid, hi uint32) {
	if v == 0 {
		if math.Signbit(v) {
			return 0, 0, 0x8000
		}
		return 0, 0, 0
	}
	sign := uint32(0)
	if v < 0 {
		sign = 0x8000
		v = -v
	}
	fr, e := math.Frexp(v) // v = fr * 2^e, 0.5 <= fr < 1
	mant := uint64(math.Ldexp(fr, 64))
	exp := uint32(e - 1 + 16383)
	return uint32(mant), uint32(mant >> 32), sign | exp&0x7FFF
}

// Internal handles a store to the processor's own registers in the top
// of the address space (the interrupt control register at FF000004); it
// reports whether a was one. (Interprocessor messages come by synmovq.)
func (c *CPU) Internal(a, v uint32) bool {
	switch a {
	case 0xFF000004:
		c.ICR = v
		return true
	}
	return false
}

func (c *CPU) iac(a uint32) {
	w0 := c.bus.Read32(a)
	switch w0 >> 24 {
	case 0x40: // interrupt: post vector (byte 0) — taken if it beats the priority
		v := w0 & 0xFF
		if v >= 8 && (int(v>>3) > c.Priority() || v>>3 == 31) {
			c.interrupt(v)
		}
	case 0x93: // reinitialise: a new SAT, PRCB and first instruction
		c.SAT = c.bus.Read32(a + 4)
		c.PRCB = c.bus.Read32(a + 8)
		c.IP = c.bus.Read32(a + 12)
		c.R[rFP] = c.bus.Read32(c.PRCB + 24)
		c.R[rSP] = c.R[rFP] + 64
	}
}
