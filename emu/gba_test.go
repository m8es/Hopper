package emu

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A cartridge made here: it shows that a session starts, that the battery's
// memory is kept and that states know their cartridge.
func TestGBA(t *testing.T) {
	b := make([]byte, 0x200)
	copy(b, []byte{0x2E, 0, 0, 0xEA})
	b[0xB2] = 0x96
	copy(b[0xC0:], []byte{
		0x0E, 0x04, 0xA0, 0xE3, // mov r0, #0x0E000000
		0x77, 0x10, 0xA0, 0xE3, // mov r1, #0x77
		0x05, 0x10, 0xC0, 0xE5, // strb r1, [r0, #5]
		0xFE, 0xFF, 0xFF, 0xEA, // and stay
	})
	copy(b[0x180:], "SRAM_V113")
	dir := t.TempDir()
	cart := filepath.Join(dir, "made.gba")
	if err := os.WriteFile(cart, b, 0o644); err != nil {
		t.Fatal(err)
	}
	zipped := filepath.Join(dir, "zipped.zip")
	f, _ := os.Create(zipped)
	z := zip.NewWriter(f)
	w, _ := z.Create("made.gba")
	w.Write(b)
	z.Close()
	f.Close()
	if !GBACartOK(cart) || !GBACartOK(zipped) {
		t.Fatal("the cartridge isn't taken for one")
	}
	if GBCCartOK(cart) || SNESCartOK(cart) {
		t.Error("another console takes it")
	}
	s, err := StartGBA(filepath.Join(dir, "Storage"), cart)
	if err != nil {
		t.Fatal(err)
	}
	if !s.IsGBA() || s.IsGBC() {
		t.Error("not a Game Boy Advance")
	}
	if _, sun := s.GBASun(); sun || s.GBATilts() {
		t.Error("it has a sensor it shouldn't")
	}
	time.Sleep(200 * time.Millisecond)
	state := filepath.Join(dir, "a.state")
	done := make(chan error, 1)
	s.SaveState(state, "test", func(err error) { done <- err })
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if info, err := ReadStateInfo(state); err != nil || info.Cart != "made.gba" {
		t.Errorf("the state's description: %+v, %v", info, err)
	}
	if _, err := s.LoadState(state, "test", dir); err != nil {
		t.Error(err)
	}
	s.Stop()
	if sav, err := os.ReadFile(filepath.Join(dir, "Storage", "made.sav")); err != nil || len(sav) < 0x8000 || sav[5] != 0x77 {
		t.Errorf("the battery's memory wasn't kept: %v", err)
	}
}
