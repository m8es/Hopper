package fatfs

import (
	"bytes"
	"fmt"
	"testing"
)

func TestBuild(t *testing.T) {
	files := map[string][]byte{
		"NAND1-1/SystemManager":           bytes.Repeat([]byte("s"), 5000),
		"NAND1-1/saplayer":                []byte("player"),
		"NAND1-2/Music/Groovin' ABC.mp3":  bytes.Repeat([]byte{1, 2, 3}, 70000),
		"NAND1-2/Titles/Base/Story/1.swf": []byte("swf"),
		"README.TXT":                      []byte("hi"),
	}
	for i := 0; i < 300; i++ {
		files[fmt.Sprintf("NAND1-2/Audio/p%05d.wav", i)] = []byte{byte(i)}
	}
	img, err := Build(64<<20, files)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Open(img)
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range files {
		got, err := f.ReadFile(p)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: %v (%d bytes, want %d)", p, err, len(got), len(want))
		}
	}
}

func TestFilesRoundTrip(t *testing.T) {
	files := map[string][]byte{"A/Long File Name.txt": []byte("x"), "B.TXT": bytes.Repeat([]byte("y"), 9000), "Deep/er/Path/z.bin": nil}
	img, err := Build(32<<20, files)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := Open(img)
	got := f.Files()
	for p, d := range files {
		if !bytes.Equal(got[p], d) {
			t.Fatalf("%s: %q", p, got[p])
		}
	}
	if len(got) != len(files) {
		t.Fatal(got)
	}
}
