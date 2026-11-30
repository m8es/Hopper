package lf2000

// Resistive touch panel. Four wires (X1, Y1, X2, Y2) go to GPIO C18, C17, C16, C15 and
// to ADC channels 4..7. The firmware drives some wires, lets others float
// (optionally with a pull-up) and measures voltages; this models the two
// resistive plates and the contact between them so any measuring scheme the
// driver uses gets the reading the real panel would give.

const (
	tsX1 = 18 // ADC 4
	tsY1 = 17 // ADC 5
	tsX2 = 16 // ADC 6
	tsY2 = 15 // ADC 7
)

// SetTouch presses (or releases) the screen at panel pixel x, y.
func (m *Machine) SetTouch(x, y int, down bool) {
	// Readings fall as x and y grow, as on the real panel. The line through
	// these points is what guest.PointerCal describes to the firmware, and it
	// keeps every pixel of the 480x272 screen inside the ADC's usable range
	// (10-bit raw x = 950 at the left edge, y = 900 at the top).
	u := (950 - 1.8*float64(x)) / 1023
	v := (900 - 2.9*float64(y)) / 1023
	clamp := func(f float64) float64 {
		if f < 0.02 {
			return 0.02
		}
		if f > 0.98 {
			return 0.98
		}
		return f
	}
	// The driver's "x" measurement reads the plate between Y1 and Y2 with
	// reversed polarity, and likewise for "y" (found by experiment).
	m.touchU, m.touchV, m.touchDown = clamp(1-v), clamp(1-u), down
}

func (m *Machine) touchADC(ch int) uint16 {
	out, oe, pu := m.regs[0x14080], m.regs[0x14084], m.regs[0x1409c]
	const (
		rPlate = 600.0
		rTouch = 300.0
		rPull  = 100000.0
	)
	type pin struct {
		driven, pull bool
		v            float64
	}
	get := func(bit uint) pin {
		p := pin{driven: oe>>bit&1 != 0, pull: pu>>bit&1 != 0}
		if p.driven && out>>bit&1 != 0 {
			p.v = 1
		}
		return p
	}
	x1, x2, y1, y2 := get(tsX1), get(tsX2), get(tsY1), get(tsY2)
	u, v := m.touchU, m.touchV
	if !m.touchDown {
		u, v = 0.5, 0.5
	}
	// conductance from each plate's contact point to fixed voltages
	plate := func(a, b pin, t float64) (g, gv float64) {
		add := func(p pin, r float64) {
			if p.driven {
				g += 1 / r
				gv += p.v / r
			} else if p.pull {
				g += 1 / (r + rPull)
				gv += 1 / (r + rPull)
			}
		}
		add(a, rPlate*t)
		add(b, rPlate*(1-t))
		return
	}
	ax, bx := plate(x1, x2, u)
	ay, by := plate(y1, y2, v)
	gt := 0.0
	if m.touchDown {
		gt = 1 / rTouch
	}
	var vx, vy float64
	if det := (ax+gt)*(ay+gt) - gt*gt; det > 1e-15 {
		vx = (bx*(ay+gt) + gt*by) / det
		vy = (by*(ax+gt) + gt*bx) / det
	} else {
		if ax > 0 {
			vx = bx / ax
		}
		if ay > 0 {
			vy = by / ay
		}
	}
	var p pin
	var vp float64
	switch ch {
	case 0:
		p, vp = x1, vx
	case 1:
		p, vp = y1, vy
	case 2:
		p, vp = x2, vx
	default:
		p, vp = y2, vy
	}
	if p.driven {
		vp = p.v
	}
	if vp < 0 {
		vp = 0
	} else if vp > 1 {
		vp = 1
	}
	return uint16(vp*4095 + 0.5) // the converter is 12-bit; the driver keeps the top 10
}
