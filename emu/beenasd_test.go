package emu

import (
	"os"
	"path/filepath"
	"testing"

	"leapemu/systems/beena"
)

func TestBeenaSDFiles(t *testing.T) {
	dir := t.TempDir()
	sd, p := openBeenaSD(dir)
	if sd == nil || p == "" {
		t.Fatal("no card made")
	}
	if fi, err := os.Stat(p); err != nil || fi.Size() != beenaSDMB<<20 {
		t.Fatal("image file")
	}
	fs := fatOpen(sd.Img)
	if fs == nil || len(fs.dir(0, true)) != 0 {
		t.Fatal("not an empty FAT16 card")
	}
	// a card someone has put there is kept
	sd2, _ := openBeenaSD(dir)
	if sd2 == nil || len(sd2.Img) != len(sd.Img) {
		t.Fatal("card not reopened")
	}
	_ = beena.NewSDCard
	_ = filepath.Join
}
