// Package iquest emulates LeapFrog's iQuest handheld (2003): a 90 x 64
// mono LCD, a 48-key keyboard and LeapFrog's 8051-based ASIC, the same
// family as the original LeapPad's (three 32 KB bank windows into a 24-bit
// address space, the FCxx register block, counters clocked from pins).
//
// What is known of the hardware, all from the console's own software:
//   - System ROM (4 MB) at address 0, work RAM from 0x400000.
//   - A 512 KB SST39VF040 storage flash in the data window from bank 0x200.
//   - The picture: 720 bytes, 90 columns by 8 pages of 8 rows, the top row
//     of each byte in bit 7; drawn at 0xC260 and copied to 0xC530 to show.
//   - FC01-FC04: a 32-bit clock in seconds (the auto power-off counts 180).
//   - Keyboard: FC49 low selects one of 6 rows, FC1F reads 8 columns, low
//     while pressed. FC48 bits 0-1 are two more switches, low when closed.
//   - Timer 0 counts a 160 kHz pin (a 1 ms tick), timer 1 an 8 kHz pin
//     (the keyboard scan), as on the LeapPad.
package iquest

import "leapemu/core/mcs51"

// Screen size in pixels.
const (
	ScreenW = 90
	ScreenH = 64
)

// Clock rates (the LeapPad's; the iQuest sets its counters the same way).
const (
	CPUHz   = 1000000 // machine cycles per second
	T0PinHz = 160000
	T1PinHz = 8000
)

const (
	ramBank   = 0x80  // work RAM starts at 0x400000
	flashBank = 0x200 // storage flash starts at 16 MB
	delayStep = 4     // machine cycles per count of the FCE5 delay counter (a guess)
	frontBuf  = 0xC530
	clockBase = 1000 // seconds on the clock at power-on
)

// Keys is the keyboard, row by row (row r, column c is Keys[r*8+c]), as the
// console's own character table has it. Lower-case letters are the special
// keys: d u r l the arrows, a Answer, m Menu; '-' and '+' are the volume.
const Keys = "12345678" + "QWERTYUI" + "ASDFGHJK" + "ZXCVBNM." + "  aLPO09" + "durl-+m "

// rowBits is the FC49 pattern (inverted) that selects each keyboard row.
var rowBits = [6]byte{0x01, 0x02, 0x04, 0x08, 0x10, 0x80}

type Machine struct {
	CPU   mcs51.CPU
	ROM   []byte
	RAM   []byte
	XRAM  [0x10000]byte
	Reg   [0x100]byte
	Bank  [3]uint16 // lower code window, upper code window, data window
	Flash []byte    // the storage flash (512 KB)
	fl    flashState

	// Down holds the keys pressed: bit c of Down[r] is row r, column c.
	Down [6]byte
	// Switch holds FC48's two switches: bit set while closed.
	Switch byte

	// Off is set once the console has powered itself down.
	Off bool
	// FlashDirty is set when the storage flash changes.
	FlashDirty bool

	delayAt    uint64
	t0acc      uint64
	t1acc      uint64
	clockStart uint64 // CPU cycles at power-on
}

type flashState struct {
	Step  int // 0 idle, 1 had AA, 2 had AA 55
	Erase bool
	Prog  bool
	ID    bool
}

// New makes an iQuest with the system ROM rom and a blank storage flash.
func New(rom []byte) *Machine {
	m := &Machine{ROM: rom, RAM: make([]byte, 0x400000), Flash: make([]byte, 0x80000)}
	for i := range m.Flash {
		m.Flash[i] = 0xFF
	}
	m.CPU.Bus = m
	m.Reset()
	return m
}

// Reset turns the console on again; the flash and RAM keep their contents.
func (m *Machine) Reset() {
	m.CPU.Reset()
	m.Reg = [0x100]byte{}
	m.Bank = [3]uint16{0, 1, 0}
	m.fl = flashState{}
	m.Off = false
	m.clockStart = m.CPU.Cycles
	m.delayAt = 0
}

func (m *Machine) phys(bank uint16, off uint16) byte {
	a := (uint32(bank)*0x8000 + uint32(off&0x7FFF)) & 0x7FFFFF
	if a < 0x400000 {
		if a < uint32(len(m.ROM)) {
			return m.ROM[a]
		}
		return 0xFF
	}
	return m.RAM[a-0x400000]
}

// Code reads program memory through the two code windows.
func (m *Machine) Code(a uint16) byte {
	if a < 0x8000 {
		return m.phys(m.Bank[0], a)
	}
	return m.phys(m.Bank[1], a)
}

// XRead reads external data memory.
func (m *Machine) XRead(a uint16) byte {
	switch {
	case a < 0x8000:
		if b := m.Bank[2]; b >= flashBank {
			return m.flashRead((uint32(b-flashBank)*0x8000 + uint32(a)) & 0x7FFFF)
		}
		return m.phys(m.Bank[2], a)
	case a >= 0xFC00 && a < 0xFD00:
		return m.readReg(byte(a))
	}
	return m.XRAM[a]
}

// XWrite writes external data memory.
func (m *Machine) XWrite(a uint16, v byte) {
	switch {
	case a < 0x8000:
		b := m.Bank[2]
		if b >= flashBank {
			m.flashWrite((uint32(b-flashBank)*0x8000+uint32(a))&0x7FFFF, v)
			return
		}
		if p := (uint32(b)*0x8000 + uint32(a)) & 0x7FFFFF; p >= 0x400000 {
			m.RAM[p-0x400000] = v
		}
		return
	case a >= 0xFC00 && a < 0xFD00:
		m.writeReg(byte(a), v)
		return
	}
	m.XRAM[a] = v
}

func (m *Machine) readReg(r byte) byte {
	switch r {
	case 0x00, 0x2F, 0x3F: // interrupt status and busy flags: never busy
		return 0
	case 0x01, 0x02, 0x03, 0x04: // the clock, big-endian seconds
		t := uint32(clockBase + (m.CPU.Cycles-m.clockStart)/CPUHz)
		return byte(t >> (8 * (4 - uint(r))))
	case 0x06, 0x07, 0x08, 0x09, 0x0A, 0x0B:
		b := m.Bank[(r-6)/2]
		if r&1 == 0 {
			return byte(b >> 8)
		}
		return byte(b)
	case 0x1F: // keyboard columns of the selected rows, low while pressed
		v := byte(0xFF)
		sel := ^m.Reg[0x49]
		for i, bit := range rowBits {
			if sel&bit != 0 {
				v &^= m.Down[i]
			}
		}
		return v
	case 0x48:
		return ^(m.Switch & 3)
	case 0xE5: // delay counter: counts down to zero
		d := (m.CPU.Cycles - m.delayAt) / delayStep
		if d >= uint64(m.Reg[r]) {
			return 0
		}
		return m.Reg[r] - byte(d)
	}
	return m.Reg[r]
}

func (m *Machine) writeReg(r byte, v byte) {
	m.Reg[r] = v
	switch {
	case r >= 0x06 && r <= 0x0B:
		i := (r - 6) / 2
		m.Bank[i] = uint16(m.Reg[6+2*i])<<8 | uint16(m.Reg[7+2*i])
	case r == 0xE5:
		m.delayAt = m.CPU.Cycles
	}
}

func (m *Machine) flashRead(o uint32) byte {
	if m.fl.ID {
		switch o & 3 {
		case 0:
			return 0xBF // SST
		case 1:
			return 0xD7 // SST39VF040
		}
		return 0
	}
	return m.Flash[o]
}

func (m *Machine) flashWrite(o uint32, v byte) {
	f := &m.fl
	if f.Prog {
		m.Flash[o] &= v
		f.Prog = false
		m.FlashDirty = true
		return
	}
	erase := func(base, n uint32) {
		for i := base; i < base+n && i < uint32(len(m.Flash)); i++ {
			m.Flash[i] = 0xFF
		}
		f.Erase = false
		m.FlashDirty = true
	}
	switch {
	case v == 0xF0 || v == 0xFF:
		f.ID, f.Step, f.Erase = false, 0, false
	case f.Step == 0 && v == 0xAA:
		f.Step = 1
	case f.Step == 0 && v == 0x90: // Intel-style ID probe
		f.ID = true
	case f.Step == 1 && v == 0x55:
		f.Step = 2
	case f.Step == 2:
		f.Step = 0
		switch {
		case v == 0x90:
			f.ID = true
		case v == 0xA0:
			f.Prog = true
		case v == 0x80:
			f.Erase = true
		case v == 0x30 && f.Erase:
			erase(o&^0xFFF, 0x1000)
		case v == 0x50 && f.Erase:
			erase(o&^0xFFFF, 0x10000)
		case v == 0x10 && f.Erase:
			erase(0, uint32(len(m.Flash)))
		}
	default:
		f.Step = 0
	}
}

// Run runs the console for n machine cycles, or until it powers down.
func (m *Machine) Run(n uint64) {
	end := m.CPU.Cycles + n
	for !m.Off && m.CPU.Cycles < end {
		k := uint64(m.CPU.Step())
		m.t0acc += k * T0PinHz
		if m.t0acc >= CPUHz {
			m.CPU.Pulse(0, int(m.t0acc/CPUHz))
			m.t0acc %= CPUHz
		}
		m.t1acc += k * T1PinHz
		if m.t1acc >= CPUHz {
			m.CPU.Pulse(1, int(m.t1acc/CPUHz))
			m.t1acc %= CPUHz
		}
		if m.CPU.SFR[mcs51.PCON-0x80]&0x02 != 0 { // power down
			m.Off = true
		}
	}
}

// RunFrame runs one sixtieth of a second.
func (m *Machine) RunFrame() { m.Run(CPUHz / 60) }

// Pixel reports whether the LCD pixel at x, y is dark.
func (m *Machine) Pixel(x, y int) bool {
	b := m.XRAM[frontBuf+(y>>3)*ScreenW+x]
	return b>>(7-uint(y&7))&1 != 0
}

// LCD colours: the dark pixels and the glass.
var (
	inkRGB   = [3]byte{0x26, 0x2E, 0x28}
	glassRGB = [3]byte{0xB4, 0xBE, 0xA6}
)

// Screen draws the LCD into pix (ScreenW x ScreenH RGBA). A powered-down
// console's screen is blank.
func (m *Machine) Screen(pix []byte) {
	for y := 0; y < ScreenH; y++ {
		for x := 0; x < ScreenW; x++ {
			c := glassRGB
			if !m.Off && m.Pixel(x, y) {
				c = inkRGB
			}
			o := 4 * (y*ScreenW + x)
			pix[o], pix[o+1], pix[o+2], pix[o+3] = c[0], c[1], c[2], 0xFF
		}
	}
}

// SetKey presses or lets go of the key with character ch in Keys (for a
// repeated character, the first).
func (m *Machine) SetKey(ch byte, down bool) {
	for i := 0; i < len(Keys); i++ {
		if Keys[i] == ch {
			m.SetKeyAt(i/8, i%8, down)
			return
		}
	}
}

// SetKeyAt presses or lets go of the key at row r, column c.
func (m *Machine) SetKeyAt(r, c int, down bool) {
	if r < 0 || r >= 6 || c < 0 || c >= 8 {
		return
	}
	if down {
		m.Down[r] |= 1 << uint(c)
	} else {
		m.Down[r] &^= 1 << uint(c)
	}
}
