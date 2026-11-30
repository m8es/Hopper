package spg2xx

// The ClickStart keeps its player profiles in a 24C08 serial EEPROM (1024
// bytes) on the motherboard. The BIOS talks I2C to it by hand on two port C
// pins: bit 0 is the data line, bit 1 the clock.

type eeprom struct {
	Data  [1024]byte
	Dirty bool

	scl, sda bool // bus levels last seen
	out      bool // the chip is pulling the data line low
	phase    int
	shift    byte
	nbits    int
	addr     int
	read     bool
	gotAddr  bool
	first    bool // next received byte is the device address
	ack      bool
	Log      func(ev string, b byte) // debugging
}

const (
	eeIdle = iota
	eeRx
	eeAckOut
	eeTx
	eeAckIn
)

func (e *eeprom) reset() {
	for i := range e.Data {
		e.Data[i] = 0xff
	}
	e.scl, e.sda = true, true
}

// pins is called whenever the program changes port C. scl and sda are the
// levels the console drives (a pin switched to input floats high).
func (e *eeprom) pins(scl, sda bool) {
	bus := sda && !e.out
	switch {
	case e.scl && scl && e.sda && !bus: // data falls while the clock is high: start
		e.phase, e.nbits, e.first, e.out = eeRx, 0, true, false
		if e.Log != nil {
			e.Log("S", 0)
		}
	case e.scl && scl && !e.sda && bus: // data rises while the clock is high: stop
		e.phase, e.out = eeIdle, false
		if e.Log != nil {
			e.Log("P", 0)
		}
	case !e.scl && scl: // rising clock: sample
		switch e.phase {
		case eeRx:
			e.shift <<= 1
			if bus {
				e.shift |= 1
			}
			e.nbits++
		case eeTx:
			e.nbits++
		case eeAckIn:
			e.ack = !sda
		}
	case e.scl && !scl: // falling clock: change what the chip drives
		switch e.phase {
		case eeRx:
			if e.nbits == 8 {
				if e.Log != nil {
					e.Log("w", e.shift)
				}
				if e.byteIn(e.shift) {
					e.phase, e.out = eeAckOut, true
				} else {
					e.phase = eeIdle
				}
			}
		case eeAckOut:
			e.out, e.nbits = false, 0
			if e.read {
				e.phase = eeTx
				e.shift = e.Data[e.addr&1023]
				if e.Log != nil {
					e.Log("r", e.shift)
				}
				e.addr++
				e.out = e.shift&0x80 == 0
			} else {
				e.phase = eeRx
			}
		case eeTx:
			if e.nbits >= 8 {
				e.phase, e.out = eeAckIn, false
			} else {
				e.out = e.shift>>(7-uint(e.nbits))&1 == 0
			}
		case eeAckIn:
			if e.ack {
				e.phase, e.nbits = eeTx, 0
				e.shift = e.Data[e.addr&1023]
				if e.Log != nil {
					e.Log("r", e.shift)
				}
				e.addr++
				e.out = e.shift&0x80 == 0
			} else {
				e.phase, e.out = eeIdle, false
			}
		}
	}
	e.scl, e.sda = scl, sda && !e.out
}

// byteIn handles a byte from the console; false means "not for me".
func (e *eeprom) byteIn(b byte) bool {
	switch {
	case e.first:
		e.first = false
		if b&0xf0 != 0xa0 {
			return false
		}
		e.read = b&1 != 0
		e.addr = e.addr&0xff | int(b>>1&3)<<8
		e.gotAddr = false
	case !e.gotAddr:
		e.addr = e.addr&0x300 | int(b)
		e.gotAddr = true
	default:
		if e.Data[e.addr&1023] != b {
			e.Data[e.addr&1023] = b
			e.Dirty = true
		}
		e.addr = e.addr&^15 | (e.addr+1)&15 // writes wrap inside a 16-byte page
	}
	return true
}

// EEPROM returns the profile memory's contents and whether they changed
// since the last call with clear set.
func (m *Machine) EEPROM(clear bool) (data []byte, dirty bool) {
	dirty = m.ee.Dirty
	if clear {
		m.ee.Dirty = false
	}
	return m.ee.Data[:], dirty
}

// SetEEPROM loads saved profile memory.
func (m *Machine) SetEEPROM(b []byte) { copy(m.ee.Data[:], b) }

// EEPROMLog sets a debugging hook that sees every I2C event.
func (m *Machine) EEPROMLog(f func(ev string, b byte)) { m.ee.Log = f }
