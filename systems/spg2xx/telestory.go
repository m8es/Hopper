package spg2xx

import "hash/crc32"

// The Telestory (JAKKS Pacific / Toymax, 2006): a book reader on the
// SPG24x. As MAME's spg2xx_telestory (BSD) has it: the cartridge fills the
// address space, 128K words of RAM sit at 0x3e0000, the buttons are on
// port A and port C bits 10-11 must toggle (a serial link nobody has worked
// out yet). Its speech chip is the ClickStart's: commands and sound data
// through the serial unit, status back over port C bits 11 (data) and 12
// (clock), with bit 10 the chip's clock, which the books trim (0x78nn).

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
	m.Joy.teleNoise = teleNoiseBooks[cartCRC(cart)]
	return m
}

// The first books (2006) read the speech chip's lines on port C in a way
// the chip model below does not satisfy yet; they start when the lines
// just change at random, as MAME has them. The later ones tune the chip's
// clock and wait for its status, which the ClickStart's speech chip model
// answers.
var teleNoiseBooks = map[uint32]bool{
	0xa05653ab: true, // Winnie the Pooh
	0xc95f6cad: true, // Cinderella
	0xf8ea0ee9: true, // The Lion King (from the CRC in a damaged upload's zip header; a partial copy starts this way)
}

func cartCRC(w []uint16) uint32 {
	b := make([]byte, 2*len(w))
	for i, v := range w {
		b[2*i], b[2*i+1] = byte(v), byte(v>>8)
	}
	return crc32.ChecksumIEEE(b)
}

// IsTelestory reports whether this is a Telestory.
func (m *Machine) IsTelestory() bool { return m.Board == BoardTelestory }

func (m *Machine) teleRead(addr uint32) uint16 {
	if addr >= teleRAMBase {
		return m.ExtRAM[addr-teleRAMBase]
	}
	return m.BIOS[int(addr)%len(m.BIOS)]
}

// telePortC is what port C reads: bits 10 and 11 change all the time.
func (m *Machine) telePortC() uint16 {
	m.Joy.teleTick = m.Joy.teleTick*1103515245 + 12345
	return uint16(m.Joy.teleTick>>16) & 0x0c00
}
