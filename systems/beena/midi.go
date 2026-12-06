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
// The chip's own synthesizer (with its 32 KB wave ROM, 9h0-0008.midipcm)
// is not understood yet: Hopper plays the notes with a small synthesizer of
// its own.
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
}

const midiFifoMax = 256

func (s *Midi) reset() {
	*s = Midi{div: 480, tempo: 500000}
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
	*v = voice{on: true, held: true, ch: c, note: note, vel: float64(vel) / 127, noise: 0x12345 + uint32(note)}
	v.freq = 440 * math.Pow(2, (float64(note)-69)/12)
	if c == 9 {
		v.drum = true
		return
	}
	p := s.ch[c].prog
	switch {
	case p < 8: // pianos
		v.wave = 0
	case p < 16: // chromatic percussion
		v.wave = 1
	case p < 24: // organs
		v.wave = 2
	case p < 32: // guitars
		v.wave = 0
	case p < 40: // basses
		v.wave = 3
	case p < 56: // strings, ensembles
		v.wave = 4
	case p < 80: // brass, reeds, pipes
		v.wave = 5
	default:
		v.wave = 2
	}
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
		if v.drum {
			x = v.drumSample(dt)
		} else {
			f := v.freq * math.Pow(2, ch.bend/12)
			v.phase += f * dt
			v.phase -= math.Floor(v.phase)
			ph := v.phase
			switch v.wave {
			case 0: // plucked: bright, decaying
				x = 0.6*math.Sin(2*math.Pi*ph) + 0.3*math.Sin(4*math.Pi*ph)*math.Exp(-v.age*6)
			case 1: // bell
				x = math.Sin(2*math.Pi*ph + 1.5*math.Sin(2*math.Pi*ph*3.5)*math.Exp(-v.age*3))
			case 2: // organ
				x = 0.5*math.Sin(2*math.Pi*ph) + 0.3*math.Sin(4*math.Pi*ph) + 0.2*math.Sin(6*math.Pi*ph)
			case 3: // bass
				x = 0.8*math.Sin(2*math.Pi*ph) + 0.2*tri(ph)
			case 4: // strings: soft saw
				saw := 2*ph - 1
				v.lp += (saw - v.lp) * 0.2
				x = v.lp
			case 5: // wind: square-ish
				sq := 1.0
				if ph >= 0.5 {
					sq = -1
				}
				v.lp += (sq - v.lp) * 0.15
				x = v.lp * 0.7
			}
			// envelope
			attack := 0.005
			if v.wave == 4 || v.wave == 5 {
				attack = 0.04
			}
			switch {
			case v.held || ch.sustain:
				if v.env < 1 && v.age < attack*2 {
					v.env += dt / attack
					if v.env > 1 {
						v.env = 1
					}
				} else if v.wave == 0 || v.wave == 1 {
					v.env *= 1 - dt*1.2 // decaying instruments
				}
			default:
				v.env *= 1 - dt*12
			}
			x *= v.env
			if v.env < 0.0005 && v.age > attack*2 {
				v.on = false
			}
		}
		sum += x * v.vel * ch.vol * ch.expr
	}
	return sum * 0.18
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
