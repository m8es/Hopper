package arcade

import (
	"bytes"
	"testing"
)

// A restored Pac-Man board goes on exactly as the one it was taken from.
func TestSnapshot(t *testing.T) {
	rs := Regions{"maincpu": make([]byte, 0x4000), "gfx1": make([]byte, 0x2000), "gfx2": make([]byte, 0x2000),
		"proms": make([]byte, 0x220), "sound": make([]byte, 0x200)}
	// LD HL,4000; loop: INC (HL); INC HL; RES 4,H; JR loop
	copy(rs["maincpu"], []byte{0x21, 0x00, 0x40, 0x34, 0x23, 0xCB, 0xA4, 0x18, 0xFA})
	mk := func() *pacman {
		g, err := newPacman(rs, 0)
		if err != nil {
			t.Fatal(err)
		}
		return g.(*pacman)
	}
	a, b := mk(), mk()
	for range 30 {
		a.RunFrame(Input{})
	}
	var f bytes.Buffer
	if err := WriteState(&f, "pacman", a.Snapshot(nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadState(bytes.NewReader(f.Bytes()), "other"); err == nil {
		t.Error("another game's state was taken")
	}
	s, err := ReadState(&f, "pacman")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Restore(s); err != nil {
		t.Fatal(err)
	}
	for range 30 {
		a.RunFrame(Input{})
		b.RunFrame(Input{})
	}
	if a.ram != b.ram || a.ram == [0x1000]byte{} || a.cpu.PC != b.cpu.PC || a.cpu.Cycles != b.cpu.Cycles {
		t.Error("the restored board went another way")
	}
	if err := b.Restore(s[:len(s)/2]); err == nil {
		t.Error("half a state was taken")
	}
}
