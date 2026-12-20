package pico

// The Pico's own registers at 0x800000 (bytes at odd addresses).
//
//	01  version/region
//	03  buttons (a bit each; pressed reads 0)
//	05  pen X, high byte   07  pen X, low byte
//	09  pen Y, high byte   0B  pen Y, low byte
//	0D  the Storyware page sensor
//	10  ADPCM data (word)  12  ADPCM control/status (word)

// Pen coordinates as the console reports them: X runs 0x03C-0x17C across
// the picture; Y 0x1FC-0x2F7 down the drawing pad and 0x2F8-0x3F3 down
// the Storyware page.
const (
	penX0     = 0x03C
	penPadY0  = 0x1FC
	penPageY0 = 0x2F8
	penSpan   = 0x0FC // Y range of one surface
)

// Version is what 0x800001 reads: the region bits for an American Pico.
var Version uint8 = 0x40

func (m *Machine) penXY() (x, y int) {
	w := m.VDP.width()
	px := m.Pen.X
	if px < 0 {
		px = 0
	}
	if px >= w {
		px = w - 1
	}
	x = penX0 + px*0x140/w
	py := m.Pen.Y
	if py < 0 {
		py = 0
	}
	if py >= Visible {
		py = Visible - 1
	}
	y0 := penPadY0
	if m.Pen.OnPage {
		y0 = penPageY0
	}
	y = y0 + py*penSpan/Visible
	return
}

func (m *Machine) ioRead(a uint32) uint8 {
	switch a {
	case 0x01:
		return Version
	case 0x03:
		k := uint8(0xFF)
		if m.Keys&BtnUp != 0 {
			k &^= 0x01
		}
		if m.Keys&BtnDown != 0 {
			k &^= 0x02
		}
		if m.Keys&BtnLeft != 0 {
			k &^= 0x04
		}
		if m.Keys&BtnRight != 0 {
			k &^= 0x08
		}
		if m.Keys&BtnRed != 0 {
			k &^= 0x10
		}
		if m.Pen.Down {
			k &^= 0x80
		}
		return k
	case 0x05, 0x07, 0x09, 0x0B:
		x, y := m.penXY()
		switch a {
		case 0x05:
			return uint8(x >> 8)
		case 0x07:
			return uint8(x)
		case 0x09:
			return uint8(y >> 8)
		}
		return uint8(y)
	case 0x0D:
		if m.Page <= 0 {
			return 0
		}
		return uint8(1<<uint(m.Page) - 1)
	case 0x00, 0x02, 0x04, 0x06, 0x08, 0x0A, 0x0C, 0x0E:
		return 0
	}
	m.Unknown[0x800000|a]++
	return 0
}

func (m *Machine) ioWrite(a uint32, v uint8) {
	m.Unknown[0x800000|a|0x1000000]++
}
