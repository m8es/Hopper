package emu

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// EXPLORER_FW=folder with Firmware Base.lfp, Firmware Bulk Empty.lfp and
// the language packs; EXPLORER_STORE keeps the console's storage (default:
// a temporary folder); EXPLORER_SHOTS saves the screen every 10 s there.
func TestExplorerSession(t *testing.T) {
	fw := os.Getenv("EXPLORER_FW")
	if fw == "" {
		t.Skip("EXPLORER_FW not set")
	}
	store := os.Getenv("EXPLORER_STORE")
	if store == "" {
		store = t.TempDir()
	}
	t0 := time.Now()
	s, err := StartExplorer(fw, store, os.Getenv("EXPLORER_CART"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("started in %v", time.Since(t0))
	s.SetTurbo(true)
	shots := os.Getenv("EXPLORER_SHOTS")
	end := 70 * time.Second
	for next := 10 * time.Second; next <= end; next += 10 * time.Second {
		for s.Uptime() < next {
			time.Sleep(20 * time.Millisecond)
		}
		if shots != "" {
			pix, w, h, _, _ := s.Frame()
			im := image.NewRGBA(image.Rect(0, 0, w, h))
			copy(im.Pix, pix)
			f, _ := os.Create(filepath.Join(shots, "e"+next.String()+".png"))
			png.Encode(f, im)
			f.Close()
		}
	}
	s.Stop()
	if _, err := os.Stat(filepath.Join(store, explorerSetupFile)); err != nil {
		for _, l := range s.Console(40) {
			t.Log(l)
		}
		t.Fatal("setup did not finish")
	}
	if fi, err := os.Stat(filepath.Join(store, "flash.nand")); err != nil || fi.Size() == 0 {
		t.Fatal("flash not saved")
	}
	for _, l := range s.Console(400) {
		if strings.Contains(l, "Kernel panic") {
			t.Fatal(l)
		}
	}
}

// A Leapster Explorer state saved at its home screen loads back: the clock
// returns to the moment it was saved, and the system keeps running.
// EXPLORER_FW as above.
func TestExplorerState(t *testing.T) {
	fw := os.Getenv("EXPLORER_FW")
	if fw == "" {
		t.Skip("EXPLORER_FW not set")
	}
	store := t.TempDir()
	s, err := StartExplorer(fw, store, "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	s.SetTurbo(true)
	waitUp := func(d time.Duration) {
		for deadline := time.Now().Add(5 * time.Minute); s.Uptime() < d; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("stuck at %v", s.Uptime())
			}
		}
	}
	waitUp(40 * time.Second)
	path := filepath.Join(t.TempDir(), "x.state")
	done := make(chan error, 1)
	if !s.SaveState(path, "test", func(err error) { done <- err }) {
		t.Fatal("SaveState refused")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	info, err := ReadStateInfo(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.I2C == nil || info.Base == "" {
		t.Fatalf("state info lacks the I2C buses or the base: %+v", info)
	}
	waitUp(time.Duration(info.Uptime*float64(time.Second)) + 15*time.Second)
	if _, err := s.LoadState(path, "test", ""); err != nil {
		t.Fatal(err)
	}
	if up := s.Uptime().Seconds(); up < info.Uptime-1 || up > info.Uptime+5 {
		t.Fatalf("after loading, uptime %.1f s; saved at %.1f s", up, info.Uptime)
	}
	waitUp(time.Duration(info.Uptime*float64(time.Second)) + 20*time.Second)
	for _, l := range s.Console(400) {
		if strings.Contains(l, "Kernel panic") || strings.Contains(l, "Oops") {
			t.Fatal(l)
		}
	}
}
