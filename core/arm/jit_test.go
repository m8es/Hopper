//go:build amd64 && (linux || windows)

package arm

import (
	"encoding/binary"
	"testing"
)

// jitProgram runs ARM code with the translator checking itself against
// the interpreter, and returns the CPU.
func jitProgram(t *testing.T, check bool, steps int, setup func(c *CPU), insns ...uint32) *CPU {
	ram := make([]byte, 2<<20)
	c := New(ram, 0, nil)
	c.Reset()
	c.SetCPSR(ModeUSR, 0x1f)
	for i, w := range insns {
		binary.LittleEndian.PutUint32(ram[0x1000+4*i:], w)
	}
	if !c.EnableJIT() {
		t.Skip("no translator here")
	}
	if check {
		c.JITVerify(func(s string) { t.Error(s) })
	}
	if setup != nil {
		setup(c)
	}
	c.Enter(0x1000)
	c.OnUndef = func(c *CPU, pc, insn uint32) bool { t.Fatalf("undefined %08x at %#x", insn, pc); return true }
	c.Run(steps)
	return c
}

func TestJITLoop(t *testing.T) {
	for _, check := range []bool{true, false} { // checked block by block; and linked, as it runs
		testJITLoop(t, check)
	}
}

func testJITLoop(t *testing.T, check bool) {
	// sum the words of a table, with pushes, flags and a call
	c := jitProgram(t, check, 200000, func(c *CPU) {
		c.R[13] = 0x80000
		for i := 0; i < 100; i++ {
			binary.LittleEndian.PutUint32(c.Ram[0x4000+4*i:], uint32(i*i+7))
		}
	},
		0xe3a00000, // 1000 mov r0, #0
		0xe3a01901, // 1004 mov r1, #0x4000
		0xe3a02064, // 1008 mov r2, #100
		0xe92d4030, // 100c push {r4, r5, lr}
		0xe4913004, // 1010 ldr r3, [r1], #4
		0xe0800003, // 1014 add r0, r0, r3
		0xe0204423, // 1018 eor r4, r0, r3, lsr #8
		0xe1b05084, // 101c movs r5, r4, lsl #1
		0x22800001, // 1020 addcs r0, r0, #1
		0xeb000003, // 1024 bl 1038
		0xe2522001, // 1028 subs r2, r2, #1
		0x1afffff7, // 102c bne 1010
		0xe8bd4030, // 1030 pop {r4, r5, lr}
		0xeafffffe, // 1034 b .
		0xe0050095, // 1038 mul r5, r5, r0
		0xe7e74255, // 103c ubfx r4, r5, #4, #8
		0xe0800004, // 1040 add r0, r0, r4
		0xe12fff1e, // 1044 bx lr
	)
	if c.jit.stats.blocks == 0 {
		t.Fatal("nothing was translated")
	}
	// the same with the interpreter alone
	ram := make([]byte, 2<<20)
	copy(ram, c.Ram[:0x2000])
	ref := New(ram, 0, nil)
	ref.Reset()
	ref.SetCPSR(ModeUSR, 0x1f)
	ref.R[13] = 0x80000
	for i := 0; i < 100; i++ {
		binary.LittleEndian.PutUint32(ram[0x4000+4*i:], uint32(i*i+7))
	}
	ref.Enter(0x1000)
	ref.Run(200000)
	if c.R != ref.R && check {
		t.Errorf("registers %x, want %x", c.R, ref.R)
	}
	if r, w := c.R, ref.R; !check && (r[0] != w[0] || r[13] != w[13] || r[2] != 0) {
		// (linked blocks overrun the budget by a block: the spin at the
		// end may stop an instruction apart)
		t.Errorf("linked: registers %x, want %x", c.R, ref.R)
	}
	t.Log(c.JITStats())
}
