package arcade

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// fakeSet writes a zip holding made-up chips of the right names and sizes
// for set s, with prog at the start of the program ROMs.
func fakeSet(t *testing.T, dir string, s *Set, prog []byte) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, s.Name+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	roms := s.ROMs
	if s.BIOS == "" { // the board's own chips, where they have no zip of their own
		roms = append(roms[:len(roms):len(roms)], s.BIOSROMs...)
	}
	for _, r := range roms {
		w, _ := z.Create(r.names()[0])
		b := make([]byte, r.Size)
		if r.Region == "maincpu" && r.Offset == 0 {
			copy(b, prog)
		}
		if r.Region == "proms" {
			for i := range b {
				b[i] = byte(i)
			}
		}
		w.Write(b)
	}
	z.Close()
	f.Close()
}

// TestPacmanBoard runs a little program on the Pac-Man board: it sets IM 2
// with a vector, enables the vertical blank interrupt and counts
// interrupts in RAM, and writes a tile.
func TestPacmanBoard(t *testing.T) {
	dir := t.TempDir()
	prog := []byte{
		0x31, 0xF0, 0x4F, // LD SP,4FF0
		0xED, 0x5E, // IM 2
		0x3E, 0x00, 0xED, 0x47, // LD A,0; LD I,A
		0x3E, 0x40, 0xD3, 0x00, // LD A,40; OUT (0),A  (vector -> 0040)
		0x3E, 0x01, 0x32, 0x00, 0x50, // LD A,1; LD (5000),A
		0x3E, 0x07, 0x32, 0x40, 0x40, // LD A,7; LD (4040),A: a tile
		0xFB,       // EI
		0x18, 0xFE, // JR $
	}
	// the IM 2 table entry at 0040 points to the handler at 0050
	full := make([]byte, 0x80)
	copy(full, prog)
	full[0x40], full[0x41] = 0x50, 0x00
	copy(full[0x50:], []byte{
		0xF5,             // PUSH AF
		0xAF,             // XOR A
		0x32, 0x00, 0x50, // LD (5000),A: clears the latch
		0x3A, 0x00, 0x4C, // LD A,(4C00)
		0x3C,             // INC A
		0x32, 0x00, 0x4C, // LD (4C00),A
		0x3E, 0x01, 0x32, 0x00, 0x50, // LD A,1; LD (5000),A
		0xF1,       // POP AF
		0xFB,       // EI
		0xED, 0x4D, // RETI
	})
	s := Lookup("pacman")
	fakeSet(t, dir, s, full)
	rs, err := s.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.New(rs, s.Dips)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		g.RunFrame(Input{})
	}
	p := g.(*pacman)
	if n := p.ram[0xC00]; n < 9 || n > 10 {
		t.Errorf("%d interrupts in 10 frames", n)
	}
	if p.ram[0x040] != 7 {
		t.Errorf("tile not written")
	}
	pix, w, h := g.Screen(nil)
	if w != 224 || h != 288 || len(pix) != w*h*4 {
		t.Errorf("screen %dx%d", w, h)
	}
	if len(g.TakeAudio()) == 0 {
		t.Error("no sound samples")
	}
}

// TestLoadMissing: a set without its chips says which are missing.
func TestLoadMissing(t *testing.T) {
	dir := t.TempDir()
	f, _ := os.Create(filepath.Join(dir, "pacman.zip"))
	z := zip.NewWriter(f)
	w, _ := z.Create("pacman.6e")
	w.Write(make([]byte, 0x1000))
	z.Close()
	f.Close()
	if _, err := Lookup("pacman").Load(dir); err == nil {
		t.Error("an incomplete set loaded")
	}
}
