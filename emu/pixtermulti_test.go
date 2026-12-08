package emu

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPixterMultiSession(t *testing.T) {
	rom := "/mnt/user-data/uploads/Pixter/BIOS/PixterMulti_ConsoleROM.pci"
	cart := "/mnt/user-data/uploads/Pixter/Roms/PixterMulti_Dora.pci"
	b, err := os.ReadFile(rom)
	if err != nil {
		t.Skip("no Pixter Multimedia dumps here")
	}
	fw := t.TempDir()
	os.WriteFile(filepath.Join(fw, filepath.Base(rom)), b, 0o644)
	if !PixterMultiCartOK(cart) || PixterMultiCartOK(filepath.Join(fw, filepath.Base(rom))) {
		t.Fatal("cartridge test wrong")
	}
	s, err := StartPixterMulti(fw, t.TempDir(), cart)
	if err != nil {
		t.Fatal(err)
	}
	s.SetTurbo(true)
	deadline := time.Now().Add(60 * time.Second)
	for s.px.frames < 400 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	pix, w, h, on, _ := s.Frame()
	if !on || w != 160 || h != 160 {
		t.Fatalf("frame %dx%d on=%v", w, h, on)
	}
	lit := 0
	for i := 0; i < len(pix); i += 4 {
		if pix[i]|pix[i+1]|pix[i+2] > 32 {
			lit++
		}
	}
	if lit < 2000 {
		t.Fatalf("screen nearly black (%d lit) after %d frames", lit, s.px.frames)
	}
	st := filepath.Join(t.TempDir(), "s.state")
	errc := make(chan error, 1)
	if !s.SaveState(st, "test", func(e error) { errc <- e }) {
		t.Fatal("save refused")
	}
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadState(st, "test", ""); err != nil {
		t.Fatal(err)
	}
	s.Stop()
}
