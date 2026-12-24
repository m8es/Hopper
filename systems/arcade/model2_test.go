package arcade

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// fakeM2 is a board of set name with made-up ROMs: an i960 program that
// counts in RAM and a 68000 program that does the same.
func fakeM2(t *testing.T, name string) *model2 {
	t.Helper()
	s := Lookup(name)
	rs := Regions{}
	for _, r := range s.ROMs {
		if e := r.end(); e > len(rs[r.Region]) {
			rs[r.Region] = make([]byte, e)
		}
	}
	p := func(o int, v uint32) { binary.LittleEndian.PutUint32(rs["prog"][o:], v) }
	p(4, 0x100)         // the PRCB
	p(12, 0x1000)       // the first instruction
	p(0x118, 0x0050F00) // the interrupt stack
	p(0x1000, 0x59<<24|16<<19|16<<14|1<<11|1)
	p(0x1004, 0x92<<24|16<<19|0x3000) // st g0, 0x00500000
	p(0x1008, 0x00500000)
	p(0x100C, 0x08000000|(0xFFFFFF&^3-0xC+4)) // b 0x1000
	copy(rs["sndcpu"], []byte{0, 0, 0x80, 0, 0, 0x60, 1, 0})
	copy(rs["sndcpu"][0x100:], []byte{0x52, 0xB9, 0, 0, 0x10, 0, 0x60, 0xF8}) // addq.l #1,$1000; bra
	g, err := s.New(rs, s.Dips)
	if err != nil {
		t.Fatal(err)
	}
	return g.(*model2)
}

// TestModel2State: a board put back to a state goes on exactly as it did.
func TestModel2State(t *testing.T) {
	for _, name := range []string{"hotd", "stcc", "topskatr"} {
		g := fakeM2(t, name)
		in := Input{P1: InB1 | InLeft}
		for i := 0; i < 3; i++ {
			g.RunFrame(in)
		}
		if n := binary.LittleEndian.Uint32(g.ram2); n < 100000 || g.cpu.Bad != 0 {
			t.Fatalf("%s: the program counted to %d (%d bad instructions)", name, n, g.cpu.Bad)
		}
		if n := binary.BigEndian.Uint32(g.snd.ram[0x1000:]); n < 1000 {
			t.Fatalf("%s: the sound program counted to %d", name, n)
		}
		g.fifoIn = []uint32{1, 2, 3}
		g.geo.polys = append(g.geo.polys, m2Poly{n: 3, z: 7})
		g.snd.chip.dsp.temp[3] = 9
		g.eeprom.Mem[5] = 0x1234
		g.TakeAudio()
		was := g.Snapshot(nil)

		on := func() ([]byte, []byte) {
			var snd []byte
			for i := 0; i < 3; i++ {
				g.RunFrame(in)
				snd = append(snd, g.TakeAudio()...)
			}
			return g.Snapshot(nil), snd
		}
		s1, a1 := on()
		g.eeprom.Mem[5], g.gunX = 0, 0
		if err := g.Restore(was); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(g.Snapshot(nil), was) {
			t.Fatalf("%s: the restored state isn't the captured one", name)
		}
		s2, a2 := on()
		if !bytes.Equal(s1, s2) || !bytes.Equal(a1, a2) || len(a1) == 0 {
			t.Errorf("%s: the board went on differently after a restore", name)
		}
		// the 68000 and the SCSP still share one RAM
		if &g.snd.ram[0] != &g.snd.chip.ram[0] {
			t.Errorf("%s: the sound RAM came apart", name)
		}
		if g.Restore(was[:len(was)/2]) == nil || g.Restore(nil) == nil {
			t.Errorf("%s: a cut state loaded", name)
		}
		if !bytes.Equal(g.Snapshot(nil), s2) {
			t.Errorf("%s: a cut state changed the board", name)
		}
	}
}

// TestM2Sets: every ROM of the listed sets lies in its region, no two on
// top of each other, and the board starts with them.
func TestM2Sets(t *testing.T) {
	for i := range m2Defs {
		d := &m2Defs[i]
		if m2Cabinets[d.Cabinet] == nil {
			t.Fatalf("%s: no cabinet %q", d.Name, d.Cabinet)
		}
		used := map[string]map[int]string{}
		for _, r := range d.ROMs {
			if n := d.Sizes[r.Region]; n > 0 && r.end() > n {
				t.Errorf("%s: %s ends at %X of %X", d.Name, r.Name, r.end(), n)
			}
			if used[r.Region] == nil {
				used[r.Region] = map[int]string{}
			}
			step, n := 0x10000, r.Size
			if r.Stride > 0 {
				n = r.Size / r.Chunk * r.Stride
			}
			for o := 0; o < n; o += step {
				if was, ok := used[r.Region][r.Offset+o]; ok {
					t.Fatalf("%s: %s lies on %s", d.Name, r.Name, was)
				}
				used[r.Region][r.Offset+o] = r.Name
			}
		}
		g := fakeM2(t, d.Name)
		g.RunFrame(Input{})
		if len(g.prog) != 0x200000 || len(g.data) != 0x2000000 {
			t.Errorf("%s: regions %X %X", d.Name, len(g.prog), len(g.data))
		}
	}
	rs := (&m2Def{Sizes: map[string]int{"poly": 8}, Repeats: []m2Repeat{{"poly", 2, 2, 8}}}).regions(Regions{"poly": {1, 2, 3, 4}})
	if !bytes.Equal(rs["poly"], []byte{1, 2, 3, 4, 3, 4, 3, 4}) {
		t.Errorf("repeats: %v", rs["poly"])
	}
}

// TestM2Cabinets reads the controls the way a program does, through the
// I/O chip.
func TestM2Cabinets(t *testing.T) {
	const io = 0x01C00000
	analog := func(g *model2) (v [4]uint8) {
		g.Write8(io+0x1E, 0)
		for i := range v {
			v[i] = g.Read8(io + 0x1E)
		}
		return
	}
	hold := func(g *model2, in Input) {
		for i := 0; i < 15; i++ {
			g.RunFrame(in)
		}
	}
	g := fakeM2(t, "stcc")
	hold(g, Input{})
	if b, c, d := g.Read8(io+2), g.Read8(io+4), g.Read8(io+6); b != 0xFF || c != 0xFF || d != 0xFF {
		t.Errorf("stcc at rest: %02X %02X %02X", b, c, d)
	}
	if v := analog(g); v != [4]uint8{0x80, 0, 0, 0xFF} {
		t.Errorf("stcc at rest: %02X", v)
	}
	hold(g, Input{P1: InLeft | InB1 | InUp | InStart | InB4, Coin1: true})
	if b, c := g.Read8(io+2), g.Read8(io+4); b != 0xBE || c != 0xEE {
		t.Errorf("stcc: %02X %02X", b, c)
	}
	if v := analog(g); v != [4]uint8{0, 0xFF, 0, 0xFF} {
		t.Errorf("stcc: %02X", v)
	}
	g.Write8(io, 1) // port B shows the EEPROM's data line
	if b := g.Read8(io + 2); b&0xDF != 0xDE {
		t.Errorf("stcc with the EEPROM: %02X", b)
	}

	g = fakeM2(t, "overrev") // its pedals read high when released
	hold(g, Input{Stick: true, StickX: 32767, StickY: -32768})
	if v := analog(g); v != [4]uint8{0xFF, 0xFF, 0, 0xFF} {
		t.Errorf("overrev: %02X", v)
	}
	if c := g.Read8(io + 4); c != 0xFF {
		t.Errorf("overrev: the stick shifted: %02X", c)
	}

	g = fakeM2(t, "waverunr")
	hold(g, Input{P1: InB1 | InB4 | InRight | InUp})
	if c, d := g.Read8(io+4), g.Read8(io+6); c != 0xFE || d != 0xF7 {
		t.Errorf("waverunr: %02X %02X", c, d)
	}
	if v := analog(g); v != [4]uint8{0xFF, 0xFF, 0, 0xFF} { // the lever reads low when gripped
		t.Errorf("waverunr: %02X", v)
	}

	g = fakeM2(t, "topskatr")
	hold(g, Input{P1: InB1 | InB2 | InB4 | InLeft})
	if b, c := g.Read8(io+2), g.Read8(io+4); b != 0x5F || c != 0xFE {
		t.Errorf("topskatr: %02X %02X", b, c)
	}
	if v := analog(g); v != [4]uint8{0xFF, 0x80, 0xFF, 0xFF} { // high to the left
		t.Errorf("topskatr: %02X", v)
	}

	g = fakeM2(t, "bel")
	if g.eeprom.Mem[12] != 0 || g.eeprom.Mem[13] != 0xFF00 {
		t.Error("bel: the guns aren't calibrated")
	}
	hold(g, Input{Stick: true, StickX: 32767, StickY: 32767})
	if v := analog(g); v[0] < 0xFE || v[1] != 0x80 || v[2] < 0xFE || v[3] != 0x80 {
		t.Errorf("bel: %02X", v)
	}

	// what the board keeps with the power off comes back
	g.Write8(0x01D00010, 0x5A)
	g.eeprom.Mem[1] = 0xABCD
	b, dirty := g.NVRAM()
	if _, again := g.NVRAM(); !dirty || again {
		t.Error("NVRAM: dirty is wrong")
	}
	g = fakeM2(t, "topskatr")
	g.SetNVRAM(b)
	if g.Read8(0x01D00010) != 0x5A || g.eeprom.Mem[1] != 0xABCD {
		t.Error("NVRAM didn't come back")
	}
}

// A timer reads its count while it runs and 0xFFFFF once it has run out;
// Touring Car loads its courses only while one reads high.
func TestM2Timer(t *testing.T) {
	g := fakeM2(t, "stcc")
	g.Write32(0x00F0000C, 0x1234)
	if v := g.Read32(0x00F0000C); v != 0x1234 {
		t.Fatalf("running: %x", v)
	}
	// it counts at 25 MHz: a frame's worth runs out in a frame, twice as
	// much doesn't
	const frame = m2Clock / 57
	g.Write32(0x00F00000, frame-1000)
	g.Write32(0x00F00004, 2*frame-1000)
	g.RunFrame(Input{})
	if g.timer[0] != 0 || g.timer[1] < frame-3000 || g.timer[1] > frame {
		t.Fatalf("after a frame: %d %d", g.timer[0], g.timer[1])
	}
	g.timer[3] = 0
	if v := g.Read32(0x00F0000C); v != 0xFFFFF {
		t.Fatalf("run out: %x", v)
	}
}
