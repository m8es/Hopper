package arcade

import "time"

// upd4990a is NEC's clock and calendar chip, read and set a bit at a time.
// Its commands are the last four bits shifted in before the strobe.
type upd4990a struct {
	date  uint64 // 48 bits: seconds, minutes, hours, day, weekday and month, year
	shift uint64 // 48 bits
	cmd   uint8  // four bits
	mode  uint8
	pulse uint8 // which of the timing pulses goes out

	unix int64 // the time when the board's clock was at
	at   int64
	pins uint8
}

// set starts the clock at t.
func (c *upd4990a) set(t time.Time) {
	_, off := t.Zone()
	c.unix = t.Unix() + int64(off)
	c.pulse = 4
}

// now is the time, clk of the board's clocks after it was turned on.
func (c *upd4990a) now(clk int64) uint64 {
	t := time.Unix(c.unix+(clk-c.at)/ngClock, 0).UTC()
	bcd := func(n int) uint64 { return uint64(n/10<<4 | n%10) }
	return bcd(t.Second()) | bcd(t.Minute())<<8 | bcd(t.Hour())<<16 | bcd(t.Day())<<24 |
		uint64(t.Weekday())<<32 | uint64(t.Month())<<36 | bcd(t.Year()%100)<<40
}

// write takes the chip's pins: bit 0 the data, 1 the clock, 2 the strobe.
func (c *upd4990a) write(v uint8, clk int64) {
	up := v &^ c.pins
	c.pins = v
	if up&2 != 0 {
		if c.mode == 1 {
			c.shift = c.shift>>1 | uint64(c.cmd&1)<<47
		}
		c.cmd = c.cmd>>1 | v&1<<3
	}
	if up&4 == 0 {
		return
	}
	switch {
	case c.cmd < 4:
		c.mode = c.cmd
		switch c.cmd {
		case 2:
			c.setDate(clk)
		case 3:
			c.shift = c.now(clk)
		}
	case c.cmd < 12:
		c.pulse = c.cmd
	}
}

func (c *upd4990a) setDate(clk int64) {
	n := func(at uint) int { b := int(c.shift >> at); return b>>4&15*10 + b&15 }
	year := 1900 + n(40)
	if year < 1970 {
		year += 100
	}
	c.unix = time.Date(year, time.Month(c.shift>>36&15), n(24), n(16), n(8), n(0), 0, time.UTC).Unix()
	c.at = clk
}

// out is the chip's two outputs: bit 0 the timing pulse, 1 the data.
func (c *upd4990a) out(clk int64) uint8 {
	// 64, 256, 2048 or 4096 a second, or one in 1, 10, 30 or 60 seconds
	period := [8]int64{ngClock / 64, ngClock / 256, ngClock / 2048, ngClock / 4096,
		ngClock, 10 * ngClock, 30 * ngClock, 60 * ngClock}[(c.pulse-4)&7]
	var v uint8
	if clk%period < period/2 {
		v = 1
	}
	if c.mode == 1 {
		return v | uint8(c.shift&1)<<1
	}
	if clk%ngClock < ngClock/2 {
		v |= 2
	}
	return v
}
