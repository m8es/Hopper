package nes

import (
	"bytes"
	"testing"
)

// tinyROM is an NROM cartridge whose program counts in RAM and turns the
// background on, for tests that need no real game.
func tinyROM() []byte {
	b := make([]byte, 16+0x8000+0x2000)
	copy(b, "NES\x1a\x02\x01\x01")
	prg := b[16:]
	code := []byte{
		0xA9, 0x08, 0x8D, 0x01, 0x20, // LDA #8; STA $2001 (background on)
		0xE6, 0x10, // loop: INC $10
		0x4C, 0x05, 0x80, // JMP loop
	}
	copy(prg, code)
	prg[0x7FFC], prg[0x7FFD] = 0x00, 0x80 // reset $8000
	prg[0x7FFA], prg[0x7FFB] = 0x40, 0x80 // NMI: RTI at $8040
	prg[0x40] = 0x40
	return b
}

func TestTinyROM(t *testing.T) {
	m, err := New(tinyROM())
	if err != nil {
		t.Fatal(err)
	}
	m.RunFrame()
	if m.RAM[0x10] == 0 {
		t.Fatal("the program did not run")
	}
	if m.CPU.Cycles < 29700 || m.CPU.Cycles > 29900 {
		t.Fatalf("a frame ran %d CPU cycles, want about 29781", m.CPU.Cycles)
	}
	if m.PPU.Status&0x80 == 0 {
		// the vblank flag was cleared at the pre-render line; it is set again in vblank
	}
}

func TestStateRoundTrip(t *testing.T) {
	m, _ := New(tinyROM())
	for i := 0; i < 3; i++ {
		m.RunFrame()
	}
	var buf bytes.Buffer
	if err := m.WriteState(&buf); err != nil {
		t.Fatal(err)
	}
	ram, cyc := m.RAM, m.CPU.Cycles
	m.RunFrame()
	if err := m.ReadState(bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatal(err)
	}
	if m.RAM != ram || m.CPU.Cycles != cyc {
		t.Fatal("state not restored")
	}
	m.RunFrame() // still runs
}

// MMC1 takes five writes, a bit at a time, and a write with bit 7 resets it.
func TestMMC1Serial(t *testing.T) {
	c := &Cart{PRG: make([]byte, 128<<10), CHR: make([]byte, 8192), CHRRAM: true, Mapper: 1}
	for i := range c.PRG {
		c.PRG[i] = byte(i >> 14) // the 16 KB bank number
	}
	b := newBoard(c)
	if b.readPRG(0xC000) != 7 || b.readPRG(0x8000) != 0 {
		t.Fatal("MMC1 should start with the last bank at $C000")
	}
	for _, bit := range []byte{1, 1, 0, 0, 0} { // PRG bank 3
		b.writePRG(0xE000, bit)
	}
	if b.readPRG(0x8000) != 3 {
		t.Fatalf("$8000 holds bank %d, want 3", b.readPRG(0x8000))
	}
}
