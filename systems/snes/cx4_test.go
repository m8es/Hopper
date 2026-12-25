package snes

import (
	"bytes"
	"testing"
)

// cx4Machine is a console whose cartridge has a Cx4 with the program prog at
// its page 0, which is at bank 01.
func cx4Machine(t *testing.T, prog []uint16) *Machine {
	rom := make([]byte, 0x10000)
	copy(rom, testROM([]byte{0x80, 0xFE})) // BRA to itself
	rom[0x7FD6], rom[0x7FBF] = 0xF3, 0x10
	for i, op := range prog {
		rom[0x8000+2*i], rom[0x8001+2*i] = byte(op), byte(op>>8)
	}
	m, err := New(rom)
	if err != nil {
		t.Fatal(err)
	}
	if m.cx4 == nil {
		t.Fatal("the cartridge has no Cx4")
	}
	m.cx4Write(0x7F51, 1)
	m.cx4Write(0x7F49, 0x00) // the program is at 01:8000
	m.cx4Write(0x7F4A, 0x80)
	m.cx4Write(0x7F4B, 0x01)
	return m
}

func (m *Machine) cx4Go(t *testing.T) {
	m.cx4Write(0x7F4D, 0)
	m.cx4Write(0x7F4E, 0)
	m.cx4Write(0x7F4F, 0)
	if m.cx4Read(0x7F5E)&0x40 == 0 {
		t.Fatal("the chip doesn't run")
	}
	m.clock += 200000
	if m.cx4Read(0x7F5E)&0x40 != 0 {
		t.Fatal("the chip doesn't stop")
	}
}

func (m *Machine) cx4Reg(n uint16) uint32 {
	at := 0x7F80 + 3*n
	return uint32(m.cx4Read(at)) | uint32(m.cx4Read(at+1))<<8 | uint32(m.cx4Read(at+2))<<16
}

func TestCx4Program(t *testing.T) {
	m := cx4Machine(t, []uint16{
		0x6060, // LD A,R0
		0x9861, // MUL R1
		0x6002, // LD A,MULL
		0xE062, // ST R2,A
		0x6001, // LD A,MULH
		0xE063, // ST R3,A
		0x2809, // JSR 9
		0xE064, // ST R4,A
		0xFC00, // HALT
		0x6405, // 9: LD A,#5
		0x9407, // SUB A,#7
		0x2701, // SKIP if negative
		0x6400, // LD A,#0
		0xCC01, // ASR A,1
		0x3C00, // RTS
	})
	for i, v := range []byte{0xFE, 0xFF, 0xFF, 0x03, 0x00, 0x40} { // -2 and 0x400003
		m.cx4Write(0x7F80+uint16(i), v)
	}
	m.cx4Go(t)
	for n, want := range map[uint16]uint32{2: 0x7FFFFA, 3: 0xFFFFFF, 4: 0xFFFFFF} {
		if got := m.cx4Reg(n); got != want {
			t.Errorf("R%d is %06X, not %06X", n, got, want)
		}
	}
}

func TestCx4BusAndMemory(t *testing.T) {
	m := cx4Machine(t, []uint16{
		0x6260, // LD MAR,R0
		0x612E, // LD MDR,ROM: a byte sets out
		0x4000, // INC MAR
		0x1C00, // WAIT
		0x6003, // LD A,MDR
		0xE061, // ST R1,A
		0xE00C, // ST RAM,A
		0x6410, // LD A,#10
		0xE01C, // ST DPR,A
		0xEC02, // WRRAM 0,2
		0x7680, // RDROM 280+0
		0x7440, // RDROM 40: 1/64
		0x6008, // LD A,ROM
		0xE062, // ST R2,A
		0xFC00, // HALT
	})
	m.cx4Write(0x7F81, 0x80) // 01:8000, the program's first byte
	m.cx4Write(0x7F82, 0x01)
	m.cx4Go(t)
	if got := m.cx4Read(0x6012); got != 0x60 {
		t.Errorf("the byte is %02X, not 60", got)
	}
	if got := m.cx4Reg(2); got != 0x20000 {
		t.Errorf("1/64 is %06X", got)
	}
	// a block from the cartridge
	for i, v := range []byte{0x00, 0x80, 0x01, 30, 0, 0x00, 0x61, 0x00} {
		m.cx4Write(0x7F40+uint16(i), v)
	}
	if m.cx4Read(0x7F5E)&0x80 == 0 {
		t.Error("a transfer takes no time")
	}
	m.clock += 10000
	if m.cx4Read(0x7F5E)&0xC0 != 0 {
		t.Error("a transfer never ends")
	}
	if got := m.cx4.ram[0x100:0x11E]; !bytes.Equal(got, m.Cart.ROM[0x8000:0x801E]) {
		t.Errorf("the block is % X", got)
	}
}

func TestCx4State(t *testing.T) {
	m := cx4Machine(t, []uint16{0x8401, 0x0800}) // A counts up
	m.cx4Write(0x7F4F, 0)
	m.clock += 3000
	m.cx4Sync()
	var b bytes.Buffer
	if err := m.WriteState(&b); err != nil {
		t.Fatal(err)
	}
	was := *m.cx4
	m.clock += 5000
	m.cx4Sync()
	if m.cx4.a == was.a {
		t.Fatal("the program doesn't run")
	}
	if err := m.ReadState(&b); err != nil {
		t.Fatal(err)
	}
	if *m.cx4 != was {
		t.Error("the chip isn't as it was")
	}
}
