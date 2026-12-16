package ios

import (
	"testing"

	"leapemu/core/arm"
)

// <fenv.h> works on FPSCR: the environment saved and put back, the
// rounding mode, and the exception flags.
func TestFenv(t *testing.T) {
	m := &Machine{RAM: make([]byte, 0x1800000)}
	m.CPU = arm.New(m.RAM, 0, nil)
	m.importIdx = map[string]int{}
	m.heap.init(0x1500000, 0x1800000)
	registerLibc(m)
	call := func(name string, args ...uint32) uint32 {
		copy(m.CPU.R[:], args)
		m.imports[m.importIdx[name]].fn(m)
		return m.CPU.R[0]
	}
	env := uint32(0x2000)
	m.CPU.FPSCR = 0x00400010 // upward, inexact raised
	call("_fegetenv", env)
	if m.r32(env) != 0x00400010 {
		t.Fatalf("saved %#x", m.r32(env))
	}
	if call("_fesetround", 0x00c00000); call("_fegetround") != 0x00c00000 {
		t.Fatalf("round %#x", m.CPU.FPSCR)
	}
	if call("_fesetround", 1) == 0 {
		t.Error("a rounding mode that isn't one was taken")
	}
	call("_feclearexcept", 0x10)
	if call("_fetestexcept", 0x1f) != 0 {
		t.Error("inexact still raised")
	}
	call("_feraiseexcept", 2)
	call("_fesetenv", env)
	if m.CPU.FPSCR != 0x00400010 {
		t.Fatalf("restored %#x", m.CPU.FPSCR)
	}
	call("_feholdexcept", env)
	if m.CPU.FPSCR != 0x00400000 {
		t.Fatalf("held %#x", m.CPU.FPSCR)
	}
	call("_feraiseexcept", 4)
	call("_feupdateenv", env)
	if m.CPU.FPSCR != 0x00400014 {
		t.Fatalf("updated %#x", m.CPU.FPSCR)
	}
}
