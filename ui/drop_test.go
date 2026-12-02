package ui

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeSized(t *testing.T, p string, size int64, at int64, data []byte) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	if data != nil {
		f.WriteAt(data, at)
	}
	f.Close()
}

func writeZip(t *testing.T, p string, files map[string][]byte) {
	t.Helper()
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	for n, b := range files {
		w, _ := z.Create(n)
		w.Write(b)
	}
	z.Close()
	f.Close()
}

// Each kind of firmware is told by its size and contents, not its name.
func TestIdentifyDrop(t *testing.T) {
	d := t.TempDir()
	wp := []byte{0x57, 0x50}
	mbr := make([]byte, 1024)
	mbr[510], mbr[511] = 0x55, 0xaa
	copy(mbr[512:], "SDMM")
	fatBoot := make([]byte, 528)
	fatBoot[510], fatBoot[511] = 0x55, 0xaa
	copy(fatBoot[54:], "FAT16")
	bios := make([]byte, clickBIOSSize)
	copy(bios[clickHeaderAt:], wp)
	cases := []struct {
		name string
		make func(p string)
		want string
	}{
		{"bios.bin", func(p string) { writeSized(t, p, clickBIOSSize, clickHeaderAt, wp) }, dropClickStart},
		{"rom.bin", func(p string) { writeSized(t, p, clickBIOSSize, 0, []byte{1, 2, 3}) }, dropMobiGo},
		{"bios.zip", func(p string) { writeZip(t, p, map[string][]byte{"x.bin": bios}) }, dropClickStart},
		{"rom.zip", func(p string) { writeZip(t, p, map[string][]byte{"x.bin": make([]byte, clickBIOSSize)}) }, dropMobiGo},
		{"internal.bin", func(p string) { writeSized(t, p, mg2ROMSize, 0, nil) }, dropMobiGo2},
		{"nand.bin", func(p string) { writeSized(t, p, mg2NANDSize, 0, []byte("gM_BaNdn")) }, dropMobiGo2},
		{"innotab cart.bin", func(p string) { writeSized(t, p, mg2NANDSize, 0, fatBoot) }, dropGame},
		{"flash.bin", func(p string) { writeSized(t, p, didjDumpSize, 0, nil) }, dropDidj},
		{"userdata.bin", func(p string) { writeSized(t, p, 64<<20, 0, mbr) }, dropInnoTab},
		{"fw.zip", func(p string) {
			writeZip(t, p, map[string][]byte{"fw/kernel.uImage": {1}, "fw/rootfs.tar.gz": {2}})
		}, dropLeapPad},
		{"mg2", func(p string) {
			writeSized(t, filepath.Join(p, "a", "internal.bin"), mg2ROMSize, 0, nil)
		}, dropMobiGo2},
		{"lpfolder", func(p string) {
			writeSized(t, filepath.Join(p, "kernel.uImage"), 10, 0, nil)
			writeSized(t, filepath.Join(p, "rootfs.tar.gz"), 10, 0, nil)
		}, dropLeapPad},
	}
	for _, c := range cases {
		p := filepath.Join(d, c.name)
		c.make(p)
		got, _, err := identifyDrop(p)
		if got != c.want {
			t.Errorf("%s: got %q (%v), want %q", c.name, got, err, c.want)
		}
	}
	p := filepath.Join(d, "notes.txt")
	writeSized(t, p, 300, 0, nil)
	if k, _, err := identifyDrop(p); k != "" || err == nil {
		t.Errorf("a text file was taken for %q", k)
	}
}

// Dropping a BIOS anywhere adds it to the ClickStart and opens Set up.
func TestDropAddsBIOS(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	a.SetPage(pgLibrary)
	src := filepath.Join(t.TempDir(), "mine.bin")
	writeSized(t, src, clickBIOSSize, clickHeaderAt, []byte{0x57, 0x50})
	a.DropFile(src, 10, 10)
	if a.page != pgFirmware {
		t.Errorf("Set up was not shown")
	}
	for i := 0; i < 400; i++ {
		if r, _, _, _ := a.work.get(); !r {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	_, _, res, failed := a.work.get()
	if failed {
		t.Fatal(res)
	}
	if _, err := os.Stat(filepath.Join(a.Dir, "Firmware", "ClickStart", "mine.bin")); err != nil {
		t.Fatalf("not copied: %v (%s)", err, res)
	}
}
