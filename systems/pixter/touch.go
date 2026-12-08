package pixter

// Touch: the ADC's control banks bias the resistive screen and pick an
// input. The console firmware uses three set-ups (by the low control
// word): 0x31 senses the pen (the firmware takes a reading under 20 as no
// pen), 0x15
// measures across X (right to left) and 0xa2 across Y. Readings run
// roughly 0x40-0x3c0 edge to edge.

// TouchH is the touch panel's height: it runs 20 rows past the bottom
// of the screen over the printed buttons.
const TouchH = 180

type touch struct {
	down bool
	x, y int // screen pixels
}

// Touch reports the pen: down at (x, y) in screen pixels, or up.
func (m *Color) Touch(x, y int, down bool) {
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x >= ScreenW {
		x = ScreenW - 1
	}
	if y >= TouchH {
		y = TouchH - 1
	}
	m.pen = touch{down, x, y}
}

func (m *Color) sample(hw, lw uint32) uint16 {
	switch lw & 0xff {
	case 0x31:
		if m.pen.down {
			return 0x200
		}
		return 0
	case 0x15:
		if !m.pen.down {
			return 0x3ff
		}
		return uint16(0x3c0 - m.pen.x*0x380/(ScreenW-1))
	case 0xa2:
		if !m.pen.down {
			return 0x3ff
		}
		return uint16(0x40 + m.pen.y*0x380/(TouchH-1))
	}
	return 0x3ff
}
