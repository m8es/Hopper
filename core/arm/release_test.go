package arm

import (
	"runtime"
	"testing"
	"time"
)

// A CPU whose SVC hook holds the CPU must be freed once Release is called.
func TestReleaseFreesCPU(t *testing.T) {
	freed := make(chan struct{})
	func() {
		c := New(make([]byte, 1<<20), 0, nullBus{})
		c.SetSVCHook(func(cc *CPU, imm uint32) { _ = c })
		c.SetRAMMirror(0x80000000)
		c.SetPageMap(func(p uint32, w bool) (uint32, bool) { _ = c; return 0, false })
		c.SetStaleSection(0xfc000000, 0xc0000000)
		runtime.SetFinalizer(c, func(*CPU) { close(freed) })
		c.Release()
	}()
	for i := 0; i < 20; i++ {
		runtime.GC()
		select {
		case <-freed:
			return
		case <-time.After(20 * time.Millisecond):
		}
	}
	t.Fatal("CPU still referenced after Release")
}

// A STREX after a context switch (Restore) must fail.
func TestRestoreClearsExclusive(t *testing.T) {
	c := New(make([]byte, 1<<16), 0, nullBus{})
	c.exclValid, c.exclAddr = true, 0x100
	c.Restore(c.Save())
	if c.exclValid {
		t.Fatal("exclusive monitor survived Restore")
	}
}
