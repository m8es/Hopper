package pixter

// The three 16-bit counter/timers at 0xfffc4000. Timer 0 has CTRL at
// +0x00, a compare/capture control at +0x04, INT_CTRL +0x08, STATUS
// +0x0c, CNT +0x10, CMP0 +0x14, CMP1 +0x18 and captures from +0x1c.
// Timers 1 and 2 sit at +0x30 and +0x50 with CTRL, INT_CTRL, STATUS,
// CNT, CMP0, CMP1 at +0x00..+0x14.
//
// CTRL: bit 0 CCL (write 1 clears the count), bit 1 CS (run), bits 4:2
// clock select (system clock / 2^(n+1), 7 = external), bit 13 TC (clear
// the count when it matches CMP1; timer 0 keeps TC in bit 14 of its
// compare/capture control). STATUS and INT_CTRL: bit 0 overflow,
// bit 1 CMP0, bit 2 CMP1, bits 3-4 captures; status bits clear by
// writing 1. Each timer is VIC source 4+n.

type ctimer struct {
	ctrl, ien, status uint32
	cnt, cmp0, cmp1   uint32
	acc               uint64 // system clocks not yet counted
}

type timers struct {
	t   [3]ctimer
	cc0 uint32 // timer 0 compare/capture control
	cap [5]uint32
}

func (ts *timers) reset() { *ts = timers{} }

// slot maps a register offset to (timer, register index): 0 CTRL,
// 1 INT_CTRL, 2 STATUS, 3 CNT, 4 CMP0, 5 CMP1; -1 for others.
func timerSlot(o uint32) (int, int) {
	switch {
	case o < 0x30:
		switch o {
		case 0x00:
			return 0, 0
		case 0x08:
			return 0, 1
		case 0x0c:
			return 0, 2
		case 0x10:
			return 0, 3
		case 0x14:
			return 0, 4
		case 0x18:
			return 0, 5
		}
		return 0, -1
	case o >= 0x30 && o < 0x48:
		return 1, int(o-0x30) / 4
	case o >= 0x50 && o < 0x68:
		return 2, int(o-0x50) / 4
	}
	return -1, -1
}

func (ts *timers) read(o uint32) uint32 {
	n, r := timerSlot(o)
	if n < 0 {
		return 0
	}
	if r < 0 {
		if o == 0x04 {
			return ts.cc0
		}
		if o >= 0x1c && o < 0x30 {
			return ts.cap[(o-0x1c)/4]
		}
		return 0
	}
	t := &ts.t[n]
	switch r {
	case 0:
		return t.ctrl &^ 1
	case 1:
		return t.ien
	case 2:
		return t.status
	case 3:
		return t.cnt
	case 4:
		return t.cmp0
	case 5:
		return t.cmp1
	}
	return 0
}

func (ts *timers) write(o, v uint32) {
	n, r := timerSlot(o)
	if n < 0 {
		return
	}
	if r < 0 {
		if o == 0x04 {
			ts.cc0 = v
		}
		return
	}
	t := &ts.t[n]
	switch r {
	case 0:
		if v&1 != 0 {
			t.cnt = 0
		}
		t.ctrl = v &^ 1
	case 1:
		t.ien = v & 0x1f
	case 2:
		t.status &^= v
	case 3:
		t.cnt = v & 0xffff
	case 4:
		t.cmp0 = v & 0xffff
	case 5:
		t.cmp1 = v & 0xffff
	}
}

// pending is the VIC raw bits (sources 4-6) the timers raise.
func (ts *timers) pending() uint32 {
	var p uint32
	for i := range ts.t {
		if ts.t[i].status&ts.t[i].ien != 0 {
			p |= 1 << (4 + i)
		}
	}
	return p
}

// advance runs the timers on by clk system clocks.
func (ts *timers) advance(clk uint64) {
	for i := range ts.t {
		t := &ts.t[i]
		if t.ctrl&2 == 0 {
			continue
		}
		sel := t.ctrl >> 2 & 7
		if sel == 7 {
			continue // external clock: nothing drives it
		}
		t.acc += clk
		div := uint64(2) << sel
		n := t.acc / div
		t.acc -= n * div
		tc := t.ctrl&(1<<13) != 0
		if i == 0 {
			tc = ts.cc0&(1<<14) != 0
		}
		t.count(n, tc)
	}
}

// count steps the counter n ticks, setting status bits on the way.
func (t *ctimer) count(n uint64, tc bool) {
	for n > 0 {
		// Ticks to the next interesting value.
		next := uint64(0x10000 - t.cnt) // overflow
		if d := uint64((t.cmp0 - t.cnt - 1) & 0xffff) + 1; d < next {
			next = d
		}
		d1 := uint64((t.cmp1-t.cnt-1)&0xffff) + 1
		if d1 < next {
			next = d1
		}
		if tc && t.cmp1 != 0 && next > d1 {
			next = d1
		}
		if n < next {
			t.cnt = (t.cnt + uint32(n)) & 0xffff
			return
		}
		n -= next
		t.cnt = (t.cnt + uint32(next)) & 0xffff
		if t.cnt == 0 {
			t.status |= 1
		}
		if t.cnt == t.cmp0 {
			t.status |= 2
		}
		if t.cnt == t.cmp1 {
			t.status |= 4
			if tc {
				t.cnt = 0
			}
		}
		if tc && t.cmp1 == 0 {
			// Clear-on-match against 0 never lets the count move.
			return
		}
	}
}
