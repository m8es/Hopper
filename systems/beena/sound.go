package beena

// PCM is the chip's speech and sample channel: 16-bit mono samples pushed
// into a FIFO (0x5001000C) and a priority FIFO (0x50010010), played at
// 8 or 16 kHz.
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
}

const OutRate = 48000
const fifoMax = 0x400

func (p *PCM) reset() {
	*p = PCM{rate: 8000, volume: 1}
}

func (p *PCM) read(r uint32) uint32 {
	switch r {
	case 0:
		if p.regs[1] != 0 {
			return 0x0f
		}
		return 0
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

func push(q *[]int16, s uint16) {
	if s == 0 {
		return
	}
	if len(*q) >= fifoMax {
		*q = (*q)[1:]
	}
	*q = append(*q, int16(s))
}

// next is the PCM channel's next output sample.
func (p *PCM) next() float64 {
	p.acc += float64(p.rate) / OutRate
	for p.acc >= 1 {
		p.acc--
		switch {
		case len(p.fast) > 0:
			p.cur, p.fast = p.fast[0], p.fast[1:]
		case len(p.fifo) > 0:
			p.cur, p.fifo = p.fifo[0], p.fifo[1:]
		default:
			p.cur = 0
		}
	}
	return float64(p.cur) * p.volume
}

// audioTick plays dt seconds of speech and music.
func (m *Machine) audioTick(dt float64) {
	p := &m.PCM
	n := int(dt*OutRate + p.phase)
	p.phase += dt*OutRate - float64(n)
	for i := 0; i < n; i++ {
		m.Music.step(1.0 / OutRate)
		v := p.next() + m.Music.sample()*32767*MusicVolume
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
