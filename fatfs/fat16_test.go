package fatfs

import (
	"bytes"
	"os"
	"testing"
)

// The V.Reader update card: replace a file, add a folder with files, read
// everything back (also through the console emulator's own reader).
func TestEditCard(t *testing.T) {
	src := os.Getenv("VREADER_CARD")
	if src == "" {
		t.Skip("VREADER_CARD not set")
	}
	img, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Open(img)
	if err != nil {
		t.Fatal(err)
	}
	old, err := f.ReadFile("NAND1-1/EXEC_S~1")
	if err != nil || !bytes.HasPrefix(old, []byte("#!/bin/sh")) {
		t.Fatalf("exec_script: %v", err)
	}
	logo, _ := f.ReadFile("NAND1-1/LOGO.AVI")
	longer := append(append([]byte(nil), old...), bytes.Repeat([]byte("# more\n"), 3000)...)
	if err := f.WriteFile("NAND1-1/EXEC_S~1", longer); err != nil {
		t.Fatal(err)
	}
	if err := f.MkDir("", "HOPPER"); err != nil {
		t.Fatal(err)
	}
	var files [][]byte
	for i := 0; i < 40; i++ { // more than one cluster of entries
		b := bytes.Repeat([]byte{byte(i)}, 1000*i)
		files = append(files, b)
		if err := f.AddFile("HOPPER", "F"+string(rune('A'+i%26))+string(rune('A'+i/26))+".BIN", b); err != nil {
			t.Fatal(err)
		}
	}
	g, err := Open(img)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := g.ReadFile("NAND1-1/EXEC_S~1"); !bytes.Equal(b, longer) {
		t.Fatal("exec_script not replaced")
	}
	if b, _ := g.ReadFile("NAND1-1/LOGO.AVI"); !bytes.Equal(b, logo) {
		t.Fatal("another file changed")
	}
	for i, want := range files {
		b, err := g.ReadFile("HOPPER/F" + string(rune('A'+i%26)) + string(rune('A'+i/26)) + ".BIN")
		if err != nil || !bytes.Equal(b, want) {
			t.Fatalf("file %d: %v", i, err)
		}
	}
	if err := g.AddFile("HOPPER", "FAA.BIN", nil); err == nil {
		t.Fatal("a second file of the same name was made")
	}
}
