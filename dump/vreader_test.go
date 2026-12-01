package dump

import (
	"bytes"
	"os"
	"testing"
)

// TestVReaderImage needs a V.Reader cartridge dump in VREADER_CART: the
// dump is turned into the drive Windows would show (its 512-byte sectors),
// and reading that drive back must give the dump again.
func TestVReaderImage(t *testing.T) {
	path := os.Getenv("VREADER_CART")
	if path == "" {
		t.Skip("VREADER_CART not set")
	}
	dump, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var drive []byte
	for p := 0; p+528 <= len(dump); p += 528 {
		drive = append(drive, dump[p:p+512]...)
	}
	sectors, ok := IsVReaderCart(bytes.NewReader(drive))
	if !ok {
		t.Fatal("the cartridge was not recognised")
	}
	var out bytes.Buffer
	if err := VReaderImage(bytes.NewReader(drive), sectors, &out, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), dump) {
		t.Fatalf("the rebuilt dump differs (%d bytes, original %d)", out.Len(), len(dump))
	}
	if _, ok := IsVReaderCart(bytes.NewReader(make([]byte, 1<<20))); ok {
		t.Fatal("a blank drive was taken for a cartridge")
	}
}
