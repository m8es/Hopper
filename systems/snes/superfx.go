package snes

// The Super FX (GSU, in Star Fox, Yoshi's Island, Doom and others): a 16-bit
// RISC processor with sixteen registers, its own RAM (game pak RAM, banks
// $70-$71) and a plotter that draws pixels into SNES-format tiles in that
// RAM. Written from the public documentation (nocash's fullsnes and the
// instruction set as Nintendo's manual lists it). The 512-byte code cache
// and the two pixel caches are modelled: games copy code into the first,
// and rely on plots staying in the second until RPIX flushes them (STOP
// does not), even across RAM writes made in between.

type superFX struct {
	m *Machine

	r          [16]uint16
	sfr        uint16
	pbr, rombr byte
	rambr      byte
	cfgr, scbr byte
	clsr, scmr byte
	por, colr  byte
	cbr        uint16
	cache      [0x200]byte
	cacheOK    [32]bool // which 16-byte cache lines hold code

	sreg, dreg int
	pipe       byte // the next instruction, fetched (the delay slot)
	lastRAM    uint16
	clock      uint64
	running    bool
	latch      byte      // low byte of a register write from the console
	pix        [2]pixRow // primary and secondary pixel caches
	Steps      uint64
	Plots      uint64
}

// pixRow is one pixel cache: eight pixels of one tile row waiting to be
// written to RAM. pend marks the pixels plotted (bit 7 is the leftmost).
type pixRow struct {
	addr uint32 // the row's address in RAM
	bpp  int
	pend byte
	c    [8]byte
}

const (
	sfrZ    = 1 << 1
	sfrCY   = 1 << 2
	sfrS    = 1 << 3
	sfrOV   = 1 << 4
	sfrGO   = 1 << 5
	sfrR    = 1 << 6
	sfrALT1 = 1 << 8
	sfrALT2 = 1 << 9
	sfrB    = 1 << 12
	sfrIRQ  = 1 << 15
)

func newSuperFX(m *Machine) *superFX {
	// The GSU's RAM size is in the extended header (1 KB << n); games
	// without one have 32 KB. Smaller sizes mirror, which games rely on.
	size := 0x8000
	if r := m.Cart.ROM; len(r) > 0x7FDA {
		const h = 0x7FC0 // Super FX boards are all LoROM
		if r[h+0x1A] == 0x33 && r[h-3] >= 4 && r[h-3] <= 7 {
			size = 1024 << r[h-3]
		}
	}
	if len(m.SRAM) != size {
		ram := make([]byte, size)
		copy(ram, m.SRAM)
		m.SRAM = ram
		m.Cart.SRAM = ram
	}
	return &superFX{m: m}
}

// --- memory as the GSU sees it ---

func (g *superFX) romByte(bank byte, off uint16) byte {
	r := g.m.Cart.ROM
	var a uint32
	switch {
	case bank&0x7F < 0x40:
		a = uint32(bank&0x3F)<<15 | uint32(off&0x7FFF)
	default:
		a = uint32(bank&0x1F)<<16 | uint32(off)
	}
	return r[a%uint32(len(r))]
}

func (g *superFX) ram(a uint32) *byte {
	r := g.m.SRAM
	return &r[a%uint32(len(r))]
}

func (g *superFX) fetchAt(bank byte, off uint16) byte {
	if bank >= 0x70 && bank < 0x72 {
		return *g.ram(uint32(bank&1)<<16 | uint32(off))
	}
	return g.romByte(bank, off)
}

func (g *superFX) fetch() byte {
	a := g.r[15]
	g.r[15]++
	if o := a - g.cbr; o < 0x200 {
		if !g.cacheOK[o>>4] {
			base := g.cbr + o&^15
			for i := uint16(0); i < 16; i++ {
				g.cache[o&^15+i] = g.fetchAt(g.pbr, base+i)
			}
			g.cacheOK[o>>4] = true
		}
		return g.cache[o]
	}
	return g.fetchAt(g.pbr, a)
}

// flushCache empties the code cache and moves it to base.
func (g *superFX) flushCache(base uint16) {
	g.cbr = base
	g.cacheOK = [32]bool{}
}

func (g *superFX) ramAddr(a uint16) uint32 { return uint32(g.rambr&1)<<16 | uint32(a) }

func (g *superFX) readWord(a uint16) uint16 {
	g.lastRAM = a
	lo := *g.ram(g.ramAddr(a))
	hi := *g.ram(g.ramAddr(a ^ 1))
	return uint16(lo) | uint16(hi)<<8
}

func (g *superFX) writeWord(a, v uint16) {
	g.lastRAM = a
	*g.ram(g.ramAddr(a)) = byte(v)
	*g.ram(g.ramAddr(a ^ 1)) = byte(v >> 8)
	g.m.SRAMDirty = true
}

func (g *superFX) readByte(a uint16) byte {
	g.lastRAM = a
	return *g.ram(g.ramAddr(a))
}

func (g *superFX) writeByte(a uint16, v byte) {
	g.lastRAM = a
	*g.ram(g.ramAddr(a)) = v
	g.m.SRAMDirty = true
}

func (g *superFX) romBuf() byte { return g.romByte(g.rombr, g.r[14]) }

// --- the console's side ---

func (g *superFX) snesRead(bank byte, off uint16) (byte, bool) {
	b := bank & 0x7F
	switch {
	case b < 0x40:
		switch {
		case off >= 0x3000 && off < 0x3500:
			return g.readReg(off), true
		case off >= 0x6000 && off < 0x8000:
			return *g.ram(uint32(off - 0x6000)), true
		case off >= 0x8000:
			return g.romByte(b, off), true
		}
	case b < 0x60:
		return g.romByte(b, off), true
	case b >= 0x70 && b < 0x72:
		return *g.ram(uint32(b&1)<<16 | uint32(off)), true
	}
	return 0, false
}

func (g *superFX) snesWrite(bank byte, off uint16, v byte) bool {
	b := bank & 0x7F
	switch {
	case b < 0x40:
		switch {
		case off >= 0x3000 && off < 0x3500:
			g.writeReg(off, v)
			return true
		case off >= 0x6000 && off < 0x8000:
			*g.ram(uint32(off - 0x6000)) = v
			g.m.SRAMDirty = true
			return true
		case off >= 0x8000:
			return true
		}
	case b < 0x60:
		return true
	case b >= 0x70 && b < 0x72:
		*g.ram(uint32(b&1)<<16 | uint32(off)) = v
		g.m.SRAMDirty = true
		return true
	}
	return false
}

func (g *superFX) readReg(off uint16) byte {
	off &= 0x3FF | 0x3000
	switch {
	case off < 0x3020:
		r := g.r[(off-0x3000)>>1]
		if off&1 != 0 {
			return byte(r >> 8)
		}
		return byte(r)
	case off == 0x3030:
		return byte(g.sfr)
	case off == 0x3031:
		v := byte(g.sfr >> 8)
		g.sfr &^= sfrIRQ
		return v
	case off == 0x3034:
		return g.pbr
	case off == 0x3036:
		return g.rombr
	case off == 0x303B:
		return 4
	case off == 0x303C:
		return g.rambr
	case off == 0x303E:
		return byte(g.cbr)
	case off == 0x303F:
		return byte(g.cbr >> 8)
	case off >= 0x3100 && off < 0x3300:
		return g.cache[(off-0x3100+g.cbr)&0x1FF]
	}
	return 0
}

func (g *superFX) writeReg(off uint16, v byte) {
	switch {
	case off < 0x3020:
		i := (off - 0x3000) >> 1
		if off&1 == 0 {
			g.latch = v
			return
		}
		g.r[i] = uint16(g.latch) | uint16(v)<<8
		if i == 15 {
			g.start()
		}
	case off == 0x3030:
		g.sfr = g.sfr&0xFF00 | uint16(v)
		if v&sfrGO == 0 {
			g.running = false
			g.flushCache(0)
		} else {
			g.start()
		}
	case off == 0x3031:
		g.sfr = g.sfr&0x00FF | uint16(v)<<8
	case off == 0x3034:
		g.pbr = v
	case off == 0x3037:
		g.cfgr = v
	case off == 0x3038:
		g.scbr = v
	case off == 0x3039:
		g.clsr = v
	case off == 0x303A:
		g.scmr = v
	case off == 0x303C:
		g.rambr = v
	case off >= 0x3100 && off < 0x3300:
		i := (off - 0x3100 + g.cbr) & 0x1FF
		g.cache[i] = v
		if i&15 == 15 {
			g.cacheOK[i>>4] = true
		}
	}
}

func (g *superFX) start() {
	g.sfr |= sfrGO
	g.running = true
	g.sreg, g.dreg = 0, 0
	g.sfr &^= sfrALT1 | sfrALT2 | sfrB
	g.pipe = g.fetch()
}

// snesIRQ reports the GSU's interrupt (raised by STOP).
func (g *superFX) snesIRQ() bool { return g.sfr&sfrIRQ != 0 && g.cfgr&0x80 == 0 }

// runTo lets the GSU catch up with the console's clock.
func (g *superFX) runTo(t uint64) {
	if !g.running {
		g.clock = t
		return
	}
	per := uint64(2) // master clocks an instruction (10.7 MHz)
	if g.clsr&1 != 0 {
		per = 1
	}
	for g.running && g.clock < t {
		g.step()
		g.clock += per * 2
	}
	if !g.running {
		g.clock = t
	}
}

// --- the processor ---

func (g *superFX) setSZ(v uint16) {
	g.sfr &^= sfrS | sfrZ
	if v&0x8000 != 0 {
		g.sfr |= sfrS
	}
	if v == 0 {
		g.sfr |= sfrZ
	}
}

func (g *superFX) setCY(on bool) {
	if on {
		g.sfr |= sfrCY
	} else {
		g.sfr &^= sfrCY
	}
}

func (g *superFX) setOV(on bool) {
	if on {
		g.sfr |= sfrOV
	} else {
		g.sfr &^= sfrOV
	}
}

func (g *superFX) flag(f uint16) bool { return g.sfr&f != 0 }

// setD writes the destination register (R15 is the program counter: the
// instruction already fetched still runs).
func (g *superFX) setD(v uint16) { g.r[g.dreg] = v }

func (g *superFX) reset() {
	g.sfr &^= sfrALT1 | sfrALT2 | sfrB
	g.sreg, g.dreg = 0, 0
}

// imm reads an operand byte (from the pipeline).
func (g *superFX) imm() byte {
	v := g.pipe
	g.pipe = g.fetch()
	return v
}

func (g *superFX) step() {
	g.Steps++
	op := g.pipe
	g.pipe = g.fetch()
	alt := g.sfr >> 8 & 3
	n := int(op & 15)
	// R15 reads as the address of the byte after this instruction, as
	// a source or as an operand (Yoshi's Island jumps through tables with
	// ADD R15)
	s, rn := g.r[g.sreg], g.r[n]
	if g.sreg == 15 {
		s--
	}
	if n == 15 {
		rn--
	}
	switch op >> 4 {
	case 0:
		switch op {
		case 0x00: // STOP
			g.running = false
			g.sfr &^= sfrGO
			g.sfr |= sfrIRQ
			g.reset()
		case 0x01: // NOP
			g.reset()
		case 0x02: // CACHE
			if b := (g.r[15] - 1) &^ 15; b != g.cbr {
				g.flushCache(b)
			}
			g.reset()
		case 0x03: // LSR
			g.setCY(s&1 != 0)
			v := s >> 1
			g.setD(v)
			g.setSZ(v)
			g.reset()
		case 0x04: // ROL
			v := s<<1 | uint16(g.sfr>>2&1)
			g.setCY(s&0x8000 != 0)
			g.setD(v)
			g.setSZ(v)
			g.reset()
		default: // branches: the byte after the offset runs first
			e := int8(g.imm())
			var taken bool
			sv := g.flag(sfrS) != g.flag(sfrOV)
			switch op {
			case 0x05:
				taken = true
			case 0x06:
				taken = !sv
			case 0x07:
				taken = sv
			case 0x08:
				taken = !g.flag(sfrZ)
			case 0x09:
				taken = g.flag(sfrZ)
			case 0x0A:
				taken = !g.flag(sfrS)
			case 0x0B:
				taken = g.flag(sfrS)
			case 0x0C:
				taken = !g.flag(sfrCY)
			case 0x0D:
				taken = g.flag(sfrCY)
			case 0x0E:
				taken = !g.flag(sfrOV)
			case 0x0F:
				taken = g.flag(sfrOV)
			}
			if taken {
				g.r[15] = g.r[15] - 1 + uint16(int16(e))
			}
		}
	case 1: // TO / MOVE
		if g.flag(sfrB) {
			g.r[n] = s
			g.reset()
		} else {
			g.dreg = n
		}
	case 2: // WITH
		g.sreg, g.dreg = n, n
		g.sfr |= sfrB
	case 3:
		switch {
		case n < 12: // STW / STB (Rn)
			if alt&1 != 0 {
				g.writeByte(g.r[n], byte(s))
			} else {
				g.writeWord(g.r[n], s)
			}
			g.reset()
		case n == 12: // LOOP
			g.r[12]--
			g.setSZ(g.r[12])
			if g.r[12] != 0 {
				g.r[15] = g.r[13]
			}
			g.reset()
		case n == 13:
			g.sfr = g.sfr&^(sfrALT1|sfrALT2) | sfrALT1
		case n == 14:
			g.sfr = g.sfr&^(sfrALT1|sfrALT2) | sfrALT2
		default:
			g.sfr |= sfrALT1 | sfrALT2
		}
	case 4:
		switch {
		case n < 12: // LDW / LDB (Rn)
			if alt&1 != 0 {
				g.setD(uint16(g.readByte(g.r[n])))
			} else {
				g.setD(g.readWord(g.r[n]))
			}
		case n == 12: // PLOT / RPIX
			if alt&1 != 0 {
				v := uint16(g.rpix())
				g.setD(v)
				g.setSZ(v)
			} else {
				g.plot()
			}
		case n == 13: // SWAP
			v := s>>8 | s<<8
			g.setD(v)
			g.setSZ(v)
		case n == 14: // COLOR / CMODE
			if alt&1 != 0 {
				g.por = byte(s) & 0x1F
			} else {
				g.color(byte(s))
			}
		default: // NOT
			v := ^s
			g.setD(v)
			g.setSZ(v)
		}
		g.reset()
	case 5: // ADD, ADC, ADD #, ADC #
		var b uint16 = rn
		if alt&2 != 0 {
			b = uint16(n)
		}
		c := uint32(0)
		if alt&1 != 0 && g.flag(sfrCY) {
			c = 1
		}
		r := uint32(s) + uint32(b) + c
		g.setCY(r > 0xFFFF)
		g.setOV(^(s^b)&(s^uint16(r))&0x8000 != 0)
		g.setD(uint16(r))
		g.setSZ(uint16(r))
		g.reset()
	case 6: // SUB, SBC, SUB #, CMP
		var b uint16 = rn
		if alt == 2 {
			b = uint16(n)
		}
		c := int32(0)
		if alt == 1 && !g.flag(sfrCY) {
			c = 1
		}
		r := int32(s) - int32(b) - c
		g.setCY(r >= 0)
		g.setOV((s^b)&(s^uint16(r))&0x8000 != 0)
		if alt != 3 {
			g.setD(uint16(r))
		}
		g.setSZ(uint16(r))
		g.reset()
	case 7:
		if n == 0 { // MERGE
			v := g.r[7]&0xFF00 | g.r[8]>>8
			g.setD(v)
			g.sfr &^= sfrS | sfrZ | sfrCY | sfrOV
			if v&0x8080 != 0 {
				g.sfr |= sfrS
			}
			if v&0xF0F0 == 0 {
				g.sfr |= sfrZ
			}
			if v&0xE0E0 != 0 {
				g.sfr |= sfrCY
			}
			if v&0xC0C0 != 0 {
				g.sfr |= sfrOV
			}
		} else { // AND, BIC, AND #, BIC #
			b := rn
			if alt&2 != 0 {
				b = uint16(n)
			}
			if alt&1 != 0 {
				b = ^b
			}
			v := s & b
			g.setD(v)
			g.setSZ(v)
		}
		g.reset()
	case 8: // MULT, UMULT (and #)
		b := rn
		if alt&2 != 0 {
			b = uint16(n)
		}
		var v uint16
		if alt&1 != 0 {
			v = uint16(s&0xFF) * uint16(b&0xFF)
		} else {
			v = uint16(int16(int8(s)) * int16(int8(b)))
		}
		g.setD(v)
		g.setSZ(v)
		g.reset()
	case 9:
		switch {
		case n == 0: // SBK
			g.writeWord(g.lastRAM, s)
		case n <= 4: // LINK
			g.r[11] = g.r[15] + uint16(n) - 1
		case n == 5: // SEX
			v := uint16(int16(int8(s)))
			g.setD(v)
			g.setSZ(v)
		case n == 6: // ASR / DIV2
			g.setCY(s&1 != 0)
			v := uint16(int16(s) >> 1)
			if alt&1 != 0 && s == 0xFFFF {
				v = 0
			}
			g.setD(v)
			g.setSZ(v)
		case n == 7: // ROR
			v := s>>1 | uint16(g.sfr>>2&1)<<15
			g.setCY(s&1 != 0)
			g.setD(v)
			g.setSZ(v)
		case n <= 13: // JMP / LJMP
			if alt&1 != 0 {
				g.pbr = byte(g.r[n])
				g.r[15] = s
				g.flushCache(s &^ 15)
				g.pipe = g.fetch()
			} else {
				g.r[15] = g.r[n]
			}
		case n == 14: // LOB
			v := s & 0xFF
			g.setD(v)
			g.sfr &^= sfrS | sfrZ
			if v&0x80 != 0 {
				g.sfr |= sfrS
			}
			if v == 0 {
				g.sfr |= sfrZ
			}
		default: // FMULT / LMULT
			p := int32(int16(s)) * int32(int16(g.r[6]))
			if alt&1 != 0 {
				g.r[4] = uint16(p)
			}
			v := uint16(p >> 16)
			g.setD(v)
			g.setCY(p&0x8000 != 0)
			g.setSZ(v)
		}
		g.reset()
	case 0xA: // IBT, LMS, SMS
		k := g.imm()
		switch alt {
		case 1:
			g.r[n] = g.readWord(uint16(k) << 1)
		case 2:
			g.writeWord(uint16(k)<<1, rn)
		default:
			g.r[n] = uint16(int16(int8(k)))
		}
		g.reset()
	case 0xB: // FROM / MOVES
		if g.flag(sfrB) {
			v := rn
			g.setD(v)
			g.setSZ(v)
			g.setOV(v&0x80 != 0)
			g.reset()
		} else {
			g.sreg = n
		}
	case 0xC:
		if n == 0 { // HIB
			v := s >> 8
			g.setD(v)
			g.sfr &^= sfrS | sfrZ
			if v&0x80 != 0 {
				g.sfr |= sfrS
			}
			if v == 0 {
				g.sfr |= sfrZ
			}
		} else { // OR, XOR, OR #, XOR #
			b := rn
			if alt&2 != 0 {
				b = uint16(n)
			}
			var v uint16
			if alt&1 != 0 {
				v = s ^ b
			} else {
				v = s | b
			}
			g.setD(v)
			g.setSZ(v)
		}
		g.reset()
	case 0xD:
		if n < 15 { // INC
			g.r[n]++
			g.setSZ(g.r[n])
		} else {
			switch alt {
			case 0, 1: // GETC
				g.color(g.romBuf())
			case 2: // RAMB
				g.rambr = byte(s) & 1
			case 3: // ROMB
				g.rombr = byte(s) & 0x7F
			}
		}
		g.reset()
	case 0xE:
		if n < 15 { // DEC
			g.r[n]--
			g.setSZ(g.r[n])
		} else { // GETB, GETBH, GETBL, GETBS
			b := uint16(g.romBuf())
			var v uint16
			switch alt {
			case 0:
				v = b
			case 1:
				v = s&0xFF | b<<8
			case 2:
				v = s&0xFF00 | b
			case 3:
				v = uint16(int16(int8(b)))
			}
			g.setD(v)
		}
		g.reset()
	case 0xF: // IWT, LM, SM
		lo := g.imm()
		hi := g.imm()
		k := uint16(lo) | uint16(hi)<<8
		switch alt {
		case 1:
			g.r[n] = g.readWord(k)
		case 2:
			g.writeWord(k, rn)
		default:
			g.r[n] = k
		}
		g.reset()
	}
}

func (g *superFX) color(v byte) {
	switch {
	case g.por&4 != 0:
		g.colr = g.colr&0xF0 | v>>4
	case g.por&8 != 0:
		g.colr = g.colr&0xF0 | v&0x0F
	default:
		g.colr = v
	}
}

// bpp is the plot depth: SCMR bits 0-1 (0: 2, 1: 4, 3: 8 bits).
func (g *superFX) bpp() int {
	switch g.scmr & 3 {
	case 0:
		return 2
	case 1:
		return 4
	}
	return 8
}

// pixelAddr is the address of the row holding pixel (x, y) in its tile.
func (g *superFX) pixelAddr(x, y int) uint32 {
	var tile int
	ht := int(g.scmr>>2&1 | g.scmr>>4&2)
	if g.por&0x10 != 0 {
		ht = 3
	}
	switch ht {
	case 0:
		tile = (x>>3)*0x10 + y>>3
	case 1:
		tile = (x>>3)*0x14 + y>>3
	case 2:
		tile = (x>>3)*0x18 + y>>3
	default:
		tile = (y>>7)*0x200 + (x>>7)*0x100 + (y>>3&15)*0x10 + x>>3&15
	}
	return uint32(tile*g.bpp()*8) + uint32(g.scbr)*0x400 + uint32(y&7)*2
}

func (g *superFX) plot() {
	x, y := int(g.r[1]&0xFF), int(g.r[2]&0xFF)
	c := g.colr
	bpp := g.bpp()
	if bpp < 8 && g.por&2 != 0 && (x^y)&1 != 0 {
		c >>= 4
	}
	if bpp < 8 {
		c &= byte(1<<bpp - 1)
	}
	transparent := c == 0
	if bpp == 8 && g.por&8 != 0 {
		transparent = c&0x0F == 0
	}
	g.Plots++
	g.r[1]++
	if g.por&1 == 0 && transparent {
		return
	}
	a := g.pixelAddr(x, y)
	p := &g.pix[0]
	if p.pend != 0 && (p.addr != a || p.bpp != bpp) {
		g.pushPix()
	}
	p.addr, p.bpp = a, bpp
	p.c[x&7] = c
	p.pend |= 0x80 >> (x & 7)
	if p.pend == 0xFF {
		g.pushPix()
	}
}

// pushPix moves the primary pixel cache to the secondary one, writing out
// what the secondary held.
func (g *superFX) pushPix() {
	g.writePix(&g.pix[1])
	g.pix[1] = g.pix[0]
	g.pix[0].pend = 0
}

// flushPix writes both pixel caches to RAM (RPIX does this).
func (g *superFX) flushPix() {
	g.pushPix()
	g.writePix(&g.pix[1])
}

func (g *superFX) writePix(p *pixRow) {
	if p.pend == 0 {
		return
	}
	for n := 0; n < p.bpp; n++ {
		q := g.ram(p.addr + uint32(n>>1)*16 + uint32(n&1))
		v := *q &^ p.pend
		for i := 0; i < 8; i++ {
			if p.c[i]>>n&1 != 0 {
				v |= 0x80 >> i & p.pend
			}
		}
		*q = v
	}
	p.pend = 0
	g.m.SRAMDirty = true
}

func (g *superFX) rpix() byte {
	g.flushPix()
	x, y := int(g.r[1]&0xFF), int(g.r[2]&0xFF)
	a := g.pixelAddr(x, y)
	bit := byte(0x80) >> (x & 7)
	var c byte
	for p := 0; p < g.bpp(); p++ {
		if *g.ram(a + uint32(p>>1)*16 + uint32(p&1))&bit != 0 {
			c |= 1 << p
		}
	}
	return c
}
