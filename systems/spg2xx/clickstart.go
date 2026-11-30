package spg2xx

// The ClickStart's keyboard talks to the console by infrared (the mouse plugs
// into the keyboard); it arrives on the serial input as six-byte packets,
// each byte inverted, after a 0xff sync byte:
//
//	0  bits 0-3 the arrow keys held (Down, Left, Right, Up), bit 4 the mouse
//	   button; 0x60 otherwise
//	1  first key code in bits 0-5, bit 7 = sign of the mouse X movement
//	2  second key code in bits 0-5, bit 7 = sign of the mouse Y movement
//	3  X movement: amount + 1 when positive, 256 - amount when negative
//	4  Y movement, same form
//	5  sum of bytes 0-4
//
// A decoded byte of zero would read as a sync byte, so bit 6 of the key bytes
// is kept set. Key codes: 1-26 letters, 27-36 digits, 37 "?", 38 ".", 39
// space, 40 Enter, 41 Aa, 42 backspace, 43-46 the four picture keys, 47 Hint,
// 48 Pause. (Packet layout from the BIOS's receive routine; the arrow bits
// and the names of codes 37-48 from the Ribbit emulator's notes.)

// Pad is the state of the keyboard and mouse as the next packet reports it.
type Pad struct {
	Key1, Key2 byte // key codes held, 0 for none
	Buttons    byte // low five bits of the first byte: arrows and mouse button
	DX, DY     int  // mouse movement not yet sent
	sent       [3]byte
	idle       int
}

// sendPad sends one packet if anything changed, and now and then when not.
func (m *Machine) sendPad() {
	p := &m.Pad
	p.idle++
	if p.DX == 0 && p.DY == 0 && p.sent == [3]byte{p.Key1, p.Key2, p.Buttons} && p.idle < 6 {
		return
	}
	if len(m.uartRx) > 0 {
		return // the last packet is still on its way
	}
	p.idle = 0
	p.sent = [3]byte{p.Key1, p.Key2, p.Buttons}
	axis := func(d *int) (sign, b byte) {
		v := *d
		if v > 100 {
			v = 100
		} else if v < -100 {
			v = -100
		}
		*d -= v
		if v < 0 {
			return 0x80, byte(256 + v)
		}
		return 0, byte(v + 1)
	}
	sx, bx := axis(&p.DX)
	sy, by := axis(&p.DY)
	pkt := [6]byte{0x60 | p.Buttons&0x1f, p.Key1&0x3f | 0x40 | sx, p.Key2&0x3f | 0x40 | sy, bx, by}
	sum := func() byte { return pkt[0] + pkt[1] + pkt[2] + pkt[3] + pkt[4] }
	if sum() == 0 {
		pkt[3]++ // a zero checksum would read as a sync byte; nudge the movement by one count
	}
	pkt[5] = sum()
	m.UartRx(0xff)
	for _, b := range pkt {
		m.UartRx(^b)
	}
}
