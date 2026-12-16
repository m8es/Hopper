package emu

import "math"

// sincResampler converts stereo 16-bit sound from one rate to a lower or
// equal one with a windowed-sinc low-pass filter, so that what lies above
// the new rate's limit is removed instead of folding back down as harsh,
// out-of-tune noise (what linear interpolation leaves).
type sincResampler struct {
	step  float64     // input samples per output sample
	table [][]float32 // per fractional phase, the 2*sincTaps weights
	hist  []float32   // interleaved input not yet used up
	t     float64     // where the next output falls, in samples of hist
	out   []byte
}

const (
	sincTaps   = 16  // either side of the point
	sincPhases = 256 // fractional positions tabulated
)

func newSincResampler(inRate, outRate int) *sincResampler {
	r := &sincResampler{step: float64(inRate) / float64(outRate), t: sincTaps}
	// cut off a little below the lower rate's limit
	fc := 0.45 * float64(min(inRate, outRate)) / float64(inRate) // cycles per input sample
	r.table = make([][]float32, sincPhases+1)
	for p := 0; p <= sincPhases; p++ {
		frac := float64(p) / sincPhases
		w := make([]float32, 2*sincTaps)
		sum := 0.0
		for j := range w {
			d := float64(j-sincTaps+1) - frac // tap's distance from the point
			x := 2 * fc * d
			s := 2 * fc
			if x != 0 {
				s = math.Sin(math.Pi*x) / (math.Pi * d)
			}
			win := 0.42 + 0.5*math.Cos(math.Pi*d/sincTaps) + 0.08*math.Cos(2*math.Pi*d/sincTaps) // Blackman
			if math.Abs(d) >= sincTaps {
				win = 0
			}
			w[j] = float32(s * win)
			sum += s * win
		}
		for j := range w {
			w[j] /= float32(sum)
		}
		r.table[p] = w
	}
	r.hist = make([]float32, 2*sincTaps) // silence before the start
	return r
}

// process takes interleaved stereo samples and returns 16-bit stereo bytes
// at the output rate (the slice is reused by the next call).
func (r *sincResampler) process(in []int16) []byte {
	for _, v := range in {
		r.hist = append(r.hist, float32(v))
	}
	out := r.out[:0]
	n := len(r.hist) / 2
	for {
		i0 := int(r.t)
		if i0+sincTaps >= n {
			break
		}
		w := r.table[int((r.t-float64(i0))*sincPhases+0.5)]
		base := (i0 - sincTaps + 1) * 2
		var l, rr float32
		for j, k := range w {
			l += k * r.hist[base+2*j]
			rr += k * r.hist[base+2*j+1]
		}
		for _, v := range [2]float32{l, rr} {
			s := int32(math.Round(float64(v)))
			s = max(-32768, min(32767, s))
			out = append(out, byte(s), byte(s>>8))
		}
		r.t += r.step
	}
	// keep what the next outputs still need
	if drop := int(r.t) - sincTaps + 1; drop > 0 {
		r.hist = append(r.hist[:0], r.hist[2*drop:]...)
		r.t -= float64(drop)
	}
	r.out = out
	return out
}
