package pixter

// The LH79524's DMA controller (0xfffe1000): four streams, each with
// SOURCELO/HI +0x00/+0x04, DESTLO/HI +0x08/+0x0c, MAX +0x10, CTRL +0x14,
// current source/dest +0x18-0x24 and TCNT +0x28, at 0x40 apart; MASK
// 0xf0, CLR 0xf4 and STATUS 0xf8. Stream 0 serves the SSP's receive,
// stream 1 its transmit. CTRL: bit 0 enable, 1 source increment, 2 dest
// increment, 4:3 source size, 8:7 dest size, 9 incremental (0 wraps),
// 13 peripheral is the destination. Streams raise VIC sources 20-23.
//
// The Pixter Multimedia streams its sound to the SSP (as I2S, to a
// TLV320DAC26) through stream 1, a buffer at a time, waiting for each
// stream-1 interrupt. Hopper plays the halfwords as 16-bit stereo at
// MultiAudioRate.

// MultiAudioRate is the sound's sample rate (assumed: the codec's set-up
// over SPI is not decoded).
const MultiAudioRate = 22050

type dmaStream struct {
	src, dst, max, ctrl uint32
	cnt                 uint32 // transfers done
	frac                uint64
}

type dmac struct {
	s      [4]dmaStream
	mask   uint32
	status uint32
}

func (d *dmac) read(o uint32) uint32 {
	switch o {
	case 0xf0:
		return d.mask
	case 0xf8:
		st := d.status
		for i := range d.s {
			if d.s[i].ctrl&1 != 0 {
				st |= 0x100 << i
			}
		}
		return st
	}
	if o >= 0xc0+0x2c {
		return 0
	}
	s := &d.s[o/0x40]
	switch o % 0x40 {
	case 0x00:
		return s.src & 0xffff
	case 0x04:
		return s.src >> 16
	case 0x08:
		return s.dst & 0xffff
	case 0x0c:
		return s.dst >> 16
	case 0x10:
		return s.max
	case 0x14:
		return s.ctrl
	case 0x18:
		return (s.src + s.cnt*s.size()) >> 16
	case 0x1c:
		return (s.src + s.cnt*s.size()) & 0xffff
	case 0x28:
		return s.cnt
	}
	return 0
}

func (s *dmaStream) size() uint32 { return 1 << (s.ctrl >> 3 & 3) }

func (d *dmac) write(o, v uint32) {
	switch o {
	case 0xf0:
		d.mask = v & 0xff
		return
	case 0xf4:
		d.status &^= v & 0xff
		return
	}
	if o >= 0x100 {
		return
	}
	s := &d.s[o/0x40]
	v &= 0xffff
	switch o % 0x40 {
	case 0x00:
		s.src = s.src&0xffff0000 | v
	case 0x04:
		s.src = s.src&0xffff | v<<16
	case 0x08:
		s.dst = s.dst&0xffff0000 | v
	case 0x0c:
		s.dst = s.dst&0xffff | v<<16
	case 0x10:
		s.max = v
	case 0x14:
		if v&1 != 0 && s.ctrl&1 == 0 {
			s.cnt, s.frac = 0, 0
		}
		s.ctrl = v
	}
}

// pending is the VIC raw bits the streams raise.
func (d *dmac) pending() uint32 {
	return (d.status & d.mask & 0xf) << 20
}

// audioRun moves stream 1's sound on by clk system clocks.
func (m *Multi) audioRun(clk uint64) {
	s := &m.dma.s[1]
	if s.ctrl&1 == 0 || s.max == 0 {
		m.audioIdle(clk)
		return
	}
	s.frac += clk * MultiAudioRate * 2 // halfwords: two channels
	n := s.frac / MultiClk
	s.frac -= n * MultiClk
	for ; n > 0; n-- {
		a := s.src + s.cnt*s.size()
		v := int16(m.read16(a))
		if m.half {
			m.pcm = append(m.pcm, int16((int32(m.left)+int32(v))/2))
		} else {
			m.left = v
		}
		m.half = !m.half
		s.cnt++
		if s.cnt >= s.max {
			m.dma.status |= 1 << 1
			s.ctrl &^= 1
			return
		}
	}
	if len(m.pcm) > OutRate {
		m.pcm = m.pcm[len(m.pcm)-OutRate:]
	}
}

// audioIdle keeps time with silence while no sound streams.
func (m *Multi) audioIdle(clk uint64) {
	m.idleFrac += clk * MultiAudioRate
	n := m.idleFrac / MultiClk
	m.idleFrac -= n * MultiClk
	for ; n > 0 && len(m.pcm) < OutRate; n-- {
		m.pcm = append(m.pcm, 0)
	}
}

// PCM takes the samples made since the last call (mono, MultiAudioRate).
func (m *Multi) PCM() []int16 {
	p := m.pcm
	m.pcm = m.pcm[:0:0]
	return p
}
