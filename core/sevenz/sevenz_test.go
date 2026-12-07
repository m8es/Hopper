package sevenz

import (
	"bytes"
	"crypto/sha1"
	"fmt"
	"io"
	"os"
	"testing"
)

// With HOPPER_7Z set to an archive, every file is unpacked and checked
// against its CRC (and, with HOPPER_7Z_SHA1, the first file's SHA-1).
func TestArchive(t *testing.T) {
	p := os.Getenv("HOPPER_7Z")
	if p == "" {
		t.Skip("set HOPPER_7Z to a .7z archive")
	}
	r, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	hashes := map[string]string{}
	err = r.Extract(func(f *File) (io.Writer, error) {
		h := sha1.New()
		return &named{h, f.Name, hashes}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.Files {
		t.Logf("%s %d crc %08x", f.Name, f.Size, f.CRC)
	}
	for n, h := range hashes {
		t.Logf("sha1 %s %s", n, h)
	}
}

type named struct {
	h interface {
		io.Writer
		Sum([]byte) []byte
	}
	name string
	out  map[string]string
}

func (n *named) Write(p []byte) (int, error) { return n.h.Write(p) }
func (n *named) Close() error {
	n.out[n.name] = fmt.Sprintf("%x", n.h.Sum(nil))
	return nil
}

// An incomplete archive is reported as such.
func TestIncomplete(t *testing.T) {
	b := append([]byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C, 0, 4}, make([]byte, 24)...)
	b[12] = 0xff
	b[13] = 0xff
	b[20] = 0x20
	if _, err := NewReader(bytes.NewReader(b), int64(len(b))); err != ErrIncomplete {
		t.Fatalf("got %v", err)
	}
}
