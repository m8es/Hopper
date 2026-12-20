package emu

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestN64Zip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "Some Game (USA).zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, _ := z.Create("readme.txt")
	w.Write([]byte("hello"))
	w, _ = z.Create("Some Game (USA).z64")
	rom := make([]byte, 0x2000)
	copy(rom, []byte{0x80, 0x37, 0x12, 0x40})
	copy(rom[0x20:], []byte("SOME GAME"))
	w.Write(rom)
	z.Close()
	f.Close()
	if !N64CartOK(p) {
		t.Fatal("zip not recognised")
	}
	if got := N64CartTitle(p); got != "SOME GAME" {
		t.Fatalf("title %q", got)
	}
	b, err := readN64Head(p, 0)
	if err != nil || len(b) != len(rom) {
		t.Fatalf("read %d %v", len(b), err)
	}
}
