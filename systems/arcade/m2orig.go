package arcade

import (
	"leapemu/core/m68k"
	"leapemu/core/multipcm"
	"leapemu/core/ym3438"
)

// The original Model 2 (1993-1994) is Model 2A's processors with two of
// Model 1's boards in place of the later I/O chip and sound board.

// m1Control stands in for Model 1's control board, whose Z80 reads the
// controls and the settings EEPROM and leaves them in memory that it
// shares with the i960. Its program isn't in the games' sets, so what it
// leaves is written here once a frame: the analog inputs from byte 0, the
// switches from 8 and the EEPROM's 128 bytes from 0x100.
type m1Control struct {
	ram   []byte
	awake bool // the EEPROM has been read
}

// controlBoard does the board's work.
func (g *model2) controlBoard() {
	c := g.ctl
	settings := c.ram[0x100:]
	for i := range g.eeprom.Mem {
		if c.awake {
			g.eeprom.Mem[i] = uint16(settings[2*i])<<8 | uint16(settings[2*i+1])
		} else {
			settings[2*i], settings[2*i+1] = uint8(g.eeprom.Mem[i]>>8), uint8(g.eeprom.Mem[i])
		}
	}
	c.awake = true
	an := g.cab.analog(&g.panel)
	copy(c.ram, an[:])
	if g.cab.guns != nil {
		// Where Virtua Cop's board leaves the guns is a guess, until its
		// program has been seen reading them: in the order the board's own
		// chip has them, and then whether each is off the screen.
		for i := uint8(0); i < 8; i++ {
			g.gunMux = i
			c.ram[i] = g.gunRead()
		}
		g.gunMux = 8
		c.ram[0x0B] = g.gunRead()
	}
	for n := uint32(1); n <= 3; n++ {
		c.ram[7+n] = g.cabInput(n)
	}
	c.ram[0x0E] = 0xF7 // the board's state, which the games wait for
	c.ram[0x21] = 0x40
}

// useModel1Boards makes a Model 2A an original Model 2.
func (g *model2) useModel1Boards(rs Regions) {
	g.ctl = &m1Control{ram: make([]byte, 0x800)}
	g.snd, g.m1snd = nil, newM1Sound(rs["sndcpu"], rs["pcm1"], rs["pcm2"])
}

// m1sound is Model 1's sound board: a 68000 at 10 MHz with a YM3438 at
// 8 MHz and two MultiPCMs at 10 MHz, each with 4 MB of samples.
//
// 68000 map: 000000 program ROM (its upper half again at 080000), C20000
// the i8251 from the main board, C40000 and C60000 the MultiPCMs and
// C50000 and C70000 their banks, D00000 the YM3438, F00000 RAM. The chips
// are on odd addresses.
type m1sound struct {
	cpu  *m68k.CPU
	ram  []byte
	prog []byte
	pcm  [2]*m1pcm
	fm   *ym3438.Chip

	in     []byte // bytes on their way from the main board
	inHold int    // until the next can arrive, in steps
	got    uint8  // the byte that has arrived
	full   bool   // and hasn't been read
	reply  []byte // bytes to the main board

	uartMode bool
	debt     int
	fmPos    int
	was, now [2]int32 // the YM3438's last two samples
	out      []int32
	frac     float64
}

type m1pcm struct {
	chip *multipcm.Chip
	rom  []byte
	bank uint32
}

const (
	m1SndClock = 10000000
	m1SndRate  = float64(m1SndClock) / multipcm.Clocks
	m1ByteTime = 14 // steps a byte takes at 31250 baud
)

func newM1Sound(prog, pcm1, pcm2 []byte) *m1sound {
	s := &m1sound{prog: prog, ram: make([]byte, 0x10000), fm: ym3438.New(), uartMode: true}
	for i, rom := range [][]byte{pcm1, pcm2} {
		p := &m1pcm{rom: rom}
		p.chip = multipcm.New(p.read)
		s.pcm[i] = p
	}
	s.cpu = m68k.New(s)
	s.cpu.Ack = func(int) int { return -1 }
	s.cpu.Reset()
	return s
}

// read is the samples as a MultiPCM sees them: the first megabyte, then
// the one its bank picks.
func (p *m1pcm) read(a uint32) uint8 {
	switch {
	case a >= 0x200000:
		return 0
	case a >= 0x100000:
		a = a&0xFFFFF | p.bank<<20
	}
	if int(a) < len(p.rom) {
		return p.rom[a]
	}
	return 0
}

func (s *m1sound) Read8(a uint32) uint8 {
	a &= 0xFFFFFF
	switch {
	case a < 0x40000:
	case a >= 0x80000 && a < 0xA0000:
		a -= 0x60000
	case a >= 0xF00000 && a < 0xF10000:
		return s.ram[a&0xFFFF]
	case a == 0xC20001:
		s.full = false
		s.cpu.IPL = 0
		return s.got
	case a == 0xC20003: // ready to send, and whether a byte has come
		return 0x85 | m2Bit(s.full, 1)
	case a >= 0xD00000 && a < 0xD00008 && a&1 != 0:
		return s.fm.Read(a >> 1 & 3)
	default:
		return 0
	}
	if int(a) < len(s.prog) {
		return s.prog[a]
	}
	return 0xFF
}

func (s *m1sound) Read16(a uint32) uint16 {
	return uint16(s.Read8(a))<<8 | uint16(s.Read8(a+1))
}

func (s *m1sound) Write8(a uint32, v uint8) {
	a &= 0xFFFFFF
	if a >= 0xF00000 && a < 0xF10000 {
		s.ram[a&0xFFFF] = v
		return
	}
	if a&1 == 0 {
		return
	}
	switch {
	case a == 0xC20001:
		if len(s.reply) < 64 {
			s.reply = append(s.reply, v)
		}
	case a == 0xC20003:
		s.uartMode = !s.uartMode && v&0x40 != 0
	case a >= 0xC40000 && a < 0xC40008:
		s.pcm[0].chip.Write(a>>1&3, v)
	case a == 0xC50001:
		s.pcm[0].bank = uint32(v & 3)
	case a >= 0xC60000 && a < 0xC60008:
		s.pcm[1].chip.Write(a>>1&3, v)
	case a == 0xC70001:
		s.pcm[1].bank = uint32(v & 3)
	case a >= 0xD00000 && a < 0xD00008:
		s.fm.Write(a>>1&3, v)
	}
}

func (s *m1sound) Write16(a uint32, v uint16) {
	s.Write8(a, uint8(v>>8))
	s.Write8(a+1, uint8(v))
}

func (s *m1sound) midi(b byte) { s.in = append(s.in, b) }

// run makes n of the MultiPCMs' samples, running the 68000 between them.
func (s *m1sound) run(n int) {
	for ; n > 0; n-- {
		if s.inHold > 0 {
			s.inHold--
		} else if len(s.in) > 0 && !s.full {
			s.got, s.full = s.in[0], true
			s.in = s.in[1:]
			s.inHold = m1ByteTime
			s.cpu.IPL = 2
		}
		budget := multipcm.Clocks - s.debt
		ran := 0
		for ran < budget {
			ran += s.cpu.Step()
		}
		s.debt = ran - budget

		// the YM3438 makes 56 samples to their 45
		s.fmPos += 56
		for s.fmPos >= 45 {
			s.fmPos -= 45
			s.fm.Step()
			s.was, s.now = s.now, [2]int32{s.fm.Left, s.fm.Right}
		}
		a, b := s.pcm[0].chip, s.pcm[1].chip
		a.Step()
		b.Step()
		mix := func(p, q int32, side int) int32 {
			fm := (s.was[side]*int32(45-s.fmPos) + s.now[side]*int32(s.fmPos)) / 45
			return (p+q)/2 + fm*3/10
		}
		s.out = append(s.out, mix(a.Left, b.Left, 0), mix(a.Right, b.Right, 1))
	}
}

// take returns the sound made since the last call at 32 kHz, 16-bit
// stereo little-endian.
func (s *m1sound) take() []byte {
	const step = m1SndRate / 32000
	var out []byte
	for ; int(s.frac)+1 < len(s.out)/2; s.frac += step {
		i := int(s.frac)
		f := s.frac - float64(i)
		for side := range 2 {
			v := float64(s.out[2*i+side])*(1-f) + float64(s.out[2*i+2+side])*f
			w := int16(min(max(v, -32768), 32767))
			out = append(out, byte(w), byte(w>>8))
		}
	}
	used := min(int(s.frac), len(s.out)/2)
	s.frac -= float64(used)
	s.out = append(s.out[:0], s.out[2*used:]...)
	return out
}
