package arcade

// pia6821 is Motorola's 6821 (6820): two eight-bit ports, A and B, each
// with two control lines and an interrupt line of its own.
type pia6821 struct {
	Port [2]pia6821Port
}

type pia6821Port struct {
	Out  byte
	Dir  byte // 1 for an output
	Ctl  byte // bits 0-5 of the control register
	Flag byte // bits 6 and 7: a line has had its edge
	C1   bool
	C2   bool // as driven, by whichever side drives it

	in    func() byte // what is on the inputs
	out   func(v byte)
	outC2 func(on bool)
}

func (p *pia6821) reset() {
	for i := range p.Port {
		s := &p.Port[i]
		s.Out, s.Dir, s.Ctl, s.Flag = 0, 0, 0, 0
	}
}

// read is a register: 0 and 2 are the ports, 1 and 3 their controls.
func (p *pia6821) read(a uint16) byte {
	s := &p.Port[a>>1&1]
	switch {
	case a&1 != 0:
		return s.Ctl | s.Flag
	case s.Ctl&4 == 0:
		return s.Dir
	}
	s.Flag = 0
	v := byte(0)
	if s.in != nil {
		v = s.in()
	}
	v = v&^s.Dir | s.Out&s.Dir
	if a&2 == 0 {
		s.strobe()
	}
	return v
}

func (p *pia6821) write(a uint16, v byte) {
	s := &p.Port[a>>1&1]
	switch {
	case a&1 != 0:
		s.Ctl = v & 0x3F
		if v&0x30 == 0x30 {
			s.setC2(v&8 != 0)
		}
	case s.Ctl&4 == 0:
		s.Dir = v
		s.send()
	default:
		s.Out = v
		s.send()
		if a&2 != 0 {
			s.strobe()
		}
	}
}

func (s *pia6821Port) send() {
	if s.out != nil {
		s.out(s.Out & s.Dir)
	}
}

func (s *pia6821Port) setC2(on bool) {
	if s.C2 != on {
		s.C2 = on
		if s.outC2 != nil {
			s.outC2(on)
		}
	}
}

// strobe is C2 answering a read of A or a write of B: it drops until the
// next edge of C1, or for a clock.
func (s *pia6821Port) strobe() {
	if s.Ctl&0x30 == 0x20 {
		s.setC2(false)
		if s.Ctl&8 != 0 {
			s.setC2(true)
		}
	}
}

// setC1 drives the port's input line.
func (s *pia6821Port) setC1(on bool) {
	if on == s.C1 {
		return
	}
	s.C1 = on
	if on == (s.Ctl&2 != 0) {
		s.Flag |= 0x80
		if s.Ctl&0x38 == 0x20 {
			s.setC2(true)
		}
	}
}

// irq is the port's interrupt line.
func (s *pia6821Port) irq() bool {
	return s.Flag&0x80 != 0 && s.Ctl&1 != 0 || s.Flag&0x40 != 0 && s.Ctl&0x28 == 8
}
