package gpl32900

// GPIO (0x9000A000): four channels (A-D) of 32 pins. Register layout from
// reg_gpio.h: enable, output data, direction (1 = input), polarity,
// sticky, interrupt enable and pending, debounce, wake-up, then the pin
// status (input data) at 0xA0.

const gpioBase = 0x9000A000

// Buttons of the InnoTab 2 (model 1368, key_driver config 4): the power
// button on pin GPC3 (active low), the others read by the microcontroller
// on the I2C bus (its "virtual pins" D0-D6).
const (
	BtnExit     = iota // D0
	BtnHelp            // D1
	BtnVolDn           // D2
	BtnVolUp           // D3
	BtnBrightDn        // D4
	BtnShutter         // D5
	BtnBrightUp        // D6
	BtnPower           // GPC3
	btnCount
)

type gpio struct {
	r  [0x30]uint32 // registers 0x00-0xBF by word
	In [4]uint32    // pin levels from outside (pull-ups: high)
}

func (m *Machine) gpioRead(off uint32) uint32 {
	g := &m.gpio
	if off >= 0xa0 && off < 0xb0 {
		ch := (off - 0xa0) >> 2
		out, dir := g.r[(0x10>>2)+ch], g.r[(0x20>>2)+ch]
		return out&^dir | g.In[ch]&dir
	}
	if off < 0xc0 {
		return g.r[off>>2]
	}
	return 0
}

func (m *Machine) gpioWrite(off, v uint32) {
	g := &m.gpio
	if off >= 0x60 && off < 0x70 { // pending: a 1 clears
		g.r[off>>2] &^= v
		return
	}
	if off < 0xc0 {
		g.r[off>>2] = v
	}
}

// SetButton presses or releases one of the console's buttons.
func (m *Machine) SetButton(b int, down bool) {
	if b < 0 || b >= btnCount {
		return
	}
	if b == BtnPower {
		if down {
			m.gpio.In[2] &^= 1 << 3
		} else {
			m.gpio.In[2] |= 1 << 3
		}
		return
	}
	if down {
		m.mcu.Keys |= 1 << b
	} else {
		m.mcu.Keys &^= 1 << b
	}
}
