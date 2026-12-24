// Package sharc is Analog Devices' ADSP-21062 "SHARC", the geometry
// processor of Sega's Model 2B boards: 48-bit instructions, sixteen data
// registers, two address generators with circular buffers, an ALU, a
// multiplier and a shifter that work alongside one or two memory moves,
// zero-overhead loops, delayed branches, and a DMA port through which the
// host loads the program. Written from Analog Devices' documented behaviour
// and that described by MAME's interpreter (BSD-3-Clause; Ville Linde), as
// facts: this is our own code.
package sharc

// Bus is everything outside the chip's own memory (word addresses).
type Bus interface {
	Read32(a uint32) uint32
	Write32(a uint32, v uint32)
	// Ready is whether an access would go through now; the processor
	// waits on one that wouldn't (a FIFO that is empty, or full).
	Ready(a uint32, write bool) bool
	// Flag is input pin FLAG0-FLAG3.
	Flag(n int) bool
}

// ASTAT bits.
const (
	fAZ  = 1 << 0
	fAV  = 1 << 1
	fAN  = 1 << 2
	fAC  = 1 << 3
	fAS  = 1 << 4
	fAI  = 1 << 5
	fMN  = 1 << 6
	fMV  = 1 << 7
	fMU  = 1 << 8
	fMI  = 1 << 9
	fAF  = 1 << 10
	fSV  = 1 << 11
	fSZ  = 1 << 12
	fSS  = 1 << 13
	fBTF = 1 << 18

	aluFlags = fAZ | fAV | fAN | fAC | fAS | fAI
	mulFlags = fMN | fMV | fMU | fMI
	shfFlags = fSV | fSZ | fSS
)

// MODE1 bits.
const (
	m1Alt4to7   = 1 << 3 // I, M, L and B 4-7 from the other set
	m1Alt0to3   = 1 << 4
	m1Alt12to15 = 1 << 5
	m1Alt8to11  = 1 << 6
	m1AltR8     = 1 << 7
	m1AltR0     = 1 << 10
	m1IRPTEN    = 1 << 12
	m1ALUSAT    = 1 << 13
	m1SSE       = 1 << 14 // short words read sign-extended
	m1TRUNC     = 1 << 15

	m1Banks = m1Alt4to7 | m1Alt0to3 | m1Alt12to15 | m1Alt8to11 | m1AltR8 | m1AltR0
)

// STKY bits that say a stack is empty.
const (
	stkyPCEmpty   = 1 << 22
	stkyStatEmpty = 1 << 24
	stkyLoopEmpty = 1 << 26
)

const (
	untilLCE = 0xF // loop-end condition: the counter has expired
	always   = 0x1F

	external = 0x80000 // the first address outside the chip
	regPX    = 0xDB
)

type loop struct {
	End, Code, Count uint32
}

type dag struct { // I, M, L and B for one register number
	I, M, L, B uint32
}

type dmaRegs struct {
	Control                              uint32
	IntIndex, IntMod, IntCount, ChainPtr uint32
	GP, ExtIndex, ExtMod, ExtCount       uint32
}

type transfer struct {
	Active           bool
	Src, Dst         uint32
	SrcMod, DstMod   uint32
	Count            int32
	Pack             uint32
	Chain            uint32
	Chained, Transmt bool
}

// CPU is the processor.
type CPU struct {
	Mem [2][0x8000]uint32 // block 0 and block 1, as 32-bit words

	R     [16]uint32
	altR  [16]uint32
	D     [16]dag // 0-7 address data memory, 8-15 program memory
	altD  [16]dag
	MRF   int64
	MRB   int64
	PX    uint64
	PC    uint32
	ASTAT uint32
	hist  [2]uint32 // ASTAT before each of the last two instructions
	STKY  uint32
	MODE1 uint32
	banks uint32 // the bank bits in effect: MODE1's, one instruction late
	late  int
	MODE2 uint32
	USTAT [2]uint32
	IRPTL uint32
	IMASK uint32

	pcs     [32]uint32
	pcsp    int
	loops   [6]loop
	lsp     int // how many loops are open; loops[lsp-1] is the innermost
	stats   [5][2]uint32
	ssp     int
	LCNTR   uint32
	target  uint32 // of a delayed branch, taken after delay instructions
	delay   int
	jumped  bool   // the instruction set PC itself
	next    uint32 // where a call from this instruction returns
	leaving bool   // this instruction is the last of a loop's last turn

	idle      bool
	inIRQ     bool
	irq       uint
	pending   uint32
	SYSCON    uint32
	dma       [2]dmaRegs // channels 6 and 7
	xfer      [2]transfer
	dmaStatus uint32
	hostShift uint32

	Halted  bool // held in reset by the host
	Stalled bool // waiting on Bus.Ready or on an interrupt
	spin    bool // looping until a flag changes
	Cycles  uint64
	Bad     int // instructions not understood
	BadOp   uint64
	BadAt   uint32
	bus     Bus
}

// New makes a processor; it starts halted.
func New(bus Bus) *CPU {
	c := &CPU{bus: bus}
	c.Reset()
	c.Halted = true
	return c
}

// Reset restarts the chip in its host boot mode: the host sends a 256-word
// program through the DMA port and then lets the processor go.
func (c *CPU) Reset() {
	*c = CPU{bus: c.bus, Halted: c.Halted}
	c.PC = 0x20004
	c.STKY = stkyPCEmpty | stkyStatEmpty | stkyLoopEmpty
	c.dma[0] = dmaRegs{IntIndex: 0x20000, IntMod: 1, IntCount: 0x100, Control: 0xA1}
}

func sext(v, bits uint32) uint32 {
	return uint32(int32(v<<(32-bits)) >> (32 - bits))
}

// ---- memory ----

// cell48 is where a 48-bit word lives: each block is eight columns of 16
// bits and 8K rows, and three columns make an instruction word. (The games
// keep data right after their programs, so the rows matter: Fighting Vipers
// has its matrices at 0x21F40, by an instruction at 0x20F40.)
func cell48(a uint32) (block, hi, lo uint32, odd, ok bool) {
	if a < 0x20000 || a >= 0x40000 {
		return
	}
	if a >= 0x28000 {
		block = 1
	}
	if a&0x7FFF >= 0x4000 {
		return
	}
	row := a & 0x1FFF
	odd = a&0x2000 != 0
	hi, lo = row, row+0x2000
	if odd {
		hi = row + 0x4000
	}
	return block, hi, lo, odd, true
}

func (c *CPU) read48(a uint32) uint64 {
	b, hi, lo, odd, ok := cell48(a)
	if !ok {
		if a >= external {
			return uint64(c.bus.Read32(a)) << 16
		}
		return 0
	}
	l := c.Mem[b][lo]
	if !odd {
		l >>= 16
	}
	return uint64(c.Mem[b][hi])<<16 | uint64(l&0xFFFF)
}

func (c *CPU) write48(a uint32, v uint64) {
	b, hi, lo, odd, ok := cell48(a)
	if !ok {
		if a >= external {
			c.bus.Write32(a, uint32(v>>16))
		}
		return
	}
	c.Mem[b][hi] = uint32(v >> 16)
	if l := uint32(v & 0xFFFF); odd {
		c.Mem[b][lo] = c.Mem[b][lo]&0xFFFF0000 | l
	} else {
		c.Mem[b][lo] = c.Mem[b][lo]&0xFFFF | l<<16
	}
}

func (c *CPU) read32(a uint32) uint32 {
	switch {
	case a >= external:
		return c.bus.Read32(a)
	case a >= 0x40000: // short words
		b := uint32(0)
		if a >= 0x50000 {
			b = 1
		}
		v := c.Mem[b][a>>1&0x7FFF] >> (a & 1 * 16) & 0xFFFF
		if c.MODE1&m1SSE != 0 {
			v = sext(v, 16)
		}
		return v
	case a >= 0x28000:
		return c.Mem[1][a&0x7FFF]
	case a >= 0x20000:
		return c.Mem[0][a&0x7FFF]
	case a < 0x100:
		return c.iopRead(a)
	}
	return 0
}

func (c *CPU) write32(a, v uint32) {
	switch {
	case a >= external:
		c.bus.Write32(a, v)
	case a >= 0x40000:
		b := uint32(0)
		if a >= 0x50000 {
			b = 1
		}
		p := &c.Mem[b][a>>1&0x7FFF]
		sh := a & 1 * 16
		*p = *p&^(0xFFFF<<sh) | v&0xFFFF<<sh
	case a >= 0x28000:
		c.Mem[1][a&0x7FFF] = v
	case a >= 0x20000:
		c.Mem[0][a&0x7FFF] = v
	case a < 0x100:
		c.IOPWrite(a, v)
	}
}

// wide is whether SYSCON makes a's block hold 40-bit data, so that a data
// access is the top of a 48-bit word.
func (c *CPU) wide(a uint32) bool {
	return c.SYSCON>>9&3 != 0 && a >= 0x20000 && a < 0x40000 &&
		(a < 0x28000 && c.SYSCON&(1<<9) != 0 || a >= 0x28000 && c.SYSCON&(1<<10) != 0)
}

func (c *CPU) pmRead(a uint32) uint32 {
	if c.wide(a) {
		return uint32(c.read48(a) >> 16)
	}
	return c.read32(a)
}

func (c *CPU) pmWrite(a, v uint32) {
	if c.wide(a) {
		c.write48(a, uint64(v)<<16)
		return
	}
	c.write32(a, v)
}

// data reads or writes through either address generator's bus.
func (c *CPU) dataRead(a uint32, pm bool) uint32 {
	if pm {
		return c.pmRead(a)
	}
	return c.read32(a)
}

func (c *CPU) dataWrite(a, v uint32, pm bool) {
	if pm {
		c.pmWrite(a, v)
	} else {
		c.write32(a, v)
	}
}

// wait stalls the instruction if address a isn't ready for the access.
// It must be asked before the instruction changes anything.
func (c *CPU) wait(a uint32, write bool) bool {
	if a >= external && !c.bus.Ready(a, write) {
		c.Stalled = true
		return true
	}
	return false
}

// bump moves address register i by d, wrapping it in its circular buffer.
func (c *CPU) bump(i uint32, d uint32) {
	g := &c.D[i]
	g.I += d
	if g.L != 0 {
		if int32(g.I-(g.B+g.L)) >= 0 {
			g.I -= g.L
		} else if int32(g.I-g.B) < 0 {
			g.I += g.L
		}
	}
}

// ---- stacks ----

func (c *CPU) pushPC(v uint32) {
	c.pcsp = (c.pcsp + 1) & 31
	c.pcs[c.pcsp] = v
	c.STKY &^= stkyPCEmpty
}

func (c *CPU) popPC() uint32 {
	v := c.pcs[c.pcsp]
	c.pcsp = (c.pcsp - 1) & 31
	if c.pcsp == 0 {
		c.STKY |= stkyPCEmpty
	}
	return v
}

func (c *CPU) pushLoop(l loop) {
	if c.lsp == len(c.loops) {
		copy(c.loops[:], c.loops[1:])
		c.lsp--
	}
	c.loops[c.lsp] = l
	c.lsp++
	c.STKY &^= stkyLoopEmpty
}

func (c *CPU) popLoop() {
	if c.lsp > 0 {
		c.lsp--
	}
	if c.lsp == 0 {
		c.STKY |= stkyLoopEmpty
	}
}

func (c *CPU) pushStatus() {
	if c.ssp < len(c.stats) {
		c.stats[c.ssp] = [2]uint32{c.MODE1, c.ASTAT}
		c.ssp++
	}
	c.STKY &^= stkyStatEmpty
}

func (c *CPU) popStatus() {
	if c.ssp > 0 {
		c.ssp--
		c.setMode1(c.stats[c.ssp][0])
		c.ASTAT = c.stats[c.ssp][1]
	}
	if c.ssp == 0 {
		c.STKY |= stkyStatEmpty
	}
}

func (c *CPU) curlcntr() uint32 {
	if c.lsp == 0 {
		return 0
	}
	return c.loops[c.lsp-1].Count
}

// ---- registers ----

func (c *CPU) setMode1(v uint32) {
	if c.late > 0 {
		c.swapBanks()
	}
	c.MODE1 = v
	if (v^c.banks)&m1Banks != 0 {
		c.late = 2
	}
}

// swapBanks brings in the register sets that MODE1 asks for.
func (c *CPU) swapBanks() {
	c.late = 0
	diff := (c.MODE1 ^ c.banks) & m1Banks
	c.banks = c.MODE1
	swapD := func(from int) {
		for i := from; i < from+4; i++ {
			c.D[i], c.altD[i] = c.altD[i], c.D[i]
		}
	}
	swapR := func(from int) {
		for i := from; i < from+8; i++ {
			c.R[i], c.altR[i] = c.altR[i], c.R[i]
		}
	}
	if diff&m1Alt0to3 != 0 {
		swapD(0)
	}
	if diff&m1Alt4to7 != 0 {
		swapD(4)
	}
	if diff&m1Alt8to11 != 0 {
		swapD(8)
	}
	if diff&m1Alt12to15 != 0 {
		swapD(12)
	}
	if diff&m1AltR0 != 0 {
		swapR(0)
	}
	if diff&m1AltR8 != 0 {
		swapR(8)
	}
}

func (c *CPU) ureg(n uint32) uint32 {
	r := n & 0xF
	switch n >> 4 {
	case 0:
		return c.R[r]
	case 1:
		return c.D[r].I
	case 2:
		return c.D[r].M
	case 3:
		return c.D[r].L
	case 4:
		return c.D[r].B
	}
	switch n {
	case 0x60:
		return c.PC + 2
	case 0x61:
		return c.PC + 1
	case 0x63:
		return c.PC
	case 0x64:
		return c.pcs[c.pcsp]
	case 0x65:
		return uint32(c.pcsp)
	case 0x66:
		if c.lsp > 0 {
			l := c.loops[c.lsp-1]
			return l.End | l.Code<<24
		}
		return 0xFFFFFFFF
	case 0x67:
		return c.curlcntr()
	case 0x68:
		return c.LCNTR
	case 0x70, 0x71:
		return c.USTAT[r]
	case 0x79:
		return c.IRPTL
	case 0x7A:
		return c.MODE2
	case 0x7B:
		return c.MODE1
	case 0x7C:
		v := c.ASTAT &^ (0xF << 19)
		for i := 0; i < 4; i++ {
			if c.bus.Flag(i) {
				v |= 1 << (19 + i)
			}
		}
		return v
	case 0x7D:
		return c.IMASK
	case 0x7E:
		return c.STKY
	case regPX:
		return uint32(c.PX)
	case 0xDC:
		return uint32(c.PX & 0xFFFF)
	case 0xDD:
		return uint32(c.PX >> 16)
	}
	c.bad()
	return 0
}

func (c *CPU) setUreg(n, v uint32) {
	r := n & 0xF
	switch n >> 4 {
	case 0:
		c.R[r] = v
		return
	case 1:
		c.D[r].I = v
		return
	case 2:
		c.D[r].M = v
		return
	case 3:
		c.D[r].L = v
		return
	case 4:
		c.D[r].B, c.D[r].I = v, v
		return
	}
	switch n {
	case 0x64:
		c.pcs[c.pcsp] = v
	case 0x65:
		c.pcsp = int(v & 31)
	case 0x67:
		if c.lsp > 0 {
			c.loops[c.lsp-1].Count = v
		}
	case 0x68:
		c.LCNTR = v
	case 0x70, 0x71:
		c.USTAT[r] = v
	case 0x79:
		c.IRPTL = v
	case 0x7A:
		c.MODE2 = v
	case 0x7B:
		c.setMode1(v)
	case 0x7C:
		c.ASTAT = v
	case 0x7D:
		c.IMASK = v
	case 0x7E:
		c.STKY = v
	case regPX:
		c.PX = uint64(v)
	case 0xDC:
		c.PX = c.PX&^0xFFFF | uint64(v&0xFFFF)
	case 0xDD:
		c.PX = c.PX&0xFFFF | uint64(v)<<16
	default:
		c.bad()
	}
}

// ---- conditions ----

func (c *CPU) cond(n uint32) bool {
	if n == always {
		return true
	}
	if n == untilLCE {
		return c.curlcntr() != 1
	}
	if n >= 0x10 {
		return !c.flag(n - 0x10)
	}
	return c.flag(n)
}

// until is a DO loop's ending condition.
// isFlag is whether a condition is one of the flag pins, or its opposite.
func isFlag(cc uint32) bool { return cc&15 >= 9 && cc&15 <= 12 }

func (c *CPU) until(n uint32) bool {
	switch n {
	case always: // forever
		return false
	case untilLCE:
		return c.curlcntr() == 1
	}
	return c.cond(n)
}

func (c *CPU) flag(n uint32) bool {
	s := c.ASTAT
	switch n {
	case 0:
		return s&fAZ != 0
	case 1:
		return c.less(s)
	case 2:
		return s&fAZ != 0 || c.less(s)
	case 3:
		return s&fAC != 0
	case 4:
		return s&fAV != 0
	case 5:
		return s&fMV != 0
	case 6:
		return s&fMN != 0
	case 7:
		return s&fSV != 0
	case 8:
		return s&fSZ != 0
	case 9, 10, 11, 12:
		return c.bus.Flag(int(n - 9))
	case 13:
		return s&fBTF != 0
	}
	return false // bus master: there is only the one processor
}

func (c *CPU) less(s uint32) bool {
	if s&fAF != 0 {
		return s&(fAN|fAZ) == fAN
	}
	return (s&fAN != 0) != (s&fAV != 0 && c.MODE1&m1ALUSAT == 0)
}

// ---- interrupts and running ----

// raise latches interrupt n; it is taken when IMASK allows it.
func (c *CPU) raise(n uint) {
	c.IRPTL |= 1 << n
	if c.IMASK&(1<<n) != 0 {
		c.pending |= 1 << n
	}
}

func (c *CPU) takeIRQ() {
	if c.pending&c.IMASK == 0 {
		return
	}
	c.idle = false
	if c.MODE1&m1IRPTEN == 0 || c.inIRQ || c.delay > 0 {
		return
	}
	n := uint(0)
	for c.pending&c.IMASK>>n&1 == 0 {
		n++
	}
	c.pushPC(c.PC)
	if n >= 6 && n <= 8 { // the IRQ pins save the status too
		c.pushStatus()
	}
	c.PC = 0x20000 + uint32(n)*4
	c.irq = n
	c.inIRQ = true
	c.pending &^= 1 << n
}

func (c *CPU) endIRQ() {
	c.IRPTL &^= 1 << c.irq
	if c.ssp > 0 {
		c.popStatus()
	}
	c.inIRQ = false
}

func (c *CPU) bad() {
	if c.Bad == 0 {
		c.BadAt, c.BadOp = c.PC, c.read48(c.PC)
	}
	c.Bad++
}

// Run runs up to n instructions; it stops early when halted, or waiting on
// the bus, a flag or an interrupt. It reports how many ran.
func (c *CPU) Run(n int) int {
	c.spin = false
	for i := 0; i < n; i++ {
		if c.dmaStatus != 0 {
			c.stepDMA(0)
			c.stepDMA(1)
		}
		if c.Halted {
			return i
		}
		if c.pending != 0 {
			c.takeIRQ()
		}
		if c.idle {
			if c.dmaStatus != 0 {
				continue // the transfer may end it
			}
			c.Stalled = true
			return i
		}
		c.Stalled = false
		c.step()
		if c.Stalled || c.spin {
			return i
		}
	}
	return n
}

func (c *CPU) step() {
	op := c.read48(c.PC)
	pc := c.PC

	// The end of the innermost loop: decide first, jump back after.
	end := c.lsp > 0 && c.loops[c.lsp-1].End == pc
	again, counted := false, false
	if end {
		l := &c.loops[c.lsp-1]
		if l.Code == untilLCE {
			counted = true
			l.Count--
			again = l.Count != 0
		} else {
			// The condition is tested on the flags of three
			// instructions ago, unless the loop is too short.
			now := c.ASTAT
			if int32(pc-c.pcs[c.pcsp]) > 2 {
				c.ASTAT = c.hist[1]
			}
			again = !c.until(l.Code)
			c.ASTAT = now
		}
	}
	// Where a call returns: after the last instruction of a loop, to its
	// start, or out of it.
	c.next, c.leaving = pc+1, end && !again
	if again {
		c.next = c.pcs[c.pcsp]
		c.spin = c.next == pc && isFlag(c.loops[c.lsp-1].Code) // the host changes them
	}

	h := c.hist
	c.hist = [2]uint32{c.ASTAT, h[0]}

	c.jumped = false
	c.exec(op)
	if c.Stalled {
		c.hist = h
		if counted {
			c.loops[c.lsp-1].Count++
		}
		return
	}
	c.Cycles++
	if c.late > 0 {
		if c.late--; c.late == 0 {
			c.swapBanks()
		}
	}
	if c.leaving {
		c.popLoop()
		c.popPC()
	}
	switch {
	case c.jumped:
	case c.delay > 0:
		if c.delay--; c.delay == 0 {
			c.PC = c.target
		} else {
			c.PC++
		}
	case end && again:
		c.PC = c.pcs[c.pcsp]
	default:
		c.PC++
	}
}

// jump goes to a now, or after the next two instructions if delayed.
func (c *CPU) jump(a uint32, delayed bool) {
	a &= 0xFFFFFF
	if delayed {
		c.target, c.delay = a, 3 // this one and the two after
		return
	}
	c.PC, c.jumped = a, true
}

func (c *CPU) call(a uint32, delayed bool) {
	if delayed {
		next := c.PC + 3
		if c.lsp > 0 && c.loops[c.lsp-1].End == next-1 && c.loops[c.lsp-1].Code == always {
			next = c.pcs[c.pcsp]
		}
		c.pushPC(next)
	} else {
		if c.leaving {
			c.leaving = false
			c.popLoop()
			c.popPC()
		}
		c.pushPC(c.next)
	}
	c.jump(a, delayed)
}
