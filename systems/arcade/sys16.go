package arcade

import (
	"encoding/binary"
	"fmt"
	"strings"

	"leapemu/core/m68k"
	"leapemu/core/mcs48"
	"leapemu/core/upd7759"
	"leapemu/core/ym2151"
	"leapemu/core/z80"
)

// Sega's System 16 (1985 to 1991), in its two versions. Both have a 68000,
// a Z80 with a YM2151 for the sound, two scrolling layers of tiles, a layer
// of text and sprites. On the 16A everything is at a fixed address, and
// speech and drums come from an N7751, a small computer that reads its
// samples itself. The 16B has a chip that maps the memory as the program
// asks, sprites that can shrink, and a uPD7759 whose samples the Z80 feeds.
// Its ROM boards differ in size and in how tiles are banked.
//
// Many games have a protected processor: a 68000 or a Z80 that decrypts its
// program (sys16crypt.go), or an 8751 beside the 68000. The 8751's program
// is seldom known, so what each game's does is done here instead.
//
// Written from the public descriptions of the hardware.

type s16Board uint8

const (
	s16A      s16Board = iota
	s16B5358S          // 171-5358 with small ROMs
	s16B5358           // 171-5358
	s16B5521           // 171-5521 and 171-5704
	s16B5797           // 171-5797, with chips that multiply and compare
)

// s16MCU is what an 8751's program does with the 68000's RAM, at each
// vertical blank. Addresses are of words; 0 is none.
type s16MCU struct {
	sound  int    // a byte for the Z80
	full   uint16 // is there when this half isn't 0
	low    bool   // and is the low half
	system int    // where the coins and starts go
	invert bool   // with a 1 for a pressed one
	p1, p2 int    // and the players' controls
	pair   int    // or both players' in one word
	bank   int    // the second bank of tiles
	answer int    // four words to fill in when they are 0
	regs   []byte // the memory map it sets
}

var (
	s16AltBeast  = s16MCU{sound: 0x30C4 / 2, full: 0xFF00, system: 0x30C2 / 2, invert: true, bank: 0x3094 / 2}
	s16AltBeast5 = s16MCU{sound: 0x3098 / 2, full: 0xFF00, system: 0x3096 / 2, invert: true, bank: 0x3094 / 2}
	s16AltBeastJ = s16MCU{sound: 0x30D4 / 2, full: 0xFF00, system: 0x30D0 / 2, invert: true, bank: 0x3094 / 2}
	s16DDux      = s16MCU{sound: 0x0BD0 / 2, full: 0xFF00}
	s16TTurf     = s16MCU{sound: 0x01D0 / 2, full: 0xFF00, low: true, system: 0x01E6 / 2, p1: 0x01E8 / 2, p2: 0x01EA / 2}
	s16WB3       = s16MCU{sound: 0x0008 / 2, full: 0x00FF}

	s16GoldenAxe97 = s16MCU{sound: 0x2CFC / 2, full: 0xFF00, system: 0x2C96 / 2, pair: 0x2CD0 / 2, answer: 0x2CD8 / 2,
		regs: []byte{2, 0, 0, 0x1F, 0, 0x1E, 0, 0xFF, 0, 0x20, 1, 0x10, 0, 0x14, 0, 0xC4}}
	s16GoldenAxe04 = s16MCU{sound: 0x2CFC / 2, full: 0xFF00, system: 0x2C96 / 2, pair: 0x2CD0 / 2, answer: 0x2CD8 / 2,
		regs: []byte{2, 0, 2, 8, 0, 0x1F, 0, 0xFF, 0, 0x20, 1, 0x10, 0, 0x14, 0, 0xC4}}
)

type s16Kind struct {
	board s16Board
	mcu   *s16MCU
	dips  uint8 // the second bank of switches; the first is the coins'

	// where a sprite ROM's second half goes above all the first ones: how
	// far, and the size of a pair of ROMs
	up, pair int
}

const (
	s16W     = 320
	s16H     = 224
	s16Lines = 262
	s16CPU   = 10000000
	s16YM    = 4000000
)

type sys16 struct {
	k   *s16Kind
	cpu *m68k.CPU
	z   *z80.CPU
	ym  *ym2151.Chip
	n   *mcs48.MCS48  // 16A, or nil
	upd *upd7759.Chip // 16B

	prog    []uint16
	zrom    []byte // the Z80's, as data, and with the 16B's samples behind it
	zop     []byte // and as instructions, if they differ
	mcurom  []byte // the N7751's
	samples []byte
	tiles   []byte   // a byte a pixel, 64 a tile
	sprites []uint16 // four pixels each
	crypt   *fd1094
	roms    [256]int32 // the word of prog each 64 KB of memory starts with, or -1

	ram     [0x2000]uint16
	tile    [0x8000]uint16
	text    [0x800]uint16
	spr     [0x400]uint16
	palette [0x800]uint16
	zram    [0x800]byte

	// 16B
	regs  [32]byte
	pages [256]int8 // the region each 64 KB belongs to, or -1
	halt  bool
	math  [2]uint16
	cmp   [2][8]uint16
	bit   [2]uint8
	bank  [2]uint8
	regsV [12]uint16 // the text RAM's registers, as of line 261: pages, y, x
	zbank int        // where in the samples the Z80's window is

	// 16A
	ppi  [3]uint8 // the 8255's ports
	full bool     // the latch hasn't been read
	ncmd uint8
	xadr [4]uint8 // the expander's ports
	nclk int64

	latch uint8
	show  bool
	in    [4]uint8 // system, player 1, player 2
	dips  uint32

	lineHz int64 // 68000 clocks a line are s16CPU/lineHz, times lineOf
	lineOf int64
	zHz    int64
	line   int
	debt   int64
	since  int64
	zDebt  int64

	pix   [s16W * s16H]uint32
	nvWas [0x2000]uint16

	ymClk, updClk int64
	level         int64 // the DAC's
	dac, dacN     int64 // the sum of that since the last sample, and its clocks
	hum           int64 // the DAC's mean, which the capacitor after it takes out
	audio         []byte
	sum, sumN     int64
}

func newSys16(rs Regions, dips uint32, k *s16Kind) (Game, error) {
	g := &sys16{k: k, dips: dips, zrom: rs["soundcpu"]}
	words := func(b []byte) []uint16 {
		w := make([]uint16, len(b)/2)
		for i := range w {
			w[i] = binary.BigEndian.Uint16(b[2*i:])
		}
		return w
	}
	g.prog = words(rs["maincpu"])
	g.sprites = words(s16Halves(rs["sprites"], k.pair, k.up))
	g.tiles = s16Tiles(rs["gfx1"])
	if key := rs["zkey"]; key != nil {
		g.zop = append([]byte(nil), g.zrom...)
		ops, data := mc8123(g.zrom[:0x8000], key)
		copy(g.zop, ops)
		copy(g.zrom, data)
	}
	if key := rs["key"]; key != nil {
		g.crypt = newFD1094(key, 0x1000000)
	}
	g.cpu = m68k.New(g)
	g.z = z80.New((*s16Sound)(g))
	g.ym = ym2151.New()
	if k.board == s16A {
		if rs["n7751"] != nil { // some games do without
			g.mcurom, g.samples = rs["n7751"], rs["n7751data"]
			g.n = mcs48.New(64, (*s16Speech)(g))
		}
		g.lineHz, g.lineOf, g.zHz = 60*s16Lines, 1, 4000000
	} else {
		g.upd = upd7759.New()
		// a line is 400 pixels of a quarter of 25.1748 MHz
		g.lineHz, g.lineOf, g.zHz = 6293700, 400, 5000000
	}
	if g.zop != nil {
		g.z.Opcode = func(a uint16) byte {
			if a < 0x8000 {
				return g.zop[a]
			}
			return (*s16Sound)(g).Read(a)
		}
	}
	if g.crypt != nil {
		g.cpu.Code = g.code
		g.cpu.Cmpi = func(reg, v uint32) {
			if reg == 0 && v&0xFFFF == 0xFFFF {
				g.crypt.change(uint16(v >> 16))
			}
		}
		g.cpu.Rte = func() { g.crypt.InIRQ = false }
	}
	g.cpu.Ack = func(int) int {
		g.cpu.IPL = 0
		if g.crypt != nil {
			g.crypt.InIRQ = true
		}
		return -1
	}
	g.bank[1] = 1
	g.level = 0x80
	if m := k.mcu; m != nil && m.regs != nil {
		copy(g.regs[16:], m.regs)
	}
	g.in = [4]uint8{0xFF, 0xFF, 0xFF, 0xFF}
	g.line = s16H
	g.wire()
	g.cpu.Reset()
	return g, nil
}

// wire works out what isn't kept in a save state.
func (g *sys16) wire() {
	g.remap()
}

// s16Halves puts sprite ROMs in order where a chip's second half belongs up
// above all the first ones: b has pairs of chips of size bytes a pair.
func s16Halves(b []byte, size, up int) []byte {
	if up == 0 {
		return b
	}
	n, half := len(b)/size, size/2
	d := make([]byte, up+n*half)
	for i := range n {
		copy(d[i*half:], b[i*size:i*size+half])
		copy(d[up+i*half:], b[i*size+half:(i+1)*size])
	}
	return d
}

// s16Tiles makes a byte of each pixel. The ROMs hold a bit each.
func s16Tiles(b []byte) []byte {
	n := 0x8000 // of a plane: a power of two, of which the last chips may lack
	for 3*n < len(b) {
		n *= 2
	}
	d := make([]byte, 8*n)
	for i, v := range b {
		for x := range 8 {
			d[8*(i%n)+x] |= v >> (7 - x) & 1 << (i / n)
		}
	}
	return d
}

func (g *sys16) FrameRate() float64 {
	return float64(g.lineHz) / float64(g.lineOf*s16Lines)
}

func (g *sys16) controls(in Input) {
	stick := func(p uint32) uint8 {
		v := uint8(0xFF)
		for i, b := range [8]uint32{InB3, InB1, InB2, 0, InDown, InUp, InRight, InLeft} {
			if p&b != 0 {
				v &^= 1 << i
			}
		}
		return v
	}
	v := uint8(0xFF)
	for i, on := range [6]bool{in.Coin1, in.Coin2, in.Test, in.Svc, in.P1&InStart != 0, in.P2&InStart != 0} {
		if on {
			v &^= 1 << i
		}
	}
	g.in = [4]uint8{v, stick(in.P1), 0xFF, stick(in.P2)}
}

// RunFrame runs from one vertical blank to the next.
func (g *sys16) RunFrame(in Input) {
	g.controls(in)
	perLine := int64(s16CPU) * g.lineOf
	for range s16Lines {
		switch g.line {
		case s16H:
			g.draw()
			if g.k.mcu != nil {
				g.runMCU(g.k.mcu)
			}
			g.cpu.IPL = 4
		case s16Lines - 1:
			g.latchVideo()
		}
		if g.k.mcu != nil {
			g.mcuInputs(g.k.mcu, true)
		}
		for g.debt < perLine {
			n := int64(8)
			if !g.halt {
				n = int64(g.cpu.Step())
			}
			g.debt += n * g.lineHz
			if g.since += n; g.since > 100 {
				g.syncSound()
			}
		}
		g.debt -= perLine
		if g.line++; g.line == s16Lines {
			g.line = 0
		}
	}
	g.syncSound()
}

// runMCU does the 8751's work of a frame.
func (g *sys16) runMCU(m *s16MCU) {
	if m.bank != 0 {
		g.bank[1] = uint8(g.ram[m.bank]) & 7
	}
	if m.answer != 0 {
		if a := g.ram[m.answer : m.answer+4]; a[0]|a[1]|a[2]|a[3] == 0 {
			a[0], a[1], a[2], a[3] = 0x048C, 0x159D, 0x26AE, 0x37BF
		}
	}
	if v := g.ram[m.sound]; v&m.full != 0 {
		if g.ram[m.sound] &^= m.full; m.low {
			g.mapWrite(3, uint8(v))
		} else {
			g.mapWrite(3, uint8(v>>8))
		}
	}
	g.mcuInputs(m, false)
}

// mcuInputs puts the controls in the RAM. With cleared, only where the
// program has cleared it, which would read as every switch held: a real one
// is there again before the program looks.
func (g *sys16) mcuInputs(m *s16MCU, cleared bool) {
	put := func(at int, v uint16) {
		if at != 0 && !(cleared && (m.invert || g.ram[at] != 0)) {
			g.ram[at] = v
		}
	}
	system := g.in[0]
	if m.invert {
		system = ^system
	}
	put(m.system, uint16(system)<<8)
	put(m.p1, uint16(g.in[1])<<8)
	put(m.p2, uint16(g.in[3])<<8)
	put(m.pair, uint16(g.in[1])<<8|uint16(g.in[3]))
}

// --- the 68000's bus ---

// code reads the program of an encrypted 68000.
func (g *sys16) code(a uint32) uint16 {
	if _, ok := g.romAt(a); ok {
		return g.crypt.word(a, func(a uint32) uint16 {
			i, ok := g.romAt(a)
			if !ok {
				return 0xFFFF
			}
			return g.prog[i]
		})
	}
	return g.Read16(a)
}

// romAt is which word of the program ROMs is at an address.
func (g *sys16) romAt(a uint32) (int, bool) {
	b := g.roms[a>>16&0xFF]
	i := int(b) + int(a&0xFFFF)>>1
	return i, b >= 0 && i < len(g.prog)
}

// romPage is where in the ROMs the 64 KB of memory at a are, or -1.
func (g *sys16) romPage(a uint32) int {
	if g.k.board == s16A {
		if a&0xC40000 != 0 {
			return -1
		}
		return int(a & 0x30000)
	}
	r := int(g.pages[a>>16])
	if r < 0 || r > 2 {
		return -1
	}
	off := int(a & g.size(r))
	switch g.k.board {
	case s16B5358S:
		return r*0x10000 + off&0x10000
	case s16B5358:
		return r*0x20000 + off&0x10000
	case s16B5521:
		if r < 2 {
			return r*0x40000 + off&0x30000
		}
	case s16B5797:
		if r == 0 {
			return off & 0x70000
		}
	}
	return -1
}

func (g *sys16) Read8(a uint32) uint8 {
	v := g.Read16(a &^ 1)
	if a&1 == 0 {
		return uint8(v >> 8)
	}
	return uint8(v)
}

func (g *sys16) Read16(a uint32) uint16 {
	if i, ok := g.romAt(a); ok {
		return g.prog[i]
	}
	if g.k.board == s16A {
		return g.readA(a)
	}
	i := a >> 1
	switch g.pages[a>>16&0xFF] {
	case 1:
		if g.k.board == s16B5797 {
			switch a >> 12 & 3 {
			case 0:
				return g.product(i & 3)
			case 1:
				return g.compared(0, i&15)
			}
		}
	case 2:
		if g.k.board == s16B5797 {
			return g.compared(1, i&15)
		}
	case 3:
		return g.ram[i&0x1FFF]
	case 4:
		return g.spr[i&0x3FF]
	case 5:
		if a&g.size(5)&0x10000 != 0 {
			return g.text[i&0x7FF]
		}
		return g.tile[i&0x7FFF]
	case 6:
		return g.palette[i&0x7FF]
	case 7:
		switch a >> 12 & 3 {
		case 1:
			return 0xFF00 | uint16(g.in[i&3])
		case 2:
			if i&1 == 0 {
				return 0xFF00 | uint16(uint8(g.dips>>8))
			}
			return 0xFF00 | uint16(uint8(g.dips))
		}
	case -1:
		return g.open()&0xFF00 | uint16(g.mapRead(a>>1&31))
	}
	return g.open()
}

// open is what is left on the bus: the word the processor fetched last.
func (g *sys16) open() uint16 {
	if i, ok := g.romAt(g.cpu.PC); ok {
		return g.prog[i]
	}
	return 0xFFFF
}

// readA is the 16A's map, whose decoders ignore some address lines.
func (g *sys16) readA(a uint32) uint16 {
	i := a >> 1
	switch {
	case a&0xC70000 == 0x400000:
		return g.tile[i&0x3FFF]
	case a&0xC70000 == 0x410000:
		return g.text[i&0x7FF]
	case a&0xC40000 == 0x440000:
		return g.spr[i&0x3FF]
	case a&0xC40000 == 0x840000:
		return g.palette[i&0x7FF]
	case a&0xC00000 == 0xC00000:
		switch a >> 16 & 7 {
		case 4:
			switch a >> 12 & 3 {
			case 0:
				return 0xFF00 | uint16(g.ppiRead(i&3))
			case 1:
				return 0xFF00 | uint16(g.in[i&3])
			case 2:
				return 0xFF00 | uint16(uint8(g.dips>>(8*(i&1))))
			}
		case 7:
			return g.ram[i&0x1FFF]
		}
	}
	return 0xFFFF
}

func (g *sys16) Write16(a uint32, v uint16) { g.write(a, v, 0xFFFF) }

func (g *sys16) Write8(a uint32, v uint8) {
	if a&1 == 0 {
		g.write(a, uint16(v)<<8|uint16(v), 0xFF00)
	} else {
		g.write(a&^1, uint16(v)<<8|uint16(v), 0x00FF)
	}
}

// write puts the bits of v in mask at the even address a. A byte is in both
// halves of v.
func (g *sys16) write(a uint32, v, mask uint16) {
	put := func(p *uint16) { *p = *p&^mask | v&mask }
	low := mask&0xFF != 0
	i := a >> 1
	if g.k.board == s16A {
		switch {
		case a&0xC70000 == 0x400000:
			put(&g.tile[i&0x3FFF])
		case a&0xC70000 == 0x410000:
			put(&g.text[i&0x7FF])
		case a&0xC40000 == 0x440000:
			put(&g.spr[i&0x3FF])
		case a&0xC40000 == 0x840000:
			put(&g.palette[i&0x7FF])
		case a&0xC70000 == 0xC40000 && a&0x3000 == 0 && low:
			g.ppiWrite(i&3, uint8(v))
		case a&0xC70000 == 0xC70000:
			put(&g.ram[i&0x1FFF])
		}
		return
	}
	switch g.pages[a>>16&0xFF] {
	case 1:
		if g.k.board != s16B5797 {
			return
		}
		switch a >> 12 & 3 {
		case 0:
			put(&g.math[i&1])
		case 1:
			g.compare(0, i&15, v, mask)
		case 2:
			if low {
				g.bank[i&1] = uint8(v) & 7
			}
		}
	case 2:
		switch {
		case g.k.board == s16B5521 && low:
			g.bank[i&1] = uint8(v) & 7
		case g.k.board == s16B5797:
			g.compare(1, i&15, v, mask)
		}
	case 3:
		put(&g.ram[i&0x1FFF])
	case 4:
		put(&g.spr[i&0x3FF])
	case 5:
		if a&g.size(5)&0x10000 != 0 {
			put(&g.text[i&0x7FF])
		} else {
			put(&g.tile[i&0x7FFF])
		}
	case 6:
		put(&g.palette[i&0x7FF])
	case 7:
		if a>>12&3 == 0 && low {
			g.show = v&0x20 != 0
		}
	case -1:
		if low {
			g.mapWrite(i&31, uint8(v))
		}
	}
}

// --- the 16B's memory mapper, a 315-5195 ---

// size is a region's, less one.
func (g *sys16) size(r int) uint32 {
	return [4]uint32{0xFFFF, 0x1FFFF, 0x7FFFF, 0x1FFFFF}[g.regs[0x10+2*r]&3]
}

// remap works out where everything is.
func (g *sys16) remap() {
	for i := range g.pages {
		g.pages[i] = -1
	}
	for r := 7; r >= 0; r-- { // the first ones win
		size := g.size(r)
		base := uint32(g.regs[0x11+2*r]) << 16 &^ size
		for a := base; a <= base+size; a += 0x10000 {
			g.pages[a>>16] = int8(r)
		}
	}
	for i := range g.roms {
		if g.roms[i] = int32(g.romPage(uint32(i) << 16)); g.roms[i] > 0 {
			g.roms[i] /= 2
		}
	}
	if g.crypt != nil {
		g.crypt.forget()
	}
}

// mapRead and mapWrite are its registers, which are wherever nothing else
// is.
func (g *sys16) mapRead(r uint32) uint8 {
	switch r {
	case 0, 1:
		return g.regs[r]
	case 2:
		if g.regs[2]&3 == 3 {
			return 0
		}
		return 0x0F
	}
	return 0xFF
}

func (g *sys16) mapWrite(r uint32, v uint8) {
	was := g.regs[r]
	g.regs[r] = v
	switch {
	case r == 2 && (was^v)&3 != 0:
		if g.halt = v&3 == 3; !g.halt {
			g.cpu.IPL = 0
			if g.crypt != nil {
				g.crypt.reset()
			}
			g.cpu.Reset()
		}
	case r == 3:
		g.syncSound()
		g.latch = v
		g.z.IRQ = true
	case r == 4:
		if v&7 != 7 {
			g.cpu.IPL = int(^v & 7)
		}
	case r == 5:
		at := func(r int) uint32 {
			return uint32(g.regs[r])<<17 | uint32(g.regs[r+1])<<9 | uint32(g.regs[r+2])<<1
		}
		switch v {
		case 1:
			g.Write16(at(0x0A)&0xFFFFFF, binary.BigEndian.Uint16(g.regs[:]))
		case 2:
			binary.BigEndian.PutUint16(g.regs[:], g.Read16(at(0x07)&0xFFFFFF))
		}
	case r >= 0x10 && was != v:
		g.remap()
	}
}

// --- the 171-5797's 315-5248 and 315-5250 ---

func (g *sys16) product(r uint32) uint16 {
	p := int32(int16(g.math[0])) * int32(int16(g.math[1]))
	switch r {
	case 2:
		return uint16(p >> 16)
	case 3:
		return uint16(p)
	}
	return g.math[r]
}

// compare writes a register of a chip that limits a value to a range: 0 and
// 1 are the bounds, 2 the value, 3 whether it was in range, 4 the history
// of that and 7 the value limited.
func (g *sys16) compare(n int, r uint32, v, mask uint16) {
	c := &g.cmp[n]
	put := func(p *uint16) { *p = *p&^mask | v&mask }
	switch r {
	case 0, 1:
		put(&c[r])
	case 2, 6:
		put(&c[2])
	case 4:
		c[4], g.bit[n] = 0, 0
	default:
		return
	}
	if r == 4 {
		return
	}
	lo, hi, x := int16(c[0]), int16(c[1]), int16(c[2])
	if lo > hi {
		lo, hi = hi, lo
	}
	switch {
	case x < lo:
		c[7], c[3] = uint16(lo), 0x8000
	case x > hi:
		c[7], c[3] = uint16(hi), 0x4000
	default:
		c[7], c[3] = uint16(x), 0
	}
	if r == 2 {
		if c[3] == 0 {
			c[4] |= 1 << (g.bit[n] & 15)
		}
		g.bit[n]++
	}
}

func (g *sys16) compared(n int, r uint32) uint16 {
	c := &g.cmp[n]
	switch r {
	case 0, 1, 2, 3, 4, 7:
		return c[r]
	case 5:
		return c[1]
	case 6:
		return c[2]
	}
	return 0xFFFF
}

// --- the 16A's 8255 ---

func (g *sys16) ppiRead(r uint32) uint8 {
	switch r {
	case 0, 1:
		return g.ppi[r]
	case 2:
		g.syncSound()
		return g.portC()
	}
	return 0xFF
}

// portC has the handshake of port A, the sound latch: bit 7 is low while a
// byte waits.
func (g *sys16) portC() uint8 {
	v := g.ppi[2]&^0xC0 | 0xC0
	if g.full {
		v &^= 0x80
	}
	return v
}

func (g *sys16) ppiWrite(r uint32, v uint8) {
	switch r {
	case 0:
		g.syncSound()
		g.ppi[0], g.latch = v, v
		g.z.NMI = g.z.NMI || !g.full
		g.full = true
	case 1, 2:
		g.ppi[r] = v
	case 3:
		if v&0x80 != 0 { // its mode: everything is cleared
			g.ppi = [3]uint8{}
		} else if m := uint8(1) << (v >> 1 & 7); v&1 != 0 {
			g.ppi[2] |= m
		} else {
			g.ppi[2] &^= m
		}
	}
	if g.k.board == s16A {
		g.show = g.ppi[1]&0x10 != 0
	}
}

// --- what is kept with the power off: the work RAM ---

func (g *sys16) NVRAM() ([]byte, bool) {
	changed := g.nvWas != g.ram
	g.nvWas = g.ram
	b := make([]byte, 0, 2*len(g.ram))
	for _, v := range g.ram {
		b = binary.BigEndian.AppendUint16(b, v)
	}
	return b, changed
}

func (g *sys16) SetNVRAM(b []byte) {
	if len(b) != 2*len(g.ram) {
		return
	}
	for i := range g.ram {
		g.ram[i] = binary.BigEndian.Uint16(b[2*i:])
	}
	g.nvWas = g.ram
}

// s16 adds a game's set. key and zkey name the files with the keys of its
// 68000 and its Z80, if those are encrypted.
func s16(s *Set, k s16Kind, key, zkey string, roms ...[]ROM) {
	s.Board = "System 16B"
	if k.board == s16A {
		s.Board = "System 16A"
	}
	for _, l := range roms {
		s.ROMs = append(s.ROMs, l...)
	}
	s.Dips = 0xFF | uint32(k.dips)<<8
	if key != "" {
		s.Extra = append(s.Extra, ROM{Name: key, Size: 0x2000, Region: "key"})
	}
	if zkey != "" {
		s.Extra = append(s.Extra, ROM{Name: zkey, Size: 0x2000, Region: "zkey"})
	}
	s.New = func(rs Regions, dips uint32) (Game, error) {
		if key != "" && rs["key"] == nil || zkey != "" && rs["zkey"] == nil {
			name, _, _ := strings.Cut(key+zkey, "|")
			return nil, fmt.Errorf("%w: it is the file %s, in the zip or beside it", errNo16Key, name)
		}
		return newSys16(rs, dips, &k)
	}
	register(s)
}
