package sharc

import (
	"math"
	"testing"
)

// board is a bus with an input FIFO at 0x400000, an output list at 0xC00000
// and RAM at 0x1400000. FLAG0 is the FIFO being empty.
type board struct {
	in, out []uint32
	ram     [16]uint32
}

func (b *board) Read32(a uint32) uint32 {
	if a < 0xC00000 {
		v := b.in[0]
		b.in = b.in[1:]
		return v
	}
	return b.ram[a&15]
}

func (b *board) Write32(a, v uint32) {
	if a >= 0x1400000 {
		b.ram[a&15] = v
	} else {
		b.out = append(b.out, v)
	}
}
func (b *board) Ready(a uint32, write bool) bool {
	return write || a >= 0xC00000 || len(b.in) > 0
}
func (b *board) Flag(n int) bool { return n == 0 && len(b.in) == 0 }

const (
	nop   = 0
	idle  = 0x80 << 32
	true_ = uint64(always) << 33
)

func imm(ureg, v uint32) uint64 { return 0x0F<<40 | uint64(ureg)<<32 | uint64(v) }
func alu(f, n, x, y uint32) uint64 {
	return 0x01<<40 | true_ | uint64(f<<12|n<<8|x<<4|y)
}
func mul(f, n, x, y uint32) uint64    { return alu(f, n, x, y) | 1<<20 }
func shf(f, n, x, y uint32) uint64    { return alu(f<<2, n, x, y) | 2<<20 }
func jump(cc, a uint32) uint64        { return 0x06<<40 | uint64(cc)<<33 | uint64(a) }
func call(a uint32) uint64            { return jump(always, a) | 1<<39 }
func loopN(n, rel uint32) uint64      { return 0x0C<<40 | uint64(n)<<24 | uint64(rel) }
func loopUntil(cc, rel uint32) uint64 { return 0x0E<<40 | uint64(cc)<<33 | uint64(rel) }

const (
	rts     = 0x0A<<40 | true_
	delayed = 1 << 26
)

// load puts a program at the reset address, by the host's DMA port, and
// runs it to its idle.
func load(t *testing.T, b *board, prog ...uint64) *CPU {
	t.Helper()
	c := New(b)
	n := uint32(0)
	for _, op := range append([]uint64{0, 0, 0, 0}, prog...) {
		for i := 0; i < 3; i++ {
			c.HostDMA(n, uint32(op>>(16*i)))
			n++
		}
	}
	c.Halted = false
	return c
}

func run(t *testing.T, prog ...uint64) *CPU {
	t.Helper()
	c := load(t, &board{}, append(prog, idle)...)
	c.Run(1000)
	if c.Bad != 0 || !c.idle {
		t.Fatalf("bad %d at %x (%012x), idle %v, pc %x", c.Bad, c.BadAt, c.BadOp, c.idle, c.PC)
	}
	return c
}

func TestSeeds(t *testing.T) {
	// Spot values from the chip's table, by the top bits of x.
	for i, want := range map[int]uint32{0: 0x7F8000, 1: 0x7E0000, 9: 0x6F0000, 64: 0x2A0000, 67: 0x280000, 127: 0} {
		if recipSeed[i] != want {
			t.Errorf("recip %d = %x, want %x", i, recipSeed[i], want)
		}
	}
	for i, want := range map[int]uint32{0: 0x350000, 1: 0x330000, 63: 0, 64: 0x7F8000, 65: 0x7E0000, 127: 0x350000} {
		if rsqrtSeed[i] != want {
			t.Errorf("rsqrt %d = %x, want %x", i, rsqrtSeed[i], want)
		}
	}
	c := New(&board{})
	for _, x := range []float32{1, 3, -7.5, 0.01, 12345} {
		if got := u2f(c.recips(f2u(x))); math.Abs(float64(got*x-1)) > 0.01 {
			t.Errorf("1/%g ~ %g", x, got)
		}
		if x > 0 {
			if got := u2f(c.rsqrts(f2u(x))); math.Abs(float64(got*got*x-1)) > 0.02 {
				t.Errorf("1/sqrt(%g) ~ %g", x, got)
			}
		}
	}
}

func TestCompute(t *testing.T) {
	f := func(v float32) uint32 { return f2u(v) }
	for _, tc := range []struct {
		name       string
		op         uint64
		x, y, want uint32
		flags      uint32
	}{
		{"add", alu(0x01, 0, 1, 2), 0xFFFFFFFF, 1, 0, fAZ | fAC},
		{"add overflow", alu(0x01, 0, 1, 2), 0x7FFFFFFF, 1, 0x80000000, fAN | fAV},
		{"sub", alu(0x02, 0, 1, 2), 5, 7, 0xFFFFFFFE, fAN},
		{"dec", alu(0x2A, 0, 1, 2), 1, 0, 0, fAZ | fAC},
		{"neg", alu(0x22, 0, 1, 2), 3, 0, 0xFFFFFFFD, fAN},
		{"min", alu(0x61, 0, 1, 2), 3, 0xFFFFFFFF, 0xFFFFFFFF, fAN},
		{"fadd", alu(0x81, 0, 1, 2), f(1.5), f(-4), f(-2.5), fAN | fAF},
		{"fabs", alu(0xB0, 0, 1, 2), f(-3), 0, f(3), fAF},
		{"fclip", alu(0xE3, 0, 1, 2), f(-9), f(2), f(-2), fAN | fAF},
		{"scalb", alu(0xBD, 0, 1, 2), f(3), 4, f(48), fAF},
		{"float", alu(0xCA, 0, 1, 2), 0xFFFFFFFB, 0, f(-5), fAN | fAF},
		{"float by", alu(0xDA, 0, 1, 2), 5, 0xFFFFFFFF, f(2.5), fAF},
		{"fix", alu(0xC9, 0, 1, 2), f(-2.75), 0, 0xFFFFFFFD, fAN | fAF},
		{"logb", alu(0xC1, 0, 1, 2), f(9), 0, 3, fAF},
		{"fmul", mul(0x30, 0, 1, 2), f(-3), f(2), f(-6), fMN},
		{"mul ssi", mul(0x70, 0, 1, 2), 0xFFFFFFFE, 3, 0xFFFFFFFA, fMN},
		{"mul ssf", mul(0x78, 0, 1, 2), 0x40000000, 0x40000000, 0x20000000, 0},
		{"lshift", shf(0x00, 0, 1, 2), 0xF0, 0xFFFFFFFC, 0xF, 0},
		{"ashift", shf(0x01, 0, 1, 2), 0x80000000, 0xFFFFFFFC, 0xF8000000, 0},
		{"rot", shf(0x02, 0, 1, 2), 0x80000001, 1, 3, fSV},
		{"fext", shf(0x10, 0, 1, 2), 0x12345678, 8 | 8<<6, 0x56, 0},
		{"fext se", shf(0x12, 0, 1, 2), 0x8000, 8 | 8<<6, 0xFFFFFF80, 0},
		{"fdep", shf(0x11, 0, 1, 2), 0x1234, 8 | 8<<6, 0x3400, 0},
		{"bset", shf(0x30, 0, 1, 2), 1, 31, 0x80000001, 0},
	} {
		c := run(t, imm(1, tc.x), imm(2, tc.y), tc.op)
		if c.R[0] != tc.want || c.ASTAT != tc.flags {
			t.Errorf("%s: %x flags %x, want %x flags %x", tc.name, c.R[0], c.ASTAT, tc.want, tc.flags)
		}
	}
}

func TestMulti(t *testing.T) {
	var p []uint64
	for i, v := range []float32{2, 3, 5, 7} { // R0, R4, R8, R12
		p = append(p, imm(uint32(i)*4, f2u(v)))
	}
	// F1 = F0*F4, F2 = F8+F12, F3 = F8-F12
	p = append(p, 0x01<<40|true_|1<<22|0x33<<16|1<<12|2<<8)
	c := run(t, p...)
	if u2f(c.R[1]) != 6 || u2f(c.R[2]) != 12 || u2f(c.R[3]) != -2 {
		t.Errorf("got %g %g %g", u2f(c.R[1]), u2f(c.R[2]), u2f(c.R[3]))
	}
}

// An instruction that computes and moves stores the old value, on both
// buses, and the address registers wrap in their buffers.
func TestDualMove(t *testing.T) {
	c := run(t,
		imm(0x40, 0x28000), imm(0x30, 2), imm(0x21, 1), // B0, L0, M1
		imm(0x18, 0x28010), imm(0x29, 1), // I8, M9
		imm(0, 10), imm(1, 1), imm(3, 99),
		// R0 = R0 + R1, DM(I0,M1) = R0, PM(I8,M9) = R3
		1<<45|1<<44|0<<41|1<<38|1<<37|0<<33|0<<30|1<<27|3<<23|0x01<<12|0<<8|0<<4|1,
		1<<45|1<<44|0<<41|1<<38|1<<37|0<<33|0<<30|1<<27|3<<23|0x01<<12|0<<8|0<<4|1,
	)
	if m := c.Mem[1]; m[0] != 10 || m[1] != 11 || m[0x10] != 99 || m[0x11] != 99 || c.R[0] != 12 {
		t.Errorf("stored %v %v, R0 = %d", m[:2], m[0x10:0x12], c.R[0])
	}
	if c.D[0].I != 0x28000 || c.D[8].I != 0x28012 {
		t.Errorf("I0 = %x, I8 = %x", c.D[0].I, c.D[8].I)
	}
}

func TestLoops(t *testing.T) {
	inc, dec := alu(0x29, 0, 0, 0), alu(0x2A, 1, 1, 0)
	c := run(t, loopN(5, 4), loopN(3, 1), inc, dec, nop, alu(0x21, 2, 0, 0))
	if c.R[0] != 15 || int32(c.R[1]) != -5 || c.R[2] != 15 || c.lsp != 0 || c.pcsp != 0 {
		t.Errorf("R0 = %d, R1 = %d, R2 = %d, %d loops left", c.R[0], int32(c.R[1]), c.R[2], c.lsp)
	}
	// Until R1 is 0. The flags are seen late, so a loop of four runs its
	// last three instructions on the way out.
	c = run(t, imm(1, 3), loopUntil(0, 4), dec, inc, imm(5, 1), nop)
	if c.R[0] != 3 {
		t.Errorf("conditional loop ran %d times, want 3", c.R[0])
	}
}

func TestBranches(t *testing.T) {
	const at = 0x20004
	inc := alu(0x29, 0, 0, 0)
	c := run(t,
		call(at+6)|delayed, inc, inc, // 4: the two after a delayed call run
		inc, idle, nop, // 7: it returns here
		inc|0, rts, // A
	)
	if c.R[0] != 4 || c.PC != at+5 {
		t.Errorf("R0 = %d at %x", c.R[0], c.PC)
	}
	c = run(t, imm(1, 1), alu(0x0A, 0, 1, 0), jump(0x12, at+5), inc, inc, nop) // GT
	if c.R[0] != 0 {
		t.Error("jump on greater not taken")
	}
}

// Waiting for the host: on a flag, on an empty FIFO, and for a DMA.
func TestHost(t *testing.T) {
	const at = 0x20004
	b := &board{}
	read := uint64(0x10)<<40 | 1<<32 | 0x400000
	c := load(t, b, jump(9, at), read, read, alu(0x29, 1, 1, 0),
		0x11<<40|1<<32|0xC00000, idle)
	if n := c.Run(1000); n > 2 {
		t.Errorf("ran %d while waiting for a flag", n)
	}
	b.in = []uint32{5}
	c.Run(1000)
	if !c.Stalled || c.PC != at+2 {
		t.Errorf("not waiting for the FIFO at %x", c.PC)
	}
	b.in = []uint32{7}
	c.Run(1000)
	if len(b.out) != 1 || b.out[0] != 8 {
		t.Errorf("out %v", b.out)
	}

	// Channel 7 brings three words in; its interrupt ends the idle.
	b = &board{in: []uint32{1, 2, 3}}
	w := func(r, v uint32) uint64 { return 0x11<<40 | 0<<32 | uint64(r) }
	set := func(r, v uint32) []uint64 { return []uint64{imm(0, v), w(r, v)} }
	p := []uint64{imm(0x7D, 1<<17), imm(0x7B, m1IRPTEN)}
	for _, x := range [][2]uint32{{0x48, 0x8000}, {0x49, 1}, {0x4A, 3}, {0x4D, 0x400000}, {0x4E, 0}, {0x4F, 3}, {0x1D, 1}} {
		p = append(p, set(x[0], x[1])...)
	}
	c = load(t, b, append(p, idle, imm(3, 42), idle)...)
	c.write48(0x20044, 0x0B<<40|true_) // the interrupt's return
	c.Run(1000)
	if c.Mem[1][0] != 1 || c.Mem[1][2] != 3 || c.R[3] != 42 || c.dmaStatus != 0 {
		t.Errorf("DMA: %v, R3 = %d, status %x", c.Mem[1][:3], c.R[3], c.dmaStatus)
	}
}

func TestBanks(t *testing.T) {
	c := run(t, imm(0, 1), imm(0x10, 2),
		0x14<<40|0xB<<32|m1AltR0|m1Alt0to3, // set MODE1 bits
		nop, imm(0, 3), imm(0x10, 4),
		0x14<<40|1<<37|0xB<<32|m1AltR0|m1Alt0to3, nop, nop)
	if c.R[0] != 1 || c.altR[0] != 3 || c.D[0].I != 2 || c.altD[0].I != 4 {
		t.Errorf("R0 = %d/%d, I0 = %d/%d", c.R[0], c.altR[0], c.D[0].I, c.altD[0].I)
	}
}

func BenchmarkRun(b *testing.B) {
	c := New(&board{})
	c.Halted = false
	c.write48(0x20004, loopN(0xFFFF, 2))
	c.write48(0x20005, 0x01<<40|true_|1<<22|0x33<<16|1<<12|2<<8)
	c.write48(0x20006, 1<<45|1<<41|1<<30|0x81<<12)
	c.write48(0x20007, jump(always, 0x20004))
	c.Run(b.N)
}
