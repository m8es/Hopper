package mcs48

import "testing"

type board struct {
	rom    [0x1000]byte
	x      [256]byte
	p1, p2 byte // what the outside drives
	out    [3]byte
	t      [2]bool
}

func (b *board) Fetch(a uint16) byte { return b.rom[a] }
func (b *board) In(p int) byte {
	if p == 1 {
		return b.p1
	}
	return b.p2
}
func (b *board) Out(p int, v byte) { b.out[p] = v }
func (b *board) ReadX(a byte) byte { return b.x[a] }
func (b *board) WriteX(a, v byte)  { b.x[a] = v }
func (b *board) T(n int) bool      { return b.t[n] }

func run(steps int, code ...byte) (*MCS48, *board) {
	b := &board{p1: 0xFF, p2: 0xFF}
	copy(b.rom[:], code)
	c := New(64, b)
	for i := 0; i < steps; i++ {
		c.Step()
	}
	return c, b
}

func TestArith(t *testing.T) {
	// MOV A,#38; ADD A,#45; DA A
	c, _ := run(3, 0x23, 0x38, 0x03, 0x45, 0x57)
	if c.A != 0x83 || c.PSW&flagC != 0 {
		t.Errorf("38+45 = %02x, PSW %02x", c.A, c.PSW)
	}
	// MOV A,#81; CLR C; RLC A; RRC A; RRC A
	c, _ = run(5, 0x23, 0x81, 0x97, 0xF7, 0x67, 0x67)
	if c.A != 0x40 || c.PSW&flagC == 0 {
		t.Errorf("rotated to %02x, PSW %02x", c.A, c.PSW)
	}
	// MOV R0,#20; MOV @R0,#5A; MOV A,#C3; XCHD A,@R0
	c, _ = run(4, 0xB8, 0x20, 0xB0, 0x5A, 0x23, 0xC3, 0x30)
	if c.A != 0xCA || c.Mem[0x20] != 0x53 {
		t.Errorf("XCHD: %02x and %02x", c.A, c.Mem[0x20])
	}
}

func TestBanksAndCalls(t *testing.T) {
	b := &board{}
	copy(b.rom[:], []byte{0xF5, 0x34, 0x23, 0xE5, 0x04, 0x40}) // SEL MB1; CALL 123; SEL MB0; JMP 040
	copy(b.rom[0x923:], []byte{0xD5, 0xB9, 0x77, 0x83})        // SEL RB1; MOV R1,#77; RET
	c := New(64, b)
	for i := 0; i < 7; i++ {
		c.Step()
	}
	if c.PC != 0x040 || c.Mem[25] != 0x77 || c.PSW&7 != 0 {
		t.Errorf("PC %03x, R1' %02x, PSW %02x", c.PC, c.Mem[25], c.PSW)
	}
	// a branch at the end of a page goes by the page of its second byte
	copy(b.rom[0x0FF:], []byte{0xC6, 0x34})
	c.PC, c.A = 0x0FF, 0
	if c.Step(); c.PC != 0x134 {
		t.Errorf("JZ over a page's end went to %03x", c.PC)
	}
}

func TestInterrupts(t *testing.T) {
	b := &board{}
	copy(b.rom[:], []byte{0x04, 0x10, 0, 0x1F, 0x93, 0, 0, 0x1E, 0x93}) // 3: INC R7; RETR   7: INC R6; RETR
	copy(b.rom[0x10:], []byte{0x23, 0xFE, 0x62, 0x25, 0x55, 0x05, 0x04, 0x16})
	c := New(64, b)
	n := 0
	for n < 200 {
		n += c.Step()
	}
	if c.Mem[6] != 1 || c.Mem[7] != 0 {
		t.Errorf("%d timer and %d outside interrupts", c.Mem[6], c.Mem[7])
	}
	c.SetINT(true)
	for c.Mem[7] < 3 { // for as long as the pin is low
		c.Step()
	}
	c.SetINT(false)
	for i := 0; i < 10; i++ {
		c.Step()
	}
	if c.Mem[7] > 4 || c.inIRQ {
		t.Error("still interrupted")
	}
}

func TestPorts(t *testing.T) {
	// MOV A,#F0; OUTL P1,A; IN A,P1; ANL P2,#7F; MOV R0,#12; MOVX @R0,A
	b := &board{p1: 0x3C, p2: 0xFF}
	copy(b.rom[:], []byte{0x23, 0xF0, 0x39, 0x09, 0x9A, 0x7F, 0xB8, 0x12, 0x90})
	c := New(64, b)
	for i := 0; i < 6; i++ {
		c.Step()
	}
	if c.A != 0x30 || b.out[1] != 0xF0 || b.out[2] != 0x7F || b.x[0x12] != 0x30 {
		t.Errorf("A %02x, ports %02x %02x, bus %02x", c.A, b.out[1], b.out[2], b.x[0x12])
	}
}
