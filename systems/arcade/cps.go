package arcade

import (
	"encoding/binary"
	"fmt"
	"strings"

	"leapemu/core/m68k"
	"leapemu/core/okim6295"
	"leapemu/core/qsound"
	"leapemu/core/ym2151"
	"leapemu/core/z80"
)

// Capcom's CPS-1 (1988) and CPS-2 (1993). Both have a 68000, a Z80 for the
// sound and the same picture: three scrolling layers of tiles, sprites, and
// a palette, drawn by the custom chips CPS-A and CPS-B. The CPS-B came in
// versions that differ in where their registers are, and a PAL on each
// game's board says which part of the tile ROMs each kind of tile uses.
//
// The first CPS-1 games make their sound with a YM2151 and an M6295; the
// last ones, and the CPS-2, with Capcom's QSound chip. The CPS-2 adds
// sprites with their own priorities, raster interrupts and an encrypted
// program. Written from the public descriptions of the hardware.
//
// 68000 map: 000000 program, 800000 inputs and the custom chips, 900000
// video RAM, FF0000 RAM; CPS-1 with QSound: F18000 and F1E000 RAM shared
// with the Z80; CPS-2: 400000 the sprites' registers, 618000 RAM shared with
// the Z80, 660000 RAM, 700000 sprites, 804000 inputs and the custom chips.

const (
	cpsLines  = 262
	cpsVBlank = 240 // the first line after the picture
	cpsTop    = 16  // the picture's first line
	cpsLeft   = 64  // and column
	cpsW      = 384
	cpsH      = 224
	cpsLineHz = 15625
)

// cpsKind is what differs between games besides their ROMs.
type cpsKind struct {
	b      *cpsBChip
	mapper *cpsMapper
	hz     int64      // the 68000's clock
	in2    int        // the CPS-B register where buttons 4-6 are read, or 0
	pad    cpsPad     // the controls
	kabuki *[4]uint32 // the Z80's program is encrypted (CPS-1 with QSound)
	flags  cpsFlags
	stars  int    // where in the tile ROMs the stars' 32 KB end, if there are
	rotate bool   // the picture is turned a quarter counter-clockwise
	test   uint32 // the DIP switch that is the test switch, if one is
}

type cpsFlags uint8

const (
	cpsTwo    cpsFlags = 1 << iota // a CPS-2
	cpsDead                        // a CPS-2 whose battery is dead: nothing is encrypted
	cpsSingle                      // a CPS-2 on one board
	cpsHack                        // a hacked game that reads the switches on both halves of the bus
	cpsHighB                       // the CPS-B is at 8001C0 too
	cpsPang3                       // Pang! 3: its program encrypted its own way, and an EEPROM
	cpsGuard                       // the 68000 checks the Z80's program (Slam Masters)
)

type cpsPad uint8

const (
	cpsPadPlain  cpsPad = iota // up to three buttons (CPS-1), four (CPS-2)
	cpsPadSix                  // six buttons
	cpsPadSixT                 // six, and a ticket dispenser
	cpsPadQuiz                 // four buttons, no stick
	cpsPadDial                 // CPS-1: Forgotten Worlds' turning stick
	cpsPadPaddle               // CPS-2: Puzz Loop 2's paddle
)

// cps1 and cps2 add a game's set.
func cps1(s *Set, k cpsKind, roms ...[]ROM) { cpsRegister(s, k, "CPS-1", roms) }

func cps2(s *Set, k cpsKind, roms ...[]ROM) {
	k.flags |= cpsTwo
	k.b, k.mapper, k.hz = cpsB21DEF, cpsPalCps2, cps2Hz
	if k.flags&cpsDead == 0 { // or a table for each program chip, instead of the key
		for _, l := range roms {
			for _, r := range l {
				if r.Region == "maincpu" {
					r.Name, r.Region = cps2TableNames(r.Name), "table"
					s.Extra = append(s.Extra, r)
				}
			}
		}
	}
	cpsRegister(s, k, "CPS-2", roms)
}

func cpsRegister(s *Set, k cpsKind, board string, roms [][]ROM) {
	s.Board = board
	for _, l := range roms {
		s.ROMs = append(s.ROMs, l...)
	}
	s.New = func(rs Regions, dips uint32) (Game, error) {
		g, err := newCPS(rs, dips, &k)
		if err == errNoKey {
			name, _, _ := strings.Cut(s.Extra[0].Name, "|")
			err = fmt.Errorf("%w: put its key file, %s, beside it, or a zip with its decryption tables, named %s-tables.zip", err, name, s.Name)
		}
		return g, err
	}
	register(s)
}

// cps2Hz is the CPS-2's 16 MHz less the time its 68000 waits for the RAM.
const cps2Hz = 11800000

type cps struct {
	cpu *m68k.CPU
	z   *z80.CPU
	ym  *ym2151.Chip // or qs
	oki *okim6295.Chip
	qs  *qsound.Chip
	k   *cpsKind
	two bool

	prog, code []uint16 // the program as read, and as run
	zrom, zop  []byte   // the Z80's
	zraw       []byte   // the same before decryption
	gfx        []uint32 // eight pixels each, the leftmost in the low bits
	stars      []byte

	ram    [0x8000]uint16
	video  [0x18000]uint16
	a      [0x20]uint16 // CPS-A's registers
	b      [0x20]uint16 // CPS-B's
	zram   [0x800]byte
	shared [2][0x1000]byte // with QSound: the Z80's C000 and F000
	eeprom *eeprom93c46    // where there is one

	// CPS-2
	extra    [0x2001]uint16 // 660000
	objram   [2][0x1000]uint16
	objBank  int
	objReg   [6]uint16 // 400000
	raster   [2]int    // the lines that interrupt
	rasters  int       // how many interrupts this frame
	zReset   bool
	paddleOn bool

	irq    uint8 // the interrupt levels asked for, a bit each
	line   int
	debt   int64 // the 68000's clocks past the line's end
	zDebt  int64
	since  int64 // 68000 clocks the sound hasn't run
	frames uint32

	latch  [2]uint8
	zbank  int
	in     [4]uint16 // the controls: IN0, IN1, IN2 and, on the CPS-2, system
	dial   [2]uint16
	dialAt [2]uint16
	test   bool
	dips   uint32

	obj     [0x1000]uint16 // the sprites being shown
	drawn   int            // the next line to draw
	palette [0xC00]uint16
	pens    [0xC00]uint32
	sprites [512 * 256]uint32 // pen, and priority from bit 16; 0 is none
	pix     [cpsW * cpsH]uint32

	zClk               int // the sound chips' clocks
	okiClk             int
	intClk             int
	audio              []byte
	sumL, sumR, sumN   int64
	wasL, wasR, okiOut int32
}

func newCPS(rs Regions, dips uint32, k *cpsKind) (Game, error) {
	g := &cps{k: k, two: k.flags&cpsTwo != 0, dips: dips}
	if k.flags&cpsPang3 != 0 {
		pang3ROMs(rs)
	}
	g.prog = make([]uint16, len(rs["maincpu"])/2)
	for i := range g.prog {
		g.prog[i] = binary.BigEndian.Uint16(rs["maincpu"][2*i:])
	}
	g.zrom = rs["audiocpu"]
	if k.stars != 0 {
		g.stars = append([]byte(nil), rs["gfx"][k.stars-0x8000:k.stars]...)
	}
	g.gfx = cpsPixels(rs["gfx"], g.two)
	g.cpu = m68k.New(g)
	g.cpu.Ack = func(level int) int {
		g.irq &^= 1 << level
		g.ipl()
		return -1
	}
	g.z = z80.New((*cpsSound)(g))
	if rs["qsound"] != nil {
		g.qs = qsound.New(rs["qsound"])
	} else {
		g.ym, g.oki = ym2151.New(), okim6295.New(rs["oki"])
	}
	if k.kabuki != nil {
		g.zraw = g.zrom
		g.zop, g.zrom = kabuki(g.zraw, *k.kabuki)
		g.z.Opcode = func(a uint16) byte {
			if a < 0x8000 {
				return g.zop[a]
			}
			return (*cpsSound)(g).Read(a)
		}
		g.eeprom = newEEPROM93C46x8()
	}
	if g.two {
		if k.flags&cpsDead == 0 {
			switch {
			case len(rs["key"]) == 20:
				key, limit := cps2KeyFile(rs["key"])
				g.code = cps2Decrypt(g.prog, key, limit)
			case rs["table"] != nil:
				g.code = cps2Table(g.prog, rs["table"])
			default:
				return nil, errNoKey
			}
			g.cpu.Code = func(a uint32) uint16 {
				if i := int(a >> 1); i < len(g.code) {
					return g.code[i]
				}
				return g.Read16(a)
			}
		}
	}
	if g.two || k.flags&cpsPang3 != 0 {
		g.eeprom = newEEPROM93C46()
	}
	g.raster = [2]int{cpsLines, cpsLines}
	g.zReset = g.two
	for i, v := range map[int]uint16{0: 0x9200, 1: 0x9000, 2: 0x9040, 3: 0x9080, 4: 0x9100} {
		g.a[i] = v
	}
	for i := range g.palette {
		g.pens[i] = cpsColor(0)
	}
	g.in = [4]uint16{0xFFFF, 0xFFFF, 0xFFFF, 0xFFFF}
	g.line = cpsVBlank
	g.drawn = cpsVBlank
	g.cpu.Reset()
	return g, nil
}

// pang3ROMs puts Pang! 3's ROMs in order. Each tile ROM holds the first and
// then the second half of every eight bytes, and the low bytes of the
// program from 80000 on have their bits mixed.
func pang3ROMs(rs Regions) {
	a, b := rs["gfx0"], rs["gfx2"]
	half := len(a) / 2
	gfx := make([]byte, 2*len(a))
	for i := 0; i < half; i += 2 {
		copy(gfx[4*i:], a[i:i+2])
		copy(gfx[4*i+2:], b[i:i+2])
		copy(gfx[4*i+4:], a[half+i:half+i+2])
		copy(gfx[4*i+6:], b[half+i:half+i+2])
	}
	rs["gfx"] = gfx
	mix := [8]byte{0x04, 0x21, 0x01, 0x50, 0x40, 0x06, 0x08, 0x88}
	p := rs["maincpu"]
	for i := 0x80001; i < len(p); i += 2 {
		v := p[i] ^ 0x88 // bits 3 and 7 count when they are 0
		p[i] = 0
		for j, m := range mix {
			if v>>j&1 != 0 {
				p[i] ^= m
			}
		}
	}
}

func (g *cps) FrameRate() float64 { return float64(cpsLineHz) / cpsLines }

// ipl has the 68000 see the highest interrupt asked for.
func (g *cps) ipl() {
	switch {
	case g.irq&(1<<4) != 0:
		g.cpu.IPL = 4
	case g.irq&(1<<2) != 0:
		g.cpu.IPL = 2
	default:
		g.cpu.IPL = 0
	}
}

func (g *cps) controls(in Input) {
	// the board's order: right, left, down, up, then the buttons
	stick := func(p uint32) uint16 {
		var v uint16
		for i, b := range [8]uint32{InRight, InLeft, InDown, InUp, InB1, InB2, InB3, InB4} {
			if p&b != 0 {
				v |= 1 << i
			}
		}
		return v
	}
	bit := func(on bool, v uint16) uint16 {
		if on {
			return v
		}
		return 0
	}
	p1, p2 := stick(in.P1), stick(in.P2)
	high := func(p uint32) uint16 { return uint16(p / InB4 & 7) } // buttons 4 to 6
	s1, s2 := in.P1&InStart != 0, in.P2&InStart != 0
	g.test = in.Test
	for i, p := range [2]uint32{in.P1, in.P2} { // dials turn with the stick or, on Forgotten Worlds, buttons 2 and 3
		left, right := uint32(InLeft), uint32(InRight)
		if g.k.pad == cpsPadDial {
			left, right = InB2, InB3
		}
		if p&left != 0 {
			g.dial[i] -= 6
		}
		if p&right != 0 {
			g.dial[i] += 6
		}
	}
	if !g.two {
		if g.k.pad != cpsPadQuiz { // B4 isn't on the first connector
			p1, p2 = p1&0x7F, p2&0x7F
		}
		g.in[0] = ^(bit(in.Coin1, 1) | bit(in.Coin2, 2) | bit(in.Svc, 4) | bit(s1, 0x10) | bit(s2, 0x20) | bit(in.Test, 0x40))
		g.in[1] = ^(p1 | p2<<8)
		g.in[2] = 0xFFFF
		if g.k.pad == cpsPadSix {
			g.in[2] = ^(high(in.P1) | high(in.P2)<<4)
		}
		return
	}
	six := g.k.pad == cpsPadSix || g.k.pad == cpsPadSixT
	g.in[1] = 0xFFFF
	sys := bit(in.Test, 2) | bit(in.Svc, 4) | bit(s1, 0x100) | bit(s2, 0x200) | bit(in.Coin1, 0x1000) | bit(in.Coin2, 0x2000)
	switch {
	case six:
		p1, p2 = p1&0x7F, p2&0x7F
		g.in[1] = ^(high(in.P1) | high(in.P2)&3<<4)
		sys |= high(in.P2) >> 2 << 14
		if g.k.pad == cpsPadSixT {
			sys |= 0x2000
		}
	case g.k.pad == cpsPadQuiz: // the buttons in the stick's place, back to front
		turn := func(p uint16) uint16 { return p>>7&1 | p>>5&2 | p>>3&4 | p>>1&8 }
		p1, p2 = turn(p1), turn(p2)
	}
	g.in[0] = ^(p1 | p2<<8)
	g.in[3] = ^sys
}

// RunFrame runs from one vertical blank to the next, so that the picture is
// whole.
func (g *cps) RunFrame(in Input) {
	g.controls(in)
	perLine := g.k.hz / cpsLineHz
	for range cpsLines {
		g.startLine()
		for g.debt < perLine {
			n := int64(g.cpu.Step())
			g.debt += n
			if g.since += n; g.since > 200 {
				g.syncSound()
			}
		}
		g.debt -= perLine
		if g.line++; g.line == cpsLines {
			g.line = 0
		}
	}
	g.syncSound()
}

func (g *cps) startLine() {
	if g.line == 0 {
		g.rasters = 0
		g.drawn = cpsTop
	}
	if g.two {
		for i, l := range g.raster {
			if l == g.line || l < g.line && g.rasters == 0 {
				g.b[8+i] = 0
				g.irq |= 1 << 4
				g.draw(g.line + 1)
				g.rasters++
			}
		}
	}
	if g.line == cpsVBlank {
		g.draw(cpsVBlank)
		if g.two {
			g.obj = g.objram[g.objBank]
			g.b[8], g.b[9] = uint16(g.raster[0]), uint16(g.raster[1])
		} else {
			copy(g.obj[:0x400], g.layerRAM(0, 0x400))
		}
		g.frames++
		g.irq |= 1 << 2
	}
	g.ipl()
}

// --- the 68000's bus ---

func (g *cps) Read8(a uint32) uint8 {
	v := g.Read16(a &^ 1)
	if a&1 == 0 {
		return uint8(v >> 8)
	}
	return uint8(v)
}

func (g *cps) Read16(a uint32) uint16 {
	switch {
	case a < 0x400000:
		if i := int(a >> 1); i < len(g.prog) {
			return g.prog[i]
		}
		return 0
	case a >= 0xFF0000:
		return g.ram[a>>1&0x7FFF]
	case a >= 0x900000 && a < 0x930000:
		return g.video[(a-0x900000)>>1]
	case g.two:
		return g.read2(a)
	case a < 0x800200 && a >= 0x800000:
		return g.read1(a & 0x1FF)
	case a >= 0xF00000 && g.qs != nil:
		return g.readQ(a)
	}
	return 0
}

// read1 is the CPS-1's 800000.
func (g *cps) read1(a uint32) uint16 {
	switch {
	case a < 0x08:
		return g.in[1]
	case a >= 0x18 && a < 0x20:
		v := uint8(g.in[0])
		if n := (a - 0x18) >> 1; n > 0 {
			v = uint8(g.dips >> (8 * (n - 1)))
			if g.test {
				v &^= uint8(g.k.test >> (8 * (n - 1)))
			}
		}
		if g.k.flags&cpsHack != 0 {
			return uint16(v)<<8 | uint16(v)
		}
		return uint16(v)<<8 | 0xFF
	case a >= 0x52 && a < 0x5E && g.k.pad == cpsPadDial:
		i := (a - 0x52) >> 3
		v := (g.dial[i] - g.dialAt[i]) & 0xFFF
		return 0xFF00 | v>>(8*((a-0x52)>>1&1))&0xFF
	case a == 0x17A && g.k.flags&cpsPang3 != 0:
		return g.eepromOut()
	case a >= 0x140 && a < 0x180, a >= 0x1C0 && g.k.flags&cpsHighB != 0:
		return g.readB(int(a & 0x3E))
	}
	return 0
}

// readB reads a register of the CPS-B: some are there only to tell its
// version, or to multiply, so that a game can't run on another's.
func (g *cps) readB(r int) uint16 {
	b := g.k.b
	switch {
	case r == b.id:
		return b.idIs
	case r == b.lo && b.f1 >= 0:
		return g.b[b.f1/2] * g.b[b.f2/2]
	case r == b.hi && b.f1 >= 0:
		return uint16(uint32(g.b[b.f1/2]) * uint32(g.b[b.f2/2]) >> 16)
	case r == g.k.in2 && r != 0:
		return g.in[2]
	case g.two && (r == 0x10 || r == 0x12):
		return g.b[r/2]
	}
	return 0xFFFF
}

// readQ is what the QSound boards add to the CPS-1.
func (g *cps) readQ(a uint32) uint16 {
	i := a >> 1 & 0xFFF
	switch {
	case a < 0xF10000:
		if g.k.flags&cpsGuard != 0 {
			return 0xFF00 | uint16(g.zraw[a>>1&0x7FFF])
		}
		return 0
	case a >= 0xF18000 && a < 0xF1A000:
		g.syncSound()
		return 0xFF00 | uint16(g.shared[0][i])
	case a == 0xF1C000 || a == 0xF1C002:
		return 0xFFFF // players 3 and 4
	case a == 0xF1C006:
		return g.eepromOut()
	case a >= 0xF1E000 && a < 0xF20000:
		g.syncSound()
		return 0xFF00 | uint16(g.shared[1][i])
	}
	return 0
}

func (g *cps) eepromOut() uint16 {
	if g.eeprom.readDO() {
		return 1
	}
	return 0
}

// read2 is the CPS-2's own map.
func (g *cps) read2(a uint32) uint16 {
	switch {
	case a < 0x40000C:
		return g.objReg[a>>1&7]
	case a >= 0x618000 && a < 0x61A000:
		g.syncSound()
		return 0xFF00 | uint16(g.shared[0][a>>1&0xFFF])
	case a >= 0x660000 && a < 0x664002:
		return g.extra[(a-0x660000)>>1]
	case a >= 0x700000 && a < 0x702000:
		return g.objram[g.objBank][a>>1&0xFFF]
	case a >= 0x708000 && a < 0x710000:
		return g.objram[g.objBank^1][a>>1&0xFFF]
	case a >= 0x800140 && a < 0x800180, a >= 0x804140 && a < 0x804180:
		return g.readB(int(a & 0x3E))
	}
	switch a {
	case 0x804000:
		if g.k.pad == cpsPadPaddle && !g.paddleOn {
			return g.dial[0]&0xFF | g.dial[1]<<8
		}
		return g.in[0]
	case 0x804010:
		return g.in[1]
	case 0x804020:
		return g.in[3]&^1 | g.eepromOut()
	case 0x804030: // the volume, as loud as it goes
		if g.k.flags&cpsSingle != 0 {
			return 0xD000
		}
		return 0xE021
	case 0x8040B0, 0x8040B2:
		return 0xFFFF
	}
	return 0
}

func (g *cps) Write16(a uint32, v uint16) { g.write(a, v, 0xFFFF) }

func (g *cps) Write8(a uint32, v uint8) {
	if a&1 == 0 {
		g.write(a, uint16(v)<<8|uint16(v), 0xFF00)
	} else {
		g.write(a&^1, uint16(v)<<8|uint16(v), 0x00FF)
	}
}

// write puts the bits of v in mask at the even address a. A byte is in both
// halves of v.
func (g *cps) write(a uint32, v, mask uint16) {
	put := func(p *uint16) { *p = *p&^mask | v&mask }
	low := mask&0xFF != 0
	switch {
	case a < 0x400000:
	case a >= 0xFF0000:
		put(&g.ram[a>>1&0x7FFF])
		if g.k.flags&cpsDead != 0 && a >= 0xFFFFF0 && a < 0xFFFFFC {
			put(&g.objReg[(a-0xFFFFF0)>>1])
		}
	case a >= 0x900000 && a < 0x930000:
		put(&g.video[(a-0x900000)>>1])
	case a >= 0x800100 && a < 0x800140, g.two && a >= 0x804100 && a < 0x804140:
		g.writeA(a>>1&0x1F, v, mask)
	case g.k.flags&cpsPang3 != 0 && a == 0x80017A:
		if low {
			g.eeprom.write(v&0x80 != 0, v&0x40 != 0, v&1 != 0)
		}
	case a >= 0x800140 && a < 0x800180, g.two && a >= 0x804140 && a < 0x804180,
		a >= 0x8001C0 && a < 0x800200 && g.k.flags&cpsHighB != 0:
		put(&g.b[a>>1&0x1F])
		if g.two && a>>1&0x1F>>1 == 4 {
			g.raster[a>>1&1] = int(g.b[a>>1&0x1F] & 0x1FF)
		}
	case g.two:
		g.write2(a, v, mask)
	case g.qs != nil && a >= 0xF18000 && a < 0xF1A000:
		if low {
			g.syncSound()
			g.shared[0][a>>1&0xFFF] = uint8(v)
		}
	case g.qs != nil && a >= 0xF1E000 && a < 0xF20000:
		if low {
			g.syncSound()
			g.shared[1][a>>1&0xFFF] = uint8(v)
		}
	case g.qs != nil && a == 0xF1C006:
		if low {
			g.eeprom.write(v&0x80 != 0, v&0x40 != 0, v&1 != 0)
		}
	case a >= 0x800180 && a < 0x800190 && g.qs == nil:
		if n := a >> 3 & 1; n == 0 || low {
			g.syncSound()
			g.latch[n] = uint8(v)
		}
	case (a == 0x800040 || a == 0x800048) && low:
		g.dialAt[a>>3&1] = g.dial[a>>3&1]
	}
}

// writeA writes a register of the CPS-A. The palette is copied when its
// address is written.
func (g *cps) writeA(r uint32, v, mask uint16) {
	g.a[r] = g.a[r]&^mask | v&mask
	if r == 5 {
		g.copyPalette()
	}
}

func (g *cps) write2(a uint32, v, mask uint16) {
	put := func(p *uint16) { *p = *p&^mask | v&mask }
	switch {
	case a < 0x40000C:
		put(&g.objReg[a>>1&7])
	case a >= 0x618000 && a < 0x61A000:
		if mask&0xFF != 0 {
			g.syncSound()
			g.shared[0][a>>1&0xFFF] = uint8(v)
		}
	case a >= 0x660000 && a < 0x664002:
		put(&g.extra[(a-0x660000)>>1])
	case a >= 0x700000 && a < 0x702000:
		put(&g.objram[g.objBank][a>>1&0xFFF])
	case a >= 0x708000 && a < 0x710000:
		put(&g.objram[g.objBank^1][a>>1&0xFFF])
	case a == 0x804040:
		if mask&0xFF00 != 0 {
			g.eeprom.write(v&0x4000 != 0, v&0x2000 != 0, v&0x1000 != 0)
		}
		if mask&0xFF != 0 {
			g.syncSound()
			if g.zReset = v&8 == 0; g.zReset {
				g.z.Reset()
				g.z.IRQ = false
			}
			g.paddleOn = v&2 != 0
		}
	case a == 0x8040E0:
		if mask&0xFF != 0 {
			g.objBank = int(v & 1)
		}
	}
}

// --- the sound board ---

// syncSound runs the Z80 and the sound chips up to the 68000's time.
func (g *cps) syncSound() {
	hz := int64(3579545)
	if g.qs != nil {
		hz = 8000000
	}
	g.zDebt += g.since * hz
	g.since = 0
	for g.zDebt > 0 {
		n := 16
		if !g.zReset {
			n = g.z.Step()
		}
		g.zDebt -= int64(n) * g.k.hz
		if g.qs != nil {
			g.stepQSound(n)
		} else {
			g.stepFM(n)
		}
	}
}

// stepFM runs the YM2151 and the M6295 for n of the Z80's clocks.
func (g *cps) stepFM(n int) {
	for g.okiClk += n * 1000000; g.okiClk >= g.oki.Clocks()*3579545; g.okiClk -= g.oki.Clocks() * 3579545 {
		g.oki.Step()
		g.okiOut = g.oki.Out
	}
	for g.zClk += n; g.zClk >= ym2151.Clocks; g.zClk -= ym2151.Clocks {
		g.ym.Step()
		// 35 percent of each side, on one speaker, and 30 of the speech
		s := int64((g.ym.Left+g.ym.Right)*35+g.okiOut*30) / 100
		// a sample is the mean over its time of the chip's 55.9 kHz
		const step, out = ym2151.Clocks * 32000, 3579545
		m := min(step, out-g.sumN)
		g.sumL += s * m
		if g.sumN += step; g.sumN >= out {
			g.sumN -= out
			v := uint16(int16(min(max(g.sumL/out, -32768), 32767)))
			g.audio = binary.LittleEndian.AppendUint16(g.audio, v)
			g.audio = binary.LittleEndian.AppendUint16(g.audio, v)
			g.sumL = s * g.sumN
		}
	}
	g.z.IRQ = g.ym.IRQ()
}

// stepQSound runs the QSound chip for n of the Z80's clocks, just run.
func (g *cps) stepQSound(n int) {
	if g.z.IRQ && !g.z.IFF1 && g.z.PC == 0x38 { // the interrupt was taken
		g.z.IRQ = false
	}
	if g.intClk += n; g.intClk >= 32000 { // 250 a second
		g.intClk -= 32000
		g.z.IRQ = !g.zReset
	}
	// the chip makes a sample every 332.8 clocks and 32 kHz is one every
	// 250: go straight from one to the next
	const step = 1664
	for g.zClk += 5 * n; g.zClk >= step; g.zClk -= step {
		g.wasL, g.wasR = g.qs.Left, g.qs.Right
		g.qs.Step()
	}
	for g.sumN += int64(n); g.sumN >= 250; g.sumN -= 250 {
		t := int32(g.zClk)
		mid := func(a, b int32) uint16 { return uint16(int16(a + (b-a)*t/step)) }
		g.audio = binary.LittleEndian.AppendUint16(g.audio, mid(g.wasL, g.qs.Left))
		g.audio = binary.LittleEndian.AppendUint16(g.audio, mid(g.wasR, g.qs.Right))
	}
}

func (g *cps) TakeAudio() []byte {
	a := g.audio
	g.audio = nil
	return a
}

// cpsSound is the Z80's side of the board. Its program is loaded without
// the gap the banks leave: bank n is at 8000 + 4000n.
type cpsSound cps

func (s *cpsSound) Read(a uint16) byte {
	if a < 0x8000 {
		return s.zrom[a]
	}
	if a < 0xC000 {
		if i := 0x8000 + s.zbank*0x4000 + int(a&0x3FFF); i < len(s.zrom) {
			return s.zrom[i]
		}
		return 0
	}
	if s.qs != nil {
		switch {
		case a < 0xD000:
			return s.shared[0][a&0xFFF]
		case a >= 0xF000:
			return s.shared[1][a&0xFFF]
		case a == 0xD007 && s.qs.Ready():
			return 0x80
		}
		return 0
	}
	switch {
	case a >= 0xD000 && a < 0xD800:
		return s.zram[a&0x7FF]
	case a == 0xF001:
		return s.ym.Read()
	case a == 0xF002:
		return s.oki.Read()
	case a == 0xF008:
		return s.latch[0]
	case a == 0xF00A:
		return s.latch[1]
	}
	return 0
}

func (s *cpsSound) Write(a uint16, v byte) {
	if s.qs != nil {
		switch {
		case a >= 0xC000 && a < 0xD000:
			s.shared[0][a&0xFFF] = v
		case a >= 0xF000:
			s.shared[1][a&0xFFF] = v
		case a >= 0xD000 && a < 0xD003:
			s.qs.Write(a&3, v)
		case a == 0xD003:
			if s.zbank = int(v & 15); 0x8000+s.zbank*0x4000 >= len(s.zrom) {
				s.zbank = 0
			}
		}
		return
	}
	switch {
	case a >= 0xD000 && a < 0xD800:
		s.zram[a&0x7FF] = v
	case a == 0xF000 || a == 0xF001:
		s.ym.Write(a, v)
	case a == 0xF002:
		s.oki.Write(v)
	case a == 0xF004:
		s.zbank = int(v & 1)
	case a == 0xF006:
		s.oki.HighPin = v&1 != 0
	}
}

func (s *cpsSound) In(uint16) byte   { return 0 }
func (s *cpsSound) Out(uint16, byte) {}

// --- what is kept with the power off ---

func (g *cps) NVRAM() ([]byte, bool) {
	if g.eeprom == nil {
		return nil, false
	}
	var b []byte
	for _, v := range g.eeprom.Mem {
		b = binary.BigEndian.AppendUint16(b, v)
	}
	d := g.eeprom.Dirty
	g.eeprom.Dirty = false
	return b, d
}

func (g *cps) SetNVRAM(b []byte) {
	if g.eeprom == nil || len(b) != 2*len(g.eeprom.Mem) {
		return
	}
	for i := range g.eeprom.Mem {
		g.eeprom.Mem[i] = binary.BigEndian.Uint16(b[2*i:])
	}
}
