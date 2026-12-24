package arcade

import (
	"bytes"
	"testing"
)

var wmNames = []string{"defender", "stargate", "robotron", "joust", "bubbles", "sinistar"}

// wmTestBoard makes a board whose 6809 lets the 64-line interrupt in and
// counts at A000 while it feeds the watchdog; the sound board sits still.
func wmTestBoard(t *testing.T, name string) *williams {
	t.Helper()
	s := Lookup(name)
	dir := t.TempDir()
	fakeSet(t, dir, s, nil)
	rs, err := s.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	pia, dog := []byte{0xCC, 0x00}, []byte{0xC3, 0xFC}
	if name != "defender" {
		pia, dog = []byte{0xC8, 0x0C}, []byte{0xCB, 0xFF}
	}
	copy(rs["maincpu"][0x1000:], []byte{ // E000
		0x10, 0xCE, 0xBF, 0x00, // LDS #BF00
		0x86, 0x05, 0xB7, pia[0], pia[1] + 3, // LDA #5; STA the control of port B
		0x1C, 0xEF, // ANDCC #EF
		0x20, 0xFE, // BRA *
	})
	copy(rs["maincpu"][0x1100:], []byte{ // E100
		0x7C, 0xA0, 0x00, // INC A000
		0xB6, pia[0], pia[1] + 2, // LDA port B
		0x86, 0x39, 0xB7, dog[0], dog[1], // LDA #39; STA the watchdog
		0x3B, // RTI
	})
	copy(rs["maincpu"][0x2FF8:], []byte{0xE1, 0x00, 0, 0, 0, 0, 0xE0, 0x00})
	copy(rs["soundcpu"][0x4900:], []byte{0x20, 0xFE}) // BRA *
	copy(rs["soundcpu"][0x4FFE:], []byte{0xF9, 0x00})
	g, err := s.New(rs, 0)
	if err != nil {
		t.Fatal(err)
	}
	return g.(*williams)
}

func TestWilliamsBoard(t *testing.T) {
	for _, name := range wmNames {
		g := wmTestBoard(t, name)
		for range 20 {
			g.RunFrame(Input{})
		}
		if n := g.vram[0xA000]; n < 78 || n > 81 { // four a frame
			t.Errorf("%s: %d interrupts in 20 frames", name, n)
		}
		w0, h0 := wmW, wmH
		if name == "sinistar" {
			w0, h0 = h0, w0
		}
		if pix, w, h := g.Screen(nil); w != w0 || h != h0 || len(pix) != w*h*4 {
			t.Errorf("%s: screen %dx%d", name, w, h)
		}
		want := 20 * 32000 / g.FrameRate()
		if n := float64(len(g.TakeAudio()) / 4); n < want-5 || n > want+5 {
			t.Errorf("%s: %.0f samples of sound, not %.0f", name, n, want)
		}
	}
}

func TestWilliamsBlit(t *testing.T) {
	g := wmTestBoard(t, "robotron")
	b := (*wmBus)(g)
	copy(g.vram[0xA100:], []byte{0x12, 0x03, 0x40, 0x56}) // two by two
	run := func(ctl byte) [4]byte {
		for _, a := range []uint16{0x2030, 0x2031, 0x2130, 0x2131, 0x2230, 0x2231} {
			g.vram[a] = 0xEE
		}
		for i, v := range []byte{0x99, 0xA1, 0x00, 0x20, 0x30, 2 ^ 4, 2 ^ 4} {
			b.Write(0xCA01+uint16(i), v)
		}
		b.Write(0xCA00, ctl)
		return [4]byte{g.vram[0x2030], g.vram[0x2130], g.vram[0x2031], g.vram[0x2131]}
	}
	for _, c := range []struct {
		name string
		ctl  byte
		want [4]byte
	}{
		{"copy", wmBlitDstCol, [4]byte{0x12, 0x03, 0x40, 0x56}},
		{"transparent", wmBlitDstCol | wmBlitMask, [4]byte{0x12, 0xE3, 0x4E, 0x56}},
		{"one colour", wmBlitDstCol | wmBlitMask | wmBlitSolid, [4]byte{0x99, 0xE9, 0x9E, 0x99}},
		{"shifted", wmBlitDstCol | wmBlitShift, [4]byte{0x01, 0x20, 0x34, 0x05}},
		{"left dots only", wmBlitDstCol | wmBlitNoRight, [4]byte{0x1E, 0x0E, 0x4E, 0x5E}},
	} {
		if got := run(c.ctl); got != c.want {
			t.Errorf("%s: % x, not % x", c.name, got, c.want)
		}
	}
	// Sinistar keeps its blocks out of the memory past the picture
	g = wmTestBoard(t, "sinistar")
	b = (*wmBus)(g)
	b.Write(0xC900, 4)
	g.vram[0xA100] = 7
	for i, v := range []byte{0, 0xA1, 0, 0x74, 0, 5, 5} {
		b.Write(0xCA01+uint16(i), v)
	}
	b.Write(0xCA00, 0)
	if g.vram[0x7400] != 0 {
		t.Error("the window did not hold")
	}
}

func TestWilliamsControls(t *testing.T) {
	g := wmTestBoard(t, "robotron")
	for _, c := range []struct {
		in   Input
		a, b byte
	}{
		{Input{P1: InUp | InAimRight}, 0x01, 0x02},
		{Input{P1: InB4 | InB3}, 0x40, 0x01},
		{Input{P1: InStart, P2: InDown}, 0x90, 0},
	} {
		if g.controls(c.in); g.switches[0] != c.a || g.switches[1] != c.b {
			t.Errorf("Robotron %+v: %02x %02x", c.in, g.switches[0], g.switches[1])
		}
	}
	g = wmTestBoard(t, "sinistar")
	g.controls(Input{})
	if g.switches[0] != 0x77 {
		t.Errorf("Sinistar's stick rests at %02x", g.switches[0])
	}
	g.controls(Input{Stick: true, StickX: 32767, StickY: -10000})
	if g.switches[0] != 0x86 {
		t.Errorf("Sinistar's stick leans at %02x", g.switches[0])
	}
	g = wmTestBoard(t, "joust")
	g.controls(Input{P1: InB1, P2: InLeft})
	if g.pick = true; g.pia[0].Port[0].in() != 4 {
		t.Error("Joust's player 1 is not there")
	}
	if g.pick = false; g.pia[0].Port[0].in() != 1 {
		t.Error("Joust's player 2 is not there")
	}
}

// TestWilliamsWatchdog: a program that stops is started again.
func TestWilliamsWatchdog(t *testing.T) {
	g := wmTestBoard(t, "joust")
	g.RunFrame(Input{})
	g.cpu.PC, g.cpu.CC = 0xE00B, 0xFF // the loop, deaf to interrupts
	n := g.vram[0xA000]
	for range 12 {
		g.RunFrame(Input{})
	}
	if g.vram[0xA000] == n {
		t.Error("it stayed stopped")
	}
}

func TestWilliamsNVRAM(t *testing.T) {
	g := wmTestBoard(t, "stargate")
	g.NVRAM()
	(*wmBus)(g).Write(0xCC10, 0x35)
	b, changed := g.NVRAM()
	if _, again := g.NVRAM(); !changed || again || b[0x10] != 0xF5 {
		t.Errorf("changed %v, then %v, holding %02x", changed, again, b[0x10])
	}
}

func TestWilliamsState(t *testing.T) {
	for _, name := range wmNames {
		g := wmTestBoard(t, name)
		run := func() []byte {
			for i := range 10 {
				g.pal[0] = byte(i * 9)
				g.snd.DAC = byte(i * 40)
				g.RunFrame(Input{Coin1: i < 3})
			}
			p, _, _ := g.Screen(nil)
			return append(bytes.Clone(p), g.TakeAudio()...)
		}
		run()
		st := g.Snapshot(nil)
		a := run()
		if err := g.Restore(st); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, run()) {
			t.Errorf("%s: the state does not play on the same", name)
		}
	}
}
