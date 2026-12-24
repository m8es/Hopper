package arcade

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// ngTestRegions is a made-up board and cartridge. The 68000's program, in
// the BIOS, sets the picture up and then counts vertical blanks at 100000
// and raster interrupts at 100002; the Z80's answers each command with the
// next number.
func ngTestRegions() Regions {
	bios := make([]byte, 0x20000)
	w := func(at int, v ...uint16) {
		for i, x := range v {
			binary.BigEndian.PutUint16(bios[at+2*i:], x)
		}
	}
	w(0, 0x0010, 0xF300, 0x00C0, 0x0200) // the stack and the start
	w(25*4, 0x00C0, 0x0300, 0x00C0, 0x0320, 0x00C0, 0x0340)
	p := []uint16{}
	put := func(a uint32, v uint16) { // MOVE.W #v,a
		p = append(p, 0x33FC, v, uint16(a>>16), uint16(a))
	}
	vram := func(a, v uint16) { put(0x3C0000, a); put(0x3C0002, v) }
	put(0x401FFE, 0x000F) // the backdrop: blue
	put(0x400002, 0x0F00) // colour 1 of palette 0: red
	put(0x400022, 0x00F0) // and of palette 1: green
	put(0x3C0004, 1)
	vram(0x7000+3*32+4, 0x0002) // text: character 2 at column 3, line 4
	vram(1<<6, 1)               // sprite 1: tile 1
	vram(1<<6+1, 0x0100)
	vram(0x8001, 0x0FFF)
	vram(0x8201, (496-100)<<7|1) // y 100 of the picture, one tile
	vram(0x8401, 50<<7)
	put(0x3C0008, 0) // the raster timer: 100 lines after each vertical blank
	put(0x3C0006, 0x0050)
	put(0x3C000A, 100*384)
	put(0x320000, 0x0300) // a command to the Z80
	p = append(p, 0x46FC, 0x2000)
	loop := len(p)
	p = append(p, 0x13C0, 0x0030, 0x0001) // the watchdog
	p = append(p, 0x33F9, 0x0032, 0x0000, 0x0010, 0x0004)
	p = append(p, 0x6000, uint16(2*(loop-len(p)-1)))
	w(0x200, p...)
	w(0x300, 0x5279, 0x0010, 0x0000, 0x33FC, 4, 0x003C, 0x000C, 0x4E73)
	w(0x320, 0x5279, 0x0010, 0x0002, 0x33FC, 2, 0x003C, 0x000C, 0x4E73)
	w(0x340, 0x33FC, 1, 0x003C, 0x000C, 0x4E73)

	sm1 := make([]byte, 0x20000)
	copy(sm1, []byte{0x31, 0xFF, 0xFF, 0xD3, 0x08, 0x18, 0xFE})        // LD SP,FFFF; OUT (8),A; JR $
	copy(sm1[0x66:], []byte{0xDB, 0x00, 0x3C, 0xD3, 0x0C, 0xED, 0x45}) // IN A,(0); INC A; OUT (0C),A; RETN

	c := make([]byte, 0x100)
	for y := range 16 { // tile 1: all colour 1, in plane 0
		c[0x80+4*y], c[0xC0+4*y] = 0xFF, 0xFF
	}
	sfix := make([]byte, 0x20000)
	for i := range 32 {
		sfix[2*32+i] = 0x11
	}
	lo := make([]byte, 0x20000)
	for i := range lo {
		lo[i] = byte(i) // no shrinking
	}
	return Regions{"maincpu": make([]byte, 0x80000), "mainbios": bios, "audiobios": sm1, "audiocpu": make([]byte, 0x20000),
		"sprites": c, "fixed": make([]byte, 0x20000), "fixedbios": sfix, "zoomy": lo, "adpcma": make([]byte, 0x1000)}
}

func TestNeoGeoBoard(t *testing.T) {
	mk := func() *neogeo {
		g, err := newNeoGeo(ngTestRegions(), 0xFF, ngCart{})
		if err != nil {
			t.Fatal(err)
		}
		return g.(*neogeo)
	}
	g := mk()
	for range 60 {
		g.RunFrame(Input{})
	}
	if n := g.Read16(0x100000); n < 59 || n > 60 {
		t.Errorf("%d vertical blanks in 60 frames", n)
	}
	if n := g.Read16(0x100002); n < 58 || n > 60 {
		t.Errorf("%d raster interrupts in 60 frames", n)
	}
	if v := g.Read16(0x100004); v>>8 != 4 {
		t.Errorf("the Z80 answered %02X", v>>8)
	}
	pix, w, _ := g.Screen(nil)
	at := func(x, y int) [3]byte { return [3]byte(pix[4*(y*w+x):]) }
	red, green, blue := at(3*8, 4*8-16), at(50, 100), at(0, 0)
	if red[0] < 0xE0 || red[1] != 0 || green[1] < 0xE0 || green[0] != 0 || blue[2] < 0xE0 {
		t.Errorf("text %v, sprite %v, backdrop %v", red, green, blue)
	}
	for _, p := range [][2]int{{49, 100}, {66, 100}, {50, 99}, {50, 116}} {
		if at(p[0], p[1]) != blue {
			t.Errorf("the sprite reaches %v", p)
		}
	}
	if at(65, 115) != green {
		t.Error("the sprite is too small")
	}
	if n := len(g.TakeAudio()) / 4; n < 32000*60/60 || n > 33000 {
		t.Errorf("%d sound samples in 60 frames", n)
	}

	// a restored board goes on exactly as the one it was taken from
	b := mk()
	if err := b.Restore(g.Snapshot(nil)); err != nil {
		t.Fatal(err)
	}
	g.RunFrame(Input{})
	b.RunFrame(Input{})
	if !bytes.Equal(g.Snapshot(nil), b.Snapshot(nil)) {
		t.Error("the restored board went another way")
	}
}

// Every cartridge's chips lie in their regions without overlap (but for
// a few whose patches lie over the first), and its protection is known.
func TestNeoGeoSets(t *testing.T) {
	n := 0
	patched := map[string]bool{"samsho2k": true, "aof2a": true, "fatfursa": true, "rbff1a": true}
	for _, s := range Sets() {
		if s.BIOS != "neogeo" {
			continue
		}
		n++
		used := map[string]map[int]bool{}
		for _, r := range s.ROMs {
			if used[r.Region] == nil {
				used[r.Region] = map[int]bool{}
			}
			for o := 0; o < r.Size && !patched[s.Name]; o += 0x8000 {
				at := r.Offset + o
				if r.Stride != 0 {
					at = r.Offset + o/r.Chunk*r.Stride
				}
				if used[r.Region][at] {
					t.Errorf("%s: %s overlaps at %s %X", s.Name, r.Name, r.Region, at)
					break
				}
				used[r.Region][at] = true
			}
		}
		for _, k := range []string{"maincpu", "audiocpu", "adpcma", "sprites"} {
			if used[k] == nil {
				t.Errorf("%s has no %s", s.Name, k)
			}
		}
	}
	if n < 200 {
		t.Errorf("%d sets", n)
	}
}

// Every kind of protection takes ROMs of its games' sizes.
func TestNeoGeoCarts(t *testing.T) {
	for _, name := range []string{"viewpoin", "kof94", "kof98", "kof99", "garou", "garouo", "mslug3", "kof2000", "kof2002",
		"matrim", "mslug4", "mslug5", "svc", "samsho5", "samsh5sp", "kof2003", "kof2003h", "preisle2", "pnyaa", "rotd"} {
		s := Lookup(name)
		rs := Regions{}
		for _, r := range append(s.ROMs, s.BIOSROMs...) {
			if e := r.end(); e > len(rs[r.Region]) {
				rs[r.Region] = make([]byte, e)
			}
		}
		if _, err := s.New(rs, 0xFF); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Without neogeo.zip a game says what it needs, and is still known.
func TestNeoGeoNeedsBIOS(t *testing.T) {
	dir := t.TempDir()
	s := Lookup("nam1975")
	fakeSet(t, dir, s, nil)
	path := filepath.Join(dir, "nam1975.zip")
	if Find(path) != s {
		t.Error("nam1975 isn't known without the board's ROMs")
	}
	if _, err := s.LoadZip(path); err == nil || !bytes.Contains([]byte(err.Error()), []byte("neogeo.zip")) {
		t.Errorf("the error is %v", err)
	}
	os.Remove(path)
}
