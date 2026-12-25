package gba

// Most games wait for the next picture by going round and round until some
// byte changes. When a round has changed nothing at all, neither will the
// next ones until something happens, and the clock can go on to just before
// that: it comes to the same, in much less time.

// round is how the processor stood when it last went back in its program.
type round struct {
	pc    uint32
	stirs uint32
	whole bool // the rest is known too
	cpu   CPU
	clock uint64
	next  uint64
	ready uint64
	at    uint32
	on    bool
	seq   bool
}

// waits is called when the program has gone back.
func (m *Machine) waits() {
	r := &m.round
	if r.pc != m.R[15] || r.stirs != m.stirs {
		r.pc, r.stirs, r.whole = m.R[15], m.stirs, false
		return
	}
	if r.whole && r.next == m.Next && m.Clock < m.Next && r.clock < m.Clock && r.cpu == m.CPU && r.on == m.PfOn && r.seq == m.Seq && r.at == m.PfAddr {
		d := m.Clock - r.clock
		n := (m.Next - 1 - m.Clock) / d * d
		switch m.PfReady - r.ready {
		case d: // it reads the cartridge
			m.Clock += n
			m.PfReady += n
		case 0:
			m.Clock += n
		}
	}
	r.whole, r.cpu, r.clock, r.next, r.ready, r.at, r.on, r.seq = true, m.CPU, m.Clock, m.Next, m.PfReady, m.PfAddr, m.PfOn, m.Seq
}
