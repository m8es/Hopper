package ios

import (
	"os"

	"leapemu/core/arm"
)

// Faults through a null pointer, as Android delivers them. A phone never
// maps the first page: a load or store there raises SIGSEGV, and Mono
// relies on it. Its compiled code checks for null by loading through the
// pointer, and its SIGSEGV handler turns the fault into a
// NullReferenceException, which Unity logs before carrying on with the
// next script. Without this a null read gave 0 and the script ran on with
// nonsense (darwinsig.go does the same for iOS).
//
// The guard is set once the app installs a SIGSEGV handler. A fault runs
// the handler on the thread's own stack with a Linux siginfo and
// ucontext, r4 pointing at the ucontext (a handler keeps r4 for its
// caller, as every function must); when it returns, the registers are
// taken back from the ucontext, which the handler may have changed (Mono
// points the pc at its exception thrower). HOPPER_NULLGUARD=0 turns it
// off.

const (
	linuxSIGSEGV  = 11
	segvMaxDepth  = 4    // handlers running at once (faults in handlers) before the app is stopped
	ucMcontext    = 20   // ucontext: flags, link, stack (12), then sigcontext
	ucRegspace    = 232  // after the sigcontext (84), sigmask and padding
	segvFrameSize = 1024 // siginfo (128) and ucontext (~744), rounded
	vfpMagic      = 0x56465001
	vfpMagicSize  = 0x120
)

// androidNullGuardOn sets the null guard on every processor the app has,
// once it has a SIGSEGV handler.
func (m *Machine) androidNullGuardOn() {
	if m.sigActs[linuxSIGSEGV].handler <= sigIgn || os.Getenv("HOPPER_NULLGUARD") == "0" {
		return
	}
	if h := m.helper; h != nil {
		h.mainC.SetNullGuard(0x1000, m.nullOn(nil))
		for _, p := range h.procs {
			p.c.SetNullGuard(0x1000, m.nullOn(p))
		}
		return
	}
	m.CPU.SetNullGuard(0x1000, func(c *arm.CPU, pc, addr uint32, write bool) bool {
		return m.linuxFault(c, pc, addr, write)
	})
}

// nullOn is a processor's null-fault hook with the helper cores on: like
// a system call, it takes the Machine.
func (m *Machine) nullOn(p *helperProc) func(c *arm.CPU, pc, addr uint32, write bool) bool {
	return func(c *arm.CPU, pc, addr uint32, write bool) bool {
		m.big.Lock()
		st := &m.helper.mainSt
		if p != nil {
			st = &p.st
			p.holds = true
		}
		m.loadCore(st)
		ok := m.linuxFault(c, pc, addr, write)
		m.saveCore(st)
		if p != nil {
			p.holds = false
		}
		m.big.Unlock()
		return ok
	}
}

// linuxFault starts the app's SIGSEGV handler for a fault at addr by the
// instruction at pc. False (the processor stops) when there is none, or
// when handlers fault within handlers too deep.
func (m *Machine) linuxFault(c *arm.CPU, pc, addr uint32, write bool) bool {
	a := m.sigActs[linuxSIGSEGV]
	ctx := c.Save()
	// frames below this sp belong to handlers still running (a fault
	// within a handler); those above it were left without coming back
	// through segvReturn (a handler may resume the thread itself)
	for n := len(m.segvFrames); n > 0 && m.segvFrames[n-1] >= ctx.R[13]; n-- {
		m.segvFrames = m.segvFrames[:n-1]
	}
	if a.handler <= sigIgn || len(m.segvFrames) >= segvMaxDepth {
		m.stop("the app read or wrote through a null pointer (address " + hex32(addr) + " at " + hex32(pc) + ")")
		return false
	}
	sp := (ctx.R[13] - segvFrameSize - 256) &^ 15
	m.segvFrames = append(m.segvFrames, sp)
	m.logOnce("a null pointer at " + hex32(pc) + " (address " + hex32(addr) + ") went to the app's SIGSEGV handler")
	uc, info := sp, sp+768
	clear(m.bytes(sp, segvFrameSize))
	// siginfo: signo, errno, code (SEGV_MAPERR), the address
	m.w32(info, linuxSIGSEGV)
	m.w32(info+8, 1)
	m.w32(info+12, addr)
	// sigcontext: trap_no (14: a data abort), error_code (the FSR's
	// write bit), oldmask, r0..r15, cpsr, fault_address
	mc := uc + ucMcontext
	m.w32(mc, 14)
	if write {
		m.w32(mc+4, 1<<11)
	}
	for i := 0; i < 15; i++ {
		m.w32(mc+12+uint32(i)*4, ctx.R[i])
	}
	m.w32(mc+12+60, pc)
	m.w32(mc+12+64, ctx.CPSR)
	m.w32(mc+12+68, addr)
	// the VFP registers, as the kernel saves them in uc_regspace
	rs := uc + ucRegspace
	m.w32(rs, vfpMagic)
	m.w32(rs+4, vfpMagicSize)
	for i, d := range c.D {
		m.w32(rs+8+uint32(i)*8, uint32(d))
		m.w32(rs+12+uint32(i)*8, uint32(d>>32))
	}
	m.w32(rs+8+256, c.FPSCR)
	ctx.R[0], ctx.R[1], ctx.R[2] = linuxSIGSEGV, info, uc
	ctx.R[4] = uc
	ctx.R[13] = sp - 64
	ctx.R[14] = m.stubFor("___hopper_segvreturn")
	ctx.R[15] = a.handler &^ 1
	ctx.CPSR &^= 1 << 5
	if a.handler&1 != 0 {
		ctx.CPSR |= 1 << 5
	}
	ctx.IT = 0
	c.Restore(ctx)
	return true
}

// segvReturn ends a handler linuxFault started: the registers come back
// from the ucontext r4 points at.
func (m *Machine) segvReturn() {
	c := m.CPU
	uc := c.R[4]
	mc := uc + ucMcontext
	ctx := c.Save()
	for i := 0; i < 16; i++ {
		ctx.R[i] = m.r32(mc + 12 + uint32(i)*4)
	}
	ctx.CPSR = ctx.CPSR&^0xf80f0020 | m.r32(mc+12+64)&0xf80f0020 // flags, GE and Thumb
	if ctx.CPSR&0x20 != 0 {
		ctx.R[15] &^= 1
	} else {
		ctx.R[15] &^= 3
	}
	ctx.IT = 0
	if rs := uc + ucRegspace; m.r32(rs) == vfpMagic {
		for i := range c.D {
			c.D[i] = uint64(m.r32(rs+8+uint32(i)*8)) | uint64(m.r32(rs+12+uint32(i)*8))<<32
		}
		c.FPSCR = m.r32(rs + 8 + 256)
	}
	c.Restore(ctx)
	for n := len(m.segvFrames); n > 0 && m.segvFrames[n-1] <= uc; n-- {
		m.segvFrames = m.segvFrames[:n-1]
	}
}
