// Package gpl16250 emulates the VTech MobiGo and MobiGo 2: a Generalplus
// GPL16250-class system-on-chip with an unSP 2.0 processor.
//
// This package is a Go port of the machine code of the MobiGo2Emulator
// project (C++, GPL-2.0-or-later), whose processor interpreter in turn draws on
// MAME's unSP core by Segher Boessenkool, Ryan Holtz and David Haywood. Like
// the rest of Hopper it is distributed under the GNU General Public License,
// version 2 or (at your option) any later version.
package gpl16250

import (
	"fmt"
	"math/bits"
)

const (
	addrMask = 0x3fffff // unSP 22-bit word address

	flagN = 0x0200
	flagZ = 0x0100
	flagS = 0x0080
	flagC = 0x0040
)

// Register numbers. 8 to 15 are the extended registers of unSP 2.0.
const (
	rSP = iota
	rR1
	rR2
	rR3
	rR4
	rBP
	rSR
	rPC
)

// CPU is the unSP 2.0 interpreter.
type CPU struct {
	bus *Bus

	R   [16]uint32
	Sec [4]uint32 // the second register bank (R1-R4)
	SS  uint32
	MDS uint32

	EnableIRQ, EnableFIQ, FIRMove uint32
	SB, AQ, FRA, BNK, INE, PRI    uint32

	Halted, InIRQ, InFIQ   bool
	SuppressInterruptCheck bool

	Insns     uint64
	CurrentOp uint16

	// LenientALU treats the undefined ALU operations as doing nothing instead
	// of stopping (the reference emulator's --allow-invalid-alu-nop).
	LenientALU bool

	// Fault, when not nil, is why the processor stopped (an unknown opcode).
	Fault error
}

func newCPU(b *Bus) *CPU {
	c := &CPU{bus: b, FIRMove: 1, PRI: 8}
	return c
}

// ResetCore puts the processor in its reset state, starting at start.
func (c *CPU) ResetCore(start uint32) {
	*c = CPU{bus: c.bus, Insns: c.Insns}
	c.FIRMove = 1
	c.PRI = 8
	c.R[rSP] = 0x6fff
	c.R[rSR] = (start >> 16) & 0x3f
	c.R[rPC] = uint32(uint16(start))
}

// LPC is the full 22-bit program counter.
func (c *CPU) LPC() uint32 { return ((c.R[rSR] & 0x3f) << 16) | (c.R[rPC] & 0xffff) }

func (c *CPU) lregI(reg int) uint32 { return ((c.R[rSR] << 6) & 0x3f0000) | (c.R[reg] & 0xffff) }

func (c *CPU) read16(a uint32) uint16     { return c.bus.Read(a) }
func (c *CPU) write16(a uint32, v uint16) { c.bus.Write(a, v) }

func (c *CPU) read8(byteAddr uint32) uint8 {
	w := c.read16((byteAddr >> 1) & addrMask)
	if byteAddr&1 != 0 {
		return uint8(w >> 8)
	}
	return uint8(w)
}

func (c *CPU) write8(byteAddr uint32, v uint8) {
	wa := (byteAddr >> 1) & addrMask
	old := c.read16(wa)
	var next uint16
	if byteAddr&1 != 0 {
		next = old&0x00ff | uint16(v)<<8
	} else {
		next = old&0xff00 | uint16(v)
	}
	c.write16(wa, next)
}

func (c *CPU) addLPC(off int32) {
	next := uint32(int32(c.LPC())+off) & addrMask
	c.R[rPC] = uint32(uint16(next))
	c.R[rSR] = c.R[rSR]&0xffc0 | (next>>16)&0x3f
}

func (c *CPU) fetch() uint16 {
	op := c.bus.ReadCode(c.LPC())
	c.addLPC(1)
	return op
}

func (c *CPU) updateNZ(v uint32) {
	c.R[rSR] &^= flagN | flagZ
	if v&0x8000 != 0 {
		c.R[rSR] |= flagN
	}
	if uint16(v) == 0 {
		c.R[rSR] |= flagZ
	}
}

func (c *CPU) updateNZSC(v uint32, a, b uint16) {
	c.R[rSR] &^= flagN | flagZ | flagS | flagC
	if (v>>16)&1 != uint32((a^b)>>15)&1 {
		c.R[rSR] |= flagS
	}
	if v&0x8000 != 0 {
		c.R[rSR] |= flagN
	}
	if uint16(v) == 0 {
		c.R[rSR] |= flagZ
	}
	if v&0x10000 != 0 {
		c.R[rSR] |= flagC
	}
}

func (c *CPU) stackAddress(reg uint32) uint32 { return (c.SS&0x3f)<<16 | reg&0xffff }

func (c *CPU) setStackAddress(addr uint32, reg *uint32) {
	addr &= addrMask
	c.SS = (addr >> 16) & 0x3f
	*reg = uint32(uint16(addr))
}

func (c *CPU) push(v uint32, reg *uint32) {
	addr := c.stackAddress(*reg)
	c.write16(addr, uint16(v))
	c.setStackAddress(addr-1, reg)
}

func (c *CPU) pop(reg *uint32) uint16 {
	addr := (c.stackAddress(*reg) + 1) & addrMask
	c.setStackAddress(addr, reg)
	return c.read16(addr)
}

func (c *CPU) getDS() uint16   { return uint16((c.R[rSR] >> 10) & 0x3f) }
func (c *CPU) setDS(ds uint32) { c.R[rSR] = c.R[rSR]&0x03ff | (ds&0x3f)<<10 }

func (c *CPU) getFR() uint16 {
	return uint16(c.AQ<<14 | c.BNK<<13 | c.FRA<<12 | c.FIRMove<<11 | (c.SB&0xf)<<7 |
		c.EnableFIQ<<6 | c.EnableIRQ<<5 | c.INE<<4 | c.PRI&0xf)
}

func (c *CPU) swapBank() {
	for i := 0; i < 4; i++ {
		c.R[rR1+i], c.Sec[i] = c.Sec[i], c.R[rR1+i]
	}
}

func (c *CPU) setFR(fr uint32) {
	c.AQ = (fr >> 14) & 1
	old := c.BNK
	c.BNK = (fr >> 13) & 1
	if c.BNK != old {
		c.swapBank()
	}
	c.FRA = (fr >> 12) & 1
	c.FIRMove = (fr >> 11) & 1
	c.SB = (fr >> 7) & 0xf
	c.EnableFIQ = (fr >> 6) & 1
	c.EnableIRQ = (fr >> 5) & 1
	c.INE = (fr >> 4) & 1
	c.PRI = fr & 0xf
}

// errUnknown stops the processor; the panic is caught in Step.
type errUnknown struct{ msg string }

func (c *CPU) unknown(op uint16) {
	panic(errUnknown{fmt.Sprintf("unknown unSP instruction %04x at %06x (sp=%x r1=%x r2=%x r3=%x r4=%x bp=%x sr=%x)",
		op, (c.LPC()-1)&addrMask, c.R[rSP], c.R[rR1], c.R[rR2], c.R[rR3], c.R[rR4], c.R[rBP], c.R[rSR])})
}

func b2u(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

func (c *CPU) carry() uint32 { return b2u(c.R[rSR]&flagC != 0) }

// alu performs an ALU operation; it reports whether the result is written back.
func (c *CPU) alu(op uint8, res *uint32, a, b uint16, store uint32, flags bool) bool {
	A, B := uint32(a), uint32(b)
	switch op {
	case 0x0:
		*res = A + B
		if flags {
			c.updateNZSC(*res, a, b)
		}
		return true
	case 0x1:
		*res = A + B + c.carry()
		if flags {
			c.updateNZSC(*res, a, b)
		}
		return true
	case 0x2:
		*res = A + uint32(^b) + 1
		if flags {
			c.updateNZSC(*res, a, ^b)
		}
		return true
	case 0x3:
		*res = A + uint32(^b) + c.carry()
		if flags {
			c.updateNZSC(*res, a, ^b)
		}
		return true
	case 0x4:
		*res = A + uint32(^b) + 1
		if flags {
			c.updateNZSC(*res, a, ^b)
		}
		return false
	case 0x6:
		*res = uint32(uint16(-int16(b)))
		if flags {
			c.updateNZ(*res)
		}
		return true
	case 0x8:
		*res = A ^ B
		if flags {
			c.updateNZ(*res)
		}
		return true
	case 0x9:
		*res = B
		if flags {
			c.updateNZ(*res)
		}
		return true
	case 0xa:
		*res = A | B
		if flags {
			c.updateNZ(*res)
		}
		return true
	case 0xb:
		*res = A & B
		if flags {
			c.updateNZ(*res)
		}
		return true
	case 0xc:
		*res = A & B
		if flags {
			c.updateNZ(*res)
		}
		return false
	case 0xd:
		c.write16(store, a)
		return false
	}
	if c.LenientALU {
		return false
	}
	c.unknown(c.CurrentOp)
	return false
}

func (c *CPU) jumpCondition(op uint16) bool {
	sr := c.R[rSR]
	cf, z, s, n := sr&flagC != 0, sr&flagZ != 0, sr&flagS != 0, sr&flagN != 0
	switch (op >> 12) & 0xf {
	case 0:
		return !cf
	case 1:
		return cf
	case 2:
		return !s
	case 3:
		return s
	case 4:
		return !z
	case 5:
		return z
	case 6:
		return !n
	case 7:
		return n
	case 8:
		return sr&(flagZ|flagC) != flagC
	case 9:
		return sr&(flagZ|flagC) == flagC
	case 10:
		return z || s
	case 11:
		return !z && !s
	case 12:
		return n == s
	case 13:
		return n != s
	case 14:
		return true
	}
	c.unknown(op)
	return false
}

func (c *CPU) execJump(op uint16) bool {
	dir := (op >> 6) & 7
	imm := int32(op & 0x3f)
	take := c.jumpCondition(op)
	if take {
		if dir == 0 {
			c.addLPC(imm)
		} else {
			c.addLPC(-imm)
		}
	}
	return take
}

func (c *CPU) setZFromBit(v uint32, off uint8) {
	if v&(1<<off) != 0 {
		c.R[rSR] &^= flagZ
	} else {
		c.R[rSR] |= flagZ
	}
}

func (c *CPU) bitopReg(op uint16) {
	bitop := (op >> 4) & 3
	rd := (op >> 9) & 7
	var off uint8
	if op&0x40 != 0 {
		off = uint8(op & 0xf)
	} else {
		off = uint8(c.R[op&7] & 0xf)
	}
	c.setZFromBit(c.R[rd], off)
	switch bitop {
	case 1:
		c.R[rd] |= 1 << off
	case 2:
		c.R[rd] &^= 1 << off
	case 3:
		c.R[rd] ^= 1 << off
	}
}

func (c *CPU) bitopMem(op uint16, useDS, immOffset bool) {
	bitop := (op >> 4) & 3
	rd := (op >> 9) & 7
	var off uint8
	if immOffset {
		off = uint8(op & 0xf)
	} else {
		off = uint8(c.R[op&7] & 0xf)
	}
	addr := c.R[rd] & 0xffff
	if useDS {
		addr |= uint32(c.getDS()) << 16
	}
	c.bitopAt(addr, bitop, off)
}

func (c *CPU) bitopAt(addr uint32, bitop uint16, off uint8) {
	orig := c.read16(addr)
	c.setZFromBit(uint32(orig), off)
	switch bitop {
	case 1:
		c.write16(addr, orig|1<<off)
	case 2:
		c.write16(addr, orig&^(1<<off))
	case 3:
		c.write16(addr, orig^1<<off)
	}
}

func (c *CPU) execExxx(op uint16) {
	switch {
	case op&0xf1c8 == 0xe000 || op&0xf1c0 == 0xe040:
		c.bitopReg(op)
		return
	case op&0xf1c0 == 0xe180:
		c.bitopMem(op, false, true)
		return
	case op&0xf1c0 == 0xe1c0:
		c.bitopMem(op, true, true)
		return
	case op&0xf1c8 == 0xe100:
		c.bitopMem(op, false, false)
		return
	case op&0xf1c8 == 0xe140:
		c.bitopMem(op, true, false)
		return
	case op&0xf1f8 == 0xe008:
		a, b := (op>>9)&7, op&7
		v := uint32(uint16(c.R[a])) * uint32(uint16(c.R[b]))
		c.R[rR4] = uint32(uint16(v >> 16))
		c.R[rR3] = uint32(uint16(v))
		return
	case op&0xf180 == 0xe080:
		c.execMuls(op)
		return
	case op&0xf188 == 0xe108:
		rd, rs, sh := (op>>9)&7, op&7, (op>>4)&7
		count := c.R[rs] & 0x1f
		x := uint16(c.R[rd])
		switch sh {
		case 0:
			c.R[rd] = uint32(uint16(int32(int16(x)) >> count))
			return
		case 2:
			c.R[rd] = uint32(uint16(uint32(x) << count))
			return
		case 4:
			c.R[rd] = uint32(uint16(uint32(x) >> count))
			return
		case 1:
			v := uint32(int32(int16(x))) << 16 >> count
			c.R[rR3] |= uint32(uint16(v))
			c.R[rR4] = uint32(uint16(v >> 16))
			return
		case 3:
			v := uint32(x) << count
			c.R[rR3] = uint32(uint16(v))
			c.R[rR4] |= uint32(uint16(v >> 16))
			return
		case 5:
			v := uint32(x) << 16 >> count
			c.R[rR3] |= uint32(uint16(v))
			c.R[rR4] = uint32(uint16(v >> 16))
			return
		}
		c.unknown(op)
	}
	c.unknown(op)
}

func (c *CPU) execMuls(op uint16) {
	rd, rs := (op>>9)&7, op&7
	rdSigned := (op>>8)&1 != 0
	rsSigned := (op>>12)&1 != 0
	count := uint32((op >> 3) & 0xf)
	if count == 0 {
		count = 16
	}
	var acc int64
	rdBase := uint32(uint16(c.R[rd]))
	rsBase := uint32(uint16(c.R[rs]))
	for i := uint32(0); i < count; i++ {
		rdAddr := uint32(uint16(rdBase + i))
		rsAddr := uint32(uint16(rsBase + i))
		ra, rb := c.read16(rdAddr), c.read16(rsAddr)
		a, b := int64(ra), int64(rb)
		if rdSigned {
			a = int64(int16(ra))
		}
		if rsSigned {
			b = int64(int16(rb))
		}
		prod := a * b
		if c.FRA != 0 {
			prod <<= 1
		}
		acc += prod
		if c.FIRMove != 0 {
			c.write16(rdAddr, c.read16(uint32(uint16(rdAddr+1))))
		}
	}
	c.R[rd] = uint32(uint16(rdBase + count))
	c.R[rs] = uint32(uint16(rsBase + count))
	c.R[rR3] = uint32(uint16(acc))
	c.R[rR4] = uint32(uint16(uint64(acc) >> 16))
	c.SB = 0
	c.R[rSR] &^= flagS
	if acc < -2147483648 || acc > 2147483647 {
		c.R[rSR] |= flagS
	}
}

func extReg(bits uint16) int { return int((bits>>9)&7 | (bits>>5)&8) }

func (c *CPU) execExtended(op uint16) {
	x := c.fetch()
	group := (x >> 4) & 0x1f
	aluop := uint8(x >> 12)
	switch {
	case group == 0x00 || group == 0x10:
		rb, ra := int(x&0xf), extReg(x)
		var res uint32
		if c.alu(aluop, &res, uint16(c.R[ra]), uint16(c.R[rb]), c.R[ra], ra != rPC) {
			c.R[ra] = uint32(uint16(res))
		}
		return
	case group == 0x02:
		rb := int(x & 0xf)
		size := (x >> 12) & 7
		rx := uint8((x >> 9) & 7)
		if size == 0 {
			size = 8
		}
		if x&0x8000 != 0 {
			for ; size > 0; size-- {
				c.push(c.R[int(rx&7)+8], &c.R[rb])
				rx--
			}
		} else {
			for ; size > 0; size-- {
				rx++
				c.R[int(rx&7)+8] = uint32(c.pop(&c.R[rb]))
			}
		}
		return
	case group == 0x04 || group == 0x14 || group == 0x06 || group == 0x16 || group == 0x07 || group == 0x17:
		imm := c.fetch()
		rb, ra := int(x&0xf), extReg(x)
		var res uint32
		store := uint32(imm)
		b, cc := uint16(c.R[rb]), imm
		if group == 0x06 || group == 0x16 {
			cc = c.read16(uint32(imm))
		}
		if group == 0x07 || group == 0x17 {
			b, cc = uint16(c.R[ra]), uint16(c.R[rb])
		}
		if c.alu(aluop, &res, b, cc, store, ra != rPC) {
			if group == 0x07 || group == 0x17 {
				c.write16(uint32(imm), uint16(res))
			} else {
				c.R[ra] = uint32(uint16(res))
			}
		}
		return
	case group >= 0x08 && group <= 0x0b:
		ry, rx := int(x&7)+8, int((x>>9)&7)+8
		useDS := (x>>5)&1 != 0
		form := (x >> 3) & 3
		if form == 3 {
			c.R[ry] = uint32(uint16(c.R[ry] + 1))
			if c.R[ry] == 0 && useDS {
				c.R[rSR] += 0x0400
			}
		}
		addr := c.R[ry] & 0xffff
		if useDS {
			addr = c.lregI(ry)
		}
		var rhs uint16
		if aluop != 0x0d {
			rhs = c.read16(addr)
		}
		if form == 1 {
			c.R[ry] = uint32(uint16(c.R[ry] - 1))
			if c.R[ry] == 0xffff && useDS {
				c.R[rSR] -= 0x0400
			}
		} else if form == 2 {
			c.R[ry] = uint32(uint16(c.R[ry] + 1))
			if c.R[ry] == 0 && useDS {
				c.R[rSR] += 0x0400
			}
		}
		var res uint32
		if c.alu(aluop, &res, uint16(c.R[rx]), rhs, addr, true) {
			c.R[rx] = uint32(uint16(res))
		}
		return
	case group >= 0x18 && group <= 0x1b:
		rx := int((x>>9)&7) + 8
		var res uint32
		if c.alu(aluop, &res, uint16(c.R[rx]), x&0x3f, 0, true) {
			c.R[rx] = uint32(uint16(res))
		}
		return
	case group >= 0x0c && group <= 0x0f:
		rx := int((x>>9)&7) + 8
		addr := (c.stackAddress(c.R[rBP]) + uint32(x&0x3f)) & addrMask
		var res uint32
		if c.alu(aluop, &res, uint16(c.R[rx]), c.read16(addr), addr, true) {
			c.R[rx] = uint32(uint16(res))
		}
		return
	case group >= 0x1c && group <= 0x1f:
		rx := int((x>>9)&7) + 8
		addr := uint32(x & 0x3f)
		var res uint32
		if c.alu(aluop, &res, uint16(c.R[rx]), c.read16(addr), addr, true) {
			c.R[rx] = uint32(uint16(res))
		}
		return
	}
	c.unknown(op)
}

func (c *CPU) execFxxx(op uint16) {
	switch {
	case op&0xffc0 == 0xfe00:
		c.setDS(uint32(op & 0x3f))
		return
	case op&0xfff8 == 0xf000:
		c.R[rR3] = c.MDS
		return
	case op&0xfff8 == 0xf008:
		c.MDS = c.R[rR3]
		return
	case op&0xfff8 == 0xf010:
		c.R[op&7] = c.SS
		return
	case op&0xfff8 == 0xf018:
		c.SS = c.R[op&7] & 0x3f
		return
	case op&0xf1f8 == 0xf020:
		c.R[op&7] = uint32(c.getDS())
		return
	case op&0xf1f8 == 0xf028:
		c.setDS(c.R[op&7])
		return
	case op&0xf1f8 == 0xf030:
		c.R[op&7] = uint32(c.getFR())
		return
	case op&0xf1f8 == 0xf038:
		c.setFR(c.R[op&7])
		return
	case op&0xf3c0 == 0xf240:
		bitop := (op >> 4) & 3
		off := uint8(op & 0x0f)
		imm := c.fetch()
		addr := uint32(imm)
		if op&0x0400 != 0 {
			addr |= uint32(c.getDS()) << 16
		}
		c.bitopAt(addr, bitop, off)
		return
	case op&0xf3c0 == 0xf040:
		dst := c.fetch()
		c.push(c.R[rPC], &c.R[rSP])
		c.push(c.R[rSR], &c.R[rSP])
		c.R[rPC] = uint32(dst)
		c.R[rSR] = c.R[rSR]&0xffc0 | uint32(op&0x3f)
		return
	case op&0xffc0 == 0xfe80:
		dst := c.fetch()
		c.R[rPC] = uint32(dst)
		c.R[rSR] = c.R[rSR]&0xffc0 | uint32(op&0x3f)
		return
	case op&0xffc0 == 0xfec0:
		c.R[rPC] = c.R[rR3]
		c.R[rSR] = c.R[rSR]&0xffc0 | c.R[rR4]&0x3f
		return
	case op == 0xff80:
		c.execExtended(op)
		return
	}

	group := (op >> 6) & 7
	if op&0x0080 != 0 { // MULS (bits 8 and 12 say which side is signed)
		c.execMuls(op)
		return
	}
	if group == 0 || group == 4 {
		a, b := (op>>9)&7, op&7
		ra, rb := uint32(uint16(c.R[a])), uint32(uint16(c.R[b]))
		v := ra * rb
		if group == 0 && c.R[b]&0x8000 != 0 {
			v -= ra << 16
		}
		if group == 4 {
			if c.R[b]&0x8000 != 0 {
				v -= ra << 16
			}
			if c.R[a]&0x8000 != 0 {
				v -= rb << 16
			}
		}
		c.R[rR4] = uint32(uint16(v >> 16))
		c.R[rR3] = uint32(uint16(v))
		return
	}
	if group == 5 {
		switch op & 0xf1ff {
		case 0xf140:
			c.EnableIRQ, c.EnableFIQ = 0, 0
			return
		case 0xf141:
			c.EnableIRQ, c.EnableFIQ = 1, 0
			return
		case 0xf142:
			c.EnableIRQ, c.EnableFIQ = 0, 1
			return
		case 0xf143:
			c.EnableIRQ, c.EnableFIQ = 1, 1
			return
		case 0xf144:
			c.FIRMove = 1
			return
		case 0xf145:
			c.FIRMove = 0
			return
		case 0xf146:
			c.FRA = 0
			return
		case 0xf147:
			c.FRA = 1
			return
		case 0xf148:
			c.EnableIRQ = 0
			return
		case 0xf149:
			c.EnableIRQ = 1
			return
		case 0xf14c:
			c.EnableFIQ = 0
			return
		case 0xf14e:
			c.EnableFIQ = 1
			return
		case 0xf14a:
			if c.BNK != 0 {
				c.swapBank()
			}
			c.BNK = 0
			return
		case 0xf14b:
			if c.BNK == 0 {
				c.swapBank()
			}
			c.BNK = 1
			return
		case 0xf14d:
			c.INE = 0
			return
		case 0xf14f:
			c.INE = 1
			return
		}
		switch op & 0xf167 {
		case 0xf161:
			addr := c.R[rR3]&0xffff | (c.R[rR4]&0x3f)<<16
			c.push(c.R[rPC], &c.R[rSP])
			c.push(c.R[rSR], &c.R[rSP])
			c.R[rPC] = uint32(uint16(addr))
			c.R[rSR] = c.R[rSR]&0xffc0 | (addr>>16)&0x3f
			return
		case 0xf162:
			c.execDivs()
			return
		case 0xf163:
			c.execDivq()
			return
		case 0xf164:
			v := uint16(c.R[rR4])
			if v&0x8000 != 0 {
				c.R[rR2] = uint32(bits.LeadingZeros16(^v) - 1)
			} else {
				c.R[rR2] = uint32(bits.LeadingZeros16(v) - 1)
			}
			return
		case 0xf165:
			return
		case 0xf160:
			c.softwareBreak()
			return
		}
	}
	c.unknown(op)
}

func (c *CPU) execDivs() {
	c.AQ = ((c.R[rR4] ^ c.R[rR2]) >> 15) & 1
	mr := (c.R[rR4]<<16|c.R[rR3])<<1 | c.AQ
	c.R[rR4] = uint32(uint16(mr >> 16))
	c.R[rR3] = uint32(uint16(mr))
}

func (c *CPU) execDivq() {
	divisor := uint16(c.R[rR2])
	var partial uint16
	if c.AQ != 0 {
		partial = uint16(c.R[rR4] + uint32(divisor))
	} else {
		partial = uint16(c.R[rR4] - uint32(divisor))
	}
	c.AQ = uint32((partial^divisor)>>15) & 1
	mr := (uint32(partial)<<16|c.R[rR3])<<1 | (c.AQ ^ 1)
	c.R[rR4] = uint32(uint16(mr >> 16))
	c.R[rR3] = uint32(uint16(mr))
}

func (c *CPU) softwareBreak() {
	c.push(c.R[rPC], &c.R[rSP])
	c.push(c.R[rSR], &c.R[rSP])
	c.R[rPC] = uint32(c.read16(0x00fff5))
	c.R[rSR] = 0
}

func (c *CPU) pendingIRQLine() int {
	b := c.bus
	switch {
	case b.audioIRQ0Asserted():
		return 0
	case b.adcIRQ1Asserted():
		return 1
	case b.dmaIRQ3Asserted() || b.usbIRQ3Asserted():
		return 3
	case b.timerIRQ4Asserted():
		return 4
	case b.videoIRQAsserted():
		return 5
	case b.irq6Asserted():
		return 6
	}
	return -1
}

func (c *CPU) serviceIRQ(line int) {
	vector := c.read16(0x00fff8 + uint32(line))
	c.push(c.R[rPC], &c.R[rSP])
	c.push(c.R[rSR], &c.R[rSP])
	if c.INE != 0 {
		c.push(uint32(c.getFR()), &c.R[rSP])
	}
	c.InIRQ = true
	if c.INE != 0 {
		c.PRI = uint32(line)
	}
	c.R[rPC] = uint32(vector)
	c.R[rSR] = 0
	c.SuppressInterruptCheck = true
}

func (c *CPU) serviceFIQ() {
	vector := c.read16(0x00fff6)
	c.push(c.R[rPC], &c.R[rSP])
	c.push(c.R[rSR], &c.R[rSP])
	if c.INE != 0 {
		c.push(uint32(c.getFR()), &c.R[rSP])
	}
	c.InFIQ = true
	c.R[rPC] = uint32(vector)
	c.R[rSR] = 0
	c.SuppressInterruptCheck = true
}

func (c *CPU) maybeServiceInterrupts() {
	if c.SuppressInterruptCheck {
		c.SuppressInterruptCheck = false
		return
	}
	b := c.bus
	if !b.irq.ok {
		b.irq.ok, b.irq.fiq, b.irq.line = true, b.fastFIQ(), b.fastIRQLine()
	}
	if c.EnableFIQ != 0 && !c.InFIQ && b.irq.fiq {
		c.serviceFIQ()
		return
	}
	if c.InFIQ {
		return
	}
	if c.EnableIRQ == 0 || (c.InIRQ && c.INE == 0) || c.PRI == 0 {
		return
	}
	if irq := b.irq.line; irq >= 0 && (c.PRI == 8 || uint32(irq) < c.PRI) {
		c.serviceIRQ(irq)
	}
}

// cycleTable holds each opcode's cycles; 0 marks the two whose count
// depends on the outcome (conditional jumps and RETI).
var cycleTable = func() (t [65536]uint8) {
	for op := 0; op < 65536; op++ {
		o := uint16(op)
		op0, opa, op1 := (o>>12)&0xf, (o>>9)&7, (o>>6)&7
		if (op0 < 0xf && opa == 7 && op1 < 2) || o == 0x9a98 {
			continue
		}
		t[op] = uint8(instructionCycles(o, false, false))
	}
	return
}()

func instructionCycles(op uint16, jumpTaken, preINE bool) uint64 {
	op0, opa, op1 := (op>>12)&0xf, (op>>9)&7, (op>>6)&7
	switch {
	case op0 < 0xf && opa == 7 && op1 < 2:
		if jumpTaken {
			return 6
		}
		return 3
	case op&0xf3c0 == 0xf040:
		return 13
	case op&0xffc0 == 0xfe80:
		return 7
	case op&0xffc0 == 0xfec0:
		return 6
	case op&0xf167 == 0xf161:
		return 12
	case op&0xf167 == 0xf163:
		return 3
	case op == 0x9a90:
		return 11
	case op == 0x9a98:
		if preINE {
			return 14
		}
		return 11
	case op&0xf167 == 0xf165:
		return 3
	}
	return 2
}

func (c *CPU) execRemaining(op uint16) {
	op0 := uint8((op >> 12) & 0xf)
	opa := int((op >> 9) & 7)
	op1 := (op >> 6) & 7
	opn := uint32((op >> 3) & 7)
	opb := int(op & 7)
	lower := uint8(op1<<4) | op0

	if op&0xf800 == 0x5000 || op&0xf800 == 0x5800 {
		rd := rR1 + int((op>>9)&3)
		word := op&0x0100 != 0
		store := op&0x0800 != 0
		byteAddr := c.stackAddress(c.R[rBP])<<1 + uint32(op&0x3f)
		if store {
			c.write8(byteAddr, uint8(c.R[rd]))
			if word {
				c.write8(byteAddr+1, uint8(c.R[rd]>>8))
			}
		} else {
			if word {
				c.R[rd] = uint32(c.read8(byteAddr)) | uint32(c.read8(byteAddr+1))<<8
			} else {
				c.R[rd] = uint32(c.read8(byteAddr))
			}
			c.updateNZ(c.R[rd])
		}
		return
	}

	if lower == 0x2d { // PUSH
		src := uint8(opa)
		for count := opn; count > 0; count-- {
			c.push(c.R[src&15], &c.R[opb])
			src--
		}
		return
	}
	if lower == 0x29 { // POP, RETF, RETI
		if op == 0x9a98 {
			if c.INE != 0 {
				c.setFR(uint32(c.pop(&c.R[rSP])))
			}
			c.R[rSR] = uint32(c.pop(&c.R[rSP]))
			c.R[rPC] = uint32(c.pop(&c.R[rSP]))
			if c.InFIQ {
				c.InFIQ = false
			} else if c.InIRQ {
				c.InIRQ = false
			}
			c.SuppressInterruptCheck = true
			return
		}
		pcBefore := (c.LPC() - 1) & addrMask
		fromMBA := op == 0x9a90 && c.bus.mbaEntryReturnStack(c.stackAddress(c.R[opb]))
		dst := uint8(opa)
		for count := opn; count > 0; count-- {
			dst++
			c.R[dst&15] = uint32(c.pop(&c.R[opb]))
		}
		if fromMBA {
			c.bus.noteMBAApplicationReturn(c.LPC())
		}
		if op == 0x9a90 && pcBefore == 0x03a19b {
			if c.InFIQ {
				c.InFIQ = false
			} else if c.InIRQ {
				c.InIRQ = false
			}
			c.SuppressInterruptCheck = true
		}
		return
	}

	lhs, rhs := uint16(c.R[opa]), uint16(0)
	var store uint32
	switch op1 {
	case 0:
		store = (c.stackAddress(c.R[rBP]) + uint32(op&0x3f)) & addrMask
		if op0 != 0x0d {
			rhs = c.read16(store)
		}
	case 1:
		rhs = op & 0x3f
	case 3:
		useDS := opn&4 != 0
		form := opn & 3
		if form == 3 {
			c.R[opb] = uint32(uint16(c.R[opb] + 1))
			if useDS && c.R[opb] == 0 {
				c.R[rSR] += 0x0400
			}
		}
		store = c.R[opb] & 0xffff
		if useDS {
			store = c.lregI(opb)
		}
		if op0 != 0x0d {
			rhs = c.read16(store)
		}
		if form == 1 {
			c.R[opb] = uint32(uint16(c.R[opb] - 1))
			if useDS && c.R[opb] == 0xffff {
				c.R[rSR] -= 0x0400
			}
		} else if form == 2 {
			c.R[opb] = uint32(uint16(c.R[opb] + 1))
			if useDS && c.R[opb] == 0 {
				c.R[rSR] += 0x0400
			}
		}
	case 4:
		switch opn {
		case 0:
			rhs = uint16(c.R[opb])
		case 1:
			lhs = uint16(c.R[opb])
			rhs = c.fetch()
		case 2:
			lhs = uint16(c.R[opb])
			store = uint32(c.fetch())
			if op0 != 0x0d {
				rhs = c.read16(store)
			}
		case 3:
			rhs = lhs
			lhs = uint16(c.R[opb])
			store = uint32(c.fetch())
		default:
			sh := uint32(uint16(c.R[opb]))<<4 | c.SB&0xf
			if sh&0x80000 != 0 {
				sh |= 0xf00000
			}
			sh >>= opn - 3
			c.SB = sh & 0xf
			rhs = uint16(sh >> 4)
		}
	case 5:
		if opn&4 != 0 {
			sh := (uint32(uint16(c.R[opb]))<<4 | c.SB&0xf) >> (opn - 3)
			c.SB = sh & 0xf
			rhs = uint16(sh >> 4)
		} else {
			sh := ((c.SB&0xf)<<16 | uint32(uint16(c.R[opb]))) << (opn + 1)
			c.SB = (sh >> 16) & 0xf
			rhs = uint16(sh)
		}
	case 6:
		sh := ((c.SB&0xf)<<16|uint32(uint16(c.R[opb])))<<4 | c.SB&0xf
		if opn&4 != 0 {
			sh >>= opn - 3
			c.SB = sh & 0xf
		} else {
			sh <<= opn + 1
			c.SB = (sh >> 20) & 0xf
		}
		rhs = uint16(sh >> 4)
	case 7:
		store = uint32(op & 0x3f)
		if op0 != 0x0d {
			rhs = c.read16(store)
		}
	default:
		c.unknown(op)
	}
	var res uint32
	if c.alu(op0, &res, lhs, rhs, store, opa != rPC) {
		c.R[opa] = uint32(uint16(res))
	}
}

// catch turns an unknown-instruction panic into c.Fault; use it deferred.
func (c *CPU) catch() {
	if r := recover(); r != nil {
		if e, ok := r.(errUnknown); ok {
			c.Halted = true
			c.Fault = fmt.Errorf("%s", e.msg)
			return
		}
		panic(r)
	}
}

func (c *CPU) step() {
	c.maybeServiceInterrupts()
	b := c.bus
	pc0 := c.LPC()
	if b.mbaAppHandoffPending || b.mbaWatchdogHandoffPending {
		b.maybeBeginMBAApplication(pc0, c.stackAddress(c.R[rSP]))
		b.maybeArmMBAWatchdogHandoff(pc0, c.stackAddress(c.R[rSP]))
	}
	op := c.fetch()
	c.CurrentOp = op
	op0, opa, op1 := (op>>12)&0xf, (op>>9)&7, (op>>6)&7
	preINE := c.INE != 0
	jump := false
	switch {
	case op0 == 0xf:
		c.execFxxx(op)
	case op == 0xee41:
		c.execExxx(op)
	case op0 < 0xf && opa == 7 && op1 < 2:
		jump = c.execJump(op)
	case op0 == 0xe:
		c.execExxx(op)
	default:
		c.execRemaining(op)
	}
	c.Insns++
	if n := cycleTable[op]; n != 0 {
		b.Cycles += uint64(n)
	} else {
		b.Cycles += instructionCycles(op, jump, preINE)
	}
	if b.nextPeriodicEventCycles == 0 || b.Cycles >= b.nextPeriodicEventCycles {
		b.updatePeriodicEvents(false)
	}
}

// FR returns the flag register.
func (c *CPU) FR() uint16 { return c.getFR() }

