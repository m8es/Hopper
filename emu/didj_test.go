package emu

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestDidjSession boots the Didj from a flash dump (DIDJ_FW: a folder with
// it; DIDJ_CART: a cartridge file), reaches the menu, saves a state and
// loads it back.
func TestDidjSession(t *testing.T) {
	fw := os.Getenv("DIDJ_FW")
	if fw == "" {
		t.Skip("DIDJ_FW not set")
	}
	store := t.TempDir()
	s, err := StartDidj(fw, store, os.Getenv("DIDJ_CART"))
	if err != nil {
		t.Fatal(err)
	}
	s.SetTurbo(true)
	for s.Uptime() < 32*time.Second {
		time.Sleep(50 * time.Millisecond)
	}
	s.SetTurbo(false)
	pix, w, h, _, _ := s.Frame()
	lit := 0
	for i := 0; i < len(pix); i += 4 {
		if pix[i]|pix[i+1]|pix[i+2] != 0 {
			lit++
		}
	}
	t.Logf("menu frame %dx%d, %d lit pixels", w, h, lit)
	if lit < w*h/4 {
		t.Fatal("the menu did not show")
	}
	state := filepath.Join(store, "s.state")
	done := make(chan error, 1)
	if !s.SaveState(state, "test", func(err error) { done <- err }) {
		t.Fatal("save refused")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(state)
	t.Logf("state %d bytes", fi.Size())
	s.DidjButton("A", true)
	time.Sleep(300 * time.Millisecond)
	s.DidjButton("A", false)
	time.Sleep(2 * time.Second)
	if _, err := s.LoadState(state, "test", ""); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	t.Logf("after load: uptime %v, speed %.2f", s.Uptime(), s.Speed())
	s.Stop()
	if _, err := os.Stat(filepath.Join(store, "flash.nand")); err != nil {
		t.Error("flash was not kept:", err)
	}
}
