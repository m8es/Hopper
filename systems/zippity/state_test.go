package zippity

import (
	"bytes"
	"testing"
)

func TestStateRoundTrip(t *testing.T) {
	m := testMachine()
	m.RAM[0x123456] = 0x42
	m.SRAM[0x10] = 0x17
	m.Write(0xD0500000+0x1000, 4, 0x12345678)
	m.Write(spuBase+0xE04, 4, 0x7F)
	m.NAND[1*nandBlock+3] = 0x99
	m.nandBlocks[1] = true
	m.RunFrame()
	pc := m.CPU.R[15]
	var buf bytes.Buffer
	if err := m.SaveState(&buf); err != nil {
		t.Fatal(err)
	}
	n := testMachine()
	if err := n.LoadState(bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatal(err)
	}
	if n.RAM[0x123456] != 0x42 || n.SRAM[0x10] != 0x17 || n.NAND[1*nandBlock+3] != 0x99 {
		t.Fatal("memory not restored")
	}
	if n.CPU.R[15] != pc || n.ppu[0x1000/4] != 0x12345678 || n.Read(spuBase+0xE04, 4) != 0x7F || n.Frames() != m.Frames() {
		t.Fatal("machine state not restored")
	}
	n.RunFrame() // runs on
}
