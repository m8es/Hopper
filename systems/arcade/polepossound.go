package arcade

import "math"

// The sound of Namco's Pole Position board: eight voices of waveforms, in
// stereo, a recorded engine played at the speed of the car's, the 54XX's
// explosions and crashes and the 52XX's speech. The part values are the
// board's own.

// ppSoundState is what the sound circuits hold.
type ppSoundState struct {
	engine [2]byte // its speed: low, and high, which is loudness too
	noise  [3]byte // what the 54XX puts out: O low, O high, R1
	speech byte

	acc    [8]uint32
	pos    uint32
	crash  [3]galBiquad
	motor  [3]galBiquad
	hp, lp galBiquad
	dc     float64
	sum    [2]float64
	n      int
}

// ppBand is an op amp's band-pass filter: its input's scale and its shape.
type ppBand struct {
	in float64
	c  galCoef
}

// newPPBand is the filter with r1 into it, r2 from there to ground, r3
// back from the output, and two capacitors of c.
func newPPBand(r1, r2, r3, c float64) ppBand {
	rin := 1 / (1/r1 + 1/r2)
	return ppBand{rin / r1, newGalCoef(galBand, 1/(2*math.Pi*c*math.Sqrt(rin*r3)), 2/math.Sqrt(r3/rin), -r3/rin/2)}
}

var (
	ppCrash              [3]ppBand
	ppMotor              = [3]ppBand{newPPBand(220e3, 33e3, 390e3, 0.01e-6), newPPBand(150e3, 22e3, 330e3, 0.0047e-6), {1, newGalCoef(galHigh, 950, 1/0.707, 1)}}
	ppMotorOut           = [3]float64{4.7e3, 7.5e3, 10e3}
	ppMotorAll           = 1 / (1/ppMotorOut[0] + 1/ppMotorOut[1] + 1/ppMotorOut[2])
	ppLoud               [8]float64 // the engine's loudness, by its speed's top bits
	ppSpeechHP, ppSpeech = newGalCoef(galHigh, 100, 1/0.3, 1), newGalCoef(galLow, 1200, 1/0.8, 0.5)
)

func init() {
	_, ladder := galLadder([4]float64{47e3, 22e3, 10e3, 4.7e3})
	ppCrash = [3]ppBand{
		newPPBand(ladder+22e3, 22e3, 180e3, 0.047e-6),
		newPPBand(ladder+15e3, 15e3, 120e3, 0.022e-6),
		newPPBand(ladder+22e3, 12e3, 120e3, 0.0022e-6),
	}
	for n := range ppLoud {
		sum := 2200.0
		for i, r := range [3]float64{1000, 2200, 4700} {
			if n>>i&1 == 0 { // a switch of 250 ohms across it
				r = 1 / (1/r + 1.0/250)
			}
			sum += r
		}
		ppLoud[n] = sum / 10000
	}
}

// ppRails keeps an op amp's output between its supplies, around its middle.
func ppRails(v float64) float64 { return max(-galRef, min(galTop-galRef, v)) }

// sample is a 96 kHz sample; three make one of ours.
func (g *polepos) sample() {
	s := &g.snd
	left, right := 0.0, 0.0
	if g.latch&ppSound != 0 {
		for v := range s.acc {
			r, r2 := g.work[0x3C0+v*4:], g.work[0x3E0+v*4:]
			s.acc[v] = (s.acc[v] + (uint32(r[0]) | uint32(r[1])<<8)) & 0x1FFFFF
			if r2[3]&8 != 0 {
				continue
			}
			w := float64(int(g.rom.wave[int(r2[3]&7)<<5|int(s.acc[v]>>16)]&15) - 8)
			left += w * float64((r[3]>>4+r2[3]>>4)/2)
			right += w * float64((r[3]&15+r[2]>>4)/2)
		}
	}
	both := 0.0
	for i := range s.crash {
		f, q := &ppCrash[i], &s.crash[i]
		q.Y1 = ppRails(q.step(&f.c, (galNoiseV[s.noise[i]]-galRef)*f.in))
		both += q.Y1 * 16384 * 0.9
	}
	both += ppRails(s.lp.step(&ppSpeech, s.hp.step(&ppSpeechHP, galSpeechV[s.speech]-galRef))) * 16384 * 0.9

	x := 0.0
	if s.engine[0]&1 != 0 {
		hi := uint32(s.engine[1] & 63)
		s.pos += (hi+1)*64 + uint32(s.engine[0]&62) + 1
		x = (3.4/255*float64(g.rom.engine[int(hi>>3&7)<<11|int(s.pos>>11&0x7FF)]) - galRef) * ppLoud[hi>>3&7]
	}
	m := 0.0
	for i := range s.motor {
		f, q := &ppMotor[i], &s.motor[i]
		q.Y1 = ppRails(q.step(&f.c, x*f.in))
		m += q.Y1 / ppMotorOut[i]
	}
	both += m * ppMotorAll / 2 * 32768 * 0.9 * 0.77

	s.dc += (both - s.dc) * (2 * math.Pi * 16 / galRate)
	both -= s.dc
	s.sum[0] += left*32*0.8 + both
	s.sum[1] += right*32*0.8 + both
	if s.n++; s.n == 3 {
		g.put(s.sum[0]/3, s.sum[1]/3)
		s.sum, s.n = [2]float64{}, 0
	}
}
