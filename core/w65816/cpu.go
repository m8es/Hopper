// Package w65816 is a WDC 65C816 processor core (the SNES's 5A22 CPU),
// written from the published datasheet. Each bus access goes through the
// Bus, which charges its own time (the SNES's memory speeds); the core
// charges the instruction's internal operations through Bus.Idle.
package w65816

// Bus is the 24-bit memory the processor sees.
type Bus interface {
	Read(a uint32) byte
	Write(a uint32, v byte)
	Idle() // one internal operation cycle
}

// Status flags.
const (
	FlagC = 1 << iota
	FlagZ
	FlagI
	FlagD
	FlagX // index registers 8-bit (native mode); B in emulation mode
	FlagM // accumulator 8-bit
	FlagV
	FlagN
)

// CPU is a 65C816.
type CPU struct {
	A, X, Y, S, D uint16
	DB, PB        byte
	PC            uint16
	P             byte
	E             bool // emulation mode

	NMI     bool // edge latched by the board; taken before the next instruction
	IRQLine bool // level
	Waiting bool // WAI: until an interrupt
	Stopped bool // STP
	Bad     uint64
	Steps   uint64

	bus Bus
}

// New makes a processor on bus; call Reset before running.
func New(bus Bus) *CPU { return &CPU{bus: bus} }

// SetBus reconnects the bus (after a state is restored).
func (c *CPU) SetBus(b Bus) { c.bus = b }

// Reset starts in emulation mode from the reset vector.
func (c *CPU) Reset() {
	c.E = true
	c.P = FlagM | FlagX | FlagI
	c.D, c.DB, c.PB = 0, 0, 0
	c.S = 0x01FF
	c.X &= 0xFF
	c.Y &= 0xFF
	c.Waiting, c.Stopped = false, false
	c.PC = c.rd16(0xFFFC)
}

func (c *CPU) rd(a uint32) byte     { return c.bus.Read(a & 0xFFFFFF) }
func (c *CPU) wr(a uint32, v byte)  { c.bus.Write(a&0xFFFFFF, v) }
func (c *CPU) io()                  { c.bus.Idle() }
func (c *CPU) rd16(a uint32) uint16 { return uint16(c.rd(a)) | uint16(c.rd(a+1))<<8 }

func (c *CPU) m8() bool { return c.P&FlagM != 0 }
func (c *CPU) x8() bool { return c.P&FlagX != 0 }

// fetch reads the next program byte.
func (c *CPU) fetch() byte {
	v := c.rd(uint32(c.PB)<<16 | uint32(c.PC))
	c.PC++
	return v
}

func (c *CPU) fetch16() uint16 { lo := c.fetch(); return uint16(lo) | uint16(c.fetch())<<8 }

func (c *CPU) push(v byte) {
	c.wr(uint32(c.S), v)
	c.S--
	if c.E {
		c.S = 0x0100 | c.S&0xFF
	}
}

func (c *CPU) pull() byte {
	c.S++
	if c.E {
		c.S = 0x0100 | c.S&0xFF
	}
	return c.rd(uint32(c.S))
}

func (c *CPU) push16(v uint16) { c.push(byte(v >> 8)); c.push(byte(v)) }
func (c *CPU) pull16() uint16  { lo := c.pull(); return uint16(lo) | uint16(c.pull())<<8 }

// setP sets the status register, keeping the mode rules.
func (c *CPU) setP(v byte) {
	if c.E {
		v |= FlagM | FlagX
	}
	c.P = v
	if c.P&FlagX != 0 {
		c.X &= 0xFF
		c.Y &= 0xFF
	}
}

func (c *CPU) nz8(v byte) {
	c.P &^= FlagN | FlagZ
	c.P |= v & FlagN
	if v == 0 {
		c.P |= FlagZ
	}
}

func (c *CPU) nz16(v uint16) {
	c.P &^= FlagN | FlagZ
	if v&0x8000 != 0 {
		c.P |= FlagN
	}
	if v == 0 {
		c.P |= FlagZ
	}
}

func (c *CPU) setC(on bool) {
	if on {
		c.P |= FlagC
	} else {
		c.P &^= FlagC
	}
}

func (c *CPU) setV(on bool) {
	if on {
		c.P |= FlagV
	} else {
		c.P &^= FlagV
	}
}

// interrupt pushes the state and jumps through a vector (native or
// emulation).
func (c *CPU) interrupt(native, emu uint16, brk bool) {
	c.io()
	if !c.E {
		c.push(c.PB)
		c.push16(c.PC)
		c.push(c.P)
		c.PB = 0
		c.P = c.P&^FlagD | FlagI
		c.PC = c.rd16(uint32(native))
		return
	}
	c.push16(c.PC)
	p := c.P &^ FlagX // B: bit 4
	if brk {
		p |= FlagX
	}
	c.push(p | 0x20)
	c.PB = 0
	c.P = c.P&^FlagD | FlagI
	c.PC = c.rd16(uint32(emu))
}

// Step runs one instruction (or takes an interrupt).
func (c *CPU) Step() {
	if c.Stopped {
		c.io()
		return
	}
	if c.NMI {
		c.NMI = false
		c.Waiting = false
		c.interrupt(0xFFEA, 0xFFFA, false)
		return
	}
	if c.IRQLine {
		c.Waiting = false
		if c.P&FlagI == 0 {
			c.interrupt(0xFFEE, 0xFFFE, false)
			return
		}
	}
	if c.Waiting {
		c.io()
		return
	}
	c.Steps++
	c.exec(c.fetch())
}
