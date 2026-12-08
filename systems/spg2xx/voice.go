package spg2xx

import (
	"fmt"
	"math"
)

// The ClickStart plays its jingles and speech through a second sound chip.
// The program sends it 16-bit commands through the serial unit (0x3d52),
// feeds it compressed sound 15 words at a time whenever it asks, and reads a
// status word back over two port C pins (bit 12 clock, bit 11 data).
//
// Commands: 0x6011, 0x6012, 0x68nn and 0x78nn at start-up (0x78nn trims the
// chip's clock), 0x7000|n play a sound in format n, 0x0000 "15 words of it
// follow", 0x6020 and 0x6040 stop. The Telestory sends each with bit 13
// clear first (0x5002, 0x4020) and repeats it with the bit set only when the
// chip is idle. Status: 0x10 playing, 0x40 wants more data, 0x04 ready for a
// new sound's first words (Telestory), 0x01 finished (given once).
//
// A sound starts with its length in bytes (32 bits, counting itself). The
// formats are two of Sunplus's SACM speech and audio codecs:
//
//	n = 2  SACM-A1600: a transform coder. A type word 0x8004-0x8009, then a
//	       frame per 128 samples.
//	n = 3  SACM-S720 (and S480): a CELP speech coder built on US Federal
//	       Standard 1016. 144-bit frames of 160 (or 240) samples.
//
// That identification, the frame layouts and the tables below come from the
// Ribbit emulator's published notes and source (github.com/MotifMixes/ribbit,
// crates/ribbit-clickstart/src/sio_audio.rs and docs/clickstart.md), whose
// author worked them out from Sunplus's own PC codec libraries. The code
// here is Hopper's own. The chip plays both formats at about 12.3 kHz; for
// A1600 that was measured against a recording of a real console, for S720
// it is Ribbit's estimate.

const (
	voiceRate = 12288 // samples a second
	voiceFIFO = 64    // words the chip holds ahead of playing
)

type voice struct {
	playing  bool
	finished bool
	isData   bool // a data packet is being received, and the chip asked for it
	format   uint16
	got      uint32 // words received, the length's two included
	total    uint32 // the sound's length in words; 0 until known
	lenLo    uint16
	fifo     []uint16
	shiftOut uint32 // status word being clocked out, next bit in bit 31
	clock    bool

	kind  int // 0 not started, 1 A1600, 2 S720, 3 unknown (silent)
	a16   a1600
	celp  s720
	pcm   []int16 // decoded, not yet played
	pcmN  int
	phase uint32
	prev  int32
	cur   int32
	Mute  bool
}

func (m *Machine) voiceCommand(cmd uint16) {
	v := &m.voice
	if cmd&0xc000 == 0x4000 {
		// The Telestory's driver writes each command first with bit 13
		// clear and, when the chip is idle, again with it set; while the
		// chip plays it sends only the first form. Both mean the command.
		cmd |= 0x2000
	}
	// A packet is taken only if the chip asked for one (status 0x40): the
	// Telestory's driver sends 15 zero words after a command otherwise.
	v.isData = cmd == 0 && v.playing && (v.total == 0 || v.got < v.total) && len(v.fifo)+15 <= voiceFIFO
	if cmd&0xf800 == 0x7800 {
		m.Joy.trim = cmd & 0x3ff
	}
	if cmd&0xf800 == 0x7000 || cmd == 0x6020 || cmd == 0x6040 {
		m.Joy.voiceTail = m.Joy.voiceLast // fade from where the output was
	}
	switch {
	case cmd&0xf800 == 0x7000:
		mute, sh, ck := v.Mute, v.shiftOut, v.clock
		*v = voice{playing: true, format: cmd & 0x7ff, Mute: mute, shiftOut: sh, clock: ck, fifo: v.fifo[:0], pcm: v.pcm[:0]}
	case cmd == 0x6020 || cmd == 0x6040:
		mute, sh, ck := v.Mute, v.shiftOut, v.clock
		*v = voice{Mute: mute, shiftOut: sh, clock: ck, fifo: v.fifo[:0], pcm: v.pcm[:0]}
	}
	if m.VoiceLog != nil {
		m.VoiceLog(cmd)
	}
}

// voiceData receives one word of a sound.
func (m *Machine) voiceData(w uint16) {
	v := &m.voice
	if !v.isData || !v.playing || v.total != 0 && v.got >= v.total {
		return
	}
	switch v.got {
	case 0:
		v.lenLo = w
	case 1:
		v.total = (uint32(w)<<16 | uint32(v.lenLo) + 1) / 2
		if v.total < 2 {
			v.total = 2
		}
	default:
		v.fifo = append(v.fifo, w)
	}
	v.got++
}

func (m *Machine) voiceFrame() {}

func (m *Machine) voiceStatus() uint16 {
	v := &m.voice
	if !v.playing {
		if v.finished {
			v.finished = false
			return 0x01
		}
		return 0
	}
	st := uint16(0x10)
	if (v.total == 0 || v.got < v.total) && len(v.fifo)+15 <= voiceFIFO {
		st |= 0x40
	}
	if v.got == 0 && m.IsTelestory() {
		// Ready for a new sound's first words. The Telestory's driver
		// keeps a new sound's address aside until it sees this, then
		// streams from it.
		st |= 0x04
	}
	return st
}

// voiceDecode turns the next frame in the FIFO into samples; false when
// there is not a whole frame yet.
func (v *voice) decode() bool {
	if v.kind == 0 {
		if len(v.fifo) == 0 {
			return false
		}
		switch t := v.fifo[0]; {
		case v.format == 2 && t >= 0x8004 && t <= 0x8009:
			v.kind, v.a16 = 1, a1600{mode: int(t & 0xf)}
			v.fifo = v.fifo[:copy(v.fifo, v.fifo[1:])]
		case v.format == 3:
			v.kind, v.celp = 2, s720{sub: 40}
		default:
			v.kind = 3
		}
	}
	need := 10
	switch v.kind {
	case 1:
		need = a1600Words[v.a16.mode-4]
	case 2:
		need = 9
	}
	if len(v.fifo) < need {
		return false
	}
	v.pcm, v.pcmN = v.pcm[:0], 0
	switch v.kind {
	case 1:
		v.pcm = v.a16.decode(v.fifo[:need], v.pcm)
	case 2:
		v.pcm = v.celp.decode(v.fifo[:need], v.pcm)
	default:
		v.pcm = append(v.pcm, make([]int16, 128)...)
	}
	v.fifo = v.fifo[:copy(v.fifo, v.fifo[need:])]
	return true
}

// voiceSample returns the chip's output for one sample at AudioRate.
func (m *Machine) voiceSample() int32 {
	v := &m.voice
	if !v.playing {
		return 0
	}
	v.phase += voiceRate
	for v.phase >= AudioRate {
		v.phase -= AudioRate
		for v.pcmN >= len(v.pcm) {
			if !v.decode() {
				if v.total != 0 && v.got >= v.total { // played out
					v.playing, v.finished = false, true
					m.Joy.voiceTail = m.Joy.voiceLast
					return 0
				}
				v.phase = 0 // waiting for data
				return v.prev / 2
			}
		}
		v.prev, v.cur = v.cur, int32(v.pcm[v.pcmN])
		v.pcmN++
	}
	if v.Mute {
		return 0
	}
	return (v.prev + (v.cur-v.prev)*int32(v.phase)/AudioRate) / 2
}

// ---- SACM-A1600 ----
//
// A frame holds the 128 coefficients of a lapped transform (MDCT) in 16
// bands of 8. Bits are read from the low end of each word up: sixteen 4-bit
// band scales, then the bands in order. Bands are given an allocation by
// loudness, loudest first (lower band on a tie), from the mode's list. A
// band with an allocation has a 3-bit peak position; the peak is the scale's
// gain with a sign bit, and the other seven coefficients get 0, 1, 2 or 4
// bits each depending on the allocation and where the peak is: a level in
// 64ths of the gain, the code's low bit the sign.

var a1600Gain = [16]int32{1, 3, 6, 11, 20, 36, 61, 103, 172, 288, 479, 797, 1324, 2200, 3653, 6066}
var a1600Words = [6]int{10, 12, 14, 16, 20, 24} // modes 4-9
var a1600Alloc = [6][16]uint8{
	{4, 4, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1},
	{6, 6, 6, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1},
	{8, 8, 4, 4, 4, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1},
	{8, 8, 8, 6, 6, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1},
	{8, 8, 8, 8, 8, 6, 4, 2, 2, 2, 2, 2, 1, 1, 1, 1},
	{8, 8, 8, 8, 8, 8, 6, 6, 4, 4, 2, 2, 2, 2, 2, 2},
}
var a1600Level = [5][]int32{nil, {5}, {3, 24}, {3, 12, 24, 41}, {1, 5, 9, 15, 21, 27, 35, 47}} // by bits

// a1600Width[allocation-2][peak][coefficient] = bits (allocations 2-6).
var a1600Width = [5][8][8]uint8{
	{{4, 2, 2, 0, 0, 0, 0, 0}, {2, 4, 2, 0, 0, 0, 0, 0}, {0, 2, 4, 2, 0, 0, 0, 0}, {0, 0, 2, 4, 2, 0, 0, 0}, {0, 0, 0, 2, 4, 2, 0, 0}, {0, 0, 0, 0, 2, 4, 2, 0}, {0, 0, 0, 0, 0, 2, 4, 2}, {0, 0, 0, 0, 0, 2, 2, 4}},
	{{4, 2, 2, 2, 2, 0, 0, 0}, {2, 4, 2, 2, 2, 0, 0, 0}, {2, 2, 4, 2, 2, 0, 0, 0}, {0, 2, 2, 4, 2, 2, 0, 0}, {0, 0, 2, 2, 4, 2, 2, 0}, {0, 0, 0, 2, 2, 4, 2, 2}, {0, 0, 0, 2, 2, 2, 4, 2}, {0, 0, 0, 2, 2, 2, 2, 4}},
	{{4, 2, 2, 2, 2, 2, 2, 0}, {2, 4, 2, 2, 2, 2, 2, 0}, {2, 2, 4, 2, 2, 2, 2, 0}, {2, 2, 2, 4, 2, 2, 2, 0}, {0, 2, 2, 2, 4, 2, 2, 2}, {0, 2, 2, 2, 2, 4, 2, 2}, {0, 2, 2, 2, 2, 2, 4, 2}, {0, 2, 2, 2, 2, 2, 2, 4}},
	{{4, 4, 2, 2, 2, 2, 2, 2}, {2, 4, 4, 2, 2, 2, 2, 2}, {2, 2, 4, 4, 2, 2, 2, 2}, {2, 2, 2, 4, 4, 2, 2, 2}, {2, 2, 2, 2, 4, 4, 2, 2}, {2, 2, 2, 2, 2, 4, 4, 2}, {2, 2, 2, 2, 2, 2, 4, 4}, {2, 2, 2, 2, 2, 2, 4, 4}},
	{{4, 4, 4, 4, 2, 2, 2, 2}, {4, 4, 4, 4, 2, 2, 2, 2}, {2, 4, 4, 4, 4, 2, 2, 2}, {2, 2, 4, 4, 4, 4, 2, 2}, {2, 2, 2, 4, 4, 4, 4, 2}, {2, 2, 2, 2, 4, 4, 4, 4}, {2, 2, 2, 2, 4, 4, 4, 4}, {2, 2, 2, 2, 4, 4, 4, 4}},
}

// bitReader reads fields from 16-bit words, lowest bit first.
type bitReader struct {
	w   []uint16
	pos int
}

func (b *bitReader) get(n uint8) uint32 {
	var v uint32
	for i := uint8(0); i < n; i++ {
		if j := b.pos >> 4; j < len(b.w) {
			v |= uint32(b.w[j]>>(uint(b.pos)&15)&1) << i
		}
		b.pos++
	}
	return v
}

type a1600 struct {
	mode    int // 4-9
	overlap [128]float32
	started bool
}

var a1600Cos, a1600Win = func() (c [128][128]float32, w [256]float32) {
	for m := range c {
		for k := range c[m] {
			c[m][k] = float32(math.Cos(math.Pi / 128 * (float64(m) + 0.5) * (float64(k) + 0.5)))
		}
	}
	for n := range w {
		w[n] = float32(math.Sin(math.Pi / 256 * (float64(n) + 0.5)))
	}
	return
}()

func (a *a1600) decode(words []uint16, out []int16) []int16 {
	br := bitReader{w: words}
	var scale [16]uint8
	for b := range scale {
		scale[b] = uint8(br.get(4))
	}
	// Hand out the mode's allocations, loudest band first.
	var alloc [16]uint8
	var taken [16]bool
	for _, al := range a1600Alloc[a.mode-4] {
		best := -1
		for b := 0; b < 16; b++ {
			if !taken[b] && (best < 0 || scale[b] > scale[best]) {
				best = b
			}
		}
		alloc[best], taken[best] = al, true
	}
	var x [128]float32
	for b := 0; b < 16; b++ {
		al := alloc[b]
		if al == 0 || al == 7 {
			continue
		}
		gain := a1600Gain[scale[b]]
		peak := int(br.get(3))
		for i := 0; i < 8; i++ {
			var v int32
			if i == peak {
				v = gain
				if br.get(1) != 0 {
					v = -v
				}
			} else {
				bits := uint8(4)
				switch {
				case al == 1:
					bits = 0
				case al <= 6:
					bits = a1600Width[al-2][peak][i]
				}
				if bits != 0 {
					code := br.get(bits)
					lv := a1600Level[bits]
					if bits == 1 {
						v = gain * lv[0] >> 6
					} else {
						v = gain * lv[code>>1] >> 6
					}
					if code&1 != 0 {
						v = -v
					}
				}
			}
			x[b*8+i] = float32(v)
		}
	}
	// Inverse lapped transform: a 128-point DCT-IV, unfolded to 256 samples,
	// sine-windowed and overlapped with the previous frame. Sunplus's scale
	// is -2. The first frame only primes the overlap.
	var u [128]float32
	for m := range u {
		row := &a1600Cos[m]
		var acc float32
		for k, v := range x {
			if v != 0 {
				acc += row[k] * v
			}
		}
		u[m] = acc
	}
	y := func(n int) float32 {
		switch m := n + 64; {
		case m < 128:
			return u[m]
		case m < 256:
			return -u[255-m]
		default:
			return -u[m-256]
		}
	}
	if a.started {
		for n := 0; n < 128; n++ {
			s := -2 * (a.overlap[n] + y(n)*a1600Win[n])
			out = append(out, clip16(s))
		}
	}
	a.started = true
	for n := 0; n < 128; n++ {
		a.overlap[n] = y(n+128) * a1600Win[n+128]
	}
	return out
}

func clip16(s float32) int16 {
	switch {
	case s > 32767:
		return 32767
	case s < -32768:
		return -32768
	}
	return int16(math.Round(float64(s)))
}

// ---- SACM-S720 / S480 ----
//
// A CELP speech coder. From Federal Standard 1016 it takes the ten line
// spectral pairs (the standard's tables) and the 10th-order synthesis
// filter; the excitation is its own: an adaptive codebook (pitch delay in
// thirds of a sample) plus two pulses on a grid of every other sample.
//
// A frame is 144 bits read from each byte's low bit up, skipping the first
// byte's top nibble (the mode: 2 = 40-sample subframes, 1 = 60):
// ten LSP indices (3,4,4,4,4,3,3,3,3,3 bits), then for each of 4 subframes a
// pitch delay (8 bits; 5 in subframes 2 and 4, a step from the one before),
// a pulse pair (9), a grid bit, a pitch gain (4), a pulse gain (4), and the
// second and first pulses' signs.

var s720LSPHz = [112]int32{
	100, 170, 225, 250, 280, 340, 420, 500,
	210, 235, 265, 295, 325, 360, 400, 440, 480, 520, 560, 610, 670, 740, 810, 880,
	420, 460, 500, 540, 585, 640, 705, 775, 850, 950, 1050, 1150, 1250, 1350, 1450, 1550,
	620, 660, 720, 795, 880, 970, 1080, 1170, 1270, 1370, 1470, 1570, 1670, 1770, 1870, 1970,
	1000, 1050, 1130, 1210, 1285, 1350, 1430, 1510, 1590, 1670, 1750, 1850, 1950, 2050, 2150, 2250,
	1470, 1570, 1690, 1830, 2000, 2200, 2400, 2600,
	1800, 1880, 1960, 2100, 2300, 2480, 2700, 2900,
	2225, 2400, 2525, 2650, 2800, 2950, 3150, 3350,
	2760, 2880, 3000, 3100, 3200, 3310, 3430, 3550,
	3190, 3270, 3350, 3420, 3490, 3590, 3710, 3830,
}
var s720LSPBits = [10]uint8{3, 4, 4, 4, 4, 3, 3, 3, 3, 3}
var s720PulseGain = [16]int32{0, 1, 3, 13, 35, 64, 98, 136, 178, 224, 278, 340, 418, 520, 660, 870}

// Interpolation for a delay of 1/3 and 2/3 of a sample (8 taps, Q15).
var s720Interp = [2][8]int32{
	{-235, 1050, -3571, 12714, 26674, -5216, 1629, -383},
	{-383, 1629, -5216, 26674, 12714, -3571, 1050, -235},
}

const s720History = 148 // the longest delay (140) and the interpolation's reach

type s720 struct {
	sub       int // samples a subframe: 40 (S720) or 60 (S480)
	haveLSP   bool
	oldLSP    [10]int32 // Q15 of 4 kHz
	delayCode int32
	hist      [s720History]int16 // past excitation, latest first
	mem       [10]int16          // the filter's past outputs, latest first
}

// s720Pair turns a 9-bit code into two pulse positions: the pairs a < b of
// 0-29 in order. Codes past the last pair mean no pulses.
func s720Pair(code int) (a, b int, ok bool) {
	for a = 0; a < 29; a++ {
		if row := 29 - a; code < row {
			return a, a + 1 + code, true
		} else {
			code -= row
		}
	}
	return 0, 0, false
}

// s720LPC turns line spectral frequencies (Q15 of 4 kHz) into the filter
// 1/(1 + a1 z^-1 + ... + a10 z^-10), coefficients in Q11.
func s720LPC(lsp *[10]int32) (a [10]int32) {
	var c [10]float64
	for i, f := range lsp {
		if f < 0 {
			f = 0
		} else if f > 32767 {
			f = 32767
		}
		c[i] = math.Cos(math.Pi * float64(f) / 32768)
	}
	// P is built from the odd-numbered pairs and Q from the even ones.
	build := func(first int) (p [11]float64) {
		p[0] = 1
		n := 1
		for i := first; i < 10; i += 2 {
			for k := n + 1; k >= 0; k-- {
				v := p[k]
				if k >= 1 {
					v -= 2 * c[i] * p[k-1]
				}
				if k >= 2 {
					v += p[k-2]
				}
				p[k] = v
			}
			n += 2
		}
		return
	}
	p, q := build(0), build(1)
	for k := range a {
		i := k + 1
		v := math.Round((p[i] + p[i-1] + q[i] - q[i-1]) / 2 * 2048)
		if v > 32767 {
			v = 32767
		} else if v < -32768 {
			v = -32768
		}
		a[k] = int32(v)
	}
	return
}

func (s *s720) decode(words []uint16, out []int16) []int16 {
	var bytes [18]byte
	for i, w := range words[:9] {
		bytes[i*2], bytes[i*2+1] = byte(w), byte(w>>8)
	}
	switch bytes[0] & 0xf0 {
	case 0x10:
		s.sub = 60
	case 0x20:
		s.sub = 40
	}
	n := s.sub
	pos := 0
	get := func(bits uint8) int32 {
		var v int32
		for i := uint8(0); i < bits; i++ {
			if pos == 4 {
				pos = 8 // the mode nibble is not part of the stream
			}
			if pos>>3 < len(bytes) {
				v |= int32(bytes[pos>>3]>>(uint(pos)&7)&1) << i
			}
			pos++
		}
		return v
	}
	var lsp [10]int32
	base := 0
	for i := range lsp {
		lsp[i] = s720LSPHz[base+int(get(s720LSPBits[i]))] * 32768 / 4000
		base += 1 << s720LSPBits[i]
	}
	old := s.oldLSP
	if !s.haveLSP {
		old = lsp
	}
	var v [60]int32
	for sf := 0; sf < 4; sf++ {
		bitsDelay := uint8(8)
		if sf&1 != 0 {
			bitsDelay = 5
		}
		code := get(bitsDelay)
		pair := int(get(9))
		grid := int(get(1))
		pitchGain := get(4) * 6144 / 5 // steps of 0.075, Q14
		pulse := s720PulseGain[get(4)]
		sign2 := get(1) != 0
		sign1 := get(1) != 0
		if sf&1 != 0 {
			code += s.delayCode - 16
			if code < 0 {
				code = 0
			} else if code > 255 {
				code = 255
			}
		} else {
			s.delayCode = code
		}
		// 13 to 76 2/3 samples in thirds, then 77 to 140 whole.
		delay, frac := int(code/3+13), int(code%3)
		if code > 191 {
			delay, frac = int(code-115), 0
		}
		// The spectrum moves from the last frame's to this one's over the frame.
		wOld := [4]int32{24576, 16384, 8192, 0}[sf]
		wNew := [4]int32{8192, 16384, 24576, 32767}[sf]
		var l [10]int32
		for i := range l {
			l[i] = wOld*old[i]*2>>16 + wNew*lsp[i]*2>>16
		}
		a := s720LPC(&l)
		// Adaptive codebook: the excitation `delay` samples back; where that
		// reaches into this subframe the vector repeats itself.
		past := func(j int) int32 {
			if j >= 0 {
				if j < s720History {
					return int32(s.hist[j])
				}
				return 0
			}
			return v[-j-1]
		}
		for i := 0; i < n; i++ {
			if frac == 0 {
				v[i] = past(delay - 1 - i)
			} else {
				var acc int32
				for k, tap := range s720Interp[frac-1] {
					acc += past(delay+3-i-k) * tap * 2 >> 16
				}
				v[i] = acc
			}
		}
		p1, p2 := -1, -1
		if pa, pb, ok := s720Pair(pair); ok {
			p1, p2 = grid+2*pa, grid+2*pb
		}
		g1, g2 := pulse, pulse
		if sign1 {
			g1 = -g1
		}
		if sign2 {
			g2 = -g2
		}
		copy(s.hist[n:], s.hist[:s720History-n])
		for i := 0; i < n; i++ {
			e := int16(v[i] * pitchGain * 2 >> 15)
			if i == p1 { // each pulse repeats every `delay` samples
				e += int16(g1)
				p1 += delay
			}
			if i == p2 {
				e += int16(g2)
				p2 += delay
			}
			s.hist[n-1-i] = e
			var acc int32
			for k := range a {
				acc += 2 * a[k] * int32(s.mem[k])
			}
			y := int16(int32(e) - (acc+2048)>>12)
			copy(s.mem[1:], s.mem[:9])
			s.mem[0] = y
			o := int32(y)
			if o > 2047 {
				o = 2047
			}
			o *= 16
			if o < -32768 {
				o = -32768
			}
			out = append(out, int16(o))
		}
	}
	s.oldLSP, s.haveLSP = lsp, true
	return out
}

// voicePins follows port C as the program writes it. A status read starts
// when the program turns pin 11 into an input (the status is latched then);
// each rise of the clock on pin 12 moves on to the next bit, top bit first.
func (m *Machine) voicePins(out, dir, oldOut, oldDir uint16) {
	v := &m.voice
	if oldDir&0x0800 != 0 && dir&0x0800 == 0 {
		v.shiftOut = uint32(m.voiceStatus()) << 16
	}
	if oldOut&0x1000 == 0 && out&0x1000 != 0 {
		v.shiftOut <<= 1
	}
}

// VoiceState describes the speech chip model, for debugging.
func (m *Machine) VoiceState() string {
	v := &m.voice
	return fmt.Sprintf("playing=%v finished=%v format=%d kind=%d got=%d total=%d buffered=%d", v.playing, v.finished, v.format, v.kind, v.got, v.total, len(v.fifo))
}

// SetVoiceMute turns the second sound chip's output on or off. Its timing
// runs either way.
func (m *Machine) SetVoiceMute(mute bool) { m.voice.Mute = mute }
