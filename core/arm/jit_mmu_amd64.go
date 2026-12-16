package arm

import "unsafe"

// The translator on consoles with an MMU (the LeapPad2's LF2000, the
// Didj's and Explorer's LF1000, the InnoTab 2, the V.Reader): Linux, its
// programs, and virtual addresses.
//
//   - A block is found by its virtual address, as on the flat consoles,
//     and remembers the RAM page it was translated from and the privilege
//     it was translated for (jitMeta). Before a block runs from jit.run,
//     its address is looked up in the instruction TLB; a block made for
//     another mapping or privilege is not run (and is translated again
//     when that keeps happening).
//   - Jumps go straight from block to block only within one page (the
//     page's mapping is the one just checked); to another page they come
//     back to jit.run. Calls likewise, and jumps through a register are
//     looked up each time.
//   - A load or store looks its address up in the interpreter's TLB in
//     place (mmuProbe). When the entry is missing, is not plain RAM, or the
//     access is misaligned, the block leaves before the instruction and
//     the interpreter does it (filling the TLB, faulting, or reaching the
//     device), exactly as before.
//   - Code written over: a RAM page that blocks were translated from has
//     its write-TLB entries marked as not plain RAM (off with bit 0 set),
//     so every store to it, translated or interpreted, goes the slow way,
//     where the blocks it touches are forgotten (jitCodeWrite).
//   - What is not done this way yet (exclusives, SWP, VLDM/VSTM and NEON
//     loads and stores) ends the block, for the interpreter.

// jitCallMMU is jitCall that also checks a block's page and privilege
// before going on into it (jit_amd64.s).
func jitCallMMU(code uintptr, cpu, ram unsafe.Pointer, lim, budget uint32, pc15 *uint32, thumb *bool, tab, meta, tlbx unsafe.Pointer, priv uint32) (n uint32, site uintptr)

type jitMeta struct {
	pa   uint32 // the RAM offset of the page the block was translated from
	priv uint8  // the privilege it was translated for
	miss uint8  // the times it was found made for another mapping, in a row
}

var (
	offTLBR  = int32(unsafe.Offsetof(CPU{}.tlbR))
	offTLBW  = int32(unsafe.Offsetof(CPU{}.tlbW))
	tlbEntOK = unsafe.Sizeof(tlbEnt{}) == 12 && unsafe.Offsetof(tlbEnt{}.off) == 4 && unsafe.Offsetof(tlbEnt{}.ram) == 8 &&
		unsafe.Sizeof(jitMeta{}) == 8 && unsafe.Offsetof(jitMeta{}.priv) == 4 && unsafe.Sizeof(jitEnt{}) == 16
)

// EnableJITMMU turns the translator on for a CPU whose MMU may be on (see
// above). False when it can't be used.
func (c *CPU) EnableJITMMU() bool {
	if c.jit != nil {
		return c.jit.mmu
	}
	if !jitOK || !tlbEntOK || c.BE || len(c.Ram) < 1<<20 || len(c.Ram)&0xfff != 0 || uint64(len(c.Ram)) > 1<<31 {
		return false
	}
	j := newJIT(0xfffffff0, 0)
	if j == nil {
		return false
	}
	j.mmu, j.cpu = true, c
	j.meta = make([]jitMeta, len(j.tab))
	j.paVA = map[uint32]map[uint32]bool{}
	j.thumbOn = true
	c.jitCode = make([]byte, len(c.Ram)>>12)
	c.jit = j
	c.FlushTLB()
	return true
}

// JITForget drops every translated block (a save state was loaded: the
// memory they came from is another).
func (c *CPU) JITForget() {
	if c.jit != nil {
		c.jit.forgetAll()
	}
}

// mmuExec is the RAM offset of the page the code at va is fetched from:
// false when it isn't plain RAM, or isn't mapped. A missing TLB entry is
// filled (with no fault raised: an unmapped page is the interpreter's).
func (c *CPU) mmuExec(va uint32) (uint32, bool) {
	e := &c.tlbX[c.priv][(va>>12)&(tlbSize-1)]
	if e.tag != va>>12+1 {
		if _, _, ok := c.translate(va, accExec, c.priv != 0); !ok {
			return 0, false
		}
		if e = c.fill(&c.tlbX, va, accExec); e == nil {
			return 0, false
		}
	}
	return e.off, e.ram
}

// metaOf is the meta of the table entry e.
func (j *jit) metaOf(e *jitEnt) *jitMeta {
	i := (uintptr(unsafe.Pointer(e)) - uintptr(unsafe.Pointer(&j.tab[0]))) / unsafe.Sizeof(jitEnt{})
	return &j.meta[i]
}

// mmuCheck (jit.run) checks the block e at pc before it runs: true when it
// was translated for this mapping and privilege. When not, after a few
// times in a row it is dropped to be translated anew (its entry emptied).
func (j *jit) mmuCheck(c *CPU, e *jitEnt, pa uint32) bool {
	m := j.metaOf(e)
	if m.pa == pa && int(m.priv) == c.priv {
		m.miss = 0
		return true
	}
	if m.miss++; m.miss < jitHot {
		return false
	}
	m.miss = 0
	e.code, e.hits, e.n = 0, jitHot-1, 0
	return false
}

// mmuBegin (compile) sets what a block's translation goes by.
func (j *jit) mmuBegin(c *CPU, pc, pa uint32) {
	j.rdelta = pa - pc&^0xfff
	j.bpage = pc >> 12
	j.mpriv = c.priv
}

// mmuInstalled (jit.run) records the block e at pc, translated from RAM
// page pa: its meta, and the page as one with code.
func (j *jit) mmuInstalled(c *CPU, e *jitEnt, pc, pa uint32, code bool) {
	m := j.metaOf(e)
	m.pa, m.priv, m.miss = pa, uint8(c.priv), 0
	if !code {
		return
	}
	pp := pa >> 12
	vs := j.paVA[pp]
	if vs == nil {
		vs = map[uint32]bool{}
		j.paVA[pp] = vs
	}
	vs[pc>>12] = true
	if c.jitCode[pp] == 0 {
		c.jitCode[pp] = 1
		c.markCodeWrites(pa, true)
	}
}

// markCodeWrites makes the write-TLB entries for RAM page pa go the slow
// way (on), or back to plain RAM.
func (c *CPU) markCodeWrites(pa uint32, on bool) {
	for p := range c.tlbW {
		for i := range c.tlbW[p] {
			e := &c.tlbW[p][i]
			if e.tag == 0 {
				continue
			}
			if on && e.ram && e.off == pa {
				e.ram, e.off = false, pa|1
			} else if !on && !e.ram && e.off == pa|1 {
				e.ram, e.off = true, pa
			}
		}
	}
}

// codeWrite: a store of n bytes at RAM offset off, in a page that blocks
// were translated from (its write-TLB entry is marked): the blocks it
// touches are forgotten, and when none is left from the page, its
// entries are plain RAM again.
func (c *CPU) jitCodeWrite(off, n uint32) {
	j := c.jit
	if j == nil || !j.mmu {
		return
	}
	pp := off >> 12
	for vp := range j.paVA[pp] {
		va := vp<<12 | off&0xfff
		c.JITInvalidate(va, va+n)
		if !j.pages[vp] {
			delete(j.paVA[pp], vp)
		}
	}
	if len(j.paVA[pp]) == 0 {
		delete(j.paVA, pp)
		if c.jitCode[pp] != 0 {
			c.jitCode[pp] = 0
			c.markCodeWrites(pp<<12, false)
		}
	}
}

// mmuForget (forgetAll): no page has code now.
func (j *jit) mmuForget() {
	c := j.cpu
	for pp := range j.paVA {
		if c.jitCode[pp] != 0 {
			c.jitCode[pp] = 0
			c.markCodeWrites(pp<<12, false)
		}
	}
	clear(j.paVA)
	clear(j.meta)
}

// mmuSpan: mmuProbe for n bytes (4 or 8) at EAX, which must be word-aligned
// and, for 8, within one page (else the block leaves). Uses EDX too.
func (j *jit) mmuSpan(k int, write bool, n uint32) {
	j.b(0xA8, 0x03)   // test al, 3
	j.jcc(0x85, -1-k) // jnz
	if n > 4 {
		j.b(0x89, 0xC2) // mov edx, eax
		j.b(0x81, 0xE2) // and edx, 0xfff
		j.d32(0xfff)
		j.b(0x81, 0xFA) // cmp edx, 0x1000-n
		j.d32(0x1000 - n)
		j.jcc(0x87, -1-k) // ja
	}
	j.mmuProbe(k, write, 0)
}

// mmuProbe writes the TLB lookup of a load (or store, write) of size bytes
// (0: words checked by the caller) at the virtual address in EAX: EAX
// becomes its RAM offset, R8D keeps the address. The block leaves before
// instruction k when the TLB has no entry for the page, it isn't plain
// RAM (a device, or a page with translated code for a store), or the
// address is misaligned. Uses R14 too.
func (j *jit) mmuProbe(k int, write bool, size uint32) {
	switch size {
	case 2:
		j.b(0xA8, 0x01) // test al, 1
		j.jcc(0x85, -1-k)
	case 4:
		j.b(0xA8, 0x03) // test al, 3
		j.jcc(0x85, -1-k)
	}
	base := offTLBR
	if write {
		base = offTLBW
	}
	base += int32(j.mpriv) * tlbSize * 12
	j.b(0x41, 0x89, 0xC0)       // mov r8d, eax
	j.b(0x41, 0x89, 0xC6)       // mov r14d, eax
	j.b(0x41, 0xC1, 0xEE, 0x0C) // shr r14d, 12
	j.b(0x41, 0x0F, 0xB6, 0xC6) // movzx eax, r14b: the entry's place
	j.b(0x41, 0xFF, 0xC6)       // inc r14d: the tag
	j.b(0x8D, 0x04, 0x40)       // lea eax, [rax+rax*2]
	j.b(0x44, 0x39, 0xB4, 0x83) // cmp [rbx+rax*4+tag], r14d
	j.d32(uint32(base))
	j.jcc(0x85, -1-k)
	j.b(0x80, 0xBC, 0x83) // cmp byte [rbx+rax*4+ram], 0
	j.d32(uint32(base + 8))
	j.b(0)
	j.jcc(0x84, -1-k)
	j.b(0x8B, 0x84, 0x83) // mov eax, [rbx+rax*4+off]
	j.d32(uint32(base + 4))
	j.b(0x45, 0x89, 0xC6)                         // mov r14d, r8d
	j.b(0x41, 0x81, 0xE6, 0xFF, 0x0F, 0x00, 0x00) // and r14d, 0xfff
	j.b(0x44, 0x01, 0xF0)                         // add eax, r14d
}
