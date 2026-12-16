package arm

import (
	"encoding/binary"
	"sync"
)

const (
	accRead = iota
	accWrite
	accExec
)

func (c *CPU) FlushTLB() {
	c.xTag = 0xffffffff
	for p := 0; p < 2; p++ {
		for i := range c.tlbR[p] {
			c.tlbR[p][i].tag = 0
			c.tlbW[p][i].tag = 0
			c.tlbX[p][i].tag = 0
		}
	}
}

// FlushTLBPage forgets the translations of the 4 KB page holding va.
func (c *CPU) FlushTLBPage(va uint32) {
	c.xTag = 0xffffffff
	i := (va >> 12) & (tlbSize - 1)
	for p := 0; p < 2; p++ {
		c.tlbR[p][i].tag = 0
		c.tlbW[p][i].tag = 0
		c.tlbX[p][i].tag = 0
	}
}

func (c *CPU) physRead32(pa uint32) uint32 {
	o := pa - c.RamBase
	if o < uint32(len(c.Ram))-3 {
		return binary.LittleEndian.Uint32(c.Ram[o:])
	}
	if f, ok := pageMaps.Load(c); ok { // page tables in memory the page map places
		if m, ok := f.(PageMap)(pa&^0xfff, false); ok && m+pa&0xfff < uint32(len(c.Ram))-3 {
			return binary.LittleEndian.Uint32(c.Ram[m+pa&0xfff:])
		}
	}
	return c.Bus.Read(pa, 4)
}

// translate returns physical address; on fault returns ok=false and fsr.
func (c *CPU) translate(va uint32, acc int, priv bool) (pa uint32, fsr uint32, ok bool) {
	if !c.mmuOn {
		if va < c.nullGuard && acc != accExec {
			return 0, 0x5, false // a translation fault: nothing is there
		}
		return va, 0, true
	}
	var ttb uint32
	n := c.TTBCR & 7
	if n != 0 && va>>(32-n) != 0 {
		ttb = c.TTBR1&0xffffc000 | (va>>20)<<2
	} else {
		mask := uint32(0xffffffff) << (14 - n)
		ttb = c.TTBR0&mask | ((va<<n)>>n>>20)<<2
	}
	d := c.physRead32(ttb)
	v5 := c.V5 || c.V6 && c.SCTLR&(1<<23) == 0
	var ap, dom uint32
	var xn, page bool
	switch d & 3 {
	case 0, 3:
		if pa, ok := c.staleSection(va, priv); ok {
			return pa, 0, true
		}
		return 0, 0x5, false
	case 1:
		dom = (d >> 5) & 0xf
		page = true
		d2 := c.physRead32(d&0xfffffc00 | ((va>>12)&0xff)<<2)
		switch d2 & 3 {
		case 0:
			return 0, 0x7 | dom<<4, false
		case 1:
			pa = d2&0xffff0000 | va&0xffff
			xn = d2&0x8000 != 0
		default:
			pa = d2&0xfffff000 | va&0xfff
			xn = d2&1 != 0
		}
		ap = (d2>>4)&3 | ((d2>>9)&1)<<2
		if v5 && d2&3 != 3 {
			// ARMv5: one AP field per quarter of the page, no XN or APX
			// (an ARMv6 "extended small page", type 3, has one AP field)
			sub := (va >> 10) & 3
			if d2&3 == 1 {
				sub = (va >> 14) & 3
			}
			ap, xn = (d2>>(4+2*sub))&3, false
		} else if v5 {
			xn = false // type 3: bit 0 is part of the type, not XN
		}
	case 2:
		if d&(1<<18) != 0 {
			pa = d&0xff000000 | va&0x00ffffff
			dom = 0
		} else {
			pa = d&0xfff00000 | va&0x000fffff
			dom = (d >> 5) & 0xf
		}
		ap = (d>>10)&3 | ((d>>15)&1)<<2
		xn = d&0x10 != 0
		if v5 { // bit 4 must be set on ARMv5 and means nothing
			ap, xn = (d>>10)&3, false
			pa = d&0xfff00000 | va&0x000fffff
			dom = (d >> 5) & 0xf
		}
	}
	dt := (c.DACR >> (dom * 2)) & 3
	if dt == 3 {
		return pa, 0, true
	}
	if dt != 1 {
		if page {
			return 0, 0xb | dom<<4, false
		}
		return 0, 0x9 | dom<<4, false
	}
	var r, w bool
	if c.SCTLR&(1<<29) != 0 { // AFE
		if ap&1 == 0 {
			if page {
				return 0, 0x6 | dom<<4, false
			}
			return 0, 0x3 | dom<<4, false
		}
		r = priv || ap&2 != 0
		w = r && ap&4 == 0
	} else {
		switch ap {
		case 0:
		case 1:
			r, w = priv, priv
		case 2:
			r, w = true, priv
		case 3:
			r, w = true, true
		case 5:
			r = priv
		case 6, 7:
			r = true
		}
	}
	okk := false
	switch acc {
	case accRead:
		okk = r
	case accWrite:
		okk = w
	case accExec:
		okk = r && !xn
	}
	if !okk {
		if page {
			return 0, 0xf | dom<<4, false
		}
		return 0, 0xd | dom<<4, false
	}
	return pa, 0, true
}

// fill looks up/creates a TLB entry. Returns nil on fault (fault raised unless probe).
func (c *CPU) fill(tlb *[2][tlbSize]tlbEnt, va uint32, acc int) *tlbEnt {
	pa, fsr, ok := c.translate(va, acc, c.priv != 0)
	if !ok {
		if acc == accExec {
			c.IFAR = va
			c.IFSR = fsr & 0xf
			c.enterException(excPrefetch, c.R[15]+4)
			c.branch = false
		} else {
			c.dataAbort(va, fsr, acc == accWrite)
		}
		return nil
	}
	e := &tlb[c.priv][(va>>12)&(tlbSize-1)]
	e.tag = va>>12 + 1
	ppage := pa &^ 0xfff
	o := ppage - c.RamBase
	if c.RamAlias != 0 && o >= c.RamAlias && o-c.RamAlias < uint32(len(c.Ram)) {
		o -= c.RamAlias // second view of the same memory
	}
	if o >= uint32(len(c.Ram)) {
		if m, ok := c.mirrorOffset(ppage); ok {
			o = m
		}
	}
	if o >= uint32(len(c.Ram)) {
		if f, ok := pageMaps.Load(c); ok {
			if m, ok := f.(PageMap)(ppage, acc == accWrite); ok {
				o = m
			}
		}
	}
	if o < uint32(len(c.Ram)) {
		e.ram = true
		e.off = o
		if acc == accWrite && c.jitCode != nil && c.jitCode[o>>12] != 0 {
			// translated code came from this page: stores go the slow
			// way, which forgets what they write over (jitCodeWrite)
			e.ram, e.off = false, o|1
		}
	} else {
		e.ram = false
		e.off = ppage
	}
	return e
}

func (c *CPU) fetch32(va uint32) (uint32, bool) {
	e := &c.tlbX[c.priv][(va>>12)&(tlbSize-1)]
	if e.tag != va>>12+1 {
		if e = c.fill(&c.tlbX, va, accExec); e == nil {
			return 0, false
		}
	}
	if e.ram {
		if va&3 == 0 {
			c.xTag, c.xOff = va>>12, e.off
		}
		return binary.LittleEndian.Uint32(c.Ram[e.off+va&0xfff:]), true
	}
	return c.Bus.Read(e.off|va&0xfff, 4), true
}

func (c *CPU) fetch16(va uint32) (uint32, bool) {
	e := &c.tlbX[c.priv][(va>>12)&(tlbSize-1)]
	if e.tag != va>>12+1 {
		if e = c.fill(&c.tlbX, va, accExec); e == nil {
			return 0, false
		}
	}
	if e.ram {
		c.xTag, c.xOff = va>>12, e.off
		return uint32(binary.LittleEndian.Uint16(c.Ram[e.off+(va^c.hx())&0xfff:])), true
	}
	return c.Bus.Read(e.off|va&0xfff, 2), true
}

func (c *CPU) Read8(va uint32) (uint32, bool) {
	e := &c.tlbR[c.priv][(va>>12)&(tlbSize-1)]
	if e.tag != va>>12+1 {
		if e = c.fill(&c.tlbR, va, accRead); e == nil {
			return 0, false
		}
	}
	if e.ram {
		return uint32(c.Ram[e.off+(va^c.bx())&0xfff]), true
	}
	return c.Bus.Read(e.off|va&0xfff, 1) & 0xff, true
}

func (c *CPU) Read16(va uint32) (uint32, bool) {
	if va&1 != 0 && c.BE {
		// the ARM7 reads the aligned halfword and rotates it by a byte
		h, ok := c.Read16(va &^ 1)
		return h>>8&0xff | (h&0xff)<<24, ok
	}
	if va&0xfff == 0xfff {
		a, ok := c.Read8(va)
		if !ok {
			return 0, false
		}
		b, ok := c.Read8(va + 1)
		return a | b<<8, ok
	}
	e := &c.tlbR[c.priv][(va>>12)&(tlbSize-1)]
	if e.tag != va>>12+1 {
		if e = c.fill(&c.tlbR, va, accRead); e == nil {
			return 0, false
		}
	}
	if e.ram {
		return uint32(binary.LittleEndian.Uint16(c.Ram[e.off+(va^c.hx())&0xfff:])), true
	}
	return c.Bus.Read(e.off|va&0xfff, 2) & 0xffff, true
}

func (c *CPU) Read32(va uint32) (uint32, bool) {
	if va&3 != 0 && c.V5 {
		v, ok := c.Read32(va &^ 3)
		r := (va & 3) * 8
		return v>>r | v<<(32-r), ok
	}
	if va&0xfff > 0xffc {
		var v uint32
		for i := uint32(0); i < 4; i++ {
			b, ok := c.Read8(va + i)
			if !ok {
				return 0, false
			}
			v |= b << (8 * i)
		}
		return v, true
	}
	e := &c.tlbR[c.priv][(va>>12)&(tlbSize-1)]
	if e.tag != va>>12+1 {
		if e = c.fill(&c.tlbR, va, accRead); e == nil {
			return 0, false
		}
	}
	if e.ram {
		return binary.LittleEndian.Uint32(c.Ram[e.off+va&0xfff:]), true
	}
	return c.Bus.Read(e.off|va&0xfff, 4), true
}

func (c *CPU) Write8(va, v uint32) bool {
	e := &c.tlbW[c.priv][(va>>12)&(tlbSize-1)]
	if e.tag != va>>12+1 {
		if e = c.fill(&c.tlbW, va, accWrite); e == nil {
			return false
		}
	}
	if e.ram {
		if c.journalOn {
			c.note(e.off+(va^c.bx())&0xfff, 1)
		}
		c.Ram[e.off+(va^c.bx())&0xfff] = byte(v)
	} else if e.off&1 != 0 {
		c.codeStore(e.off&^1+(va^c.bx())&0xfff, 1, v)
	} else {
		c.Bus.Write(e.off|va&0xfff, 1, v&0xff)
	}
	return true
}

func (c *CPU) Write16(va, v uint32) bool {
	if c.BE {
		va &^= 1 // the ARM7 ignores the low address bit of a halfword store
	}
	if va&0xfff == 0xfff {
		// probe second page first so a fault leaves nothing written
		if _, _, ok := c.translate(va+1, accWrite, c.priv != 0); !ok {
			return c.Write8(va+1, v>>8)
		}
		return c.Write8(va, v) && c.Write8(va+1, v>>8)
	}
	e := &c.tlbW[c.priv][(va>>12)&(tlbSize-1)]
	if e.tag != va>>12+1 {
		if e = c.fill(&c.tlbW, va, accWrite); e == nil {
			return false
		}
	}
	if e.ram {
		if c.journalOn {
			c.note(e.off+(va^c.hx())&0xfff, 2)
		}
		binary.LittleEndian.PutUint16(c.Ram[e.off+(va^c.hx())&0xfff:], uint16(v))
	} else if e.off&1 != 0 {
		c.codeStore(e.off&^1+(va^c.hx())&0xfff, 2, v)
	} else {
		c.Bus.Write(e.off|va&0xfff, 2, v&0xffff)
	}
	return true
}

func (c *CPU) Write32(va, v uint32) bool {
	if va&3 != 0 && c.V5 {
		va &^= 3 // ARMv5 ignores the low address bits of a word store
	}
	if va&0xfff > 0xffc {
		if _, _, ok := c.translate(va+3, accWrite, c.priv != 0); !ok {
			return c.Write8(va+3, v>>24)
		}
		for i := uint32(0); i < 4; i++ {
			if !c.Write8(va+i, v>>(8*i)) {
				return false
			}
		}
		return true
	}
	e := &c.tlbW[c.priv][(va>>12)&(tlbSize-1)]
	if e.tag != va>>12+1 {
		if e = c.fill(&c.tlbW, va, accWrite); e == nil {
			return false
		}
	}
	if e.ram {
		if c.journalOn {
			c.note(e.off+va&0xfff, 4)
		}
		binary.LittleEndian.PutUint32(c.Ram[e.off+va&0xfff:], v)
	} else if e.off&1 != 0 {
		c.codeStore(e.off&^1+va&0xfff, 4, v)
	} else {
		c.Bus.Write(e.off|va&0xfff, 4, v)
	}
	return true
}

// codeStore stores n bytes of v at RAM offset o, in a page that translated
// code came from: the blocks it writes over are forgotten first.
func (c *CPU) codeStore(o, n, v uint32) {
	c.jitCodeWrite(o, n)
	if c.journalOn {
		c.note(o, int(n))
	}
	switch n {
	case 1:
		c.Ram[o] = byte(v)
	case 2:
		binary.LittleEndian.PutUint16(c.Ram[o:], uint16(v))
	default:
		binary.LittleEndian.PutUint32(c.Ram[o:], v)
	}
}

// RAMWritten tells the CPU that a device wrote n bytes of its RAM at offset
// off (a DMA transfer): translated code that came from there is forgotten.
func (c *CPU) RAMWritten(off, n uint32) {
	if c.jitCode == nil || n == 0 {
		return
	}
	for p := off >> 12; p <= (off+n-1)>>12 && int(p) < len(c.jitCode); p++ {
		if c.jitCode[p] != 0 {
			lo, hi := max(off, p<<12), min(off+n, (p+1)<<12)
			c.jitCodeWrite(lo, hi-lo)
		}
	}
}

// user-mode forced access (LDRT/STRT)
func (c *CPU) asUser(f func() bool) bool {
	p := c.priv
	c.priv = 0
	r := f()
	if c.Mode != ModeUSR && c.Mode != ModeABT {
		c.priv = p
	} else if c.Mode == ModeABT {
		c.priv = 1
	}
	return r
}

// ramSpan returns the RAM behind n words at va when they are word-aligned,
// lie in one page, and that page is already mapped as plain RAM in tlb (so
// no fault or device access can happen); otherwise nil.
func (c *CPU) ramSpan(tlb *[2][tlbSize]tlbEnt, va, n uint32) []byte {
	if va&3 != 0 || n == 0 || va&0xfff+4*n > 0x1000 {
		return nil
	}
	e := &tlb[c.priv][(va>>12)&(tlbSize-1)]
	if e.tag != va>>12+1 || !e.ram {
		return nil
	}
	o := e.off + va&0xfff
	return c.Ram[o : o+4*n]
}

// PeekVirt reads a byte of RAM at a virtual address without side effects
// (for debugging tools): false if it is not mapped or not RAM.
func (c *CPU) PeekVirt(va uint32) (byte, bool) {
	pa, _, ok := c.translate(va, accRead, true)
	if !ok {
		return 0, false
	}
	pa, ok = c.ramOffsetOf(pa)
	if !ok {
		return 0, false
	}
	return c.Ram[pa], true
}

// RamOffset gives the offset into Ram of virtual address va (no side
// effects): false if it is not mapped or not RAM.
func (c *CPU) RamOffset(va uint32) (uint32, bool) {
	pa, _, ok := c.translate(va, accRead, true)
	if !ok {
		return 0, false
	}
	return c.ramOffsetOf(pa)
}

// staleWindows holds, per processor, a 1 MB section whose translation a
// real ARM926 keeps in its TLB after the kernel clears the page-table entry
// (until the next TLB flush). The Leapster Explorer's kernel reads its NAND
// controller through the early debug mapping at 0xFC000000 in map_io, after
// clearing that entry and before flushing the TLB; Hopper's TLB does not
// keep the old translation, so the machine names the window here.
var staleWindows sync.Map // *CPU -> [2]uint32{va, pa} (1 MB aligned)

// SetStaleSection makes privileged accesses to the 1 MB section at va that
// find no page-table entry go to pa, as a translation left in the TLB would.
func (c *CPU) SetStaleSection(va, pa uint32) {
	staleWindows.Store(c, [2]uint32{va &^ 0xfffff, pa &^ 0xfffff})
}

func (c *CPU) staleSection(va uint32, priv bool) (uint32, bool) {
	if !priv {
		return 0, false
	}
	w, ok := staleWindows.Load(c)
	if !ok {
		return 0, false
	}
	win := w.([2]uint32)
	if va&^0xfffff != win[0] {
		return 0, false
	}
	return win[1] | va&0xfffff, true
}

// ramOffsetOf is the offset into Ram of physical address pa, through the
// second view (RamAlias) and a mirror (SetRAMMirror) too.
func (c *CPU) ramOffsetOf(pa uint32) (uint32, bool) {
	o := pa - c.RamBase
	if c.RamAlias != 0 && o >= c.RamAlias && o-c.RamAlias < uint32(len(c.Ram)) {
		o -= c.RamAlias
	}
	if o < uint32(len(c.Ram)) {
		return o, true
	}
	return c.mirrorOffset(pa)
}

// ramMirrors holds, per processor, address bits that the memory decoder
// ignores: the LF1000 also shows its memory with bit 31 set (the Leapster
// Explorer's software reaches its frame buffers at 0x82E00000 and its
// video planes at 0xA3F00000). Kept out of the processor's state, and only
// looked up for addresses that are not plain RAM.
var ramMirrors sync.Map // *CPU -> uint32 (bits to clear)

// SetRAMMirror makes physical addresses with the bits in mask set reach the
// same memory as with them clear.
func (c *CPU) SetRAMMirror(mask uint32) { ramMirrors.Store(c, mask) }

func (c *CPU) mirrorOffset(pa uint32) (uint32, bool) {
	v, ok := ramMirrors.Load(c)
	if !ok {
		return 0, false
	}
	mask := v.(uint32)
	if pa&mask == 0 {
		return 0, false
	}
	o := pa&^mask - c.RamBase
	if c.RamAlias != 0 && o >= c.RamAlias && o-c.RamAlias < uint32(len(c.Ram)) {
		o -= c.RamAlias
	}
	return o, o < uint32(len(c.Ram))
}

// bx and hx are what a byte's and a halfword's address is XORed with in
// RAM: 3 and 2 on a big-endian core (see CPU.BE), else 0.
func (c *CPU) bx() uint32 {
	if c.BE {
		return 3
	}
	return 0
}

func (c *CPU) hx() uint32 {
	if c.BE {
		return 2
	}
	return 0
}

// PageMap places a physical page (its address) at an offset in RAM, for
// memory that is not one block: ok false leaves the page to the bus. write
// tells a page that may be read but not written (a ROM) to say no.
type PageMap func(ppage uint32, write bool) (off uint32, ok bool)

var pageMaps sync.Map // *CPU -> PageMap

// SetPageMap installs a PageMap, consulted for pages outside RAM.
func (c *CPU) SetPageMap(f PageMap) { pageMaps.Store(c, f); c.FlushTLB() }
