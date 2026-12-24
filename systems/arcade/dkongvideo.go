package arcade

import "math"

// The Donkey Kong boards' picture: 32 x 32 characters, up to sixteen 16 x 16
// sprites on a line, and Radar Scope's sky behind them.

// dkROM is what the board's ROMs make.
type dkROM struct {
	prog   []byte
	sound  []byte
	voice  []byte // the converter's samples
	nes    [2][]byte
	chars  [][64]byte
	sprits [][256]byte
	codes  []byte // the characters' colours, by place
	sky    []byte // where Radar Scope's stars and grid are
	pal    [256 + dkSkyPens][4]byte
}

// Radar Scope's extra pens.
const (
	dkSkyGrid = 256 // and seven more
	dkSkyStar = 264
	dkSkyBlue = 265 // and 63 more
	dkSkyPens = 9 + 64
)

func newDkROM(rs Regions, board int) *dkROM {
	r := &dkROM{prog: rs["maincpu"], sound: rs["soundcpu"], voice: rs["voice"], sky: rs["sky"],
		nes: [2][]byte{rs["nes1"], rs["nes2"]}}
	if t := rs["tangled"]; t != nil {
		r.prog = dkUntangle(t, r.prog)
	}
	gfx := rs["chars"]
	half := len(gfx) / 2
	r.chars = make([][64]byte, half/8)
	for c := range r.chars {
		for i := range r.chars[c] {
			a, bit := c*8+i>>3, 7-i&7
			r.chars[c][i] = gfx[a]>>bit&1 | gfx[half+a]>>bit&1<<1
		}
	}
	gfx = rs["sprites"]
	planes := 2
	if board == dkMario {
		planes = 3
	}
	plane := len(gfx) / planes // each in two halves, left and right
	r.sprits = make([][256]byte, plane/32)
	for s := range r.sprits {
		for i := range r.sprits[s] {
			a, bit := s*16+i>>4, 7-i&7
			if i&8 != 0 {
				a += plane / 2
			}
			for p := 0; p < planes; p++ {
				r.sprits[s][i] |= gfx[p*plane+a] >> bit & 1 << p
			}
		}
	}
	r.palette(rs["proms"], board)
	return r
}

// dkUntangle puts Donkey Kong Jr.'s program in order: its board crosses the
// chips' select and address lines.
func dkUntangle(t, rest []byte) []byte {
	prog := make([]byte, 0x9000)
	copy(prog, rest)
	for i, to := range [12]int{0x0000, 0x0800, 0x3000, 0x3800, // chip 5B
		0x2000, 0x4800, 0x1000, 0x5800, // 5C
		0x4000, 0x2800, 0x5000, 0x1800} { // 5E
		copy(prog[to:to+0x800], t[i*0x800:])
	}
	return prog
}

// --- the colours ---

// dkGun is the resistors between a colour PROM's outputs and one gun of the
// monitor, which is brighter the lower the voltage.
type dkGun struct {
	bias, pull float64   // to a supply of bias volts
	r          []float64 // the outputs', lowest bit first
	cut        float64   // what the transistor after them takes off
}

// level is how bright, 0 to 255, the bits v make the gun.
func (d *dkGun) level(v byte) byte {
	const low, high, inner = 0.05, 4.0, 50.0 // the PROM's outputs
	g, i := 1/d.pull, d.bias/d.pull
	for n, r := range d.r {
		if v>>n&1 == 0 {
			g += 1 / r
			i += low / r
		}
	}
	if i/g <= high { // a high output pulls up, unless it is above that already
		for n, r := range d.r {
			if v>>n&1 != 0 {
				g += 1 / (r + inner)
				i += high / (r + inner)
			}
		}
	}
	return dkBright(i/g - d.cut)
}

// dkBright is the monitor: black at 4.3 volts, full at 0.7.
func dkBright(v float64) byte {
	return byte(max(0, min(1, (4.3-v)/3.6))*255 + 0.4)
}

func (r *dkROM) palette(prom []byte, board int) {
	three := []float64{1000, 470, 220}
	red, green := dkGun{5, 470, three, 0}, dkGun{5, 470, three, 0}
	blue := dkGun{5, 680, []float64{470, 220}, 0.7}
	switch board {
	case dkRadar:
		red.bias, green.bias, blue.bias = 4, 4, 4
	case dkThree:
		four := []float64{2200, 1000, 470, 220}
		red.r, green.r = four, four
		blue = dkGun{5, 470, four, 0}
	}
	for i := 0; i < 256; i++ {
		var c [3]byte
		switch board {
		case dkMario:
			p := prom[i]
			c = [3]byte{red.level(p >> 5), green.level(p >> 2 & 7), blue.level(p & 3)}
		case dkThree:
			c = [3]byte{red.level(prom[i] >> 4), green.level(prom[i] & 15), blue.level(prom[0x200+i] & 15)}
		default:
			lo, hi := prom[i], prom[0x100+i]
			c = [3]byte{red.level(hi >> 1 & 7), green.level(hi&1<<2 | lo>>2&3), blue.level(lo & 3)}
			if i&3 == 0 { // the PROMs are off
				c = [3]byte{}
			}
		}
		r.pal[i] = [4]byte{c[0], c[1], c[2], 255}
	}
	switch board {
	case dkMario:
	case dkThree:
		r.codes = prom[0x400:]
	default:
		r.codes = prom[0x200:]
	}
	if board == dkRadar {
		for i := 0; i < 8; i++ {
			volts := func(n int) float64 { return 0.05 + float64(i>>n&1)*3.95 }
			r.pal[dkSkyGrid+i] = [4]byte{dkBright(volts(0)), dkBright(volts(1)), dkBright(volts(2) - 0.7), 255}
		}
		r.pal[dkSkyStar] = [4]byte{255, 0, 0, 255}
		for i := 0; i < 64; i++ {
			r.pal[dkSkyBlue+i] = [4]byte{0, 0, byte(i * 255 / 63), 255}
		}
	}
}

// --- a line ---

// drawLine draws one line as the tube does. The board counts both ways
// backwards when the picture is the right way up on its side.
func (g *dkong) drawLine(line int) {
	out := g.frame[(line-dkFirst)*256:][:256]
	var row [256]uint16
	y := line
	if g.upright {
		y = 255 - line
	}
	g.chars(&row, y)
	g.sprites(&row, y)
	for x := range out {
		p := row[x]
		if g.upright {
			p = row[255-x]
		}
		if g.board == dkRadar && p&3 == 0 {
			p = g.radar.Line[x]
		}
		out[x] = p
	}
}

func (g *dkong) chars(row *[256]uint16, y int) {
	if g.board == dkMario {
		y = (y + int(g.scroll) + 17) & 0xFF
	}
	at := 0x1400 + y>>3*32
	for c := 0; c < 32; c++ {
		n := g.ram[at+c]
		pix := g.rom.chars[(int(n)|int(g.gfxBank)<<8)&(len(g.rom.chars)-1)][y&7*8:]
		var pen uint16
		if g.board == dkMario {
			pen = uint16(g.palBank)<<7 | 0x40 | uint16(n>>5)<<3
		} else {
			pen = uint16(g.palBank&3)<<6 | uint16(g.rom.codes[c+y>>5*32]&15)<<2
		}
		for x := 0; x < 8; x++ {
			row[c*8+x] = pen | uint16(pix[x])
		}
	}
}

// sprites draws the first sixteen on the line in the order of the memory,
// each over the last.
func (g *dkong) sprites(row *[256]uint16, y int) {
	mem := g.ram[0x1000+int(g.sprBank)<<9:][:0x200]
	drawn := 0
	for i := 0; i < len(mem) && drawn < 16; i += 4 {
		s := mem[i : i+4]
		v := s[0] + 0xF9 + byte(y)
		if v < 0xF0 {
			continue
		}
		drawn++
		v &= 15
		var n int
		var pen uint16
		var left, up bool
		if g.board == dkMario {
			n, left, up = int(s[2]), s[1]&0x80 != 0, s[1]&0x40 != 0
			pen = uint16(g.palBank)<<7 | uint16(s[1]&15)<<3
		} else {
			n, left, up = int(s[1]&0x7F)|int(s[2]&0x40)<<1, s[2]&0x80 != 0, s[1]&0x80 != 0
			pen = uint16(g.palBank&3)<<6 | uint16(s[2]&15)<<2
		}
		if up {
			v ^= 15
		}
		pix := g.rom.sprits[n&(len(g.rom.sprits)-1)][int(v)*16:][:16]
		for x := byte(0); x < 16; x++ {
			p := pix[x]
			if left {
				p = pix[15-x]
			}
			if p != 0 {
				row[s[3]+0xF8+x] = pen | uint16(p)
			}
		}
	}
}

func (g *dkong) Screen(dst []byte) ([]byte, int, int) {
	w, h := 224, 256
	if g.board == dkMario {
		w, h = 256, 224
	}
	if cap(dst) < w*h*4 {
		dst = make([]byte, w*h*4)
	}
	dst = dst[:w*h*4]
	for y := 0; y < 224; y++ {
		for x := 0; x < 256; x++ {
			at := (y*256 + x) * 4
			if g.board != dkMario { // the monitor lies on its side
				at = ((255-x)*224 + y) * 4
			}
			copy(dst[at:at+4], g.rom.pal[g.frame[y*256+x]][:])
		}
	}
	return dst, w, h
}

// --- Radar Scope's sky ---

// dkRadarSky makes the sky: a blue glow that rolls down, and stars and a
// grid whose places are in a ROM. The glow is a slow wave through CMOS
// inverters used as amplifiers, and the grid fades in and out with it.
type dkRadarSky struct {
	Noise    uint32
	Half     bool // of the 30 Hz clock
	Flip     bool
	C1, C2   float64 // the voltages on the capacitors
	C3, C4   float64
	C17      float64
	Count    int // the place in the ROM
	StarTime float64
	StarOn   bool
	Line     [256]uint16
}

// dkInvert is a CD4049 inverter with 5 volts, somewhere between its input
// levels: 99% out at 1.5 volts in and 1% at 3.5.
func dkInvert(v float64) float64 {
	if v <= 0 {
		return 5
	}
	return 5 * math.Exp(-dkInvertA*math.Pow(v/5, dkInvertB))
}

var dkInvertB = math.Log(math.Log(0.01)/math.Log(0.99)) / math.Log(0.7/0.3)
var dkInvertA = -math.Log(0.01) / math.Pow(0.7, dkInvertB)

// dkAmplify is an inverter fed back to its own input: in reaches the input
// weighed 1-f and the output f.
func dkAmplify(in, f float64) float64 {
	lo, hi := -20.0, 20.0
	for i := 0; i < 24; i++ {
		if v := (lo + hi) / 2; v > in*(1-f)+dkInvert(v)*f {
			hi = v
		} else {
			lo = v
		}
	}
	return dkInvert((lo + hi) / 2)
}

// dkRC moves a capacitor's voltage towards v for t seconds.
func dkRC(c *float64, v, rc, t float64) { *c += (v - *c) * (1 - math.Exp(-t/rc)) }

// radarLine works out the sky behind one line.
func (g *dkong) radarLine(line int) {
	const t = 1 / 16000.0
	s := &g.radar
	if line == 0 {
		if s.Half = !s.Half; s.Half { // a random bit, which sound 2 lets through
			s.Noise = s.Noise<<1 | (s.Noise>>30^s.Noise>>27)&1
		}
	}
	s.Flip = g.snd&4 != 0 && s.Noise&1 != 0

	v := line + 249 // as the board counts: 248 to 511
	if v > 511 {
		v -= dkLines
	}
	wave := 4.8
	if s.Flip != (v&0x80 != 0) {
		wave = 0
	}
	dkRC(&s.C1, wave, 2.2e3*22e-6, t)
	first := dkAmplify(s.C1-s.C2, 10.0/85)
	// the first amplifier's input, through the coupling capacitor
	dkRC(&s.C2, s.C1-(s.C1-s.C2)*(1-10.0/85)-first*10/85, 10e3*33e-6, t)
	second := dkAmplify(first, 0.5)
	dkRC(&s.C17, second, 33e-6*6.67e3, t)
	glow := dkBright(second - s.C17 + 5*20.0/30 - 0.7)

	if g.gridOn && g.mcu.P2&0x20 != 0 {
		dkRC(&s.C3, 0, 86e3*33e-6, t)
	} else {
		dkRC(&s.C3, 5, 18e3*33e-6, t)
	}
	dkRC(&s.C4, first-0.8*s.C3, 90e3*0.47e-6, t)
	grid := dkInvert(dkInvert(first-s.C4)) <= 2.4

	// the stars blink with a 4.4 ms clock of their own
	if s.StarTime += t; s.StarTime > 2.2e-3 {
		s.StarTime -= 2.2e-3
		s.StarOn = !s.StarOn
	}

	if line <= dkFirst || line >= dkBlank {
		s.Count = 0
	}
	table := g.rom.sky[:0x400]
	if g.upright == s.Flip {
		table = g.rom.sky[0x400:0x800]
	}
	back := dkSkyBlue + uint16(glow>>2)
	for x := range s.Line {
		s.Line[x] = back
	}
	for x := 0; s.Count < len(table); s.Count++ {
		at := int(table[s.Count]&0x7F) * 4
		if at < x { // the next line's
			break
		}
		x = at + 1
		if at >= 256 {
			continue
		}
		star := table[s.Count]&0x80 != 0
		switch {
		case star && s.StarOn:
			s.Line[at] = dkSkyStar
		case !star && grid:
			s.Line[at] = dkSkyGrid + uint16(g.gridColor)
		}
	}
}
