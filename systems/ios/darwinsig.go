package ios

import (
	"os"

	"leapemu/core/arm"
)

// Faults through a null pointer, as iOS delivers them. On a phone the
// first page is never mapped, and a load or store there raises SIGSEGV;
// Mono relies on that (its compiled code checks for null by loading
// through the pointer, and its SIGSEGV handler turns the fault into a
// NullReferenceException the game's scripts or Unity catch). Without it a
// null read gives 0 and the game carries on with nonsense until something
// else fails (Wreck-It's races stopped this way).
//
// The guard is set once the app installs a SIGSEGV handler: apps that
// don't (the storybooks) keep the old forgiving behaviour. A fault runs
// the handler on the thread's own stack with a Darwin siginfo and
// ucontext; when it returns, the registers are taken back from the
// ucontext's mcontext, which the handler may have changed (Mono points
// the PC at its exception thrower).

func init() { extraRegistrations = append(extraRegistrations, registerDarwinSignals) }

type darwinAction struct{ handler, mask, flags uint32 }

const (
	darwinSIGBUS  = 10
	darwinSIGSEGV = 11
	// layout sizes (32-bit iOS)
	darwinSiginfo  = 64
	darwinUcontext = 32
	darwinMcontext = 12 + 68 + 260 // exception state, thread state, VFP state
)

func registerDarwinSignals(m *Machine) {
	acts := map[uint32]darwinAction{}
	inHandler := 0
	m.Register("_sigaction", func(m *Machine) {
		sig, act, old := m.Arg(0), m.Arg(1), m.Arg(2)
		if old != 0 {
			a := acts[sig]
			m.w32(old, a.handler)
			m.w32(old+4, a.mask)
			m.w32(old+8, a.flags)
		}
		if act != 0 {
			a := darwinAction{m.r32(act), m.r32(act + 4), m.r32(act + 8)}
			acts[sig] = a
			if sig == darwinSIGSEGV && a.handler > 1 && os.Getenv("HOPPER_NULLGUARD") != "0" {
				m.CPU.SetNullGuard(0x1000, func(c *arm.CPU, pc, addr uint32, write bool) bool {
					return m.darwinFault(c, acts[darwinSIGSEGV], &inHandler, pc, addr, write)
				})
			}
		}
		m.Ret(0)
	})
	// the end of a handler darwinFault started: r4 holds its ucontext
	// (the handler keeps r4 for its caller, as every function must)
	m.Register("___hopper_darwin_sigreturn", func(m *Machine) {
		c := m.CPU
		mc := m.r32(c.R[4] + 28)
		ctx := c.Save()
		for i := 0; i < 16; i++ {
			ctx.R[i] = m.r32(mc + 12 + uint32(i)*4)
		}
		ctx.CPSR = ctx.CPSR&^0xf80f0020 | m.r32(mc+76)&0xf80f0020 // flags, GE and Thumb
		if ctx.CPSR&0x20 != 0 {
			ctx.R[15] &^= 1
		} else {
			ctx.R[15] &^= 3
		}
		for i := range c.D {
			c.D[i] = uint64(m.r32(mc+80+uint32(i)*8)) | uint64(m.r32(mc+84+uint32(i)*8))<<32
		}
		c.FPSCR = m.r32(mc + 336)
		c.Restore(ctx)
		if inHandler > 0 {
			inHandler--
		}
	})
}

// darwinFault runs the app's SIGSEGV handler for a fault at addr by the
// instruction at pc. False (the processor stops) when there is no handler
// or the fault is within the handler itself.
func (m *Machine) darwinFault(c *arm.CPU, a darwinAction, inHandler *int, pc, addr uint32, write bool) bool {
	if a.handler <= 1 || *inHandler > 4 {
		m.stop("the app read or wrote through a null pointer (address " + hex32(addr) + " at " + hex32(pc) + ")")
		return false
	}
	*inHandler++
	ctx := c.Save()
	f := (ctx.R[13] - 512) &^ 15
	info, uc := f, f+darwinSiginfo
	mc := uc + darwinUcontext
	clear(m.bytes(f, darwinSiginfo+darwinUcontext+darwinMcontext))
	m.w32(info, darwinSIGSEGV)
	m.w32(info+8, 1) // SEGV_MAPERR
	m.w32(info+24, addr)
	m.w32(uc+24, darwinMcontext)
	m.w32(uc+28, mc)
	m.w32(mc, 1) // EXC_BAD_ACCESS
	fsr := uint32(5)
	if write {
		fsr |= 1 << 11
	}
	m.w32(mc+4, fsr)
	m.w32(mc+8, addr)
	for i := 0; i < 15; i++ {
		m.w32(mc+12+uint32(i)*4, ctx.R[i])
	}
	cpsr := ctx.CPSR
	m.w32(mc+12+60, pc)
	m.w32(mc+76, cpsr)
	for i, d := range c.D {
		m.w32(mc+80+uint32(i)*8, uint32(d))
		m.w32(mc+84+uint32(i)*8, uint32(d>>32))
	}
	m.w32(mc+336, c.FPSCR)
	ctx.R[0], ctx.R[1], ctx.R[2] = darwinSIGSEGV, info, uc
	ctx.R[4] = uc
	ctx.R[13] = f
	ctx.R[14] = m.stubFor("___hopper_darwin_sigreturn")
	ctx.R[15] = a.handler &^ 1
	ctx.CPSR &^= 0x20
	if a.handler&1 != 0 {
		ctx.CPSR |= 0x20
	}
	ctx.IT = 0
	c.Restore(ctx)
	return true
}

func hex32(v uint32) string {
	const digits = "0123456789abcdef"
	b := []byte("0x00000000")
	for i := 9; i >= 2; i-- {
		b[i] = digits[v&15]
		v >>= 4
	}
	return string(b)
}
