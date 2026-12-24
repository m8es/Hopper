package arcade

import (
	"bytes"
	"testing"
)

// galTestSets is one set of each board.
var galTestSets = []string{"bosco", "galaga", "xevious", "digdug"}

func galTestBoard(t *testing.T, name string, prog []byte) (*galaga, Regions, Game) {
	t.Helper()
	dir := t.TempDir()
	s := Lookup(name)
	fakeSet(t, dir, s, prog)
	rs, err := s.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	// the 51XX's place: at each interrupt it puts out A5
	mcu := rs["mcu51"]
	clear(mcu)
	copy(mcu, []byte{
		0x68, 0x20, // JPL 020
		0x95, 0x23, 0x01, // LI 5; RSTC; OUTO
		0x9A, 0x21, 0x01, // LI A; SETC; OUTO
		0x3E, 0x04, 0x3C, // EN external; RTI
	})
	copy(mcu[0x20:], []byte{0x3E, 0x04, 0xE2}) // EN external; JMP 022
	sub := rs["sub"]
	copy(sub, []byte{0x3E, 0x5A, 0x32, 0x80, 0x90, 0x18, 0xFE}) // LD A,5A; LD (9080),A; JR $
	copy(rs["sub2"], []byte{0x31, 0x00, 0x86, 0x18, 0xFE})      // LD SP,8600; JR $
	copy(rs["sub2"][0x66:], []byte{0xF5, 0x3A, 0x02, 0x85, 0x3C, 0x32, 0x02, 0x85, 0xF1, 0xED, 0x45})
	g, err := s.New(rs, s.Dips)
	if err != nil {
		t.Fatal(err)
	}
	b, ok := g.(*galaga)
	if !ok {
		b = g.(galDigDugBoard).galaga
	}
	return b, rs, g
}

func galTestProgram() []byte {
	p := make([]byte, 0x100)
	copy(p, []byte{
		0x31, 0x00, 0x87, // LD SP,8700
		0xED, 0x56, // IM 1
		0x3E, 0x01, 0x32, 0x20, 0x68, // interrupts on
		0x32, 0x23, 0x68, // the others out of reset
		0xFB,       // EI
		0x18, 0xFE, // JR $
	})
	copy(p[0x38:], []byte{
		0xF5, 0xAF, 0x32, 0x20, 0x68, // the latch off
		0x32, 0x30, 0x68, // the watchdog
		0x3A, 0x00, 0x85, 0x3C, 0x32, 0x00, 0x85, // count at 8500
		0x3E, 0x71, 0x32, 0x00, 0x71, // read the 51XX
		0x3E, 0x01, 0x32, 0x20, 0x68, // the latch on
		0xF1, 0xFB, 0xC9,
	})
	copy(p[0x66:], []byte{
		0xF5, 0x3A, 0x00, 0x70, 0x32, 0x01, 0x85, // the byte to 8501
		0x3E, 0x10, 0x32, 0x00, 0x71, // the 06XX off
		0xF1, 0xED, 0x45,
	})
	return p
}

// TestGalagaBoard runs a little program on each board of the family: the
// Z80s see each other's memory and get their interrupts, and a byte comes
// from a custom chip through the 06XX.
func TestGalagaBoard(t *testing.T) {
	for _, name := range galTestSets {
		t.Run(name, func(t *testing.T) {
			b, _, g := galTestBoard(t, name, galTestProgram())
			for i := 0; i < 20; i++ {
				g.RunFrame(Input{})
			}
			if n := *b.at(0x8500); n < 18 || n > 20 {
				t.Errorf("%d vertical blank interrupts in 20 frames", n)
			}
			if n := *b.at(0x8502); n < 36 || n > 40 {
				t.Errorf("the third CPU had %d interrupts in 20 frames", n)
			}
			if v := *b.at(0x8501); v != 0xA5 {
				t.Errorf("read %02x from the 51XX", v)
			}
			pix, w, h := g.Screen(nil)
			if len(pix) != w*h*4 || w*h != 288*224 {
				t.Errorf("screen %dx%d", w, h)
			}
			if n := len(g.TakeAudio()); n != 20*528*4 {
				t.Errorf("%d bytes of sound", n)
			}
		})
	}
}

// TestGalagaState: a state put back plays on exactly the same.
func TestGalagaState(t *testing.T) {
	for _, name := range galTestSets {
		b, _, g := galTestBoard(t, name, galTestProgram())
		b.video = 0xFF
		for i := 0; i < 10; i++ {
			g.RunFrame(Input{P1: InB1})
		}
		g.TakeAudio()
		run := func() ([]byte, []byte) {
			for i := 0; i < 10; i++ {
				g.RunFrame(Input{Coin1: i < 3})
			}
			p, _, _ := g.Screen(nil)
			return p, g.TakeAudio()
		}
		st := g.(Snapshotter).Snapshot(nil)
		p1, a1 := run()
		if err := g.(Snapshotter).Restore(st); err != nil {
			t.Fatal(name, err)
		}
		p2, a2 := run()
		if !bytes.Equal(p1, p2) || !bytes.Equal(a1, a2) {
			t.Errorf("%s: a different picture or sound after a state", name)
		}
	}
}

// TestGalagaStars: the field comes back every 256 frames of standing still
// less the cycle's missing step, and all four sets have 63 stars to see.
func TestGalagaStars(t *testing.T) {
	seen := map[byte]int{}
	for set := byte(0); set < 4; set++ {
		s := galStars{Reg: galStarSeed, On: true, A: set, B: set, X: 7}
		s.frame(galGalaga)
		first := append([]galStar(nil), s.Seen...)
		s.frame(galGalaga)
		if len(first) != len(s.Seen) {
			t.Fatal("the field changed")
		}
		for i := range first {
			if first[i] != s.Seen[i] {
				t.Fatal("the field moved at speed 7, which is still")
			}
		}
		seen[set] = len(first)
	}
	for set, n := range seen {
		if n < 45 || n > 64 { // some are above or below the screen
			t.Errorf("set %d shows %d stars", set, n)
		}
	}
}

// TestGalagaEAROM: Dig Dug's memory needs an erase before a write, and
// keeps its contents.
func TestGalagaEAROM(t *testing.T) {
	var e galEAROM
	put := func(a, v byte) {
		e.Addr, e.Data = a, v
		e.control(0x0E) // erase
		e.control(0)
		e.control(0x0A) // write
		e.control(0)
	}
	put(3, 0x55)
	put(3, 0xA6)
	e.Data = 0
	e.control(0x09) // read, on the clock's fall
	e.control(0x08)
	if e.Data != 0xA6 || !e.Changed {
		t.Errorf("read back %02x, changed %v", e.Data, e.Changed)
	}
}
