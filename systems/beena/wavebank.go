package beena

import (
	"encoding/binary"
	"math"
)

// The MIDI synthesizer's wave ROM (9h0-0008.midipcm, 32 KB) holds, after
// the synthesizer's own program (up to 0xd00) and some tables:
//
//   - at 0xdd4, a list of 16-bit pointers (with bit 15 set; 0 ends it), one
//     per instrument;
//   - each instrument: its General MIDI program (128 for the drum kit), the
//     number of its key regions, and a pointer to each region;
//   - each region (20 bytes): the highest key it plays, its root key, the
//     address of its sample (bit 15 set), the length of its loop (the last
//     samples; 0 plays the sample once), the sample's length, a tuning ratio
//     (big-endian float), a pointer to its envelope, a pointer to its
//     vibrato (0: none), and its release rate (a float the level is
//     multiplied by each sample after the key is let go);
//   - each vibrato: the samples before it starts, the samples each step of
//     it lasts, and a pointer to 16 floats, one per step, added each sample
//     to the pitch (as a fraction of it): a cycle of 5-6 Hz and 2-10 cents;
//   - each envelope: its starting level (a float), then stages of a word
//     (top byte: 0 a level added each sample, 1 a factor the level is
//     multiplied by; the rest: the number of samples; with factor and 0
//     samples the stage lasts until the key is let go) and a float rate;
//     a 0 word ends it, and the level is then held;
//   - the samples, signed 8-bit, played at 22050 a second at the root key.
//
// Hopper's synthesizer plays these when the ROM is there; without it Hopper
// uses its own stand-in voices.

const waveRate = 22050

type envStage struct {
	mul  bool
	n    int // samples at waveRate (0 with mul: until release)
	rate float64
	out  float64 // rate per output sample
}

type waveRegion struct {
	hi, root byte
	start    int
	loop, n  int
	tune     float64
	level0   float64
	env      []envStage
	release  float64
	relOut   float64 // release factor per output sample
	vib      *vibrato
}

type vibrato struct {
	delay, period float64     // in output samples
	step          [16]float64 // added to the pitch each output sample
}

// WaveBank is the decoded wave ROM.
type WaveBank struct {
	pcm   []float32
	progs [129][]waveRegion
}

// ParseWaveROM decodes the synthesizer's wave ROM, or returns nil when b is
// not one.
func ParseWaveROM(b []byte) *WaveBank {
	if len(b) != 0x8000 {
		return nil
	}
	u16 := func(o int) int {
		if o < 0 || o+2 > len(b) {
			return 0
		}
		return int(binary.BigEndian.Uint16(b[o:]))
	}
	f32 := func(o int) float64 {
		if o < 0 || o+4 > len(b) {
			return 0
		}
		return float64(math.Float32frombits(binary.BigEndian.Uint32(b[o:])))
	}
	wb := &WaveBank{pcm: make([]float32, len(b))}
	for i, v := range b {
		wb.pcm[i] = float32(int8(v)) / 128
	}
	found := 0
	for o := 0xdd4; o < 0xe40; o += 2 {
		p := u16(o)
		if p == 0 {
			break
		}
		p &= 0x7fff
		if p+2 > len(b) {
			return nil
		}
		prog, n := int(b[p]), int(b[p+1])
		if prog > 128 || n == 0 || n > 64 {
			return nil
		}
		for k := 0; k < n; k++ {
			r := u16(p+2+2*k) & 0x7fff
			if r+20 > len(b) {
				return nil
			}
			reg := waveRegion{hi: b[r], root: b[r+1], start: u16(r+2) & 0x7fff, loop: u16(r + 4), n: u16(r + 6),
				tune: f32(r + 8), release: f32(r + 16)}
			if reg.start+reg.n > len(b) || reg.loop > reg.n || reg.tune <= 0 || reg.tune > 4 {
				return nil
			}
			if reg.release <= 0 || reg.release > 1 {
				reg.release = 0.999
			}
			e := u16(r+12) & 0x7fff
			reg.level0 = f32(e)
			for s, at := 0, e+4; s < 8 && at+8 <= len(b); s, at = s+1, at+8 {
				w := binary.BigEndian.Uint32(b[at:])
				if w == 0 {
					break
				}
				st := envStage{mul: w>>24 == 1, n: int(w & 0xffffff), rate: f32(at + 4)}
				if st.mul {
					st.out = math.Pow(math.Max(0, st.rate), rateRatio)
				} else {
					st.out = st.rate * rateRatio
				}
				reg.env = append(reg.env, st)
			}
			reg.relOut = math.Pow(reg.release, rateRatio)
			if x := u16(r+14) & 0x7fff; x != 0 && x+8 <= len(b) {
				tp := u16(x+4) & 0x7fff
				if per := u16(x + 2); per > 0 && tp+64 <= len(b) {
					v := &vibrato{delay: float64(u16(x)) / rateRatio, period: float64(per) / rateRatio}
					for i := range v.step {
						v.step[i] = f32(tp+4*i) * rateRatio
					}
					reg.vib = v
				}
			}
			wb.progs[prog] = append(wb.progs[prog], reg)
		}
		found++
	}
	if found < 8 || wb.progs[0] == nil {
		return nil
	}
	return wb
}

// region finds what plays note on a program (the drum kit on channel 10):
// the program's first region that reaches the note; a program the ROM
// does not have uses the nearest one below it.
func (wb *WaveBank) region(prog byte, drum bool, note byte) *waveRegion {
	p := int(prog)
	if drum {
		p = 128
	} else {
		for p > 0 && wb.progs[p] == nil {
			p--
		}
	}
	rs := wb.progs[p]
	for i := range rs {
		if note <= rs[i].hi {
			return &rs[i]
		}
	}
	if len(rs) > 0 {
		return &rs[len(rs)-1]
	}
	return nil
}

// sVoice is a voice playing from the wave ROM.
type sVoice struct {
	reg   *waveRegion
	pos   float64 // in samples from the start of the sample
	level float64
	stage int
	left  float64 // output samples left in the stage
	note  float64 // pitch step is worked out for
	step  float64
	age   float64 // output samples since the note started
	vib   float64 // the vibrato's pitch offset (a fraction)
}

const rateRatio = float64(waveRate) / OutRate

func (sv *sVoice) start(r *waveRegion) {
	*sv = sVoice{reg: r, level: r.level0, stage: -1}
	sv.next()
}

func (sv *sVoice) next() {
	sv.stage++
	if sv.stage < len(sv.reg.env) {
		st := sv.reg.env[sv.stage]
		sv.left = float64(st.n) / rateRatio
		if st.mul && st.n == 0 {
			sv.left = math.Inf(1)
		}
	}
}

// out renders one output sample at pitch (semitones from the root key);
// false once the voice has ended.
func (sv *sVoice) out(note float64, held bool, bank *WaveBank) (float64, bool) {
	r := sv.reg
	// envelope
	if held {
		if sv.stage < len(r.env) {
			st := r.env[sv.stage]
			if st.mul {
				sv.level *= st.out
			} else {
				sv.level += st.out
			}
			sv.left--
			if sv.left <= 0 {
				sv.next()
			}
		}
	} else {
		sv.level *= r.relOut
	}
	if sv.level > 1.5 {
		sv.level = 1.5
	}
	if sv.level < 0 {
		sv.level = 0
	}
	if (!held && sv.level < 0.0005) || (sv.stage >= len(r.env) && sv.level < 0.0002) {
		return 0, false
	}
	// sample
	i := int(sv.pos)
	if i >= r.n {
		return 0, false
	}
	j := i + 1
	if j >= r.n {
		if r.loop > 0 {
			j -= r.loop
		} else {
			j = i
		}
	}
	f := sv.pos - float64(i)
	x := float64(bank.pcm[r.start+i])*(1-f) + float64(bank.pcm[r.start+j])*f
	if note != sv.note || sv.step == 0 {
		sv.note, sv.step = note, r.tune*math.Exp2((note-float64(r.root))/12)*rateRatio
	}
	if v := r.vib; v != nil {
		sv.age++
		if sv.age > v.delay {
			sv.vib += v.step[int((sv.age-v.delay)/v.period)&15]
		}
		sv.pos += sv.step * (1 + sv.vib)
	} else {
		sv.pos += sv.step
	}
	if sv.pos >= float64(r.n) {
		if r.loop > 0 {
			for sv.pos >= float64(r.n) {
				sv.pos -= float64(r.loop)
			}
		}
	}
	return x * sv.level, true
}
