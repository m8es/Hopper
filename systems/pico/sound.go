package pico

// PSG is the SN76489-style tone generator: three square-wave channels and
// a noise channel, 4-bit attenuation each, clocked at 3.58 MHz / 16.
type PSG struct {
	tone    [3]uint16
	vol     [4]uint8
	noise   uint8
	latch   uint8
	count   [4]int32
	out     [4]bool
	lfsr    uint16
	frac    int64
	samples []int16
}

const psgClock = 3579545 / 16

var psgVol = func() [16]int32 {
	var t [16]int32
	v := 4096.0
	for i := 0; i < 15; i++ {
		t[i] = int32(v)
		v /= 1.2589 // 2 dB a step
	}
	return t
}()

func (p *PSG) reset() {
	*p = PSG{lfsr: 0x8000, vol: [4]uint8{15, 15, 15, 15}}
}

func (p *PSG) write(v uint8) {
	if v&0x80 != 0 {
		p.latch = v >> 4 & 7
		ch := p.latch >> 1
		if p.latch&1 != 0 {
			p.vol[ch] = v & 15
			return
		}
		if ch == 3 {
			p.noise = v & 7
			p.lfsr = 0x8000
			return
		}
		p.tone[ch] = p.tone[ch]&0x3F0 | uint16(v&15)
		return
	}
	ch := p.latch >> 1
	if p.latch&1 != 0 {
		p.vol[ch] = v & 15
		return
	}
	if ch == 3 {
		p.noise = v & 7
		p.lfsr = 0x8000
		return
	}
	p.tone[ch] = p.tone[ch]&15 | uint16(v&0x3F)<<4
}

// run makes the samples for clk 68000 clocks.
func (p *PSG) run(clk int) {
	p.frac += int64(clk) * AudioRate
	n := p.frac / CPUHz
	p.frac %= CPUHz
	step := int32(psgClock / AudioRate) // tone ticks a sample (about 7)
	for i := int64(0); i < n; i++ {
		var s int32
		for ch := 0; ch < 3; ch++ {
			per := int32(p.tone[ch])
			if per < 2 {
				p.out[ch] = true
			} else {
				p.count[ch] -= step
				for p.count[ch] <= 0 {
					p.count[ch] += per
					p.out[ch] = !p.out[ch]
				}
			}
			if p.out[ch] {
				s += psgVol[p.vol[ch]]
			} else {
				s -= psgVol[p.vol[ch]]
			}
		}
		// noise
		var per int32
		switch p.noise & 3 {
		case 0:
			per = 0x10
		case 1:
			per = 0x20
		case 2:
			per = 0x40
		default:
			per = int32(p.tone[2])
		}
		if per < 1 {
			per = 1
		}
		p.count[3] -= step
		for p.count[3] <= 0 {
			p.count[3] += per
			p.out[3] = !p.out[3]
			if p.out[3] {
				var fb uint16
				if p.noise&4 != 0 { // white: taps 0 and 3
					fb = (p.lfsr ^ p.lfsr>>3) & 1
				} else {
					fb = p.lfsr & 1
				}
				p.lfsr = p.lfsr>>1 | fb<<15
			}
		}
		if p.lfsr&1 != 0 {
			s += psgVol[p.vol[3]]
		} else {
			s -= psgVol[p.vol[3]]
		}
		p.samples = append(p.samples, int16(s/2))
	}
}

func (p *PSG) take() []int16 {
	s := p.samples
	p.samples = nil
	return s
}

// ADPCM is the Pico's speech chip (a uPD7759-type ADPCM decoder fed a
// nibble stream through a FIFO). For now the data is accepted and the
// chip reports itself idle; speech is silent.
type ADPCM struct {
	ctrl    uint16
	fifo    int
	samples []int16
	frac    int64
}

func (a *ADPCM) reset()           { *a = ADPCM{} }
func (a *ADPCM) data(v uint16)    { a.fifo++ }
func (a *ADPCM) control(v uint16) { a.ctrl = v; a.fifo = 0 }
func (a *ADPCM) status() uint16   { return a.ctrl &^ 0x8000 }
func (a *ADPCM) irq() bool        { return false }
func (a *ADPCM) take() []int16    { s := a.samples; a.samples = nil; return s }
func (a *ADPCM) run(clk int)      { a.fifo = 0 }
