// Package mcs48 is Intel's MCS-48 family of 8-bit single-chip computers
// (8035, 8048, 8049 and the makers' copies, such as Fujitsu's MB8884 and
// Mitsubishi's M58715): 4 KB of program in two banks, 64 or 128 bytes of
// memory, a timer and two ports. Written from Intel's user's manual.
package mcs48

// Bus is what the chip's pins are wired to.
type Bus interface {
	// Fetch reads the program memory (12 bits of address).
	Fetch(a uint16) byte
	// In is the level the outside puts on port 1 or 2: a line nothing
	// drives reads 1.
	In(port int) byte
	// Out is what the program writes to port 1 or 2.
	Out(port int, v byte)
	// ReadX and WriteX are the data bus, with its address strobe (MOVX) or
	// without (INS and OUTL, address 0).
	ReadX(a byte) byte
	WriteX(a, v byte)
	// T is the test pin T0 or T1.
	T(n int) bool
}

// Expander is a Bus that also has an 8243, four more ports of four bits,
// 4 to 7: MOVD, ORLD and ANLD reach it through port 2 and the PROG pin.
type Expander interface {
	InX(port int) byte
	OutX(port int, v byte)
}

// Bits of PSW.
const (
	flagC  = 0x80
	flagAC = 0x40
	flagF0 = 0x20
	flagBS = 0x10
)

const prescale = 32 // machine cycles to a count of the timer

// MCS48 is one chip. A machine cycle is 15 of its clocks.
type MCS48 struct {
	PC  uint16 // 12 bits
	A   byte
	PSW byte // bit 3 reads 1; bits 0-2 are the stack pointer
	Mem [128]byte
	F1  bool
	MB1 bool // the bank the next JMP or CALL goes to

	P1, P2, Bus byte // the ports' latches

	timer    byte
	pre      byte
	running  bool // the timer counts machine cycles
	counting bool // the timer counts falls of T1
	t1       bool
	overflow bool // the flag JTF tests
	timerIRQ bool

	irqOn, timerOn bool
	inIRQ          bool
	intLow         bool // the INT pin is pulled down

	mask byte
	bus  Bus
}

// New makes a chip with size bytes of memory: 64 or 128.
func New(size int, bus Bus) *MCS48 {
	c := &MCS48{mask: byte(size - 1), bus: bus}
	c.Reset()
	return c
}

// Reset is the RESET pin. The memory keeps what it held.
func (c *MCS48) Reset() {
	*c = MCS48{Mem: c.Mem, mask: c.mask, bus: c.bus, intLow: c.intLow, timer: c.timer,
		PSW: 8, P1: 0xFF, P2: 0xFF, Bus: 0xFF}
}

// SetINT sets the INT pin: low asks for an interrupt for as long as it
// lasts.
func (c *MCS48) SetINT(low bool) { c.intLow = low }

func (c *MCS48) fetch() byte {
	v := c.bus.Fetch(c.PC)
	c.PC = c.PC&0x800 | (c.PC+1)&0x7FF
	return v
}

// reg is where register n of the bank in use is.
func (c *MCS48) reg(n byte) *byte {
	if c.PSW&flagBS != 0 {
		n += 24
	}
	return &c.Mem[n]
}

// at is the byte register 0 or 1 points to.
func (c *MCS48) at(n byte) *byte { return &c.Mem[*c.reg(n & 1)&c.mask] }

func (c *MCS48) push() {
	sp := c.PSW & 7
	c.Mem[8+2*sp] = byte(c.PC)
	c.Mem[9+2*sp] = byte(c.PC>>8) | c.PSW&0xF0
	c.PSW = c.PSW&^7 | (sp+1)&7
}

func (c *MCS48) pop(flags bool) {
	sp := (c.PSW - 1) & 7
	hi := c.Mem[9+2*sp]
	c.PC = uint16(hi&15)<<8 | uint16(c.Mem[8+2*sp])
	c.PSW = c.PSW&^7 | sp
	if flags {
		c.PSW = c.PSW&0x0F | hi&0xF0
		c.inIRQ = false
	}
}

// jump sets the program counter for a JMP or CALL. In an interrupt the top
// address line stays low.
func (c *MCS48) jump(op byte) uint16 {
	a := uint16(op>>5)<<8 | uint16(c.fetch())
	if c.MB1 && !c.inIRQ {
		a |= 0x800
	}
	return a
}

// branch is a conditional jump, within the page its second byte is in.
func (c *MCS48) branch(on bool) {
	page := c.PC & 0xF00
	if d := c.fetch(); on {
		c.PC = page | uint16(d)
	}
}

func (c *MCS48) add(v, carry byte) {
	s := uint16(c.A) + uint16(v) + uint16(carry)
	c.PSW &^= flagC | flagAC
	if s > 0xFF {
		c.PSW |= flagC
	}
	if c.A&15+v&15+carry > 15 {
		c.PSW |= flagAC
	}
	c.A = byte(s)
}

func (c *MCS48) carry() byte { return c.PSW >> 7 }

func (c *MCS48) setCarry(on bool) {
	c.PSW &^= flagC
	if on {
		c.PSW |= flagC
	}
}

func (c *MCS48) daa() {
	if c.A&15 > 9 || c.PSW&flagAC != 0 {
		if c.A > 0xF9 {
			c.PSW |= flagC
		}
		c.A += 6
	}
	if c.A>>4 > 9 || c.PSW&flagC != 0 {
		c.A += 0x60
		c.PSW |= flagC
	}
}

func (c *MCS48) out(port int, v byte) {
	if port == 1 {
		c.P1 = v
	} else {
		c.P2 = v
	}
	c.bus.Out(port, v)
}

// in reads a port: a line the program has pulled low reads low.
func (c *MCS48) in(port int) byte {
	if port == 1 {
		return c.bus.In(1) & c.P1
	}
	return c.bus.In(2) & c.P2
}

func (c *MCS48) tick() {
	c.timer++
	if c.timer == 0 {
		c.overflow = true
		if c.timerOn {
			c.timerIRQ = true
		}
	}
}

// Step runs one instruction, or takes an interrupt, and returns its machine
// cycles.
func (c *MCS48) Step() int {
	n := 2
	switch {
	case !c.inIRQ && c.intLow && c.irqOn:
		c.enter(3)
	case !c.inIRQ && c.timerIRQ:
		c.timerIRQ = false
		c.enter(7)
	default:
		n = c.exec()
	}
	if c.running {
		if c.pre += byte(n); c.pre >= prescale {
			c.pre -= prescale
			c.tick()
		}
	} else if c.counting {
		t := c.bus.T(1)
		if c.t1 && !t {
			c.tick()
		}
		c.t1 = t
	}
	return n
}

func (c *MCS48) enter(vector uint16) {
	c.push()
	c.PC = vector
	c.inIRQ = true
}

func (c *MCS48) exec() int {
	op := c.fetch()
	// the columns of the table that go by register or by page
	switch op & 0x1F {
	case 0x04: // JMP
		c.PC = c.jump(op)
		return 2
	case 0x14: // CALL
		a := c.jump(op)
		c.push()
		c.PC = a
		return 2
	case 0x12: // JB
		c.branch(c.A>>(op>>5)&1 != 0)
		return 2
	}
	r := op & 7
	switch op & 0xF8 {
	case 0x18:
		*c.reg(r)++
		return 1
	case 0x28:
		p := c.reg(r)
		c.A, *p = *p, c.A
		return 1
	case 0x48:
		c.A |= *c.reg(r)
		return 1
	case 0x58:
		c.A &= *c.reg(r)
		return 1
	case 0x68:
		c.add(*c.reg(r), 0)
		return 1
	case 0x78:
		c.add(*c.reg(r), c.carry())
		return 1
	case 0xA8:
		*c.reg(r) = c.A
		return 1
	case 0xB8:
		*c.reg(r) = c.fetch()
		return 2
	case 0xC8:
		*c.reg(r)--
		return 1
	case 0xD8:
		c.A ^= *c.reg(r)
		return 1
	case 0xE8: // DJNZ
		p := c.reg(r)
		*p--
		c.branch(*p != 0)
		return 2
	case 0xF8:
		c.A = *c.reg(r)
		return 1
	}
	switch op {
	case 0x02: // OUTL BUS,A
		c.Bus = c.A
		c.bus.WriteX(0, c.A)
		return 2
	case 0x03:
		c.add(c.fetch(), 0)
		return 2
	case 0x05:
		c.irqOn = true
	case 0x07:
		c.A--
	case 0x08: // INS A,BUS
		c.A = c.bus.ReadX(0)
		return 2
	case 0x09, 0x0A:
		c.A = c.in(int(op & 3))
		return 2
	case 0x0C, 0x0D, 0x0E, 0x0F: // MOVD A,P
		c.A = 0x0F
		if x, ok := c.bus.(Expander); ok {
			c.A = x.InX(int(op&3)+4) & 0x0F
		}
		return 2
	case 0x10, 0x11:
		*c.at(op)++
	case 0x13:
		c.add(c.fetch(), c.carry())
		return 2
	case 0x15:
		c.irqOn = false
	case 0x16: // JTF
		c.branch(c.overflow)
		c.overflow = false
		return 2
	case 0x17:
		c.A++
	case 0x20, 0x21:
		p := c.at(op)
		c.A, *p = *p, c.A
	case 0x23:
		c.A = c.fetch()
		return 2
	case 0x25:
		c.timerOn = true
	case 0x26:
		c.branch(!c.bus.T(0))
		return 2
	case 0x27:
		c.A = 0
	case 0x30, 0x31: // XCHD
		p := c.at(op)
		c.A, *p = c.A&0xF0|*p&15, *p&0xF0|c.A&15
	case 0x35:
		c.timerOn, c.timerIRQ = false, false
	case 0x36:
		c.branch(c.bus.T(0))
		return 2
	case 0x37:
		c.A = ^c.A
	case 0x39, 0x3A:
		c.out(int(op&3), c.A)
		return 2
	case 0x3C, 0x3D, 0x3E, 0x3F, 0x8C, 0x8D, 0x8E, 0x8F, 0x9C, 0x9D, 0x9E, 0x9F: // MOVD P,A; ORLD; ANLD
		if x, ok := c.bus.(Expander); ok {
			p, v := int(op&3)+4, c.A&0x0F
			switch op >> 4 {
			case 8:
				v |= x.InX(p)
			case 9:
				v &= x.InX(p)
			}
			x.OutX(p, v)
		}
		return 2
	case 0x40, 0x41:
		c.A |= *c.at(op)
	case 0x42:
		c.A = c.timer
	case 0x43:
		c.A |= c.fetch()
		return 2
	case 0x45: // STRT CNT
		c.running, c.counting = false, true
		c.t1 = c.bus.T(1)
	case 0x46:
		c.branch(!c.bus.T(1))
		return 2
	case 0x47:
		c.A = c.A<<4 | c.A>>4
	case 0x50, 0x51:
		c.A &= *c.at(op)
	case 0x53:
		c.A &= c.fetch()
		return 2
	case 0x55: // STRT T
		c.running, c.counting, c.pre = true, false, 0
	case 0x56:
		c.branch(c.bus.T(1))
		return 2
	case 0x57:
		c.daa()
	case 0x60, 0x61:
		c.add(*c.at(op), 0)
	case 0x62:
		c.timer = c.A
	case 0x65: // STOP TCNT
		c.running, c.counting = false, false
	case 0x67: // RRC
		b := c.A & 1
		c.A = c.A>>1 | c.carry()<<7
		c.setCarry(b != 0)
	case 0x70, 0x71:
		c.add(*c.at(op), c.carry())
	case 0x76:
		c.branch(c.F1)
		return 2
	case 0x77:
		c.A = c.A>>1 | c.A<<7
	case 0x80, 0x81:
		c.A = c.bus.ReadX(*c.reg(op & 1))
		return 2
	case 0x83:
		c.pop(false)
		return 2
	case 0x85:
		c.PSW &^= flagF0
	case 0x86: // JNI
		c.branch(c.intLow)
		return 2
	case 0x88:
		c.Bus |= c.fetch()
		c.bus.WriteX(0, c.Bus)
		return 2
	case 0x89:
		c.out(1, c.P1|c.fetch())
		return 2
	case 0x8A:
		c.out(2, c.P2|c.fetch())
		return 2
	case 0x90, 0x91:
		c.bus.WriteX(*c.reg(op & 1), c.A)
		return 2
	case 0x93:
		c.pop(true)
		return 2
	case 0x95:
		c.PSW ^= flagF0
	case 0x96:
		c.branch(c.A != 0)
		return 2
	case 0x97:
		c.setCarry(false)
	case 0x98:
		c.Bus &= c.fetch()
		c.bus.WriteX(0, c.Bus)
		return 2
	case 0x99:
		c.out(1, c.P1&c.fetch())
		return 2
	case 0x9A:
		c.out(2, c.P2&c.fetch())
		return 2
	case 0xA0, 0xA1:
		*c.at(op) = c.A
	case 0xA3: // MOVP A,@A
		c.A = c.bus.Fetch(c.PC&0xF00 | uint16(c.A))
		return 2
	case 0xA5:
		c.F1 = false
	case 0xA7:
		c.PSW ^= flagC
	case 0xB0, 0xB1:
		v := c.fetch()
		*c.at(op) = v
		return 2
	case 0xB3: // JMPP @A
		page := c.PC & 0xF00
		c.PC = page | uint16(c.bus.Fetch(page|uint16(c.A)))
		return 2
	case 0xB5:
		c.F1 = !c.F1
	case 0xB6:
		c.branch(c.PSW&flagF0 != 0)
		return 2
	case 0xC5:
		c.PSW &^= flagBS
	case 0xC6:
		c.branch(c.A == 0)
		return 2
	case 0xC7:
		c.A = c.PSW | 8
	case 0xD0, 0xD1:
		c.A ^= *c.at(op)
	case 0xD3:
		c.A ^= c.fetch()
		return 2
	case 0xD5:
		c.PSW |= flagBS
	case 0xD7:
		c.PSW = c.A | 8
	case 0xE3: // MOVP3 A,@A
		c.A = c.bus.Fetch(c.PC&0x800 | 0x300 | uint16(c.A))
		return 2
	case 0xE5:
		c.MB1 = false
	case 0xE6:
		c.branch(c.carry() == 0)
		return 2
	case 0xE7:
		c.A = c.A<<1 | c.A>>7
	case 0xF0, 0xF1:
		c.A = *c.at(op)
	case 0xF5:
		c.MB1 = true
	case 0xF6:
		c.branch(c.carry() != 0)
		return 2
	case 0xF7: // RLC
		b := c.A >> 7
		c.A = c.A<<1 | c.carry()
		c.setCarry(b != 0)
	}
	return 1 // and NOP, and codes that do nothing
}
