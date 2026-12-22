package z80

import (
	"os"
	"strings"
	"testing"
)

type ram struct {
	m   [65536]byte
	out []byte
}

func (r *ram) Read(a uint16) byte     { return r.m[a] }
func (r *ram) Write(a uint16, v byte) { r.m[a] = v }
func (r *ram) In(p uint16) byte       { return byte(p >> 8) }
func (r *ram) Out(p uint16, v byte)   { r.out = append(r.out, v) }

func run(t *testing.T, code []byte, steps int) (*CPU, *ram) {
	t.Helper()
	r := &ram{}
	copy(r.m[:], code)
	c := New(r)
	for i := 0; i < steps && !c.Halted; i++ {
		c.Step()
	}
	return c, r
}

// TestArith checks a few results whose flags the Zilog manual spells out.
func TestArith(t *testing.T) {
	// LD A,0x7F; ADD A,1 -> 0x80, S, H, PV (overflow), not C
	c, _ := run(t, []byte{0x3E, 0x7F, 0xC6, 0x01, 0x76}, 10)
	if c.A != 0x80 || c.F&(FlagS|FlagH|FlagPV|FlagC|FlagZ|FlagN) != FlagS|FlagH|FlagPV {
		t.Errorf("ADD: A %02x F %02x", c.A, c.F)
	}
	// LD A,0x15; ADD A,0x27; DAA -> 0x42
	c, _ = run(t, []byte{0x3E, 0x15, 0xC6, 0x27, 0x27, 0x76}, 10)
	if c.A != 0x42 {
		t.Errorf("DAA: A %02x", c.A)
	}
	// LD A,0; SUB 1 -> 0xFF, S, H, N, C
	c, _ = run(t, []byte{0x3E, 0x00, 0xD6, 0x01, 0x76}, 10)
	if c.A != 0xFF || c.F&(FlagS|FlagH|FlagN|FlagC|FlagZ|FlagPV) != FlagS|FlagH|FlagN|FlagC {
		t.Errorf("SUB: A %02x F %02x", c.A, c.F)
	}
	// LD HL,0x7FFF; LD BC,1; OR A; ADC HL,BC -> 0x8000 with overflow
	c, _ = run(t, []byte{0x21, 0xFF, 0x7F, 0x01, 0x01, 0x00, 0xB7, 0xED, 0x4A, 0x76}, 10)
	if c.HL() != 0x8000 || c.F&FlagPV == 0 || c.F&FlagS == 0 {
		t.Errorf("ADC HL: %04x F %02x", c.HL(), c.F)
	}
}

// TestLoopsAndCalls runs a little program: sum 1..10 with DJNZ through a
// subroutine, and an LDIR copy.
func TestLoopsAndCalls(t *testing.T) {
	code := []byte{
		0x31, 0x00, 0xF0, // LD SP,F000
		0x06, 0x0A, // LD B,10
		0xAF,             // XOR A
		0xCD, 0x20, 0x00, // CALL 0020
		0x10, 0xFB, // DJNZ -5
		0x32, 0x00, 0x80, // LD (8000),A
		0x21, 0x00, 0x80, // LD HL,8000
		0x11, 0x01, 0x80, // LD DE,8001
		0x01, 0x04, 0x00, // LD BC,4
		0xED, 0xB0, // LDIR
		0x76, // HALT
	}
	sub := []byte{0x80, 0xC9} // ADD A,B; RET
	r := &ram{}
	copy(r.m[:], code)
	copy(r.m[0x20:], sub)
	c := New(r)
	for i := 0; i < 1000 && !c.Halted; i++ {
		c.Step()
	}
	if r.m[0x8000] != 55 || r.m[0x8004] != 55 {
		t.Errorf("sum %d, copy %d", r.m[0x8000], r.m[0x8004])
	}
}

// TestIndexed checks (IX+d) addressing, DD CB, and the undocumented
// halves of IX.
func TestIndexed(t *testing.T) {
	code := []byte{
		0xDD, 0x21, 0x00, 0x90, // LD IX,9000
		0xDD, 0x36, 0x05, 0x81, // LD (IX+5),81
		0xDD, 0xCB, 0x05, 0x06, // RLC (IX+5) -> 03, C
		0xDD, 0x7E, 0x05, // LD A,(IX+5)
		0xDD, 0x26, 0x12, // LD IXH,12
		0xDD, 0x7C, // LD A,IXH (A = 12)
		0x76,
	}
	c, r := run(t, code, 100)
	if r.m[0x9005] != 0x03 || c.F&FlagC == 0 || c.A != 0x12 || c.IX != 0x1200 {
		t.Errorf("mem %02x F %02x A %02x IX %04x", r.m[0x9005], c.F, c.A, c.IX)
	}
}

// TestInterrupts: IM 1 and IM 2, and EI's one-instruction delay.
func TestInterrupts(t *testing.T) {
	r := &ram{}
	copy(r.m[:], []byte{0x31, 0x00, 0xF0, 0xED, 0x5E, 0x3E, 0x40, 0xED, 0x47, 0xFB, 0x00, 0x18, 0xFE}) // SP; IM 2; LD A,40; LD I,A; EI; NOP; JR $
	r.m[0x4010], r.m[0x4011] = 0x00, 0x30
	r.m[0x3000] = 0x76
	c := New(r)
	for i := 0; i < 5; i++ {
		c.Step()
	}
	c.IRQ, c.IRQData = true, 0x10
	c.Step() // EI just ran: the NOP first
	if c.PC != 0x0B {
		t.Fatalf("EI delay: PC %04x", c.PC)
	}
	c.Step()
	if c.PC != 0x3000 || c.IFF1 {
		t.Fatalf("IM 2: PC %04x", c.PC)
	}
}

// TestZEX runs ZEXDOC or ZEXALL (Frank Cringle's instruction exerciser, a
// CP/M program) when Z80ZEX names the .COM file.
func TestZEX(t *testing.T) {
	p := os.Getenv("Z80ZEX")
	if p == "" {
		t.Skip("set Z80ZEX to zexdoc.com or zexall.com")
	}
	prog, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	r := &ram{}
	copy(r.m[0x100:], prog)
	r.m[0] = 0x76               // warm boot: stop
	r.m[5] = 0xC9               // BDOS: handled below, then RET
	r.m[6], r.m[7] = 0x00, 0xF0 // top of memory for the program's stack
	c := New(r)
	c.PC = 0x100
	c.SP = 0xF000
	var out, all strings.Builder
	for !c.Halted {
		if c.PC == 5 {
			switch c.C {
			case 2:
				out.WriteByte(c.E)
			case 9:
				for a := c.DE(); r.m[a] != '$'; a++ {
					out.WriteByte(r.m[a])
				}
			}
			if s := out.String(); strings.Contains(s, "\n") {
				t.Log(strings.TrimRight(s, "\r\n"))
				all.WriteString(s)
				out.Reset()
			}
		}
		c.Step()
	}
	t.Log(out.String())
	if strings.Contains(all.String()+out.String(), "ERROR") {
		t.Error("the exerciser reported errors")
	}
}
