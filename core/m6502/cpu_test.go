package m6502

import "testing"

type ram [65536]byte

func (r *ram) Read(a uint16) byte     { return r[a] }
func (r *ram) Write(a uint16, v byte) { r[a] = v }

// run loads prog at 0x200, runs until it reaches the BRK at its end and
// returns the processor.
func run(t *testing.T, prog ...byte) (*CPU, *ram) {
	t.Helper()
	m := &ram{}
	copy(m[0x200:], prog)
	m[0xfffc], m[0xfffd] = 0x00, 0x02
	m[0xfffe], m[0xffff] = 0x00, 0xff // BRK lands on a JMP-to-self
	m[0xff00], m[0xff01], m[0xff02] = 0x4c, 0x00, 0xff
	c := New(m)
	c.Reset()
	for i := 0; i < 10000 && c.PC != 0xff00; i++ {
		c.step()
	}
	if c.PC != 0xff00 {
		t.Fatalf("did not finish, PC %04x", c.PC)
	}
	return c, m
}

func TestADCBinary(t *testing.T) {
	c, _ := run(t, 0x18, 0xa9, 0x50, 0x69, 0x50, 0x00) // CLC; LDA #$50; ADC #$50
	if c.A != 0xa0 || c.P&FlagV == 0 || c.P&FlagN == 0 || c.P&FlagC != 0 {
		t.Fatalf("A %02x P %02x", c.A, c.P)
	}
	c, _ = run(t, 0x38, 0xa9, 0x50, 0xe9, 0xb0, 0x00) // SEC; LDA #$50; SBC #$B0
	if c.A != 0xa0 || c.P&FlagV == 0 || c.P&FlagC != 0 {
		t.Fatalf("sbc A %02x P %02x", c.A, c.P)
	}
}

func TestDecimal(t *testing.T) {
	c, _ := run(t, 0xf8, 0x18, 0xa9, 0x58, 0x69, 0x46, 0x00) // 58+46 = 104
	if c.A != 0x04 || c.P&FlagC == 0 {
		t.Fatalf("A %02x P %02x", c.A, c.P)
	}
	c, _ = run(t, 0xf8, 0x38, 0xa9, 0x40, 0xe9, 0x13, 0x00) // 40-13 = 27
	if c.A != 0x27 || c.P&FlagC == 0 {
		t.Fatalf("A %02x P %02x", c.A, c.P)
	}
}

func TestJSRAndIndirect(t *testing.T) {
	// JSR $0210; BRK ... at $0210: LDX #$05; loop: DEX; BNE loop; RTS
	p := make([]byte, 0x20)
	copy(p, []byte{0x20, 0x10, 0x02, 0x00})
	copy(p[0x10:], []byte{0xa2, 0x05, 0xca, 0xd0, 0xfd, 0x60})
	c, _ := run(t, p...)
	if c.X != 0 || c.S != 0xfd-3 { // BRK pushed 3
		t.Fatalf("X %d S %02x", c.X, c.S)
	}
	// JMP ($02FF) takes its high byte from $0200 (the page bug).
	m := &ram{}
	m[0xfffc], m[0xfffd] = 0x00, 0x03
	copy(m[0x300:], []byte{0x6c, 0xff, 0x02})
	m[0x2ff], m[0x200], m[0x300+0x100] = 0x34, 0x12, 0x56
	cc := New(m)
	cc.Reset()
	cc.step()
	if cc.PC != 0x1234 {
		t.Fatalf("JMP ind PC %04x", cc.PC)
	}
}

func TestIndirectY(t *testing.T) {
	// LDA #$77; LDY #$03; set ($10) = $0400; STA ($10),Y; LDA $0403 -> X via TAX
	c, m := run(t, 0xa9, 0x00, 0x85, 0x10, 0xa9, 0x04, 0x85, 0x11, 0xa9, 0x77, 0xa0, 0x03, 0x91, 0x10, 0x00)
	if m[0x403] != 0x77 || c.Y != 3 {
		t.Fatalf("mem %02x", m[0x403])
	}
}

func TestIRQ(t *testing.T) {
	m := &ram{}
	m[0xfffc], m[0xfffd] = 0x00, 0x02
	m[0xfffe], m[0xffff] = 0x00, 0x03
	copy(m[0x200:], []byte{0x58, 0x4c, 0x01, 0x02}) // CLI; JMP self
	copy(m[0x300:], []byte{0xe6, 0x20, 0x40})       // INC $20; RTI
	c := New(m)
	c.Reset()
	c.Run(20)
	c.IRQLine = true
	c.Run(10)
	c.IRQLine = false
	c.Run(20)
	if m[0x20] == 0 || c.P&FlagI != 0 {
		t.Fatalf("irq count %d P %02x", m[0x20], c.P)
	}
}
