package spg2xx

// The Telestory (JAKKS Pacific / Toymax, 2006): a book reader on the
// SPG24x. As MAME's spg2xx_telestory (BSD) has it: the cartridge fills the
// address space, 128K words of RAM sit at 0x3e0000, the buttons are on
// port A. Its speech chip is the ClickStart's: commands and sound data
// through the serial unit, status back over port C bits 11 (data) and 12
// (clock), with bit 10 the chip's clock, which the books trim (0x78nn).
// The books' driver differs from the ClickStart's in two ways (see voice.go):
// commands come in two forms, and it waits for status 0x04 before
// streaming a new sound.

// BoardTelestory is the Telestory.
const BoardTelestory = BoardVSmileBaby + 1

const teleRAMBase = 0x3e0000

// The Telestory's buttons on port A (pressed = 1, as the JAKKS boards).
const (
	TeleMenu   = 0x0020
	TeleRead   = 0x0040
	TeleRed    = 0x0100
	TeleBlue   = 0x0200
	TeleYellow = 0x0400
	TeleGreen  = 0x0800
	TeleNext   = 0x1000
	TelePrev   = 0x8000
)

// NewTelestory makes a Telestory around a book cartridge.
func NewTelestory(cart []uint16) *Machine {
	m := &Machine{BIOS: cart, seen: map[uint32]bool{}}
	m.Board = BoardTelestory
	m.initCore()
	m.PortIn = [3]uint16{}
	m.ExtRAM = make([]uint16, 0x400000-teleRAMBase)
	return m
}

// IsTelestory reports whether this is a Telestory.
func (m *Machine) IsTelestory() bool { return m.Board == BoardTelestory }

func (m *Machine) teleRead(addr uint32) uint16 {
	if addr >= teleRAMBase {
		return m.ExtRAM[addr-teleRAMBase]
	}
	n := len(m.BIOS)
	if n&(n-1) == 0 { // a power of two, as the books are: no division
		return m.BIOS[int(addr)&(n-1)]
	}
	return m.BIOS[int(addr)%n]
}
