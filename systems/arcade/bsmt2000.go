package arcade

// The BSMT2000 sample player (a TMS320C15 DSP running a fixed program),
// played here at a high level: 8-bit signed samples in 64 KB banks of the
// sample ROM, each voice with a 16.11 position and step, a loop from end
// back to start, and left and right volumes; one more voice plays 4-bit
// ADPCM in the modes that have it. The mode (voices, stereo, rate) is the
// last register selected before the chip's reset. Facts from the old
// high-level description of the chip in MAME (Aaron Giles).

type bsmtVoice struct {
	pos, rate, loopEnd, loopStart, bank, lvol, rvol, frac uint16
}

type bsmt2000 struct {
	rom     []byte
	voice   [13]bsmtVoice
	regmap  [128]*uint16
	lastReg uint8
	voices  int
	stereo  bool
	adpcm   bool
	rate    int // samples a second
	adCur   int32
	adDelta int32
}

const bsmtClock = 24000000

func newBSMT2000(rom []byte) *bsmt2000 {
	b := &bsmt2000{rom: rom}
	b.reset()
	return b
}

func (b *bsmt2000) reset() {
	for i := range b.voice {
		b.voice[i] = bsmtVoice{lvol: 0x7FFF, rvol: 0x7FFF}
	}
	b.setMode()
}

func (b *bsmt2000) setMode() {
	type mode struct {
		rate                                    int
		stereo, adpcm                           bool
		voices                                  int
		pos, rate2, end, loop, bank, rvol, lvol uint8
	}
	m := map[uint8]mode{
		0: {bsmtClock / 1000, false, true, 12, 0x00, 0x18, 0x24, 0x30, 0x3C, 0x48, 0},
		1: {bsmtClock / 1000, true, true, 11, 0x00, 0x16, 0x21, 0x2C, 0x37, 0x42, 0x4D},
		5: {bsmtClock / 1000, true, false, 12, 0x00, 0x18, 0x24, 0x30, 0x3C, 0x54, 0x60},
		6: {bsmtClock / 706, true, false, 8, 0x00, 0x10, 0x18, 0x20, 0x28, 0x38, 0x40},
		7: {bsmtClock / 750, true, false, 9, 0x00, 0x12, 0x1B, 0x24, 0x2D, 0x3F, 0x48},
	}
	md, ok := m[b.lastReg]
	if !ok {
		md = m[0]
	}
	b.rate, b.stereo, b.adpcm, b.voices = md.rate, md.stereo, md.adpcm, md.voices
	b.regmap = [128]*uint16{}
	for v := 0; v < b.voices; v++ {
		vc := &b.voice[v]
		b.regmap[int(md.pos)+v] = &vc.pos
		b.regmap[int(md.rate2)+v] = &vc.rate
		b.regmap[int(md.end)+v] = &vc.loopEnd
		b.regmap[int(md.loop)+v] = &vc.loopStart
		b.regmap[int(md.bank)+v] = &vc.bank
		b.regmap[int(md.rvol)+v] = &vc.rvol
		if b.stereo {
			b.regmap[int(md.lvol)+v] = &vc.lvol
		}
	}
	if b.adpcm {
		a := &b.voice[12]
		b.regmap[0x6D] = &a.loopEnd
		b.regmap[0x6F] = &a.bank
		b.regmap[0x73] = &a.rate
		b.regmap[0x74] = &a.rvol
		b.regmap[0x75] = &a.pos
		if b.stereo {
			b.regmap[0x76] = &a.lvol
		}
	}
}

func (b *bsmt2000) write(reg uint8, v uint16) {
	b.lastReg = reg
	if reg < 0x80 && b.regmap[reg] != nil {
		*b.regmap[reg] = v
		if b.regmap[reg] == &b.voice[12].rate {
			b.adCur, b.adDelta = 0, 10
		}
	}
}

func (b *bsmt2000) byteAt(bank, pos uint16) int32 {
	o := int(bank)<<16 | int(pos)
	if o >= len(b.rom) {
		return 0
	}
	return int32(int8(b.rom[o]))
}

// sample makes one output sample (left, right).
func (b *bsmt2000) sample() (int32, int32) {
	var l, r int32
	banks := uint16(len(b.rom) >> 16)
	for i := 0; i < b.voices; i++ {
		v := &b.voice[i]
		if v.bank >= banks {
			continue
		}
		s := b.byteAt(v.bank, v.pos)
		rv := int32(v.rvol)
		lv := rv
		if b.stereo {
			lv = int32(v.lvol)
		}
		l += s * lv
		r += s * rv
		f := uint32(v.frac) + uint32(v.rate)
		v.pos += uint16(f >> 11)
		v.frac = uint16(f & 0x7FF)
		if v.pos >= v.loopEnd {
			v.pos += v.loopStart - v.loopEnd
		}
	}
	if a := &b.voice[12]; b.adpcm && a.bank < banks && a.rate != 0 && a.pos < a.loopEnd {
		rv := int32(a.rvol)
		lv := rv
		if b.stereo {
			lv = int32(a.lvol)
		}
		l += b.adCur * lv >> 8
		r += b.adCur * rv >> 8
		a.frac++
		if a.frac == 6 {
			a.pos++
			a.frac = 0
		}
		if a.frac == 1 || a.frac == 4 {
			sh := uint(0)
			if a.frac == 1 {
				sh = 4
			}
			nib := int32(int8(uint8(b.byteAt(a.bank, a.pos))>>sh<<4) >> 4)
			d := b.adDelta * nib
			if nib > 0 {
				d += b.adDelta >> 1
			} else {
				d -= b.adDelta >> 1
			}
			b.adCur = min(max(b.adCur+d, -32768), 32767)
			tab := [8]int32{58, 58, 58, 58, 77, 102, 128, 154}
			an := nib
			if an < 0 {
				an = -an
			}
			b.adDelta = min(max(b.adDelta*tab[an]>>6, 1), 2000)
		}
		if a.pos >= a.loopEnd {
			a.rate = 0
		}
	}
	return l >> 9, r >> 9
}
