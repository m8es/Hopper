package emu

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A cartridge made here: it shows that a session starts, that the battery's
// memory is kept and that states know their cartridge.
func TestGBC(t *testing.T) {
	b := make([]byte, 0x8000)
	copy(b[0x100:], []byte{0x00, 0xC3, 0x50, 0x01, 0xCE, 0xED, 0x66, 0x66, 0xCC, 0x0D, 0x00, 0x0B})
	b[0x143], b[0x147], b[0x149] = 0x80, 0x1B, 2
	copy(b[0x150:], []byte{0x3E, 0x0A, 0xEA, 0x00, 0x00, 0x3E, 0x77, 0xEA, 0x05, 0xA0, 0x18, 0xFE}) // open the RAM, 77 at A005
	dir := t.TempDir()
	cart := filepath.Join(dir, "made.gbc")
	if err := os.WriteFile(cart, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if !GBCCartOK(cart) {
		t.Fatal("the cartridge isn't taken for one")
	}
	s, err := StartGBC(filepath.Join(dir, "Storage"), cart)
	if err != nil {
		t.Fatal(err)
	}
	if !s.IsGBC() || s.IsSNES() {
		t.Error("not a Game Boy Color")
	}
	time.Sleep(200 * time.Millisecond)
	state := filepath.Join(dir, "a.state")
	done := make(chan error, 1)
	s.SaveState(state, "test", func(err error) { done <- err })
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if info, err := ReadStateInfo(state); err != nil || info.Cart != "made.gbc" {
		t.Errorf("the state's description: %+v, %v", info, err)
	}
	if _, err := s.LoadState(state, "test", dir); err != nil {
		t.Error(err)
	}
	s.Stop()
	if sav, err := os.ReadFile(filepath.Join(dir, "Storage", "made.sav")); err != nil || len(sav) != 0x2000 || sav[5] != 0x77 {
		t.Errorf("the battery's memory wasn't kept: %v", err)
	}
}
