package leappad

import "math"

// An approximate decoder for the book's speech. The real decoder and its
// tables are inside the LeapPad's chip; this one uses what can be read
// from the data alone, so it gives a whisper with the right timing and
// loudness and a guessed vocal-tract shape:
//
//   - a frame (30 ms, six 5 ms subframes) starts with a 32-bit header of
//     ten fields (5,4,4,3,3,3,3,3,2,2 bits), taken here as the first line
//     spectral frequency followed by the gaps to the next nine;
//   - each subframe starts with a 5-bit attenuation (higher is quieter);
//   - the rest of a subframe (the excitation) is not understood, so noise
//     stands in for it, and frames other than full ones repeat the last
//     full frame, fading.

var lspBits = [10]uint{5, 4, 4, 3, 3, 3, 3, 3, 2, 2}

// guessed quantizer ranges: first frequency, then gap minimum and step
// (Hz), set so the book's average line spectra come out near the usual
// averages for speech at 8 kHz (about 285, 470, 800, 1160, 1480, 1830,
// 2150, 2510, 2840 and 3200 Hz)
var lspGapMin = [10]float64{0, 35, 52, 97, 77, 102, 71, 128, 148, 202}
var lspGapStep = [10]float64{0, 24, 34, 97, 77, 102, 71, 128, 148, 202}

const lspScale = 0.85

// decodeSpeech makes 8 kHz samples for the clip at a.
func (m *Machine) decodeSpeech(a uint32, voiced bool) []int16 {
	end := m.nextClip(a)
	rate := m.mem(a)
	full, sub := 15, 32
	if rate == 1 {
		full, sub = 21, 48
	}
	word := func(p uint32) uint32 { return uint32(m.mem(p)) | uint32(m.mem(p+1))<<8 }
	sizes := speechFrameWords[rate&1]
	var out []int16
	var mem [10]float64
	seed := uint32(0x1234567)
	noise := func() float64 {
		seed = seed*1664525 + 1013904223
		return float64(int32(seed)) / (1 << 31)
	}
	var lastLSP, prevLSP [10]float64
	var lastAtt [6]int
	have, fade := false, 0
	phase := 0
	bits := make([]byte, 16*full)
	for p := a + 2; p+6 <= end; {
		mask := word(p)
		n, ok := sizes[int(mask)]
		if !ok {
			n = full
			for k := 3; k < full; k++ {
				if word(p+uint32(2*k)) == 0x0FFF {
					n = k
					break
				}
			}
		}
		if mask == 0x0FFF && p+uint32(2*full) <= end {
			for i := 0; i < full-1; i++ {
				w := word(p + 2 + uint32(2*i))
				for b := 0; b < 16; b++ {
					bits[16*i+b] = byte(w >> b & 1)
				}
			}
			val := func(o, n int) int {
				v := 0
				for i := 0; i < n; i++ {
					v |= int(bits[o+i]) << i
				}
				return v
			}
			if have {
				prevLSP = lastLSP
			}
			o := 0
			f := 0.0
			for k := 0; k < 10; k++ {
				v := float64(val(o, int(lspBits[k])))
				o += int(lspBits[k])
				if k == 0 {
					f = 100 + 18*v
				} else {
					f += (lspGapMin[k] + lspGapStep[k]*v) * lspScale
				}
				lastLSP[k] = f
			}
			if lastLSP[9] > 3850 {
				s := 3850 / lastLSP[9]
				for k := range lastLSP {
					lastLSP[k] *= s
				}
			}
			for k := 0; k < 6; k++ {
				lastAtt[k] = val(32+sub*k, 5)
			}
			if !have {
				prevLSP = lastLSP
			}
			have, fade = true, 0
		} else {
			fade += 6
			prevLSP = lastLSP
		}
		if !have {
			out = append(out, make([]int16, 240)...)
		} else {
			// loud subframes whose shape isn't all hiss are taken as voiced
			// and get a buzz at a steady pitch when asked for; others noise
			shaped := voiced && lowShare(lspToLPC(lastLSP)) > 0.15
			for k := 0; k < 6; k++ {
				// the shape glides from the last frame's to this one's
				var l [10]float64
				t := float64(k+1) / 6
				for j := range l {
					l[j] = prevLSP[j] + (lastLSP[j]-prevLSP[j])*t
				}
				lpc := lspToLPC(l)
				buzz := shaped && lastAtt[k]+fade <= 13
				amp := math.Pow(10, -float64(lastAtt[k]+fade)*0.1) * 2500
				for i := 0; i < 40; i++ {
					v := noise() * amp
					if buzz {
						phase++
						v *= 0.15
						// a little intonation: louder is a touch higher
						// (about 185-215 Hz)
						if period := pitchPeriod + (lastAtt[k]+fade-6)/2; phase >= period {
							phase = 0
							v += amp * 6
						}
					}
					for j := 0; j < 10; j++ {
						v -= lpc[j+1] * mem[j]
					}
					copy(mem[1:], mem[:9])
					mem[0] = v
					if v > 32767 {
						v = 32767
					} else if v < -32768 {
						v = -32768
					}
					out = append(out, int16(v))
				}
			}
		}
		p += uint32(2 * n)
	}
	// each clip at the same peak loudness (the real level is unknown)
	peak := 1
	for _, v := range out {
		peak = max(peak, int(v), -int(v))
	}
	for i, v := range out {
		out[i] = int16(int(v) * 9000 / peak)
	}
	return out
}

// pitchPeriod is the robot voice's pitch period in samples at middle
// loudness: 8000/40 = 200 Hz.
const pitchPeriod = 40

// lowShare is the part of the filter 1/A's power below 1 kHz.
func lowShare(a [11]float64) float64 {
	var lo, all float64
	for i := 0; i < 32; i++ {
		w := math.Pi * (float64(i) + 0.5) / 32
		var re, im float64
		for j := 0; j <= 10; j++ {
			re += a[j] * math.Cos(w*float64(j))
			im -= a[j] * math.Sin(w*float64(j))
		}
		p := 1 / (re*re + im*im + 1e-12)
		all += p
		if i < 8 {
			lo += p
		}
	}
	return lo / all
}

// lspToLPC turns ten line spectral frequencies (Hz at 8 kHz) into the
// coefficients of the all-pole filter 1/A(z), a[0] = 1.
func lspToLPC(lsp [10]float64) [11]float64 {
	mul := func(p []float64, w float64) []float64 {
		c := -2 * math.Cos(w)
		r := make([]float64, len(p)+2)
		for i, v := range p {
			r[i] += v
			r[i+1] += c * v
			r[i+2] += v
		}
		return r
	}
	P, Q := []float64{1}, []float64{1}
	for i := 0; i < 10; i += 2 {
		P = mul(P, math.Pi*lsp[i]/4000)
		Q = mul(Q, math.Pi*lsp[i+1]/4000)
	}
	var a [11]float64
	for i := 0; i <= 10; i++ {
		p, q := P[i], Q[i]
		if i > 0 {
			p += P[i-1]
			q -= Q[i-1]
		}
		a[i] = (p + q) / 2
	}
	return a
}
