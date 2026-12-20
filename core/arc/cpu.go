// Package arc is an ARCtangent-A5 processor core (the ARCompact
// instruction set: 32-bit and 16-bit instructions, long immediates,
// delay slots, zero-overhead loops, the auxiliary registers and two
// interrupt levels), as in the LeapFrog Leapster. Written from the
// public ARCompact programmer's reference. Memory is little-endian;
// instructions are fetched a 16-bit halfword at a time, the high half of
// a 32-bit instruction (or long immediate) first.
package arc

// Bus is the memory the processor sees.
type Bus interface {
	Read8(a uint32) uint8
	Read16(a uint32) uint16
	Read32(a uint32) uint32
	Write8(a uint32, v uint8)
	Write16(a uint32, v uint16)
	Write32(a uint32, v uint32)
}

// CodeBus is an optional faster way to fetch instructions: CodeAt gives
// the memory holding address a, the address of its first byte (nil where
// instructions must go through Read16) and whether it is read-only (its
// instructions are then decoded once). The memory must not move.
type CodeBus interface {
	CodeAt(a uint32) (mem []byte, base uint32, readOnly bool)
}

// decoded is an instruction fetched from read-only memory.
type decoded struct {
	pc, insn, limm uint32
	size           uint8 // 0: empty
	hasLimm        bool
}

const dcacheSize = 1 << 15

// Register numbers with roles.
const (
	RGP     = 26
	RFP     = 27
	RSP     = 28
	RILink1 = 29
	RILink2 = 30
	RBLink  = 31
	RLPCnt  = 60
	RLimm   = 62
	RPCL    = 63
)

// Auxiliary registers.
const (
	AuxStatus     = 0x00
	AuxSemaphore  = 0x01
	AuxLPStart    = 0x02
	AuxLPEnd      = 0x03
	AuxIdentity   = 0x04
	AuxDebug      = 0x05
	AuxPC         = 0x06
	AuxStatus32   = 0x0A
	AuxStatus32L1 = 0x0B
	AuxStatus32L2 = 0x0C
	AuxMulHi      = 0x12 // the multiplier's high word (r59), for context restores
	AuxCount0     = 0x21
	AuxControl0   = 0x22
	AuxLimit0     = 0x23
	AuxIntVector  = 0x25
	AuxIRQLV12    = 0x43
	AuxCount1     = 0x100
	AuxControl1   = 0x101
	AuxLimit1     = 0x102
	AuxIRQLev     = 0x200
	AuxIRQHint    = 0x201
)

// STATUS32 bits.
const (
	FlagH  = 1 << 0 // halted
	FlagE1 = 1 << 1 // level 1 interrupts enabled
	FlagE2 = 1 << 2 // level 2 interrupts enabled
	FlagA1 = 1 << 3 // in a level 1 interrupt
	FlagA2 = 1 << 4 // in a level 2 interrupt
	FlagAE = 1 << 5 // in an exception
	FlagDE = 1 << 6 // a delayed branch is pending
	FlagU  = 1 << 7 // user mode
	FlagV  = 1 << 8
	FlagC  = 1 << 9
	FlagN  = 1 << 10
	FlagZ  = 1 << 11
	FlagL  = 1 << 12 // zero-overhead loops off
)

// CPU is an ARCtangent-A5.
type CPU struct {
	R        [64]uint32
	PC       uint32
	Status32 uint32
	LPStart  uint32
	LPEnd    uint32
	Aux      map[uint32]uint32 // other auxiliary registers, as written
	IntBase  uint32
	IRQLev   uint32 // a bit an interrupt: 1 = level 2
	Pending  uint32 // interrupt lines raised (a bit each, 3-31)
	Enabled  uint32 // the interrupt-enable mask (AUX_IRQ_ENABLE style; all by default)
	Cycles   uint64
	Bad      uint64
	Sleeping bool
	Limit    uint64 // see Run

	status32L1, status32L2 uint32
	lv12                   uint32 // AUX_IRQ_LV12: levels taken

	// Timers 0 and 1: count, control, limit.
	tCount, tCtrl, tLimit [2]uint32

	// AuxRead/AuxWrite, if set, handle auxiliary registers the core does
	// not (return ok=false to fall back).
	AuxRead  func(r uint32) (uint32, bool)
	AuxWrite func(r, v uint32) bool

	bus Bus

	code     CodeBus // set when bus is a CodeBus
	codeMem  []byte  // the region instructions were last fetched from
	codeBase uint32
	codeRO   bool
	dcache   *[dcacheSize]decoded

	ramBase    uint32 // see FastRAM
	ram        []byte
	ramChanged *uint64
	rom        [2]window

	// the instruction being run
	cur     uint32 // its address
	next    uint32 // the address after it (and its long immediate)
	limm    uint32
	hasLimm bool
	delay   bool   // a delayed branch was taken: run one more, then jump
	target  uint32 // the delayed branch's target
	inDelay bool   // the instruction running is in a delay slot
}

// New makes a processor on bus.
func New(bus Bus) *CPU {
	c := &CPU{bus: bus, Aux: map[uint32]uint32{}, Enabled: 0xFFFFFFF8, dcache: new([dcacheSize]decoded)}
	c.code, _ = bus.(CodeBus)
	return c
}

// SetBus reconnects the bus (after a state is restored).
func (c *CPU) SetBus(b Bus) { c.bus = b }

// Reset starts from the reset vector at the interrupt vector base.
func (c *CPU) Reset() {
	c.Status32 = 0
	c.LPStart, c.LPEnd = 0, 0
	c.PC = c.IntBase
	c.delay, c.Sleeping = false, false
	c.Pending = 0
}

// --- flags ---

func (c *CPU) flag(f uint32) bool { return c.Status32&f != 0 }

func (c *CPU) setZN(v uint32) {
	c.Status32 &^= FlagZ | FlagN
	if v == 0 {
		c.Status32 |= FlagZ
	}
	if v&0x80000000 != 0 {
		c.Status32 |= FlagN
	}
}

func (c *CPU) setF(f uint32, on bool) {
	if on {
		c.Status32 |= f
	} else {
		c.Status32 &^= f
	}
}

// cond tests a five-bit condition code.
func (c *CPU) cond(q uint32) bool {
	z, n, cf, v := c.flag(FlagZ), c.flag(FlagN), c.flag(FlagC), c.flag(FlagV)
	switch q & 31 {
	case 0:
		return true
	case 1:
		return z
	case 2:
		return !z
	case 3:
		return !n
	case 4:
		return n
	case 5:
		return cf
	case 6:
		return !cf
	case 7:
		return v
	case 8:
		return !v
	case 9:
		return !z && n == v
	case 10:
		return n == v
	case 11:
		return n != v
	case 12:
		return z || n != v
	case 13:
		return !cf && !z
	case 14:
		return cf || z
	case 15:
		return !n && !z
	}
	return true // extension conditions: treated as always
}

// --- registers and fetching ---

func (c *CPU) fetch16(a uint32) uint32 {
	a &^= 1
	if o := a - c.codeBase; o+1 < uint32(len(c.codeMem)) {
		return uint32(c.codeMem[o]) | uint32(c.codeMem[o+1])<<8
	}
	if c.code != nil {
		if mem, base, ro := c.code.CodeAt(a); mem != nil {
			c.codeMem, c.codeBase, c.codeRO = mem, base, ro
			if o := a - base; o+1 < uint32(len(mem)) {
				return uint32(mem[o]) | uint32(mem[o+1])<<8
			}
		}
	}
	return uint32(c.bus.Read16(a))
}

func (c *CPU) fetch32(a uint32) uint32 { return c.fetch16(a)<<16 | c.fetch16(a+2) }

// reg reads core register r (62: the long immediate, 63: PCL).
func (c *CPU) reg(r uint32) uint32 {
	switch r {
	case RLimm:
		return c.limm
	case RPCL:
		return c.cur &^ 3
	}
	return c.R[r&63]
}

func (c *CPU) setReg(r, v uint32) {
	switch r {
	case RLimm, RPCL, 61:
		return
	}
	c.R[r&63] = v
}

// r16 maps a 16-bit instruction's 3-bit register field (r0-r3, r12-r15).
func r16(f uint32) uint32 {
	f &= 7
	if f >= 4 {
		return f + 8
	}
	return f
}

// --- the auxiliary registers ---

func (c *CPU) lr(r uint32) uint32 {
	if c.AuxRead != nil {
		if v, ok := c.AuxRead(r); ok {
			return v
		}
	}
	switch r {
	case AuxMulHi:
		return c.R[59]
	case AuxStatus:
		s := c.Status32
		v := (c.PC >> 2) & 0x00FFFFFF
		v |= (s & FlagZ) << 20 // Z -> bit 31
		v |= (s & FlagN) << 20 // N -> 30
		v |= (s & FlagC) << 20 // C -> 29
		v |= (s & FlagV) << 20 // V -> 28
		v |= (s & (FlagE1 | FlagE2)) << 25
		v |= (s & FlagH) << 25
		return v
	case AuxLPStart:
		return c.LPStart
	case AuxLPEnd:
		return c.LPEnd
	case AuxIdentity:
		return 0x00000031 // an ARCtangent-A5 (ARCompact) core
	case AuxDebug:
		if c.Sleeping {
			return 1 << 23
		}
		return 0
	case AuxPC:
		return c.cur
	case AuxStatus32:
		return c.Status32
	case AuxStatus32L1:
		return c.status32L1
	case AuxStatus32L2:
		return c.status32L2
	case AuxCount0:
		return c.tCount[0]
	case AuxControl0:
		return c.tCtrl[0]
	case AuxLimit0:
		return c.tLimit[0]
	case AuxCount1:
		return c.tCount[1]
	case AuxControl1:
		return c.tCtrl[1]
	case AuxLimit1:
		return c.tLimit[1]
	case AuxIntVector:
		return c.IntBase
	case AuxIRQLev:
		return c.IRQLev
	case AuxIRQLV12:
		return c.lv12
	}
	return c.Aux[r]
}

func (c *CPU) sr(r, v uint32) {
	if c.AuxWrite != nil && c.AuxWrite(r, v) {
		return
	}
	switch r {
	case AuxStatus:
		// the legacy register: flags only
		c.Status32 = c.Status32&^(FlagZ|FlagN|FlagC|FlagV|FlagE1|FlagE2) |
			(v>>20)&(FlagZ|FlagN|FlagC|FlagV) | (v>>25)&(FlagE1|FlagE2)
		return
	case AuxLPStart:
		c.LPStart = v &^ 1
		return
	case AuxLPEnd:
		c.LPEnd = v &^ 1
		return
	case AuxMulHi:
		c.R[59] = v
		return
	case AuxStatus32L1:
		c.status32L1 = v
		return
	case AuxStatus32L2:
		c.status32L2 = v
		return
	case AuxCount0:
		c.tCount[0] = v
		return
	case AuxControl0:
		c.tCtrl[0] = v & 0xF
		c.Limit = c.Cycles // Run works out again whether the timers run
		return
	case AuxLimit0:
		c.tLimit[0] = v
		c.Limit = c.Cycles // Run works out again whether the timers run
		return
	case AuxCount1:
		c.tCount[1] = v
		return
	case AuxControl1:
		c.tCtrl[1] = v & 0xF
		c.Limit = c.Cycles // Run works out again whether the timers run
		return
	case AuxLimit1:
		c.tLimit[1] = v
		c.Limit = c.Cycles // Run works out again whether the timers run
		return
	case AuxIntVector:
		c.IntBase = v &^ 0x3FF
		return
	case AuxIRQLev:
		c.IRQLev = v
		return
	case AuxIRQLV12: // writing a 1 clears that level's bit
		c.lv12 &^= v & 3
		return
	}
	c.Aux[r] = v
}

// --- interrupts and timers ---

// Raise sets or clears interrupt line n (3-31).
func (c *CPU) Raise(n int, on bool) {
	if on {
		c.Pending |= 1 << uint(n)
	} else {
		c.Pending &^= 1 << uint(n)
	}
}

// tick runs the two timers for n cycles; a timer whose control bit 0 (IE)
// is set raises its interrupt (3 and 4) on reaching its limit.
func (c *CPU) tick(n uint32) {
	for t := 0; t < 2; t++ {
		if c.tLimit[t] == 0 && c.tCtrl[t] == 0 {
			continue
		}
		before := c.tCount[t]
		c.tCount[t] += n
		lim := c.tLimit[t]
		if lim == 0 {
			lim = 0xFFFFFFFF
		}
		if before < lim && c.tCount[t] >= lim || c.tCount[t] < before {
			c.tCount[t] = 0
			if c.tCtrl[t]&1 != 0 {
				c.tCtrl[t] |= 8 // IP: interrupt pending
				c.Raise(3+t, true)
			}
		}
	}
}

// interrupt takes the highest-priority enabled pending interrupt, if any.
func (c *CPU) interrupt() bool {
	p := c.Pending & c.Enabled
	if p == 0 || c.Status32&(FlagE1|FlagE2) == 0 {
		return false
	}
	for n := uint32(3); n < 32; n++ {
		if p>>n&1 == 0 {
			continue
		}
		lvl2 := c.IRQLev>>n&1 != 0
		// Nesting is governed by the enables alone (taking an interrupt
		// clears them); AUX_IRQ_LV12 records the levels taken, for the
		// kernel to read and clear.
		if lvl2 {
			if !c.flag(FlagE2) {
				continue
			}
			c.status32L2 = c.Status32
			c.R[RILink2] = c.PC
			c.Status32 &^= FlagE1 | FlagE2 | FlagU | FlagDE
			c.lv12 |= 2
		} else {
			if !c.flag(FlagE1) {
				continue
			}
			c.status32L1 = c.Status32
			c.R[RILink1] = c.PC
			c.Status32 &^= FlagE1 | FlagU | FlagDE
			c.lv12 |= 1
		}
		c.Sleeping = false
		c.PC = c.IntBase + n*8
		return true
	}
	return false
}

// --- running ---

// Step runs one instruction (with its delay slot, if it branches with
// one) and returns the cycles it took.
func (c *CPU) Step() int {
	if !c.delay && c.interrupt() {
		c.Cycles += 4
		c.tick(4)
		return 4
	}
	if c.Sleeping || c.Status32&FlagH != 0 {
		c.Cycles += 4
		c.tick(4)
		return 4
	}
	n := c.one()
	c.Cycles += uint64(n)
	c.tick(uint32(n))
	return n
}

// Limit is where Run stops: devices may bring it nearer while it runs
// (when they have something to do sooner).
// Run runs instructions until the cycle count reaches Limit, the
// processor goes to sleep or halts.
func (c *CPU) Run() {
	timers := c.tCtrl != [2]uint32{} || c.tLimit != [2]uint32{}
	for c.Cycles < c.Limit {
		if c.Pending != 0 && !c.delay && c.interrupt() {
			c.Cycles += 4
			c.tick(4)
			continue
		}
		if c.Sleeping || c.Status32&FlagH != 0 {
			return
		}
		// one(), for an instruction decoded before and not in a delay slot
		if e := &c.dcache[c.PC>>1&(dcacheSize-1)]; e.pc == c.PC && e.size != 0 && !c.delay {
			c.cur = c.PC
			c.inDelay = false
			next := c.PC + uint32(e.size)
			c.hasLimm = e.hasLimm
			if e.hasLimm {
				c.limm = e.limm
				next += 4
			}
			c.next, c.PC = next, next
			if e.size == 4 {
				c.exec32(e.insn)
			} else {
				c.exec16(e.insn)
			}
			if c.PC == c.LPEnd && c.Status32&FlagL == 0 && !c.delay && c.PC == c.next {
				cnt := c.R[RLPCnt] - 1
				c.R[RLPCnt] = cnt
				if cnt != 0 {
					c.PC = c.LPStart
				}
			}
			c.Cycles++
			if timers {
				c.tick(1)
			}
			continue
		}
		n := c.one()
		c.Cycles += uint64(n)
		if timers {
			c.tick(uint32(n))
		}
	}
}

// Skip lets n cycles pass with the processor asleep (the core's own
// timers still run).
func (c *CPU) Skip(n uint32) {
	c.Cycles += uint64(n)
	c.tick(n)
}

// one runs a single instruction.
func (c *CPU) one() int {
	pc := c.PC
	c.cur = pc
	c.inDelay = c.delay
	var size, insn uint32
	if e := &c.dcache[pc>>1&(dcacheSize-1)]; e.pc == pc && e.size != 0 {
		// decoded before, from read-only memory
		insn, size = e.insn, uint32(e.size)
		c.next = pc + size
		c.hasLimm = e.hasLimm
		if e.hasLimm {
			c.limm = e.limm
			c.next += 4
		}
	} else {
		h := c.fetch16(pc)
		if h>>11 >= 0x0C { // 16-bit
			insn = h
			size = 2
		} else {
			insn = h<<16 | c.fetch16(pc+2)
			size = 4
		}
		c.next = pc + size
		c.hasLimm = false
		if c.usesLimm(insn, size) {
			c.limm = c.fetch32(c.next)
			c.hasLimm = true
			c.next += 4
		}
		if c.codeRO && pc-c.codeBase < uint32(len(c.codeMem)) {
			*e = decoded{pc: pc, insn: insn, limm: c.limm, size: uint8(size), hasLimm: c.hasLimm}
		}
	}
	taken := c.delay
	tgt := c.target
	c.delay = false
	c.PC = c.next
	if size == 4 {
		c.exec32(insn)
	} else {
		c.exec16(insn)
	}
	if taken { // this was the delay slot of a taken branch
		c.PC = tgt
		return 1
	}
	// zero-overhead loop: reaching LP_END goes back to LP_START
	if c.PC == c.LPEnd && c.Status32&FlagL == 0 && !c.delay && c.PC == c.next {
		cnt := c.R[RLPCnt] - 1
		c.R[RLPCnt] = cnt
		if cnt != 0 {
			c.PC = c.LPStart
		}
	}
	return 1
}

// branchTo jumps (now, or after the delay slot when d).
func (c *CPU) branchTo(t uint32, d bool) {
	if d {
		c.delay = true
		c.target = t
		return
	}
	c.PC = t
}

// usesLimm reports whether an instruction is followed by a long immediate.
func (c *CPU) usesLimm(insn, size uint32) bool {
	if size == 2 {
		switch insn >> 11 {
		case 0x0E: // ADD_S/MOV_S/CMP_S with h
			h := (insn&7)<<3 | insn>>5&7
			return h == RLimm
		}
		return false
	}
	op := insn >> 27
	b := (insn>>24&7 | (insn>>12&7)<<3)
	c6 := insn >> 6 & 63
	switch op {
	case 0x01:
		if insn>>16&1 == 1 { // BRcc
			if insn>>4&1 == 0 {
				return b == RLimm || c6 == RLimm
			}
			return b == RLimm
		}
		return false
	case 0x02: // LD
		return b == RLimm
	case 0x03: // ST
		return b == RLimm || c6 == RLimm
	case 0x04, 0x05, 0x06, 0x07:
		if sub := insn >> 16 & 63; (op == 0x04 && (sub == 0x0A || sub == 0x2A)) || (op <= 0x05 && sub == 0x2F && insn&63 != 0x3F) {
			// MOV, LR and the single-operand group write b and read only
			// c: b = 62 there is a null destination, not a long immediate
			f := insn >> 22 & 3
			return (f == 0 || (f == 3 && insn>>5&1 == 0)) && c6 == RLimm
		}
		f := insn >> 22 & 3
		switch f {
		case 0:
			return b == RLimm || c6 == RLimm
		case 1, 2:
			return b == RLimm
		case 3:
			if insn>>5&1 == 0 {
				return b == RLimm || c6 == RLimm
			}
			return b == RLimm
		}
	}
	return false
}

// --- 32-bit instructions ---

func sext(v uint32, bits uint) uint32 {
	s := 32 - bits
	return uint32(int32(v<<s) >> s)
}

func (c *CPU) exec32(insn uint32) {
	op := insn >> 27
	switch op {
	case 0x00: // Bcc / B
		disp := (insn>>17&0x3FF)<<1 | (insn>>6&0x3FF)<<11
		d := insn>>5&1 != 0
		if insn>>16&1 == 0 {
			disp = sext(disp, 21)
			if c.cond(insn & 31) {
				c.branchTo(c.cur&^3+disp, d)
			}
		} else {
			disp |= (insn & 15) << 21
			disp = sext(disp, 25)
			c.branchTo(c.cur&^3+disp, d)
		}
	case 0x01:
		if insn>>16&1 == 0 { // BLcc / BL
			disp := (insn>>18&0x1FF)<<2 | (insn>>6&0x3FF)<<11
			d := insn>>5&1 != 0
			ret := c.next
			if d {
				ret = c.next + c.slotSize(c.next)
			}
			if insn>>17&1 == 0 {
				disp = sext(disp, 21)
				if c.cond(insn & 31) {
					c.R[RBLink] = ret
					c.branchTo(c.cur&^3+disp, d)
				}
			} else {
				disp |= (insn & 15) << 21
				disp = sext(disp, 25)
				c.R[RBLink] = ret
				c.branchTo(c.cur&^3+disp, d)
			}
			return
		}
		c.brcc(insn)
	case 0x02:
		c.ld32(insn)
	case 0x03:
		c.st32(insn)
	case 0x04:
		c.alu(insn)
	case 0x05:
		c.alu5(insn)
	default:
		c.Bad++
	}
}

// slotSize is the size of the instruction at a (for a delay slot's return).
func (c *CPU) slotSize(a uint32) uint32 {
	h := c.fetch16(a)
	var insn, size uint32
	if h>>11 >= 0x0C {
		insn, size = h, 2
	} else {
		insn, size = h<<16|c.fetch16(a+2), 4
	}
	if c.usesLimm(insn, size) {
		size += 4
	}
	return size
}

func (c *CPU) brcc(insn uint32) {
	b := insn>>24&7 | (insn>>12&7)<<3
	var cv uint32
	if insn>>4&1 == 0 {
		cv = c.reg(insn >> 6 & 63)
	} else {
		cv = insn >> 6 & 63
	}
	bv := c.reg(b)
	disp := sext((insn>>17&0x7F)<<1|(insn>>15&1)<<8, 9)
	d := insn>>5&1 != 0
	var take bool
	switch insn & 15 {
	case 0:
		take = bv == cv
	case 1:
		take = bv != cv
	case 2:
		take = int32(bv) < int32(cv)
	case 3:
		take = int32(bv) >= int32(cv)
	case 4:
		take = bv < cv
	case 5:
		take = bv >= cv
	case 0xE:
		take = bv>>(cv&31)&1 == 0
	case 0xF:
		take = bv>>(cv&31)&1 != 0
	default:
		c.Bad++
	}
	if take {
		c.branchTo(c.cur&^3+disp, d)
	}
}

// load does a load of size zz (0 long, 1 byte, 2 halfword), x: sign-extend.
// FastRAM lets loads and stores in [base, base+len(mem)) go straight to
// mem, skipping the bus; each store that changes memory adds one to
// *changed (the machine's count, for its idle detection). FastROM does
// the same for loads from read-only memory.
func (c *CPU) FastRAM(base uint32, mem []byte, changed *uint64) {
	c.ramBase, c.ram, c.ramChanged = base, mem, changed
}

// FastROM adds a read-only window (up to two).
func (c *CPU) FastROM(base uint32, mem []byte) {
	if c.rom[0].mem == nil {
		c.rom[0] = window{base, mem}
	} else {
		c.rom[1] = window{base, mem}
	}
}

type window struct {
	base uint32
	mem  []byte
}

func (c *CPU) load(a, zz uint32, x bool) uint32 {
	if o := a - c.ramBase; o < uint32(len(c.ram)) && c.ram != nil {
		return loadFrom(c.ram, o, zz, x)
	}
	for i := range c.rom {
		if w := &c.rom[i]; a-w.base < uint32(len(w.mem)) {
			return loadFrom(w.mem, a-w.base, zz, x)
		}
	}
	switch zz {
	case 1:
		v := uint32(c.bus.Read8(a))
		if x {
			v = sext(v, 8)
		}
		return v
	case 2:
		v := uint32(c.bus.Read16(a &^ 1))
		if x {
			v = sext(v, 16)
		}
		return v
	}
	return c.bus.Read32(a &^ 3)
}

func loadFrom(m []byte, o, zz uint32, x bool) uint32 {
	switch zz {
	case 1:
		v := uint32(m[o])
		if x {
			v = sext(v, 8)
		}
		return v
	case 2:
		o &^= 1
		if o+1 >= uint32(len(m)) {
			return 0
		}
		v := uint32(m[o]) | uint32(m[o+1])<<8
		if x {
			v = sext(v, 16)
		}
		return v
	}
	o &^= 3
	if o+3 >= uint32(len(m)) {
		return 0
	}
	return uint32(m[o]) | uint32(m[o+1])<<8 | uint32(m[o+2])<<16 | uint32(m[o+3])<<24
}

func (c *CPU) store(a, zz, v uint32) {
	if o := a - c.ramBase; o < uint32(len(c.ram)) && c.ram != nil {
		m := c.ram
		switch zz {
		case 1:
			if m[o] != byte(v) {
				m[o] = byte(v)
				*c.ramChanged++
			}
		case 2:
			o &^= 1
			if o+1 < uint32(len(m)) && (m[o] != byte(v) || m[o+1] != byte(v>>8)) {
				m[o], m[o+1] = byte(v), byte(v>>8)
				*c.ramChanged++
			}
		default:
			o &^= 3
			if o+3 < uint32(len(m)) {
				w := uint32(m[o]) | uint32(m[o+1])<<8 | uint32(m[o+2])<<16 | uint32(m[o+3])<<24
				if w != v {
					m[o], m[o+1], m[o+2], m[o+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
					*c.ramChanged++
				}
			}
		}
		return
	}
	switch zz {
	case 1:
		c.bus.Write8(a, uint8(v))
	case 2:
		c.bus.Write16(a&^1, uint16(v))
	default:
		c.bus.Write32(a&^3, v)
	}
}

func scale(zz uint32) uint {
	switch zz {
	case 0:
		return 2
	case 2:
		return 1
	}
	return 0
}

func (c *CPU) ld32(insn uint32) {
	b := insn>>24&7 | (insn>>12&7)<<3
	off := sext(insn>>16&0xFF|(insn>>15&1)<<8, 9)
	a := insn & 63
	aa := insn >> 9 & 3
	zz := insn >> 7 & 3
	x := insn>>6&1 != 0
	base := c.reg(b)
	var addr uint32
	switch aa {
	case 0:
		addr = base + off
	case 1: // .a: pre-update
		addr = base + off
		c.setReg(b, addr)
	case 2: // .ab: post-update
		addr = base
		c.setReg(b, base+off)
	case 3: // .as: scaled
		addr = base + off<<scale(zz)
	}
	c.setReg(a, c.load(addr, zz, x))
}

func (c *CPU) st32(insn uint32) {
	b := insn>>24&7 | (insn>>12&7)<<3
	off := sext(insn>>16&0xFF|(insn>>15&1)<<8, 9)
	cr := insn >> 6 & 63
	aa := insn >> 3 & 3
	zz := insn >> 1 & 3
	v := c.reg(cr)
	base := c.reg(b)
	var addr uint32
	switch aa {
	case 0:
		addr = base + off
	case 1:
		addr = base + off
		c.setReg(b, addr)
	case 2:
		addr = base
		c.setReg(b, base+off)
	case 3:
		addr = base + off<<scale(zz)
	}
	c.store(addr, zz, v)
}

// operands decodes a general-format instruction: dest a, sources b, c,
// whether flags are set, and whether it runs (the conditional format).
func (c *CPU) operands(insn uint32) (a, bv, cv uint32, f, run bool) {
	b := insn>>24&7 | (insn>>12&7)<<3
	f = insn>>15&1 != 0
	run = true
	switch insn >> 22 & 3 {
	case 0:
		a = insn & 63
		bv, cv = c.reg(b), c.reg(insn>>6&63)
	case 1:
		a = insn & 63
		bv, cv = c.reg(b), insn>>6&63
	case 2:
		a = b
		bv = c.reg(b)
		cv = sext(insn>>6&63|(insn&63)<<6, 12)
	case 3:
		a = b
		bv = c.reg(b)
		if insn>>5&1 == 0 {
			cv = c.reg(insn >> 6 & 63)
		} else {
			cv = insn >> 6 & 63
		}
		run = c.cond(insn & 31)
	}
	return
}

func (c *CPU) addFlags(x, y, r uint32, carry bool) {
	c.setZN(r)
	c.setF(FlagC, carry)
	c.setF(FlagV, (^(x^y)&(x^r))>>31 != 0)
}

func (c *CPU) subFlags(x, y, r uint32, borrow bool) {
	c.setZN(r)
	c.setF(FlagC, borrow)
	c.setF(FlagV, ((x^y)&(x^r))>>31 != 0)
}

func (c *CPU) add(x, y, cin uint32, f bool) uint32 {
	s := uint64(x) + uint64(y) + uint64(cin)
	r := uint32(s)
	if f {
		c.addFlags(x, y, r, s>>32 != 0)
	}
	return r
}

func (c *CPU) sub(x, y, bin uint32, f bool) uint32 {
	r := x - y - bin
	if f {
		c.subFlags(x, y, r, uint64(x) < uint64(y)+uint64(bin))
	}
	return r
}

func (c *CPU) alu(insn uint32) {
	sub := insn >> 16 & 63
	switch {
	case sub >= 0x30 && sub <= 0x37: // LD a,[b,c]
		c.ldReg(insn)
		return
	case sub == 0x2F:
		c.sop(insn)
		return
	case sub == 0x28: // LP: loop from the next instruction to PCL + offset
		var off uint32
		run := true
		switch insn >> 22 & 3 {
		case 1:
			off = (insn >> 6 & 63) << 1
		case 2:
			off = sext(insn>>6&63|(insn&63)<<6, 12) << 1
		case 3:
			off = (insn >> 6 & 63) << 1
			run = c.cond(insn & 31)
		default:
			off = c.reg(insn>>6&63) << 1
		}
		t := c.cur&^3 + off
		if !run {
			c.PC = t
			return
		}
		c.LPStart = c.next
		c.LPEnd = t
		return
	}
	a, bv, cv, f, run := c.operands(insn)
	if !run {
		return
	}
	var r uint32
	write := true
	switch sub {
	case 0x00:
		r = c.add(bv, cv, 0, f)
	case 0x01:
		var ci uint32
		if c.flag(FlagC) {
			ci = 1
		}
		r = c.add(bv, cv, ci, f)
	case 0x02:
		r = c.sub(bv, cv, 0, f)
	case 0x03:
		var bi uint32
		if c.flag(FlagC) {
			bi = 1
		}
		r = c.sub(bv, cv, bi, f)
	case 0x04:
		r = bv & cv
		if f {
			c.setZN(r)
		}
	case 0x05:
		r = bv | cv
		if f {
			c.setZN(r)
		}
	case 0x06:
		r = bv &^ cv
		if f {
			c.setZN(r)
		}
	case 0x07:
		r = bv ^ cv
		if f {
			c.setZN(r)
		}
	case 0x08: // MAX
		r = bv
		if int32(cv) > int32(bv) {
			r = cv
		}
		if f {
			c.sub(bv, cv, 0, true)
			c.setF(FlagC, int32(cv) >= int32(bv))
		}
	case 0x09: // MIN
		r = bv
		if int32(cv) < int32(bv) {
			r = cv
		}
		if f {
			c.sub(bv, cv, 0, true)
			c.setF(FlagC, int32(cv) <= int32(bv))
		}
	case 0x0A: // MOV b,c
		r = cv
		if f {
			c.setZN(r)
		}
		a = insn>>24&7 | (insn>>12&7)<<3
	case 0x0B: // TST
		if true {
			c.setZN(bv & cv)
		}
		write = false
	case 0x0C: // CMP
		c.sub(bv, cv, 0, true)
		write = false
	case 0x0D: // RCMP
		c.sub(cv, bv, 0, true)
		write = false
	case 0x0E: // RSUB
		r = c.sub(cv, bv, 0, f)
	case 0x0F:
		r = bv | 1<<(cv&31)
		if f {
			c.setZN(r)
		}
	case 0x10:
		r = bv &^ (1 << (cv & 31))
		if f {
			c.setZN(r)
		}
	case 0x11: // BTST
		c.setZN(bv & (1 << (cv & 31)))
		write = false
	case 0x12:
		r = bv ^ 1<<(cv&31)
		if f {
			c.setZN(r)
		}
	case 0x13: // BMSK
		n := cv & 31
		r = bv & uint32(uint64(1)<<(n+1)-1)
		if f {
			c.setZN(r)
		}
	case 0x14:
		r = c.add(bv, cv<<1, 0, f)
	case 0x15:
		r = c.add(bv, cv<<2, 0, f)
	case 0x16:
		r = c.add(bv, cv<<3, 0, f)
	case 0x17:
		r = c.sub(bv, cv<<1, 0, f)
	case 0x18:
		r = c.sub(bv, cv<<2, 0, f)
	case 0x19:
		r = c.sub(bv, cv<<3, 0, f)
	case 0x1A: // MPY (low 32)
		r = uint32(int64(int32(bv)) * int64(int32(cv)))
		if f {
			c.setZN(r)
		}
	case 0x1B: // MPYH
		r = uint32(int64(int32(bv)) * int64(int32(cv)) >> 32)
		if f {
			c.setZN(r)
		}
	case 0x1C: // MPYHU
		r = uint32(uint64(bv) * uint64(cv) >> 32)
		if f {
			c.setZN(r)
		}
	case 0x1D: // MPYU
		r = bv * cv
		if f {
			c.setZN(r)
		}
	case 0x20, 0x21, 0x22, 0x23: // J, J.D, JL, JL.D
		d := sub&1 != 0
		if sub >= 0x22 {
			ret := c.next
			if d {
				ret += c.slotSize(c.next)
			}
			c.R[RBLink] = ret
		}
		src := insn >> 6 & 63
		if f && (src == RILink1 || src == RILink2) { // J.F [ilink]: return from interrupt
			if src == RILink1 {
				c.Status32 = c.status32L1
			} else {
				c.Status32 = c.status32L2
			}
		}
		c.branchTo(cv&^1, d)
		write = false
	case 0x29: // FLAG
		v := cv
		if v&FlagH != 0 {
			c.Status32 |= FlagH
		}
		c.Status32 = c.Status32&^(FlagZ|FlagN|FlagC|FlagV|FlagE1|FlagE2) | v&(FlagZ|FlagN|FlagC|FlagV|FlagE1|FlagE2)
		write = false
	case 0x2A: // LR b,[c]
		a = insn>>24&7 | (insn>>12&7)<<3
		r = c.lr(cv)
	case 0x2B: // SR b,[c]
		c.sr(cv, bv)
		write = false
	default:
		c.Bad++
		write = false
	}
	if write {
		c.setReg(a, r)
	}
}

func (c *CPU) ldReg(insn uint32) {
	b := insn>>24&7 | (insn>>12&7)<<3
	a := insn & 63
	aa := insn >> 22 & 3
	zz := insn >> 17 & 3
	x := insn>>16&1 != 0
	base := c.reg(b)
	off := c.reg(insn >> 6 & 63)
	var addr uint32
	switch aa {
	case 0:
		addr = base + off
	case 1:
		addr = base + off
		c.setReg(b, addr)
	case 2:
		addr = base
		c.setReg(b, base+off)
	case 3:
		addr = base + off<<scale(zz)
	}
	c.setReg(a, c.load(addr, zz, x))
}

// sop runs the single-operand group (major 4, sub-op 0x2F): b = op(c).
func (c *CPU) sop(insn uint32) {
	b := insn>>24&7 | (insn>>12&7)<<3
	f := insn>>15&1 != 0
	var cv uint32
	if insn>>22&3 == 1 {
		cv = insn >> 6 & 63
	} else {
		cv = c.reg(insn >> 6 & 63)
	}
	var r uint32
	switch insn & 63 {
	case 0x00: // ASL
		r = cv << 1
		if f {
			c.setZN(r)
			c.setF(FlagC, cv>>31 != 0)
			c.setF(FlagV, (cv^r)>>31 != 0)
		}
	case 0x01: // ASR
		r = uint32(int32(cv) >> 1)
		if f {
			c.setZN(r)
			c.setF(FlagC, cv&1 != 0)
		}
	case 0x02: // LSR
		r = cv >> 1
		if f {
			c.setZN(r)
			c.setF(FlagC, cv&1 != 0)
		}
	case 0x03: // ROR
		r = cv>>1 | cv<<31
		if f {
			c.setZN(r)
			c.setF(FlagC, cv&1 != 0)
		}
	case 0x04: // RRC
		r = cv >> 1
		if c.flag(FlagC) {
			r |= 1 << 31
		}
		if f {
			c.setZN(r)
			c.setF(FlagC, cv&1 != 0)
		}
	case 0x05:
		r = sext(cv&0xFF, 8)
		if f {
			c.setZN(r)
		}
	case 0x06:
		r = sext(cv&0xFFFF, 16)
		if f {
			c.setZN(r)
		}
	case 0x07:
		r = cv & 0xFF
		if f {
			c.setZN(r)
		}
	case 0x08:
		r = cv & 0xFFFF
		if f {
			c.setZN(r)
		}
	case 0x09: // ABS
		r = cv
		if int32(cv) < 0 {
			r = -cv
		}
		if f {
			c.setF(FlagZ, cv == 0)
			c.setF(FlagN, cv>>31 != 0)
			c.setF(FlagC, cv>>31 != 0)
			c.setF(FlagV, cv == 0x80000000)
		}
	case 0x0A:
		r = ^cv
		if f {
			c.setZN(r)
		}
	case 0x0B: // RLC
		r = cv << 1
		if c.flag(FlagC) {
			r |= 1
		}
		if f {
			c.setZN(r)
			c.setF(FlagC, cv>>31 != 0)
		}
	case 0x0C: // EX b,[c]
		old := c.bus.Read32(cv &^ 3)
		c.bus.Write32(cv&^3, c.reg(b))
		r = old
	case 0x3F: // zero-operand group
		c.zop(insn>>24&7 | (insn>>12&7)<<3)
		return
	default:
		c.Bad++
		return
	}
	c.setReg(b, r)
}

func (c *CPU) zop(op uint32) {
	switch op {
	case 0x01: // SLEEP
		c.Sleeping = true
		c.Status32 |= FlagE1 | FlagE2
	case 0x02: // SWI / TRAP0
		c.Bad++
	case 0x03: // SYNC
	case 0x04: // RTIE
		if c.flag(FlagA2) {
			c.Status32 = c.status32L2
			c.PC = c.R[RILink2]
		} else {
			c.Status32 = c.status32L1
			c.PC = c.R[RILink1]
		}
	case 0x05: // BRK
		c.Status32 |= FlagH
		c.PC = c.cur
	default:
		c.Bad++
	}
}

// alu5 is the extension group (major 5): multi-bit shifts, saturating
// arithmetic, SWAP, NORM.
func (c *CPU) alu5(insn uint32) {
	sub := insn >> 16 & 63
	if sub == 0x2F {
		b := insn>>24&7 | (insn>>12&7)<<3
		f := insn>>15&1 != 0
		var cv uint32
		if insn>>22&3 == 1 {
			cv = insn >> 6 & 63
		} else {
			cv = c.reg(insn >> 6 & 63)
		}
		var r uint32
		switch insn & 63 {
		case 0x00: // SWAP
			r = cv<<16 | cv>>16
		case 0x01: // NORM
			if int32(cv) < 0 {
				r = uint32(countLead(^cv) - 1)
			} else {
				r = uint32(countLead(cv) - 1)
			}
			if cv == 0 {
				r = 0
			}
		case 0x08: // NORMW
			v := cv & 0xFFFF
			if v&0x8000 != 0 {
				v = ^v & 0xFFFF
			}
			r = uint32(countLead(v<<16) - 1)
			if cv&0xFFFF == 0 {
				r = 0
			}
		case 0x05: // ABSS
			r = cv
			if int32(cv) < 0 {
				if cv == 0x80000000 {
					r = 0x7FFFFFFF
				} else {
					r = -cv
				}
			}
		case 0x07: // NEGS
			if cv == 0x80000000 {
				r = 0x7FFFFFFF
			} else {
				r = -cv
			}
		default:
			c.Bad++
			return
		}
		if f {
			c.setZN(r)
		}
		c.setReg(b, r)
		return
	}
	a, bv, cv, f, run := c.operands(insn)
	if !run {
		return
	}
	n := cv & 31
	var r uint32
	switch sub {
	case 0x00: // ASL a,b,c
		r = bv << n
		if f {
			c.setZN(r)
			c.setF(FlagC, n != 0 && bv>>(32-n)&1 != 0)
		}
	case 0x01: // LSR
		r = bv >> n
		if f {
			c.setZN(r)
			c.setF(FlagC, n != 0 && bv>>(n-1)&1 != 0)
		}
	case 0x02: // ASR
		r = uint32(int32(bv) >> n)
		if f {
			c.setZN(r)
			c.setF(FlagC, n != 0 && bv>>(n-1)&1 != 0)
		}
	case 0x03: // ROR
		r = bv>>n | bv<<(32-n)
		if f {
			c.setZN(r)
			c.setF(FlagC, n != 0 && bv>>(n-1)&1 != 0)
		}
	case 0x04, 0x05: // MUL64 / MULU64: the low word in r57 and r58, the high word in r59
		var p uint64
		if sub == 4 {
			p = uint64(int64(int32(bv)) * int64(int32(cv)))
		} else {
			p = uint64(bv) * uint64(cv)
		}
		c.setMul(p)
		return
	case 0x06: // ADDS
		s := int64(int32(bv)) + int64(int32(cv))
		r = sat32(s)
	case 0x07: // SUBS
		s := int64(int32(bv)) - int64(int32(cv))
		r = sat32(s)
	default:
		c.Bad++
		return
	}
	c.setReg(a, r)
}

func sat32(s int64) uint32 {
	if s > 0x7FFFFFFF {
		return 0x7FFFFFFF
	}
	if s < -0x80000000 {
		return 0x80000000
	}
	return uint32(int32(s))
}

func countLead(v uint32) int {
	n := 0
	for i := 31; i >= 0 && v>>uint(i)&1 == 0; i-- {
		n++
	}
	return n
}

// --- 16-bit instructions ---

func (c *CPU) exec16(insn uint32) {
	op := insn >> 11
	b := r16(insn >> 8)
	cc := r16(insn >> 5)
	a3 := r16(insn)
	switch op {
	case 0x0C:
		bv, cv := c.R[b], c.R[cc]
		switch insn >> 3 & 3 {
		case 0:
			c.R[a3] = c.load(bv+cv, 0, false)
		case 1:
			c.R[a3] = c.load(bv+cv, 1, false)
		case 2:
			c.R[a3] = c.load(bv+cv, 2, false)
		case 3:
			c.R[a3] = bv + cv
		}
	case 0x0D:
		u := insn & 7
		bv := c.R[b]
		switch insn >> 3 & 3 {
		case 0:
			c.R[cc] = bv + u
		case 1:
			c.R[cc] = bv - u
		case 2:
			c.R[cc] = bv << u
		case 3:
			c.R[cc] = uint32(int32(bv) >> u)
		}
	case 0x0E:
		h := (insn&7)<<3 | insn>>5&7
		hv := c.reg(h)
		switch insn >> 3 & 3 {
		case 0:
			c.R[b] += hv
		case 1:
			c.R[b] = hv
		case 2:
			c.sub(c.R[b], hv, 0, true)
		case 3:
			c.setReg(h, c.R[b])
		}
	case 0x0F:
		c.gen16(insn, b, cc)
	case 0x10:
		c.R[cc] = c.load(c.R[b]+(insn&31)<<2, 0, false)
	case 0x11:
		c.R[cc] = c.load(c.R[b]+insn&31, 1, false)
	case 0x12:
		c.R[cc] = c.load(c.R[b]+(insn&31)<<1, 2, false)
	case 0x13:
		c.R[cc] = c.load(c.R[b]+(insn&31)<<1, 2, true)
	case 0x14:
		c.store(c.R[b]+(insn&31)<<2, 0, c.R[cc])
	case 0x15:
		c.store(c.R[b]+insn&31, 1, c.R[cc])
	case 0x16:
		c.store(c.R[b]+(insn&31)<<1, 2, c.R[cc])
	case 0x17:
		u := insn & 31
		v := c.R[b]
		switch insn >> 5 & 7 {
		case 0:
			v <<= u
		case 1:
			v >>= u
		case 2:
			v = uint32(int32(v) >> u)
		case 3:
			v -= u
		case 4:
			v |= 1 << u
		case 5:
			v &^= 1 << u
		case 6:
			v &= uint32(uint64(1)<<(u+1) - 1)
		case 7:
			c.setZN(v & (1 << u))
			return
		}
		c.R[b] = v
	case 0x18:
		u := (insn & 31) << 2
		sp := c.R[RSP]
		switch insn >> 5 & 7 {
		case 0:
			c.R[b] = c.load(sp+u, 0, false)
		case 1:
			c.R[b] = c.load(sp+u, 1, false)
		case 2:
			c.store(sp+u, 0, c.R[b])
		case 3:
			c.store(sp+u, 1, c.R[b])
		case 4:
			c.R[b] = sp + u
		case 5:
			if insn>>8&7 == 0 {
				c.R[RSP] = sp + u
			} else {
				c.R[RSP] = sp - u
			}
		case 6: // POP_S
			v := c.load(sp, 0, false)
			c.R[RSP] = sp + 4
			if insn&31 == 0x11 {
				c.R[RBLink] = v
			} else {
				c.R[b] = v
			}
		case 7: // PUSH_S
			v := c.R[b]
			if insn&31 == 0x11 {
				v = c.R[RBLink]
			}
			c.R[RSP] = sp - 4
			c.store(sp-4, 0, v)
		}
	case 0x19:
		gp := c.R[RGP]
		s := insn & 0x1FF
		switch insn >> 9 & 3 {
		case 0:
			c.R[0] = c.load(gp+sext(s, 9)<<2, 0, false)
		case 1:
			c.R[0] = c.load(gp+sext(s, 9), 1, false)
		case 2:
			c.R[0] = c.load(gp+sext(s, 9)<<1, 2, false)
		case 3:
			c.R[0] = gp + sext(s, 9)<<2
		}
	case 0x1A:
		c.R[b] = c.load(c.cur&^3+(insn&0xFF)<<2, 0, false)
	case 0x1B:
		c.R[b] = insn & 0xFF
	case 0x1C:
		u := insn & 0x7F
		if insn>>7&1 == 0 {
			c.R[b] += u
		} else {
			c.sub(c.R[b], u, 0, true)
		}
	case 0x1D:
		disp := sext((insn&0x7F)<<1, 8)
		z := c.R[b] == 0
		if (insn>>7&1 == 0) == z {
			c.PC = c.cur&^3 + disp
		}
	case 0x1E:
		switch insn >> 9 & 3 {
		case 0:
			c.PC = c.cur&^3 + sext((insn&0x1FF)<<1, 10)
		case 1:
			if c.flag(FlagZ) {
				c.PC = c.cur&^3 + sext((insn&0x1FF)<<1, 10)
			}
		case 2:
			if !c.flag(FlagZ) {
				c.PC = c.cur&^3 + sext((insn&0x1FF)<<1, 10)
			}
		case 3:
			q := [8]uint32{9, 10, 11, 12, 13, 6, 5, 14}[insn>>6&7]
			if c.cond(q) {
				c.PC = c.cur&^3 + sext((insn&0x3F)<<1, 7)
			}
		}
	case 0x1F:
		c.R[RBLink] = c.next
		c.PC = c.cur&^3 + sext((insn&0x7FF)<<2, 13)
	default:
		c.Bad++
	}
}

func (c *CPU) gen16(insn, b, cc uint32) {
	bv, cv := c.R[b], c.R[cc]
	switch insn & 31 {
	case 0x00:
		switch insn >> 5 & 7 {
		case 0, 1: // J_S [b], J_S.D [b]
			c.branchTo(bv&^1, insn>>5&1 != 0)
		case 2, 3: // JL_S [b], JL_S.D
			d := insn>>5&1 != 0
			ret := c.next
			if d {
				ret += c.slotSize(c.next)
			}
			c.R[RBLink] = ret
			c.branchTo(bv&^1, d)
		case 6: // SUB_S.NE b,b,b
			if !c.flag(FlagZ) {
				c.R[b] = 0
			}
		case 7:
			switch insn >> 8 & 7 {
			case 0: // NOP_S
			case 1: // UNIMP_S
				c.Bad++
			case 4: // JEQ_S [blink]
				if c.flag(FlagZ) {
					c.PC = c.R[RBLink] &^ 1
				}
			case 5:
				if !c.flag(FlagZ) {
					c.PC = c.R[RBLink] &^ 1
				}
			case 6:
				c.PC = c.R[RBLink] &^ 1
			case 7:
				c.branchTo(c.R[RBLink]&^1, true)
			default:
				c.Bad++
			}
		default:
			c.Bad++
		}
	case 0x02:
		c.R[b] = bv - cv
	case 0x04:
		c.R[b] = bv & cv
	case 0x05:
		c.R[b] = bv | cv
	case 0x06:
		c.R[b] = bv &^ cv
	case 0x07:
		c.R[b] = bv ^ cv
	case 0x0B:
		c.setZN(bv & cv)
	case 0x0C: // MUL64_S
		c.setMul(uint64(int64(int32(bv)) * int64(int32(cv))))
	case 0x0D:
		c.R[b] = sext(cv&0xFF, 8)
	case 0x0E:
		c.R[b] = sext(cv&0xFFFF, 16)
	case 0x0F:
		c.R[b] = cv & 0xFF
	case 0x10:
		c.R[b] = cv & 0xFFFF
	case 0x11:
		r := cv
		if int32(cv) < 0 {
			r = -cv
		}
		c.R[b] = r
	case 0x12:
		c.R[b] = ^cv
	case 0x13:
		c.R[b] = -cv
	case 0x14:
		c.R[b] = bv + cv<<1
	case 0x15:
		c.R[b] = bv + cv<<2
	case 0x16:
		c.R[b] = bv + cv<<3
	case 0x18:
		c.R[b] = bv << (cv & 31)
	case 0x19:
		c.R[b] = bv >> (cv & 31)
	case 0x1A:
		c.R[b] = uint32(int32(bv) >> (cv & 31))
	case 0x1B:
		c.R[b] = cv << 1
	case 0x1C:
		c.R[b] = uint32(int32(cv) >> 1)
	case 0x1D:
		c.R[b] = cv >> 1
	case 0x1E: // TRAP_S
		c.Bad++
	case 0x1F: // BRK_S
		c.Status32 |= FlagH
		c.PC = c.cur
	default:
		c.Bad++
	}
}

// setMul stores a 64-bit product. On the ARCtangent-A5 the compiler reads
// the low word from r58 (MLO) and the high word from r59 (MHI). A context
// restore rebuilds them with "mulu64 lo,1" and then writes the high word to
// the MULHI auxiliary register (0x12); r57 keeps the low word too for code
// written for the later cores.
func (c *CPU) setMul(p uint64) {
	c.R[57] = uint32(p)
	c.R[58] = uint32(p)
	c.R[59] = uint32(p >> 32)
}
