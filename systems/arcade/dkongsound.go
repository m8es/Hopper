package arcade

import (
	"encoding/binary"
	"math"
)

// The sound circuits of the Donkey Kong boards. Each effect is a few chips,
// resistors and capacitors of its own, worked out here from the parts'
// values, about 96,000 times a second. The 555s and the 74LS629s are
// oscillators whose pitch follows a voltage; Radar Scope and Donkey Kong
// also have slow oscillators made of CMOS inverters.

// dkSound is the state of the circuits. The boards use the parts that they
// have.
type dkSound struct {
	Noise  uint32  // shift register
	NoiseT float64 // of its clock
	Count  uint32  // counter
	On     [3]bool // the effects' inputs, as they were
	Osc    [3]dkInverterOsc
	Timer  [2]dk555
	VCO    [4]dkVCO
	Skid   [2]dkVCO    // Mario Bros.
	Shot   [3]float64  // seconds left of the one-shots
	Cap    [16]float64 // volts
	DAC    [4]float64  // the filter after the converter
	Mix    [3]float64

	sum, part float64 // the sample being made
}

func (s *dkSound) reset() { *s = dkSound{Noise: 1, On: [3]bool{true, true, true}} }

// pulse starts Mario Bros.' effect n, whose input is the write itself.
func (s *dkSound) pulse(n int) {
	s.Shot[n] = dkOneShot(27e3, 4.7e-6)
}

// dkOneShot is how long a 74LS123's pulse is.
func dkOneShot(r, c float64) float64 { return 0.25 * r * c * (1 + 700/r) }

// dkStep moves a capacitor towards v through a time constant rc, for t.
func dkStep(c *float64, v, rc, t float64) { *c += (v - *c) * 2 * t / (2*rc + t) }

// dkPass is what gets through a coupling capacitor.
func dkPass(c *float64, v, rc, t float64) float64 {
	dkStep(c, v, rc, t)
	return v - *c
}

// dkInverterOsc is two or three CMOS inverters, a resistor and a capacitor.
type dkInverterOsc struct {
	Cap  float64
	High bool
}

// step returns the oscillator's output and the voltage at its first input.
func (o *dkInverterOsc) step(rc, t float64) (out, in float64) {
	// the capacitor hangs between the input and an output that is the
	// opposite of the one charging it, so the input jumps by 5 volts and
	// comes back
	to := 0.0
	if o.High {
		to = 5
	}
	dkStep(&o.Cap, to, rc, t)
	if o.High && o.Cap > 2.5 {
		o.High, o.Cap = false, o.Cap+5
	} else if !o.High && o.Cap < 2.5 {
		o.High, o.Cap = true, o.Cap-5
	}
	return to, o.Cap
}

// dk555 is a 555 timer with 47 k and 27 k and its control pin driven.
type dk555 struct {
	Cap float64
	Low bool
}

func (o *dk555) step(control, c, t float64) (high bool) {
	control = max(control, 0.3)
	if o.Low {
		dkStep(&o.Cap, 0, 27e3*c, t)
		if o.Cap < control/2 {
			o.Low = false
		}
	} else {
		dkStep(&o.Cap, 5, 74e3*c, t)
		if o.Cap > min(control, 4.9) {
			o.Low = true
		}
	}
	return !o.Low
}

// dkVCO is half a 74LS629.
type dkVCO struct {
	In    float64 // the voltage at its input, after a capacitor
	Phase float64
}

// dkCurve is a 74LS629's measured pitch in Hz, with a given capacitor, at
// each of dkVolts.
type dkCurve [9]float64

var dkVolts = [9]float64{0.13, 0.25, 0.5, 0.75, 1, 2, 3, 4, 4.15}

var (
	dkVCO22n  = dkCurve{3139, 2883, 2820, 3336, 3805, 6498, 9796, 13440, 13980}
	dkVCO4n7  = dkCurve{14450, 13320, 12980, 15150, 17270, 28230, 41910, 56950, 59400}
	dkVCO220n = dkCurve{313, 288, 275, 324, 370, 635, 965, 1325, 1378}
	dkVCO120n = dkCurve{570, 538, 489, 560, 636, 1003, 1484, 2016, 2111}
	// with a different resistor, on Mario Bros.
	dkVCO3n9  = dkCurve{14470, 15190, 14980, 18150, 21690, 38790, 58580, 79890, 83100}
	dkVCO22nB = dkCurve{2458, 2593, 2540, 3081, 3676, 6590, 9974, 13620, 14170}
	dkVCO39n  = dkCurve{1380, 1448, 1419, 1717, 2053, 3677, 5561, 7610, 7920}
	dkVCO6n8  = dkCurve{8030, 8490, 8326, 10030, 12000, 21460, 32540, 44300, 46060}
)

func (c *dkCurve) hz(v float64) float64 {
	if v <= dkVolts[0] {
		return c[0]
	}
	for i := 1; i < len(c); i++ {
		if v < dkVolts[i] {
			f := (v - dkVolts[i-1]) / (dkVolts[i] - dkVolts[i-1])
			return c[i-1] + (c[i]-c[i-1])*f
		}
	}
	return c[len(c)-1]
}

// step runs the oscillator, and returns its output and how many times it
// rose.
func (o *dkVCO) step(c *dkCurve, t float64) (high bool, rises uint32) {
	o.Phase += c.hz(o.In) * t
	n := math.Floor(o.Phase)
	o.Phase -= n
	return o.Phase < 0.5, uint32(n)
}

// noise clocks a shift register of bits bits at hz, fed by two of its bits
// unequal, and returns whether it was clocked and the bit fed back.
func (s *dkSound) noise(hz float64, tap, bits uint, t float64) (rose, bit bool) {
	was := s.fed(tap, bits)
	for s.NoiseT += hz * t; s.NoiseT >= 1; s.NoiseT-- {
		in := uint32(0)
		if !s.fed(tap, bits) {
			in = 1
		}
		s.Noise = (s.Noise<<1 | in) & (1<<bits - 1)
	}
	now := s.fed(tap, bits)
	return now && !was, now
}

func (s *dkSound) fed(tap, bits uint) bool { return (s.Noise>>tap^s.Noise>>(bits-1))&1 != 0 }

// dkBang is the envelope of a stomp or a jump: the input's start lets a
// transistor empty a capacitor, which fills again slowly. While it is low
// the sound under it is heard. pulse and env are the two capacitors.
func dkBang(pulse, env *float64, on bool, pulseRC, c, t float64) float64 {
	v := 0.0
	if on {
		v = 5
	}
	drive := (v - *pulse) / 2
	if drive < -0.6 { // the transistor's diode
		dkStep(pulse, v+0.6, pulseRC/2, t)
	} else {
		dkStep(pulse, v, pulseRC, t)
	}
	if drive > 0.6 {
		dkStep(env, 0, 10e3*c, t)
	} else {
		dkStep(env, 5, 110e3*c, t)
	}
	return *env
}

// dkFollow is an emitter follower charging a capacitor through r1, which
// r2 empties.
func dkFollow(c *float64, v, r1, r2, farads, t float64) {
	if v -= 0.7; v > *c {
		dkStep(c, v*r2/(r1+r2), farads*r1*r2/(r1+r2), t)
	} else {
		dkStep(c, 0, r2*farads, t)
	}
}

// dkGate is a sound switched by a transistor onto a fading capacitor: rise
// is the resistance that charges it, short and load the ones after it with
// the transistor on and off.
func dkGate(c *float64, on, gate bool, rise, short, load, farads, t float64) float64 {
	v := 0.0
	if on {
		v = 5
	}
	// the diode takes the capacitor down to 0.6 volts, the resistors to none
	diode := v-*c < -0.6
	if diode {
		dkStep(c, v+0.6, (rise+1)*farads, t)
	}
	if gate {
		dkStep(c, v, (rise+short)*farads, t)
		return 0
	}
	dkStep(c, v, (rise+load)*farads, t)
	if diode {
		return -0.6
	}
	return (v - *c) * load / (rise + load)
}

// converter is the 8035's converter: its volume fades while P2's top bit is
// low, and a filter follows.
func (g *dkong) converter(t float64) float64 {
	s := &g.fx
	if g.mcu.P2&0x80 != 0 {
		s.DAC[0] = 1
	} else {
		dkStep(&s.DAC[0], 0, 0.1, t)
	}
	v := float64(g.dac) * 5 / 256 * s.DAC[0]
	// Sallen and Key's: 5.6 k twice, 22 nF and 10 nF
	const r, c1, c2 = 5.6e3, 22e-9, 10e-9
	const w = 1 / (r * r * c1 * c2)
	s.DAC[2] += ((v-s.DAC[1])*w - s.DAC[2]*2/(r*c1)) * t
	s.DAC[1] += s.DAC[2] * t
	return s.DAC[1]
}

// sample runs the circuits for one step and adds it to the sound.
func (g *dkong) sample() {
	rate := float64(dkBoards[g.board].lines * dkSlices)
	t := 1 / rate
	var v float64
	switch g.board {
	case dkRadar:
		v = g.radarSound(t)
	case dkKong:
		v = g.kongSound(t)
	case dkJr:
		v = g.jrSound(t)
	case dkMario:
		v = g.marioSound(t)
	}
	// down to 32 kHz: each of ours is the mean of what it covers
	s := &g.fx
	left := t * 32000
	for s.part+left >= 1 {
		s.sum += v * (1 - s.part)
		left -= 1 - s.part
		g.put(s.sum)
		s.sum, s.part = 0, 0
	}
	s.sum += v * left
	s.part += left
}

// put adds one sample, -1 to 1.
func (g *dkong) put(v float64) {
	n := uint16(int16(max(-1, min(1, v)) * 32767))
	g.audio = binary.LittleEndian.AppendUint16(g.audio, n)
	g.audio = binary.LittleEndian.AppendUint16(g.audio, n)
}

func (g *dkong) mixNES() {
	a, b := g.nes[0].APU.TakeSamples(), g.nes[1].APU.TakeSamples()
	for i := range min(len(a), len(b)) {
		g.put((float64(a[i]) + float64(b[i])) / 32768)
	}
}

// amplify mixes at a filter of rc and takes off the standing voltage.
func (s *dkSound) amplify(v, rc, couple, t float64) float64 {
	dkStep(&s.Mix[0], v, rc, t)
	return dkPass(&s.Mix[1], s.Mix[0], couple, t)
}

// dkControl is a 555's control pin: 5 k up and 10 k down inside the chip, a
// capacitor, and v volts behind r ohms outside it.
func dkControl(c *float64, v, r, farads, t float64) float64 {
	g := 1/r + 1/5e3 + 1/10e3
	dkStep(c, (v/r+5/5e3)/g, farads/g, t)
	return *c
}

// dkBend is the pitch of the walk and the jump: the input pulls it up and a
// slow oscillator shakes it. up is to 5 volts, when the input lets it.
func dkBend(c *float64, on bool, osc, up, r2, r3, r4, farads, t float64) float64 {
	v, r := 0.0, r2
	if on {
		v, r = 5, up+r2
	}
	g := 1/r + 1/r3
	return dkControl(c, (v/r+osc/r3)/g, 1/g+r4, farads, t)
}

func dkLevel(high bool) float64 {
	if high {
		return 4.5
	}
	return 0
}

func (g *dkong) kongSound(t float64) float64 {
	s := &g.fx
	walk, jump, stomp := g.snd&1 != 0, g.snd&2 != 0, g.snd&4 != 0

	if rose, _ := s.noise(4000, 10, 24, t); rose {
		s.Count++
	}
	env := dkBang(&s.Cap[0], &s.Cap[1], stomp, 20e-3, 3.3e-6, t)
	rumble := 0.0
	if s.Count&4 != 0 {
		rumble = 5
	}
	dkFollow(&s.Cap[2], max(env-0.4, rumble-0.8), 750, 2830, 1e-6, t)

	osc, _ := s.Osc[0].step(18e3*3.3e-6, t)
	pitch := dkBend(&s.Cap[3], jump, osc, 10e3, 10e3, 10e3, 1.2e3, 10e-6, t)
	tone := dkLevel(s.Timer[0].step(pitch, 47e-9, t))
	env = dkBang(&s.Cap[4], &s.Cap[5], jump, 20e-3, 4.7e-6, t)
	dkFollow(&s.Cap[6], max(env-0.4, tone-0.8), 150, 2830, 1e-6, t)

	osc, _ = s.Osc[1].step(4.3e3*10e-6, t)
	pitch = dkBend(&s.Cap[7], walk, osc, 1e3, 10e3, 12e3, 1.2e3, 3.3e-6, t)
	high := s.Timer[1].step(pitch, 33e-9, t)
	step := dkGate(&s.Cap[8], walk, high, 5.7e3, 910, 10e3, 3.3e-6, t)
	step = dkPass(&s.Cap[9], step, 53e-3, t) / 2

	const divide = 5.1 / 7.1
	mix := (s.Cap[2]*divide + s.Cap[6]*divide + step + 0.9*g.converter(t)) / 4
	return 1.6 * s.amplify(mix, 0.54e-3, 5e-3, t)
}

func (g *dkong) radarSound(t float64) float64 {
	s := &g.fx
	fire := func(n uint) bool { return g.snd>>n&1 != 0 }

	if rose, _ := s.noise(4000, 10, 24, t); rose {
		s.Count++
	}
	if !fire(6) {
		s.Count = 0
	}
	noise := func(bit uint32) float64 {
		if s.Count&bit != 0 {
			return 5 - 0.8
		}
		return 0
	}
	env := dkBang(&s.Cap[0], &s.Cap[1], fire(2), 30e-3, 22e-6, t)
	dkFollow(&s.Cap[2], max(env-0.4, noise(4)), 750, 2830, 1e-6, t)
	env = dkBang(&s.Cap[3], &s.Cap[4], fire(1), 20e-3, 10e-6, t)
	dkFollow(&s.Cap[5], max(env-0.4, noise(2)), 150, 2830, 1e-6, t)

	osc, _ := s.Osc[0].step(4.3e3*3.3e-6, t)
	high := false
	if pitch := dkControl(&s.Cap[6], osc*10/23.2, 13.2e3*10/23.2, 3.3e-6, t); fire(6) {
		high = s.Timer[0].step(pitch, 10e-9, t)
	}
	shot := dkGate(&s.Cap[7], fire(0), high, 5.7e3, 500, 1e3, 47e-6, t)
	shot = dkPass(&s.Cap[8], shot, 53e-3, t) / 2

	osc, _ = s.Osc[1].step(2e3*1e-6, t)
	_, slow := s.Osc[2].step(18e3*22e-6, t)
	dkStep(&s.Cap[9], max(0, dkInvert(slow)-0.7)/2, 11e-3, t)
	hum := 0.0
	if pitch := dkControl(&s.Cap[10], osc*10/11.33, 1.33e3*10/11.33, 3.3e-6, t); fire(7) &&
		!s.Timer[1].step(pitch, 33e-9, t) {
		hum = s.Cap[9]
	}
	hum = dkPass(&s.Cap[11], hum, 9e-3, t) * 0.433

	const divide = 5.1 / 7.1
	mix := (s.Cap[2]*divide + s.Cap[5]*divide + shot + hum + 0.35*g.converter(t)) / 5
	return 1.6 * s.amplify(mix, 0.1e-3, 7e-3, t)
}

// oneShot runs one-shot n, which starts when its input lets go.
func (s *dkSound) oneShot(n int, in bool, length, t float64) bool {
	if s.On[n] && !in {
		s.Shot[n] = length
	}
	s.On[n] = in
	return s.running(n, t)
}

func (s *dkSound) running(n int, t float64) bool {
	if s.Shot[n] <= 0 {
		return false
	}
	s.Shot[n] -= t
	return true
}

func dkVolt(high bool) float64 {
	if high {
		return 4.15
	}
	return 0.14
}

func (g *dkong) jrSound(t float64) float64 {
	s := &g.fx
	bit := func(n uint) bool { return s.Count>>n&1 != 0 }

	// walking, and the chirp of the snapjaws: one oscillator's counted
	// down, and bends its own pitch and another's
	walking := s.oneShot(0, g.snd&1 != 0, dkOneShot(47e3, 4.7e-6), t)
	chirp := g.snd&0x80 != 0
	from, back := uint(3), uint(11)
	if chirp {
		from, back = 6, 12
	}
	dkStep(&s.VCO[0].In, dkVolt(!walking), 33e-3, t)
	high, _ := s.VCO[0].step(&dkVCO22n, t)
	dkStep(&s.VCO[1].In, dkVolt(!bit(back)), 66e-3, t)
	_, n := s.VCO[1].step(&dkVCO4n7, t)
	steps := 4.9
	if walking && (high && !chirp) != bit(from) {
		steps = 0.2
	}
	s.Count += n

	jumping := s.oneShot(1, g.snd&2 != 0, dkOneShot(47e3, 22e-6), t)
	dkStep(&s.VCO[2].In, (dkVolt(jumping)*10+dkVolt(!bit(11))*47)/57, 0.388, t)
	high, _ = s.VCO[2].step(&dkVCO220n, t)
	jump := dkGate(&s.Cap[0], jumping, high, 120, 10e3, 100e3, 10e-6, t)
	jump = dkPass(&s.Cap[1], jump, 22e-3, t)

	climbing := s.oneShot(2, g.snd&4 != 0, dkOneShot(47e3, 22e-6), t)
	_, hiss := s.noise(710, 2, 16, t)
	climb := dkGate(&s.Cap[2], climbing, !hiss, 120, 4.7e3, 100e3, 10e-6, t)
	climb = dkPass(&s.Cap[3], climb, 9.4e-3, t)
	dkStep(&s.Cap[4], climb, 0.12e-3, t)

	falling := g.snd3&2 != 0
	dkStep(&s.VCO[3].In, dkVolt(!falling), 1.41, t)
	high, _ = s.VCO[3].step(&dkVCO120n, t)
	fall := 4.9
	if falling && high {
		fall = 0.2
	}

	// each through its own resistor
	mix := (fall/150 + steps/100 + s.Cap[4]/20 + jump/47 + g.converter(t)/47) /
		(1.0/150 + 1.0/100 + 1.0/20 + 2.0/47)
	return 0.7 * s.amplify(mix, 0.09e-3, 4.7e-3, t)
}

func (g *dkong) marioSound(t float64) float64 {
	s := &g.fx
	bit := func(n uint) bool { return s.Count>>n&1 != 0 }

	// Mario's and Luigi's steps: two oscillators, each against the other.
	// Their pitch is far above what is heard, so they run in smaller steps.
	pair := func(shot, a, b int, ca, cb *dkCurve, rc float64) float64 {
		on := s.running(shot, t)
		v := 0.115
		if on {
			v = 4
		}
		dkStep(&s.VCO[a].In, v*0.905, rc, t)
		s.VCO[b].In = s.VCO[a].In
		sum := 0.0
		for i := 0; i < 4; i++ {
			x, _ := s.VCO[a].step(ca, t/4)
			y, _ := s.VCO[b].step(cb, t/4)
			if x != y {
				sum++
			}
		}
		if !on {
			return 0.07
		}
		return 0.07 + sum/4*3.73
	}
	mario := pair(0, 0, 1, &dkVCO3n9, &dkVCO22nB, 42.6e-3)
	luigi := pair(1, 2, 3, &dkVCO39n, &dkVCO6n8, 20e-3)

	// the skid, as Donkey Kong Jr. walks
	skidding := s.oneShot(2, g.snd&0x80 != 0, dkOneShot(47e3, 4.7e-6), t)
	dkStep(&s.Skid[0].In, dkVolt(!skidding), 33e-3, t)
	high, _ := s.Skid[0].step(&dkVCO22n, t)
	dkStep(&s.Skid[1].In, dkVolt(!bit(11)), 66e-3, t)
	_, n := s.Skid[1].step(&dkVCO4n7, t)
	skid := 0.07
	if skidding && high != bit(3) {
		skid = 4.07
	}
	s.Count += n

	dkStep(&s.DAC[1], float64(g.dac)*4/256/2, 135e-6, t)
	mix := (mario/22 + luigi/22 + skid/100 + s.DAC[1]/22) / (3.0/22 + 1.0/100)
	return 0.8 * s.amplify(mix, 0.15e-3, 10e-3, t)
}
