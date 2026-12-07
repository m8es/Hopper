package dump

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// A copy the helper made on the SD card comes in as the same cartridge dump
// (the console's driver offers 128,128 of the chip's 131,072 pages; the rest
// are never used by the book's file system and come in blank).
func TestImportVReaderCopies(t *testing.T) {
	src := os.Getenv("VREADER_CART")
	if src == "" {
		t.Skip("VREADER_CART not set")
	}
	dumpImg, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	const offered = 128128
	var sectors bytes.Buffer
	for p := 0; p < offered; p++ {
		sectors.Write(dumpImg[p*528 : p*528+512])
	}
	sd := t.TempDir()
	os.MkdirAll(filepath.Join(sd, "HOPPER"), 0o755)
	os.WriteFile(filepath.Join(sd, "HOPPER", "BOOK1.BIN"), sectors.Bytes(), 0o644)
	os.WriteFile(filepath.Join(sd, "HOPPER", "BOOK2.PRT"), []byte("half"), 0o644)
	out := t.TempDir()
	made, _, err := importVReaderCopies([]string{sd}, out, nil)
	if err != nil || len(made) != 1 {
		t.Fatalf("%v %v", made, err)
	}
	got, _ := os.ReadFile(made[0])
	if len(got) != len(dumpImg) || !bytes.Equal(got[:offered*528], dumpImg[:offered*528]) {
		t.Fatal("the imported copy differs from the cartridge dump")
	}
	for p := offered; p < len(got)/528; p++ {
		if !bytes.Equal(got[p*528:p*528+528], bytes.Repeat([]byte{0xff}, 528)) {
			t.Fatalf("page %d is not blank", p)
		}
	}
	if _, err := os.Stat(filepath.Join(sd, "HOPPER", "BOOK1.OK")); err != nil {
		t.Fatal("the copy on the card was not marked as brought in")
	}
	// again: nothing new, and the unfinished one is reported
	if _, _, err := importVReaderCopies([]string{sd}, out, nil); err == nil {
		t.Fatal("an unfinished copy went unreported")
	}
}
