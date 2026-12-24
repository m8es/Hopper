package arcade

import (
	"encoding/binary"

	"leapemu/core/mb88"
	"leapemu/core/z80"
)

// Namco's Galaga board (1981), and its close relatives: Bosconian, Dig Dug
// and Xevious. Three Z80s at 3.072 MHz share all the memory but their
// programs. Four-bit Fujitsu chips with Namco's programs in them do the
// rest: the 51XX reads the controls and counts the coins, the 53XX reads
// Dig Dug's DIP switches, the 50XX keeps score, the 52XX speaks and the
// 54XX makes the explosions. The 06XX passes bytes between them and a Z80.
// The waveform sound is Pac-Man's. Written from public descriptions of the
// boards; the picture is in galagavideo.go, the sets in galagasets.go.

const (
	galBosco = iota
	galGalaga
	galXevious
	galDigDug
)

const (
	galClock = 3072000 // the Z80s
	galFrame = 384 * 264 / 2
	galLine  = 384 / 2
	galSlice = 16 // clocks each chip runs before the next gets its turn
	galMCU   = 12 // clocks to a machine cycle of the four-bit chips
)

// The four-bit chips a board can have.
const (
	gal51  = iota // the controls
	gal54         // noise
	gal50         // the score (Bosconian, Xevious)
	gal53         // DIP switches (Dig Dug)
	gal50b        // Bosconian's second 50XX, on the video board
	gal52         // speech (Bosconian)
	galChips
	galNone = -1
)

var galChipROM = [galChips]string{"mcu51", "mcu54", "mcu50", "mcu53", "mcu50", "mcu52"}

// galWiring is what hangs on the 06XX's four selects, by board: the main
// CPU's 06XX, and the second CPU's on Bosconian's video board.
var galWiring = [4][2][4]int{
	galBosco:   {{gal51, galNone, gal50, gal54}, {gal50b, gal52, galNone, galNone}},
	galGalaga:  {{gal51, galNone, galNone, gal54}, {galNone, galNone, galNone, galNone}},
	galXevious: {{gal51, galNone, gal50, gal54}, {galNone, galNone, galNone, galNone}},
	galDigDug:  {{gal51, gal53, galNone, galNone}, {galNone, galNone, galNone, galNone}},
}

// galSet registers a set of the board. The programs of Namco's four-bit
// chips aren't in every collection's game zips, so they are looked for in
// the zips beside the game's too.
func galSet(s *Set, board int, roms ...[]ROM) {
	for _, l := range roms {
		s.ROMs = append(s.ROMs, l...)
	}
	seen := map[string]bool{}
	for _, w := range galWiring[board] {
		for _, c := range w {
			if c == galNone || seen[galChipROM[c]] {
				continue
			}
			r := galChipROM[c]
			seen[r] = true
			size := 0x400
			if r == "mcu50" {
				size = 0x800
			}
			s.BIOSROMs = append(s.BIOSROMs, ROM{Name: r[3:] + "xx.bin", Size: size, Region: r})
		}
	}
	s.Board = "Galaga"
	if board != galBosco {
		s.Rotate = 90
	}
	s.New = func(rs Regions, dips uint32) (Game, error) {
		g := newGalaga(rs, dips, board)
		if board == galDigDug {
			return galDigDugBoard{g}, nil
		}
		return g, nil
	}
	register(s)
}

// galBus is one Z80's view of the board.
type galBus struct {
	g   *galaga
	n   int
	rom []byte
}

// galMCUBus is one four-bit chip's pins.
type galMCUBus struct {
	g *galaga
	n int
}

// gal06 is the 06XX: it strobes the chips picked by the low four bits of
// its control register, and interrupts its Z80 to pass each byte.
type gal06 struct {
	control byte
	high    bool // the strobe
	stretch bool // a read's first interrupt is left out
	nmi     bool
	next    uint64 // the clock at the strobe's next edge
}

// galaga is one board. What its ROMs make is apart, in rom.
type galaga struct {
	board int
	cpu   [3]*z80.CPU
	mcu   [galChips]*mb88.MB88 // nil where the board has none
	rom   *galROM

	ram    [0x5800]byte // the shared memory, 7800-CFFF
	latch  byte         // 6820-6827: interrupts, reset, the 53XX's mode
	video  byte         // the video board's latch
	io     [2]gal06
	clock  uint64
	debt   [3]int // clocks run past the slice
	mdebt  [galChips]int
	dog    int // vertical blanks since the program last fed the watchdog
	inputs [4]byte
	dir4   uint32 // the last way a four-way stick was pushed
	dirs   uint32
	dips   uint32

	rw    bool // reading (the 06XX's R/W line)
	rwb   bool // the same on Bosconian's video board
	cmd   [galChips]byte
	out   [galChips]byte
	saddr uint16 // the speech ROM's address

	snd  [32]byte
	acc  [3]uint32
	filt galFilter
	sum  float64
	nsum int

	earom galEAROM

	scroll  [4]uint16 // Xevious: background x, text x, background y, text y
	mapSel  [2]byte   // Xevious: the terrain map's address
	bscroll [2]byte
	radar   [16]byte
	starCtl byte // Bosconian
	starRun bool
	stars   galStars

	audio []byte
	pix   []byte
}

// Bits of latch.
const (
	galIRQ1 = 1 << iota
	galIRQ2
	galNMIOff
	galRun // the second and third CPUs and the custom chips out of reset
)

func newGalaga(rs Regions, dips uint32, board int) *galaga {
	g := &galaga{board: board, dips: dips, rom: newGalROM(rs, board)}
	for i, r := range [3]string{"maincpu", "sub", "sub2"} {
		g.cpu[i] = z80.New(&galBus{g, i, rs[r]})
		g.cpu[i].IRQData = 0xFF
	}
	for _, w := range galWiring[board] {
		for _, c := range w {
			if c != galNone {
				g.mcu[c] = mb88.New(rs[galChipROM[c]], &galMCUBus{g, c})
			}
		}
	}
	for i := range g.earom.Mem {
		g.earom.Mem[i] = 0xFF
	}
	g.filt.board = board
	g.reset()
	return g
}

// reset is power-on, and what the watchdog does. Memory stays.
func (g *galaga) reset() {
	for _, c := range g.cpu {
		c.Reset()
		c.IRQ, c.NMI = false, false
	}
	for _, m := range g.mcu {
		if m != nil {
			m.Reset()
		}
	}
	g.latch, g.video, g.dog = 0, 0, 0
	g.io = [2]gal06{}
	g.starRun = false
	g.stars.Reg = galStarSeed
	g.earom.control(0)
}

func (g *galaga) FrameRate() float64 { return float64(galClock) / galFrame }

// --- the memory map ---

func (b *galBus) Read(a uint16) byte {
	g := b.g
	switch {
	case a < 0x4000:
		if int(a) < len(b.rom) {
			return b.rom[a]
		}
		return 0xFF
	case a >= 0x6800 && a < 0x6808 && g.board != galDigDug:
		n := a & 7
		return byte(g.dips>>(8+n))&1 | byte(g.dips>>n)&1<<1
	case a >= 0x7000 && a < 0x7100:
		return g.ioRead(0)
	case a == 0x7100:
		return g.io[0].control
	case g.board == galBosco && a >= 0x9000 && a < 0x9100:
		return g.ioRead(1)
	case g.board == galBosco && a == 0x9100:
		return g.io[1].control
	case g.board == galXevious && a >= 0xF000:
		return g.terrain(a)
	case g.board == galDigDug && a >= 0xB800 && a < 0xB840:
		return g.earom.Data
	}
	if p := g.at(a); p != nil {
		return *p
	}
	return 0xFF
}

func (b *galBus) Write(a uint16, v byte) {
	g := b.g
	if p := g.at(a); p != nil {
		*p = v
		return
	}
	switch {
	case a < 0x6800:
		return
	case a < 0x6820:
		g.snd[a&31] = v & 15
		return
	case a < 0x6828:
		g.setLatch(a&7, v&1 != 0)
		return
	case a == 0x6830:
		g.dog = 0
		return
	case a >= 0x7000 && a < 0x7100:
		g.ioWrite(0, v)
		return
	case a == 0x7100:
		g.ioControl(0, v)
		return
	}
	switch g.board {
	case galBosco:
		switch {
		case a >= 0x9000 && a < 0x9100:
			g.ioWrite(1, v)
		case a == 0x9100:
			g.ioControl(1, v)
		case a >= 0x9800 && a < 0x9810:
			g.radar[a&15] = v
		case a == 0x9810:
			g.bscroll[0] = v
		case a == 0x9820:
			g.bscroll[1] = v
		case a == 0x9830:
			g.starCtl = v
		case a == 0x9840:
			g.starRun = true
		case a >= 0x9870 && a < 0x9878:
			g.setVideo(a&7, v)
		}
	case galGalaga, galDigDug:
		switch {
		case a >= 0xA000 && a < 0xA008:
			g.setVideo(a&7, v)
		case g.board == galDigDug && a >= 0xB800 && a < 0xB840:
			g.earom.Addr, g.earom.Data = byte(a&0x3F), v
		case g.board == galDigDug && a == 0xB840:
			g.earom.control(v)
		}
	case galXevious:
		switch {
		case a >= 0xD000 && a < 0xD080:
			if r := a >> 4 & 7; r < 4 {
				g.scroll[r] = uint16(v) | a&1<<8
			}
		case a >= 0xF000:
			g.mapSel[a&1] = v
		}
	}
}

func (b *galBus) In(uint16) byte   { return 0xFF }
func (b *galBus) Out(uint16, byte) {}

// at is the shared memory at a, or nil. Each board has its own pieces of
// 7800-CFFF.
func (g *galaga) at(a uint16) *byte {
	ok := false
	switch g.board {
	case galBosco:
		ok = a >= 0x7800 && a < 0x9000
	case galGalaga:
		ok = a >= 0x8000 && a < 0x8C00 || a >= 0x9000 && a < 0x9400 || a >= 0x9800 && a < 0x9C00
	case galDigDug:
		ok = a >= 0x8000 && a < 0x8C00 || a >= 0x9000 && a < 0x9400 || a >= 0x9800 && a < 0x9C00
	case galXevious:
		ok = a >= 0x7800 && a < 0x8800 || a >= 0x9000 && a < 0x9800 || a >= 0xA000 && a < 0xA800 || a >= 0xB000 && a < 0xD000
	}
	if !ok {
		return nil
	}
	return &g.ram[a-0x7800]
}

// mem is n bytes of the shared memory from address a.
func (g *galaga) mem(a, n int) []byte { return g.ram[a-0x7800 : a-0x7800+n] }

func (g *galaga) setLatch(n uint16, on bool) {
	was := g.latch
	g.latch &^= 1 << n
	if on {
		g.latch |= 1 << n
	}
	switch 1 << n {
	case galIRQ1:
		if !on {
			g.cpu[0].IRQ = false
		}
	case galIRQ2:
		if !on {
			g.cpu[1].IRQ = false
		}
	case galRun:
		if was&galRun != 0 && !on {
			g.cpu[1].Reset()
			g.cpu[2].Reset()
			g.cpu[1].NMI, g.cpu[2].NMI = false, false
			for _, c := range [4]int{gal51, gal54, gal50, gal53} {
				if g.mcu[c] != nil {
					g.mcu[c].Reset()
				}
			}
		}
	}
}

func (g *galaga) setVideo(n uint16, v byte) {
	was := g.video
	g.video = g.video&^(1<<n) | v&1<<n
	if g.board == galBosco && was&^g.video&0x80 != 0 {
		g.mcu[gal50b].Reset()
		g.mcu[gal52].Reset()
	}
}

// running is whether custom chip c is out of reset.
func (g *galaga) running(c int) bool {
	if c == gal50b || c == gal52 {
		return g.video&0x80 != 0
	}
	return g.latch&galRun != 0
}

// --- the 06XX ---

// period is the clocks between two edges of the strobe.
func (g *galaga) period(n int) uint64 {
	p := uint64(32)
	if n == 1 {
		p = 256
	}
	return p << (g.io[n].control >> 5)
}

func (g *galaga) ioRead(n int) byte {
	v := byte(0xFF)
	if g.io[n].control&0x10 == 0 {
		return 0
	}
	for i, c := range galWiring[g.board][n] {
		if g.io[n].control>>i&1 != 0 && c != galNone && c != gal52 && c != gal54 {
			v &= g.out[c]
		}
	}
	return v
}

func (g *galaga) ioWrite(n int, v byte) {
	if g.io[n].control&0x10 != 0 {
		return
	}
	for i, c := range galWiring[g.board][n] {
		if g.io[n].control>>i&1 == 0 || c == galNone {
			continue
		}
		if c == gal51 { // one latch both ways
			g.out[c] = v
		} else {
			g.cmd[c] = v
		}
	}
}

func (g *galaga) ioControl(n int, v byte) {
	x := &g.io[n]
	x.control = v
	if v&0xE0 == 0 {
		x.high, x.nmi, x.next = false, false, 0
		g.selects(n)
		return
	}
	if x.stretch = v&0x10 != 0; x.stretch {
		x.nmi = false
	}
	unit := uint64(64)
	if n == 1 {
		unit = 512
	}
	x.next = (g.clock/unit + 1) * unit
}

// edge is an edge of the 06XX's strobe.
func (g *galaga) edge(n int) {
	x := &g.io[n]
	x.high = !x.high
	if x.high {
		if r := x.control&0x10 != 0; n == 0 {
			g.rw = r
		} else {
			g.rwb = r
		}
	}
	nmi := x.high && !x.stretch
	if nmi && !x.nmi && (n == 0 || g.latch&galRun != 0) {
		g.cpu[n].NMI = true
	}
	x.nmi = nmi
	x.stretch = false
	g.selects(n)
	x.next += g.period(n)
}

// selects drives the chips' IRQ pins.
func (g *galaga) selects(n int) {
	for i, c := range galWiring[g.board][n] {
		if c != galNone && g.running(c) {
			g.mcu[c].SetIRQ(g.io[n].high && g.io[n].control>>i&1 != 0)
		}
	}
}

// --- the four-bit chips' pins ---

func (b *galMCUBus) In(port int) byte {
	g := b.g
	bit := func(on bool, n uint) byte {
		if on {
			return 1 << n
		}
		return 0
	}
	switch b.n {
	case gal51:
		if port == mb88.PortK {
			return g.out[gal51]&7 | bit(g.rw, 3)
		}
		if port >= mb88.PortR0 && port <= mb88.PortR3 {
			return g.inputs[port-mb88.PortR0]
		}
	case gal50, gal50b:
		switch port {
		case mb88.PortK:
			return g.cmd[b.n] >> 4
		case mb88.PortR0:
			return g.cmd[b.n] & 15
		case mb88.PortR2:
			if b.n == gal50 {
				return bit(g.rw, 0)
			}
			return bit(g.rwb, 0)
		}
	case gal52:
		switch port {
		case mb88.PortK:
			return g.cmd[gal52] & 15
		case mb88.PortR0:
			return g.speech() & 15
		case mb88.PortR1:
			return g.speech() >> 4
		}
	case gal53:
		if port == mb88.PortK {
			return g.latch >> 5 << 1
		}
		if port >= mb88.PortR0 && port <= mb88.PortR3 {
			return byte(g.dips>>(4*(port-mb88.PortR0))) & 15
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

func (b *galMCUBus) Out(port int, v byte) {
	g := b.g
	switch {
	case b.n == gal52:
		n := uint16(v & 15)
		switch port {
		case mb88.PortP:
			g.filt.Speech = v & 15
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
			g.filt.Noise[v>>4&1] = v & 15
		case mb88.PortR1:
			g.filt.Noise[2] = v & 15
		}
	case port == mb88.PortO: // a byte in two halves
		if v&0x10 != 0 {
			g.out[b.n] = g.out[b.n]&0x0F | v<<4
		} else {
			g.out[b.n] = g.out[b.n]&0xF0 | v&15
		}
	}
}

// speech is the byte of the speech ROMs that the 52XX addresses. Its top
// four address lines each enable a chip, when low.
func (g *galaga) speech() byte {
	for i := 0; i < 4; i++ {
		if g.saddr>>(12+i)&1 == 0 {
			if a := i<<12 | int(g.saddr&0xFFF); a < len(g.rom.speech) {
				return g.rom.speech[a]
			}
			break
		}
	}
	return 0xFF
}

// --- running ---

// controls sets the switches the 51XX reads, low when closed.
func (g *galaga) controls(in Input) {
	const ways = InUp | InDown | InLeft | InRight
	stick := func(p uint32) byte {
		b := byte(15)
		for i, w := range [4]uint32{InUp, InRight, InDown, InLeft} {
			if p&w != 0 {
				b &^= 1 << i
			}
		}
		return b
	}
	p1, p2 := in.P1&ways, in.P2&ways
	switch g.board {
	case galGalaga: // the stick only goes left and right
		p1 &= InLeft | InRight
		p2 &= InLeft | InRight
	case galDigDug: // a four-way stick: of two directions, the newer
		p1 = g.fourWay(p1)
	}
	open := func(on bool, n uint) byte {
		if on {
			return 0
		}
		return 1 << n
	}
	g.inputs = [4]byte{
		stick(p1), stick(p2),
		open(in.P1&InB1 != 0, 0) | open(in.P2&InB1 != 0, 1) | open(in.P1&InStart != 0, 2) | open(in.P2&InStart != 0, 3),
		open(in.Coin1, 0) | open(in.Coin2, 1) | open(in.Svc, 2) | open(in.Test, 3),
	}
	if g.board == galXevious { // the bomb buttons are among the DIP switches
		g.dips |= 0x1100
		if in.P1&InB2 != 0 {
			g.dips &^= 0x0100
		}
		if in.P2&InB2 != 0 {
			g.dips &^= 0x1000
		}
	}
}

func (g *galaga) fourWay(p uint32) uint32 {
	fresh := p &^ g.dirs
	g.dirs = p
	if fresh != 0 {
		g.dir4 = fresh & -fresh
	} else if p&g.dir4 == 0 {
		g.dir4 = p & -p
	}
	return g.dir4
}

// RunFrame runs from one vertical blank to the next.
func (g *galaga) RunFrame(in Input) {
	g.controls(in)
	first := 224 // the line the blank starts on
	if g.board == galBosco {
		first = 240
	}
	if g.latch&galIRQ1 != 0 {
		g.cpu[0].IRQ = true
	}
	if g.latch&galIRQ2 != 0 {
		g.cpu[1].IRQ = true
	}
	if g.running(gal51) {
		g.mcu[gal51].SetTC(false)
	}
	if g.dog++; g.dog > 8 && g.board != galDigDug {
		g.reset()
	}
	for t := 0; t < galFrame; t += galSlice {
		if t%galLine == 0 {
			switch line := (first + t/galLine) % 264; line {
			case 0:
				g.mcu[gal51].SetTC(true)
				g.starControls()
			case 64, 192:
				if g.latch&(galNMIOff|galRun) == galRun {
					g.cpu[2].NMI = true
				}
			}
		}
		g.slice()
		if t%32 != 0 { // 96 kHz
			g.sample()
		}
	}
	g.stars.frame(g.board)
}

func (g *galaga) slice() {
	for i, c := range g.cpu {
		if i > 0 && g.latch&galRun == 0 {
			g.debt[i] = 0
			continue
		}
		n := g.debt[i]
		for n < galSlice {
			n += c.Step()
			if i > 0 && g.latch&galRun == 0 {
				break
			}
		}
		g.debt[i] = n - galSlice
	}
	g.clock += galSlice
	for n := range g.io {
		for g.io[n].next != 0 && g.io[n].next <= g.clock {
			g.edge(n)
		}
	}
	for i, m := range g.mcu {
		if m == nil {
			continue
		}
		if !g.running(i) {
			g.mdebt[i] = 0
			continue
		}
		n := g.mdebt[i]
		for n < galSlice {
			n += m.Step() * galMCU
		}
		g.mdebt[i] = n - galSlice
	}
}

// --- sound ---

// sample is one of the waveform chip's 96,000 samples a second; three make
// one of ours.
func (g *galaga) sample() {
	out := 0
	for v := range g.acc {
		r := g.snd[v*5:]
		freq := uint32(r[0x11])<<4 | uint32(r[0x12])<<8 | uint32(r[0x13])<<12 | uint32(r[0x14])<<16
		if v == 0 {
			freq |= uint32(r[0x10])
		}
		vol := int(r[0x15])
		if vol == 0 || freq == 0 {
			continue
		}
		g.acc[v] = (g.acc[v] + freq) & 0xFFFFF
		out += (int(g.rom.wave[int(r[5]&7)<<5|int(g.acc[v]>>15)]&15) - 8) * vol
	}
	g.sum += float64(out)*48 + g.filt.step()
	if g.nsum++; g.nsum < 3 {
		return
	}
	s := uint16(int16(max(-32768, min(32767, g.sum*0.3))))
	g.sum, g.nsum = 0, 0
	g.audio = binary.LittleEndian.AppendUint16(g.audio, s)
	g.audio = binary.LittleEndian.AppendUint16(g.audio, s)
}

func (g *galaga) TakeAudio() []byte {
	a := g.audio
	g.audio = nil
	return a
}

// --- Dig Dug's high scores ---

// galEAROM is an ER2055: 64 bytes that stay with the power off, erased and
// then written a byte at a time.
type galEAROM struct {
	Mem        [64]byte
	Addr, Data byte
	Ctl        byte
	Changed    bool
}

// control sets the chip's pins: bit 0 its clock, 1 and 2 what to do, 3
// selects it.
func (e *galEAROM) control(v byte) {
	was := e.Ctl
	e.Ctl = v & 15
	if v&8 == 0 {
		return
	}
	if (was^v)&0x0E != 0 {
		e.act()
	}
	if was&1 != 0 && v&1 == 0 {
		if v&2 == 0 {
			e.Data = e.Mem[e.Addr]
		}
		e.act()
	}
}

func (e *galEAROM) act() {
	old := e.Mem[e.Addr]
	switch e.Ctl & 6 {
	case 2: // write: only ones can become zeros
		e.Mem[e.Addr] &= e.Data
	case 6:
		e.Mem[e.Addr] = 0xFF
	}
	if e.Mem[e.Addr] != old {
		e.Changed = true
	}
}

// galDigDugBoard is the board with that chip on it.
type galDigDugBoard struct{ *galaga }

func (g galDigDugBoard) NVRAM() ([]byte, bool) {
	c := g.earom.Changed
	g.earom.Changed = false
	return g.earom.Mem[:], c
}

func (g galDigDugBoard) SetNVRAM(b []byte) {
	if len(b) == len(g.earom.Mem) {
		copy(g.earom.Mem[:], b)
	}
}

// --- Xevious's terrain ---

// terrain looks up the ground under a point: a map of 16-tile blocks, each
// possibly mirrored, then the block's tiles and their attributes.
func (g *galaga) terrain(a uint16) byte {
	m := g.rom.terrain
	at := int(g.mapSel[1]&0x7E)<<6 | int(g.mapSel[0]>>1)
	block := int(m[at>>1])
	if at&1 != 0 {
		block >>= 4
	}
	block = block&15<<8 | int(m[0x1000+at])
	t := block&0x1FF<<2 | int(g.mapSel[1]&1)<<1 | int(g.mapSel[0]&1)
	if block&0x400 != 0 {
		t ^= 1
	}
	if block&0x200 != 0 {
		t ^= 2
	}
	if a&1 != 0 {
		return m[0x3000|0x800|t]
	}
	v := m[0x3000|t]
	v = v&0x3F | v>>1&0x40 | v<<1&0x80
	if block&0x400 != 0 {
		v ^= 0x40
	}
	if block&0x200 != 0 {
		v ^= 0x80
	}
	return v
}
