package arcade

import "math"

// The Yamaha YMF292 SCSP (Saturn Custom Sound Processor), as on the Model 3
// sound board: 32 slots playing 8- or 16-bit PCM from the chip's 1 MB of
// sound RAM, each with an envelope, a pitch and amplitude LFO, level and
// pan, and FM through the 64-word sound stack; three timers, interrupts to
// the sound 68000, MIDI input from the main board, and register DMA. The
// effect DSP isn't run yet (its outputs are silent).
//
// Registers are words: slot s at 20h*s, the common registers at 400h-42Fh,
// the sound stack at 600h-67Fh. Sound RAM is big-endian, as the 68000 sees
// it.

const (
	scspAddrShift = 14 // fraction bits of the play position
	scspFMDelay   = 5
	scspShift     = 12
)

const (
	egAttack = iota
	egDecay1
	egDecay2
	egRelease
)

type scspSlot struct {
	r        [16]uint16
	active   bool
	back     bool
	cur, nxt uint32
	base     uint32
	egState  int
	att      int // attenuation, 0 (loudest) to 3FFh
	lfoCount uint8
	lfoTime  uint16
}

type scsp struct {
	slot   [32]scspSlot
	r      [0x18]uint16 // common registers 400h-42Fh
	ring   [64]int16
	bufPtr int
	delay  [scspFMDelay]int16
	dValid [scspFMDelay]bool
	dPtr   int
	ram    []byte
	master bool
	lfsr   uint32
	dsp    scspDSP

	// master only: MIDI in, timers
	midi          []byte
	midiOvf       bool
	midiOut       func(b byte) // where the MIDI output goes
	timCnt        [3]int
	timReload     [3]int
	irq           func(level int) // the 68000's interrupt level
	sampleCounter *uint32
}

var (
	scspEG    [0x400]int32
	scspLPan  [0x10000]int32
	scspRPan  [0x10000]int32
	scspReady bool
)

func scspTables() {
	if scspReady {
		return
	}
	scspReady = true
	for i := range scspEG {
		db := float64(3*(i-0x3FF)) / 32
		scspEG[i] = int32(math.Pow(10, db/20) * (1 << scspShift))
	}
	sdlt := [8]float64{-1000000, -36, -30, -24, -18, -12, -6, 0}
	for i := 0; i < 0x10000; i++ {
		tl, pan, sdl := i&0xFF, i>>8&0x1F, i>>13&7
		db := 0.0
		for b, d := range []float64{0.4, 0.8, 1.5, 3, 6, 12, 24, 48} {
			if tl>>b&1 != 0 {
				db -= d
			}
		}
		tlv := math.Pow(10, db/20)
		db = 0
		for b, d := range []float64{3, 6, 12, 24} {
			if pan>>b&1 != 0 {
				db -= d
			}
		}
		p := math.Pow(10, db/20)
		if pan == 0xF || pan == 0x1F {
			p = 0
		}
		l, r := p, 1.0
		if pan >= 0x10 {
			l, r = 1.0, p
		}
		s := 0.0
		if sdl != 0 {
			s = math.Pow(10, sdlt[sdl]/20)
		}
		scspLPan[i] = int32(4 * l * tlv * s * (1 << scspShift))
		scspRPan[i] = int32(4 * r * tlv * s * (1 << scspShift))
	}
}

func newSCSP(ram []byte, master bool, sc *uint32) *scsp {
	scspTables()
	c := &scsp{ram: ram, master: master, lfsr: 1, sampleCounter: sc}
	for i := range c.slot {
		c.slot[i].egState = egRelease
		c.slot[i].att = 0x3FF
		c.slot[i].lfoTime = 1
	}
	c.timReload = [3]int{-1, -1, -1}
	c.dsp.stopped = true
	c.dsp.rbl = 8 * 1024
	return c
}

// Slot register fields.
func (s *scspSlot) keyOnEx() bool { return s.r[0]&0x1000 != 0 }
func (s *scspSlot) keyOnB() bool  { return s.r[0]&0x0800 != 0 }
func (s *scspSlot) sbctl() int    { return int(s.r[0] >> 9 & 3) }
func (s *scspSlot) ssctl() int    { return int(s.r[0] >> 7 & 3) }
func (s *scspSlot) lpctl() int    { return int(s.r[0] >> 5 & 3) }
func (s *scspSlot) pcm8() bool    { return s.r[0]&0x10 != 0 }
func (s *scspSlot) sa() uint32    { return uint32(s.r[0]&0xF)<<16 | uint32(s.r[1]) }
func (s *scspSlot) lsa() uint32   { return uint32(s.r[2]) }
func (s *scspSlot) lea() uint32   { return uint32(s.r[3]) }
func (s *scspSlot) d2r() int      { return int(s.r[4] >> 11 & 0x1F) }
func (s *scspSlot) d1r() int      { return int(s.r[4] >> 6 & 0x1F) }
func (s *scspSlot) egHold() bool  { return s.r[4]&0x20 != 0 }
func (s *scspSlot) ar() int       { return int(s.r[4] & 0x1F) }
func (s *scspSlot) lpslnk() bool  { return s.r[5]&0x4000 != 0 }
func (s *scspSlot) krs() int      { return int(s.r[5] >> 10 & 0xF) }
func (s *scspSlot) dl() int       { return int(s.r[5] >> 5 & 0x1F) }
func (s *scspSlot) rr() int       { return int(s.r[5] & 0x1F) }
func (s *scspSlot) stwinh() bool  { return s.r[6]&0x200 != 0 }
func (s *scspSlot) sdir() bool    { return s.r[6]&0x100 != 0 }
func (s *scspSlot) tl() int       { return int(s.r[6] & 0xFF) }
func (s *scspSlot) mdl() int      { return int(s.r[7] >> 12 & 0xF) }
func (s *scspSlot) mdxsl() int    { return int(s.r[7] >> 6 & 0x3F) }
func (s *scspSlot) mdysl() int    { return int(s.r[7] & 0x3F) }
func (s *scspSlot) oct() int      { return int(s.r[8] >> 11 & 0xF) }
func (s *scspSlot) fns() int      { return int(s.r[8] & 0x3FF) }
func (s *scspSlot) lfore() bool   { return s.r[9]&0x8000 != 0 }
func (s *scspSlot) lfof() int     { return int(s.r[9] >> 10 & 0x1F) }
func (s *scspSlot) plfows() int   { return int(s.r[9] >> 8 & 3) }
func (s *scspSlot) plfos() int    { return int(s.r[9] >> 5 & 7) }
func (s *scspSlot) alfows() int   { return int(s.r[9] >> 3 & 3) }
func (s *scspSlot) alfos() int    { return int(s.r[9] & 7) }
func (s *scspSlot) disdl() int    { return int(s.r[11] >> 13 & 7) }
func (s *scspSlot) dipan() int    { return int(s.r[11] >> 8 & 0x1F) }

func (s *scspSlot) keyScale() int {
	if s.krs() == 0xF {
		return 0
	}
	v := s.krs() + ((s.oct() ^ 8) - 8)
	return min(max(v, 0), 0xF)
}

func (s *scspSlot) egRate() int {
	switch s.egState {
	case egAttack:
		return s.ar()
	case egDecay1:
		return s.d1r()
	case egDecay2:
		return s.d2r()
	}
	return s.rr()
}

// egRun advances the envelope one sample (sc: the sample counter, scxc
// its bits that just changed).
func (s *scspSlot) egRun(sc, scxc uint32) {
	level := s.att
	raw := s.egRate()
	ks := s.keyScale()
	rate := min(0x1F, raw+ks)
	wbt := uint((0x18 - min(0x18, rate)) >> 1)
	adj := uint(0)
	if rate < 0x18 && rate&1 != 0 {
		adj = 1
	}
	clock := ((scxc|scxc>>adj)>>(wbt+adj))&1 != 0 && raw != 0
	if s.egState == egAttack && raw+ks >= 0x20 {
		clock = false
	}
	if clock {
		inc := 16
		if s.egState == egAttack {
			inc = ^level
		}
		erm := max(0x18, min(0x1E, rate))
		srac := uint((0x20-erm)>>1) + uint(erm&1)&uint(sc>>(wbt+1))
		s.att = min(max(level+(inc>>srac), 0), 0x3FF)
	}
	switch s.egState {
	case egDecay1:
		if level>>5 == s.dl() {
			s.egState = egDecay2
		}
	case egAttack:
		if !s.lpslnk() && level == 0 {
			s.egState = egDecay1
		}
	}
}

func (s *scspSlot) egLevel() int {
	if s.egState == egAttack && s.egHold() {
		return 0
	}
	return s.att
}

func (s *scspSlot) step(plfo int) uint32 {
	return uint32((0x400|s.fns())+plfo) << uint(s.oct()^8) >> (18 - scspAddrShift)
}

func (s *scspSlot) start() {
	s.active = true
	s.back = false
	s.cur = 0
	s.nxt = 1 << scspAddrShift
	s.base = s.sa()
	if !s.pcm8() {
		s.base &^= 1
	}
	s.egState = egAttack
	s.att = 0x280
	if s.ar()+s.keyScale() >= 0x20 {
		s.att = 0
	}
}

func (s *scspSlot) lfoRun() {
	s.lfoTime--
	if s.lfoTime == 0 {
		s.lfoCount++
		f := s.lfof()
		s.lfoTime = uint16((((8 - (f & 3)) << 7) >> (f >> 2)) - 4)
	}
	if s.lfore() {
		s.lfoCount = 0
	}
}

func (s *scspSlot) plfo(lfsr uint32) int {
	lv := s.plfos()
	if lv == 0 {
		return 0
	}
	c := s.lfoCount
	var v int
	switch s.plfows() {
	case 0:
		v = int(int8(c &^ 1))
	case 1:
		v = 0x7E
		if c&0x80 != 0 {
			v = -0x80
		}
	case 2:
		t := c & 0x3F
		if c&0x40 != 0 {
			t ^= 0x3F
		}
		if c&0x80 != 0 {
			t ^= 0x7F
		}
		v = int(int8(t << 1))
	default:
		v = int(int8(lfsr &^ 1))
	}
	v >>= uint(7 - lv)
	return (int(0x40^(s.fns()>>4)) * v) >> 6
}

func (s *scspSlot) alfo(lfsr uint32) int {
	lv := s.alfos()
	if lv == 0 {
		return 0
	}
	c := s.lfoCount
	var v uint
	switch s.alfows() {
	case 0:
		v = uint(c &^ 1)
	case 1:
		if c&0x80 != 0 {
			v = 0xFE
		}
	case 2:
		t := c
		if c&0x80 != 0 {
			t ^= 0xFF
		}
		v = uint(t<<1) & 0xFF
	default:
		v = uint(lfsr & 0xFE)
	}
	return int(v >> uint(7-lv))
}

// keyOn applies KEYONEX: every slot with KEYONB set and released starts,
// every slot without it is released.
func (c *scsp) keyOn() {
	for i := range c.slot {
		s := &c.slot[i]
		if s.keyOnB() && s.egState == egRelease {
			s.start()
		}
		if !s.keyOnB() {
			s.egState = egRelease
		}
	}
}

// --- register access ---

var scspCommonRead = [0x18]uint16{
	0x00F0, 0, 0x1FFF, 0, 0x07FF, 0, 0, 0, 0, 0, 0, 0x7000,
	0, 0, 0, 0x07FF, 0x07FF, 0, 0, 0, 0, 0x07FF, 0x07FF, 0,
}

func (c *scsp) read16(a uint32) uint16 {
	a &= 0xFFFF
	switch {
	case a < 0x400:
		return c.slot[a>>5].r[(a&0x1F)>>1]
	case a < 0x430:
		return c.readCommon(a&0x3E, true)
	case a >= 0x600 && a < 0x680:
		return uint16(c.ring[(a-0x600)>>1])
	case a >= 0x700:
		return c.dsp.read(a &^ 1)
	}
	return 0
}

func (c *scsp) read8(a uint32) uint8 {
	a &= 0xFFFF
	var w uint16
	if a >= 0x400 && a < 0x430 {
		w = c.readCommon(a&0x3E, a&1 != 0)
	} else {
		w = c.read16(a &^ 1)
	}
	if a&1 != 0 {
		return uint8(w)
	}
	return uint8(w >> 8)
}

func (c *scsp) readCommon(reg uint32, pop bool) uint16 {
	switch reg {
	case 0x04:
		if !c.master {
			return 0x0900
		}
		v := uint16(0x0800) // the MIDI output FIFO is always empty
		if c.midiOvf {
			v |= 0x0400
		}
		if len(c.midi) >= 0x1000 {
			v |= 0x0200
		}
		if len(c.midi) == 0 {
			v |= 0x0100
		} else {
			v |= uint16(c.midi[0])
			if pop {
				c.midi = c.midi[1:]
				c.midiOvf = false
				c.checkIRQ()
			}
		}
		return v
	case 0x08:
		s := &c.slot[c.r[4]>>11&0x1F]
		ca := uint16(s.cur>>(scspAddrShift+12)) & 0xF
		return ca<<7 | uint16(s.egState&3)<<5 | uint16(s.egLevel()>>5&0x1F)
	}
	return c.r[reg>>1] & scspCommonRead[reg>>1]
}

func (c *scsp) write16(a uint32, v uint16) {
	a &= 0xFFFF
	switch {
	case a < 0x400:
		s := &c.slot[a>>5]
		r := (a & 0x1F) >> 1
		s.r[r] = v
		if r == 0 && s.keyOnEx() {
			c.keyOn()
			s.r[0] &^= 0x1000
		}
	case a < 0x430:
		reg := a & 0x3E
		oldSC, oldMC := c.r[0x10], c.r[0x16]
		c.r[reg>>1] = v
		c.fixPending(reg, oldSC, oldMC)
		c.updateCommon(reg)
	case a >= 0x600 && a < 0x680:
		c.ring[(a-0x600)>>1] = int16(v)
	case a >= 0x700:
		c.dsp.write(a&^1, v)
	}
}

func (c *scsp) write8(a uint32, v uint8) {
	a &= 0xFFFF
	w := c.rawWord(a &^ 1)
	if a&1 != 0 {
		w = w&0xFF00 | uint16(v)
	} else {
		w = w&0x00FF | uint16(v)<<8
	}
	if a >= 0x400 && a < 0x430 {
		reg := a & 0x3E
		oldSC, oldMC := c.r[0x10], c.r[0x16]
		c.r[reg>>1] = w
		c.fixPending(reg, oldSC, oldMC)
		if reg == 0x06 && a&1 == 0 {
			return // only the low byte of MOBUF sends
		}
		c.updateCommon(reg)
		return
	}
	c.write16(a&^1, w)
}

// rawWord is the stored register word (what a byte write merges into).
func (c *scsp) rawWord(a uint32) uint16 {
	switch {
	case a < 0x400:
		return c.slot[a>>5].r[(a&0x1F)>>1]
	case a < 0x430:
		return c.r[(a&0x3E)>>1]
	case a >= 0x600 && a < 0x680:
		return uint16(c.ring[(a-0x600)>>1])
	case a >= 0x700:
		return c.dsp.read(a)
	}
	return 0
}

func (c *scsp) fixPending(reg uint32, oldSC, oldMC uint16) {
	switch reg {
	case 0x20: // SCIPD: only bit 5 is writable
		c.r[0x10] = oldSC | c.r[0x10]&0x20
	case 0x2C:
		c.r[0x16] = oldMC | c.r[0x16]&0x20
	}
}

func (c *scsp) updateCommon(reg uint32) {
	switch reg {
	case 0x06: // MOBUF: a byte out of the MIDI port
		if c.master && c.midiOut != nil {
			c.midiOut(byte(c.r[3]))
		}
	case 0x02:
		c.dsp.rbl = 8 * 1024 << (c.r[1] >> 7 & 3)
		c.dsp.rbp = uint32(c.r[1] & 0x7F)
	case 0x08:
		c.r[4] &= 0xF800
	case 0x16:
		if c.r[0xB]&0x1000 != 0 {
			c.dma()
		}
	case 0x1E, 0x20:
		c.checkIRQ()
	case 0x18, 0x1A, 0x1C:
		if c.master {
			t := (reg - 0x18) >> 1
			c.timReload[t] = int(c.r[reg>>1] & 0xFF)
		}
	case 0x22: // SCIRE
		c.r[0x10] &^= c.r[0x11]
		c.checkIRQ()
	case 0x2E: // MCIRE
		c.r[0x16] &^= c.r[0x17]
	}
}

func (c *scsp) dma() {
	mem := uint32(c.r[9]&0xFFFE) | uint32(c.r[0xA]&0xF000)<<4
	reg := uint32(c.r[0xA] & 0x0FFE)
	words := uint32(c.r[0xB]&0x0FFE) / 2
	gate := c.r[0xB]&0x4000 != 0
	toMem := c.r[0xB]&0x2000 != 0
	for i := uint32(0); i < words; i, mem, reg = i+1, mem+2, reg+2 {
		rg := reg & 0xFFE
		if rg >= 0xEE4 || rg >= 0x412 && rg <= 0x416 {
			continue
		}
		m := mem & 0xFFFFE
		if toMem {
			var v uint16
			if !gate {
				v = c.read16(rg)
			}
			c.ram[m], c.ram[m+1] = byte(v>>8), byte(v)
		} else {
			v := uint16(c.ram[m])<<8 | uint16(c.ram[m+1])
			if gate {
				v = 0
			}
			c.write16(rg, v)
		}
	}
	c.r[0xB] &^= 0x1000
	c.r[0x10] |= 0x10
	c.r[0x16] |= 0x10
	c.checkIRQ()
}

// checkIRQ updates the 68000's interrupt level from the pending, enabled
// sources (master only).
func (c *scsp) checkIRQ() {
	if !c.master || c.irq == nil {
		return
	}
	if len(c.midi) > 0 {
		c.r[0x10] |= 0x08
	} else {
		c.r[0x10] &^= 0x08
	}
	c.r[0x10] |= 0x200 // MIDI out empty
	pend := c.r[0x10] & c.r[0xF] & 0x7FF
	level := 0
	for b := 0; b <= 10; b++ {
		if pend>>b&1 == 0 {
			continue
		}
		lb := min(b, 7)
		lv := int(c.r[0x12]>>lb&1) | int(c.r[0x13]>>lb&1)<<1 | int(c.r[0x14]>>lb&1)<<2
		level = max(level, lv)
	}
	c.irq(level)
}

func (c *scsp) midiIn(b byte) {
	if len(c.midi) >= 0x1000 {
		c.midiOvf = true
		return
	}
	c.midi = append(c.midi, b)
	c.checkIRQ()
}

func (c *scsp) timers(sc uint32) {
	pend := [3]uint16{0x40, 0x80, 0x100}
	for t := 0; t < 3; t++ {
		ctl := uint(c.r[(0x18+2*t)>>1] >> 8 & 7)
		if sc&(1<<ctl-1) != 0 {
			continue
		}
		if c.timReload[t] >= 0 {
			c.timCnt[t] = c.timReload[t]
			c.timReload[t] = -1
		} else {
			c.timCnt[t] = (c.timCnt[t] + 1) & 0xFF
		}
		if c.timCnt[t] == 0xFF {
			c.r[0x10] |= pend[t]
		}
	}
}

// --- sound generation ---

func (c *scsp) sample16(a uint32) int16 {
	return int16(uint16(c.ram[a])<<8 | uint16(c.ram[a+1]))
}

func (c *scsp) updateSlot(s *scspSlot, plfo, alfo int, noise uint16) (out int32, stack int16) {
	step := s.step(plfo)
	fm := int32(0)
	if s.mdl() >= 5 {
		smp := (int32(c.ring[(c.bufPtr+s.mdxsl())&63]) + int32(c.ring[(c.bufPtr+s.mdysl())&63])) / 2
		smp <<= 0xA
		smp >>= uint(0x19 - s.mdl())
		fm = ((smp & 0x7FF) ^ 0x400) - 0x400
	}
	p1i, p2i := s.cur>>scspAddrShift, s.nxt>>scspAddrShift
	xor := [4]uint16{0, 0x7FFF, 0x8000, 0xFFFF}[s.sbctl()]
	var smp int32
	switch s.ssctl() {
	case 0:
		var a1, a2 int16
		if s.pcm8() {
			b1 := (s.base + uint32(int32(p1i)+fm)) & 0xFFFFF
			b2 := (s.base + uint32(int32(p2i)+fm)) & 0xFFFFF
			a1 = int16(uint16(c.ram[b1])<<8 ^ xor)
			a2 = int16(uint16(c.ram[b2])<<8 ^ xor)
		} else {
			b1 := (s.base + 2*uint32(int32(p1i)+fm)) & 0xFFFFE
			b2 := (s.base + 2*uint32(int32(p2i)+fm)) & 0xFFFFE
			a1 = int16(uint16(c.sample16(b1)) ^ xor)
			a2 = int16(uint16(c.sample16(b2)) ^ xor)
		}
		f := int32(s.cur & (1<<scspAddrShift - 1))
		smp = (int32(a1)*(1<<scspAddrShift-f) + int32(a2)*f) >> scspAddrShift
	case 1:
		smp = int32(int16(noise ^ xor))
	default:
		smp = int32(int16(xor))
	}
	if s.back {
		s.cur -= step
	} else {
		s.cur += step
	}
	s.nxt = s.cur + 1<<scspAddrShift
	if s.cur>>scspAddrShift >= s.lsa() && !s.back && s.lpslnk() && s.egState == egAttack {
		s.egState = egDecay1
	}
	lsa, lea := s.lsa(), s.lea()
	for k := 0; k < 2; k++ {
		p := &s.cur
		if k == 1 {
			p = &s.nxt
		}
		ad := *p >> scspAddrShift
		switch s.lpctl() {
		case 0:
			if ad >= lsa && ad >= lea {
				s.active = false
			}
		case 1:
			if ad >= lea {
				*p = lsa<<scspAddrShift + (*p - lea<<scspAddrShift)
			}
		case 2:
			if ad >= lsa && !s.back {
				*p = lea<<scspAddrShift - (*p - lsa<<scspAddrShift)
				s.back = true
			} else if (ad < lsa || *p&0x80000000 != 0) && s.back {
				*p = lea<<scspAddrShift - (lsa<<scspAddrShift - *p)
			}
		case 3:
			if ad >= lea {
				*p = lea<<scspAddrShift - (*p - lea<<scspAddrShift)
				s.back = true
			} else if (ad < lsa || *p&0x80000000 != 0) && s.back {
				*p = lsa<<scspAddrShift + (lsa<<scspAddrShift - *p)
				s.back = false
			}
		}
	}
	tl := s.tl()
	if !s.sdir() {
		att := min(0x3FF, s.egLevel()+alfo)
		smp = smp * scspEG[0x3FF-att] >> scspShift
	} else {
		tl = 0
	}
	stack = int16(smp * scspLPan[tl|7<<13] >> (scspShift + 1))
	return smp, stack
}

// stepSlot runs one slot for one sample, adding its direct output.
func (c *scsp) stepSlot(i int, outL, outR *int32) {
	s := &c.slot[i]
	var stack int16
	if s.att >= 0x3C0 {
		s.active = false
	}
	sc := *c.sampleCounter
	s.egRun(sc, (sc^(sc-1))&(sc^1))
	plfo := s.plfo(c.lfsr)
	noise := uint16(c.lfsr << 8)
	s.lfoRun()
	c.lfsr = c.lfsr>>1 | ((c.lfsr>>5^c.lfsr)&1)<<16
	alfo := s.alfo(c.lfsr)
	if s.active {
		smp, st := c.updateSlot(s, plfo, alfo, noise)
		stack = st
		tl := s.tl()
		if s.sdir() {
			tl = 0
		}
		c.dsp.mixs[s.r[10]>>3&0xF] += smp * scspLPan[tl|int(s.r[10]&7)<<13] >> (scspShift - 2)
		enc := tl | s.dipan()<<8 | s.disdl()<<13
		*outL += smp * scspLPan[enc] >> scspShift
		*outR += smp * scspRPan[enc] >> scspShift
	}
	c.delay[c.dPtr] = stack
	c.dValid[c.dPtr] = !s.stwinh()
	old := (c.dPtr + 1) % scspFMDelay
	if c.dValid[old] {
		c.ring[(c.bufPtr+64-(scspFMDelay-1))&63] = c.delay[old]
	}
	c.dPtr = (c.dPtr + 1) % scspFMDelay
	c.bufPtr = (c.bufPtr + 1) & 63
}

// effects runs the DSP for the sample and adds its outputs (mixed by
// slots 0-15's EFSDL and EFPAN).
func (c *scsp) effects(outL, outR *int32) {
	if c.dsp.stopped {
		c.dsp.mixs = [16]int32{}
		return
	}
	c.dsp.step(c.ram)
	for i := 0; i < 16; i++ {
		s := &c.slot[i]
		sdl := int(s.r[11] >> 5 & 7)
		if sdl == 0 {
			continue
		}
		enc := int(s.r[11]&0x1F)<<8 | sdl<<13
		*outL += int32(c.dsp.efreg[i]) * scspLPan[enc] >> scspShift
		*outR += int32(c.dsp.efreg[i]) * scspRPan[enc] >> scspShift
	}
}

// finish clips a chip's sample sums to the DAC: 18 bits (four times the
// 16-bit level) or 16.
func (c *scsp) finish(l, r int32) (int32, int32) {
	clip := func(v, lim int32) int32 { return min(max(v, -lim), lim-1) }
	if c.r[0]&0x100 != 0 {
		return clip(l, 131072), clip(r, 131072)
	}
	return clip(l>>2, 32768), clip(r>>2, 32768)
}
