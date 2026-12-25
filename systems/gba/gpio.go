package gba

import (
	"math"
	"time"
)

// Some cartridges have more chips, on four pins the game works through
// addresses C4 to C8, or in place of the battery memory.

func (m *Machine) gpioWrite(a uint32, v uint16) {
	p := &m.Pak
	if m.Cart.Extras&^HasTilt == 0 {
		return
	}
	switch a {
	case 0xC4:
		was := p.Port
		p.Port = p.Port&^p.PortDir | byte(v)&p.PortDir
		m.pins(was, p.Port)
	case 0xC6:
		p.PortDir = byte(v) & 15
	case 0xC8:
		p.PortRead = v&1 != 0
	}
}

func (m *Machine) gpioRead(a uint32) uint16 {
	m.stirs++
	p := &m.Pak
	switch a {
	case 0xC4:
		return uint16(p.Port & 15)
	case 0xC6:
		return uint16(p.PortDir)
	}
	return uint16(b2u(p.PortRead))
}

// give sets a pin the game reads.
func (p *Pak) give(pin uint, on bool) {
	if p.PortDir>>pin&1 == 0 {
		p.Port = p.Port&^(1<<pin) | byte(b2u(on))<<pin
	}
}

func (m *Machine) pins(was, now byte) {
	p := &m.Pak
	x := m.Cart.Extras
	if x&HasClock != 0 {
		m.rtcPins(was, now)
	}
	if x&HasGyro != 0 {
		if now&1 != 0 { // measure
			p.Gyro = uint16(0x6C0 + clamp(m.TiltX)*0x4C0)
		}
		if was&2 != 0 && now&2 == 0 {
			p.give(2, p.Gyro>>15 != 0)
			p.Gyro <<= 1
		}
	}
	if x&HasRumble != 0 {
		p.Rumbling = now&8 != 0
	}
	if x&HasLight != 0 && now&4 == 0 {
		if now&2 != 0 {
			p.Lux = 0
		} else if was&1 == 0 && now&1 != 0 {
			p.Lux++
		}
		p.give(3, p.Lux >= m.lightLevel())
	}
}

// lightLevel is how long the sensor's counter runs before it answers: less
// in more light.
func (m *Machine) lightLevel() byte { return byte(0xE8 - max(min(m.Light, 1), 0)*0x98) }

func clamp(v float64) float64 { return max(min(v, 1), -1) }

// --- the clock, a Seiko S-3511A ---

// RTC is the clock's side of the wire.
type RTC struct {
	Ctl  byte
	Bits byte
	N    byte // bits so far
	Cmd  byte
	Have bool // a command has come
	Data [7]byte
	At   byte // in it
	Size byte
	Off  int64 // the game's time less the PC's, in seconds
}

// clockNow is the PC's time as the chip gives it: year, month, day, weekday,
// hour, minute, second.
func clockNow() [7]byte { return clockAt(time.Now()) }

func clockAt(t time.Time) [7]byte {
	return [7]byte{byte(t.Year() % 100), byte(t.Month()), byte(t.Day()), byte(t.Weekday()), byte(t.Hour()), byte(t.Minute()), byte(t.Second())}
}

func bcd(v byte) byte   { return v/10<<4 | v%10 }
func unbcd(v byte) byte { return v>>4*10 + v&15 }

func (m *Machine) rtcPins(was, now byte) {
	p := &m.Pak
	r := &p.RTC
	const sck, sio, cs = 1, 2, 4
	if now&cs == 0 {
		r.N, r.Have = 0, false
		return
	}
	if was&cs == 0 {
		r.N, r.Have, r.At = 0, false, 0
		return
	}
	reading := r.Have && r.Cmd&1 != 0
	if reading {
		if was&sck != 0 && now&sck == 0 { // the next bit is put out as the clock falls
			if r.At < r.Size {
				p.give(1, r.Data[r.At]>>r.N&1 != 0)
			}
			if r.N++; r.N == 8 {
				r.N = 0
				r.At++
			}
		}
		return
	}
	if was&sck != 0 || now&sck == 0 {
		return
	}
	bit := now >> 1 & 1
	if !r.Have {
		r.Bits = r.Bits<<1 | bit // the command comes from its top
		if r.N++; r.N == 8 {
			r.N = 0
			if r.Bits>>4 != 6 { // or from its bottom
				var v byte
				for i := 0; i < 8; i++ {
					v = v<<1 | r.Bits>>i&1
				}
				r.Bits = v
			}
			m.rtcCommand(r.Bits)
		}
		return
	}
	r.Bits = r.Bits>>1 | bit<<7
	if r.N++; r.N < 8 {
		return
	}
	r.N = 0
	if r.At < r.Size {
		r.Data[r.At] = r.Bits
	}
	if r.At++; r.At == r.Size {
		m.rtcTake()
	}
}

func (m *Machine) rtcCommand(c byte) {
	r := &m.Pak.RTC
	if c>>4 != 6 {
		return
	}
	r.Cmd, r.Have, r.At, r.Size = c, true, 0, 0
	t := m.rtcNow()
	for i := range t {
		t[i] = bcd(t[i])
	}
	if r.Ctl&0x40 == 0 && t[4] >= 0x12 { // a 12-hour clock
		h := unbcd(t[4])
		t[4] = bcd(h-12) | 0x80
	}
	switch c >> 1 & 7 {
	case 0:
		r.Ctl = 0
		r.Off = 0
	case 1:
		r.Size = 1
		r.Data[0] = r.Ctl
	case 2:
		r.Size = 7
		r.Data = t
	case 3:
		r.Size = 3
		copy(r.Data[:], t[4:])
	}
}

func (m *Machine) rtcTime() time.Time {
	n := m.Now()
	return time.Date(2000+int(n[0]), time.Month(n[1]), int(n[2]), int(n[4]), int(n[5]), int(n[6]), 0, time.UTC)
}

func (m *Machine) rtcNow() [7]byte {
	return clockAt(m.rtcTime().Add(time.Duration(m.Pak.RTC.Off) * time.Second))
}

// rtcTake is what the game sent to the clock.
func (m *Machine) rtcTake() {
	m.SaveUsed = true
	r := &m.Pak.RTC
	switch r.Cmd >> 1 & 7 {
	case 1:
		r.Ctl = r.Data[0] & 0x6A
	case 2, 3:
		t := m.rtcNow()
		d := r.Data
		from := 0
		if r.Cmd>>1&7 == 3 {
			from = 4
		}
		for i := from; i < 7; i++ {
			v := d[i-from]
			if i == 4 {
				pm := v&0x80 != 0
				v = unbcd(v & 0x3F)
				if pm && r.Ctl&0x40 == 0 && v < 12 {
					v += 12
				}
				t[i] = v
				continue
			}
			t[i] = unbcd(v)
		}
		want := time.Date(2000+int(t[0]), time.Month(t[1]), int(t[2]), int(t[4]), int(t[5]), int(t[6]), 0, time.UTC)
		r.Off = int64(want.Sub(m.rtcTime()) / time.Second)
	}
}

// --- the tilt sensor ---

func (m *Machine) tiltWrite(a uint32, v byte) {
	p := &m.Pak
	switch {
	case a == 0x8000 && v == 0x55:
		p.TiltStep = 1
	case a == 0x8100 && v == 0xAA && p.TiltStep == 1:
		p.TiltStep = 0
		p.TiltGotX = uint16(math.Round(0x3A0 - clamp(m.TiltX)*0x180))
		p.TiltGotY = uint16(math.Round(0x3A0 - clamp(m.TiltY)*0x180))
	}
}

func (m *Machine) tiltRead(a uint32) byte {
	p := &m.Pak
	switch a >> 8 {
	case 0x82:
		return byte(p.TiltGotX)
	case 0x83:
		return byte(p.TiltGotX>>8) | 0x80
	case 0x84:
		return byte(p.TiltGotY)
	}
	return byte(p.TiltGotY >> 8)
}
