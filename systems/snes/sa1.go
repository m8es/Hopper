package snes

import "leapemu/core/w65816"

// The SA-1 (Super Mario RPG, Kirby Super Star and others): a second 65C816
// at 10.74 MHz with 2 KB of its own RAM (I-RAM), the cartridge's battery
// RAM (BW-RAM) shared with the console, a memory controller that maps
// 1 MB blocks of ROM, interrupts between the two processors, a timer,
// an arithmetic unit, DMA with character conversion and a bit reader.
// Written from the public register documentation (nocash's fullsnes).

type sa1 struct {
	cpu   *w65816.CPU
	m     *Machine
	iram  [0x800]byte
	clock uint64 // master clocks the SA-1 has run

	ccnt, sie, scnt, cie byte
	sfr, cfr             byte // flags: to the console, to the SA-1
	crv, cnv, civ        uint16
	snv, siv             uint16
	held, waiting        bool // in reset; told to wait

	mmc        [4]byte // $2220-$2223
	sbm, cbm   byte    // BW-RAM blocks at $6000-$7FFF (console, SA-1)
	bitmapBpp4 bool    // $223F: 4 bits a pixel (else 2)

	tmc        byte
	hcnt, vcnt uint16

	dcnt, cdma byte
	sda, dda   uint32
	dtc        uint16
	conv1      bool // type 1 conversion running
	brf        [16]byte
	brfRows    int

	mcnt   byte
	ma, mb uint16
	result uint64 // 40 bits
	over   bool

	vbd    byte
	vbit   uint32 // the bit reader's position in ROM, in bits
	vdaLow uint32

	// Games have the SA-1 go round a short loop until the console leaves it
	// something in memory. Nothing but the console or an interrupt can end
	// that, so it rests, and the time is made up for when it goes on (wake).
	resting bool
	due     uint64 // while it rests: how far it should have run
	loop    [8]uint16
	loopAt  uint64 // when it was last at the loop's start
	loopLen uint64 // clocks a round takes
	quiet   bool   // it has only read memory since
}

func newSA1(m *Machine) *sa1 {
	s := &sa1{m: m, held: true, mmc: [4]byte{0, 1, 2, 3}}
	s.cpu = w65816.New(s)
	return s
}

// --- ROM through the memory controller ---

func (s *sa1) romAddr(bank byte, off uint16) uint32 {
	var blk byte
	var o uint32
	switch {
	case bank >= 0xC0:
		blk = s.mmc[(bank-0xC0)>>4] & 7
		o = uint32(bank&0x0F)<<16 | uint32(off)
	default:
		i := bank >> 5 & 1
		if bank >= 0x80 {
			i += 2
		}
		r := s.mmc[i]
		if r&0x80 != 0 {
			blk = r & 7
		} else {
			blk = i
		}
		o = uint32(bank&0x1F)<<15 | uint32(off&0x7FFF)
	}
	a := uint32(blk)<<20 | o
	if n := uint32(len(s.m.Cart.ROM)); a >= n {
		a %= n
	}
	return a
}

func (s *sa1) rom(bank byte, off uint16) byte { return s.m.Cart.ROM[s.romAddr(bank, off)] }

func (s *sa1) bw(a uint32) *byte {
	r := s.m.SRAM
	return &r[a%uint32(len(r))]
}

// bitmap reads and writes BW-RAM as packed 2- or 4-bit pixels (banks
// $60-$6F on the SA-1's side).
func (s *sa1) bitmapRead(a uint32) byte {
	if s.bitmapBpp4 {
		v := *s.bw(a >> 1)
		return v >> (4 * (a & 1)) & 15
	}
	v := *s.bw(a >> 2)
	return v >> (2 * (a & 3)) & 3
}

func (s *sa1) bitmapWrite(a uint32, v byte) {
	if s.bitmapBpp4 {
		p := s.bw(a >> 1)
		sh := 4 * (a & 1)
		*p = *p&^(15<<sh) | (v&15)<<sh
	} else {
		p := s.bw(a >> 2)
		sh := 2 * (a & 3)
		*p = *p&^(3<<sh) | (v&3)<<sh
	}
	s.m.SRAMDirty = true
}

// --- the console's side ---

// snesRead handles the console's reads of the SA-1 cartridge's areas.
func (s *sa1) snesRead(bank byte, off uint16) (byte, bool) {
	switch {
	case bank&0x40 == 0: // 00-3F, 80-BF
		switch {
		case off >= 0x2200 && off < 0x2400:
			return s.readReg(off, true), true
		case off >= 0x3000 && off < 0x3800:
			return s.iram[off-0x3000], true
		case off >= 0x6000 && off < 0x8000:
			return *s.bw(uint32(s.sbm&0x1F)<<13 | uint32(off-0x6000)), true
		case off >= 0x8000:
			if bank == 0 && off >= 0xFFE0 {
				// the console's NMI and IRQ vectors, when the SA-1 says so
				switch {
				case off == 0xFFEA && s.scnt&0x10 != 0:
					return byte(s.snv), true
				case off == 0xFFEB && s.scnt&0x10 != 0:
					return byte(s.snv >> 8), true
				case off == 0xFFEE && s.scnt&0x40 != 0:
					return byte(s.siv), true
				case off == 0xFFEF && s.scnt&0x40 != 0:
					return byte(s.siv >> 8), true
				}
			}
			return s.rom(bank, off), true
		}
	case bank >= 0x40 && bank < 0x50:
		return *s.bw(uint32(bank&0x0F)<<16 | uint32(off)), true
	case bank >= 0xC0:
		return s.rom(bank, off), true
	}
	return 0, false
}

func (s *sa1) snesWrite(bank byte, off uint16, v byte) bool {
	switch {
	case bank&0x40 == 0:
		switch {
		case off >= 0x2200 && off < 0x2400:
			s.wake()
			s.writeReg(off, v)
			return true
		case off >= 0x3000 && off < 0x3800:
			s.wake()
			s.iram[off-0x3000] = v
			return true
		case off >= 0x6000 && off < 0x8000:
			s.wake()
			*s.bw(uint32(s.sbm&0x1F)<<13 | uint32(off-0x6000)) = v
			s.m.SRAMDirty = true
			return true
		case off >= 0x8000:
			return true
		}
	case bank >= 0x40 && bank < 0x50:
		s.wake()
		*s.bw(uint32(bank&0x0F)<<16 | uint32(off)) = v
		s.m.SRAMDirty = true
		return true
	case bank >= 0xC0:
		return true
	}
	return false
}

// --- the SA-1's side: its bus ---

func (s *sa1) Idle() { s.clock += 2 }

func (s *sa1) Read(a uint32) byte {
	bank, off := byte(a>>16), uint16(a)
	s.clock += 2
	switch {
	case bank&0x40 == 0:
		switch {
		case off < 0x0800:
			return s.iram[off]
		case off >= 0x2200 && off < 0x2400:
			s.quiet = false
			return s.readReg(off, false)
		case off >= 0x3000 && off < 0x3800:
			return s.iram[off-0x3000]
		case off >= 0x6000 && off < 0x8000:
			s.clock += 2
			if s.cbm&0x80 != 0 {
				return s.bitmapRead(uint32(s.cbm&0x7F)<<13 | uint32(off-0x6000))
			}
			return *s.bw(uint32(s.cbm&0x1F)<<13 | uint32(off-0x6000))
		case off >= 0x8000:
			if bank == 0 && off >= 0xFFE0 {
				switch off {
				case 0xFFEA:
					return byte(s.cnv)
				case 0xFFEB:
					return byte(s.cnv >> 8)
				case 0xFFEE:
					return byte(s.civ)
				case 0xFFEF:
					return byte(s.civ >> 8)
				case 0xFFFC:
					return byte(s.crv)
				case 0xFFFD:
					return byte(s.crv >> 8)
				}
			}
			return s.rom(bank, off)
		}
	case bank >= 0x40 && bank < 0x50:
		s.clock += 2
		return *s.bw(uint32(bank&0x0F)<<16 | uint32(off))
	case bank >= 0x60 && bank < 0x70:
		s.clock += 2
		return s.bitmapRead(uint32(bank&0x0F)<<16 | uint32(off))
	case bank >= 0xC0:
		return s.rom(bank, off)
	}
	return 0
}

func (s *sa1) Write(a uint32, v byte) {
	bank, off := byte(a>>16), uint16(a)
	s.clock += 2
	s.quiet = false
	switch {
	case bank&0x40 == 0:
		switch {
		case off < 0x0800:
			s.iram[off] = v
		case off >= 0x2200 && off < 0x2400:
			s.writeReg(off, v)
		case off >= 0x3000 && off < 0x3800:
			s.iram[off-0x3000] = v
		case off >= 0x6000 && off < 0x8000:
			s.clock += 2
			if s.cbm&0x80 != 0 {
				s.bitmapWrite(uint32(s.cbm&0x7F)<<13|uint32(off-0x6000), v)
			} else {
				*s.bw(uint32(s.cbm&0x1F)<<13 | uint32(off-0x6000)) = v
				s.m.SRAMDirty = true
			}
		}
	case bank >= 0x40 && bank < 0x50:
		s.clock += 2
		*s.bw(uint32(bank&0x0F)<<16 | uint32(off)) = v
		s.m.SRAMDirty = true
	case bank >= 0x60 && bank < 0x70:
		s.clock += 2
		s.bitmapWrite(uint32(bank&0x0F)<<16|uint32(off), v)
	}
}

// run lets the SA-1 catch up with the console's clock.
func (s *sa1) runTo(t uint64) {
	if s.resting {
		s.due = t
		return
	}
	if s.held || s.waiting {
		s.clock = t
		return
	}
	for s.clock < t {
		pc := s.cpu.PC
		s.step()
		if n := pc - s.cpu.PC; n-1 < 16 && s.round() {
			s.resting, s.due = true, t
			return
		}
	}
}

func (s *sa1) step() {
	s.cpu.IRQLine = s.cfr&s.cie&0xE0 != 0
	before := s.clock
	s.cpu.Step()
	if s.clock == before {
		s.clock += 2
	}
}

// round is asked where the program goes back a little. It reports whether
// it was there before with the same registers and has only read memory since.
func (s *sa1) round() bool {
	c := s.cpu
	now := [8]uint16{c.PC, c.A, c.X, c.Y, c.S, c.D, uint16(c.PB)<<8 | uint16(c.P), uint16(c.DB)}
	same := s.quiet && now == s.loop && !c.IRQLine && !c.NMI && s.clock > s.loopAt
	s.loopLen = s.clock - s.loopAt
	s.loop, s.loopAt, s.quiet = now, s.clock, true
	return same
}

// wake makes up for the time it rested, before something changes.
func (s *sa1) wake() {
	s.quiet = false // what the loop has read so far may be out of date
	if !s.resting {
		return
	}
	s.resting = false
	if s.due > s.clock {
		s.clock += (s.due - 1 - s.clock) / s.loopLen * s.loopLen
	}
	for s.clock < s.due {
		s.step()
	}
}

// snesIRQ reports the SA-1's interrupt request to the console.
func (s *sa1) snesIRQ() bool { return s.sfr&s.sie&0xA0 != 0 }

// line is the start of a screen line (the timer counts lines).
func (s *sa1) line(n int) {
	if s.tmc&3 == 0 {
		return
	}
	hit := false
	switch {
	case s.tmc&2 != 0 && s.tmc&1 != 0:
		hit = n == int(s.vcnt)
	case s.tmc&2 != 0:
		hit = n == int(s.vcnt)
	case s.tmc&1 != 0:
		hit = true // every line at HCNT
	}
	if hit {
		s.wake()
		s.cfr |= 0x40
	}
}

// --- registers ---

func (s *sa1) readReg(off uint16, snes bool) byte {
	switch off {
	case 0x2300:
		return s.sfr | s.scnt&0x0F
	case 0x2301:
		return s.cfr | s.ccnt&0x0F
	case 0x2302:
		return byte(s.m.hpos() / 4)
	case 0x2303:
		return byte(s.m.hpos() / 4 >> 8)
	case 0x2304:
		return byte(s.m.line)
	case 0x2305:
		return byte(s.m.line >> 8)
	case 0x2306, 0x2307, 0x2308, 0x2309, 0x230A:
		return byte(s.result >> (8 * (off - 0x2306)))
	case 0x230B:
		if s.over {
			return 0x80
		}
		return 0
	case 0x230C, 0x230D:
		a := s.vbit >> 3
		w := uint32(s.m.Cart.ROM[a%uint32(len(s.m.Cart.ROM))]) |
			uint32(s.m.Cart.ROM[(a+1)%uint32(len(s.m.Cart.ROM))])<<8 |
			uint32(s.m.Cart.ROM[(a+2)%uint32(len(s.m.Cart.ROM))])<<16
		w >>= s.vbit & 7
		if off == 0x230C {
			return byte(w)
		}
		if s.vbd&0x80 != 0 {
			s.vbit += uint32((s.vbd-1)&15) + 1
		}
		return byte(w >> 8)
	case 0x230E:
		return 0x23
	}
	return 0
}

func (s *sa1) writeReg(off uint16, v byte) {
	switch off {
	case 0x2200: // CCNT
		if v&0x80 != 0 {
			s.cfr |= 0x80
		}
		if v&0x10 != 0 && s.cie&0x10 != 0 {
			s.cfr |= 0x10
			s.cpu.NMI = true
		}
		if s.held && v&0x20 == 0 {
			s.cpu.Reset()
			s.clock = s.m.clock
		}
		s.held = v&0x20 != 0
		s.waiting = v&0x40 != 0
		s.ccnt = v
	case 0x2201:
		s.sie = v
	case 0x2202:
		s.sfr &^= v & 0xA0
	case 0x2203:
		s.crv = s.crv&0xFF00 | uint16(v)
	case 0x2204:
		s.crv = s.crv&0xFF | uint16(v)<<8
	case 0x2205:
		s.cnv = s.cnv&0xFF00 | uint16(v)
	case 0x2206:
		s.cnv = s.cnv&0xFF | uint16(v)<<8
	case 0x2207:
		s.civ = s.civ&0xFF00 | uint16(v)
	case 0x2208:
		s.civ = s.civ&0xFF | uint16(v)<<8
	case 0x2209: // SCNT
		if v&0x80 != 0 {
			s.sfr |= 0x80
		}
		s.sfr = s.sfr&^0x50 | v&0x50
		s.scnt = v
	case 0x220A:
		s.cie = v
	case 0x220B:
		s.cfr &^= v & 0xF0
	case 0x220C:
		s.snv = s.snv&0xFF00 | uint16(v)
	case 0x220D:
		s.snv = s.snv&0xFF | uint16(v)<<8
	case 0x220E:
		s.siv = s.siv&0xFF00 | uint16(v)
	case 0x220F:
		s.siv = s.siv&0xFF | uint16(v)<<8
	case 0x2210:
		s.tmc = v
	case 0x2212:
		s.hcnt = s.hcnt&0x100 | uint16(v)
	case 0x2213:
		s.hcnt = s.hcnt&0xFF | uint16(v&1)<<8
	case 0x2214:
		s.vcnt = s.vcnt&0x100 | uint16(v)
	case 0x2215:
		s.vcnt = s.vcnt&0xFF | uint16(v&1)<<8
	case 0x2220, 0x2221, 0x2222, 0x2223:
		s.mmc[off-0x2220] = v
	case 0x2224:
		s.sbm = v
	case 0x2225:
		s.cbm = v
	case 0x2230:
		s.dcnt = v
		if v&0x80 == 0 {
			s.conv1 = false
		}
		s.brfRows = 0
	case 0x2231:
		s.cdma = v
		if v&0x80 != 0 {
			s.conv1 = false
		}
	case 0x2232:
		s.sda = s.sda&0xFFFF00 | uint32(v)
	case 0x2233:
		s.sda = s.sda&0xFF00FF | uint32(v)<<8
	case 0x2234:
		s.sda = s.sda&0x00FFFF | uint32(v)<<16
	case 0x2235:
		s.dda = s.dda&0xFFFF00 | uint32(v)
	case 0x2236:
		s.dda = s.dda&0xFF00FF | uint32(v)<<8
		if s.dcnt&0x80 != 0 {
			switch {
			case s.dcnt&0x20 != 0 && s.dcnt&0x10 != 0: // type 1 conversion
				s.conv1 = true
				s.sfr |= 0x20
			case s.dcnt&0x20 == 0 && s.dcnt&4 == 0: // normal DMA to I-RAM
				s.dma()
			}
		}
	case 0x2237:
		s.dda = s.dda&0x00FFFF | uint32(v)<<16
		if s.dcnt&0x80 != 0 && s.dcnt&0x20 == 0 && s.dcnt&4 != 0 {
			s.dma()
		}
	case 0x2238:
		s.dtc = s.dtc&0xFF00 | uint16(v)
	case 0x2239:
		s.dtc = s.dtc&0xFF | uint16(v)<<8
	case 0x223F:
		s.bitmapBpp4 = v&0x80 == 0
	case 0x2250:
		s.mcnt = v
		if v&2 != 0 {
			s.result, s.over = 0, false
		}
	case 0x2251:
		s.ma = s.ma&0xFF00 | uint16(v)
	case 0x2252:
		s.ma = s.ma&0xFF | uint16(v)<<8
	case 0x2253:
		s.mb = s.mb&0xFF00 | uint16(v)
	case 0x2254:
		s.mb = s.mb&0xFF | uint16(v)<<8
		s.arith()
	case 0x2258:
		s.vbd = v
		if v&0x80 == 0 { // fixed mode: each write moves on
			s.vbit += uint32((v-1)&15) + 1
		}
	case 0x2259:
		s.vdaLow = s.vdaLow&0xFFFF00 | uint32(v)
	case 0x225A:
		s.vdaLow = s.vdaLow&0xFF00FF | uint32(v)<<8
	case 0x225B:
		s.vdaLow = s.vdaLow&0x00FFFF | uint32(v)<<16
		s.vbit = s.romAddr(byte(s.vdaLow>>16), uint16(s.vdaLow)) << 3
	default:
		if off >= 0x2240 && off < 0x2250 {
			s.brf[off-0x2240] = v
			if off == 0x2247 || off == 0x224F {
				s.conv2Row(int(off-0x2240) &^ 7)
			}
		}
	}
}

func (s *sa1) arith() {
	a, b := int64(int16(s.ma)), int64(int16(s.mb))
	switch s.mcnt & 3 {
	case 0:
		s.result = uint64(a*b) & 0xFFFFFFFF
	case 1:
		d := int64(s.mb)
		if d == 0 {
			s.result = 0
			break
		}
		q := a / d
		r := a - q*d
		if r < 0 {
			r += d
			q--
		}
		s.result = uint64(uint16(q)) | uint64(uint16(r))<<16
	default:
		sum := int64(s.result<<24) >> 24 // sign-extend 40 bits
		sum += a * b
		if sum >= 1<<39 || sum < -(1<<39) {
			s.over = true
		}
		s.result = uint64(sum) & (1<<40 - 1)
	}
	s.mb = 0
}

// dma does a normal DMA at once.
func (s *sa1) dma() {
	src, dst := s.sda, s.dda
	for i := uint32(0); i < uint32(s.dtc); i++ {
		var v byte
		switch s.dcnt & 3 {
		case 0:
			v = s.rom(byte((src+i)>>16), uint16(src+i))
		case 1:
			v = *s.bw(src + i)
		case 2:
			v = s.iram[(src+i)&0x7FF]
		}
		if s.dcnt&4 != 0 {
			*s.bw(dst + i) = v
			s.m.SRAMDirty = true
		} else {
			s.iram[(dst+i)&0x7FF] = v
		}
	}
	s.cfr |= 0x20
}

// conv1Read gives the console the converted characters when it reads
// BW-RAM during a type 1 conversion: the bitmap at SDA (packed pixels,
// the width CDMA gives in characters) as planar tiles.
func (s *sa1) conv1Read(a uint32) byte {
	bpp := [4]uint32{8, 4, 2, 2}[s.cdma&3]
	width := uint32(1) << min(s.cdma>>2&7, 5) // characters a line
	tileBytes := bpp * 8
	o := a - (s.sda & 0x3FFFF)
	t, b := o/tileBytes, o%tileBytes
	tx, ty := t%width, t/width
	row := (b & 15) >> 1
	plane := (b>>4)*2 + b&1
	lineBytes := width * 8 * bpp / 8
	base := (s.sda & 0x3FFFF) + (ty*8+row)*lineBytes + tx*8*bpp/8
	var out byte
	for x := uint32(0); x < 8; x++ {
		bit := x * bpp
		v := *s.bw(base + bit/8)
		pix := v >> (bit % 8) & byte(1<<bpp-1)
		if bpp == 8 {
			pix = v
		}
		out |= (pix >> plane & 1) << (7 - x)
	}
	return out
}

// conv2Row turns a row of eight pixels written to $2240-$2247 (or
// $2248-$224F) into planar bytes in I-RAM at DDA.
func (s *sa1) conv2Row(first int) {
	bpp := [4]uint32{8, 4, 2, 2}[s.cdma&3]
	r := uint32(s.brfRows)
	tile := r >> 3 & 1
	base := s.dda + tile*bpp*8 + (r&7)*2
	for p := uint32(0); p < bpp; p++ {
		var v byte
		for x := 0; x < 8; x++ {
			v |= (s.brf[first+x] >> p & 1) << (7 - x)
		}
		s.iram[(base+(p>>1)*16+p&1)&0x7FF] = v
	}
	s.brfRows++
}
