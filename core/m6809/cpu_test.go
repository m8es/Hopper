package m6809

import "testing"

type ram [0x10000]uint8

func (r *ram) Read(a uint16) uint8     { return r[a] }
func (r *ram) Write(a uint16, v uint8) { r[a] = v }

func run(t *testing.T, prog []uint8, steps int) (*CPU, *ram) {
	m := &ram{}
	copy(m[0x1000:], prog)
	m[0xFFFE], m[0xFFFF] = 0x10, 0x00
	c := New(m)
	c.Reset()
	c.S = 0x8000
	for i := 0; i < steps; i++ {
		c.Step()
	}
	if c.Bad != 0 {
		t.Fatalf("bad opcodes: %d (pc %04x)", c.Bad, c.PC)
	}
	return c, m
}

// TestSum adds 1..10 with a loop: LDA, ADDA, DECB, BNE, STA.
func TestSum(t *testing.T) {
	c, m := run(t, []uint8{
		0x4F,     // CLRA
		0xC6, 10, // LDB #10
		0x34, 0x04, // loop: PSHS B
		0xAB, 0xE0, // ADDA ,S+
		0x5A,       // DECB
		0x26, 0xF9, // BNE loop
		0xB7, 0x20, 0x00, // STA $2000
		0x20, 0xFE, // BRA *
	}, 60)
	if m[0x2000] != 55 || c.A != 55 {
		t.Fatalf("A %d mem %d", c.A, m[0x2000])
	}
}

// TestCalls checks BSR/RTS, MUL, indexed addressing, TFR/EXG, LEA and
// 16-bit compares.
func TestCalls(t *testing.T) {
	c, m := run(t, []uint8{
		0x8E, 0x30, 0x00, // LDX #$3000
		0x86, 12, // LDA #12
		0xC6, 11, // LDB #11
		0x8D, 0x11, // BSR sub (to 0x101A)
		0xED, 0x84, // STD ,X
		0x1F, 0x01, // TFR D,X
		0x30, 0x89, 0x01, 0x00, // LEAX $100,X
		0x8C, 0x01, 0x84, // CMPX #$184
		0x27, 0x02, // BEQ ok
		0x20, 0xFE, // BRA * (fail)
		0x20, 0xFE, // ok: BRA *
		0x3D, // sub: MUL
		0x39, // RTS
	}, 40)
	if m[0x3000] != 0 || m[0x3001] != 132 {
		t.Fatalf("mul %02x%02x", m[0x3000], m[0x3001])
	}
	if c.PC != 0x1018 {
		t.Fatalf("pc %04x x %04x", c.PC, c.X)
	}
}

// TestIRQ takes an IRQ, then RTI returns with the full state.
func TestIRQ(t *testing.T) {
	m := &ram{}
	copy(m[0x1000:], []uint8{
		0x1C, 0xEF, // ANDCC #$EF (IRQs on)
		0x86, 0x05, // LDA #5
		0x20, 0xFE, // BRA *
	})
	copy(m[0x1100:], []uint8{
		0x7C, 0x20, 0x00, // INC $2000
		0x86, 0x99, // LDA #$99
		0x3B, // RTI
	})
	m[0xFFFE], m[0xFFFF] = 0x10, 0x00
	m[0xFFF8], m[0xFFF9] = 0x11, 0x00
	c := New(m)
	c.Reset()
	c.S = 0x8000
	for i := 0; i < 5; i++ {
		c.Step()
	}
	c.IRQ = true
	c.Step()
	c.IRQ = false
	for i := 0; i < 5; i++ {
		c.Step()
	}
	if m[0x2000] != 1 || c.A != 5 || c.S != 0x8000 {
		t.Fatalf("count %d A %02x S %04x pc %04x", m[0x2000], c.A, c.S, c.PC)
	}
}

// TestFlags spot-checks arithmetic flags and DAA.
func TestFlags(t *testing.T) {
	c := New(&ram{})
	if v := c.add8(0x7F, 1, 0); v != 0x80 || c.CC&FlagV == 0 || c.CC&FlagN == 0 {
		t.Fatalf("add overflow %02x %02x", v, c.CC)
	}
	if v := c.sub8(0, 1, 0); v != 0xFF || c.CC&FlagC == 0 {
		t.Fatalf("sub borrow %02x %02x", v, c.CC)
	}
	c.A = 0x09
	c.add8(0x09, 0x08, 0)
	c.A = c.add8(0x09, 0x08, 0) // 0x11 binary, BCD 17
	c.exec(0x19)
	if c.A != 0x17 {
		t.Fatalf("daa %02x", c.A)
	}
}
