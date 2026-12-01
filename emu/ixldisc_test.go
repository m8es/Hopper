package emu

import (
	"os"
	"strings"
	"testing"
)

// TestIXLDiscs reads every disc in IXL_DISCS (";"-separated).
func TestIXLDiscs(t *testing.T) {
	for _, p := range strings.Split(os.Getenv("IXL_DISCS"), ";") {
		if p == "" {
			continue
		}
		title, err := ReadIXLDisc(p)
		if title == nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		n := 0
		for _, b := range title.Files {
			n += len(b)
		}
		t.Logf("%s: %q dir %q, %d files, %d bytes, err %v", p, title.Name, title.Dir, len(title.Files), n, err)
	}
}
