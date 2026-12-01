package w55va91

// The keypad: a matrix of 6 rows by 10 columns on the GPIO block. The driver
// (built into the kernel, /dev/keypad, interrupt 2) drives rows 0-3 with
// +0x38 bits 0-3 and rows 4-5 with +0x28 bits 4-5, a row being selected by a
// low level, and reads the columns on port C (+0x4C bits 4-13), low when a key
// in a selected row is down. Between scans it holds every row low, so any
// key changes a column; port C pin n reports in the interrupt status (+0xB8)
// as bit 16+n, so the columns are bits 20-29, which raise interrupt 2.
//
// The key the driver makes of each position (its table at 0xC0277986) is a
// keyboard layout shared with other VTech products; the V.Reader wires only
// some of it to buttons.
const (
	IRQKeypad  = 2
	KeyRows    = 6
	KeyCols    = 10
	keyIntBits = 0x3ff << 20
)

// KeyCodes is the driver's code for each matrix position, by row.
var KeyCodes = [KeyRows][KeyCols]uint16{
	{0x82, 0x81, 0x8e, 0x84, 0x85, 0x86, 0x87, 0x83, 0x88, 0x7f},
	{'0', '9', '8', '7', '6', '5', '4', '3', '2', '1'},
	{'p', 'o', 'i', 'u', 'y', 't', 'r', 'e', 'w', 'q'},
	{0x08, 'l', 'k', 'j', 'h', 'g', 'f', 'd', 's', 'a'},
	{0x0d, 0xbe, 'm', 'n', 'b', 'v', 'c', 'x', 'z', 0x14},
	{0x89, 0x8d, '\'', '%', 0x80, ' ', 0x91, 0x8c, 0x8b, 0x90},
}

// rowLow reports whether the driver is selecting row r.
func (g *gpio) rowLow(r int) bool {
	if r < 4 {
		return g.r[0x38]>>r&1 == 0
	}
	return g.r[0x28]>>r&1 == 0
}

// columns is the level of the ten column pins (bit set = high), for the
// rows the driver selects now, or for all rows if all is true.
func (g *gpio) columns(all bool) uint32 {
	var low uint32
	for r := 0; r < KeyRows; r++ {
		if g.keys[r] != 0 && (all || g.rowLow(r)) {
			low |= g.keys[r]
		}
	}
	return ^low & 0x3ff
}

// Key presses or releases the key at row, col of the matrix.
func (m *Machine) Key(row, col int, down bool) {
	if row < 0 || row >= KeyRows || col < 0 || col >= KeyCols {
		return
	}
	g := &m.gpio
	before := g.columns(true)
	if down {
		g.keys[row] |= 1 << col
	} else {
		g.keys[row] &^= 1 << col
	}
	if ch := before ^ g.columns(true); ch != 0 {
		g.isr |= ch << 20
		m.aic.update()
	}
}

// The iXL has no keypad matrix: its four buttons are port C pins 3, 4, 5
// and 14 (+0x4C), low while pressed, each raising interrupt 2 through its
// bit (16 + pin) in the interrupt status. Hopper keeps which are down in
// keys[0].
const ixlKeyPins = 1<<3 | 1<<4 | 1<<5 | 1<<14

// IXL buttons, by their port C pin.
const (
	IXLKey3  = 3
	IXLKey4  = 4
	IXLKey5  = 5
	IXLKey14 = 14
)

// IXL is set while the console being run is an iXL (one console at a time).
var IXL bool

// IXLButton presses or releases the iXL button on port C pin pin.
func (m *Machine) IXLButton(pin int, down bool) {
	bit := uint32(1) << pin
	if bit&ixlKeyPins == 0 {
		return
	}
	g := &m.gpio
	was := g.keys[0]
	if down {
		g.keys[0] |= bit
	} else {
		g.keys[0] &^= bit
	}
	if was != g.keys[0] {
		g.isr |= bit << 16
		m.aic.update()
	}
}
