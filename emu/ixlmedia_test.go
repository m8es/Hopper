package emu

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"leapemu/fatfs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIXLMedia(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "Photos"), 0o755)
	os.MkdirAll(filepath.Join(dir, "Music"), 0o755)
	im := image.NewRGBA(image.Rect(0, 0, 800, 300))
	for i := range im.Pix {
		im.Pix[i] = 200
	}
	var b bytes.Buffer
	png.Encode(&b, im)
	os.WriteFile(filepath.Join(dir, "Photos", "Wide & Long.png"), b.Bytes(), 0o644)
	os.WriteFile(filepath.Join(dir, "Photos", "broken.jpg"), []byte("no"), 0o644)
	os.WriteFile(filepath.Join(dir, "Photos", "notes.txt"), []byte("no"), 0o644)
	os.WriteFile(filepath.Join(dir, "Music", "Song.mp3"), []byte("ID3"), 0o644)
	files := map[string][]byte{
		"NAND1-2/XML/photoPlayList.xml": []byte("<Contents>\n  <photo1>/mnt/nand1-2/Photos/Photo_01.jpg</photo1>\n  <photo3>/mnt/nand1-2/Photos/Photo_03.jpg</photo3>\n</Contents>"),
	}
	probs := ixlAddMedia(files, dir)
	if len(probs) != 1 || !strings.HasPrefix(probs[0], "broken.jpg") {
		t.Errorf("problems %q", probs)
	}
	pl := string(files["NAND1-2/XML/photoPlayList.xml"])
	if !strings.Contains(pl, "<photo4>/mnt/nand1-2/Photos/Wide _ Long.jpg</photo4>") {
		t.Errorf("photo list:\n%s", pl)
	}
	if !strings.Contains(string(files["NAND1-2/XML/audioPlayList.xml"]), "<Song1>/mnt/nand1-2/Music/Song.mp3</Song1>") {
		t.Errorf("song list:\n%s", files["NAND1-2/XML/audioPlayList.xml"])
	}
	p, err := jpeg.Decode(bytes.NewReader(files["NAND1-2/Photos/Wide _ Long.jpg"]))
	if err != nil {
		t.Fatal(err)
	}
	if p.Bounds().Dx() != 320 || p.Bounds().Dy() != 240 {
		t.Fatalf("photo %v", p.Bounds())
	}
	// 800x300 fits as 320x120: black bars above and below
	if r, _, _, _ := p.At(160, 10).RGBA(); r > 0x1000 {
		t.Errorf("top bar not black: %v", color.RGBAModel.Convert(p.At(160, 10)))
	}
	if r, _, _, _ := p.At(160, 120).RGBA(); r < 0xb000 {
		t.Errorf("middle not the picture: %v", color.RGBAModel.Convert(p.At(160, 120)))
	}
	// a card listing them all has nothing pending: the broken picture is not
	// a reason to remake it
	card, err := ixlBuildCard(files)
	if err != nil {
		t.Fatal(err)
	}
	if ixlMediaPending(card, dir) {
		t.Error("pending after adding")
	}
	os.WriteFile(filepath.Join(dir, "Music", "New.mp3"), []byte("ID3"), 0o644)
	if !ixlMediaPending(card, dir) {
		t.Error("a new song is not pending")
	}
	// a second run adds nothing
	before := string(files["NAND1-2/XML/photoPlayList.xml"])
	ixlAddMedia(files, dir)
	if string(files["NAND1-2/XML/photoPlayList.xml"]) != before {
		t.Error("added twice")
	}
}

func TestIXLChildName(t *testing.T) {
	files := map[string][]byte{"NAND1-2/XML/userProfiles.xml": []byte("<Contents>\n" + ixlFirstProfile + "</Contents>")}
	card, err := ixlBuildCard(files)
	if err != nil {
		t.Fatal(err)
	}
	if !ixlRename(card, "Ava Rose") || ixlRename(card, "Ava Rose") {
		t.Fatal("rename did not report the change once")
	}
	f, _ := fatfs.Open(card)
	x, _ := f.ReadFile("NAND1-2/XML/userProfiles.xml")
	if !strings.Contains(string(x), "<name>Ava Rose</name>") || strings.Contains(string(x), "Player") {
		t.Fatalf("profiles:\n%s", x)
	}
	if got := CleanIXLName("  Zoë <b>&Max-O'Neil long  "); got != "Zo bMax-O'Ne" {
		t.Errorf("cleaned %q", got)
	}
	dir := t.TempDir()
	if err := SetIXLChildName(dir, "Sam"); err != nil || IXLChildName(dir) != "Sam" {
		t.Errorf("stored name %q, %v", IXLChildName(dir), err)
	}
}
