package z8002

import "testing"

// ram is 64 KB of memory.
type ram [0x10000]byte

func (m *ram) ReadW(a uint16) uint16 { return uint16(m[a])<<8 | uint16(m[a+1]) }
func (m *ram) WriteW(a, v uint16)    { m[a], m[a+1] = byte(v>>8), byte(v) }
func (m *ram) WriteB(a uint16, v byte) {
	m[a] = v
}
func (m *ram) In(uint16) uint16 { return 0 }
func (m *ram) Out(_, _ uint16)  {}

func (m *ram) put(a uint16, ws ...uint16) {
	for i, w := range ws {
		m.WriteW(a+uint16(2*i), w)
	}
}

// boot is a processor in system mode about to run prog.
func boot(prog ...uint16) (*CPU, *ram) {
	m := &ram{}
	m.put(2, System, 0x100)
	m.put(0x100, prog...)
	c := New(m)
	c.R[15] = 0x8000
	return c, m
}

// TestProgram: sums, a loop, a call, a product and a block move.
func TestProgram(t *testing.T) {
	c, m := boot(
		0x2101, 0x7FFF, // LD R1,#7FFF
		0x2102, 0x0001, // LD R2,#1
		0x8121,         // ADD R1,R2
		0xDFF7,         // CALR 11E
		0x2103, 0x0005, // LD R3,#5
		0xA940,         // INC R4,#1
		0xF382,         // DJNZ R3 to the INC
		0x2107, 0xFFFE, // LD R7,#-2
		0x1906, 0x0003, // MULT RR6,#3
		0x7A00, // HALT
	)
	m.put(0x11E,
		0x2108, 0x2000, // LD R8,#2000
		0x2109, 0x3000, // LD R9,#3000
		0x210A, 0x0003, // LD R10,#3
		0xBB81, 0x0A90, // LDIR @R9,@R8,R10
		0x9E08) // RET
	m.put(0x2000, 0x1234, 0x5678, 0x9ABC, 0xDEF0)
	for i := 0; i < 3; i++ {
		c.Step()
	}
	if c.R[1] != 0x8000 || c.FCW&(FlagC|FlagZ|FlagS|FlagV) != FlagS|FlagV {
		t.Errorf("7FFF+1 = %04x, flags %04x", c.R[1], c.FCW)
	}
	for i := 0; i < 100 && !c.Halted; i++ {
		c.Step()
	}
	if !c.Halted || c.R[15] != 0x8000 {
		t.Fatalf("stopped at %04x, stack %04x", c.PC, c.R[15])
	}
	if c.R[4] != 5 {
		t.Errorf("%d turns of the loop", c.R[4])
	}
	if v := c.rl(6); v != 0xFFFFFFFA {
		t.Errorf("-2 x 3 = %08x", v)
	}
	if m.ReadW(0x3004) != 0x9ABC || m.ReadW(0x3006) != 0 || c.R[10] != 0 {
		t.Errorf("moved %04x %04x, %d to go", m.ReadW(0x3004), m.ReadW(0x3006), c.R[10])
	}
}

// TestInterrupt: the line is taken once it's enabled, and IRET goes back.
func TestInterrupt(t *testing.T) {
	c, m := boot(0x7C06, 0xE8FF) // EI NVI; JR to itself
	m.put(psNVI, System, 0x200)
	m.put(0x200, 0xA950, 0x7B00) // INC R5,#1; IRET
	c.NVI = true
	c.Step()
	c.Step()
	if c.PC != 0x200 || c.FCW&NVIE != 0 || c.R[15] != 0x7FFA {
		t.Fatalf("at %04x, FCW %04x, stack %04x", c.PC, c.FCW, c.R[15])
	}
	c.NVI = false
	c.Step()
	c.Step()
	if c.PC != 0x102 || c.FCW&NVIE == 0 || c.R[15] != 0x8000 || c.R[5] != 1 {
		t.Errorf("back at %04x, FCW %04x, stack %04x", c.PC, c.FCW, c.R[15])
	}
}
