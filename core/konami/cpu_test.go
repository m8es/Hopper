package konami

import "testing"

type ram struct {
	m     [0x10000]uint8
	lines uint8
}

func (r *ram) Read(a uint16) uint8     { return r.m[a] }
func (r *ram) Write(a uint16, v uint8) { r.m[a] = v }
func (r *ram) Lines(v uint8)           { r.lines = v }

// run runs steps instructions of prog at 8000, with the stack at 1000.
func run(t *testing.T, steps int, prog ...uint8) (*CPU, *ram) {
	t.Helper()
	r := &ram{}
	copy(r.m[0x8000:], prog)
	r.m[0xFFFE] = 0x80
	c := New(r)
	c.Reset()
	c.S = 0x1000
	for range steps {
		c.Step()
	}
	if c.Bad != 0 {
		t.Fatalf("a bad opcode at %04X", c.BadAt)
	}
	return c, r
}

func TestArith(t *testing.T) {
	for _, x := range []struct {
		name string
		prog []uint8
		n    int
		d    uint16
		cc   uint8 // of N Z V C
	}{
		{"add with overflow", []uint8{0x10, 0x7F, 0x14, 0x01}, 2, 0x8000, FlagN | FlagV},
		{"subtract with borrow", []uint8{0x11, 0x01, 0x1D, 0x02}, 2, 0x00FF, FlagN | FlagC},
		{"load clears V", []uint8{0x10, 0x7F, 0x14, 0x01, 0x11, 0x00}, 3, 0x8000, FlagZ},
		{"and", []uint8{0x10, 0xF0, 0x24, 0x3C}, 2, 0x3000, 0},
		{"compare", []uint8{0x10, 0x05, 0x34, 0x05}, 2, 0x0500, FlagZ},
		{"add words", []uint8{0x40, 0x12, 0x34, 0x54, 0xF0, 0x00}, 2, 0x0234, FlagC},
		{"shift D right by 4", []uint8{0x40, 0x12, 0x38, 0xB8, 4}, 2, 0x0123, FlagC},
		{"shift D right, signed", []uint8{0x40, 0x80, 0x00, 0xBC, 3}, 2, 0xF000, FlagN},
		{"shift D left by 8", []uint8{0x40, 0x01, 0x80, 0xBE, 8}, 2, 0x8000, FlagN | FlagC},
		{"negate A", []uint8{0x10, 0x01, 0x86}, 2, 0xFF00, FlagN | FlagC},
		{"complement B", []uint8{0x11, 0x0F, 0x84}, 2, 0x00F0, FlagN | FlagC},
		{"rotate A left", []uint8{0x3D, 0x01, 0x10, 0x40, 0xA0}, 3, 0x8100, FlagN | FlagV},
		{"absolute D", []uint8{0x40, 0xFF, 0xFE, 0xCE}, 2, 0x0002, FlagC},
		{"multiply", []uint8{0x40, 0x10, 0x18, 0xB3}, 2, 0x0180, FlagC},
		{"decimal", []uint8{0x10, 0x19, 0x14, 0x28, 0xB1}, 3, 0x4700, 0},
	} {
		c, _ := run(t, x.n, x.prog...)
		if c.D() != x.d || c.CC&nzvc != x.cc {
			t.Errorf("%s: %04X with flags %X, not %04X with %X", x.name, c.D(), c.CC&nzvc, x.d, x.cc)
		}
	}
}

func TestWide(t *testing.T) {
	c, _ := run(t, 3, 0x42, 0x12, 0x34, 0x44, 0x56, 0x78, 0xB4)
	if c.X != 0x0626 || c.Y != 0x0060 {
		t.Errorf("1234 x 5678 is %04X%04X", c.X, c.Y)
	}
	c, _ = run(t, 3, 0x42, 0x12, 0x34, 0x11, 0x0A, 0xB5)
	if c.X != 0x1D2 || c.B != 0 {
		t.Errorf("1234 / A is %04X and %02X over", c.X, c.B)
	}
}

func TestIndexed(t *testing.T) {
	c, r := run(t, 9,
		0x42, 0x20, 0x00, // LDX #2000
		0x40, 0xAB, 0xCD, // LDD #ABCD
		0x58, 0x21, // STD ,X++
		0x3A, 0x20, // STA ,X+
		0x3B, 0x24, 0xFF, // STB -1,X
		0x59, 0x07, 0x30, 0x00, // STX 3000
		0x3A, 0x0F, 0x30, 0x00, // STA [3000]
		0x3B, 0xC4, 0x40, // STB <40
		0x08, 0x23) // LEAX ,--X
	if r.m[0x2000] != 0xAB || r.m[0x2001] != 0xCD || r.m[0x2002] != 0xCD || r.m[0x2003] != 0xAB || r.m[0x40] != 0xCD {
		t.Errorf("memory % X and %02X", r.m[0x2000:0x2004], r.m[0x40])
	}
	if c.X != 0x2001 {
		t.Errorf("X is %04X", c.X)
	}
}

func TestBlocks(t *testing.T) {
	c, r := run(t, 9,
		0x38, 0x5A, // SETLINES #5A
		0x42, 0x20, 0x00, 0x46, 0x00, 0x03, 0x40, 0x11, 0x22, 0xD0, // three words of 1122 at 2000
		0x42, 0x30, 0x00, 0x44, 0x20, 0x01, 0x46, 0x00, 0x04, 0xB6) // and four bytes from 2001 to 3000
	if r.lines != 0x5A || r.m[0x2005] != 0x22 || r.m[0x2006] != 0 || r.m[0x3000] != 0x22 || r.m[0x3003] != 0x11 || r.m[0x3004] != 0 {
		t.Errorf("lines %02X, % X, % X", r.lines, r.m[0x2000:0x2007], r.m[0x3000:0x3005])
	}
	if c.U != 0 || c.X != 0x3004 || c.Y != 0x2005 {
		t.Errorf("U %04X X %04X Y %04X", c.U, c.X, c.Y)
	}
}

func TestFlow(t *testing.T) {
	c, r := run(t, 16, // 1, 3 x 2, the call's 3, and the end
		0x11, 0x03, // LDB #3
		0x89,       // INCA
		0xAC, 0xFD, // DECB; BNE to it
		0xAA, 0x02, // BSR
		0x60, 0xFE, // BRA *
		0x0C, 0x06, // PSHS A,B
		0x10, 0x00, // LDA #0
		0x0E, 0x06, // PULS A,B
		0x8F) // RTS
	if c.A != 3 || c.S != 0x1000 || c.PC != 0x8007 {
		t.Errorf("A %02X S %04X PC %04X", c.A, c.S, c.PC)
	}
	if r.m[0xFFE] != 0x80 || r.m[0xFFF] != 0x07 {
		t.Error("the return address isn't on the stack")
	}
}

func TestInterrupts(t *testing.T) {
	c, r := run(t, 1, 0x3C, 0xAF, 0x60, 0xFE) // ANDCC #AF; BRA *
	copy(r.m[0x9000:], []uint8{0x89, 0x9F})   // INCA; RTI
	r.m[0xFFF6], r.m[0xFFF8] = 0x90, 0x90
	c.FIRQ = true
	c.Step()
	if c.S != 0x0FFD || c.CC&(FlagI|FlagF|FlagE) != FlagI|FlagF {
		t.Errorf("FIRQ: S %04X CC %02X", c.S, c.CC)
	}
	c.FIRQ = false
	c.Step()
	c.Step()
	if c.A != 1 || c.PC != 0x8002 || c.S != 0x1000 {
		t.Errorf("after it: A %02X PC %04X S %04X", c.A, c.PC, c.S)
	}
	c.IRQ = true
	c.Step()
	c.Step()
	c.IRQ = false
	if c.S != 0x0FF4 || c.CC&FlagE == 0 {
		t.Errorf("IRQ: S %04X CC %02X", c.S, c.CC)
	}
	c.Step()
	if c.A != 1 || c.PC != 0x8002 || c.S != 0x1000 { // A came back
		t.Errorf("after it: A %02X PC %04X S %04X", c.A, c.PC, c.S)
	}
}
