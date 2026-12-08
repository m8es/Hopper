package lf1000

// The LF1000's two I2C buses (0xC000E000 and 0xC000E800), the same
// controller as the LF2000's: the Leapster Explorer's kernel looks for its
// LFP100 power and audio chip at address 0x66 on bus 0, and without an
// answer the sound card is never registered.

// i2cDev is a device of numbered byte registers: the first byte written
// after the address picks the register, the following ones go in and the
// register number counts up.
type i2cDev struct {
	Regs   [256]byte
	ptr    byte
	gotPtr bool
}

func (d *i2cDev) start() { d.gotPtr = false }

func (d *i2cDev) write(b byte) {
	if !d.gotPtr {
		d.ptr, d.gotPtr = b, true
		return
	}
	d.Regs[d.ptr] = b
	d.ptr++
}

func (d *i2cDev) read() byte {
	v := d.Regs[d.ptr]
	d.ptr++
	return v
}

type i2cBus struct {
	m       *Machine
	irq     int
	iccr    uint32
	icsr    uint32
	idsr    byte
	regs    map[uint32]uint32
	busy    bool
	nack    bool
	pend    bool
	restart bool
	dummy   bool
	rx      bool
	devs    map[byte]*i2cDev
	cur     *i2cDev
}

// i2cState is the Machine's I2C side (not saved in states: a transfer in
// flight is lost, and the LFP100's settings are written again at start-up).
type i2cState struct {
	bus    [2]i2cBus
	lfp100 i2cDev
}

func newI2C(m *Machine) *i2cState {
	s := &i2cState{}
	s.lfp100.Regs[0] = 0x02 // chip ID / revision, as on the LeapPad2
	s.bus[0] = i2cBus{m: m, irq: 32, regs: map[uint32]uint32{}, devs: map[byte]*i2cDev{0x66: &s.lfp100}}
	s.bus[1] = i2cBus{m: m, irq: 33, regs: map[uint32]uint32{}, devs: map[byte]*i2cDev{}}
	return s
}

func (c *i2cBus) addrPhase() {
	addr := c.idsr >> 1
	c.rx = c.idsr&1 != 0
	c.cur = c.devs[addr]
	c.nack = c.cur == nil
	if c.cur != nil && !c.rx {
		c.cur.start()
	}
	c.busy = true
	c.restart = false
	c.dummy = c.rx
	c.pend = true
}

func (c *i2cBus) upd() { c.m.SetIRQ(c.irq, c.pend && c.iccr&0x20 != 0) }

func (c *i2cBus) read(off uint32) uint32 {
	switch off {
	case 0x00:
		return c.iccr
	case 0x04:
		v := c.icsr &^ 0x2f
		if c.busy {
			v |= 0x20
		}
		if c.nack {
			v |= 1
		}
		return v
	case 0x0c:
		return uint32(c.idsr)
	case 0x24:
		if c.pend {
			return 1
		}
		return 0
	}
	return c.regs[off]
}

func (c *i2cBus) write(off, v uint32) {
	switch off {
	case 0x00:
		c.iccr = v
	case 0x04:
		c.icsr = v
		if v&0x20 != 0 {
			if !c.busy {
				c.addrPhase()
			} else {
				c.restart = true
			}
		} else if c.busy {
			c.busy, c.cur, c.restart = false, nil, false
		}
	case 0x0c:
		c.idsr = byte(v)
	case 0x24:
		if v&2 != 0 && c.busy && !c.pend {
			switch {
			case c.restart:
				c.addrPhase()
			case c.rx && c.dummy:
				// the first release after the address byte only turns the bus around
				c.dummy = false
				c.pend = true
			case c.rx:
				c.idsr = 0xff
				if c.cur != nil {
					c.idsr = c.cur.read()
				}
				c.pend = true
			default:
				c.nack = c.cur == nil
				if c.cur != nil {
					c.cur.write(c.idsr)
				}
				c.pend = true
			}
		}
		if v&1 != 0 && v&2 == 0 {
			c.pend = false
		}
	default:
		c.regs[off] = v
	}
	c.upd()
}

// I2CSnap is the Explorer's I2C buses and power chip, for save states (the
// buses hold pointers, so the state codec leaves them out).
type I2CSnap struct {
	Bus    [2]I2CBusSnap
	LFP100 [256]byte
	Ptr    byte
	GotPtr bool
}

// I2CBusSnap is one bus's controller.
type I2CBusSnap struct {
	ICCR, ICSR                           uint32
	IDSR                                 byte
	Regs                                 map[uint32]uint32
	Busy, Nack, Pend, Restart, Dummy, RX bool
	Cur                                  int // the addressed device, or -1
}

// I2CSnapshot captures the I2C state, or nil on a machine without it.
func (m *Machine) I2CSnapshot() *I2CSnap {
	if m.i2c == nil {
		return nil
	}
	s := &I2CSnap{LFP100: m.i2c.lfp100.Regs, Ptr: m.i2c.lfp100.ptr, GotPtr: m.i2c.lfp100.gotPtr}
	for i := range m.i2c.bus {
		b := &m.i2c.bus[i]
		bs := I2CBusSnap{ICCR: b.iccr, ICSR: b.icsr, IDSR: b.idsr, Regs: map[uint32]uint32{},
			Busy: b.busy, Nack: b.nack, Pend: b.pend, Restart: b.restart, Dummy: b.dummy, RX: b.rx, Cur: -1}
		for k, v := range b.regs {
			bs.Regs[k] = v
		}
		for a, d := range b.devs {
			if d == b.cur {
				bs.Cur = int(a)
			}
		}
		s.Bus[i] = bs
	}
	return s
}

// RestoreI2C puts back what I2CSnapshot captured. With nil (a state from
// before the buses were saved) the buses are left idle.
func (m *Machine) RestoreI2C(s *I2CSnap) {
	if m.i2c == nil {
		return
	}
	fresh := newI2C(m)
	if s == nil {
		fresh.lfp100.Regs = m.i2c.lfp100.Regs
		m.i2c = fresh
		return
	}
	fresh.lfp100.Regs, fresh.lfp100.ptr, fresh.lfp100.gotPtr = s.LFP100, s.Ptr, s.GotPtr
	for i := range fresh.bus {
		b, bs := &fresh.bus[i], &s.Bus[i]
		b.iccr, b.icsr, b.idsr = bs.ICCR, bs.ICSR, bs.IDSR
		b.busy, b.nack, b.pend, b.restart, b.dummy, b.rx = bs.Busy, bs.Nack, bs.Pend, bs.Restart, bs.Dummy, bs.RX
		for k, v := range bs.Regs {
			b.regs[k] = v
		}
		if bs.Cur >= 0 {
			b.cur = b.devs[byte(bs.Cur)]
		}
	}
	m.i2c = fresh
}
