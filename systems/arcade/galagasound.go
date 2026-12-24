package arcade

import "math"

// The explosions and the speech on Namco's Galaga board. The 54XX puts out
// three four-bit levels, which go through resistor ladders and an op-amp
// band-pass filter each, and are mixed; Bosconian's 52XX puts out one, which
// is filtered and mixed with them. The part values are the boards' own.

const galRate = 96000

// galBiquad is a second-order filter's memory; its coefficients are apart.
type galBiquad struct{ X1, X2, Y1, Y2 float64 }

type galCoef struct{ a1, a2, b0, b1, b2 float64 }

const (
	galLow = iota
	galBand
	galHigh
)

// newGalCoef is a filter of corner f and damping d, by the bilinear
// transform.
func newGalCoef(kind int, f, d, gain float64) galCoef {
	w := math.Tan(math.Pi * f / galRate)
	den := 1 + d*w + w*w
	c := galCoef{a1: 2 * (w*w - 1) / den, a2: (1 - d*w + w*w) / den}
	switch kind {
	case galLow:
		c.b0, c.b1, c.b2 = w*w/den, 2*w*w/den, w*w/den
	case galBand:
		c.b0, c.b2 = d*w/den, -d*w/den
	case galHigh:
		c.b0, c.b1, c.b2 = 1/den, -2/den, 1/den
	}
	c.b0, c.b1, c.b2 = c.b0*gain, c.b1*gain, c.b2*gain
	return c
}

func (q *galBiquad) step(c *galCoef, x float64) float64 {
	y := c.b0*x + c.b1*q.X1 + c.b2*q.X2 - c.a1*q.Y1 - c.a2*q.Y2
	q.X2, q.X1, q.Y2, q.Y1 = q.X1, x, q.Y1, y
	return y
}

const (
	galRef  = 5 * 2.2 / (3.3 + 2.2) // the op amps' middle, 2 V
	galTop  = 3.5                   // the most they put out
	galBias = 22e3                  // two of the filters' resistor to ground
)

// galLadder is the voltage of each level of a four-bit ladder of resistors
// (ohms, low bit first) on 4 V outputs, and the ladder's own resistance.
func galLadder(r [4]float64) (v [16]float64, all float64) {
	g := 0.0
	for _, x := range r {
		g += 1 / x
	}
	for n := range v {
		for i, x := range r {
			if n>>i&1 != 0 {
				v[n] += 4 / x / g
			}
		}
	}
	return v, 1 / g
}

// Each output of the 54XX: the scale of its input, its filter, and its
// share of the mix.
var galNoise [3]struct {
	in, mix float64
	c       galCoef
}

var (
	galNoiseV, galSpeechV    [16]float64
	galSpeechHP, galSpeechLP = newGalCoef(galHigh, 80, 1/0.3, 1), newGalCoef(galLow, 2400, 1/0.9, 0.25)
)

func init() {
	var ladder float64
	galNoiseV, ladder = galLadder([4]float64{47e3, 22e3, 10e3, 4.7e3})
	galSpeechV, _ = galLadder([4]float64{100e3, 47e3, 22e3, 10e3})
	for i, f := range [3]struct{ r, bias, back, c, mix float64 }{
		{150e3, galBias, 470e3, 0.01e-6, 10e3},
		{47e3, 10e3, 150e3, 0.01e-6, 33e3},
		{100e3, galBias, 220e3, 0.001e-6, 33e3},
	} {
		r1 := ladder + f.r
		in := 1 / (1/r1 + 1/f.bias)
		n := &galNoise[i]
		n.in = in / r1
		n.mix = 3.3e3 / f.mix
		n.c = newGalCoef(galBand, 1/(2*math.Pi*f.c*math.Sqrt(in*f.back)), 2/math.Sqrt(f.back/in), -f.back/in/2)
	}
}

// galFilter is the analogue side's state.
type galFilter struct {
	board  int
	Noise  [3]byte // what the 54XX puts out: O low, O high, R1
	Speech byte
	bp     [3]galBiquad
	hp, lp galBiquad
	dc     float64
}

// step is the next 96 kHz sample, in the units of 16-bit sound.
func (f *galFilter) step() float64 {
	if f.board == galDigDug {
		return 0
	}
	v := 0.0
	for i := range f.bp {
		n := &galNoise[i]
		q := &f.bp[i]
		y := q.step(&n.c, (galNoiseV[f.Noise[i]]-galRef)*n.in)
		q.Y1 = max(-galRef, min(galTop-galRef, y)) // the amp's rails
		v -= q.Y1 * n.mix
	}
	scale := 40800.0
	if f.board == galBosco {
		v += f.lp.step(&galSpeechLP, f.hp.step(&galSpeechHP, galSpeechV[f.Speech]))
		scale = 38500
	}
	// the output capacitor takes out the steady part
	f.dc += (v - f.dc) * (2 * math.Pi * 16 / galRate)
	return (v - f.dc) * scale * 0.9
}
