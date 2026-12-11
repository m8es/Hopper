// Package iquest emulates LeapFrog's iQuest handheld (2003): a 90 x 64
// mono LCD, a 48-key keyboard and LeapFrog's 8051-based ASIC, the same
// family as the original LeapPad's (three 32 KB bank windows into a 24-bit
// address space, the FCxx register block, counters clocked from pins).
//
// What is known of the hardware, all from the console's own software:
//   - System ROM (4 MB) at address 0, work RAM from 0x400000.
//   - A 512 KB SST39VF040 storage flash in the data window from bank 0x200.
//   - The cartridge from bank 0x280 (20 MB), as on the LeapPad; FC2A bit 6
//     is set while one is in.
//   - The picture: 720 bytes, 90 columns by 8 pages of 8 rows, the top row
//     of each byte in bit 7; drawn at 0xC260 and copied to 0xC530 to show.
//   - FC01-FC04: a 32-bit clock in seconds (the auto power-off counts 180).
//   - Keyboard: FC49 low selects one of 6 rows, FC1F reads 8 columns, low
//     while pressed. Enter and Del are outside the matrix: FC48 bits 0 and
//     1, low while pressed.
//   - Timer 0 counts a 32768 Hz pin (a tick every 160 counts, about 205 a
//     second: animation scripts and countdowns), timer 1 an 8 kHz pin (the
//     keyboard scan).
//   - The sound unit is the LeapPad's (Hopper runs leappad's): FC1C takes a
//     command, acknowledged by FC00 bit 4 and INT1, whose handler runs the
//     sound engine and the software timers; FC1E reads the channels still
//     playing. The ROM holds the speech codebook at 0x900, as the LeapPad's.
package iquest

import (
	"leapemu/core/mcs51"
	"leapemu/systems/leappad"
)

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

// DefaultClock is the iQuest's CPU speed against CPUHz. Its system
// software draws its pictures in software against the timer 0 tick: too
// slow, and its animation scripts fall behind and stop with "Bad GCS Data"
// (2 times fails, 4 keeps time; 6 leaves room).
const DefaultClock = 6

// DefaultT0Hz is the rate of timer 0's pin.
const DefaultT0Hz = 32768

const (
	ramBank   = 0x80  // work RAM starts at 0x400000
	flashBank = 0x200 // storage flash starts at 16 MB
	cartBank  = 0x280 // the cartridge starts at 20 MB (as on the LeapPad)
	delayStep = 4     // machine cycles per count of the FCE5 delay counter (a guess)
	frontBuf  = 0xC530
	clockBase = 1000 // seconds on the clock at power-on
)

// Keys is the keyboard, row by row (row r, column c is Keys[r*8+c]), as the
// console's own character table has it. Lower-case letters are the special
// keys: d u r l the arrows, m Menu; '-' and '+' are the volume. Enter and
// Del are not in the matrix (see SetKey).
const Keys = "12345678" + "QWERTYUI" + "ASDFGHJK" + "ZXCVBNM." + "  aLPO09" + "durl-+m "

// rowBits is the FC49 pattern (inverted) that selects each keyboard row.
var rowBits = [6]byte{0x01, 0x02, 0x04, 0x08, 0x10, 0x80}

type Machine struct {
	CPU   mcs51.CPU
	ROM   []byte
	Cart  []byte // the cartridge in the slot, or nil
	RAM   []byte
	XRAM  [0x10000]byte
	Reg   [0x100]byte
	Bank  [3]uint16 // lower code window, upper code window, data window
	Flash []byte    // the storage flash (512 KB)
	fl    flashState

	// Down holds the keys pressed: bit c of Down[r] is row r, column c.
	Down [6]byte
	// Switch holds the keys on FC48: bit 0 Enter, bit 1 Del, set while
	// pressed.
	Switch byte

	// Clock is how many times faster than CPUHz the CPU runs (0 or 1: as
	// fast); the pins and the clock keep real time.
	Clock int

	// T0Hz is the rate of the pin timer 0 counts (DefaultT0Hz).
	T0Hz uint64

	// Off is set once the console has powered itself down.
	Off bool
	// FlashDirty is set when the storage flash changes.
	FlashDirty bool
	// SoundTrace, when set, sees each sound unit command and the parameter
	// block (debugging).
	SoundTrace func(cmd byte, block []byte)
	// Debug, when set, gets the characters the system software prints on
	// its debug port (FF91-FF93: a pointer's space, high and low byte).
	Debug func(c byte)

	snd    *leappad.Machine // the sound unit
	sndAcc uint64           // CPU cycles not yet run on the sound unit

	delayAt    uint64
	ackAt      uint64 // when the sound unit acknowledges its last command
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

// Apps of the system ROM's base software, as its app number (the start app
// is field 0x21 of the default record).
const (
	AppMenu  = 0x08
	AppTryMe = 0x0F
)

// StartAt makes the console start app instead of the one its system ROM
// chooses. This ROM's default record starts the store demo (Try Me), which
// plays once and switches the console off; AppMenu starts the main menu. It
// changes the machine's own copy of the ROM and returns false when the
// default record is not found.
func (m *Machine) StartAt(app byte) bool {
	if len(m.ROM) < 0x10140 {
		return false
	}
	p := uint32(m.ROM[0x1013C])<<24 | uint32(m.ROM[0x1013D])<<16 | uint32(m.ROM[0x1013E])<<8 | uint32(m.ROM[0x1013F])
	if p+0x22 > uint32(len(m.ROM)) || m.ROM[p+0x21] != AppTryMe && m.ROM[p+0x21] != AppMenu {
		return false
	}
	rom := append([]byte(nil), m.ROM...)
	rom[p+0x21] = app
	m.ROM = rom
	return true
}

// New makes an iQuest with the system ROM rom and a blank storage flash.
func New(rom []byte) *Machine {
	m := &Machine{ROM: rom, RAM: make([]byte, 0x400000), Flash: make([]byte, 0x80000), Clock: DefaultClock, T0Hz: DefaultT0Hz}
	for i := range m.Flash {
		m.Flash[i] = 0xFF
	}
	m.CPU.Bus = m
	m.Reset()
	return m
}

// Reset turns the console on again; the flash and RAM keep their contents.
func (m *Machine) Reset() {
	m.snd = leappad.NewSoundUnit(m.ROM, m.Cart)
	m.sndAcc = 0
	m.CPU.Reset()
	m.Reg = [0x100]byte{}
	m.Bank = [3]uint16{0, 1, 0}
	m.fl = flashState{}
	m.Off = false
	m.clockStart = m.CPU.Cycles
	m.delayAt = 0
}

func (m *Machine) phys(bank uint16, off uint16) byte {
	if bank >= cartBank {
		if len(m.Cart) == 0 {
			return 0xFF
		}
		return m.Cart[(uint32(bank-cartBank)*0x8000+uint32(off&0x7FFF))%uint32(len(m.Cart))]
	}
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
		if b := m.Bank[2]; b >= flashBank && b < cartBank {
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
		if b >= cartBank {
			return // the cartridge is read-only
		}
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
	case a == 0xFF93 && m.Debug != nil:
		p := uint16(m.XRAM[0xFF92])<<8 | uint16(v)
		switch m.XRAM[0xFF91] {
		case 0xFF:
			m.Debug(m.Code(p))
		case 0x01:
			m.Debug(m.XRAM[p])
		}
	}
	m.XRAM[a] = v
}

func (m *Machine) readReg(r byte) byte {
	switch r {
	case 0x00: // interrupt status: b4 the sound unit took a command
		return m.Reg[0] & 0x10
	case 0x1E: // sound channels still playing
		m.soundCatchUp()
		return m.snd.SoundActive()
	case 0x2F, 0x3F: // busy flags: never busy
		return 0
	case 0x01, 0x02, 0x03, 0x04: // the clock, big-endian seconds
		t := uint32(clockBase + (m.CPU.Cycles-m.clockStart)/m.hz())
		return byte(t >> (8 * (4 - uint(r))))
	case 0x06: // high bits of the lower (0-1) and upper (2-3) code windows
		return byte(m.Bank[0]>>8)&3 | byte(m.Bank[1]>>8)&3<<2
	case 0x08, 0x0A:
		return byte(m.Bank[(r-6)/2]>>8) & 3
	case 0x07, 0x09, 0x0B:
		return byte(m.Bank[(r-6)/2])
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
	case 0x2A: // b6: a cartridge is in
		if len(m.Cart) > 0 {
			return m.Reg[r] | 0x40
		}
		return m.Reg[r] &^ 0x40
	case 0xE5: // delay counter: counts down to zero
		d := (m.CPU.Cycles - m.delayAt) / (delayStep * uint64(m.clock()))
		if d >= uint64(m.Reg[r]) {
			return 0
		}
		return m.Reg[r] - byte(d)
	}
	return m.Reg[r]
}

func (m *Machine) writeReg(r byte, v byte) {
	if r == 0x00 { // interrupt status: write 1 to clear
		m.Reg[0] &^= v
		return
	}
	m.Reg[r] = v
	switch {
	case r == 0x1C: // sound unit command: acknowledged by status bit 4 and INT1, as on the LeapPad
		m.ackAt = m.CPU.Cycles + 50*uint64(m.clock())
		m.soundCatchUp()
		m.snd.SoundCommand(v, m.XRAM[0xF400:0xF500])
		if m.SoundTrace != nil {
			m.SoundTrace(v, m.XRAM[0xF462:0xF4E4])
		}
	case r >= 0x06 && r <= 0x0B:
		i := (r - 6) / 2
		m.Bank[i] = uint16(m.Reg[6+2*i]&3)<<8 | uint16(m.Reg[7+2*i])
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
		hz := m.hz()
		m.t0acc += k * m.T0Hz
		if m.t0acc >= hz {
			m.CPU.Pulse(0, int(m.t0acc/hz))
			m.t0acc %= hz
		}
		if m.sndAcc += k; m.sndAcc >= 2000*uint64(m.clock()) {
			m.soundCatchUp()
		}
		if m.ackAt != 0 && m.CPU.Cycles >= m.ackAt {
			m.ackAt = 0
			m.Reg[0] |= 0x10
			m.CPU.SFR[mcs51.TCON-0x80] |= 0x08 // INT1
		}
		m.t1acc += k * T1PinHz
		if m.t1acc >= hz {
			m.CPU.Pulse(1, int(m.t1acc/hz))
			m.t1acc %= hz
		}
		if m.CPU.SFR[mcs51.PCON-0x80]&0x02 != 0 { // power down
			m.Off = true
		}
	}
}

// soundCatchUp runs the sound unit up to the CPU.
func (m *Machine) soundCatchUp() {
	c := uint64(m.clock())
	if n := m.sndAcc / c; n > 0 {
		m.snd.SoundRun(int(n), m.XRAM[0xF400:0xF500])
		m.sndAcc -= n * c
	}
}

// TakeAudio returns the 16-bit stereo sound at leappad.AudioRate made
// since the last call.
func (m *Machine) TakeAudio() []byte { return m.snd.TakeAudio() }

// RunFrame runs one sixtieth of a second.
func (m *Machine) RunFrame() { m.Run(m.hz() / 60) }

func (m *Machine) clock() int {
	if m.Clock > 1 {
		return m.Clock
	}
	return 1
}

// hz is the CPU's machine cycles per second.
func (m *Machine) hz() uint64 { return CPUHz * uint64(m.clock()) }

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
// repeated character, the first), or Enter ('\n') or Del ('\b').
func (m *Machine) SetKey(ch byte, down bool) {
	if bit := map[byte]byte{'\n': 1, '\b': 2}[ch]; bit != 0 {
		if down {
			m.Switch |= bit
		} else {
			m.Switch &^= bit
		}
		return
	}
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
