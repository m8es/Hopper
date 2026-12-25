package ui

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOfficialUSA(t *testing.T) {
	got := officialUSA([]string{
		"Tetris (World).zip", "Tetris (World) (Rev 1).zip",
		"Kwirk (USA, Europe).zip", "Kwirk (Japan).zip",
		"Boxxle (USA).zip", "Boxxle (USA, Europe) (Rev 1).zip", "Boxxle (USA) (Beta).zip",
		"Game (USA) (Proto 2).zip", "Game (USA) (Unl).zip", "Game (USA) (Possible Proto).zip",
		"Contra (World) (Contra Anniversary Collection).zip",
		"Asterix (Europe) (En,Fr).zip", "notes.zip",
	})
	want := []string{"Boxxle (USA, Europe) (Rev 1).zip", "Kwirk (USA, Europe).zip", "Tetris (World) (Rev 1).zip"}
	if !slices.Equal(got, want) {
		t.Errorf("picked %q, want %q", got, want)
	}
}

func TestDropCollection(t *testing.T) {
	rom := make([]byte, 0x8000)
	copy(rom[0x104:], []byte{0xCE, 0xED, 0x66, 0x66, 0xCC, 0x0D, 0x00, 0x0B})
	zipped := func(name string) []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		w, _ := z.Create(name)
		w.Write(rom)
		z.Close()
		return b.Bytes()
	}
	rom[3], rom[0xB2] = 0xEA, 0x96
	d := t.TempDir()
	p := filepath.Join(d, "Nintendo.zip")
	writeZip(t, p, map[string][]byte{
		"One (USA).zip": zipped("One (USA).gb"), "One (Japan).zip": zipped("One (Japan).gb"), "Two (World).zip": zipped("Two (World).gbc"),
		"Three (USA).zip": zipped("Three (USA).gba"),
	})
	a := NewApp(t.TempDir(), 1)
	say := func(string) {}
	msg, err := a.addDropped(p, say)
	if err != nil || !strings.Contains(msg, "Added 3 game") {
		t.Fatalf("%q, %v", msg, err)
	}
	for f, want := range map[string]bool{"GB/One (USA).zip": true, "GBC/Two (World).zip": true, "GBA/Three (USA).zip": true, "GB/One (Japan).zip": false} {
		if _, err := os.Stat(filepath.Join(a.Dir, "Cartridges", filepath.FromSlash(f))); (err == nil) != want {
			t.Errorf("%s: there %v, want %v", f, err == nil, want)
		}
	}
	// one by itself goes in whatever it is called, and to its own console
	one := filepath.Join(d, "One (Japan).zip")
	os.WriteFile(one, zipped("One (Japan).gb"), 0o644)
	if _, sys, err := identifyDrop(one); sys != "GB" || err != nil {
		t.Errorf("a Game Boy game's zip went to %q (%v)", sys, err)
	}
}

// With a real collection: HOPPER_COLLECTION=its.zip
func TestRealCollection(t *testing.T) {
	p := os.Getenv("HOPPER_COLLECTION")
	if p == "" {
		t.Skip("no HOPPER_COLLECTION")
	}
	a := NewApp(t.TempDir(), 1)
	msg, err := a.addDropped(p, func(string) {})
	t.Log(msg, err)
	sys := map[string]int{}
	for _, g := range a.games {
		sys[g.sys.ID]++
	}
	ents, _ := os.ReadDir(filepath.Join(a.Dir, "Cartridges", "GB"))
	var b strings.Builder
	for _, e := range ents {
		b.WriteString(strings.TrimSuffix(e.Name(), ".zip") + "\n")
	}
	os.WriteFile(os.Getenv("HOPPER_LIST"), []byte(b.String()), 0o644)
}
