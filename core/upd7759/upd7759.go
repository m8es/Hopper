// Package upd7759 is NEC's uPD7759 speech chip in its slave mode, where it
// has no ROM of its own: a processor hands it the ADPCM data byte by byte,
// each time the chip asks. Written from the public descriptions of the chip
// and its measured timing.
package upd7759

// steps holds, for each of the 16 step sizes, what the low three bits of a
// sample add; bit 3 is the sign.
var steps = [16][8]int32{
	{0, 0, 1, 2, 3, 5, 7, 10},
	{0, 1, 2, 3, 4, 6, 8, 13},
	{0, 1, 2, 4, 5, 7, 10, 15},
	{0, 1, 3, 4, 6, 9, 13, 19},
	{0, 2, 3, 5, 8, 11, 15, 23},
	{0, 2, 4, 7, 10, 14, 19, 29},
	{0, 3, 5, 8, 12, 16, 22, 33},
	{1, 4, 7, 10, 15, 20, 29, 43},
	{1, 4, 8, 13, 18, 25, 35, 53},
	{1, 6, 10, 16, 22, 31, 43, 64},
	{2, 7, 12, 19, 27, 37, 51, 76},
	{2, 9, 16, 24, 34, 46, 64, 96},
	{3, 11, 19, 29, 41, 57, 79, 117},
	{4, 13, 24, 36, 50, 69, 96, 143},
	{4, 16, 29, 44, 62, 85, 118, 175},
	{6, 20, 36, 54, 76, 104, 144, 214},
}

// moves is how a sample changes the step size.
var moves = [8]int{-1, -1, 0, 0, 1, 2, 2, 3}

type phase uint8

const (
	idle   phase = iota
	first        // asks for the first byte
	count        // which is the number of the last sample
	skip         // three bytes that only matter with a ROM
	skip2        // the second
	skip3        // the third
	skip4        // and one more
	header       // a block's header
	length       // the number of its samples
	high         // a byte's first sample
	low          // and its second
)

// preface is, for the bytes before the first block, how long the chip waits
// for the next one, and what that is.
var preface = map[phase]struct {
	wait int
	next phase
}{
	first: {44, count},
	count: {28, skip},
	skip:  {32, skip2},
	skip2: {44, skip3},
	skip3: {36, skip4},
	skip4: {36, header},
}

// Chip is one uPD7759.
type Chip struct {
	// Sample is the converter's level: about 9 bits, signed.
	Sample int32
	// Asked is set each time the chip asks for a byte; whoever answers
	// clears it.
	Asked bool

	in      byte
	held    bool // the reset pin is low
	started bool // the MD pin is low

	state  phase
	left   int // clocks to the next step
	nibble int // samples left in the block
	data   byte
	rate   int
	step   int
	valid  bool // a block has been played
}

// New makes a chip that waits.
func New() *Chip { return &Chip{} }

// Busy is whether it speaks.
func (c *Chip) Busy() bool { return c.state != idle }

// Write puts a byte on its input.
func (c *Chip) Write(b byte) { c.in = b }

// SetReset is the RESET pin, low or not.
func (c *Chip) SetReset(low bool) {
	if low && !c.held {
		*c = Chip{in: c.in, started: c.started}
	}
	c.held = low
}

// SetMD is the MD pin: its fall starts the chip.
func (c *Chip) SetMD(low bool) {
	if low && !c.started && !c.held && c.state == idle {
		c.state, c.left = first, 70
	}
	c.started = low
}

// Run lets n of the chip's clocks (640 kHz) go by.
func (c *Chip) Run(n int) {
	for c.state != idle && n >= c.left {
		n -= c.left
		c.advance()
	}
	if c.state != idle {
		c.left -= n
	}
}

func (c *Chip) advance() {
	if p, ok := preface[c.state]; ok {
		c.Asked = true
		c.left, c.state = p.wait, p.next
		c.valid = false
		return
	}
	const soon = 36
	switch c.state {
	case header:
		h := c.in
		c.Asked = true
		c.left = soon
		c.rate = int(h&0x3F) + 1
		switch h >> 6 {
		case 0: // silence, or the end
			c.left = 1024 * c.rate
			c.Sample, c.step = 0, 0
			if h == 0 && c.valid {
				c.state = idle
			}
		case 1:
			c.nibble, c.state = 256, high
		case 2:
			c.state = length
		} // 3 repeats blocks, which is for a ROM: here it is one byte more
		c.valid = c.valid || h != 0
	case length:
		c.Asked = true
		c.nibble = int(c.in) + 1
		c.left, c.state = soon, high
	case high:
		c.Asked = true
		c.data = c.in
		c.sample(c.data>>4, low)
	case low:
		c.sample(c.data&15, high)
	}
}

func (c *Chip) sample(v byte, next phase) {
	d := steps[c.step][v&7]
	if v&8 != 0 {
		d = -d
	}
	c.Sample += d
	c.step = min(max(c.step+moves[v&7], 0), 15)
	c.left = 4 * c.rate
	if c.nibble--; c.nibble == 0 {
		next = header
	}
	c.state = next
}
