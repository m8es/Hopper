// Package leappad emulates the original LeapFrog LeapPad (1999-2004) and its
// book cartridges.
//
// The base unit's chip is an 8032-type core (MCS-51) with LeapFrog's own
// peripherals: three 32 KB bank windows into a 24-bit address space, a pen
// position digitiser, a speech and music unit and an EEPROM. Book cartridges
// ("LeapPad Univ Cart") carry their own system software, so no base ROM is
// needed: Hopper starts the cartridge the way the base does.
package leappad

import (
	"bytes"
	"strings"

	"leapemu/core/mcs51"
)

// Cart is the bank number where the cartridge's first byte appears in the
// 24-bit address space (bank = address / 0x8000).
const CartBank = 0x280

// delayStep is the machine cycles per count of the FCE5 delay counter (a guess).
const delayStep = 4

type Machine struct {
	CPU  mcs51.CPU
	Cart []byte
	Base []byte  // base unit ROM at address 0 (chip select 0)
	Geom PenGeom // where the book sits on the page pictures
	// SpeechGuess, without a Codebook, plays the book's speech through the
	// LFC decoder with Hopper's stand-in codebook (nonzero) or not at all.
	SpeechGuess int
	// Codebook is the LFC speech codebook from the base unit's ROM
	// (CodebookSize bytes from CodebookOffset); with it the book's speech
	// plays through the real decoder.
	Codebook []byte
	realBase bool // Base is the base unit's own ROM (mirrored in its 4 MB)
	EE       *i2cEEPROM
	XRAM     [0x10000]byte // external data (registers live in FC00-FCFF)
	Bank     [3]uint16     // lower code window, upper code window, data window

	Reg      [0x100]byte // FC00-FCFF as last written
	delayAt  uint64
	t0acc    uint64
	ackAt    uint64
	pc       *penCal
	snd      soundUnit
	clips    []uint32
	adcCmd   []byte
	adcOut   []uint16
	adcAt    uint64
	ADCTrace func(cmd byte, v uint16)
	// Pen: where the pen touches, as fractions of the writing surface
	// (0..1 left to right and top to bottom), and whether it is down.
	PenX, PenY float64
	PenDown    bool
	penSeen    bool
	ADC        func(cmd byte) uint16 // replaces the digitiser model (experiments)
	Cmds       []byte                // sound unit commands (debugging)
	t1acc      uint64
	Serial     []byte // debug text sent on the serial port

	// Trace, when set, sees every register access (debugging).
	Trace     func(write bool, addr uint16, v byte)
	XTrace    func(addr uint16, v byte) // external RAM writes (debugging)
	BaseTrace func(a uint32)
	CmdTrace  func(v byte)
	DataTrace func(a uint32) // data-window reads (debugging)

	// Spread is the spread the book has turned to ("1011" for pages 10-11),
	// as its log reports after a GO touch; SpreadSeq counts the changes.
	Spread    string
	SpreadSeq int
	line      []byte
	sinceX    int // lines since "[SpreadX]"; large when not expecting one

	Clock int // CPU speed multiplier (see clock)

	// Switches is the LittleTouch LeapPad's grid of touch switches under the
	// book: bit c of Switches[r] is row r (0-4, top to bottom), column c
	// (0-11, left to right across the open book) pressed.
	Switches [5]uint16
	BootBase bool // start from the base unit's ROM (the LittleTouch LeapPad)

	shapeHook *shapeHook // TouchAreas' copies only
	shapeAt   func()
}

func New(cart []byte) *Machine {
	m := &Machine{Cart: cart, Base: makeBase(cart), Geom: DefaultGeom, sinceX: 1 << 20, EE: newEEPROM(2048), pc: findPenCal(cart), Clock: kernelClock(cart)}
	defaultEEPROM(m.EE)
	m.CPU.Bus = m
	m.CPU.Serial = func(v byte) {
		if len(m.Serial) > 1<<16 {
			m.Serial = append(m.Serial[:0], m.Serial[1<<15:]...)
		}
		m.Serial = append(m.Serial, v)
		m.serialLine(v)
	}
	m.Reset()
	return m
}

func (m *Machine) Reset() {
	m.CPU.Reset()
	m.Reg = [0x100]byte{}
	m.snd = soundUnit{}
	m.adcCmd, m.adcOut = nil, nil
	m.ackAt = 0
	m.Bank = [3]uint16{CartBank, CartBank, 0}
	if m.BootBase {
		m.Bank = [3]uint16{0, 0, 0} // the base unit's kernel starts, and launches the cartridge
	}
	m.setBankRegs()
}

// UseLittleTouchBase puts the LittleTouch LeapPad's base ROM at address 0
// and starts the machine from it, as the console does: its kernel finds the
// cartridge and launches it. (LittleTouch cartridges do not start on their
// own.) The ROM is used as it is.
func (m *Machine) UseLittleTouchBase(rom []byte) {
	n := 1
	for n < len(rom) {
		n <<= 1
	}
	b := make([]byte, n)
	copy(b, rom)
	for i := len(rom); i < n; i++ {
		b[i] = 0xFF
	}
	m.Base, m.realBase, m.BootBase = b, true, true
	m.Reset()
}

func (m *Machine) setBankRegs() {
	for i, b := range m.Bank {
		m.Reg[6+2*i] = byte(b >> 8)
		m.Reg[7+2*i] = byte(b)
	}
}

// phys reads a byte of the 24-bit address space.
func (m *Machine) phys(bank uint16, off uint16) byte {
	a := uint32(bank)*0x8000 + uint32(off&0x7FFF)
	c := uint32(CartBank) * 0x8000
	if a >= c && a-c < uint32(len(m.Cart)) {
		return m.Cart[a-c]
	}
	if m.BaseTrace != nil && a < c {
		m.BaseTrace(a)
	}
	if a < uint32(len(m.Base)) {
		return m.Base[a]
	}
	if m.realBase && a < 0x400000 {
		return m.Base[a&uint32(len(m.Base)-1)]
	}
	return 0xFF
}

func (m *Machine) Code(addr uint16) byte {
	if addr < 0x8000 {
		return m.phys(m.Bank[0], addr)
	}
	return m.phys(m.Bank[1], addr)
}

func (m *Machine) XRead(addr uint16) byte {
	switch {
	case addr < 0x8000:
		if m.DataTrace != nil {
			m.DataTrace(uint32(m.Bank[2])*0x8000 + uint32(addr))
		}
		return m.phys(m.Bank[2], addr)
	case addr >= 0xFC00 && addr < 0xFD00:
		v := m.readReg(byte(addr))
		if m.Trace != nil {
			m.Trace(false, addr, v)
		}
		return v
	}
	return m.XRAM[addr]
}

func (m *Machine) XWrite(addr uint16, v byte) {
	switch {
	case addr < 0x8000:
		return
	case addr >= 0xFC00 && addr < 0xFD00:
		if m.Trace != nil {
			m.Trace(true, addr, v)
		}
		m.writeReg(byte(addr), v)
		return
	}
	if m.XTrace != nil {
		m.XTrace(addr, v)
	}
	m.XRAM[addr] = v
}

func (m *Machine) readReg(r byte) byte {
	switch r {
	case 0x48, 0x49: // LittleTouch: the switch grid's columns, low when pressed
		return m.switchCols(r)
	case 0x06: // high bits of the lower (0-1) and upper (2-3) code windows
		return byte(m.Bank[0]>>8)&3 | byte(m.Bank[1]>>8)&3<<2
	case 0x08, 0x0A:
		return byte(m.Bank[(r-6)/2]>>8) & 3
	case 0x1F: // b3: the EEPROM's data line
		v := m.Reg[r] &^ 0x08
		if m.EE.line() {
			v |= 0x08
		}
		return v
	case 0x1E: // sound channels still playing
		return m.soundActive()
	case 0x2A: // digitiser status: b1 result waiting, b2 room for a command
		v := m.Reg[r] &^ 0x06
		if len(m.adcOut) > 0 {
			v |= 0x02
		}
		if len(m.adcCmd) < 2 {
			v |= 0x04
		}
		return v
	case 0x18:
		if len(m.adcOut) > 0 {
			return byte(m.adcOut[0] >> 8)
		}
		return 0
	case 0x19:
		if len(m.adcOut) > 0 {
			v := byte(m.adcOut[0])
			m.adcOut = m.adcOut[1:]
			return v
		}
		return 0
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
	switch r {
	case 0x00: // interrupt status: write 1 to clear
		m.Reg[0] &^= v
		return
	case 0x1F, 0x33: // EEPROM clock (FC1F b2) and data (FC33 b3, open drain)
		m.Reg[r] = v
		m.EE.set(m.Reg[0x1F]&0x04 != 0, m.Reg[0x33]&0x08 == 0) // b3 set pulls data low
		return
	case 0x16: // b4 low holds the digitiser in reset: its queues empty
		m.Reg[r] = v
		if v&0x10 == 0 {
			m.adcCmd, m.adcOut = m.adcCmd[:0], m.adcOut[:0]
		}
		return
	case 0x17: // digitiser: start a conversion
		m.Reg[r] = v
		m.adcCmd = append(m.adcCmd, v)
		if len(m.adcCmd) == 1 {
			m.adcAt = m.CPU.Cycles + adcCycles*uint64(m.clock())
		}
		return
	case 0x1C: // sound unit command: acknowledged by status bit 4 and INT1
		m.Reg[r] = v
		switch {
		case v&0x80 != 0:
			m.soundStart(int(v & 7))
		case v&0x40 != 0: // stop
			m.snd.v[v&7].on = false
		case v&0xF8 == 0x10 || v == 0x25 || v&0xF8 == 0x20: // release
			m.soundRelease(int(v & 7))
		}
		m.Cmds = append(m.Cmds, v)
		if m.CmdTrace != nil {
			m.CmdTrace(v)
		}
		m.ackAt = m.CPU.Cycles + 50*uint64(m.clock())
		return
	}
	m.Reg[r] = v
	if r == 0xE5 {
		m.delayAt = m.CPU.Cycles
	}
	if r >= 6 && r <= 0x0B {
		i := (r - 6) / 2
		m.Bank[i] = uint16(m.Reg[6+2*i]&3)<<8 | uint16(m.Reg[7+2*i])
	}
}

// atCode reports whether the CPU is about to run the cartridge code at
// bank:pc (pc as in the upper window), through either code window: the
// 2001 kernel also runs library code through the lower one.
func (m *Machine) atCode(bank, pc uint16) bool {
	if m.CPU.PC >= 0x8000 {
		return m.CPU.PC == pc && m.Bank[1] == bank
	}
	return m.CPU.PC == pc-0x8000 && m.Bank[0] == bank
}

// Clock is how many times faster than CPUHz the CPU runs against the rest
// of the machine (0 or 1: as fast). The 1999 kernels (Bounce, Tigger,
// Bounce) sequence their sound in software, which takes nearly all of a
// 1 MHz CPU: they answer the pen only after seconds, and not at all while a
// page's music plays. At six times the speed they run as books do. Later
// kernels are timed at 1.
func (m *Machine) clock() int {
	if m.Clock > 1 {
		return m.Clock
	}
	return 1
}

// hz is the CPU's machine cycles per second.
func (m *Machine) hz() uint64 { return CPUHz * uint64(m.clock()) }

// Clock rates (guesses until measured).
const (
	CPUHz   = 1000000 // machine cycles per second
	T0PinHz = 160000  // T0 counter input: 160 counts per system tick of 1 ms
	T1PinHz = 8000    // T1 counter input: the sample clock
)

// Run runs n machine cycles.
func (m *Machine) Run(n int) {
	n *= m.clock()
	hz := m.hz()
	for n > 0 {
		if p := m.pc; p != nil && m.atCode(p.bank, p.entry) {
			m.fillPenCal()
		}
		if h := m.shapeHook; h != nil && m.atCode(h.bank, h.pc) {
			m.shapeAt()
		}
		k := m.CPU.Step()
		n -= k
		m.soundTick(k)
		if len(m.adcCmd) > 0 && m.CPU.Cycles >= m.adcAt {
			c := m.adcCmd[0]
			m.adcCmd = m.adcCmd[1:]
			v := m.adc(c)
			if m.ADCTrace != nil {
				m.ADCTrace(c, v)
			}
			m.adcOut = append(m.adcOut, v)
			m.CPU.SFR[mcs51.TCON-0x80] |= 0x02
			m.adcAt = m.CPU.Cycles + adcCycles*uint64(m.clock())
		}
		if m.ackAt != 0 && m.CPU.Cycles >= m.ackAt {
			m.ackAt = 0
			m.Reg[0] |= 0x10
			m.CPU.SFR[mcs51.TCON-0x80] |= 0x08
		}
		m.t0acc += uint64(k) * T0PinHz
		for m.t0acc >= hz {
			m.t0acc -= hz
			m.CPU.Pulse(0, 1)
		}
		m.t1acc += uint64(k) * T1PinHz
		for m.t1acc >= hz {
			m.t1acc -= hz
			m.CPU.Pulse(1, 1)
		}
	}
}

// adcCycles is how long one digitiser conversion takes (a guess: 2 ms, so
// about 80 pen readings a second). Each reading costs the kernel two long
// divisions; quicker conversions starve the book engine and touches take
// over a second to answer.
var adcCycles uint64 = 2000

// adc returns a digitiser conversion.
func (m *Machine) adc(c byte) uint16 {
	if m.ADC != nil {
		return m.ADC(c)
	}
	const base = 0x0800
	switch c {
	case 0x01: // pen signal strength (a little above the baseline when lifted)
		if m.PenDown {
			return base + 0x3000
		}
		return base + 0x40
	case 0x11, 0x09: // reference for a ratio
		return base + 0x4000
	case 0x69:
		return base + uint16(penRatio(m.PenY)*0x4000/0x4000)
	case 0x19:
		return base + uint16(penRatio(m.PenX))
	}
	return base
}

// Pen calibration.
//
// The system library converts the digitiser's ratios to page coordinates
// (1/150 inch, about 900 x 1350 per page) by interpolating between eleven
// calibrated points per axis and page. A real base unit measures those points
// at the factory and keeps them in its EEPROM; Hopper's digitiser is ideal, so
// it supplies the points itself: just before the conversion runs it fills the
// tables with the ratios its own pen model gives at those points.
type penCal struct {
	entry uint16 // address of the conversion routine in the upper window
	bank  uint16
	xTab  uint16 // XRAM: x breakpoints, 11 words per page side, 0x16 apart
	yTab  uint16
	xOut  uint32 // cartridge offsets of the routine's output tables (x, y)
	yOut  uint32
}

// findPenCal looks for the conversion routine of "Prebuilt TnT" system
// libraries by its opening bytes.
func findPenCal(cart []byte) *penCal {
	// MOV n,R6 / MOV n+1,R7 / MOV n+2,R4 / MOV n+3,R5 / MOV n+4,R3 /
	// [MOV n+5,R2 / MOV n+6,R1 /] MOV DPTR,#F0Dx: n is 60h or 64h in the
	// "Prebuilt TnT" libraries, 25h in the 2001 kernel (Monsters, Inc.),
	// which also keeps a generic pointer in R1-R3
	match := func(f []byte) int {
		n := f[1]
		if !(f[0] == 0x8E && f[2] == 0x8F && f[3] == n+1 && f[4] == 0x8C && f[5] == n+2 &&
			f[6] == 0x8D && f[7] == n+3 && f[8] == 0x8B && f[9] == n+4) {
			return 0
		}
		k := 10
		if f[k] == 0x8A && f[k+1] == n+5 && f[k+2] == 0x89 && f[k+3] == n+6 {
			k += 4
		}
		if f[k] == 0x90 && f[k+1] == 0xF0 && f[k+2]&0xF0 == 0xD0 {
			return k
		}
		return 0
	}
	// hiAfter finds the high byte that follows a table's low byte: ADDC
	// A,#hi (34 hi) or MOV A,#hi (74 hi) within the next few bytes
	hiAfter := func(f []byte, j int) (byte, bool) {
		for k := j; k < j+8 && k+1 < len(f); k++ {
			if f[k] == 0x34 || f[k] == 0x74 {
				return f[k+1], true
			}
		}
		return 0, false
	}
	for i := 0; i+0x120 < len(cart); i++ {
		if cart[i] != 0x8E || match(cart[i:]) == 0 {
			continue
		}
		f := cart[i:]
		p := &penCal{entry: uint16(0x8000 + i%0x8000), bank: uint16(CartBank + i/0x8000)}
		p.xTab = 0xF5C0
		p.yTab = 0xF0AD
		// the breakpoint tables: MOV B,#16h / MUL AB / ADD A,#lo / ... #hi,
		// x first, then y
		var tabs []uint16
		var outs []uint32
		for j := 0; j < 0x110 && (len(tabs) < 2 || len(outs) < 2); j++ {
			if f[j] != 0x75 || f[j+1] != 0xF0 || f[j+3] != 0xA4 || f[j+4] != 0x24 {
				continue
			}
			hi, ok := hiAfter(f, j+6)
			if !ok {
				continue
			}
			a := uint16(hi)<<8 | uint16(f[j+5])
			switch f[j+2] {
			case 0x16:
				if len(tabs) < 2 {
					tabs = append(tabs, a)
				}
			case 0x22: // the routine's output tables, in its own bank
				if len(outs) < 2 {
					outs = append(outs, uint32(p.bank-CartBank)*0x8000+uint32(a-0x8000))
				}
			}
		}
		if len(tabs) == 2 {
			p.xTab, p.yTab = tabs[0], tabs[1]
		}
		if len(outs) != 2 {
			return nil
		}
		p.xOut, p.yOut = outs[0], outs[1]
		return p
	}
	return nil
}

// Pen geometry: the digitiser's ratio for a position, as Hopper models it.
// PenX runs 0..1 across the open book (left page then right page), PenY 0..1
// down the page.
func penRatio(f float64) int { return 1000 + int(12000*f) }

// leftX0 is the left page's first coordinate (the routine clamps it to 38..937).
const leftX0 = 38

// PenGeom places the book's coordinates (1/150 inch, per page) on the picture
// of the open book: a point x,y on the left page sits at fraction
// (AX*x + LeftX, AY*y + Y) of the picture, on the right page at
// (AX*x + RightX, AY*y + Y). The two pages' coordinates overlap in the
// middle; the library picks the side from the calibration tables.
type PenGeom struct {
	AX, LeftX, RightX, AY, Y float64
	// RightDY moves the right page up or down (a fraction of the picture's
	// height): scans whose two pages sit at different heights.
	RightDY float64
}

// PageY is where page y (1/150 inch) falls on the picture, 0..1 from the top.
func (g PenGeom) PageY(right bool, y float64) float64 {
	if right {
		return g.AY*y + g.Y + g.RightDY
	}
	return g.AY*y + g.Y
}

// DefaultGeom fits a flat scan of a whole spread, outer margins included
// (fitted to the Finding Nemo touch areas against such scans).
var DefaultGeom = PenGeom{AX: 0.000598, LeftX: -0.01333, RightX: 0.4572, AY: 0.000760, Y: -0.00783}

func (m *Machine) fillPenCal() {
	p := m.pc
	w := func(a uint16, v int) { m.XRAM[a], m.XRAM[a+1] = byte(v>>8), byte(v) }
	out := func(off uint32, i int) float64 {
		return float64(int16(uint16(m.Cart[off+uint32(2*i)])<<8|uint16(m.Cart[off+uint32(2*i)+1]))) / 8
	}
	for side := 0; side < 2; side++ {
		for k := 0; k < 11; k++ {
			x := out(p.xOut+uint32(0x22*side), k)
			g := m.Geom
			fx := g.AX*x + g.LeftX
			if side == 1 {
				fx = g.AX*x + g.RightX
			}
			w(p.xTab+uint16(0x16*side+2*k), penRatio(fx))
			y := out(p.yOut+uint32(0x22*side), k)
			w(p.yTab+uint16(0x16*side+2*k), penRatio(g.PageY(side == 1, y)))
		}
	}
}

// serialLine follows the kernel's log for spread changes: a GO touch logs
// "[SpreadX]", then "hSpread:5:Spread_1011" or "hSpread:2:Page02_03".
func (m *Machine) serialLine(v byte) {
	if v != '\n' {
		if len(m.line) < 200 {
			m.line = append(m.line, v)
		}
		return
	}
	l := strings.TrimSpace(string(m.line))
	m.line = m.line[:0]
	m.sinceX++
	// later kernels log "New view init" instead of "[SpreadX]"
	if l == "[SpreadX]" || l == "New view init" {
		m.sinceX = 0
		return
	}
	// a GO touch names the view it turns to: "DT:v_ X 3 Z 5(0: 47, 97)
	// GlobalPP: S:32769 V:3" (the 1999 kernel says no more than this; later
	// ones name the spread better below)
	if i := strings.Index(l, "GlobalPP: S:"); i >= 0 {
		if j := strings.Index(l[i:], " V:"); j >= 0 {
			v := l[i+j+3:]
			if k := strings.IndexByte(v, ' '); k > 0 {
				v = v[:k]
			}
			if allDigits(v) {
				m.Spread = "v" + v
				m.SpreadSeq++
			}
		}
		return
	}
	// the 2001 kernel names the view it turns to: "CurView:15 PrevView:14
	// Touch(899,8255)" ("CurView:0 PrevView:65535 PowerOn" at power on)
	if strings.HasPrefix(l, "CurView:") && m.sinceX <= 30 && strings.Contains(l, "Touch(") {
		v := l[len("CurView:"):]
		if i := strings.IndexByte(v, ' '); i > 0 {
			v = v[:i]
		}
		m.Spread = "v" + v
		m.SpreadSeq++
		m.sinceX = 1 << 20
		return
	}
	// the 2000 kernel names the spread by its pages: "P0203TT1:4:3 Touch(44,425)"
	if len(l) > 5 && l[0] == 'P' && m.sinceX <= 30 && strings.Contains(l, "Touch(") && allDigits(l[1:5]) {
		m.Spread = l[1:5]
		m.SpreadSeq++
		m.sinceX = 1 << 20
		return
	}
	if strings.HasPrefix(l, "hSpread:") && m.sinceX <= 30 {
		// "hSpread:5:Spread_1011" (Finding Nemo) or "hSpread:2:Page02_03"
		// (Scooby-Doo): the page numbers, run together
		name := l[len("hSpread:"):]
		if i := strings.IndexByte(name, ':'); i >= 0 {
			name = name[i+1:]
		}
		var digits []byte
		for i := 0; i < len(name); i++ {
			if name[i] >= '0' && name[i] <= '9' {
				digits = append(digits, name[i])
			}
		}
		if len(digits) == 0 {
			return
		}
		m.Spread = string(digits)
		m.SpreadSeq++
		m.sinceX = 1 << 20
	}
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// kernelClock picks the CPU speed for the cartridge's kernel: six times
// for the 1999 kernels (their banner's build date ends in /99).
func kernelClock(cart []byte) int {
	if len(cart) < 0x10400 {
		return 1
	}
	b := cart[0x10000:0x10400]
	if !bytes.Contains(b, []byte("Have you copied our ROM?")) {
		return 1
	}
	for i := 0; i+8 <= len(b); i++ {
		if b[i+2] == '/' && b[i+5] == '/' && b[i+6] == '9' && b[i+7] == '9' && isDig(b[i]) && isDig(b[i+1]) && isDig(b[i+3]) && isDig(b[i+4]) {
			return 6
		}
	}
	return 1
}

func isDig(c byte) bool { return c >= '0' && c <= '9' }

// switchCols answers a read of FC48 or FC49 on the LittleTouch LeapPad: the
// columns with a pressed switch in the rows being strobed (FC33 bits 0-4),
// active low. Columns 0-5 are FC49 bits 0-5, 6 is FC48 bit 4, 7-8 are FC49
// bits 6-7 and 9-11 FC48 bits 0, 1 and 3 (the kernel's column table).
func (m *Machine) switchCols(r byte) byte {
	var cols uint16
	for row := 0; row < 5; row++ {
		if m.Reg[0x33]&(1<<row) != 0 {
			cols |= m.Switches[row]
		}
	}
	var lo, hi byte // FC49, FC48
	for c := 0; c < 12; c++ {
		if cols&(1<<c) == 0 {
			continue
		}
		switch {
		case c <= 5:
			lo |= 1 << c
		case c == 6:
			hi |= 0x10
		case c <= 8:
			lo |= 1 << (c - 1)
		default:
			hi |= [3]byte{0x01, 0x02, 0x08}[c-9]
		}
	}
	if r == 0x49 {
		return ^lo
	}
	return ^hi
}
