package lf1000

// Buttons. On the Didj they are GPIO port C pins 0-13, low when pressed
// (the LF1000 board's "DIDJ_*" pin map): left, right, up, down, L, -, -, R,
// A, B, Home, Hint, Pause, Brightness. The volume wheel is ADC channel 1.
// The keypad driver uses level-detect interrupts, switching the pin between
// "low" (wait for press) and "high" (wait for release).

// Button names, as Hopper's controls use them.
var Buttons = map[string]int{
	"Left": 0, "Right": 1, "Up": 2, "Down": 3, "L": 4, "R": 7,
	"A": 8, "B": 9, "Home": 10, "Hint": 11, "Pause": 12, "Brightness": 13,
}

// ExplorerButtons are the Leapster Explorer's, also port C but wired
// otherwise (its kernel's pin table for the Emerald board).
var ExplorerButtons = map[string]int{
	"Down": 0, "Right": 1, "VolumeDown": 2, "A": 3, "Pause": 4, "Hint": 5, "R": 6,
	"VolumeUp": 7, "Left": 8, "Up": 9, "Brightness": 10, "B": 11, "Home": 12, "L": 13,
}

const buttonPort = 2 // port C

// SetButton presses or releases a button.
func (m *Machine) SetButton(name string, down bool) {
	table := Buttons
	if m.MachID == ExplorerMachID {
		table = ExplorerButtons
	}
	pin, ok := table[name]
	if !ok {
		return
	}
	old := m.pad(buttonPort)
	if down {
		m.GPIOIn[buttonPort] &^= 1 << pin
	} else {
		m.GPIOIn[buttonPort] |= 1 << pin
	}
	m.gpioDetect(buttonPort, old)
}

// pad is the level of a port's pins (outputs as driven, inputs as fed).
func (m *Machine) pad(port uint32) uint32 {
	out, oe := m.regs[offGPIO+port*0x40], m.regs[offGPIO+port*0x40+4]
	return out&oe | m.GPIOIn[port]&^oe
}

// gpioDetect latches the interrupt-pending bits of a port: level modes
// (0 low, 1 high) while the level holds, edge modes (2 falling, 3 rising)
// when it changed from old.
func (m *Machine) gpioDetect(port, old uint32) {
	b := offGPIO + port*0x40
	now := m.pad(port)
	en := m.regs[b+0x10]
	var hit uint32
	for pin := uint32(0); pin < 32; pin++ {
		bit := uint32(1) << pin
		if en&bit == 0 {
			continue
		}
		var mode uint32
		if pin < 16 {
			mode = m.regs[b+0x08] >> (pin * 2) & 3
		} else {
			mode = m.regs[b+0x0c] >> ((pin - 16) * 2) & 3
		}
		lv, was := now&bit != 0, old&bit != 0
		switch mode {
		case 0:
			if !lv {
				hit |= bit
			}
		case 1:
			if lv {
				hit |= bit
			}
		case 2:
			if was && !lv {
				hit |= bit
			}
		case 3:
			if !was && lv {
				hit |= bit
			}
		}
	}
	m.regs[b+0x14] |= hit
	m.gpioIRQ()
}

// SetVolume sets the volume wheel (0 to 1).
func (m *Machine) SetVolume(v float64) {
	m.adc.Channel[1] = uint16(max(0, min(1, v)) * 1023)
}
