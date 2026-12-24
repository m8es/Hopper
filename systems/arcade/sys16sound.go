package arcade

import (
	"encoding/binary"

	"leapemu/core/ym2151"
)

// The System 16's sound: the Z80's side of the board, and the 16A's N7751.

// syncSound runs the Z80 and the sound chips up to the 68000's time.
func (g *sys16) syncSound() {
	g.zDebt += g.since * g.zHz
	g.since = 0
	for g.zDebt > 0 {
		n := int64(g.z.Step())
		g.zDebt -= n * s16CPU
		g.stepSound(n)
	}
}

// stepSound runs the chips for n of the Z80's clocks.
func (g *sys16) stepSound(n int64) {
	if g.n != nil {
		// a machine cycle is 15 clocks of 6 MHz
		for g.nclk += n * 6000000; g.nclk >= 15*g.zHz; {
			g.nclk -= int64(g.n.Step()) * 15 * g.zHz
		}
	}
	if g.upd != nil {
		if g.updClk += n * 640000; g.updClk >= g.zHz {
			g.upd.Run(int(g.updClk / g.zHz))
			g.updClk %= g.zHz
			if g.upd.Asked {
				g.upd.Asked = false
				g.z.NMI = true
			}
		}
		g.level = int64(g.upd.Sample)
	}
	g.dac += g.level * n
	g.dacN += n
	for g.ymClk += n * s16YM; g.ymClk >= ym2151.Clocks*g.zHz; g.ymClk -= ym2151.Clocks * g.zHz {
		g.ym.Step()
		if g.n != nil { // the FM chip's two pins hold the N7751
			if g.ym.Port&1 == 0 {
				g.n.Reset()
			}
			g.n.SetINT(g.ym.Port&2 == 0)
		}
		g.sample()
	}
}

// sample adds one of the FM chip's samples, 62,500 a second, to the sound.
func (g *sys16) sample() {
	s := int64(g.ym.Left+g.ym.Right) * 43 / 100
	if g.dacN > 0 {
		d := g.dac * 256 / g.dacN
		if g.upd != nil { // 9 bits, signed
			s += d * 48 / 200
		} else { // 8 bits, around whatever the middle is
			g.hum += (d*256 - g.hum) / 2048
			s += (d - g.hum/256) * 40 / 200
		}
		g.dac, g.dacN = 0, 0
	}
	const step, out = ym2151.Clocks * 32000, s16YM
	m := min(step, out-g.sumN)
	g.sum += s * m
	if g.sumN += step; g.sumN >= out {
		g.sumN -= out
		v := uint16(int16(min(max(g.sum/out, -32768), 32767)))
		g.audio = binary.LittleEndian.AppendUint16(g.audio, v)
		g.audio = binary.LittleEndian.AppendUint16(g.audio, v)
		g.sum = s * g.sumN
	}
}

func (g *sys16) TakeAudio() []byte {
	a := g.audio
	g.audio = nil
	return a
}

// s16Sound is the Z80's bus.
type s16Sound sys16

func (s *s16Sound) Read(a uint16) byte {
	switch {
	case a < 0x8000:
		return s.zrom[a]
	case a >= 0xF800:
		return s.zram[a&0x7FF]
	case a == 0xE800:
		return s.readLatch()
	case a < 0xE000 && s.upd != nil:
		if i := 0x10000 + s.zbank + int(a&0x7FFF); i < len(s.zrom) {
			return s.zrom[i]
		}
	}
	return 0xFF
}

func (s *s16Sound) Write(a uint16, v byte) {
	if a >= 0xF800 {
		s.zram[a&0x7FF] = v
	}
}

func (s *s16Sound) readLatch() byte {
	s.full = false
	if s.upd != nil {
		s.z.IRQ = false
	}
	return s.latch
}

func (s *s16Sound) In(a uint16) byte {
	switch a >> 6 & 3 {
	case 0:
		if a&1 != 0 {
			return s.ym.Read()
		}
	case 2:
		if s.upd != nil && !s.upd.Busy() {
			return 0x80
		}
		return 0
	case 3:
		return s.readLatch()
	}
	return 0xFF
}

func (s *s16Sound) Out(a uint16, v byte) {
	switch a >> 6 & 3 {
	case 0:
		s.ym.Write(a&1, v)
	case 1:
		if s.upd != nil {
			s.upd.SetReset(v&0x40 == 0)
			s.upd.SetMD(v&0x80 != 0)
			s.setBank(int(v))
		}
	case 2:
		if s.upd != nil {
			s.upd.Write(v)
		} else {
			s.ncmd = v
		}
	}
}

// setBank chooses the samples that the Z80 sees, as each ROM board has it.
func (s *s16Sound) setBank(v int) {
	var b int
	switch s.k.board {
	case s16B5358S, s16B5358:
		b = v & 3 * 0x4000
		for i := range 4 { // a line for each chip, low for the one meant
			if v>>(2+i)&1 == 0 {
				b += i * 0x10000
			}
		}
	case s16B5521:
		b = v&8>>3*0x20000 + v&7*0x4000
	case s16B5797:
		b = v&8>>3*0x40000 + v&16>>4*0x20000 + v&7*0x4000
	}
	if n := len(s.zrom) - 0x10000; n > 0 {
		b %= n
	}
	s.zbank = b
}

// s16Speech is what the N7751 is wired to: its samples' address goes out
// through an 8243, four bits at a time, and the sound through port 1.
type s16Speech sys16

func (s *s16Speech) Fetch(a uint16) byte { return s.mcurom[int(a)&(len(s.mcurom)-1)] }

func (s *s16Speech) In(port int) byte {
	if port == 2 {
		return 0x80 | s.ncmd>>5<<4 | 0x0F
	}
	return 0xFF
}

func (s *s16Speech) Out(port int, v byte) {
	if port == 1 {
		s.level = int64(v)
	}
}

func (s *s16Speech) InX(port int) byte     { return s.xadr[port-4] }
func (s *s16Speech) OutX(port int, v byte) { s.xadr[port-4] = v }
func (s *s16Speech) WriteX(byte, byte)     {}
func (s *s16Speech) T(int) bool            { return false }

func (s *s16Speech) ReadX(byte) byte {
	a := int(s.xadr[0]) | int(s.xadr[1])<<4 | int(s.xadr[2])<<8 | int(s.xadr[3]&3)<<12 | int(s.ncmd&1)<<14
	for i := range 4 { // a line for each chip, low for the one meant
		if s.ncmd>>(1+i)&1 == 0 {
			a += i * 0x8000
			break
		}
	}
	if a < len(s.samples) {
		return s.samples[a]
	}
	return 0
}
