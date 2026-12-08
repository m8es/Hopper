package pixter

import (
	"bytes"
	"os"
	"testing"
)

// A state taken of a running console loads back into a fresh one and the
// two then run the same.
func TestStateRoundTrip(t *testing.T) {
	rom := make([]byte, romLen)
	// A tiny ARM program at the reset vector: count in r0 and store it to
	// external RAM forever.
	prog := []uint32{
		0xe3a01311, // mov r1, #0x44000000
		0xe2800001, // add r0, r0, #1
		0xe5810000, // str r0, [r1]
		0xeafffffc, // b back to the add
	}
	for i, w := range prog {
		rom[i*4], rom[i*4+1], rom[i*4+2], rom[i*4+3] = byte(w), byte(w>>8), byte(w>>16), byte(w>>24)
	}
	a := NewColor(rom, nil)
	a.Run(10000)
	st := a.CaptureState()
	var buf bytes.Buffer
	if _, err := st.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	st2, err := ReadState(&buf, false)
	if err != nil {
		t.Fatal(err)
	}
	b := NewColor(rom, nil)
	if err := b.RestoreState(st2); err != nil {
		t.Fatal(err)
	}
	a.Run(1000)
	b.Run(1000)
	if a.CPU.R[0] != b.CPU.R[0] || a.CPU.R[0] == 0 {
		t.Fatalf("after restore r0 %d, want %d", b.CPU.R[0], a.CPU.R[0])
	}
	if a.read8(0x44000000) != b.read8(0x44000000) {
		t.Fatal("RAM differs")
	}
}

func TestMultiStateRoundTrip(t *testing.T) {
	rom := make([]byte, mROMLen)
	prog := []uint32{
		0xe3a01202, // mov r1, #0x20000000
		0xe2800001, // add r0, r0, #1
		0xe5810000, // str r0, [r1]
		0xeafffffc, // b back to the add
	}
	for i, w := range prog {
		rom[i*4], rom[i*4+1], rom[i*4+2], rom[i*4+3] = byte(w), byte(w>>8), byte(w>>16), byte(w>>24)
	}
	a := NewMulti(rom, nil)
	a.Run(10000)
	var buf bytes.Buffer
	if _, err := a.CaptureState().WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	st, err := ReadState(&buf, false)
	if err != nil {
		t.Fatal(err)
	}
	b := NewMulti(rom, nil)
	if err := b.RestoreState(st); err != nil {
		t.Fatal(err)
	}
	a.Run(1000)
	b.Run(1000)
	if a.CPU.R[0] != b.CPU.R[0] || a.read8(0x20000000) != b.read8(0x20000000) {
		t.Fatalf("after restore r0 %d, want %d", b.CPU.R[0], a.CPU.R[0])
	}
}

// OpenDump reads the same code and melodies as Parse.
func TestOpenDump(t *testing.T) {
	// a dump with two melodies (one absent) and code
	var b []byte
	b = append(b, "PIXTER COLOR!!!"...)
	b = append(b, 1)
	le := func(v uint32) { b = append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24)) }
	le(3)
	hdr := 20 + 4*3 + 12
	le(uint32(hdr))      // melody 0
	le(0)                // melody 1: none
	le(uint32(hdr + 10)) // melody 2
	le(uint32(hdr + 16)) // code 0
	le(0)
	le(uint32(hdr + 24))
	b = append(b, []byte("0123456789abcdefCODECODE")...)
	path := t.TempDir() + "/x.pci"
	os.WriteFile(path, b, 0o644)
	d, ft, err := OpenDump(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if string(d.Code) != string(p.Code) || ft.Len() != 3 {
		t.Fatalf("code %q len %d", d.Code, ft.Len())
	}
	for i := 0; i < 3; i++ {
		var got []byte
		for k := 0; k < ft.Size(i); k++ {
			got = append(got, ft.At(i, k))
		}
		if string(got) != string(p.Melodies[i]) {
			t.Fatalf("melody %d %q, want %q", i, got, p.Melodies[i])
		}
	}
	ft.Close()
}
