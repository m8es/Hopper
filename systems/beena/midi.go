package beena

import "math"

// The MIDI block (0x70000000) plays Standard MIDI File track data that the
// game streams into it (0x70000008, four bytes a word): delta times and
// events, with tempo meta events, timed by the ticks-per-quarter note
// written to 0x70000018. 0x7000000C sends one message at once (the top
// bytes of the word). 0x70000004: 2 starts playing; bits 0 and 2 together
// stop and silence it. Bit 1 of 0x70000000 reads 1 while its buffer is
// full.
//
// The notes are played from the synthesizer's wave ROM (9h0-0008.midipcm,
// see wavebank.go) when it is there, and otherwise by a small stand-in
// synthesizer of Hopper's own.
type Midi struct {
	fifo    []byte
	playing bool
	div     float64 // ticks per quarter note
	tempo   float64 // microseconds per quarter note
	wait    float64 // seconds until the next event is due
	haveD   bool    // wait holds the next event's delta
	status  byte

	ch     [16]midiCh
	voices [24]voice

	bank *WaveBank  // the wave ROM, if there is one
	sv   [24]sVoice // the voices' state when they play from it

	combs   [][]float64 // reverb
	aps     [][]float64
	combPos []int
}

type midiCh struct {
	prog      byte
	vol, expr float64
	bend      float64 // semitones
	sustain   bool
}

type voice struct {
	on       bool
	held     bool // key down (else releasing)
	ch, note byte
	vel      float64
	phase    float64
	freq     float64
	env      float64
	age      float64
	wave     int
	drum     bool
	noise    uint32
	lp       float64
	phase2   float64
	ks       []float64 // plucked string delay line
	ksPos    int
}

const midiFifoMax = 256

func (s *Midi) reset() {
	*s = Midi{div: 480, tempo: 500000, bank: s.bank}
	for i := range s.ch {
		s.ch[i] = midiCh{vol: 100.0 / 127, expr: 1}
	}
}

func (s *Midi) busy() bool { return len(s.fifo) > midiFifoMax-4 }

func (s *Midi) write(r, v uint32) {
	switch r {
	case 1:
		if v&5 == 5 {
			s.playing = false
			s.fifo = s.fifo[:0]
			s.haveD = false
			s.allOff()
		} else if v&2 != 0 {
			s.playing = true
		}
	case 2:
		s.fifo = append(s.fifo, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
	case 3:
		b := []byte{byte(v >> 24), byte(v >> 16), byte(v >> 8)}
		if b[0] >= 0x80 {
			s.message(b[0], b[1], b[2])
		}
	case 6:
		if v&0xffff != 0 {
			s.div = float64(v & 0xffff)
		}
	}
}

func (s *Midi) allOff() {
	for i := range s.voices {
		s.voices[i].on = false
	}
}

// vlq reads a variable-length number from the FIFO at i.
func (s *Midi) vlq(i int) (v uint32, n int, ok bool) {
	for n = 0; n < 4; n++ {
		if i+n >= len(s.fifo) {
			return 0, 0, false
		}
		b := s.fifo[i+n]
		v = v<<7 | uint32(b&0x7f)
		if b&0x80 == 0 {
			return v, n + 1, true
		}
	}
	return v, n, true
}

// step plays dt seconds of the sequence.
func (s *Midi) step(dt float64) {
	if !s.playing {
		return
	}
	s.wait -= dt
	for guard := 0; guard < 64; guard++ {
		if !s.haveD {
			d, n, ok := s.vlq(0)
			if !ok {
				if s.wait < 0 {
					s.wait = 0
				}
				return
			}
			s.fifo = s.fifo[n:]
			s.wait += float64(d) * s.tempo / 1e6 / s.div
			s.haveD = true
		}
		if s.wait > 0 {
			return
		}
		if !s.event() {
			return // the rest of the event has not arrived
		}
		s.haveD = false
	}
}

// event plays the event at the front of the FIFO; false if it is not all
// there yet.
func (s *Midi) event() bool {
	f := s.fifo
	if len(f) == 0 {
		return false
	}
	st := f[0]
	i := 1
	if st < 0x80 {
		st, i = s.status, 0
	}
	switch {
	case st == 0xff:
		if len(f) < 2 {
			return false
		}
		l, n, ok := s.vlq(2)
		if !ok || len(f) < 2+n+int(l) {
			return false
		}
		data := f[2+n : 2+n+int(l)]
		switch f[1] {
		case 0x51:
			if len(data) == 3 {
				s.tempo = float64(uint32(data[0])<<16 | uint32(data[1])<<8 | uint32(data[2]))
			}
		case 0x2f:
			s.playing = false
		}
		s.fifo = f[2+n+int(l):]
		return true
	case st == 0xf0 || st == 0xf7:
		l, n, ok := s.vlq(1)
		if !ok || len(f) < 1+n+int(l) {
			return false
		}
		s.fifo = f[1+n+int(l):]
		return true
	}
	need := 2
	if st&0xf0 == 0xc0 || st&0xf0 == 0xd0 {
		need = 1
	}
	if len(f) < i+need {
		return false
	}
	var a, b byte
	a = f[i]
	if need == 2 {
		b = f[i+1]
	}
	s.status = st
	s.message(st, a, b)
	s.fifo = f[i+need:]
	return true
}

func (s *Midi) message(st, a, b byte) {
	c := st & 0xf
	ch := &s.ch[c]
	switch st & 0xf0 {
	case 0x90:
		if b != 0 {
			s.noteOn(c, a, b)
			return
		}
		fallthrough
	case 0x80:
		for i := range s.voices {
			v := &s.voices[i]
			if v.on && v.held && v.ch == c && v.note == a {
				v.held = false
			}
		}
	case 0xb0:
		switch a {
		case 7:
			ch.vol = float64(b) / 127
		case 11:
			ch.expr = float64(b) / 127
		case 64:
			ch.sustain = b >= 64
		case 120, 123:
			for i := range s.voices {
				if s.voices[i].ch == c {
					s.voices[i].held = false
				}
			}
		case 121:
			ch.bend, ch.expr, ch.sustain = 0, 1, false
		}
	case 0xc0:
		ch.prog = a
	case 0xe0:
		ch.bend = (float64(int(b)<<7|int(a)) - 8192) / 8192 * 2
	}
}

func (s *Midi) noteOn(c, note, vel byte) {
	best, oldest := -1, -1.0
	for i := range s.voices {
		v := &s.voices[i]
		if !v.on {
			best = i
			break
		}
		age := v.age
		if !v.held {
			age += 100
		}
		if age > oldest {
			best, oldest = i, age
		}
	}
	v := &s.voices[best]
	*v = voice{on: true, held: true, ch: c, note: note, vel: math.Pow(float64(vel)/127, 1.6), noise: 0x12345 + uint32(note)}
	v.freq = 440 * math.Pow(2, (float64(note)-69)/12)
	s.sv[best] = sVoice{}
	if s.bank != nil {
		if r := s.bank.region(s.ch[c].prog, c == 9, note); r != nil {
			s.sv[best].start(r)
			v.drum = c == 9
			return
		}
	}
	if c == 9 {
		v.drum = true
		return
	}
	v.wave = progWave(s.ch[c].prog)
	if v.wave == wPluck {
		// Karplus-Strong string: a burst of noise in a delay line as long
		// as one period
		n := int(OutRate/v.freq + 0.5)
		if n < 2 {
			n = 2
		}
		v.ks = make([]float64, n)
		for i := range v.ks {
			v.noise ^= v.noise << 13
			v.noise ^= v.noise >> 17
			v.noise ^= v.noise << 5
			v.ks[i] = float64(int32(v.noise)) / (1 << 31)
		}
	}
}

// The stand-in synthesizer's voices, by General MIDI family.
const (
	wPiano = iota
	wMallet
	wOrgan
	wPluck
	wBass
	wStrings
	wBrass
	wReed
	wFlute
	wPad
	wLead
)

func progWave(p byte) int {
	switch {
	case p < 8:
		return wPiano
	case p < 16:
		return wMallet
	case p < 24:
		return wOrgan
	case p < 32:
		return wPluck
	case p < 40:
		return wBass
	case p < 46, p >= 48 && p < 52:
		return wStrings
	case p == 46: // harp
		return wPluck
	case p < 56:
		return wPad // choirs, voices
	case p < 64:
		return wBrass
	case p < 72:
		return wReed
	case p < 80:
		return wFlute
	case p < 88:
		return wLead
	case p < 104:
		return wPad
	case p < 112:
		return wPluck // ethnic: sitar, banjo, koto...
	case p < 120:
		return wMallet // percussive
	}
	return wPad
}

// sample renders one output sample of all voices.
func (s *Midi) sample() float64 {
	const dt = 1.0 / OutRate
	sum := 0.0
	for i := range s.voices {
		v := &s.voices[i]
		if !v.on {
			continue
		}
		ch := &s.ch[v.ch]
		v.age += dt
		var x float64
		if sv := &s.sv[i]; sv.reg != nil {
			var ok bool
			x, ok = sv.out(float64(v.note)+ch.bend, v.held || ch.sustain || v.drum, s.bank)
			if !ok {
				v.on, sv.reg = false, nil
			}
		} else if v.drum {
			x = v.drumSample(dt)
		} else {
			f := v.freq
			if ch.bend != 0 {
				f *= math.Pow(2, ch.bend/12)
			}
			vib := 0.0
			if v.age > 0.25 && (v.wave == wStrings || v.wave == wReed || v.wave == wFlute || v.wave == wLead) {
				vib = 0.004 * math.Sin(2*math.Pi*5.5*v.age) // gentle vibrato after a moment
			}
			v.phase += f * (1 + vib) * dt
			v.phase -= math.Floor(v.phase)
			ph := v.phase
			s1 := math.Sin(2 * math.Pi * ph)
			attack, decay, release := 0.004, 0.0, 10.0
			switch v.wave {
			case wPiano:
				b := math.Exp(-v.age * 3)
				x = 0.55*s1 + 0.3*b*math.Sin(4*math.Pi*ph) + 0.15*b*math.Sin(6*math.Pi*ph)
				decay = 0.9
			case wMallet:
				x = math.Sin(2*math.Pi*ph + 1.2*math.Exp(-v.age*8)*math.Sin(2*math.Pi*ph*4))
				decay, release = 2.5, 8
			case wOrgan:
				x = 0.45*s1 + 0.3*math.Sin(4*math.Pi*ph) + 0.15*math.Sin(6*math.Pi*ph) + 0.1*math.Sin(8*math.Pi*ph)
				release = 25
			case wPluck:
				n := len(v.ks)
				if n == 0 {
					break
				}
				i := v.ksPos % n
				j := (i + 1) % n
				x = v.ks[i]
				v.ks[i] = 0.4985 * (v.ks[i] + v.ks[j])
				v.ksPos++
				x *= 0.9
				release = 14
			case wBass:
				x = 0.75*s1 + 0.25*math.Sin(4*math.Pi*ph)*math.Exp(-v.age*4)
				decay = 0.4
			case wStrings, wPad:
				// two slightly detuned saws, softened
				v.phase2 += f * 1.004 * (1 + vib) * dt
				v.phase2 -= math.Floor(v.phase2)
				saw := (2*ph - 1) + (2*v.phase2 - 1)
				k := 0.12
				if v.wave == wPad {
					k = 0.06
				}
				v.lp += (saw*0.5 - v.lp) * k
				x = v.lp * 1.4
				attack, release = 0.07, 5
				if v.wave == wPad {
					attack, release = 0.15, 3
				}
			case wBrass:
				saw := 2*ph - 1
				k := 0.05 + 0.25*(1-math.Exp(-v.age*20)) // filter opens as the note starts
				v.lp += (saw - v.lp) * k
				x = v.lp
				attack = 0.03
			case wReed:
				sq := 1.0
				if ph >= 0.5 {
					sq = -1
				}
				v.lp += (sq - v.lp) * 0.18
				x = v.lp * 0.65
				attack = 0.02
			case wFlute:
				v.noise ^= v.noise << 13
				v.noise ^= v.noise >> 17
				v.noise ^= v.noise << 5
				breath := float64(int32(v.noise)) / (1 << 31)
				x = 0.85*s1 + 0.08*math.Sin(4*math.Pi*ph) + 0.06*breath
				attack = 0.05
			case wLead:
				sq := 1.0
				if ph >= 0.5 {
					sq = -1
				}
				x = 0.5*sq*0.6 + 0.5*(2*ph-1)*0.6
			}
			switch {
			case v.held || ch.sustain:
				if v.age < attack {
					v.env = v.age / attack
				} else if decay > 0 {
					v.env *= 1 - dt*decay
				} else {
					v.env = math.Min(1, v.env+dt/attack)
				}
			default:
				v.env *= 1 - dt*release
			}
			x *= v.env
			if v.env < 0.0005 && v.age > attack*2 {
				v.on = false
			}
		}
		sum += x * v.vel * ch.vol * ch.expr
	}
	return s.reverb(sum * 0.18)
}

// SetWaveROM gives the synthesizer its wave ROM (nil: the stand-in voices).
func (s *Midi) SetWaveROM(b *WaveBank) {
	s.bank = b
	s.sv = [24]sVoice{}
}

func tri(ph float64) float64 { return 1 - 4*math.Abs(ph-0.5) }

func (v *voice) drumSample(dt float64) float64 {
	v.noise ^= v.noise << 13
	v.noise ^= v.noise >> 17
	v.noise ^= v.noise << 5
	n := float64(int32(v.noise)) / (1 << 31)
	var x, decay float64
	switch {
	case v.note == 35 || v.note == 36: // bass drum
		f := 60 + 90*math.Exp(-v.age*30)
		v.phase += f * dt
		x, decay = math.Sin(2*math.Pi*v.phase), 9
	case v.note == 38 || v.note == 40 || v.note == 37 || v.note == 39: // snare, clap
		v.phase += 190 * dt
		x, decay = 0.6*n+0.4*math.Sin(2*math.Pi*v.phase), 14
	case v.note == 42 || v.note == 44 || v.note == 46: // hi-hats
		v.lp += (n - v.lp) * 0.5
		x, decay = (n-v.lp)*0.7, 30
		if v.note == 46 {
			decay = 8
		}
	case v.note == 49 || v.note == 57 || v.note == 51 || v.note == 59: // cymbals
		v.lp += (n - v.lp) * 0.6
		x, decay = (n-v.lp)*0.6, 3
	default: // toms and the rest: a pitched thump
		f := 80 + float64(v.note-41)*12
		v.phase += f * dt
		x, decay = 0.8*math.Sin(2*math.Pi*v.phase)+0.2*n, 10
	}
	e := math.Exp(-v.age * decay)
	if e < 0.001 {
		v.on = false
	}
	return x * e
}

// reverb adds a little room: four comb filters and two all-pass filters
// (Schroeder), mixed in quietly.
func (s *Midi) reverb(x float64) float64 {
	if s.combs == nil {
		for _, n := range []int{1557, 1617, 1491, 1422} { // lengths at 48 kHz
			s.combs = append(s.combs, make([]float64, n*OutRate/48000))
		}
		for _, n := range []int{225, 556} {
			s.aps = append(s.aps, make([]float64, n*OutRate/48000))
		}
		s.combPos = make([]int, 6)
	}
	wet := 0.0
	for i, c := range s.combs {
		p := s.combPos[i] % len(c)
		y := c[p]
		c[p] = x + y*0.78
		s.combPos[i] = p + 1
		wet += y
	}
	wet *= 0.25
	for i, a := range s.aps {
		p := s.combPos[4+i] % len(a)
		y := a[p]
		a[p] = wet + y*0.5
		wet = y - wet*0.5
		s.combPos[4+i] = p + 1
	}
	return x + wet*0.22
}
