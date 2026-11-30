package firmware

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// With HOPPER_FWBASE set to a Firmware-Base package, the built archive must
// hold every file the image's own checksum list names, with that checksum.
func TestFirmwareBaseImport(t *testing.T) {
	pkg := os.Getenv("HOPPER_FWBASE")
	if pkg == "" {
		t.Skip("set HOPPER_FWBASE to a Firmware-Base .lfp")
	}
	dir := t.TempDir()
	if err := ImportFirmwareBase(pkg, dir, nil); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(filepath.Join(dir, "rootfs.tar.gz"))
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	sums := map[string]string{}
	var list []byte
	n := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		b, _ := io.ReadAll(tr)
		s := md5.Sum(b)
		sums[h.Name] = hex.EncodeToString(s[:])
		if h.Name == "./erootfs.md5" {
			list = b
		}
		n++
	}
	if list == nil {
		t.Fatal("no erootfs.md5 in the image")
	}
	checked, bad := 0, 0
	sc := bufio.NewScanner(bytes.NewReader(list))
	for sc.Scan() {
		parts := strings.Fields(sc.Text())
		if len(parts) != 2 || strings.HasPrefix(parts[1], "./LF/Bulk/") {
			continue
		}
		got, ok := sums[parts[1]]
		checked++
		if !ok || got != parts[0] {
			bad++
			if bad < 10 {
				t.Errorf("%s: %q, want %s", parts[1], got, parts[0])
			}
		}
	}
	t.Logf("%d files in the archive, %d checked against erootfs.md5, %d wrong", n, checked, bad)
	if checked < 100 {
		t.Fatal("too few files checked")
	}
}
