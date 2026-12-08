package pixter

import (
	"bytes"
	"testing"
)

func TestClassicStateRoundTrip(t *testing.T) {
	rom := make([]byte, 0x8000)
	// at 0xc000 (ROM offset 0x4000): INC $50; JMP $c000
	copy(rom[0x4000:], []byte{0xe6, 0x50, 0x4c, 0x00, 0xc0})
	rom[0x7ffc], rom[0x7ffd] = 0x00, 0xc0
	a := NewClassic(rom, nil, 2048)
	a.Run(5000)
	st := a.CaptureState()
	var buf bytes.Buffer
	st.WriteTo(&buf)
	st2, err := ReadState(&buf, false)
	if err != nil {
		t.Fatal(err)
	}
	b := NewClassic(rom, nil, 2048)
	if err := b.RestoreState(st2); err != nil {
		t.Fatal(err)
	}
	a.Run(1000)
	b.Run(1000)
	if a.ram[0x50] != b.ram[0x50] || a.ram[0x50] == 0 || a.CPU.PC != b.CPU.PC {
		t.Fatalf("after restore %02x/%04x, want %02x/%04x", b.ram[0x50], b.CPU.PC, a.ram[0x50], a.CPU.PC)
	}
	// a Color state does not load into a Classic
	c := NewColor(make([]byte, romLen), nil).CaptureState()
	if b.RestoreState(c) == nil {
		t.Fatal("a Pixter Color state loaded into a Classic")
	}
}
