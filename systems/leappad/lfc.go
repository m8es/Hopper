package leappad

// LFC speech: the LeapPad's sound unit is the Leapster's voice engine, and
// voice 7 decodes LeapFrog's LFC speech streams with a codebook the base
// unit's ROM holds at 0x900 (0x4F00 bytes, the same as the Leapster's).
//
// This decoder is a Go translation of the LFC decoder in MAME's Leapster
// sound device, src/mame/leapfrog/leapster_a.cpp:
//
//	license: BSD-3-Clause
//	copyright-holders: Alice Shelton, Peter Wilhelmsen
//
// (see THIRD-PARTY-NOTICES.txt). In short: a stream is a mode word (0, 1
// or 2) and records of a 16-bit control word (bits 0-5 mark active
// subframes, 6-11 voiced ones; upper four bits zero), then, if any are
// active, ten reflection-coefficient indexes (5,4,4,3,3,3,3,3,2,2 bits)
// into scalar Q15 tables at codebook + 0x880. A record stands for six
// 32-sample subframes (192 samples, 24 ms) whose excitation arrives with
// the next record: noise vectors with a gain and sign for unvoiced
// subframes, 4/6/8 signed pulses with a gain and shape for voiced ones.
// Control 0x0FC0 ends the stream. The first 256 samples are dropped.

import "math"

// CodebookSize is the size of the LFC codebook in the base ROM at 0x900.
const CodebookSize = 0x4F00

// CodebookOffset is where the base ROM keeps it.
const CodebookOffset = 0x900

// ValidCodebook reports whether cb looks like an LFC codebook: its ten
// reflection-coefficient tables (at 0x880) each run in one direction.
func ValidCodebook(cb []byte) bool {
	if len(cb) < CodebookSize {
		return false
	}
	t := 0x880
	for _, b := range lfcBits {
		n := 1 << b
		up, down := true, true
		for i := 1; i < n; i++ {
			a, c := lfcQ15(cb, t+2*(i-1)), lfcQ15(cb, t+2*i)
			up = up && c >= a
			down = down && c <= a
		}
		if !up && !down || lfcQ15(cb, t) == lfcQ15(cb, t+2*(n-1)) {
			return false
		}
		t += 2 * n
	}
	return true
}

var lfcBits = [10]uint{5, 4, 4, 3, 3, 3, 3, 3, 2, 2}

func lfcQ15(cb []byte, off int) float64 {
	if off < 0 || off+1 >= len(cb) {
		return 0
	}
	return float64(int16(uint16(cb[off])|uint16(cb[off+1])<<8)) / 32768
}

type lfcDecoder struct {
	cb      []byte
	word    func() uint16
	mode    int
	flags   uint16
	end     int // 0 streaming, 1 the last record read, 2 drained
	coeff   [2][10]float64
	history [10]float64
	samples [192]float64
}

func bitsOf(v uint64, start, n uint) uint64 { return v >> start & (1<<n - 1) }

func (d *lfcDecoder) table(off uint64) float64 { return lfcQ15(d.cb, int(off)) }

func (d *lfcDecoder) excitation(s []float64, voiced bool) {
	code := uint64(d.word())
	if !voiced {
		gain := 32768 * d.table(0x840+2*bitsOf(code, 8, 5))
		sign := 1.0
		if bitsOf(code, 13, 1) != 0 {
			sign = -1
		}
		base := 0xF00 + 64*bitsOf(code, 0, 8)
		for i := range 32 {
			s[i] = gain * sign * d.table(base+2*uint64(i))
		}
		return
	}
	for i := 1; i < 2+d.mode; i++ {
		code |= uint64(d.word()) << (16 * i)
	}
	positions := [3][8]uint{{12, 20, 24, 28}, {11, 22, 27, 32, 37, 42}, {11, 22, 27, 32, 37, 42, 48, 53}}
	signs := [3][8]uint{{16, 17, 18, 19}, {16, 17, 18, 19, 20, 21}, {16, 17, 18, 19, 20, 21, 47, 63}}
	shapes := [3]uint64{0x000, 0x180, 0x400}
	count := 4 + 2*d.mode
	gain := 32768 * d.table(0x780+0x40*uint64(d.mode)+2*bitsOf(code, 0, 5))
	shape := shapes[d.mode] + 2*uint64(count-1)*bitsOf(code, 5, 6)
	width, scale := uint(4), 2
	if d.mode > 0 {
		width, scale = 5, 1
	}
	for i := 0; i < count; i++ {
		pos := int(bitsOf(code, positions[d.mode][i], width)) * scale
		amp := gain
		if i > 0 {
			amp = gain * d.table(shape+2*uint64(i-1))
		}
		if pos < 32 {
			if bitsOf(code, signs[d.mode][i], 1) != 0 {
				s[pos] -= amp
			} else {
				s[pos] += amp
			}
		}
	}
}

func (d *lfcDecoder) synth() {
	var a [10]float64
	for order := 0; order < 10; order++ {
		k := d.coeff[0][order]
		old := a
		for i := 0; i < order; i++ {
			a[i] = old[i] - k*old[order-1-i]
		}
		a[order] = k
	}
	for i := range d.samples {
		v := d.samples[i]
		for j := 0; j < 10; j++ {
			v += a[j] * d.history[j]
		}
		copy(d.history[1:], d.history[:9])
		d.history[0] = v
		d.samples[i] = math.Max(-32768, math.Min(32767, v))
	}
}

// parse reads the next record without making sound (for lengths).
func (d *lfcDecoder) parse() bool {
	d.cb = nil
	return d.frame()
}

// frame decodes the next 192 samples into d.samples; false at the end.
func (d *lfcDecoder) frame() bool {
	if d.end == 2 {
		return false
	}
	d.samples = [192]float64{}
	d.coeff[0] = d.coeff[1]
	if d.end == 1 {
		d.end = 2
	} else {
		flags := d.word()
		if flags&0xF000 != 0 {
			return false
		}
		if flags&0x3F != 0 {
			code := uint32(d.word())
			code |= uint32(d.word()) << 16
			table := uint64(0x880)
			for i, b := range lfcBits {
				d.coeff[1][i] = d.table(table + 2*uint64(code&(1<<b-1)))
				code >>= b
				table += 2 << b
			}
		}
		for i := 0; i < 6; i++ {
			if d.flags>>(5-i)&1 != 0 {
				d.excitation(d.samples[32*i:32*i+32], d.flags>>(11-i)&1 != 0)
			}
		}
		d.flags = flags
		if flags == 0x0FC0 {
			d.end = 1
		}
	}
	if d.cb != nil {
		d.synth()
	}
	return true
}

// decodeLFC decodes the speech stream at physical address a to 8 kHz
// samples with the base ROM's codebook.
func (m *Machine) decodeLFC(a uint32) []int16 { return m.decodeLFCWith(a, m.Codebook) }

func (m *Machine) decodeLFCWith(a uint32, cb []byte) []int16 {
	p := a
	limit := m.nextClip(a)
	d := &lfcDecoder{cb: cb}
	d.word = func() uint16 {
		if p+1 >= limit+0x1000 { // a runaway stream: give up
			d.end = 2
			return 0xF000
		}
		w := uint16(m.mem(p)) | uint16(m.mem(p+1))<<8
		p += 2
		return w
	}
	d.mode = int(d.word())
	if d.mode > 2 {
		return nil
	}
	var out []int16
	skip := 256
	for len(out) < 8000*60 && d.frame() {
		for _, v := range d.samples {
			if skip > 0 {
				skip--
				continue
			}
			out = append(out, int16(v))
		}
	}
	return out
}

// normalise scales samples so their peak is peak.
func normalise(s []int16, peak int) []int16 {
	top := 1
	for _, v := range s {
		top = max(top, int(v), -int(v))
	}
	for i, v := range s {
		s[i] = int16(int(v) * peak / top)
	}
	return s
}

// standInCodebook is a made-up LFC codebook for when the base ROM isn't
// there: the stream's structure (voicing, pulse places and signs, timing)
// is exact, but its gains, reflection coefficients, pulse shapes and noise
// are guesses, so the voice comes out recognisably timed but blurred.
var standInCB []byte

func standInCodebook() []byte {
	if standInCB != nil {
		return standInCB
	}
	cb := make([]byte, CodebookSize)
	put := func(off int, v float64) {
		x := int(math.Round(v * 32767))
		x = max(-32768, min(32767, x))
		cb[off], cb[off+1] = byte(x), byte(x>>8)
	}
	seed := uint32(12345)
	rnd := func() float64 { // uniform -1..1
		seed = seed*1664525 + 1013904223
		return float64(int32(seed)) / (1 << 31)
	}
	// pulse shapes (ratios of the later pulses to the first): 0x000-0x780
	for off := 0; off < 0x780; off += 2 {
		put(off, 0.6+0.3*rnd())
	}
	// gains: 2 dB steps, index 31 loudest (voiced 0x780-0x83F, unvoiced
	// 0x840-0x87F). Unvoiced subframes (quiet hiss) mostly use the lowest
	// indexes, voiced ones the middle: so the tables rise.
	for i := 0; i < 32; i++ {
		g := 0.5 * math.Pow(10, -2*float64(31-i)/20)
		for mode := 0; mode < 3; mode++ {
			put(0x780+0x40*mode+2*i, g)
		}
		put(0x840+2*i, g*0.6)
	}
	// reflection coefficients: falling from about 0.98 to -0.98, finer near
	// the ends. Unvoiced subframes (hiss: a rising spectrum, k1 below zero)
	// mostly come with high k1 indexes, voiced ones with lower ones.
	t := 0x880
	for _, b := range lfcBits {
		n := 1 << b
		for i := 0; i < n; i++ {
			x := 1 - (float64(i)+0.5)/float64(n)*2
			put(t+2*i, math.Sin(math.Pi/2*x*0.88))
		}
		t += 2 * n
	}
	// noise vectors
	for off := 0xF00; off+1 < CodebookSize; off += 2 {
		put(off, 0.3*(rnd()+rnd()+rnd())/1.7)
	}
	standInCB = cb
	return cb
}

// DecodeLFC decodes the LFC speech stream that word reads (a 16-bit word
// at a time; ok false past the end of the data) with the codebook cb, to
// 8 kHz samples. It gives nil if the stream's mode word is not 0, 1 or 2.
// The Leapster's sound unit decodes the same streams with the same
// codebook (its BaseROM keeps it at CodebookOffset too).
func DecodeLFC(cb []byte, word func() (uint16, bool)) []int16 {
	d := &lfcDecoder{cb: cb}
	d.word = func() uint16 {
		w, ok := word()
		if !ok {
			d.end = 2
			return 0xF000
		}
		return w
	}
	d.mode = int(d.word())
	if d.mode > 2 {
		return nil
	}
	var out []int16
	skip := 256
	for len(out) < 8000*60 && d.frame() {
		for _, v := range d.samples {
			if skip > 0 {
				skip--
				continue
			}
			out = append(out, int16(v))
		}
	}
	return out
}
