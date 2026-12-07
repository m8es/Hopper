package dump

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// cookedReader serves the 2048 data bytes of each sector of a raw image.
type cookedReader struct{ raw []byte }

func (c cookedReader) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	for n < len(p) {
		lba := (off + int64(n)) / dataSector
		in := (off + int64(n)) % dataSector
		s := int(lba) * rawSector
		if s+rawSector > len(c.raw) {
			return n, os.ErrNotExist
		}
		n += copy(p[n:], c.raw[s+16+int(in):s+16+dataSector])
	}
	return n, nil
}

// A sector built from its data must match the same sector of a real raw
// image. With HOPPER_VFLASH_DISC set, every sector of that disc is checked.
func TestMode1Sector(t *testing.T) {
	// a known sector: 00:02:16 (LBA 16), all-zero data
	s := Mode1Sector(16, make([]byte, dataSector))
	if !bytes.Equal(s[:16], []byte{0, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0, 0x00, 0x02, 0x16, 1}) {
		t.Fatalf("header % x", s[:16])
	}
	p := os.Getenv("HOPPER_VFLASH_DISC")
	if p == "" {
		t.Skip("set HOPPER_VFLASH_DISC to a raw Mode 1 image to check every sector")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	n := len(raw) / rawSector
	for lba := 0; lba < n; lba++ {
		want := raw[lba*rawSector : (lba+1)*rawSector]
		if got := Mode1Sector(lba, want[16:16+dataSector]); !bytes.Equal(got, want) {
			t.Fatalf("sector %d differs", lba)
		}
	}
	info, err := ReadDiscInfo(cookedReader{raw}, int64(n))
	if err != nil || !info.VFlash {
		t.Fatalf("disc info %+v %v", info, err)
	}
	dir := t.TempDir()
	bin, err := WriteDiscImage(cookedReader{raw}, int64(n), dir, "copy", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(bin)
	if !bytes.Equal(got, raw) {
		t.Fatal("the copy differs from the original image")
	}
	if _, err := os.Stat(filepath.Join(dir, "copy.cue")); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d sectors rebuilt, volume %q", n, info.Volume)
}
