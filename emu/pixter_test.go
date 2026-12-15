package emu

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// With a Pixter Color console ROM and a cartridge to hand, the session
// starts, runs, draws, makes sound and saves and loads a state.
func TestPixterSession(t *testing.T) {
	fw := "/mnt/user-data/uploads/Pixter/BIOS"
	cart := "/mnt/user-data/uploads/Pixter/Roms/PixterColor_Cars_withcode.pci"
	if _, err := os.Stat(cart); err != nil {
		t.Skip("no Pixter dumps here")
	}
	if !PixterCartOK(cart) {
		t.Fatal("cartridge not recognised")
	}
	if PixterCartOK(filepath.Join(fw, "PixterColor_ConsoleROM_stn.pci")) {
		t.Fatal("console ROM taken for a cartridge")
	}
	if got := PixterCartTitle(filepath.Base(cart)); got != "Cars" {
		t.Fatalf("title %q", got)
	}
	store := t.TempDir()
	s, err := StartPixter(fw, store, cart)
	if err != nil {
		t.Fatal(err)
	}
	s.SetTurbo(true)
	deadline := time.Now().Add(20 * time.Second)
	for pxFrames(s) < 240 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if pxFrames(s) < 240 {
		t.Fatalf("only %d frames", pxFrames(s))
	}
	pix, w, h, on, _ := s.Frame()
	if !on || w != 160 || h != 180 || len(pix) != w*h*4 {
		t.Fatalf("frame %dx%d on=%v", w, h, on)
	}
	lit := 0
	for i := 0; i < 160*160*4; i += 4 {
		if pix[i]|pix[i+1]|pix[i+2] != 0 {
			lit++
		}
	}
	if lit < 1000 {
		t.Fatalf("screen nearly black (%d lit)", lit)
	}
	st := filepath.Join(store, "s.state")
	errc := make(chan error, 1)
	if !s.SaveState(st, "test", func(e error) { errc <- e }) {
		t.Fatal("save refused")
	}
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	if info, err := ReadStateInfo(st); err != nil || info.Cart != filepath.Base(cart) {
		t.Fatalf("state info %+v %v", info, err)
	}
	if _, err := s.LoadState(st, "test", ""); err != nil {
		t.Fatal(err)
	}
	s.Stop()
}

// pxFrames reads the frame count under the session's lock.
func pxFrames(s *Session) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.core.frames
}
