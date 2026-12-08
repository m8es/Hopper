package pixter

// Sound. Timers 1 and 2 run as PWM units with a period of 128 (CMP1),
// their duty in CMP0; they feed the amplifier's two inputs, so the
// output is unit 1 minus unit 2 (the firmware drives one at a time, the
// other off). An 8 kHz timer interrupt updates them.
//
// Music comes from two melody chips, each told what to play over a
// clock and a data line (both idle low): after at least 20 ms idle,
// data goes high 16 ms and low 16 ms, then each bit (most significant
// first) is put on data with an 8 ms clock pulse and 8 ms of both low.
// The command is loop (1 bit), volume (2 bits, 0 quietest) and the
// melody number in the rest; the largest number stops. The chip in the
// console listens on PF0 (clock) and PF2 (data) and reports playing on
// PF1; the cartridge's on PD0/PD1, reporting on PF6. The melodies come
// with the dumps (.pci) as 8-bit samples at 22050 Hz (they read as
// signed: silence is 0 with -1 and 1 around it).

// OutRate is the sample rate of PCM.
const OutRate = 22050

// SysClk is the LH75411's system clock: the firmware's 8 kHz sound tick
// is timer 0 at /16 with a compare of 403.
const SysClk = 51712000

// Tunes are a melody chip's recordings.
type Tunes interface {
	Len() int
	Size(i int) int      // samples in recording i (0 where absent)
	At(i, pos int) uint8 // one sample
}

// MemTunes are recordings held in memory.
type MemTunes [][]byte

func (t MemTunes) Len() int            { return len(t) }
func (t MemTunes) Size(i int) int      { return len(t[i]) }
func (t MemTunes) At(i, pos int) uint8 { return t[i][pos] }

type melodyChip struct {
	tunes Tunes
	msT   uint64 // clock ticks in a millisecond (0: the Pixter Color's)

	clk, data bool
	lastEdge  uint64 // system clock of the last line change
	riseAt    uint64 // when data last went high with the clock low
	inCmd     bool
	bits      int
	cmd       uint32
	cmdDone   uint64 // clock at which an unfinished command times out

	cur  int // the melody playing, plus 1 (0: none)
	pos  int
	loop bool
	vol  int32
}

const (
	ms = SysClk / 1000
)

func (c *melodyChip) ms() uint64 {
	if c.msT != 0 {
		return c.msT
	}
	return ms
}

// lines takes the chip's two input lines at system clock now.
func (c *melodyChip) lines(now uint64, clk, data bool) {
	ms := c.ms()
	c.finish(now)
	if data && !c.data && !clk {
		c.riseAt = now
	}
	if !data && c.data && !clk && !c.clk && c.riseAt != 0 && now-c.riseAt >= 10*ms {
		// The start pulse: a long data high with the clock low.
		c.inCmd, c.bits, c.cmd = true, 0, 0
		c.riseAt = 0
	}
	if clk && !c.clk && c.inCmd {
		c.cmd = c.cmd<<1 | b2u(data)
		c.bits++
		c.cmdDone = now + 24*c.ms()
	}
	c.clk, c.data = clk, data
}

// finish ends a command when its clock has stopped.
func (c *melodyChip) finish(now uint64) {
	if !c.inCmd || c.bits == 0 || now < c.cmdDone {
		return
	}
	c.inCmd = false
	n := c.bits
	if n < 4 {
		return
	}
	idx := int(c.cmd & (1<<(n-3) - 1))
	if idx == 1<<(n-3)-1 || c.tunes == nil || idx >= c.tunes.Len() || c.tunes.Size(idx) == 0 {
		c.cur = 0
		return
	}
	c.cur, c.pos = idx+1, 0
	c.loop = c.cmd>>(n-1)&1 != 0
	c.vol = int32(c.cmd>>(n-3)&3) + 1
}

func (c *melodyChip) playing() bool { return c.cur != 0 }

// next gives the next output sample (signed, about +-127*4).
func (c *melodyChip) next() int32 {
	if c.cur == 0 || c.tunes == nil || c.cur > c.tunes.Len() {
		c.cur = 0
		return 0
	}
	size := c.tunes.Size(c.cur - 1)
	if size == 0 {
		c.cur = 0
		return 0
	}
	if c.pos >= size {
		c.pos = 0
	}
	v := int32(int8(c.tunes.At(c.cur-1, c.pos))) * c.vol
	c.pos++
	if c.pos >= size {
		if c.loop {
			c.pos = 0
		} else {
			c.cur = 0
		}
	}
	return v
}

func b2u(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

type sound struct {
	clk      uint64 // system clocks run
	acc      int64  // PWM level times clocks, this sample so far
	accClk   uint64
	nextSamp uint64 // clock of the next output sample (in 1/OutRate units of clk*OutRate)
	pcm      []int16
	inner    melodyChip
	cart     melodyChip
}

// PCM takes the samples made since the last call.
func (m *Color) PCM() []int16 {
	p := m.snd.pcm
	m.snd.pcm = m.snd.pcm[:0:0]
	return p
}

// pwmLevel is the output now: unit 1's duty minus unit 2's, -128..128.
func (m *Color) pwmLevel() int64 {
	return pwmDuty(&m.tm.t[1]) - pwmDuty(&m.tm.t[2])
}

func pwmDuty(t *ctimer) int64 {
	if t.ctrl&(1<<14) == 0 || t.ctrl&2 == 0 || t.cmp1 == 0 {
		return 0
	}
	if t.cmp0 >= t.cmp1 {
		return 0
	}
	return int64(t.cmp0+1) * 128 / int64(t.cmp1+1)
}

// soundAdvance moves sound time on by clk system clocks.
func (m *Color) soundAdvance(clk uint64) {
	s := &m.snd
	lvl := m.pwmLevel()
	for clk > 0 {
		// Clocks to the next sample boundary.
		end := (s.nextSamp + 1) * SysClk / OutRate
		d := end - s.clk
		if d > clk {
			s.clk += clk
			s.acc += lvl * int64(clk)
			s.accClk += clk
			return
		}
		s.clk += d
		clk -= d
		s.acc += lvl * int64(d)
		s.accClk += d
		s.nextSamp++
		v := int32(0)
		if s.accClk > 0 {
			v = int32(s.acc * 160 / int64(s.accClk)) // +-128 -> about +-20000
		}
		s.acc, s.accClk = 0, 0
		v += (s.inner.next() + s.cart.next()) * 16
		if v > 32767 {
			v = 32767
		} else if v < -32768 {
			v = -32768
		}
		if len(s.pcm) < OutRate { // a second's worth when nobody is taking them
			s.pcm = append(s.pcm, int16(v))
		}
	}
}

// melodyLines passes the melody chips' lines after a GPIO change.
func (m *Color) melodyLines() {
	d := m.level(gpio1B)
	f := m.level(gpio2B)
	m.snd.cart.lines(m.snd.clk, d&1 != 0, d&2 != 0)
	m.snd.inner.lines(m.snd.clk, f&1 != 0, f&4 != 0)
}

// SetMelodies gives the console's and the cartridge's melodies.
func (m *Color) SetMelodies(console, cart Tunes) {
	m.snd.inner.tunes, m.snd.cart.tunes = console, cart
}
