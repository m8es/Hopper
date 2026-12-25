package snes

import "math"

// The Cx4 (Mega Man X2 and X3): Hitachi's HG51B, a 24-bit processor with
// 3 KB of memory of its own that works out turned sprites, lines and
// distances. Its programs are in the cartridge, which it reads a page of 256
// instructions at a time; its table of mathematical constants is computed
// here from the formulas.

const (
	cx4Hz   = 20000000
	cx4Page = 512 // bytes of a program page
	cx4RAM  = 0xC00
)

type cx4 struct {
	ram    [cx4RAM]byte
	gpr    [16]uint32
	a      uint32
	mul    uint64 // 48 bits
	mdr    uint32 // what goes over the bus, and mar where to
	mar    uint32
	romBuf uint32 // the word last read from the table
	ramBuf uint32 // the word being read from or written to the chip's memory
	dpr    uint32
	pc     byte
	pb, p  uint16 // program page, and the one a far jump goes to
	stack  [8]uint32

	n, z, c, v bool

	clock  uint64 // of its own clocks, since power-on
	halted bool
	stuck  bool // a transfer that can't be has stopped it
	ahead  bool // a transfer or a page is still on its way
	irq    bool // to the console
	irqOff bool

	suspended bool
	sleep     int // clocks it is suspended for, 0 until told otherwise

	romWait, ramWait int
	oneROM           byte

	page   int // which of the two pages kept in the chip runs
	paged  [2]uint32
	locked [2]bool
	base   uint32
	bootPB uint16
	bootPC byte

	dmaFrom, dmaTo, dmaLen uint32

	busAt      uint32
	busLeft    int // clocks until the word arrives, 0 when the bus is free
	busWriting bool

	vectors [32]byte
}

const cx4NoPage = 1 << 31

func newCx4() *cx4 {
	return &cx4{halted: true, romWait: 3, ramWait: 3, oneROM: 1, paged: [2]uint32{cx4NoPage, cx4NoPage}}
}

// cx4Table is the chip's table: 1/x, the square root, sine, arcsine, tangent
// and cosine.
var cx4Table = func() (t [1024]uint32) {
	word := func(f float64) uint32 { return uint32(min(max(f, 0), 0xFFFFFF)) }
	t[0] = 0xFFFFFF
	for i := 1; i < 256; i++ {
		t[i] = 0x800000 / uint32(i)
		t[0x100+i] = word(math.Sqrt(float64(i)) * 0x100000)
	}
	for i := 0; i < 128; i++ {
		turn := float64(i) / 128 * math.Pi / 2
		t[0x200+i] = word(math.Sin(turn) * 0x1000000)
		t[0x280+i] = word(math.Asin(float64(i)/128) / (math.Pi / 2) * 0x800000)
		t[0x300+i] = word(math.Tan(turn) * 0x10000)
		t[0x380+i] = word(math.Cos(turn) * 0x1000000)
	}
	return
}()

func (x *cx4) busy() bool { return x.busLeft > 0 || x.ahead }

// --- the console's side ---

// cx4At reports whether an address of the console's is the chip's.
func cx4At(bank byte, off uint16) bool { return bank&0x40 == 0 && off >= 0x6000 && off < 0x8000 }

// cx4Sync lets the chip catch up with the console.
func (m *Machine) cx4Sync() {
	x := m.cx4
	to := m.clock * cx4Hz / MasterHz
	x.ahead = x.clock > to+16 // more than an instruction takes
	if x.halted || x.stuck {
		x.clock = max(x.clock, to)
		return
	}
	for x.clock < to && !x.halted && !x.stuck {
		x.step(m.Cart)
	}
}

func (m *Machine) cx4Read(off uint16) byte {
	m.cx4Sync()
	return m.cx4.read(off)
}

func (m *Machine) cx4Write(off uint16, v byte) {
	m.cx4Sync()
	m.cx4.write(m.Cart, off, v)
}

func (x *cx4) read(off uint16) byte {
	if off&0xC00 != 0xC00 {
		return x.ram[off&0xFFF]
	}
	part := func(v uint32, n uint16) byte { return byte(v >> (8 * n)) }
	switch r := off & 0x3FF; {
	case r >= 0x340 && r < 0x343:
		return part(x.dmaFrom, r-0x340)
	case r >= 0x343 && r < 0x345:
		return part(x.dmaLen, r-0x343)
	case r >= 0x345 && r < 0x348:
		return part(x.dmaTo, r-0x345)
	case r == 0x348:
		return byte(x.page)
	case r >= 0x349 && r < 0x34C:
		return part(x.base, r-0x349)
	case r == 0x34C:
		return bit(x.locked[0], 0) | bit(x.locked[1], 1)
	case r >= 0x34D && r < 0x34F:
		return part(uint32(x.bootPB), r-0x34D)
	case r == 0x34F:
		return x.bootPC
	case r == 0x350:
		return byte(x.ramWait) | byte(x.romWait)<<4
	case r == 0x351:
		return bit(x.irqOff, 0)
	case r == 0x352:
		return x.oneROM
	case r >= 0x353 && r < 0x360:
		return bit(x.suspended, 0) | bit(x.irq, 1) | bit(!x.halted || x.busy(), 6) | bit(x.busy(), 7)
	case r >= 0x360 && r < 0x380:
		return x.vectors[r-0x360]
	case r >= 0x380 && r&0x3F < 48:
		return part(x.gpr[r&0x3F/3], r&0x3F%3)
	}
	return 0
}

func bit(on bool, n int) byte {
	if on {
		return 1 << n
	}
	return 0
}

func (x *cx4) write(c *Cart, off uint16, v byte) {
	if off&0xC00 != 0xC00 {
		x.ram[off&0xFFF] = v
		return
	}
	part := func(w *uint32, n uint16) { *w = *w&^(0xFF<<(8*n)) | uint32(v)<<(8*n) }
	switch r := off & 0x3FF; {
	case r >= 0x340 && r < 0x343:
		part(&x.dmaFrom, r-0x340)
	case r >= 0x343 && r < 0x345:
		part(&x.dmaLen, r-0x343)
	case r >= 0x345 && r < 0x348:
		part(&x.dmaTo, r-0x345)
		if r == 0x347 && x.halted {
			x.transfer(c)
		}
	case r == 0x348:
		x.page = int(v & 1)
		if x.halted {
			x.pb = x.bootPB
			x.load(x.base + uint32(x.pb)*cx4Page)
		}
	case r >= 0x349 && r < 0x34C:
		part(&x.base, r-0x349)
	case r == 0x34C:
		x.locked = [2]bool{v&1 != 0, v&2 != 0}
	case r == 0x34D:
		x.bootPB = x.bootPB&0x7F00 | uint16(v)
	case r == 0x34E:
		x.bootPB = x.bootPB&0xFF | uint16(v&0x7F)<<8
	case r == 0x34F:
		x.bootPC = v
		if x.halted {
			x.halted, x.pb, x.pc = false, x.bootPB, v
		}
	case r == 0x350:
		x.ramWait, x.romWait = int(v&7), int(v>>4&7)
	case r == 0x351:
		if x.irqOff = v&1 != 0; x.irqOff {
			x.irq = false
		}
	case r == 0x352:
		x.oneROM = v & 1
	case r == 0x353:
		x.stuck, x.halted = false, true
	case r >= 0x355 && r < 0x35D:
		x.suspended, x.sleep = true, 32*int(r-0x355)
	case r == 0x35D:
		x.suspended = false
	case r == 0x35E:
		x.irq = false
	case r >= 0x360 && r < 0x380:
		x.vectors[r-0x360] = v
	case r >= 0x380 && r&0x3F < 48:
		part(&x.gpr[r&0x3F/3], r&0x3F%3)
	}
}

// --- the chip's side ---

func cx4InROM(a uint32) bool { return a&0x408000 == 0x008000 || a&0xC00000 == 0xC00000 }
func cx4InRAM(a uint32) bool { return a&0xF88000 == 0x700000 } // these cartridges have none

func (x *cx4) wait(a uint32) int {
	switch {
	case cx4InROM(a):
		return 1 + x.romWait
	case cx4InRAM(a):
		return 1 + x.ramWait
	}
	return 0
}

func (x *cx4) busRead(c *Cart, a uint32) byte {
	switch {
	case cx4InROM(a):
		return c.at(a&0x3F0000>>1 | a&0x7FFF)
	case cx4At(byte(a>>16), uint16(a)):
		return x.read(uint16(a))
	}
	return 0
}

// at is a byte of the cartridge, as far as it repeats.
func (c *Cart) at(o uint32) byte {
	if o >= uint32(len(c.ROM)) {
		o = mirror(o, uint32(len(c.ROM)))
	}
	return c.ROM[o]
}

// transfer copies a block at once; the clock goes on by the time it takes.
func (x *cx4) transfer(c *Cart) {
	for i := uint32(0); i < x.dmaLen; i++ {
		from, to := (x.dmaFrom+i)&0xFFFFFF, (x.dmaTo+i)&0xFFFFFF
		if cx4InROM(from) && cx4InROM(to) || cx4InRAM(from) && cx4InRAM(to) {
			x.stuck = true
			return
		}
		x.clock += uint64(x.wait(from) + x.wait(to))
		if v := x.busRead(c, from); cx4At(byte(to>>16), uint16(to)) {
			x.write(c, uint16(to), v)
		}
	}
}

// load takes a program page into the chip. Only where it comes from is kept,
// since a cartridge doesn't change.
func (x *cx4) load(at uint32) {
	at &= 0xFFFFFF
	x.paged[x.page] = at
	x.clock += uint64(cx4Page * x.wait(at))
}

// find makes the page of the program counter the running one.
func (x *cx4) find() bool {
	at := (x.base + uint32(x.pb)*cx4Page) & 0xFFFFFF
	if x.paged[x.page] == at {
		return true
	}
	if x.page ^= 1; x.paged[x.page] == at {
		return true
	}
	if x.locked[x.page] {
		if x.page ^= 1; x.locked[x.page] {
			return false
		}
	}
	x.load(at)
	return true
}

func (x *cx4) halt() {
	x.halted = true
	if !x.irqOff {
		x.irq = true
	}
}

// pass lets n clocks go by, and a word arrive over the bus.
func (x *cx4) pass(c *Cart, n int) {
	x.clock += uint64(n)
	if x.busLeft == 0 {
		return
	}
	if x.busLeft -= n; x.busLeft > 0 {
		return
	}
	x.busLeft = 0
	if !x.busWriting {
		x.mdr = uint32(x.busRead(c, x.busAt))
	} else if cx4At(byte(x.busAt>>16), uint16(x.busAt)) {
		x.write(c, uint16(x.busAt), byte(x.mdr))
	}
}

// next goes on to the next instruction, from the end of the first page to the
// start of the one in P.
func (x *cx4) next() {
	if x.pc++; x.pc != 0 {
		return
	}
	if x.page == 1 || x.locked[1] {
		x.halt()
		return
	}
	x.page, x.pb = 1, x.p
	if !x.find() {
		x.halt()
	}
}

func (x *cx4) reg(n uint16) uint32 {
	switch n &= 0x7F; {
	case n >= 0x60:
		return x.gpr[n&15]
	case n >= 0x50:
		return cx4Constants[n&15]
	}
	switch n {
	case 0x01:
		return uint32(x.mul >> 24 & 0xFFFFFF)
	case 0x02:
		return uint32(x.mul & 0xFFFFFF)
	case 0x03:
		return x.mdr
	case 0x08:
		return x.romBuf
	case 0x0C:
		return x.ramBuf
	case 0x13:
		return x.mar
	case 0x1C:
		return x.dpr
	case 0x20:
		return uint32(x.pc)
	case 0x28:
		return uint32(x.p)
	case 0x2E, 0x2F:
		x.fetch(n, false)
	}
	return 0
}

var cx4Constants = [16]uint32{0, 0xFFFFFF, 0x00FF00, 0xFF0000, 0x00FFFF, 0xFFFF00, 0x800000, 0x7FFFFF,
	0x008000, 0x007FFF, 0xFF7FFF, 0xFFFF7F, 0x010000, 0xFEFFFF, 0x000100, 0x00FEFF}

// fetch starts a byte on its way over the bus: 2E for ROM, 2F for RAM.
func (x *cx4) fetch(n uint16, write bool) {
	x.busAt, x.busWriting, x.busLeft = x.mar, write, max(x.romWait, 1)
	if n == 0x2F {
		x.busLeft = max(x.ramWait, 1)
	}
}

func (x *cx4) setReg(n uint16, v uint32) {
	if n &= 0x7F; n >= 0x60 {
		x.gpr[n&15] = v
		return
	}
	switch n {
	case 0x01:
		x.mul = x.mul&0xFFFFFF | uint64(v)<<24
	case 0x02:
		x.mul = x.mul&^0xFFFFFF | uint64(v)
	case 0x03:
		x.mdr = v
	case 0x08:
		x.romBuf = v
	case 0x0C:
		x.ramBuf = v
	case 0x13:
		x.mar = v
	case 0x1C:
		x.dpr = v
	case 0x20:
		x.pc = byte(v)
	case 0x28:
		x.p = uint16(v & 0x7FFF)
	case 0x2E, 0x2F:
		x.fetch(n, true)
	}
}

func (x *cx4) flags(v uint32) uint32 {
	v &= 0xFFFFFF
	x.n, x.z = v&0x800000 != 0, v == 0
	return v
}

func (x *cx4) add(a, b uint32) uint32 {
	s := a + b
	x.c = s > 0xFFFFFF
	x.v = ^(a^b)&(a^s)&0x800000 != 0
	return x.flags(s)
}

func (x *cx4) sub(a, b uint32) uint32 {
	s := a - b
	x.c = a >= b
	x.v = (a^b)&(a^s)&0x800000 != 0
	return x.flags(s)
}

func cx4Signed(v uint32) int64 { return int64(int32(v<<8) >> 8) }

// ram12 is a place in the chip's memory; the last quarter shows the third.
func ram12(a uint32) uint32 {
	if a &= 0xFFF; a >= cx4RAM {
		a -= 0x400
	}
	return a
}

var cx4Shifts = [4]uint{0, 1, 8, 16}

// step runs one instruction.
func (x *cx4) step(c *Cart) {
	if x.suspended {
		n := x.sleep
		if n == 0 {
			x.pass(c, 1)
			return
		}
		x.sleep, x.suspended = 0, false
		x.pass(c, n)
		return
	}
	if !x.find() {
		x.halt()
		return
	}
	at := x.paged[x.page] + uint32(x.pc)*2
	op := uint16(x.busRead(c, at)) | uint16(x.busRead(c, at+1))<<8
	x.next()
	x.pass(c, 1)

	imm := uint32(op & 0xFF)
	shifted := x.a << cx4Shifts[op>>8&3] & 0xFFFFFF // what most instructions do with A first
	operand := func() uint32 {                      // a register, or a number if bit 10 is set
		if op&0x400 != 0 {
			return imm
		}
		return x.reg(op)
	}
	count := func() uint {
		n := imm & 31
		if op&0x400 == 0 {
			n = x.reg(op) & 31
		}
		if n > 24 {
			n = 0
		}
		return uint(n)
	}

	switch op >> 11 {
	case 0x01, 0x02, 0x03, 0x05, 0x06, 0x07: // jumps, and calls from 28
		if op>>10 == 0x07 { // wait for the bus
			if x.busLeft > 0 {
				x.pass(c, x.busLeft)
			}
			return
		}
		if op>>10 == 0x0F { // back from a call
			x.pb, x.pc = uint16(x.stack[0]>>8), byte(x.stack[0])
			copy(x.stack[:], x.stack[1:])
			x.stack[7] = 0
			x.pass(c, 2)
			return
		}
		take := true
		switch (op>>10 - 2) & 7 {
		case 1:
			take = x.z
		case 2:
			take = x.c
		case 3:
			take = x.n
		case 4:
			take = x.v
		}
		if !take {
			return
		}
		if op>>13 != 0 {
			copy(x.stack[1:], x.stack[:7])
			x.stack[0] = uint32(x.pb)<<8 | uint32(x.pc)
		}
		if op&0x200 != 0 {
			x.pb = x.p
		}
		x.pc = byte(op)
		x.pass(c, 2)
	case 0x04: // skip one
		if op&0x400 == 0 {
			return
		}
		if [4]bool{x.v, x.c, x.z, x.n}[op>>8&3] == (op&1 != 0) {
			x.next()
			x.pass(c, 1)
		}
	case 0x08:
		if op&0x400 == 0 {
			x.mar = (x.mar + 1) & 0xFFFFFF
		}
	case 0x09:
		x.sub(operand(), shifted)
	case 0x0A:
		x.sub(shifted, operand())
	case 0x0B: // sign from a byte or a word
		switch op >> 8 {
		case 0x59:
			x.a = x.flags(uint32(int8(x.a)))
		case 0x5A:
			x.a = x.flags(uint32(int16(x.a)))
		}
	case 0x0C:
		if op>>8&3 == 3 {
			if x.p = uint16(imm); op&0x400 == 0 {
				x.p = uint16(x.gpr[op&15] & 0x7FFF)
			}
			return
		}
		*[3]*uint32{&x.a, &x.mdr, &x.mar}[op>>8&3] = operand()
	case 0x0D, 0x1D: // a byte from the chip's memory, or to it
		n := op >> 8 & 3
		if n == 3 {
			return
		}
		at := ram12(x.a)
		if op&0x400 != 0 {
			at = ram12(x.dpr + imm)
		}
		if op>>11 == 0x1D {
			x.ram[at] = byte(x.ramBuf >> (8 * n))
		} else {
			x.ramBuf = x.ramBuf&^(0xFF<<(8*n)) | uint32(x.ram[at])<<(8*n)
		}
	case 0x0E:
		if op&0x400 == 0 {
			x.romBuf = cx4Table[x.a&0x3FF]
		} else {
			x.romBuf = cx4Table[op&0x3FF]
		}
	case 0x0F:
		switch op >> 8 {
		case 0x7C:
			x.p = x.p&0x7F00 | uint16(imm)
		case 0x7D:
			x.p = x.p&0xFF | uint16(imm&0x7F)<<8
		}
	case 0x10:
		x.a = x.add(shifted, operand())
	case 0x11:
		x.a = x.sub(operand(), shifted)
	case 0x12:
		x.a = x.sub(shifted, operand())
	case 0x13:
		x.mul = uint64(cx4Signed(x.a)*cx4Signed(operand())) & 0xFFFFFFFFFFFF
	case 0x14:
		x.a = x.flags(^shifted ^ operand())
	case 0x15:
		x.a = x.flags(shifted ^ operand())
	case 0x16:
		x.a = x.flags(shifted & operand())
	case 0x17:
		x.a = x.flags(shifted | operand())
	case 0x18:
		x.a = x.flags(x.a >> count())
	case 0x19:
		x.a = x.flags(uint32(cx4Signed(x.a) >> count()))
	case 0x1A:
		n := count()
		x.a = x.flags(x.a>>n | x.a<<(24-n))
	case 0x1B:
		x.a = x.flags(x.a << count())
	case 0x1C:
		switch op >> 8 {
		case 0xE0:
			x.setReg(op, x.a)
		case 0xE1:
			x.setReg(op, x.mdr)
		}
	case 0x1E:
		if op&0x400 == 0 {
			x.a, x.gpr[op&15] = x.gpr[op&15], x.a
		}
	case 0x1F:
		if op&0x400 == 0 {
			x.a, x.p, x.ramBuf, x.dpr = 0, 0, 0, 0
		} else {
			x.halt()
		}
	}
}
