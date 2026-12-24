package arcade

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// s16TestRegions are a set's ROMs, all zero, and its keys, all FF: a key
// that the MC-8123 leaves everything as it is with.
func s16TestRegions(t *testing.T, s *Set) Regions {
	t.Helper()
	dir := t.TempDir()
	fakeSet(t, dir, s, nil)
	for _, r := range s.Extra {
		name, _, _ := strings.Cut(r.Name, "|")
		if err := os.WriteFile(filepath.Join(dir, name), bytes.Repeat([]byte{0xFF}, r.Size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := s.Load(dir)
	if err != nil {
		t.Fatal(s.Name, err)
	}
	return rs
}

func s16Words(rs Regions, at int, w ...uint16) {
	for i, v := range w {
		binary.BigEndian.PutUint16(rs["maincpu"][at+2*i:], v)
	}
}

// s16TestBoard makes a board that counts its vertical blanks in the first
// word of the work RAM.
func s16TestBoard(t *testing.T, name string) *sys16 {
	t.Helper()
	s := Lookup(name)
	rs := s16TestRegions(t, s)
	s16Words(rs, 0, 0x00FF, 0x3000, 0x0000, 0x0400)
	s16Words(rs, 0x70, 0x0000, 0x0500) // interrupt 4
	prog := []uint16{}
	if s.Board == "System 16B" { // the memory map that Golden Axe has
		for i, v := range []uint16{0x02, 0x00, 0x02, 0x08, 0x00, 0x1F, 0x00, 0xFF, 0x00, 0x20, 0x01, 0x10, 0x00, 0x14, 0x00, 0xC4} {
			prog = append(prog, 0x13FC, v, 0x00FE, uint16(0x21+2*i)) // MOVE.B #v,FE0021+2i
		}
	}
	prog = append(prog, 0x46FC, 0x2000, 0x60FE) // MOVE #2000,SR; BRA *
	s16Words(rs, 0x400, prog...)
	s16Words(rs, 0x500, 0x5279, 0x00FF, 0x0000, 0x4E73)      // ADDQ #1,FF0000; RTE
	copy(rs["soundcpu"], []byte{0xF3, 0x18, 0xFE})        // DI; JR *
	copy(rs["soundcpu"][0x66:], []byte{0xDB, 0xC0, 0x32}) // the 16A's: IN A,(C0); LD (F800),A
	copy(rs["soundcpu"][0x69:], []byte{0x00, 0xF8, 0xED, 0x45})
	g, err := s.New(rs, s.Dips)
	if err != nil {
		t.Fatal(err)
	}
	return g.(*sys16)
}

func TestSys16Sets(t *testing.T) {
	n := 0
	for _, s := range Sets() {
		if s.Board != "System 16A" && s.Board != "System 16B" {
			continue
		}
		n++
		taken := map[string][]byte{}
		sizes := map[string]int{}
		for _, r := range s.ROMs {
			sizes[r.Region] = max(sizes[r.Region], r.end())
		}
		for k, v := range sizes {
			taken[k] = make([]byte, v)
		}
		for _, r := range s.ROMs {
			for i := range r.Size {
				at := r.Offset + i
				if r.Stride != 0 {
					at = r.Offset + i/r.Chunk*r.Stride + i%r.Chunk
				}
				if taken[r.Region][at]++; taken[r.Region][at] > 1 {
					t.Fatalf("%s: %s is over another ROM at %X of %s", s.Name, r.Name, at, r.Region)
				}
			}
		}
		if s.Parent != "" && Lookup(s.Parent) == nil {
			t.Errorf("%s: no parent %s", s.Name, s.Parent)
		}
	}
	if n < 40 {
		t.Errorf("only %d sets", n)
	}
}

// TestSys16Boot starts every set with empty ROMs and draws a picture.
func TestSys16Boot(t *testing.T) {
	for _, s := range Sets() {
		if s.Board != "System 16A" && s.Board != "System 16B" {
			continue
		}
		g, err := s.New(s16TestRegions(t, s), s.Dips)
		if err != nil {
			t.Fatal(s.Name, err)
		}
		g.(*sys16).show = true
		g.RunFrame(Input{})
		if _, w, h := g.Screen(nil); w != s16W || h != s16H {
			t.Errorf("%s: %d by %d", s.Name, w, h)
		}
	}
}

func TestSys16Interrupts(t *testing.T) {
	for _, name := range []string{"shinobi", "altbeast", "goldnaxe2", "aurail"} {
		g := s16TestBoard(t, name)
		for range 10 {
			g.RunFrame(Input{})
		}
		if n := g.ram[0]; n < 9 || n > 10 {
			t.Errorf("%s: %d interrupts in 10 frames", name, n)
		}
		if n := len(g.TakeAudio()) / 4; n < 5300 || n > 5360 {
			t.Errorf("%s: %d samples in 10 frames", name, n)
		}
	}
}

// TestSys16Latch sends a byte to the Z80 on the 16A, whose 8255 tells when
// it has been read.
func TestSys16Latch(t *testing.T) {
	g := s16TestBoard(t, "shinobi")
	g.RunFrame(Input{})
	g.Write8(0xC40007, 0xC0) // port A with a handshake
	g.Write8(0xC40001, 0x5A)
	if g.portC()&0x80 != 0 {
		t.Error("the latch isn't full")
	}
	g.RunFrame(Input{})
	if g.zram[0] != 0x5A || g.portC()&0x80 == 0 {
		t.Errorf("the Z80 got %02X, port C is %02X", g.zram[0], g.portC())
	}
}

// TestSys16Mapper moves the 16B's memory about.
func TestSys16Mapper(t *testing.T) {
	g := s16TestBoard(t, "aurail")
	g.RunFrame(Input{Coin1: true, P1: InLeft | InB1})
	if v := g.Read16(0xC41000); v != 0xFFFE {
		t.Errorf("the coin reads %04X", v)
	}
	if v := g.Read16(0xC41002); v != 0xFF7D {
		t.Errorf("the stick reads %04X", v)
	}
	if v := g.Read16(0xC42002); v&0xFF != 0xFF { // the coins' switches
		t.Errorf("the switches read %04X", v)
	}
	g.Write16(0x140000, 0x1234)
	g.mapWrite(0x1D, 0x18)
	if v := g.Read16(0x180000); v != 0x1234 {
		t.Errorf("the palette at its new place reads %04X", v)
	}
	// the mapper reads and writes for an 8751
	for r, v := range map[uint32]uint8{0: 0xBE, 1: 0xEF, 0xA: 0x7F, 0xB: 0x80, 0xC: 0x10} {
		g.mapWrite(r, v)
	}
	g.mapWrite(5, 1)
	if g.ram[0x10] != 0xBEEF {
		t.Errorf("the RAM has %04X", g.ram[0x10])
	}
}

// TestSys16MCU checks what stands in for the 8751s.
func TestSys16MCU(t *testing.T) {
	g := s16TestBoard(t, "goldnaxe2")
	g.RunFrame(Input{})
	g.ram[0x2CFC/2] = 0x8123
	g.ram[0x2C96/2] = 0 // cleared, as at a start with the memory kept
	g.RunFrame(Input{P1: InB1, P2: InB2, Coin1: true})
	if g.latch != 0x81 || g.ram[0x2CFC/2] != 0x23 {
		t.Errorf("sound %02X, and %04X is left", g.latch, g.ram[0x2CFC/2])
	}
	if a, b := g.ram[0x2CD0/2], g.ram[0x2C96/2]; a != 0xFDFB || b != 0xFE00 {
		t.Errorf("controls %04X and %04X", a, b)
	}
	g.ram[0x2C96/2] = 0
	g.mcuInputs(g.k.mcu, true)
	if g.ram[0x2C96/2] != 0xFE00 {
		t.Error("a cleared word stays so, which holds the test switch")
	}
	if g.ram[0x2CD8/2] != 0x048C || g.ram[0x2CDE/2] != 0x37BF {
		t.Error("no answer")
	}
}

// TestSys16Ciphers decrypts made-up data with made-up keys; the sums are of
// what the chips' published algorithms make of the same.
func TestSys16Ciphers(t *testing.T) {
	r := uint32(1)
	next := func() byte { r = r*1664525 + 1013904223; return byte(r >> 24) }
	h := uint32(2166136261)
	add := func(b byte) { h = (h ^ uint32(b)) * 16777619 }
	key := make([]byte, 0x2000)
	for i := range key {
		key[i] = next()
	}
	c := newFD1094(key, 0)
	for a := range uint32(0x40000) {
		v := uint16(next()) << 8
		d := c.decrypt(a, v|uint16(next()), uint8(a*7+a>>9))
		add(byte(d >> 8))
		add(byte(d))
	}
	if h != 0x5C4F99F1 {
		t.Errorf("FD1094: %08X", h)
	}
	h = 2166136261
	prog := make([]byte, 0x10000)
	for i := range prog {
		prog[i] = next()
	}
	ops, data := mc8123(prog, key)
	for i := range prog {
		add(ops[i])
		add(data[i])
	}
	if h != 0x24DCA7F7 {
		t.Errorf("MC-8123: %08X", h)
	}
}

// TestSys16States follows an FD1094 through its states.
func TestSys16States(t *testing.T) {
	key := make([]byte, 0x2000)
	key[0] = 0x33
	c := newFD1094(key, 0x10000)
	raw := func(a uint32) uint16 { return uint16(a*77 + 5) }
	want := func(what string, st uint8) {
		t.Helper()
		if v := c.word(0x2002, raw); v != c.decrypt(0x1001, raw(0x2002), st) {
			t.Errorf("%s: %04X", what, v)
		}
	}
	want("reset", 0)
	c.change(0x0012)
	want("state 12", 0x12)
	c.InIRQ = true
	want("an interrupt", 0x33)
	c.change(0x0045)
	want("a change in an interrupt", 0x33)
	c.change(0x0300)
	want("the end of it", 0x45)
	c.change(0x0200)
	want("as if in an interrupt", 0x33)
	c.change(0x0167)
	want("state 67 and out", 0x67)
}

func TestSys16NoKey(t *testing.T) {
	s := Lookup("goldnaxe1")
	if _, err := s.New(Regions{}, 0); err == nil || !strings.Contains(err.Error(), "317-0110.key") {
		t.Errorf("without its key: %v", err)
	}
}

// TestSys16Sprites draws one sprite on each board, and shrinks the 16B's.
func TestSys16Sprites(t *testing.T) {
	count := func(dst *[s16W * s16H]uint16) (n int) {
		for _, v := range dst {
			if v != 0 {
				n++
			}
		}
		return n
	}
	g := s16TestBoard(t, "shinobi")
	g.sprites[0], g.sprites[1] = 0x1234, 0x567F // seven pixels
	copy(g.spr[:], []uint16{20<<8 | 10, 0xBD + 5, 0, 0, 3 << 8, 0, 0, 0, 0xFF00})
	var a [s16W * s16H]uint16
	g.drawSpritesA(&a)
	if n := count(&a); n != 70 || a[11*s16W+5] != 0x31 || a[20*s16W+11] != 0x37 {
		t.Errorf("16A: %d pixels, %03X and %03X at the corners", n, a[11*s16W+5], a[20*s16W+11])
	}
	g = s16TestBoard(t, "aurail")
	g.sprites[0], g.sprites[1] = 0x1234, 0x567F
	copy(g.spr[:], []uint16{20<<8 | 10, 0xB8 + 5, 0, 0, 3, 0, 0, 0, 0, 0, 0x8000})
	a = [s16W * s16H]uint16{}
	g.drawSpritesB(&a)
	if n := count(&a); n != 70 || a[10*s16W+5] != 0x31 || a[19*s16W+11] != 0x37 {
		t.Errorf("16B: %d pixels, %03X and %03X at the corners", n, a[10*s16W+5], a[19*s16W+11])
	}
	g.spr[5] = 0x10 // half as wide
	a = [s16W * s16H]uint16{}
	g.drawSpritesB(&a)
	if n := count(&a); n < 50 || n > 60 { // a quarter of every 64 left out
		t.Errorf("16B, smaller: %d pixels", n)
	}
}

func TestSys16State(t *testing.T) {
	for _, name := range []string{"shinobi", "altbeast", "altbeast2"} {
		g := s16TestBoard(t, name)
		for range 5 {
			g.RunFrame(Input{})
		}
		g.TakeAudio()
		st := g.Snapshot(nil)
		run := func(g *sys16) []byte {
			for range 5 {
				g.RunFrame(Input{P1: InB1})
			}
			b, _, _ := g.Screen(nil)
			return append(g.Snapshot(append(b, g.TakeAudio()...)), byte(g.ram[0]))
		}
		want := run(g)
		o := s16TestBoard(t, name)
		if err := o.Restore(st); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(run(o), want) {
			t.Errorf("%s doesn't go on as it did", name)
		}
	}
}
