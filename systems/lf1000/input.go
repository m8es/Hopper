package lf1000

import "sync"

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
	v := out&oe | m.GPIOIn[port]&^oe
	if port == 0 && m.MachID == ExplorerMachID {
		v = m.panelPins(v, out, oe)
	}
	return v
}

// The Leapster Explorer's touch panel is a four-wire resistive one on port
// A: X1 pin 11, Y1 pin 12, X2 pin 13, Y2 pin 14 (its kernel's pin table).
// Each pair are the two ends of one plate, so an undriven end reads the
// level its other end is driven to; the kernel checks exactly that at boot
// before it registers the touch screen.
const (
	panelX1, panelY1, panelX2, panelY2 = 11, 12, 13, 14
)

// touchState is where the Explorer's panel is pressed. It lives beside the
// Machine (not in it) so save states keep their layout.
type touchState struct {
	x, y int // screen pixels
	down bool
}

var touches sync.Map // *Machine -> *touchState

func (m *Machine) touch() *touchState {
	if t, ok := touches.Load(m); ok {
		return t.(*touchState)
	}
	t, _ := touches.LoadOrStore(m, &touchState{})
	return t.(*touchState)
}

// SetTouch presses (or lifts) the Leapster Explorer's touch screen at a
// screen pixel (320 x 240).
func (m *Machine) SetTouch(x, y int, down bool) {
	t := m.touch()
	t.x, t.y, t.down = max(0, min(319, x)), max(0, min(239, y)), down
}

// panelRaw turns a screen pixel into the ADC readings the panel gives for
// it, the inverse of the calibration the system falls back on when the
// console has none of its own (setcal's DEFAULT: -29676 -170 25786444
// -632 -26927 21441222 65536, tslib order).
func panelRaw(sx, sy int) (rx, ry int) {
	rx, ry = 500, 500
	for i := 0; i < 3; i++ {
		rx = (25786444 - 170*ry - 65536*sx) / 29676
		ry = (21441222 - 632*rx - 65536*sy) / 26927
	}
	return max(0, min(1023, rx)), max(0, min(1023, ry))
}

// panelWander is how far a held finger's readings move (in ADC steps).
var panelWander = [...]int{0, 3, -2, 1, -3, 2, -1}

// panelADC is what ADC channels 4-7 (X1, Y1, X2, Y2) read. Each plate is a
// resistor between its two ends: an end the software drives reads its own
// level, an undriven end the level of a driven one. A plate with neither
// end driven reads, where it is pressed, the other plate's voltage at that
// spot (its own pull-ups otherwise). The touch driver uses this to read
// both positions, and with both plates pulled low or high to tell a touch
// from none.
func (m *Machine) panelADC(ch int) uint16 {
	pins := [4]uint32{panelX1, panelY1, panelX2, panelY2}
	b := uint32(offGPIO)
	out, oe := m.regs[b], m.regs[b+4]
	pull := m.regs[b+0x1c] // pull-up enables (GPIOxPUENB)
	t := m.touch()
	rx, ry := panelRaw(t.x, t.y)
	if t.down {
		// A held finger's readings wander a little, as on a real panel
		// (see lf2000's touchWander: the touch library holds a sample
		// back until the next one differs).
		i := m.NowNS / 4e6
		rx = max(0, min(1023, rx+panelWander[i%7]))
		ry = max(0, min(1023, ry+panelWander[(i+3)%7]))
	}
	level := func(p uint32) int { return int(out>>p&1) * 1023 }
	driven := func(p uint32) bool { return oe>>p&1 != 0 }
	// plate 0 is X (pins X1, X2: channels 4, 6), plate 1 is Y (5, 7)
	ends := func(plate int) (a, b uint32) {
		if plate == 0 {
			return panelX1, panelX2
		}
		return panelY1, panelY2
	}
	// the voltage a plate has at the pressed spot, and whether it has any
	contact := func(plate int) (int, bool) {
		e1, e2 := ends(plate)
		switch {
		case driven(e1) && driven(e2):
			v1, v2 := level(e1), level(e2)
			pos := ry // the Y plate's gradient is read on the X plate as "y"
			if plate == 1 {
				pos = rx
			}
			if v1 == v2 {
				return v1, true
			}
			if v1 > v2 {
				return pos, true
			}
			return 1023 - pos, true
		case driven(e1):
			return level(e1), true
		case driven(e2):
			return level(e2), true
		}
		return 0, false
	}
	p := pins[ch-4]
	plate := (ch - 4) & 1
	if driven(p) {
		return uint16(level(p))
	}
	if v, ok := contact(plate); ok {
		// one end driven: the plate carries that level, though a press
		// that leaks to a plate held at the other level pulls it part way
		if t.down {
			if w, ok2 := contact(1 - plate); ok2 && w != v {
				if v > w {
					return uint16(v * 6 / 10)
				}
				return uint16(v + (1023-v)*4/10)
			}
		}
		return uint16(v)
	}
	if t.down {
		if w, ok := contact(1 - plate); ok {
			return uint16(w)
		}
	}
	if pull>>p&1 != 0 {
		return 1023
	}
	return 0
}

func (m *Machine) panelPins(v, out, oe uint32) uint32 {
	follow := func(drive, end uint32) {
		if oe&(1<<drive) != 0 && oe&(1<<end) == 0 {
			v = v&^(1<<end) | (out>>drive&1)<<end
		}
	}
	follow(panelX1, panelX2)
	follow(panelX2, panelX1)
	follow(panelY1, panelY2)
	follow(panelY2, panelY1)
	return v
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
