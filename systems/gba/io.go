package gba

// Registers, by their offset from 04000000.
const (
	rDISPCNT  = 0x000
	rDISPSTAT = 0x004
	rVCOUNT   = 0x006
	rBG0CNT   = 0x008
	rBG0HOFS  = 0x010
	rBG2PA    = 0x020
	rBG2X     = 0x028
	rWIN0H    = 0x040
	rWIN0V    = 0x044
	rWININ    = 0x048
	rWINOUT   = 0x04A
	rMOSAIC   = 0x04C
	rBLDCNT   = 0x050
	rBLDALPHA = 0x052
	rBLDY     = 0x054
	rSOUND    = 0x060
	rFIFOA    = 0x0A0
	rDMA      = 0x0B0
	rTIMER    = 0x100
	rSIOMULTI = 0x120
	rSIOCNT   = 0x128
	rSIOSEND  = 0x12A
	rKEYINPUT = 0x130
	rKEYCNT   = 0x132
	rRCNT     = 0x134
	rJOYCNT   = 0x140
	rJOYSTAT  = 0x158
	rIE       = 0x200
	rIF       = 0x202
	rWAITCNT  = 0x204
	rIME      = 0x208
	rPOSTFLG  = 0x300
)

func (m *Machine) reg(r int) uint16 { return m.IO[r>>1] }

func (m *Machine) readIO(a uint32) uint16 {
	if m.Clock >= m.Next {
		m.events()
	}
	r := a & 0xFFFFFE
	switch {
	case r >= rSOUND && r < rFIFOA:
		if v, ok := m.apuRead(r); ok {
			return v
		}
		return uint16(m.nobody(a) >> (a & 2 * 8))
	case r >= rTIMER && r < 0x110:
		n := int(r-rTIMER) >> 2
		if r&2 == 0 {
			return m.timerNow(n)
		}
		return m.Timer[n].Ctl
	case r >= rDMA && r < 0xE0:
		switch k := (r - rDMA) % 12; k {
		case 8:
			return 0
		case 10:
			return m.DMA[(r-rDMA)/12].Ctl
		}
		return uint16(m.nobody(a) >> (a & 2 * 8))
	}
	switch r {
	case rDISPCNT, 0x002, rBLDCNT, rBLDALPHA, rWAITCNT,
		rSIOMULTI, rSIOMULTI + 2, rSIOMULTI + 4, rSIOMULTI + 6, rSIOSEND, rRCNT,
		0x150, 0x152, 0x154, 0x156, rKEYCNT, rJOYCNT:
		return m.reg(int(r))
	case rBG0CNT, rBG0CNT + 2:
		return m.reg(int(r)) & 0xDFFF
	case rBG0CNT + 4, rBG0CNT + 6:
		return m.reg(int(r))
	case rWININ, rWINOUT:
		return m.reg(int(r)) & 0x3F3F
	case rDISPSTAT:
		return m.dispstat()
	case rVCOUNT:
		return m.PPU.Line
	case rSIOCNT:
		return m.sioRead()
	case rKEYINPUT:
		return ^m.Keys & 0x3FF
	case rJOYSTAT:
		return m.reg(rJOYSTAT) & 0x30
	case rIE:
		return m.IE
	case rIF:
		return m.IF
	case rIME:
		return uint16(b2u(m.IME))
	case rPOSTFLG:
		return uint16(m.PostFlg)
	case 0x136, 0x142, 0x15A, 0x206, 0x20A, 0x302:
		return 0
	}
	return uint16(m.nobody(a) >> (a & 2 * 8))
}

func (m *Machine) writeIO8(a uint32, v byte) {
	r := a & 0xFFFFFF
	switch {
	case r >= rSOUND && r < rFIFOA:
		m.catchUp()
		m.apuWrite8(r, v)
		return
	case r == rPOSTFLG:
		m.PostFlg |= v & 1
		return
	case r == rPOSTFLG+1:
		m.Halted = true
		m.Stopped = v&0x80 != 0
		return
	case r >= 0x220:
		return
	}
	shift := r & 1 * 8
	if r&^1 == rIF {
		m.writeIO(a&^1, uint16(v)<<shift)
		return
	}
	was := m.IO[r>>1]
	switch r &^ 1 {
	case rIE:
		was = m.IE
	case rIME:
		was = uint16(b2u(m.IME))
	case rSIOCNT:
		was = m.sioRead()
	}
	m.writeIO(a&^1, was&^(0xFF<<shift)|uint16(v)<<shift)
}

func (m *Machine) catchUp() {
	if m.Clock >= m.Next {
		m.events()
	}
}

func (m *Machine) writeIO(a uint32, v uint16) {
	m.catchUp()
	r := int(a & 0xFFFFFE)
	switch {
	case r >= rSOUND && r < rFIFOA:
		m.apuWrite8(uint32(r), byte(v))
		m.apuWrite8(uint32(r+1), byte(v>>8))
		return
	case r >= rFIFOA && r < rFIFOA+8:
		m.IO[r>>1] = v
		if r&2 != 0 {
			m.fifoPut(r>>2&1, uint32(m.IO[r>>1-1])|uint32(v)<<16)
		}
		return
	case r == rPOSTFLG:
		m.writeIO8(a, byte(v))
		m.writeIO8(a+1, byte(v>>8))
		return
	case r >= 0x220:
		return
	}
	was := m.IO[r>>1]
	switch r {
	case rVCOUNT, rKEYINPUT:
		return
	case rDISPCNT:
		v = v&0xFFF7 | was&8
	}
	m.IO[r>>1] = v
	switch {
	case r >= rBG2X && r < rWIN0H && r&15 >= 8:
		m.refWrite(r)
	case r >= rDMA && r < 0xE0:
		if (r-rDMA)%12 == 10 {
			m.dmaControl((r-rDMA)/12, v)
		}
	case r >= rTIMER && r < 0x110:
		m.timerWrite((r-rTIMER)>>2, r&2 != 0, v)
	}
	switch r {
	case rDISPSTAT:
		m.vcountCheck(was>>8 != v>>8 || was&0x20 == 0)
	case rSIOCNT:
		m.sioWrite(v)
	case rRCNT:
		m.IO[r>>1] = v&0xC1F0 | v&0xF
	case rKEYCNT:
		m.KeyCnt = v
		m.keyCheck()
	case rIE:
		m.IE = v & 0x3FFF
		m.irqCheck()
	case rIF:
		m.IF &^= v
		m.irqCheck()
	case rIME:
		m.IME = v&1 != 0
		m.irqCheck()
	case rWAITCNT:
		m.IO[r>>1] = v & 0x5FFF
		if v&0x4000 == 0 {
			m.PfOn = false
		}
		m.WaitCnt = v & 0x5FFF
		m.setWaits()
	}
}

// --- the timers ---

// Timer is one of the four counters.
type Timer struct {
	Reload uint16
	Ctl    uint16
	Cnt    uint16 // what it was at
	Start  uint64 // this clock
	Next   uint64 // when it runs over, if anything comes of that
}

func (t *Timer) shift() uint { return [4]uint{0, 6, 8, 10}[t.Ctl&3] }

func (m *Machine) timerNow(n int) uint16 {
	m.stirs++
	t := &m.Timer[n]
	if t.Ctl&0x80 == 0 || n > 0 && t.Ctl&4 != 0 || m.Clock < t.Start {
		return t.Cnt
	}
	s := t.shift()
	ticks := m.Clock>>s - t.Start>>s
	if room := 0x10000 - uint64(t.Cnt); ticks < room {
		return t.Cnt + uint16(ticks)
	} else {
		ticks -= room
	}
	return t.Reload + uint16(ticks%(0x10000-uint64(t.Reload)))
}

// timerPlan works out when a timer runs over.
func (m *Machine) timerPlan(n int) {
	t := &m.Timer[n]
	t.Next = never
	if t.Ctl&0x80 == 0 || n > 0 && t.Ctl&4 != 0 {
		return
	}
	s := t.shift()
	if (0x10000-uint64(t.Reload))<<s < 256 && t.Ctl&0x40 == 0 && !(n < 3 && m.Timer[n+1].Ctl&0x84 == 0x84) && !(n < 2 && m.fifoUses(n)) {
		return // so fast, and for nobody: it is worked out when it is read
	}
	t.Next = (t.Start>>s + 0x10000 - uint64(t.Cnt)) << s
}

func (m *Machine) timerWrite(n int, ctl bool, v uint16) {
	t := &m.Timer[n]
	if !ctl {
		t.Reload = v
		return
	}
	now := m.timerNow(n)
	was := t.Ctl
	t.Ctl = v & 0xC7
	if n == 0 {
		t.Ctl &^= 4
	}
	t.Cnt, t.Start = now, m.Clock
	if was&0x80 == 0 && v&0x80 != 0 {
		t.Cnt = t.Reload
		if t.Ctl&3 == 0 {
			t.Start = m.Clock + 1
		}
	}
	m.timerPlan(n)
	if n > 0 {
		m.timerSettle(n - 1)
	}
	m.plan()
}

// timerSettle is for when what depends on a timer has changed.
func (m *Machine) timerSettle(n int) {
	t := &m.Timer[n]
	if t.Ctl&0x80 != 0 && t.Next == never && !(n > 0 && t.Ctl&4 != 0) {
		t.Cnt, t.Start = m.timerNow(n), max(m.Clock, t.Start)
		m.timerPlan(n)
		m.plan()
	}
}

// timerEnd is a timer running over.
func (m *Machine) timerEnd(n int, at uint64) {
	t := &m.Timer[n]
	t.Cnt, t.Start = t.Reload, at
	if n == 0 || t.Ctl&4 == 0 {
		m.timerPlan(n)
	}
	if t.Ctl&0x40 != 0 {
		m.raise(irqTimer0<<n, at)
	}
	if n < 2 {
		m.fifoTimer(n, at)
	}
	if n < 3 {
		if u := &m.Timer[n+1]; u.Ctl&0x84 == 0x84 {
			if u.Cnt++; u.Cnt == 0 {
				m.timerEnd(n+1, at)
			}
		}
	}
}

// --- DMA ---

// DMAChannel is one of the four copiers.
type DMAChannel struct {
	Ctl      uint16
	Src, Dst uint32
	Left     uint32
	Wait     bool   // due to begin at At
	At       uint64 //
	First    bool
	FIFO     bool
}

func (m *Machine) dmaCount(n int) uint32 {
	c := uint32(m.IO[(rDMA+n*12+8)>>1])
	most := uint32(0x4000)
	if n == 3 {
		most = 0x10000
	}
	if c &= most - 1; c == 0 {
		c = most
	}
	return c
}

func (m *Machine) dmaAddr(n, at int) uint32 {
	i := (rDMA + n*12 + at) >> 1
	v := uint32(m.IO[i]) | uint32(m.IO[i+1])<<16
	if n == 0 && at == 0 || n != 3 && at == 4 {
		return v & 0x07FFFFFF
	}
	return v & 0x0FFFFFFF
}

func (m *Machine) dmaControl(n int, v uint16) {
	d := &m.DMA[n]
	was := d.Ctl
	if n == 3 {
		d.Ctl = v & 0xFFE0
	} else {
		d.Ctl = v & 0xF7E0
	}
	if v&0x8000 == 0 {
		d.Wait = false
		m.DMARun &^= 1 << n
		return
	}
	if was&0x8000 != 0 {
		return
	}
	d.Src, d.Dst, d.Left = m.dmaAddr(n, 0), m.dmaAddr(n, 4), m.dmaCount(n)
	if d.Ctl&0x3000 == 0 {
		m.dmaBegin(n, m.Clock)
	}
}

// dmaBegin has a channel start shortly.
func (m *Machine) dmaBegin(n int, at uint64) {
	d := &m.DMA[n]
	d.Wait, d.At = true, at+2
	m.DMAAt = min(m.DMAAt, d.At)
	m.Next = min(m.Next, m.DMAAt)
}

// dmaOn is an occasion some channels wait for: 1 the vertical blank, 2 the
// horizontal.
func (m *Machine) dmaOn(kind uint16, at uint64) {
	for n := range m.DMA {
		if c := m.DMA[n].Ctl; c&0x8000 != 0 && c>>12&3 == kind {
			m.dmaBegin(n, at)
		}
	}
}

func (m *Machine) dmaStart() {
	at := m.DMAAt
	m.DMAAt = never
	for n := range m.DMA {
		d := &m.DMA[n]
		if !d.Wait {
			continue
		}
		if d.At > at {
			m.DMAAt = min(m.DMAAt, d.At)
			continue
		}
		d.Wait = false
		d.First = true
		d.FIFO = d.Ctl&0x3000 == 0x3000 && (n == 1 || n == 2)
		if d.FIFO {
			d.Left = 4
		}
		m.DMARun |= 1 << n
	}
}

// runDMA copies; the processor waits.
func (m *Machine) runDMA() {
	m.InDMA = true
	for m.DMARun != 0 && !m.VBlanked {
		n := 0
		for m.DMARun>>n&1 == 0 {
			n++
		}
		m.dmaUnit(n)
		if m.Clock >= m.Next {
			m.events()
		}
	}
	m.InDMA = false
}

var dmaStep = [4]uint32{1, ^uint32(0), 0, 1}

func (m *Machine) dmaUnit(n int) {
	d := &m.DMA[n]
	size := uint32(2)
	wide := d.Ctl&0x400 != 0 || d.FIFO
	if wide {
		size = 4
	}
	if d.First {
		m.Clock += 2
		if n == 3 && !wide {
			m.eepromBegin(d.Left, d.Src, d.Dst)
		}
	}
	src, dst := d.Src&^(size-1), d.Dst&^(size-1)
	if wide {
		if src >= 0x02000000 {
			m.takes(src, &m.cost32, &m.cost32s, !d.First)
			m.BusValue = m.word(src)
		} else {
			m.Clock++
		}
		m.takes(dst, &m.cost32, &m.cost32s, !d.First)
		m.poke32(dst, m.BusValue)
	} else {
		if src >= 0x02000000 {
			m.takes(src, &m.cost16, &m.cost16s, !d.First)
			m.BusValue = uint32(m.half(src)) * 0x10001
		} else {
			m.Clock++
		}
		m.takes(dst, &m.cost16, &m.cost16s, !d.First)
		m.poke16(dst, uint16(m.BusValue>>(dst&2*8)))
	}
	d.First = false
	how := d.Ctl >> 7 & 3
	if d.Src>>24 >= 8 && d.Src>>24 < 14 {
		how = 0 // the cartridge counts up by itself
	}
	d.Src += size * dmaStep[how]
	if !d.FIFO {
		d.Dst += size * dmaStep[d.Ctl>>5&3]
	}
	if d.Left--; d.Left > 0 {
		return
	}
	m.DMARun &^= 1 << n
	if d.Ctl&0x4000 != 0 {
		m.raise(irqDMA0<<n, m.Clock)
	}
	if d.Ctl&0x200 != 0 && d.Ctl&0x3000 != 0 {
		d.Left = m.dmaCount(n)
		if !d.FIFO && d.Ctl>>5&3 == 3 {
			d.Dst = m.dmaAddr(n, 4)
		}
		return
	}
	d.Ctl &^= 0x8000
	m.IO[(rDMA+n*12+10)>>1] &^= 0x8000
}

// --- the link port, with nobody at the other end ---

type SIO struct{ Next uint64 }

func (m *Machine) sioRead() uint16 {
	m.stirs++
	v := m.reg(rSIOCNT)
	switch v >> 12 & 3 {
	case 0, 1:
		v |= 4
	case 2:
		v = v&0xFF83 | 0xC
	}
	return v
}

func (m *Machine) sioWrite(v uint16) {
	m.SIO.Next = never
	if m.reg(rRCNT)&0x8000 == 0 && v&0x2081 == 0x81 { // it sends, by its own clock
		n := uint64(8)
		if v&0x1000 != 0 {
			n = 32
		}
		if v&2 != 0 {
			n *= 8
		} else {
			n *= 64
		}
		m.SIO.Next = m.Clock + n
	}
	m.plan()
}

func (m *Machine) sioDone() {
	at := m.SIO.Next
	m.SIO.Next = never
	v := m.reg(rSIOCNT)
	m.IO[rSIOCNT>>1] = v &^ 0x80
	if v&0x1000 != 0 {
		m.IO[rSIOMULTI>>1], m.IO[rSIOMULTI>>1+1] = 0xFFFF, 0xFFFF
	} else {
		m.IO[rSIOSEND>>1] = 0xFF
	}
	if v&0x4000 != 0 {
		m.raise(irqSerial, at)
	}
}
