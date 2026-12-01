package w55va91

// The audio unit (APU) at 0xFFF0A000, interrupt 7, from VTech's GPL source
// (sound/oss/w55va91_apu.c): it plays 16-bit PCM from a ring buffer in
// memory, RAMBSAD up to THAD2, and raises threshold 1 when it passes THAD1
// (the first half is free again) and threshold 2 at THAD2 (the second half),
// then starts over. The driver refills each half from its interrupt.
//
//	+0x00 APUCON bit 0 run    +0x04 PARCON bit 0 mono
//	+0x08 VOLCON headphone volume, left bits 12-8 and right 4-0 (0-31)
//	+0x0C APUINT bits 0-1 threshold 1 and 2 (written 0 to clear), bits 16-17 their enables
//	+0x10 RAMBSAD, +0x14 THAD1, +0x18 THAD2, +0x1C CURAD (where it plays now)
//
// The sample rate is the PLL clock / 256 / (ADOCKDIV + 1), ADOCKDIV being bits
// 9-0 of the clock select register (0xFFF00014); the PLL comes from 0xFFF0000C
// by the driver's own formula.
const (
	apuReg   = 0xfff0a000
	IRQAPU   = 7
	pllReg   = 0xfff0000c
	clkSel   = 0xfff00014
	apuMaxNS = 1e9 // never let more than a second of sound pile up

	// pllBoot is the PLL setting Hopper starts with, as the boot loader would
	// leave it: 27 MHz x 282 / 28 = 271.9 MHz. The real value is not known;
	// this one puts the audio rates the driver asks for (8 to 48 kHz) within
	// 0.6 % of the request.
	pllBoot = 280<<7 | 26
)

// ramMask drops bit 31 of an address: the iXL's driver gives the ring
// buffer's addresses in the uncached view of RAM (0x80000000 up).
const ramMask = 0x7fffffff

type apu struct {
	m                  *Machine
	con, par, vol, irq uint32
	base, th1, th2     uint32
	cur                uint32
	last               uint64 // emulated time the playback position was last moved
	frac               uint64 // sample fraction carried between moves (x 1e9)
	// Out collects the samples played, stereo, at Rate.
	Out  []int16
	Rate int

	spare []int16 // not saved: the buffer TakeAudio handed out last time
}

func (a *apu) read(r uint32) uint32 {
	switch r {
	case 0x00:
		return a.con
	case 0x04:
		return a.par
	case 0x08:
		return a.vol
	case 0x0c:
		return a.irq
	case 0x10:
		return a.base
	case 0x14:
		return a.th1
	case 0x18:
		return a.th2
	case 0x1c:
		// where it plays now: the iXL's driver measures what has played
		// by reading this in a loop
		a.advance()
		a.m.aic.update()
		// Never report a fragment boundary itself: the unit is always
		// part-way into a sample there, and the iXL's driver takes a
		// position exactly on a boundary for a full buffer (its poll then
		// says "not writable" and the menu program, polling with select,
		// loses the descriptor from its set for good).
		if IXL && (a.cur == a.base || a.cur == a.th1 || a.cur == a.th2) {
			return a.cur + 2
		}
		return a.cur
	}
	a.m.note("R", apuReg+r, 0)
	return 0
}

func (a *apu) write(r, v uint32) {
	a.advance()
	switch r {
	case 0x00:
		if v&1 != 0 && a.con&1 == 0 {
			a.cur = a.base
			a.last, a.frac = a.m.NowNS, 0
		}
		a.con = v
	case 0x04:
		a.par = v
	case 0x08:
		a.vol = v
	case 0x0c:
		a.irq = v&0x30000 | a.irq&v&3
	case 0x10:
		a.base = v
		a.cur = v
	case 0x14:
		a.th1 = v
	case 0x18:
		a.th2 = v
	default:
		a.m.note("W", apuReg+r, v)
	}
	a.m.aic.update()
}

func (a *apu) pending() bool { return a.irq&3&(a.irq>>16) != 0 }

// rate is the playback sample rate the clock registers give.
func (a *apu) rate() int {
	p := a.m.regs[pllReg]
	otdv := ((p >> 5 & 3) + 1) >> 1
	pll := 27000000 * uint64(p>>7&0x1ff+2) / uint64(p&0x1f+2) >> otdv
	div := uint64(a.m.regs[clkSel]&0x3ff) + 1
	r := int(pll / 256 / div)
	if r < 4000 || r > 96000 {
		return 0
	}
	return r
}

func (a *apu) running() bool {
	return a.con&1 != 0 && a.th2 > a.base && a.th1 > a.base && a.th1 < a.th2 && int(a.th2&ramMask) <= len(a.m.RAM)
}

// advance plays the samples due since the last move.
func (a *apu) advance() {
	now := a.m.NowNS
	if !a.running() {
		a.last = now
		return
	}
	rate := a.rate()
	if rate == 0 {
		a.last = now
		return
	}
	a.Rate = rate
	el := now - a.last
	if el > apuMaxNS {
		el = apuMaxNS
	}
	a.last = now
	tot := el*uint64(rate) + a.frac
	n := int(tot / 1e9)
	a.frac = tot % 1e9
	mono := a.par&1 != 0
	step := uint32(4)
	if mono {
		step = 2
	}
	lv, rv := int32(a.vol>>8&31), int32(a.vol&31)
	single := rv == 0 // the V.Reader's one speaker: the driver mutes the right side
	ram := a.m.RAM
	for ; n > 0; n-- {
		if a.cur < a.base || a.cur+step > a.th2 {
			a.cur = a.base
		}
		p := a.cur & ramMask
		l := int32(int16(uint16(ram[p]) | uint16(ram[p+1])<<8))
		r := l
		if !mono {
			r = int32(int16(uint16(ram[p+2]) | uint16(ram[p+3])<<8))
		}
		if single {
			r, rv = l, lv
		}
		a.Out = append(a.Out, int16(l*lv/31), int16(r*rv/31))
		prev := a.cur
		a.cur += step
		if prev < a.th1 && a.cur >= a.th1 {
			a.irq |= 1
		}
		if a.cur >= a.th2 {
			a.irq |= 2
			a.cur = a.base
		}
	}
	if a.pending() {
		a.m.aic.update()
	}
}

// next is when the playback position next reaches a threshold (0 = none).
func (a *apu) next() uint64 {
	if !a.running() || a.irq>>16&3 == 0 {
		return 0
	}
	rate := a.rate()
	if rate == 0 {
		return 0
	}
	step := uint32(4)
	if a.par&1 != 0 {
		step = 2
	}
	to := a.th2
	if a.cur < a.th1 {
		to = a.th1
	}
	samples := uint64((to - a.cur + step - 1) / step)
	return a.last + samples*1e9/uint64(rate) + 1
}

// TakeAudio returns the samples played since the last call (stereo, at the
// returned rate) and empties the buffer.
func (m *Machine) TakeAudio() ([]int16, int) {
	m.apu.advance()
	// two buffers in turn: the samples returned stay valid until the next call
	a := &m.apu
	out := a.Out
	a.Out, a.spare = a.spare[:0], out
	return out, a.Rate
}
