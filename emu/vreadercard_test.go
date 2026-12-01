package emu

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"leapemu/fatfs"
)

func TestVReaderChecksum(t *testing.T) {
	// the start-up script on VTech's card: 609 bytes, listed as CD72CCC
	b := bytes.Repeat([]byte{1, 0, 0, 0}, 3)
	b = append(b, 0x0a)
	if VReaderChecksum(b) != 3+0x0a {
		t.Fatal(VReaderChecksum(b))
	}
}

func TestBuildVReaderHelperCard(t *testing.T) {
	src := os.Getenv("VREADER_CARD")
	if src == "" {
		t.Skip("VREADER_CARD not set")
	}
	orig, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	f0, _ := fatfs.Open(orig)
	stock, _ := f0.ReadFile("NAND1-1/EXEC_S~1")
	vers0, _ := f0.ReadFile("NAND1-2/VERSION.TXT")
	if !strings.Contains(string(vers0), "exec_script=v2010.0726.01/CD72CCC") || VReaderChecksum(stock) != 0xCD72CCC {
		t.Fatalf("the stock card's checksum is not reproduced: %X", VReaderChecksum(stock))
	}
	img := append([]byte(nil), orig...)
	if err := BuildVReaderHelperCard(img); err != nil {
		t.Fatal(err)
	}
	f, _ := fatfs.Open(img)
	script, _ := f.ReadFile("NAND1-1/EXEC_S~1")
	vers, _ := f.ReadFile("NAND1-2/VERSION.TXT")
	if !bytes.HasPrefix(script, bytes.TrimRight(stock, "\n")) || !strings.Contains(string(script), "/tmp/hopper/loop.sh < /dev/null") {
		t.Fatal("helper not added after the stock script")
	}
	want := "exec_script=v2010.0726.01/" + strings.ToUpper(strings.TrimLeft(strings.ToLower(hex32(VReaderChecksum(script))), "0"))
	if !strings.Contains(string(vers), want) || strings.Count(string(vers), "\r\n") != strings.Count(string(vers0), "\r\n") {
		t.Fatalf("VERSION.TXT: %q", vers)
	}
	for _, p := range []string{"NAND1-1/LINUX_~1.BIN", "NAND1-1/SYSTEM~1.BIN", "NAND1-1/SAPLAYER", "SDBOOT/SDBOOT.BIN", "LOADER/FATLOA~1.BIN", "NAND1-1/BOOKS/TITLE_1.BIN"} {
		a, _ := f0.ReadFile(p)
		b, err := f.ReadFile(p)
		if err != nil || !bytes.Equal(a, b) {
			t.Fatalf("%s changed", p)
		}
	}
	if err := BuildVReaderHelperCard(img); err == nil {
		t.Fatal("a card was given the helper twice")
	}
	for _, l := range strings.Split(string(script), "\n") {
		if strings.Count(l, "'")%2 != 0 {
			t.Fatalf("unbalanced quotes: %s", l)
		}
	}
}

func hex32(v uint32) string { return strings.ToUpper(strings.TrimLeft(fmtX(v), "0")) }

func fmtX(v uint32) string {
	const d = "0123456789ABCDEF"
	b := make([]byte, 8)
	for i := 7; i >= 0; i-- {
		b[i] = d[v&15]
		v >>= 4
	}
	return string(b)
}
