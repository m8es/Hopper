// Package n64 emulates the Nintendo 64: the NEC VR4300 processor (MIPS III),
// the Reality Coprocessor (the RSP, a MIPS core with a vector unit, and the
// RDP rasteriser), the video, audio, peripheral and serial interfaces, and
// the PIF (controllers, boot, cartridge EEPROM).
//
// Written from public descriptions of the hardware (the VR4300 user's
// manual, n64brew); no other emulator's code is used. Hopper ships no
// cartridges and the console needs no BIOS: the PIF's own start-up is done
// here (the cartridge's boot code, IPL3, then runs as on the console).
package n64

import (
	"math"
	"math/bits"
)

// Exception codes (Cause bits 2-6).
const (
	excInt  = 0
	excMod  = 1
	excTLBL = 2
	excTLBS = 3
	excAdEL = 4
	excAdES = 5
	excSys  = 8
	excBp   = 9
	excRI   = 10
	excCpU  = 11
	excOv   = 12
	excTr   = 13
	excFPE  = 15
)

// CP0 register numbers.
const (
	cp0Index    = 0
	cp0Random   = 1
	cp0EntryLo0 = 2
	cp0EntryLo1 = 3
	cp0Context  = 4
	cp0PageMask = 5
	cp0Wired    = 6
	cp0BadVAddr = 8
	cp0Count    = 9
	cp0EntryHi  = 10
	cp0Compare  = 11
	cp0Status   = 12
	cp0Cause    = 13
	cp0EPC      = 14
	cp0PRId     = 15
	cp0Config   = 16
	cp0LLAddr   = 17
	cp0XContext = 20
	cp0TagLo    = 28
	cp0TagHi    = 29
	cp0ErrorEPC = 30
)

// Status bits.
const (
	stIE  = 1 << 0
	stEXL = 1 << 1
	stERL = 1 << 2
	stBEV = 1 << 22
	stFR  = 1 << 26
	stCU1 = 1 << 29
)

type tlbEntry struct {
	mask, hi, lo0, lo1 uint64
}

// CPU is the VR4300.
type CPU struct {
	R      [32]uint64
	HI, LO uint64
	PC     uint64 // the instruction to run next
	NPC    uint64 // the one after it (a branch's target sets this)

	CP0   [32]uint64
	TLB   [32]tlbEntry
	LLbit bool

	FPR   [32]uint64 // raw bits
	FCR31 uint32

	Cycles uint64 // instructions run (each standing for cpi10/10 clocks)
	countH uint32 // Count's fraction, in twentieths (Count runs at half the clock)
	stallC uint32 // stall clocks not yet turned into instructions' worth

	// The caches' tags only (the data is always RDRAM's): enough to charge
	// the time a miss costs. 16 KB of 32-byte lines for instructions, 8 KB
	// of 16-byte lines for data.
	iTag  [512]uint32
	dTag  [512]uint32
	dDirt [512]bool

	tlbRefill bool // the TLB exception being raised is a refill (no entry matched)

	cur     uint64 // the instruction being run
	inDelay bool   // it is in a branch delay slot
	delay   bool   // the next instruction is in a delay slot

	bus *Machine
}

func sext32(v uint32) uint64 { return uint64(int64(int32(v))) }

func (c *CPU) reset() {
	*c = CPU{bus: c.bus}
	// as the PIF's own start-up leaves them (CU1, FR, the 64-bit address
	// bits; the coprocessor field of Cause reads 3)
	c.CP0[cp0Status] = 0x241000E0
	c.CP0[cp0Cause] = 0x30000000
	c.CP0[cp0EPC] = ^uint64(0)
	c.CP0[cp0ErrorEPC] = ^uint64(0)
	c.CP0[cp0Config] = 0x7006E463
	c.CP0[cp0PRId] = 0x00000B22
	c.CP0[cp0Random] = 31
	c.FCR31 = 0
}

// interrupts reports whether an interrupt is waiting to be taken.
func (c *CPU) interrupts() bool {
	st := c.CP0[cp0Status]
	if st&stIE == 0 || st&(stEXL|stERL) != 0 {
		return false
	}
	return c.CP0[cp0Cause]&st&0xFF00 != 0
}

// setIP sets or clears a Cause interrupt-pending bit (2 = the RCP, 7 =
// the timer).
func (c *CPU) setIP(n uint, on bool) {
	if on {
		c.CP0[cp0Cause] |= 1 << (8 + n)
	} else {
		c.CP0[cp0Cause] &^= 1 << (8 + n)
	}
}

func (c *CPU) exception(code uint64, coproc uint64) {
	st := c.CP0[cp0Status]
	vector := uint64(0x180)
	if st&stEXL == 0 {
		epc := c.cur
		cause := c.CP0[cp0Cause] &^ (0x8000007C | 3<<28)
		if c.inDelay {
			epc -= 4
			cause |= 1 << 31
		}
		c.CP0[cp0EPC] = epc
		c.CP0[cp0Cause] = cause | code<<2 | coproc<<28
		if code == excTLBL || code == excTLBS {
			if c.tlbRefill {
				vector = 0
			}
		}
		c.CP0[cp0Status] |= stEXL
	} else {
		c.CP0[cp0Cause] = c.CP0[cp0Cause]&^(0x7C|3<<28) | code<<2 | coproc<<28
	}
	base := uint64(0xFFFFFFFF80000000)
	if st&stBEV != 0 {
		base = 0xFFFFFFFFBFC00200
	}
	c.PC = base + vector
	c.NPC = c.PC + 4
	c.delay = false
	c.tlbRefill = false
}

// addrError raises an address error for vaddr.
func (c *CPU) addrError(vaddr uint64, store bool) {
	c.CP0[cp0BadVAddr] = vaddr
	c.setContext(vaddr)
	if store {
		c.exception(excAdES, 0)
	} else {
		c.exception(excAdEL, 0)
	}
}

func (c *CPU) setContext(vaddr uint64) {
	c.CP0[cp0Context] = c.CP0[cp0Context]&^0x7FFFF0 | (vaddr>>9)&0x7FFFF0
	c.CP0[cp0XContext] = c.CP0[cp0XContext]&^0x1FFFFFFF0 | (vaddr>>9)&0x7FFFFFF0
	c.CP0[cp0EntryHi] = c.CP0[cp0EntryHi]&0xFF | vaddr&0xFFFFFFFFFFFFE000
}

// translate turns a virtual address into a physical one; on a TLB miss it
// raises the exception and returns false.
func (c *CPU) translate(vaddr uint64, write bool) (uint32, bool) {
	v := uint32(vaddr)
	switch v >> 29 {
	case 4, 5: // kseg0, kseg1
		return v & 0x1FFFFFFF, true
	}
	asid := c.CP0[cp0EntryHi] & 0xFF
	for i := range c.TLB {
		e := &c.TLB[i]
		mask := uint32(e.mask) | 0x1FFF
		if v&^mask != uint32(e.hi)&^mask {
			continue
		}
		if e.lo0&e.lo1&1 == 0 && e.hi&0xFF != asid { // not global: the ASID must match
			continue
		}
		lo := e.lo0
		if v&((mask+1)>>1) != 0 { // the odd page of the pair
			lo = e.lo1
		}
		if lo&2 == 0 { // invalid
			break
		}
		if write && lo&4 == 0 { // not dirty: TLB modification
			c.CP0[cp0BadVAddr] = vaddr
			c.setContext(vaddr)
			c.exception(excMod, 0)
			return 0, false
		}
		pfn := uint32(lo>>6) << 12
		half := mask >> 1
		return pfn&^half | v&half, true
	}
	// refill if no entry matched at all, else invalid
	c.tlbRefill = !c.tlbMatched(v, asid)
	c.CP0[cp0BadVAddr] = vaddr
	c.setContext(vaddr)
	if write {
		c.exception(excTLBS, 0)
	} else {
		c.exception(excTLBL, 0)
	}
	return 0, false
}

func (c *CPU) tlbMatched(v uint32, asid uint64) bool {
	for i := range c.TLB {
		e := &c.TLB[i]
		mask := uint32(e.mask) | 0x1FFF
		if v&^mask == uint32(e.hi)&^mask && (e.lo0&e.lo1&1 != 0 || e.hi&0xFF == asid) {
			return true
		}
	}
	return false
}

// --- memory access through the TLB ---

func (c *CPU) load8(a uint64) (uint8, bool) {
	p, ok := c.translate(a, false)
	if !ok {
		return 0, false
	}
	c.dAccess(a, p, false)
	return c.bus.read8(p), true
}

func (c *CPU) load16(a uint64) (uint16, bool) {
	if a&1 != 0 {
		c.addrError(a, false)
		return 0, false
	}
	p, ok := c.translate(a, false)
	if !ok {
		return 0, false
	}
	c.dAccess(a, p, false)
	return c.bus.read16(p), true
}

func (c *CPU) load32(a uint64) (uint32, bool) {
	if a&3 != 0 {
		c.addrError(a, false)
		return 0, false
	}
	p, ok := c.translate(a, false)
	if !ok {
		return 0, false
	}
	c.dAccess(a, p, false)
	return c.bus.read32(p), true
}

func (c *CPU) load64(a uint64) (uint64, bool) {
	if a&7 != 0 {
		c.addrError(a, false)
		return 0, false
	}
	p, ok := c.translate(a, false)
	if !ok {
		return 0, false
	}
	c.dAccess(a, p, false)
	return uint64(c.bus.read32(p))<<32 | uint64(c.bus.read32(p+4)), true
}

func (c *CPU) store8(a uint64, v uint8) bool {
	p, ok := c.translate(a, true)
	if ok {
		c.dAccess(a, p, true)
		c.bus.write8(p, v)
	}
	return ok
}

func (c *CPU) store16(a uint64, v uint16) bool {
	if a&1 != 0 {
		c.addrError(a, true)
		return false
	}
	p, ok := c.translate(a, true)
	if ok {
		c.dAccess(a, p, true)
		c.bus.write16(p, v)
	}
	return ok
}

func (c *CPU) store32(a uint64, v uint32) bool {
	if a&3 != 0 {
		c.addrError(a, true)
		return false
	}
	p, ok := c.translate(a, true)
	if ok {
		c.dAccess(a, p, true)
		c.bus.write32(p, v, 0xFFFFFFFF)
	}
	return ok
}

func (c *CPU) store64(a uint64, v uint64) bool {
	if a&7 != 0 {
		c.addrError(a, true)
		return false
	}
	p, ok := c.translate(a, true)
	if ok {
		c.dAccess(a, p, true)
		c.bus.write32(p, uint32(v>>32), 0xFFFFFFFF)
		c.bus.write32(p+4, uint32(v), 0xFFFFFFFF)
	}
	return ok
}

// tickCount moves Count on by the whole counts in countH.
func (c *CPU) tickCount() {
	for c.countH >= 20 {
		c.countH -= 20
		cnt := uint32(c.CP0[cp0Count]) + 1
		c.CP0[cp0Count] = uint64(cnt)
		if cnt == uint32(c.CP0[cp0Compare]) {
			c.setIP(7, true)
		}
	}
}

// stall charges clk processor clocks of waiting (a cache miss, a slow
// bus): the frame's instruction budget shrinks and Count runs on.
func (c *CPU) stall(clk uint32) {
	c.stallC += clk * 10
	c.Cycles += uint64(c.stallC / cpi10)
	c.stallC %= cpi10
	c.countH += clk * 10
	c.tickCount()
}

// Miss and bus costs, in processor clocks (approximate).
const (
	clkILine     = 48 // an instruction cache line fill
	clkDLine     = 36 // a data cache line fill
	clkWriteBack = 30 // a dirty data line written back
	clkUncached  = 30 // an uncached RDRAM access
	clkIO        = 16 // an uncached access to the RCP's registers or memories
)

// iAccess charges an instruction fetch.
func (c *CPU) iAccess(v uint64, p uint32) {
	if uint32(v)>>29 == 5 { // kseg1: uncached
		if p < 0x00800000 {
			c.stall(clkUncached)
		} else {
			c.stall(clkIO)
		}
		return
	}
	line := p >> 5
	i := line & 511
	if c.iTag[i] != line|1<<31 {
		c.iTag[i] = line | 1<<31
		c.stall(clkILine)
	}
}

// dAccess charges a data access.
func (c *CPU) dAccess(v uint64, p uint32, write bool) {
	if uint32(v)>>29 == 5 || p >= 0x00800000 { // uncached, or not RDRAM
		if p < 0x00800000 {
			c.stall(clkUncached)
		} else {
			c.stall(clkIO)
		}
		return
	}
	line := p >> 4
	i := line & 511
	if c.dTag[i] != line|1<<31 {
		if c.dDirt[i] {
			c.stall(clkWriteBack)
		}
		c.dTag[i] = line | 1<<31
		c.dDirt[i] = false
		c.stall(clkDLine)
	}
	if write {
		c.dDirt[i] = true
	}
}

// Step runs one instruction.
func (c *CPU) Step() {
	c.Cycles++
	// Count runs at half the 93.75 MHz clock; an instruction stands for
	// cpi10/10 clocks, so it adds cpi10/20 (0.75) to Count, kept in
	// twentieths.
	c.countH += cpi10
	if c.countH >= 20 {
		c.tickCount()
	}
	if c.interrupts() {
		c.cur = c.PC
		c.inDelay = c.delay
		c.exception(excInt, 0)
		return
	}
	c.cur = c.PC
	c.inDelay = c.delay
	c.delay = false
	if c.PC&3 != 0 {
		c.addrError(c.PC, false)
		return
	}
	p, ok := c.translate(c.PC, false)
	if !ok {
		return
	}
	c.iAccess(c.PC, p)
	insn := c.bus.fetch(p)
	c.PC = c.NPC
	c.NPC += 4
	c.exec(insn)
	c.R[0] = 0
}

// branch takes (or not) a branch whose delay slot always runs.
func (c *CPU) branch(taken bool, target uint64) {
	c.delay = true
	if taken {
		c.NPC = target
	}
}

// branchLikely runs its delay slot only if taken.
func (c *CPU) branchLikely(taken bool, target uint64) {
	if taken {
		c.delay = true
		c.NPC = target
	} else {
		c.PC = c.NPC
		c.NPC += 4
	}
}

func (c *CPU) exec(insn uint32) {
	op := insn >> 26
	rs := insn >> 21 & 31
	rt := insn >> 16 & 31
	imm := uint64(int64(int16(insn)))
	uimm := uint64(insn & 0xFFFF)
	r := &c.R
	btarget := c.cur + 4 + imm<<2
	switch op {
	case 0x00:
		c.special(insn)
	case 0x01:
		c.regimm(insn, btarget)
	case 0x02: // J
		c.branch(true, (c.cur+4)&^0x0FFFFFFF|uint64(insn&0x3FFFFFF)<<2)
	case 0x03: // JAL
		r[31] = c.cur + 8
		c.branch(true, (c.cur+4)&^0x0FFFFFFF|uint64(insn&0x3FFFFFF)<<2)
	case 0x04:
		c.branch(r[rs] == r[rt], btarget)
	case 0x05:
		c.branch(r[rs] != r[rt], btarget)
	case 0x06:
		c.branch(int64(r[rs]) <= 0, btarget)
	case 0x07:
		c.branch(int64(r[rs]) > 0, btarget)
	case 0x08: // ADDI
		a, b := int32(r[rs]), int32(imm)
		s := a + b
		if (a >= 0) == (b >= 0) && (s >= 0) != (a >= 0) {
			c.exception(excOv, 0)
			return
		}
		r[rt] = uint64(int64(s))
	case 0x09:
		r[rt] = sext32(uint32(r[rs]) + uint32(imm))
	case 0x0A:
		r[rt] = b2u(int64(r[rs]) < int64(imm))
	case 0x0B:
		r[rt] = b2u(r[rs] < imm)
	case 0x0C:
		r[rt] = r[rs] & uimm
	case 0x0D:
		r[rt] = r[rs] | uimm
	case 0x0E:
		r[rt] = r[rs] ^ uimm
	case 0x0F:
		r[rt] = sext32(uint32(uimm) << 16)
	case 0x10:
		c.cop0(insn)
	case 0x11:
		if c.CP0[cp0Status]&stCU1 == 0 {
			c.exception(excCpU, 1)
			return
		}
		c.cop1(insn)
	case 0x12:
		c.exception(excCpU, 2)
	case 0x14:
		c.branchLikely(r[rs] == r[rt], btarget)
	case 0x15:
		c.branchLikely(r[rs] != r[rt], btarget)
	case 0x16:
		c.branchLikely(int64(r[rs]) <= 0, btarget)
	case 0x17:
		c.branchLikely(int64(r[rs]) > 0, btarget)
	case 0x18: // DADDI
		a, b := int64(r[rs]), int64(imm)
		s := a + b
		if (a >= 0) == (b >= 0) && (s >= 0) != (a >= 0) {
			c.exception(excOv, 0)
			return
		}
		r[rt] = uint64(s)
	case 0x19:
		r[rt] = r[rs] + imm
	case 0x1A, 0x1B: // LDL, LDR
		a := r[rs] + imm
		w, ok := c.load64(a &^ 7)
		if !ok {
			return
		}
		sh := (a & 7) * 8
		if op == 0x1A {
			r[rt] = r[rt]&^(^uint64(0)<<sh) | w<<sh
		} else {
			sh = 56 - sh
			r[rt] = r[rt]&^(^uint64(0)>>sh) | w>>sh
		}
	case 0x20:
		if v, ok := c.load8(r[rs] + imm); ok {
			r[rt] = uint64(int64(int8(v)))
		}
	case 0x21:
		if v, ok := c.load16(r[rs] + imm); ok {
			r[rt] = uint64(int64(int16(v)))
		}
	case 0x22, 0x26: // LWL, LWR
		a := r[rs] + imm
		w, ok := c.load32(a &^ 3)
		if !ok {
			return
		}
		sh := uint32(a&3) * 8
		if op == 0x22 {
			r[rt] = sext32(uint32(r[rt])&^(0xFFFFFFFF<<sh) | w<<sh)
		} else {
			sh = 24 - sh
			v := uint32(r[rt])&^(0xFFFFFFFF>>sh) | w>>sh
			if sh == 0 {
				r[rt] = sext32(v)
			} else { // the VR4300 keeps the upper word unless the whole word is loaded
				r[rt] = r[rt]&0xFFFFFFFF00000000 | uint64(v)
			}
		}
	case 0x23:
		if v, ok := c.load32(r[rs] + imm); ok {
			r[rt] = sext32(v)
		}
	case 0x24:
		if v, ok := c.load8(r[rs] + imm); ok {
			r[rt] = uint64(v)
		}
	case 0x25:
		if v, ok := c.load16(r[rs] + imm); ok {
			r[rt] = uint64(v)
		}
	case 0x27:
		if v, ok := c.load32(r[rs] + imm); ok {
			r[rt] = uint64(v)
		}
	case 0x28:
		c.store8(r[rs]+imm, uint8(r[rt]))
	case 0x29:
		c.store16(r[rs]+imm, uint16(r[rt]))
	case 0x2A, 0x2E: // SWL, SWR
		a := r[rs] + imm
		p, ok := c.translate(a&^3, true)
		if !ok {
			return
		}
		sh := uint32(a&3) * 8
		v := uint32(r[rt])
		if op == 0x2A {
			c.bus.write32(p, v>>sh, 0xFFFFFFFF>>sh)
		} else {
			sh = 24 - sh
			c.bus.write32(p, v<<sh, 0xFFFFFFFF<<sh)
		}
	case 0x2B:
		c.store32(r[rs]+imm, uint32(r[rt]))
	case 0x2C, 0x2D: // SDL, SDR
		a := r[rs] + imm
		p, ok := c.translate(a&^7, true)
		if !ok {
			return
		}
		sh := (a & 7) * 8
		v := r[rt]
		var val, mask uint64
		if op == 0x2C {
			val, mask = v>>sh, ^uint64(0)>>sh
		} else {
			sh = 56 - sh
			val, mask = v<<sh, ^uint64(0)<<sh
		}
		c.bus.write32(p, uint32(val>>32), uint32(mask>>32))
		c.bus.write32(p+4, uint32(val), uint32(mask))
	case 0x2F: // CACHE
	case 0x30: // LL
		a := r[rs] + imm
		if v, ok := c.load32(a); ok {
			r[rt] = sext32(v)
			c.LLbit = true
			if p, ok := c.translate(a, false); ok {
				c.CP0[cp0LLAddr] = uint64(p >> 4)
			}
		}
	case 0x31: // LWC1
		if c.CP0[cp0Status]&stCU1 == 0 {
			c.exception(excCpU, 1)
			return
		}
		if v, ok := c.load32(r[rs] + imm); ok {
			c.setFS(rt, v)
		}
	case 0x34: // LLD
		a := r[rs] + imm
		if v, ok := c.load64(a); ok {
			r[rt] = v
			c.LLbit = true
			if p, ok := c.translate(a, false); ok {
				c.CP0[cp0LLAddr] = uint64(p >> 4)
			}
		}
	case 0x35: // LDC1
		if c.CP0[cp0Status]&stCU1 == 0 {
			c.exception(excCpU, 1)
			return
		}
		if v, ok := c.load64(r[rs] + imm); ok {
			c.setFD(rt, v)
		}
	case 0x37:
		if v, ok := c.load64(r[rs] + imm); ok {
			r[rt] = v
		}
	case 0x38: // SC
		if c.LLbit {
			if !c.store32(r[rs]+imm, uint32(r[rt])) {
				return
			}
		}
		r[rt] = b2u(c.LLbit)
	case 0x39: // SWC1
		if c.CP0[cp0Status]&stCU1 == 0 {
			c.exception(excCpU, 1)
			return
		}
		c.store32(r[rs]+imm, c.fs(rt))
	case 0x3C: // SCD
		if c.LLbit {
			if !c.store64(r[rs]+imm, r[rt]) {
				return
			}
		}
		r[rt] = b2u(c.LLbit)
	case 0x3D: // SDC1
		if c.CP0[cp0Status]&stCU1 == 0 {
			c.exception(excCpU, 1)
			return
		}
		c.store64(r[rs]+imm, c.fd(rt))
	case 0x3F:
		c.store64(r[rs]+imm, r[rt])
	default:
		c.exception(excRI, 0)
	}
}

func b2u(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

func (c *CPU) special(insn uint32) {
	rs := insn >> 21 & 31
	rt := insn >> 16 & 31
	rd := insn >> 11 & 31
	sa := insn >> 6 & 31
	r := &c.R
	switch insn & 63 {
	case 0x00:
		r[rd] = sext32(uint32(r[rt]) << sa)
	case 0x02:
		r[rd] = sext32(uint32(r[rt]) >> sa)
	case 0x03:
		r[rd] = uint64(int64(int32(r[rt]) >> sa))
	case 0x04:
		r[rd] = sext32(uint32(r[rt]) << (r[rs] & 31))
	case 0x06:
		r[rd] = sext32(uint32(r[rt]) >> (r[rs] & 31))
	case 0x07:
		r[rd] = uint64(int64(int32(r[rt]) >> (r[rs] & 31)))
	case 0x08: // JR
		c.branch(true, r[rs])
	case 0x09: // JALR
		t := r[rs]
		r[rd] = c.cur + 8
		c.branch(true, t)
	case 0x0C:
		c.exception(excSys, 0)
	case 0x0D:
		c.exception(excBp, 0)
	case 0x0F: // SYNC
	case 0x10:
		r[rd] = c.HI
	case 0x11:
		c.HI = r[rs]
	case 0x12:
		r[rd] = c.LO
	case 0x13:
		c.LO = r[rs]
	case 0x14:
		r[rd] = r[rt] << (r[rs] & 63)
	case 0x16:
		r[rd] = r[rt] >> (r[rs] & 63)
	case 0x17:
		r[rd] = uint64(int64(r[rt]) >> (r[rs] & 63))
	case 0x18: // MULT
		p := int64(int32(r[rs])) * int64(int32(r[rt]))
		c.LO, c.HI = sext32(uint32(p)), sext32(uint32(p>>32))
	case 0x19: // MULTU
		p := uint64(uint32(r[rs])) * uint64(uint32(r[rt]))
		c.LO, c.HI = sext32(uint32(p)), sext32(uint32(p>>32))
	case 0x1A: // DIV
		n, d := int32(r[rs]), int32(r[rt])
		switch {
		case d == 0:
			c.HI = sext32(uint32(n))
			if n >= 0 {
				c.LO = ^uint64(0)
			} else {
				c.LO = 1
			}
		case n == math.MinInt32 && d == -1:
			c.LO, c.HI = sext32(uint32(n)), 0
		default:
			c.LO, c.HI = sext32(uint32(n/d)), sext32(uint32(n%d))
		}
	case 0x1B: // DIVU
		n, d := uint32(r[rs]), uint32(r[rt])
		if d == 0 {
			c.LO, c.HI = ^uint64(0), sext32(n)
		} else {
			c.LO, c.HI = sext32(n/d), sext32(n%d)
		}
	case 0x1C: // DMULT
		hi, lo := bits.Mul64(r[rs], r[rt])
		if int64(r[rs]) < 0 {
			hi -= r[rt]
		}
		if int64(r[rt]) < 0 {
			hi -= r[rs]
		}
		c.LO, c.HI = lo, hi
	case 0x1D: // DMULTU
		c.HI, c.LO = bits.Mul64(r[rs], r[rt])
	case 0x1E: // DDIV
		n, d := int64(r[rs]), int64(r[rt])
		switch {
		case d == 0:
			c.HI = uint64(n)
			if n >= 0 {
				c.LO = ^uint64(0)
			} else {
				c.LO = 1
			}
		case n == math.MinInt64 && d == -1:
			c.LO, c.HI = uint64(n), 0
		default:
			c.LO, c.HI = uint64(n/d), uint64(n%d)
		}
	case 0x1F: // DDIVU
		n, d := r[rs], r[rt]
		if d == 0 {
			c.LO, c.HI = ^uint64(0), n
		} else {
			c.LO, c.HI = n/d, n%d
		}
	case 0x20: // ADD
		a, b := int32(r[rs]), int32(r[rt])
		s := a + b
		if (a >= 0) == (b >= 0) && (s >= 0) != (a >= 0) {
			c.exception(excOv, 0)
			return
		}
		r[rd] = uint64(int64(s))
	case 0x21:
		r[rd] = sext32(uint32(r[rs]) + uint32(r[rt]))
	case 0x22: // SUB
		a, b := int32(r[rs]), int32(r[rt])
		s := a - b
		if (a >= 0) != (b >= 0) && (s >= 0) != (a >= 0) {
			c.exception(excOv, 0)
			return
		}
		r[rd] = uint64(int64(s))
	case 0x23:
		r[rd] = sext32(uint32(r[rs]) - uint32(r[rt]))
	case 0x24:
		r[rd] = r[rs] & r[rt]
	case 0x25:
		r[rd] = r[rs] | r[rt]
	case 0x26:
		r[rd] = r[rs] ^ r[rt]
	case 0x27:
		r[rd] = ^(r[rs] | r[rt])
	case 0x2A:
		r[rd] = b2u(int64(r[rs]) < int64(r[rt]))
	case 0x2B:
		r[rd] = b2u(r[rs] < r[rt])
	case 0x2C: // DADD
		a, b := int64(r[rs]), int64(r[rt])
		s := a + b
		if (a >= 0) == (b >= 0) && (s >= 0) != (a >= 0) {
			c.exception(excOv, 0)
			return
		}
		r[rd] = uint64(s)
	case 0x2D:
		r[rd] = r[rs] + r[rt]
	case 0x2E: // DSUB
		a, b := int64(r[rs]), int64(r[rt])
		s := a - b
		if (a >= 0) != (b >= 0) && (s >= 0) != (a >= 0) {
			c.exception(excOv, 0)
			return
		}
		r[rd] = uint64(s)
	case 0x2F:
		r[rd] = r[rs] - r[rt]
	case 0x30, 0x31, 0x32, 0x33, 0x34, 0x36: // TGE TGEU TLT TLTU TEQ TNE
		a, b := r[rs], r[rt]
		var t bool
		switch insn & 63 {
		case 0x30:
			t = int64(a) >= int64(b)
		case 0x31:
			t = a >= b
		case 0x32:
			t = int64(a) < int64(b)
		case 0x33:
			t = a < b
		case 0x34:
			t = a == b
		case 0x36:
			t = a != b
		}
		if t {
			c.exception(excTr, 0)
		}
	case 0x38:
		r[rd] = r[rt] << sa
	case 0x3A:
		r[rd] = r[rt] >> sa
	case 0x3B:
		r[rd] = uint64(int64(r[rt]) >> sa)
	case 0x3C:
		r[rd] = r[rt] << (sa + 32)
	case 0x3E:
		r[rd] = r[rt] >> (sa + 32)
	case 0x3F:
		r[rd] = uint64(int64(r[rt]) >> (sa + 32))
	default:
		c.exception(excRI, 0)
	}
}

func (c *CPU) regimm(insn uint32, target uint64) {
	rs := insn >> 21 & 31
	v := int64(c.R[rs])
	imm := uint64(int64(int16(insn)))
	switch insn >> 16 & 31 {
	case 0x00:
		c.branch(v < 0, target)
	case 0x01:
		c.branch(v >= 0, target)
	case 0x02:
		c.branchLikely(v < 0, target)
	case 0x03:
		c.branchLikely(v >= 0, target)
	case 0x08, 0x09, 0x0A, 0x0B, 0x0C, 0x0E: // TGEI TGEIU TLTI TLTIU TEQI TNEI
		a := c.R[rs]
		var t bool
		switch insn >> 16 & 31 {
		case 0x08:
			t = int64(a) >= int64(imm)
		case 0x09:
			t = a >= imm
		case 0x0A:
			t = int64(a) < int64(imm)
		case 0x0B:
			t = a < imm
		case 0x0C:
			t = a == imm
		case 0x0E:
			t = a != imm
		}
		if t {
			c.exception(excTr, 0)
		}
	case 0x10:
		c.R[31] = c.cur + 8
		c.branch(v < 0, target)
	case 0x11:
		c.R[31] = c.cur + 8
		c.branch(v >= 0, target)
	case 0x12:
		c.R[31] = c.cur + 8
		c.branchLikely(v < 0, target)
	case 0x13:
		c.R[31] = c.cur + 8
		c.branchLikely(v >= 0, target)
	default:
		c.exception(excRI, 0)
	}
}

func (c *CPU) cop0(insn uint32) {
	rt := insn >> 16 & 31
	rd := insn >> 11 & 31
	switch insn >> 21 & 31 {
	case 0x00: // MFC0
		c.R[rt] = sext32(uint32(c.readCP0(rd)))
	case 0x01: // DMFC0
		c.R[rt] = c.readCP0(rd)
	case 0x04: // MTC0
		c.writeCP0(rd, sext32(uint32(c.R[rt])))
	case 0x05: // DMTC0
		c.writeCP0(rd, c.R[rt])
	case 0x10:
		switch insn & 63 {
		case 0x01: // TLBR
			e := &c.TLB[c.CP0[cp0Index]&31]
			g := e.lo0 & e.lo1 & 1
			c.CP0[cp0PageMask] = e.mask
			c.CP0[cp0EntryHi] = e.hi
			c.CP0[cp0EntryLo0] = e.lo0&^1 | g
			c.CP0[cp0EntryLo1] = e.lo1&^1 | g
		case 0x02: // TLBWI
			c.tlbWrite(int(c.CP0[cp0Index] & 31))
		case 0x06: // TLBWR
			c.tlbWrite(int(c.random()))
		case 0x08: // TLBP
			c.CP0[cp0Index] = 1 << 31
			hi := c.CP0[cp0EntryHi]
			for i := range c.TLB {
				e := &c.TLB[i]
				mask := e.mask | 0x1FFF
				if uint32(hi)&^uint32(mask) == uint32(e.hi)&^uint32(mask) && (e.lo0&e.lo1&1 != 0 || e.hi&0xFF == hi&0xFF) {
					c.CP0[cp0Index] = uint64(i)
					break
				}
			}
		case 0x18: // ERET
			if c.CP0[cp0Status]&stERL != 0 {
				c.PC = c.CP0[cp0ErrorEPC]
				c.CP0[cp0Status] &^= stERL
			} else {
				c.PC = c.CP0[cp0EPC]
				c.CP0[cp0Status] &^= stEXL
			}
			c.NPC = c.PC + 4
			c.LLbit = false
		}
	}
}

func (c *CPU) tlbWrite(i int) {
	e := &c.TLB[i]
	e.mask = c.CP0[cp0PageMask] & 0x01FFE000
	e.hi = c.CP0[cp0EntryHi] &^ (e.mask | 0x1F00)
	g := c.CP0[cp0EntryLo0] & c.CP0[cp0EntryLo1] & 1
	e.lo0 = c.CP0[cp0EntryLo0]&^1 | g
	e.lo1 = c.CP0[cp0EntryLo1]&^1 | g
}

func (c *CPU) random() uint64 {
	w := c.CP0[cp0Wired] & 31
	if w >= 31 {
		return 31
	}
	return w + c.Cycles%(32-w)
}

func (c *CPU) readCP0(n uint32) uint64 {
	switch n {
	case cp0Random:
		return c.random()
	}
	return c.CP0[n]
}

func (c *CPU) writeCP0(n uint32, v uint64) {
	switch n {
	case cp0Index:
		c.CP0[n] = c.CP0[n]&(1<<31) | v&63
	case cp0Random, cp0PRId, cp0BadVAddr:
	case cp0EntryLo0, cp0EntryLo1:
		c.CP0[n] = v & 0x3FFFFFFF
	case cp0PageMask:
		c.CP0[n] = v & 0x01FFE000
	case cp0Wired:
		c.CP0[n] = v & 63
	case cp0Count:
		c.CP0[n] = v & 0xFFFFFFFF
	case cp0EntryHi:
		c.CP0[n] = v & 0xC00000FFFFFFE0FF
	case cp0Compare:
		c.CP0[n] = v & 0xFFFFFFFF
		c.setIP(7, false)
	case cp0Cause:
		c.CP0[n] = c.CP0[n]&^0x300 | v&0x300
	case cp0Context:
		c.CP0[n] = c.CP0[n]&0x7FFFF0 | v&^0x7FFFFF
	case cp0Config:
		c.CP0[n] = c.CP0[n]&^0x0F00800F | v&0x0F00800F
	default:
		c.CP0[n] = v
	}
}
