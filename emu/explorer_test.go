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
