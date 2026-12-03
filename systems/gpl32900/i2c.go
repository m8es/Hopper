package gpl32900

import "math"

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

// kxtf9 is the tilt sensor (Kionix KXTF9, address 0x1E). The first byte
// written after a start picks a register; reads and further writes move
// on from it. VTech's driver (gsensor_kxtf9.ko) reads the tilt position
// (0x10), then X, Y and Z from 0x06: 12 bits each, low nibble first, 1 g
// = 1024. It turns them (need_rotate): the program's X is -Y, its Y is X.
type kxtf9 struct {
	Reg   [256]byte
	Ptr   byte
	first bool
	// lean asked for: sines toward the screen's right and toward the
	// player (set by SetTilt)
	Right, Toward float64
}

func (k *kxtf9) start(read bool) {
	k.first = !read
	if read {
		k.update()
	}
}

func (k *kxtf9) write(b byte) {
	if k.first {
		k.Ptr, k.first = b, false
		return
	}
	if k.Ptr == 0x1d {
		b &^= 0x80 // SRST: the reset is over at once
	}
	k.Reg[k.Ptr] = b
	k.Ptr++
}

func (k *kxtf9) read() byte {
	switch k.Ptr {
	case 0x0f: // WHO_AM_I
		k.Ptr++
		return 0x01
	}
	v := k.Reg[k.Ptr]
	k.Ptr++
	return v
}

// update puts the lean into the output registers. At rest the tablet is
// held as a child holds it, tipped toward them with 0.75 g along raw X
// (about 49 degrees): Mickey Mouse Clubhouse's Fly the Toon Plane holds
// its height there (lying flat sends the plane to the top of the screen)
// and steers right with raw +Y. Leaning toward the player turns it from
// there; leaning right rolls it.
func (k *kxtf9) update() {
	const rest = 0.848 // asin 0.75
	pitch := rest + math.Asin(max(-1, min(1, k.Toward)))
	roll := math.Asin(max(-1, min(1, k.Right)))
	put := func(reg int, g float64) {
		v := int16(max(-2047, min(2047, g*1024)))
		u := uint16(v) & 0xfff
		k.Reg[reg] = byte(u << 4)
		k.Reg[reg+1] = byte(u >> 4)
	}
	put(0x06, math.Sin(pitch)*math.Cos(roll))
	put(0x08, math.Sin(roll))
	put(0x0a, math.Cos(pitch)*math.Cos(roll))
	k.Reg[0x10] = 0x20 // face up
}

// SetTilt leans the tablet: right and toward are the sines of the lean
// toward the screen's right edge and toward the player.
func (m *Machine) SetTilt(right, toward float64) {
	m.gsensor.Right, m.gsensor.Toward = right, toward
}
