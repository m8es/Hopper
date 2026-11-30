// Package unsp interprets the SunPlus u'nSP 16-bit processor (instruction
// set 1.0/1.1, as in the SPG2xx TV-game chips).
package unsp

import "fmt"

// Register indices.
const (
	SP = iota
	R1
	R2
	R3
	R4
	BP
	SR
	PC
)

// Status register flags.
const (
	FlagC = 0x0040
	FlagS = 0x0080
	FlagZ = 0x0100
	FlagN = 0x0200
)

// Bus is the 22-bit word-addressed memory the processor sees.
type Bus interface {
	Read(addr uint32) uint16
	Write(addr uint32, v uint16)
}

type CPU struct {
	R         [8]uint16
	SB        uint32    // shift buffer (4 bits)
	SavedSB   [3]uint32 // shift buffer of normal code, IRQ and FIQ: each level has its own
	IRQEnable bool
	FIQEnable bool
	InIRQ     bool
	InFIQ     bool
	IRQLines  uint8 // pending IRQ0..7
	FIQLine   bool
	Cycles    uint64
	Insns     uint64
	FIRMove   bool
	afterRETI bool // no interrupt is taken right after RETI
	Bus       Bus
	Unknown   func(pc uint32, op uint16) // called for an instruction that is not implemented
	Hist      *[64]uint32                // debugging: when set, the addresses of the last instructions
	HistN     int
}

func (c *CPU) Reset() {
	c.R = [8]uint16{}
	c.R[PC] = c.Bus.Read(0xfff7)
	c.IRQEnable, c.FIQEnable, c.InIRQ, c.InFIQ = false, false, false, false
	c.SB = 0
}

// LPC is the full 22-bit program counter.
func (c *CPU) LPC() uint32 { return uint32(c.R[SR]&0x3f)<<16 | uint32(c.R[PC]) }

func (c *CPU) setLPC(v uint32) {
	c.R[PC] = uint16(v)
	c.R[SR] = c.R[SR]&^0x3f | uint16(v>>16&0x3f)
}

func (c *CPU) fetch() uint16 {
	l := c.LPC()
	v := c.Bus.Read(l)
	c.setLPC(l + 1)
	return v
}

func (c *CPU) push(v uint16, reg int) {
	c.Bus.Write(uint32(c.R[reg]), v)
	c.R[reg]--
}

func (c *CPU) pop(reg int) uint16 {
	c.R[reg]++
	return c.Bus.Read(uint32(c.R[reg]))
}

func (c *CPU) ds() uint32 { return uint32(c.R[SR] >> 10) }

func (c *CPU) setNZ(v uint32) {
	sr := c.R[SR] &^ (FlagN | FlagZ)
	if v&0x8000 != 0 {
		sr |= FlagN
	}
	if v&0xffff == 0 {
		sr |= FlagZ
	}
	c.R[SR] = sr
}

// setNZSC sets all four flags from an addition a + b + carry (subtraction
// is addition of the complement). S is the true sign of the result.
func (c *CPU) setNZSC(lres uint32, a, b uint16, cin uint32) {
	sr := c.R[SR] &^ (FlagN | FlagZ | FlagS | FlagC)
	if lres&0x8000 != 0 {
		sr |= FlagN
	}
	if lres&0xffff == 0 {
		sr |= FlagZ
	}
	if lres > 0xffff {
		sr |= FlagC
	}
	if int32(int16(a))+int32(int16(b))+int32(cin) < 0 {
		sr |= FlagS
	}
	c.R[SR] = sr
}

func (c *CPU) cond(n uint16) bool {
	sr := c.R[SR]
	cf, sf, zf, nf := sr&FlagC != 0, sr&FlagS != 0, sr&FlagZ != 0, sr&FlagN != 0
	switch n {
	case 0:
		return !cf
	case 1:
		return cf
	case 2:
		return !sf
	case 3:
		return sf
	case 4:
		return !zf
	case 5:
		return zf
	case 6:
		return !nf
	case 7:
		return nf
	case 8:
		return !cf || zf
	case 9:
		return cf && !zf
	case 10:
		return zf || sf
	case 11:
		return !zf && !sf
	case 12:
		return nf == sf
	case 13:
		return nf != sf
	}
	return true
}

// interrupt enters a handler through the given vector.
func (c *CPU) interrupt(vector uint32) {
	c.push(c.R[PC], SP)
	c.push(c.R[SR], SP)
	c.R[PC] = c.Bus.Read(vector)
	c.R[SR] = 0
	c.Cycles += 10
}

// Step runs one instruction (or takes one interrupt).
func (c *CPU) Step() {
	skip := c.afterRETI
	c.afterRETI = false
	if !skip && c.FIQLine && c.FIQEnable && !c.InFIQ {
		lvl := 0
		if c.InIRQ {
			lvl = 1
		}
		c.SavedSB[lvl], c.SB = c.SB, c.SavedSB[2]
		c.InFIQ = true
		c.interrupt(0xfff6)
		return
	}
	if !skip && c.IRQLines != 0 && c.IRQEnable && !c.InIRQ && !c.InFIQ {
		for i := uint32(0); i < 8; i++ {
			if c.IRQLines&(1<<i) != 0 {
				c.SavedSB[0], c.SB = c.SB, c.SavedSB[1]
				c.InIRQ = true
				c.interrupt(0xfff8 + i)
				return
			}
		}
	}
	pc0 := c.LPC()
	if c.Hist != nil {
		c.Hist[c.HistN&63] = pc0
		c.HistN++
	}
	op := c.fetch()
	c.Insns++
	c.Cycles += 5
	op0 := op >> 12
	opA := int(op >> 9 & 7)
	op1 := op >> 6 & 7
	opN := op >> 3 & 7
	opB := int(op & 7)
	imm := uint32(op & 0x3f)

	if op0 < 0xf && opA == 7 && op1 < 2 { // conditional jumps
		if op0 == 0xe || c.cond(op0) {
			if op1 == 0 {
				c.setLPC(c.LPC() + imm)
			} else {
				c.setLPC(c.LPC() - imm)
			}
			c.Cycles += 2
		}
		return
	}
	if op0 == 0xe { // multiply, bit and shift forms of later unSP versions: nothing on 1.0
		return
	}
	if op1 == 2 && op0 == 0xd { // PUSH
		r := opA
		for n := opN; n > 0; n-- {
			c.push(c.R[r&7], opB)
			r--
		}
		return
	}
	if op1 == 2 && op0 == 0x9 { // POP, RETF, RETI
		if op == 0x9a98 {
			c.R[SR] = c.pop(SP)
			c.R[PC] = c.pop(SP)
			c.afterRETI = true
			if c.InFIQ {
				c.InFIQ = false
				lvl := 0
				if c.InIRQ {
					lvl = 1
				}
				c.SavedSB[2], c.SB = c.SB, c.SavedSB[lvl]
			} else if c.InIRQ {
				c.InIRQ = false
				c.SavedSB[1], c.SB = c.SB, c.SavedSB[0]
			}
			return
		}
		r := opA
		for n := opN; n > 0; n-- {
			r++
			c.R[r&7] = c.pop(opB)
		}
		return
	}
	if op0 == 0xf {
		switch op1 {
		case 0, 4: // MR = rA * rB, unsigned x signed (0) or signed x signed (4)
			if opN == 1 && opA != 7 {
				a, b := uint32(c.R[opA]), uint32(c.R[opB])
				l := a * b
				if b&0x8000 != 0 {
					l -= a << 16
				}
				if op1 == 4 && a&0x8000 != 0 {
					l -= b << 16
				}
				c.R[R4], c.R[R3] = uint16(l>>16), uint16(l)
				c.Cycles += 7
				return
			}
		case 1: // CALL far
			if opA&1 == 0 {
				t := c.fetch()
				c.push(c.R[PC], SP)
				c.push(c.R[SR], SP)
				c.R[PC] = t
				c.R[SR] = c.R[SR]&^0x3f | uint16(imm)
				c.Cycles += 4
				return
			}
		case 2: // GOTO far
			if opA == 7 {
				t := c.fetch()
				c.R[PC] = t
				c.R[SR] = c.R[SR]&^0x3f | uint16(imm)
				return
			}
		case 6, 7: // MULS.ss [rA], [rB], n: a sum of n signed products into R4:R3
			n := int(opN)
			if op1 == 6 && n == 0 {
				n = 16
			} else if op1 == 7 {
				n += 8
			}
			pd, ps := uint32(c.R[opA]), uint32(c.R[opB])
			var sum int64
			var vals [16]uint16
			for i := 0; i < n; i++ {
				x, y := c.Bus.Read(pd+uint32(i)), c.Bus.Read(ps+uint32(i))
				vals[i] = x
				sum += int64(int16(x)) * int64(int16(y))
			}
			c.SB = 0
			if c.FIRMove { // an FIR filter's delay line moves up one
				for i := n - 1; i >= 1; i-- {
					c.Bus.Write(pd+uint32(i), vals[i-1])
				}
			}
			c.R[opA] += uint16(n)
			c.R[opB] += uint16(n)
			c.R[R4], c.R[R3] = uint16(sum>>16), uint16(sum)
			c.Cycles += uint64(5 + 2*n)
			return
		case 5: // interrupt control
			switch imm {
			case 0x00:
				c.IRQEnable, c.FIQEnable = false, false
			case 0x01:
				c.IRQEnable, c.FIQEnable = true, false
			case 0x02:
				c.IRQEnable, c.FIQEnable = false, true
			case 0x03:
				c.IRQEnable, c.FIQEnable = true, true
			case 0x04:
				c.FIRMove = true
			case 0x05:
				c.FIRMove = false
			case 0x25, 0x2d, 0x35, 0x3d: // NOP
			case 0x08:
				c.IRQEnable = false
			case 0x09:
				c.IRQEnable = true
			case 0x0c:
				c.FIQEnable = false
			case 0x0e:
				c.FIQEnable = true
			default:
				c.unknown(pc0, op)
			}
			return
		}
		c.unknown(pc0, op)
		return
	}

	// General ALU instruction: rA = r0 <op> r1, or a store.
	store := op0 == 0xd
	r0 := c.R[opA]
	var r1 uint16
	var addr uint32
	toMem := false
	switch op1 {
	case 0: // [BP + imm6]
		addr = uint32(c.R[BP] + uint16(imm))
		if !store {
			r1 = c.Bus.Read(addr)
		}
	case 1: // imm6
		r1 = uint16(imm)
	case 3: // [rB] with optional post-decrement, post-increment, pre-increment; D: prefix uses the data segment
		useDS := opN&4 != 0
		ea := func() uint32 {
			if useDS {
				return c.ds()<<16 | uint32(c.R[opB])
			}
			return uint32(c.R[opB])
		}
		bump := func(d int) {
			old := c.R[opB]
			c.R[opB] = old + uint16(d)
			if useDS {
				if d > 0 && c.R[opB] == 0 {
					c.R[SR] += 0x400
				} else if d < 0 && old == 0 {
					c.R[SR] -= 0x400
				}
			}
		}
		switch opN & 3 {
		case 0:
			addr = ea()
		case 1:
			addr = ea()
			bump(-1)
		case 2:
			addr = ea()
			bump(1)
		case 3:
			bump(1)
			addr = ea()
		}
		if !store {
			r1 = c.Bus.Read(addr)
		}
		c.Cycles++
	case 4:
		switch {
		case opN == 0: // register
			r1 = c.R[opB]
		case opN == 1: // rA = rB op imm16
			r0 = c.R[opB]
			r1 = c.fetch()
			c.Cycles++
		case opN == 2: // rA = rB op [addr16]; store: [addr16] = rB
			r0 = c.R[opB]
			addr = uint32(c.fetch())
			if !store {
				r1 = c.Bus.Read(addr)
			}
			c.Cycles += 2
		case opN == 3: // [addr16] = rA op rB
			r0, r1 = c.R[opB], c.R[opA] // [imm16] = rB op rA
			addr = uint32(c.fetch())
			toMem = true
			c.Cycles += 2
		default: // rB ASR n
			sh := uint32(c.R[opB])<<4 | c.SB
			if sh&0x80000 != 0 {
				sh |= 0xf00000
			}
			sh >>= uint(opN - 3)
			c.SB = sh & 0xf
			r1 = uint16(sh >> 4)
		}
	case 5:
		if opN < 4 { // LSL
			sh := (c.SB<<16 | uint32(c.R[opB])) << uint(opN+1)
			c.SB = sh >> 16 & 0xf
			r1 = uint16(sh)
		} else { // LSR
			sh := (uint32(c.R[opB])<<4 | c.SB) >> uint(opN-3)
			c.SB = sh & 0xf
			r1 = uint16(sh >> 4)
		}
	case 6:
		v := (c.SB<<16|uint32(c.R[opB]))<<4 | c.SB
		if opN < 4 { // ROL
			sh := v << uint(opN+1)
			c.SB = sh >> 20 & 0xf
			r1 = uint16(sh >> 4)
		} else { // ROR
			sh := v >> uint(opN-3)
			c.SB = sh & 0xf
			r1 = uint16(sh >> 4)
		}
	case 7: // [imm6]
		addr = imm
		if !store {
			r1 = c.Bus.Read(addr)
		}
	default:
		c.unknown(pc0, op)
		return
	}

	// An instruction whose destination is PC (a computed jump) leaves the flags alone.
	saveSR := c.R[SR]
	keepFlags := opA == PC && !toMem
	var res uint32
	write := true
	switch op0 {
	case 0x0: // ADD
		res = uint32(r0) + uint32(r1)
		c.setNZSC(res, r0, r1, 0)
	case 0x1: // ADC
		ci := uint32(c.R[SR] >> 6 & 1)
		res = uint32(r0) + uint32(r1) + ci
		c.setNZSC(res, r0, r1, ci)
	case 0x2, 0x4: // SUB, CMP
		res = uint32(r0) + uint32(^r1) + 1
		c.setNZSC(res, r0, ^r1, 1)
		write = op0 == 0x2
	case 0x3: // SBC
		ci := uint32(c.R[SR] >> 6 & 1)
		res = uint32(r0) + uint32(^r1) + ci
		c.setNZSC(res, r0, ^r1, ci)
	case 0x6: // NEG
		res = uint32(-r1)
		c.setNZ(res)
	case 0x8: // XOR
		res = uint32(r0 ^ r1)
		c.setNZ(res)
	case 0x9: // LOAD
		res = uint32(r1)
		c.setNZ(res)
	case 0xa: // OR
		res = uint32(r0 | r1)
		c.setNZ(res)
	case 0xb: // AND
		res = uint32(r0 & r1)
		c.setNZ(res)
	case 0xc: // TEST
		c.setNZ(uint32(r0 & r1))
		write = false
	case 0xd: // STORE
		if op1 == 4 && opN <= 1 { // no memory operand in these forms
			c.unknown(pc0, op)
			return
		}
		c.Bus.Write(addr, r0) // r0 is rB in the [addr16] = rB form, rA otherwise
		return
	default:
		c.unknown(pc0, op)
		return
	}
	if keepFlags {
		c.R[SR] = c.R[SR]&^(FlagN|FlagZ|FlagS|FlagC) | saveSR&(FlagN|FlagZ|FlagS|FlagC)
	}
	if !write {
		return
	}
	if toMem {
		c.Bus.Write(addr, uint16(res))
		return
	}
	c.R[opA] = uint16(res)
	if opA == SR {
		// writing SR as a whole is allowed; nothing else to do
	}
}

func (c *CPU) unknown(pc uint32, op uint16) {
	if c.Unknown != nil {
		c.Unknown(pc, op)
	}
}

func (c *CPU) String() string {
	return fmt.Sprintf("pc=%06x sp=%04x r1=%04x r2=%04x r3=%04x r4=%04x bp=%04x sr=%04x irq=%v/%v", c.LPC(), c.R[SP], c.R[R1], c.R[R2], c.R[R3], c.R[R4], c.R[BP], c.R[SR], c.IRQEnable, c.InIRQ)
}
