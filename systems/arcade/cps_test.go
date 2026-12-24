package arcade

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every set's chips lie apart in their regions, and its tiles fill what its
// PAL can ask for.
func TestCPSSets(t *testing.T) {
	n := map[string]int{}
	for _, s := range Sets() {
		if s.Board != "CPS-1" && s.Board != "CPS-2" {
			continue
		}
		n[s.Board]++
		// a chip takes some of the eight byte lanes, for a stretch
		type place struct {
			lanes    uint8
			from, to int
			name     string
		}
		used := map[string][]place{}
		size := map[string]int{}
		for _, r := range s.ROMs {
			p := place{0xFF, r.Offset / 8, (r.end() + 7) / 8, r.Name}
			if r.Stride != 0 {
				p.lanes = 0
				for l := r.Offset % r.Stride; l < 8; l += r.Stride {
					p.lanes |= (1<<r.Chunk - 1) << l
				}
			}
			for _, q := range used[r.Region] {
				if p.lanes&q.lanes != 0 && p.from < q.to && q.from < p.to {
					t.Errorf("%s: %s lies over %s in %s", s.Name, p.name, q.name, r.Region)
				}
			}
			used[r.Region] = append(used[r.Region], p)
			size[r.Region] = max(size[r.Region], r.end())
		}
		for _, k := range []string{"maincpu", "audiocpu"} {
			if size[k] < 0x8000 {
				t.Errorf("%s: %X bytes of %s", s.Name, size[k], k)
			}
		}
		if s.Parent != "" && Lookup(s.Parent) == nil {
			t.Errorf("%s: no parent %s", s.Name, s.Parent)
		}
	}
	if n["CPS-1"] < 170 || n["CPS-2"] < 310 {
		t.Errorf("sets: %v", n)
	}
}

// The ciphers give what MAME's give for the same made-up bytes.
func TestCPSCiphers(t *testing.T) {
	rom := make([]uint16, 0x100000)
	b := make([]byte, 0x8000)
	s := uint32(1)
	for i := range rom {
		s = s*1103515245 + 12345
		rom[i] = uint16(s >> 16)
		if i < len(b)/2 {
			binary.LittleEndian.PutUint16(b[2*i:], rom[i])
		}
	}
	h := uint32(2166136261)
	hash := func(b byte) { h = (h ^ uint32(b)) * 16777619 }
	for _, v := range cps2Decrypt(rom, [2]uint32{0xDEADBEEF, 0x0BADF00D}, 0x100000) {
		hash(byte(v))
		hash(byte(v >> 8))
	}
	if h != 0xC9A7F2DC {
		t.Errorf("the CPS-2's: %08X", h)
	}
	for i, k := range [][4]uint32{kabukiWof, kabukiDino, kabukiPunisher, kabukiSlammast} {
		h = 2166136261
		ops, data := kabuki(b, k)
		for j := range ops {
			hash(ops[j])
			hash(data[j])
		}
		if want := [4]uint32{0xFBA727C8, 0xAD212836, 0x6F28B0A9, 0x1793A9B8}[i]; h != want {
			t.Errorf("Kabuki %d: %08X, want %08X", i, h, want)
		}
	}
}

// The bytes of a .key file give the key, and a dead battery's none.
func TestCPS2Key(t *testing.T) {
	want := [10]uint16{0xDEAD, 0xBEEF, 0x0BAD, 0xF00D, 0x2000, 0x0007, 0x0838, 0x4000, 0x0900, 0x0300}
	f := make([]byte, 20)
	for i := range 160 {
		if want[i/16]>>(15-i%16)&1 != 0 {
			at := (317 - i) % 160
			f[at/8] |= 0x80 >> (at % 8)
		}
	}
	if k, l := cps2KeyFile(f); k != [2]uint32{0xDEADBEEF, 0x0BADF00D} || l != 0x400000 {
		t.Errorf("%08X, limit %X", k, l)
	}
	if _, l := cps2KeyFile(bytes.Repeat([]byte{0xFF}, 20)); l != 0 {
		t.Errorf("a dead board's limit is %X", l)
	}
}

// 68000 code for the tests' programs.
type cpsProgram []uint16

func (p *cpsProgram) put(v uint16, a uint32) { // MOVE.W #v,(a).L
	*p = append(*p, 0x33FC, v, uint16(a>>16), uint16(a))
}

// cpsTestROMs is a board's worth of made-up ROMs: a program that draws a
// red layer with a green and a blue sprite, and then copies the controls to
// RAM for ever; tile 1 is all pen 1, and the rest clear.
func cpsTestROMs(two bool) Regions {
	video := uint32(0x900000)
	a := uint32(0x800100)
	p := cpsProgram{}
	word := func(at uint32, v uint16) { p.put(v, video+at) }
	// palette at 910000: sprites' first two, and layer 2's
	word(0x10000+2*1, 0xF0F0)
	word(0x10000+2*17, 0xF00F)
	word(0x10800+2*1, 0xFF00)
	// layer 2 at 904000: the tile in column 5, row 2 (and 16 pixels up)
	word(0x4000+4*(2+5*16), 1)
	sprite := func(at uint32, x, y, code, attr uint16) {
		p.put(x, at)
		p.put(y, at+2)
		p.put(code, at+4)
		p.put(attr, at+6)
	}
	obj := video
	if two {
		obj = 0x708000
	}
	sprite(obj, 88, 40, 1, 0) // over the tile's right half
	sprite(obj+8, 96, 40, 1, 1)
	if two {
		p.put(0x6000|88, obj) // in front of the layer
		p.put(0x2000|96, obj+8)
		p.put(0x8000, obj+16+2)
		p.put(0x2000, 0x400004) // the layer's priority: 2
		p.put(64, 0x400008)
		p.put(16, 0x40000A)
		p.put(1, 0x8040E0) // show them
		p.put(0x3200, 0x400004)
		p.put(0x0230, 0x400004)
	} else {
		p.put(0xFF00, obj+16+6)
	}
	p.put(0x9000, a+0x00)
	p.put(0x9040, a+0x04)
	p.put(0x9040, a+0x02)
	p.put(0x9080, a+0x06)
	p.put(0, a+0x10)
	p.put(0, a+0x12)
	p.put(4, a+0x22)
	b := a + 0x40
	p.put(0x3F, b+0x30)
	p.put(4|2<<6|0<<8|1<<10|3<<12, b+0x26) // layer 2 alone, sprites over it
	p.put(0x9100, a+0x0A)
	p = append(p, 0x46FC, 0x2000) // interrupts on
	in := uint16(0x0000)
	hi := uint16(0x0080)
	if two {
		in, hi = 0x4000, 0x0080
	}
	loop := len(p)
	p = append(p, 0x33F9, hi, in, 0x00FF, 0x0000) // MOVE.W the controls,FF0000
	p = append(p, 0x60F4)
	_ = loop

	rs := Regions{}
	rom := make([]byte, 0x80000)
	binary.BigEndian.PutUint32(rom, 0xFFFFF0)
	binary.BigEndian.PutUint32(rom[4:], 0x1000)
	binary.BigEndian.PutUint32(rom[0x68:], 0x800)
	binary.BigEndian.PutUint32(rom[0x70:], 0x800)
	for i, v := range []uint16{0x5279, 0x00FF, 0x0010, 0x4E73} { // count the interrupts
		binary.BigEndian.PutUint16(rom[0x800+2*i:], v)
	}
	for i, v := range p {
		binary.BigEndian.PutUint16(rom[0x1000+2*i:], v)
	}
	rs["maincpu"] = rom
	gfx := bytes.Repeat([]byte{0xFF}, 0x200000)
	at := 128
	if two { // layers are in the second 8 MB
		gfx = bytes.Repeat([]byte{0xFF}, 0x1000000)
	}
	for _, o := range []int{at, len(gfx)/2 + at} {
		for i := 0; i < 128; i += 4 {
			copy(gfx[o+i:], []byte{0xFF, 0, 0, 0})
		}
	}
	if two { // shuffle them as the ROMs are
		for i := 0; i < len(gfx); i += 0x200000 {
			cpsShuffle(gfx[i : i+0x200000])
		}
	}
	rs["gfx"] = gfx
	z := make([]byte, 0x10000)
	copy(z, []byte{0x18, 0xFE}) // the Z80 waits
	rs["audiocpu"] = z
	if two {
		rs["qsound"] = make([]byte, 0x10000)
	} else {
		rs["oki"] = make([]byte, 0x40000)
	}
	return rs
}

func cpsShuffle(b []byte) {
	if len(b) == 16 {
		return
	}
	h, q := len(b)/2, len(b)/4
	t := append([]byte(nil), b[q:h]...)
	copy(b[q:h], b[h:h+q])
	copy(b[h:], t)
	cpsShuffle(b[:h])
	cpsShuffle(b[h:])
}

func TestCPSBoards(t *testing.T) {
	pal := &cpsMapper{[4]uint32{0x8000}, []cpsRange{{15, 0, 0x7FFF, 0}}}
	for _, two := range []bool{false, true} {
		k := &cpsKind{b: cpsB21DEF, mapper: pal, hz: 10000000, in2: 0x36, pad: cpsPadSix}
		if two {
			k = &cpsKind{b: cpsB21DEF, mapper: cpsPalCps2, hz: cps2Hz, pad: cpsPadSix, flags: cpsTwo | cpsDead}
		}
		game, err := newCPS(cpsTestROMs(two), 0xFFFFFF, k)
		if err != nil {
			t.Fatal(err)
		}
		g := game.(*cps)
		for range 5 {
			g.RunFrame(Input{P1: InRight | InB1, P2: InUp | InB3})
		}
		if g.cpu.Bad != 0 {
			t.Fatalf("two %v: %d bad instructions", two, g.cpu.Bad)
		}
		pix, w, h := g.Screen(nil)
		if w != 384 || h != 224 {
			t.Fatalf("%d by %d", w, h)
		}
		at := func(x, y int) uint32 { return binary.LittleEndian.Uint32(pix[4*(y*w+x):]) & 0xFFFFFF }
		const red, green, blue = 0x0000FF, 0x00FF00, 0xFF0000
		// the tile is at 80-95, 32-47 and the sprites at 88 and 96, 40; the
		// picture starts at 64, 16. The first sprite wins on the CPS-1, the
		// second (which doesn't pass behind anything here) on the CPS-2.
		mid := uint32(green)
		if two {
			mid = blue
		}
		for _, c := range []struct {
			x, y int
			want uint32
		}{{16, 16, red}, {23, 23, red}, {24, 23, red}, {24, 24, green}, {31, 31, green},
			{32, 24, mid}, {39, 39, mid}, {40, 24, blue}, {47, 39, blue}, {15, 16, 0}, {48, 30, 0}, {24, 40, 0}} {
			if got := at(c.x, c.y); got != c.want {
				t.Errorf("two %v: %d,%d is %06X, want %06X", two, c.x, c.y, got, c.want)
			}
		}
		if got := g.ram[0]; got != ^uint16(0x4811) {
			t.Errorf("two %v: the controls read %04X", two, got)
		}
		if g.ram[8] != 5 {
			t.Errorf("two %v: %d interrupts in 5 frames", two, g.ram[8])
		}
		if n := len(g.TakeAudio()) / 4; n < 2670 || n > 2695 { // 5/59.6 s at 32 kHz
			t.Errorf("two %v: %d samples of sound", two, n)
		}

		// a state put back in another board runs on the same
		st := g.Snapshot(nil)
		game, _ = newCPS(cpsTestROMs(two), 0xFFFFFF, k)
		if err := game.(*cps).Restore(st); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			g.RunFrame(Input{P1: InB2})
			game.RunFrame(Input{P1: InB2})
		}
		if !bytes.Equal(g.Snapshot(nil), game.(*cps).Snapshot(nil)) {
			t.Errorf("two %v: the state doesn't run on the same", two)
		}
	}
}

// The EEPROM wired for bytes.
func TestEEPROMBytes(t *testing.T) {
	e := newEEPROM93C46x8()
	send := func(v uint32, n int) (out uint32) {
		for i := n - 1; i >= 0; i-- {
			d := v>>i&1 != 0
			e.write(true, false, d)
			e.write(true, true, d)
			out <<= 1
			if e.readDO() {
				out |= 1
			}
		}
		return
	}
	end := func() { e.write(false, false, false) }
	send(0x260, 10) // writing on
	end()
	send(0x280|0x15, 10)
	send(0xA7, 8)
	end()
	e.busy = 0
	send(0x300|0x15, 10)
	if v := send(0, 8); v != 0xA7 {
		t.Errorf("read %02X", v)
	}
	end()
	if e.Mem[0x0A] != 0xFFA7 {
		t.Errorf("the word is %04X", e.Mem[0x0A])
	}
}

// A key file is found in the zip or loose beside it, and a set without one
// says which it wants.
func TestCPS2KeyFinding(t *testing.T) {
	dir := t.TempDir()
	key := bytes.Repeat([]byte{0x5A}, 20)
	s := &Set{Name: "made", ROMs: []ROM{{"a.bin", 4, "maincpu", 0, 0, 0, false}},
		Extra: []ROM{{"made.key", 20, "key", 0, 0, 0, false}}}
	pack := func(files map[string][]byte) string {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for n, d := range files {
			w, _ := z.Create(n)
			w.Write(d)
		}
		z.Close()
		p := filepath.Join(dir, "made.zip")
		if err := os.WriteFile(p, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	load := func(p string) Regions {
		rs, err := s.LoadZip(p)
		if err != nil {
			t.Fatal(err)
		}
		return rs
	}
	if rs := load(pack(map[string][]byte{"a.bin": {1, 2, 3, 4}, "made.key": key})); !bytes.Equal(rs["key"], key) {
		t.Errorf("in the zip: %X", rs["key"])
	}
	p := pack(map[string][]byte{"a.bin": {1, 2, 3, 4}})
	if rs := load(p); rs["key"] != nil {
		t.Errorf("no file: %X", rs["key"])
	}
	more := pack(map[string][]byte{"made.key": key})
	if err := os.Rename(more, filepath.Join(dir, "made-tables.zip")); err != nil {
		t.Fatal(err)
	}
	pack(map[string][]byte{"a.bin": {1, 2, 3, 4}})
	if rs := load(p); !bytes.Equal(rs["key"], key) {
		t.Errorf("in another zip: %X", rs["key"])
	}
	os.Remove(filepath.Join(dir, "made-tables.zip"))
	if err := os.WriteFile(filepath.Join(dir, "made.key"), key, 0o644); err != nil {
		t.Fatal(err)
	}
	if rs := load(p); !bytes.Equal(rs["key"], key) {
		t.Errorf("beside the zip: %X", rs["key"])
	}
	rs := cpsTestROMs(true)
	real := Lookup("ssf2t")
	if _, err := real.New(rs, real.Dips); err == nil || !strings.Contains(err.Error(), "ssf2t.key") {
		t.Errorf("without a key: %v", err)
	}
}

// A table is named after its chip, and undoes the cipher word by word.
func TestCPS2Table(t *testing.T) {
	if n := cps2TableNames("sfxe.03c|sfxe-03.3c"); n != "sfxex.03c|sfxe-03x.3c" {
		t.Error(n)
	}
	rom := []uint16{0x1234, 0x5678, 0x9ABC}
	code := cps2Table(rom, []byte{0x00, 0xFF, 0x10, 0x01})
	if code[0] != 0x12CB || code[1] != 0x4679 || code[2] != 0x9ABC || rom[0] != 0x1234 {
		t.Errorf("%04X from %04X", code, rom)
	}
}
