package lf2000

import "math"

// Buttons, GPIO interrupts and the accelerometer.

// Button identifies a physical control on the tablet.
type Button int

const (
	BtnUp Button = iota
	BtnDown
	BtnLeft
	BtnRight
	BtnHome
	BtnVolUp
	BtnVolDown
	btnCount
)

// Pins from the kernel's gpio-keys table and this board's pin map. All are
// active-low. The firmware calls the Home button "Escape Button" (KEY_ESC).
var buttonPins = [btnCount]struct{ port, bit uint }{
	BtnUp:      {3, 15},
	BtnDown:    {3, 13},
	BtnLeft:    {3, 9},
	BtnRight:   {3, 10},
	BtnHome:    {3, 11},
	BtnVolUp:   {0, 14},
	BtnVolDown: {0, 13},
}

// SetButton presses or releases a button.
func (m *Machine) SetButton(b Button, down bool) {
	if b < 0 || b >= btnCount {
		return
	}
	m.SetGPIO(buttonPins[b].port, buttonPins[b].bit, !down)
}

// SetGPIO drives an input pad and raises the pin-change interrupt the way the
// pin's detect mode asks for.
func (m *Machine) SetGPIO(port, bit uint, high bool) {
	old := m.GPIOIn[port]>>bit&1 != 0
	if old == high {
		return
	}
	if high {
		m.GPIOIn[port] |= 1 << bit
	} else {
		m.GPIOIn[port] &^= 1 << bit
	}
	base := 0x14000 + uint32(port)*0x40
	mode := m.regs[base+0x08+uint32(bit/16)*4] >> (bit % 16 * 2) & 3
	both := m.regs[base+0x28]>>bit&1 != 0
	// 0 low level, 1 high level, 2 falling edge, 3 rising edge
	if both || (mode == 0 || mode == 2) && !high || (mode == 1 || mode == 3) && high {
		m.regs[base+0x14] |= 1 << bit
		m.gpioIRQ()
	}
}

func (m *Machine) gpioIRQ() {
	any := false
	for p := uint32(0); p < 4; p++ {
		if m.regs[0x14014+p*0x40]&m.regs[0x14010+p*0x40] != 0 {
			any = true
		}
	}
	m.SetIRQ(13, any)
}

// SetTilt leans the tablet away from lying flat. right and toward are the
// sines of the lean angles: right > 0 lowers the screen's right edge,
// toward > 0 lowers its bottom edge (the screen's own landscape edges).
func (m *Machine) SetTilt(right, toward float64) {
	gx, gy := -right, toward
	if l := gx*gx + gy*gy; l > 0.95 {
		k := math.Sqrt(0.95 / l)
		gx, gy = gx*k, gy*k
	}
	m.Gravity = [3]float64{gx, gy, math.Sqrt(1 - gx*gx - gy*gy)}
}

// Shake makes the accelerometer report a vigorous shake for the given time,
// starting now.
func (m *Machine) Shake(ns uint64) {
	m.shakeTo = m.NowNS + ns
}

// accelSample is called once per reading the driver takes.
func (m *Machine) accelSample() { m.shakeN++ }

// accel returns the BMA222's 8-bit readings (64 counts per g). At rest the
// tablet lies flat on its back: 1 g on Z (see Gravity).
func (m *Machine) accel() (x, y, z int8) {
	fx, fy, fz := m.Gravity[0]*64, m.Gravity[1]*64, m.Gravity[2]*64
	if m.NowNS < m.shakeTo {
		// Swing hard from one reading to the next, whatever rate the driver
		// samples at (a fixed sine could fall in step with the sampling).
		k := m.shakeN
		sx, sy, sz := 1.0, 1.0, 1.0
		if k&1 != 0 {
			sx = -1
		}
		if k&2 != 0 {
			sy = -1
		}
		if (k+1)&2 != 0 {
			sz = -1
		}
		ease := math.Min(1, float64(m.shakeTo-m.NowNS)/1e8) // settle over the last 0.1 s
		fx += 110 * sx * ease
		fy += 90 * sy * ease
		fz += 50 * sz * ease
	}
	cl := func(f float64) int8 {
		if f > 127 {
			f = 127
		}
		if f < -128 {
			f = -128
		}
		return int8(f)
	}
	return cl(fx), cl(fy), cl(fz)
}
