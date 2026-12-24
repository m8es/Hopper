package arcade

import (
	"bytes"
	"testing"
)

// ppTestBoard is a board where each processor counts its interrupts: the
// Z80 at 3000, and the Z8002s in the video memory all three share.
func ppTestBoard(t *testing.T, name string) *polepos {
	t.Helper()
	prog := make([]byte, 0x100)
	copy(prog, []byte{
		0x31, 0x00, 0x84, // LD SP,8400
		0xED, 0x56, // IM 1
		0x3E, 0x01, 0x32, 0x00, 0xA0, // interrupts on
		0x32, 0x04, 0xA0, 0x32, 0x05, 0xA0, // the Z8002s out of reset
		0xFB,       // EI
		0x18, 0xFE, // JR $
	})
	copy(prog[0x38:], []byte{
		0xF5, 0xAF, 0x32, 0x00, 0xA0, // the latch off
		0x32, 0x00, 0xA1, // the watchdog
		0x3A, 0x00, 0x30, 0x3C, 0x32, 0x00, 0x30, // count
		0x3E, 0x01, 0x32, 0x00, 0xA0, // the latch on
		0xF1, 0xFB, 0xC9,
	})
	dir := t.TempDir()
	s := Lookup(name)
	fakeSet(t, dir, s, prog)
	rs, err := s.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range [2]string{"sub", "sub2"} {
		put := func(at int, ws ...uint16) {
			for _, w := range ws {
				rs[r][at], rs[r][at+1] = byte(w>>8), byte(w)
				at += 2
			}
		}
		count := uint16(0x9000 + 2*i)
		put(2, 0x4000, 0x40)
		put(0x18, 0x4000, 0x80) // the interrupt's
		put(0x40,
			0x210F, 0xA800+uint16(i)*0x100, // LD R15,#: the stack
			0x2101, 0x0001, 0x6F01, 0x6000, // interrupts on
			0x7C06, 0xE8FF) // EI NVI; JR to itself
		put(0x80,
			0x6102, count, 0xA920, 0x6F02, count, // count
			0x2103, 0x0000, 0x6F03, 0x6000, 0x6F01, 0x6000, // put it away
			0x7B00) // IRET
	}
	g, err := s.New(rs, s.Dips)
	if err != nil {
		t.Fatal(err)
	}
	return g.(*polepos)
}

// TestPoleposBoard: the Z80 has two interrupts a frame and the Z8002s one,
// and it sees the low bytes of the memory they share.
func TestPoleposBoard(t *testing.T) {
	for _, name := range []string{"polepos", "polepos2"} {
		g := ppTestBoard(t, name)
		for i := 0; i < 20; i++ {
			g.RunFrame(Input{})
		}
		b := ppBus{g}
		if n := b.Read(0x3000) + 1; n < 38 || n > 40 { // it starts from FF
			t.Errorf("%s: the Z80 had %d interrupts in 20 frames", name, n)
		}
		for i := uint16(0); i < 2; i++ {
			if n := b.Read(0x4800 + i); n < 18 || n > 20 {
				t.Errorf("%s: Z8002 %d had %d interrupts in 20 frames", name, i, n)
			}
		}
		if pix, w, h := g.Screen(nil); w != 256 || h != 224 || len(pix) != w*h*4 {
			t.Errorf("%s: screen %dx%d", name, w, h)
		}
		if n := len(g.TakeAudio()); n != 20*528*4 {
			t.Errorf("%s: %d bytes of sound", name, n)
		}
	}
}

// TestPoleposWheel: keys and the stick turn the wheel, which the 53XX is
// told of a step at a time.
func TestPoleposWheel(t *testing.T) {
	g := ppTestBoard(t, "polepos")
	turn := func(n int, in Input) int {
		was := g.turned
		for i := 0; i < n; i++ {
			g.controls(in)
		}
		return g.turned - was
	}
	if l, r := turn(30, Input{P1: InLeft}), turn(30, Input{P1: InRight}); l >= 0 || r != -l {
		t.Errorf("left turned %d, right %d", l, r)
	}
	if n := turn(30, Input{Stick: true, StickX: 32767}); n < 230 || n > 240 {
		t.Errorf("the stick turned %d", n)
	}
	// each look at the wheel is one step, with its way
	g.turned = -3
	for i := 0; i < 5; i++ {
		g.steer()
	}
	if g.turned != 0 || g.turnRight {
		t.Errorf("%d steps left, right %v", g.turned, g.turnRight)
	}
}

// TestPoleposState: a state put back plays on exactly the same.
func TestPoleposState(t *testing.T) {
	g := ppTestBoard(t, "polepos2")
	for i := 0; i < 10; i++ {
		g.RunFrame(Input{P1: InB1 | InLeft})
	}
	g.TakeAudio()
	st := g.Snapshot(nil)
	run := func() ([]byte, []byte, [len(g.video)]uint16) {
		for i := 0; i < 10; i++ {
			g.RunFrame(Input{Coin1: i < 3, P1: InRight})
		}
		p, _, _ := g.Screen(nil)
		return p, g.TakeAudio(), g.video
	}
	p1, a1, v1 := run()
	if err := g.Restore(st); err != nil {
		t.Fatal(err)
	}
	p2, a2, v2 := run()
	if !bytes.Equal(p1, p2) || !bytes.Equal(a1, a2) || v1 != v2 {
		t.Error("something is different after a state")
	}
}
