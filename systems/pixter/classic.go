package pixter

import "leapemu/core/m6502"

// The original Pixter (Classic, Plus, 2.0): a Sunplus/Generalplus
// GPLB3x-family SoC with a 6502 core, an 80x80 monochrome LCD fed from
// its own RAM, and cartridges on the external bus.
//
// Memory, as described in Dmitry Grinberg's write-up and the GPLB3x
// programming guide:
//
//	0x0000-0x003f  I/O registers (0x00 bank select, 0x04 clock, 0x05 LCD)
//	0x0040-...     RAM (2 KB on the Classic, 4 KB on Plus and 2.0)
//	0x2000-0x3fff  the cartridge's first chip select ("code 1" of a dump)
//	0x4000-0x7fff  window A: the upper 16 KB of the selected 32 KB bank
//	0x8000-0xbfff  window B: the lower 16 KB of that bank
//	0xc000-0xffff  internal ROM (the upper half of its bank 0)
//
// Bank select: bits 4:0 the bank, bits 7:5 the device (0 internal ROM,
// 4 the console's 128 KB flash on the Plus, 6 the cartridge).

// ClassicScreen is the LCD size.
const ClassicScreen = 80

// Classic is an original Pixter.
type Classic struct {
	CPU   *m6502.CPU
	rom   []byte // internal ROM
	cart  []byte
	cart1 []byte // the 0x2000-0x3fff window
	ram   [0x2000]byte
	ramSz int
	io    [0x40]byte
	irqF  byte   // interrupt flags (bit 5 TM1, 4 TM0, 3 TBH, 2 TBL, 0 external)
	osc   uint64 // oscillator ticks run (6 MHz)
	tbl   uint64 // oscillator tick of the next TBL interrupt
	tbh   uint64

	pen    touch
	cartIn bool
	snd    clSound
	ee     i2cEEPROM
	fl     clFlash

	Unknown func(write bool, a uint16, v byte)
	Insns   uint64
}

// NewClassic builds a Pixter from its internal ROM and a cartridge dump
// (nil: none); ramSize is 2048 for the Classic, 4096 for Plus and 2.0.
func NewClassic(rom []byte, cart *Dump, ramSize int) *Classic {
	m := &Classic{rom: rom, ramSz: ramSize}
	if cart != nil {
		m.cart, m.cart1 = cart.Code, cart.Code1
		m.cartIn = true
	}
	m.CPU = m6502.New(m)
	m.Reset()
	return m
}

// Reset is power-on.
func (m *Classic) Reset() {
	m.io = [0x40]byte{}
	m.io[0] = 0x02
	m.io[4] = 0x02
	tunes, ct := m.snd.melody.tunes, m.snd.cartMel.tunes
	m.snd = clSound{}
	m.snd.melody.tunes, m.snd.cartMel.tunes = tunes, ct
	m.snd.melody.msT = ClassicOsc / 1000
	m.snd.cartMel.msT = ClassicOsc / 1000
	m.irqF = 0
	m.CPU.Reset()
}

func (m *Classic) bankRead(a uint16) byte {
	sel := m.io[0]
	bank := int(sel & 0x1f)
	off := bank * 0x8000
	if a < 0x8000 {
		off += 0x4000 + int(a-0x4000)
	} else {
		off += int(a - 0x8000)
	}
	var src []byte
	switch sel >> 5 {
	case 0:
		src = m.rom
	case 4:
		return m.fl.read(off)
	case 6:
		src = m.cart
	default:
		return 0xff
	}
	if off < len(src) {
		return src[off]
	}
	return 0xff
}

// Read is the processor's bus.
func (m *Classic) Read(a uint16) byte {
	switch {
	case a < 0x40:
		return m.ioRead(a)
	case a < 0x2000:
		return m.ram[int(a)%m.ramSz]
	case a < 0x4000:
		o := int(a - 0x2000)
		if o < len(m.cart1) {
			return m.cart1[o]
		}
		return 0xff
	case a < 0xc000:
		return m.bankRead(a)
	default:
		o := 0x4000 + int(a-0xc000)
		if o < len(m.rom) {
			return m.rom[o]
		}
		return 0xff
	}
}

// Write is the processor's bus.
func (m *Classic) Write(a uint16, v byte) {
	switch {
	case a < 0x40:
		m.ioWrite(a, v)
	case a < 0x2000:
		m.ram[int(a)%m.ramSz] = v
	case a >= 0x4000 && a < 0xc000 && m.io[0]>>5 == 4:
		off := int(m.io[0]&0x1f) * 0x8000
		if a < 0x8000 {
			off += 0x4000 + int(a-0x4000)
		} else {
			off += int(a - 0x8000)
		}
		m.fl.write(a, off, v)
	default:
		if m.Unknown != nil {
			m.Unknown(true, a, v)
		}
	}
}

func (m *Classic) ioRead(a uint16) byte {
	v := m.io[a]
	switch a {
	case 0x01:
		v = m.irqF
	case 0x09:
		v = m.portD()
	case 0x10, 0x11, 0x14, 0x15:
		v = m.timerRead(a)
	}
	if m.Unknown != nil {
		m.Unknown(false, a, v)
	}
	return v
}

func (m *Classic) ioWrite(a uint16, v byte) {
	switch a {
	case 0x01: // enables; a 0 also clears that flag
		m.irqF &= v
	case 0x02:
		m.irqF &^= v
		v = 0
	case 0x10, 0x11, 0x14, 0x15:
		m.timerWrite(a, v)
	case 0x09:
		m.io[9] = v
		m.snd.melody.lines(m.osc, v&8 != 0, v&4 != 0)
		m.ee.lines(m.io[0x0b]&0x20 != 0, v&0x80 != 0)
	case 0x0b:
		m.ee.lines(v&0x20 != 0, m.io[9]&0x80 != 0)
	case 0x20:
		m.snd.cartMel.lines(m.osc, v&0x10 != 0, v&0x20 != 0)
	}
	m.io[a] = v
	if m.Unknown != nil {
		m.Unknown(true, a, v)
	}
}

// ClassicOsc is the RC oscillator's rate.
const ClassicOsc = 6000000

// cpuDiv is the oscillator ticks per processor cycle (register 0x04's
// top three bits: 0 /4, 1 /2, 2 /1, 5 /32, 6 /16).
func (m *Classic) cpuDiv() uint64 {
	switch m.io[4] >> 5 {
	case 0:
		return 4
	case 1:
		return 2
	case 2:
		return 1
	case 5:
		return 32
	case 6:
		return 16
	}
	return 2
}

// Run runs for about osc oscillator ticks.
func (m *Classic) Run(osc int) {
	end := m.osc + uint64(osc)
	for m.osc < end {
		div := m.cpuDiv()
		n := (end - m.osc + div - 1) / div
		if n > 64 {
			n = 64
		}
		ran := m.CPU.Run(int(n))
		m.osc += uint64(ran) * div
		m.soundRun(uint64(ran) * div)
		m.snd.melody.finish(m.osc)
		m.snd.cartMel.finish(m.osc)
		m.timeBase()
		m.CPU.IRQLine = m.irqF&m.io[1] != 0
	}
}

// timeBase raises the TBL (2-16 Hz) and TBH (128 Hz-1 kHz) interrupts.
func (m *Classic) timeBase() {
	sel := m.io[0x0c]
	tblHz := [4]uint64{2, 8, 4, 16}[sel>>2&3]
	tbhHz := [4]uint64{128, 512, 256, 1024}[sel&3]
	if m.osc >= m.tbl {
		m.irqF |= 0x04
		m.tbl = m.osc + ClassicOsc/tblHz
	}
	if m.osc >= m.tbh {
		m.irqF |= 0x08
		m.tbh = m.osc + ClassicOsc/tbhHz
	}
}

// FrameClassic renders the LCD as RGBA (80 x 80).
func (m *Classic) Frame(dst []byte) {
	// The register times 16 is the framebuffer's address, wrapping in RAM:
	// with 2 KB its top bit drops out (0xce is 0x4e0), with 4 KB it counts
	// (0xce is 0xce0).
	base := int(m.io[5]) * 16
	on := m.io[5] != 0
	for y := 0; y < ClassicScreen; y++ {
		for x := 0; x < ClassicScreen; x++ {
			o := (y*ClassicScreen + x) * 4
			px := false
			if on {
				b := m.ram[(base+y*10+x/8)%m.ramSz]
				px = b>>(7-uint(x&7))&1 != 0
			}
			c := byte(0xc8)
			if px {
				c = 0x28
			}
			dst[o], dst[o+1], dst[o+2], dst[o+3] = c, c+8, c-16, 255
		}
	}
}

// Port D, as the board wires it (found from the console ROM):
//
//	bit 0, 1  the touch comparators: 1 while port A's DAC is above the
//	          panel's voltage (the firmware's binary search; see panel)
//	bit 2, 3  out: the console melody chip's data and clock
//	bit 4     in: the console melody chip playing
//	bit 5     in: cartridge present
//	bit 6     in: the cartridge melody chip playing
//	bit 7     the EEPROM's data line (its clock is port C bit 5)
func (m *Classic) portD() byte {
	v := m.io[9] & 0x0c
	if m.io[9]&0x80 != 0 && m.ee.sda() { // the EEPROM's open-drain data line
		v |= 0x80
	}
	dac := m.io[8]
	if dac > m.panel(0) {
		v |= 1
	}
	if dac > m.panel(1) {
		v |= 2
	}
	if m.cartIn {
		v |= 0x20
	}
	if m.snd.melody.playing() {
		v |= 0x10
	}
	if m.snd.cartMel.playing() {
		v |= 0x40
	}
	return v
}

// panel is the voltage (0-255) comparator n sees, for how port C biases
// the panel. The console ROM uses port C = 0x10 with comparator 0 to
// sense the pen (5 or more: touched), 0x14 with comparator 0 for X and
// 0x09 with comparator 1 for Y; its default calibration takes X from
// 0x0f to 0x9e and Y from 0x09 (bottom, 6 rows below the screen) to 0x9e
// (top).
func (m *Classic) panel(n int) byte {
	if !m.pen.down {
		return 0
	}
	switch c := m.io[0x0b] & 0x1f; {
	case n == 0 && c == 0x10:
		return 0x80
	case n == 0 && c == 0x14:
		return byte(0x0f + m.pen.x*(0x9e-0x0f)/ClassicScreen)
	case n == 1 && c == 0x09:
		return byte(0x09 + (0x56-m.pen.y)*(0x9e-0x09)/0x56)
	}
	return 0
}

// ClassicTouchH is the touch panel's height in screen rows: it runs on
// 6 rows below the screen.
const ClassicTouchH = 0x56

// Touch reports the stylus at (x, y) of the 80x80 screen, or up.
func (m *Classic) Touch(x, y int, down bool) {
	x = min(max(x, 0), ClassicScreen-1)
	y = min(max(y, 0), ClassicTouchH-1)
	m.pen = touch{down, x, y}
}

// SetMelodies gives the console's and the cartridge's melody recordings.
func (m *Classic) SetMelodies(console, cart [][]byte) {
	m.snd.melody.tunes, m.snd.cartMel.tunes = console, cart
}

// EEPROM is the console's save EEPROM (calibration and settings).
func (m *Classic) EEPROM() []byte { return m.ee.Mem[:] }

// EEPROMDirty reports writes since the last call.
func (m *Classic) EEPROMDirty() bool {
	d := m.ee.Dirty
	m.ee.Dirty = false
	return d
}

// clFlash is the Pixter Plus's 128 KB flash (JEDEC commands at window
// addresses 0x5555 and 0xaaaa; 4 KB sectors).
type clFlash struct {
	Mem   []byte
	Dirty bool
	cmd   int
	erase bool
	prog  bool
}

const clFlashLen = 128 << 10

func (f *clFlash) read(off int) byte {
	if f.Mem == nil || off >= len(f.Mem) {
		return 0xff
	}
	return f.Mem[off]
}

func (f *clFlash) write(a uint16, off int, v byte) {
	if f.Mem == nil {
		f.Mem = make([]byte, clFlashLen)
		for i := range f.Mem {
			f.Mem[i] = 0xff
		}
	}
	off %= clFlashLen
	switch {
	case f.prog:
		f.prog = false
		f.Mem[off] &= v
		f.Dirty = true
	case f.cmd == 0 && a == 0x5555 && v == 0xaa:
		f.cmd = 1
	case f.cmd == 1 && a == 0xaaaa && v == 0x55:
		f.cmd = 2
	case f.cmd == 2 && a == 0x5555:
		f.cmd = 0
		switch v {
		case 0xa0:
			f.prog = true
		case 0x80:
			f.erase = true
		case 0x10: // whole chip
			if f.erase {
				for i := range f.Mem {
					f.Mem[i] = 0xff
				}
				f.Dirty = true
			}
			f.erase = false
		}
	case f.cmd == 2 && f.erase && v == 0x30:
		f.cmd, f.erase = 0, false
		s := off &^ 0xfff
		for i := s; i < s+0x1000; i++ {
			f.Mem[i] = 0xff
		}
		f.Dirty = true
	default:
		f.cmd = 0
		if v == 0xf0 {
			f.erase = false
		}
	}
}

// Flash is the Plus's flash (nil when it has none or it is untouched).
func (m *Classic) Flash() []byte { return m.fl.Mem }

// SetFlash loads the flash.
func (m *Classic) SetFlash(b []byte) {
	m.fl.Mem = make([]byte, clFlashLen)
	for i := range m.fl.Mem {
		m.fl.Mem[i] = 0xff
	}
	copy(m.fl.Mem, b)
	m.fl.Dirty = false
}

// FlashDirty reports writes to the Plus's flash since the last call.
func (m *Classic) FlashDirty() bool {
	d := m.fl.Dirty
	m.fl.Dirty = false
	return d
}
