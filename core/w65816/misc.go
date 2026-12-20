package w65816

// misc runs the instructions outside the accumulator group.
func (c *CPU) misc(op byte) {
	w := !c.m8()
	xw := !c.x8()
	switch op {
	// --- read-modify-write ---
	case 0x06:
		c.rmw(c.dp(), false, c.asl)
	case 0x0A:
		c.rmw(ea{}, true, c.asl)
	case 0x0E:
		c.rmw(c.abs(), false, c.asl)
	case 0x16:
		c.rmw(c.dpIdx(c.X), false, c.asl)
	case 0x1E:
		c.rmw(c.absIdx(c.X, true), false, c.asl)
	case 0x26:
		c.rmw(c.dp(), false, c.rol)
	case 0x2A:
		c.rmw(ea{}, true, c.rol)
	case 0x2E:
		c.rmw(c.abs(), false, c.rol)
	case 0x36:
		c.rmw(c.dpIdx(c.X), false, c.rol)
	case 0x3E:
		c.rmw(c.absIdx(c.X, true), false, c.rol)
	case 0x46:
		c.rmw(c.dp(), false, c.lsr)
	case 0x4A:
		c.rmw(ea{}, true, c.lsr)
	case 0x4E:
		c.rmw(c.abs(), false, c.lsr)
	case 0x56:
		c.rmw(c.dpIdx(c.X), false, c.lsr)
	case 0x5E:
		c.rmw(c.absIdx(c.X, true), false, c.lsr)
	case 0x66:
		c.rmw(c.dp(), false, c.ror)
	case 0x6A:
		c.rmw(ea{}, true, c.ror)
	case 0x6E:
		c.rmw(c.abs(), false, c.ror)
	case 0x76:
		c.rmw(c.dpIdx(c.X), false, c.ror)
	case 0x7E:
		c.rmw(c.absIdx(c.X, true), false, c.ror)
	case 0xC6:
		c.rmw(c.dp(), false, c.dec)
	case 0x3A:
		c.rmw(ea{}, true, c.dec)
	case 0xCE:
		c.rmw(c.abs(), false, c.dec)
	case 0xD6:
		c.rmw(c.dpIdx(c.X), false, c.dec)
	case 0xDE:
		c.rmw(c.absIdx(c.X, true), false, c.dec)
	case 0xE6:
		c.rmw(c.dp(), false, c.inc)
	case 0x1A:
		c.rmw(ea{}, true, c.inc)
	case 0xEE:
		c.rmw(c.abs(), false, c.inc)
	case 0xF6:
		c.rmw(c.dpIdx(c.X), false, c.inc)
	case 0xFE:
		c.rmw(c.absIdx(c.X, true), false, c.inc)
	case 0x04:
		c.rmw(c.dp(), false, c.tsb)
	case 0x0C:
		c.rmw(c.abs(), false, c.tsb)
	case 0x14:
		c.rmw(c.dp(), false, c.trb)
	case 0x1C:
		c.rmw(c.abs(), false, c.trb)

	// --- BIT ---
	case 0x24:
		c.bit(c.read(c.dp(), w), false)
	case 0x2C:
		c.bit(c.read(c.abs(), w), false)
	case 0x34:
		c.bit(c.read(c.dpIdx(c.X), w), false)
	case 0x3C:
		c.bit(c.read(c.absIdx(c.X, false), w), false)

	// --- stores of X, Y and zero ---
	case 0x84:
		c.write(c.dp(), c.Y, xw)
	case 0x86:
		c.write(c.dp(), c.X, xw)
	case 0x8C:
		c.write(c.abs(), c.Y, xw)
	case 0x8E:
		c.write(c.abs(), c.X, xw)
	case 0x94:
		c.write(c.dpIdx(c.X), c.Y, xw)
	case 0x96:
		c.write(c.dpIdx(c.Y), c.X, xw)
	case 0x64:
		c.write(c.dp(), 0, w)
	case 0x74:
		c.write(c.dpIdx(c.X), 0, w)
	case 0x9C:
		c.write(c.abs(), 0, w)
	case 0x9E:
		c.write(c.absIdx(c.X, true), 0, w)

	// --- loads of X and Y ---
	case 0xA0:
		c.setIdx(&c.Y, c.imm(xw))
	case 0xA2:
		c.setIdx(&c.X, c.imm(xw))
	case 0xA4:
		c.loadIdx(&c.Y, c.dp())
	case 0xA6:
		c.loadIdx(&c.X, c.dp())
	case 0xAC:
		c.loadIdx(&c.Y, c.abs())
	case 0xAE:
		c.loadIdx(&c.X, c.abs())
	case 0xB4:
		c.loadIdx(&c.Y, c.dpIdx(c.X))
	case 0xB6:
		c.loadIdx(&c.X, c.dpIdx(c.Y))
	case 0xBC:
		c.loadIdx(&c.Y, c.absIdx(c.X, false))
	case 0xBE:
		c.loadIdx(&c.X, c.absIdx(c.Y, false))

	// --- compares of X and Y ---
	case 0xC0:
		c.cmp(c.Y, c.imm(xw), xw)
	case 0xC4:
		c.cmp(c.Y, c.read(c.dp(), xw), xw)
	case 0xCC:
		c.cmp(c.Y, c.read(c.abs(), xw), xw)
	case 0xE0:
		c.cmp(c.X, c.imm(xw), xw)
	case 0xE4:
		c.cmp(c.X, c.read(c.dp(), xw), xw)
	case 0xEC:
		c.cmp(c.X, c.read(c.abs(), xw), xw)

	// --- increments and decrements of X and Y ---
	case 0xC8:
		c.io()
		c.setIdx(&c.Y, c.Y+1)
	case 0x88:
		c.io()
		c.setIdx(&c.Y, c.Y-1)
	case 0xE8:
		c.io()
		c.setIdx(&c.X, c.X+1)
	case 0xCA:
		c.io()
		c.setIdx(&c.X, c.X-1)

	// --- transfers ---
	case 0xAA:
		c.io()
		c.setIdx(&c.X, c.A)
	case 0xA8:
		c.io()
		c.setIdx(&c.Y, c.A)
	case 0x8A:
		c.toA(c.X)
	case 0x98:
		c.toA(c.Y)
	case 0x9B:
		c.io()
		c.setIdx(&c.Y, c.X)
	case 0xBB:
		c.io()
		c.setIdx(&c.X, c.Y)
	case 0xBA:
		c.io()
		c.setIdx(&c.X, c.S)
	case 0x9A:
		c.io()
		if c.E {
			c.S = 0x0100 | c.X&0xFF
		} else {
			c.S = c.X
		}
	case 0x1B: // TCS
		c.io()
		if c.E {
			c.S = 0x0100 | c.A&0xFF
		} else {
			c.S = c.A
		}
	case 0x3B: // TSC
		c.io()
		c.A = c.S
		c.nz16(c.A)
	case 0x5B: // TCD
		c.io()
		c.D = c.A
		c.nz16(c.D)
	case 0x7B: // TDC
		c.io()
		c.A = c.D
		c.nz16(c.A)
	case 0xEB: // XBA
		c.io()
		c.io()
		c.A = c.A>>8 | c.A<<8
		c.nz8(byte(c.A))

	// --- flags ---
	case 0x18:
		c.io()
		c.P &^= FlagC
	case 0x38:
		c.io()
		c.P |= FlagC
	case 0x58:
		c.io()
		c.P &^= FlagI
	case 0x78:
		c.io()
		c.P |= FlagI
	case 0xB8:
		c.io()
		c.P &^= FlagV
	case 0xD8:
		c.io()
		c.P &^= FlagD
	case 0xF8:
		c.io()
		c.P |= FlagD
	case 0xC2: // REP
		v := c.fetch()
		c.io()
		c.setP(c.P &^ v)
	case 0xE2: // SEP
		v := c.fetch()
		c.io()
		c.setP(c.P | v)
	case 0xFB: // XCE
		c.io()
		carry := c.P&FlagC != 0
		c.setC(c.E)
		c.E = carry
		if c.E {
			c.setP(c.P | FlagM | FlagX)
			c.S = 0x0100 | c.S&0xFF
		}

	// --- stack ---
	case 0x48:
		c.io()
		if w {
			c.push16(c.A)
		} else {
			c.push(byte(c.A))
		}
	case 0xDA:
		c.io()
		if xw {
			c.push16(c.X)
		} else {
			c.push(byte(c.X))
		}
	case 0x5A:
		c.io()
		if xw {
			c.push16(c.Y)
		} else {
			c.push(byte(c.Y))
		}
	case 0x68:
		c.io()
		c.io()
		if w {
			c.setA(c.pull16())
		} else {
			c.setA(uint16(c.pull()))
		}
	case 0xFA:
		c.io()
		c.io()
		if xw {
			c.setIdx(&c.X, c.pull16())
		} else {
			c.setIdx(&c.X, uint16(c.pull()))
		}
	case 0x7A:
		c.io()
		c.io()
		if xw {
			c.setIdx(&c.Y, c.pull16())
		} else {
			c.setIdx(&c.Y, uint16(c.pull()))
		}
	case 0x08:
		c.io()
		p := c.P
		if c.E {
			p |= 0x30
		}
		c.push(p)
	case 0x28:
		c.io()
		c.io()
		c.setP(c.pull())
	case 0x8B:
		c.io()
		c.push(c.DB)
	case 0xAB:
		c.io()
		c.io()
		c.DB = c.pull()
		c.nz8(c.DB)
	case 0x0B:
		c.io()
		c.push16(c.D)
	case 0x2B:
		c.io()
		c.io()
		c.D = c.pull16()
		c.nz16(c.D)
	case 0x4B:
		c.io()
		c.push(c.PB)
	case 0xF4: // PEA
		c.push16(c.fetch16())
	case 0xD4: // PEI
		p := c.dpBase()
		c.push16(c.ptr16(p))
	case 0x62: // PER
		o := c.fetch16()
		c.io()
		c.push16(c.PC + o)

	// --- jumps and calls ---
	case 0x4C:
		c.PC = c.fetch16()
	case 0x5C:
		pc := c.fetch16()
		c.PB = c.fetch()
		c.PC = pc
	case 0x6C:
		p := c.fetch16()
		c.PC = c.ptr16(p)
	case 0x7C:
		p := c.fetch16() + c.X
		c.io()
		c.PC = uint16(c.rd(uint32(c.PB)<<16|uint32(p))) | uint16(c.rd(uint32(c.PB)<<16|uint32(p+1)))<<8
	case 0xDC:
		p := c.fetch16()
		c.PC = c.ptr16(p)
		c.PB = c.rd(uint32(p + 2))
	case 0x20:
		t := c.fetch16()
		c.io()
		c.push16(c.PC - 1)
		c.PC = t
	case 0xFC:
		lo := c.fetch()
		c.push16(c.PC)
		hi := c.fetch()
		p := (uint16(lo) | uint16(hi)<<8) + c.X
		c.io()
		c.PC = uint16(c.rd(uint32(c.PB)<<16|uint32(p))) | uint16(c.rd(uint32(c.PB)<<16|uint32(p+1)))<<8
	case 0x22: // JSL
		t := c.fetch16()
		c.push(c.PB)
		c.io()
		pb := c.fetch()
		c.push16(c.PC - 1)
		c.PC, c.PB = t, pb
	case 0x60:
		c.io()
		c.io()
		c.PC = c.pull16() + 1
		c.io()
	case 0x6B: // RTL
		c.io()
		c.io()
		c.PC = c.pull16() + 1
		c.PB = c.pull()
	case 0x40: // RTI
		c.io()
		c.io()
		c.setP(c.pull())
		c.PC = c.pull16()
		if !c.E {
			c.PB = c.pull()
		}

	// --- branches ---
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
	case 0xB0:
		c.branch(c.P&FlagC != 0)
	case 0xD0:
		c.branch(c.P&FlagZ == 0)
	case 0xF0:
		c.branch(c.P&FlagZ != 0)
	case 0x80:
		c.branch(true)
	case 0x82: // BRL
		o := c.fetch16()
		c.io()
		c.PC += o

	// --- block moves ---
	case 0x44:
		c.blockMove(0xFFFF)
	case 0x54:
		c.blockMove(1)

	// --- the rest ---
	case 0x00:
		c.fetch()
		c.interrupt(0xFFE6, 0xFFFE, true)
	case 0x02:
		c.fetch()
		c.interrupt(0xFFE4, 0xFFF4, false)
	case 0x42: // WDM
		c.fetch()
	case 0xEA:
		c.io()
	case 0xCB:
		c.io()
		c.io()
		c.Waiting = true
	case 0xDB:
		c.Stopped = true
	default:
		c.Bad++
	}
}
