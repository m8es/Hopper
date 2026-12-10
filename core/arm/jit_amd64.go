//go:build amd64 && (linux || windows)

package arm

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"unsafe"
)

// A translator for ARM-state code on x86-64 PCs: a stretch of instructions
// that has run a few times is turned into the PC's own code, which then
// runs in place of interpreting them. It is for machines whose memory is
// flat (the app runners: no MMU, RAM from address 0), where a load or a
// store is a move at RAM plus the address.
//
// The translation is plain. The ARM registers and flags stay where the
// interpreter keeps them, in the CPU; each instruction becomes a few moves
// and an operation through EAX, ECX and EDX. A block is instructions in a
// row within one page, up to a branch. What isn't translated (the
// coprocessors, NEON, the rarer forms) ends the block before it, and the
// interpreter goes on from there; so does an address outside RAM. A block
// leaves with the next instruction's address in R15 and returns how many
// instructions it ran.
//
// Code the app writes over (Mono's own translator does) is told to
// JITInvalidate by the cache flush ARM programs must do.

const (
	jitTabBits = 20
	jitHot     = 12 // runs of a block's start before it is translated
	jitMaxLen  = 48 // instructions in a block
	jitArena   = 48 << 20
	jitNone    = 1 // a start that can't be translated
)

type jitEnt struct {
	tag  uint32 // the block's address + 1
	hits uint16
	n    uint16 // instructions translated
	code uintptr
}

type jit struct {
	tab   []jitEnt
	pages map[uint32]bool // pages with translated code
	mem   []byte
	used  int
	lim   uint32
	buf   []byte
	fix   []jitFix
	stats struct{ blocks, insns, bails, flushes int }
	// Verify, when set (tests), runs every block the interpreter's way
	// too and reports the first difference
	verify func(string)
	// Bailed counts what ended blocks, by instruction pattern (tests)
	Bailed map[uint32]int
}

type jitFix struct {
	at    int // where the rel32 is
	label int // 0..n: the start of instruction label (n: the end); -1-k: bail exit k
}

var (
	offR  = int32(unsafe.Offsetof(CPU{}.R))
	offN  = int32(unsafe.Offsetof(CPU{}.N))
	offZ  = int32(unsafe.Offsetof(CPU{}.Z))
	offC  = int32(unsafe.Offsetof(CPU{}.C))
	offV  = int32(unsafe.Offsetof(CPU{}.V))
	offT  = int32(unsafe.Offsetof(CPU{}.T))
	jitOK = unsafe.Offsetof(CPU{}.V) == unsafe.Offsetof(CPU{}.C)+1
)

// EnableJIT turns the translator on for this CPU; false when it can't be
// used (the MMU is on, RAM isn't at 0, or no memory for the code).
func (c *CPU) EnableJIT() bool {
	if c.SCTLR&1 != 0 || c.RamBase != 0 || len(c.Ram) < 1<<20 || uint64(len(c.Ram)) > 1<<32 || !jitOK {
		return false
	}
	mem := jitAlloc(jitArena)
	if mem == nil {
		return false
	}
	c.jit = &jit{mem: mem, lim: uint32(len(c.Ram) - 8), tab: make([]jitEnt, 1<<jitTabBits), pages: map[uint32]bool{}}
	return true
}

// JITInvalidate forgets the translations of code in [lo, hi): the app has
// written new code there.
func (c *CPU) JITInvalidate(lo, hi uint32) {
	j := c.jit
	if j == nil {
		return
	}
	lo &^= 0xfff
	if hi <= lo || hi-lo > 64<<20 {
		hi = lo + 0x1000
	}
	hi = (hi + 0xfff) &^ 0xfff // whole pages
	any := false
	for p := lo >> 12; p <= (hi-1)>>12; p++ {
		if j.pages[p] {
			any = true
			delete(j.pages, p)
		}
	}
	if !any {
		return
	}
	j.stats.flushes++
	for i := range j.tab {
		if e := &j.tab[i]; e.tag != 0 && e.tag-1 >= lo && e.tag-1 < hi {
			*e = jitEnt{}
		}
	}
}

// JITStats describes what the translator has done.
func (c *CPU) JITStats() string {
	if c.jit == nil {
		return "off"
	}
	s := &c.jit.stats
	return fmt.Sprintf("%d blocks of %d instructions, %d kB of code, %d flushes", s.blocks, s.insns, c.jit.used>>10, s.flushes)
}

func jitCall(code uintptr, cpu unsafe.Pointer, ram unsafe.Pointer, lim uint32) uint32

// run runs translated blocks from R15 on, for about budget instructions,
// and returns how many ran: 0 when the code at R15 isn't translated (the
// interpreter then runs at least one instruction).
func (j *jit) run(c *CPU, budget int) int {
	total := 0
	for {
		pc := c.R[15]
		e := &j.tab[jitIdx(pc)]
		if e.tag != pc+1 {
			*e = jitEnt{tag: pc + 1, hits: 1}
			break
		}
		if e.code == 0 {
			if e.hits++; e.hits < jitHot {
				break
			}
			code, n := j.compile(c, pc)
			e.code, e.n = code, uint16(n)
		}
		if e.code == jitNone {
			break
		}
		var n int
		if j.verify != nil {
			n = j.runVerified(c, e.code, pc, int(e.n))
		} else {
			n = int(jitCall(e.code, unsafe.Pointer(c), unsafe.Pointer(&c.Ram[0]), j.lim))
		}
		total += n
		if n == 0 || c.T || total >= budget {
			break
		}
	}
	return total
}

// ---- the code writer ----

func (j *jit) b(bs ...byte) { j.buf = append(j.buf, bs...) }
func (j *jit) d32(v uint32) { j.buf = binary.LittleEndian.AppendUint32(j.buf, v) }

func rOff(r uint32) uint32 { return uint32(offR) + 4*r }

// loadEAX, loadECX, loadEDX: the register's value (R15 reads as the
// instruction's address + 8).
func (j *jit) load(x86 byte, r, pc uint32) {
	if r == 15 {
		j.b(0xB8 + x86)
		j.d32(pc + 8)
		return
	}
	j.b(0x8B, 0x83|x86<<3)
	j.d32(rOff(r))
}

// store: an ARM register (not R15) from EAX (0), ECX (1) or EDX (2).
func (j *jit) store(x86 byte, r uint32) {
	j.b(0x89, 0x83|x86<<3)
	j.d32(rOff(r))
}

func (j *jit) movImm(x86 byte, v uint32) { j.b(0xB8 + x86); j.d32(v) }

// setcc writes a flag byte from an x86 condition (the second opcode byte).
func (j *jit) setcc(cc byte, off int32) { j.b(0x0F, cc, 0x83); j.d32(uint32(off)) }

func (j *jit) flagImm(off int32, v byte) { j.b(0xC6, 0x83); j.d32(uint32(off)); j.b(v) }

// jcc writes a jump on an x86 condition (0x80|cc) to a label.
func (j *jit) jcc(cc byte, label int) {
	j.b(0x0F, cc)
	j.fix = append(j.fix, jitFix{len(j.buf), label})
	j.d32(0)
}

// exit leaves the block: R15 = next, the count in EAX.
func (j *jit) exit(next uint32, count int) {
	j.b(0xC7, 0x83)
	j.d32(rOff(15))
	j.d32(next)
	j.movImm(0, uint32(count))
	j.b(0xC3)
}

// exitInterwork leaves for the address in EDX, as BX does: bit 0 picks
// Thumb.
func (j *jit) exitInterwork(count int) {
	j.b(0x89, 0xD1)       // mov ecx, edx
	j.b(0x83, 0xE1, 0x01) // and ecx, 1
	j.b(0x88, 0x8B)       // mov [T], cl
	j.d32(uint32(offT))
	// ARM: clear bits 1:0; Thumb: clear bit 0. mask = ^(3 - 2*T) = ^3 | T<<1
	j.b(0xD1, 0xE1)       // shl ecx, 1
	j.b(0x83, 0xC9, 0xFC) // or ecx, ^3
	j.b(0x21, 0xCA)       // and edx, ecx
	j.b(0x89, 0x93)       // mov [R15], edx
	j.d32(rOff(15))
	j.movImm(0, uint32(count))
	j.b(0xC3)
}

// condSkip writes the test of an ARM condition: a jump to label when the
// condition is false.
func (j *jit) condSkip(cond uint32, label int) {
	cmp0 := func(off int32) { j.b(0x80, 0xBB); j.d32(uint32(off)); j.b(0) } // cmp byte [f], 0
	movAL := func(off int32) { j.b(0x8A, 0x83); j.d32(uint32(off)) }
	const je, jne = 0x84, 0x85
	switch cond {
	case 0: // EQ
		cmp0(offZ)
		j.jcc(je, label)
	case 1:
		cmp0(offZ)
		j.jcc(jne, label)
	case 2: // CS
		cmp0(offC)
		j.jcc(je, label)
	case 3:
		cmp0(offC)
		j.jcc(jne, label)
	case 4: // MI
		cmp0(offN)
		j.jcc(je, label)
	case 5:
		cmp0(offN)
		j.jcc(jne, label)
	case 6: // VS
		cmp0(offV)
		j.jcc(je, label)
	case 7:
		cmp0(offV)
		j.jcc(jne, label)
	case 8, 9: // HI: C and not Z; LS
		movAL(offZ)
		j.b(0x34, 0x01) // xor al, 1
		j.b(0x22, 0x83) // and al, [C]
		j.d32(uint32(offC))
		j.b(0x84, 0xC0) // test al, al
		if cond == 8 {
			j.jcc(je, label)
		} else {
			j.jcc(jne, label)
		}
	case 10, 11: // GE: N == V; LT
		movAL(offN)
		j.b(0x3A, 0x83) // cmp al, [V]
		j.d32(uint32(offV))
		if cond == 10 {
			j.jcc(jne, label)
		} else {
			j.jcc(je, label)
		}
	case 12, 13: // GT: not Z and N == V; LE
		movAL(offN)
		j.b(0x32, 0x83) // xor al, [V]
		j.d32(uint32(offV))
		j.b(0x0A, 0x83) // or al, [Z]
		j.d32(uint32(offZ))
		j.b(0x84, 0xC0)
		if cond == 12 {
			j.jcc(jne, label)
		} else {
			j.jcc(je, label)
		}
	}
}

// operand2 puts a data-processing instruction's second operand in ECX.
// With carry (a logical instruction setting flags) the C flag is written
// as the shifter leaves it. It reports false for forms not translated.
func (j *jit) operand2(insn, pc uint32, carry bool) bool {
	if insn&(1<<25) != 0 {
		rot := insn >> 8 & 15 * 2
		v := bits.RotateLeft32(insn&0xff, -int(rot))
		j.movImm(1, v)
		if carry && rot != 0 {
			j.flagImm(offC, byte(v>>31))
		}
		return true
	}
	if insn&0x10 != 0 {
		return false // shifted by a register
	}
	return j.shifted(insn, pc, carry)
}

// shifted puts Rm shifted by an immediate (bits 11-5) in ECX.
func (j *jit) shifted(insn, pc uint32, carry bool) bool {
	rm, typ, amt := insn&15, insn>>5&3, insn>>7&31
	j.load(1, rm, pc)
	switch typ {
	case 0: // LSL
		if amt == 0 {
			return true
		}
		j.b(0xC1, 0xE1, byte(amt))
	case 1: // LSR
		if amt == 0 { // by 32
			if carry {
				return false
			}
			j.b(0x31, 0xC9) // xor ecx, ecx
			return true
		}
		j.b(0xC1, 0xE9, byte(amt))
	case 2: // ASR
		if amt == 0 { // by 32
			if carry {
				return false
			}
			j.b(0xC1, 0xF9, 31)
			return true
		}
		j.b(0xC1, 0xF9, byte(amt))
	case 3:
		if amt == 0 {
			return false // RRX
		}
		j.b(0xC1, 0xC9, byte(amt))
	}
	if carry {
		j.setcc(0x92, offC) // setc
	}
	return true
}

// boundsCheck leaves the block (before this instruction) when the address
// in EAX is outside RAM.
func (j *jit) boundsCheck(k int) {
	j.b(0x39, 0xF8) // cmp eax, edi
	j.jcc(0x87, -1-k)
}

// insn translates one instruction, the k-th of the block. It reports
// whether it was translated, and whether the block ends with it.
func (j *jit) insn(insn, pc uint32, k int) (ok, end bool) {
	cond := insn >> 28
	if cond == 0xf {
		return false, false
	}
	if cond != 0xe {
		j.condSkip(cond, k+1)
	}
	rn, rd := insn>>16&15, insn>>12&15
	switch insn >> 25 & 7 {
	case 0, 1:
		imm := insn&(1<<25) != 0
		if !imm && insn&0x90 == 0x90 {
			return j.mulOrMisc(insn, pc, k)
		}
		op, s := insn>>21&15, insn&(1<<20) != 0
		if op >= 8 && op <= 11 && !s {
			return j.misc(insn, pc, k)
		}
		if rd == 15 && (op < 8 || op > 11) {
			return false, false
		}
		logical := op == 0 || op == 1 || op == 8 || op == 9 || op >= 12
		if op != 13 && op != 15 {
			j.load(0, rn, pc)
		}
		if !j.operand2(insn, pc, s && logical) {
			return false, false
		}
		arith := byte(0) // 1: flags as an addition, 2: as a subtraction
		switch op {
		case 0, 8: // AND, TST
			if op == 8 {
				j.b(0x85, 0xC8) // test eax, ecx
			} else {
				j.b(0x21, 0xC8)
			}
		case 1, 9: // EOR, TEQ
			j.b(0x31, 0xC8)
		case 2, 10: // SUB, CMP
			if op == 10 {
				j.b(0x39, 0xC8)
			} else {
				j.b(0x29, 0xC8)
			}
			arith = 2
		case 3: // RSB
			j.b(0x29, 0xC1) // sub ecx, eax
			j.b(0x89, 0xC8) // mov eax, ecx
			arith = 2
		case 4, 11: // ADD, CMN
			j.b(0x01, 0xC8)
			arith = 1
		case 5: // ADC
			j.b(0x66, 0x0F, 0xBA, 0xA3) // bt word [C], 0
			j.d32(uint32(offC))
			j.b(0)
			j.b(0x11, 0xC8)
			arith = 1
		case 6: // SBC
			j.b(0x66, 0x0F, 0xBA, 0xA3)
			j.d32(uint32(offC))
			j.b(0)
			j.b(0xF5) // cmc
			j.b(0x19, 0xC8)
			arith = 2
		case 7:
			return false, false
		case 12: // ORR
			j.b(0x09, 0xC8)
		case 13: // MOV
			j.b(0x89, 0xC8)
			if s {
				j.b(0x85, 0xC0) // test eax, eax
			}
		case 14: // BIC
			j.b(0xF7, 0xD1) // not ecx
			j.b(0x21, 0xC8)
		case 15: // MVN
			j.b(0x89, 0xC8)
			j.b(0xF7, 0xD0)
			if s {
				j.b(0x85, 0xC0)
			}
		}
		if s {
			j.setcc(0x98, offN)
			j.setcc(0x94, offZ)
			switch arith {
			case 1:
				j.setcc(0x92, offC)
				j.setcc(0x90, offV)
			case 2:
				j.setcc(0x93, offC) // ARM's carry is no borrow
				j.setcc(0x90, offV)
			}
		}
		if op < 8 || op > 11 {
			j.store(0, rd)
		}
		return true, false
	case 2, 3: // LDR, STR, LDRB, STRB
		reg := insn&(1<<25) != 0
		if reg && insn&0x10 != 0 {
			return j.media(insn, pc, k)
		}
		return j.loadStore(insn, pc, k, 0)
	case 4: // LDM, STM
		return j.multiple(insn, pc, k)
	case 5: // B, BL
		off := uint32(int32(insn<<8) >> 6)
		if insn&(1<<24) != 0 {
			j.b(0xC7, 0x83)
			j.d32(rOff(14))
			j.d32(pc + 4)
		}
		j.exit(pc+8+off, k+1)
		return true, cond == 0xe
	}
	return false, false
}

// loadStore translates the single loads and stores. kind 0: LDR, STR and
// their byte forms; 1: LDRH; 2: LDRSB; 3: LDRSH; 4: STRH.
func (j *jit) loadStore(insn, pc uint32, k int, kind int) (ok, end bool) {
	rn, rd := insn>>16&15, insn>>12&15
	p, u, w, l := insn&(1<<24) != 0, insn&(1<<23) != 0, insn&(1<<21) != 0, insn&(1<<20) != 0
	byteOp := kind == 0 && insn&(1<<22) != 0
	if !p && w || rn == 15 && (w || !p) || rd == 15 && (!l || byteOp || kind != 0) {
		return false, false
	}
	if (w || !p) && rn == rd {
		return false, false
	}
	// the offset in ECX
	switch {
	case kind == 0 && insn&(1<<25) == 0:
		j.movImm(1, insn&0xfff)
	case kind == 0:
		if !j.shifted(insn, pc, false) {
			return false, false
		}
	case insn&(1<<22) != 0:
		j.movImm(1, insn>>4&0xf0|insn&15)
	default:
		if insn&15 == 15 {
			return false, false
		}
		j.load(1, insn&15, pc)
	}
	j.load(0, rn, pc)
	addsub := func() {
		if u {
			j.b(0x01, 0xC8)
		} else {
			j.b(0x29, 0xC8)
		}
	}
	if p {
		addsub()
	}
	j.boundsCheck(k)
	if l {
		switch {
		case byteOp:
			j.b(0x0F, 0xB6, 0x14, 0x06)
		case kind == 0:
			j.b(0x8B, 0x14, 0x06)
		case kind == 1:
			j.b(0x0F, 0xB7, 0x14, 0x06)
		case kind == 2:
			j.b(0x0F, 0xBE, 0x14, 0x06)
		case kind == 3:
			j.b(0x0F, 0xBF, 0x14, 0x06)
		}
	} else {
		j.load(2, rd, pc)
		switch {
		case byteOp:
			j.b(0x88, 0x14, 0x06)
		case kind == 4:
			j.b(0x66, 0x89, 0x14, 0x06)
		default:
			j.b(0x89, 0x14, 0x06)
		}
	}
	if !p {
		addsub()
	}
	if w || !p {
		j.store(0, rn)
	}
	if l {
		if rd == 15 {
			j.exitInterwork(k + 1)
			return true, insn>>28 == 0xe
		}
		j.store(2, rd)
	}
	return true, false
}

// multiple translates LDM and STM.
func (j *jit) multiple(insn, pc uint32, k int) (ok, end bool) {
	rn, list := insn>>16&15, insn&0xffff
	p, u, s, w, l := insn&(1<<24) != 0, insn&(1<<23) != 0, insn&(1<<22) != 0, insn&(1<<21) != 0, insn&(1<<20) != 0
	n := uint32(bits.OnesCount32(list))
	if s || rn == 15 || n == 0 || !l && list&0x8000 != 0 || w && list>>rn&1 != 0 {
		return false, false
	}
	start, wb := uint32(0), 4*n
	if !u {
		start, wb = -(4 * n), -(4 * n)
	}
	if p == u {
		start += 4
	}
	j.load(0, rn, pc)
	if start != 0 {
		j.b(0x05)
		j.d32(start)
	}
	// all n words inside RAM
	j.b(0x89, 0xC2) // mov edx, eax
	j.b(0x81, 0xC2) // add edx, 4(n-1)
	j.d32(4 * (n - 1))
	j.jcc(0x82, -1-k) // jc
	j.b(0x39, 0xFA)   // cmp edx, edi
	j.jcc(0x87, -1-k)
	if w {
		j.load(1, rn, pc)
		j.b(0x81, 0xC1) // add ecx, wb
		j.d32(wb)
	}
	i := uint32(0)
	for r := uint32(0); r < 16; r++ {
		if list>>r&1 == 0 {
			continue
		}
		if l {
			j.b(0x8B, 0x94, 0x06) // mov edx, [rsi+rax+4i]
			j.d32(4 * i)
			if r != 15 {
				j.store(2, r)
			}
		} else {
			j.load(2, r, pc)
			j.b(0x89, 0x94, 0x06)
			j.d32(4 * i)
		}
		i++
	}
	if w {
		j.store(1, rn)
	}
	if l && list&0x8000 != 0 {
		j.exitInterwork(k + 1)
		return true, insn>>28 == 0xe
	}
	return true, false
}

// mulOrMisc translates the multiplies and the halfword and signed loads
// (bits 7 and 4 set in the data-processing space).
func (j *jit) mulOrMisc(insn, pc uint32, k int) (ok, end bool) {
	if insn&0x60 != 0 {
		l := insn&(1<<20) != 0
		switch insn >> 5 & 3 {
		case 1:
			if l {
				return j.loadStore(insn, pc, k, 1)
			}
			return j.loadStore(insn, pc, k, 4)
		case 2:
			if l {
				return j.loadStore(insn, pc, k, 2)
			}
		case 3:
			if l {
				return j.loadStore(insn, pc, k, 3)
			}
		}
		return false, false
	}
	if insn&(1<<24) != 0 || insn&(1<<20) != 0 {
		return false, false // SWP and the exclusives; flags
	}
	rd, ra, rs, rm := insn>>16&15, insn>>12&15, insn>>8&15, insn&15
	if rd == 15 || ra == 15 || rs == 15 || rm == 15 {
		return false, false
	}
	switch insn >> 21 & 7 {
	case 0, 1: // MUL, MLA
		j.load(0, rm, pc)
		j.load(1, rs, pc)
		j.b(0x0F, 0xAF, 0xC1) // imul eax, ecx
		if insn&(1<<21) != 0 {
			j.b(0x03, 0x83) // add eax, [ra]
			j.d32(rOff(ra))
		}
		j.store(0, rd)
		return true, false
	case 4, 6: // UMULL, SMULL: rd high, ra low
		j.load(0, rm, pc)
		j.load(1, rs, pc)
		if insn>>21&7 == 4 {
			j.b(0xF7, 0xE1)
		} else {
			j.b(0xF7, 0xE9)
		}
		j.store(0, ra)
		j.store(2, rd)
		return true, false
	}
	return false, false
}

// misc translates what sits where TST to CMN without flags would be: BX,
// BLX, CLZ, MOVW and MOVT.
func (j *jit) misc(insn, pc uint32, k int) (ok, end bool) {
	rd := insn >> 12 & 15
	switch {
	case insn&0x0ff00000 == 0x03000000 && rd != 15: // MOVW
		j.movImm(0, insn>>4&0xf000|insn&0xfff)
		j.store(0, rd)
		return true, false
	case insn&0x0ff00000 == 0x03400000 && rd != 15: // MOVT
		j.load(0, rd, pc)
		j.b(0x25)
		j.d32(0xffff)
		j.b(0x0D)
		j.d32((insn>>4&0xf000 | insn&0xfff) << 16)
		j.store(0, rd)
		return true, false
	case insn&0x0ffffff0 == 0x012fff10 && insn&15 != 15: // BX
		j.load(2, insn&15, pc)
		j.exitInterwork(k + 1)
		return true, insn>>28 == 0xe
	case insn&0x0ffffff0 == 0x012fff30 && insn&15 != 15 && insn&15 != 14: // BLX
		j.load(2, insn&15, pc)
		j.b(0xC7, 0x83)
		j.d32(rOff(14))
		j.d32(pc + 4)
		j.exitInterwork(k + 1)
		return true, insn>>28 == 0xe
	case insn&0x0fff0ff0 == 0x016f0f10 && rd != 15 && insn&15 != 15: // CLZ
		j.load(1, insn&15, pc)
		j.movImm(2, 0xffffffff)
		j.b(0x0F, 0xBD, 0xC1) // bsr eax, ecx
		j.b(0x0F, 0x44, 0xC2) // cmovz eax, edx
		j.b(0xF7, 0xD8)       // neg eax
		j.b(0x83, 0xC0, 31)   // add eax, 31
		j.store(0, rd)
		return true, false
	}
	return false, false
}

// media translates the extends and the bit-field extracts.
func (j *jit) media(insn, pc uint32, k int) (ok, end bool) {
	rd, rm := insn>>12&15, insn&15
	if rd == 15 || rm == 15 {
		return false, false
	}
	switch {
	case insn&0x0fbf0ff0 == 0x06af0070: // SXTB, UXTB (bit 22)
		j.load(1, rm, pc)
		if insn&(1<<22) != 0 {
			j.b(0x0F, 0xB6, 0xC1)
		} else {
			j.b(0x0F, 0xBE, 0xC1)
		}
	case insn&0x0fbf0ff0 == 0x06bf0070: // SXTH, UXTH
		j.load(1, rm, pc)
		if insn&(1<<22) != 0 {
			j.b(0x0F, 0xB7, 0xC1)
		} else {
			j.b(0x0F, 0xBF, 0xC1)
		}
	case insn&0x0fa00070 == 0x07a00050: // SBFX, UBFX (bit 22)
		lsb, width := insn>>7&31, insn>>16&31+1
		if lsb+width > 32 {
			return false, false
		}
		j.load(0, rm, pc)
		if sh := 32 - lsb - width; sh != 0 {
			j.b(0xC1, 0xE0, byte(sh)) // shl eax
		}
		if sh := 32 - width; sh != 0 {
			if insn&(1<<22) != 0 {
				j.b(0xC1, 0xE8, byte(sh)) // shr
			} else {
				j.b(0xC1, 0xF8, byte(sh)) // sar
			}
		}
	default:
		return false, false
	}
	j.store(0, rd)
	return true, false
}

// compile translates the block at pc and returns its code, or jitNone.
func (j *jit) compile(c *CPU, pc uint32) (uintptr, int) {
	if pc&3 != 0 || pc >= j.lim {
		return jitNone, 0
	}
	j.buf, j.fix = j.buf[:0], j.fix[:0]
	var starts [jitMaxLen + 1]int
	var bails []int // instruction numbers with a bail exit
	n := 0
	ended := false
	for a := pc; n < jitMaxLen; a += 4 {
		insn := binary.LittleEndian.Uint32(c.Ram[a:])
		starts[n] = len(j.buf)
		nfix := len(j.fix)
		ok, end := j.insn(insn, a, n)
		if !ok {
			// take back what was written of it; the block stops here
			j.buf, j.fix = j.buf[:starts[n]], j.fix[:nfix]
			if j.Bailed != nil {
				j.Bailed[insn&0x0ff000f0]++
			}
			break
		}
		for _, f := range j.fix[nfix:] {
			if f.label == -1-n && (len(bails) == 0 || bails[len(bails)-1] != n) {
				bails = append(bails, n)
			}
		}
		n++
		if end {
			ended = true
			break
		}
		if (a+4)&0xfff == 0 {
			break
		}
	}
	if n == 0 {
		j.stats.bails++
		return jitNone, 0
	}
	starts[n] = len(j.buf)
	if !ended {
		j.exit(pc+4*uint32(n), n)
	}
	bailAt := map[int]int{}
	for _, k := range bails {
		bailAt[k] = len(j.buf)
		j.exit(pc+4*uint32(k), k)
	}
	for _, f := range j.fix {
		target := 0
		if f.label >= 0 {
			target = starts[f.label]
		} else {
			target = bailAt[-1-f.label]
		}
		binary.LittleEndian.PutUint32(j.buf[f.at:], uint32(target-(f.at+4)))
	}
	if j.used+len(j.buf) > len(j.mem) {
		// the arena is full: start again
		j.used = 0
		clear(j.pages)
		for i := range j.tab {
			j.tab[i] = jitEnt{}
		}
		j.stats.flushes++
		j.tab[jitIdx(pc)] = jitEnt{tag: pc + 1, hits: jitHot}
	}
	code := j.mem[j.used : j.used+len(j.buf)]
	copy(code, j.buf)
	j.used += (len(j.buf) + 15) &^ 15
	j.pages[pc>>12] = true
	j.stats.blocks++
	j.stats.insns += n
	return uintptr(unsafe.Pointer(&code[0])), n
}

// runVerified runs a block and checks it against the interpreter: the
// interpreter goes first with its stores noted, they are taken back, the
// block runs, and registers, flags and the stored bytes must agree.
func (j *jit) runVerified(c *CPU, code uintptr, pc uint32, blockLen int) int {
	type state struct {
		r          [16]uint32
		n, z, c, v bool
		t          bool
	}
	get := func() state { return state{c.R, c.N, c.Z, c.C, c.V, c.T} }
	before := get()
	c.journal = c.journal[:0]
	c.journalOn = true
	saved := c.jit
	c.jit = nil
	// the interpreter, an instruction at a time, as far as the block's
	// instructions go in a row
	ni := 0
	for ; ni < blockLen; ni++ {
		at := c.R[15]
		if at != pc+4*uint32(ni) || c.T {
			break
		}
		c.step()
		c.branch = false
		if c.Halted {
			break
		}
	}
	c.jit = saved
	c.journalOn = false
	want := get()
	type wr struct {
		addr uint32
		new  []byte
	}
	var ws []wr
	for _, e := range c.journal { // what the stores left, before any is taken back
		ws = append(ws, wr{e.addr, append([]byte(nil), c.Ram[e.addr:e.addr+uint32(e.n)]...)})
	}
	for i := len(c.journal) - 1; i >= 0; i-- {
		e := c.journal[i]
		copy(c.Ram[e.addr:], e.old[:e.n])
	}
	c.R, c.N, c.Z, c.C, c.V, c.T = before.r, before.n, before.z, before.c, before.v, before.t
	nj := int(jitCall(code, unsafe.Pointer(c), unsafe.Pointer(&c.Ram[0]), j.lim))
	got := get()
	if nj > ni {
		j.verify(fmt.Sprintf("block %#x: ran %d instructions, the interpreter %d", pc, nj, ni))
		return nj
	}
	if nj < ni {
		// the block stopped early (it may: an address outside RAM, or
		// its end); let the interpreter catch up and compare then
		c.journalOn = false
		saved := c.jit
		c.jit = nil
		for k := nj; k < ni; k++ {
			c.step()
			c.branch = false
		}
		c.jit = saved
		got = get()
	}
	if got != want {
		j.verify(fmt.Sprintf("block %#x (%d instructions): got r %x nzcv %v%v%v%v t %v, want r %x nzcv %v%v%v%v t %v; before r %x",
			pc, ni, got.r, got.n, got.z, got.c, got.v, got.t, want.r, want.n, want.z, want.c, want.v, want.t, before.r))
	}
	for _, w := range ws {
		if string(c.Ram[w.addr:w.addr+uint32(len(w.new))]) != string(w.new) {
			j.verify(fmt.Sprintf("block %#x: memory at %#x is % x, want % x", pc, w.addr, c.Ram[w.addr:w.addr+uint32(len(w.new))], w.new))
			copy(c.Ram[w.addr:], w.new)
		}
	}
	c.R, c.N, c.Z, c.C, c.V, c.T = want.r, want.n, want.z, want.c, want.v, want.t
	return ni
}

// JITVerify makes the translator check every block against the
// interpreter and tell report of differences (slow: for tests).
func (c *CPU) JITVerify(report func(string)) {
	if c.jit != nil {
		c.jit.verify = report
		c.jit.Bailed = map[uint32]int{}
	}
}

// JITBailed is what ended blocks, by instruction pattern (with JITVerify).
func (c *CPU) JITBailed() map[uint32]int {
	if c.jit == nil {
		return nil
	}
	return c.jit.Bailed
}

// jitIdx is where a block's entry is kept.
func jitIdx(pc uint32) uint32 { return (pc>>2 ^ pc>>22) & (1<<jitTabBits - 1) }
