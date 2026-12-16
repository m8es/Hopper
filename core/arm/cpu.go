// Package arm implements an ARMv7-A (Cortex-A8 class) interpreter with MMU,
// Thumb-2 and VFPv3. It is written to boot unmodified Linux kernels.
package arm

import (
	"encoding/binary"
	"fmt"
	"sync"
	"sync/atomic"
)

const (
	ModeUSR = 0x10
	ModeFIQ = 0x11
	ModeIRQ = 0x12
	ModeSVC = 0x13
	ModeMON = 0x16
	ModeABT = 0x17
	ModeUND = 0x1b
	ModeSYS = 0x1f
)

// Bus is the physical address space outside of main RAM (MMIO).
type Bus interface {
	Read(addr uint32, size int) uint32
	Write(addr uint32, size int, val uint32)
}

const tlbSize = 256

type tlbEnt struct {
	tag uint32 // (vaddr>>12)+1, 0 = invalid
	off uint32 // offset into ram of page start (if ram) else phys page addr
	ram bool
}

type CPU struct {
	R [16]uint32
	// CPSR split
	N, Z, C, V, Q bool
	// V5 selects ARMv5 behaviour (ARM926): page tables read the ARMv5 way
	// (four access-permission fields per small page, no execute-never or
	// APX bits) and misaligned word loads rotate the aligned word. It sits in
	// what was padding and is left out of save states, so the LeapPad2's
	// state layout is unchanged.
	V5 bool
	// V6 marks an ARMv6 core (ARM1176): when software clears SCTLR.XP its
	// page tables are read the ARMv5 way too. Like V5 it sits in padding
	// and is left out of save states.
	V6 bool
	// BE makes a big-endian core (the Beena's ARM7) with word-invariant
	// memory: RAM holds each aligned word as a little-endian number, so word
	// accesses are unchanged and a byte is at its address XOR 3, a halfword
	// at its address XOR 2. It sits in padding and is left out of save
	// states.
	BE      bool
	GE      uint32 // 4 bits
	IT      uint32 // 8 bits ITSTATE
	T       bool
	J       bool
	E       bool
	A, I, F bool
	Mode    uint32

	bankR8  [2][5]uint32 // 0: non-fiq r8-r12, 1: fiq r8-r12
	bankSP  [7]uint32
	bankLR  [7]uint32
	spsr    [7]uint32
	branch  bool
	Halted  bool // WFI
	IRQLine bool
	FIQLine bool

	// memory
	Ram      []byte
	RamBase  uint32
	RamAlias uint32 // if non-zero, RAM is also visible at RamBase+RamAlias
	Bus      Bus
	tlbR     [2][tlbSize]tlbEnt
	tlbW     [2][tlbSize]tlbEnt
	tlbX     [2][tlbSize]tlbEnt
	priv     int
	xTag     uint32 // current code page tag (va>>12), 0xffffffff = none
	xOff     uint32 // ram offset of that page

	// cp15
	MIDR                         uint32
	SCTLR, ACTLR, CPACR          uint32
	TTBR0, TTBR1, TTBCR, DACR    uint32
	DFSR, IFSR, DFAR, IFAR       uint32
	CONTEXTIDR                   uint32
	TPIDRURW, TPIDRURO, TPIDRPRW uint32
	VBAR, CSSELR, FCSE           uint32
	mmuOn                        bool

	// exclusive monitor
	exclValid bool
	exclAddr  uint32

	// VFP
	D     [32]uint64
	FPSCR uint32
	FPEXC uint32

	Insns uint64

	Trace   func(c *CPU, pc uint32, insn uint32, thumb bool)
	OnUndef func(c *CPU, pc uint32, insn uint32) bool // return true if handled
	Log     func(format string, a ...interface{})
	itAdv   bool

	// what save states don't hold comes last and in one piece, so that
	// the consoles' saved layouts stay what they were (their state.go
	// files name "CPU.cpuExtra" as transient)
	cpuExtra
}

// cpuExtra is the measuring and translating side of a CPU: nothing of it
// belongs in a save state.
type cpuExtra struct {
	// UncondHist, when set (measuring), counts the unconditional-space
	// instructions run (NEON mostly), by pattern
	UncondHist map[uint32]int
	// InterpHist, when set (measuring), counts by pattern every instruction
	// the fast interpreter runs: with the translator on, what it didn't take.
	InterpHist map[uint32]int
	// NoneHist, when set (measuring), counts the instructions the
	// translator was asked to begin a block with and couldn't take.
	NoneHist  map[uint32]int
	jit       *jit       // the translator, when on (jit_amd64.go)
	svcFn     SVCHook    // the SVC hook (SetSVCHook)
	jitSVC    uint32     // the number of the SVC translated code left by
	exclVal   uint64     // what the last load-exclusive read (its whole word for a byte or halfword)
	sharedMem bool       // another CPU runs on this RAM at once (SetSharedMemory)
	invMu     sync.Mutex // JITInvalidateLater's queue
	invQ      [][2]uint32
	invAny    atomic.Bool
	journal   []journalEnt // stores noted while journalOn (the translator's checker)
	journalOn bool
	jitTries  int // instructions the interpreter still takes singly (fast.go)
	// nullGuard: with no MMU, a load or store below this address is a
	// fault handed to onNull (SetNullGuard)
	nullGuard uint32
	onNull    func(c *CPU, pc, addr uint32, write bool) bool
	// jitCode: with the translator on an MMU console, 1 for each RAM page
	// that blocks were translated from (see jit_mmu_amd64.go)
	jitCode []byte
}

func New(ram []byte, ramBase uint32, bus Bus) *CPU {
	c := &CPU{Ram: ram, RamBase: ramBase, Bus: bus}
	c.MIDR = 0x413FC082 // Cortex-A8 r3p2
	c.Log = func(string, ...interface{}) {}
	c.Reset()
	return c
}

func (c *CPU) Reset() {
	c.Mode = ModeSVC
	c.A, c.I, c.F = true, true, true
	c.T = false
	c.IT = 0
	c.SCTLR = 0x00C50078
	c.mmuOn = false
	c.priv = 1
	c.R[15] = 0
	c.FlushTLB()
}

func modeIdx(m uint32) int {
	switch m {
	case ModeUSR, ModeSYS:
		return 0
	case ModeFIQ:
		return 1
	case ModeIRQ:
		return 2
	case ModeSVC:
		return 3
	case ModeABT:
		return 4
	case ModeUND:
		return 5
	case ModeMON:
		return 6
	}
	return 0
}

func (c *CPU) switchMode(nm uint32) {
	np := 1
	if nm == ModeUSR {
		np = 0
	}
	if np != c.priv {
		c.priv = np
		c.xTag = 0xffffffff
	}
	if nm == c.Mode {
		return
	}
	om := c.Mode
	oi, ni := modeIdx(om), modeIdx(nm)
	if (om == ModeFIQ) != (nm == ModeFIQ) {
		ob, nb := 0, 0
		if om == ModeFIQ {
			ob = 1
		}
		if nm == ModeFIQ {
			nb = 1
		}
		copy(c.bankR8[ob][:], c.R[8:13])
		copy(c.R[8:13], c.bankR8[nb][:])
	}
	c.bankSP[oi], c.bankLR[oi] = c.R[13], c.R[14]
	c.R[13], c.R[14] = c.bankSP[ni], c.bankLR[ni]
	c.Mode = nm
}

func b2u(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

func (c *CPU) CPSR() uint32 {
	return b2u(c.N)<<31 | b2u(c.Z)<<30 | b2u(c.C)<<29 | b2u(c.V)<<28 | b2u(c.Q)<<27 |
		(c.IT&3)<<25 | b2u(c.J)<<24 | c.GE<<16 | (c.IT>>2)<<10 | b2u(c.E)<<9 |
		b2u(c.A)<<8 | b2u(c.I)<<7 | b2u(c.F)<<6 | b2u(c.T)<<5 | c.Mode
}

// SetCPSR writes fields selected by mask (full 32-bit bit mask).
func (c *CPU) SetCPSR(v, mask uint32) {
	if mask&0xf8000000 != 0 {
		if mask&(1<<31) != 0 {
			c.N = v>>31&1 != 0
		}
		if mask&(1<<30) != 0 {
			c.Z = v>>30&1 != 0
		}
		if mask&(1<<29) != 0 {
			c.C = v>>29&1 != 0
		}
		if mask&(1<<28) != 0 {
			c.V = v>>28&1 != 0
		}
		if mask&(1<<27) != 0 {
			c.Q = v>>27&1 != 0
		}
	}
	if mask&0x06000000 != 0 {
		c.IT = c.IT&^3 | (v>>25)&3
	}
	if mask&0x0000fc00 != 0 {
		c.IT = c.IT&3 | ((v>>10)&0x3f)<<2
	}
	if mask&(1<<24) != 0 {
		c.J = v>>24&1 != 0
	}
	if mask&0x000f0000 != 0 {
		c.GE = (v >> 16) & 0xf
	}
	if mask&(1<<9) != 0 {
		c.E = v>>9&1 != 0
	}
	if mask&(1<<8) != 0 {
		c.A = v>>8&1 != 0
	}
	if mask&(1<<7) != 0 {
		c.I = v>>7&1 != 0
	}
	if mask&(1<<6) != 0 {
		c.F = v>>6&1 != 0
	}
	if mask&(1<<5) != 0 {
		c.T = v>>5&1 != 0
	}
	if mask&0x1f != 0 {
		c.switchMode(v & 0x1f)
	}
}

func (c *CPU) SPSR() uint32     { return c.spsr[modeIdx(c.Mode)] }
func (c *CPU) setSPSR(v uint32) { c.spsr[modeIdx(c.Mode)] = v }

// UserReg accessors for banked user registers (LDM/STM ^).
func (c *CPU) userReg(n int) uint32 {
	if n < 8 || n == 15 {
		return c.R[n]
	}
	if n < 13 {
		if c.Mode == ModeFIQ {
			return c.bankR8[0][n-8]
		}
		return c.R[n]
	}
	if modeIdx(c.Mode) == 0 {
		return c.R[n]
	}
	if n == 13 {
		return c.bankSP[0]
	}
	return c.bankLR[0]
}
func (c *CPU) setUserReg(n int, v uint32) {
	if n < 8 || n == 15 {
		c.R[n] = v
		return
	}
	if n < 13 {
		if c.Mode == ModeFIQ {
			c.bankR8[0][n-8] = v
		} else {
			c.R[n] = v
		}
		return
	}
	if modeIdx(c.Mode) == 0 {
		c.R[n] = v
	} else if n == 13 {
		c.bankSP[0] = v
	} else {
		c.bankLR[0] = v
	}
}

const (
	excReset = iota
	excUndef
	excSVC
	excPrefetch
	excData
	excIRQ
	excFIQ
)

// enterException: retAddr is the value placed into LR of the target mode.
func (c *CPU) enterException(kind int, retAddr uint32) {
	if kind == excSVC && c.svcHook(retAddr) {
		return
	}
	old := c.CPSR()
	var mode, vec uint32
	switch kind {
	case excUndef:
		mode, vec = ModeUND, 0x04
	case excSVC:
		mode, vec = ModeSVC, 0x08
	case excPrefetch:
		mode, vec = ModeABT, 0x0c
	case excData:
		mode, vec = ModeABT, 0x10
	case excIRQ:
		mode, vec = ModeIRQ, 0x18
	case excFIQ:
		mode, vec = ModeFIQ, 0x1c
	}
	c.switchMode(mode)
	c.setSPSR(old)
	c.R[14] = retAddr
	c.I = true
	if kind == excFIQ {
		c.F = true
	}
	if kind != excUndef && kind != excSVC {
		c.A = true
	}
	c.IT = 0
	c.J = false
	c.T = c.SCTLR&(1<<30) != 0
	c.E = c.SCTLR&(1<<25) != 0
	base := c.VBAR
	if c.SCTLR&(1<<13) != 0 {
		base = 0xffff0000
	}
	c.R[15] = base + vec
	c.branch = true
	c.itAdv = false
	c.exclValid = false
}

func (c *CPU) curPC() uint32 {
	if c.T {
		return c.R[15] - 4
	}
	return c.R[15] - 8
}

func (c *CPU) undef(insn uint32) {
	pc := c.curPC()
	if c.OnUndef != nil && c.OnUndef(c, pc, insn) {
		return
	}
	if c.T {
		c.enterException(excUndef, pc+2)
	} else {
		c.enterException(excUndef, pc+4)
	}
}

// SetNullGuard makes a load or store below limit (with no MMU: an app
// runner's flat memory) a fault, as an access through a null pointer is
// on a phone, and hands it to onNull with the instruction's address. The
// instruction does nothing; onNull returning true means it has put the
// processor where it is to go on (a signal handler, say), and false that
// the processor stops as the console's own data abort would.
func (c *CPU) SetNullGuard(limit uint32, onNull func(c *CPU, pc, addr uint32, write bool) bool) {
	c.nullGuard, c.onNull = limit, onNull
	c.FlushTLB()
	if j := c.jit; j != nil {
		j.guard = limit
	}
}

func (c *CPU) dataAbort(addr uint32, fsr uint32, write bool) {
	if c.onNull != nil && !c.mmuOn && addr < c.nullGuard {
		if c.onNull(c, c.curPC(), addr, write) {
			c.branch = true
			c.itAdv = false
			c.exclValid = false
			return
		}
	}
	c.DFAR = addr
	c.DFSR = fsr
	if write {
		c.DFSR |= 1 << 11
	}
	c.enterException(excData, c.curPC()+8)
}

// exceptionReturn: CPSR = SPSR, branch to addr.
func (c *CPU) exceptionReturn(addr uint32) {
	sp := c.SPSR()
	c.SetCPSR(sp, 0xffffffff)
	if c.T {
		c.R[15] = addr &^ 1
	} else {
		c.R[15] = addr &^ 3
	}
	c.branch = true
	c.itAdv = false
}

func (c *CPU) condPass(cond uint32) bool {
	switch cond {
	case 0:
		return c.Z
	case 1:
		return !c.Z
	case 2:
		return c.C
	case 3:
		return !c.C
	case 4:
		return c.N
	case 5:
		return !c.N
	case 6:
		return c.V
	case 7:
		return !c.V
	case 8:
		return c.C && !c.Z
	case 9:
		return !c.C || c.Z
	case 10:
		return c.N == c.V
	case 11:
		return c.N != c.V
	case 12:
		return !c.Z && c.N == c.V
	case 13:
		return c.Z || c.N != c.V
	}
	return true
}

// branch helpers
func (c *CPU) bxWrite(addr uint32) {
	if addr&1 != 0 {
		c.T = true
		c.R[15] = addr &^ 1
	} else {
		c.T = false
		c.R[15] = addr &^ 3
	}
	c.branch = true
}
func (c *CPU) branchTo(addr uint32) {
	if c.T {
		c.R[15] = addr &^ 1
	} else {
		c.R[15] = addr &^ 3
	}
	c.branch = true
}

// Run executes up to n instructions; returns number executed. Stops early if halted.
func (c *CPU) Run(n int) int {
	i := 0
	for ; i < n; i++ {
		if c.IRQLine || c.FIQLine {
			if c.FIQLine && !c.F {
				c.Halted = false
				c.enterException(excFIQ, c.R[15]+4)
				c.branch = false
			} else if c.IRQLine && !c.I {
				c.Halted = false
				c.enterException(excIRQ, c.R[15]+4)
				c.branch = false
			} else if c.Halted {
				c.Halted = false
			}
		}
		if c.Halted {
			break
		}
		if c.Trace == nil && !c.IRQLine && !c.FIQLine {
			if !c.T {
				i += c.runARM(n-i) - 1
				continue
			}
			if k := c.runThumb(n - i); k > 0 {
				i += k - 1
				continue
			}
		}
		c.step()
	}
	c.Insns += uint64(i)
	return i
}

func (c *CPU) step() {
	pc := c.R[15]
	if c.T {
		var hw1 uint32
		if pc>>12 == c.xTag {
			hw1 = uint32(binary.LittleEndian.Uint16(c.Ram[c.xOff+(pc^c.hx())&0xfff:]))
		} else {
			var ok bool
			hw1, ok = c.fetch16(pc)
			if !ok {
				return
			}
		}
		if hw1 >= 0xe800 {
			var hw2 uint32
			if (pc+2)>>12 == c.xTag {
				hw2 = uint32(binary.LittleEndian.Uint16(c.Ram[c.xOff+((pc+2)^c.hx())&0xfff:]))
			} else {
				var ok bool
				hw2, ok = c.fetch16(pc + 2)
				if !ok {
					return
				}
			}
			if c.Trace != nil {
				c.Trace(c, pc, hw1<<16|hw2, true)
			}
			c.R[15] = pc + 4
			c.itAdv = true
			if c.IT != 0 && !c.condPass(c.IT>>4) {
			} else {
				c.execThumb32(hw1, hw2)
			}
			if !c.branch {
				c.R[15] = pc + 4
			} else {
				c.branch = false
			}
		} else {
			if c.Trace != nil {
				c.Trace(c, pc, hw1, true)
			}
			c.R[15] = pc + 4
			c.itAdv = true
			if c.IT != 0 && !c.condPass(c.IT>>4) {
			} else {
				c.execThumb16(hw1)
			}
			if !c.branch {
				c.R[15] = pc + 2
			} else {
				c.branch = false
			}
		}
		if c.itAdv && c.IT != 0 {
			if c.IT&7 == 0 {
				c.IT = 0
			} else {
				c.IT = c.IT&0xe0 | (c.IT<<1)&0x1f
			}
		}
		return
	}
	var insn uint32
	if pc>>12 == c.xTag {
		insn = binary.LittleEndian.Uint32(c.Ram[c.xOff+pc&0xfff:])
	} else {
		var ok bool
		insn, ok = c.fetch32(pc)
		if !ok {
			return
		}
	}
	if c.Trace != nil {
		c.Trace(c, pc, insn, false)
	}
	c.R[15] = pc + 8
	cond := insn >> 28
	if cond == 0xe || (cond != 0xf && c.condPass(cond)) {
		c.execARM(insn)
	} else if cond == 0xf {
		c.execARMUncond(insn)
	}
	if !c.branch {
		c.R[15] = pc + 4
	} else {
		c.branch = false
	}
}

func (c *CPU) String() string {
	s := ""
	for i := 0; i < 16; i++ {
		s += fmt.Sprintf("r%-2d=%08x ", i, c.R[i])
		if i%4 == 3 {
			s += "\n"
		}
	}
	s += fmt.Sprintf("cpsr=%08x sctlr=%08x ttbr0=%08x dfar=%08x dfsr=%x insns=%d\n", c.CPSR(), c.SCTLR, c.TTBR0, c.DFAR, c.DFSR, c.Insns)
	return s
}

// Jump continues execution at addr (bit 0 picks Thumb), as a BX does: for
// handlers (OnUndef) that finish an instruction's work themselves.
func (c *CPU) Jump(addr uint32) { c.bxWrite(addr) }

type journalEnt struct {
	addr uint32
	n    uint8
	old  [4]byte
}

// note records what a store of n bytes at RAM offset off is about to
// replace.
func (c *CPU) note(off uint32, n int) {
	e := journalEnt{addr: off, n: uint8(n)}
	copy(e.old[:], c.Ram[off:off+uint32(n)])
	c.journal = append(c.journal, e)
}
