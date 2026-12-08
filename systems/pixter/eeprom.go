package pixter

// i2cEEPROM is a 24C08-style serial EEPROM: 1 KB, device address
// 1010 + three bits that pick the 256-byte block, 16-byte write pages.
// The bus is open-drain: sda() is what the chip pulls the line to.
type i2cEEPROM struct {
	Mem   [1024]byte
	Dirty bool

	scl, sdaIn bool
	state      int // 0 idle, 1 address, 2 word address, 3 write, 4 read
	bits       int
	shift      byte
	ack        bool // pulling SDA low for an acknowledge
	out        bool // driving a read bit
	outBit     bool
	block      int
	addr       int
	nack       bool // the master did not acknowledge: stop sending
}

const (
	eeIdle = iota
	eeDev
	eeWord
	eeWrite
	eeRead
)

// sda is the chip's pull on the data line (true: released).
func (e *i2cEEPROM) sda() bool {
	if e.ack {
		return false
	}
	if e.out {
		return e.outBit
	}
	return true
}

// lines takes the master's clock and data levels.
func (e *i2cEEPROM) lines(scl, sda bool) {
	line := sda && e.sda()
	if e.scl && scl && line != e.sdaIn {
		if !line { // start
			e.state, e.bits, e.shift = eeDev, 0, 0
		} else { // stop
			e.state = eeIdle
		}
		e.ack, e.out = false, false
		e.sdaIn = line
		return
	}
	e.sdaIn = line
	if scl == e.scl {
		return
	}
	e.scl = scl
	if e.state == eeIdle {
		return
	}
	if scl { // rising: sample
		e.bits++
		if e.state == eeRead {
			if e.bits == 9 {
				e.nack = sda
			}
			return
		}
		if e.bits <= 8 {
			e.shift = e.shift<<1 | b2b(sda)
		}
		return
	}
	// falling: drive the line for the next bit
	if e.state == eeRead && !e.ack {
		switch {
		case e.bits < 8:
			e.outBit = e.shift>>(7-uint(e.bits))&1 != 0
			e.out = true
		case e.bits == 8:
			e.out = false // the master's acknowledge
		case e.bits == 9:
			e.bits = 0
			if e.nack {
				e.state = eeIdle
				return
			}
			e.addr = (e.addr + 1) & 0x3ff
			e.shift = e.Mem[e.addr]
			e.outBit = e.shift&0x80 != 0
			e.out = true
		}
		return
	}
	switch e.bits {
	case 8:
		e.received()
	case 9:
		e.ack = false
		e.bits = 0
		e.shift = 0
		if e.state == eeRead {
			e.shift = e.Mem[e.addr]
			e.outBit = e.shift&0x80 != 0
			e.out = true
		}
	}
}

// received handles a whole byte from the master (after its 8th bit).
func (e *i2cEEPROM) received() {
	b := e.shift
	switch e.state {
	case eeDev:
		if b&0xf0 != 0xa0 {
			e.state = eeIdle
			return
		}
		e.block = int(b>>1) & 3
		if b&1 != 0 {
			e.state = eeRead
			e.addr = e.block<<8 | e.addr&0xff
		} else {
			e.state = eeWord
		}
	case eeWord:
		e.addr = e.block<<8 | int(b)
		e.state = eeWrite
	case eeWrite:
		e.Mem[e.addr] = b
		e.Dirty = true
		e.addr = e.addr&^0xf | (e.addr+1)&0xf
	}
	e.ack = true
}

func b2b(b bool) byte {
	if b {
		return 1
	}
	return 0
}
