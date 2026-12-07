package dump

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeBookDrive makes a small FAT16 volume with a Books folder, as a
// V.Reader cartridge drive looks.
func fakeBookDrive(sectors int) []byte {
	img := make([]byte, sectors*512)
	b := img[:512]
	b[0], b[1], b[2] = 0xeb, 0x3c, 0x90
	copy(b[3:], "MSDOS5.0")
	binary.LittleEndian.PutUint16(b[11:], 512)
	b[13] = 4
	binary.LittleEndian.PutUint16(b[14:], 1)
	b[16] = 2
	binary.LittleEndian.PutUint16(b[17:], 512)
	binary.LittleEndian.PutUint16(b[19:], uint16(sectors))
	binary.LittleEndian.PutUint16(b[22:], 32)
	b[510], b[511] = 0x55, 0xaa
	root := img[(1+2*32)*512:]
	copy(root, "BOOKS      ")
	root[11] = 0x10
	for i := 512 * 100; i < len(img); i += 4096 {
		img[i] = byte(i >> 12)
	}
	return img
}

func fakeVrdump() VrdumpFiles {
	o := make([]byte, 4096)
	copy(o, "\x7fELF\x01\x01\x01")
	o[18] = 40
	copy(o[1000:], "VRDUMP 1.4 READY")
	return VrdumpFiles{vrdumpBoot: bytes.Repeat([]byte{1, 2, 3, 4}, 300<<10/4), vrdumpOverride: o}
}

func TestVrdumpZipAndCard(t *testing.T) {
	f := fakeVrdump()
	d := t.TempDir()
	zp := filepath.Join(d, "vrdump-main.zip")
	zf, _ := os.Create(zp)
	w := zip.NewWriter(zf)
	for _, n := range []string{"vrdump-main/README.md", "vrdump-main/" + vrdumpBoot, "vrdump-main/" + vrdumpOverride, "vrdump-main/vrdump/dumps/.keep"} {
		e, _ := w.Create(n)
		e.Write(f[strings.TrimPrefix(n, "vrdump-main/")])
	}
	w.Close()
	zf.Close()
	got, err := ReadVrdump(zp)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version() != "1.4" {
		t.Fatalf("version %q", got.Version())
	}
	card := t.TempDir()
	if err := WriteVrdumpCard(got, card); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{vrdumpBoot, vrdumpOverride} {
		b, _ := os.ReadFile(filepath.Join(card, filepath.FromSlash(n)))
		if !bytes.Equal(b, f[n]) {
			t.Fatal(n + " differs on the card")
		}
	}
	if fi, err := os.Stat(filepath.Join(card, "vrdump", "dumps")); err != nil || !fi.IsDir() {
		t.Fatal("no dumps folder")
	}
	// the unpacked folder, and a file inside it, work too
	if _, err := ReadVrdump(card); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadVrdump(filepath.Join(card, "SDBoot", "SDBoot.bin")); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadVrdump(t.TempDir()); err == nil {
		t.Fatal("an empty folder passed for vrdump")
	}
}

func TestImportVrdumpDumps(t *testing.T) {
	card := t.TempDir()
	dumps := filepath.Join(card, "vrdump", "dumps")
	os.MkdirAll(dumps, 0o755)
	vol := fakeBookDrive(4096)
	os.WriteFile(filepath.Join(dumps, "My Book.img"), vol, 0o644)
	os.WriteFile(filepath.Join(dumps, "My Book.txt"), []byte(fmt.Sprintf("book: My Book\r\nbytes: %d\r\ncrc32: %08x\r\nread errors: 2\r\n", len(vol), crc32.ChecksumIEEE(vol))), 0o644)
	out := t.TempDir()
	made, notes, err := importVReaderCopies([]string{card}, out, nil)
	if err != nil || len(made) != 1 || filepath.Base(made[0]) != "My Book.bin" {
		t.Fatalf("%v %v", made, err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "2 read errors") {
		t.Fatalf("notes %q", notes)
	}
	got, _ := os.ReadFile(made[0])
	if len(got) != 4096*528 {
		t.Fatalf("size %d", len(got))
	}
	for p := 0; p < 4096; p++ {
		if !bytes.Equal(got[p*528:p*528+512], vol[p*512:p*512+512]) {
			t.Fatalf("page %d differs", p)
		}
	}
	// again: already in the games
	if _, _, err := importVReaderCopies([]string{card}, out, nil); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("second import: %v", err)
	}
	// a damaged copy is refused
	vol[600] ^= 1
	os.WriteFile(filepath.Join(dumps, "Other.img"), vol, 0o644)
	vol[600] ^= 1
	os.WriteFile(filepath.Join(dumps, "Other.txt"), []byte(fmt.Sprintf("crc32: %08X\n", crc32.ChecksumIEEE(vol))), 0o644)
	if _, _, err := importVReaderCopies([]string{card}, out, nil); err == nil || !strings.Contains(err.Error(), "CRC32") {
		t.Fatalf("damaged copy: %v", err)
	}
	// a copy of the whole disk with a partition table in front
	os.Remove(filepath.Join(dumps, "Other.img"))
	os.Remove(filepath.Join(dumps, "Other.txt"))
	mbr := make([]byte, 63*512)
	mbr[0x1c2] = 6
	binary.LittleEndian.PutUint32(mbr[0x1c6:], 63)
	mbr[510], mbr[511] = 0x55, 0xaa
	os.WriteFile(filepath.Join(dumps, "Disk.img"), append(mbr, vol...), 0o644)
	made, _, err = importVReaderCopies([]string{card}, out, nil)
	if err != nil || len(made) != 1 {
		t.Fatalf("partitioned copy: %v %v", made, err)
	}
}
