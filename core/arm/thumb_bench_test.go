package arm

import "testing"

// A loop of common Thumb-2 instructions (loads, stores, shifted adds, bit
// fields, an IT block and a branch), as compiled iOS code runs.
var thumbLoop = []byte{
	0xd1, 0xf8, 0x04, 0x20, // ldr.w r2, [r1, #4]
	0x80, 0x18, // adds r0, r0, r2
	0x03, 0xeb, 0x80, 0x03, // add.w r3, r3, r0, lsl #2
	0x0b, 0x60, // str r3, [r1]
	0x4d, 0x7a, // ldrb r5, [r1, #9]
	0x86, 0xea, 0x05, 0x06, // eor.w r6, r6, r5
	0xc6, 0xf3, 0xc4, 0x07, // ubfx r7, r6, #3, #5
	0x07, 0x2f, // cmp r7, #7
	0x18, 0xbf, // it ne
	0x76, 0x1c, // addne r6, r6, #1
	0x01, 0x3c, // subs r4, #1
	0xef, 0xd1, // bne loop
	0xfe, 0xe7, // b .
}

func thumbLoopCPU(iters uint32) *CPU {
	ram := make([]byte, 1<<16)
	copy(ram, thumbLoop)
	c := New(ram, 0, nullBus{})
	c.SetCPSR(0x1f|0x20, 0xffffffff)
	c.T = true
	c.R[15] = 0
	c.R[1] = 0x8000
	c.R[4] = iters
	return c
}

// The loop must give the same registers however it is run.
func TestThumbLoopResult(t *testing.T) {
	const n = 5000
	c := thumbLoopCPU(300)
	for done := 0; done < n; {
		done += c.Run(min(777, n-done))
	}
	ref := thumbLoopCPU(300)
	for i := 0; i < n; i++ {
		ref.step()
	}
	if c.R != ref.R || c.CPSR() != ref.CPSR() || c.IT != ref.IT {
		t.Fatalf("Run gave %x cpsr %x, step gave %x cpsr %x", c.R, c.CPSR(), ref.R, ref.CPSR())
	}
	if a, _ := c.Read32(0x8000); a != func() uint32 { v, _ := ref.Read32(0x8000); return v }() {
		t.Fatal("memory differs")
	}
}

func BenchmarkThumbLoop(b *testing.B) {
	c := thumbLoopCPU(1 << 30)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Run(1 << 16)
	}
	b.ReportMetric(float64(b.N)*(1<<16)/b.Elapsed().Seconds()/1e6, "MIPS")
}

// A BX to ARM code as the last instruction of an IT block ends the block
// whether the CPU steps or runs.
func TestThumbITThenBX(t *testing.T) {
	prog := []byte{
		0x00, 0x28, // cmp r0, #0
		0x08, 0xbf, // it eq
		0x08, 0x47, // bxeq r1
		0xfe, 0xe7, // b .
	}
	mk := func() *CPU {
		ram := make([]byte, 1<<16)
		copy(ram, prog)
		copy(ram[0x100:], []byte{0xfe, 0xff, 0xff, 0xea}) // ARM: b .
		c := New(ram, 0, nullBus{})
		c.SetCPSR(0x1f|0x20, 0xffffffff)
		c.T = true
		c.R[1] = 0x100
		return c
	}
	a, b := mk(), mk()
	a.Run(10)
	for i := 0; i < 10; i++ {
		b.step()
	}
	if a.T || a.IT != 0 || a.R[15] != b.R[15] || a.IT != b.IT {
		t.Fatalf("run: T %v IT %x pc %x; step: T %v IT %x pc %x", a.T, a.IT, a.R[15], b.T, b.IT, b.R[15])
	}
}
