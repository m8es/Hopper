package emu

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"strings"
	"testing"

	"leapemu/fatfs"
	"leapemu/systems/w55va91"
)

func TestVReaderDumperPieces(t *testing.T) {
	a := vrCpio(map[string][]byte{"etc/profile": []byte("hello\n"), "tmp/hopper/x": []byte("y")}, []string{"tmp", "tmp/hopper"})
	if p, ok := cpioFile(a, "etc/profile"); !ok || string(p) != "hello\n" {
		t.Fatalf("%q %v", p, ok)
	}
	if len(vrBanner(vrBanners["ready"])) != 640*24*2 {
		t.Fatal("banner size")
	}
	for _, s := range vrBanners {
		for _, r := range s {
			if _, ok := vrGlyphs[r]; !ok {
				t.Fatalf("no glyph for %q", r)
			}
		}
	}
	sc := vrDumperScripts()
	if !strings.Contains(sc["copy.sh"], "copying.raw") || !strings.Contains(sc["copy.sh"], "failed.raw") || !strings.Contains(sc["loop.sh"], "ready.raw") {
		t.Fatal("the banner lines did not go into the scripts")
	}
	if len(vrStub)*4 > 0x400 || vrStub[0] != 0xea000015 {
		t.Fatal("stub")
	}
}

// The dumper card's SDBoot.bin, run from 0 as the boot ROM does, starts
// the V.Reader's kernel with Hopper's start-up script: the banner appears
// at the top of the screen. (Hopper's V.Reader has no built-in flash, so
// the system itself does not come up here; on a console it does.)
func TestVReaderDumperBoots(t *testing.T) {
	path := os.Getenv("VREADER_CARD")
	if path == "" {
		t.Skip("VREADER_CARD not set")
	}
	card, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := VReaderDumperBoot(card)
	if err != nil {
		t.Fatal(err)
	}
	prof, _ := cpioFile(gunzipped(t, boot[binary.LittleEndian.Uint32(boot[0x30:]):]), "etc/profile")
	if !bytes.Contains(prof, []byte("/tmp/hopper/loop.sh")) || !bytes.Contains(prof, []byte("insmod /usr/nanddrv.ko")) {
		t.Fatalf("profile:\n%s", prof)
	}
	m := w55va91.New()
	m.InsertSD(card)
	copy(m.RAM, boot)
	m.CPU.Reset()
	m.CPU.R[15] = 0
	for s := 0; s < 30; s++ {
		m.Run(1e9)
	}
	pix := make([]uint32, w55va91.Panel.W*w55va91.Panel.H)
	if !m.Screen(pix) {
		t.Fatal("nothing on the screen")
	}
	img := image.NewRGBA(image.Rect(0, 0, w55va91.Panel.W, w55va91.Panel.H))
	white, blue := 0, 0
	for y := 0; y < w55va91.Panel.H; y++ {
		for x := 0; x < w55va91.Panel.W; x++ {
			v := pix[y*w55va91.Panel.W+x]
			img.Set(x, y, color.RGBA{byte(v >> 16), byte(v >> 8), byte(v), 255})
			if y < 24 && v == 0xffffff {
				white++
			}
			if y < 24 && v&0xffff00 == 0 && v&0xff > 0x70 {
				blue++
			}
		}
	}
	if out := os.Getenv("VREADER_SHOT"); out != "" {
		f, _ := os.Create(out)
		png.Encode(f, img)
		f.Close()
	}
	if white < 200 || blue < 5000 {
		t.Fatalf("no banner at the top of the screen (white %d, blue %d)", white, blue)
	}
}

// The whole way in Hopper's V.Reader: with the start-up script that boots
// from the SD card (as Hopper's V.Reader must) and the copier added the
// same way, a book cartridge in and an SD card with a HOPPER folder, the
// book arrives on the card as HOPPER\BOOK1.BIN.
func TestVReaderDumperCopies(t *testing.T) {
	path, cartPath := os.Getenv("VREADER_CARD"), os.Getenv("VREADER_CART")
	if path == "" || cartPath == "" {
		t.Skip("VREADER_CARD and VREADER_CART not set")
	}
	card, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cart, err := os.ReadFile(cartPath)
	if err != nil {
		t.Fatal(err)
	}
	boot, err := vrDumperBoot(card, w55va91.BootProfile)
	if err != nil {
		t.Fatal(err)
	}
	sd := append([]byte(nil), card...)
	f, err := fatfs.Open(sd)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.MkDir("", "HOPPER"); err != nil {
		t.Fatal(err)
	}
	m := w55va91.New()
	m.InsertSD(sd)
	m.InsertCartridge(cart)
	m.SetUniqueKey(w55va91.CardFile(card, "LOADER/UNIQUE_KEY.BIN"))
	copy(m.RAM, boot)
	m.CPU.Reset()
	m.CPU.R[15] = 0
	var got []byte
	for s := 0; s < 400 && got == nil; s++ {
		m.Run(1e9)
		if s%20 == 19 {
			img := m.SDImage()
			if g, err := fatfs.Open(img); err == nil {
				if b, err := g.ReadFile("HOPPER/BOOK1.BIN"); err == nil {
					got = b
				}
			}
		}
	}
	if got == nil {
		t.Fatal("no HOPPER\\BOOK1.BIN on the card")
	}
	n := len(got) / 512
	if n < 2048 {
		t.Fatalf("copy of %d bytes", len(got))
	}
	for p := 0; p < n; p++ {
		if !bytes.Equal(got[p*512:p*512+512], cart[p*528:p*528+512]) {
			t.Fatalf("sector %d differs", p)
		}
	}
	t.Logf("copied %d sectors", n)
	if g, err := fatfs.Open(m.SDImage()); err == nil {
		if b, err := g.ReadFile("HOPPER/BOOT.TXT"); err != nil || !bytes.HasPrefix(b, []byte("Hopper V.Reader dumper started")) {
			t.Fatalf("no start-up note on the card (%v)", err)
		} else {
			t.Logf("BOOT.TXT, %d bytes:\n%.600s", len(b), b)
		}
	}
}

// gunzipped is the dumper's start-up files (gzipped) as a plain cpio.
func gunzipped(t *testing.T, b []byte) []byte {
	if len(b) < 2 || b[0] != 0x1f || b[1] != 0x8b {
		return b
	}
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The card image: VTech's loaders at the start kept, Hopper's dumper as
// SDBoot\SDBoot.bin, the sample book gone and a HOPPER folder.
func TestVReaderDumperCardImage(t *testing.T) {
	path := os.Getenv("VREADER_CARD")
	if path == "" {
		t.Skip("VREADER_CARD not set")
	}
	card, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := VReaderDumperCardImage(card)
	if err != nil {
		t.Fatal(err)
	}
	part := int(binary.LittleEndian.Uint32(card[446+8:])) * 512
	if !bytes.Equal(img[:part], card[:part]) {
		t.Fatal("the loaders before the FAT partition changed")
	}
	boot, _ := VReaderDumperBoot(card)
	f, err := fatfs.Open(img)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := f.ReadFile("SDBoot/SDBoot.bin"); err != nil || !bytes.Equal(b, boot) {
		t.Fatalf("SDBoot.bin is not the dumper (%v)", err)
	}
	if b, _ := f.ReadFile("NAND1-1/Books/Title_1.bin"); len(b) != 0 {
		t.Fatalf("the sample book is still there (%d bytes)", len(b))
	}
	if err := f.AddFile("HOPPER", "X.TXT", []byte("x")); err != nil {
		t.Fatalf("no HOPPER folder: %v", err)
	}
	if _, err := VReaderDumperCardImage(card[:0x4000]); err == nil {
		t.Fatal("a card image without loaders taken")
	}
}
