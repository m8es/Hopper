package emu

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// A Didj package holding the Lightning libraries is recognised, found in
// the Didj's firmware folder next to the Explorer's, and its libraries
// (only those) go into the archive that installs them.
func TestExplorerLightningPackage(t *testing.T) {
	root := t.TempDir()
	didj := filepath.Join(root, "Didj")
	os.MkdirAll(didj, 0o755)
	pkg := filepath.Join(didj, "DIDJ0x000E000B000004.lfp")
	f, _ := os.Create(pkg)
	zw := zip.NewWriter(f)
	for name, body := range map[string]string{
		"lib/meta.inf":            `Device="Didj"`,
		"lib/libLightningBase.so": "base",
		"lib/libLightningUI.so":   "ui",
		"lib/TutorialApp.so":      "not a Lightning library",
	} {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()

	if k := ExplorerPackageKind(pkg); k != "lightning" {
		t.Fatalf("kind %q, want lightning", k)
	}
	if got := findLightning(filepath.Join(root, "Didj")); got != pkg {
		t.Fatalf("findLightning: %q", got)
	}
	stage, err := lightningStaging(pkg)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	tr := tar.NewReader(bytes.NewReader(stage))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		got[h.Name] = string(b)
	}
	want := map[string]string{".hopper/": "", ".hopper/libLightningBase.so": "base", ".hopper/libLightningUI.so": "ui"}
	if len(got) != len(want) {
		t.Fatalf("archive holds %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("archive holds %v", got)
		}
	}
}
