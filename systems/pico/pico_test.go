package pico

import (
	"bytes"
	"testing"
)

// a tiny cartridge: vectors, then "moveq #1,d0 ; addq.l #1,d0 ; bra self-2"
func testROM() []byte {
	r := make([]byte, 0x400)
	r[2], r[3] = 0xFF, 0x00 // SSP $FF00.. (high word 0, low 0xFF00? keep in RAM)
	r[0], r[1] = 0x00, 0xFF
	r[4], r[5], r[6], r[7] = 0, 0, 0x02, 0x00
	copy(r[0x200:], []byte{0x70, 0x01, 0x52, 0x80, 0x60, 0xFC})
	return r
}

func TestPicoRunsAndStates(t *testing.T) {
	m, err := New(testROM())
	if err != nil {
		t.Fatal(err)
	}
	m.RunFrame()
	if m.CPU.D[0] < 2 {
		t.Fatalf("d0 %d", m.CPU.D[0])
	}
	var buf bytes.Buffer
	if err := m.WriteState(&buf); err != nil {
		t.Fatal(err)
	}
	d0 := m.CPU.D[0]
	m.RunFrame()
	if err := m.ReadState(bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatal(err)
	}
	if m.CPU.D[0] != d0 {
		t.Fatalf("restored d0 %d want %d", m.CPU.D[0], d0)
	}
	m.RunFrame()
}
