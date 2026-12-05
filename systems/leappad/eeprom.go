package leappad

// i2cEEPROM is a 24Cxx serial EEPROM on a two-wire bus. The base unit keeps
// the pen calibration and the book's saved progress in it.
type i2cEEPROM struct {
	Data  []byte
	scl   bool
	sda   bool // line level as driven by the processor
	out   bool // level the chip drives (false pulls the line low)
	state int  // 0 idle, 1 device byte, 2 address, 3 write data, 4 read data
	bits  int
	sr    byte
	addr  int
	read  bool
	ack   bool // the chip drives an acknowledge on the next clock
	sendb bool // the chip is sending a byte
	mack  bool // the master acknowledged the byte sent
	Dirty bool
	Trace func(dir string, b byte)
}

func newEEPROM(size int) *i2cEEPROM {
	e := &i2cEEPROM{Data: make([]byte, size), out: true, sda: true, scl: true}
	for i := range e.Data {
		e.Data[i] = 0xFF
	}
	return e
}

// line is the level of SDA seen by the processor.
func (e *i2cEEPROM) line() bool { return e.sda && e.out }

func (e *i2cEEPROM) set(scl, sda bool) {
	if scl && e.scl && sda != e.sda {
		if !sda { // start
			e.state, e.bits, e.sr, e.out, e.ack, e.sendb = 1, 0, 0, true, false, false
		} else { // stop
			e.state, e.out = 0, true
		}
		e.sda = sda
		return
	}
	rising := scl && !e.scl
	falling := !scl && e.scl
	e.scl, e.sda = scl, sda
	if e.state == 0 {
		return
	}
	if rising {
		if e.ack {
			return
		}
		if e.sendb {
			e.bits++
			if e.bits == 9 {
				e.mack = !sda
			}
			return
		}
		e.sr = e.sr<<1 | b2u(sda)
		e.bits++
		return
	}
	if !falling {
		return
	}
	switch {
	case e.ack: // acknowledge clock done
		e.ack, e.out = false, true
		if e.read {
			e.startSend()
		}
		return
	case e.sendb:
		switch {
		case e.bits < 8:
			e.out = e.Data[e.addr]&(0x80>>e.bits) != 0
		case e.bits == 8: // the master acknowledges next
			e.out = true
		default: // a low acknowledge asks for the next byte
			if e.mack {
				e.startSend()
			} else {
				e.state, e.sendb = 0, false
			}
		}
		return
	}
	if e.bits < 8 {
		return
	}
	b := e.sr
	e.bits, e.sr = 0, 0
	if e.Trace != nil {
		e.Trace("rx", b)
	}
	switch e.state {
	case 1:
		if b&0xF0 != 0xA0 {
			e.state = 0
			return
		}
		e.addr = (e.addr&0xFF | int(b>>1&7)<<8) % len(e.Data)
		e.read = b&1 != 0
		if e.read {
			e.state = 4
		} else {
			e.state = 2
		}
	case 2:
		e.addr = (e.addr&^0xFF | int(b)) % len(e.Data)
		e.state = 3
	case 3:
		e.Data[e.addr] = b
		e.addr = e.addr&^0x0F | (e.addr+1)&0x0F // page write wraps in 16 bytes
		e.Dirty = true
	}
	e.ack, e.out = true, false
}

func (e *i2cEEPROM) startSend() {
	if e.sendb {
		e.addr = (e.addr + 1) % len(e.Data)
	}
	e.sendb, e.bits = true, 0
	e.out = e.Data[e.addr]&0x80 != 0
	if e.Trace != nil {
		e.Trace("tx", e.Data[e.addr])
	}
}

func b2u(b bool) byte {
	if b {
		return 1
	}
	return 0
}
