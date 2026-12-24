package arcade

import (
	"encoding/binary"

	"leapemu/core/mb88"
	"leapemu/core/z80"
	"leapemu/core/z8002"
)

// Namco's Pole Position board (1982), which Pole Position II runs on too. A
// Z80 looks after the controls, the sound and the coins, and two Z8002s
// work out the race; all three are at 3.072 MHz and share the video memory,
// of which the Z80 sees the low bytes. Four of Namco's four-bit chips hang
// on a 06XX as on the Galaga board: the 51XX reads the buttons and counts
// the coins, the 53XX the wheel and DIP switches, the 52XX speaks and the
// 54XX makes the explosions. Written from public descriptions of the
// board; the picture is in poleposvideo.go, the sound in polepossound.go,
// the sets in polepossets.go.

const (
	ppClock = 3072000
	ppLine  = 384 / 2
	ppLines = 264
	ppBlank = 240 // the line the vertical blank starts on
	ppSlice = 16  // clocks each chip runs before the next gets its turn
	ppADC   = 74 * 8

	ppTurn = 4  // the wheel's steps in a frame at its fastest
	ppRamp = 20 // the frames a key takes to get there
)

// ppWiring is the chip on each of the 06XX's selects.
var ppWiring = [4]int{gal51, gal53, gal52, gal54}

// Bits of the latch at A000.
const (
	ppIRQ    = 1 << iota // the Z80's interrupts
	ppCustom             // the custom chips out of reset
	ppSound
	ppGas // the ADC reads the gas pedal, not the brake
	ppSub1
	ppSub2
	ppStart // holds the start line down
	ppAlpha // the text has its high bits: a Z8002 is working
)

// ppBus is the Z80's view of the board.
type ppBus struct{ g *polepos }

// ppSubBus is a Z8002's.
type ppSubBus struct {
	g   *polepos
	n   int
	rom []byte
}

// ppMCUBus is one four-bit chip's pins.
type ppMCUBus struct {
	g *polepos
	n int
}

// polepos is one board. What its ROMs make is apart, in rom.
type polepos struct {
	two  bool // Pole Position II, with a multiplier chip
	cpu  *z80.CPU
	sub  [2]*z8002.CPU
	mcu  [galChips]*mb88.MB88 // only those in ppWiring
	rom  *ppROM
	prog []byte

	nv      [0x800]byte // kept with the power off
	nvWas   [0x800]byte
	work    [0x400]byte    // the Z80's own, with the sound registers on top
	video   [0x1800]uint16 // shared
	hscroll uint16
	vscroll uint16
	latch   byte
	nvi     [2]bool // each Z8002's interrupt is on

	io    gal06
	clock uint64
	debt  [3]int
	mdebt [galChips]int
	dog   int
	rw    bool
	cmd   [galChips]byte
	out   [galChips]byte
	saddr uint16
	line  int

	adc     byte
	adcDone bool
	adcAt   uint64 // the clock a conversion ends at, or 0

	signed   byte // the multiplier's operand and result
	product  uint16
	switches [2]byte // the 51XX's buttons
	dips     uint32

	gas, brake byte
	low        bool // the gear lever
	shifting   bool
	wheel      int // how far the wheel has turned past its last step, in 256ths
	held       int // the frames a key has turned it, to the right
	turned     int // steps the 53XX has yet to be told of
	turnRight  bool

	snd   ppSoundState
	audio []byte
	pix   []byte
}

// ppSet registers a set of the board.
func ppSet(s *Set, two bool, roms []ROM) {
	s.ROMs = roms
	for _, c := range [4]string{"mcu51", "mcu52", "mcu53", "mcu54"} {
		s.BIOSROMs = append(s.BIOSROMs, ROM{Name: c[3:] + "xx.bin", Size: 0x400, Region: c})
	}
	s.Board = "Pole Position"
	s.New = func(rs Regions, dips uint32) (Game, error) { return newPolepos(rs, dips, two), nil }
	register(s)
}

func newPolepos(rs Regions, dips uint32, two bool) *polepos {
	g := &polepos{two: two, dips: dips, rom: newPPROM(rs), prog: rs["maincpu"], low: true}
	g.cpu = z80.New(&ppBus{g})
	g.cpu.IRQData = 0xFF
	for i, r := range [2]string{"sub", "sub2"} {
		g.sub[i] = z8002.New(&ppSubBus{g, i, rs[r]})
	}
	for _, c := range ppWiring {
		g.mcu[c] = mb88.New(rs[galChipROM[c]], &ppMCUBus{g, c})
	}
	for i := range g.nv {
		g.nv[i] = 0xFF
	}
	g.nvWas = g.nv
	g.reset()
	return g
}

// reset is power-on, and what the watchdog does. Memory stays.
func (g *polepos) reset() {
	g.cpu.Reset()
	g.cpu.IRQ, g.cpu.NMI = false, false
	for i, c := range g.sub {
		c.Reset()
		c.NVI, g.nvi[i] = false, false
	}
	for _, c := range ppWiring {
		g.mcu[c].Reset()
	}
	g.latch, g.dog = 0, 0
	g.io = gal06{}
	g.adcAt, g.adcDone = 0, false
	g.snd.engine = [2]byte{}
}

func (g *polepos) FrameRate() float64 { return float64(ppClock) / (ppLine * ppLines) }

// NVRAM is the Z80's battery-backed memory: high scores and bookkeeping.
func (g *polepos) NVRAM() ([]byte, bool) {
	changed := g.nv != g.nvWas
	g.nvWas = g.nv
	return g.nv[:], changed
}

func (g *polepos) SetNVRAM(b []byte) {
	if len(b) == len(g.nv) {
		copy(g.nv[:], b)
		g.nvWas = g.nv
	}
}

// --- the Z80's memory map ---

func (b *ppBus) Read(a uint16) byte {
	g := b.g
	switch {
	case a < 0x3000:
		return g.prog[a]
	case a < 0x4000:
		return g.nv[a&0x7FF]
	case a < 0x5800:
		return byte(g.video[a-0x4000])
	case a >= 0x8000 && a < 0x9000:
		return g.work[a&0x3FF]
	case a >= 0x9000 && a < 0xA000:
		if a&0x100 == 0 {
			return g.ioRead()
		}
		return g.io.control
	case a >= 0xA000 && a < 0xB000 && a&0x300 == 0:
		v := byte(0xFF)
		if g.line >= 128 {
			v &^= 2
		}
		if g.adcDone {
			v &^= 8
		}
		return v
	}
	return 0xFF
}

func (b *ppBus) Write(a uint16, v byte) {
	g := b.g
	switch {
	case a < 0x3000:
	case a < 0x4000:
		g.nv[a&0x7FF] = v
	case a < 0x5800:
		p := &g.video[a-0x4000]
		*p = *p&0xFF00 | uint16(v)
	case a >= 0x8000 && a < 0x9000:
		g.work[a&0x3FF] = v
	case a >= 0x9000 && a < 0xA000:
		if a&0x100 == 0 {
			g.ioWrite(v)
		} else {
			g.ioControl(v)
		}
	case a >= 0xA000 && a < 0xB000:
		switch a >> 8 & 3 {
		case 0:
			g.setLatch(1<<(a&7), v&1 != 0)
		case 1:
			g.dog = 0
		default:
			if g.latch&ppSound != 0 {
				g.snd.engine[a>>8&1] = v
			}
		}
	}
}

func (b *ppBus) In(p uint16) byte {
	if p&0xFF == 0 {
		b.g.adcDone = false
		return b.g.adc
	}
	return 0xFF
}

func (b *ppBus) Out(p uint16, _ byte) {
	if p&0xFF == 0 {
		b.g.adcDone = false
		if b.g.adcAt == 0 {
			b.g.adcAt = b.g.clock + ppADC
		}
	}
}

func (g *polepos) setLatch(bit byte, on bool) {
	was := g.latch
	g.latch &^= bit
	if on {
		g.latch |= bit
	}
	rise := g.latch&^was != 0
	switch bit {
	case ppIRQ:
		if !on {
			g.cpu.IRQ = false
		}
	case ppCustom:
		if !on {
			for _, c := range ppWiring {
				g.mcu[c].Reset()
			}
		}
	case ppSound:
		if !on {
			g.snd.engine = [2]byte{}
		}
	case ppSub1, ppSub2:
		n := 0
		if bit == ppSub2 {
			n = 1
		}
		if rise {
			g.sub[n].Reset()
		}
	}
}

// --- the Z8002s' ---

func (b *ppSubBus) ReadW(a uint16) uint16 {
	g := b.g
	switch {
	case g.two && b.n == 0 && a >= 0x4000 && a < 0x6000:
		return g.multiply(a >> 1)
	case a < 0x8000:
		if int(a)+1 < len(b.rom) {
			return uint16(b.rom[a])<<8 | uint16(b.rom[a+1])
		}
	case a < 0xB000:
		return g.video[(a-0x8000)>>1]
	}
	return 0
}

func (b *ppSubBus) WriteW(a, v uint16) {
	if b.write(a, v, 0xFFFF); a >= 0x6000 && a < 0x8000 {
		b.enable(v)
	}
}

func (b *ppSubBus) WriteB(a uint16, v byte) {
	m := uint16(0xFF00)
	if a&1 != 0 {
		m = 0x00FF
	}
	b.write(a&^1, uint16(v)*0x101, m)
	if a >= 0x6000 && a < 0x8000 && a&1 != 0 {
		b.enable(uint16(v))
	}
}

func (b *ppSubBus) write(a, v, mask uint16) {
	g := b.g
	var p *uint16
	switch {
	case a >= 0x8000 && a < 0xB000:
		p = &g.video[(a-0x8000)>>1]
	case a >= 0xC000 && a&0x0700 == 0:
		p = &g.hscroll
	case a >= 0xC000 && a&0x0700 == 0x0100:
		p = &g.vscroll
	default:
		return
	}
	*p = *p&^mask | v&mask
}

// enable turns the processor's interrupt on, or off and puts it away.
func (b *ppSubBus) enable(v uint16) {
	on := v&1 != 0
	b.g.nvi[b.n] = on
	if !on {
		b.g.sub[b.n].NVI = false
	}
}

func (b *ppSubBus) In(uint16) uint16 { return 0xFFFF }
func (b *ppSubBus) Out(_, _ uint16)  {}

// multiply is Pole Position II's custom chip in the place of two ROMs: the
// address of a read is an operand, signed and then unsigned, and the data
// is half of the last product.
func (g *polepos) multiply(a uint16) uint16 {
	r := g.product
	if a&0x100 == 0 {
		g.signed = byte(a)
	} else {
		r >>= 8
		g.product = uint16(int16(int8(g.signed)) * int16(a&0xFF))
	}
	return r & 0xFF * 0x101
}

// --- the 06XX ---

func (g *polepos) ioRead() byte {
	if g.io.control&0x10 == 0 {
		return 0
	}
	v := byte(0xFF)
	for i, c := range ppWiring[:2] { // the sound chips don't answer
		if g.io.control>>i&1 != 0 {
			v &= g.out[c]
		}
	}
	return v
}

func (g *polepos) ioWrite(v byte) {
	if g.io.control&0x10 != 0 {
		return
	}
	for i, c := range ppWiring {
		if g.io.control>>i&1 == 0 {
			continue
		}
		if c == gal51 { // one latch both ways
			g.out[c] = v
		} else {
			g.cmd[c] = v
		}
	}
}

func (g *polepos) ioControl(v byte) {
	x := &g.io
	x.control = v
	if v&0xE0 == 0 {
		x.high, x.nmi, x.next = false, false, 0
		g.selects()
		return
	}
	if x.stretch = v&0x10 != 0; x.stretch {
		x.nmi = false
	}
	x.next = (g.clock/64 + 1) * 64
}

// edge is an edge of the 06XX's strobe.
func (g *polepos) edge() {
	x := &g.io
	x.high = !x.high
	if x.high {
		g.rw = x.control&0x10 != 0
	}
	nmi := x.high && !x.stretch
	if nmi && !x.nmi {
		g.cpu.NMI = true
	}
	x.nmi, x.stretch = nmi, false
	g.selects()
	x.next += 32 << (x.control >> 5)
}

func (g *polepos) selects() {
	if g.latch&ppCustom != 0 {
		for i, c := range ppWiring {
			g.mcu[c].SetIRQ(g.io.high && g.io.control>>i&1 != 0)
		}
	}
}

// --- the four-bit chips' pins ---

func (b *ppMCUBus) In(port int) byte {
	g := b.g
	r := port - mb88.PortR0
	switch b.n {
	case gal51:
		switch {
		case port == mb88.PortK:
			v := g.out[gal51] & 7
			if g.rw {
				v |= 8
			}
			return v
		case r >= 0 && r < 2:
			return byte(g.dips>>(8+4*r)) & 15
		case r == 2:
			if g.latch&ppStart == 0 {
				return g.switches[0] | 4
			}
			return g.switches[0]
		case r == 3:
			return g.switches[1]
		}
	case gal52:
		switch port {
		case mb88.PortK:
			return g.cmd[gal52] & 15
		case mb88.PortSI:
			return 1
		case mb88.PortR0:
			return g.speech() & 15
		case mb88.PortR1:
			return g.speech() >> 4
		}
	case gal53:
		switch r {
		case 0:
			return g.steer()
		case 1:
			if g.turnRight {
				return 1
			}
		case 2, 3:
			return byte(g.dips>>(4*(r-2))) & 15
		}
	case gal54:
		switch port {
		case mb88.PortK:
			return g.cmd[gal54] >> 4
		case mb88.PortR0:
			return g.cmd[gal54] & 15
		}
	}
	return 0
}

// steer is the wheel's clock: each time the 53XX looks, the wheel has
// turned one more of the steps it has to.
func (g *polepos) steer() byte {
	switch {
	case g.turned < 0:
		g.turnRight = false
		g.turned++
	case g.turned > 0:
		g.turnRight = true
		g.turned--
	}
	return byte(g.turned & 1)
}

func (b *ppMCUBus) Out(port int, v byte) {
	g := b.g
	switch {
	case b.n == gal52:
		n := uint16(v & 15)
		switch port {
		case mb88.PortP:
			g.snd.speech = v & 15
		case mb88.PortR2:
			g.saddr = g.saddr&0xFFF0 | n
		case mb88.PortR3:
			g.saddr = g.saddr&0xFF0F | n<<4
		case mb88.PortO:
			if v&0x10 != 0 {
				g.saddr = g.saddr&0x0FFF | n<<12
			} else {
				g.saddr = g.saddr&0xF0FF | n<<8
			}
		}
	case b.n == gal54:
		switch port {
		case mb88.PortO:
			g.snd.noise[v>>4&1] = v & 15
		case mb88.PortR1:
			g.snd.noise[2] = v & 15
		}
	case port == mb88.PortO: // a byte in two halves
		if v&0x10 != 0 {
			g.out[b.n] = g.out[b.n]&0x0F | v<<4
		} else {
			g.out[b.n] = g.out[b.n]&0xF0 | v&15
		}
	}
}

func (g *polepos) speech() byte {
	if int(g.saddr) < len(g.rom.speech) {
		return g.rom.speech[g.saddr]
	}
	return 0xFF
}

// --- the cabinet ---

// controls reads the wheel, the pedals and the gear lever: left and right
// or the stick steer, button 1 is the gas and button 2 the brake, and up
// and down (or buttons 6 and 5) or button 3 move the lever.
func (g *polepos) controls(in Input) {
	pedal := func(p byte, on bool) byte {
		if on {
			return min(p+0x18, 0x90)
		}
		return p - min(p, 0x18)
	}
	g.gas = pedal(g.gas, in.P1&InB1 != 0)
	g.brake = pedal(g.brake, in.P1&InB2 != 0)

	// The wheel goes round and round, and the car straightens up by itself:
	// what steers is how fast the wheel turns. A key turns it gently at first.
	way := 0
	switch {
	case in.Stick:
		g.wheel += int(in.StickX) * ppTurn / 128 // in 256ths of a step
	case in.P1&InLeft != 0:
		way = -1
	case in.P1&InRight != 0:
		way = 1
	}
	if way*g.held <= 0 {
		g.held = 0
	}
	g.held = max(-ppRamp, min(g.held+way, ppRamp))
	g.wheel += way*256 + g.held*(ppTurn-1)*256/ppRamp
	step := g.wheel / 256
	g.wheel -= step * 256
	g.turned += 2 * step

	shift := in.P1&InB3 != 0
	if shift && !g.shifting {
		g.low = !g.low
	}
	g.shifting = shift
	switch {
	case in.P1&InB6 != 0, !in.Stick && in.P1&InUp != 0:
		g.low = false
	case in.P1&InB5 != 0, !in.Stick && in.P1&InDown != 0:
		g.low = true
	}
	g.switches = [2]byte{0x0F &^ 2, 0x0F}
	if g.low {
		g.switches[0] |= 2
	}
	for i, on := range [4]bool{in.Coin1, in.Coin2, in.Svc, in.Test} {
		if on {
			g.switches[1] &^= 1 << i
		}
	}
	g.switches[0] &^= 4 // the start line, unless the latch lets go of it
}

// --- running ---

// RunFrame runs from one vertical blank to the next.
func (g *polepos) RunFrame(in Input) {
	g.controls(in)
	if g.dog++; g.dog > 16 {
		g.reset()
	}
	for l := 0; l < ppLines; l++ {
		g.line = (ppBlank + l) % ppLines
		switch g.line {
		case ppBlank:
			for i, c := range g.sub {
				if g.nvi[i] {
					c.NVI = true
				}
			}
			if g.latch&ppCustom != 0 {
				g.mcu[gal51].SetTC(false)
			}
		case 0:
			g.mcu[gal51].SetTC(true)
		case 64, 192:
			if g.latch&ppIRQ != 0 {
				g.cpu.IRQ = true
			}
		}
		for t := 0; t < ppLine; t += ppSlice {
			g.slice()
			if t%32 != 0 { // 96 kHz
				g.sample()
			}
		}
	}
	// The Z8002s write the next picture from the blank on, and are a little
	// into this one by the time they finish. How long they wait for the
	// memory they share isn't known, so rather than catch digits half
	// changed, all of it is drawn once they are done.
	for y := ppTop; y < ppTop+ppH; y++ {
		g.drawLine(y)
	}
}

func (g *polepos) slice() {
	n := g.debt[0]
	for n < ppSlice {
		n += g.cpu.Step()
	}
	g.debt[0] = n - ppSlice
	for i, c := range g.sub {
		if g.latch&(ppSub1<<i) == 0 {
			g.debt[i+1] = 0
			continue
		}
		n := g.debt[i+1]
		for n < ppSlice {
			n += c.Step()
		}
		g.debt[i+1] = n - ppSlice
	}
	g.clock += ppSlice
	for g.io.next != 0 && g.io.next <= g.clock {
		g.edge()
	}
	if g.adcAt != 0 && g.adcAt <= g.clock {
		g.adcAt, g.adcDone = 0, true
		if g.adc = g.brake; g.latch&ppGas != 0 {
			g.adc = g.gas
		}
	}
	if g.latch&ppCustom == 0 {
		return
	}
	for _, c := range ppWiring {
		n := g.mdebt[c]
		for n < ppSlice {
			n += g.mcu[c].Step() * galMCU
		}
		g.mdebt[c] = n - ppSlice
	}
}

func (g *polepos) TakeAudio() []byte {
	a := g.audio
	g.audio = nil
	return a
}

func (g *polepos) put(l, r float64) {
	for _, v := range [2]float64{l, r} {
		g.audio = binary.LittleEndian.AppendUint16(g.audio, uint16(int16(max(-32768, min(32767, v)))))
	}
}
