package gba

import (
	"bytes"
	"errors"
)

// How a cartridge keeps its saves.
const (
	SaveNone = iota
	SaveSRAM
	SaveFlash64
	SaveFlash128
	SaveEEPROM
	SaveAny // not known until the game uses it
)

// saveSizes are how much each holds; for SaveAny, the most it may turn out
// to be.
var saveSizes = [...]int{SaveNone: 0, SaveSRAM: 0x8000, SaveFlash64: 0x10000, SaveFlash128: 0x20000, SaveEEPROM: 0x2000, SaveAny: 0x20000}

// What else a cartridge may have.
const (
	HasClock  = 1 << iota
	HasGyro   // a sensor for turning it (WarioWare: Twisted!)
	HasTilt   // and for leaning it (Yoshi Topsy-Turvy)
	HasLight  // and for sunlight (Boktai)
	HasRumble //
)

// Cart is a cartridge image and what is in the cartridge.
type Cart struct {
	ROM    []byte
	Title  string
	Code   string
	Kind   byte // Save*
	Extras int  // Has*
	mirror bool
}

const (
	HeaderSize = 0xC0
	MostROM    = 32 << 20 // no cartridge is bigger
)

// HeaderOK reports whether an image's first bytes are a cartridge's: each
// has 96 at B2 and begins with a jump.
func HeaderOK(b []byte) bool {
	return len(b) >= HeaderSize && b[0xB2] == 0x96 && b[3]&0xFE == 0xEA
}

// ParseROM reads a cartridge image (.gba).
func ParseROM(b []byte) (*Cart, error) {
	if len(b) < 0xC0 {
		return nil, errors.New("the file is too small for a Game Boy Advance cartridge")
	}
	if len(b) > MostROM {
		return nil, errors.New("the file is too big for a Game Boy Advance cartridge")
	}
	if !HeaderOK(b) {
		return nil, errors.New("this isn't a Game Boy Advance cartridge image")
	}
	name := func(b []byte) string { return string(bytes.TrimRight(b, "\x00 ")) }
	c := &Cart{Title: name(b[0xA0:0xAC]), Code: name(b[0xAC:0xB0])}
	size := len(b)
	c.ROM = make([]byte, (size+3)&^3)
	copy(c.ROM, b)
	c.save()
	return c, nil
}

// save works out what the cartridge has: Nintendo's own code for the kind of
// memory carries its name. A game with no name in it may still have
// something, and shows it when it uses it. One with several has the EEPROM,
// or nothing, and looks for the others to catch copiers.
func (c *Cart) save() {
	c.Kind = SaveAny
	found := 0
	for _, s := range []struct {
		name string
		kind byte
	}{
		{"EEPROM_V", SaveEEPROM},
		{"FLASH1M_V", SaveFlash128},
		{"FLASH512_V", SaveFlash64},
		{"FLASH_V", SaveFlash64},
		{"SRAM_V", SaveSRAM},
		{"SRAM_F_V", SaveSRAM},
	} {
		if findWord(c.ROM, s.name) {
			c.Kind = s.kind
			found++
		}
	}
	if found > 1 {
		c.Kind = SaveNone
		if findWord(c.ROM, "EEPROM_V") {
			c.Kind = SaveEEPROM
		}
	}
	if c.Code == "" {
		return
	}
	switch c.Code[0] {
	case 'F': // the NES games name other memory to catch copiers
		c.Kind, c.mirror = SaveEEPROM, true
	case 'K':
		c.Extras |= HasTilt
	case 'R':
		c.Extras |= HasGyro | HasRumble
	case 'U':
		c.Extras |= HasLight
	case 'V':
		c.Extras |= HasRumble
	}
	if findWord(c.ROM, "SIIRTC_V") {
		c.Extras |= HasClock
	}
}

// findWord looks for a text at a multiple of 4.
func findWord(b []byte, s string) bool {
	for at := 0; ; {
		i := bytes.Index(b[at:], []byte(s))
		if i < 0 {
			return false
		}
		if at += i; at&3 == 0 {
			return true
		}
		at++
	}
}

func (m *Machine) romHalf(a uint32) uint32 {
	if n := a & 0x1FFFFFE; int(n) < len(m.Cart.ROM) {
		if n >= 0xC4 && n < 0xCA && m.Pak.PortRead {
			return uint32(m.gpioRead(n))
		}
		return uint32(le.Uint16(m.Cart.ROM[n:]))
	}
	return m.pastEnd(a) & 0xFFFF
}

func (m *Machine) romWord(a uint32) uint32 {
	if n := a & 0x1FFFFFC; int(n) < len(m.Cart.ROM) {
		if n >= 0xC4 && n < 0xCA && m.Pak.PortRead {
			return m.romHalf(a) | m.romHalf(a+2)<<16
		}
		return le.Uint32(m.Cart.ROM[n:])
	}
	return m.pastEnd(a) | m.pastEnd(a+2)<<16
}

// pastEnd is what is read beyond the cartridge's memory: the address, still
// on the lines, or for some the memory again.
func (m *Machine) pastEnd(a uint32) uint32 {
	if m.Cart.mirror {
		n := int(a&0x1FFFFFE) % len(m.Cart.ROM)
		return uint32(le.Uint16(m.Cart.ROM[n:]))
	}
	return a >> 1 & 0xFFFF
}

// Pak is the state of the cartridge's own chips.
type Pak struct {
	Kind byte // Save*

	// flash
	Cmd   byte
	Step  byte
	Bank  byte
	Ident bool
	Erase bool
	Busy  uint64 // until when it is at work

	// EEPROM: bits go in and out one at a time
	EEBits  byte // of its addresses: 6 or 14, 0 not known yet
	EEIn    uint64
	EECount int32
	EEData  uint64
	EEOut   int32 // bits still to read
	EEAt    uint32
	EEReady uint64

	Port     byte // the pins as the game sets them
	PortDir  byte
	PortRead bool
	RTC      RTC
	Gyro     uint16
	Lux      byte
	TiltStep byte
	TiltGotX uint16
	TiltGotY uint16
	Rumbling bool
}

// How long the chips take.
const (
	flashWrite  = 650
	flashErase  = 30000
	eepromWrite = 115000
)

func (p *Pak) reset(kind byte) {
	*p = Pak{Kind: kind}
	p.RTC.Ctl = 0x40
}

// --- battery memory and flash ---

func (m *Machine) pakRead(a uint32) byte {
	m.stirs++
	a &= 0xFFFFFF
	c := m.Cart
	if c.Extras&HasTilt != 0 && a>>8 >= 0x82 && a>>8 <= 0x85 {
		return m.tiltRead(a)
	}
	switch m.Pak.Kind {
	case SaveSRAM:
		return m.Save[a&0x7FFF]
	case SaveFlash64, SaveFlash128:
		a &= 0xFFFF
		if m.Pak.Ident && a < 2 {
			if m.Pak.Kind == SaveFlash128 {
				return [2]byte{0x62, 0x13}[a] // Sanyo
			}
			return [2]byte{0x32, 0x1B}[a] // Panasonic
		}
		v := m.Save[uint32(m.Pak.Bank)<<16|a]
		if m.Clock < m.Pak.Busy { // the top bit is wrong until it is done; bit 5 would be a failure
			v = ^v & 0x80
		}
		return v
	}
	return 0xFF
}

func (m *Machine) pakWrite(a uint32, v byte) {
	a &= 0xFFFFFF
	c, p := m.Cart, &m.Pak
	if c.Extras&HasTilt != 0 && (a == 0x8000 || a == 0x8100) {
		m.tiltWrite(a, v)
		return
	}
	if p.Kind == SaveAny {
		p.Kind = SaveSRAM
		if a&0xFFFF == 0x5555 && v == 0xAA { // how a flash chip is spoken to
			p.Kind = SaveFlash64
		}
	}
	switch p.Kind {
	case SaveSRAM:
		m.SaveUsed = true
		m.Save[a&0x7FFF] = v
		return
	case SaveFlash64, SaveFlash128:
	default:
		return
	}
	a &= 0xFFFF
	switch p.Cmd {
	case 0xA0:
		m.SaveUsed = true
		m.Save[uint32(p.Bank)<<16|a] &= v
		p.Busy = m.Clock + flashWrite
		p.Cmd = 0
		return
	case 0xB0:
		if a == 0 && p.Kind == SaveFlash128 {
			p.Bank = v & 1
		}
		p.Cmd = 0
		return
	}
	switch {
	case p.Step == 0 && a == 0x5555 && v == 0xAA:
		p.Step = 1
	case p.Step == 1 && a == 0x2AAA && v == 0x55:
		p.Step = 2
	case p.Step == 2:
		p.Step = 0
		if v == 0x30 && p.Erase {
			m.SaveUsed = true
			at := uint32(p.Bank)<<16 | a&0xF000
			for i := range m.Save[at : at+0x1000] {
				m.Save[at+uint32(i)] = 0xFF
			}
			p.Erase = false
			p.Busy = m.Clock + flashErase
			return
		}
		if a != 0x5555 {
			return
		}
		if v == 0x10 && p.Erase {
			m.SaveUsed = true
			for i := range m.Save[:saveSizes[p.Kind]] {
				m.Save[i] = 0xFF
			}
			p.Busy = m.Clock + flashErase
		}
		p.Erase = false
		switch v {
		case 0x80:
			p.Erase = true
		case 0x90:
			p.Ident = true
		case 0xF0:
			p.Ident = false
		case 0xA0, 0xB0:
			p.Cmd = v
		}
	case v == 0xF0:
		p.Ident, p.Step, p.Erase = false, 0, false
	default:
		p.Step = 0
	}
}

// --- EEPROM ---

// eepromAt reports whether an address in the last region is the EEPROM's: all
// of it, or for the biggest cartridges its end.
func (m *Machine) eepromAt(a uint32) bool {
	return m.Pak.Kind == SaveEEPROM && (len(m.Cart.ROM) <= 16<<20 || a&0x1FFFFFF >= 0x1FFFF00)
}

// eepromBegin is the start of a DMA of n halfwords: what was sent before is
// no part of this, and how much the game sends tells the size of the chip.
func (m *Machine) eepromBegin(n, src, dst uint32) {
	if dst>>24 != 13 {
		return
	}
	if m.Pak.Kind == SaveAny {
		m.Pak.Kind = SaveEEPROM
	}
	if !m.eepromAt(dst) {
		return
	}
	m.Pak.EECount, m.Pak.EEIn = 0, 0
	if m.Pak.EEBits != 0 {
		return
	}
	switch n {
	case 9, 73:
		m.Pak.EEBits = 6
	case 17, 81:
		m.Pak.EEBits = 14
	}
}

func (m *Machine) eepromSend(v uint16) {
	p := &m.Pak
	p.EEIn = p.EEIn<<1 | uint64(v&1)
	p.EECount++
	if p.EECount == 1 && v&1 == 0 { // nothing begins with a 0
		p.EECount = 0
		return
	}
	bits := int32(p.EEBits)
	if bits == 0 {
		bits = 14
	}
	head := 2 + bits
	if p.EECount == head {
		p.EEAt = uint32(p.EEIn&(1<<bits-1)) & 0x3FF
		if bits == 6 {
			p.EEAt &= 0x3F
		}
		p.EEData = p.EEIn >> bits & 3
		p.EEIn = 0
		return
	}
	if p.EECount <= head {
		return
	}
	at := p.EEAt * 8
	if p.EEData == 3 { // read: this was the closing bit
		p.EEData = 0
		for i := uint32(0); i < 8; i++ {
			p.EEData = p.EEData<<8 | uint64(m.Save[at+i])
		}
		p.EEOut = 68
		p.EECount = 0
		return
	}
	if p.EECount == head+64 {
		m.SaveUsed = true
		for i := uint32(0); i < 8; i++ {
			m.Save[at+i] = byte(p.EEIn >> (56 - 8*i))
		}
		p.EEReady = m.Clock + eepromWrite
		p.EEOut = 0
	}
	if p.EECount == head+65 {
		p.EECount = 0
	}
}

func (m *Machine) eepromGet() uint16 {
	m.stirs++
	p := &m.Pak
	if p.EEOut > 0 {
		p.EEOut--
		if p.EEOut >= 64 {
			return 0
		}
		return uint16(p.EEData >> p.EEOut & 1)
	}
	if m.Clock < p.EEReady {
		return 0
	}
	return 1
}
