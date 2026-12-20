package snes

// SPC is the sound module's SPC700 processor, written from public
// documentation of its instruction set.
type SPC struct {
	A, X, Y, SP byte
	PC          uint16
	PSW         byte
	Sleep       bool
	Bad         uint64
}

const (
	fC = 0x01
	fZ = 0x02
	fI = 0x04
	fH = 0x08
	fB = 0x10
	fP = 0x20
	fV = 0x40
	fN = 0x80
)

var spcCycles [256]byte

func init() {
	for op := 0; op < 256; op++ {
		lo, hi := op&0x0F, op>>4
		odd := hi&1 != 0
		var c byte
		switch lo {
		case 0:
			c = 2
		case 1:
			c = 8
		case 2:
			c = 4
		case 3:
			c = 5
		case 4:
			c = 3
			if odd {
				c = 4
			}
		case 5:
			c = 4
			if odd {
				c = 5
			}
		case 6:
			c = 3
			if odd {
				c = 5
			}
		case 7:
			c = 6
		case 8:
			c = 2
			if odd {
				c = 5
			}
		case 9:
			c = 6
			if odd {
				c = 5
			}
		case 0xA:
			c = 5
		case 0xB:
			c = 4
			if odd {
				c = 5
			}
		case 0xC:
			c = 5
			if odd {
				c = 2
			}
		case 0xD:
			c = 2
			if !odd {
				c = 4
			}
		case 0xE:
			c = 4
		case 0xF:
			c = 5
		}
		spcCycles[op] = c
	}
	for op, c := range map[int]byte{
		0xA0: 3, 0xC0: 3, 0x4A: 4, 0x6A: 4, 0xAA: 4, 0xCA: 6, 0xEA: 5,
		0x1A: 6, 0x3A: 6, 0x5A: 4, 0x7A: 5, 0x9A: 5, 0xBA: 5, 0xDA: 5, 0xFA: 5,
		0x8B: 4, 0xAB: 4, 0xCB: 4, 0xEB: 3, 0xFB: 4,
		0x8C: 5, 0xAC: 5, 0xCC: 5, 0xEC: 4,
		0x8D: 2, 0x9D: 2, 0xAD: 2, 0xBD: 2, 0xCD: 2, 0xDD: 2, 0xED: 3, 0xFD: 2,
		0x0E: 6, 0x1E: 4, 0x2E: 5, 0x3E: 3, 0x4E: 6, 0x5E: 4, 0x6E: 5, 0x7E: 3,
		0x8E: 4, 0x9E: 12, 0xAE: 4, 0xBE: 3, 0xCE: 4, 0xDE: 6, 0xEE: 4, 0xFE: 4,
		0x0F: 8, 0x1F: 6, 0x2F: 4, 0x3F: 8, 0x4F: 6, 0x5F: 3, 0x6F: 5, 0x7F: 6,
		0x8F: 5, 0x9F: 5, 0xAF: 4, 0xBF: 4, 0xCF: 9, 0xDF: 3, 0xEF: 3, 0xFF: 3,
		0xC4: 4, 0xC5: 5, 0xC6: 4, 0xC7: 7, 0xC9: 5, 0xD4: 5, 0xD5: 6, 0xD6: 6, 0xD7: 7,
		0xD8: 4, 0xD9: 5, 0xE9: 4, 0xF8: 3, 0xF9: 4, 0x69: 6, 0x79: 5,
	} {
		spcCycles[op] = c
	}
}

// spc700 runs one instruction on the APU; it returns the cycles taken.
func (a *APU) step() int {
	s := &a.cpu
	if s.Sleep {
		return 2
	}
	if a.iplHLE() {
		return 2
	}
	op := a.fetch()
	cyc := int(spcCycles[op])
	extra := a.exec(op)
	return cyc + extra
}

func (a *APU) fetch() byte {
	v := a.read(a.cpu.PC)
	a.cpu.PC++
	return v
}

func (a *APU) fetch16() uint16 { lo := a.fetch(); return uint16(lo) | uint16(a.fetch())<<8 }

func (a *APU) dpAddr(o byte) uint16 {
	if a.cpu.PSW&fP != 0 {
		return 0x100 | uint16(o)
	}
	return uint16(o)
}

func (a *APU) rd16dp(o byte) uint16 {
	return uint16(a.read(a.dpAddr(o))) | uint16(a.read(a.dpAddr(o+1)))<<8
}

func (a *APU) push(v byte) { a.write(0x100|uint16(a.cpu.SP), v); a.cpu.SP-- }
func (a *APU) pop() byte   { a.cpu.SP++; return a.read(0x100 | uint16(a.cpu.SP)) }

func (a *APU) nz(v byte) {
	a.cpu.PSW &^= fN | fZ
	a.cpu.PSW |= v & fN
	if v == 0 {
		a.cpu.PSW |= fZ
	}
}

func (a *APU) setF(f byte, on bool) {
	if on {
		a.cpu.PSW |= f
	} else {
		a.cpu.PSW &^= f
	}
}

func (a *APU) adc(x, y byte) byte {
	c := uint16(a.cpu.PSW & fC)
	r := uint16(x) + uint16(y) + c
	a.setF(fC, r > 0xFF)
	a.setF(fV, ^(x^y)&(x^byte(r))&0x80 != 0)
	a.setF(fH, (x&0x0F)+(y&0x0F)+byte(c) > 0x0F)
	a.nz(byte(r))
	return byte(r)
}

func (a *APU) sbc(x, y byte) byte { return a.adc(x, ^y) }

func (a *APU) cmp(x, y byte) {
	r := uint16(x) - uint16(y)
	a.setF(fC, x >= y)
	a.nz(byte(r))
}

func (a *APU) or(x, y byte) byte  { r := x | y; a.nz(r); return r }
func (a *APU) and(x, y byte) byte { r := x & y; a.nz(r); return r }
func (a *APU) eor(x, y byte) byte { r := x ^ y; a.nz(r); return r }

func (a *APU) asl(v byte) byte {
	a.setF(fC, v&0x80 != 0)
	v <<= 1
	a.nz(v)
	return v
}

func (a *APU) lsr(v byte) byte {
	a.setF(fC, v&1 != 0)
	v >>= 1
	a.nz(v)
	return v
}

func (a *APU) rol(v byte) byte {
	c := a.cpu.PSW & fC
	a.setF(fC, v&0x80 != 0)
	v = v<<1 | c
	a.nz(v)
	return v
}

func (a *APU) ror(v byte) byte {
	c := a.cpu.PSW & fC
	a.setF(fC, v&1 != 0)
	v = v>>1 | c<<7
	a.nz(v)
	return v
}

func (a *APU) branch(cond bool) int {
	o := int8(a.fetch())
	if cond {
		a.cpu.PC = uint16(int(a.cpu.PC) + int(o))
		return 2
	}
	return 0
}

// operand addresses for the eight-column ALU block (x4..x9 columns)
func (a *APU) aluOperand(op byte) (uint16, bool) { // ok false: immediate in the return value
	s := &a.cpu
	odd := op&0x10 != 0
	switch op & 0x0F {
	case 4:
		o := a.fetch()
		if odd {
			o += s.X
		}
		return a.dpAddr(o), true
	case 5:
		addr := a.fetch16()
		if odd {
			addr += uint16(s.X)
		}
		return addr, true
	case 6:
		if odd {
			return a.fetch16() + uint16(s.Y), true
		}
		return a.dpAddr(s.X), true
	case 7:
		o := a.fetch()
		if odd {
			return a.rd16dp(o) + uint16(s.Y), true
		}
		return a.rd16dp(o + s.X), true
	case 8:
		return uint16(a.fetch()), false
	}
	return 0, false
}

func (a *APU) exec(op byte) int {
	s := &a.cpu
	lo, hi := op&0x0F, op>>4
	// the ALU block: OR AND EOR CMP ADC SBC on A (columns 4-8)
	if lo >= 4 && lo <= 8 && hi <= 0xB && !(lo == 8 && hi&1 != 0) {
		addr, mem := a.aluOperand(op)
		var v byte
		if mem {
			v = a.read(addr)
		} else {
			v = byte(addr)
		}
		switch hi >> 1 {
		case 0:
			s.A = a.or(s.A, v)
		case 1:
			s.A = a.and(s.A, v)
		case 2:
			s.A = a.eor(s.A, v)
		case 3:
			a.cmp(s.A, v)
		case 4:
			s.A = a.adc(s.A, v)
		case 5:
			s.A = a.sbc(s.A, v)
		}
		return 0
	}
	// memory-to-memory ALU forms: x9 (dd,ds / (X),(Y)) and odd x8 (d,#i)
	if hi <= 0xB && (lo == 9 || (lo == 8 && hi&1 != 0)) {
		var dst uint16
		var v byte
		switch {
		case lo == 8:
			v = a.fetch()
			dst = a.dpAddr(a.fetch())
		case hi&1 == 0:
			v = a.read(a.dpAddr(a.fetch()))
			dst = a.dpAddr(a.fetch())
		default:
			v = a.read(a.dpAddr(s.Y))
			dst = a.dpAddr(s.X)
		}
		d := a.read(dst)
		switch hi >> 1 {
		case 0:
			a.write(dst, a.or(d, v))
		case 1:
			a.write(dst, a.and(d, v))
		case 2:
			a.write(dst, a.eor(d, v))
		case 3:
			a.cmp(d, v)
		case 4:
			a.write(dst, a.adc(d, v))
		case 5:
			a.write(dst, a.sbc(d, v))
		}
		return 0
	}
	// TCALL, SET1/CLR1, BBS/BBC
	switch lo {
	case 1:
		a.push(byte(s.PC >> 8))
		a.push(byte(s.PC))
		v := 0xFFDE - uint16(hi)*2
		s.PC = uint16(a.read(v)) | uint16(a.read(v+1))<<8
		return 0
	case 2:
		d := a.dpAddr(a.fetch())
		bit := byte(1) << (hi >> 1)
		if hi&1 == 0 {
			a.write(d, a.read(d)|bit)
		} else {
			a.write(d, a.read(d)&^bit)
		}
		return 0
	case 3:
		d := a.dpAddr(a.fetch())
		bit := byte(1) << (hi >> 1)
		set := a.read(d)&bit != 0
		if hi&1 == 0 {
			return a.branch(set)
		}
		return a.branch(!set)
	}
	switch op {
	case 0x00:
	case 0xEF, 0xFF:
		s.Sleep = true
	// branches
	case 0x10:
		return a.branch(s.PSW&fN == 0)
	case 0x30:
		return a.branch(s.PSW&fN != 0)
	case 0x50:
		return a.branch(s.PSW&fV == 0)
	case 0x70:
		return a.branch(s.PSW&fV != 0)
	case 0x90:
		return a.branch(s.PSW&fC == 0)
	case 0xB0:
		return a.branch(s.PSW&fC != 0)
	case 0xD0:
		return a.branch(s.PSW&fZ == 0)
	case 0xF0:
		return a.branch(s.PSW&fZ != 0)
	case 0x2F:
		a.branch(true)
	// flags
	case 0x20:
		s.PSW &^= fP
	case 0x40:
		s.PSW |= fP
	case 0x60:
		s.PSW &^= fC
	case 0x80:
		s.PSW |= fC
	case 0xA0:
		s.PSW |= fI
	case 0xC0:
		s.PSW &^= fI
	case 0xE0:
		s.PSW &^= fV | fH
	case 0xED:
		s.PSW ^= fC
	// shifts and increments in memory
	case 0x0B, 0x1B, 0x2B, 0x3B, 0x4B, 0x5B, 0x6B, 0x7B, 0x8B, 0x9B, 0xAB, 0xBB:
		o := a.fetch()
		if hi&1 != 0 {
			o += s.X
		}
		d := a.dpAddr(o)
		a.write(d, a.shiftOp(hi>>1, a.read(d)))
	case 0x0C, 0x2C, 0x4C, 0x6C, 0x8C, 0xAC:
		d := a.fetch16()
		a.write(d, a.shiftOp(hi>>1, a.read(d)))
	case 0x1C:
		s.A = a.asl(s.A)
	case 0x3C:
		s.A = a.rol(s.A)
	case 0x5C:
		s.A = a.lsr(s.A)
	case 0x7C:
		s.A = a.ror(s.A)
	case 0x9C:
		s.A--
		a.nz(s.A)
	case 0xBC:
		s.A++
		a.nz(s.A)
	case 0x1D:
		s.X--
		a.nz(s.X)
	case 0x3D:
		s.X++
		a.nz(s.X)
	case 0xDC:
		s.Y--
		a.nz(s.Y)
	case 0xFC:
		s.Y++
		a.nz(s.Y)
	case 0x0E, 0x4E: // TSET1 / TCLR1
		d := a.fetch16()
		v := a.read(d)
		a.nz(s.A - v)
		if op == 0x0E {
			a.write(d, v|s.A)
		} else {
			a.write(d, v&^s.A)
		}
	// bit operations on m.b
	case 0x0A, 0x2A, 0x4A, 0x6A, 0x8A, 0xAA, 0xCA, 0xEA:
		w := a.fetch16()
		addr, bit := w&0x1FFF, w>>13
		v := a.read(addr)>>bit&1 != 0
		c := s.PSW&fC != 0
		switch op {
		case 0x0A:
			a.setF(fC, c || v)
		case 0x2A:
			a.setF(fC, c || !v)
		case 0x4A:
			a.setF(fC, c && v)
		case 0x6A:
			a.setF(fC, c && !v)
		case 0x8A:
			a.setF(fC, c != v)
		case 0xAA:
			a.setF(fC, v)
		case 0xCA:
			m := a.read(addr)
			if c {
				m |= 1 << bit
			} else {
				m &^= 1 << bit
			}
			a.write(addr, m)
		case 0xEA:
			a.write(addr, a.read(addr)^1<<bit)
		}
	// 16-bit
	case 0x1A, 0x3A: // DECW / INCW
		o := a.fetch()
		v := a.rd16dp(o)
		if op == 0x1A {
			v--
		} else {
			v++
		}
		a.write(a.dpAddr(o), byte(v))
		a.write(a.dpAddr(o+1), byte(v>>8))
		a.nz16(v)
	case 0x5A: // CMPW
		v := a.rd16dp(a.fetch())
		ya := uint16(s.Y)<<8 | uint16(s.A)
		a.setF(fC, ya >= v)
		a.nz16(ya - v)
	case 0x7A, 0x9A: // ADDW / SUBW
		v := a.rd16dp(a.fetch())
		ya := uint16(s.Y)<<8 | uint16(s.A)
		var r uint32
		if op == 0x7A {
			r = uint32(ya) + uint32(v)
			a.setF(fC, r > 0xFFFF)
			a.setF(fV, ^(ya^v)&(ya^uint16(r))&0x8000 != 0)
			a.setF(fH, (ya&0x0FFF)+(v&0x0FFF) > 0x0FFF)
		} else {
			r = uint32(ya) - uint32(v)
			a.setF(fC, ya >= v)
			a.setF(fV, (ya^v)&(ya^uint16(r))&0x8000 != 0)
			a.setF(fH, ya&0x0FFF >= v&0x0FFF)
		}
		s.A, s.Y = byte(r), byte(r>>8)
		a.nz16(uint16(r))
	case 0xBA: // MOVW YA,d
		v := a.rd16dp(a.fetch())
		s.A, s.Y = byte(v), byte(v>>8)
		a.nz16(v)
	case 0xDA: // MOVW d,YA
		o := a.fetch()
		a.write(a.dpAddr(o), s.A)
		a.write(a.dpAddr(o+1), s.Y)
	case 0xCF: // MUL YA
		r := uint16(s.Y) * uint16(s.A)
		s.A, s.Y = byte(r), byte(r>>8)
		a.nz(s.Y)
	case 0x9E: // DIV YA,X
		ya := uint32(s.Y)<<8 | uint32(s.A)
		x := uint32(s.X)
		a.setF(fH, s.Y&0x0F >= s.X&0x0F)
		a.setF(fV, uint32(s.Y) >= x)
		if uint32(s.Y) < x<<1 {
			if x == 0 {
				s.A, s.Y = 0xFF, byte(ya>>8)
			} else {
				s.A, s.Y = byte(ya/x), byte(ya%x)
			}
		} else {
			// the hardware's algorithm for quotients over 511
			q := 255 - (ya-x<<9)/(256-x)
			r := x + (ya-x<<9)%(256-x)
			s.A, s.Y = byte(q), byte(r)
		}
		a.nz(s.A)
	case 0x9F: // XCN
		s.A = s.A>>4 | s.A<<4
		a.nz(s.A)
	case 0xDF: // DAA
		if s.PSW&fC != 0 || s.A > 0x99 {
			s.A += 0x60
			s.PSW |= fC
		}
		if s.PSW&fH != 0 || s.A&0x0F > 9 {
			s.A += 6
		}
		a.nz(s.A)
	case 0xBE: // DAS
		if s.PSW&fC == 0 || s.A > 0x99 {
			s.A -= 0x60
			s.PSW &^= fC
		}
		if s.PSW&fH == 0 || s.A&0x0F > 9 {
			s.A -= 6
		}
		a.nz(s.A)
	// compares of X and Y
	case 0x1E:
		a.cmp(s.X, a.read(a.fetch16()))
	case 0x3E:
		a.cmp(s.X, a.read(a.dpAddr(a.fetch())))
	case 0xC8:
		a.cmp(s.X, a.fetch())
	case 0x5E:
		a.cmp(s.Y, a.read(a.fetch16()))
	case 0x7E:
		a.cmp(s.Y, a.read(a.dpAddr(a.fetch())))
	case 0xAD:
		a.cmp(s.Y, a.fetch())
	// stack
	case 0x0D:
		a.push(s.PSW)
	case 0x2D:
		a.push(s.A)
	case 0x4D:
		a.push(s.X)
	case 0x6D:
		a.push(s.Y)
	case 0x8E:
		s.PSW = a.pop()
	case 0xAE:
		s.A = a.pop()
	case 0xCE:
		s.X = a.pop()
	case 0xEE:
		s.Y = a.pop()
	// jumps
	case 0x5F:
		s.PC = a.fetch16()
	case 0x1F:
		t := a.fetch16() + uint16(s.X)
		s.PC = uint16(a.read(t)) | uint16(a.read(t+1))<<8
	case 0x3F:
		t := a.fetch16()
		a.push(byte(s.PC >> 8))
		a.push(byte(s.PC))
		s.PC = t
	case 0x4F:
		t := 0xFF00 | uint16(a.fetch())
		a.push(byte(s.PC >> 8))
		a.push(byte(s.PC))
		s.PC = t
	case 0x6F:
		lo := a.pop()
		s.PC = uint16(lo) | uint16(a.pop())<<8
	case 0x7F:
		s.PSW = a.pop()
		lo := a.pop()
		s.PC = uint16(lo) | uint16(a.pop())<<8
	case 0x0F:
		a.push(byte(s.PC >> 8))
		a.push(byte(s.PC))
		a.push(s.PSW)
		s.PSW = s.PSW&^fI | fB
		s.PC = uint16(a.read(0xFFDE)) | uint16(a.read(0xFFDF))<<8
	case 0x2E: // CBNE d,r
		v := a.read(a.dpAddr(a.fetch()))
		return a.branch(s.A != v)
	case 0xDE: // CBNE d+X,r
		v := a.read(a.dpAddr(a.fetch() + s.X))
		return a.branch(s.A != v)
	case 0x6E: // DBNZ d,r
		d := a.dpAddr(a.fetch())
		v := a.read(d) - 1
		a.write(d, v)
		return a.branch(v != 0)
	case 0xFE: // DBNZ Y,r
		s.Y--
		return a.branch(s.Y != 0)
	// moves
	case 0x5D:
		s.X = s.A
		a.nz(s.X)
	case 0x7D:
		s.A = s.X
		a.nz(s.A)
	case 0xDD:
		s.A = s.Y
		a.nz(s.A)
	case 0xFD:
		s.Y = s.A
		a.nz(s.Y)
	case 0x9D:
		s.X = s.SP
		a.nz(s.X)
	case 0xBD:
		s.SP = s.X
	case 0x8D:
		s.Y = a.fetch()
		a.nz(s.Y)
	case 0xCD:
		s.X = a.fetch()
		a.nz(s.X)
	case 0xE8:
		s.A = a.fetch()
		a.nz(s.A)
	case 0xE4:
		s.A = a.read(a.dpAddr(a.fetch()))
		a.nz(s.A)
	case 0xF4:
		s.A = a.read(a.dpAddr(a.fetch() + s.X))
		a.nz(s.A)
	case 0xE5:
		s.A = a.read(a.fetch16())
		a.nz(s.A)
	case 0xF5:
		s.A = a.read(a.fetch16() + uint16(s.X))
		a.nz(s.A)
	case 0xF6:
		s.A = a.read(a.fetch16() + uint16(s.Y))
		a.nz(s.A)
	case 0xE6:
		s.A = a.read(a.dpAddr(s.X))
		a.nz(s.A)
	case 0xBF:
		s.A = a.read(a.dpAddr(s.X))
		s.X++
		a.nz(s.A)
	case 0xE7:
		s.A = a.read(a.rd16dp(a.fetch() + s.X))
		a.nz(s.A)
	case 0xF7:
		s.A = a.read(a.rd16dp(a.fetch()) + uint16(s.Y))
		a.nz(s.A)
	case 0xF8:
		s.X = a.read(a.dpAddr(a.fetch()))
		a.nz(s.X)
	case 0xF9:
		s.X = a.read(a.dpAddr(a.fetch() + s.Y))
		a.nz(s.X)
	case 0xE9:
		s.X = a.read(a.fetch16())
		a.nz(s.X)
	case 0xEB:
		s.Y = a.read(a.dpAddr(a.fetch()))
		a.nz(s.Y)
	case 0xFB:
		s.Y = a.read(a.dpAddr(a.fetch() + s.X))
		a.nz(s.Y)
	case 0xEC:
		s.Y = a.read(a.fetch16())
		a.nz(s.Y)
	case 0xC4:
		a.write(a.dpAddr(a.fetch()), s.A)
	case 0xD4:
		a.write(a.dpAddr(a.fetch()+s.X), s.A)
	case 0xC5:
		a.write(a.fetch16(), s.A)
	case 0xD5:
		a.write(a.fetch16()+uint16(s.X), s.A)
	case 0xD6:
		a.write(a.fetch16()+uint16(s.Y), s.A)
	case 0xC6:
		a.write(a.dpAddr(s.X), s.A)
	case 0xAF:
		a.write(a.dpAddr(s.X), s.A)
		s.X++
	case 0xC7:
		a.write(a.rd16dp(a.fetch()+s.X), s.A)
	case 0xD7:
		a.write(a.rd16dp(a.fetch())+uint16(s.Y), s.A)
	case 0xD8:
		a.write(a.dpAddr(a.fetch()), s.X)
	case 0xD9:
		a.write(a.dpAddr(a.fetch()+s.Y), s.X)
	case 0xC9:
		a.write(a.fetch16(), s.X)
	case 0xCB:
		a.write(a.dpAddr(a.fetch()), s.Y)
	case 0xDB:
		a.write(a.dpAddr(a.fetch()+s.X), s.Y)
	case 0xCC:
		a.write(a.fetch16(), s.Y)
	case 0xFA: // MOV dd,ds
		v := a.read(a.dpAddr(a.fetch()))
		a.write(a.dpAddr(a.fetch()), v)
	case 0x8F: // MOV d,#i
		v := a.fetch()
		a.write(a.dpAddr(a.fetch()), v)
	default:
		s.Bad++
	}
	return 0
}

func (a *APU) nz16(v uint16) {
	a.cpu.PSW &^= fN | fZ
	if v&0x8000 != 0 {
		a.cpu.PSW |= fN
	}
	if v == 0 {
		a.cpu.PSW |= fZ
	}
}

// shiftOp runs the read-modify-write op of a column-B/C row pair.
func (a *APU) shiftOp(row byte, v byte) byte {
	switch row {
	case 0:
		return a.asl(v)
	case 1:
		return a.rol(v)
	case 2:
		return a.lsr(v)
	case 3:
		return a.ror(v)
	case 4:
		v--
		a.nz(v)
		return v
	case 5:
		v++
		a.nz(v)
		return v
	}
	return v
}
