package spg2xx

// The Telestory (JAKKS Pacific / Toymax, 2006): a book reader on the
// SPG24x. As MAME's spg2xx_telestory (BSD) has it: the cartridge fills the
// address space, 128K words of RAM sit at 0x3e0000, the buttons are on
// port A and port C bits 10-11 must toggle (a serial link nobody has worked
// out yet). Its speech goes out through the serial unit as CELP data,
// which is not decoded, so books are silent.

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
	return m.BIOS[int(addr)%len(m.BIOS)]
}

// telePortC is what port C reads: bits 10 and 11 change all the time.
func (m *Machine) telePortC() uint16 {
	m.Joy.teleTick = m.Joy.teleTick*1103515245 + 12345
	return uint16(m.Joy.teleTick>>16) & 0x0c00
}
