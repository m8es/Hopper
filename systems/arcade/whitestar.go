package arcade

import (
	"math"

	"leapemu/core/m6809"
)

// Sega Whitestar pinball (1995-2005): a 6809 CPU board reading the table's
// switch matrix and dedicated switches, a 6809 dot-matrix display board
// (128x32 dots, four shades, through a 6845 CRTC) and a 6809 sound board
// driving a BSMT2000 sample player. There is no table here: the screen is
// the dot-matrix display, and the controls are the cabinet's buttons, the
// flippers and a few switches. The ball trough's switches are held closed
// (balls home) so that a game can be started.
//
// Written from public descriptions of the boards (their address maps,
// latches and interrupt rates).

func init() {
	register(&Set{Name: "jplstw22", Title: "The Lost World: Jurassic Park (pinball, CPU 2.02, display A2.01)", Year: "1997", Maker: "Sega",
		ROMs: []ROM{
			{Name: "jp2cpu.202", Size: 0x20000, Region: "maincpu"},
			{Name: "jp2dspa.201", Size: 0x80000, Region: "dmd"},
			{Name: "jp2_u7.bin", Size: 0x10000, Region: "sndcpu"},
			{Name: "jp2_u17.bin", Size: 0x80000, Region: "bsmt"},
			{Name: "jp2_u21.bin", Size: 0x80000, Region: "bsmt", Offset: 0x80000},
		},
		Board: "Whitestar pinball",
		New: func(rs Regions, dips uint32) (Game, error) {
			// switch 12-15: the trough's four balls
			return newWhitestar(rs, map[int]bool{12: true, 13: true, 14: true, 15: true}), nil
		}})
}

const (
	wsClock  = 2000000
	wsFPS    = 60.0
	wsDotW   = 128
	wsDotH   = 32
	wsScale  = 4
	wsScreen = wsDotW * wsScale
)

type whitestar struct {
	in Input

	main     *m6809.CPU
	mainROM  []byte // 512 KB: the CPU ROM repeated
	ram      [0x2000]byte
	bank     int
	row      uint8 // switch matrix strobe
	closed   map[int]bool
	firqNext int

	dmd   *wsDMD
	snd   *wsSound
	saved []byte // the NVRAM as last kept
}

func newWhitestar(rs Regions, closed map[int]bool) *whitestar {
	g := &whitestar{closed: closed}
	rom := rs["maincpu"]
	g.mainROM = make([]byte, 0x80000)
	for i := 0; i < 4 && len(rom) > 0; i++ {
		copy(g.mainROM[i*len(rom):], rom)
	}
	g.main = m6809.New(wsMainBus{g})
	g.main.Taken = func(l int) {
		if l == m6809.LineFIRQ {
			g.main.FIRQ = false
		}
	}
	g.main.Reset()
	g.dmd = newWSDMD(rs["dmd"])
	g.snd = newWSSound(rs["sndcpu"], rs["bsmt"])
	return g
}

type wsMainBus struct{ g *whitestar }

func (b wsMainBus) Read(a uint16) uint8 {
	g := b.g
	switch {
	case a < 0x2000:
		return g.ram[a]
	case a >= 0x8000:
		return g.mainROM[0x18000+int(a-0x8000)]
	case a >= 0x4000:
		return g.mainROM[(g.bank*0x4000+int(a-0x4000))%len(g.mainROM)]
	case a == 0x3000:
		return g.dedicated()
	case a == 0x3100:
		return 0xFF
	case a == 0x3400:
		return ^g.switches()
	case a == 0x3601:
		return g.dmd.ctrl
	case a == 0x3700:
		return g.dmd.busyR()
	}
	return 0xFF
}

func (b wsMainBus) Write(a uint16, v uint8) {
	g := b.g
	switch {
	case a < 0x2000:
		g.ram[a] = v
	case a == 0x3200:
		g.bank = int(v & 0x1F)
	case a == 0x3300:
		g.row = v
	case a == 0x3600:
		g.dmd.latch = v
		g.dmd.ctrlW(1)
		g.dmd.ctrlW(0)
	case a == 0x3601:
		g.dmd.ctrlW(v)
	case a == 0x3800:
		g.snd.comms = v
	}
}

// dedicated is the dedicated switches (active low): flippers (with their
// end-of-stroke switches), the volume, service credit and test buttons.
func (g *whitestar) dedicated() uint8 {
	d := uint8(0xFF)
	clr := func(on bool, bits uint8) {
		if on {
			d &^= bits
		}
	}
	clr(g.in.P1&InB1 != 0, 0x03)
	clr(g.in.P1&InB2 != 0, 0x0C)
	clr(g.in.P1&InB4 != 0, 0x20)
	clr(g.in.Svc, 0x40)
	clr(g.in.Test, 0x80)
	return d
}

// switches is the matrix columns for the strobed rows (active high):
// switch n is row (n-1)/8, column (n-1)%8.
func (g *whitestar) switches() uint8 {
	var d uint8
	for r := 0; r < 8; r++ {
		if g.row>>r&1 == 0 {
			continue
		}
		for c := 0; c < 8; c++ {
			if g.switchOn(r*8 + c + 1) {
				d |= 1 << c
			}
		}
	}
	return d
}

func (g *whitestar) switchOn(n int) bool {
	switch n {
	case 6: // coin 1
		return g.in.Coin1
	case 5:
		return g.in.Coin2
	case 54: // start
		return g.in.P1&InStart != 0
	}
	return g.closed[n]
}

func (g *whitestar) RunFrame(in Input) {
	g.in = in
	per := wsClock / int(wsFPS)
	firqEvery := wsClock / 976
	for done := 0; done < per; {
		slice := 64
		for c := 0; c < slice; {
			if g.firqNext <= 0 {
				g.main.FIRQ = true
				g.firqNext += firqEvery
			}
			n := g.main.Step()
			c += n
			g.firqNext -= n
		}
		g.dmd.run(slice)
		g.snd.run(slice)
		done += slice
	}
}

func (g *whitestar) FrameRate() float64 { return wsFPS }

func (g *whitestar) TakeAudio() []byte { return g.snd.take() }

// Screen draws the dot-matrix display: each dot a round spot.
func (g *whitestar) Screen(dst []byte) ([]byte, int, int) {
	w, h := wsScreen, wsDotH*wsScale
	n := w * h * 4
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	dots := g.dmd.dots()
	shade := [4][3]byte{{24, 10, 0}, {110, 45, 0}, {190, 80, 0}, {255, 120, 10}}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := (y*w + x) * 4
			dx, dy := x%wsScale, y%wsScale
			c := [3]byte{0, 0, 0}
			corner := (dx == 0 || dx == wsScale-2) && (dy == 0 || dy == wsScale-2)
			if dx < wsScale-1 && dy < wsScale-1 && !corner {
				c = shade[dots[(y/wsScale)*wsDotW+x/wsScale]]
			}
			dst[o], dst[o+1], dst[o+2], dst[o+3] = c[0], c[1], c[2], 255
		}
	}
	return dst, w, h
}

// NVRAM is the CPU board's battery-backed RAM (settings, audits, scores).
func (g *whitestar) NVRAM() ([]byte, bool) {
	b := append([]byte(nil), g.ram[:]...)
	dirty := string(b) != string(g.saved)
	g.saved = b
	return b, dirty
}

func (g *whitestar) SetNVRAM(b []byte) {
	if len(b) == len(g.ram) {
		copy(g.ram[:], b)
	}
}

// wsDMDHook, if set, sees the display CPU before each instruction
// (debugging).
var wsDMDHook func(d *wsDMD)

// --- the display board ---

type wsDMD struct {
	cpu      *m6809.CPU
	rom      []byte
	ram      [0x3000]byte
	bank     int
	crtc     [18]uint8
	crtcIdx  uint8
	latch    uint8
	command  uint8
	status   uint8
	ctrl     uint8
	busy     bool
	cyc      int
	firqNext int
}

func newWSDMD(rom []byte) *wsDMD {
	d := &wsDMD{rom: rom}
	if len(d.rom) < 0x80000 {
		d.rom = append(d.rom, make([]byte, 0x80000-len(d.rom))...)
	}
	d.cpu = m6809.New(wsDMDBus{d})
	d.cpu.Taken = func(l int) {
		if l == m6809.LineFIRQ {
			d.cpu.FIRQ = false
		}
	}
	d.cpu.Reset()
	return d
}

type wsDMDBus struct{ d *wsDMD }

func (b wsDMDBus) Read(a uint16) uint8 {
	d := b.d
	switch {
	case a < 0x3000:
		return d.ram[a]
	case a >= 0x8000:
		return d.rom[0x78000+int(a-0x8000)]
	case a >= 0x4000:
		return d.rom[d.bank*0x4000+int(a-0x4000)]
	case a == 0x3000:
		return d.crtc[d.crtcIdx%18]
	case a == 0x3003:
		d.cpu.IRQ = false
		d.busy = false
		return d.command
	}
	return 0xFF
}

func (b wsDMDBus) Write(a uint16, v uint8) {
	d := b.d
	switch {
	case a < 0x3000:
		d.ram[a] = v
	case a == 0x3000:
		d.crtcIdx = v
	case a == 0x3001:
		if d.crtcIdx < 18 {
			d.crtc[d.crtcIdx] = v
		}
	case a == 0x3002:
		d.bank = int(v & 0x1F)
	case a >= 0x4000 && a < 0x8000:
		d.status = v & 0x0F
	}
}

// ctrlW is the CPU board's control latch: bit 0 rising sends the data
// latch (an interrupt), bit 1 falling resets the display CPU.
func (d *wsDMD) ctrlW(v uint8) {
	if d.ctrl&1 == 0 && v&1 != 0 {
		d.cpu.IRQ = true
		d.busy = true
		d.command = d.latch
	}
	if d.ctrl&2 != 0 && v&2 == 0 {
		d.bank = 0
		d.cpu.Reset()
	}
	d.ctrl = v
}

func (d *wsDMD) busyR() uint8 {
	v := (d.status & 0x0F) << 3
	if d.busy {
		v |= 0x80
	}
	return v
}

func (d *wsDMD) run(cycles int) {
	firqEvery := wsClock / 80
	d.cyc += cycles
	for d.cyc > 0 {
		if d.firqNext <= 0 {
			d.cpu.FIRQ = true
			d.firqNext += firqEvery
		}
		if wsDMDHook != nil {
			wsDMDHook(d)
		}
		n := d.cpu.Step()
		d.cyc -= n
		d.firqNext -= n
	}
}

// dots is the display's 128x32 shades (0-3), read as the 6845 scans the
// display RAM: two bit planes 0x200 bytes apart.
func (d *wsDMD) dots() []uint8 {
	out := make([]uint8, wsDotW*wsDotH)
	start := uint16(d.crtc[12])<<8 | uint16(d.crtc[13])
	perRow := uint16(d.crtc[1])
	rasters := int(d.crtc[9]&0x1F) + 1
	if perRow == 0 {
		perRow = 16
	}
	for y := 0; y < wsDotH; y++ {
		row, ra := y/rasters, y%rasters
		ma := start + uint16(row)*perRow
		addr := int((ma&0xFC00)+((ma&0x100)<<2)) + ra<<4
		for x := 0; x < wsDotW/8; x++ {
			hi := d.ram[(addr+x)%len(d.ram)]
			lo := d.ram[(addr+x+0x200)%len(d.ram)]
			for dot := 0; dot < 8; dot++ {
				out[y*wsDotW+x*8+dot] = (hi>>(7-dot)&1)<<1 | lo>>(7-dot)&1
			}
		}
	}
	return out
}

// --- the sound board ---

type wsSound struct {
	cpu      *m6809.CPU
	rom      []byte
	ram      [0x2000]byte
	comms    uint8
	latch    uint8
	reset    uint8
	cyc      int
	firqNext int
	bsmt     *bsmt2000
	readyIn  int // clocks until the BSMT takes its data (then the ready IRQ)

	frac     float64
	out      []int16 // 32 kHz stereo
	resample float64
	pcm      []int32 // the BSMT's output at its rate
}

func newWSSound(rom, samples []byte) *wsSound {
	s := &wsSound{rom: rom, bsmt: newBSMT2000(samples)}
	if len(s.rom) < 0x10000 {
		s.rom = append(s.rom, make([]byte, 0x10000-len(s.rom))...)
	}
	s.cpu = m6809.New(wsSoundBus{s})
	s.cpu.Taken = func(l int) {
		if l == m6809.LineFIRQ {
			s.cpu.FIRQ = false
		}
	}
	s.cpu.Reset()
	return s
}

type wsSoundBus struct{ s *wsSound }

func (b wsSoundBus) Read(a uint16) uint8 {
	s := b.s
	switch {
	case a < 0x2000:
		return s.ram[a]
	case a == 0x2002 || a == 0x2003:
		return s.comms
	case a == 0x2006 || a == 0x2007:
		if s.readyIn > 0 {
			return 0
		}
		return 0x80
	}
	return s.rom[a]
}

func (b wsSoundBus) Write(a uint16, v uint8) {
	s := b.s
	switch {
	case a < 0x2000:
		s.ram[a] = v
	case a == 0x2000 || a == 0x2001:
		if (v^s.reset)&0x80 != 0 && v&0x80 == 0 {
			s.bsmt.reset()
		}
		s.reset = v
	case a == 0x6000:
		s.latch = v
	case a >= 0xA000 && a < 0xA100:
		s.bsmt.write(uint8(a)^0xFF, uint16(s.latch)<<8|uint16(v))
		s.cpu.IRQ = false
		s.readyIn = 24 // the BSMT's DSP picks the word up a few cycles later
	}
}

func (s *wsSound) run(cycles int) {
	firqEvery := wsClock / 489
	s.cyc += cycles
	for s.cyc > 0 {
		if s.firqNext <= 0 {
			s.cpu.FIRQ = true
			s.firqNext += firqEvery
		}
		n := s.cpu.Step()
		s.cyc -= n
		s.firqNext -= n
		if s.readyIn > 0 {
			s.readyIn -= n
			if s.readyIn <= 0 {
				s.readyIn = 0
				s.cpu.IRQ = true // ready for the next word
			}
		}
	}
	// the BSMT's samples for this slice
	s.frac += float64(cycles) * float64(s.bsmt.rate) / wsClock
	n := int(s.frac)
	s.frac -= float64(n)
	for i := 0; i < n; i++ {
		l, r := s.bsmt.sample()
		s.pcm = append(s.pcm, l, r)
	}
}

// take resamples the BSMT's output to 32 kHz 16-bit stereo.
func (s *wsSound) take() []byte {
	in := s.pcm
	step := float64(s.bsmt.rate) / 32000
	var b []byte
	for ; int(s.resample)+1 < len(in)/2; s.resample += step {
		i := int(s.resample)
		f := s.resample - float64(i)
		l := float64(in[2*i])*(1-f) + float64(in[2*i+2])*f
		r := float64(in[2*i+1])*(1-f) + float64(in[2*i+3])*f
		li := int16(math.Max(-32768, math.Min(32767, l)))
		ri := int16(math.Max(-32768, math.Min(32767, r)))
		b = append(b, byte(li), byte(li>>8), byte(ri), byte(ri>>8))
	}
	used := int(s.resample)
	s.resample -= float64(used)
	s.pcm = append(s.pcm[:0], in[2*used:]...)
	return b
}
