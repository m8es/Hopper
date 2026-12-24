package arcade

import (
	"encoding/binary"
	"time"

	"leapemu/core/m68k"
	"leapemu/core/ym2610"
	"leapemu/core/z80"
)

// SNK's Neo Geo as arcades had it, the MVS (1990): a 68000 at 12 MHz, a Z80
// at 4 MHz with a YM2610 for the sound, and a picture of sprites and one
// text layer, no scrolling backgrounds. The board has its own BIOS and
// character set (neogeo.zip); a game is a cartridge of program, text,
// sprite and sound ROMs. Written from the public descriptions of the
// hardware.
//
// 68000 map: 000000 cartridge program (its first 128 bytes the BIOS's until
// 3A0013 is written), 100000 RAM (64 KB), 200000 the banked rest of the
// program, 300000-39FFFF inputs, sound and outputs, 3A0000 switches,
// 3C0000 video, 400000 palette, C00000 BIOS, D00000 battery-backed RAM.

const (
	ngLines  = 264
	ngLineCk = 768 // 68000 clocks a line
	ngClock  = 12000000
	ngW, ngH = 320, 224
	ngTop    = 16  // the first line of the picture
	ngVBlank = 240 // the first line after it

	ngWatchdog = 1545144 // clocks without a kick before the board resets (0.129 s)
)

// ngBIOS is the board's own chips. Any of the BIOS versions will do.
var ngBIOS = []ROM{
	{"sp-s2.sp1|sp-s.sp1|sp-u2.sp1|usa_2slt.bin|sp1-u2|sp-e.sp1|sp1-u4.bin|asia-s3.rom|sp-s3.sp1|sp-j2.sp1|sp-j3.sp1|sp1-j3.bin|vs-bios.rom|sp1.jipan.1024",
		0x20000, "mainbios", 0, 2, 2, true},
	{"sm1.sm1", 0x20000, "audiobios", 0, 0, 0, false},
	{"sfix.sfix", 0x20000, "fixedbios", 0, 0, 0, false},
	{"000-lo.lo", 0x20000, "zoomy", 0, 0, 0, false},
}

// ngRegister adds a game that comes in the cartridge c.
func ngRegister(s *Set, c ngCart) {
	s.Board, s.Dips = "Neo Geo", 0xFF
	s.BIOS, s.BIOSROMs = "neogeo", ngBIOS
	s.New = func(rs Regions, dips uint32) (Game, error) { return newNeoGeo(rs, dips, c) }
	register(s)
}

type neogeo struct {
	cpu  *m68k.CPU
	z    *z80.CPU
	ym   *ym2610.Chip
	cart *ngCart

	prog, bios   []byte
	m1, sm1      []byte // the Z80's programs: the cartridge's and the board's
	sprites      []byte
	fix, sfix    []byte
	shrink       []byte // which lines of a sprite to leave out, by height
	spriteMask   uint32
	ram          [0x10000]byte
	sram         [0x10000]byte
	sramOld      [0x10000]byte
	zram         [0x800]byte
	pal          [2][0x1000]uint16
	pens         [2][0x1000]uint32 // the same as RGBA
	vram         [0x8800]uint16
	vaddr, vstep uint16
	vbuf         uint16

	clk, zclk int64 // 68000 and Z80 clocks since power on
	line      int
	lineEnd   int64
	kicked    int64 // when the watchdog was last kicked

	bank   int     // where 200000 is in prog
	zbank  [4]byte // the Z80's windows F000, E000, C000 and 8000
	latch  [8]bool // the switches at 3A0000
	rtc    upd4990a
	inputs [3]uint16 // 300000, 340000 and 380000, as last read by RunFrame
	coins  uint8

	// interrupts: vertical blank, the raster timer and power on
	irqV, irqT, irqP bool
	timer            uint32
	timerAt          int64 // when it fires, or 0
	timerCtl         uint16

	cmd, reply    uint8 // the bytes between the processors
	cmdNew, nmiOn bool
	nmiWas        bool
	ymClk         int

	anim, animCount uint8
	animSpeed       uint8
	animOff         bool
	list            [97]uint16 // the sprites on the line, and how many
	listed          int

	audio     []byte
	sumL      int32
	sumR      int32
	sumPhase  int
	unmapping bool

	pix  [ngW * ngH]uint32
	dips uint8
}

func newNeoGeo(rs Regions, dips uint32, c ngCart) (Game, error) {
	g := &neogeo{dips: uint8(dips), cart: &c}
	c.prepare(rs)
	g.prog, g.bios = rs["maincpu"], rs["mainbios"]
	g.m1, g.sm1 = rs["audiocpu"], rs["audiobios"]
	g.sprites, g.fix, g.sfix, g.shrink = rs["sprites"], rs["fixed"], rs["fixedbios"], rs["zoomy"]
	for g.spriteMask = 0x7F; int(g.spriteMask) < len(g.sprites)-1; {
		g.spriteMask = g.spriteMask<<1 | 1
	}
	b := rs["adpcmb"]
	if b == nil { // most cartridges have one set of samples for both kinds
		b = rs["adpcma"]
	}
	g.ym = ym2610.New(rs["adpcma"], b)
	g.z = z80.New((*ngSound)(g))
	g.cpu = m68k.New(g)
	g.cpu.Ack = func(int) int { return -1 }
	g.rtc.set(time.Now())
	g.zbank = [4]byte{0x1E, 0x0E, 0x06, 0x02}
	g.irqP = true
	g.line, g.lineEnd = ngVBlank-1, 0
	for i := range g.pens[0] {
		g.pens[0][i], g.pens[1][i] = ngColor(0), ngColor(0)
	}
	g.reset()
	return g, nil
}

func (g *neogeo) reset() {
	g.latch = [8]bool{}
	g.nmiOn, g.nmiWas, g.cmdNew = false, false, false
	g.kicked = g.clk
	if g.bank = 0; len(g.prog) > 0x100000 {
		g.bank = 0x100000
	}
	g.cart.reset()
	g.cpu.Reset()
	g.z.Reset()
	g.z.IRQData = 0xFF
	g.ym.Reset()
	g.irq()
}

func (g *neogeo) FrameRate() float64 { return float64(ngClock) / (ngLines * ngLineCk) }

func (g *neogeo) irq() {
	l := 0
	switch {
	case g.irqP:
		l = 3
	case g.irqT:
		l = 2
	case g.irqV:
		l = 1
	}
	g.cpu.IPL = l
}

// RunFrame runs from the start of one vertical blank to the next, so that
// the picture is whole.
func (g *neogeo) RunFrame(in Input) {
	pad := func(p uint32) uint16 { return uint16(p&(InUp|InDown|InLeft|InRight|InB1|InB2|InB3|InB4))<<8 ^ 0xFF00 }
	low := func(on bool, bit uint16) uint16 {
		if on {
			return bit
		}
		return 0
	}
	g.inputs[0] = pad(in.P1) | uint16(g.dips)
	g.inputs[1] = pad(in.P2) | 0xFF
	g.inputs[2] = 0xFFFF &^ low(in.P1&InStart != 0, 0x100) &^ low(in.P2&InStart != 0, 0x400)
	g.coins = uint8(0x3F&^low(in.Coin1, 1)&^low(in.Coin2, 2)&^low(in.Svc, 4) | low(in.Test, 0x80))

	for range ngLines {
		g.runLine()
	}
	g.syncSound()
}

func (g *neogeo) runLine() {
	if g.line++; g.line == ngLines {
		g.line = 0
	}
	reload := int64(0)
	switch g.line {
	case ngVBlank:
		g.irqV = true
		g.irq()
		reload = g.lineEnd + 573
	case 256:
		if g.animCount == 0 {
			g.animCount = g.animSpeed
			g.anim++
		} else {
			g.animCount--
		}
	}
	g.findSprites(g.line)
	g.lineEnd += ngLineCk
	for g.clk < g.lineEnd {
		g.clk += int64(g.cpu.Step())
		if g.timerAt != 0 && g.clk >= g.timerAt {
			if g.timerCtl&0x10 != 0 {
				g.irqT = true
				g.irq()
			}
			if at := g.timerAt; g.timerCtl&0x80 != 0 {
				g.startTimer(at)
			} else {
				g.timerAt = 0
			}
		}
		if reload != 0 && g.clk >= reload {
			if g.timerCtl&0x40 != 0 {
				g.startTimer(reload)
			}
			reload = 0
		}
		if g.clk/3-g.zclk > 24 {
			g.syncSound()
		}
	}
	if g.clk-g.kicked > ngWatchdog {
		g.reset()
	}
	if g.line >= ngTop && g.line < ngVBlank {
		g.drawLine(g.line)
	}
}

// startTimer has the raster timer fire after its count of pixels.
func (g *neogeo) startTimer(from int64) { g.timerAt = from + 2*(int64(g.timer)+1) }

// --- the 68000's bus ---

func (g *neogeo) Read16(a uint32) uint16 {
	switch {
	case a < 0x100000:
		if a < 0x80 && !g.latch[1] {
			return binary.BigEndian.Uint16(g.bios[a:])
		}
		if g.cart.overlay != 0 && a>>2 == 0x100>>2 {
			return uint16(g.cart.overlay >> (16 * (^a >> 1 & 1)))
		}
		if int(a) < len(g.prog) {
			return binary.BigEndian.Uint16(g.prog[a:])
		}
		return 0xFFFF
	case a < 0x200000:
		return binary.BigEndian.Uint16(g.ram[a&0xFFFF:])
	case a < 0x300000:
		if v, ok := g.cart.read(g, a); ok {
			return v
		}
		if o := g.bank + int(a&0xFFFFF); o+1 < len(g.prog) {
			return binary.BigEndian.Uint16(g.prog[o:])
		}
		return 0xFFFF
	case a < 0x320000:
		if a&0x80 != 0 {
			// one slot; and the test button
			return 0xFF80 &^ uint16(g.coins&0x80)
		}
		return g.inputs[0]
	case a < 0x340000:
		g.syncSound()
		return uint16(g.reply)<<8 | uint16(g.coins&0x3F) | uint16(g.rtc.out(g.clk))<<6
	case a < 0x360000:
		return g.inputs[1]
	case a >= 0x380000 && a < 0x3A0000:
		return g.inputs[2]
	case a >= 0x3C0000 && a < 0x3E0000:
		switch a >> 1 & 3 {
		case 0, 1:
			return g.vbuf
		case 2:
			return g.vstep
		}
		n := g.line + 0x100
		if n >= 0x200 {
			n -= ngLines
		}
		return uint16(n)<<7 | uint16(g.anim&7)
	case a >= 0x400000 && a < 0x800000:
		return g.pal[g.palBank()][a>>1&0xFFF]
	case a >= 0xC00000 && a < 0xD00000:
		return binary.BigEndian.Uint16(g.bios[int(a&0xFFFFF)%len(g.bios):])
	case a >= 0xD00000 && a < 0xE00000:
		return binary.BigEndian.Uint16(g.sram[a&0xFFFF:])
	case a >= 0x800000 && a < 0xC00000: // no memory card
		return 0xFFFF
	}
	// nothing there: the bus keeps the next instruction, already fetched
	if g.unmapping {
		return 0xFFFF
	}
	g.unmapping = true
	v := g.Read16(g.cpu.PC & 0xFFFFFE)
	g.unmapping = false
	return v
}

func (g *neogeo) Read8(a uint32) uint8 {
	if a&0xF00000 == 0x100000 {
		return g.ram[a&0xFFFF]
	}
	v := g.Read16(a &^ 1)
	if a&1 == 0 {
		return uint8(v >> 8)
	}
	return uint8(v)
}

func (g *neogeo) Write16(a uint32, v uint16) { g.write(a, v, 0xFFFF) }

func (g *neogeo) Write8(a uint32, v uint8) {
	if a&1 == 0 {
		g.write(a, uint16(v)<<8|uint16(v), 0xFF00)
	} else {
		g.write(a&^1, uint16(v)<<8|uint16(v), 0x00FF)
	}
}

// write puts the bits of v in mask at the even address a. A byte is in
// both halves of v.
func (g *neogeo) write(a uint32, v, mask uint16) {
	store := func(m []byte) {
		if mask&0xFF00 != 0 {
			m[0] = uint8(v >> 8)
		}
		if mask&0xFF != 0 {
			m[1] = uint8(v)
		}
	}
	odd := mask&0xFF != 0
	switch {
	case a < 0x100000:
	case a < 0x200000:
		store(g.ram[a&0xFFFF:])
	case a < 0x300000:
		if g.cart.write(g, a, v, mask) || a < 0x2FFFF0 {
			return
		}
		b := (int(v&7) + 1) << 20
		if len(g.prog) <= 0x100000 {
			return
		}
		if b >= len(g.prog) {
			b = 0x100000
		}
		g.bank = b
	case a < 0x320000:
		if odd {
			g.kicked = g.clk
		}
	case a < 0x340000:
		if mask&0xFF00 != 0 {
			g.syncSound()
			g.cmd, g.cmdNew = uint8(v>>8), true
			g.nmi()
		}
	case a >= 0x380000 && a < 0x3A0000:
		if odd && a>>1&0x38 == 0x28 { // the rest are lamps and coin counters
			g.rtc.write(uint8(v), g.clk)
		}
	case a >= 0x3A0000 && a < 0x3C0000:
		if odd {
			g.setLatch(a>>1&7, a&0x10 != 0)
		}
	case a >= 0x3C0000 && a < 0x3E0000:
		if mask != 0xFF {
			g.writeVideo(a>>1&7, v)
		}
	case a >= 0x400000 && a < 0x800000:
		b, i := g.palBank(), a>>1&0xFFF
		g.pal[b][i] = g.pal[b][i]&^mask | v&mask
		g.pens[b][i] = ngColor(g.pal[b][i])
	case a >= 0xD00000 && a < 0xE00000:
		if g.latch[6] {
			store(g.sram[a&0xFFFF:])
		}
	}
}

// setLatch turns one of the board's switches: 0 the dark picture, 1 the
// cartridge's vectors in place of the BIOS's, 5 its text and sound program
// in place of the board's, 6 writing to the battery-backed RAM, 7 the
// palette in use.
func (g *neogeo) setLatch(n uint32, on bool) {
	if n == 5 && g.latch[5] != on {
		g.syncSound()
	}
	g.latch[n] = on
}

func (g *neogeo) palBank() int {
	if g.latch[7] {
		return 1
	}
	return 0
}

// --- the sound board ---

// syncSound runs the Z80 and the sound chip up to the 68000's time.
func (g *neogeo) syncSound() {
	for to := g.clk / 3; g.zclk < to; {
		g.z.IRQ = g.ym.IRQ()
		n := g.z.Step()
		g.zclk += int64(n)
		for g.ymClk += 2 * n; g.ymClk >= ym2610.Clocks; g.ymClk -= ym2610.Clocks {
			g.ym.Step()
			g.mix(g.ym.Left, g.ym.Right)
		}
	}
}

// mix turns the chip's 55.6 kHz into 32 kHz: each sample is the mean of
// the chip's over its time.
func (g *neogeo) mix(l, r int32) {
	// a chip sample is 144 units long and one at 32 kHz 250
	n := int32(min(ym2610.Clocks, 250-g.sumPhase))
	g.sumL += l * n
	g.sumR += r * n
	if g.sumPhase += ym2610.Clocks; g.sumPhase >= 250 {
		g.sumPhase -= 250
		clip := func(v int32) uint16 { return uint16(int16(min(max(v/250, -32768), 32767))) }
		g.audio = binary.LittleEndian.AppendUint16(g.audio, clip(g.sumL))
		g.audio = binary.LittleEndian.AppendUint16(g.audio, clip(g.sumR))
		g.sumL, g.sumR = l*int32(g.sumPhase), r*int32(g.sumPhase)
	}
}

func (g *neogeo) TakeAudio() []byte {
	a := g.audio
	g.audio = nil
	return a
}

// nmi tells the Z80 of a new command, if it listens.
func (g *neogeo) nmi() {
	on := g.cmdNew && g.nmiOn
	if on && !g.nmiWas {
		g.z.NMI = true
	}
	g.nmiWas = on
}

// ngSound is the Z80's side of the board.
type ngSound neogeo

func (s *ngSound) Read(a uint16) byte {
	if a >= 0xF800 {
		return s.zram[a&0x7FF]
	}
	if a < 0x8000 {
		if !s.latch[5] {
			return s.sm1[a]
		}
		return s.m1[int(a)&(len(s.m1)-1)]
	}
	var w uint // the window: 2, 4, 8 or 16 KB
	switch {
	case a >= 0xF000:
	case a >= 0xE000:
		w = 1
	case a >= 0xC000:
		w = 2
	default:
		w = 3
	}
	size := 0x800 << w
	return s.m1[(int(s.zbank[w])*size&0x3FFFF|int(a)&(size-1))&(len(s.m1)-1)]
}

func (s *ngSound) Write(a uint16, v byte) {
	if a >= 0xF800 {
		s.zram[a&0x7FF] = v
	}
}

func (s *ngSound) In(p uint16) byte {
	g := (*neogeo)(s)
	switch p & 0x0C {
	case 0:
		if p&0xFF == 0 {
			g.cmdNew = false
			g.nmi()
			return g.cmd
		}
	case 4:
		return g.ym.Read(uint32(p & 3))
	case 8:
		g.zbank[p&3] = byte(p >> 8)
	}
	return 0
}

func (s *ngSound) Out(p uint16, v byte) {
	g := (*neogeo)(s)
	switch p & 0x0C {
	case 0:
		g.cmdNew = false
		g.nmi()
	case 4:
		g.ym.Write(uint32(p&3), v)
	case 8:
		g.nmiOn = p&0x10 == 0
		g.nmi()
	case 12:
		g.reply = v
	}
}

// --- what is kept with the power off ---

func (g *neogeo) NVRAM() ([]byte, bool) {
	dirty := g.sram != g.sramOld
	g.sramOld = g.sram
	return append([]byte(nil), g.sram[:]...), dirty
}

func (g *neogeo) SetNVRAM(b []byte) {
	if len(b) == len(g.sram) {
		copy(g.sram[:], b)
		g.sramOld = g.sram
	}
}

func (g *neogeo) Screen(dst []byte) ([]byte, int, int) {
	if n := ngW * ngH * 4; cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:ngW*ngH*4]
	for i, p := range g.pix {
		binary.LittleEndian.PutUint32(dst[4*i:], p)
	}
	return dst, ngW, ngH
}
