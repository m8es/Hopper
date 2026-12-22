package arcade

import (
	"encoding/binary"

	"leapemu/core/z80"
)

// Namco's Pac-Man board (1980): a Z80 at 3.072 MHz, a 36 x 28 tile screen
// on a monitor turned on its side (224 x 288 as the player sees it), eight
// 16 x 16 sprites, and Namco's three-voice wavetable sound. Written from
// the public descriptions of the board (memory map, video RAM layout,
// colour PROMs and sound registers).

func init() {
	pac := []ROM{
		{"pacman.6e", 0x1000, "maincpu", 0x0000, 0, 0, false},
		{"pacman.6f", 0x1000, "maincpu", 0x1000, 0, 0, false},
		{"pacman.6h", 0x1000, "maincpu", 0x2000, 0, 0, false},
		{"pacman.6j", 0x1000, "maincpu", 0x3000, 0, 0, false},
		{"pacman.5e", 0x1000, "gfx1", 0, 0, 0, false},
		{"pacman.5f", 0x1000, "gfx2", 0, 0, 0, false},
		{"82s123.7f", 0x20, "proms", 0, 0, 0, false},
		{"82s126.4a", 0x100, "proms", 0x20, 0, 0, false},
		{"82s126.1m", 0x100, "sound", 0, 0, 0, false},
		{"82s126.3m", 0x100, "sound", 0x100, 0, 0, false},
	}
	register(&Set{Name: "pacman", Title: "Pac-Man (Midway)", Year: "1980", Maker: "Namco (Midway license)",
		Parent: "puckman", ROMs: pac, Board: "Pac-Man", New: newPacman, Dips: 0xC9, Rotate: 90})
	puck := []ROM{
		{"pm1_prg1.6e", 0x0800, "maincpu", 0x0000, 0, 0, false},
		{"pm1_prg2.6k", 0x0800, "maincpu", 0x0800, 0, 0, false},
		{"pm1_prg3.6f", 0x0800, "maincpu", 0x1000, 0, 0, false},
		{"pm1_prg4.6m", 0x0800, "maincpu", 0x1800, 0, 0, false},
		{"pm1_prg5.6h", 0x0800, "maincpu", 0x2000, 0, 0, false},
		{"pm1_prg6.6n", 0x0800, "maincpu", 0x2800, 0, 0, false},
		{"pm1_prg7.6j", 0x0800, "maincpu", 0x3000, 0, 0, false},
		{"pm1_prg8.6p", 0x0800, "maincpu", 0x3800, 0, 0, false},
		{"pm1_chg1.5e", 0x0800, "gfx1", 0, 0, 0, false},
		{"pm1_chg2.5h", 0x0800, "gfx1", 0x800, 0, 0, false},
		{"pm1_chg3.5f", 0x0800, "gfx2", 0, 0, 0, false},
		{"pm1_chg4.5j", 0x0800, "gfx2", 0x800, 0, 0, false},
		{"pm1-1.7f", 0x20, "proms", 0, 0, 0, false},
		{"pm1-4.4a", 0x100, "proms", 0x20, 0, 0, false},
		{"pm1-3.1m", 0x100, "sound", 0, 0, 0, false},
		{"pm1-2.3m", 0x100, "sound", 0x100, 0, 0, false},
	}
	register(&Set{Name: "puckman", Title: "Puck Man (Japan)", Year: "1980", Maker: "Namco",
		ROMs: puck, Board: "Pac-Man", New: newPacman, Dips: 0xC9, Rotate: 90})
}

const (
	pacClock   = 3072000
	pacFPS     = 60.606060
	pacW, pacH = 224, 288
)

type pacman struct {
	cpu  *z80.CPU
	rom  []byte
	ram  [0x1000]byte // 4000-4FFF: video, colour, work RAM and sprite numbers
	spr  [16]byte     // 5060-506F: sprite positions
	tile [256][64]byte
	sprt [64][256]byte
	pal  [32][4]byte // the colour PROM as RGBA
	look [256]byte   // the colour lookup PROM
	wave [256]byte   // the sound waveforms

	irqOn    bool
	vector   byte
	soundOn  bool
	flip     bool
	in0, in1 byte
	dips     byte

	snd   [32]byte // sound registers, a nibble each
	acc   [3]uint32
	audio []byte
	frac  float64

	pix []byte
}

func newPacman(rs Regions, dips uint32) (Game, error) {
	g := &pacman{rom: rs["maincpu"], dips: byte(dips)}
	g.cpu = z80.New(g)
	g.decode(rs["gfx1"], rs["gfx2"], rs["proms"])
	copy(g.wave[:], rs["sound"][0x100:])
	return g, nil
}

func (g *pacman) FrameRate() float64 { return pacFPS }

// decode turns the graphics ROMs into pixels (in the board's own sideways
// orientation) and the colour PROMs into colours.
func (g *pacman) decode(gfx1, gfx2, proms []byte) {
	for t := 0; t < 256 && t*16+16 <= len(gfx1); t++ {
		base := t * 16
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				// x 0-3 from the second 8 bytes, 4-7 from the first
				off := base + y
				if x < 4 {
					off += 8
				}
				bit := x & 3
				v := gfx1[off]
				p0 := v >> (7 - bit) & 1 // first plane (MSB side): high bit of the pen
				p1 := v >> (3 - bit) & 1
				g.tile[t][y*8+x] = p0<<1 | p1
			}
		}
	}
	// sprites: 16 x 16 from four 8-byte columns of 4 pixels, top half then
	// bottom half (bytes 32-63)
	xo := [4]int{8, 16, 24, 0}
	for s := 0; s < 64 && s*64+64 <= len(gfx2); s++ {
		base := s * 64
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				off := base + xo[x>>2] + y&7
				if y >= 8 {
					off += 32
				}
				bit := x & 3
				v := gfx2[off]
				p0 := v >> (7 - bit) & 1
				p1 := v >> (3 - bit) & 1
				g.sprt[s][y*16+x] = p0<<1 | p1
			}
		}
	}
	// colour PROM: red bits 0-2 (1 k, 470 and 220 ohms), green 3-5, blue
	// 6-7 (470 and 220 ohms)
	for i := 0; i < 32 && i < len(proms); i++ {
		v := proms[i]
		bit := func(n int) int { return int(v>>n) & 1 }
		r := 0x21*bit(0) + 0x47*bit(1) + 0x97*bit(2)
		gr := 0x21*bit(3) + 0x47*bit(4) + 0x97*bit(5)
		b := 0x51*bit(6) + 0xAE*bit(7)
		g.pal[i] = [4]byte{byte(r), byte(gr), byte(b), 255}
	}
	if len(proms) >= 0x120 {
		for i := range g.look {
			g.look[i] = proms[0x20+i] & 0x0F
		}
	}
}

// --- the bus ---

func (g *pacman) Read(a uint16) byte {
	a &= 0x7FFF // A15 is not decoded
	switch {
	case a < 0x4000:
		if int(a) < len(g.rom) {
			return g.rom[a]
		}
		return 0xFF
	case a < 0x5000:
		return g.ram[a&0xFFF]
	}
	switch a & 0x50C0 {
	case 0x5000:
		return g.in0
	case 0x5040:
		return g.in1
	case 0x5080:
		return g.dips
	}
	return 0xFF
}

func (g *pacman) Write(a uint16, v byte) {
	a &= 0x7FFF
	switch {
	case a < 0x4000:
	case a < 0x5000:
		g.ram[a&0xFFF] = v
	case a < 0x5008:
		switch a & 7 {
		case 0:
			g.irqOn = v&1 != 0
			if !g.irqOn {
				g.cpu.IRQ = false
			}
		case 1:
			g.soundOn = v&1 != 0
		case 3:
			g.flip = v&1 != 0
		}
	case a >= 0x5040 && a < 0x5060:
		g.snd[a-0x5040] = v & 0x0F
	case a >= 0x5060 && a < 0x5070:
		g.spr[a-0x5060] = v
	}
}

func (g *pacman) In(p uint16) byte { return 0xFF }

// Out: port 0 holds the byte the interrupt puts on the bus (the IM 2
// vector).
func (g *pacman) Out(p uint16, v byte) {
	if p&0xFF == 0 {
		g.vector = v
		g.cpu.IRQData = v
	}
}

// --- running ---

func (g *pacman) RunFrame(in Input) {
	// IN0: P1 up, left, right, down, rack test, coin 1, coin 2, service;
	// IN1: P2 the same, board test, start 1, start 2, cabinet (1 upright).
	// All active low.
	b0 := byte(0xFF)
	clr := func(b *byte, cond bool, bit uint) {
		if cond {
			*b &^= 1 << bit
		}
	}
	clr(&b0, in.P1&InUp != 0, 0)
	clr(&b0, in.P1&InLeft != 0, 1)
	clr(&b0, in.P1&InRight != 0, 2)
	clr(&b0, in.P1&InDown != 0, 3)
	clr(&b0, in.Coin1, 5)
	clr(&b0, in.Coin2, 6)
	clr(&b0, in.Svc, 7)
	b1 := byte(0xFF)
	clr(&b1, in.P2&InUp != 0, 0)
	clr(&b1, in.P2&InLeft != 0, 1)
	clr(&b1, in.P2&InRight != 0, 2)
	clr(&b1, in.P2&InDown != 0, 3)
	clr(&b1, in.P1&InStart != 0, 5)
	clr(&b1, in.P2&InStart != 0, 6)
	g.in0, g.in1 = b0, b1

	per := pacClock * 1000000 / 60606060 // clocks a frame
	// the sound runs at the clock / 32 (96 kHz); mix it alongside
	samples := 0
	for done := 0; done < per; {
		n := g.cpu.Step()
		done += n
		samples += n
		for samples >= 32*4 { // four 96 kHz samples at a time
			samples -= 32 * 4
			g.mix(4)
		}
	}
	// vertical blank: the interrupt latch is set if enabled, and stays set
	// until the game clears the enable bit (5000), as its handler does
	if g.irqOn {
		g.cpu.IRQ = true
		g.cpu.IRQData = g.vector
	}
}

// mix makes n samples at 96 kHz and keeps every third (32 kHz).
func (g *pacman) mix(n int) {
	for i := 0; i < n; i++ {
		var out int
		if g.soundOn {
			for v := 0; v < 3; v++ {
				var freq uint32
				var wav, vol byte
				switch v {
				case 0:
					freq = uint32(g.snd[0x10]) | uint32(g.snd[0x11])<<4 | uint32(g.snd[0x12])<<8 | uint32(g.snd[0x13])<<12 | uint32(g.snd[0x14])<<16
					wav, vol = g.snd[0x05]&7, g.snd[0x15]
				case 1:
					freq = uint32(g.snd[0x16])<<4 | uint32(g.snd[0x17])<<8 | uint32(g.snd[0x18])<<12 | uint32(g.snd[0x19])<<16
					wav, vol = g.snd[0x0A]&7, g.snd[0x1A]
				default:
					freq = uint32(g.snd[0x1B])<<4 | uint32(g.snd[0x1C])<<8 | uint32(g.snd[0x1D])<<12 | uint32(g.snd[0x1E])<<16
					wav, vol = g.snd[0x0F]&7, g.snd[0x1F]
				}
				g.acc[v] = (g.acc[v] + freq) & 0xFFFFF
				s := int(g.wave[int(wav)*32+int(g.acc[v]>>15)]&0x0F) - 8
				out += s * int(vol)
			}
		}
		g.frac++
		if g.frac >= 3 {
			g.frac -= 3
			s := int16(out * 80)
			var b [4]byte
			binary.LittleEndian.PutUint16(b[0:], uint16(s))
			binary.LittleEndian.PutUint16(b[2:], uint16(s))
			g.audio = append(g.audio, b[:]...)
		}
	}
}

func (g *pacman) TakeAudio() []byte {
	a := g.audio
	g.audio = nil
	return a
}

// --- the picture ---

// tileOffset is where video RAM holds the tile at column c (0-27) and row
// r (0-35) of the upright picture.
func tileOffset(c, r int) int {
	switch {
	case r < 2:
		return 0x3C2 + r*0x20 + (27 - c)
	case r >= 34:
		return 0x002 + (r-34)*0x20 + (27 - c)
	}
	return 0x40 + (27-c)*32 + (r - 2)
}

func (g *pacman) Screen(dst []byte) ([]byte, int, int) {
	n := pacW * pacH * 4
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	put := func(x, y int, rgba [4]byte) {
		if x < 0 || y < 0 || x >= pacW || y >= pacH {
			return
		}
		copy(dst[(y*pacW+x)*4:], rgba[:])
	}
	// tiles: the board draws them sideways; turn each a quarter clockwise
	for r := 0; r < 36; r++ {
		for c := 0; c < 28; c++ {
			o := tileOffset(c, r)
			t := g.ram[o]
			col := g.ram[0x400+o] & 0x1F
			for ty := 0; ty < 8; ty++ {
				for tx := 0; tx < 8; tx++ {
					pen := g.tile[t][ty*8+tx]
					// native (tx, ty) -> upright (7-ty, tx)
					put(c*8+7-ty, r*8+tx, g.pal[g.look[int(col)*4+int(pen)]&0x0F])
				}
			}
		}
	}
	// sprites, last first (sprite 0 on top)
	for i := 7; i >= 0; i-- {
		attr := g.ram[0xFF0+i*2]
		col := g.ram[0xFF1+i*2] & 0x1F
		num := attr >> 2
		xflip, yflip := attr&2 != 0, attr&1 != 0
		// native position: x along the long side, y across
		nx := 272 - int(g.spr[i*2+1])
		ny := int(g.spr[i*2]) - 31
		for sy := 0; sy < 16; sy++ {
			for sx := 0; sx < 16; sx++ {
				tx, ty := sx, sy
				if xflip {
					tx = 15 - tx
				}
				if yflip {
					ty = 15 - ty
				}
				pen := g.sprt[num][ty*16+tx]
				ci := g.look[int(col)*4+int(pen)] & 0x0F
				if ci == 0 {
					continue
				}
				x, y := nx+sx, ny+sy // native
				put(pacW-1-y, x, g.pal[ci])
			}
		}
	}
	return dst, pacW, pacH
}
