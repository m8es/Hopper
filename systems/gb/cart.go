package gb

import (
	"errors"
	"fmt"
	"strings"
)

// Cart is a cartridge: its ROM and what its header says of the rest.
type Cart struct {
	ROM     []byte
	Title   string
	Color   bool // made for the Game Boy Color, or knows of it
	Only    bool // plays on the Game Boy Color alone
	Kind    byte // the header's cartridge type
	RAMSize int
	Battery bool
	Clock   bool // MBC3 with a clock
	Rumble  bool
	board   board
	banks   int
}

type board int

const (
	boardNone board = iota
	boardMBC1
	boardMBC2
	boardMBC3
	boardMBC5
	boardMBC1M  // two or more games of 256 KB on an MBC1, whose upper bits are wired lower
	boardCamera // the Game Boy Camera
)

// logo is the start of the picture every cartridge carries in its header;
// the console refuses one without it.
var logo = [...]byte{0xCE, 0xED, 0x66, 0x66, 0xCC, 0x0D, 0x00, 0x0B}

// ParseROM reads a cartridge image (.gb or .gbc).
func ParseROM(b []byte) (*Cart, error) {
	if len(b) < 0x8000 || string(b[0x104:0x104+len(logo)]) != string(logo[:]) {
		return nil, errors.New("not a Game Boy cartridge image")
	}
	c := &Cart{Kind: b[0x147], Color: b[0x143]&0x80 != 0, Only: b[0x143]&0xC0 == 0xC0}
	t := b[0x134:0x144]
	if c.Color {
		t = t[:15]
	}
	c.Title = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7E {
			return -1
		}
		return r
	}, string(t)))
	switch b[0x149] {
	case 1:
		c.RAMSize = 0x800
	case 2:
		c.RAMSize = 0x2000
	case 3:
		c.RAMSize = 0x8000
	case 4:
		c.RAMSize = 0x20000
	case 5:
		c.RAMSize = 0x10000
	}
	switch c.Kind {
	case 0x00, 0x08, 0x09:
		c.board = boardNone
	case 0x01, 0x02, 0x03:
		c.board = boardMBC1
		if len(b) == 0x100000 && string(b[0x40104:0x40104+len(logo)]) == string(logo[:]) {
			c.board = boardMBC1M
		}
	case 0x05, 0x06:
		c.board, c.RAMSize = boardMBC2, 0x200
	case 0x0F, 0x10, 0x11, 0x12, 0x13:
		c.board = boardMBC3
		c.Clock = c.Kind <= 0x10
	case 0x19, 0x1A, 0x1B, 0x1C, 0x1D, 0x1E:
		c.board = boardMBC5
		c.Rumble = c.Kind >= 0x1C
	case 0xFC:
		c.board, c.RAMSize = boardCamera, 0x20000
	default:
		return nil, fmt.Errorf("this cartridge has a board of type %02X, which Hopper does not have yet", c.Kind)
	}
	switch c.Kind {
	case 0x03, 0x06, 0x09, 0x0F, 0x10, 0x13, 0x1B, 0x1E, 0xFC:
		c.Battery = true
	}
	// the banks wrap at a power of two; an image cut short is filled up
	n := 0x8000
	for n < len(b) {
		n *= 2
	}
	c.ROM = make([]byte, n)
	for i := copy(c.ROM, b); i < n; i++ {
		c.ROM[i] = 0xFF
	}
	c.banks = n / 0x4000
	return c, nil
}

// remap works out which parts of the cartridge the processor sees.
func (m *Machine) remap() {
	c := m.Cart
	lo, hi := 0, int(m.ROMBank)
	switch c.board {
	case boardNone:
		hi = 1
	case boardMBC1:
		hi = int(m.ROMBank & 0x1F)
		if hi == 0 {
			hi = 1
		}
		hi |= int(m.RAMBank&3) << 5
		if m.BankMode {
			lo = int(m.RAMBank&3) << 5
		}
	case boardMBC1M:
		hi = int(m.ROMBank & 0x1F)
		if hi == 0 {
			hi = 1
		}
		hi = hi&0xF | int(m.RAMBank&3)<<4
		if m.BankMode {
			lo = int(m.RAMBank&3) << 4
		}
	}
	m.lo = lo % c.banks * 0x4000
	m.hi = hi % c.banks * 0x4000
}

// mapperWrite is a write to the cartridge's ROM area: its board's registers.
func (m *Machine) mapperWrite(a uint16, v byte) {
	switch m.Cart.board {
	case boardMBC1, boardMBC1M:
		switch a >> 13 {
		case 0:
			m.RAMOn = v&0xF == 0xA
		case 1:
			m.ROMBank = uint16(v & 0x1F)
		case 2:
			m.RAMBank = v & 3
		case 3:
			m.BankMode = v&1 != 0
		}
	case boardMBC2:
		if a >= 0x4000 {
			return
		}
		if a&0x100 == 0 {
			m.RAMOn = v&0xF == 0xA
		} else if m.ROMBank = uint16(v & 0xF); m.ROMBank == 0 {
			m.ROMBank = 1
		}
	case boardMBC3:
		switch a >> 13 {
		case 0:
			m.RAMOn = v&0xF == 0xA
		case 1:
			if m.ROMBank = uint16(v & 0x7F); m.ROMBank == 0 {
				m.ROMBank = 1
			}
		case 2:
			m.RAMBank = v
		case 3:
			if v == 1 && m.RTCLatch == 0 {
				m.rtcSync()
				m.RTCSeen = m.RTC
			}
			m.RTCLatch = v
		}
	case boardMBC5:
		switch {
		case a < 0x2000:
			m.RAMOn = v&0xF == 0xA
		case a < 0x3000:
			m.ROMBank = m.ROMBank&0x100 | uint16(v)
		case a < 0x4000:
			m.ROMBank = m.ROMBank&0xFF | uint16(v&1)<<8
		case a < 0x6000:
			if m.Cart.Rumble {
				m.Rumbling = v&8 != 0
				v &= 7
			}
			m.RAMBank = v & 0xF
		}
	case boardCamera:
		switch a >> 13 {
		case 0:
			m.RAMOn = v&0xF == 0xA
		case 1:
			m.ROMBank = uint16(v & 0x3F)
		case 2:
			m.RAMBank = v & 0x1F
		}
	}
	m.remap()
}

func (m *Machine) ramAt(a uint16) int {
	b := 0
	if b1 := m.Cart.board == boardMBC1 || m.Cart.board == boardMBC1M; !b1 || m.BankMode {
		b = int(m.RAMBank)
	}
	return (b<<13 | int(a&0x1FFF)) % len(m.RAM)
}

func (m *Machine) cartRead(a uint16) byte {
	if m.Cart.board == boardCamera {
		return m.camRead(a)
	}
	if !m.RAMOn {
		return 0xFF
	}
	if m.Cart.board == boardMBC3 && m.RAMBank >= 8 {
		if m.Cart.Clock && m.RAMBank <= 0xC {
			return m.RTCSeen[m.RAMBank-8]
		}
		return 0xFF
	}
	if len(m.RAM) == 0 {
		return 0xFF
	}
	v := m.RAM[m.ramAt(a)]
	if m.Cart.board == boardMBC2 {
		v |= 0xF0
	}
	return v
}

func (m *Machine) cartWrite(a uint16, v byte) {
	if m.Cart.board == boardCamera && m.RAMBank&0x10 != 0 {
		m.camWrite(a, v)
		return
	}
	if !m.RAMOn {
		return
	}
	if m.Cart.board == boardMBC3 && m.RAMBank >= 8 {
		if m.Cart.Clock && m.RAMBank <= 0xC {
			m.rtcSync()
			m.RTC[m.RAMBank-8] = v
			m.RAMDirty = true
		}
		return
	}
	if len(m.RAM) == 0 {
		return
	}
	if i := m.ramAt(a); m.RAM[i] != v {
		m.RAM[i] = v
		m.RAMDirty = true
	}
}

// The MBC3's clock: seconds, minutes, hours, days (9 bits; bit 6 of the
// last register stops it, bit 7 is set when the days ran over).

// rtcSync brings the clock up to the present.
func (m *Machine) rtcSync() {
	if n := (m.Clock - m.RTCAt) / ClockHz; n > 0 {
		m.RTCAt += n * ClockHz
		m.AddTime(n)
	}
}

// TimeNow is the cartridge's clock as it stands.
func (m *Machine) TimeNow() [5]byte {
	m.rtcSync()
	return m.RTC
}

// AddTime puts the cartridge's clock on by so many seconds.
func (m *Machine) AddTime(secs uint64) {
	r := &m.RTC
	if r[4]&0x40 != 0 {
		return
	}
	t := uint64(r[0]) + uint64(r[1])*60 + uint64(r[2])*3600 + (uint64(r[3])|uint64(r[4]&1)<<8)*86400 + secs
	d := t / 86400
	r[0], r[1], r[2], r[3] = byte(t%60), byte(t/60%60), byte(t/3600%24), byte(d)
	r[4] = r[4]&0xC0 | byte(d>>8&1)
	if d > 511 {
		r[4] |= 0x80
	}
}
