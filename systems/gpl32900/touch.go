package gpl32900

import (
	"fmt"
	"strings"
)

// The touch panel's calibration: tslib's seven numbers (pointercal), which
// turn the panel's raw readings into screen positions:
//
//	x = (c2 + c0*rx + c1*ry) / c6,  y = (c5 + c3*rx + c4*ry) / c6
//
// VTech's start-up prints them ("get touch data ok: ...") from the unit's
// own calibration; until then a typical unit's are used.
type touchCal [7]float64

var defaultCal = touchCal{-33184, 272, 32560247, 124, 20374, -1060667, 65536}

// raw turns a screen position into the panel's raw readings.
func (c touchCal) raw(sx, sy float64) (rx, ry uint32, ok bool) {
	a, b, e := c[0]/c[6], c[1]/c[6], c[2]/c[6]
	d, f, g := c[3]/c[6], c[4]/c[6], c[5]/c[6]
	det := a*f - b*d
	if det == 0 {
		return 0, 0, false
	}
	x, y := sx-e, sy-g
	fx := (f*x - b*y) / det
	fy := (-d*x + a*y) / det
	clamp := func(v float64) uint32 { return uint32(min(max(v+0.5, 0), 1023)) }
	return clamp(fx), clamp(fy), true
}

// Touch puts a finger on the screen at (x, y) (0-479, 0-271), or lifts it.
func (m *Machine) Touch(down bool, x, y int) {
	cal := m.cal
	if cal[6] == 0 {
		cal = defaultCal
	}
	rx, ry, ok := cal.raw(float64(x)+0.5, float64(y)+0.5)
	if !ok {
		return
	}
	m.SetPen(down, rx, ry)
}

// noteConsole watches the console for the calibration line.
func (m *Machine) noteConsole(b byte) {
	if b != '\n' {
		if len(m.conLine) < 200 {
			m.conLine = append(m.conLine, b)
		}
		return
	}
	line := string(m.conLine)
	m.conLine = m.conLine[:0]
	const key = "get touch data ok:"
	i := strings.Index(line, key)
	if i < 0 {
		return
	}
	var c touchCal
	if n, _ := fmt.Sscan(line[i+len(key):], &c[0], &c[1], &c[2], &c[3], &c[4], &c[5], &c[6]); n == 7 && c[6] != 0 {
		m.cal = c
	}
}
