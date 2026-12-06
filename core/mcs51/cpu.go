// Package mcs51 interprets the Intel MCS-51 (8051/8052) instruction set.
//
// The core has 256 bytes of internal RAM (8052), the standard special
// function registers, timers 0, 1 and 2 and the five 8052 interrupt sources.
// Code and external data go through a Bus; ports and any vendor registers go
// through the SFR hooks.
package mcs51

// SFR addresses.
const (
	P0     = 0x80
	SP     = 0x81
	DPL    = 0x82
	DPH    = 0x83
	PCON   = 0x87
	TCON   = 0x88
	TMOD   = 0x89
	TL0    = 0x8A
	TL1    = 0x8B
	TH0    = 0x8C
	TH1    = 0x8D
	P1     = 0x90
	SCON   = 0x98
	SBUF   = 0x99
	P2     = 0xA0
	IE     = 0xA8
	P3     = 0xB0
	IP     = 0xB8
	T2CON  = 0xC8
	RCAP2L = 0xCA
	RCAP2H = 0xCB
	TL2    = 0xCC
	TH2    = 0xCD
	PSW    = 0xD0
	ACC    = 0xE0
	B      = 0xF0
)

// Bus is the memory the processor sees.
type Bus interface {
	Code(addr uint16) byte
	XRead(addr uint16) byte
	XWrite(addr uint16, v byte)
}

type CPU struct {
	PC     uint16
	IRAM   [256]byte // internal RAM: 0x00-0xFF (indirect); 0x00-0x7F also direct
	SFR    [128]byte // 0x80-0xFF direct
	Cycles uint64    // machine cycles
	Insns  uint64

	// Interrupts: priority level of each running handler (bit 0 low, bit 1 high).
	inInt     uint8
	intStack  [4]uint8
	intDepth  int
	afterRETI bool
	// ExtraIRQ: sources beyond the standard six, as (vector, pending) pairs,
	// checked at low priority after the standard ones (a vendor extension).
	Extra []ExtraIRQ
	// Idle is set by PCON bit 0 and cleared by any interrupt.
	Idle bool

	Bus Bus
	// SFRRead/SFRWrite, when set, handle the ports, the serial buffer and any
	// non-standard register. SFRRead returns ok=false to use the stored value.
	SFRRead  func(addr byte) (byte, bool)
	SFRWrite func(addr byte, v byte) // called after the value is stored
	// Serial, when set, is called with each byte written to SBUF.
	Serial func(v byte)
	// IWatch, when set, sees indirect internal RAM writes (debugging).
	IWatch func(addr, v byte)
	// Hist, when set, records the last program addresses (debugging).
	Hist  *[256]uint16
	HistN int
}

type ExtraIRQ struct {
	Vector  uint16
	Pending func() bool
	Enabled func() bool
}

// IntState reports the running handlers' priority levels and nesting depth.
func (c *CPU) IntState() (uint8, int) { return c.inInt, c.intDepth }

func (c *CPU) Reset() {
	c.PC = 0
	c.SFR = [128]byte{}
	c.SFR[SP-0x80] = 7
	c.SFR[P0-0x80], c.SFR[P1-0x80], c.SFR[P2-0x80], c.SFR[P3-0x80] = 0xFF, 0xFF, 0xFF, 0xFF
	c.inInt, c.intDepth = 0, 0
	c.Idle = false
}

func (c *CPU) sfr(a byte) byte { return c.SFR[a-0x80] }

// A returns the accumulator.
func (c *CPU) A() byte      { return c.SFR[ACC-0x80] }
func (c *CPU) setA(v byte)  { c.SFR[ACC-0x80] = v }
func (c *CPU) psw() byte    { return c.SFR[PSW-0x80] }
func (c *CPU) carry() byte  { return c.SFR[PSW-0x80] >> 7 }
func (c *CPU) DPTR() uint16 { return uint16(c.SFR[DPH-0x80])<<8 | uint16(c.SFR[DPL-0x80]) }
func (c *CPU) setDPTR(v uint16) {
	c.SFR[DPH-0x80], c.SFR[DPL-0x80] = byte(v>>8), byte(v)
}
func (c *CPU) setC(b bool) {
	if b {
		c.SFR[PSW-0x80] |= 0x80
	} else {
		c.SFR[PSW-0x80] &^= 0x80
	}
}

// reg returns the address of register Rn in the current bank.
func (c *CPU) reg(n byte) byte { return (c.psw()&0x18 | n&7) }

// Direct reads a direct address (RAM below 0x80, SFR above).
func (c *CPU) Direct(a byte) byte {
	if a < 0x80 {
		return c.IRAM[a]
	}
	if c.SFRRead != nil {
		if v, ok := c.SFRRead(a); ok {
			return v
		}
	}
	if a == PSW {
		return c.psw()&0xFE | parity(c.A())
	}
	return c.SFR[a-0x80]
}

func (c *CPU) SetDirect(a byte, v byte) {
	if a < 0x80 {
		c.IRAM[a] = v
		if c.IWatch != nil {
			c.IWatch(a, v)
		}
		return
	}
	c.SFR[a-0x80] = v
	if a == SBUF {
		if c.Serial != nil {
			c.Serial(v)
		}
		c.SFR[SCON-0x80] |= 0x02 // sent at once
	}
	if a == PCON && v&1 != 0 {
		c.Idle = true
	}
	if c.SFRWrite != nil {
		c.SFRWrite(a, v)
	}
}

// read-modify-write instructions read port latches, not pins.
func (c *CPU) directRMW(a byte) byte {
	if a >= 0x80 && (a == P0 || a == P1 || a == P2 || a == P3) {
		return c.SFR[a-0x80]
	}
	return c.Direct(a)
}

func parity(v byte) byte {
	v ^= v >> 4
	v ^= v >> 2
	v ^= v >> 1
	return v & 1
}

func (c *CPU) bitAddr(b byte) (byte, byte) {
	if b < 0x80 {
		return 0x20 + b>>3, 1 << (b & 7)
	}
	return b & 0xF8, 1 << (b & 7)
}

func (c *CPU) Bit(b byte) bool {
	a, m := c.bitAddr(b)
	return c.Direct(a)&m != 0
}

func (c *CPU) setBit(b byte, v bool) {
	a, m := c.bitAddr(b)
	x := c.directRMW(a)
	if v {
		x |= m
	} else {
		x &^= m
	}
	c.SetDirect(a, x)
}

func (c *CPU) push(v byte) {
	sp := c.sfr(SP) + 1
	c.SFR[SP-0x80] = sp
	c.IRAM[sp] = v
}

func (c *CPU) pop() byte {
	sp := c.sfr(SP)
	v := c.IRAM[sp]
	c.SFR[SP-0x80] = sp - 1
	return v
}

func (c *CPU) fetch() byte {
	v := c.Bus.Code(c.PC)
	c.PC++
	return v
}

func (c *CPU) add(v byte, cy byte) {
	a := c.A()
	r := uint16(a) + uint16(v) + uint16(cy)
	p := c.psw() &^ 0xC4
	if r > 0xFF {
		p |= 0x80
	}
	if (a&0xF)+(v&0xF)+cy > 0xF {
		p |= 0x40
	}
	if (a^byte(r))&(v^byte(r))&0x80 != 0 {
		p |= 0x04
	}
	c.SFR[PSW-0x80] = p
	c.setA(byte(r))
}

func (c *CPU) subb(v byte) {
	a := c.A()
	cy := c.carry()
	r := int(a) - int(v) - int(cy)
	p := c.psw() &^ 0xC4
	if r < 0 {
		p |= 0x80
	}
	if int(a&0xF)-int(v&0xF)-int(cy) < 0 {
		p |= 0x40
	}
	if (a^v)&(a^byte(r))&0x80 != 0 {
		p |= 0x04
	}
	c.SFR[PSW-0x80] = p
	c.setA(byte(r))
}

func (c *CPU) rel(off byte) { c.PC = uint16(int(c.PC) + int(int8(off))) }

// Interrupt requests a standard interrupt check; Step does it automatically.
// intVec is each standard interrupt source's vector, in polling order:
// INT0, timer 0, INT1, timer 1, serial, timer 2.
var intVec = [6]uint16{0x03, 0x0B, 0x13, 0x1B, 0x23, 0x2B}

func (c *CPU) interrupts() bool {
	ie := c.sfr(IE)
	if ie&0x80 == 0 || c.inInt&2 != 0 {
		return false
	}
	tcon := c.sfr(TCON)
	// pending sources, one bit each (bit n also its IE and IP bit)
	var pend byte
	if ie&0x01 != 0 && tcon&0x02 != 0 {
		pend |= 0x01
	}
	if ie&0x02 != 0 && tcon&0x20 != 0 {
		pend |= 0x02
	}
	if ie&0x04 != 0 && tcon&0x08 != 0 {
		pend |= 0x04
	}
	if ie&0x08 != 0 && tcon&0x80 != 0 {
		pend |= 0x08
	}
	if ie&0x10 != 0 && c.sfr(SCON)&0x03 != 0 {
		pend |= 0x10
	}
	if ie&0x20 != 0 && c.sfr(T2CON)&0xC0 != 0 {
		pend |= 0x20
	}
	if pend == 0 && (c.inInt != 0 || len(c.Extra) == 0) {
		return false
	}
	ip := c.sfr(IP)
	for level := 1; level >= 0; level-- {
		if level == 0 && c.inInt != 0 {
			break
		}
		want := pend & ip // high priority
		if level == 0 {
			want = pend &^ ip
		}
		for i := 0; i < 6; i++ {
			if want&(1<<i) == 0 {
				continue
			}
			switch i { // the flags cleared as the interrupt is taken
			case 0:
				if tcon&0x01 != 0 { // edge-triggered
					c.SFR[TCON-0x80] &^= 0x02
				}
			case 1:
				c.SFR[TCON-0x80] &^= 0x20
			case 2:
				if tcon&0x04 != 0 {
					c.SFR[TCON-0x80] &^= 0x08
				}
			case 3:
				c.SFR[TCON-0x80] &^= 0x80
			}
			c.enter(intVec[i], uint8(level))
			return true
		}
		if level == 0 {
			for _, x := range c.Extra {
				if x.Enabled() && x.Pending() {
					c.enter(x.Vector, 0)
					return true
				}
			}
		}
	}
	return false
}

func (c *CPU) enter(vec uint16, level uint8) {
	c.push(byte(c.PC))
	c.push(byte(c.PC >> 8))
	c.PC = vec
	if c.intDepth < len(c.intStack) {
		c.intStack[c.intDepth] = c.inInt
	}
	c.intDepth++
	c.inInt |= 1 << level
	c.Idle = false
	c.Cycles += 2
}

// Timers advances timers 0, 1 and 2 by n machine cycles.
func (c *CPU) Timers(n int) {
	tcon := c.sfr(TCON)
	tmod := c.sfr(TMOD)
	for t := 0; t < 2; t++ {
		run := tcon&(0x10<<(2*t)) != 0
		mode := (tmod >> (4 * t)) & 3
		if tmod>>(4*t)&0x08 != 0 { // gate
			if c.sfr(P3)&(0x04<<t) == 0 {
				run = false
			}
		}
		if tmod>>(4*t)&0x04 != 0 { // counter: no external clock modelled
			run = false
		}
		if t == 1 && (tmod&3) == 3 {
			// timer 0 in mode 3 borrows TR1/TF1 for TH0; timer 1 keeps counting silently
		}
		if !run {
			continue
		}
		lo, hi := TL0-0x80+t, TH0-0x80+t
		ovf := false
		for i := 0; i < n; i++ {
			switch mode {
			case 0:
				v := (uint16(c.SFR[hi])<<5 | uint16(c.SFR[lo]&0x1F)) + 1
				c.SFR[lo] = c.SFR[lo]&0xE0 | byte(v&0x1F)
				c.SFR[hi] = byte(v >> 5)
				if v&0x1FFF == 0 {
					ovf = true
				}
			case 1:
				v := (uint16(c.SFR[hi])<<8 | uint16(c.SFR[lo])) + 1
				c.SFR[lo], c.SFR[hi] = byte(v), byte(v>>8)
				if v == 0 {
					ovf = true
				}
			case 2:
				c.SFR[lo]++
				if c.SFR[lo] == 0 {
					c.SFR[lo] = c.SFR[hi]
					ovf = true
				}
			case 3:
				if t == 0 {
					c.SFR[lo]++
					if c.SFR[lo] == 0 {
						ovf = true
					}
				}
			}
			if mode == 1 && !ovf && n-i > 1 {
				// fast-forward a 16-bit count
				v := uint16(c.SFR[hi])<<8 | uint16(c.SFR[lo])
				left := uint32(0x10000) - uint32(v)
				rest := uint32(n - i - 1)
				if rest < left {
					v += uint16(rest)
					c.SFR[lo], c.SFR[hi] = byte(v), byte(v>>8)
					break
				}
			}
		}
		if ovf {
			c.SFR[TCON-0x80] |= 0x20 << (2 * t)
		}
	}
	// timer 2: auto-reload mode only (T2CON TR2 bit 2, CP/RL2 bit 0 clear)
	t2 := c.sfr(T2CON)
	if t2&0x04 != 0 && t2&0x30 == 0 {
		v := uint32(c.sfr(TH2))<<8 | uint32(c.sfr(TL2))
		v += uint32(n)
		for v > 0xFFFF {
			c.SFR[T2CON-0x80] |= 0x80
			v = v - 0x10000 + (uint32(c.sfr(RCAP2H))<<8 | uint32(c.sfr(RCAP2L)))
		}
		c.SFR[TH2-0x80], c.SFR[TL2-0x80] = byte(v>>8), byte(v)
	}
}

// Step runs one instruction (or takes an interrupt) and returns the machine
// cycles it used.
func (c *CPU) Step() int {
	if !c.afterRETI && c.interrupts() {
		c.Timers(2)
		return 2
	}
	c.afterRETI = false
	if c.Idle {
		c.Timers(1)
		c.Cycles++
		return 1
	}
	if c.Hist != nil {
		c.Hist[c.HistN&255] = c.PC
		c.HistN++
	}
	n := c.exec()
	c.Insns++
	c.Cycles += uint64(n)
	c.Timers(n)
	return n
}

var cycles = [256]byte{
	1, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 1, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 1, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 1, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 2, 2, 1, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 2, 2, 4, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
	2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 1, 2, 4, 1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
	2, 2, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
	2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 1, 1, 1, 2, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2,
	2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
}

func (c *CPU) exec() int {
	op := c.fetch()
	n := int(cycles[op])
	lo := op & 0x0F
	// Rn, @Ri and the common low-nibble forms
	src := func() byte {
		switch {
		case lo >= 8:
			return c.IRAM[c.reg(lo-8)]
		case lo == 6 || lo == 7:
			return c.IRAM[c.IRAM[c.reg(lo-6)]]
		case lo == 5:
			return c.Direct(c.fetch())
		case lo == 4:
			return c.fetch()
		}
		return 0
	}
	setDst := func(v byte) { // INC/DEC/MOV-to forms with low nibble 5..F
		switch {
		case lo >= 8:
			c.IRAM[c.reg(lo-8)] = v
		case lo == 6 || lo == 7:
			a := c.IRAM[c.reg(lo-6)]
			c.IRAM[a] = v
			if c.IWatch != nil {
				c.IWatch(a, v)
			}
		}
	}
	dstVal := func() byte {
		switch {
		case lo >= 8:
			return c.IRAM[c.reg(lo-8)]
		case lo == 6 || lo == 7:
			return c.IRAM[c.IRAM[c.reg(lo-6)]]
		}
		return 0
	}
	if lo == 1 { // AJMP / ACALL
		a := c.fetch()
		t := c.PC&0xF800 | uint16(op>>5)<<8 | uint16(a)
		if op&0x10 != 0 {
			c.push(byte(c.PC))
			c.push(byte(c.PC >> 8))
		}
		c.PC = t
		return n
	}
	hi := op >> 4
	if lo >= 4 && (hi == 2 || hi == 3 || hi == 4 || hi == 5 || hi == 6 || hi == 9) {
		switch hi {
		case 0x2:
			c.add(src(), 0)
			return n
		case 0x3:
			c.add(src(), c.carry())
			return n
		case 0x4:
			c.setA(c.A() | src())
			return n
		case 0x5:
			c.setA(c.A() & src())
			return n
		case 0x6:
			c.setA(c.A() ^ src())
			return n
		case 0x9:
			c.subb(src())
			return n
		}
	}
	switch op {
	case 0x00: // NOP
	case 0x02:
		a := uint16(c.fetch()) << 8
		c.PC = a | uint16(c.fetch())
	case 0x03:
		a := c.A()
		c.setA(a>>1 | a<<7)
	case 0x04:
		c.setA(c.A() + 1)
	case 0x05:
		d := c.fetch()
		c.SetDirect(d, c.directRMW(d)+1)
	case 0x06, 0x07, 0x08, 0x09, 0x0A, 0x0B, 0x0C, 0x0D, 0x0E, 0x0F:
		setDst(dstVal() + 1)
	case 0x10: // JBC
		b := c.fetch()
		r := c.fetch()
		if c.Bit(b) {
			c.setBit(b, false)
			c.rel(r)
		}
	case 0x12:
		a := uint16(c.fetch()) << 8
		a |= uint16(c.fetch())
		c.push(byte(c.PC))
		c.push(byte(c.PC >> 8))
		c.PC = a
	case 0x13:
		a := c.A()
		cy := c.carry()
		c.setC(a&1 != 0)
		c.setA(a>>1 | cy<<7)
	case 0x14:
		c.setA(c.A() - 1)
	case 0x15:
		d := c.fetch()
		c.SetDirect(d, c.directRMW(d)-1)
	case 0x16, 0x17, 0x18, 0x19, 0x1A, 0x1B, 0x1C, 0x1D, 0x1E, 0x1F:
		setDst(dstVal() - 1)
	case 0x20, 0x30: // JB, JNB
		b := c.fetch()
		r := c.fetch()
		if c.Bit(b) == (op == 0x20) {
			c.rel(r)
		}
	case 0x22, 0x32: // RET, RETI
		h := c.pop()
		l := c.pop()
		c.PC = uint16(h)<<8 | uint16(l)
		if op == 0x32 {
			c.intDepth--
			if c.intDepth >= 0 && c.intDepth < len(c.intStack) {
				c.inInt = c.intStack[c.intDepth]
			} else {
				c.inInt = 0
			}
			if c.intDepth < 0 {
				c.intDepth = 0
			}
			c.afterRETI = true
		}
	case 0x23:
		a := c.A()
		c.setA(a<<1 | a>>7)
	case 0x33:
		a := c.A()
		cy := c.carry()
		c.setC(a&0x80 != 0)
		c.setA(a<<1 | cy)
	case 0x40, 0x50: // JC, JNC
		r := c.fetch()
		if (c.carry() != 0) == (op == 0x40) {
			c.rel(r)
		}
	case 0x60, 0x70: // JZ, JNZ
		r := c.fetch()
		if (c.A() == 0) == (op == 0x60) {
			c.rel(r)
		}
	case 0x42, 0x52, 0x62: // ORL/ANL/XRL direct,A
		d := c.fetch()
		v := c.directRMW(d)
		switch op {
		case 0x42:
			v |= c.A()
		case 0x52:
			v &= c.A()
		default:
			v ^= c.A()
		}
		c.SetDirect(d, v)
	case 0x43, 0x53, 0x63: // direct,#imm
		d := c.fetch()
		i := c.fetch()
		v := c.directRMW(d)
		switch op {
		case 0x43:
			v |= i
		case 0x53:
			v &= i
		default:
			v ^= i
		}
		c.SetDirect(d, v)
	case 0x72:
		c.setC(c.carry() != 0 || c.Bit(c.fetch()))
	case 0x82:
		c.setC(c.carry() != 0 && c.Bit(c.fetch()))
	case 0xA0:
		c.setC(c.carry() != 0 || !c.Bit(c.fetch()))
	case 0xB0:
		c.setC(c.carry() != 0 && !c.Bit(c.fetch()))
	case 0x73:
		c.PC = c.DPTR() + uint16(c.A())
	case 0x74:
		c.setA(c.fetch())
	case 0x75:
		d := c.fetch()
		c.SetDirect(d, c.fetch())
	case 0x76, 0x77, 0x78, 0x79, 0x7A, 0x7B, 0x7C, 0x7D, 0x7E, 0x7F:
		setDst(c.fetch())
	case 0x80:
		c.rel(c.fetch())
	case 0x83:
		c.setA(c.Bus.Code(c.PC + uint16(c.A())))
	case 0x84: // DIV AB
		a, b := c.A(), c.sfr(B)
		p := c.psw() &^ 0x84
		if b == 0 {
			p |= 0x04
		} else {
			c.setA(a / b)
			c.SFR[B-0x80] = a % b
		}
		c.SFR[PSW-0x80] = p
	case 0x85: // MOV dir,dir (src first)
		s := c.fetch()
		d := c.fetch()
		c.SetDirect(d, c.Direct(s))
	case 0x86, 0x87, 0x88, 0x89, 0x8A, 0x8B, 0x8C, 0x8D, 0x8E, 0x8F:
		d := c.fetch()
		c.SetDirect(d, dstVal())
	case 0x90:
		h := c.fetch()
		c.setDPTR(uint16(h)<<8 | uint16(c.fetch()))
	case 0x92:
		c.setBit(c.fetch(), c.carry() != 0)
	case 0x93:
		c.setA(c.Bus.Code(c.DPTR() + uint16(c.A())))
	case 0xA2:
		c.setC(c.Bit(c.fetch()))
	case 0xA3:
		c.setDPTR(c.DPTR() + 1)
	case 0xA4: // MUL AB
		r := uint16(c.A()) * uint16(c.sfr(B))
		c.setA(byte(r))
		c.SFR[B-0x80] = byte(r >> 8)
		p := c.psw() &^ 0x84
		if r > 0xFF {
			p |= 0x04
		}
		c.SFR[PSW-0x80] = p
	case 0xA5:
		// undefined
	case 0xA6, 0xA7, 0xA8, 0xA9, 0xAA, 0xAB, 0xAC, 0xAD, 0xAE, 0xAF:
		setDst(c.Direct(c.fetch()))
	case 0xB2:
		b := c.fetch()
		c.setBit(b, !c.Bit(b))
	case 0xB3:
		c.setC(c.carry() == 0)
	case 0xB4, 0xB5, 0xB6, 0xB7, 0xB8, 0xB9, 0xBA, 0xBB, 0xBC, 0xBD, 0xBE, 0xBF:
		var x, y byte
		switch op {
		case 0xB4:
			x, y = c.A(), c.fetch()
		case 0xB5:
			x, y = c.A(), c.Direct(c.fetch())
		default:
			x, y = dstVal(), c.fetch()
		}
		r := c.fetch()
		c.setC(x < y)
		if x != y {
			c.rel(r)
		}
	case 0xC0:
		c.push(c.Direct(c.fetch()))
	case 0xC2:
		c.setBit(c.fetch(), false)
	case 0xC3:
		c.setC(false)
	case 0xC4:
		a := c.A()
		c.setA(a<<4 | a>>4)
	case 0xC5:
		d := c.fetch()
		v := c.Direct(d)
		c.SetDirect(d, c.A())
		c.setA(v)
	case 0xC6, 0xC7, 0xC8, 0xC9, 0xCA, 0xCB, 0xCC, 0xCD, 0xCE, 0xCF:
		v := dstVal()
		setDst(c.A())
		c.setA(v)
	case 0xD0:
		d := c.fetch()
		c.SetDirect(d, c.pop())
	case 0xD2:
		c.setBit(c.fetch(), true)
	case 0xD3:
		c.setC(true)
	case 0xD4: // DA A
		a := uint16(c.A())
		if a&0xF > 9 || c.psw()&0x40 != 0 {
			a += 6
		}
		if a > 0xFF {
			c.setC(true)
		}
		if a&0x1F0 > 0x90 || c.carry() != 0 {
			a += 0x60
		}
		if a > 0xFF {
			c.setC(true)
		}
		c.setA(byte(a))
	case 0xD5:
		d := c.fetch()
		r := c.fetch()
		v := c.directRMW(d) - 1
		c.SetDirect(d, v)
		if v != 0 {
			c.rel(r)
		}
	case 0xD6, 0xD7:
		p := c.IRAM[c.reg(lo-6)]
		v := c.IRAM[p]
		a := c.A()
		c.IRAM[p] = v&0xF0 | a&0x0F
		c.setA(a&0xF0 | v&0x0F)
	case 0xD8, 0xD9, 0xDA, 0xDB, 0xDC, 0xDD, 0xDE, 0xDF:
		r := c.fetch()
		v := dstVal() - 1
		setDst(v)
		if v != 0 {
			c.rel(r)
		}
	case 0xE0:
		c.setA(c.Bus.XRead(c.DPTR()))
	case 0xE2, 0xE3:
		c.setA(c.Bus.XRead(uint16(c.sfr(P2))<<8 | uint16(c.IRAM[c.reg(lo-2)])))
	case 0xE4:
		c.setA(0)
	case 0xE5:
		c.setA(c.Direct(c.fetch()))
	case 0xE6, 0xE7, 0xE8, 0xE9, 0xEA, 0xEB, 0xEC, 0xED, 0xEE, 0xEF:
		c.setA(dstVal())
	case 0xF0:
		c.Bus.XWrite(c.DPTR(), c.A())
	case 0xF2, 0xF3:
		c.Bus.XWrite(uint16(c.sfr(P2))<<8|uint16(c.IRAM[c.reg(lo-2)]), c.A())
	case 0xF4:
		c.setA(^c.A())
	case 0xF5:
		c.SetDirect(c.fetch(), c.A())
	case 0xF6, 0xF7, 0xF8, 0xF9, 0xFA, 0xFB, 0xFC, 0xFD, 0xFE, 0xFF:
		setDst(c.A())
	case 0xE1, 0xF1, 0xC1, 0xD1:
		// AJMP/ACALL handled above
	}
	return n
}

// Pulse counts n falling edges on the T0 (t=0) or T1 (t=1) pin; it has effect
// only when that timer runs as a counter.
func (c *CPU) Pulse(t int, n int) {
	tcon := c.sfr(TCON)
	tmod := c.sfr(TMOD) >> (4 * t)
	if tcon&(0x10<<(2*t)) == 0 || tmod&0x04 == 0 {
		return
	}
	lo, hi := TL0-0x80+t, TH0-0x80+t
	for ; n > 0; n-- {
		ovf := false
		switch tmod & 3 {
		case 0:
			v := (uint16(c.SFR[hi])<<5 | uint16(c.SFR[lo]&0x1F)) + 1
			c.SFR[lo] = c.SFR[lo]&0xE0 | byte(v&0x1F)
			c.SFR[hi] = byte(v >> 5)
			ovf = v&0x1FFF == 0
		case 1:
			v := (uint16(c.SFR[hi])<<8 | uint16(c.SFR[lo])) + 1
			c.SFR[lo], c.SFR[hi] = byte(v), byte(v>>8)
			ovf = v == 0
		case 2:
			c.SFR[lo]++
			if c.SFR[lo] == 0 {
				c.SFR[lo] = c.SFR[hi]
				ovf = true
			}
		case 3:
			c.SFR[lo]++
			ovf = c.SFR[lo] == 0
		}
		if ovf {
			c.SFR[TCON-0x80] |= 0x20 << (2 * t)
		}
	}
}
