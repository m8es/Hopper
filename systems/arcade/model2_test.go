package arcade

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"leapemu/core/multipcm"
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
	if s.Board == "Model 2" {
		copy(rs["sndcpu"], []byte{0, 0xF0, 0x80, 0, 0, 0, 1, 0})
		copy(rs["sndcpu"][0x100:], []byte{0x52, 0xB9, 0, 0xF0, 0x10, 0, 0x60, 0xF8}) // addq.l #1,$F01000; bra
	} else {
		copy(rs["sndcpu"], []byte{0, 0, 0x80, 0, 0, 0x60, 1, 0})
		copy(rs["sndcpu"][0x100:], []byte{0x52, 0xB9, 0, 0, 0x10, 0, 0x60, 0xF8}) // addq.l #1,$1000; bra
	}
	g, err := s.New(rs, s.Dips)
	if err != nil {
		t.Fatal(err)
	}
	return g.(*model2)
}

// TestModel2State: a board put back to a state goes on exactly as it did.
func TestModel2State(t *testing.T) {
	for _, name := range []string{"hotd", "stcc", "topskatr", "von", "zerogun", "doa", "srallyc", "daytona"} {
		g := fakeM2(t, name)
		in := Input{P1: InB1 | InLeft}
		for i := 0; i < 3; i++ {
			g.RunFrame(in)
		}
		if n := binary.LittleEndian.Uint32(g.ram2); n < 100000 || g.cpu.Bad != 0 {
			t.Fatalf("%s: the program counted to %d (%d bad instructions)", name, n, g.cpu.Bad)
		}
		ram := func() []byte {
			if g.m1snd != nil {
				return g.m1snd.ram
			}
			return g.snd.ram
		}
		if n := binary.BigEndian.Uint32(ram()[0x1000:]); n < 1000 {
			t.Fatalf("%s: the sound program counted to %d", name, n)
		}
		g.fifoIn = []uint32{1, 2, 3}
		g.geo.polys = append(g.geo.polys, m2Poly{n: 3, z: 7})
		if g.snd != nil {
			g.snd.chip.dsp.temp[3] = 9
		} else {
			g.Write8(0x01C80000, 0x42)
			g.m1snd.Write8(0xF00000, 9)
		}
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
		if g.snd != nil && &g.snd.ram[0] != &g.snd.chip.ram[0] {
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
	for _, d := range m2AllDefs() {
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
		if len(g.prog) != 0x200000 || len(g.data) < 0x2000000 {
			t.Errorf("%s: regions %X %X", d.Name, len(g.prog), len(g.data))
		}
		if (g.sharc != nil) != (d.Board == "Model 2B-CRX") || (g.tgp != nil) != (d.Board == "Model 2A-CRX" || d.Board == "Model 2") ||
			(g.copro == nil) != (g.sharc != nil || g.tgp != nil) {
			t.Errorf("%s: the wrong geometry processor for %s", d.Name, d.Board)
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

	pads := func(name string, in Input) [3]uint8 {
		g := fakeM2(t, name)
		hold(g, in)
		return [3]uint8{^g.Read8(io + 2), ^g.Read8(io + 4), ^g.Read8(io + 6)}
	}
	if v := pads("fvipers", Input{P1: InUp | InB1 | InB3 | InStart, P2: InLeft | InB2}); v != [3]uint8{0x10, 0x25, 0x82} {
		t.Errorf("fvipers: %02X", v)
	}
	if v := pads("vstriker", Input{P1: InB1, P2: InB2 | InB3 | InRight}); v != [3]uint8{0, 0x04, 0x43} {
		t.Errorf("vstriker: %02X", v)
	}
	if v := pads("von", Input{P1: InB4 | InB2 | InB3}); v != [3]uint8{0, 0x12, 0x23} { // turning left, right weapon, dash
		t.Errorf("von: %02X", v)
	}
	g = fakeM2(t, "rchase2")
	hold(g, Input{Stick: true, StickX: -32768, StickY: 32767})
	g.Write8(io+8, 0xB0) // the ride is asked
	if v := analog(g); v[1] != 0xC2 || v[3] != 0xC5 || g.Read8(io+6) != 0xFB {
		t.Errorf("rchase2: %02X, the ride %02X", v, g.Read8(io+6))
	}

	g = fakeM2(t, "srallyc")
	hold(g, Input{P1: InB1 | InB3 | InUp | InRight}) // held up is one gear
	if v := analog(g); v != [4]uint8{0xFF, 0xFF, 0, 0xFF} || g.Read8(io+4) != 0x9F || g.Read8(io+6) != 0xFF {
		t.Errorf("srallyc: %02X, gear %02X, hand brake %02X", v, g.Read8(io+4), g.Read8(io+6))
	}
	hold(g, Input{})
	if g.panel.gear != 2 || g.Read8(io+6) != 0 {
		t.Errorf("srallyc at rest: gear %d, hand brake %02X", g.panel.gear, g.Read8(io+6))
	}
	g = fakeM2(t, "vcop2")
	hold(g, Input{Stick: true, StickX: 32767, StickY: 32767, P1: InB1})
	gun := func(n uint8) uint8 { g.Write8(io+0x14, n); return g.Read8(io + 0x18) }
	if x, y := int(gun(3))<<8|int(gun(2)), int(gun(1))<<8|int(gun(0)); x != 630 || y != 36 || g.Read8(io+4) != 0xFE || gun(8) != 0xFD {
		t.Errorf("vcop2: gun at %d,%d", x, y)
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

// The i960 sends the SHARC a program and starts it: here one that sends
// back a word of the data ROM plus each word it is given.
func TestM2Sharc(t *testing.T) {
	for _, name := range []string{"indy500", "von"} { // registers by halves, and whole
		g := fakeM2(t, name)
		binary.LittleEndian.PutUint32(g.cdata[4*0x123:], 1000)
		iop := func(n, v uint32) {
			if name == "von" {
				g.Write32(0x008C0000+4*n, v)
				return
			}
			g.Write32(0x008C0000+4*n, v&0xFFFF)
			g.Write32(0x008C0000+4*n, v>>16)
		}
		iop(0x40, 0x20000) // the program's address
		iop(0x41, 1)
		iop(0x1C, 0xA1)
		g.Write32(0x00980000, 0x80000000)
		for _, op := range []uint64{0, 0, 0, 0,
			0x10_01_01C00123,        // R1 = DM(0x1C00123)
			0x10_02_00400000,        // R2 = DM(FIFO)
			0x01_3E_00001012 | 1<<8, // R1 = R1 + R2
			0x11_01_00C00000,        // DM(FIFO) = R1
			0x06_3E_00020005,        // and again
		} {
			for i := 0; i < 3; i++ {
				g.Write32(0x00884000, uint32(op>>(16*i))&0xFFFF)
			}
		}
		g.Write32(0x00980000, 0)
		g.Write32(0x00884000, 5)
		g.Write32(0x00884000, 7)
		if a, b := g.Read32(0x00884000), g.Read32(0x00884000); a != 1005 || b != 1012 || g.sharc.Bad != 0 {
			t.Errorf("%s: %d %d, %d bad", name, a, b, g.sharc.Bad)
		}
	}
}

// Dead or Alive reads its text through the protection chip, two letters at
// a time; a 315-5881 gives a blank word first and then its stream.
func TestM2Protection(t *testing.T) {
	g := fakeM2(t, "doa")
	g.Write32(0x01D87FF0, 0)
	text := ""
	for i := 0; i < 25; i++ {
		v := g.Read16(0x01D87FF8)
		text += string([]byte{byte(v >> 8), byte(v)})
	}
	if text != m2ProtText {
		t.Errorf("doa: %q", text)
	}

	g = fakeM2(t, "zerogun")
	for i := uint32(0); i < 0x1000; i++ {
		g.Write8(0x01D80000+i, uint8(i*7))
	}
	c := &crypt5881{key: 0x042C0D13, read: func(a uint32) uint16 { return uint16(uint8(a*2*7))<<8 | uint16(uint8((a*2+1)*7)) }}
	sub := uint16(0) // one that makes the start of this noise say "not compressed"
	for ; ; sub++ {
		c.setAddrLow(0x10)
		c.setAddrHigh(0)
		c.setSubkey(sub)
		if c.start(); c.header&cryptCompressed == 0 {
			break
		}
	}
	c = &crypt5881{key: c.key, read: c.read}
	c.setAddrLow(0x10)
	c.setAddrHigh(0)
	c.setSubkey(sub)
	g.Write16(0x01D90008, 0x10)
	g.Write16(0x01D9000A, 0)
	g.Write16(0x01D9000C, sub)
	if v := g.Read16(0x01D9000E); v != 0 {
		t.Errorf("zerogun: starts with %04X", v)
	}
	for i := 0; i < 20; i++ {
		w := c.decrypt()
		if v := g.Read16(0x01D9000E); v != w>>8|w<<8 {
			t.Fatalf("zerogun: word %d is %04X, not %04X swapped", i, v, w)
		}
	}
}

// The TGP takes its program and its data as the SHARC does, and looks
// functions up in the table ROMs: made-up ones here, from the functions.
func TestM2TGP(t *testing.T) {
	g := fakeM2(t, "vf2")
	tab := func(n, i int, v uint32) { binary.LittleEndian.PutUint32(g.tgpBus.table[(n<<14+i)*4:], v) }
	bits := math.Float32bits
	for i := 0; i < 0x4000; i++ {
		tab(0, i, bits(float32(math.Sin(float64(i)/0x3FFF*math.Pi/2))))
		a := uint32(math.Atan(float64(i)/0x4000)/math.Pi*0x8000 + 0.5)
		tab(1, i, -a<<16|a)
		tab(2, i, bits(float32(1/(1+float64(i>>1)/0x2000))))
		x := 1 + float64(i>>1&0xFFF)/0x1000 // the mantissa; the second half is for even exponents
		if i&0x2000 != 0 {
			x /= 2
		}
		tab(3, i, bits(float32(1/math.Sqrt(x))))
	}
	b := g.tgpBus
	near := func(what string, got uint32, want float64) {
		if v := float64(math.Float32frombits(got)); math.Abs(v-want) > math.Abs(want)*0.001+0.001 {
			t.Errorf("%s = %g, want %g", what, v, want)
		}
	}
	for _, a := range []uint32{0x1000, 0x5000, 0x9000, 0xE000} {
		b.WriteIO(0x20, a)
		near("sine", b.ReadIO(0x20), math.Sin(float64(a)/0x8000*math.Pi))
		near("cosine", b.ReadIO(0x21), math.Cos(float64(a)/0x8000*math.Pi))
	}
	for _, x := range []float64{3, -0.4, 1000, 2, 1} {
		b.WriteIO(0x28, bits(float32(x)))
		near("1/x", b.ReadIO(0x28), 1/x)
		b.WriteIO(0x2A, bits(float32(math.Abs(x))))
		near("1/sqrt(x)", b.ReadIO(0x2A), 1/math.Sqrt(math.Abs(x)))
	}
	for _, p := range [][2]float64{{3, 1}, {1, 3}, {-3, 1}, {-1, -3}, {2, -1}, {1, -2}} {
		ax, ay := math.Abs(p[0]), math.Abs(p[1])
		b.WriteIO(0x24, bits(float32(p[0])))
		b.WriteIO(0x25, bits(float32(p[1])))
		b.WriteIO(0x27, bits(float32(min(ax, ay)/max(ax, ay))))
		want := math.Atan2(p[1], p[0]) / math.Pi * 0x8000
		if d := int16(b.ReadIO(0x24) - uint32(int32(want))); d < -2 || d > 2 {
			t.Errorf("the angle of %v is %d off", p, d)
		}
	}

	g.Write32(0x00980000, 0x80000000)
	for _, op := range []uint32{0x50<<24 | 1000, // A = 1000
		7<<26 | 7<<18 | (6<<6|0x19)<<9 | 0x21, // D = the FIFO
		0x0F<<26 | 0x1A<<20 | 1<<17,           // D += A
		7<<26 | 7<<18 | (6<<6|0x22)<<9 | 0x19, // the FIFO = D
		0x2F<<26 | 0x16<<20 | 1} {             // and again
		g.Write32(0x00884000, op)
	}
	g.Write32(0x00980000, 0)
	g.Write32(0x00884000, 5)
	g.Write32(0x00884000, 7)
	if a, b := g.Read32(0x00884000), g.Read32(0x00884000); a != 1005 || b != 1007 || g.tgp.Bad != 0 {
		t.Errorf("%d %d, %d bad", a, b, g.tgp.Bad)
	}
	g.Write32(0x12400004, 0xABCD) // texture RAM 1, its second word
	if v := binary.LittleEndian.Uint16(g.texR[0x200002:]); v != 0xABCD {
		t.Errorf("texture RAM: %04X", v)
	}
}

// The original's control board: its Z80, here with a small program of its
// own, puts the controls in the memory it shares with the i960.
func TestM2ControlBoard(t *testing.T) {
	const io = 0x01C00000
	board := func(name string, at map[int][]byte) *model2 {
		g := fakeM2(t, name)
		for a, b := range at {
			copy(g.ctl.rom[a:], b)
		}
		return g
	}
	loop := []byte{0x3E, 0x7E, 0x32, 0x08, 0x80} // port A an output, the rest inputs
	for n := byte(1); n <= 2; n++ {              // ports B and C to bytes 0 and 1
		loop = append(loop, 0x3A, n, 0x80, 0x32, 0x0A, 0x80, 0x3E, 0x6F+n, 0x32, 0x09, 0x80)
	}
	for n := byte(0); n <= 2; n++ { // inputs 0 to 2 of the converter, a bit at a time, to bytes 2 to 4
		loop = append(loop, 0x32, n, 0xC0, 0x06, 8, 0x3A, 0, 0xC0, 0x1F, 0xCB, 0x11, 0x10, 0xF8,
			0x79, 0x32, 0x0A, 0x80, 0x3E, 0x72+n, 0x32, 0x09, 0x80)
	}
	loop = append(loop, 0xC3, 0, 0)

	g := board("daytona", map[int][]byte{0: loop})
	in := Input{P1: InB1 | InB4 | InUp | InRight, Coin1: true}
	for i := 0; i < 30; i++ {
		g.RunFrame(in)
	}
	// a coin and the second view button, second gear (1); the wheel and gas
	if v, w := g.Read32(io), g.Read32(io+4); v != 0x009F00BE || w != 0x00FF00FF {
		t.Errorf("daytona: %08X %08X", v, w)
	}
	g.prog[0x20010] = 0x77
	if g.Write8(0x00220010, 1); g.Read8(0x00220010) != 0x77 || g.Read32(0x00980004) != 0xFFFFFFFF {
		t.Error("the program ROM isn't after the RAM")
	}

	g = board("desert", map[int][]byte{0: loop})
	g.RunFrame(Input{P1: InB2 | InB3 | InDown})
	if v, w := g.Read8(io+2), g.Read8(io+8); v != 0xDE || w != 0xFF { // reverse, the cannon; the brake
		t.Errorf("desert: %02X %02X", v, w)
	}

	// Virtua Cop's: a timer's interrupt copies where the gun points, once
	// the gate array has its configuration.
	g = board("vcop", map[int][]byte{
		0: {0x01, 0, 0x14, 0x32, 0, 0x81, 0x0B, 0x78, 0xB1, 0x20, 0xF8, // 1400h bytes to 8100
			0x31, 0, 0, 0x3E, 1, 0xED, 0x47, 0xED, 0x5E, // SP = 0, I = 1, IM 2
			0x3E, 0x10, 0xD3, 0x10, 0x3E, 0xA7, 0xD3, 0x11, 0x3E, 10, 0xD3, 0x11, // vector 10h; channel 1 every 2560
			0xFB, 0x76, 0x18, 0xFD}, // EI, HALT for ever
		0x112: {0, 2},
		0x200: {0x3A, 2, 0x81, 0x32, 0x0A, 0x80, 0x3E, 0x70, 0x32, 0x09, 0x80,
			0x3A, 3, 0x81, 0x32, 0x0A, 0x80, 0x3E, 0x71, 0x32, 0x09, 0x80, 0xFB, 0xED, 0x4D}})
	for i := 0; i < 3; i++ {
		g.RunFrame(Input{Stick: true})
	}
	if v := g.Read32(io); v != 0x0001007D {
		t.Errorf("vcop: %08X", v)
	}
}

// The 68000 of Model 1's sound board hears the main board's bytes one at a
// time by interrupt, and here writes each to the YM3438's direct output.
func TestM1Sound(t *testing.T) {
	prog := make([]byte, 0x40000)
	copy(prog, []byte{0, 0xF0, 0x80, 0, 0, 0, 1, 0})
	copy(prog[4*26:], []byte{0, 0, 2, 0}) // interrupt 2
	copy(prog[0x100:], []byte{
		0x13, 0xFC, 0, 0x2B, 0, 0xD0, 0, 1, // move.b #$2B,$D00001: the direct output on
		0x13, 0xFC, 0, 0x80, 0, 0xD0, 0, 3,
		0x13, 0xFC, 0, 0x2A, 0, 0xD0, 0, 1,
		0x46, 0xFC, 0x20, 0, // move #$2000,sr
		0x60, 0xFE})
	copy(prog[0x200:], []byte{
		0x10, 0x39, 0, 0xC2, 0, 1, // move.b $C20001,d0
		0x13, 0xC0, 0, 0xD0, 0, 3, // move.b d0,$D00003
		0x13, 0xC0, 0, 0xC2, 0, 1, // and back to the main board
		0x4E, 0x73})
	pcm := make([]byte, 0x400000)
	pcm[0x300000] = 5
	s := newM1Sound(prog, pcm, nil)
	s.midi(0xFF)
	s.midi(0x80)
	s.run(10)
	if l := s.fm.Left; l < 5000 || string(s.reply) != "\xFF" {
		t.Errorf("after one byte: %d, % x", l, s.reply)
	}
	s.run(20)
	if l := s.fm.Left; l != 0 || string(s.reply) != "\xFF\x80" {
		t.Errorf("after two: %d, % x", l, s.reply)
	}
	if s.Write8(0xC50001, 3); s.pcm[0].read(0x100000) != 5 || s.pcm[0].read(0) != 0 {
		t.Error("the samples' bank")
	}
	s.run(m1SndClock/multipcm.Clocks - 30)
	if n := len(s.take()) / 4; n < 31990 || n > 32000 {
		t.Errorf("a second is %d samples", n)
	}
}

// Two of the tile maps can be joined into one plane, up and down or side
// by side, that scrolls over 1,024 pixels.
func TestM2JoinedMaps(t *testing.T) {
	g := &model2{tile: make([]byte, 0x10000), char: make([]byte, 0x80000)}
	set := func(i int, v uint16) { binary.LittleEndian.PutUint16(g.tile[i*2:], v) }
	for i := 0; i < 64*64; i++ {
		set(0x2000+i, 1)
		set(0x3000+i, 2)
	}
	for i := 0; i < 32; i++ {
		g.char[32+i], g.char[64+i] = 0x11, 0x22
	}
	for _, c := range []struct {
		h, v       uint16
		x, y, want int
	}{
		{0, 0x2000, 0, 383, 1},     // stacked, at the top map
		{0, 0x2000 | 500, 9, 5, 1}, // its last lines
		{0, 0x2000 | 500, 9, 20, 2},
		{0, 0x2000 | 1020, 9, 10, 1}, // round to the top again
		{0x200, 0x4000, 9, 9, 2},     // side by side
		{100, 0x4000, 99, 0, 2},
		{100, 0x4000, 100, 0, 1},
	} {
		set(0x5002, c.h)
		set(0x5006, c.v)
		dst := make([]uint16, m2W*m2H)
		g.drawTiles(dst, 3, 0, true)
		g.drawTiles(dst, 2, 0, true)
		if p := int(dst[c.y*m2W+c.x] & 15); p != c.want {
			t.Errorf("scroll %x %x: pixel %d,%d is from map %d, want %d", c.h, c.v, c.x, c.y, p, c.want)
		}
	}
}
