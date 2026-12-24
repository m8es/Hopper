package arcade

import (
	"encoding/binary"
	"math"

	"leapemu/core/m6800"
	"leapemu/core/m6809"
)

// Williams' first video board (1980-1983): Defender, Stargate, Robotron,
// Joust, Bubbles and Sinistar. A 6809 draws everything into one bitmap of
// sixteen colours; from Robotron on, a chip of Williams' own copies blocks
// for it. A second board, from their pinball machines, makes the sound: a
// 6808 that writes a converter, and on Sinistar plays speech as well.
// Written from public descriptions of the boards; the sets are in
// williamssets.go.

const (
	wmDefender = iota
	wmStargate
	wmJoust
	wmRobotron
	wmBubbles
	wmSinistar
)

const (
	wmLines  = 260
	wmLine   = 64     // clocks of the 6809 (1 MHz) to a line
	wmSndHz  = 894886 // the 6808's clock: 3.579545 MHz over 4
	wmTop    = 7      // the first line to see
	wmBottom = 247
	wmW      = 292
	wmH      = wmBottom - wmTop
	wmSlice  = 16         // clocks the 6809 runs before the sound board catches up
	wmVolume = 0.36 / 128 // of a step of the converter; the capacitor after it can double a swing
)

// williams is one board and its sound board.
type williams struct {
	kind int
	cpu  *m6809.CPU
	prog []byte // D000-FFFF
	bank []byte // the ROMs that lie over the picture, or Defender's banks

	vram  [0xC000]byte
	high  [0x1000]byte // D000-DFFF, RAM on Sinistar
	pal   [16]byte     // BBGGGRRR
	nv    [0x400]byte  // four bits each, the rest set
	Fresh int          // frames since a new board wrote its settings, or 0
	nvOK  bool         // not written since it was last kept

	Page   byte // Defender's D000 latch, or C900's
	Blit   [8]byte
	line   int
	credit int
	dog    int // frames since the program last reset the watchdog

	pia      [2]pia6821 // the controls, and the coins with the sound latch
	switches [3]byte    // the ports' switches
	mux      [2]byte    // Joust's two players, on the same four lines
	pick     bool

	snd   wmSound
	pix   []byte // as the monitor scans it, in the palette's colours
	rgb   [256][4]byte
	audio []byte
}

type wmBus williams
type wmSndBus williams

func newWilliams(rs Regions, kind int) *williams {
	g := &williams{kind: kind, prog: rs["maincpu"], bank: rs["banks"], pix: make([]byte, wmW*wmH)}
	g.cpu = m6809.New((*wmBus)(g))
	g.snd.rom = rs["soundcpu"]
	g.snd.cpu = m6800.New((*wmSndBus)(g))
	g.snd.speech.Step = cvsdMin
	g.Fresh = 1
	g.snd.In = -128 * wmVolume // the converter at rest, so that nothing thumps

	g.pia[0].Port[0].in = func() byte { return g.switches[0] | g.muxed() }
	g.pia[0].Port[1].in = func() byte { return g.switches[1] }
	g.pia[0].Port[1].outC2 = func(on bool) { g.pick = on }
	g.pia[1].Port[0].in = func() byte { return g.switches[2] }
	g.pia[1].Port[1].out = g.command
	s := &g.snd.pia
	s.Port[0].out = func(v byte) { g.snd.DAC = v }
	s.Port[1].in = func() byte { return g.snd.Latch }
	s.Port[0].outC2 = func(on bool) { g.snd.speech.Bit = on }
	s.Port[1].outC2 = func(on bool) { g.snd.speech.clock(on) }

	// Each colour is a sum through resistors: 1200, 560 and 330 ohms for red
	// and green, 560 and 330 for blue.
	three := func(v int) byte {
		w := [3]float64{1.0 / 1200, 1.0 / 560, 1.0 / 330}
		return byte(math.Round(255 * (w[0]*float64(v&1) + w[1]*float64(v>>1&1) + w[2]*float64(v>>2&1)) / (w[0] + w[1] + w[2])))
	}
	for i := range g.rgb {
		b := i >> 6
		blue := 255 * (float64(b&1)/560 + float64(b>>1)/330) / (1.0/560 + 1.0/330)
		g.rgb[i] = [4]byte{three(i & 7), three(i >> 3 & 7), byte(math.Round(blue)), 255}
	}
	g.reset()
	return g
}

func (g *williams) reset() {
	g.dog, g.Page = 0, 0
	for i := range g.pia {
		g.pia[i].reset()
	}
	g.snd.pia.reset()
	g.cpu.Reset()
	g.snd.cpu.Reset()
}

func (g *williams) FrameRate() float64 { return 1e6 / (wmLine * wmLines) }

// --- the 6809's memory map ---

func (b *wmBus) Read(a uint16) byte {
	g := (*williams)(b)
	switch {
	case a < 0xC000:
		if g.kind != wmDefender && a < 0x9000 && g.Page&1 != 0 {
			return g.bank[a]
		}
		return g.vram[a]
	case a >= 0xD000:
		if g.kind == wmSinistar && a < 0xE000 {
			return g.high[a&0xFFF]
		}
		return g.prog[a-0xD000]
	case g.kind == wmDefender:
		if g.Page != 0 {
			if at := int(g.Page-1)<<12 | int(a&0xFFF); at < len(g.bank) {
				return g.bank[at]
			}
			return 0
		}
		switch a >> 10 & 3 {
		case 1:
			return g.nv[a&0xFF]
		case 2:
			return g.beam()
		case 3:
			return g.pia[a>>2&1^1].read(a)
		}
		return 0
	}
	switch {
	case a >= 0xCC00:
		return g.nv[a&0x3FF]
	case a >= 0xCB00:
		return g.beam()
	case a >= 0xC800 && a < 0xC900 && a&4 != 0:
		return g.pia[a>>3&1].read(a)
	}
	return 0
}

// beam is the line the monitor is drawing, but for the last two bits. The
// counter waits at its last for the four lines past 255.
func (g *williams) beam() byte { return byte(min(g.line, 0xFF)) & 0xFC }

func (b *wmBus) Write(a uint16, v byte) {
	g := (*williams)(b)
	switch {
	case a < 0xC000:
		g.vram[a] = v
		return
	case a >= 0xD000:
		switch {
		case g.kind == wmSinistar && a < 0xE000:
			g.high[a&0xFFF] = v
		case g.kind == wmDefender && a < 0xE000:
			g.Page = v & 15
		}
		return
	case g.kind == wmDefender:
		if g.Page != 0 {
			return
		}
		switch a >> 10 & 3 {
		case 0:
			switch {
			case a&0x3FF >= 0x3FC:
				g.watch(v)
			case a&0x10 == 0:
				g.pal[a&15] = v
			}
		case 1:
			g.keep(a&0xFF, v)
		case 3:
			g.pia[a>>2&1^1].write(a, v)
		}
		return
	}
	switch {
	case a >= 0xCC00:
		g.keep(a&0x3FF, v)
	case a == 0xCBFF:
		g.watch(v)
	case a >= 0xCA00 && a < 0xCB00:
		if g.kind == wmStargate {
			return
		}
		if g.Blit[a&7] = v; a&7 == 0 {
			g.blit()
		}
	case a >= 0xC900 && a < 0xCA00:
		g.Page = v
	case a >= 0xC800 && a < 0xC900 && a&4 != 0:
		g.pia[a>>3&1].write(a, v)
	case a < 0xC400 && a&0x10 == 0:
		g.pal[a&15] = v
	}
}

// watch resets the watchdog, which from Stargate on only one value does.
func (g *williams) watch(v byte) {
	if v == 0x39 || g.kind == wmDefender {
		g.dog = 0
	}
}

func (g *williams) keep(a uint16, v byte) {
	if g.kind != wmBubbles { // whose chip is a whole byte wide
		v |= 0xF0
	}
	if g.nv[a] != v {
		g.nv[a], g.nvOK = v, false
		if g.Fresh > 0 {
			g.Fresh = 2
		}
	}
}

func (g *williams) NVRAM() ([]byte, bool) {
	changed := !g.nvOK
	g.nvOK = true
	return append([]byte(nil), g.nv[:]...), changed
}

func (g *williams) SetNVRAM(b []byte) {
	copy(g.nv[:], b)
	g.nvOK, g.Fresh = true, 0
}

// Bits of the block copier's control register.
const (
	wmBlitSrcCol  = 1 << iota // the source is laid out as the picture is
	wmBlitDstCol              // the destination is
	wmBlitSlow                // two clocks a byte, for a source in RAM
	wmBlitMask                // colour 0 is transparent
	wmBlitSolid               // the source is only a shape, in one colour
	wmBlitShift               // move it a dot to the right
	wmBlitNoRight             // leave the right dot of each byte alone
	wmBlitNoLeft
)

// blit is Williams' block copier, while the 6809 stands still. The picture
// is in columns two dots wide: the next byte down is one on, the next to
// the right 256 on.
func (g *williams) blit() {
	b := (*wmBus)(g)
	ctl, solid := g.Blit[0], g.Blit[1]
	src := uint16(g.Blit[2])<<8 | uint16(g.Blit[3])
	dst := uint16(g.Blit[4])<<8 | uint16(g.Blit[5])
	// this first version of the chip has bit 2 of the sizes the wrong way up
	w, h := max(int(g.Blit[6]^4), 1), max(int(g.Blit[7]^4), 1)
	clip := g.kind == wmSinistar && g.Page&4 != 0

	// next is the start of the next row
	next := func(a uint16, column bool) uint16 {
		if column { // it doesn't carry into the next column
			return a&0xFF00 | (a+1)&0xFF
		}
		return a + uint16(w)
	}
	step := func(column bool) uint16 {
		if column {
			return 256
		}
		return 1
	}
	sstep, dstep := step(ctl&wmBlitSrcCol != 0), step(ctl&wmBlitDstCol != 0)
	var last byte
	for range h {
		s, d := src, dst
		for range w {
			v := b.Read(s)
			if ctl&wmBlitShift != 0 {
				v, last = last<<4|v>>4, v
			}
			// With the mask on, a dot of colour 0 turns the "leave alone"
			// bit of its side over.
			left := ctl&wmBlitNoLeft == 0
			right := ctl&wmBlitNoRight == 0
			if ctl&wmBlitMask != 0 {
				left = left != (v&0xF0 == 0)
				right = right != (v&0x0F == 0)
			}
			m := byte(0)
			if left {
				m |= 0xF0
			}
			if right {
				m |= 0x0F
			}
			if ctl&wmBlitSolid != 0 {
				v = solid
			}
			if m != 0 && !(clip && d >= 0x7400 && d < 0xC000) {
				if m != 0xFF { // the old byte is the picture's, even under a ROM
					old := byte(0)
					if d < 0xC000 {
						old = g.vram[d]
					} else {
						old = b.Read(d)
					}
					v = v&m | old&^m
				}
				b.Write(d, v)
			}
			s += sstep
			d += dstep
		}
		src = next(src, ctl&wmBlitSrcCol != 0)
		dst = next(dst, ctl&wmBlitDstCol != 0)
	}
	g.credit -= 5 + w*h
	if ctl&wmBlitSlow != 0 {
		g.credit -= w * h
	}
}

// --- the cabinet ---

func (g *williams) muxed() byte {
	if g.pick {
		return g.mux[0]
	}
	return g.mux[1]
}

// wmPad is the switches that a set of controls closes, by bit.
func wmPad(p uint32, bits [8]uint32) (v byte) {
	for i, b := range bits {
		if p&b != 0 {
			v |= 1 << i
		}
	}
	return
}

// way49 is Sinistar's stick along one direction: how far it leans, from 0
// to 6, in the four switches' code.
var way49 = [7]byte{0, 4, 6, 7, 11, 9, 8}

func (g *williams) controls(in Input) {
	p := in.P1
	if in.P2&InStart != 0 {
		p |= InStart << 16
	}
	const start2 = InStart << 16
	sw := &g.switches
	*sw = [3]byte{}
	switch g.kind {
	case wmDefender, wmStargate:
		// The arrows also work the ship: right the thrust, left turns it.
		if p&InRight != 0 {
			p |= InB2
		}
		if p&InLeft != 0 {
			p |= InB6
		}
		hyper, turn := uint32(InB4), uint32(InB6)
		if g.kind == wmStargate {
			sw[1] = wmPad(p, [8]uint32{InUp, InB5})
		} else {
			sw[1] = wmPad(p, [8]uint32{InUp})
		}
		sw[0] = wmPad(p, [8]uint32{InB1, InB2, InB3, hyper, start2, InStart, turn, InDown})
	case wmJoust:
		sw[0] = wmPad(p, [8]uint32{0, 0, 0, 0, start2, InStart})
		g.mux[0] = wmPad(in.P1, [8]uint32{InLeft, InRight, InB1})
		g.mux[1] = wmPad(in.P2, [8]uint32{InLeft, InRight, InB1})
	case wmRobotron:
		// The second stick fires: the controller's right one, its A, B, X and
		// Y as they lie, or player 2's stick.
		fire := p
		for _, w := range [][3]uint32{{InB4, InAimUp, InUp}, {InB1, InAimDown, InDown}, {InB3, InAimLeft, InLeft}, {InB2, InAimRight, InRight}} {
			if p&w[1] != 0 || in.P2&w[2] != 0 {
				fire |= w[0]
			}
		}
		sw[0] = wmPad(fire, [8]uint32{InUp, InDown, InLeft, InRight, InStart, start2, InB4, InB1})
		sw[1] = wmPad(fire, [8]uint32{InB3, InB2})
	case wmBubbles:
		sw[0] = wmPad(p, [8]uint32{InUp, InDown, InLeft, InRight, start2, InStart})
	case wmSinistar:
		x, y := 3, 3
		lean := func(v int16) int { return max(-3, min(3, int(math.Round(float64(v)/9500)))) }
		switch {
		case in.Stick:
			x, y = 3+lean(in.StickX), 3+lean(in.StickY)
		default:
			if p&InLeft != 0 {
				x = 0
			} else if p&InRight != 0 {
				x = 6
			}
			if p&InDown != 0 {
				y = 0
			} else if p&InUp != 0 {
				y = 6
			}
		}
		sw[0] = way49[x]<<4 | way49[y]
		sw[1] = wmPad(p, [8]uint32{InB1, InB2, 0, 0, InStart, start2})
	}
	// The coin door. Its Auto/Manual switch rests at Auto, where the test
	// button (Advance) shows the books and the settings; with the stick held
	// down it is at Manual, for the tests.
	for i, on := range [6]bool{!(in.Test && p&InDown != 0), in.Test, false, false, in.Coin1 || in.Svc, in.Coin2} {
		if on {
			sw[2] |= 1 << i
		}
	}
}

// settle sees a board through its first start: having written the factory
// settings, the program waits to be turned off and on.
func (g *williams) settle() {
	if g.Fresh < 2 { // 1 until something is written
		return
	}
	if g.Fresh++; g.Fresh == 60 {
		g.Fresh = 0
		g.reset()
	}
}

// --- running ---

func (g *williams) scanline() {
	coins := &g.pia[1]
	v := g.beam()
	coins.Port[1].setC1(v&0x20 != 0) // it changes every 32 lines
	coins.Port[0].setC1(v >= 240)
}

// RunFrame runs from one vertical blank to the next.
func (g *williams) RunFrame(in Input) {
	g.controls(in)
	g.settle()
	if g.dog++; g.dog > 8 {
		g.reset()
	}
	for i := range wmLines {
		g.line = (wmBottom + i) % wmLines
		g.scanline()
		for range wmLine / wmSlice {
			g.credit += wmSlice
			for g.credit > 0 {
				p := &g.pia[1]
				g.cpu.IRQ = p.Port[0].irq() || p.Port[1].irq()
				g.credit -= g.cpu.Step()
			}
			g.runSound(wmSlice)
		}
		if g.line >= wmTop && g.line < wmBottom {
			g.drawLine(g.line)
		}
	}
}

func (g *williams) drawLine(y int) {
	left := 6
	if g.kind == wmDefender {
		left = 12
	}
	row := g.pix[(y-wmTop)*wmW:][:wmW]
	for x := range row {
		at := left + x
		v := g.vram[at>>1<<8|y]
		if at&1 == 0 {
			v >>= 4
		}
		row[x] = g.pal[v&15]
	}
}

func (g *williams) Screen(dst []byte) ([]byte, int, int) {
	const n = wmW * wmH * 4
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	if g.kind != wmSinistar {
		for i, v := range g.pix {
			copy(dst[i*4:], g.rgb[v][:])
		}
		return dst, wmW, wmH
	}
	for y := range wmH { // the monitor stands on its side
		for x := range wmW {
			copy(dst[((wmW-1-x)*wmH+y)*4:], g.rgb[g.pix[y*wmW+x]][:])
		}
	}
	return dst, wmH, wmW
}

// --- the sound board ---

// wmSound is the sound board. The main board gives it a number, which
// interrupts it.
type wmSound struct {
	cpu    *m6800.CPU
	rom    []byte // B000-FFFF
	RAM    [128]byte
	pia    pia6821
	Latch  byte
	DAC    byte
	speech cvsd

	Credit  int // of its clocks, in millionths of a second
	Sum     float64
	Voice   float64 // the speech's own sum, and its filter
	Low     [2]float64
	Part    float64
	In, Out float64 // the capacitor in the converter's way
}

// command is a write to the latch: six bits, all of them set for silence.
func (g *williams) command(v byte) {
	g.snd.Latch = v | 0xC0
	g.snd.pia.Port[1].setC1(g.snd.Latch != 0xFF)
}

func (b *wmSndBus) Read(a uint16) byte {
	s := &b.snd
	switch {
	case a < 0x80:
		return s.RAM[a]
	case a >= 0xB000:
		return s.rom[a-0xB000]
	case a&0x7FFC == 0x0400:
		return s.pia.read(a)
	}
	return 0
}

func (b *wmSndBus) Write(a uint16, v byte) {
	s := &b.snd
	switch {
	case a < 0x80:
		s.RAM[a] = v
	case a&0x7FFC == 0x0400:
		s.pia.write(a, v)
	}
}

func (g *williams) runSound(us int) {
	s := &g.snd
	s.Credit += us * wmSndHz
	for s.Credit > 0 {
		s.cpu.IRQ = s.pia.Port[0].irq() || s.pia.Port[1].irq()
		n := s.cpu.Step()
		s.Credit -= n * 1000000
		g.sample(float64(n) * 32000 / wmSndHz)
	}
}

// sample adds what is playing for n samples' time: each sample of ours is
// the mean of what it covers.
func (g *williams) sample(n float64) {
	s := &g.snd
	v, voice := (float64(s.DAC)-128)*wmVolume, s.speech.Level*0.45
	for s.Part+n >= 1 {
		left := 1 - s.Part
		m := s.Sum + v*left
		talk := s.Voice + voice*left
		n -= left
		s.Sum, s.Voice, s.Part = 0, 0, 0
		for i := range s.Low { // about 3.5 kHz, as the speech goes no higher
			s.Low[i] += (talk - s.Low[i]) * 0.5
			talk = s.Low[i]
		}
		m += talk
		s.Out = 0.997*s.Out + m - s.In // about 15 Hz
		s.In = m
		p := uint16(int16(max(-1, min(1, s.Out)) * 32767))
		g.audio = binary.LittleEndian.AppendUint16(g.audio, p)
		g.audio = binary.LittleEndian.AppendUint16(g.audio, p)
	}
	s.Sum += v * n
	s.Voice += voice * n
	s.Part += n
}

func (g *williams) TakeAudio() []byte {
	a := g.audio
	g.audio = nil
	return a
}

// cvsd is a Harris HC55516: each bit says whether the sound goes up or
// down, and three of a kind in a row make the steps grow.
type cvsd struct {
	Bit   bool // on the data pin
	Clk   bool
	Past  byte
	Step  float64
	Level float64
}

const cvsdMin = 0.004

// The chip's filters at the 16 kHz it is clocked at: the step's takes 4 ms
// and the level's 1 ms.
var cvsdStep, cvsdLeak = math.Exp(-1 / (0.004 * 16000)), math.Exp(-1 / (0.001 * 16000))

func (c *cvsd) clock(on bool) {
	if was := c.Clk; was == on {
		return
	}
	if c.Clk = on; !on {
		return
	}
	c.Past = c.Past << 1 & 7
	if c.Bit {
		c.Past |= 1
	}
	to := cvsdMin
	if c.Past == 0 || c.Past == 7 {
		to = 0.11
	}
	c.Step = to + (c.Step-to)*cvsdStep
	c.Level *= cvsdLeak
	if c.Bit {
		c.Level += c.Step
	} else {
		c.Level -= c.Step
	}
}
