package leapster

// Two 32-bit compare timers count up at 16 MHz, even while stopped:
//
//	+0 count (writable)
//	+4 control: bit 0 interrupts on a match (bit 1 is set by the sound
//	   code; its use is not known). Writing the control acknowledges.
//	+8 compare
//
// On a match the count goes back to 0. The one at 0x0180D800 raises line
// 30 (a cartridge's frame timer, compare 0xFA00); the one at 0x0180D400
// raises line 26: the cartridge kernel's software-timer service sets its
// compare to the next deadline and adds each compare to its clock.
type cmpTimer struct {
	base  uint32
	irq   int
	zero  uint64 // tick at which the count was 0
	next  uint64 // tick of the next match (0: none)
	ctrl  uint32
	limit uint32
}

func (t *cmpTimer) count(now uint64) uint32 { return uint32(now - t.zero) }

// plan works out when the count next equals the compare.
func (t *cmpTimer) plan(now uint64) {
	t.next = 0
	if t.ctrl&1 == 0 {
		return
	}
	d := uint64(t.limit - t.count(now))
	if d == 0 {
		d = 1 << 32 // just matched: next time round
	}
	t.next = now + d
}

func (m *Machine) timerFor(a uint32) *cmpTimer {
	for i := range m.timers {
		if t := &m.timers[i]; a&^0xF == t.base {
			return t
		}
	}
	return nil
}

func (m *Machine) timerRead(t *cmpTimer, a uint32) uint32 {
	switch a - t.base {
	case 0:
		m.clocks++
		return t.count(m.ticks())
	case 4:
		return t.ctrl
	case 8:
		return t.limit
	}
	return (*m.reg(a))
}

func (m *Machine) timerWrite(t *cmpTimer, a, v uint32) {
	now := m.ticks()
	switch a - t.base {
	case 0:
		t.zero = now - uint64(v)
	case 4:
		t.ctrl = v
		m.CPU.Raise(t.irq, false)
	case 8:
		t.limit = v
	}
	t.plan(now)
	m.nextTimer()
}

// nextTimer caches the earliest match in CPU cycles.
func (m *Machine) nextTimer() {
	m.timerAt = 0
	for _, t := range m.timers {
		if t.next != 0 && (m.timerAt == 0 || t.next*cpuPerTick < m.timerAt) {
			m.timerAt = t.next * cpuPerTick
		}
	}
}

func (m *Machine) updateTimers() {
	now := m.ticks()
	for i := range m.timers {
		t := &m.timers[i]
		if t.next == 0 || now < t.next {
			continue
		}
		m.CPU.Raise(t.irq, true)
		t.zero = t.next // back to 0 and go round again
		t.plan(now)
	}
	m.nextTimer()
}
