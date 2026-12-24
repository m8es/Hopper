package mb86234

import "testing"

type board struct {
	in, out []uint32
	io      [256]uint32
}

func (b *board) ReadIO(a uint16) uint32     { return b.io[a&255] }
func (b *board) WriteIO(a uint16, v uint32) { b.io[a&255] = v }
func (b *board) ReadRF(n uint32) uint32 {
	v := b.in[0]
	b.in = b.in[1:]
	return v
}
func (b *board) WriteRF(n, v uint32) { b.out = append(b.out, v) }
func (b *board) Ready(n uint32, write bool) bool {
	return write && len(b.out) < 2 || !write && len(b.in) > 0
}
func (b *board) Pin(n int) bool { return false }

const (
	rA, rB, rD, rP = 0x10, 0x13, 0x19, 0x1C
	rIn, rOut      = 0x21, 0x22
)

func imm(r, v uint32) uint32         { return (0x40+r)<<24 | v&0xFFFFFF }
func regs(f, to, from uint32) uint32 { return 7<<26 | f<<21 | 7<<18 | (6<<6|to)<<9 | from }
func load(f, to, a uint32) uint32    { return 7<<26 | f<<21 | 7<<18 | (3<<6|to)<<9 | a }
func store(f, from, a uint32) uint32 { return 7<<26 | f<<21 | 7<<18 | from<<9 | a }
func alu(f uint32) uint32            { return 0x0F<<26 | f<<20 | 1<<17 }
func brif(cond, a uint32) uint32     { return 0x2F<<26 | cond<<20 | a }

func run(t *testing.T, b *board, prog ...uint32) *CPU {
	t.Helper()
	c := New(b)
	copy(c.Prog[:], append(prog, brif(0x16, uint32(len(prog)))))
	c.Halted = false
	c.Run(1000)
	if c.Bad != 0 {
		t.Fatalf("bad instruction at %x", c.BadAt)
	}
	return c
}

func TestALU(t *testing.T) {
	f := func(v float32) uint32 { return f2u(v) }
	for _, tc := range []struct {
		name            string
		op, a, b, d     uint32
		p, wantD, wantP uint32
		flags           uint32
	}{
		{"and", 0x01, 0xF0, 0, 0xCC, 0, 0xC0, 0, 0},
		{"compare", 0x05, f(2), 0, f(1), 0, f(1), 0, stSGD},
		{"add", 0x06, f(2), 0, f(-2), 0, 0, 0, stZRD},
		{"multiply", 0x08, f(2), f(3), f(1), 0, f(1), f(6), stZRD}, // the flags stay
		{"multiply and add", 0x09, f(2), f(3), f(1), f(10), f(11), f(6), 0},
		{"multiply and subtract", 0x0A, f(2), f(3), f(1), f(10), f(-9), f(6), stSGD},
		{"to float", 0x0E, 0, 0, 0xFFFFFFFB, 0, f(-5), 0, stSGD},
		{"to integer", 0x0F, 0, 0, f(-2.5), 0, 0xFFFFFFFD, 0, stSGD},
		{"divide", 0x10, f(4), 0, f(1), 0, f(0.25), 0, 0},
		{"shift", 0x18, 0, 0, 0x80000000, 0, 0xF8000000, 0, stSGD},
		{"subtract integers", 0x1B, 7, 0, 5, 0, 0xFFFFFFFE, 0, stSGD},
	} {
		c := New(&board{})
		c.A, c.B, c.D, c.P, c.shift = tc.a, tc.b, tc.d, tc.p, 4
		c.exec(alu(tc.op))
		if c.D != tc.wantD || c.P != tc.wantP || c.ST&stALU != tc.flags || c.Bad != 0 {
			t.Errorf("%s: D %x P %x flags %x", tc.name, c.D, c.P, c.ST&stALU)
		}
	}
}

// The ALU works from the registers as they were before the move beside it.
func TestMoves(t *testing.T) {
	b := &board{}
	b.io[0x15] = 77
	c := run(t, b,
		imm(rA, 5), imm(rD, 3), imm(0x03, 0x20), imm(0x06, 2), // X1, I1
		store(0x1A, rA, 0x101), // [1+X1], X1 += I1; D = D + A
		regs(0x1A, rA, rD),     // A = D while D = D + A
		store(0, rD, 0x1BF),    // [B1+X1&7... ring, X1 -= 1
		imm(0x03, 0x10),
		7<<26|7<<18|(4<<6|rP)<<9|0x85, // P = IO[5+X1]
	)
	if c.RAM[0x21] != 5 || c.A != 8 || c.D != 13 || c.P != 77 || c.index[1] != 0x10 {
		t.Errorf("RAM %d A %d D %d P %d X1 %x", c.RAM[0x21], c.A, c.D, c.P, c.index[1])
	}
	// B0+X0 and B1+X1 at once, each stepping
	c = New(b)
	c.RAM[0x12], c.RAM[0x230] = 11, 22
	c.base, c.index = [2]uint16{0x10, 0x20}, [2]uint16{2, 0x10}
	c.exec(3<<18 | 0x181<<9 | 0x19F) // B from the second half, X1 += 1; X0 -= 1
	if c.A != 11 || c.B != 22 || c.index != [2]uint16{1, 0x11} {
		t.Errorf("A %d B %d X %v", c.A, c.B, c.index)
	}
}

func TestFlow(t *testing.T) {
	c := run(t, &board{},
		imm(rA, 1), imm(0x0C, 4), // C0 = 4
		alu(0x1A), brif(0x10, 2), // four times round
		0x0F<<26|2<<17|10, alu(0x1A), // and ten more
		brif(0x16, 9)|2<<17, brif(0x16, 7), 0, // call 9
		alu(0x1A), brif(0x16, 0)|5<<17, // return
	)
	if c.D != 15 {
		t.Errorf("D = %d, want 15", c.D)
	}
}

func TestHost(t *testing.T) {
	b := &board{}
	c := run(t, b, imm(rA, 1), regs(0, rD, rIn), alu(0x1A), regs(0, rOut, rD), brif(0x16, 1))
	if !c.Stalled || c.PC != 1 {
		t.Fatalf("not waiting at %x", c.PC)
	}
	b.in = []uint32{10, 20, 30}
	c.Run(1000)
	if !c.Stalled || c.PC != 3 || len(b.out) != 2 || b.out[1] != 21 || c.D != 31 {
		t.Errorf("at %x with %v", c.PC, b.out)
	}
}
