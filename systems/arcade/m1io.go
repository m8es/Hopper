package arcade

import "leapemu/core/z80"

// m1Control is Model 1's control board (837-8950), which the original Model
// 2 uses: a Z80 at 4 MHz that reads the controls and the settings EEPROM
// and leaves them in 2 KB of memory that it shares with the i960, where the
// i960 also leaves it commands. Virtua Cop's is the later one, with a
// Toshiba Z80 at 9.8 MHz (its timers in the chip) and a gate array that
// finds the guns.
//
// Z80 map: 0000 program ROM, 4000 RAM, 8000 a Sega 315-5338A (the ports,
// and the way to the shared memory), C000 an MSM6253 A/D converter. The
// later board: 8000 the 315-5338A, 8040 switches, 8100 the gate array, 8200
// the A/D converter, E000 RAM.
type m1Control struct {
	ram []byte // shared with the i960

	board *model2
	rom   []byte
	cpu   *z80.CPU
	work  []byte
	guns  bool // the later board

	port   [7]uint8
	dir    uint8 // a set bit: the port is an input
	data   uint8 // the chip's serial data and address
	cmd    uint8
	addr   uint16
	second bool // the other set of controls is switched in
	shift  uint8
	loaded int // bytes of the gate array's configuration so far

	timer [4]m1Timer
	vec   uint8
	owed  int // cycles
}

// m1Timer is a channel of the Toshiba Z80's counter/timer, as a timer.
type m1Timer struct {
	ctl, time uint8
	load, on  bool // its time constant comes next; it runs
	left      int
	irq       bool // it asks for an interrupt
}

const m1GunConfig = 0x1400 // the gate array's configuration, bytes

func newM1Control(g *model2, rom []byte, guns bool) *m1Control {
	c := &m1Control{ram: make([]byte, 0x800), board: g, rom: rom, guns: guns, work: make([]byte, 0x2000)}
	c.port = [7]uint8{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}
	c.cpu = z80.New(c)
	return c
}

// run runs the board for n of the i960's cycles.
func (c *m1Control) run(n int) {
	if c.guns {
		c.owed += n * 98304 / 250000
	} else {
		c.owed += n * 4 / 25
	}
	for c.owed > 0 {
		asked, sp := c.cpu.IRQ && c.cpu.IFF1, c.cpu.SP
		k := c.cpu.Step()
		c.owed -= k
		if asked && !c.cpu.IFF1 && c.cpu.SP == sp-2 { // taken
			c.timer[c.cpu.IRQData>>1&3].irq = false
			c.irq()
		}
		if c.guns {
			c.tick(k)
		}
	}
}

func (c *m1Control) Read(a uint16) byte {
	if c.guns {
		switch {
		case a < 0x8000:
			return c.rom[a]
		case a >= 0xE000:
			return c.work[a&0x1FFF]
		case a < 0x8010:
			return c.chipRead(a & 15)
		case a == 0x8040: // push switches and jumpers, off; the EEPROM's data
			return 0xBF | m2Bit(c.board.eeprom.readDO(), 6)
		case a >= 0x8100 && a < 0x8110:
			if c.loaded < m1GunConfig {
				return 0x80
			}
			if a&15 > 8 {
				return 0xFF
			}
			c.board.gunMux = uint8(a & 15)
			return c.board.gunRead()
		case a >= 0x8200 && a < 0x8208:
			return c.adc()
		}
		return 0xFF
	}
	switch {
	case a < 0x4000:
		return c.rom[a]
	case a < 0x6000:
		return c.work[a&0x1FFF]
	case a >= 0x8000 && a < 0x8010:
		return c.chipRead(a & 15)
	case a >= 0xC000 && a < 0xC004:
		return c.adc()
	}
	return 0xFF
}

func (c *m1Control) Write(a uint16, v byte) {
	switch {
	case a >= 0x8000 && a < 0x8010:
		c.chipWrite(a&15, v)
	case c.guns && a >= 0xE000, !c.guns && a >= 0x4000 && a < 0x6000:
		c.work[a&0x1FFF] = v
	case c.guns && a >= 0x8100 && a < 0x8110:
		c.loaded++
	case c.guns && a >= 0x8200 && a < 0x8208, !c.guns && a >= 0xC000 && a < 0xC004: // converts an input
		c.shift = 0xFF
		if !c.second {
			c.shift = c.board.cab.analog(&c.board.panel)[a&3]
		}
	}
}

// adc is the converter's next bit, the highest first.
func (c *m1Control) adc() uint8 {
	v := c.shift >> 7
	c.shift <<= 1
	return 0xFE | v
}

// chipRead is the 315-5338A.
func (c *m1Control) chipRead(n uint16) uint8 {
	switch {
	case n < 7:
		if c.dir>>n&1 != 0 {
			return c.input(n)
		}
		return c.port[n]
	case n == 8:
		return c.dir
	case n == 0x0A:
		return c.data
	case n == 0x0B:
		return c.cmd
	case n == 0x0C:
		return c.ram[c.addr&0x7FF]
	case n == 0x0D: // the last command is done
		return 0x08
	}
	return 0xFF
}

func (c *m1Control) chipWrite(n uint16, v uint8) {
	switch {
	case n < 7:
		c.port[n] = v
		c.output(n, v)
	case n == 8:
		was := c.dir
		c.dir = v
		for i := uint16(0); i < 7; i++ {
			if was&^v>>i&1 != 0 { // an output now
				c.output(i, c.port[i])
			}
		}
	case n == 9:
		c.cmd = v
		switch {
		case v == 0:
			c.addr = c.addr&0xFF00 | uint16(c.data)
		case v == 1:
			c.addr = c.addr&0xFF | uint16(c.data)<<8
		case v == 7:
			c.ram[c.addr&0x7FF] = c.data
		case v&^7 == 0x70:
			c.ram[v&7] = c.data
		}
	case n == 0x0A:
		c.data = v
	}
}

// input is a port of the chip: the three of the controls (or the board's
// DIP switches, all off), the drive board, and the EEPROM's data with the
// board's four buttons.
func (c *m1Control) input(n uint16) uint8 {
	if c.guns {
		if n < 3 {
			return c.board.cabInput(uint32(n) + 1)
		}
		return 0xFF
	}
	switch {
	case n >= 1 && n <= 3 && !c.second:
		return c.board.cabInput(uint32(n))
	case n == 6:
		return 0x7F | m2Bit(c.board.eeprom.readDO(), 7)
	}
	return 0xFF
}

func (c *m1Control) output(n uint16, v uint8) {
	e := c.board.eeprom
	switch {
	case c.guns && n == 5:
		e.write(v&0x10 != 0, v&0x20 != 0, v&0x40 != 0)
	case c.guns && n == 6:
		c.second = v&0x40 != 0
	case !c.guns && n == 0:
		e.write(v&0x40 != 0, v&0x80 != 0, v&0x20 != 0)
		c.second = v&1 != 0
	case n == 4:
		c.board.panel.out = v
	}
}

// --- the Toshiba Z80's own devices ---

func (c *m1Control) In(port uint16) byte {
	switch p := port & 0xFF; {
	case p >= 0x10 && p < 0x14:
		return uint8(c.timer[p&3].left >> 4)
	case p == 0x19 || p == 0x1B: // the serial ports: ready to send, nothing come
		return 0x04
	}
	return 0xFF // DIP switches 2 and 3 among them
}

func (c *m1Control) Out(port uint16, v byte) {
	p := port & 0xFF
	if p < 0x10 || p >= 0x14 {
		return
	}
	t := &c.timer[p&3]
	switch {
	case t.load:
		t.time, t.load = v, false
		t.on = true
		t.left = t.period()
	case v&1 == 0:
		if p == 0x10 {
			c.vec = v &^ 7
		}
	default:
		t.ctl = v
		t.load = v&4 != 0
		if v&2 != 0 {
			t.on, t.irq = false, false
		}
		if v&0x80 == 0 {
			t.irq = false
		}
	}
	c.irq()
}

func (t *m1Timer) period() int {
	n := int(t.time)
	if n == 0 {
		n = 256
	}
	if t.ctl&0x20 != 0 {
		return n * 256
	}
	return n * 16
}

// tick counts the timers down. (No channel counts an outside signal: those
// would be the serial ports' clocks.)
func (c *m1Control) tick(n int) {
	for i := range c.timer {
		t := &c.timer[i]
		if !t.on || t.ctl&0x40 != 0 {
			continue
		}
		if t.left -= n; t.left <= 0 {
			t.left += t.period()
			if t.ctl&0x80 != 0 {
				t.irq = true
			}
		}
	}
	c.irq()
}

// irq drives the processor's interrupt with the first channel that asks.
func (c *m1Control) irq() {
	c.cpu.IRQ = false
	for i := range c.timer {
		if c.timer[i].irq {
			c.cpu.IRQ, c.cpu.IRQData = true, c.vec|uint8(i)<<1
			return
		}
	}
}
