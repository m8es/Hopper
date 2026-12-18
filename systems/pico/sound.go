package pico

// PSG is the SN76489-style tone generator: three square-wave channels and
// a noise channel, 4-bit attenuation each, clocked at 3.58 MHz / 16.
type PSG struct {
	tone    [3]uint16
	vol     [4]uint8
	noise   uint8
	latch   uint8
	count   [4]int32
	out     [4]bool
	lfsr    uint16
	frac    int64
	samples []int16
}

const psgClock = 3579545 / 16

var psgVol = func() [16]int32 {
	var t [16]int32
	v := 4096.0
	for i := 0; i < 15; i++ {
		t[i] = int32(v)
		v /= 1.2589 // 2 dB a step
	}
	return t
}()

func (p *PSG) reset() {
	*p = PSG{lfsr: 0x8000, vol: [4]uint8{15, 15, 15, 15}}
}

func (p *PSG) write(v uint8) {
	if v&0x80 != 0 {
		p.latch = v >> 4 & 7
		ch := p.latch >> 1
		if p.latch&1 != 0 {
			p.vol[ch] = v & 15
			return
		}
		if ch == 3 {
			p.noise = v & 7
			p.lfsr = 0x8000
			return
		}
		p.tone[ch] = p.tone[ch]&0x3F0 | uint16(v&15)
		return
	}
	ch := p.latch >> 1
	if p.latch&1 != 0 {
		p.vol[ch] = v & 15
		return
	}
	if ch == 3 {
		p.noise = v & 7
		p.lfsr = 0x8000
		return
	}
	p.tone[ch] = p.tone[ch]&15 | uint16(v&0x3F)<<4
}

// run makes the samples for clk 68000 clocks.
func (p *PSG) run(clk int) {
	p.frac += int64(clk) * AudioRate
	n := p.frac / CPUHz
	p.frac %= CPUHz
	step := int32(psgClock / AudioRate) // tone ticks a sample (about 7)
	for i := int64(0); i < n; i++ {
		var s int32
		for ch := 0; ch < 3; ch++ {
			per := int32(p.tone[ch])
			if per < 2 {
				p.out[ch] = true
			} else {
				p.count[ch] -= step
				for p.count[ch] <= 0 {
					p.count[ch] += per
					p.out[ch] = !p.out[ch]
				}
			}
			if p.out[ch] {
				s += psgVol[p.vol[ch]]
			} else {
				s -= psgVol[p.vol[ch]]
			}
		}
		// noise
		var per int32
		switch p.noise & 3 {
		case 0:
			per = 0x10
		case 1:
			per = 0x20
		case 2:
			per = 0x40
		default:
			per = int32(p.tone[2])
		}
		if per < 1 {
			per = 1
		}
		p.count[3] -= step
		for p.count[3] <= 0 {
			p.count[3] += per
			p.out[3] = !p.out[3]
			if p.out[3] {
				var fb uint16
				if p.noise&4 != 0 { // white: taps 0 and 3
					fb = (p.lfsr ^ p.lfsr>>3) & 1
				} else {
					fb = p.lfsr & 1
				}
				p.lfsr = p.lfsr>>1 | fb<<15
			}
		}
		if p.lfsr&1 != 0 {
			s += psgVol[p.vol[3]]
		} else {
			s -= psgVol[p.vol[3]]
		}
		p.samples = append(p.samples, int16(s/2))
	}
}

func (p *PSG) take() []int16 {
	s := p.samples
	p.samples = nil
	return s
}

// ADPCM is the Pico's speech chip, a NEC uPD7759 driven in slave mode:
// the game writes its command stream a word (two bytes, high first) at a
// time into a FIFO of 63 bytes at 0x800010, and reading 0x800010 gives the
// room left in bytes (games mask it to 6 bits; Sesame Street takes 56 or
// more, under 8 bytes left, as the sound having run dry and starts it
// again). The control word at 0x800012: bit 15 empties the FIFO, bit 14
// (with the FIFO under half full) asks for interrupt level 3 so the game
// tops it up, bit 11 is the chip's reset line (0 holds it in reset); the
// low three bits are a level the games work out from their volume
// setting. Reading 0x800012 gives the control bits with bit 15 set while
// the chip is busy.
//
// The stream is the uPD7759's: command bytes, each followed by its
// samples as 4-bit ADPCM nibbles (high nibble first):
//
//	00000000                  end of the sound
//	00dddddd                  silence (d units, taken as 1 ms each)
//	01ffffff                  256 nibbles follow
//	10ffffff nnnnnnnn         n+1 nibbles follow
//	11---rrr --ffffff nnnnnnnn n+1 nibbles follow, played r+1 times
//
// f sets the sample rate: the 640 kHz clock over 4(f+1) (Lion King's
// speech uses f = 28, about 5.5 kHz); 0xFF is a start or end marker. Each
// nibble adds a step from a 16x16 table, chosen by the nibble and a 4-bit
// state that the nibble then moves up or down, to a 9-bit sample.
type ADPCM struct {
	ctrl  uint16
	fifo  []byte // bytes waiting
	phase int64  // output clock against the chip's rate
	frac  int64  // CPU clocks not yet turned into output samples
	value int32  // the 9-bit sample
	state int32  // 0-15
	busy  bool   // between a sound's first command and its end

	// the command being read
	cmd  []byte
	want int // bytes the command has in all

	// the block being played
	block   []byte // its bytes so far (kept for repeats)
	nibbles int    // nibbles in it
	pos     int    // the next nibble
	repeat  int    // times left to play it again
	silence int    // samples of silence left
	div     byte   // the rate divider of the block playing

	samples []int16
}

const (
	adpcmFIFO = 0x3F // bytes the FIFO holds
	adpcmLow  = 32   // below this many bytes the chip asks for more
)

var adpcmStep = [16][16]int32{
	{0, 0, 1, 2, 3, 5, 7, 10, 0, 0, -1, -2, -3, -5, -7, -10},
	{0, 1, 2, 3, 4, 6, 8, 13, 0, -1, -2, -3, -4, -6, -8, -13},
	{0, 1, 2, 4, 5, 7, 10, 15, 0, -1, -2, -4, -5, -7, -10, -15},
	{0, 1, 3, 4, 6, 9, 13, 19, 0, -1, -3, -4, -6, -9, -13, -19},
	{0, 2, 3, 5, 8, 11, 15, 23, 0, -2, -3, -5, -8, -11, -15, -23},
	{0, 2, 4, 7, 10, 14, 19, 29, 0, -2, -4, -7, -10, -14, -19, -29},
	{0, 3, 5, 8, 12, 16, 22, 33, 0, -3, -5, -8, -12, -16, -22, -33},
	{1, 4, 7, 10, 15, 20, 29, 43, -1, -4, -7, -10, -15, -20, -29, -43},
	{1, 4, 8, 13, 18, 25, 35, 53, -1, -4, -8, -13, -18, -25, -35, -53},
	{1, 6, 10, 16, 22, 31, 43, 64, -1, -6, -10, -16, -22, -31, -43, -64},
	{2, 7, 12, 19, 27, 37, 51, 76, -2, -7, -12, -19, -27, -37, -51, -76},
	{2, 9, 16, 24, 34, 46, 64, 96, -2, -9, -16, -24, -34, -46, -64, -96},
	{3, 11, 19, 29, 41, 57, 79, 117, -3, -11, -19, -29, -41, -57, -79, -117},
	{4, 13, 24, 36, 50, 69, 96, 143, -4, -13, -24, -36, -50, -69, -96, -143},
	{4, 16, 29, 44, 62, 85, 118, 175, -4, -16, -29, -44, -62, -85, -118, -175},
	{6, 20, 36, 54, 76, 104, 144, 214, -6, -20, -36, -54, -76, -104, -144, -214},
}

var adpcmState = [16]int32{-1, -1, 0, 0, 1, 2, 2, 3, -1, -1, 0, 0, 1, 2, 2, 3}

func (a *ADPCM) reset() { *a = ADPCM{} }

func (a *ADPCM) data(v uint16) {
	for _, b := range [2]byte{byte(v >> 8), byte(v)} {
		if len(a.fifo) < adpcmFIFO {
			a.fifo = append(a.fifo, b)
		}
	}
}

func (a *ADPCM) control(v uint16) {
	if v&0x8000 != 0 {
		a.fifo = a.fifo[:0] // empties the FIFO
	}
	if v&0x0800 == 0 { // the chip held in reset
		a.stop()
		a.value, a.state = 0, 0
	}
	a.ctrl = v
}

func (a *ADPCM) stop() {
	a.cmd, a.want = a.cmd[:0], 0
	a.block, a.nibbles, a.pos, a.repeat, a.silence = a.block[:0], 0, 0, 0, 0
	a.busy = false
}

// fill is what reading 0x800010 gives: the room left in the FIFO, in
// bytes (games mask it to 6 bits, and some take 56 or more, under 8 bytes
// left, as the sound having run dry and start it again).
func (a *ADPCM) fill() uint16 { return uint16(adpcmFIFO - len(a.fifo)) }

// status is what reading 0x800012 gives: the control bits, with bit 15
// set while the chip is busy.
func (a *ADPCM) status() uint16 {
	s := a.ctrl &^ 0x8000
	if a.busy || len(a.fifo) > 0 {
		s |= 0x8000
	}
	return s
}

// irq is the level 3 request: enabled, and the FIFO running low.
func (a *ADPCM) irq() bool { return a.ctrl&0x4000 != 0 && len(a.fifo) < adpcmLow }

func (a *ADPCM) take() []int16 { s := a.samples; a.samples = nil; return s }

func (a *ADPCM) rate() int64 {
	return ADPCMClock / (4 * (int64(a.div) + 1))
}

// ADPCMClock is the speech chip's clock (the uPD7759's usual 640 kHz).
var ADPCMClock int64 = 640000

func (a *ADPCM) pop() (byte, bool) {
	if len(a.fifo) == 0 {
		return 0, false
	}
	b := a.fifo[0]
	a.fifo = a.fifo[1:]
	return b, true
}

// tick runs the chip for one of its samples, reading commands and data
// from the FIFO as it needs them (it waits, holding its output, while
// the FIFO is empty).
func (a *ADPCM) tick() {
	for {
		if a.silence > 0 {
			a.silence--
			return
		}
		if a.pos < a.nibbles {
			i := a.pos / 2
			if i >= len(a.block) {
				b, ok := a.pop()
				if !ok {
					return
				}
				a.block = append(a.block, b)
			}
			n := a.block[i] >> 4
			if a.pos&1 != 0 {
				n = a.block[i] & 15
			}
			a.pos++
			a.value = max(-256, min(255, a.value+adpcmStep[a.state][n]))
			a.state = max(0, min(15, a.state+adpcmState[n]))
			if a.pos == a.nibbles {
				if a.repeat > 0 {
					a.repeat--
					a.pos = 0
				} else {
					a.block, a.nibbles, a.pos = a.block[:0], 0, 0
				}
			}
			return
		}
		b, ok := a.pop()
		if !ok {
			return
		}
		a.command(b)
	}
}

// command takes a byte of a command.
func (a *ADPCM) command(b byte) {
	if len(a.cmd) == 0 {
		switch {
		case b == 0xFF: // start or end marker
			a.busy = true
			return
		case b == 0: // end of the sound
			a.busy = false
			return
		}
		a.busy = true
		switch b >> 6 {
		case 0: // silence
			a.silence = int(b&0x3F) * int(a.rate()) / 1000
			return
		case 1: // 256 nibbles
			a.nibbles, a.pos, a.repeat, a.div = 256, 0, 0, b&0x3F
			return
		case 2:
			a.want = 2
		case 3:
			a.want = 3
		}
	}
	a.cmd = append(a.cmd, b)
	if len(a.cmd) < a.want {
		return
	}
	a.nibbles, a.pos, a.repeat = int(a.cmd[a.want-1])+1, 0, 0
	a.div = a.cmd[a.want-2] & 0x3F
	if a.want == 3 {
		a.repeat = int(a.cmd[0] & 7)
	}
	a.cmd, a.want = a.cmd[:0], 0
}

// run makes the sound for clk 68000 clocks at AudioRate, running the chip
// at its own rate.
func (a *ADPCM) run(clk int) {
	a.frac += int64(clk) * AudioRate
	n := a.frac / CPUHz
	a.frac %= CPUHz
	r := a.rate()
	for i := int64(0); i < n; i++ {
		a.phase += r
		for a.phase >= AudioRate {
			a.phase -= AudioRate
			a.tick()
		}
		a.samples = append(a.samples, int16(a.value<<6))
	}
}
