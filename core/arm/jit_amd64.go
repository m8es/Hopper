//go:build amd64 && (linux || windows)

package arm

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"sync"
	"sync/atomic"
	"time"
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
	jitArena   = 160 << 20
	jitNone    = 1   // a start that can't be translated
	jitConsts  = 192 // bytes of constants at the arena's start
)

type jitEnt struct {
	tag  uint32 // the block's address + 1
	hits uint16
	n    uint16 // instructions translated
	code uintptr
}

// jitCopy: a NEON register (doubleword d, or the quadword d and d+1)
// that one of XMM8 to XMM15 also holds.
type jitCopy struct {
	d     uint32
	q, on bool
}

type jit struct {
	guard  uint32 // loads and stores below it leave for the interpreter (SetNullGuard)
	lastSt jitLastStore
	xq     [8]jitCopy
	xnext  int
	xcond  bool // in an instruction that runs on a condition
	tab    []jitEnt
	shared bool            // the CPU shares its memory with another (its barriers fence)
	pages  map[uint32]bool // pages with translated code
	// blocksOn: the blocks begun on a page (a block may be listed twice:
	// translated again); linksTo: the jumps linked into the blocks begun
	// on a page. JITInvalidate goes by these and not the whole table.
	blocksOn map[uint32][]uint32
	linksTo  map[uint32][]jitLink
	// deps: the blocks (by address) that hold a copy of something on
	// another page (getter); inlined: those pages, for the block in hand
	deps    map[uint32][]uint32
	inlined []uint32
	xbails  []jitXBail // leaf's instructions' ways out to the interpreter
	// ics: the jumps (where their targets are written) that remember
	// where a jump through a pointer went (exitInterwork); icOffs: those
	// of the block in hand
	ics    map[uintptr]bool
	icOffs []int
	icCold []int    // the second ones, in the seldom-run code
	ccabs  [][2]int // addresses within the seldom-run code, to be written into it
	ram    []byte
	mem    []byte
	used   int
	lim    uint32
	buf    []byte
	fix    []jitFix
	// What a block seldom runs (its ways out while it isn't linked, when
	// the budget is spent, or to the interpreter) is kept apart from what
	// it always runs, at the arena's far end, so that the code that does
	// run lies close together: the processor's caches hold more of it.
	cbuf   []byte
	coldAt int       // where the far end's code begins
	cfix   []jitCFix // jumps from buf to places in cbuf
	cabs   [][2]int  // where cbuf needs an address in buf: at, of what offset
	inCold bool
	vcmpAt int // the block's instruction that was a VCMP, for a VMRS after it
	stats  struct{ blocks, insns, bails, flushes, ran, cold, none int }
	took   time.Duration // spent translating
	fault  string        // what went wrong in translated code, when something did
	// measuring: how often each block ran (JITCount)
	counts  []uint64
	countOf []uint32
	// Verify, when set (tests), runs every block the interpreter's way
	// too and reports the first difference
	verify func(string)
	// Bailed counts what ended blocks, by instruction pattern (tests)
	Bailed map[uint32]int
	// writes counts the times code was forgotten; pageGen is its value when
	// each page's code last was, allGen when all of it was (a block
	// translated in the background from code since written is dropped)
	writes  uint64
	allGen  uint64
	pageGen map[uint32]uint64
	bg      *jitBG              // translating on another goroutine, when on
	thumb   bool                // the block in hand is Thumb code (jit_thumb_amd64.go)
	tMax    int                 // (tests) the most instructions in a Thumb block
	thumbOn bool                // Thumb code is translated too (JITThumb)
	tAddrs  map[uint32][]uint32 // a Thumb block's instruction addresses, by key (the checker)
	// The consoles with an MMU (EnableJITMMU, jit_mmu_amd64.go): blocks
	// are found by their virtual address, and hold the RAM page they were
	// translated from and the privilege they run at (meta, by place in
	// tab); jumps are linked only within a page; loads and stores look
	// their address up in the interpreter's TLB.
	mmu    bool
	cpu    *CPU
	meta   []jitMeta
	paVA   map[uint32]map[uint32]bool // RAM page -> the virtual pages translated from it
	rdelta uint32                     // the block in hand: its RAM offset less its address
	bpage  uint32                     // the block in hand's virtual page
	mpriv  int                        // the privilege the block in hand runs at
	unsup  bool                       // the instruction in hand touches memory in a way not done with the MMU
}

// jitCFix is a jump in buf (its rel32 at at) to cbuf's offset to.
type jitCFix struct{ at, to int }

// jitLink is a jump or call linked to another block: where its target is
// written, and what was there (the way to its own unlinked lines).
type jitLink struct {
	site uintptr
	home int32
	to   uint32 // the block it now goes to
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
	offQ  = int32(unsafe.Offsetof(CPU{}.Q))
	offD  = int32(unsafe.Offsetof(CPU{}.D))
	offXV = int32(unsafe.Offsetof(CPU{}.exclValid))
	offXA = int32(unsafe.Offsetof(CPU{}.exclAddr))
	offFP = int32(unsafe.Offsetof(CPU{}.FPSCR))
	offSV = int32(unsafe.Offsetof(CPU{}.cpuExtra) + unsafe.Offsetof(cpuExtra{}.jitSVC))
	offTP = int32(unsafe.Offsetof(CPU{}.TPIDRURO))
	offA  = int32(unsafe.Offsetof(CPU{}.A))
	offI  = int32(unsafe.Offsetof(CPU{}.I))
	offF  = int32(unsafe.Offsetof(CPU{}.F))
	offSC = int32(unsafe.Offsetof(CPU{}.SCTLR))
	offIL = int32(unsafe.Offsetof(CPU{}.IRQLine)) // FIQLine follows it
	offMo = int32(unsafe.Offsetof(CPU{}.Mode))
	offPS = int32(unsafe.Offsetof(CPU{}.spsr)) + 4*3 // SVC's SPSR (see modeIdx)
	offUS = int32(unsafe.Offsetof(CPU{}.bankSP)) // the user mode's SP and LR,
	offUL = int32(unsafe.Offsetof(CPU{}.bankLR)) // banked while in another mode
	offEV = int32(unsafe.Offsetof(CPU{}.cpuExtra) + unsafe.Offsetof(cpuExtra{}.exclVal))
	jitOK = unsafe.Offsetof(CPU{}.V) == unsafe.Offsetof(CPU{}.C)+1
)

// EnableJIT turns the translator on for this CPU; false when it can't be
// used (the MMU is on, RAM isn't at 0, or no memory for the code).
func (c *CPU) EnableJIT() bool {
	if c.SCTLR&1 != 0 || c.RamBase != 0 || len(c.Ram) < 1<<20 || uint64(len(c.Ram)) > 1<<32 || !jitOK {
		return false
	}
	j := newJIT(uint32(len(c.Ram)-8), c.nullGuard)
	if j == nil {
		return false
	}
	c.jit = j
	return true
}

// newJIT makes a translator with its arena (nil when there is no memory
// for it): lim is the highest RAM offset a word may be read at.
func newJIT(lim, guard uint32) *jit {
	mem := jitAlloc(jitArena)
	if mem == nil {
		return nil
	}
	// constants the code uses, at the arena's start: the exponent bits and
	// the sign bit of four floats
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint32(mem[4*i:], 0x7f800000)
		binary.LittleEndian.PutUint32(mem[16+4*i:], 0x80000000)
		binary.LittleEndian.PutUint32(mem[32+4*i:], 0x40000000)              // 2
		binary.LittleEndian.PutUint32(mem[48+4*i:], 0x40400000)              // 3
		binary.LittleEndian.PutUint32(mem[64+4*i:], 0x3f000000)              // 0.5
		binary.LittleEndian.PutUint32(mem[80+4*i:], 0x7fffffff)              // all but the sign
		binary.LittleEndian.PutUint32(mem[96+4*i:], 0x4f000000)              // 2 to the 31st
		binary.LittleEndian.PutUint32(mem[112+4*i:], 0x3f800000)             // 1
		binary.LittleEndian.PutUint64(mem[128+8*(i&1):], 0x3ff0000000000000) // 1, as a double
	}
	jitWatchFaults(mem)
	return &jit{mem: mem, used: jitConsts, coldAt: len(mem), lim: lim, tab: make([]jitEnt, 1<<jitTabBits), pages: map[uint32]bool{}, guard: guard, thumbOn: JITThumbDefault}
}

// JITInvalidateLater asks for JITInvalidate(lo, hi) from another
// goroutine than the one running c (another core wrote code): it is done
// the next time c's translated code hands back to Go.
func (c *CPU) JITInvalidateLater(lo, hi uint32) {
	if c.jit == nil {
		return
	}
	c.invMu.Lock()
	c.invQ = append(c.invQ, [2]uint32{lo, hi})
	c.invMu.Unlock()
	c.invAny.Store(true)
}

func (c *CPU) jitTakeInvalidations() {
	c.invMu.Lock()
	q := c.invQ
	c.invQ = nil
	c.invAny.Store(false)
	c.invMu.Unlock()
	for _, r := range q {
		c.JITInvalidate(r[0], r[1])
	}
}

// JITInvalidate forgets the translations of code in [lo, hi): the app has
// written new code there.
func (c *CPU) JITInvalidate(lo, hi uint32) {
	j := c.jit
	if j == nil {
		return
	}
	if hi <= lo || hi-lo > 64<<20 {
		lo &^= 0xfff
		hi = lo + 0x1000
	}
	wlo, whi := lo, hi // the bytes written
	lo &^= 0xfff
	hi = (hi + 0xfff) &^ 0xfff // whole pages
	any := false
	var also map[uint32]bool // blocks elsewhere holding copies from these pages
	var gone []uint32        // the blocks forgotten
	j.writes++
	if j.pageGen == nil {
		j.pageGen = map[uint32]uint64{}
	}
	for p := lo >> 12; p <= (hi-1)>>12; p++ {
		j.pageGen[p] = j.writes
		if j.pages[p] {
			any = true
			delete(j.pages, p)
		}
		// only the blocks the write touches go (Mono patches one call at
		// a time: the rest of the page's code stays as it was)
		var keep []uint32
		for _, at := range j.blocksOn[p] {
			if e := j.peek(at); e != nil && (at+4*uint32(e.n) <= wlo || at >= whi) {
				keep = append(keep, at)
			} else {
				gone = append(gone, at)
			}
		}
		if len(keep) > 0 {
			j.blocksOn[p] = keep
			j.pages[p] = true
		} else {
			delete(j.blocksOn, p)
		}
		for _, at := range j.deps[p] {
			if also == nil {
				also = map[uint32]bool{}
			}
			also[at] = true
		}
		delete(j.deps, p)
	}
	if !any {
		return
	}
	j.stats.flushes++
	for at := range also {
		gone = append(gone, at)
	}
	dead := make(map[uint32]bool, len(gone))
	for _, pc := range gone {
		dead[pc] = true
		if e := j.peek(pc); e != nil {
			*e = jitEnt{}
		}
	}
	// no block goes straight on into one of them until linked again
	// (the jumps into the others stay linked)
	seen := map[uint32]bool{}
	for _, pc := range gone {
		p := pc >> 12
		if seen[p] {
			continue
		}
		seen[p] = true
		ls := j.linksTo[p]
		keep := ls[:0]
		for _, l := range ls {
			if dead[l.to] {
				*(*int32)(unsafe.Pointer(l.site)) = l.home
			} else {
				keep = append(keep, l)
			}
		}
		if len(keep) == 0 {
			delete(j.linksTo, p)
		} else {
			j.linksTo[p] = keep
		}
	}
}

// peek is the table's entry for the block at pc, or nil (find without
// making room for one).
func (j *jit) peek(pc uint32) *jitEnt {
	b := j.tab[jitIdx(pc):][:4]
	for i := range b {
		if b[i].tag == pc+1 {
			return &b[i]
		}
	}
	return nil
}

// JITStats describes what the translator has done.
func (c *CPU) JITStats() string {
	if c.jit == nil {
		return "off"
	}
	s := &c.jit.stats
	return fmt.Sprintf("%d blocks of %d instructions, %d kB of code, %d flushes; ran %dM, turned away %dM cold and %dM it can't take", s.blocks, s.insns, (c.jit.used+len(c.jit.mem)-c.jit.coldAt)>>10, s.flushes, s.ran>>20, s.cold>>20, s.none>>20)
}

// JITWork is how many blocks have been translated and how long that took
// (for finding what makes a frame slow).
func (c *CPU) JITWork() (int, time.Duration) {
	if c.jit == nil {
		return 0, 0
	}
	return c.jit.stats.blocks, c.jit.took
}

// jitFlush has translated code run with the PC's floating point set to
// take numbers too small to be normal as zero, and to give zero for
// results that small. The PC otherwise stops to work each such number out
// in microcode, a hundred times slower than ordinary arithmetic, and a
// game's sound (filters dying away into silence) and physics are full of
// them: a quarter of a SpongeBob race's time went there. An ARM processor
// takes them in its stride, and NEON gives zero for them anyway; only
// scalar results below about 1e-38 differ. JITKeepDenormals(true) has
// them worked out exactly, slowly.
var jitFlush = true

// JITKeepDenormals says whether translated code works out numbers too
// small to be normal exactly (slow on a PC) or takes them as zero.
func JITKeepDenormals(keep bool) { jitFlush = !keep }

func jitCall(code uintptr, cpu, ram unsafe.Pointer, lim, budget uint32, pc15 *uint32, thumb *bool, tab unsafe.Pointer) (n uint32, site uintptr)

// run runs translated blocks from R15 on, for about budget instructions,
// and returns how many ran: 0 when the code at R15 isn't translated (the
// interpreter then runs at least one instruction).
func (j *jit) run(c *CPU, budget int) int {
	total := 0
	var site uintptr // the jump the last block left by, when it can be linked
	for {
		if c.invAny.Load() {
			c.jitTakeInvalidations()
			site = 0
		}
		if j.bg != nil && j.bg.ready.Load() {
			if j.bgTake() {
				site = 0
			}
		}
		pc := c.R[15]
		if c.T {
			// Thumb blocks are keyed by address | 1, and start only
			// outside an IT block
			if c.IT != 0 || !j.thumbOn {
				break
			}
			pc |= 1
		}
		var pa uint32 // (MMU) the RAM page the code is fetched from
		if j.mmu {
			var ok bool
			if pa, ok = c.mmuExec(pc &^ 1); !ok {
				j.stats.cold++
				break
			}
		}
		e := j.find(pc)
		if e == nil {
			j.stats.cold++
			break
		}
		if j.mmu && e.code != 0 && !j.mmuCheck(c, e, pa) {
			j.stats.cold++
			break
		}
		if e.code == 0 {
			if e.hits++; e.hits < jitHot {
				j.stats.cold++
				break
			}
			if j.bg != nil && j.verify == nil {
				// the helper translates it while the interpreter runs it
				// (unless that takes long: then it is done here)
				if e.hits == jitHot {
					j.bgAsk(c, pc)
				}
				if e.hits < jitHot+jitPatience {
					j.stats.cold++
					break
				}
			}
			was := j.stats.flushes
			t0 := time.Now()
			if j.mmu {
				j.mmuBegin(c, pc&^1, pa)
			}
			code, n := j.compile(c, pc)
			j.took += time.Since(t0)
			if j.stats.flushes != was {
				site = 0 // the arena began again: the jump is gone
			}
			e.tag, e.code, e.n = pc+1, code, uint16(n)
			if j.mmu {
				j.mmuInstalled(c, e, pc&^1, pa, code > jitNone)
			}
		}
		if e.code == jitNone {
			// This one instruction is the interpreter's; what follows it
			// may well be translated (a loop that begins with one such
			// would otherwise be interpreted whole), so only the one.
			c.jitTries = max(c.jitTries, 1)
			j.stats.none++
			if c.NoneHist != nil && total == 0 {
				at := pc
				if j.mmu {
					at = pa + pc&0xffc
				}
				c.NoneHist[binary.LittleEndian.Uint32(c.Ram[at:])]++
			}
			break
		}
		var n int
		if j.verify != nil {
			n = j.runVerified(c, e.code, pc, int(e.n))
		} else {
			if site != 0 {
				// straight on from that block to this one from now on
				to := (*int32)(unsafe.Pointer(site))
				if j.linksTo == nil {
					j.linksTo = map[uint32][]jitLink{}
				}
				j.linksTo[pc>>12] = append(j.linksTo[pc>>12], jitLink{site, *to, pc})
				*to = int32(int64(e.code) - int64(site+4))
				if j.ics[site] {
					// a jump through a pointer: it remembers this target
					if at := (*uint32)(unsafe.Pointer(site - 11)); *at == 0xffffffff {
						*(*int32)(unsafe.Pointer(site - 5)) += jitICStub
					}
					*(*uint32)(unsafe.Pointer(site - 11)) = c.R[15]
				}
			}
			var k uint32
			if j.mmu {
				k, site = jitCallMMU(e.code, unsafe.Pointer(c), unsafe.Pointer(&c.Ram[0]), j.lim, uint32(max(budget-total, 1)), &c.R[15], &c.T,
					unsafe.Pointer(&j.tab[0]), unsafe.Pointer(&j.meta[0]), unsafe.Pointer(&c.tlbX[c.priv][0]), uint32(c.priv))
			} else {
				k, site = jitCall(e.code, unsafe.Pointer(c), unsafe.Pointer(&c.Ram[0]), j.lim, uint32(max(budget-total, 1)), &c.R[15], &c.T, unsafe.Pointer(&j.tab[0]))
			}
			n = int(k)
		}
		total += n
		j.stats.ran += n
		if site == 2 {
			// the translated code faulted (see jitWatchFaults): which
			// block, and its instructions, for the log; and stop
			rip, code, addr := jitFaultNotes()
			var at *jitEnt
			for i := range j.tab {
				if e := &j.tab[i]; e.code > jitNone && e.code <= rip && (at == nil || e.code > at.code) {
					at = e
				}
			}
			j.fault = fmt.Sprintf("exception %#x touching %#x, %d bytes into the arena", code, addr, rip-uintptr(unsafe.Pointer(&j.mem[0])))
			if at != nil {
				j.fault += fmt.Sprintf(", %d bytes into the block at %#x:", rip-at.code, at.tag-1)
				for k := uint32(0); k < uint32(at.n) && at.tag-1+4*k < j.lim && at.tag-1+4*k+4 <= uint32(len(c.Ram)); k++ {
					j.fault += fmt.Sprintf(" %08x", binary.LittleEndian.Uint32(c.Ram[at.tag-1+4*k:]))
				}
			}
			j.fault += fmt.Sprintf("; registers %x", c.R)
			c.Halted = true
			break
		}
		if site == 3 {
			// a system call: the hook does it here and now; with none, the
			// interpreter takes the SVC (the exception) from the start
			site = 0
			h := c.svcFn
			if h == nil {
				c.R[15] -= 4
				total--
				j.stats.ran--
				c.jitTries = max(c.jitTries, 1)
				break
			}
			at := c.R[15]
			h(c, c.jitSVC)
			c.branch = false
			// an import's stub is SVC, BX LR: the return too
			if c.R[15] == at && at+4 <= j.lim && !j.mmu && binary.LittleEndian.Uint32(c.Ram[at:]) == 0xe12fff1e {
				if lr := c.R[14]; lr&1 == 0 {
					c.R[15] = lr
					total++
					j.stats.ran++
				}
			}
			if c.T || c.Halted || c.IRQLine || c.FIQLine || total >= budget {
				break
			}
			continue
		}
		if site == 1 {
			// the interpreter's turn, for the one instruction the block
			// stopped at: here and now when it can be, and then on
			if c.T || total >= budget || !c.oneARM() {
				break
			}
			j.stats.none++
			total++
			site = 0
			if c.T || c.Halted || c.IRQLine || c.FIQLine {
				break
			}
			continue
		}
		if n == 0 || total >= budget || (c.T && !j.thumbOn) {
			break
		}
		if c.IRQLine && !c.I || c.FIQLine && !c.F {
			// an interrupt is due (a block unmasked one, or a device
			// raised one): the outer loop takes it
			break
		}
	}
	return total
}

// ---- the code writer ----

func (j *jit) b(bs ...byte) { j.buf = append(j.buf, bs...) }
func (j *jit) d32(v uint32) { j.buf = binary.LittleEndian.AppendUint32(j.buf, v) }

// m writes the offset from RBX (the CPU) that the ModRM byte just written
// asks for: in one byte when it fits (the core registers and the flags
// do), changing that byte to say so, for smaller code.
func (j *jit) m(off uint32) {
	if off < 0x80 {
		j.buf[len(j.buf)-1] -= 0x40
		j.buf = append(j.buf, byte(off))
		return
	}
	j.d32(off)
}

// js writes a short jump on cc (0xEB: always) to a place ahead that land
// marks.
func (j *jit) js(cc byte) int {
	j.b(cc, 0)
	return len(j.buf)
}

func (j *jit) land(at int) {
	if len(j.buf)-at > 127 {
		panic("jit: a short jump too far")
	}
	j.buf[at-1] = byte(len(j.buf) - at)
	j.lastSt = jitLastStore{} // (a jump lands here)
}

func rOff(r uint32) uint32 { return uint32(offR) + 4*r }

// loadEAX, loadECX, loadEDX: the register's value (R15 reads as the
// instruction's address + 8).
func (j *jit) load(x86 byte, r, pc uint32) {
	if r == 15 {
		j.b(0xB8 + x86)
		j.d32(pc + 8)
		return
	}
	if st := j.lastSt; st.at == len(j.buf) && st.at > 0 && st.r == r && st.cold == j.inCold && x86 < 8 {
		// the register was stored from a host register just now, and no
		// jump lands between: it is there still
		if st.x86 != x86 {
			j.b(0x89, 0xC0|st.x86<<3|x86) // mov x86, st.x86
		}
		return
	}
	j.b(0x8B, 0x83|x86<<3)
	j.m(rOff(r))
}

// store: an ARM register (not R15) from EAX (0), ECX (1) or EDX (2).
func (j *jit) store(x86 byte, r uint32) {
	j.b(0x89, 0x83|x86<<3)
	j.m(rOff(r))
	j.lastSt = jitLastStore{at: len(j.buf), r: r, x86: x86, cold: j.inCold}
}

// jitLastStore: the core register the code just written ends by storing,
// and from which host register (see load).
type jitLastStore struct {
	at   int
	r    uint32
	x86  byte
	cold bool
}

func (j *jit) movImm(x86 byte, v uint32) { j.b(0xB8 + x86); j.d32(v) }

// setcc writes a flag byte from an x86 condition (the second opcode byte).
func (j *jit) setcc(cc byte, off int32) { j.b(0x0F, cc, 0x83); j.m(uint32(off)) }

func (j *jit) flagImm(off int32, v byte) { j.b(0xC6, 0x83); j.m(uint32(off)); j.b(v) }

// jcc writes a jump on an x86 condition (0x80|cc) to a label.
func (j *jit) jcc(cc byte, label int) {
	j.b(0x0F, cc)
	j.fix = append(j.fix, jitFix{len(j.buf), label})
	j.d32(0)
}

// exit leaves the block for a known address: R15 = next, count more
// instructions run. It goes straight on into next's block when that is
// translated and linked here (run links it), unless the budget is spent.
// toCold writes a jump (op: 0xE9, 0xE8, or 0x0F and a condition) to a
// place in the seldom-run code that cold will mark; it returns the
// jump's number for cold, and where its target is written.
func (j *jit) toCold(op ...byte) (int, int) {
	j.b(op...)
	j.cfix = append(j.cfix, jitCFix{len(j.buf), -1})
	j.d32(0)
	return len(j.cfix) - 1, len(j.buf) - 4
}

// cold writes seldom-run code: f's, with the jumps hs coming to it.
func (j *jit) cold(f func(), hs ...int) {
	j.buf, j.cbuf, j.inCold = j.cbuf, j.buf, true
	for _, h := range hs {
		j.cfix[h].to = len(j.buf)
	}
	f()
	j.buf, j.cbuf, j.inCold = j.cbuf, j.buf, false
}

// spend takes count instructions from the budget in R9 (and sets the
// flags by what is left).
func (j *jit) spend(count int) { j.b(0x41, 0x83, 0xE9, byte(count)) }

func (j *jit) setPC(v uint32) {
	j.b(0xC7, 0x83)
	j.m(rOff(15))
	j.d32(v)
}

// linkMe (seldom-run code) goes back to jitCall asking for the jump or
// call at site to be linked to the block at next.
func (j *jit) linkMe(next uint32, site int) {
	j.setPC(next)
	j.b(0x49, 0xBA) // mov r10, where the target is written
	j.cabs = append(j.cabs, [2]int{len(j.buf), site})
	j.buf = append(j.buf, 0, 0, 0, 0, 0, 0, 0, 0)
	j.leave()
}

// lookUp (seldom-run code) goes back to jitCall to find the block at next.
func (j *jit) lookUp(next uint32) {
	j.setPC(next)
	j.b(0x45, 0x31, 0xD2) // xor r10d, r10d
	j.leave()
}

// exit leaves the block for the one at next, count instructions done:
// by a jump straight to it once it is linked.
func (j *jit) exit(next uint32, count int) {
	j.spend(count)
	if j.mmu && next>>12 != j.bpage {
		j.lookUp(next) // (another page: it may be mapped otherwise by then)
		return
	}
	done, _ := j.toCold(0x0F, 0x8E) // jle: the budget is spent
	unl, site := j.toCold(0xE9)
	j.cold(func() { j.linkMe(next, site) }, unl)
	j.cold(func() { j.lookUp(next) }, done)
}

// leave goes back to jitCall, from however many calls deep (see call):
// R15 is where the stack was when jitCall entered the first block.
func (j *jit) leave() { j.b(0x4C, 0x89, 0xFC, 0xC3) } // mov rsp, r15; ret

// jitDepth is how many calls deep translated code goes on the PC's own
// stack (8 bytes each, of a stack that has few to spare).
const jitDepth = 40

// call leaves for the function at target, as BL does (LR is set), in a
// way that lets the return come straight back: the PC's own CALL, so
// that the function's return can be the PC's own RET, which processors
// predict; a jump through a table, as returns were, they mostly can't.
// What comes back is checked: the function may return somewhere else.
func (j *jit) call(target, back uint32, count int) {
	if j.mmu && (target>>12 != j.bpage || back>>12 != j.bpage) {
		j.exit(target, count)
		return
	}
	j.spend(count)
	done, _ := j.toCold(0x0F, 0x8E)
	j.b(0x49, 0x8D, 0x87) // lea rax, [r15 - the depth]
	j.d32(^uint32(8*jitDepth - 1))
	j.b(0x48, 0x39, 0xC4)           // cmp rsp, rax
	deep, _ := j.toCold(0x0F, 0x86) // jbe: too deep, no call
	unl, site := j.toCold(0xE8)     // call
	j.b(0x81, 0x7B, byte(rOff(15))) // back from it: cmp dword [R15], back
	j.d32(back)
	miss, _ := j.toCold(0x0F, 0x85) // jne: it returned somewhere else
	unl2, site2 := j.toCold(0xE9)
	j.cold(func() {
		j.b(0x48, 0x83, 0xC4, 0x08) // add rsp, 8: no call after all
		j.linkMe(target, site)
	}, unl)
	j.cold(func() { j.lookUp(target) }, done, deep)
	j.cold(func() {
		j.b(0x45, 0x31, 0xD2)
		j.leave()
	}, miss)
	j.cold(func() { j.linkMe(back, site2) }, unl2)
}

// leaf does a call to a short function with no calls or jumps of its own
// in place: its instructions, and straight on (LR is set already). C++
// is full of such functions (a field read, a few stores), and a call and
// return cost as much as they do. Each instruction can still hand over
// to the interpreter where it stands (xbails). The block then also hangs
// on the callee's page (deps). Not under the checker, which follows the
// interpreter an instruction at a time.
func (j *jit) leaf(target uint32, k int) bool {
	const most = 8
	if j.verify != nil || j.mmu || j.ram == nil || target&3 != 0 || target+4*(most+1) > j.lim || target+4*(most+1) > uint32(len(j.ram)) || (target+4*most)>>12 != target>>12 {
		return false
	}
	stub := target
	if w := binary.LittleEndian.Uint32(j.ram[target:]); w>>24 == 0xea {
		// a stub that only jumps on (an import that is a routine of the
		// app's own kind): the routine is what is done in place
		target += 8 + uint32(int32(w<<8)>>6)
		if target&3 != 0 || target+4*(most+1) > j.lim || target+4*(most+1) > uint32(len(j.ram)) || (target+4*most)>>12 != target>>12 {
			return false
		}
	}
	n := 0
	for ; ; n++ {
		w := binary.LittleEndian.Uint32(j.ram[target+4*uint32(n):])
		if w == 0xe12fff1e { // bx lr
			break
		}
		if n == most || !leafInsn(w) {
			return false
		}
	}
	if n == 0 {
		return false
	}
	nbuf, nfix, ncbuf, ncfix, ncabs, nx := len(j.buf), len(j.fix), len(j.cbuf), len(j.cfix), len(j.cabs), len(j.xbails)
	xq := j.xq
	for i := 0; i < n; i++ {
		at := target + 4*uint32(i)
		kk := jitLeafK + len(j.xbails)
		j.xbails = append(j.xbails, jitXBail{kk, at, k + 1})
		if ok, end := j.insn(binary.LittleEndian.Uint32(j.ram[at:]), at, kk); !ok || end {
			j.buf, j.fix, j.cbuf, j.cfix, j.cabs, j.xbails = j.buf[:nbuf], j.fix[:nfix], j.cbuf[:ncbuf], j.cfix[:ncfix], j.cabs[:ncabs], j.xbails[:nx]
			j.xq = xq
			j.lastSt = jitLastStore{}
			return false
		}
	}
	j.vcmpAt = -2
	j.inlined = append(j.inlined, target>>12, stub>>12)
	return true
}

// jitLeafK and up number the instructions leaf writes, in place of their
// place in the block (which is what tells a bail exit where to resume).
const jitLeafK = 1000

// jitICStub is the length of the first of the two pieces of seldom-run
// code behind a remembering jump (mov r10, imm64; mov rsp, r15; ret).
const jitICStub = 14

type jitXBail struct {
	k     int
	pc    uint32
	count int
}

// leafInsn: may leaf take this instruction? Nothing that jumps, calls,
// writes the PC or traps.
func leafInsn(w uint32) bool {
	if w>>25 == 0x79 {
		return true // NEON's arithmetic: only its own registers
	}
	if w>>24 == 0xf4 {
		// VLD and VST: the base may move, but not LR or PC
		rn := w >> 16 & 15
		return rn != 14 && rn != 15
	}
	if w>>28 != 0xe {
		return false // (conditional ones would be fine; kept simple)
	}
	rd := w >> 12 & 15
	if rd == 14 && w>>25&7 != 4 {
		return false // (LR is where it returns to)
	}
	switch w >> 25 & 7 {
	case 0, 1:
		if w&0x0ff000d0 == 0x01200010 || w&0x0fb00000 == 0x03200000 || w&0x0f900ff0 == 0x01000000 {
			return false // BX, BLX, MSR, MRS
		}
		if w&0x0e000090 == 0x00000090 && w&0x60 == 0 {
			// multiplies and the exclusive loads and stores
			return w&0x0f000000 == 0 && w>>16&15 != 15 && rd != 15
		}
		return rd != 15
	case 2, 3:
		return rd != 15 && !(w>>25&7 == 3 && w&0x10 != 0)
	case 4:
		return w&0xc000 == 0 && w&(1<<22) == 0
	case 6, 7:
		cp := w >> 8 & 15
		return (cp == 10 || cp == 11) && w&0x0f000000 != 0x0f000000
	}
	return false
}

// remember writes, in the seldom-run code, a jump to where the address
// in EDX led the first time it came here: a compare with that address
// (none yet), the jump, and the request to jit.run to set them, which an
// unset jump falls through to. What is written next is where a miss goes
// once they are set. (Laid out as exitInterwork's first is, so that
// jit.run sets both kinds alike.)
func (j *jit) remember() {
	j.b(0x81, 0xFA) // cmp edx, the place (none yet)
	j.d32(0xffffffff)
	j.b(0x0F, 0x85, 5, 0, 0, 0) // jne: past the jump
	j.b(0xE9)
	site := len(j.buf)
	j.d32(0)
	j.icCold = append(j.icCold, site)
	j.b(0x49, 0xBA) // mov r10, where that jump's target is written
	j.ccabs = append(j.ccabs, [2]int{len(j.buf), site})
	j.buf = append(j.buf, 0, 0, 0, 0, 0, 0, 0, 0)
	j.leave()
}

// callInterwork leaves for the function whose address is in EDX, as BLX
// does (LR is set): as call does for a known function, so that its
// return comes straight back, with the function itself found by
// remember.
func (j *jit) callInterwork(back uint32, count int) {
	j.b(0xF6, 0xC2, 0x01) // test dl, 1
	thumb, _ := j.toCold(0x0F, 0x85)
	j.b(0x83, 0xE2, 0xFC) // and edx, ^3
	j.b(0x89, 0x93)       // mov [R15], edx
	j.m(rOff(15))
	j.spend(count)
	out, _ := j.toCold(0x0F, 0x8E)
	j.b(0x49, 0x8D, 0x87) // lea rax, [r15 - the depth]
	j.d32(^uint32(8*jitDepth - 1))
	j.b(0x48, 0x39, 0xC4)           // cmp rsp, rax
	deep, _ := j.toCold(0x0F, 0x86) // jbe: too deep, no call
	find, _ := j.toCold(0xE8)       // call: to the remembered function
	j.b(0x81, 0x7B, byte(rOff(15))) // back from it: cmp dword [R15], back
	j.d32(back)
	miss, _ := j.toCold(0x0F, 0x85) // jne: it returned somewhere else
	unl, site := j.toCold(0xE9)
	j.cold(func() {
		j.remember()
		j.remember()
		j.b(0x45, 0x31, 0xD2) // neither: wherever that is (the call is given up)
		j.leave()
	}, find)
	j.cold(func() {
		j.b(0x45, 0x31, 0xD2)
		j.leave()
	}, out, deep, miss)
	j.cold(func() { j.linkMe(back, site) }, unl)
	j.cold(func() {
		j.flagImm(offT, 1)
		j.b(0x83, 0xE2, 0xFE) // and edx, ^1
		j.b(0x89, 0x93)
		j.m(rOff(15))
		j.spend(count)
		j.b(0x45, 0x31, 0xD2)
		j.leave()
	}, thumb)
}

// exitBack (seldom-run code) leaves the block before instruction k, for
// the interpreter.
func (j *jit) exitBack(pc uint32, count int) {
	j.setPC(pc)
	j.spend(count)
	j.b(0x41, 0xBA, 1, 0, 0, 0) // mov r10d, 1: the interpreter's turn
	j.leave()
}

// exitInterwork leaves for the address in EDX, as BX does: bit 0 picks
// Thumb. ret says this is how functions return: then, when a call (see
// call) is waiting for it, it goes back to that.
func (j *jit) exitInterwork(count int, ret bool) {
	if j.thumb {
		j.exitInterworkThumb(count)
		return
	}
	j.b(0xF6, 0xC2, 0x01) // test dl, 1
	thumb, _ := j.toCold(0x0F, 0x85)
	j.b(0x83, 0xE2, 0xFC) // and edx, ^3
	j.b(0x89, 0x93)       // mov [R15], edx
	j.m(rOff(15))
	j.spend(count)
	out, _ := j.toCold(0x0F, 0x8E) // jle: the budget is spent
	if ret {
		j.b(0x4C, 0x39, 0xFC) // cmp rsp, r15: is a call waiting?
		no := j.js(0x74)
		j.b(0xC3) // ret
		j.land(no)
	}
	if j.mmu { // looked up each time (another page may be mapped otherwise)
		j.b(0x45, 0x31, 0xD2) // xor r10d, r10d
		j.leave()
		j.cold(func() {
			j.b(0x45, 0x31, 0xD2)
			j.leave()
		}, out)
		j.cold(func() {
			j.flagImm(offT, 1)
			j.b(0x83, 0xE2, 0xFE) // and edx, ^1
			j.b(0x89, 0x93)
			j.m(rOff(15))
			j.spend(count)
			j.b(0x45, 0x31, 0xD2)
			j.leave()
		}, thumb)
		return
	}
	// Where it went the first time is remembered here (jit.run writes
	// the address into the compare and the block into the jump): a jump
	// through a pointer mostly goes to one place, and the PC predicts
	// this jump of its own, where the one at the end of jitCall's table
	// stands for them all.
	j.b(0x81, 0xFA) // cmp edx, the place it went (none yet)
	j.d32(0xffffffff)
	miss, _ := j.toCold(0x0F, 0x85)
	unl, site := j.toCold(0xE9)
	j.icOffs = append(j.icOffs, site)
	j.cold(func() {
		// (jitICStub bytes: asks jit.run to remember this jump's target...)
		j.b(0x49, 0xBA) // mov r10, where the jump's target is written
		j.cabs = append(j.cabs, [2]int{len(j.buf), site})
		j.buf = append(j.buf, 0, 0, 0, 0, 0, 0, 0, 0)
		j.leave()
		// (...and, once it has, a miss comes here: to a second such
		// jump, for the place it went the second time. It is laid out as
		// the first is, so jit.run sets it the same way; unset, its jump
		// falls through to its own request.)
		j.remember()
		// (a miss of both: wherever that is)
		j.b(0x45, 0x31, 0xD2) // xor r10d, r10d
		j.leave()
	}, miss, unl)
	j.cold(func() {
		j.b(0x45, 0x31, 0xD2)
		j.leave()
	}, out)
	j.cold(func() {
		j.flagImm(offT, 1)
		j.b(0x83, 0xE2, 0xFE) // and edx, ^1
		j.b(0x89, 0x93)
		j.m(rOff(15))
		j.spend(count)
		j.b(0x45, 0x31, 0xD2)
		j.leave()
	}, thumb)
}

// condSkip writes the test of an ARM condition: a jump to label when the
// condition is false.
func (j *jit) condSkip(cond uint32, label int) {
	cmp0 := func(off int32) { j.b(0x80, 0xBB); j.m(uint32(off)); j.b(0) } // cmp byte [f], 0
	movAL := func(off int32) { j.b(0x8A, 0x83); j.m(uint32(off)) }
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
		j.m(uint32(offC))
		j.b(0x84, 0xC0) // test al, al
		if cond == 8 {
			j.jcc(je, label)
		} else {
			j.jcc(jne, label)
		}
	case 10, 11: // GE: N == V; LT
		movAL(offN)
		j.b(0x3A, 0x83) // cmp al, [V]
		j.m(uint32(offV))
		if cond == 10 {
			j.jcc(jne, label)
		} else {
			j.jcc(je, label)
		}
	case 12, 13: // GT: not Z and N == V; LE
		movAL(offN)
		j.b(0x32, 0x83) // xor al, [V]
		j.m(uint32(offV))
		j.b(0x0A, 0x83) // or al, [Z]
		j.m(uint32(offZ))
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
		// shifted by a register: by its low byte, and 32 or more shifts
		// everything out (done as a 64-bit shift by at most 63)
		rm, rs, typ := insn&15, insn>>8&15, insn>>5&3
		if insn&0x80 != 0 || rm == 15 || rs == 15 {
			return false
		}
		j.load(1, rs, pc)
		j.b(0x0F, 0xB6, 0xC9) // movzx ecx, cl
		j.movImm(0, 63)
		j.b(0x39, 0xC1)       // cmp ecx, eax
		j.b(0x0F, 0x47, 0xC8) // cmova ecx, eax
		j.load(2, rm, pc)
		switch typ {
		case 0:
			j.b(0x48, 0xD3, 0xE2) // shl rdx, cl
			if carry {            // the last bit out, when it shifted at all
				j.b(0x85, 0xC9) // test ecx, ecx
				over := j.js(0x74)
				j.b(0x48, 0x0F, 0xBA, 0xE2, 0x20) // bt rdx, 32
				j.setcc(0x92, offC)
				j.land(over)
			}
		case 1, 2:
			if typ == 2 {
				j.b(0x48, 0x63, 0xD2) // movsxd rdx, edx
			}
			op := byte(0xEA) // shr
			if typ == 2 {
				op = 0xFA // sar
			}
			if !carry {
				j.b(0x48, 0xD3, op) // rdx, cl
				break
			}
			// all but the last place, that bit to C, then the last
			j.b(0x85, 0xC9) // test ecx, ecx
			over := j.js(0x74)
			j.b(0xFF, 0xC9)                   // dec ecx
			j.b(0x48, 0xD3, op)               // rdx, cl
			j.b(0x48, 0x0F, 0xBA, 0xE2, 0x00) // bt rdx, 0
			j.setcc(0x92, offC)
			j.b(0x48, 0xD1, op) // rdx, 1
			j.land(over)
		case 3:
			if carry { // C: the top bit as it ends, when it turned at all
				j.b(0x85, 0xC9) // test ecx, ecx
				over := j.js(0x74)
				j.load(1, rs, pc)
				j.b(0xD3, 0xCA)             // ror edx, cl
				j.b(0x0F, 0xBA, 0xE2, 0x1F) // bt edx, 31
				j.setcc(0x92, offC)
				j.land(over)
				break
			}
			j.load(1, rs, pc)
			j.b(0xD3, 0xCA) // ror edx, cl
		}
		j.b(0x89, 0xD1) // mov ecx, edx
		return true
	}
	return j.shifted(insn, pc, carry)
}

// plain writes the commonest data-processing forms in fewer steps than
// the general way: the second operand a constant, or a register as it
// stands, worked straight into the x86 instruction. False (nothing
// written) for the forms it leaves to the general way.
func (j *jit) plain(insn, pc, op uint32, s bool) bool {
	rn, rd, rm := insn>>16&15, insn>>12&15, insn&15
	imm := insn&(1<<25) != 0
	if !imm && (insn&0xff0 != 0 || rm == 15) {
		return false
	}
	var v uint32
	if imm {
		rot := insn >> 8 & 15 * 2
		v = bits.RotateLeft32(insn&0xff, -int(rot))
		if s && rot != 0 && (op == 0 || op == 1 || op == 8 || op == 9 || op >= 12) {
			j.flagImm(offC, byte(v>>31))
		}
	}
	nz := func() {
		j.setcc(0x98, offN)
		j.setcc(0x94, offZ)
	}
	switch op {
	case 13, 15: // MOV, MVN
		if imm {
			if op == 15 {
				v = ^v
			}
			j.b(0xC7, 0x83) // mov dword [rd], v
			j.m(rOff(rd))
			j.d32(v)
			if s {
				j.flagImm(offN, byte(v>>31))
				j.flagImm(offZ, b2u8(v == 0))
			}
			return true
		}
		if op == 15 {
			return false
		}
		j.load(0, rm, pc)
		if s {
			j.b(0x85, 0xC0) // test eax, eax
			nz()
		}
		j.store(0, rd)
		return true
	case 3, 5, 6, 7:
		return false // RSB and the ones with carry
	case 14:
		if !imm {
			return false
		}
		v = ^v // BIC: AND with the rest
	}
	x := map[uint32]byte{0: 4, 1: 6, 2: 5, 4: 0, 8: 4, 9: 6, 10: 7, 11: 0, 12: 1, 14: 4}[op] // the x86 operation
	j.load(0, rn, pc)
	switch {
	case op == 8 && imm:
		j.b(0xA9) // test eax, v
		j.d32(v)
	case op == 8:
		j.b(0x85, 0x83) // test [rm], eax
		j.m(rOff(rm))
	case imm && int32(v) >= -128 && int32(v) < 128:
		j.b(0x83, 0xC0|x<<3, byte(v))
	case imm:
		j.b(0x81, 0xC0|x<<3)
		j.d32(v)
	default:
		j.b(x<<3|3, 0x83) // op eax, [rm]
		j.m(rOff(rm))
	}
	if s {
		nz()
		switch op {
		case 4, 11:
			j.setcc(0x92, offC)
			j.setcc(0x90, offV)
		case 2, 10:
			j.setcc(0x93, offC) // ARM's carry is no borrow
			j.setcc(0x90, offV)
		}
	}
	if op < 8 || op > 11 {
		j.store(0, rd)
	}
	return true
}

func b2u8(b bool) byte {
	if b {
		return 1
	}
	return 0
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
		if amt == 0 { // RRX: one place right, the carry coming in at the top
			j.b(0x66, 0x0F, 0xBA, 0xA3) // bt word [C], 0
			j.m(uint32(offC))
			j.b(0)
			j.b(0xD1, 0xD9) // rcr ecx, 1
			if carry {
				j.setcc(0x92, offC)
			}
			return true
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
	if j.mmu {
		j.unsup = true
		return
	}
	j.b(0x39, 0xF8) // cmp eax, edi
	j.jcc(0x87, -1-k)
	j.guardCheck(k)
}

// guardCheck leaves the block (before this instruction) when the address
// in EAX is below the null guard, for the interpreter to fault there.
func (j *jit) guardCheck(k int) {
	if j.mmu {
		j.unsup = true
		return
	}
	if j.guard != 0 {
		j.b(0x3D) // cmp eax, guard
		j.d32(j.guard)
		j.jcc(0x82, -1-k) // jb
	}
}

// insn translates one instruction, the k-th of the block. It reports
// whether it was translated, and whether the block ends with it.
func (j *jit) insn(insn, pc uint32, k int) (ok, end bool) {
	cond := insn >> 28
	if cond == 0xf {
		// memory barriers and preload hints do nothing here, but for
		// DMB and DSB with another processor on the same memory: the PC
		// keeps stores in order with stores and loads with loads, not a
		// load after a store, which they promise too (and Mono counts on)
		if insn&0xffffffc0 == 0xf57ff040 && insn&0x30 != 0x30 || insn&0xff30f000 == 0xf510f000 || insn&0xff30f010 == 0xf710f000 {
			if j.shared && insn&0xffffffe0 == 0xf57ff040 {
				j.b(0xF0, 0x83, 0x0C, 0x24, 0x00) // lock or dword [rsp], 0
			}
			return true, false
		}
		if insn == 0xf57ff01f { // CLREX
			j.flagImm(offXV, 0)
			return true, false
		}
		if j.mmu && insn&0xfffefe3f == 0xf10c0000 {
			// CPSID (A, I, F) with no mode change: masking needs no
			// check for a waiting interrupt; in user mode it does nothing
			// (the Linux kernel runs one on each system call)
			if j.mpriv != 0 {
				for _, f := range [...]struct {
					bit uint32
					off int32
				}{{0x100, offA}, {0x80, offI}, {0x40, offF}} {
					if insn&f.bit != 0 {
						j.flagImm(f.off, 1)
					}
				}
			}
			return true, false
		}
		if j.mmu && insn&0xfffefe3f == 0xf1080000 {
			// CPSIE (A, I, F) with no mode change: the kernel's on each
			// system call. Unmasking can let a waiting interrupt in, which
			// the interpreter takes before the next instruction: when a
			// line is up, leave for the outer loop, which does that.
			if j.mpriv != 0 {
				for _, f := range [...]struct {
					bit uint32
					off int32
				}{{0x100, offA}, {0x80, offI}, {0x40, offF}} {
					if insn&f.bit != 0 {
						j.flagImm(f.off, 0)
					}
				}
				if insn&0xc0 != 0 {
					j.b(0x66, 0x83, 0xBB) // cmp word [IRQLine, FIQLine], 0
					j.m(uint32(offIL))
					j.b(0)
					up, _ := j.toCold(0x0F, 0x85)
					j.cold(func() {
						j.spend(k + 1)
						j.lookUp(pc + 4)
					}, up)
				}
			}
			return true, false
		}
		return j.neon(insn, pc, k), false
	}
	if j.mmu && j.mpriv != 0 && cond == 0xe && (insn&0x0fff0fff == 0x014f0000 && insn>>12&15 != 15 || insn&0x0ffffff0 == 0x016ff000 && insn&15 != 15) {
		// MRS Rd, SPSR and MSR SPSR_fsxc, Rn in SVC mode: the kernel's
		// system-call entry and return. In any other mode, the interpreter.
		j.b(0x83, 0xBB) // cmp dword [Mode], SVC
		j.m(uint32(offMo))
		j.b(ModeSVC)
		j.jcc(0x85, -1-k) // jne: leave before it
		if insn&0x00200000 == 0 { // MRS
			j.b(0x8B, 0x83) // mov eax, [SPSR]
			j.m(uint32(offPS))
			j.store(0, insn>>12&15)
		} else {
			j.load(0, insn&15, pc)
			j.b(0x89, 0x83) // mov [SPSR], eax
			j.m(uint32(offPS))
		}
		return true, false
	}
	if insn>>24 == 0xef && j.verify == nil && !j.mmu {
		// SVC: back to jitCall, which hands it to the SVC hook (when
		// there is one) without the interpreter's exception path
		j.setPC(pc + 4)
		j.b(0xC7, 0x83) // mov dword [the SVC's number], imm
		j.m(uint32(offSV))
		j.d32(insn & 0xffffff)
		j.spend(k + 1)
		j.b(0x41, 0xBA, 3, 0, 0, 0) // mov r10d, 3: a system call
		j.leave()
		return true, true
	}
	if insn&0x0fffff00 == 0x0320f000 && insn&0xff != 3 {
		return true, false // NOP, YIELD and the other hints but WFI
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
		toPC := rd == 15 && (op < 8 || op > 11)
		if toPC && s {
			return false, false // an exception return
		}
		if !toPC && j.plain(insn, pc, op, s) {
			return true, false
		}
		logical := op == 0 || op == 1 || op == 8 || op == 9 || op >= 12
		if !j.operand2(insn, pc, s && logical) {
			return false, false
		}
		if op != 13 && op != 15 {
			j.load(0, rn, pc)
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
			j.m(uint32(offC))
			j.b(0)
			j.b(0x11, 0xC8)
			arith = 1
		case 6: // SBC
			j.b(0x66, 0x0F, 0xBA, 0xA3)
			j.m(uint32(offC))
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
		if toPC { // a jump, as BX makes it
			j.b(0x89, 0xC2) // mov edx, eax
			j.exitInterwork(k+1, op == 13 && !imm && insn&0xff0 == 0 && insn&15 == 14)
			return true, cond == 0xe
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
			j.m(rOff(14))
			j.d32(pc + 4)
			if j.leaf(pc+8+off, k) {
				return true, false
			}
			j.call(pc+8+off, pc+4, k+1)
			return true, cond == 0xe
		}
		j.exit(pc+8+off, k+1)
		return true, cond == 0xe
	case 6, 7:
		if cp := insn >> 8 & 15; (cp == 10 || cp == 11) && insn&0x0f000000 != 0x0f000000 {
			return j.vfp(insn, pc, k)
		}
		if j.mmu && j.mpriv != 0 && insn&0x0fff0fff == 0x0e010f10 && rd != 15 {
			// MCR p15, 0, Rt, c1, c0, 0 (SCTLR) changing at most the
			// alignment check (bit 1), which nothing translated depends on
			// (misaligned accesses leave for the interpreter): the Linux
			// kernel writes it on each system call. Any other change is the
			// interpreter's (it may need the TLB forgotten).
			j.load(0, rd, pc)
			j.b(0x89, 0xC2) // mov edx, eax
			j.b(0x33, 0x93) // xor edx, [SCTLR]
			j.m(uint32(offSC))
			j.b(0x81, 0xE2) // and edx, ^2
			j.d32(^uint32(2))
			j.jcc(0x85, -1-k) // jnz: leave before it
			j.b(0x89, 0x83)   // mov [SCTLR], eax
			j.m(uint32(offSC))
			return true, false
		}
		if insn&0x0fff0fff == 0x0e1d0f70 && rd != 15 { // MRC p15, 0, Rt, c13, c0, 3: the thread register
			j.b(0x8B, 0x83) // mov eax, [TPIDRURO]
			j.m(uint32(offTP))
			j.store(0, rd)
			return true, false
		}
	}
	return false, false
}

// loadStore translates the single loads and stores. kind 0: LDR, STR and
// their byte forms; 1: LDRH; 2: LDRSB; 3: LDRSH; 4: STRH.
func (j *jit) loadStore(insn, pc uint32, k int, kind int) (ok, end bool) {
	rn, rd := insn>>16&15, insn>>12&15
	p, u, w, l := insn&(1<<24) != 0, insn&(1<<23) != 0, insn&(1<<21) != 0, insn&(1<<20) != 0
	byteOp := kind == 0 && insn&(1<<22) != 0
	user := !p && w // LDRT, STRT and the byte forms: as user mode would
	if user && (!j.mmu || kind != 0) || rn == 15 && (w || !p) || rd == 15 && (!l || byteOp || kind != 0) {
		return false, false
	}
	if (w || !p) && rn == rd {
		return false, false
	}
	// the offset: a constant, or in ECX
	off, inECX := uint32(0), false
	switch {
	case kind == 0 && insn&(1<<25) == 0:
		off = insn & 0xfff
	case kind == 0:
		if !j.shifted(insn, pc, false) {
			return false, false
		}
		inECX = true
	case insn&(1<<22) != 0:
		off = insn>>4&0xf0 | insn&15
	default:
		if insn&15 == 15 {
			return false, false
		}
		j.load(1, insn&15, pc)
		if insn>>8&15 != 0 && !j.thumb {
			return false, false // (ARM: should be 0)
		}
		if sh := insn >> 8 & 3; sh != 0 {
			// Thumb-2's LDRH/STRH [Rn, Rm, LSL #sh], which the Thumb
			// translator puts in bits 8-9 (0 in ARM's own form)
			j.b(0xC1, 0xE1, byte(sh)) // shl ecx
		}
		inECX = true
	}
	j.load(0, rn, pc)
	addsub := func() {
		x := byte(0xC0) // add eax
		if !u {
			x = 0xE8 // sub eax
		}
		switch {
		case inECX:
			j.b(x&0x28|0x01, 0xC8) // add / sub eax, ecx
		case off == 0:
		case off < 128:
			j.b(0x83, x, byte(off))
		default:
			j.b(0x81, x)
			j.d32(off)
		}
	}
	if p {
		addsub()
	}
	if j.mmu {
		size := uint32(4)
		switch {
		case byteOp || kind == 2:
			size = 1
		case kind != 0:
			size = 2
		}
		priv := j.mpriv
		if user {
			j.mpriv = 0
		}
		j.mmuProbe(k, !l, size)
		j.mpriv = priv
	} else {
		j.boundsCheck(k)
	}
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
	if j.mmu && (w || !p) {
		j.b(0x44, 0x89, 0xC0) // mov eax, r8d: the address again
	}
	if !p {
		addsub()
	}
	if w || !p {
		j.store(0, rn)
	}
	if l {
		if rd == 15 {
			j.exitInterwork(k+1, rn == 13)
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
	// (a store with the base in its list stores the base as it was, as
	// the interpreter does: the write-back comes after the stores; push
	// {sp, lr} is one, LeapPad2 Explorer games run it 200,000 times a
	// second)
	// With ^ (S) and no PC: the user mode's registers, which the Linux
	// kernel saves and restores on each system call (stmdb r8, {sp, lr}^
	// and ldmdb sp, {r1-lr}^). Taken in SVC mode only (checked as the
	// block runs), where R8-R12 are the user's own and its SP and LR are
	// banked; without write-back, which ^ makes unpredictable.
	user := s && j.mmu && j.mpriv != 0 && !w && list&0x8000 == 0
	if s && !user || rn == 15 || n == 0 || !l && list&0x8000 != 0 || w && l && list>>rn&1 != 0 {
		return false, false
	}
	if user {
		j.b(0x83, 0xBB) // cmp dword [Mode], SVC
		j.m(uint32(offMo))
		j.b(ModeSVC)
		j.jcc(0x85, -1-k) // jne: leave before it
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
	if j.mmu {
		// aligned, all n words in one page
		j.b(0xA8, 0x03)   // test al, 3
		j.jcc(0x85, -1-k) // jnz
		j.b(0x89, 0xC2)   // mov edx, eax
		j.b(0x81, 0xE2)   // and edx, 0xfff
		j.d32(0xfff)
		j.b(0x81, 0xFA) // cmp edx, 0x1000-4n
		j.d32(0x1000 - 4*n)
		j.jcc(0x87, -1-k) // ja
		j.mmuProbe(k, !l, 0)
	} else {
		// all n words inside RAM
		j.b(0x89, 0xC2) // mov edx, eax
		j.b(0x81, 0xC2) // add edx, 4(n-1)
		j.d32(4 * (n - 1))
		j.jcc(0x82, -1-k) // jc
		j.b(0x39, 0xFA)   // cmp edx, edi
		j.jcc(0x87, -1-k)
		j.guardCheck(k)
	}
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
		bank := int32(-1) // (^: the user's SP or LR)
		if user && r == 13 {
			bank = offUS
		} else if user && r == 14 {
			bank = offUL
		}
		if l {
			j.b(0x8B, 0x94, 0x06) // mov edx, [rsi+rax+4i]
			j.d32(4 * i)
			if bank >= 0 {
				j.b(0x89, 0x93) // mov [bank], edx
				j.m(uint32(bank))
			} else if r != 15 {
				j.store(2, r)
			}
		} else {
			if bank >= 0 {
				j.b(0x8B, 0x93) // mov edx, [bank]
				j.m(uint32(bank))
			} else {
				j.load(2, r, pc)
			}
			j.b(0x89, 0x94, 0x06)
			j.d32(4 * i)
		}
		i++
	}
	if w {
		j.store(1, rn)
	}
	if l && list&0x8000 != 0 {
		j.exitInterwork(k+1, true)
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
		// LDRD, STRD (bit 5) at an offset, without writeback
		rn, rt, rm := insn>>16&15, insn>>12&15, insn&15
		imm := insn&(1<<22) != 0
		if insn&(1<<24) == 0 || insn&(1<<21) != 0 || rt >= 14 || rt&1 != 0 || !imm && rm == 15 {
			return false, false
		}
		up := insn&(1<<23) != 0
		j.load(0, rn, pc)
		switch {
		case imm:
			if off := insn>>4&0xf0 | insn&15; off != 0 {
				if up {
					j.b(0x05)
				} else {
					j.b(0x2D)
				}
				j.d32(off)
			}
		case up:
			j.b(0x03, 0x83)
			j.m(rOff(rm))
		default:
			j.b(0x2B, 0x83)
			j.m(rOff(rm))
		}
		if j.mmu {
			j.mmuSpan(k, insn&0x20 != 0, 8)
		} else {
			j.boundsCheck(k)
		}
		if insn&0x20 == 0 {
			j.b(0x8B, 0x14, 0x06)    // mov edx, [rsi+rax]
			j.b(0x8B, 0x4C, 0x06, 4) // mov ecx, [rsi+rax+4]
			j.store(2, rt)
			j.store(1, rt+1)
		} else {
			j.load(2, rt, pc)
			j.b(0x89, 0x14, 0x06)
			j.load(2, rt+1, pc)
			j.b(0x89, 0x54, 0x06, 4)
		}
		return true, false
	}
	if insn&0x0ff00fff == 0x01900f9f { // LDREX
		rn, rt := insn>>16&15, insn>>12&15
		if rn == 15 || rt == 15 {
			return false, false
		}
		j.load(0, rn, pc)
		if j.mmu {
			j.mmuSpan(k, false, 4)
			j.b(0x8B, 0x14, 0x06) // mov edx, [rsi+rax]
			j.store(2, rt)
			j.b(0x48, 0x89, 0x93) // mov [exclVal], rdx
			j.m(uint32(offEV))
			j.b(0x44, 0x89, 0x83) // mov [exclAddr], r8d: the virtual address
			j.m(uint32(offXA))
			j.flagImm(offXV, 1)
			return true, false
		}
		j.boundsCheck(k)
		j.b(0x8B, 0x14, 0x06)
		j.store(2, rt)
		j.b(0x48, 0x89, 0x93) // mov [exclVal], rdx (the upper half zero)
		j.m(uint32(offEV))
		j.b(0x89, 0x83) // mov [exclAddr], eax
		j.m(uint32(offXA))
		j.flagImm(offXV, 1)
		return true, false
	}
	if insn&0x0ff00ff0 == 0x01800f90 { // STREX
		rn, rd, rt := insn>>16&15, insn>>12&15, insn&15
		if rn == 15 || rd == 15 || rt == 15 || rd == rn || rd == rt {
			return false, false
		}
		j.load(0, rn, pc)
		if j.mmu {
			if j.shared {
				return false, false
			}
			// (one processor: a plain store, as the interpreter does)
			j.mmuSpan(k, true, 4)
			j.b(0x80, 0xBB) // cmp byte [exclValid], 0
			j.m(uint32(offXV))
			j.b(0)
			f1 := j.js(0x74)      // je fail
			j.b(0x44, 0x3B, 0x83) // cmp r8d, [exclAddr]
			j.m(uint32(offXA))
			f2 := j.js(0x75)      // jne fail
			j.load(1, rt, pc)     // ecx: the value
			j.b(0x89, 0x0C, 0x06) // mov [rsi+rax], ecx
			j.b(0xC7, 0x83)       // mov dword [rd], 0
			j.m(rOff(rd))
			j.d32(0)
			done := j.js(0xEB)
			j.land(f1)
			j.land(f2)
			j.b(0xC7, 0x83) // fail: mov dword [rd], 1
			j.m(rOff(rd))
			j.d32(1)
			j.land(done)
			j.flagImm(offXV, 0)
			return true, false
		}
		j.boundsCheck(k)
		j.b(0x80, 0xBB) // cmp byte [exclValid], 0
		j.m(uint32(offXV))
		j.b(0)
		f1 := j.js(0x74) // je fail
		j.b(0x3B, 0x83)  // cmp eax, [exclAddr]
		j.m(uint32(offXA))
		f2 := j.js(0x75) // jne fail
		// stored only if memory still holds what the load saw (another
		// core may have written it since)
		j.b(0x89, 0xC2)   // mov edx, eax
		j.load(1, rt, pc) // ecx: the value
		j.b(0x8B, 0x83)   // mov eax, [exclVal]
		j.m(uint32(offEV))
		j.b(0xF0, 0x0F, 0xB1, 0x0C, 0x16) // lock cmpxchg [rsi+rdx], ecx
		f3 := j.js(0x75)                  // jne fail
		j.b(0xC7, 0x83)                   // mov dword [rd], 0
		j.m(rOff(rd))
		j.d32(0)
		done := j.js(0xEB)
		j.land(f1)
		j.land(f2)
		j.land(f3)
		j.b(0xC7, 0x83) // fail: mov dword [rd], 1
		j.m(rOff(rd))
		j.d32(1)
		j.land(done)
		j.flagImm(offXV, 0)
		return true, false
	}
	if insn&0x0ff00fff == 0x01b00f9f { // LDREXD
		rn, rt := insn>>16&15, insn>>12&15
		if rn == 15 || rt >= 14 {
			return false, false
		}
		j.load(0, rn, pc)
		j.boundsCheck(k)
		j.b(0x8B, 0x14, 0x06) // mov edx, [rsi+rax]
		j.b(0x8B, 0x4C, 0x06, 4)
		j.store(2, rt)
		j.store(1, rt+1)
		j.b(0x89, 0x93) // mov [exclVal], edx
		j.m(uint32(offEV))
		j.b(0x89, 0x8B) // mov [exclVal+4], ecx
		j.m(uint32(offEV) + 4)
		j.b(0x89, 0x83)
		j.m(uint32(offXA))
		j.flagImm(offXV, 1)
		return true, false
	}
	if insn&0x0ff00ff0 == 0x01a00f90 { // STREXD
		rn, rd, rt := insn>>16&15, insn>>12&15, insn&15
		if rn == 15 || rd == 15 || rt >= 14 || rd == rn || rd == rt || rd == rt+1 {
			return false, false
		}
		j.load(0, rn, pc)
		j.boundsCheck(k)
		j.b(0x80, 0xBB) // cmp byte [exclValid], 0
		j.m(uint32(offXV))
		j.b(0)
		f1 := j.js(0x74) // je fail
		j.b(0x3B, 0x83)  // cmp eax, [exclAddr]
		j.m(uint32(offXA))
		f2 := j.js(0x75)          // jne fail
		j.b(0xA8, 7)              // test al, 7: a doubleword's own alignment
		f3 := j.js(0x75)          // jne fail
		j.b(0x89, 0xC2)           // mov edx, eax
		j.load(0, rt+1, pc)       // eax: the upper word
		j.load(1, rt, pc)         // ecx: the lower
		j.b(0x48, 0xC1, 0xE0, 32) // shl rax, 32
		j.b(0x48, 0x09, 0xC1)     // or rcx, rax
		j.b(0x48, 0x8B, 0x83)     // mov rax, [exclVal]
		j.m(uint32(offEV))
		j.b(0xF0, 0x48, 0x0F, 0xB1, 0x0C, 0x16) // lock cmpxchg [rsi+rdx], rcx
		f4 := j.js(0x75)                        // jne fail
		j.b(0xC7, 0x83)                         // mov dword [rd], 0
		j.m(rOff(rd))
		j.d32(0)
		done := j.js(0xEB)
		j.land(f1)
		j.land(f2)
		j.land(f3)
		j.land(f4)
		j.b(0xC7, 0x83) // fail: mov dword [rd], 1
		j.m(rOff(rd))
		j.d32(1)
		j.land(done)
		j.flagImm(offXV, 0)
		return true, false
	}
	s := insn&(1<<20) != 0
	if insn&(1<<24) != 0 || s && insn>>21&7 > 1 {
		return false, false // SWP and the other exclusives; flags of the long multiplies
	}
	rd, ra, rs, rm := insn>>16&15, insn>>12&15, insn>>8&15, insn&15
	if rd == 15 || ra == 15 || rs == 15 || rm == 15 {
		return false, false
	}
	switch insn >> 21 & 7 {
	case 0, 1: // MUL, MLA (MULS, MLAS: N and Z from the result, C and V kept)
		j.load(0, rm, pc)
		j.load(1, rs, pc)
		j.b(0x0F, 0xAF, 0xC1) // imul eax, ecx
		if insn&(1<<21) != 0 {
			j.b(0x03, 0x83) // add eax, [ra]
			j.m(rOff(ra))
		}
		if s {
			j.b(0x85, 0xC0) // test eax, eax
			j.setcc(0x98, offN)
			j.setcc(0x94, offZ)
		}
		j.store(0, rd)
		return true, false
	case 3: // MLS
		j.load(0, rm, pc)
		j.load(1, rs, pc)
		j.b(0x0F, 0xAF, 0xC1) // imul eax, ecx
		j.load(2, ra, pc)
		j.b(0x29, 0xC2) // sub edx, eax
		j.store(2, rd)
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
	case 5, 7: // UMLAL, SMLAL: rd:ra (high:low) plus the product
		if rd == ra {
			return false, false
		}
		j.load(0, rm, pc)
		j.load(1, rs, pc)
		if insn>>21&7 == 5 {
			j.b(0xF7, 0xE1) // mul ecx
		} else {
			j.b(0xF7, 0xE9) // imul ecx
		}
		j.b(0x03, 0x83) // add eax, [ra]
		j.m(rOff(ra))
		j.b(0x13, 0x93) // adc edx, [rd]
		j.m(rOff(rd))
		j.store(0, ra)
		j.store(2, rd)
		return true, false
	}
	return false, false
}

// misc translates what sits where TST to CMN without flags would be: BX,
// BLX, CLZ, MOVW and MOVT.
// mul16 is SMLAxy, SMULxy, SMLAWy, SMULWy and SMLALxy.
func (j *jit) mul16(insn, pc uint32) (ok, end bool) {
	rd, ra, rs, rm := insn>>16&15, insn>>12&15, insn>>8&15, insn&15
	op := insn >> 21 & 3
	if rd == 15 || rs == 15 || rm == 15 || ra == 15 && (op == 0 || op == 2 || op == 1 && insn&0x20 == 0) || op == 2 && rd == ra {
		return false, false
	}
	half := func(x byte, r uint32, hi bool) { // a signed half of r
		j.load(x, r, pc)
		if hi {
			j.b(0xC1, 0xF8|x, 16) // sar
		} else {
			j.b(0x0F, 0xBF, 0xC0|x<<3|x) // movsx
		}
	}
	q := func() {
		j.b(0x0F, 0x90, 0xC2) // seto dl
		j.b(0x08, 0x93)       // or [Q], dl
		j.m(uint32(offQ))
	}
	if op == 1 { // SMULWy, SMLAWy: the top 32 of 32 by 16
		j.load(0, rm, pc)
		half(1, rs, insn&0x40 != 0)
		j.b(0xF7, 0xE9)           // imul ecx
		j.b(0x0F, 0xAC, 0xD0, 16) // shrd eax, edx, 16
		if insn&0x20 == 0 {
			j.b(0x03, 0x83)
			j.m(rOff(ra))
			q()
		}
		j.store(0, rd)
		return true, false
	}
	half(0, rm, insn&0x20 != 0)
	half(1, rs, insn&0x40 != 0)
	j.b(0x0F, 0xAF, 0xC1) // imul eax, ecx
	switch op {
	case 0: // SMLAxy
		j.b(0x03, 0x83)
		j.m(rOff(ra))
		q()
	case 2: // SMLALxy
		j.b(0x99)       // cdq
		j.b(0x03, 0x83) // add eax, [ra]
		j.m(rOff(ra))
		j.b(0x13, 0x93) // adc edx, [rd]
		j.m(rOff(rd))
		j.store(0, ra)
		j.store(2, rd)
		return true, false
	}
	j.store(0, rd)
	return true, false
}

func (j *jit) misc(insn, pc uint32, k int) (ok, end bool) {
	rd := insn >> 12 & 15
	switch {
	case insn&0x0f900090 == 0x01000080:
		return j.mul16(insn, pc)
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
		j.exitInterwork(k+1, insn&15 == 14)
		return true, insn>>28 == 0xe
	case insn&0x0ffffff0 == 0x012fff30 && insn&15 != 15 && insn&15 != 14: // BLX
		j.load(2, insn&15, pc)
		j.b(0xC7, 0x83)
		j.m(rOff(14))
		j.d32(pc + 4)
		if j.verify != nil || j.mmu {
			j.exitInterwork(k+1, false)
		} else {
			j.callInterwork(pc+4, k+1)
		}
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
	if insn&0x0ff000d0 == 0x07500010 { // SMMUL, SMMLA: the top half of a product
		rd, ra, rm, rn := insn>>16&15, insn>>12&15, insn>>8&15, insn&15
		if rd == 15 || rm == 15 || rn == 15 {
			return false, false
		}
		j.load(0, rn, pc)
		j.load(1, rm, pc)
		j.b(0xF7, 0xE9)     // imul ecx
		if insn&0x20 != 0 { // rounded
			j.b(0x05)
			j.d32(0x80000000)
			j.b(0x83, 0xD2, 0) // adc edx, 0
		}
		if ra != 15 {
			j.b(0x03, 0x93) // add edx, [ra]
			j.m(rOff(ra))
		}
		j.store(2, rd)
		return true, false
	}
	if rd == 15 || rm == 15 && insn&0x0fe00070 != 0x07c00010 {
		return false, false
	}
	switch {
	case insn&0x0ff00030 == 0x06800010: // PKHBT, PKHTB
		j.load(1, rm, pc)
		sh := insn >> 7 & 31
		if insn&0x40 != 0 {
			if sh == 0 {
				sh = 31
			}
			j.b(0xC1, 0xF9, byte(sh)) // sar ecx
		} else if sh != 0 {
			j.b(0xC1, 0xE1, byte(sh))
		}
		keep := uint32(0xffff) // of rn
		if insn&0x40 != 0 {
			keep = 0xffff0000
		}
		j.load(0, insn>>16&15, pc)
		j.b(0x25)
		j.d32(keep)
		j.b(0x81, 0xE1)
		j.d32(^keep)
		j.b(0x09, 0xC8)
	case insn&0x0fff03f0 == 0x06cf0070: // UXTB16: bytes 0 and 2 of rm turned right
		j.load(0, rm, pc)
		if rot := insn >> 10 & 3 * 8; rot != 0 {
			j.b(0xC1, 0xC8, byte(rot)) // ror eax
		}
		j.b(0x25) // and eax, 0x00ff00ff
		j.d32(0x00ff00ff)
	case insn&0x0fa003f0 == 0x06a00070:
		// SXTB, SXTH (bit 20), UXTB, UXTH (bit 22) of rm turned right by
		// 0, 8, 16 or 24, and SXTAB and the rest that add rn to it
		j.load(1, rm, pc)
		if rot := insn >> 10 & 3 * 8; rot != 0 {
			j.b(0xC1, 0xC9, byte(rot)) // ror ecx
		}
		op := byte(0xBE) // movsx eax, cl
		if insn&(1<<22) != 0 {
			op = 0xB6 // movzx
		}
		if insn&(1<<20) != 0 {
			op++ // from cx
		}
		j.b(0x0F, op, 0xC1)
		if rn := insn >> 16 & 15; rn != 15 {
			j.b(0x03, 0x83) // add eax, [rn]
			j.m(rOff(rn))
		}
	case insn&0x0fff0ff0 == 0x06bf0f30: // REV
		j.load(0, rm, pc)
		j.b(0x0F, 0xC8) // bswap eax
	case insn&0x0fff0ff0 == 0x06bf0fb0: // REV16
		j.load(0, rm, pc)
		j.b(0x0F, 0xC8)
		j.b(0xC1, 0xC8, 16) // ror eax, 16
	case insn&0x0fa00030 == 0x06a00010: // SSAT, USAT (bit 22)
		j.load(0, rm, pc)
		sh := insn >> 7 & 31
		if insn&0x40 != 0 { // ASR (0 is 32)
			if sh == 0 {
				sh = 31
			}
			j.b(0xC1, 0xF8, byte(sh))
		} else if sh != 0 {
			j.b(0xC1, 0xE0, byte(sh))
		}
		n := insn >> 16 & 31
		j.b(0x89, 0xC2) // mov edx, eax
		if insn&(1<<22) != 0 {
			j.b(0x31, 0xC9)       // xor ecx, ecx
			j.b(0x85, 0xC0)       // test eax, eax
			j.b(0x0F, 0x48, 0xC1) // cmovs eax, ecx
			j.movImm(1, 1<<n-1)
			j.b(0x39, 0xC8)       // cmp eax, ecx
			j.b(0x0F, 0x4F, 0xC1) // cmovg eax, ecx
		} else {
			j.movImm(1, 1<<n-1)
			j.b(0x39, 0xC8)
			j.b(0x0F, 0x4F, 0xC1)
			j.movImm(1, -(1 << n))
			j.b(0x39, 0xC8)
			j.b(0x0F, 0x4C, 0xC1) // cmovl eax, ecx
		}
		j.b(0x39, 0xD0)       // cmp eax, edx
		j.b(0x0F, 0x95, 0xC2) // setne dl
		j.b(0x08, 0x93)       // or [Q], dl
		j.m(uint32(offQ))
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
	case insn&0x0fe00070 == 0x07c00010: // BFI, BFC (rm 15)
		lsb, msb := insn>>7&31, insn>>16&31
		if msb < lsb {
			return false, false
		}
		mask := (uint32(1)<<(msb-lsb+1) - 1) << lsb
		if msb-lsb == 31 {
			mask = 0xffffffff
		}
		j.load(0, rd, pc)
		j.b(0x25)
		j.d32(^mask)
		if rm != 15 {
			j.load(1, rm, pc)
			if lsb != 0 {
				j.b(0xC1, 0xE1, byte(lsb))
			}
			j.b(0x81, 0xE1)
			j.d32(mask)
			j.b(0x09, 0xC8)
		}
	default:
		return false, false
	}
	j.store(0, rd)
	return true, false
}

// compile translates the block at pc and returns its code, or jitNone.
// forgetAll forgets every translation (the arena starts again).
func (j *jit) forgetAll() {
	if j.mmu {
		j.mmuForget()
	}
	j.writes++
	j.allGen = j.writes
	j.used, j.coldAt = jitConsts, len(j.mem)
	clear(j.linksTo)
	clear(j.blocksOn)
	clear(j.pages)
	clear(j.deps)
	clear(j.ics)
	for i := range j.tab {
		j.tab[i] = jitEnt{}
	}
	j.stats.flushes++
}

func (j *jit) compile(c *CPU, pc uint32) (uintptr, int) {
	r := j.genAny(c.Ram, pc, c.sharedMem)
	if r == nil {
		return jitNone, 0
	}
	return j.install(r)
}

// jitResult is a block translated but not yet placed in the arena: its
// code and the jumps and addresses still to be filled in (gen writes it,
// install places it; the translator's helper does the first on another
// goroutine, see jitBG).
type jitResult struct {
	pc           uint32
	n            int
	buf, cbuf    []byte
	fix          []jitFix
	cfix         []jitCFix
	cabs, ccabs  [][2]int
	icOffs       []int
	icCold       []int
	inlined      []uint32
	starts       []int
	bailAt       map[int]int
	submit       uint64 // j.writes when it was asked for (jitBG)
	bails, insns int
	addrs        []uint32 // Thumb: each instruction's address, and the end's
}

// genAny translates the block whose key is pc: Thumb when bit 0 is set.
func (j *jit) genAny(ram []byte, pc uint32, shared bool) *jitResult {
	if pc&1 != 0 {
		return j.genThumb(ram, pc&^1, shared)
	}
	return j.gen(ram, pc, shared)
}

// gen translates the block at pc from ram (shared: another processor
// runs on the same memory): nil when its first instruction can't be.
func (j *jit) gen(ram []byte, pc uint32, shared bool) *jitResult {
	if pc&3 != 0 || pc >= j.lim {
		return nil
	}
	j.shared = shared
	j.buf, j.fix, j.cbuf, j.cfix, j.cabs = j.buf[:0], j.fix[:0], j.cbuf[:0], j.cfix[:0], j.cabs[:0]
	j.vcmpAt = -2
	j.inlined, j.ram, j.xbails = j.inlined[:0], ram, j.xbails[:0]
	j.icOffs, j.icCold, j.ccabs = j.icOffs[:0], j.icCold[:0], j.ccabs[:0]
	j.xq = [8]jitCopy{}
	j.lastSt = jitLastStore{}
	var starts [jitMaxLen + 1]int
	var bails []int // instruction numbers with a bail exit
	n := 0
	ended := false
	for a := pc; n < jitMaxLen; a += 4 {
		insn := binary.LittleEndian.Uint32(ram[a+j.rdelta:])
		starts[n] = len(j.buf)
		if n == 0 && j.counts != nil && len(j.countOf) < len(j.counts) {
			// measuring: count this block's runs
			j.b(0x48, 0xB8)
			j.buf = binary.LittleEndian.AppendUint64(j.buf, uint64(uintptr(unsafe.Pointer(&j.counts[len(j.countOf)]))))
			j.b(0x48, 0xFF, 0x00) // inc qword [rax]
			j.countOf = append(j.countOf, pc)
		}
		nfix, ncbuf, ncfix, ncabs := len(j.fix), len(j.cbuf), len(j.cfix), len(j.cabs)
		nic, nicc, nccabs := len(j.icOffs), len(j.icCold), len(j.ccabs)
		j.xcond = insn>>28 < 0xe
		for _, f := range j.fix { // a jump lands here: what a register held is not known
			if f.label == n {
				j.lastSt = jitLastStore{}
				break
			}
		}
		j.unsup = false
		ok, end := j.insn(insn, a, n)
		if j.unsup {
			ok, end = false, false
		}
		if !ok {
			// take back what was written of it; the block stops here
			j.lastSt = jitLastStore{}
			j.buf, j.fix, j.cbuf, j.cfix, j.cabs = j.buf[:starts[n]], j.fix[:nfix], j.cbuf[:ncbuf], j.cfix[:ncfix], j.cabs[:ncabs]
			j.icOffs, j.icCold, j.ccabs = j.icOffs[:nic], j.icCold[:nicc], j.ccabs[:nccabs]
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
		return nil
	}
	starts[n] = len(j.buf)
	if !ended {
		j.exit(pc+4*uint32(n), n)
	}
	bailAt := map[int]int{}
	for _, k := range bails {
		bailAt[k] = len(j.cbuf)
		j.cold(func() { j.exitBack(pc+4*uint32(k), k) })
	}
	for _, x := range j.xbails {
		bailAt[x.k] = len(j.cbuf)
		j.cold(func() { j.exitBack(x.pc, x.count) })
	}
	return &jitResult{
		pc: pc, n: n,
		buf: append([]byte(nil), j.buf...), cbuf: append([]byte(nil), j.cbuf...),
		fix: append([]jitFix(nil), j.fix...), cfix: append([]jitCFix(nil), j.cfix...),
		cabs: append([][2]int(nil), j.cabs...), ccabs: append([][2]int(nil), j.ccabs...),
		icOffs: append([]int(nil), j.icOffs...), icCold: append([]int(nil), j.icCold...),
		inlined: append([]uint32(nil), j.inlined...),
		starts:  append([]int(nil), starts[:n+1]...),
		bailAt:  bailAt,
	}
}

// install places a translated block in the arena: its address and length.
func (j *jit) install(r *jitResult) (uintptr, int) {
	pc, n := r.pc, r.n
	if j.used+len(r.buf) > j.coldAt-len(r.cbuf) {
		j.forgetAll() // the arena is full: start again
	}
	j.coldAt -= len(r.cbuf)
	hot, cold := j.used, j.coldAt
	buf, cbuf := r.buf, r.cbuf
	for _, f := range r.fix {
		if f.label >= 0 {
			binary.LittleEndian.PutUint32(buf[f.at:], uint32(r.starts[f.label]-(f.at+4)))
		} else {
			binary.LittleEndian.PutUint32(buf[f.at:], uint32(cold+r.bailAt[-1-f.label]-(hot+f.at+4)))
		}
	}
	for _, f := range r.cfix {
		if f.to < 0 {
			panic("jit: a jump to nowhere")
		}
		binary.LittleEndian.PutUint32(buf[f.at:], uint32(cold+f.to-(hot+f.at+4)))
	}
	base := uintptr(unsafe.Pointer(&j.mem[hot]))
	for _, a := range r.cabs { // the addresses of this block's own jumps
		binary.LittleEndian.PutUint64(cbuf[a[0]:], uint64(base)+uint64(a[1]))
	}
	cbase := uintptr(unsafe.Pointer(&j.mem[0])) + uintptr(cold) // (cold may be the arena's end: a block with no seldom-run code)
	for _, a := range r.ccabs {
		binary.LittleEndian.PutUint64(cbuf[a[0]:], uint64(cbase)+uint64(a[1]))
	}
	copy(j.mem[hot:], buf)
	copy(j.mem[cold:], cbuf)
	j.used += (len(buf) + 15) &^ 15
	j.pages[pc>>12] = true
	if j.blocksOn == nil {
		j.blocksOn = map[uint32][]uint32{}
	}
	j.blocksOn[pc>>12] = append(j.blocksOn[pc>>12], pc)
	if j.ics == nil && len(r.icOffs)+len(r.icCold) > 0 {
		j.ics = map[uintptr]bool{}
	}
	for _, off := range r.icOffs {
		j.ics[base+uintptr(off)] = true
	}
	for _, off := range r.icCold {
		j.ics[cbase+uintptr(off)] = true
	}
	for _, p := range r.inlined {
		if j.deps == nil {
			j.deps = map[uint32][]uint32{}
		}
		j.pages[p] = true
		j.deps[p] = append(j.deps[p], pc)
	}
	if r.addrs != nil && j.verify != nil {
		if j.tAddrs == nil {
			j.tAddrs = map[uint32][]uint32{}
		}
		j.tAddrs[pc] = r.addrs
	}
	j.stats.blocks++
	j.stats.insns += n
	return base, n
}

// runVerified runs a block and checks it against the interpreter: the
// interpreter goes first with its stores noted, they are taken back, the
// block runs, and registers, flags and the stored bytes must agree.
func (j *jit) runVerified(c *CPU, code uintptr, pc uint32, blockLen int) int {
	type state struct {
		r          [16]uint32
		n, z, c, v bool
		t, q       bool
		d          [32]uint64
		fpscr      uint32
		xv         bool
		xa         uint32
		it         uint32
		spsr       [7]uint32 // (the kernel forms: MRS/MSR SPSR, CPS, SCTLR)
		a, i, f    bool
		sctlr      uint32
		bsp, blr   [7]uint32 // (the user's registers with ^)
	}
	get := func() state {
		return state{c.R, c.N, c.Z, c.C, c.V, c.T, c.Q, c.D, c.FPSCR, c.exclValid, c.exclAddr, c.IT, c.spsr, c.A, c.I, c.F, c.SCTLR, c.bankSP, c.bankLR}
	}
	before := get()
	mode0 := c.CPSR() & 0x1f
	var snap []byte
	var snapCPSR uint32
	if jitMismatchHook != nil {
		snap, snapCPSR = append([]byte(nil), c.Ram...), c.CPSR()
	}
	c.journal = c.journal[:0]
	c.journalOn = true
	saved := c.jit
	c.jit = nil
	// the interpreter, an instruction at a time, as far as the block's
	// instructions go in a row
	ni := 0
	addrs := j.tAddrs[pc]
	for ; ni < blockLen; ni++ {
		at := c.R[15]
		if pc&1 != 0 {
			if ni >= len(addrs) || at != addrs[ni] || !c.T {
				break
			}
		} else if at != pc+4*uint32(ni) || c.T {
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
	if c.CPSR()&0x1f != mode0 {
		// the interpreter took an exception (an MMU fault): the block
		// would have left before it; what the interpreter did stands
		return ni
	}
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
	c.R, c.N, c.Z, c.C, c.V, c.T, c.Q = before.r, before.n, before.z, before.c, before.v, before.t, before.q
	c.D, c.FPSCR, c.exclValid, c.exclAddr, c.IT = before.d, before.fpscr, before.xv, before.xa, before.it
	c.spsr, c.A, c.I, c.F, c.SCTLR = before.spsr, before.a, before.i, before.f, before.sctlr
	c.bankSP, c.bankLR = before.bsp, before.blr
	njk, _ := jitCall(code, unsafe.Pointer(c), unsafe.Pointer(&c.Ram[0]), j.lim, 1<<20, &c.R[15], &c.T, nil)
	nj := int(njk)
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
	if got != want && jitMismatchHook != nil {
		jitMismatchHook(snap, before.r, snapCPSR)
	}
	if got != want {
		code := ""
		for k := 0; k < blockLen; k++ {
			if o, ok := j.codeAt(c, (pc&^1)+4*uint32(k)); ok {
				code += fmt.Sprintf(" %08x", binary.LittleEndian.Uint32(c.Ram[o:]))
			}
		}
		j.verify("code at " + fmt.Sprintf("%#x:", pc) + code)
		j.verify(fmt.Sprintf("block %#x (%d instructions): got r %x nzcv %v%v%v%v t %v it %x fpscr %x, want r %x nzcv %v%v%v%v t %v it %x fpscr %x; before r %x",
			pc, ni, got.r, got.n, got.z, got.c, got.v, got.t, got.it, got.fpscr, want.r, want.n, want.z, want.c, want.v, want.t, want.it, want.fpscr, before.r))
		if got.spsr != want.spsr || got.a != want.a || got.i != want.i || got.f != want.f || got.sctlr != want.sctlr || got.bsp != want.bsp || got.blr != want.blr {
			j.verify(fmt.Sprintf("  spsr %x aif %v%v%v sctlr %x banked sp %x lr %x, want spsr %x aif %v%v%v sctlr %x banked sp %x lr %x", got.spsr, got.a, got.i, got.f, got.sctlr, got.bsp, got.blr, want.spsr, want.a, want.i, want.f, want.sctlr, want.bsp, want.blr))
		}
		for i := range got.d {
			if got.d[i] != want.d[i] {
				j.verify(fmt.Sprintf("  d%d: got %016x, want %016x, before %016x", i, got.d[i], want.d[i], before.d[i]))
			}
		}
	}
	for _, w := range ws {
		if string(c.Ram[w.addr:w.addr+uint32(len(w.new))]) != string(w.new) {
			code := ""
			for k := 0; k < blockLen; k++ {
				if o, ok := j.codeAt(c, (pc&^1)+4*uint32(k)); ok {
					code += fmt.Sprintf(" %08x", binary.LittleEndian.Uint32(c.Ram[o:]))
				}
			}
			j.verify(fmt.Sprintf("block %#x: memory at %#x is % x, want % x; code%s", pc, w.addr, c.Ram[w.addr:w.addr+uint32(len(w.new))], w.new, code))
			copy(c.Ram[w.addr:], w.new)
		}
	}
	c.R, c.N, c.Z, c.C, c.V, c.T, c.Q = want.r, want.n, want.z, want.c, want.v, want.t, want.q
	c.D, c.FPSCR, c.exclValid, c.exclAddr, c.IT = want.d, want.fpscr, want.xv, want.xa, want.it
	c.spsr, c.A, c.I, c.F, c.SCTLR = want.spsr, want.a, want.i, want.f, want.sctlr
	c.bankSP, c.bankLR = want.bsp, want.blr
	return ni
}

// codeAt is the RAM offset of the code at address a (the checker's notes).
func (j *jit) codeAt(c *CPU, a uint32) (uint32, bool) {
	if !j.mmu {
		return a, a+4 <= uint32(len(c.Ram))
	}
	o, ok := c.RamOffset(a)
	return o, ok && o+4 <= uint32(len(c.Ram))
}

// jitMismatchHook (tests) is told the state before a block that the
// checker found wrong.
var jitMismatchHook func(ram []byte, r [16]uint32, cpsr uint32)

// JITVerify makes the translator check every block against the
// interpreter and tell report of differences (slow: for tests).
func (c *CPU) JITVerify(report func(string)) {
	if c.jit != nil {
		c.jit.forgetAll() // (blocks already linked would run on past their end)
		c.jit.verify = report
		c.jit.Bailed = map[uint32]int{}
	}
}

// JITFault says what went wrong when translated code itself failed (it
// stops the CPU); "" when nothing did.
func (c *CPU) JITFault() string {
	if c.jit == nil {
		return ""
	}
	return c.jit.fault
}

// JITCount (measuring) has every block translated from now on count its
// runs; JITCounts gives the blocks' addresses and counts.
func (c *CPU) JITCount() {
	if c.jit != nil {
		j := c.jit
		j.counts = make([]uint64, 1<<20)
		j.used, j.coldAt = jitConsts, len(j.mem)
		clear(j.linksTo)
		clear(j.blocksOn)
		clear(j.pages)
		clear(j.deps)
		clear(j.ics)
		clear(j.tab)
	}
}

func (c *CPU) JITCounts() ([]uint32, []uint64) {
	if c.jit == nil {
		return nil, nil
	}
	return c.jit.countOf, c.jit.counts[:len(c.jit.countOf)]
}

// JITBailed is what ended blocks, by instruction pattern (with JITVerify).
func (c *CPU) JITBailed() map[uint32]int {
	if c.jit == nil {
		return nil
	}
	return c.jit.Bailed
}

// jitIdx is where a block's entry is kept: the first of the four places
// it may be in.
func jitIdx(pc uint32) uint32 { return (pc ^ pc>>18) & (1<<jitTabBits - 1) &^ 3 }

// find gives the entry of the block at pc; nil when it had none (it has
// one now: in an empty place, or else in the place of the start that was
// run least and has no code, or of one that can't be translated, or, when
// all four have code, of one of those).
func (j *jit) find(pc uint32) *jitEnt {
	b := j.tab[jitIdx(pc):][:4]
	for i := range b {
		if b[i].tag == pc+1 {
			return &b[i]
		}
	}
	v, worst := int(pc>>4)&3, 1<<29
	for i := range b {
		w := 1 << 29
		switch {
		case b[i].tag == 0:
			w = -1
		case b[i].code == 0:
			w = int(b[i].hits)
		case b[i].code == jitNone:
			w = 1 << 20
		}
		if w < worst {
			v, worst = i, w
		}
	}
	b[v] = jitEnt{tag: pc + 1, hits: 1}
	return nil
}

// ---- VFP, with the PC's SSE ----

// fpOff is where a VFP register is kept: single n, or double n.
func fpOff(dbl bool, n uint32) uint32 {
	if dbl {
		return uint32(offD) + 8*n
	}
	return uint32(offD) + 4*n
}

func fpPrefix(dbl bool) byte {
	if dbl {
		return 0xF2
	}
	return 0xF3
}

// fpLoad and fpStore move a VFP register to or from XMM x.
func (j *jit) fpLoad(x byte, dbl bool, n uint32) {
	j.b(fpPrefix(dbl), 0x0F, 0x10, 0x83|x<<3)
	j.m(fpOff(dbl, n))
}

func (j *jit) fpStore(x byte, dbl bool, n uint32) {
	j.b(fpPrefix(dbl), 0x0F, 0x11, 0x83|x<<3)
	j.m(j.fo(dbl, n))
}

// fpOp: dst = dst op src (0x58 add, 0x59 mul, 0x5C sub, 0x5E div, 0x51 sqrt).
// fpOpM is fpOp with VFP register m, where it is kept, as the source.
func (j *jit) fpOpM(op byte, dbl bool, dst byte, m uint32) {
	j.b(fpPrefix(dbl), 0x0F, op, 0x83|dst<<3)
	j.m(fpOff(dbl, m))
}

func (j *jit) fpOp(op byte, dbl bool, dst, src byte) {
	j.b(fpPrefix(dbl), 0x0F, op, 0xC0|dst<<3|src)
}

func (j *jit) vfp(insn, pc uint32, k int) (ok, end bool) {
	dbl := insn&0x100 != 0
	vd, vn, vm := insn>>12&15, insn>>16&15, insn&15
	D, N, M := insn>>22&1, insn>>7&1, insn>>5&1
	var d, n, m uint32
	if dbl {
		d, n, m = D<<4|vd, N<<4|vn, M<<4|vm
	} else {
		d, n, m = vd<<1|D, vn<<1|N, vm<<1|M
	}
	rn := vn // the base register of the memory forms
	if insn&0x0f000000 != 0x0e000000 {
		// ---- loads and stores ----
		imm8 := insn & 0xff
		p, u, w, l := insn&(1<<24) != 0, insn&(1<<23) != 0, insn&(1<<21) != 0, insn&(1<<20) != 0
		switch {
		case insn&0x0fe00fd0 == 0x0c400b10: // VMOV between two registers and a double
			rt, rt2 := vd, vn
			dm := M<<4 | vm
			if rt == 15 || rt2 == 15 {
				return false, false
			}
			if l {
				j.b(0x8B, 0x83)
				j.m(j.fo(true, dm))
				j.b(0x8B, 0x93)
				j.m(j.fo(true, dm) + 4)
				j.store(0, rt)
				j.store(2, rt2)
			} else {
				j.load(0, rt, pc)
				j.load(2, rt2, pc)
				j.b(0x89, 0x83)
				j.m(j.fo(true, dm))
				j.b(0x89, 0x93)
				j.m(j.fo(true, dm) + 4)
			}
			return true, false
		case p && !w: // VLDR, VSTR
			j.load(0, rn, pc)
			if imm8 != 0 {
				if u {
					j.b(0x05)
					j.d32(imm8 * 4)
				} else {
					j.b(0x2D) // sub eax, imm32
					j.d32(imm8 * 4)
				}
			}
			if j.mmu {
				n := uint32(4)
				if dbl {
					n = 8
				}
				j.mmuSpan(k, !l, n)
			} else {
				j.boundsCheck(k)
			}
			rex := []byte{}
			if dbl {
				rex = []byte{0x48}
			}
			if l {
				j.b(rex...)
				j.b(0x8B, 0x14, 0x06) // mov (r/e)dx, [rsi+rax]
				j.b(rex...)
				j.b(0x89, 0x93) // mov [reg], (r/e)dx
				j.m(j.fo(dbl, d))
			} else {
				j.b(rex...)
				j.b(0x8B, 0x93)
				j.m(j.fo(dbl, d))
				j.b(rex...)
				j.b(0x89, 0x14, 0x06)
			}
			return true, false
		case !p && u || p && !u && w: // VLDM, VSTM (VPOP, VPUSH)
			words := imm8
			regs := words
			if dbl {
				if words&1 != 0 {
					return false, false
				}
				regs = words / 2
			}
			if rn == 15 || regs == 0 || dbl && d+regs > 32 || !dbl && d+regs > 64 {
				return false, false
			}
			j.load(0, rn, pc)
			if p {
				j.b(0x2D)
				j.d32(words * 4)
			}
			if j.mmu {
				// aligned, all in one page
				j.b(0xA8, 0x03)   // test al, 3
				j.jcc(0x85, -1-k) // jnz
				j.b(0x89, 0xC2)   // mov edx, eax
				j.b(0x81, 0xE2)   // and edx, 0xfff
				j.d32(0xfff)
				j.b(0x81, 0xFA) // cmp edx, 0x1000-4*words
				j.d32(0x1000 - 4*words)
				j.jcc(0x87, -1-k) // ja
				j.mmuProbe(k, !l, 0)
				if w { // from the address (R8D), not the RAM offset
					if p {
						j.b(0x44, 0x89, 0xC2) // mov edx, r8d
					} else {
						j.b(0x41, 0x8D, 0x90) // lea edx, [r8+4*words]
						j.d32(words * 4)
					}
					j.store(2, rn)
				}
			} else {
				j.b(0x89, 0xC2) // mov edx, eax
				j.b(0x81, 0xC2) // add edx, 4*words - 4
				j.d32(4*words - 4)
				j.jcc(0x82, -1-k)
				j.b(0x39, 0xFA) // cmp edx, edi
				j.jcc(0x87, -1-k)
				j.guardCheck(k)
				if w {
					if p {
						j.store(0, rn)
					} else {
						j.b(0x8D, 0x90) // lea edx, [rax+4*words]
						j.d32(words * 4)
						j.store(2, rn)
					}
				}
			}
			for i := uint32(0); i < regs; i++ {
				if dbl {
					if l {
						j.b(0x48, 0x8B, 0x94, 0x06)
						j.d32(8 * i)
						j.b(0x48, 0x89, 0x93)
						j.m(j.fo(true, d+i))
					} else {
						j.b(0x48, 0x8B, 0x93)
						j.m(j.fo(true, d+i))
						j.b(0x48, 0x89, 0x94, 0x06)
						j.d32(8 * i)
					}
				} else {
					if l {
						j.b(0x8B, 0x94, 0x06)
						j.d32(4 * i)
						j.b(0x89, 0x93)
						j.m(j.fo(false, d+i))
					} else {
						j.b(0x8B, 0x93)
						j.m(j.fo(false, d+i))
						j.b(0x89, 0x94, 0x06)
						j.d32(4 * i)
					}
				}
			}
			return true, false
		}
		return false, false
	}
	if insn&0x10 != 0 {
		// ---- moves to and from the core registers ----
		rt := vd
		switch {
		case insn&0x0f100f1f == 0x0e100b10 && insn&0x00400020 != 0 && rt != 15: // VMOV.U8/S8/U16/S16 Rt, Dn[x]
			at := fpOff(true, N<<4|vn)
			var op byte
			if insn&(1<<22) != 0 { // a byte
				at += insn>>19&4 | insn>>5&3
				op = 0xB6
			} else { // a halfword
				at += 2 * (insn>>20&2 | insn>>6&1)
				op = 0xB7
			}
			if insn&(1<<23) == 0 {
				op += 8 // movsx
			}
			j.b(0x0F, op, 0x83) // movzx/movsx eax, [the lane]
			j.m(at)
			j.store(0, rt)
			return true, false
		case insn&0x0fc00f7f == 0x0e000b10 && rt != 15: // VMOV.32 Dn[x] <-> Rt
			at := j.fo(true, N<<4|vn) + 4*(insn>>21&1)
			if insn&(1<<20) != 0 {
				j.b(0x8B, 0x83)
				j.m(at)
				j.store(0, rt)
			} else {
				j.load(0, rt, pc)
				j.b(0x89, 0x83)
				j.m(at)
			}
			return true, false
		case insn&0x0f900f5f == 0x0e800b10 && rt != 15: // VDUP from Rt
			dn := N<<4 | vn
			q := insn&(1<<21) != 0
			if q && dn&1 != 0 {
				return false, false
			}
			j.load(0, rt, pc)
			switch {
			case insn&(1<<22) != 0: // bytes
				j.b(0x0F, 0xB6, 0xC0) // movzx eax, al
				j.b(0x69, 0xC0)       // imul eax, eax, 0x01010101
				j.d32(0x01010101)
			case insn&0x20 != 0: // halves
				j.b(0x0F, 0xB7, 0xC0)
				j.b(0x69, 0xC0)
				j.d32(0x10001)
			}
			j.b(0x66, 0x0F, 0x6E, 0xC0)       // movd xmm0, eax
			j.b(0x66, 0x0F, 0x70, 0xC0, 0x00) // pshufd xmm0, xmm0: to all four
			j.qStore(0, q, dn)
			return true, false
		case insn&0x0fe00f7f == 0x0e000a10 && rt != 15: // VMOV Sn <-> Rt
			sn := vn<<1 | N
			if insn&(1<<20) != 0 {
				j.b(0x8B, 0x83)
				j.m(j.fo(false, sn))
				j.store(0, rt)
			} else {
				j.load(0, rt, pc)
				j.b(0x89, 0x83)
				j.m(j.fo(false, sn))
			}
			return true, false
		case insn == 0xeef1fa10 && k > 0 && j.vcmpAt == k-1:
			// VMRS to the flags straight after a VCMP: they are still in
			// the registers it left them in
			j.b(0x44, 0x88, 0x83) // mov [N], r8b
			j.m(uint32(offN))
			j.b(0x88, 0x8B) // mov [Z], cl
			j.m(uint32(offZ))
			j.b(0x88, 0x83) // mov [C], al
			j.m(uint32(offC))
			j.b(0x88, 0x93) // mov [V], dl
			j.m(uint32(offV))
			return true, false
		case insn&0x0fff0fff == 0x0ef10a10: // VMRS
			j.b(0x8B, 0x83)
			j.m(uint32(offFP))
			if rt != 15 {
				j.store(0, rt)
				return true, false
			}
			for i, off := range []int32{offV, offC, offZ, offN} { // bits 28..31
				j.b(0x0F, 0xBA, 0xE0, byte(28+i)) // bt eax, n
				j.setcc(0x92, off)
			}
			return true, false
		}
		return false, false
	}
	// ---- arithmetic ----
	op := insn>>20&8 | insn>>20&3
	s := insn&0x40 != 0
	negate := func() { // flip the sign of the result register
		j.b(0x81, 0xB3)
		if dbl {
			j.d32(j.fo(true, d) + 4)
		} else {
			j.d32(j.fo(false, d))
		}
		j.d32(0x80000000)
	}
	switch op {
	case 0: // VMLA, VMLS
		j.fpLoad(0, dbl, n)
		j.fpOpM(0x59, dbl, 0, m)
		j.fpLoad(2, dbl, d)
		if s {
			j.fpOp(0x5C, dbl, 2, 0)
		} else {
			j.fpOp(0x58, dbl, 2, 0)
		}
		j.fpStore(2, dbl, d)
		return true, false
	case 1: // VNMLS, VNMLA: the product added to, or taken from, the register negated
		j.fpLoad(0, dbl, n)
		j.fpOpM(0x59, dbl, 0, m)
		j.fpLoad(2, dbl, d)
		if dbl {
			j.b(0x66, 0x48, 0x0F, 0x7E, 0xD0) // movq rax, xmm2
			j.b(0x48, 0x0F, 0xBA, 0xF8, 0x3F) // btc rax, 63
			j.b(0x66, 0x48, 0x0F, 0x6E, 0xD0) // movq xmm2, rax
		} else {
			j.b(0x66, 0x0F, 0x7E, 0xD0) // movd eax, xmm2
			j.b(0x35)                   // xor eax, the sign
			j.d32(0x80000000)
			j.b(0x66, 0x0F, 0x6E, 0xD0) // movd xmm2, eax
		}
		if s {
			j.fpOp(0x5C, dbl, 2, 0)
		} else {
			j.fpOp(0x58, dbl, 2, 0)
		}
		j.fpStore(2, dbl, d)
		return true, false
	case 2: // VMUL, VNMUL
		j.fpLoad(0, dbl, n)
		j.fpOpM(0x59, dbl, 0, m)
		j.fpStore(0, dbl, d)
		if s {
			negate()
		}
		return true, false
	case 3: // VADD, VSUB
		j.fpLoad(0, dbl, n)
		if s {
			j.fpOpM(0x5C, dbl, 0, m)
		} else {
			j.fpOpM(0x58, dbl, 0, m)
		}
		j.fpStore(0, dbl, d)
		return true, false
	case 8: // VDIV
		if s {
			return false, false
		}
		j.fpLoad(0, dbl, n)
		j.fpOpM(0x5E, dbl, 0, m)
		j.fpStore(0, dbl, d)
		return true, false
	case 11:
		if !s { // VMOV immediate
			imm := vn<<4 | vm
			if dbl {
				v := uint64(imm>>7)<<63 | uint64(^imm>>6&1)<<62 | uint64(imm&0x3f)<<48
				if imm&0x40 != 0 {
					v |= 0xff << 54
				}
				j.b(0xC7, 0x83)
				j.m(j.fo(true, d))
				j.d32(uint32(v))
				j.b(0xC7, 0x83)
				j.m(j.fo(true, d) + 4)
				j.d32(uint32(v >> 32))
			} else {
				v := (imm>>7)<<31 | (^imm>>6&1)<<30 | (imm&0x3f)<<19
				if imm&0x40 != 0 {
					v |= 0x1f << 25
				}
				j.b(0xC7, 0x83)
				j.m(j.fo(false, d))
				j.d32(v)
			}
			return true, false
		}
		switch opc2, o7 := vn, N; {
		case opc2 == 0 && o7 == 0: // VMOV
			j.fpLoad(0, dbl, m)
			j.fpStore(0, dbl, d)
			return true, false
		case opc2 == 0 || opc2 == 1 && o7 == 0: // VABS, VNEG
			j.fpLoad(0, dbl, m)
			j.fpStore(0, dbl, d)
			if opc2 == 1 {
				negate()
			} else {
				j.b(0x81, 0xA3) // and dword [..], 0x7fffffff
				if dbl {
					j.d32(j.fo(true, d) + 4)
				} else {
					j.d32(j.fo(false, d))
				}
				j.d32(0x7fffffff)
			}
			return true, false
		case opc2 == 1: // VSQRT
			j.fpLoad(1, dbl, m)
			j.fpOp(0x51, dbl, 0, 1)
			j.fpStore(0, dbl, d)
			return true, false
		case opc2 == 4 || opc2 == 5: // VCMP, with zero
			// (a number too small to be normal is not zero to the console's
			// scalar compare, whatever jitFlush says: Unity's culling
			// compares such numbers, and the player's kart was never drawn.
			// With one, the compare runs with the PC's floating point set
			// as the console's.)
			var rare []int
			tiny := func(r uint32) {
				if dbl {
					j.b(0x8B, 0x83) // mov eax, the upper half
					j.m(j.fo(true, r) + 4)
					j.b(0x01, 0xC0) // add eax, eax: without the sign
					j.b(0x3D)       // cmp eax, the smallest exponent
					j.d32(0x00200000)
					normal := j.js(0x73) // jae
					j.b(0x0B, 0x83)      // or eax, the lower half
					j.m(j.fo(true, r))
					rare = append(rare, j.js(0x75)) // jnz: not zero either
					j.land(normal)
					return
				}
				j.b(0x8B, 0x83) // mov eax, the single
				j.m(j.fo(false, r))
				j.b(0x01, 0xC0) // add eax, eax: without the sign
				j.b(0xFF, 0xC8) // dec eax
				j.b(0x3D)       // cmp eax, the largest of them
				j.d32(0x00ffffff)
				rare = append(rare, j.js(0x72)) // jb
			}
			// (the PC's compare can only be wrong where it says equal: a
			// tiny number against zero or another tiny one. So the
			// operands are looked at only then.)
			pre := func() {
				j.fpLoad(0, dbl, d)
				if opc2 == 4 {
					j.fpLoad(1, dbl, m)
				} else {
					j.b(0x0F, 0x57, 0xC9) // xorps xmm1, xmm1
				}
				// the four flags, each 0 or 1 in a register of its own, with no
				// jumps (how floats compare is not to be predicted): from the
				// PC's flags, where unordered sets parity, carry and zero
				j.b(0x31, 0xC0)       // xor eax, eax
				j.b(0x31, 0xC9)       // xor ecx, ecx
				j.b(0x31, 0xD2)       // xor edx, edx
				j.b(0x45, 0x31, 0xC0) // xor r8d, r8d
				if dbl {
					j.b(0x66)
				}
				j.b(0x0F, 0x2E, 0xC1) // ucomis xmm0, xmm1
			}
			post := func() {
				j.b(0x0F, 0x9A, 0xC2)       // setp dl: V, unordered
				j.b(0x0F, 0x93, 0xC0)       // setae al
				j.b(0x0F, 0x94, 0xC1)       // sete cl
				j.b(0x41, 0x0F, 0x92, 0xC0) // setb r8b
				j.b(0x09, 0xD0)             // or eax, edx: C, not less or unordered
				j.b(0x29, 0xD1)             // sub ecx, edx: Z, equal and not unordered
				j.b(0x41, 0x29, 0xD0)       // sub r8d, edx: N, less and not unordered
				j.b(0x46, 0x8D, 0x14, 0x41) // lea r10d, [rcx+r8*2]
				j.b(0x46, 0x8D, 0x14, 0x50) // lea r10d, [rax+r10*2]
				j.b(0x46, 0x8D, 0x14, 0x52) // lea r10d, [rdx+r10*2]
				j.b(0x41, 0xC1, 0xE2, 28)   // shl r10d, 28
				j.b(0x81, 0xA3)             // and dword [FPSCR], the rest
				j.m(uint32(offFP))
				j.d32(0x0fffffff)
				j.b(0x44, 0x09, 0x93) // or [FPSCR], r10d
				j.m(uint32(offFP))
			}
			pre()
			maybe := j.js(0x74) // je: equal (or unordered)
			cont := len(j.buf)
			post()
			j.b(0xE9) // jmp done
			done := len(j.buf)
			j.d32(0)
			j.land(maybe)
			tiny(d)
			if opc2 == 4 {
				tiny(m)
			}
			j.b(0x31, 0xC0) // xor eax, eax, and the compare again for its flags
			if dbl {
				j.b(0x66)
			}
			j.b(0x0F, 0x2E, 0xC1)
			if back := cont - (len(j.buf) + 2); back >= -128 {
				j.b(0xEB, byte(back))
			} else {
				panic("jit: a short jump too far")
			}
			for _, r := range rare {
				j.land(r)
			}
			j.exactly(func() { pre(); post() })
			binary.LittleEndian.PutUint32(j.buf[done:], uint32(len(j.buf)-(done+4)))
			if insn>>28 == 0xe {
				j.vcmpAt = k // (VMRS next can take the flags as they stand)
			}
			return true, false
		case opc2 == 7 && o7 == 1: // VCVT between single and double
			// (numbers too small to be normal must come through whole
			// here, whatever jitFlush says: Mono keeps every float as a
			// double, converting at each load and store, and a float
			// field may hold any bits. With such a number the conversion
			// is done with the PC's floating point set as the console's.)
			if dbl { // double to single
				j.b(0x8B, 0x83) // mov eax, the double's upper half
				j.m(j.fo(true, m) + 4)
				j.b(0x25) // and eax, the exponent
				j.d32(0x7ff00000)
				j.b(0x3D) // cmp eax, the exponent of 2^-126
				j.d32(0x38100000)
				usual := j.js(0x73) // jae
				j.exactly(func() {
					j.fpLoad(0, true, m)
					j.b(0xF2, 0x0F, 0x5A, 0xC0)
					j.fpStore(0, false, vd<<1|D)
				})
				done := j.js(0xEB)
				j.land(usual)
				j.fpLoad(0, true, m)
				j.b(0xF2, 0x0F, 0x5A, 0xC0) // cvtsd2ss xmm0, xmm0
				j.fpStore(0, false, vd<<1|D)
				j.land(done)
			} else {
				j.b(0xF7, 0x83) // test dword [the single], the exponent
				j.m(j.fo(false, m))
				j.d32(0x7f800000)
				usual := j.js(0x75) // jnz
				j.exactly(func() {
					j.fpLoad(0, false, m)
					j.b(0xF3, 0x0F, 0x5A, 0xC0)
					j.fpStore(0, true, D<<4|vd)
				})
				done := j.js(0xEB)
				j.land(usual)
				j.fpLoad(0, false, m)
				j.b(0xF3, 0x0F, 0x5A, 0xC0) // cvtss2sd
				j.fpStore(0, true, D<<4|vd)
				j.land(done)
			}
			return true, false
		case opc2 == 8: // VCVT from an integer in Sm
			sm := vm<<1 | M
			if o7 != 0 {
				j.b(0x48, 0x63, 0x83) // movsxd rax, [Sm]
			} else {
				j.b(0x8B, 0x83) // mov eax, [Sm]
			}
			j.d32(j.fo(false, sm))
			j.b(fpPrefix(dbl), 0x48, 0x0F, 0x2A, 0xC0) // cvtsi2s xmm0, rax
			j.fpStore(0, dbl, d)
			return true, false
		case opc2 == 12 && o7 == 1: // VCVT to an unsigned integer, towards zero
			j.fpLoad(0, dbl, m)
			j.b(fpPrefix(dbl), 0x48, 0x0F, 0x2C, 0xC0) // cvtts2si rax, xmm0
			j.b(0x48, 0x83, 0xF8, 0x01)                // cmp rax, 1 (overflows for the lowest only: too big for 64 bits)
			fits := j.js(0x71)                         // jno
			if dbl {
				j.b(0x66, 0x48, 0x0F, 0x7E, 0xC0) // movq rax, xmm0
				j.b(0x48, 0xC1, 0xF8, 0x3F)       // sar rax, 63
			} else {
				j.b(0x66, 0x0F, 0x7E, 0xC0) // movd eax, xmm0
				j.b(0xC1, 0xF8, 0x1F)       // sar eax, 31
				j.b(0x48, 0x63, 0xC0)       // movsxd rax, eax
			}
			j.b(0x48, 0xBA) // mov rdx, the largest: positive gives that, negative the lowest
			j.buf = binary.LittleEndian.AppendUint64(j.buf, 0x7fffffffffffffff)
			j.b(0x48, 0x31, 0xD0) // xor rax, rdx
			j.land(fits)
			j.b(0xBA, 0xFF, 0xFF, 0xFF, 0xFF) // mov edx, 0xffffffff
			j.b(0x48, 0x39, 0xD0)             // cmp rax, rdx
			j.b(0x48, 0x0F, 0x4F, 0xC2)       // cmovg rax, rdx
			j.b(0x31, 0xD2)                   // xor edx, edx
			j.b(0x48, 0x39, 0xD0)
			j.b(0x48, 0x0F, 0x4C, 0xC2) // cmovl rax, rdx: below zero gives 0
			if dbl {
				j.b(0x66)
			}
			j.b(0x0F, 0x2E, 0xC0) // ucomis xmm0, xmm0
			j.b(0x7B, 2)          // jnp +2
			j.b(0x31, 0xC0)       // xor eax, eax (not a number gives 0)
			j.b(0x89, 0x83)
			j.m(j.fo(false, vd<<1|D))
			return true, false
		case opc2 == 13 && o7 == 1: // VCVT to a signed integer, towards zero
			j.fpLoad(0, dbl, m)
			j.b(fpPrefix(dbl), 0x48, 0x0F, 0x2C, 0xC0) // cvtts2si rax, xmm0
			// too big for 64 bits comes out as the lowest number: make
			// that the 32-bit limit of the value's own sign
			j.b(0x48, 0x83, 0xF8, 0x01) // cmp rax, 1 (overflows for the lowest only)
			if dbl {
				j.b(0x71, 17)                     // jno
				j.b(0x66, 0x48, 0x0F, 0x7E, 0xC0) // movq rax, xmm0
				j.b(0x48, 0xC1, 0xF8, 0x3F)       // sar rax, 63
			} else {
				j.b(0x71, 15)
				j.b(0x66, 0x0F, 0x7E, 0xC0) // movd eax, xmm0
				j.b(0xC1, 0xF8, 0x1F)       // sar eax, 31
			}
			j.b(0x35, 0xFF, 0xFF, 0xFF, 0x7F) // xor eax, 0x7fffffff
			j.b(0x48, 0x63, 0xC0)             // movsxd rax, eax
			j.movImm(2, 0x7fffffff)
			j.b(0x48, 0x39, 0xD0)                         // cmp rax, rdx
			j.b(0x48, 0x0F, 0x4F, 0xC2)                   // cmovg rax, rdx
			j.b(0x48, 0xC7, 0xC2, 0x00, 0x00, 0x00, 0x80) // mov rdx, -2^31
			j.b(0x48, 0x39, 0xD0)
			j.b(0x48, 0x0F, 0x4C, 0xC2) // cmovl rax, rdx
			if dbl {
				j.b(0x66)
			}
			j.b(0x0F, 0x2E, 0xC0) // ucomis xmm0, xmm0
			j.b(0x7B, 2)          // jnp +2
			j.b(0x31, 0xC0)       // xor eax, eax (not a number gives 0)
			j.b(0x89, 0x83)
			j.m(j.fo(false, vd<<1|D))
			return true, false
		}
	}
	return false, false
}

// ---- NEON, with SSE ----

// qLoad and qStore move a NEON register (a quadword, or a doubleword with
// the upper half of the XMM register zero) to or from XMM x.
func (j *jit) qLoad(x byte, q bool, d uint32) {
	lo, hi := j.xFind(d), -1
	if q {
		hi = j.xFind(d + 1)
	}
	switch {
	case lo >= 0 && j.xq[lo].q == q && j.xq[lo].d == d:
		j.b(0x41, 0x0F, 0x28, 0xC0|x<<3|byte(lo)) // movaps x, the copy
		return
	case !q && lo >= 0 && j.xq[lo].d == d: // the lower half of a quadword
		j.b(0xF3, 0x41, 0x0F, 0x7E, 0xC0|x<<3|byte(lo)) // movq
		return
	case !q && lo >= 0: // the upper half
		j.b(0x66, 0x41, 0x0F, 0x70, 0xC0|x<<3|byte(lo), 0xEE) // pshufd x, the copy: its upper half
		j.b(0xF3, 0x0F, 0x7E, 0xC0|x<<3|x)                    // movq x, x
		return
	case q && lo >= 0 && hi >= 0 && lo != hi && !j.xq[lo].q && !j.xq[hi].q: // two doublewords
		j.b(0x41, 0x0F, 0x28, 0xC0|x<<3|byte(lo))
		j.b(0x66, 0x41, 0x0F, 0x6C, 0xC0|x<<3|byte(hi)) // punpcklqdq
		return
	}
	if q {
		j.b(0x0F, 0x10, 0x83|x<<3) // movups
	} else {
		j.b(0xF3, 0x0F, 0x7E, 0x83|x<<3) // movq
	}
	j.d32(fpOff(true, d))
	if lo < 0 && hi < 0 {
		j.xKeep(x, q, d)
	}
}

func (j *jit) qStore(x byte, q bool, d uint32) {
	if q {
		j.b(0x0F, 0x11, 0x83|x<<3)
	} else {
		j.b(0x66, 0x0F, 0xD6, 0x83|x<<3)
	}
	j.d32(fpOff(true, d))
	j.xDrop(d)
	if q {
		j.xDrop(d + 1)
	}
	j.xKeep(x, q, d)
}

// The NEON registers a block has lately read or written whole are also
// kept in XMM8 to XMM15 (xq says which), so that what uses one next
// does not wait for it to come back from memory: a register's place in
// the CPU is always written too, and is what everything else reads, so
// nothing has to be put back when the block is left. xFind is the copy
// holding doubleword register d, or -1; xDrop forgets it (d's place
// is being written some other way); xKeep notes XMM x as register d's
// value (not in an instruction that may be skipped: its copy would not
// be made).
func (j *jit) xFind(d uint32) int {
	for i, e := range j.xq {
		if e.on && (e.d == d || e.q && e.d+1 == d) {
			return i
		}
	}
	return -1
}

func (j *jit) xDrop(d uint32) {
	for i, e := range j.xq {
		if e.on && (e.d == d || e.q && e.d+1 == d) {
			j.xq[i].on = false
		}
	}
}

func (j *jit) xKeep(x byte, q bool, d uint32) {
	if j.xcond || q && d&1 != 0 {
		return
	}
	s := -1
	for i, e := range j.xq {
		if !e.on {
			s = i
			break
		}
	}
	if s < 0 {
		s = j.xnext
		j.xnext = (j.xnext + 1) % len(j.xq)
	}
	if q {
		j.b(0x44, 0x0F, 0x28, 0xC0|byte(s)<<3|x) // movaps the copy, x
	} else {
		j.b(0xF3, 0x44, 0x0F, 0x7E, 0xC0|byte(s)<<3|x) // movq: its upper half zero
	}
	j.xq[s] = jitCopy{d: d, q: q, on: true}
}

// fo is fpOff for code that may write the register there.
func (j *jit) fo(dbl bool, n uint32) uint32 {
	if dbl {
		j.xDrop(n)
	} else {
		j.xDrop(n >> 1)
	}
	return fpOff(dbl, n)
}

// exactly writes f's code to run with the PC's floating point as it was
// before jitFlush (numbers too small to be normal worked out in full).
func (j *jit) exactly(f func()) {
	j.b(0x48, 0x83, 0xEC, 0x10) // sub rsp, 16
	j.b(0x0F, 0xAE, 0x1C, 0x24) // stmxcsr [rsp]
	j.b(0x8B, 0x04, 0x24)       // mov eax, [rsp]
	j.b(0x25)                   // and eax, not flush-to-zero, not denormals-are-zero
	j.d32(0xffff7fbf)
	j.b(0x89, 0x44, 0x24, 0x04)       // mov [rsp+4], eax
	j.b(0x0F, 0xAE, 0x54, 0x24, 0x04) // ldmxcsr [rsp+4]
	f()
	j.b(0x0F, 0xAE, 0x14, 0x24) // ldmxcsr [rsp]
	j.b(0x48, 0x83, 0xC4, 0x10) // add rsp, 16
}

// flushDenormals makes zero (keeping the sign) of the floats in XMM0 that
// are too small to be normal numbers, as NEON does; XMM1 and XMM2 are used.
func (j *jit) flushDenormals() {
	if jitFlush && j.verify == nil {
		return // (the PC's floating point is set to do it: see jitFlush)
	}
	j.b(0x48, 0xB8) // mov rax, the constants
	j.buf = binary.LittleEndian.AppendUint64(j.buf, uint64(uintptr(unsafe.Pointer(&j.mem[0]))))
	j.b(0x0F, 0x28, 0xC8)       // movaps xmm1, xmm0
	j.b(0x0F, 0x54, 0x08)       // andps xmm1, [rax]: the exponents
	j.b(0x66, 0x0F, 0xEF, 0xD2) // pxor xmm2, xmm2
	j.b(0x66, 0x0F, 0x76, 0xCA) // pcmpeqd xmm1, xmm2: ones where the exponent is 0
	j.b(0x0F, 0x28, 0xD1)       // movaps xmm2, xmm1
	j.b(0x0F, 0x55, 0xD0)       // andnps xmm2, xmm0: the normal ones
	j.b(0x0F, 0x54, 0x48, 0x10) // andps xmm1, [rax+16]: the sign bit, of the others
	j.b(0x0F, 0x54, 0xC1)       // andps xmm0, xmm1
	j.b(0x0F, 0x56, 0xC2)       // orps xmm0, xmm2
}

// neonMisc is the two-register group: VREV, VABS and VNEG of floats, VSWP,
// VTRN, VUZP and VZIP of four floats, VMOVN.
func (j *jit) neonMisc(insn uint32) bool {
	d := insn>>12&15 | insn>>18&16
	m := insn&15 | insn>>1&16
	q := insn&0x40 != 0
	size, a, b := insn>>18&3, insn>>16&3, insn>>6&31
	op := b >> 1
	if a == 2 && b == 8 { // VMOVN: the low half of each lane of Qm
		if m&1 != 0 || size == 3 {
			return false
		}
		j.qLoad(0, true, m)
		switch size {
		case 0:
			j.b(0x66, 0x0F, 0x76, 0xC9)    // pcmpeqd xmm1, xmm1
			j.b(0x66, 0x0F, 0x71, 0xD1, 8) // psrlw xmm1, 8
			j.b(0x66, 0x0F, 0xDB, 0xC1)    // pand xmm0, xmm1
			j.b(0x66, 0x0F, 0x67, 0xC0)    // packuswb xmm0, xmm0
		case 1:
			j.b(0xF2, 0x0F, 0x70, 0xC0, 0x08) // pshuflw: words 0 and 2 first
			j.b(0xF3, 0x0F, 0x70, 0xC0, 0x08) // pshufhw
			j.b(0x66, 0x0F, 0x70, 0xC0, 0x08) // pshufd: those pairs first
		case 2:
			j.b(0x66, 0x0F, 0x70, 0xC0, 0x08)
		}
		j.qStore(0, false, d)
		return true
	}
	if a == 2 && (b == 10 && size < 2 || b == 9 && size == 0) && m&1 == 0 {
		// VQMOVN of signed lanes, VQMOVUN to bytes: each lane of Qm in half
		// the room, the nearest value that fits
		j.qLoad(0, true, m)
		j.b(0x0F, 0x28, 0xC8) // movaps xmm1, xmm0: the lanes as they were
		switch {
		case b == 9:
			j.b(0x66, 0x0F, 0x67, 0xC0) // packuswb xmm0, xmm0
		case size == 0:
			j.b(0x66, 0x0F, 0x63, 0xC0) // packsswb
		default:
			j.b(0x66, 0x0F, 0x6B, 0xC0) // packssdw
		}
		// a lane that did not fit sets FPSCR.QC (saturation), as on the
		// console: widened back, the lanes differ from what they were
		j.b(0x0F, 0x28, 0xD0) // movaps xmm2, xmm0
		switch {
		case b == 9:
			j.b(0x66, 0x0F, 0xEF, 0xDB) // pxor xmm3, xmm3
			j.b(0x66, 0x0F, 0x60, 0xD3) // punpcklbw xmm2, xmm3
			j.b(0x66, 0x0F, 0x75, 0xD1) // pcmpeqw xmm2, xmm1
		case size == 0:
			j.b(0x66, 0x0F, 0x60, 0xD2)    // punpcklbw xmm2, xmm2
			j.b(0x66, 0x0F, 0x71, 0xE2, 8) // psraw xmm2, 8
			j.b(0x66, 0x0F, 0x75, 0xD1)    // pcmpeqw xmm2, xmm1
		default:
			j.b(0x66, 0x0F, 0x61, 0xD2)     // punpcklwd xmm2, xmm2
			j.b(0x66, 0x0F, 0x72, 0xE2, 16) // psrad xmm2, 16
			j.b(0x66, 0x0F, 0x76, 0xD1)     // pcmpeqd xmm2, xmm1
		}
		j.b(0x66, 0x0F, 0xD7, 0xC2) // pmovmskb eax, xmm2
		j.b(0x3D)                   // cmp eax, all of them the same
		j.d32(0xffff)
		j.b(0x0F, 0x95, 0xC0) // setne al
		j.b(0x0F, 0xB6, 0xC0) // movzx eax, al
		j.b(0xC1, 0xE0, 27)   // shl eax, 27
		j.b(0x09, 0x83)       // or [FPSCR], eax
		j.m(uint32(offFP))
		j.qStore(0, false, d)
		return true
	}
	if q && (d|m)&1 != 0 {
		return false
	}
	if a == 3 && size == 2 && b>>3 == 3 && b>>1&1 == 1 {
		// VCVT between float and unsigned integer (the signed ones are
		// with the other float conversions, below); NEON rounds to nearest
		// one way and truncates the other, saturating, NaN to 0
		j.qLoad(0, q, m)
		splat := func(x byte, v uint32) { // every lane of XMM x = v
			j.b(0xB8)
			j.d32(v)
			j.b(0x66, 0x0F, 0x6E, 0xC0|x<<3)      // movd x, eax
			j.b(0x66, 0x0F, 0x70, 0xC0|x<<3|x, 0) // pshufd x, x, 0
		}
		switch b >> 1 & 3 {
		case 1: // unsigned to float: the high and low halves, one rounding
			j.b(0x0F, 0x28, 0xC8)           // movaps xmm1, xmm0
			j.b(0x66, 0x0F, 0x72, 0xD1, 16) // psrld xmm1, 16
			j.b(0x66, 0x0F, 0x72, 0xF0, 16) // pslld xmm0, 16
			j.b(0x66, 0x0F, 0x72, 0xD0, 16) // psrld xmm0, 16
			j.b(0x0F, 0x5B, 0xC9)           // cvtdq2ps xmm1, xmm1
			j.b(0x0F, 0x5B, 0xC0)           // cvtdq2ps xmm0, xmm0
			splat(2, 0x47800000)            // 65536.0
			j.b(0x0F, 0x59, 0xCA)           // mulps xmm1, xmm2 (exact)
			j.b(0x0F, 0x58, 0xC1)           // addps xmm0, xmm1
		case 3: // float to unsigned
			j.b(0x66, 0x0F, 0xEF, 0xD2)     // pxor xmm2, xmm2
			j.b(0x0F, 0x5F, 0xC2)           // maxps xmm0, xmm2: negatives and NaN to 0
			j.b(0x0F, 0x28, 0xC8)           // movaps xmm1, xmm0
			splat(2, 0x4f000000)            // 2^31
			j.b(0x0F, 0x28, 0xDA)           // movaps xmm3, xmm2
			j.b(0x0F, 0xC2, 0xD9, 2)        // cmpleps xmm3, xmm1: 2^31 and above
			j.b(0x0F, 0x28, 0xE3)           // movaps xmm4, xmm3
			j.b(0x0F, 0x54, 0xE2)           // andps xmm4, xmm2
			j.b(0x0F, 0x5C, 0xC4)           // subps xmm0, xmm4: those less 2^31
			j.b(0xF3, 0x0F, 0x5B, 0xC0)     // cvttps2dq xmm0, xmm0
			j.b(0x66, 0x0F, 0x72, 0xF3, 31) // pslld xmm3, 31
			j.b(0x66, 0x0F, 0xFE, 0xC3)     // paddd xmm0, xmm3: and 2^31 back
			splat(2, 0x4f800000)            // 2^32
			j.b(0x0F, 0xC2, 0xD1, 2)        // cmpleps xmm2, xmm1: too big
			j.b(0x66, 0x0F, 0xEB, 0xC2)     // por xmm0, xmm2: 0xffffffff there
		}
		j.qStore(0, q, d)
		return true
	}
	regs := uint32(1)
	if q {
		regs = 2
	}
	each := func(f func()) bool { // every double of m through RAX to d
		for r := uint32(0); r < regs; r++ {
			j.b(0x48, 0x8B, 0x83)
			j.m(j.fo(true, m+r))
			f()
			j.b(0x48, 0x89, 0x83)
			j.m(j.fo(true, d+r))
		}
		return true
	}
	switch {
	case a == 0 && op == 0 && size == 2: // VREV64 of 32-bit lanes
		j.qLoad(0, q, m)
		j.b(0x66, 0x0F, 0x70, 0xC0, 0xB1) // pshufd xmm0, xmm0: each pair changed over
		j.qStore(0, q, d)
		return true
	case a == 0 && op == 0 && size == 0: // VREV64 of bytes
		return each(func() { j.b(0x48, 0x0F, 0xC8) }) // bswap rax
	case a == 0 && op == 1 && size == 0: // VREV32 of bytes
		return each(func() { j.b(0x48, 0x0F, 0xC8); j.b(0x48, 0xC1, 0xC0, 32) })
	case a == 1 && size == 2 && (op == 14 || op == 15): // VABS, VNEG of floats
		j.qLoad(0, q, m)
		j.b(0x48, 0xB8)
		j.buf = binary.LittleEndian.AppendUint64(j.buf, uint64(uintptr(unsafe.Pointer(&j.mem[0]))))
		if op == 14 {
			j.b(0x0F, 0x54, 0x40, 80) // andps xmm0, [rax+80]: all but the signs
		} else {
			j.b(0x0F, 0x57, 0x40, 16) // xorps xmm0, [rax+16]: the signs
		}
		j.qStore(0, q, d)
		return true
	case a == 0 && op == 11: // VMVN
		j.qLoad(0, q, m)
		j.b(0x66, 0x0F, 0x76, 0xC9) // pcmpeqd xmm1, xmm1
		j.b(0x66, 0x0F, 0xEF, 0xC1) // pxor xmm0, xmm1
		j.qStore(0, q, d)
		return true
	case a == 1 && size != 3 && op == 7: // VNEG of integers
		j.qLoad(0, q, m)
		j.b(0x66, 0x0F, 0xEF, 0xC9)            // pxor xmm1, xmm1
		j.b(0x66, 0x0F, 0xF8+byte(size), 0xC8) // psub xmm1, xmm0
		j.qStore(1, q, d)
		return true
	case a == 1 && size == 2 && op >= 8 && op <= 12: // a float compared with 0
		j.qLoad(0, q, m)
		j.b(0x0F, 0x57, 0xC9) // xorps xmm1, xmm1
		res := byte(0)
		switch op {
		case 8: // VCGT: 0 < x
			j.b(0x0F, 0xC2, 0xC8, 1)
			res = 1
		case 9: // VCGE: 0 <= x
			j.b(0x0F, 0xC2, 0xC8, 2)
			res = 1
		case 10: // VCEQ
			j.b(0x0F, 0xC2, 0xC1, 0)
		case 11: // VCLE: x <= 0
			j.b(0x0F, 0xC2, 0xC1, 2)
		case 12: // VCLT
			j.b(0x0F, 0xC2, 0xC1, 1)
		}
		j.qStore(res, q, d)
		return true
	case a == 3 && size == 2 && b>>1 == 10: // VRECPE of floats: 1/x
		j.qLoad(0, q, m)
		j.b(0x48, 0xB8)
		j.buf = binary.LittleEndian.AppendUint64(j.buf, uint64(uintptr(unsafe.Pointer(&j.mem[0]))))
		j.b(0x0F, 0x28, 0x48, 112) // movaps xmm1, [rax+112]: ones
		j.b(0x0F, 0x5E, 0xC8)      // divps xmm1, xmm0
		j.b(0x0F, 0x28, 0xC1)      // movaps xmm0, xmm1
		j.flushDenormals()
		j.qStore(0, q, d)
		return true
	case a == 3 && size == 2 && b>>1 == 11: // VRSQRTE of floats: 1/sqrt(x), worked as doubles
		j.qLoad(0, q, m)
		j.b(0x48, 0xB8)
		j.buf = binary.LittleEndian.AppendUint64(j.buf, uint64(uintptr(unsafe.Pointer(&j.mem[0]))))
		half := func() { // the low two of xmm0 to the low two of xmm2
			j.b(0x0F, 0x5A, 0xC8)       // cvtps2pd xmm1, xmm0
			j.b(0x66, 0x0F, 0x51, 0xC9) // sqrtpd xmm1, xmm1
			j.b(0x66, 0x0F, 0x28, 0x90) // movapd xmm2, [rax+128]: ones
			j.d32(128)
			j.b(0x66, 0x0F, 0x5E, 0xD1) // divpd xmm2, xmm1
			j.b(0x66, 0x0F, 0x5A, 0xD2) // cvtpd2ps xmm2, xmm2
		}
		half()
		if q {
			j.b(0x0F, 0x28, 0xDA) // movaps xmm3, xmm2
			j.b(0x0F, 0x12, 0xC0) // movhlps xmm0, xmm0: the high two
			half()
			j.b(0x0F, 0x16, 0xDA) // movlhps xmm3, xmm2
			j.b(0x0F, 0x28, 0xD3) // movaps xmm2, xmm3
		}
		j.b(0x0F, 0x28, 0xC2) // movaps xmm0, xmm2
		j.flushDenormals()
		j.qStore(0, q, d)
		return true
	case a == 3 && size == 2 && b>>1 == 12: // VCVT of signed integers to floats
		j.qLoad(0, q, m)
		j.b(0x0F, 0x5B, 0xC0) // cvtdq2ps xmm0, xmm0
		j.qStore(0, q, d)
		return true
	case a == 3 && size == 2 && b>>1 == 14:
		// VCVT of floats to signed integers, towards zero: what is too
		// big becomes the biggest, and what is no number 0
		j.qLoad(0, q, m)
		j.b(0xF3, 0x0F, 0x5B, 0xC8) // cvttps2dq xmm1, xmm0: 0x80000000 for those
		j.b(0x48, 0xB8)
		j.buf = binary.LittleEndian.AppendUint64(j.buf, uint64(uintptr(unsafe.Pointer(&j.mem[0]))))
		j.b(0x0F, 0x28, 0xD0)        // movaps xmm2, xmm0
		j.b(0x0F, 0xC2, 0x50, 96, 5) // cmpnltps xmm2, [rax+96]: 2 to the 31st or more
		j.b(0x66, 0x0F, 0xEF, 0xCA)  // pxor xmm1, xmm2
		j.b(0x0F, 0x28, 0xD0)        // movaps xmm2, xmm0
		j.b(0x0F, 0xC2, 0xD0, 7)     // cmpordps xmm2, xmm0
		j.b(0x66, 0x0F, 0xDB, 0xCA)  // pand xmm1, xmm2
		j.qStore(1, q, d)
		return true
	case a == 2 && op == 1 && !q && size == 2 && d != m: // VTRN of two and two
		j.b(0x8B, 0x83) // mov eax, [d's second]
		j.m(j.fo(true, d) + 4)
		j.b(0x8B, 0x93) // mov edx, [m's first]
		j.m(j.fo(true, m))
		j.b(0x89, 0x93)
		j.m(j.fo(true, d) + 4)
		j.b(0x89, 0x83)
		j.m(j.fo(true, m))
		return true
	case a == 2 && op == 0: // VSWP
		j.qLoad(0, q, d)
		j.qLoad(1, q, m)
		j.qStore(1, q, d)
		j.qStore(0, q, m)
		return true
	case a == 2 && op >= 1 && op <= 3 && q && size == 2 && d != m:
		// VTRN, VUZP, VZIP of four floats and four floats
		j.qLoad(0, true, d)
		j.qLoad(1, true, m)
		j.b(0x0F, 0x28, 0xD0) // movaps xmm2, xmm0
		switch op {
		case 1: // d0 m0 d2 m2; d1 m1 d3 m3
			j.b(0x0F, 0xC6, 0xD1, 0x88) // shufps xmm2, xmm1: d0 d2 m0 m2
			j.b(0x0F, 0xC6, 0xD2, 0xD8) // shufps xmm2, xmm2: the middle two changed over
			j.b(0x0F, 0xC6, 0xC1, 0xDD) // shufps xmm0, xmm1: d1 d3 m1 m3
			j.b(0x0F, 0xC6, 0xC0, 0xD8)
		case 2: // d0 d2 m0 m2; d1 d3 m1 m3
			j.b(0x0F, 0xC6, 0xD1, 0x88)
			j.b(0x0F, 0xC6, 0xC1, 0xDD)
		case 3: // d0 m0 d1 m1; d2 m2 d3 m3
			j.b(0x0F, 0x14, 0xD1) // unpcklps xmm2, xmm1
			j.b(0x0F, 0x15, 0xC1) // unpckhps xmm0, xmm1
		}
		j.qStore(2, true, d)
		j.qStore(0, true, m)
		return true
	}
	return false
}

// neonLane is VLD1 and VST1 of one lane, and VLD1 of one element to all
// the lanes.
func (j *jit) neonLane(insn, pc uint32, k int) bool {
	d := insn>>12&15 | insn>>18&16
	rn, rm := insn>>16&15, insn&15
	load := insn&(1<<21) != 0
	size := insn >> 10 & 3
	if rn == 15 || insn&0x300 != 0 {
		return false // (two to four registers' worth: VLD2 and the rest)
	}
	var bytes uint32
	if size == 3 { // to all lanes
		size = insn >> 6 & 3
		two := insn&0x20 != 0
		if !load || size == 3 || two && d == 31 {
			return false
		}
		bytes = 1 << size
		j.load(0, rn, pc)
		j.boundsCheck(k)
		switch size {
		case 0:
			j.b(0x0F, 0xB6, 0x14, 0x06) // movzx edx, byte [rsi+rax]
			j.b(0x69, 0xD2)             // imul edx, edx, 0x01010101
			j.d32(0x01010101)
		case 1:
			j.b(0x0F, 0xB7, 0x14, 0x06)
			j.b(0x69, 0xD2)
			j.d32(0x10001)
		case 2:
			j.b(0x8B, 0x14, 0x06)
		}
		j.b(0x66, 0x0F, 0x6E, 0xC2)       // movd xmm0, edx
		j.b(0x66, 0x0F, 0x70, 0xC0, 0x00) // pshufd xmm0, xmm0: to all four
		switch {
		case two && d&1 == 0:
			j.qStore(0, true, d)
		case two:
			j.qStore(0, false, d)
			j.qStore(0, false, d+1)
		default:
			j.qStore(0, false, d)
		}
	} else {
		ia := insn >> 4 & 15
		bytes = 1 << size
		at := j.fo(true, d) + (ia>>(size+1))*bytes
		j.load(0, rn, pc)
		j.boundsCheck(k)
		pre := []byte{}
		op := byte(0x8B)
		if size == 1 {
			pre = []byte{0x66}
		}
		if size == 0 {
			op = 0x8A
		}
		if load {
			j.b(pre...)
			j.b(op, 0x14, 0x06) // mov edx/dx/dl, [rsi+rax]
			j.b(pre...)
			j.b(op-2, 0x93) // mov [the lane], it
			j.m(at)
		} else {
			j.b(pre...)
			j.b(op, 0x93)
			j.m(at)
			j.b(pre...)
			j.b(op-2, 0x14, 0x06)
		}
	}
	switch rm {
	case 15:
	case 13:
		j.b(0x05)
		j.d32(bytes)
		j.store(0, rn)
	default:
		j.b(0x03, 0x83) // add eax, [rm]
		j.m(rOff(rm))
		j.store(0, rn)
	}
	return true
}

// mulInts multiplies the 16-bit (size 1) or 32-bit (size 2) lanes of XMM0
// by those of XMM1, into XMM0 (XMM2 and XMM3 are used).
func (j *jit) mulInts(size uint32) {
	if size == 1 {
		j.b(0x66, 0x0F, 0xD5, 0xC1) // pmullw
		return
	}
	j.b(0x66, 0x0F, 0x70, 0xD0, 0xF5) // pshufd xmm2, xmm0: the odd lanes
	j.b(0x66, 0x0F, 0x70, 0xD9, 0xF5) // pshufd xmm3, xmm1
	j.b(0x66, 0x0F, 0xF4, 0xC1)       // pmuludq xmm0, xmm1
	j.b(0x66, 0x0F, 0xF4, 0xD3)       // pmuludq xmm2, xmm3
	j.b(0x66, 0x0F, 0x70, 0xC0, 0x08) // pshufd xmm0, xmm0: the low halves
	j.b(0x66, 0x0F, 0x70, 0xD2, 0x08)
	j.b(0x66, 0x0F, 0x62, 0xC2) // punpckldq xmm0, xmm2
}

// neon translates the commonest Advanced SIMD instructions: float
// arithmetic, the logical operations and whole-register loads and stores.
func (j *jit) neon(insn, pc uint32, k int) bool {
	d := insn>>12&15 | insn>>18&16
	n := insn>>16&15 | insn>>3&16
	m := insn&15 | insn>>1&16
	q := insn&0x40 != 0
	if insn&0xff100000 == 0xf4000000 {
		if insn&(1<<23) != 0 {
			return j.neonLane(insn, pc, k)
		}
		// ---- VLD1, VST1 of whole registers ----
		rn, rm := insn>>16&15, insn&15
		if typ := insn >> 8 & 15; typ <= 1 && insn>>6&3 == 2 {
			// VLD4, VST4 of 32-bit lanes: four registers (every one, or
			// every other), their lanes interleaved in memory
			inc := typ + 1
			if d+3*inc > 31 || rn == 15 {
				return false
			}
			j.load(0, rn, pc)
			j.b(0x89, 0xC2) // mov edx, eax
			j.b(0x81, 0xC2) // add edx, 24
			j.d32(24)
			j.jcc(0x82, -1-k)
			j.b(0x39, 0xFA) // cmp edx, edi
			j.jcc(0x87, -1-k)
			j.guardCheck(k)
			for e := uint32(0); e < 2; e++ {
				for r := uint32(0); r < 4; r++ {
					if insn&(1<<21) != 0 {
						j.b(0x8B, 0x94, 0x06) // mov edx, [rsi+rax+..]
						j.d32(4 * (4*e + r))
						j.b(0x89, 0x93)
						j.m(j.fo(true, d+r*inc) + 4*e)
					} else {
						j.b(0x8B, 0x93)
						j.m(j.fo(true, d+r*inc) + 4*e)
						j.b(0x89, 0x94, 0x06)
						j.d32(4 * (4*e + r))
					}
				}
			}
			switch rm {
			case 15:
			case 13:
				j.b(0x05)
				j.d32(32)
				j.store(0, rn)
			default:
				j.b(0x03, 0x83)
				j.m(rOff(rm))
				j.store(0, rn)
			}
			return true
		}
		regs := map[uint32]uint32{7: 1, 10: 2, 6: 3, 2: 4}[insn>>8&15]
		if regs == 0 || d+regs > 32 || rn == 15 {
			return false
		}
		load := insn&(1<<21) != 0
		j.load(0, rn, pc)
		j.b(0x89, 0xC2) // mov edx, eax
		j.b(0x81, 0xC2) // add edx, the bytes - 8
		j.d32(8*regs - 8)
		j.jcc(0x82, -1-k)
		j.b(0x39, 0xFA) // cmp edx, edi
		j.jcc(0x87, -1-k)
		j.guardCheck(k)
		// (a Q register in one 16-byte move where the registers pair up
		// as one: what reads it whole next would wait for two 8-byte
		// stores to land before it could)
		for i := uint32(0); i < regs; {
			pair := (d+i)&1 == 0 && i+1 < regs
			if load {
				if pair {
					j.b(0x0F, 0x10, 0x84, 0x06) // movups xmm0, [rsi+rax+..]
				} else {
					j.b(0xF3, 0x0F, 0x7E, 0x84, 0x06) // movq
				}
				j.d32(8 * i)
				j.qStore(0, pair, d+i)
			} else {
				j.qLoad(0, pair, d+i)
				if pair {
					j.b(0x0F, 0x11, 0x84, 0x06)
				} else {
					j.b(0x66, 0x0F, 0xD6, 0x84, 0x06)
				}
				j.d32(8 * i)
			}
			i++
			if pair {
				i++
			}
		}
		switch rm {
		case 15:
		case 13:
			j.b(0x05)
			j.d32(8 * regs)
			j.store(0, rn)
		default:
			j.b(0x03, 0x83) // add eax, [rm]
			j.m(rOff(rm))
			j.store(0, rn)
		}
		return true
	}
	if insn&0xfe000000 != 0xf2000000 {
		return false
	}
	u := insn&(1<<24) != 0
	size := insn >> 20 & 3
	opc := insn >> 8 & 15
	bb := insn&0x10 != 0
	if insn&(1<<23) == 0 {
		// ---- three registers of the same length ----
		if q && (d|n|m)&1 != 0 {
			return false
		}
		switch {
		case opc == 13 && (!u || bb && size&2 == 0): // VADD, VSUB, VMLA, VMLS, VMUL .F32
			sub := size&2 != 0
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			switch {
			case u || bb:
				j.b(0x0F, 0x59, 0xC1) // mulps xmm0, xmm1
				if !u {
					j.qLoad(1, q, d)
					if sub {
						j.b(0x0F, 0x5C, 0xC8) // subps xmm1, xmm0
					} else {
						j.b(0x0F, 0x58, 0xC8) // addps xmm1, xmm0
					}
					j.b(0x0F, 0x28, 0xC1) // movaps xmm0, xmm1
				}
			case sub:
				j.b(0x0F, 0x5C, 0xC1)
			default:
				j.b(0x0F, 0x58, 0xC1)
			}
			j.flushDenormals()
			j.qStore(0, q, d)
			return true
		case opc == 15 && u && !bb && size&1 == 0 && !q: // VPMAX, VPMIN .F32
			j.qLoad(0, false, n)
			j.qLoad(1, false, m)
			j.b(0x66, 0x0F, 0x14, 0xC1) // unpcklpd xmm0, xmm1: n0 n1 m0 m1
			j.b(0x0F, 0x28, 0xC8)       // movaps xmm1, xmm0
			j.b(0x0F, 0xC6, 0xC0, 0x88) // shufps xmm0, xmm0: n0 m0
			j.b(0x0F, 0xC6, 0xC9, 0xDD) // shufps xmm1, xmm1: n1 m1
			if size == 0 {
				j.b(0x0F, 0x5F, 0xC1) // maxps xmm0, xmm1
			} else {
				j.b(0x0F, 0x5D, 0xC1) // minps xmm0, xmm1
			}
			j.flushDenormals()
			j.qStore(0, false, d)
			return true
		case opc == 0 && !bb && u && size < 2: // VHADD .U8 .U16: (n+m)>>1, rounded down
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.b(0x0F, 0x28, 0xD0)                           // movaps xmm2, xmm0
			j.b(0x66, 0x0F, 0xEF, 0xD1)                     // pxor xmm2, xmm1: where the sum is odd...
			j.b(0x66, 0x0F, []byte{0xE0, 0xE3}[size], 0xC1) // pavgb/pavgw xmm0, xmm1: rounded up
			j.b(0x66, 0x0F, 0x76, 0xDB)                     // pcmpeqd xmm3, xmm3
			if size == 0 {
				j.b(0x66, 0x0F, 0x71, 0xD3, 15) // psrlw xmm3, 15: 1 in each word
				j.b(0x66, 0x0F, 0x67, 0xDB)     // packuswb xmm3, xmm3: 1 in each byte
			} else {
				j.b(0x66, 0x0F, 0x71, 0xD3, 15) // psrlw xmm3, 15
			}
			j.b(0x66, 0x0F, 0xDB, 0xD3)                     // pand xmm2, xmm3: ...one less
			j.b(0x66, 0x0F, []byte{0xF8, 0xF9}[size], 0xC2) // psubb/psubw xmm0, xmm2
			j.qStore(0, q, d)
			return true
		case opc == 7 && !bb && u && size < 2: // VABD .U8 .U16: |n-m|
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.b(0x0F, 0x28, 0xD0)                           // movaps xmm2, xmm0
			j.b(0x66, 0x0F, []byte{0xD8, 0xD9}[size], 0xC1) // psubus xmm0, xmm1: n-m, or 0
			j.b(0x66, 0x0F, []byte{0xD8, 0xD9}[size], 0xCA) // psubus xmm1, xmm2: m-n, or 0
			j.b(0x66, 0x0F, 0xEB, 0xC1)                     // por xmm0, xmm1
			j.qStore(0, q, d)
			return true
		case opc == 3 && u && size < 2: // VCGT, VCGE .U8 .U16: all ones where so
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.b(0x66, 0x0F, 0xEF, 0xD2) // pxor xmm2, xmm2
			if bb {                     // n >= m: m-n saturates to 0
				j.b(0x66, 0x0F, []byte{0xD8, 0xD9}[size], 0xC8) // psubus xmm1, xmm0
				j.b(0x66, 0x0F, 0x74+byte(size), 0xCA)          // pcmpeq xmm1, xmm2
				j.qStore(1, q, d)
				return true
			}
			// n > m: n-m does not
			j.b(0x66, 0x0F, []byte{0xD8, 0xD9}[size], 0xC1) // psubus xmm0, xmm1
			j.b(0x66, 0x0F, 0x74+byte(size), 0xC2)          // pcmpeq xmm0, xmm2: where n <= m
			j.b(0x66, 0x0F, 0x76, 0xC9)                     // pcmpeqd xmm1, xmm1
			j.b(0x66, 0x0F, 0xEF, 0xC1)                     // pxor xmm0, xmm1
			j.qStore(0, q, d)
			return true
		case opc == 8 && bb && !u && size != 3: // VTST: all ones where n and m share a bit
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.b(0x66, 0x0F, 0xDB, 0xC1)            // pand xmm0, xmm1
			j.b(0x66, 0x0F, 0xEF, 0xC9)            // pxor xmm1, xmm1
			j.b(0x66, 0x0F, 0x74+byte(size), 0xC1) // pcmpeq xmm0, xmm1: ones where none
			j.b(0x66, 0x0F, 0x76, 0xC9)            // pcmpeqd xmm1, xmm1
			j.b(0x66, 0x0F, 0xEF, 0xC1)            // pxor xmm0, xmm1
			j.qStore(0, q, d)
			return true
		case opc == 9 && !bb && (size == 1 || size == 2): // VMLA, VMLS of integers
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.mulInts(size)
			j.qLoad(1, q, d)
			if u {
				j.b(0x66, 0x0F, 0xF8+byte(size), 0xC8) // psub xmm1, xmm0
			} else {
				j.b(0x66, 0x0F, 0xFC+byte(size), 0xC8) // padd xmm1, xmm0
			}
			j.qStore(1, q, d)
			return true
		case opc == 13 && u && !bb && size&2 == 0 && !q: // VPADD .F32
			j.qLoad(0, false, n)
			j.qLoad(1, false, m)
			j.b(0x66, 0x0F, 0x14, 0xC1) // unpcklpd xmm0, xmm1: n0 n1 m0 m1
			j.b(0x0F, 0x28, 0xC8)       // movaps xmm1, xmm0
			j.b(0x0F, 0xC6, 0xC0, 0x88) // shufps xmm0, xmm0: n0 m0
			j.b(0x0F, 0xC6, 0xC9, 0xDD) // shufps xmm1, xmm1: n1 m1
			j.b(0x0F, 0x58, 0xC1)       // addps xmm0, xmm1
			j.flushDenormals()
			j.qStore(0, false, d)
			return true
		case opc == 13 && u && !bb && size&2 != 0: // VABD .F32
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.b(0x0F, 0x5C, 0xC1) // subps xmm0, xmm1
			j.b(0x48, 0xB8)
			j.buf = binary.LittleEndian.AppendUint64(j.buf, uint64(uintptr(unsafe.Pointer(&j.mem[0]))))
			j.b(0x0F, 0x54, 0x40, 80) // andps xmm0, [rax+80]
			j.flushDenormals()
			j.qStore(0, q, d)
			return true
		case opc == 10 && size == 2 && !q: // VPMAX, VPMIN of two and two 32-bit integers
			cc := byte(0x4C) // cmovl: the greater (signed)
			switch {
			case bb && u:
				cc = 0x47 // cmova: the lesser, unsigned
			case bb:
				cc = 0x4F // cmovg
			case u:
				cc = 0x42 // cmovb
			}
			j.b(0x8B, 0x83) // mov eax, [n]
			j.m(j.fo(true, n))
			j.b(0x8B, 0x93) // mov edx, [n's second]
			j.m(j.fo(true, n) + 4)
			j.b(0x39, 0xD0)     // cmp eax, edx
			j.b(0x0F, cc, 0xC2) // cmov eax, edx
			j.b(0x8B, 0x8B)     // mov ecx, [m]
			j.m(j.fo(true, m))
			j.b(0x8B, 0x93)
			j.m(j.fo(true, m) + 4)
			j.b(0x39, 0xD1)     // cmp ecx, edx
			j.b(0x0F, cc, 0xCA) // cmov ecx, edx
			j.b(0x89, 0x83)
			j.m(j.fo(true, d))
			j.b(0x89, 0x8B)
			j.m(j.fo(true, d) + 4)
			return true
		case opc == 6 && !u && size == 2: // VMAX, VMIN of signed 32-bit integers
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.b(0x0F, 0x28, 0xD0)       // movaps xmm2, xmm0
			j.b(0x66, 0x0F, 0x66, 0xD1) // pcmpgtd xmm2, xmm1: ones where n is the greater
			if bb {                     // VMIN: m there, n elsewhere
				j.b(0x66, 0x0F, 0xDB, 0xCA) // pand xmm1, xmm2
				j.b(0x66, 0x0F, 0xDF, 0xD0) // pandn xmm2, xmm0
			} else {
				j.b(0x66, 0x0F, 0xDB, 0xC2) // pand xmm0, xmm2
				j.b(0x66, 0x0F, 0xDF, 0xD1) // pandn xmm2, xmm1
				j.b(0x0F, 0x28, 0xC8)       // movaps xmm1, xmm0
			}
			j.b(0x0F, 0x28, 0xC1)       // movaps xmm0, xmm1
			j.b(0x66, 0x0F, 0xEB, 0xC2) // por xmm0, xmm2
			j.qStore(0, q, d)
			return true
		case opc == 8 && !bb: // VADD, VSUB of integers
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			op := []byte{0xFC, 0xFD, 0xFE, 0xD4}[size]
			if u {
				op = 0xF8 + byte(size)
			}
			j.b(0x66, 0x0F, op, 0xC1)
			j.qStore(0, q, d)
			return true
		case opc == 8 && bb && u && size != 3: // VCEQ of integers
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.b(0x66, 0x0F, 0x74+byte(size), 0xC1) // pcmpeq
			j.qStore(0, q, d)
			return true
		case opc == 3 && !bb && !u && size != 3: // VCGT of signed integers
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.b(0x66, 0x0F, 0x64+byte(size), 0xC1) // pcmpgt
			j.qStore(0, q, d)
			return true
		case opc == 9 && bb && !u && (size == 1 || size == 2): // VMUL of integers
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.mulInts(size)
			j.qStore(0, q, d)
			return true
		case opc == 1 && bb && u && size != 0: // VBSL, VBIT, VBIF
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.qLoad(2, q, d)
			switch size {
			case 1: // d = m ^ (m^n)&d
				j.b(0x0F, 0x57, 0xC1) // xorps xmm0, xmm1
				j.b(0x0F, 0x54, 0xC2) // andps xmm0, xmm2
				j.b(0x0F, 0x57, 0xC1)
			case 2: // d = d ^ (d^n)&m
				j.b(0x0F, 0x57, 0xC2) // xorps xmm0, xmm2
				j.b(0x0F, 0x54, 0xC1) // andps xmm0, xmm1
				j.b(0x0F, 0x57, 0xC2)
			case 3: // d = d ^ (d^n)&^m
				j.b(0x0F, 0x57, 0xC2)
				j.b(0x0F, 0x55, 0xC8) // andnps xmm1, xmm0
				j.b(0x0F, 0x57, 0xCA) // xorps xmm1, xmm2
				j.b(0x0F, 0x28, 0xC1)
			}
			j.qStore(0, q, d)
			return true
		case opc == 14 && !bb && (size == 0 || u && size == 2): // VCEQ, VCGE, VCGT .F32
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			switch {
			case !u:
				j.b(0x0F, 0xC2, 0xC1, 0) // cmpeqps xmm0, xmm1
			case size == 0:
				j.b(0x0F, 0xC2, 0xC8, 2) // cmpleps xmm1, xmm0
				j.b(0x0F, 0x28, 0xC1)
			default:
				j.b(0x0F, 0xC2, 0xC8, 1) // cmpltps xmm1, xmm0
				j.b(0x0F, 0x28, 0xC1)
			}
			j.qStore(0, q, d)
			return true
		case opc == 15 && !bb && !u && size&1 == 0: // VMAX, VMIN .F32
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			if size == 0 {
				j.b(0x0F, 0x5F, 0xC1) // maxps xmm0, xmm1: n if n > m, else m
			} else {
				j.b(0x0F, 0x5D, 0xC8) // minps xmm1, xmm0: m if m < n, else n
				j.b(0x0F, 0x28, 0xC1)
			}
			j.flushDenormals()
			j.qStore(0, q, d)
			return true
		case opc == 15 && bb && !u && size&1 == 0: // VRECPS, VRSQRTS
			j.qLoad(0, q, n)
			j.qLoad(1, q, m)
			j.b(0x0F, 0x59, 0xC1) // mulps xmm0, xmm1
			j.b(0x48, 0xB8)       // mov rax, the constants
			j.buf = binary.LittleEndian.AppendUint64(j.buf, uint64(uintptr(unsafe.Pointer(&j.mem[0]))))
			if size == 0 {
				j.b(0x0F, 0x28, 0x48, 32) // movaps xmm1, [rax+32]: 2
				j.b(0x0F, 0x5C, 0xC8)     // subps xmm1, xmm0
			} else {
				j.b(0x0F, 0x28, 0x48, 48) // 3
				j.b(0x0F, 0x5C, 0xC8)
				j.b(0x0F, 0x59, 0x48, 64) // mulps xmm1, [rax+64]: a half
			}
			j.b(0x0F, 0x28, 0xC1)
			j.flushDenormals()
			j.qStore(0, q, d)
			return true
		case opc == 1 && bb && (!u || size == 0): // VAND, VBIC, VORR, VORN, VEOR
			j.qLoad(0, q, n)
			if m == n && !u && size == 2 { // VMOV, written as VORR of a register with itself
				j.qStore(0, q, d)
				return true
			}
			j.qLoad(1, q, m)
			switch {
			case u:
				j.b(0x0F, 0x57, 0xC1) // xorps xmm0, xmm1
			case size == 0:
				j.b(0x0F, 0x54, 0xC1) // andps
			case size == 1:
				j.b(0x0F, 0x55, 0xC8) // andnps xmm1, xmm0: n and not m
				j.b(0x0F, 0x28, 0xC1)
			case size == 2:
				j.b(0x0F, 0x56, 0xC1) // orps
			default:
				j.b(0x66, 0x0F, 0x76, 0xD2) // pcmpeqd xmm2, xmm2
				j.b(0x66, 0x0F, 0xEF, 0xCA) // pxor xmm1, xmm2: not m
				j.b(0x0F, 0x56, 0xC1)
			}
			j.qStore(0, q, d)
			return true
		}
		return false
	}
	if op := insn >> 8 & 15; insn&0x10 != 0 && (insn>>19&7 != 0 || insn&0x80 != 0) && (op == 0 || op == 1 || op == 5 && !u) {
		// ---- two registers and a shift: VSHR, VSRA, VSHL by a number ----
		imm6 := insn >> 16 & 63
		esize := uint32(64)
		switch {
		case insn&0x80 != 0:
		case imm6 >= 32:
			esize = 32
		case imm6 >= 16:
			esize = 16
		case imm6 >= 8:
			esize = 8 // bytes: shifted as halfwords, then masked
		default:
			return false
		}
		if esize == 8 {
			if q && (d|m)&1 != 0 || op != 5 && !u {
				return false // (no arithmetic shift of bytes)
			}
			var sh, mask uint32
			var reg byte
			if op == 5 {
				sh, reg = imm6-8, 6 // psllw
				mask = 0xff << sh & 0xff
			} else {
				sh, reg = 16-imm6, 2 // psrlw
				mask = 0xff >> sh
			}
			j.qLoad(0, q, m)
			j.b(0x66, 0x0F, 0x71, 0xC0|reg<<3, byte(sh))
			j.b(0xB8)
			j.d32(mask * 0x01010101)
			j.b(0x66, 0x0F, 0x6E, 0xD8)    // movd xmm3, eax
			j.b(0x66, 0x0F, 0x70, 0xDB, 0) // pshufd xmm3, xmm3, 0
			j.b(0x66, 0x0F, 0xDB, 0xC3)    // pand xmm0, xmm3
			if op == 1 {                   // and add to what is there
				j.qLoad(1, q, d)
				j.b(0x66, 0x0F, 0xFC, 0xC1) // paddb
			}
			j.qStore(0, q, d)
			return true
		}
		if q && (d|m)&1 != 0 {
			return false
		}
		var sh uint32
		var reg byte
		if op == 5 {
			sh, reg = imm6-esize%64, 6 // psll
		} else {
			sh, reg = 2*esize-imm6, 2 // psrl
			if esize == 64 {
				sh = 64 - imm6
			}
			if !u {
				if esize == 64 {
					return false // (no 64-bit arithmetic shift in SSE2)
				}
				reg = 4 // psra
			}
		}
		fam := map[uint32]byte{16: 0x71, 32: 0x72, 64: 0x73}[esize]
		j.qLoad(0, q, m)
		j.b(0x66, 0x0F, fam, 0xC0|reg<<3, byte(sh))
		if op == 1 { // and add to what is there
			j.qLoad(1, q, d)
			j.b(0x66, 0x0F, map[uint32]byte{16: 0xFD, 32: 0xFE, 64: 0xD4}[esize], 0xC1)
		}
		j.qStore(0, q, d)
		return true
	}
	switch {
	case insn&0xffb00810 == 0xf3b00000:
		return j.neonMisc(insn)
	case insn&0xfe800c50 == 0xf2800000 && size != 3: // VADDL, VADDW, VSUBL, VSUBW
		opc := insn >> 8 & 3
		if d&1 != 0 || opc&1 != 0 && n&1 != 0 {
			return false
		}
		// widen puts xmm r's low lanes in lanes twice as wide (xmm2 spare)
		widen := func(r byte) {
			switch {
			case u:
				j.b(0x66, 0x0F, 0xEF, 0xD2)                 // pxor xmm2, xmm2
				j.b(0x66, 0x0F, 0x60+byte(size), 0xC2|r<<3) // punpckl.. r, xmm2
			case size == 0:
				j.b(0x66, 0x0F, 0x60, 0xC0|r<<3|r) // punpcklbw r, r
				j.b(0x66, 0x0F, 0x71, 0xE0|r, 8)   // psraw r, 8
			case size == 1:
				j.b(0x66, 0x0F, 0x61, 0xC0|r<<3|r) // punpcklwd r, r
				j.b(0x66, 0x0F, 0x72, 0xE0|r, 16)  // psrad r, 16
			default:
				j.b(0x0F, 0x28, 0xD0|r)          // movaps xmm2, r
				j.b(0x66, 0x0F, 0x72, 0xE2, 31)  // psrad xmm2, 31
				j.b(0x66, 0x0F, 0x62, 0xC2|r<<3) // punpckldq r, xmm2
			}
		}
		if opc&1 != 0 { // W: n is already wide
			j.qLoad(0, true, n)
		} else {
			j.qLoad(0, false, n)
			widen(0)
		}
		j.qLoad(1, false, m)
		widen(1)
		if opc < 2 {
			j.b(0x66, 0x0F, []byte{0xFD, 0xFE, 0xD4}[size], 0xC1) // padd
		} else {
			j.b(0x66, 0x0F, []byte{0xF9, 0xFA, 0xFB}[size], 0xC1) // psub
		}
		j.qStore(0, true, d)
		return true
	case insn&0xff800f50 == 0xf3800700 && size < 2: // VABDL .U8 .U16: |n-m| in lanes twice as wide
		if d&1 != 0 {
			return false
		}
		j.qLoad(0, false, n)
		j.qLoad(1, false, m)
		j.b(0x0F, 0x28, 0xD0)                           // movaps xmm2, xmm0
		j.b(0x66, 0x0F, []byte{0xD8, 0xD9}[size], 0xC1) // psubus xmm0, xmm1
		j.b(0x66, 0x0F, []byte{0xD8, 0xD9}[size], 0xCA) // psubus xmm1, xmm2
		j.b(0x66, 0x0F, 0xEB, 0xC1)                     // por xmm0, xmm1
		j.b(0x66, 0x0F, 0xEF, 0xD2)                     // pxor xmm2, xmm2
		j.b(0x66, 0x0F, 0x60+byte(size), 0xC2)          // punpckl..: wider lanes
		j.qStore(0, true, d)
		return true
	case insn&0xfe870fd0 == 0xf2800a10: // VMOVL
		var sz byte
		switch insn >> 19 & 7 {
		case 1:
			sz = 0
		case 2:
			sz = 1
		case 4:
			sz = 2
		default:
			return false
		}
		if d&1 != 0 || !u && sz == 2 {
			return false
		}
		j.qLoad(0, false, m)
		if u {
			j.b(0x66, 0x0F, 0xEF, 0xC9)    // pxor xmm1, xmm1
			j.b(0x66, 0x0F, 0x60+sz, 0xC1) // punpckl..
		} else {
			j.b(0x66, 0x0F, 0x60+sz, 0xC0) // each lane twice
			if sz == 0 {
				j.b(0x66, 0x0F, 0x71, 0xE0, 8) // psraw xmm0, 8
			} else {
				j.b(0x66, 0x0F, 0x72, 0xE0, 16) // psrad xmm0, 16
			}
		}
		j.qStore(0, true, d)
		return true
	case insn&0xffb00010 == 0xf2b00000: // VEXT: bytes from n, then from m
		imm := insn >> 8 & 15
		if q {
			if (d|n|m)&1 != 0 {
				return false
			}
			j.qLoad(0, true, n)
			j.qLoad(1, true, m)
			j.b(0x66, 0x0F, 0x73, 0xD8, byte(imm))    // psrldq xmm0
			j.b(0x66, 0x0F, 0x73, 0xF9, byte(16-imm)) // pslldq xmm1
			j.b(0x66, 0x0F, 0xEB, 0xC1)               // por xmm0, xmm1
			j.qStore(0, true, d)
			return true
		}
		if imm > 7 {
			return false
		}
		j.b(0x48, 0x8B, 0x83) // mov rax, [n]
		j.m(j.fo(true, n))
		if imm != 0 {
			j.b(0x48, 0x8B, 0x93) // mov rdx, [m]
			j.m(j.fo(true, m))
			j.b(0x48, 0x0F, 0xAC, 0xD0, byte(8*imm)) // shrd rax, rdx
		}
		j.b(0x48, 0x89, 0x83)
		j.m(j.fo(true, d))
		return true
	case insn&0xffb00f90 == 0xf3b00c00: // VDUP of one lane of Dm
		imm4 := insn >> 16 & 15
		if q && d&1 != 0 || imm4&7 == 0 {
			return false
		}
		switch {
		case imm4&1 != 0:
			j.b(0x0F, 0xB6, 0x83) // movzx eax, byte
			j.m(j.fo(true, m) + imm4>>1)
			j.b(0x69, 0xC0)
			j.d32(0x01010101)
		case imm4&2 != 0:
			j.b(0x0F, 0xB7, 0x83) // movzx eax, word
			j.m(j.fo(true, m) + 2*(imm4>>2))
			j.b(0x69, 0xC0)
			j.d32(0x10001)
		default:
			j.b(0x8B, 0x83)
			j.m(j.fo(true, m) + 4*(imm4>>3))
		}
		j.b(0x66, 0x0F, 0x6E, 0xC0)
		j.b(0x66, 0x0F, 0x70, 0xC0, 0x00)
		j.qStore(0, q, d)
		return true
	case insn&0xfeb80090 == 0xf2800010: // VMOV, VMVN, VORR, VBIC of a constant
		op, cmode := insn>>5&1, insn>>8&15
		v, ok := expandImm(op, cmode, insn>>24&1<<7|insn>>16&7<<4|insn&15)
		if !ok || q && d&1 != 0 {
			return false
		}
		how := byte(0x89) // mov [d], rax
		switch {
		case op == 0 && (cmode&9 == 1 || cmode&13 == 9):
			how = 0x09 // or
		case op == 1 && (cmode&9 == 1 || cmode&13 == 9):
			v, how = ^v, 0x21 // and
		case op == 1 && cmode != 14:
			v = ^v
		}
		j.b(0x48, 0xB8)
		j.buf = binary.LittleEndian.AppendUint64(j.buf, v)
		j.b(0x66, 0x48, 0x0F, 0x6E, 0xC0) // movq xmm0, rax
		if q {
			j.b(0x66, 0x0F, 0x6C, 0xC0) // punpcklqdq xmm0, xmm0
		}
		switch how {
		case 0x09:
			j.qLoad(1, q, d)
			j.b(0x0F, 0x56, 0xC1) // orps xmm0, xmm1
		case 0x21:
			j.qLoad(1, q, d)
			j.b(0x0F, 0x54, 0xC1) // andps
		}
		j.qStore(0, q, d)
		return true
	}
	// ---- by a scalar: VMUL, VMLA, VMLS .F32 ----
	if size == 2 && insn&0x50 == 0x40 && (opc == 1 || opc == 5 || opc == 9) {
		qq := u // the Q bit of these forms
		dm, idx := insn&15, insn>>5&1
		if qq && (d|n)&1 != 0 {
			return false
		}
		if s := j.xFind(dm); s >= 0 {
			lane := idx
			if j.xq[s].d != dm {
				lane += 2
			}
			j.b(0x66, 0x41, 0x0F, 0x70, 0xC8|byte(s), byte(lane*0x55)) // pshufd xmm1, the copy: the scalar, four times
		} else {
			j.b(0xF3, 0x0F, 0x10, 0x8B) // movss xmm1, the scalar
			j.m(fpOff(true, dm) + 4*idx)
			j.b(0x0F, 0xC6, 0xC9, 0x00) // shufps xmm1, xmm1, 0
		}
		j.qLoad(0, qq, n)
		j.b(0x0F, 0x59, 0xC1) // mulps xmm0, xmm1
		if opc != 9 {
			j.qLoad(1, qq, d)
			if opc == 5 {
				j.b(0x0F, 0x5C, 0xC8)
			} else {
				j.b(0x0F, 0x58, 0xC8)
			}
			j.b(0x0F, 0x28, 0xC1)
		}
		j.flushDenormals()
		j.qStore(0, qq, d)
		return true
	}
	return false
}

// jitForget drops every translation, if the CPU translates.
func (c *CPU) jitForget() {
	if c.jit != nil {
		c.jit.forgetAll()
	}
}

// jitPatience is how many more times the interpreter runs a block's start
// while the helper translates it, before it is translated in place.
const jitPatience = 64

// jitBG translates blocks on another goroutine (another of the PC's
// processors), so that a game's first run of new code (a level loading)
// does not wait for it: the interpreter runs the code meanwhile. Only the
// translating is done there, into the helper's own buffers; placing the
// result in the arena, the block table and the links stays with the
// processor's own goroutine (bgTake), which drops a result if the code
// was written since it was asked for.
type jitBG struct {
	w      *jit // the helper's translator (its buffers; the arena's constants)
	mu     sync.Mutex
	jobs   []jitJob
	done   []*jitResult
	ready  atomic.Bool // done has something
	asked  map[uint32]bool
	alive  bool // the goroutine is running (under mu)
	wake   chan struct{}
	ttook  time.Duration // spent translating there (under mu)
	tcount int
}

type jitJob struct {
	pc     uint32
	shared bool
	submit uint64
}

// JITBackground has this CPU's blocks translated on another goroutine
// (see jitBG). Off by default; not with the checker.
func (c *CPU) JITBackground(on bool) {
	j := c.jit
	if j == nil {
		return
	}
	if !on {
		j.bg = nil
		return
	}
	if j.bg == nil {
		j.bg = &jitBG{w: &jit{mem: j.mem, lim: j.lim}, asked: map[uint32]bool{}, wake: make(chan struct{}, 1)}
	}
}

// JITBackgroundOn says whether JITBackground is on.
func (c *CPU) JITBackgroundOn() bool { return c.jit != nil && c.jit.bg != nil }

// JITBackgroundWork is how many blocks the helper translated and how long
// that took.
func (c *CPU) JITBackgroundWork() (int, time.Duration) {
	if c.jit == nil || c.jit.bg == nil {
		return 0, 0
	}
	b := c.jit.bg
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.tcount, b.ttook
}

func (j *jit) bgAsk(c *CPU, pc uint32) {
	b := j.bg
	if b.asked[pc] {
		return
	}
	b.asked[pc] = true
	b.mu.Lock()
	b.jobs = append(b.jobs, jitJob{pc, c.sharedMem, j.writes})
	start := !b.alive
	b.alive = true
	b.mu.Unlock()
	if start {
		go b.loop(c.Ram)
	} else {
		select {
		case b.wake <- struct{}{}:
		default:
		}
	}
}

// loop is the helper goroutine: it translates what is asked, and ends
// after a while with nothing to do.
func (b *jitBG) loop(ram []byte) {
	for {
		b.mu.Lock()
		if len(b.jobs) == 0 {
			b.mu.Unlock()
			select {
			case <-b.wake:
				continue
			case <-time.After(2 * time.Second):
			}
			b.mu.Lock()
			if len(b.jobs) == 0 {
				b.alive = false
				b.mu.Unlock()
				return
			}
		}
		job := b.jobs[0]
		b.jobs = b.jobs[1:]
		b.mu.Unlock()
		t0 := time.Now()
		r := b.w.genAny(ram, job.pc, job.shared)
		d := time.Since(t0)
		if r == nil {
			r = &jitResult{pc: job.pc, n: -1}
		}
		r.submit = job.submit
		b.mu.Lock()
		b.done = append(b.done, r)
		b.ttook += d
		b.tcount++
		b.ready.Store(true)
		b.mu.Unlock()
	}
}

// bgTake places what the helper has translated; it reports whether it
// placed anything (a link the caller was about to make may be gone).
func (j *jit) bgTake() bool {
	b := j.bg
	b.mu.Lock()
	done := b.done
	b.done = nil
	b.ready.Store(false)
	b.mu.Unlock()
	placed := false
	for _, r := range done {
		delete(b.asked, r.pc)
		if r.n < 0 || j.stale(r) {
			continue
		}
		if e := j.peek(r.pc); e == nil || e.code != 0 {
			continue // forgotten meanwhile, or translated here already
		}
		code, n := j.install(r)
		placed = true
		e := j.peek(r.pc)
		if e == nil {
			j.find(r.pc)
			e = j.peek(r.pc)
		}
		if e != nil {
			e.tag, e.code, e.n = r.pc+1, code, uint16(n)
		}
	}
	return placed
}

// stale: code the result was translated from may have been written since.
func (j *jit) stale(r *jitResult) bool {
	if j.allGen > r.submit {
		return true
	}
	if j.pageGen[r.pc>>12] > r.submit {
		return true
	}
	for _, p := range r.inlined {
		if j.pageGen[p] > r.submit {
			return true
		}
	}
	return false
}
