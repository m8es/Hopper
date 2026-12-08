package emu

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPixterClassicSession(t *testing.T) {
	fw := t.TempDir()
	rom := "/mnt/user-data/uploads/Pixter/BIOS/PixterClassic_ConsoleROM_Classic.pci"
	cart := "/mnt/user-data/uploads/Pixter/Roms/PixterClassic_ArtSafari.pci"
	b, err := os.ReadFile(rom)
	if err != nil {
		t.Skip("no Pixter dumps here")
	}
	os.WriteFile(filepath.Join(fw, filepath.Base(rom)), b, 0o644)
	if !PixterClassicCartOK(cart) || PixterClassicCartOK(rom) {
		t.Fatal("cartridge test wrong")
	}
	if got := PixterClassicCartTitle("PixterClassic_ArtSafari.pci"); got != "Art Safari" {
		t.Fatalf("title %q", got)
	}
	store := t.TempDir()
	s, err := StartPixterClassic(fw, store, cart)
	if err != nil {
		t.Fatal(err)
	}
	s.SetTurbo(true)
	deadline := time.Now().Add(20 * time.Second)
	for pxFrames(s) < 600 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	pix, w, h, on, _ := s.Frame()
	if !on || w != 80 || h != 86 || len(pix) != w*h*4 {
		t.Fatalf("frame %dx%d on=%v", w, h, on)
	}
	dark := 0
	for i := 0; i < 80*80*4; i += 4 {
		if pix[i] < 0x80 {
			dark++
		}
	}
	if dark < 200 {
		t.Fatalf("screen nearly blank (%d dark)", dark)
	}
	st := filepath.Join(store, "s.state")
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
