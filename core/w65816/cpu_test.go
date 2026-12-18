package w65816

import "testing"

type mem struct {
	b    [1 << 24]byte
	idle int
}

func (m *mem) Read(a uint32) byte     { return m.b[a] }
func (m *mem) Write(a uint32, v byte) { m.b[a] = v }
func (m *mem) Idle()                  { m.idle++ }

// run loads prog at $8000 in bank 0, runs n instructions and returns the CPU.
func run(t *testing.T, n int, prog ...byte) (*CPU, *mem) {
	t.Helper()
	m := &mem{}
	copy(m.b[0x8000:], prog)
	m.b[0xFFFC], m.b[0xFFFD] = 0x00, 0x80
	c := New(m)
	c.Reset()
	for i := 0; i < n; i++ {
		c.Step()
	}
	return c, m
}

func TestNativeSixteenBit(t *testing.T) {
	c, m := run(t, 7,
		0x18, 0xFB, // CLC; XCE (native)
		0xC2, 0x30, // REP #$30 (16-bit A, X, Y)
		0xA9, 0x34, 0x12, // LDA #$1234
		0x8D, 0x00, 0x20, // STA $2000
		0x69, 0xCC, 0xED, // ADC #$EDCC
	)
	if c.E || c.P&(FlagM|FlagX) != 0 {
		t.Fatalf("not in native 16-bit mode: E %v P %02x", c.E, c.P)
	}
	if m.b[0x2000] != 0x34 || m.b[0x2001] != 0x12 {
		t.Fatalf("stored %02x %02x", m.b[0x2000], m.b[0x2001])
	}
	// XCE left the carry set (the old E), so the sum is $1234+$EDCC+1
	if c.A != 0x0001 || c.P&FlagC == 0 || c.P&FlagZ != 0 {
		t.Fatalf("A %04x P %02x after $1234+$EDCC+1", c.A, c.P)
	}
}

func TestDecimal8(t *testing.T) {
	c, _ := run(t, 4, 0xF8, 0x18, 0xA9, 0x45, 0x69, 0x38) // SED CLC LDA #$45 ADC #$38
	if c.A&0xFF != 0x83 {
		t.Fatalf("$45+$38 in decimal = %02x, want 83", c.A&0xFF)
	}
}

func TestJSLRTL(t *testing.T) {
	m := &mem{}
	copy(m.b[0x8000:], []byte{0x22, 0x00, 0x90, 0x01, 0xEA}) // JSL $019000; NOP
	m.b[0x019000] = 0x6B                                      // RTL
	m.b[0xFFFC], m.b[0xFFFD] = 0x00, 0x80
	c := New(m)
	c.Reset()
	c.Step()
	if c.PB != 1 || c.PC != 0x9000 {
		t.Fatalf("JSL went to %02x:%04x", c.PB, c.PC)
	}
	c.Step()
	if c.PB != 0 || c.PC != 0x8004 {
		t.Fatalf("RTL came back to %02x:%04x", c.PB, c.PC)
	}
}

func TestMVN(t *testing.T) {
	m := &mem{}
	copy(m.b[0x8000:], []byte{0x18, 0xFB, 0xC2, 0x30, 0xA9, 0x02, 0x00, 0xA2, 0x00, 0x10, 0xA0, 0x00, 0x20, 0x54, 0x7E, 0x7E})
	copy(m.b[0x7E1000:], []byte{1, 2, 3})
	m.b[0xFFFC], m.b[0xFFFD] = 0x00, 0x80
	c := New(m)
	c.Reset()
	for i := 0; i < 20 && c.PC != 0x8010; i++ {
		c.Step()
	}
	if m.b[0x7E2000] != 1 || m.b[0x7E2002] != 3 || c.A != 0xFFFF || c.DB != 0x7E {
		t.Fatalf("MVN copied %v, A %04x DB %02x", m.b[0x7E2000:0x7E2003], c.A, c.DB)
	}
}
