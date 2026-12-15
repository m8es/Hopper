//go:build amd64 && (linux || windows)

package arm

import (
	"encoding/binary"
	"testing"
)

// The null guard sends a load through a null pointer to its hook, from
// translated code as from the interpreter, while loads from the stack
// pointer (which the translator doesn't check) and from elsewhere run as
// before.
func TestNullGuard(t *testing.T) {
	for _, jit := range []bool{false, true} {
		ram := make([]byte, 1<<20)
		c := New(ram, 0, nil)
		c.Reset()
		c.SetCPSR(ModeUSR, 0x1f)
		for i, w := range []uint32{
			0xe5901000, // ldr r1, [r0]       (r0 = 0: faults)
			0xe59d2000, // ldr r2, [sp]
			0xe5943000, // ldr r3, [r4]
			0xe2855001, // add r5, r5, #1
			0xe3550ffa, // cmp r5, #1000
			0x1afffff9, // bne the start
			0xeafffffe, // b .
		} {
			binary.LittleEndian.PutUint32(ram[0x1000+4*i:], w)
		}
		binary.LittleEndian.PutUint32(ram[0x8000:], 0x1234)
		binary.LittleEndian.PutUint32(ram[0x9000:], 0x5678)
		if jit && !c.EnableJIT() {
			t.Skip("no translator here")
		}
		faults := 0
		c.SetNullGuard(0x1000, func(c *CPU, pc, addr uint32, write bool) bool {
			if pc != 0x1000 || addr != 0 || write {
				t.Errorf("fault at %#x address %#x write %v", pc, addr, write)
			}
			faults++
			ctx := c.Save()
			ctx.R[1], ctx.R[15] = 0x77, pc+4 // as a handler would: on past it
			c.Restore(ctx)
			return true
		})
		c.R[0], c.R[4], c.R[13] = 0, 0x9000, 0x8000
		c.Enter(0x1000)
		for i := 0; i < 1000 && c.R[5] < 1000; i++ {
			c.Run(1000)
		}
		if jit {
			t.Log(c.JITStats())
		}
		if faults != 1000 || c.R[1] != 0x77 || c.R[2] != 0x1234 || c.R[3] != 0x5678 || c.R[5] != 1000 {
			t.Errorf("translated %v: %d faults, r1 %#x r2 %#x r3 %#x r5 %d", jit, faults, c.R[1], c.R[2], c.R[3], c.R[5])
		}
	}
}
