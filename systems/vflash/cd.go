package vflash

import "math"

// The CD drive. The ARM drives a Sony CXD servo through a serial port
// (0xC4000000 bit count, 0x08 the command, 0x18 bit 1 the SENS pin) and
// reads sectors through the decoder: each sector's user data goes into a
// ring in RAM and a 1 KB record (header, the raw parity bytes, which the
// system checks itself) into one of four slots.
//
// The model: the laser finds focus as soon as it is asked to, the spindle
// locks as soon as it runs, and the pickup moves along the disc's spiral by
// track jumps and sled moves; while the disc turns, one sector passes every
// sectorInsns instructions, its subcode Q telling the driver where it is.
type cdDrive struct {
	lba               int
	secDue            uint64
	spinning, focusOn bool
	sledDir, sledPos  int
	lastCmd, lastByte uint32
	stat              uint32 // interrupt status (0x64)
	jumpN             int
	jumped            bool
	trav, travDone    int
	sledMove          int
	slot              uint32
	fifoN, fifoRd     uint32
	ringUsed          uint32
}

func (d *cdDrive) init() {
	d.lba = -3000 // in the lead-in
	d.sledPos = 20
}

// cdWrite handles a write to the drive's registers; it reports whether the
// value is not to be kept as a plain register.
func (m *Machine) cdWrite(a, v uint32) bool {
	d := &m.cd
	switch a {
	case 0xc4000064: // interrupt status: write 1 to clear
		d.stat &^= v
		return true
	case 0xc4000040:
		if m.regs[a]&4 != 0 && v&4 == 0 {
			d.stat |= 0x10 & m.regs[0xc4000068] // stopping a transfer reports "transfer ended" (bit 4)
		}
	case 0xc4000028, 0xc4000024:
		d.ringUsed = 0
	case 0xc4000074: // sector record FIFO: bit 1 releases one, bit 0 resets
		if v&1 != 0 {
			d.fifoN, d.fifoRd = 0, d.slot
		}
		if v&2 != 0 && d.fifoN > 0 {
			d.fifoN--
			d.fifoRd = (d.fifoRd + 1) & 3
		}
		m.regs[0xc4000070] = d.fifoN<<2 | d.fifoRd
		return true
	case 0xc4000008:
		d.stat |= 3 // serial command done (and its read-back)
		m.servoCommand(v)
	}
	return false
}

// servoCommand follows a serial command to the servo: n = 0xC4000000 bits,
// the top nibble is its address.
func (m *Machine) servoCommand(v uint32) {
	d := &m.cd
	n := m.regs[0xc4000000]
	if n < 4 || n > 32 {
		return
	}
	top := v >> (n - 4) & 0xf
	d.lastCmd = top
	if n >= 8 {
		d.lastByte = v >> (n - 8) & 0xff
	}
	if n == 24 && v>>16&0xff == 0x39 {
		m.regs[0xc4000010] = servoReadBack(v >> 8 & 0x7f)
	}
	switch {
	case top == 0 && n == 8: // focus control: servo on, or a search (it finds the focus at once)
		d.focusOn = v&0x08 != 0 || v&0x0e == 0x02
	case top == 0xe: // spindle (CLV) mode
		d.spinning = v>>(n-8)&0xf != 0
	}
	if top == 0xb && n == 32 {
		d.trav, d.travDone = int(v>>12&0xffff), 0 // traverse: count this many tracks while the sled moves
	} else if top == 2 && n == 8 {
		d.sledMove = 0
		switch v & 3 {
		case 2:
			d.sledMove = 1 // outward
		case 3:
			d.sledMove = -1
		}
	}
	if top == 7 && n >= 20 {
		d.jumpN = int(v >> (n - 20) & 0xffff)
	} else if top == 4 && n >= 8 {
		k := 0
		switch sub := v >> (n - 8) & 0xf; sub &^ 1 {
		case 4: // fine search: N tracks ($7), the traverse ($B) it counts done
			k = d.jumpN
			d.travDone = d.trav
		case 8:
			k = 1
		case 0xa:
			k = 10
		case 0xc:
			k = 2 * d.jumpN
		case 0xe:
			k = d.jumpN
		}
		if k != 0 {
			if v>>(n-8)&1 != 0 {
				k = -k
			}
			d.trackJump(k)
		}
	}
	if n == 8 && v>>4 == 2 { // tracking/sled mode: bits 1-0 drive the sled
		switch v & 3 {
		case 2:
			d.sledDir = -1
		case 3:
			d.sledDir = 1
		default:
			d.sledDir = 0
		}
	}
}

// servoReadBack is what a $39 command reads back (in 0xC4000010's low
// byte) from the servo's measurement registers: values a drive in good order
// gives, inside the windows the drivers check. $391F is the gain the
// automatic adjustment measured: Shrek and Bratz's driver raises the gain
// until it reads between -103 and -89; the older driver ignores it.
func servoReadBack(addr uint32) uint32 {
	switch addr {
	case 0x1f:
		return 0xa0 // -96
	}
	return 0
}

// cdSens is 0xC4000018: bit 1 the servo's SENS pin, which says what the
// last command's address asks.
func (m *Machine) cdSens() uint32 {
	d := &m.cd
	v := uint32(2)
	switch d.lastCmd {
	case 0xb: // COMP: high until the traverse count is reached
		if d.trav > 0 && d.sledMove != 0 && d.travDone < d.trav {
			step := min(24, d.trav-d.travDone)
			d.travDone += step
			d.trackJump(step * d.sledMove)
		}
		if !(d.trav > 0 && d.travDone < d.trav) {
			v = 0
		}
	case 4: // XBUSY: the auto sequence is done
	case 5: // FOK
		if !d.focusOn {
			v = 0
		}
	case 0xa: // GFS: frame sync locked
		if !d.focusOn || !d.spinning {
			v = 0
		}
	case 3:
		if d.lastByte == 0x38 {
			break // $38: the auto adjustment has finished
		}
		// the sled's home switch: low while the sled is home
		d.sledPos = min(max(d.sledPos+d.sledDir, 0), 40)
		if d.sledPos == 0 {
			v = 0
		}
	}
	return v
}

// trackJump moves the pickup k tracks (out if k > 0), through the spiral:
// 1.6 µm pitch, 16 mm per sector, the program area from a 25 mm radius.
func (d *cdDrive) trackJump(k int) {
	const r0, p, s = 25.0, 0.0016, 16.0
	t := (math.Sqrt(r0*r0+float64(d.lba)*s*p/math.Pi) - r0) / p
	t += float64(k)
	r := r0 + t*p
	d.lba = int(math.Round(math.Pi * (r*r - r0*r0) / (s * p)))
	d.jumped = true
}

func bcd(v int) uint32 { return uint32(v/10<<4 | v%10) }

func unbcd(v uint32) int { return int(v>>4)*10 + int(v&15) }

// deliverSector passes the sector under the laser: its subcode Q, and the
// decoder's record and data when a transfer is on.
func (m *Machine) deliverSector() {
	d := &m.cd
	n := m.disc.Sectors
	lba := d.lba
	d.lba++
	if d.lba >= -150 && m.regs[0xc4000040]&1 == 0 && !d.jumped {
		d.lba = -450 // stay in the lead-in until the decoder is started (the TOC read)
	}
	var q [10]byte
	if lba < -150 {
		// the lead-in: the TOC (points A0, A1, A2 and track 1)
		pts := [4]byte{0xa0, 0xa1, 0xa2, 0x01}
		pt := pts[(-lba)%4]
		f := max(lba+4500, 0)
		q = [10]byte{0x41, 0x00, pt, byte(bcd(f / 75 / 60)), byte(bcd(f / 75 % 60)), byte(bcd(f % 75)), 0}
		switch pt {
		case 0xa0:
			q[7], q[8], q[9] = 0x01, 0x00, 0x00 // first track 1, CD-ROM
		case 0xa1:
			q[7], q[8], q[9] = 0x01, 0, 0 // last track 1
		case 0xa2:
			e := n + 150
			q[7], q[8], q[9] = byte(bcd(e/75/60)), byte(bcd(e/75%60)), byte(bcd(e%75))
		case 0x01:
			q[7], q[8], q[9] = 0x00, 0x02, 0x00
		}
	} else {
		r, idx := lba, byte(1)
		if lba < 0 {
			r, idx = -lba, 0 // the pregap: index 0, relative time counting down
		}
		a := lba + 150
		q = [10]byte{0x41, 0x01, idx, byte(bcd(r / 75 / 60)), byte(bcd(r / 75 % 60)), byte(bcd(r % 75)), 0, byte(bcd(a / 75 / 60)), byte(bcd(a / 75 % 60)), byte(bcd(a % 75))}
	}
	m.regs[0xc4000054] = 1<<16 | uint32(q[0])<<8 | uint32(q[1])
	m.regs[0xc4000058] = uint32(q[2])<<24 | uint32(q[3])<<16 | uint32(q[4])<<8 | uint32(q[5])
	m.regs[0xc400005c] = uint32(q[6])<<24 | uint32(q[7])<<16 | uint32(q[8])<<8 | uint32(q[9])
	var poll uint32
	if ctl := m.regs[0xc4000040]; lba >= 0 && ctl&1 != 0 && ctl&4 != 0 {
		poll = m.decode(lba)
	}
	d.stat |= 0x20&m.regs[0xc4000068] | poll // bit 5: a Q frame is ready
}

// seekTrace, when set (by tests), sees each sector a read starts at.
var seekTrace func(lba int)

// decode passes sector lba to the decoder; it gives the status bits to raise.
func (m *Machine) decode(lba int) uint32 {
	d := &m.cd
	// the target header in 0x1C (bit 24 = no target: keep streaming)
	if t := m.regs[0xc400001c]; t&(1<<24) == 0 {
		tl := unbcd(t>>16&0xff)*4500 + unbcd(t>>8&0xff)*75 + unbcd(t&0xff) - 150
		if lba < tl || lba > tl+4 {
			return 0
		}
		m.regs[0xc400001c] |= 1 << 24
		if seekTrace != nil {
			seekTrace(lba)
		}
	}
	sec := m.disc.Sector(lba)
	ok := d.fifoN < 4 // otherwise the records are all in use
	slot := d.slot
	rec := m.regs[0xc400003c] + slot<<10
	dst := m.regs[0xc4000024]
	if start, end := m.regs[0xc4000028], m.regs[0xc400002c]; end > start && m.regs[0xc4000020]&(1<<24) != 0 {
		if dst+2048 > end+4 {
			dst = start // wrap
		}
		if lim := m.regs[0xc4000080]; lim != 0 && dst == lim && d.ringUsed > 0 {
			ok = false // reached the limit (0x80): hold until the driver moves it
		}
	}
	if ok && rec >= ramBase && rec+1024 < ramBase+ramSize && dst >= ramBase && dst+2048 < ramBase+ramSize {
		r := m.ram[rec-ramBase:]
		clear(r[:1024])
		wr(m.ram, rec-ramBase, 4, 1)
		wr(m.ram, rec-ramBase+4, 4, dst)
		copy(r[0x14:0x18], sec[12:16])      // header
		copy(r[0x18:0x138], sec[2064:2352]) // EDC, zero, P and Q parity
		cnt := uint32(2048)
		if c := m.regs[0xc4000020]; c&(1<<24) == 0 { // a byte count, not whole sectors
			cnt = min(c&0xffff, 2048)
		}
		copy(m.ram[dst-ramBase:], sec[16:16+cnt])
		m.regs[0xc4000024] = dst + cnt
		if m.regs[0xc4000020]&(1<<24) != 0 {
			d.ringUsed += cnt
		}
	}
	if ok {
		d.slot = (d.slot + 1) & 3
		d.fifoN++
	}
	m.regs[0xc4000070] = d.fifoN<<2 | d.fifoRd
	f := lba + 150
	m.regs[0xc400004c] = bcd(f/75/60)<<16 | bcd(f/75%60)<<8 | bcd(f%75)
	if !ok {
		return 0
	}
	poll := uint32(0x1800) // bits 11/12: a sector record is ready
	if m.regs[0xc4000020]&(1<<24) == 0 {
		poll |= 0x10 // bit 4: the finite transfer is done
	}
	return poll
}
