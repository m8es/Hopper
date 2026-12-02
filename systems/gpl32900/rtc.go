package gpl32900

// The real-time clock (0x9000B000) is reached through a "macro" interface:
// write an address to RTC_ADDR (and a byte to WDATA), ask for a read (2)
// or write (1) in RWREQ, wait for RDY bit 0, take the byte from RDATA.
// The clock counts at 32768 Hz in a 48-bit counter (0xA0-0xA5); writing
// the load bytes (0x10-0x15) sets it.

const rtcBase = 0x9000B000

type rtc struct {
	ctrl, addr, wdata, rdata, tsel uint32
	macro                          [0x100]byte
	// Base is the counter (1/32768 s) at emulated time zero.
	Base uint64
}

func (m *Machine) rtcCount() uint64 {
	return (m.rtc.Base + m.NowNS*32768/1e9) & (1<<48 - 1)
}

// SetClock sets the clock to sec seconds (Unix time).
func (m *Machine) SetClock(sec uint64) {
	m.rtc.Base = sec<<15 - m.NowNS*32768/1e9
}

func (m *Machine) rtcRead(off uint32) uint32 {
	r := &m.rtc
	switch off {
	case 0x00:
		return r.ctrl
	case 0x04:
		return r.addr
	case 0x08:
		return r.wdata
	case 0x10:
		return 1 // always ready
	case 0x14:
		return r.rdata
	case 0x18:
		return r.tsel
	}
	return 0
}

func (m *Machine) rtcWrite(off, v uint32) {
	r := &m.rtc
	switch off {
	case 0x00:
		r.ctrl = v
	case 0x04:
		r.addr = v & 0xff
	case 0x08:
		r.wdata = v & 0xff
	case 0x0c:
		a := r.addr
		switch {
		case v&2 != 0: // read
			switch {
			case a >= 0xa0 && a <= 0xa5:
				r.rdata = uint32(m.rtcCount() >> (8 * (a - 0xa0)) & 0xff)
			case a == 0:
				r.rdata = uint32(r.macro[0] &^ 0x10) // never busy
			default:
				r.rdata = uint32(r.macro[a])
			}
		case v&1 != 0: // write
			b := byte(r.wdata)
			switch {
			case a >= 0x10 && a <= 0x15:
				r.macro[a] = b
				sh := 8 * (a - 0x10)
				c := m.rtcCount()&^(0xff<<sh) | uint64(b)<<sh
				r.Base = c - m.NowNS*32768/1e9
			case a == 0xc0:
				r.macro[a] &= b // write 0 to clear
			default:
				r.macro[a] = b
			}
		}
	case 0x18:
		r.tsel = v
	}
}
