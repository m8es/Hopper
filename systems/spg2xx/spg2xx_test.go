package spg2xx

import (
	"bytes"
	"hash/fnv"
	"os"
	"testing"

	"leapemu/core/unsp"
)

// A tiny program: r1 = 5; r1 += 7; [0x0100] = r1; jmp self.
func TestCPUBasics(t *testing.T) {
	rom := make([]uint16, 0x10000)
	const start = 0x8000
	prog := []uint16{0x9245, 0x0247, 0xd319, 0x0100, 0xee41}
	copy(rom[start:], prog)
	rom[0xfff7] = start
	m := New(rom)
	for i := 0; i < 20; i++ {
		m.CPU.Step()
	}
	if m.RAM[0x100] != 12 {
		t.Fatalf("RAM[0x100] = %d, want 12 (%s)", m.RAM[0x100], m.CPU)
	}
	if pc := m.CPU.R[unsp.PC]; pc != start+4 && pc != start+5 {
		t.Fatalf("pc = %04x, want the jump at %04x", pc, start+4)
	}
}

// Every keyboard and mouse packet must survive the BIOS's rules: no byte
// that reads as a sync (decoded 0) and a checksum that adds up.
func TestPadPackets(t *testing.T) {
	m := New(make([]uint16, 0x10000))
	m.IO[0x30] = 0x40
	for dx := -120; dx <= 120; dx += 7 {
		for _, key := range []byte{0, 1, 26, 39, 63} {
			m.uartRx = nil
			m.Pad = Pad{Key1: key, DX: dx, DY: -dx, Buttons: 0x10}
			m.sendPad()
			if len(m.uartRx) != 7 || m.uartRx[0] != 0xff {
				t.Fatalf("dx %d key %d: packet %x", dx, key, m.uartRx)
			}
			var sum byte
			for i, raw := range m.uartRx[1:] {
				b := ^raw
				if b == 0 {
					t.Fatalf("dx %d key %d: byte %d decodes to 0", dx, key, i)
				}
				if i < 5 {
					sum += b
				} else if b != sum {
					t.Fatalf("dx %d key %d: checksum %02x, want %02x", dx, key, b, sum)
				}
			}
		}
	}
}

// A state must bring back the exact machine: run on from a restored state
// and from the original and compare. Needs a real BIOS (HOPPER_CLICK_BIOS).
func TestSaveState(t *testing.T) {
	path := os.Getenv("HOPPER_CLICK_BIOS")
	if path == "" {
		t.Skip("HOPPER_CLICK_BIOS not set")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rom := make([]uint16, len(b)/2)
	for i := range rom {
		rom[i] = uint16(b[i*2]) | uint16(b[i*2+1])<<8
	}
	sum := func(m *Machine) uint64 {
		h := fnv.New64a()
		for _, w := range m.RAM {
			h.Write([]byte{byte(w), byte(w >> 8)})
		}
		for _, w := range m.PPU {
			h.Write([]byte{byte(w), byte(w >> 8)})
		}
		h.Write(m.frame[:])
		return h.Sum64() ^ m.CPU.Insns
	}
	m := New(rom)
	for i := 0; i < 500; i++ {
		m.RunFrame()
	}
	var file bytes.Buffer
	if _, err := m.CaptureState().WriteTo(&file); err != nil {
		t.Fatal(err)
	}
	size := file.Len()
	for i := 0; i < 400; i++ {
		m.RunFrame()
	}
	want := sum(m)
	st, err := ReadState(&file, false)
	if err != nil {
		t.Fatal(err)
	}
	m2 := New(rom)
	for i := 0; i < 37; i++ {
		m2.RunFrame() // a machine in some other state
	}
	if err := m2.RestoreState(st); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 400; i++ {
		m2.RunFrame()
	}
	if got := sum(m2); got != want {
		t.Fatalf("run after restore differs: %x, want %x", got, want)
	}
	t.Logf("state file %d bytes", size)
}
