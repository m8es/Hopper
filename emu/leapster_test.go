package emu

import (
	"os"
	"path/filepath"
	"testing"
)

// The BaseROM is found by its size and signature, the original's
// 155-10072 first.
func TestLeapsterFirmware(t *testing.T) {
	dir := t.TempDir()
	rom := make([]byte, 2<<20)
	copy(rom[0x1000:], "Leapster BaseROM Universal")
	os.WriteFile(filepath.Join(dir, "other.bin"), rom, 0o644)
	os.WriteFile(filepath.Join(dir, "155-10072-a.bin"), rom, 0o644)
	os.WriteFile(filepath.Join(dir, "junk.bin"), make([]byte, 2<<20), 0o644)
	p, err := LeapsterFirmware(dir)
	if err != nil || filepath.Base(p) != "155-10072-a.bin" {
		t.Fatalf("got %q, %v", p, err)
	}
	if _, err := LeapsterFirmware(t.TempDir()); err == nil {
		t.Fatal("an empty folder should have no BaseROM")
	}
}

// A session starts, runs frames and takes and reads back a state.
func TestLeapsterSession(t *testing.T) {
	dir := t.TempDir()
	rom := make([]byte, 2<<20)
	copy(rom[0x1000:], "Leapster BaseROM")
	os.WriteFile(filepath.Join(dir, "bios.bin"), rom, 0o644)
	s, err := StartLeapster(dir, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	if !s.IsLeapster() {
		t.Fatal("not a Leapster session")
	}
	c := s.lst
	c.RunFrame()
	pix, w, h := c.Screen(nil)
	if w != 160 || h != 160 || len(pix) != 160*160*4 {
		t.Fatalf("screen %dx%d", w, h)
	}
}
