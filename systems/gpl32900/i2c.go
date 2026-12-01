package gpl32900

// The I2C bus controller (0x92B03000), in the style of Samsung's: ICCR
// (control; bit 4 "byte done", written as 1 to move on), ICSR (mode,
// start/busy bit 5, no-ACK bit 0), IDSR (data). A byte is moved as soon
// as it is asked for. Devices answer by their 8-bit address.

const i2cBase = 0x92B03000

type i2cDevice interface {
	start(read bool)
	write(b byte)
	read() byte
}

type i2c struct {
	iccr, icsr, idsr, debclk, clk uint32
	devs                          map[byte]i2cDevice
	cur                           i2cDevice
	addr                          bool // the next IDSR byte is the address
}

func (m *Machine) i2cRead(off uint32) uint32 {
	b := &m.i2c
	switch off {
	case 0x00:
		return b.iccr
	case 0x04:
		return b.icsr
	case 0x0c:
		return b.idsr
	case 0x10:
		return b.debclk
	case 0x14:
		return b.clk
	}
	return 0
}

func (m *Machine) i2cWrite(off, v uint32) {
	b := &m.i2c
	switch off {
	case 0x00:
		b.iccr = v
		if v&0x10 != 0 && b.icsr&0x20 != 0 && b.cur != nil { // move the next byte
			if b.icsr&0xc0 == 0x80 { // master receive
				b.idsr = uint32(b.cur.read())
			} else {
				b.cur.write(byte(b.idsr))
			}
		}
		b.iccr |= 0x10 // done at once
	case 0x04:
		was := b.icsr
		b.icsr = v &^ 1
		if v&0x20 != 0 && was&0x20 == 0 { // start: send the address in IDSR
			a := byte(b.idsr)
			b.cur = b.devs[a&^1]
			if b.cur == nil {
				b.icsr |= 1 // no ACK
			} else {
				b.cur.start(a&1 != 0)
			}
			b.iccr |= 0x10
		}
		if v&0x20 == 0 {
			b.cur = nil // stop
		}
	case 0x0c:
		b.idsr = v & 0xff
	case 0x10:
		b.debclk = v
	case 0x14:
		b.clk = v
	}
}

// mcu is the EM78P372N microcontroller (address 0x3E): it reads the
// buttons and drives the backlight. A command byte is answered by one
// byte: 0x80 returns the buttons (a bit set for each pressed), 0xFF
// (reset) returns 0, and 0-0x7F sets the backlight and is echoed.
type mcu struct {
	cmd  byte
	Keys byte // pressed buttons, bit n = "virtual pin" Dn
	Duty byte
}

func (c *mcu) start(read bool) {}
func (c *mcu) write(b byte) {
	c.cmd = b
	if b < 0x80 {
		c.Duty = b
	}
}
func (c *mcu) read() byte {
	switch {
	case c.cmd == 0x80:
		return c.Keys & 0x7f
	case c.cmd == 0xff:
		return 0
	}
	return c.cmd
}
