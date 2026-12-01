package lf1000

import (
	"encoding/binary"
	"fmt"
)

// ---- interrupt controller (64 lines, level-triggered) ----
type intc struct {
	ever  [2]uint32
	mask  [2]uint32 // 1 = masked
	lines [2]uint32
	mode  [2]uint32
}

func (i *intc) read(off uint32) uint32 {
	switch off {
	case 0x08:
		return i.mode[0]
	case 0x0c:
		return i.mode[1]
	case 0x10:
		return i.mask[0]
	case 0x14:
		return i.mask[1]
	case 0x20:
		return i.lines[0] &^ i.mask[0]
	case 0x24:
		return i.lines[1] &^ i.mask[1]
	}
	return 0
}

func (i *intc) write(m *Machine, off, v uint32) {
	switch off {
	case 0x08:
		i.mode[0] = v
	case 0x0c:
		i.mode[1] = v
	case 0x10:
		i.logEnable(m, 0, v)
		i.mask[0] = v
	case 0x14:
		i.logEnable(m, 1, v)
		i.mask[1] = v
	}
	m.updateIRQ()
}

func (i *intc) logEnable(m *Machine, w int, v uint32) {
	if m.Debug == nil {
		return
	}
	nw := ^v &^ i.ever[w]
	for b := 0; b < 32; b++ {
		if nw>>uint(b)&1 != 0 {
			fmt.Fprintf(m.Debug, "[intc] irq %d first enabled, lr=%08x\n", w*32+b, m.CPU.R[14])
		}
	}
	i.ever[w] |= ^v
}

func (m *Machine) updateIRQ() {
	m.CPU.IRQLine = (m.intc.lines[0]&^m.intc.mask[0])|(m.intc.lines[1]&^m.intc.mask[1]) != 0
}

// SetIRQ sets the level of a SoC interrupt line.
func (m *Machine) SetIRQ(n int, level bool) {
	if level {
		m.intc.lines[n>>5] |= 1 << uint(n&31)
	} else {
		m.intc.lines[n>>5] &^= 1 << uint(n&31)
	}
	m.updateIRQ()
}

// ---- timers ----
type timer struct {
	m              *Machine
	irq            int
	count, match   uint32
	ctrl           uint32 // bit 5 pending, 4 interrupt enable, 3 run, 1:0 clock select
	clkenb, clkgen uint32
	lastNS         uint64
	fracNum        uint64
}

func (t *timer) hz() uint64 {
	src := (t.clkgen >> 1) & 7
	div := uint64((t.clkgen>>4)&0xff) + 1
	var base uint64
	if src < 2 {
		base = t.m.pllHz(int(src))
	} else {
		base = t.m.pllHz(1)
	}
	hz := base / div
	switch t.ctrl & 3 {
	case 0:
		hz /= 2
	case 1:
		hz /= 4
	case 2:
		hz /= 8
	}
	return hz
}

func (t *timer) running() bool { return t.ctrl&8 != 0 && t.clkenb&4 != 0 }

func (t *timer) update() {
	now := t.m.NowNS
	if !t.running() {
		t.lastNS = now
		return
	}
	hz := t.hz()
	if hz == 0 {
		t.lastNS = now
		return
	}
	el := now - t.lastNS
	t.lastNS = now
	t.fracNum += el * hz
	ticks := t.fracNum / 1000000000
	t.fracNum %= 1000000000
	if ticks == 0 {
		return
	}
	dist := uint64(t.match - t.count)
	if t.match < t.count {
		dist = uint64(t.match) + (1 << 32) - uint64(t.count)
	}
	if dist == 0 {
		dist = uint64(t.match) + 1
	}
	if ticks >= dist {
		rem := ticks - dist
		period := uint64(t.match) + 1
		t.count = uint32(rem % period)
		t.ctrl |= 0x20
		t.updIRQ()
	} else {
		t.count += uint32(ticks)
	}
}

func (t *timer) updIRQ() { t.m.SetIRQ(t.irq, t.ctrl&0x30 == 0x30) }

func (t *timer) nextEvent() uint64 {
	if !t.running() || t.ctrl&0x10 == 0 {
		return 0
	}
	hz := t.hz()
	if hz == 0 {
		return 0
	}
	dist := uint64(t.match - t.count)
	if t.match <= t.count {
		dist = uint64(t.match) + 1 + (1<<32 - uint64(t.count))
		if t.match == t.count {
			dist = uint64(t.match) + 1
		}
	}
	return t.lastNS + (dist*1000000000-t.fracNum+hz-1)/hz
}

func (t *timer) read(off uint32) uint32 {
	switch off {
	case 0:
		t.update()
		return t.count
	case 4:
		return t.match
	case 8:
		return t.ctrl
	case 0x40:
		return t.clkenb
	case 0x44:
		return t.clkgen
	}
	return 0
}

func (t *timer) write(off, v uint32) {
	t.update()
	switch off {
	case 0:
		t.count = v
	case 4:
		t.match = v
	case 8:
		pend := t.ctrl & 0x20
		if v&0x20 != 0 {
			pend = 0
		}
		t.ctrl = v&^0x60 | pend
		t.updIRQ()
	case 0x40:
		t.clkenb = v
	case 0x44:
		t.clkgen = v
	}
}

// ---- UART (the MagicEyes design; Linux drives it as a 16550 through
// drivers/serial/8250-lf1000.c, which maps the registers) ----
type uart struct {
	m      *Machine
	regs   [0x80]byte
	intcon uint16
	rx     []byte
	IRQ    int
}

func (u *uart) read(off uint32) uint32 {
	switch off &^ 1 {
	case 0x08: // TRSTATUS
		v := uint32(6)
		if len(u.rx) > 0 {
			v |= 1
		}
		return v
	case 0x0c: // FSTATUS
		return uint32(min(len(u.rx), 15))
	case 0x12:
		if len(u.rx) > 0 {
			b := u.rx[0]
			u.rx = u.rx[1:]
			u.upd()
			return uint32(b)
		}
		return 0
	case 0x18:
		return uint32(u.intcon)
	}
	return uint32(binary.LittleEndian.Uint16(u.regs[off&^1:]))
}

func (u *uart) write(off, v uint32) {
	switch off &^ 1 {
	case 0x10:
		if u.m.Console != nil {
			u.m.Console.Write([]byte{byte(v)})
		}
		u.intcon |= 1
		u.upd()
		return
	case 0x18:
		pend := u.intcon & 0xf &^ uint16(v&0xf)
		u.intcon = uint16(v)&0xf0 | pend
		u.upd()
		return
	}
	binary.LittleEndian.PutUint16(u.regs[off&^1:], uint16(v))
}

func (u *uart) upd() {
	if len(u.rx) > 0 {
		u.intcon |= 2
	}
	if u.intcon&0x10 != 0 {
		u.intcon |= 1
	}
	if u.IRQ != 0 {
		u.m.SetIRQ(u.IRQ, (u.intcon>>4)&u.intcon&0xf != 0)
	}
}

// ConsoleInput feeds bytes to the serial console (UART0).
func (m *Machine) ConsoleInput(b []byte) { m.conQ = append(m.conQ, b...) }

func (m *Machine) pumpConsole() {
	u := &m.uarts[0]
	if len(m.conQ) == 0 || len(u.rx) != 0 || m.NowNS < m.conNext {
		return
	}
	u.rx = append(u.rx, m.conQ[0])
	m.conQ = m.conQ[1:]
	m.conNext = m.NowNS + 200000
	u.upd()
}
