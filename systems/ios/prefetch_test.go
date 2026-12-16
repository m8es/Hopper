package ios

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Data/ files are unpacked ahead once one is read, and read back the same;
// other files are read as before.
func TestPrefetch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.ipa")
	f, _ := os.Create(path)
	z := zip.NewWriter(f)
	files := map[string][]byte{}
	for i, n := range []string{"Info.plist", "Data/a.assets", "Data/b.assets", "Data/c.resS", "Data/small"} {
		size := 200000 * (i + 1)
		if n == "Data/small" {
			size = 100
		}
		b := bytes.Repeat([]byte{byte(i), byte(i * 7), 1, 2, 3}, size/5)
		files[n] = b
		w, _ := z.Create("Payload/X.app/" + n)
		w.Write(b)
	}
	z.Close()
	f.Close()
	a := &App{byName: map[string]*zip.File{}, dir: "Payload/X.app/"}
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	a.zr = zr
	for _, f := range zr.File {
		a.byName[f.Name] = f
	}
	defer a.Close()
	for _, n := range []string{"Info.plist", "Data/b.assets", "Data/a.assets", "Data/small", "Data/c.resS", "Data/a.assets"} {
		b, err := a.ReadFile(n)
		if err != nil || !bytes.Equal(b, files[n]) {
			t.Fatalf("%s: %d bytes, %v", n, len(b), err)
		}
	}
	if !a.pre.started || len(a.pre.jobs) != 0 {
		t.Errorf("started %v, %d left", a.pre.started, len(a.pre.jobs))
	}
}
