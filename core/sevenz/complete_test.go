package sevenz

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestComplete(t *testing.T) {
	dir := t.TempDir()
	mk := func(name string, size int, off, n uint64) string {
		b := make([]byte, size)
		copy(b, sig)
		binary.LittleEndian.PutUint64(b[12:], off)
		binary.LittleEndian.PutUint64(b[20:], n)
		p := filepath.Join(dir, name)
		os.WriteFile(p, b, 0o644)
		return p
	}
	if !Complete(mk("whole.7z", 32+100+20, 100, 20)) {
		t.Error("a whole archive counted as incomplete")
	}
	if Complete(mk("cut.7z", 32+100+10, 100, 20)) {
		t.Error("an archive cut short counted as complete")
	}
	if Complete(mk("other.bin", 64, 0, 0)) {
		t.Error("a file with no directory counted as complete")
	}
}
