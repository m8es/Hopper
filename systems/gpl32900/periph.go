package gpl32900

// ---- interrupt controllers: two ARM PL192 VICs (32 lines each) ----

type vic struct {
	raw, enable, sel, soft uint32
}

func (v *vic) read(off uint32) uint32 {
	r := v.raw | v.soft
	switch off {
	case 0x000:
		return r & v.enable &^ v.sel
	case 0x004:
		return r & v.enable & v.sel
	case 0x008:
		return r
	case 0x00c:
		return v.sel
	case 0x010:
		return v.enable
	case 0x018:
		return v.soft
	}
	return 0
}

func (v *vic) write(m *Machine, off, x uint32) {
	switch off {
	case 0x00c:
		v.sel = x
	case 0x010:
		v.enable |= x
	case 0x014:
		v.enable &^= x
	case 0x018:
		v.soft |= x
	case 0x01c:
		v.soft &^= x
	}
	m.updateIRQ()
}

func (m *Machine) updateIRQ() {
	var irq, fiq uint32
	for i := range m.vic {
		v := &m.vic[i]
		r := (v.raw | v.soft) & v.enable
		irq |= r &^ v.sel
		fiq |= r & v.sel
	}
	m.CPU.IRQLine, m.CPU.FIQLine = irq != 0, fiq != 0
	if irq != 0 || fiq != 0 {
		m.CPU.Halted = false
	}
}

// SetIRQ sets the level of interrupt line n (0-63).
func (m *Machine) SetIRQ(n int, level bool) {
	v := &m.vic[n>>5]
	if level {
		v.raw |= 1 << uint(n&31)
	} else {
		v.raw &^= 1 << uint(n&31)
	}
	m.updateIRQ()
}

// ---- timers ----

type timer struct {
	m       *Machine
	irq     int
	ctrl    uint32
	psr     uint32
	load    uint32
	count   uint32
	pending bool
	last    uint64 // NowNS the count was last brought up to date
	frac    uint64 // ns left over
}

func (t *timer) running() bool { return t.ctrl&1 != 0 }

func (t *timer) tickNS() uint64 {
	hz := t.m.PCLK() / uint64(t.psr+1)
	switch t.ctrl >> 14 & 3 {
	case 1:
		hz = 32768
	case 2:
		hz = 1687500
	}
	if hz == 0 {
		hz = 1
	}
	return 1000000000 / hz
}

func (t *timer) update() {
	now := t.m.NowNS
	if !t.running() {
		t.last = now
		return
	}
	el := now - t.last + t.frac
	t.last = now
	step := t.tickNS()
	ticks := el / step
	t.frac = el % step
	if ticks == 0 {
		return
	}
	up := t.ctrl&0x10 != 0
	for ticks > 0 {
		if up {
			room := uint64(0xffffffff - t.count)
			if t.load != 0 && t.count < t.load {
				room = uint64(t.load - t.count)
			}
			if ticks < room {
				t.count += uint32(ticks)
				return
			}
			ticks -= room + 1
			t.count = 0
		} else {
			if ticks <= uint64(t.count) {
				t.count -= uint32(ticks)
				if t.count != 0 {
					return
				}
				ticks = 0
			} else {
				ticks -= uint64(t.count) + 1
			}
			t.count = t.load
		}
		t.fire()
		if ticks > uint64(t.load)*4 && t.load != 0 {
			ticks %= uint64(t.load) + 1 // a long sleep: fire once
		}
	}
}

func (t *timer) fire() {
	if t.ctrl&2 != 0 {
		t.pending = true
		t.m.SetIRQ(t.irq, true)
	}
}

// nextEvent is when the timer next fires (0: not before something changes).
func (t *timer) nextEvent() uint64 {
	if !t.running() || t.ctrl&2 == 0 || t.ctrl&0x10 != 0 {
		return 0
	}
	return t.last + uint64(t.count)*t.tickNS() - t.frac + 1
}

func (t *timer) read(off uint32) uint32 {
	t.update()
	switch off {
	case 0x00:
		return t.ctrl
	case 0x04:
		return t.psr
	case 0x08:
		return t.count
	case 0x0c:
		if t.pending {
			return 1
		}
		return 0
	}
	return 0
}

func (t *timer) write(off, v uint32) {
	t.update()
	switch off {
	case 0x00:
		was := t.running()
		t.ctrl = v
		if !was && t.running() {
			t.count = t.load
			t.frac = 0
		}
	case 0x04:
		t.psr = v & 0xffff
	case 0x08:
		t.load = v
		t.count = v
	case 0x0c:
		t.pending = false
		t.m.SetIRQ(t.irq, false)
	}
}

// ---- UART (16550-like, registers 4 bytes apart; FSR at 0x20) ----

type uart struct {
	m             *Machine
	irq           int
	ier, lcr, mcr uint32
	dll, dlm      uint32
	rx            []byte
}

func (u *uart) read(off uint32) uint32 {
	switch off {
	case 0x00:
		if u.lcr&0x80 != 0 {
			return u.dll
		}
		if len(u.rx) == 0 {
			return 0
		}
		c := u.rx[0]
		u.rx = u.rx[1:]
		u.upd()
		return uint32(c)
	case 0x04:
		if u.lcr&0x80 != 0 {
			return u.dlm
		}
		return u.ier
	case 0x08: // IIR
		switch {
		case len(u.rx) != 0 && u.ier&1 != 0:
			return 0x4
		case u.ier&2 != 0:
			return 0x2
		}
		return 1
	case 0x0c:
		return u.lcr
	case 0x10:
		return u.mcr
	case 0x14: // LSR: transmitter always empty
		v := uint32(0x60)
		if len(u.rx) != 0 {
			v |= 1
		}
		return v
	case 0x18:
		return 0xb0
	case 0x20: // FSR: transmit FIFO empty, receive FIFO empty unless input waits
		v := uint32(1)
		if len(u.rx) == 0 {
			v |= 0x10
		}
		return v
	}
	return 0
}

func (u *uart) write(off, v uint32) {
	switch off {
	case 0x00:
		if u.lcr&0x80 != 0 {
			u.dll = v & 0xff
			return
		}
		if u == &u.m.uarts[0] {
			u.m.noteConsole(byte(v))
			if u.m.Console != nil {
				u.m.Console.Write([]byte{byte(v)})
			}
		}
	case 0x04:
		if u.lcr&0x80 != 0 {
			u.dlm = v & 0xff
			return
		}
		u.ier = v & 0xf
	case 0x0c:
		u.lcr = v & 0xff
	case 0x10:
		u.mcr = v & 0xff
	}
	u.upd()
}

func (u *uart) upd() {
	u.m.SetIRQ(u.irq, len(u.rx) != 0 && u.ier&1 != 0 || u.ier&2 != 0)
}

// ConsoleInput types b on the serial console.
func (m *Machine) ConsoleInput(b []byte) { m.conQ = append(m.conQ, b...) }

func (m *Machine) pumpConsole() {
	u := &m.uarts[0]
	if m.NowNS < m.conNext || len(u.rx) >= 16 {
		return
	}
	u.rx = append(u.rx, m.conQ[0])
	m.conQ = m.conQ[1:]
	m.conNext = m.NowNS + 100000
	u.upd()
}
