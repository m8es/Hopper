package arcade

import (
	"bytes"
	"testing"
)

// dkTestSets is one set of each board.
var dkTestSets = []string{"radarscp", "dkong", "dkongjr", "dkong3", "mario"}

// dkTestBoard makes a board whose program turns on the vertical blank
// interrupt and counts at 6100, then has the DMA chip copy 6900 to 7000.
func dkTestBoard(t *testing.T, name string) *dkong {
	t.Helper()
	prog := make([]byte, 0x100)
	copy(prog, []byte{
		0x31, 0x00, 0x68, // LD SP,6800
		0x21, 0x80, 0x00, // LD HL,0080
		0x7E, 0x23, // LD A,(HL); INC HL
		0xB7, 0x28, 0x07, // OR A; JR Z,+7
		0x5F, 0x56, 0x23, 0x7E, 0x23, 0x12, // LD E,A; LD D,(HL); INC HL; LD A,(HL); INC HL; LD (DE),A
		0x18, 0xF3, // JR back
		0x18, 0xFE, // JR $
	})
	// low byte (not 0), high byte, value
	table := []byte{0x84, 0x7D, 1, 0x84, 0x7E, 1}
	copy(prog[0x80:], table)
	copy(prog[0x66:], []byte{
		0xF5, 0x3A, 0x00, 0x61, 0x3C, 0x32, 0x00, 0x61, // count at 6100
		0xF1, 0xED, 0x45,
	})
	dir := t.TempDir()
	s := Lookup(name)
	fakeSet(t, dir, s, prog)
	rs, err := s.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if name == "dkongjr" { // its program ROM is scrambled, so put it in plain
		g, err := s.New(rs, s.Dips)
		if err != nil {
			t.Fatal(err)
		}
		b := g.(*dkong)
		for i, v := range prog {
			b.rom.prog[i] = v
		}
		return b
	}
	g, err := s.New(rs, s.Dips)
	if err != nil {
		t.Fatal(err)
	}
	return g.(*dkong)
}

// TestDkongBoard runs a little program on each board of the family.
func TestDkongBoard(t *testing.T) {
	for _, name := range dkTestSets {
		t.Run(name, func(t *testing.T) {
			g := dkTestBoard(t, name)
			for i := 0; i < 20; i++ {
				g.RunFrame(Input{})
			}
			if n := g.ram[0x100]; n < 18 || n > 20 {
				t.Errorf("%d vertical blank interrupts in 20 frames", n)
			}
			w0, h0 := 224, 256
			if name == "mario" {
				w0, h0 = 256, 224
			}
			if pix, w, h := g.Screen(nil); w != w0 || h != h0 || len(pix) != w*h*4 {
				t.Errorf("screen %dx%d", w, h)
			}
			want := 20 * 32000 / g.FrameRate()
			if n := float64(len(g.TakeAudio()) / 4); n < want-20 || n > want+20 {
				t.Errorf("%.0f samples of sound, not %.0f", n, want)
			}
		})
	}
}

// TestDkongSprites: each board's DMA chip copies the sprites, and they show.
func TestDkongSprites(t *testing.T) {
	for _, name := range dkTestSets {
		t.Run(name, func(t *testing.T) {
			g := dkTestBoard(t, name)
			for i := range 0x180 {
				g.ram[0x900+i] = byte(i*7 + 1)
			}
			if g.board < dkThree {
				g.Write(0x7D85, 0)
				g.Write(0x7808, 0x53)
				for _, w := range [][2]byte{{0, 0}, {0, 0x69}, {1, 0x7F}, {1, 0x81}, {2, 0}, {2, 0x70}, {3, 0x7F}, {3, 0x41}} {
					g.Write(0x7800+uint16(w[0]), w[1])
				}
				g.Write(0x7D85, 1)
			} else {
				g.Write(0x7E85, 0)
				for _, v := range []byte{
					0xC3, 0x7D, 0x00, 0x69, 0x7F, 0x01, // from 6900, 180 bytes
					0x14, 0x10, 0xAD, 0x00, 0x70, // both upwards, to 7000
					0x8A, 0xCF, 0x87, // when RDY is high; load, go
				} {
					g.Out(0, v)
				}
				if g.ram[0x1000] != 0 {
					t.Error("copied before it was asked")
				}
				g.Write(0x7E85, 1)
			}
			if !bytes.Equal(g.ram[0x900:][:0x180], g.ram[0x1000:][:0x180]) {
				t.Errorf("not copied: % x", g.ram[0x1000:][:16])
			}
		})
	}
}

// TestDkongSixteenSprites: a line has room for sixteen.
func TestDkongSixteenSprites(t *testing.T) {
	g := dkTestBoard(t, "dkong")
	for n := range g.rom.sprits {
		for i := range g.rom.sprits[n] {
			g.rom.sprits[n][i] = 1
		}
	}
	const y = 100
	for i := range 20 { // all on the line, 12 dots apart, so that none is hidden
		copy(g.ram[0x1000+i*4:], []byte{byte(0xF0 - 0xF9 - y + 0x100), 0, 0, byte(8 + i*12)})
	}
	var row [256]uint16
	g.sprites(&row, y)
	if row[15*12+15] == 0 || row[16*12+15] != 0 {
		t.Errorf("the 16th sprite is %d, the 17th %d", row[15*12+15], row[16*12+15])
	}
}

// TestDkongQuiet: with nothing playing, the analogue circuits settle.
func TestDkongQuiet(t *testing.T) {
	for _, name := range []string{"dkong", "dkongjr", "mario"} {
		g := dkTestBoard(t, name)
		for range 300 {
			g.RunFrame(Input{})
			g.TakeAudio()
		}
		g.RunFrame(Input{})
		for _, v := range g.TakeAudio() {
			if v != 0 && v != 1 && v < 0xFE {
				t.Errorf("%s hums", name)
				break
			}
		}
	}
}

func TestDkongControls(t *testing.T) {
	g := dkTestBoard(t, "dkong")
	g.controls(Input{P1: InRight | InB1 | InStart, Coin1: true})
	if g.in0 != 0x11 || g.in2 != 0x84 {
		t.Errorf("in0 %02x, in2 %02x", g.in0, g.in2)
	}
	g.controls(Input{P1: InRight | InUp}) // up is the newer
	if g.in0 != 0x04 {
		t.Errorf("a four-way stick gave %02x", g.in0)
	}
	g = dkTestBoard(t, "mario") // whose slots are the other way round
	g.controls(Input{Coin1: true})
	if g.in1 != 0x40 {
		t.Errorf("Mario Bros.' coin is %02x", g.in1)
	}
}

// TestDkongState: a state put back plays on exactly the same.
func TestDkongState(t *testing.T) {
	for _, name := range dkTestSets {
		g := dkTestBoard(t, name)
		for i := 0; i < 10; i++ {
			g.RunFrame(Input{P1: InB1})
		}
		g.TakeAudio()
		run := func() ([]byte, []byte) {
			for i := 0; i < 10; i++ {
				if i == 2 && g.board != dkThree {
					g.Write(0x7D00, 1)
					g.Write(0x7F07, 1)
				}
				g.RunFrame(Input{Coin1: i < 3})
			}
			p, _, _ := g.Screen(nil)
			return bytes.Clone(p), g.TakeAudio()
		}
		st := g.Snapshot(nil)
		p1, a1 := run()
		if err := g.Restore(st); err != nil {
			t.Fatal(name, err)
		}
		p2, a2 := run()
		if !bytes.Equal(p1, p2) || !bytes.Equal(a1, a2) {
			t.Errorf("%s: the state does not play on the same", name)
		}
	}
}
