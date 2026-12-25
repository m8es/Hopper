// Package m6502 is a MOS 6502 processor core (the NMOS instruction set
// with decimal mode), as found inside Sunplus/Generalplus 8-bit SoCs.
// Undocumented opcodes run as NOPs of their usual length and are
// counted in Bad.
package m6502

// Bus is the memory the processor sees.
type Bus interface {
	Read(a uint16) byte
	Write(a uint16, v byte)
}

// Status flags.
const (
	FlagC = 1 << iota
	FlagZ
	FlagI
	FlagD
	FlagB
	FlagU
	FlagV
	FlagN
)

// CPU is a 6502.
type CPU struct {
	A, X, Y, S, P byte
	PC            uint16
	Cycles        uint64
	NMIPending    bool // edge: set by the board, taken before the next instruction
	IRQLine       bool // level
	Bad           uint64
	Waiting       bool // stopped by the board (sleep); IRQ/NMI wake it
	NoDecimal     bool // the D flag has no effect (the NES's 2A03)

	bus Bus

	cpuExtra
}

// cpuExtra is what only the NES uses, and what a Run keeps for itself. It is
// a struct of its own so that the Pixter's save states can leave it out.
type cpuExtra struct {
	end       uint64 // Run goes on until here
	NMILate   bool   // an NMI raised by the instruction under way: taken after the next one
	TwoWrites bool   // read-modify-write instructions write the old value back first, as the chip does
}

// New makes a processor on bus; call Reset before running.
func New(bus Bus) *CPU { return &CPU{bus: bus} }

// SetBus reconnects the bus (after a state is restored).
func (c *CPU) SetBus(b Bus) { c.bus = b }

func (c *CPU) rd(a uint16) byte     { return c.bus.Read(a) }
func (c *CPU) wr(a uint16, v byte)  { c.bus.Write(a, v) }
func (c *CPU) rd16(a uint16) uint16 { return uint16(c.rd(a)) | uint16(c.rd(a+1))<<8 }

// rd16zp reads a pointer from the zero page, wrapping within it.
func (c *CPU) rd16zp(a byte) uint16 { return uint16(c.rd(uint16(a))) | uint16(c.rd(uint16(a+1)))<<8 }

// rd16bug reads a pointer as JMP (ind) does: the high byte from the same page.
func (c *CPU) rd16bug(a uint16) uint16 {
	return uint16(c.rd(a)) | uint16(c.rd(a&0xff00|uint16(byte(a+1))))<<8
}

func (c *CPU) push(v byte) { c.wr(0x100|uint16(c.S), v); c.S-- }
func (c *CPU) pop() byte   { c.S++; return c.rd(0x100 | uint16(c.S)) }

// Reset starts the processor from the reset vector.
func (c *CPU) Reset() {
	c.S = 0xfd
	c.P = FlagI | FlagU
	c.PC = c.rd16(0xfffc)
	c.Waiting = false
	c.NMIPending = false
	c.NMILate = false
}

func (c *CPU) nz(v byte) {
	c.P &^= FlagN | FlagZ
	c.P |= v & FlagN
	if v == 0 {
		c.P |= FlagZ
	}
}

func (c *CPU) interrupt(vec uint16, brk bool) {
	c.push(byte(c.PC >> 8))
	c.push(byte(c.PC))
	p := c.P | FlagU
	if brk {
		p |= FlagB
	} else {
		p &^= FlagB
	}
	c.push(p)
	c.P |= FlagI
	c.PC = c.rd16(vec)
	c.Cycles += 7
}

// Yield has Run return after the instruction under way, for a bus whose
// next event has just been changed.
func (c *CPU) Yield() { c.end = 0 }

// Run runs until at least n cycles have passed; it returns the cycles run.
func (c *CPU) Run(n int) int {
	start := c.Cycles
	c.end = start + uint64(n)
	for c.Cycles < c.end {
		if c.NMILate {
			c.NMILate, c.NMIPending = false, true
			c.step()
			continue
		}
		if c.NMIPending {
			c.NMIPending = false
			c.Waiting = false
			c.interrupt(0xfffa, false)
			continue
		}
		if c.IRQLine && c.P&FlagI == 0 {
			c.Waiting = false
			c.interrupt(0xfffe, false)
			continue
		}
		if c.Waiting {
			c.Cycles = c.end
			break
		}
		c.step()
	}
	return int(c.Cycles - start)
}

// cycle counts by opcode (page-crossing extras added in step).
var cycles = [256]byte{
	7, 6, 2, 8, 3, 3, 5, 5, 3, 2, 2, 2, 4, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
	6, 6, 2, 8, 3, 3, 5, 5, 4, 2, 2, 2, 4, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
	6, 6, 2, 8, 3, 3, 5, 5, 3, 2, 2, 2, 3, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
	6, 6, 2, 8, 3, 3, 5, 5, 4, 2, 2, 2, 5, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
	2, 6, 2, 6, 3, 3, 3, 3, 2, 2, 2, 2, 4, 4, 4, 4,
	2, 6, 2, 6, 4, 4, 4, 4, 2, 5, 2, 5, 5, 5, 5, 5,
	2, 6, 2, 6, 3, 3, 3, 3, 2, 2, 2, 2, 4, 4, 4, 4,
	2, 5, 2, 5, 4, 4, 4, 4, 2, 4, 2, 4, 4, 4, 4, 4,
	2, 6, 2, 8, 3, 3, 5, 5, 2, 2, 2, 2, 4, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
	2, 6, 2, 8, 3, 3, 5, 5, 2, 2, 2, 2, 4, 4, 6, 6,
	2, 5, 2, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7,
}

// Addressing modes, giving the effective address.
func (c *CPU) imm() uint16 { a := c.PC; c.PC++; return a }
func (c *CPU) zp() uint16  { a := uint16(c.rd(c.PC)); c.PC++; return a }
func (c *CPU) zpx() uint16 { a := uint16(c.rd(c.PC) + c.X); c.PC++; return a }
func (c *CPU) zpy() uint16 { a := uint16(c.rd(c.PC) + c.Y); c.PC++; return a }
func (c *CPU) abs() uint16 { a := c.rd16(c.PC); c.PC += 2; return a }
func (c *CPU) absx(extra bool) uint16 {
	b := c.rd16(c.PC)
	c.PC += 2
	a := b + uint16(c.X)
	if extra && a&0xff00 != b&0xff00 {
		c.Cycles++
	}
	return a
}
func (c *CPU) absy(extra bool) uint16 {
	b := c.rd16(c.PC)
	c.PC += 2
	a := b + uint16(c.Y)
	if extra && a&0xff00 != b&0xff00 {
		c.Cycles++
	}
	return a
}
func (c *CPU) indx() uint16 { z := c.rd(c.PC) + c.X; c.PC++; return c.rd16zp(z) }
func (c *CPU) indy(extra bool) uint16 {
	z := c.rd(c.PC)
	c.PC++
	b := c.rd16zp(z)
	a := b + uint16(c.Y)
	if extra && a&0xff00 != b&0xff00 {
		c.Cycles++
	}
	return a
}

func (c *CPU) branch(cond bool) {
	off := int8(c.rd(c.PC))
	c.PC++
	if cond {
		n := c.PC + uint16(off)
		c.Cycles++
		if n&0xff00 != c.PC&0xff00 {
			c.Cycles++
		}
		c.PC = n
	}
}

func (c *CPU) adc(v byte) {
	carry := uint16(c.P & FlagC)
	if c.P&FlagD != 0 && !c.NoDecimal {
		lo := uint16(c.A&0x0f) + uint16(v&0x0f) + carry
		hi := uint16(c.A>>4) + uint16(v>>4)
		if lo > 9 {
			lo += 6
		}
		if lo > 0x0f {
			hi++
		}
		bin := uint16(c.A) + uint16(v) + carry
		c.P &^= FlagZ | FlagN | FlagV | FlagC
		if byte(bin) == 0 {
			c.P |= FlagZ
		}
		if hi&8 != 0 {
			c.P |= FlagN
		}
		if (^(c.A ^ v))&(c.A^byte(hi<<4))&0x80 != 0 {
			c.P |= FlagV
		}
		if hi > 9 {
			hi += 6
		}
		if hi > 0x0f {
			c.P |= FlagC
		}
		c.A = byte(hi<<4) | byte(lo&0x0f)
		return
	}
	s := uint16(c.A) + uint16(v) + carry
	r := byte(s)
	c.P &^= FlagV | FlagC
	if s > 0xff {
		c.P |= FlagC
	}
	if (c.A^r)&(v^r)&0x80 != 0 {
		c.P |= FlagV
	}
	c.A = r
	c.nz(r)
}

func (c *CPU) sbc(v byte) {
	if c.P&FlagD != 0 && !c.NoDecimal {
		borrow := 1 - int(c.P&FlagC)
		bin := int(c.A) - int(v) - borrow
		lo := int(c.A&0x0f) - int(v&0x0f) - borrow
		hi := int(c.A>>4) - int(v>>4)
		if lo < 0 {
			lo -= 6
			hi--
		}
		if hi < 0 {
			hi -= 6
		}
		r := byte(bin)
		c.P &^= FlagV | FlagC
		if bin >= 0 {
			c.P |= FlagC
		}
		if (c.A^v)&(c.A^r)&0x80 != 0 {
			c.P |= FlagV
		}
		c.nz(r)
		c.A = byte(hi<<4) | byte(lo&0x0f)
		return
	}
	c.adc(^v)
}

func (c *CPU) cmp(r, v byte) {
	d := r - v
	c.nz(d)
	if r >= v {
		c.P |= FlagC
	} else {
		c.P &^= FlagC
	}
}

func (c *CPU) asl(v byte) byte {
	c.P = c.P&^FlagC | v>>7
	v <<= 1
	c.nz(v)
	return v
}
func (c *CPU) lsr(v byte) byte {
	c.P = c.P&^FlagC | v&1
	v >>= 1
	c.nz(v)
	return v
}
func (c *CPU) rol(v byte) byte {
	o := c.P & FlagC
	c.P = c.P&^FlagC | v>>7
	v = v<<1 | o
	c.nz(v)
	return v
}
func (c *CPU) ror(v byte) byte {
	o := c.P & FlagC
	c.P = c.P&^FlagC | v&1
	v = v>>1 | o<<7
	c.nz(v)
	return v
}

func (c *CPU) bit(v byte) {
	c.P &^= FlagZ | FlagV | FlagN
	c.P |= v & (FlagV | FlagN)
	if c.A&v == 0 {
		c.P |= FlagZ
	}
}

// rmw applies f to the byte at a.
func (c *CPU) rmw(a uint16, f func(byte) byte) {
	v := c.rd(a)
	if c.TwoWrites {
		c.wr(a, v)
	}
	c.wr(a, f(v))
}

func (c *CPU) step() {
	op := c.rd(c.PC)
	c.PC++
	c.Cycles += uint64(cycles[op])
	switch op {
	// loads and stores
	case 0xa9:
		c.A = c.rd(c.imm())
		c.nz(c.A)
	case 0xa5:
		c.A = c.rd(c.zp())
		c.nz(c.A)
	case 0xb5:
		c.A = c.rd(c.zpx())
		c.nz(c.A)
	case 0xad:
		c.A = c.rd(c.abs())
		c.nz(c.A)
	case 0xbd:
		c.A = c.rd(c.absx(true))
		c.nz(c.A)
	case 0xb9:
		c.A = c.rd(c.absy(true))
		c.nz(c.A)
	case 0xa1:
		c.A = c.rd(c.indx())
		c.nz(c.A)
	case 0xb1:
		c.A = c.rd(c.indy(true))
		c.nz(c.A)
	case 0xa2:
		c.X = c.rd(c.imm())
		c.nz(c.X)
	case 0xa6:
		c.X = c.rd(c.zp())
		c.nz(c.X)
	case 0xb6:
		c.X = c.rd(c.zpy())
		c.nz(c.X)
	case 0xae:
		c.X = c.rd(c.abs())
		c.nz(c.X)
	case 0xbe:
		c.X = c.rd(c.absy(true))
		c.nz(c.X)
	case 0xa0:
		c.Y = c.rd(c.imm())
		c.nz(c.Y)
	case 0xa4:
		c.Y = c.rd(c.zp())
		c.nz(c.Y)
	case 0xb4:
		c.Y = c.rd(c.zpx())
		c.nz(c.Y)
	case 0xac:
		c.Y = c.rd(c.abs())
		c.nz(c.Y)
	case 0xbc:
		c.Y = c.rd(c.absx(true))
		c.nz(c.Y)
	case 0x85:
		c.wr(c.zp(), c.A)
	case 0x95:
		c.wr(c.zpx(), c.A)
	case 0x8d:
		c.wr(c.abs(), c.A)
	case 0x9d:
		c.wr(c.absx(false), c.A)
	case 0x99:
		c.wr(c.absy(false), c.A)
	case 0x81:
		c.wr(c.indx(), c.A)
	case 0x91:
		c.wr(c.indy(false), c.A)
	case 0x86:
		c.wr(c.zp(), c.X)
	case 0x96:
		c.wr(c.zpy(), c.X)
	case 0x8e:
		c.wr(c.abs(), c.X)
	case 0x84:
		c.wr(c.zp(), c.Y)
	case 0x94:
		c.wr(c.zpx(), c.Y)
	case 0x8c:
		c.wr(c.abs(), c.Y)

	// transfers
	case 0xaa:
		c.X = c.A
		c.nz(c.X)
	case 0xa8:
		c.Y = c.A
		c.nz(c.Y)
	case 0x8a:
		c.A = c.X
		c.nz(c.A)
	case 0x98:
		c.A = c.Y
		c.nz(c.A)
	case 0xba:
		c.X = c.S
		c.nz(c.X)
	case 0x9a:
		c.S = c.X

	// stack
	case 0x48:
		c.push(c.A)
	case 0x68:
		c.A = c.pop()
		c.nz(c.A)
	case 0x08:
		c.push(c.P | FlagB | FlagU)
	case 0x28:
		c.P = c.pop()&^FlagB | FlagU

	// arithmetic and logic
	case 0x69, 0x65, 0x75, 0x6d, 0x7d, 0x79, 0x61, 0x71:
		c.adc(c.rd(c.operand(op)))
	case 0xe9, 0xe5, 0xf5, 0xed, 0xfd, 0xf9, 0xe1, 0xf1:
		c.sbc(c.rd(c.operand(op)))
	case 0x29, 0x25, 0x35, 0x2d, 0x3d, 0x39, 0x21, 0x31:
		c.A &= c.rd(c.operand(op))
		c.nz(c.A)
	case 0x09, 0x05, 0x15, 0x0d, 0x1d, 0x19, 0x01, 0x11:
		c.A |= c.rd(c.operand(op))
		c.nz(c.A)
	case 0x49, 0x45, 0x55, 0x4d, 0x5d, 0x59, 0x41, 0x51:
		c.A ^= c.rd(c.operand(op))
		c.nz(c.A)
	case 0xc9, 0xc5, 0xd5, 0xcd, 0xdd, 0xd9, 0xc1, 0xd1:
		c.cmp(c.A, c.rd(c.operand(op)))
	case 0xe0:
		c.cmp(c.X, c.rd(c.imm()))
	case 0xe4:
		c.cmp(c.X, c.rd(c.zp()))
	case 0xec:
		c.cmp(c.X, c.rd(c.abs()))
	case 0xc0:
		c.cmp(c.Y, c.rd(c.imm()))
	case 0xc4:
		c.cmp(c.Y, c.rd(c.zp()))
	case 0xcc:
		c.cmp(c.Y, c.rd(c.abs()))
	case 0x24:
		c.bit(c.rd(c.zp()))
	case 0x2c:
		c.bit(c.rd(c.abs()))

	// increments
	case 0xe6:
		c.rmw(c.zp(), c.inc)
	case 0xf6:
		c.rmw(c.zpx(), c.inc)
	case 0xee:
		c.rmw(c.abs(), c.inc)
	case 0xfe:
		c.rmw(c.absx(false), c.inc)
	case 0xc6:
		c.rmw(c.zp(), c.dec)
	case 0xd6:
		c.rmw(c.zpx(), c.dec)
	case 0xce:
		c.rmw(c.abs(), c.dec)
	case 0xde:
		c.rmw(c.absx(false), c.dec)
	case 0xe8:
		c.X++
		c.nz(c.X)
	case 0xc8:
		c.Y++
		c.nz(c.Y)
	case 0xca:
		c.X--
		c.nz(c.X)
	case 0x88:
		c.Y--
		c.nz(c.Y)

	// shifts
	case 0x0a:
		c.A = c.asl(c.A)
	case 0x06:
		c.rmw(c.zp(), c.asl)
	case 0x16:
		c.rmw(c.zpx(), c.asl)
	case 0x0e:
		c.rmw(c.abs(), c.asl)
	case 0x1e:
		c.rmw(c.absx(false), c.asl)
	case 0x4a:
		c.A = c.lsr(c.A)
	case 0x46:
		c.rmw(c.zp(), c.lsr)
	case 0x56:
		c.rmw(c.zpx(), c.lsr)
	case 0x4e:
		c.rmw(c.abs(), c.lsr)
	case 0x5e:
		c.rmw(c.absx(false), c.lsr)
	case 0x2a:
		c.A = c.rol(c.A)
	case 0x26:
		c.rmw(c.zp(), c.rol)
	case 0x36:
		c.rmw(c.zpx(), c.rol)
	case 0x2e:
		c.rmw(c.abs(), c.rol)
	case 0x3e:
		c.rmw(c.absx(false), c.rol)
	case 0x6a:
		c.A = c.ror(c.A)
	case 0x66:
		c.rmw(c.zp(), c.ror)
	case 0x76:
		c.rmw(c.zpx(), c.ror)
	case 0x6e:
		c.rmw(c.abs(), c.ror)
	case 0x7e:
		c.rmw(c.absx(false), c.ror)

	// jumps
	case 0x4c:
		c.PC = c.rd16(c.PC)
	case 0x6c:
		c.PC = c.rd16bug(c.rd16(c.PC))
	case 0x20:
		t := c.rd16(c.PC)
		r := c.PC + 1
		c.push(byte(r >> 8))
		c.push(byte(r))
		c.PC = t
	case 0x60:
		lo := c.pop()
		hi := c.pop()
		c.PC = (uint16(hi)<<8 | uint16(lo)) + 1
	case 0x40:
		c.P = c.pop()&^FlagB | FlagU
		lo := c.pop()
		hi := c.pop()
		c.PC = uint16(hi)<<8 | uint16(lo)
	case 0x00:
		c.PC++
		c.Cycles -= 7 // interrupt adds them
		c.interrupt(0xfffe, true)

	// branches
	case 0x10:
		c.branch(c.P&FlagN == 0)
	case 0x30:
		c.branch(c.P&FlagN != 0)
	case 0x50:
		c.branch(c.P&FlagV == 0)
	case 0x70:
		c.branch(c.P&FlagV != 0)
	case 0x90:
		c.branch(c.P&FlagC == 0)
	case 0xb0:
		c.branch(c.P&FlagC != 0)
	case 0xd0:
		c.branch(c.P&FlagZ == 0)
	case 0xf0:
		c.branch(c.P&FlagZ != 0)

	// flags
	case 0x18:
		c.P &^= FlagC
	case 0x38:
		c.P |= FlagC
	case 0x58:
		c.P &^= FlagI
	case 0x78:
		c.P |= FlagI
	case 0xb8:
		c.P &^= FlagV
	case 0xd8:
		c.P &^= FlagD
	case 0xf8:
		c.P |= FlagD
	case 0xea:

	default:
		c.Bad++
		c.PC += uint16(badLen[op&0x1f]) - 1
	}
}

// badLen is the length of undocumented opcodes by their low five bits.
var badLen = [32]byte{
	1, 2, 1, 2, 2, 2, 2, 2, 1, 2, 1, 2, 3, 3, 3, 3,
	2, 2, 1, 2, 2, 2, 2, 2, 1, 3, 1, 3, 3, 3, 3, 3,
}

// operand gives the address for the ALU group (op & 0x1f: 09 imm, 05 zp,
// 15 zp,x, 0d abs, 1d abs,x, 19 abs,y, 01 (zp,x), 11 (zp),y).
func (c *CPU) operand(op byte) uint16 {
	switch op & 0x1f {
	case 0x09:
		return c.imm()
	case 0x05:
		return c.zp()
	case 0x15:
		return c.zpx()
	case 0x0d:
		return c.abs()
	case 0x1d:
		return c.absx(true)
	case 0x19:
		return c.absy(true)
	case 0x01:
		return c.indx()
	default:
		return c.indy(true)
	}
}

func (c *CPU) inc(v byte) byte { v++; c.nz(v); return v }
func (c *CPU) dec(v byte) byte { v--; c.nz(v); return v }
