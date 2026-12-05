package lf1000

import (
	"os"
	"testing"
)

func TestHammingECC(t *testing.T) {
	ff := make([]byte, 256)
	for i := range ff {
		ff[i] = 0xff
	}
	if e := HammingECC(ff); e != [3]byte{0xff, 0xff, 0xff} {
		t.Fatalf("erased: % x", e)
	}
	// LF1000_ECC_PAGES=a page dump with ECC the Explorer's kernel accepted
	if p := os.Getenv("LF1000_ECC_PAGES"); p != "" {
		img, _ := os.ReadFile(p)
		n := 0
		for off := 0; off+2112 <= len(img) && n < 20000; off += 2112 {
			pg := img[off : off+2112]
			got := ExplorerPage(pg[:2048])
			if string(got[2048+40:]) != string(pg[2048+40:]) {
				t.Fatalf("page %d differs", off/2112)
			}
			n++
		}
	}
}
