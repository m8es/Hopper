package arm

import (
	"encoding/binary"
	"sync"
)

// High-level emulation support: a system that implements an operating
// system's libraries in Go (Hopper's iOS support) has guest code call them
// through SVC instructions, and calls back into guest code from Go.
//
// The hook lives beside the CPU (not in it) so save states keep their
// layout.

// SVCHook handles an SVC instruction in place of the exception. imm is the
// instruction's immediate. On entry R15 already points past the SVC, so a
// hook that does nothing returns to the next instruction; a hook may Jump
// elsewhere instead.
type SVCHook func(c *CPU, imm uint32)

var svcHooks sync.Map // *CPU -> SVCHook

// SetSVCHook routes this CPU's SVC instructions to h (nil restores the
// exception).
func (c *CPU) SetSVCHook(h SVCHook) {
	if h == nil {
		svcHooks.Delete(c)
		return
	}
	svcHooks.Store(c, h)
}

// svcHook runs the hook for an SVC whose return address is next, if there
// is one, and reports whether it did.
func (c *CPU) svcHook(next uint32) bool {
	h, ok := svcHooks.Load(c)
	if !ok {
		return false
	}
	var imm uint32
	if c.T {
		if hw, ok := c.fetch16(next - 2); ok {
			imm = hw & 0xff
		}
	} else if w, ok := c.fetch32(next - 4); ok {
		imm = w & 0xffffff
	}
	if c.T {
		c.bxWrite(next | 1)
	} else {
		c.bxWrite(next)
	}
	h.(SVCHook)(c, imm)
	c.branch = true
	return true
}

// Context is the state a Go function saves around a call into guest code.
type Context struct {
	R      [16]uint32
	CPSR   uint32
	branch bool
	itAdv  bool
	IT     uint32
}

// Save captures the registers and flags.
func (c *CPU) Save() Context {
	return Context{R: c.R, CPSR: c.CPSR(), branch: c.branch, itAdv: c.itAdv, IT: c.IT}
}

// Restore puts back what Save captured. It also clears the exclusive
// monitor, as a kernel does on a context switch: a thread that resumes
// between its LDREX and STREX must see its STREX fail and retry, or it
// could overwrite what another thread stored in between.
func (c *CPU) Restore(x Context) {
	c.SetCPSR(x.CPSR, 0xffffffff)
	c.R = x.R
	c.branch, c.itAdv, c.IT = x.branch, x.itAdv, x.IT
	c.exclValid = false
}

// RAMWord reads a little-endian word straight from RAM at a physical
// address (no MMU); ok is false outside RAM.
func (c *CPU) RAMWord(addr uint32) (uint32, bool) {
	o := addr - c.RamBase
	if uint64(o)+4 > uint64(len(c.Ram)) {
		return 0, false
	}
	return binary.LittleEndian.Uint32(c.Ram[o:]), true
}

// Enter sets the PC (bit 0 selects Thumb) from outside Run, as the start
// of execution rather than a branch taken by the current instruction.
func (c *CPU) Enter(addr uint32) {
	c.bxWrite(addr)
	c.branch = false
}

// Release drops what this package keeps about c outside the CPU itself
// (its SVC hook, page map, RAM mirror and stale section). Those tables are
// keyed by the CPU, so a machine that set any of them stays in memory until
// it calls Release, typically when its session stops.
func (c *CPU) Release() {
	svcHooks.Delete(c)
	pageMaps.Delete(c)
	ramMirrors.Delete(c)
	staleWindows.Delete(c)
}
