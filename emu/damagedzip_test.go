package emu

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDamagedZip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "book.zip")
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	w, _ := z.Create("rom.bin")
	w.Write(make([]byte, 1<<20))
	z.Close()
	f.Close()
	if _, err := loadWords(p); err != nil {
		t.Fatalf("whole zip: %v", err)
	}
	b, _ := os.ReadFile(p)
	os.WriteFile(p, b[:len(b)/2], 0o644) // cut short
	_, err := loadWords(p)
	if err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("cut zip: %v", err)
	}
}
