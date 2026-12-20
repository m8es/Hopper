// Package pico is the Sega Pico: a 68000 at 7.67 MHz with the Mega
// Drive's video chip and tone generator, a pen tablet with a five-page
// "Storyware" book, and an ADPCM speech chip. It boots straight into the
// cartridge (there is no system ROM).
package pico

import (
	"encoding/binary"
	"errors"

	"leapemu/core/m68k"
)

const (
	CPUHz      = 7670454
	Lines      = 262 // NTSC
	Visible    = 224
	LineClocks = 488 // 68000 clocks a line
	AudioRate  = 32000
)

// Pen is the stylus: where it is (in the picture's pixels; on the tablet
// or, with OnPage, the book's current page) and whether it is pressed.
type Pen struct {
	X, Y   int
	Down   bool
	OnPage bool // over the Storyware page rather than the drawing pad
}

// Buttons: the Pico's direction buttons and its red button.
const (
	BtnUp = 1 << iota
	BtnDown
	BtnLeft
	BtnRight
	BtnRed
)

// Machine is a Sega Pico.
type Machine struct {
	CPU  *m68k.CPU
	ROM  []byte
	RAM  [0x10000]byte
	VDP  VDP
	PSG  PSG
	PCM  ADPCM
	Pen  Pen
	Keys uint8 // Btn* bits held
	Page int   // the Storyware page open (0 = the cover, 1-5)

	frame []byte // RGBA, 320x224
	fw    int

	Unknown map[uint32]int // I/O addresses read or written that are not modelled

	// TraceIO, when set, sees every access to the Pico's registers
	// (debugging).
	TraceIO func(write bool, a uint32, v uint16, size int)
}

// New makes a Pico with the cartridge image rom (raw .md/.bin; a .smd
// interleaved image is converted).
func New(rom []byte) (*Machine, error) {
	rom = normalize(rom)
	if len(rom) < 0x200 {
		return nil, errors.New("not a Pico cartridge image")
	}
	m := &Machine{ROM: rom, Unknown: map[uint32]int{}}
	m.CPU = m68k.New(m)
	m.CPU.Ack = m.ack
	m.Reset()
	return m, nil
}

// normalize turns an interleaved .smd image into a plain one.
func normalize(b []byte) []byte {
	if len(b) > 0x200 && len(b)%0x4000 == 0x200 && b[8] == 0xAA && b[9] == 0xBB {
		body := b[0x200:]
		out := make([]byte, len(body))
		for blk := 0; blk < len(body); blk += 0x4000 {
			for i := 0; i < 0x2000; i++ {
				out[blk+i*2+1] = body[blk+i]
				out[blk+i*2] = body[blk+0x2000+i]
			}
		}
		return out
	}
	return b
}

// Title is the cartridge's name from its header.
func (m *Machine) Title() string {
	if len(m.ROM) < 0x180 {
		return ""
	}
	t := m.ROM[0x150:0x180] // the overseas name
	out := []byte{}
	for _, c := range t {
		if c >= 0x20 && c < 0x7F {
			out = append(out, c)
		}
	}
	return string(trimSpaces(out))
}

func trimSpaces(b []byte) []byte {
	for len(b) > 0 && b[len(b)-1] == ' ' {
		b = b[:len(b)-1]
	}
	for len(b) > 0 && b[0] == ' ' {
		b = b[1:]
	}
	// collapse runs of spaces
	out := b[:0:0]
	for i, c := range b {
		if c == ' ' && i > 0 && b[i-1] == ' ' {
			continue
		}
		out = append(out, c)
	}
	return out
}

// Reset is the power button.
func (m *Machine) Reset() {
	m.RAM = [0x10000]byte{}
	m.VDP.reset()
	m.PSG.reset()
	m.PCM.reset()
	m.CPU.Reset()
}

func (m *Machine) ack(level int) int {
	switch level {
	case 6:
		m.VDP.vint = false
	case 4:
		m.VDP.hint = false
	}
	m.updateIPL()
	return -1
}

func (m *Machine) updateIPL() {
	l := 0
	switch {
	case m.VDP.vint && m.VDP.Reg[1]&0x20 != 0:
		l = 6
	case m.VDP.hint && m.VDP.Reg[0]&0x10 != 0:
		l = 4
	case m.PCM.irq():
		l = 3
	}
	m.CPU.IPL = l
}

// RunFrame runs one video frame.
func (m *Machine) RunFrame() {
	v := &m.VDP
	w := v.width()
	if m.fw != w || m.frame == nil {
		m.fw = w
		m.frame = make([]byte, w*Visible*4)
	}
	spent := 0
	for line := 0; line < Lines; line++ {
		v.line = line
		if line == 0 {
			v.vblank = false
			v.hcount = int(v.Reg[10])
		}
		if line < Visible {
			if line < Visible && w == v.width() {
				v.drawLine(m.frame[line*w*4:], line)
			}
			if v.hcount == 0 {
				v.hcount = int(v.Reg[10])
				v.hint = true
			} else {
				v.hcount--
			}
		} else {
			v.hcount = int(v.Reg[10])
		}
		if line == Visible {
			v.vblank = true
			v.vint = true
		}
		m.updateIPL()
		target := (line + 1) * LineClocks
		for spent < target {
			spent += m.CPU.Step()
		}
		m.PSG.run(LineClocks)
		m.PCM.run(LineClocks)
		m.updateIPL()
	}
}

// Screen copies the picture (RGBA) into dst.
func (m *Machine) Screen(dst []byte) ([]byte, int, int) {
	if m.frame == nil {
		m.frame = make([]byte, 320*Visible*4)
		m.fw = 320
	}
	if len(dst) != len(m.frame) {
		dst = make([]byte, len(m.frame))
	}
	copy(dst, m.frame)
	return dst, m.fw, Visible
}

// TakeAudio is the sound since the last call: 32 kHz 16-bit stereo.
func (m *Machine) TakeAudio() []byte {
	a, b := m.PSG.take(), m.PCM.take()
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	out := make([]byte, n*4)
	for i := 0; i < n; i++ {
		var s int32
		if i < len(a) {
			s += int32(a[i])
		}
		if i < len(b) {
			s += int32(b[i])
		}
		if s > 32767 {
			s = 32767
		} else if s < -32768 {
			s = -32768
		}
		binary.LittleEndian.PutUint16(out[i*4:], uint16(s))
		binary.LittleEndian.PutUint16(out[i*4+2:], uint16(s))
	}
	return out
}

// --- the bus ---

func (m *Machine) Read8(a uint32) uint8 {
	switch {
	case a < 0x800000:
		if int(a) < len(m.ROM) {
			return m.ROM[a]
		}
		return 0xFF
	case a >= 0xE00000:
		return m.RAM[a&0xFFFF]
	case a>>16 == 0x80:
		var v uint8
		switch a & 0xFF {
		case 0x10, 0x11:
			v = uint8(m.PCM.fill() >> (8 * (1 - a&1)))
		case 0x12, 0x13:
			v = uint8(m.PCM.status() >> (8 * (1 - a&1)))
		default:
			v = m.ioRead(a & 0xFF)
		}
		if m.TraceIO != nil {
			m.TraceIO(false, a, uint16(v), 1)
		}
		return v
	case a>>16 == 0xC0:
		w := m.Read16(a &^ 1)
		if a&1 == 0 {
			return uint8(w >> 8)
		}
		return uint8(w)
	}
	return 0xFF
}

func (m *Machine) Read16(a uint32) uint16 {
	switch {
	case a < 0x800000:
		if int(a)+1 < len(m.ROM) {
			return uint16(m.ROM[a])<<8 | uint16(m.ROM[a+1])
		}
		return 0xFFFF
	case a >= 0xE00000:
		o := a & 0xFFFF
		return uint16(m.RAM[o])<<8 | uint16(m.RAM[o|1])
	case a>>16 == 0x80:
		if m.TraceIO != nil {
			defer func() { m.TraceIO(false, a, 0, 2) }()
		}
		if a&0xFF == 0x12 {
			return m.PCM.status()
		}
		if a&0xFF == 0x10 {
			return m.PCM.fill()
		}
		return uint16(m.ioRead(a&0xFF))<<8 | uint16(m.ioRead(a&0xFF|1))
	case a>>16 == 0xC0:
		switch a & 0x1F {
		case 0, 2:
			return m.VDP.readData()
		case 4, 6:
			return m.VDP.status()
		case 8, 0xA, 0xC, 0xE:
			return m.hv()
		}
	}
	return 0xFFFF
}

func (m *Machine) Write8(a uint32, v uint8) {
	switch {
	case a >= 0xE00000:
		m.RAM[a&0xFFFF] = v
	case a>>16 == 0x80:
		if m.TraceIO != nil {
			m.TraceIO(true, a, uint16(v), 1)
		}
		m.ioWrite(a&0xFF, v)
	case a>>16 == 0xC0:
		switch a & 0x1F {
		case 0x11, 0x13, 0x15, 0x17:
			m.PSG.write(v)
		default:
			m.Write16(a&^1, uint16(v)<<8|uint16(v))
		}
	}
}

func (m *Machine) Write16(a uint32, v uint16) {
	switch {
	case a >= 0xE00000:
		o := a & 0xFFFF
		m.RAM[o], m.RAM[o|1] = uint8(v>>8), uint8(v)
	case a>>16 == 0x80:
		if m.TraceIO != nil {
			m.TraceIO(true, a, v, 2)
		}
		if a&0xFF == 0x10 {
			m.PCM.data(v)
			m.updateIPL()
			return
		}
		if a&0xFF == 0x12 {
			m.PCM.control(v)
			m.updateIPL()
			return
		}
		m.ioWrite(a&0xFF, uint8(v>>8))
		m.ioWrite(a&0xFF|1, uint8(v))
	case a>>16 == 0xC0:
		switch a & 0x1F {
		case 0, 2:
			m.VDP.writeData(v)
		case 4, 6:
			m.VDP.writeControl(v, func(src uint32) uint16 { return m.Read16(src) })
			m.updateIPL()
		case 0x10, 0x12, 0x14, 0x16:
			m.PSG.write(uint8(v))
		}
	}
}

// hv is the H/V counter.
func (m *Machine) hv() uint16 {
	ln := m.VDP.line
	if ln > 0xEA {
		ln -= 6
	}
	in := int(m.CPU.Cycles % LineClocks)
	h := in * 0xB6 / LineClocks
	return uint16(ln&0xFF)<<8 | uint16(h)
}
