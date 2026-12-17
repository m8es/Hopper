package beena

import "math"

// PCM is the chip's speech and sample channel: 16-bit mono samples pushed
// into a FIFO (0x5001000C) and a second FIFO (0x50010010), played at 8 or
// 16 kHz. The two play together, mixed: games stream speech into the first
// while sounds go into the second (Cooking Beena keeps both going for
// seconds at a time).
type PCM struct {
	regs   [0x10]uint32
	rate   int
	volume float64
	fifo   []int16
	fast   []int16
	phase  float64
	acc    float64
	cur    int16
	Out    []int16 // samples at OutRate, taken by the host

	prev     int16  // the sample before cur, to interpolate between them
	lp       biquad // smooths the speech's steps (it is 8 or 16 kHz)
	lpRate   int    // the rate lp is set for
	musLP    biquad // the same for the music
	dcOn     bool
	dcX, dcY float64 // the speaker coupling: takes away the DC level (the BIOS ramps it up at power-on)

	fx *pcmSecond // the second FIFO's place (not kept in states)
}

// pcmSecond is the second FIFO's playing sample and the one before it.
type pcmSecond struct{ prev, cur int16 }

// biquad is a second-order low-pass filter (RBJ cookbook).
type biquad struct {
	b0, b1, b2, a1, a2 float64
	x1, x2, y1, y2     float64
}

func (f *biquad) set(cut float64) {
	w := 2 * math.Pi * cut / OutRate
	alpha := math.Sin(w) / (2 * 0.7071)
	c := math.Cos(w)
	a0 := 1 + alpha
	f.b0 = (1 - c) / 2 / a0
	f.b1 = (1 - c) / a0
	f.b2 = f.b0
	f.a1 = -2 * c / a0
	f.a2 = (1 - alpha) / a0
}

func (f *biquad) run(x float64) float64 {
	y := f.b0*x + f.b1*f.x1 + f.b2*f.x2 - f.a1*f.y1 - f.a2*f.y2
	f.x2, f.x1, f.y2, f.y1 = f.x1, x, f.y1, y
	return y
}

// OutRate is the sample rate the Beena's sound is made at: the rate Hopper
// plays it at, so it needs no converting.
const OutRate = 32000
const fifoMax = 0x400

func (p *PCM) reset() {
	*p = PCM{rate: 8000, volume: 1}
	p.musLP.set(10000)
}

func (p *PCM) read(r uint32) uint32 {
	switch r {
	case 0: // bit 0: room in the FIFO, bit 2: room in the priority FIFO
		if p.regs[1] == 0 {
			return 0
		}
		v := uint32(0x0f)
		if len(p.fifo) > 0x1ff {
			v &^= 1
		}
		if len(p.fast) > 0x1ff {
			v &^= 4
		}
		return v
	case 1:
		if len(p.fifo) > 0x1ff {
			return p.regs[1] &^ 1
		}
	case 0x1c / 4:
		n := len(p.fifo)
		if n > 0x1ff {
			n = 0x1ff
		} else if n > 1 {
			n -= 2
		}
		return uint32(n)
	}
	return p.regs[r]
}

func (p *PCM) write(r, v uint32, a uint32, size int) {
	p.regs[r] = v
	switch r {
	case 1:
		if v&0x78 == 0x78 {
			p.rate = 8000
			if v&2 != 0 {
				p.rate = 16000
			}
			p.fifo = p.fifo[:0]
		}
	case 3, 4:
		hi, lo := size == 4 || (size == 2 && a&2 == 0), size == 4 || (size == 2 && a&2 != 0)
		q := &p.fifo
		if r == 4 {
			q = &p.fast
		}
		if hi {
			push(q, uint16(v>>16))
		}
		if lo {
			push(q, uint16(v))
		}
	case 6:
		p.volume = float64(v>>20&0x1ff) / 345
		if p.volume > 1 {
			p.volume = 1
		}
	}
}

// push adds a sample to a FIFO. A sample of 0 is a sample like any other:
// speech passes through 0 (the BIOS's ramp, quiet dither like 1 1 0 0,
// the middle of words); they were once dropped, which cut about one sample
// in 200 out of Tomica's speech and left a click at each.
func push(q *[]int16, s uint16) {
	if len(*q) >= fifoMax {
		*q = (*q)[1:]
	}
	*q = append(*q, int16(s))
}

// next is the PCM channel's next output sample.
func (p *PCM) next() float64 {
	if p.fx == nil {
		p.fx = &pcmSecond{}
	}
	f := p.fx
	p.acc += float64(p.rate) / OutRate
	for p.acc >= 1 {
		p.acc--
		p.prev, f.prev = p.cur, f.cur
		p.cur, f.cur = 0, 0
		if len(p.fifo) > 0 {
			p.cur, p.fifo = p.fifo[0], p.fifo[1:]
		}
		if len(p.fast) > 0 {
			f.cur, p.fast = p.fast[0], p.fast[1:]
		}
	}
	if p.lpRate != p.rate {
		p.lpRate = p.rate
		p.lp.set(float64(p.rate) * 0.45)
	}
	cur, prev := float64(p.cur)+float64(f.cur), float64(p.prev)+float64(f.prev)
	if !p.dcOn { // silent until the first sound, which the speaker was already at
		if cur == 0 {
			return 0
		}
		prev, p.dcX, p.dcOn = cur, cur, true
	}
	x := prev + (cur-prev)*p.acc
	const r = 1 - 2*math.Pi*20/OutRate // 20 Hz high-pass
	p.dcY = x - p.dcX + r*p.dcY
	p.dcX = x
	return p.lp.run(p.dcY) * p.volume
}

// audioTick plays dt seconds of speech and music.
func (m *Machine) audioTick(dt float64) {
	p := &m.PCM
	n := int(dt*OutRate + p.phase)
	p.phase += dt*OutRate - float64(n)
	for i := 0; i < n; i++ {
		m.Music.step(1.0 / OutRate)
		sp := p.next()
		if m.SpeechMute {
			sp = 0
		}
		v := sp + p.musLP.run(m.Music.sample()*32767*MusicVolume)
		if m.dubPos < len(m.Dub) { // a line spoken in English in its place
			v += float64(m.Dub[m.dubPos])
			m.dubPos++
		}
		if v > 32767 {
			v = 32767
		} else if v < -32768 {
			v = -32768
		}
		p.Out = append(p.Out, int16(v))
	}
	if len(p.Out) > OutRate {
		p.Out = p.Out[len(p.Out)-OutRate:]
	}
}

// MusicVolume scales Hopper's stand-in for the MIDI synthesizer.
var MusicVolume = 0.8
