// Package ppc is a PowerPC 603e processor core (32-bit, big-endian), as
// in Sega's Model 3 arcade boards: the integer, branch, floating-point
// and system instructions, the BAT and page-table address translation,
// the decrementer and time base, and the exceptions. Written from the
// PowerPC Microprocessor Family programming environments manual and the
// 603e user's manual.
package ppc

import (
	"encoding/binary"
	"math"
)

// Bus is the physical address space.
type Bus interface {
	Read8(a uint32) uint8
	Read16(a uint32) uint16
	Read32(a uint32) uint32
	Read64(a uint32) uint64
	Write8(a uint32, v uint8)
	Write16(a uint32, v uint16)
	Write32(a uint32, v uint32)
	Write64(a uint32, v uint64)
}

// MSR bits.
const (
	msrLE  = 1 << 0
	msrRI  = 1 << 1
	msrDR  = 1 << 4
	msrIR  = 1 << 5
	msrIP  = 1 << 6
	msrFE1 = 1 << 8
	msrBE  = 1 << 9
	msrSE  = 1 << 10
	msrFE0 = 1 << 11
	msrME  = 1 << 12
	msrFP  = 1 << 13
	msrPR  = 1 << 14
	msrEE  = 1 << 15
	msrILE = 1 << 16
	msrPOW = 1 << 18
)

// SPR numbers used here.
const (
	sprXER    = 1
	sprLR     = 8
	sprCTR    = 9
	sprDSISR  = 18
	sprDAR    = 19
	sprDEC    = 22
	sprSDR1   = 25
	sprSRR0   = 26
	sprSRR1   = 27
	sprSPRG0  = 272
	sprEAR    = 282
	sprTBLw   = 284
	sprTBUw   = 285
	sprPVR    = 287
	sprIBAT0U = 528 // 528-535 IBATs, 536-543 DBATs
	sprHID0   = 1008
	sprHID1   = 1009
	sprIABR   = 1010
	sprDABR   = 1013
	sprTBLr   = 268
	sprTBUr   = 269
)

// Exception vectors (offsets; IP adds FFF00000).
const (
	excReset    = 0x100
	excMachine  = 0x200
	excDSI      = 0x300
	excISI      = 0x400
	excExternal = 0x500
	excAlign    = 0x600
	excProgram  = 0x700
	excFPU      = 0x800
	excDec      = 0x900
	excSyscall  = 0xC00
	excTrace    = 0xD00
)

// CPU is a PowerPC 603e.
type CPU struct {
	R     [32]uint32
	F     [32]float64
	CR    uint32
	XER   uint32
	LR    uint32
	CTR   uint32
	PC    uint32
	MSR   uint32
	FPSCR uint32
	SR    [16]uint32
	SPR   [1024]uint32
	TB    uint64
	DEC   uint32
	PVR   uint32

	// IRQ is the /INT line (level).
	IRQ bool

	// Cycles counts instructions run (the 603e retires about one a clock).
	Cycles uint64
	// TBDiv is clocks per time base tick (the bus clock / 4).
	TBDiv uint32
	tbAcc uint32

	decPending bool
	reserve    bool
	reserveAdr uint32

	// Bad counts instructions the core doesn't know (run as illegal).
	Bad uint64

	bus  Bus
	page Pager // the bus's plain memory pages, or nil
	exc  bool  // an exception was taken during this instruction

	// Translation caches: entries are good while gen and the MSR's
	// translation bits match.
	gen   uint32
	ifc   xlat
	ifMem []byte // the fetch page's memory, if plain memory
	dc    [64]xlat

	// SoftTLB makes translation misses the 603e's way: the processor
	// keeps a small TLB of its own and leaves reloading it to the
	// program's miss handlers (vectors 1000, 1100 and 1200), which see
	// four shadow registers in place of r0-r3 (MSR[TGPR]).
	SoftTLB bool
	tlb     [2][32][2]tlbEntry // instruction, data; 32 sets of two ways
	tlbLRU  [2][32]uint8       // the way to replace next
	tgpr    [4]uint32
	cur     uint32 // the instruction being run

	// side counts what a wait loop does not do: stores, reads from the
	// bus's devices, and reads of the time.
	side uint64
}

type xlat struct {
	gen, msr, page, pa uint32
	ok                 bool
	wr                 bool        // mem may be written too
	mem                *[4096]byte // the page's plain memory, or nil
}

// Pager is an optional Bus extension: the 4 KB page of plain memory at
// physical address pa (a multiple of 4096), or nil, and whether it may be
// written (RAM, not ROM). The processor then uses it without the bus. A
// bus whose pages move (a bank switch) calls FlushPages.
type Pager interface {
	Page(pa uint32) (mem []byte, ram bool)
}

// FlushPages drops cached translations and memory pages (after the MMU
// set-up or a memory bank changes).
func (c *CPU) FlushPages() { c.gen++ }

const msrXlat = msrIR | msrDR | msrPR

const msrTGPR = 1 << 17

// tlbEntry is one 603e TLB entry: the segment's VSID and page index it
// translates, and the RPA word (page, R, C, WIMG, PP).
type tlbEntry struct {
	ok  bool
	tag uint32 // vsid<<16 | page index
	rpa uint32
}

// setMSR sets the MSR, swapping r0-r3 with the shadow registers when
// TGPR changes.
func (c *CPU) setMSR(v uint32) {
	if (c.MSR^v)&msrTGPR != 0 {
		c.R[0], c.R[1], c.R[2], c.R[3], c.tgpr[0], c.tgpr[1], c.tgpr[2], c.tgpr[3] =
			c.tgpr[0], c.tgpr[1], c.tgpr[2], c.tgpr[3], c.R[0], c.R[1], c.R[2], c.R[3]
	}
	c.MSR = v
}

// pteg is the address of the page table group for a VSID and page index,
// by the primary (h 0) or secondary hash.
func (c *CPU) pteg(vsid, pi, h uint32) uint32 {
	hash := vsid&0x7FFFF ^ pi
	if h == 1 {
		hash = ^hash
	}
	hash &= 0x7FFFF
	sdr := c.SPR[sprSDR1]
	htaborg := sdr & 0xFFFF0000
	htabmask := sdr & 0x1FF
	return htaborg&0xFE000000 | (htaborg>>16&0x1FF|hash>>10&htabmask)<<16 | (hash&0x3FF)<<6
}

// softTLB looks ea up in the 603e's TLB, or takes the miss exception.
func (c *CPU) softTLB(ea uint32, data, write bool) (uint32, bool) {
	sr := c.SR[ea>>28]
	vsid := sr & 0xFFFFFF
	pi := ea >> 12 & 0xFFFF
	tag := vsid<<16 | pi
	side := 0
	if data {
		side = 1
	}
	set := pi & 31
	for w := 0; w < 2; w++ {
		e := &c.tlb[side][set][w]
		if e.ok && e.tag == tag {
			if write && e.rpa&0x80 == 0 {
				break // the first store to the page: the handler sets C
			}
			c.tlbLRU[side][set] = uint8(1 - w)
			return e.rpa&0xFFFFF000 | ea&0xFFF, true
		}
	}
	cmp := 0x80000000 | vsid<<7 | pi>>10
	c.SPR[978] = c.pteg(vsid, pi, 0) // HASH1
	c.SPR[979] = c.pteg(vsid, pi, 1) // HASH2
	vec := uint32(0x1000)
	if data {
		c.SPR[976], c.SPR[977] = ea, cmp // DMISS, DCMP
		vec = 0x1100
		if write {
			vec = 0x1200
		}
		c.PC = c.cur
	} else {
		c.SPR[980], c.SPR[981] = ea, cmp // IMISS, ICMP
	}
	key := sr & 0x40000000 // Ks
	if c.MSR&msrPR != 0 {
		key = sr & 0x20000000 // Kp
	}
	cr0 := c.CR >> 28
	c.exception(vec)
	srr1 := c.SPR[sprSRR1]&0xFFFF | cr0<<28 | uint32(c.tlbLRU[side][set])<<17
	if key != 0 {
		srr1 |= 1 << 19
	}
	if !data {
		srr1 |= 1 << 18
	}
	if write {
		srr1 |= 1 << 16
	}
	c.SPR[sprSRR1] = srr1
	c.setMSR(c.MSR | msrTGPR)
	return 0, false
}

// tlbLoad is tlbld or tlbli: the entry for ea from RPA, in the way the
// miss reported.
func (c *CPU) tlbLoad(ea uint32, data bool) {
	side, cmp := 0, c.SPR[981]
	if data {
		side, cmp = 1, c.SPR[977]
	}
	pi := ea >> 12 & 0xFFFF
	set := pi & 31
	w := c.SPR[sprSRR1] >> 17 & 1
	c.tlb[side][set][w] = tlbEntry{ok: true, tag: (cmp>>7&0xFFFFFF)<<16 | pi, rpa: c.SPR[982]}
	c.tlbLRU[side][set] = uint8(1 - w)
	c.gen++
}

// tlbInvalidate is tlbie: both ways of ea's set, on both sides.
func (c *CPU) tlbInvalidate(ea uint32) {
	set := ea >> 12 & 31
	for side := 0; side < 2; side++ {
		c.tlb[side][set] = [2]tlbEntry{}
	}
	c.gen++
}

// New makes a processor on bus, reset.
func New(bus Bus, pvr uint32) *CPU {
	c := &CPU{bus: bus, PVR: pvr, TBDiv: 4}
	c.page, _ = bus.(Pager)
	c.Reset()
	return c
}

// SetBus reconnects the bus (after a state is restored).
func (c *CPU) SetBus(b Bus) {
	c.bus = b
	c.page, _ = b.(Pager)
	c.gen++
}

// Reset starts at the reset vector with IP set (FFF00100).
func (c *CPU) Reset() {
	c.MSR = msrIP
	c.PC = 0xFFF00100
	c.SPR[sprPVR] = c.PVR
}

// --- address translation ---

// translate turns an effective address into a physical one; data says
// which BATs apply. ok is false for a translation miss (the exception is
// already taken).
func (c *CPU) translate(ea uint32, data, write bool) (uint32, bool) {
	if !data {
		return c.translateSlow(ea, data, write)
	}
	e := &c.dc[ea>>12&63]
	if e.ok && e.gen == c.gen && e.msr == c.MSR&msrXlat && e.page == ea>>12 {
		return e.pa | ea&0xFFF, true
	}
	pa, ok := c.translateSlow(ea, data, write)
	if ok {
		*e = xlat{gen: c.gen, msr: c.MSR & msrXlat, page: ea >> 12, pa: pa &^ 0xFFF, ok: true}
		if c.page != nil {
			if m, ram := c.page.Page(pa &^ 0xFFF); m != nil {
				e.mem, e.wr = (*[4096]byte)(m), ram
			}
		}
	}
	return pa, ok
}

func (c *CPU) translateSlow(ea uint32, data, write bool) (uint32, bool) {
	if data && c.MSR&msrDR == 0 || !data && c.MSR&msrIR == 0 {
		return ea, true
	}
	base := sprIBAT0U
	if data {
		base += 8
	}
	for i := 0; i < 4; i++ {
		u := c.SPR[base+i*2]
		l := c.SPR[base+i*2+1]
		if c.MSR&msrPR == 0 && u&2 == 0 || c.MSR&msrPR != 0 && u&1 == 0 {
			continue
		}
		bl := u >> 2 & 0x7FF
		mask := ^(bl<<17 | 0x1FFFF)
		if ea&mask == u&0xFFFE0000&mask {
			return l&0xFFFE0000&mask | ea&^mask, true
		}
	}
	if c.SoftTLB {
		return c.softTLB(ea, data, write)
	}
	if pa, ok := c.pageTable(ea); ok {
		return pa, true
	}
	if data {
		c.PC = c.cur
		c.SPR[sprDAR] = ea
		dsisr := uint32(0x40000000) // not found
		if write {
			dsisr |= 0x02000000
		}
		c.SPR[sprDSISR] = dsisr
		c.exception(excDSI)
	} else {
		c.exception(excISI)
		c.SPR[sprSRR1] |= 0x40000000
	}
	return 0, false
}

// pageTable searches the hashed page table (SDR1) for ea's page.
func (c *CPU) pageTable(ea uint32) (uint32, bool) {
	sr := c.SR[ea>>28]
	if sr&0x80000000 != 0 { // direct-store segment: not used
		return 0, false
	}
	vsid := sr & 0xFFFFFF
	pi := ea >> 12 & 0xFFFF
	api := pi >> 10
	sdr := c.SPR[sprSDR1]
	htaborg := sdr & 0xFFFF0000
	htabmask := sdr & 0x1FF
	for h := uint32(0); h < 2; h++ {
		hash := vsid&0x7FFFF ^ pi
		if h == 1 {
			hash = ^hash
		}
		hash &= 0x7FFFF
		pteg := htaborg&0xFE000000 | (htaborg>>16&0x1FF|hash>>10&htabmask)<<16 | (hash&0x3FF)<<6
		for i := uint32(0); i < 8; i++ {
			w0 := c.bus.Read32(pteg + i*8)
			if w0&0x80000000 == 0 || w0>>7&0xFFFFFF != vsid || w0>>6&1 != h || w0&0x3F != api {
				continue
			}
			w1 := c.bus.Read32(pteg + i*8 + 4)
			return w1&0xFFFFF000 | ea&0xFFF, true
		}
	}
	return 0, false
}

// --- memory access ---

// plain is the plain memory page a data address lies in, if its
// translation is cached; plainRAM is that if it may be written.
func (c *CPU) plain(ea uint32) *[4096]byte {
	e := &c.dc[ea>>12&63]
	if e.page == ea>>12 && e.gen == c.gen && e.msr == c.MSR&msrXlat && e.ok {
		return e.mem
	}
	return nil
}

func (c *CPU) plainRAM(ea uint32) *[4096]byte {
	e := &c.dc[ea>>12&63]
	if e.page == ea>>12 && e.gen == c.gen && e.msr == c.MSR&msrXlat && e.ok && e.wr {
		return e.mem
	}
	return nil
}

func (c *CPU) rd8(ea uint32) (uint8, bool) {
	if m := c.plain(ea); m != nil {
		return m[ea&0xFFF], true
	}
	pa, ok := c.translate(ea, true, false)
	if !ok {
		return 0, false
	}
	c.side++
	return c.bus.Read8(pa), true
}

func (c *CPU) rd16(ea uint32) (uint16, bool) {
	if m := c.plain(ea); m != nil && ea&0xFFF <= 4094 {
		return binary.BigEndian.Uint16(m[ea&0xFFF:]), true
	}
	pa, ok := c.translate(ea, true, false)
	if !ok {
		return 0, false
	}
	c.side++
	return c.bus.Read16(pa), true
}

func (c *CPU) rd32(ea uint32) (uint32, bool) {
	if m := c.plain(ea); m != nil && ea&0xFFF <= 4092 {
		return binary.BigEndian.Uint32(m[ea&0xFFF:]), true
	}
	pa, ok := c.translate(ea, true, false)
	if !ok {
		return 0, false
	}
	c.side++
	return c.bus.Read32(pa), true
}

func (c *CPU) rd64(ea uint32) (uint64, bool) {
	if m := c.plain(ea); m != nil && ea&0xFFF <= 4088 {
		return binary.BigEndian.Uint64(m[ea&0xFFF:]), true
	}
	pa, ok := c.translate(ea, true, false)
	if !ok {
		return 0, false
	}
	c.side++
	return c.bus.Read64(pa), true
}

func (c *CPU) wr8(ea uint32, v uint8) bool {
	c.side++
	if m := c.plainRAM(ea); m != nil {
		m[ea&0xFFF] = v
		return true
	}
	pa, ok := c.translate(ea, true, true)
	if ok {
		c.bus.Write8(pa, v)
	}
	return ok
}

func (c *CPU) wr16(ea uint32, v uint16) bool {
	c.side++
	if m := c.plainRAM(ea); m != nil && ea&0xFFF <= 4094 {
		binary.BigEndian.PutUint16(m[ea&0xFFF:], v)
		return true
	}
	pa, ok := c.translate(ea, true, true)
	if ok {
		c.bus.Write16(pa, v)
	}
	return ok
}

func (c *CPU) wr32(ea uint32, v uint32) bool {
	c.side++
	if m := c.plainRAM(ea); m != nil && ea&0xFFF <= 4092 {
		binary.BigEndian.PutUint32(m[ea&0xFFF:], v)
		return true
	}
	pa, ok := c.translate(ea, true, true)
	if ok {
		c.bus.Write32(pa, v)
	}
	return ok
}

func (c *CPU) wr64(ea uint32, v uint64) bool {
	c.side++
	if m := c.plainRAM(ea); m != nil && ea&0xFFF <= 4088 {
		binary.BigEndian.PutUint64(m[ea&0xFFF:], v)
		return true
	}
	pa, ok := c.translate(ea, true, true)
	if ok {
		c.bus.Write64(pa, v)
	}
	return ok
}

// --- exceptions ---

func (c *CPU) exception(vec uint32) {
	c.SPR[sprSRR0] = c.PC
	c.SPR[sprSRR1] = c.MSR & 0x87C0FF73
	ile := c.MSR&msrILE != 0
	m := c.MSR & (msrIP | msrME | msrILE)
	if ile {
		m |= msrLE
	}
	c.setMSR(m)
	if c.MSR&msrIP != 0 {
		c.PC = 0xFFF00000 | vec
	} else {
		c.PC = vec
	}
	c.exc = true
}

// Idle advances time by up to n instructions without running any (the
// program is in a wait loop), stopping early when the decrementer passes
// zero; it returns how many it skipped.
func (c *CPU) Idle(n int) int {
	if n <= 0 {
		return 0
	}
	div := uint64(c.TBDiv)
	if div == 0 {
		div = 1
	}
	acc := uint64(c.tbAcc) + uint64(n)
	ticks := acc / div
	if c.DEC&0x80000000 == 0 && ticks >= uint64(c.DEC)+1 {
		t := uint64(c.DEC) + 1
		used := int(t*div - uint64(c.tbAcc))
		c.Cycles += uint64(used)
		c.TB += t
		c.DEC -= uint32(t)
		c.tbAcc = 0
		c.decPending = true
		return used
	}
	c.Cycles += uint64(n)
	c.TB += ticks
	c.DEC -= uint32(ticks)
	c.tbAcc = uint32(acc % div)
	return n
}

// Settle runs up to n instructions looking for a wait loop: one that
// comes back to where it started with every register as it was, having
// stored nothing and read only plain memory (and not the time). Nothing
// in it can change until something outside does. It returns how many
// instructions ran and the loop's length, 0 if it found none.
func (c *CPU) Settle(n int) (ran, length int) {
	if c.decLoop() {
		return 0, 3
	}
	pc, side := c.PC, c.side
	r, f, cr, xer, lr, ctr, msr, fpscr := c.R, c.F, c.CR, c.XER, c.LR, c.CTR, c.MSR, c.FPSCR
	for ran < n {
		c.Step()
		ran++
		if c.side != side {
			return ran, 0
		}
		if c.PC == pc {
			if c.R != r || c.CR != cr || c.LR != lr || c.CTR != ctr || c.MSR != msr || c.XER != xer || c.FPSCR != fpscr {
				return ran, 0
			}
			for i := range f { // by their bits: a NaN is not equal to itself
				if math.Float64bits(c.F[i]) != math.Float64bits(f[i]) {
					return ran, 0
				}
			}
			return ran, ran
		}
	}
	return ran, 0
}

// decLoop reports whether the program is in a loop that waits for the
// decrementer to be set again, by its interrupt: mfdec rX; cmpwi rX,0;
// blt back, with the decrementer negative. The value it last read does
// not matter while it stays so.
func (c *CPU) decLoop() bool {
	if c.DEC&0x80000000 == 0 || c.DEC < 0x81000000 || c.ifMem == nil || c.ifc.page != c.PC>>12 || c.ifc.gen != c.gen || c.ifc.msr != c.MSR&msrXlat {
		return false
	}
	at := func(pc uint32) uint32 {
		if pc>>12 != c.PC>>12 {
			return 0
		}
		return binary.BigEndian.Uint32(c.ifMem[pc&0xFFF:])
	}
	for start := c.PC - 8; ; start += 4 {
		a := at(start)
		rx := a >> 21 & 31
		if a&^(31<<21) == 0x7C1602A6 && at(start+4) == 0x2C000000|rx<<16 && at(start+8) == 0x4180FFF8 {
			// (between the read and the compare rX is negative already)
			return start == c.PC || start == c.PC-4 && c.R[rx]&0x80000000 != 0 || start == c.PC-8 && c.CR&0x80000000 != 0
		}
		if start == c.PC {
			return false
		}
	}
}

// SkipLoop goes round a wait loop of the given length as often as fits in
// n instructions without the decrementer passing zero, without running
// it: the outcome is exactly that of running it. It returns the
// instructions skipped.
func (c *CPU) SkipLoop(n, length int) int {
	if c.DEC&0x80000000 == 0 {
		if left := (uint64(c.DEC)+1)*uint64(max(c.TBDiv, 1)) - uint64(c.tbAcc); uint64(n) >= left {
			n = int(left) - 1
		}
	}
	return c.Idle(n - n%length)
}

// WaitLoop reports whether the code at pc is a poll loop that only reads
// memory: lwz rX,d(rA); cmpwi rX,imm; bc back to pc.
func (c *CPU) WaitLoop(pc uint32) bool {
	e := &c.ifc // only in the page being run, so no translation faults
	if !e.ok || e.gen != c.gen || e.msr != c.MSR&msrXlat || e.page != pc>>12 || pc&0xFFF > 0xFF4 {
		return false
	}
	pa := e.pa | pc&0xFFF
	a, b, br := c.bus.Read32(pa), c.bus.Read32(pa+4), c.bus.Read32(pa+8)
	if a>>26 != 32 || b>>26 != 11 || br>>26 != 16 || br&3 != 0 {
		return false
	}
	rd, ra := a>>21&31, a>>16&31
	if rd == ra || b>>16&31 != rd || br>>21&4 == 0 { // the branch must not count down CTR
		return false
	}
	return int32(int16(br&0xFFFC)) == -8
}

// Step runs one instruction (or takes a pending interrupt).
func (c *CPU) Step() {
	c.Cycles++
	c.tbAcc++
	if c.tbAcc >= c.TBDiv {
		c.tbAcc = 0
		c.TB++
		old := c.DEC
		c.DEC--
		if old&0x80000000 == 0 && c.DEC&0x80000000 != 0 {
			c.decPending = true
		}
	}
	if c.MSR&msrEE != 0 {
		if c.IRQ {
			c.exception(excExternal)
			return
		}
		if c.decPending {
			c.decPending = false
			c.exception(excDec)
			return
		}
	}
	var insn uint32
	e := &c.ifc
	if e.ok && e.gen == c.gen && e.msr == c.MSR&msrXlat && e.page == c.PC>>12 {
		if c.ifMem != nil {
			o := c.PC & 0xFFF
			insn = uint32(c.ifMem[o])<<24 | uint32(c.ifMem[o+1])<<16 | uint32(c.ifMem[o+2])<<8 | uint32(c.ifMem[o+3])
		} else {
			insn = c.bus.Read32(e.pa | c.PC&0xFFF)
		}
	} else {
		pa, ok := c.translateSlow(c.PC, false, false)
		if !ok {
			return
		}
		*e = xlat{gen: c.gen, msr: c.MSR & msrXlat, page: c.PC >> 12, pa: pa &^ 0xFFF, ok: true}
		c.ifMem = nil
		if c.page != nil {
			c.ifMem, _ = c.page.Page(pa &^ 0xFFF)
		}
		insn = c.bus.Read32(pa)
	}
	c.exc = false
	cur := c.PC
	c.cur = cur
	c.PC += 4
	c.exec(insn, cur)
}

// program raises a program exception (reason bits in SRR1), with SRR0 at
// the failing instruction.
func (c *CPU) program(cur uint32, reason uint32) {
	c.PC = cur
	c.exception(excProgram)
	c.SPR[sprSRR1] |= reason
}

func (c *CPU) illegal(cur uint32) {
	c.Bad++
	c.program(cur, 0x00080000)
}

// --- condition register and XER ---

func (c *CPU) setCR(field uint32, v uint32) {
	sh := (7 - field) * 4
	c.CR = c.CR&^(0xF<<sh) | (v&0xF)<<sh
}

func (c *CPU) cr0(v uint32) {
	var f uint32
	switch {
	case int32(v) < 0:
		f = 8
	case v > 0:
		f = 4
	default:
		f = 2
	}
	if c.XER&0x80000000 != 0 {
		f |= 1
	}
	c.setCR(0, f)
}

func (c *CPU) setCA(on bool) {
	if on {
		c.XER |= 0x20000000
	} else {
		c.XER &^= 0x20000000
	}
}

func (c *CPU) ca() uint32 { return c.XER >> 29 & 1 }

func (c *CPU) setOV(on bool) {
	if on {
		c.XER |= 0xC0000000
	} else {
		c.XER &^= 0x40000000
	}
}

// --- the decoder ---

func rotl(v uint32, n uint32) uint32 { return v<<(n&31) | v>>((32-n)&31) }

// mask is the PowerPC MASK(mb, me): ones from bit mb to bit me (bit 0 the
// MSB), wrapping.
func mask(mb, me uint32) uint32 {
	a := uint32(0xFFFFFFFF) >> mb
	b := uint32(0xFFFFFFFF) << (31 - me)
	if mb <= me {
		return a & b
	}
	return a | b
}

func (c *CPU) ea(ra uint32, d uint32) uint32 {
	if ra == 0 {
		return d
	}
	return c.R[ra] + d
}

func (c *CPU) exec(insn, cur uint32) {
	op := insn >> 26
	rd := insn >> 21 & 31
	ra := insn >> 16 & 31
	rb := insn >> 11 & 31
	simm := uint32(int32(int16(insn)))
	uimm := insn & 0xFFFF
	switch op {
	case 3: // twi
		if c.trap(rd, c.R[ra], simm) {
			c.program(cur, 0x00020000)
		}
	case 7: // mulli
		c.R[rd] = uint32(int32(c.R[ra]) * int32(simm))
	case 8: // subfic
		a := c.R[ra]
		c.R[rd] = simm - a
		c.setCA(uint64(^a)+uint64(simm)+1 > 0xFFFFFFFF)
	case 10: // cmpli
		c.cmp(rd>>2, uint64(c.R[ra]), uint64(uimm), false)
	case 11: // cmpi
		c.cmp(rd>>2, uint64(int64(int32(c.R[ra]))), uint64(int64(int32(simm))), true)
	case 12, 13: // addic, addic.
		a := c.R[ra]
		r := a + simm
		c.setCA(r < a)
		c.R[rd] = r
		if op == 13 {
			c.cr0(r)
		}
	case 14: // addi
		c.R[rd] = c.ea(ra, simm)
	case 15: // addis
		c.R[rd] = c.ea(ra, uimm<<16)
	case 16: // bc
		bd := uint32(int32(int16(insn & 0xFFFC)))
		if c.branchCond(rd, ra) {
			if insn&2 != 0 {
				c.PC = bd
			} else {
				c.PC = cur + bd
			}
		}
		if insn&1 != 0 {
			c.LR = cur + 4
		}
	case 17: // sc
		c.exception(excSyscall)
	case 18: // b
		li := uint32(int32(insn<<6) >> 6 &^ 3)
		if insn&1 != 0 {
			c.LR = cur + 4
		}
		if insn&2 != 0 {
			c.PC = li
		} else {
			c.PC = cur + li
		}
	case 19:
		c.op19(insn, cur)
	case 20: // rlwimi
		sh, mb, me := rb, insn>>6&31, insn>>1&31
		m := mask(mb, me)
		c.R[ra] = rotl(c.R[rd], sh)&m | c.R[ra]&^m
		if insn&1 != 0 {
			c.cr0(c.R[ra])
		}
	case 21: // rlwinm
		sh, mb, me := rb, insn>>6&31, insn>>1&31
		c.R[ra] = rotl(c.R[rd], sh) & mask(mb, me)
		if insn&1 != 0 {
			c.cr0(c.R[ra])
		}
	case 23: // rlwnm
		mb, me := insn>>6&31, insn>>1&31
		c.R[ra] = rotl(c.R[rd], c.R[rb]&31) & mask(mb, me)
		if insn&1 != 0 {
			c.cr0(c.R[ra])
		}
	case 24: // ori
		c.R[ra] = c.R[rd] | uimm
	case 25: // oris
		c.R[ra] = c.R[rd] | uimm<<16
	case 26: // xori
		c.R[ra] = c.R[rd] ^ uimm
	case 27: // xoris
		c.R[ra] = c.R[rd] ^ uimm<<16
	case 28: // andi.
		c.R[ra] = c.R[rd] & uimm
		c.cr0(c.R[ra])
	case 29: // andis.
		c.R[ra] = c.R[rd] & (uimm << 16)
		c.cr0(c.R[ra])
	case 31:
		c.op31(insn, cur)
	case 32, 33: // lwz, lwzu
		a := c.ea(ra, simm)
		if v, ok := c.rd32(a); ok {
			c.R[rd] = v
			if op == 33 {
				c.R[ra] = a
			}
		}
	case 34, 35: // lbz, lbzu
		a := c.ea(ra, simm)
		if v, ok := c.rd8(a); ok {
			c.R[rd] = uint32(v)
			if op == 35 {
				c.R[ra] = a
			}
		}
	case 36, 37: // stw, stwu
		a := c.ea(ra, simm)
		if c.wr32(a, c.R[rd]) && op == 37 {
			c.R[ra] = a
		}
	case 38, 39: // stb, stbu
		a := c.ea(ra, simm)
		if c.wr8(a, uint8(c.R[rd])) && op == 39 {
			c.R[ra] = a
		}
	case 40, 41: // lhz, lhzu
		a := c.ea(ra, simm)
		if v, ok := c.rd16(a); ok {
			c.R[rd] = uint32(v)
			if op == 41 {
				c.R[ra] = a
			}
		}
	case 42, 43: // lha, lhau
		a := c.ea(ra, simm)
		if v, ok := c.rd16(a); ok {
			c.R[rd] = uint32(int32(int16(v)))
			if op == 43 {
				c.R[ra] = a
			}
		}
	case 44, 45: // sth, sthu
		a := c.ea(ra, simm)
		if c.wr16(a, uint16(c.R[rd])) && op == 45 {
			c.R[ra] = a
		}
	case 46: // lmw
		a := c.ea(ra, simm)
		for r := rd; r < 32; r++ {
			v, ok := c.rd32(a)
			if !ok {
				return
			}
			c.R[r] = v
			a += 4
		}
	case 47: // stmw
		a := c.ea(ra, simm)
		for r := rd; r < 32; r++ {
			if !c.wr32(a, c.R[r]) {
				return
			}
			a += 4
		}
	case 48, 49: // lfs, lfsu
		if !c.fpOK(cur) {
			return
		}
		a := c.ea(ra, simm)
		if v, ok := c.rd32(a); ok {
			c.F[rd] = float64(math.Float32frombits(v))
			if op == 49 {
				c.R[ra] = a
			}
		}
	case 50, 51: // lfd, lfdu
		if !c.fpOK(cur) {
			return
		}
		a := c.ea(ra, simm)
		if v, ok := c.rd64(a); ok {
			c.F[rd] = math.Float64frombits(v)
			if op == 51 {
				c.R[ra] = a
			}
		}
	case 52, 53: // stfs, stfsu
		if !c.fpOK(cur) {
			return
		}
		a := c.ea(ra, simm)
		if c.wr32(a, math.Float32bits(float32(c.F[rd]))) && op == 53 {
			c.R[ra] = a
		}
	case 54, 55: // stfd, stfdu
		if !c.fpOK(cur) {
			return
		}
		a := c.ea(ra, simm)
		if c.wr64(a, math.Float64bits(c.F[rd])) && op == 55 {
			c.R[ra] = a
		}
	case 59:
		if !c.fpOK(cur) {
			return
		}
		c.op59(insn, cur)
	case 63:
		if !c.fpOK(cur) {
			return
		}
		c.op63(insn, cur)
	default:
		c.illegal(cur)
	}
}

func (c *CPU) fpOK(cur uint32) bool {
	if c.MSR&msrFP == 0 {
		c.PC = cur
		c.exception(excFPU)
		return false
	}
	return true
}

func (c *CPU) cmp(field uint32, a, b uint64, signed bool) {
	var f uint32
	lt := a < b
	gt := a > b
	if signed {
		lt = int64(a) < int64(b)
		gt = int64(a) > int64(b)
	}
	switch {
	case lt:
		f = 8
	case gt:
		f = 4
	default:
		f = 2
	}
	if c.XER&0x80000000 != 0 {
		f |= 1
	}
	c.setCR(field, f)
}

func (c *CPU) trap(to uint32, a, b uint32) bool {
	sa, sb := int32(a), int32(b)
	return to&16 != 0 && sa < sb || to&8 != 0 && sa > sb || to&4 != 0 && a == b ||
		to&2 != 0 && a < b || to&1 != 0 && a > b
}

// branchCond evaluates BO and BI (decrementing CTR as BO says).
func (c *CPU) branchCond(bo, bi uint32) bool {
	if bo&4 == 0 {
		c.CTR--
	}
	ctrOK := bo&4 != 0 || (c.CTR != 0) != (bo&2 != 0)
	condOK := bo&16 != 0 || (c.CR>>(31-bi)&1 != 0) == (bo&8 != 0)
	return ctrOK && condOK
}

func (c *CPU) op19(insn, cur uint32) {
	bt := insn >> 21 & 31
	ba := insn >> 16 & 31
	bb := insn >> 11 & 31
	bit := func(n uint32) uint32 { return c.CR >> (31 - n) & 1 }
	setb := func(n, v uint32) { c.CR = c.CR&^(1<<(31-n)) | (v&1)<<(31-n) }
	switch insn >> 1 & 1023 {
	case 0: // mcrf
		c.setCR(bt>>2, c.CR>>((7-ba>>2)*4)&0xF)
	case 16: // bclr
		target := c.LR &^ 3
		if c.branchCond(bt, ba) {
			c.PC = target
		}
		if insn&1 != 0 {
			c.LR = cur + 4
		}
	case 528: // bcctr
		target := c.CTR &^ 3
		if bt&16 != 0 || (c.CR>>(31-ba)&1 != 0) == (bt&8 != 0) {
			c.PC = target
		}
		if insn&1 != 0 {
			c.LR = cur + 4
		}
	case 33: // crnor
		setb(bt, ^(bit(ba) | bit(bb)))
	case 129: // crandc
		setb(bt, bit(ba)&^bit(bb))
	case 193: // crxor
		setb(bt, bit(ba)^bit(bb))
	case 225: // crnand
		setb(bt, ^(bit(ba) & bit(bb)))
	case 257: // crand
		setb(bt, bit(ba)&bit(bb))
	case 289: // creqv
		setb(bt, ^(bit(ba) ^ bit(bb)))
	case 417: // crorc
		setb(bt, bit(ba)|^bit(bb))
	case 449: // cror
		setb(bt, bit(ba)|bit(bb))
	case 50: // rfi
		m := c.SPR[sprSRR1]
		c.setMSR((c.MSR&^0x87C0FF73 | m&0x87C0FF73) &^ msrTGPR)
		c.PC = c.SPR[sprSRR0] &^ 3
	case 150: // isync
	default:
		c.illegal(cur)
	}
}
