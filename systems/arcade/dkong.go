package arcade

import (
	"leapemu/core/m6502"
	"leapemu/core/mcs48"
	"leapemu/core/z80"
	"leapemu/systems/nes"
)

// Nintendo's Donkey Kong board (1981) and its relatives: Radar Scope, whose
// boards were turned into the first Donkey Kongs, Donkey Kong Jr., Donkey
// Kong 3 and Mario Bros. A Z80 runs the game; a DMA chip copies the sprites
// once a frame. The tunes come from an 8035 through a converter, and each
// sound effect has a circuit of its own (dkongsound.go); Donkey Kong 3 has
// two of the NES's processors instead. Written from public descriptions of
// the boards and their schematics; the picture is in dkongvideo.go, the
// sets in dkongsets.go.

const (
	dkRadar = iota
	dkKong
	dkJr
	dkThree
	dkMario
)

const (
	dkLines  = 264
	dkSlices = 6   // each line is run in this many turns
	dkBlank  = 240 // the line the vertical blank starts on
	dkFirst  = 16  // the first line to see
	dkMCU    = 15  // clocks to a machine cycle of the 8035
)

// dkBoards is what differs between the boards in numbers.
var dkBoards = [5]struct {
	lines int // a second
	z80   int // clocks a second
	mcu   int // machine cycles a second
}{
	dkRadar: {16000, 3072000, 6000000 / dkMCU},
	dkKong:  {16000, 3072000, 6000000 / dkMCU},
	dkJr:    {16000, 3072000, 6000000 / dkMCU},
	dkThree: {16000, 4000000, nes.CPUHz},
	dkMario: {15625, 4000000, 11000000 / dkMCU},
}

// dkMarioStart stands in for the program inside Mario Bros.' sound
// processor, which has never been read out: all it need do is go to the
// ROM's (SEL MB1; JMP 800).
var dkMarioStart = []byte{0xF5, 0x04, 0x00}

// dkong is one board. What its ROMs make is apart, in rom.
type dkong struct {
	board int
	cpu   *z80.CPU
	mcu   *mcs48.MCS48 // none on Donkey Kong 3
	nes   [2]*dk2A03   // only there
	rom   *dkROM

	ram    [0x2000]byte // 6000-7FFF, where there is any
	credit int          // of the Z80's clocks, in 1/(lines*dkSlices)
	mcred  int

	nmiOn     bool
	upright   bool // as the monitor stands; the other way up for player 2 of a table
	gfxBank   byte
	palBank   byte
	sprBank   byte
	scroll    byte // Mario Bros.
	gridOn    bool // Radar Scope
	gridColor byte

	dma8257 dk8257
	dmaZ80  z80DMA

	in0, in1, in2, dsw0, dsw1 byte
	stick                     [2]dkFourWay
	coins                     byte // as they were, where only the drop counts
	swapCoins                 bool // the slots are wired the other way round

	tune  byte
	snd   byte // the latch at 7D00, 7F00 on Mario Bros.
	snd2  byte // Donkey Kong Jr.'s at 7C80
	snd3  byte // and at 7D80
	latch [3]byte
	dac   byte

	radar dkRadarSky
	fx    dkSound

	frame [224 * 256]uint16 // the picture as the tube draws it, in pens
	audio []byte
	pix   []byte
}

// dkFourWay is a stick that closes one switch at a time: of two directions
// held, the newer.
type dkFourWay struct{ Held, Way uint32 }

func (f *dkFourWay) push(p uint32) uint32 {
	p &= InUp | InDown | InLeft | InRight
	fresh := p &^ f.Held
	f.Held = p
	if fresh != 0 {
		f.Way = fresh & -fresh
	} else if p&f.Way == 0 {
		f.Way = p & -p
	}
	return f.Way
}

func newDkong(rs Regions, dips uint32, board int) *dkong {
	g := &dkong{board: board, rom: newDkROM(rs, board), dsw0: byte(dips), dsw1: byte(dips >> 8)}
	g.cpu = z80.New(g)
	g.cpu.IRQData = 0xFF
	switch board {
	case dkThree:
		for i := range g.nes {
			g.nes[i] = newDk2A03(g, i)
		}
	case dkMario:
		g.mcu = mcs48.New(128, (*dkMCUBus)(g))
	default:
		g.mcu = mcs48.New(64, (*dkMCUBus)(g))
	}
	g.dmaZ80.reset()
	g.radar.Noise = 1
	g.fx.reset()
	return g
}

func (g *dkong) FrameRate() float64 { return float64(dkBoards[g.board].lines) / dkLines }

// --- the memory map ---

func (g *dkong) Read(a uint16) byte {
	switch {
	case a < 0x6000 || a >= 0x8000:
		if int(a) < len(g.rom.prog) {
			return g.rom.prog[a]
		}
		return 0
	case a < 0x7800:
		return g.ram[a-0x6000]
	case a < 0x7810 && g.board < dkThree:
		return g.dma8257.read(byte(a))
	}
	switch a {
	case 0x7C00:
		return g.in0
	case 0x7C80:
		return g.in1
	case 0x7D00:
		if g.board == dkThree {
			return g.dsw0
		}
		v := g.in2
		if g.board < dkJr && g.mcu.P2&0x10 == 0 {
			v |= 0x40
		}
		return v
	case 0x7D80:
		if g.board == dkThree {
			return g.dsw1
		}
		return g.dsw0
	case 0x7F80:
		if g.board == dkMario {
			return g.dsw0
		}
	}
	return 0
}

func (g *dkong) Write(a uint16, v byte) {
	switch {
	case a < 0x6000 || a >= 0x8000:
		return
	case a < 0x7800:
		g.ram[a-0x6000] = v
		return
	}
	switch g.board {
	case dkThree:
		g.write3(a, v)
	case dkMario:
		g.writeMario(a, v)
	default:
		g.writeKong(a, v)
	}
}

// latchBit sets bit a (of 8) of an addressable latch from data line 0.
func latchBit(l *byte, a uint16, v byte) { *l = *l&^(1<<(a&7)) | v&1<<(a&7) }

func (g *dkong) writeKong(a uint16, v byte) {
	switch {
	case a < 0x7810:
		g.dma8257.write(byte(a), v)
	case a == 0x7C00:
		g.tune = v
	case a >= 0x7C80 && a < 0x7C88 && g.board == dkJr:
		latchBit(&g.snd2, a, v)
		g.gfxBank = g.snd2 & 1
	case a == 0x7C80:
		g.gridColor = ^v & 7
	case a >= 0x7D00 && a < 0x7D08:
		latchBit(&g.snd, a, v)
	case a >= 0x7D80 && a < 0x7D88:
		latchBit(&g.snd3, a, v)
		on := v&1 != 0
		switch a & 7 {
		case 0:
			g.mcu.SetINT(v != 0)
		case 1:
			g.gridOn = on
		case 5:
			if on {
				g.credit -= g.dma8257.run(g) * dkBoards[g.board].lines * dkSlices
			}
		default:
			g.control(a&7, on)
		}
	}
}

// control is the part of the last latch that all the boards share.
func (g *dkong) control(n uint16, on bool) {
	bit := byte(0)
	if on {
		bit = 1
	}
	switch n {
	case 2:
		g.upright = on
	case 3:
		g.sprBank = bit
	case 4:
		g.nmiOn = on
		if !on {
			g.cpu.NMI = false
		}
	case 6, 7:
		latchBit(&g.palBank, n-6, bit)
	}
}

func (g *dkong) write3(a uint16, v byte) {
	on := v&1 != 0
	switch {
	case a == 0x7C00, a == 0x7C80:
		g.latch[a>>7&1] = v
	case a == 0x7D00:
		g.latch[2] = v
	case a == 0x7D80:
		for _, n := range g.nes {
			n.hold(!on)
		}
	case a == 0x7E81:
		g.gfxBank = ^v & 1
	case a == 0x7E85:
		g.dmaReady(on)
	case a >= 0x7E82 && a < 0x7E88:
		g.control(a&7, on)
	}
}

func (g *dkong) writeMario(a uint16, v byte) {
	on := v&1 != 0
	switch {
	case a == 0x7C00:
		g.fx.pulse(0)
	case a == 0x7C80:
		g.fx.pulse(1)
	case a == 0x7D00:
		g.scroll = v
	case a == 0x7E00:
		g.tune = v
	case a == 0x7E80:
		g.gfxBank = v & 1
	case a == 0x7E81:
		g.sprBank = v & 1
	case a == 0x7E82:
		g.upright = on
	case a == 0x7E83:
		g.palBank = v & 1
	case a == 0x7E84:
		g.control(4, on)
	case a == 0x7E85:
		g.dmaReady(on)
	case a >= 0x7F00 && a < 0x7F08:
		latchBit(&g.snd, a, v)
		if a == 0x7F00 {
			g.mcu.SetINT(v != 0)
		}
	}
}

func (g *dkong) In(p uint16) byte {
	if g.board >= dkThree && p&0xFF == 0 {
		return g.dmaZ80.read()
	}
	return 0xFF
}

func (g *dkong) Out(p uint16, v byte) {
	if g.board >= dkThree && p&0xFF == 0 {
		g.dmaZ80.write(v)
		g.dmaRun()
	}
}

func (g *dkong) dmaReady(on bool) {
	g.dmaZ80.setReady(on)
	g.dmaRun()
}

// dmaRun lets the DMA chip have the bus; the Z80 waits.
func (g *dkong) dmaRun() {
	g.credit -= g.dmaZ80.run(g) * dkBoards[g.board].lines * dkSlices
}

// dk8257 is an Intel 8257 DMA controller, wired to copy: channel 0 reads
// memory, channel 1 writes what it read.
type dk8257 struct {
	Addr  [4]uint16
	Count [4]uint16
	Mode  byte
	High  bool // the next byte is a register's upper half
	Done  byte
}

func (d *dk8257) write(a, v byte) {
	if a&8 != 0 {
		if a&15 == 8 {
			d.Mode, d.High = v, false
		}
		return
	}
	r := &d.Addr[a>>1&3]
	if a&1 != 0 {
		r = &d.Count[a>>1&3]
	}
	if d.High {
		*r = *r&0xFF | uint16(v)<<8
	} else {
		*r = *r&0xFF00 | uint16(v)
	}
	d.High = !d.High
}

func (d *dk8257) read(a byte) byte {
	if a&15 == 8 {
		v := d.Done
		d.Done = 0
		return v
	}
	if a&8 != 0 {
		return 0
	}
	r := d.Addr[a>>1&3]
	if a&1 != 0 {
		r = d.Count[a>>1&3]
	}
	if d.High = !d.High; d.High {
		return byte(r)
	}
	return byte(r >> 8)
}

// run copies the block and returns the clocks it took: four for each side
// of each byte.
func (d *dk8257) run(g *dkong) int {
	if d.Mode&3 != 3 {
		return 0
	}
	n := int(d.Count[1]&0x3FFF) + 1
	for i := 0; i < n; i++ {
		g.Write(d.Addr[1]+uint16(i), g.Read(d.Addr[0]+uint16(i)))
	}
	d.Addr[0] += uint16(n)
	d.Addr[1] += uint16(n)
	d.Done |= 3
	return n * 8
}

// --- the sound processors ---

// dkMCUBus is the 8035's view of the board.
type dkMCUBus dkong

func (b *dkMCUBus) Fetch(a uint16) byte {
	if b.board == dkMario && a < 0x800 && b.mcu != nil && b.mcu.P2&0x20 != 0 {
		// its own program, till it opens the ROM's lower half
		if int(a) < len(dkMarioStart) {
			return dkMarioStart[a]
		}
		return 0
	}
	return b.rom.sound[int(a)&(len(b.rom.sound)-1)]
}

func (b *dkMCUBus) In(port int) byte {
	bit := func(l byte, from, to uint) byte { return ^l >> from & 1 << to }
	switch {
	case b.board == dkMario && port == 1:
		return b.snd >> 3 & 15
	case b.board == dkMario:
		return 0xEF
	case port == 1:
		return 0xFF
	case b.board == dkJr:
		return 0x8F | bit(b.snd2, 1, 6) | bit(b.snd, 3, 5) | bit(b.snd, 6, 4)
	}
	return 0xDF | bit(b.snd, 3, 5)
}

func (b *dkMCUBus) Out(port int, v byte) {
	if port == 1 && b.board != dkMario {
		b.dac = v
	}
}

func (b *dkMCUBus) ReadX(a byte) byte {
	p2 := b.mcu.P2
	switch {
	case b.board == dkJr:
		return b.tune & 0x1F
	case b.board == dkMario:
		if p2&0x80 != 0 {
			return b.tune
		}
		return b.rom.sound[int(p2&15)<<8|int(a)]
	case p2&0x40 != 0:
		return ^b.tune & 15
	}
	if i := int(p2&7)<<8 | int(a); i < len(b.rom.voice) {
		return b.rom.voice[i]
	}
	return 0
}

func (b *dkMCUBus) WriteX(a, v byte) {
	if b.board == dkMario {
		b.dac = v
	}
}

func (b *dkMCUBus) T(n int) bool {
	if b.board == dkMario {
		return b.snd>>(1+n)&1 != 0
	}
	return b.snd>>(5-n)&1 == 0
}

// dk2A03 is one of Donkey Kong 3's sound processors: the NES's chip, with
// the main program's bytes where the NES has its controllers.
type dk2A03 struct {
	CPU  *m6502.CPU
	APU  nes.APU
	RAM  [0x800]byte
	Held bool // in reset
	ran  uint64
	g    *dkong
	n    int
}

func newDk2A03(g *dkong, n int) *dk2A03 {
	s := &dk2A03{g: g, n: n, Held: true}
	s.CPU = m6502.New(s)
	s.CPU.NoDecimal = true
	s.APU.Reset()
	return s
}

// hold is the RESET pin.
func (s *dk2A03) hold(on bool) {
	if s.Held && !on {
		s.APU.Reset()
		s.CPU.Reset()
	}
	s.Held = on
}

func (s *dk2A03) Read(a uint16) byte {
	switch {
	case a < 0x2000:
		return s.RAM[a&0x7FF]
	case a == 0x4015:
		return s.APU.Status()
	case a == 0x4016:
		return s.g.latch[2*s.n]
	case a == 0x4017 && s.n == 0:
		return s.g.latch[1]
	case a >= 0x8000:
		return s.g.rom.nes[s.n][a&0x1FFF]
	}
	return 0
}

func (s *dk2A03) Write(a uint16, v byte) {
	switch {
	case a < 0x2000:
		s.RAM[a&0x7FF] = v
	case a >= 0x4000 && a < 0x4018 && a != 0x4014 && a != 0x4016:
		s.APU.Write(a, v)
	}
}

func (s *dk2A03) ReadSample(a uint16) byte {
	s.CPU.Cycles += 4
	return s.Read(a)
}

func (s *dk2A03) run(n int) {
	if !s.Held {
		s.CPU.IRQLine = s.APU.FrameIRQ || s.APU.DMC.IRQ
		if s.CPU.Cycles < s.ran+uint64(n) {
			s.CPU.Run(int(s.ran + uint64(n) - s.CPU.Cycles))
		}
		s.ran += uint64(n)
	}
	for i := 0; i < n; i++ {
		s.APU.Step(s)
	}
}

// --- running ---

// controls sets the switches, which read 1 when closed.
func (g *dkong) controls(in Input) {
	stick := func(i int, p uint32) byte {
		way := p
		switch g.board {
		case dkRadar, dkMario: // only left and right
			way &= InLeft | InRight
		default:
			way = g.stick[i].push(p)
		}
		b := byte(0)
		for n, w := range [4]uint32{InRight, InLeft, InUp, InDown} {
			if way&w != 0 {
				b |= 1 << n
			}
		}
		if p&InB1 != 0 {
			b |= 0x10
		}
		return b
	}
	bit := func(on bool, n uint) byte {
		if on {
			return 1 << n
		}
		return 0
	}
	g.in0, g.in1 = stick(0, in.P1), stick(1, in.P2)
	s1, s2 := in.P1&InStart != 0, in.P2&InStart != 0
	coin1, coin2 := in.Coin1 || in.Svc, in.Coin2
	if g.board < dkThree {
		g.in2 = bit(s1, 2) | bit(s2, 3) | bit(coin1 || coin2, 7)
		if g.board == dkJr {
			g.in2 |= 0x40
		}
		return
	}
	g.in0 |= bit(s1, 5) | bit(s2, 6) | bit(in.Test, 7)
	if g.swapCoins {
		coin1, coin2 = coin2, coin1
	}
	coins := bit(coin1, 5) | bit(coin2, 6)
	if g.board == dkThree { // the drop closes the switch for a frame
		coins, g.coins = coins&^g.coins, coins
	}
	g.in1 |= coins
}

// RunFrame runs from one vertical blank to the next.
func (g *dkong) RunFrame(in Input) {
	g.controls(in)
	if g.nmiOn {
		g.cpu.NMI = true
	}
	for _, n := range g.nes {
		if n != nil && !n.Held {
			n.CPU.NMIPending = true
		}
	}
	b := &dkBoards[g.board]
	unit := b.lines * dkSlices
	for i := 0; i < dkLines; i++ {
		line := (dkBlank + i) % dkLines
		if g.board == dkRadar {
			g.radarLine(line)
		}
		for s := 0; s < dkSlices; s++ {
			g.credit += b.z80
			for g.credit > 0 {
				g.credit -= g.cpu.Step() * unit
			}
			g.mcred += b.mcu
			if g.board == dkThree {
				n := g.mcred / unit
				g.mcred -= n * unit
				for _, c := range g.nes {
					c.run(n)
				}
				continue
			}
			for g.mcred > 0 {
				g.mcred -= g.mcu.Step() * unit
			}
			g.sample()
		}
		if line >= dkFirst && line < dkBlank {
			g.drawLine(line)
		}
	}
	if g.board == dkThree {
		g.mixNES()
	}
}

func (g *dkong) TakeAudio() []byte {
	a := g.audio
	g.audio = nil
	return a
}
