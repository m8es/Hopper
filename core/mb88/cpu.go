// Package mb88 is Fujitsu's MB8840 family of 4-bit single-chip computers
// (MB8841 to MB8844): 1 or 2 KB of program, 64 or 128 nibbles of memory, a
// timer, a serial register and ports of four lines. Written from public
// descriptions of the instruction set.
package mb88

// The ports, as the Bus numbers them.
const (
	PortK  = iota // input
	PortO         // output, five bits: the accumulator, and the carry as bit 4
	PortP         // output
	PortR0        // R0-R3: in and out
	PortR1
	PortR2
	PortR3
	PortSI // the serial input, one bit
)

// Bus is what the chip's pins are wired to.
type Bus interface {
	In(port int) byte
	Out(port int, v byte)
}

// What can interrupt, as the bits of the enable register.
const (
	intSerial   = 0x01
	intTimer    = 0x02
	intExternal = 0x04
	serialOn    = 0x20
	timerPin    = 0x40 // the timer counts falls of the TC pin
	timerClock  = 0x80 // the timer counts the chip's own clock
)

const prescale = 32 // machine cycles to a count of the timer

// MB88 is one chip. A machine cycle is six of its clocks.
type MB88 struct {
	PC      uint16 // 11 bits
	A, X, Y byte
	St      bool // the condition the jumps test; most instructions set it
	Z, C    bool
	Enable  byte
	Mem     [128]byte

	stack [4]uint16 // the address, and in an interrupt's the flags above it
	sp    byte

	timer    byte // TH and TL together
	count    byte
	overflow bool

	serial     byte
	serialBits byte
	serialFull bool

	irq     bool // the IRQ pin, true when pulled down
	tc      bool
	pending byte

	bus Bus
	rom []byte
}

// New makes a chip holding the program rom, 1 or 2 KB.
func New(rom []byte, bus Bus) *MB88 {
	c := &MB88{rom: rom, bus: bus}
	c.Reset()
	return c
}

// Reset is the RESET pin. The memory keeps what it held.
func (c *MB88) Reset() {
	*c = MB88{rom: c.rom, bus: c.bus, Mem: c.Mem, St: true, tc: c.tc}
}

// SetIRQ sets the IRQ pin: on is pulled down.
func (c *MB88) SetIRQ(on bool) {
	if on && !c.irq && c.Enable&intExternal != 0 {
		c.pending |= intExternal
	}
	c.irq = on
}

// SetTC sets the TC pin, whose falls the timer can count.
func (c *MB88) SetTC(high bool) {
	if c.tc && !high && c.Enable&timerPin != 0 {
		c.tick()
	}
	c.tc = high
}

func (c *MB88) tick() {
	c.timer++
	if c.timer == 0 {
		c.overflow = true
		c.pending |= intTimer
	}
}

func (c *MB88) read(a uint16) byte { return c.rom[int(a)&(len(c.rom)-1)] }

func (c *MB88) fetch() byte {
	v := c.read(c.PC)
	c.PC = (c.PC + 1) & 0x7FF
	return v
}

// at is where X and Y point; the chips with 1 KB of program have 64 nibbles.
func (c *MB88) at() int { return (int(c.X)<<4 | int(c.Y)) & (len(c.rom)>>4 - 1) & 0x7F }

// setA puts v in the accumulator and notes whether it is zero.
func (c *MB88) setA(v byte) {
	c.A = v & 15
	c.Z = c.A == 0
}

// sum puts a result that may carry (or borrow) in the accumulator.
func (c *MB88) sum(v byte) {
	c.C = v&0x10 != 0
	c.St = !c.C
	c.setA(v)
}

// compare sets the flags for v, a difference.
func (c *MB88) compare(v byte) {
	c.C = v&0x10 != 0
	c.Z = v&15 == 0
	c.St = !c.Z
}

func (c *MB88) carry() byte {
	if c.C {
		return 1
	}
	return 0
}

func (c *MB88) push(v uint16) {
	c.stack[c.sp] = v
	c.sp = (c.sp + 1) & 3
}

func (c *MB88) pop() uint16 {
	c.sp = (c.sp - 1) & 3
	return c.stack[c.sp]
}

func (c *MB88) in(port int) byte { return c.bus.In(port) & 15 }

// Step runs one instruction, and the interrupt that may follow it, and
// returns the machine cycles taken.
func (c *MB88) Step() int {
	n := c.exec()
	if c.Enable&serialOn != 0 {
		for i := 0; i < n; i++ {
			if c.serialBits < 4 {
				c.serialBits++
			}
			if !c.serialFull {
				c.serial = c.serial>>1 | c.bus.In(PortSI)&1<<3
				if c.serialBits == 4 {
					c.serialFull = true
					c.pending |= intSerial
				}
			}
		}
	}
	if c.Enable&timerClock != 0 {
		if c.count += byte(n); c.count >= prescale {
			c.count -= prescale
			c.tick()
		}
	}
	if p := c.pending & c.Enable; p != 0 {
		ret := c.PC
		for i, f := range [3]bool{c.St, c.Z, c.C} {
			if f {
				ret |= 1 << (13 + i)
			}
		}
		c.push(ret)
		switch {
		case p&intExternal != 0:
			c.Enable &^= intExternal
			c.PC = 2
		case p&intTimer != 0:
			c.PC = 4
		default:
			c.PC = 6
		}
		c.St = true
		c.pending = 0
		n += 3
	}
	return n
}

func (c *MB88) exec() int {
	op := c.fetch()
	bit := byte(1) << (op & 3)
	pin := byte(1) << (c.Y & 3) // R port instructions: Y names one of 16 lines
	port := PortR0 + int(c.Y>>2)
	m := &c.Mem[c.at()]
	st := true // what St becomes, unless the instruction's helper sets it
	switch {
	case op >= 0xC0: // JMP in the page
		if c.St {
			c.PC = c.PC&^0x3F | uint16(op&0x3F)
			// the page is the one of the following instruction
		}
	case op >= 0xB0: // CI
		c.compare(op&15 - c.A)
		return 1
	case op >= 0xA0: // CYI
		c.compare(op&15 - c.Y)
		return 1
	case op >= 0x90: // LI
		c.setA(op)
	case op >= 0x80: // LYI
		c.Y = op & 15
		c.Z = c.Y == 0
	case op >= 0x70: // AI
		c.sum(c.A + op&15)
		return 1
	case op >= 0x60: // CALL, JPL
		to := uint16(op&7)<<8 | uint16(c.fetch())
		if c.St {
			if op < 0x68 {
				c.push(c.PC)
			}
			c.PC = to
		}
		c.St = true
		return 2
	case op >= 0x58: // LXI
		c.X = op & 7
		c.Z = c.X == 0
	case op >= 0x54: // XYD
		d := &c.Mem[4+op&3]
		c.Y, *d = *d, c.Y
		c.Z = c.Y == 0
	case op >= 0x50: // XD
		d := &c.Mem[op&3]
		v := *d
		*d = c.A
		c.setA(v)
	case op >= 0x4C: // TBA
		st = c.A&bit == 0
	case op >= 0x48: // TSTD: R8-R11
		st = c.in(PortR2)&bit == 0
	case op >= 0x44: // RSTD: R0-R3
		c.bus.Out(PortR0, c.in(PortR0)&^bit)
	case op >= 0x40: // SETD
		c.bus.Out(PortR0, c.in(PortR0)|bit)
	default:
		return c.low(op, bit, pin, port, m)
	}
	c.St = st
	return 1
}

// low runs the instructions 00-3F.
func (c *MB88) low(op, bit, pin byte, port int, m *byte) int {
	st := true
	switch op {
	case 0x00: // NOP
	case 0x01: // OUTO
		c.bus.Out(PortO, c.A|c.carry()<<4)
	case 0x02: // OUTP
		c.bus.Out(PortP, c.A)
	case 0x03: // OUT: a whole R port
		c.bus.Out(PortR0+int(c.Y&3), c.A)
	case 0x04: // TAY
		c.Y = c.A
	case 0x05: // TATH
		c.timer = c.timer&0x0F | c.A<<4
	case 0x06: // TATL
		c.timer = c.timer&0xF0 | c.A
	case 0x07: // TAS
		c.serial = c.A
	case 0x08: // ICY
		c.Y = (c.Y + 1) & 15
		c.Z = c.Y == 0
		st = c.Y != 0
	case 0x09: // ICM
		*m = (*m + 1) & 15
		c.Z = *m == 0
		st = *m != 0
	case 0x0A: // STIC
		*m = c.A
		c.Y = (c.Y + 1) & 15
		c.Z = c.Y == 0
		st = c.Y != 0
	case 0x0B: // X
		v := *m
		*m = c.A
		c.setA(v)
	case 0x0C: // ROL
		c.sum(c.A<<1 | c.carry())
		return 1
	case 0x0D: // L
		c.setA(*m)
	case 0x0E: // ADC
		c.sum(*m + c.A + c.carry())
		return 1
	case 0x0F: // AND
		c.setA(c.A & *m)
		st = !c.Z
	case 0x10, 0x11: // DAA, DAS: Z stays
		v := c.A
		if c.C || v > 9 {
			if v += 6; op == 0x11 {
				v += 4
			}
		}
		c.A = v & 15
		c.C = v&0x10 != 0
		st = !c.C
	case 0x12: // INK
		c.setA(c.in(PortK))
	case 0x13: // IN
		c.setA(c.in(PortR0 + int(c.Y&3)))
	case 0x14: // TYA
		c.setA(c.Y)
	case 0x15: // TTHA
		c.setA(c.timer >> 4)
	case 0x16: // TTLA
		c.setA(c.timer)
	case 0x17: // TSA
		c.setA(c.serial)
	case 0x18: // DCY: Z stays
		st = c.Y != 0
		c.Y = (c.Y - 1) & 15
	case 0x19: // DCM
		st = *m != 0
		*m = (*m - 1) & 15
		c.Z = *m == 0
	case 0x1A: // STDC
		*m = c.A
		st = c.Y != 0
		c.Y = (c.Y - 1) & 15
		c.Z = c.Y == 0
	case 0x1B: // XX
		x := c.X
		c.X = c.A
		c.setA(x)
	case 0x1C: // ROR
		out := c.A&1 != 0
		c.setA(c.A>>1 | c.carry()<<3)
		c.C = out
		st = !out
	case 0x1D: // ST
		*m = c.A
	case 0x1E: // SBC
		c.sum(*m - c.A - c.carry())
		return 1
	case 0x1F: // OR
		c.setA(c.A | *m)
		st = !c.Z
	case 0x20: // SETR
		c.bus.Out(port, c.in(port)|pin)
	case 0x21: // SETC
		c.C = true
	case 0x22: // RSTR
		c.bus.Out(port, c.in(port)&^pin)
	case 0x23: // RSTC
		c.C = false
	case 0x24: // TSTR
		st = c.in(port)&pin == 0
	case 0x25: // TSTI
		st = !c.irq
	case 0x26: // TSTV
		st = !c.overflow
		c.overflow = false
	case 0x27: // TSTS
		st = !c.serialFull
		if c.serialFull {
			c.serialBits = 0
		}
		c.serialFull = false
	case 0x28: // TSTC
		st = !c.C
	case 0x29: // TSTZ
		st = !c.Z
	case 0x2A: // STS
		*m = c.serial
		c.Z = c.serial == 0
	case 0x2B: // LS
		c.serial = *m
		c.Z = c.serial == 0
	case 0x2C: // RTS
		c.PC = c.pop() & 0x7FF
	case 0x2D: // NEG
		c.A = -c.A & 15
		st = c.A != 0
	case 0x2E: // C
		c.compare(*m - c.A)
		return 1
	case 0x2F: // EOR
		c.setA(c.A ^ *m)
		st = !c.Z
	case 0x30, 0x31, 0x32, 0x33: // SBIT
		*m |= bit
	case 0x34, 0x35, 0x36, 0x37: // RBIT
		*m &^= bit
	case 0x38, 0x39, 0x3A, 0x3B: // TBIT
		st = *m&bit == 0
	case 0x3C: // RTI
		v := c.pop()
		c.PC = v & 0x7FF
		c.St, c.Z, c.C = v>>13&1 != 0, v>>14&1 != 0, v>>15&1 != 0
		return 1
	case 0x3D: // JPA: to one of 16 places in a page, by the accumulator
		c.PC = uint16(c.read(c.PC)&0x1F)<<6 | uint16(c.A)<<2
		c.St = true
		return 2
	case 0x3E: // EN
		c.Enable |= c.fetch()
		c.St = true
		return 2
	case 0x3F: // DIS
		c.Enable &^= c.fetch()
		c.St = true
		return 2
	}
	c.St = st
	return 1
}
