// Package nes is the Nintendo Entertainment System (NTSC): the 2A03
// (a 6502 without decimal mode, with the APU), the 2C02 picture
// processor and the cartridge's mapper. Written from the public hardware
// documentation (the NESdev wiki).
package nes

import (
	"encoding/binary"

	"leapemu/core/m6502"
)

const (
	CPUHz     = 1789773
	AudioRate = 32000

	linesPerFrame = 262
	dotsPerLine   = 341
)

// Controller buttons, as the console reads them (bit 0 first).
const (
	BtnA = 1 << iota
	BtnB
	BtnSelect
	BtnStart
	BtnUp
	BtnDown
	BtnLeft
	BtnRight
)

// Machine is an NES with a cartridge in.
type Machine struct {
	CPU   *m6502.CPU
	RAM   [0x800]byte
	PPU   PPU
	APU   APU
	Board *Board

	Pads   [2]byte // buttons held (Btn* bits)
	latch  [2]byte // the controllers' shift registers
	strobe bool

	stall     int    // CPU cycles taken by DMA, to add before going on
	frame     uint64 // frames run
	dots      uint64 // PPU dots run (for the CPU's share of each line)
	Bad       uint64 `state:"-"`
	WRAMDirty bool
}

// New makes an NES with the cartridge in an iNES file.
func New(rom []byte) (*Machine, error) {
	c, err := ParseINES(rom)
	if err != nil {
		return nil, err
	}
	return NewWithCart(c), nil
}

// NewWithCart makes an NES with a cartridge.
func NewWithCart(c *Cart) *Machine {
	m := &Machine{Board: newBoard(c)}
	m.CPU = m6502.New(m)
	m.CPU.NoDecimal = true
	m.Reset()
	return m
}

// Reset is the console's reset button.
func (m *Machine) Reset() {
	m.APU.Reset()
	m.PPU.Ctrl, m.PPU.Mask, m.PPU.w = 0, 0, false
	m.CPU.Reset()
}

// --- the CPU's bus ---

func (m *Machine) read(a uint16) byte {
	switch {
	case a < 0x2000:
		return m.RAM[a&0x7FF]
	case a < 0x4000:
		return m.ppuReadReg(a)
	case a == 0x4015:
		return m.APU.Status()
	case a == 0x4016 || a == 0x4017:
		i := a - 0x4016
		if m.strobe {
			return m.Pads[i]&1 | 0x40
		}
		v := m.latch[i]&1 | 0x40
		m.latch[i] = m.latch[i]>>1 | 0x80 // after 8 reads: 1s
		return v
	case a < 0x6000:
		if v, ok := m.Board.readLow(a); ok {
			return v
		}
		return byte(a >> 8) // open bus
	default:
		return m.Board.readPRG(a)
	}
}

// Read is the CPU's read (the m6502 bus).
func (m *Machine) Read(a uint16) byte { return m.read(a) }

// Write is the CPU's write.
func (m *Machine) Write(a uint16, v byte) {
	switch {
	case a < 0x2000:
		m.RAM[a&0x7FF] = v
	case a < 0x4000:
		m.ppuWriteReg(a, v)
	case a == 0x4014:
		base := uint16(v) << 8
		for i := 0; i < 256; i++ {
			m.PPU.OAM[m.PPU.OAMAddr] = m.read(base + uint16(i))
			m.PPU.OAMAddr++
		}
		m.stall += 513 + int(m.CPU.Cycles&1)
	case a == 0x4016:
		m.strobe = v&1 != 0
		if m.strobe {
			m.latch = m.Pads
		}
	case a < 0x4018:
		m.APU.Write(a, v)
	case a < 0x6000:
		m.Board.writeLow(a, v)
	default:
		if a < 0x8000 && m.Board.Battery() {
			m.WRAMDirty = true
		}
		m.Board.writePRG(a, v)
	}
}

// PCHook, if set, sees the machine between runs of a few CPU cycles
// (for debugging tools).
var PCHook func(m *Machine)

// --- running ---

// ReadSample reads a byte for the APU's sample channel.
func (m *Machine) ReadSample(a uint16) byte {
	m.stall += 4
	return m.read(a)
}

// runCPU runs the CPU (and the APU beside it) up to dot d of the frame.
func (m *Machine) runCPU(toDot uint64) {
	target := toDot / 3
	for {
		cur := m.CPU.Cycles
		if cur >= target {
			return
		}
		m.CPU.IRQLine = m.APU.FrameIRQ || m.APU.DMC.IRQ || m.Board.IRQLine()
		n := int(target - cur)
		if n > 8 {
			n = 8 // keep the APU and IRQs in step
		}
		m.CPU.Run(n)
		if PCHook != nil {
			PCHook(m)
		}
		if m.stall > 0 {
			m.CPU.Cycles += uint64(m.stall)
			m.stall = 0
		}
		for c := cur; c < m.CPU.Cycles; c++ {
			m.APU.Step(m)
		}
		m.Board.Cycles(int(m.CPU.Cycles - cur))
	}
}

// RunFrame runs one frame (262 lines).
func (m *Machine) RunFrame() {
	p := &m.PPU
	base := m.dots
	for line := 0; line < linesPerFrame; line++ {
		start := base + uint64(line*dotsPerLine)
		switch {
		case line < 240:
			m.renderLine(line, (start+2)/3)
			m.runCPU(start + 257)
			if p.rendering() {
				p.incY()
				p.copyX()
			}
			m.runCPU(start + 260)
			if p.rendering() {
				m.Board.Scanline()
			}
		case line == 241:
			m.Board.mmc5Frame()
			m.runCPU(start + 1)
			p.Status |= 0x80
			if p.Ctrl&0x80 != 0 {
				// the NMI is taken after the instruction under way, which
				// may be a read of $2002 that sees the flag first (games
				// that wait for it in a loop while their NMI handler also
				// reads it rely on this)
				before := m.CPU.Cycles
				m.CPU.Run(1)
				for c := before; c < m.CPU.Cycles; c++ {
					m.APU.Step(m)
				}
				m.CPU.NMIPending = true
			}
		case line == 261:
			m.runCPU(start + 1)
			p.Status &^= 0xE0
			p.hitAt = 0
			m.runCPU(start + 260)
			if p.rendering() {
				m.Board.Scanline()
				p.copyX()
				p.copyY()
			}
		}
		m.runCPU(start + dotsPerLine)
	}
	m.dots = base + linesPerFrame*dotsPerLine
	m.frame++
}

// --- output ---

// Screen draws the picture (256 x 240 RGBA) into dst.
func (m *Machine) Screen(dst []byte) ([]byte, int, int) {
	if len(dst) != 256*240*4 {
		dst = make([]byte, 256*240*4)
	}
	grey := byte(0x3F)
	if m.PPU.Mask&1 != 0 {
		grey = 0x30
	}
	for i, c := range m.PPU.Frame {
		rgb := palette[c&grey]
		dst[i*4], dst[i*4+1], dst[i*4+2], dst[i*4+3] = byte(rgb>>16), byte(rgb>>8), byte(rgb), 255
	}
	return dst, 256, 240
}

// TakeAudio is the sound since the last call: 32 kHz 16-bit stereo.
func (m *Machine) TakeAudio() []byte {
	s := m.APU.TakeSamples()
	out := make([]byte, len(s)*4)
	for i, v := range s {
		binary.LittleEndian.PutUint16(out[i*4:], uint16(v))
		binary.LittleEndian.PutUint16(out[i*4+2:], uint16(v))
	}
	return out
}

// palette is the 2C02's colours (a commonly used measurement of an NTSC
// console), as 0xRRGGBB.
var palette = [64]uint32{
	0x626262, 0x001FB2, 0x2404C8, 0x5200B2, 0x730076, 0x800024, 0x730B00, 0x522800,
	0x244400, 0x005700, 0x005C00, 0x005324, 0x003C76, 0x000000, 0x000000, 0x000000,
	0xABABAB, 0x0D57FF, 0x4B30FF, 0x8A13FF, 0xBC08D6, 0xD21269, 0xC72E00, 0x9D5400,
	0x607B00, 0x209800, 0x00A300, 0x009942, 0x007DB4, 0x000000, 0x000000, 0x000000,
	0xFFFFFF, 0x53AEFF, 0x9085FF, 0xD365FF, 0xFF57FF, 0xFF5DCF, 0xFF7757, 0xFA9E00,
	0xBDC700, 0x7AE700, 0x43F611, 0x26EF7E, 0x2CD5F6, 0x4E4E4E, 0x000000, 0x000000,
	0xFFFFFF, 0xB6E1FF, 0xCED1FF, 0xE9C3FF, 0xFFBCFF, 0xFFBDF4, 0xFFC6C3, 0xFFD59A,
	0xE9E681, 0xCEF481, 0xB6FB9A, 0xA9FAC3, 0xA9F0F4, 0xB8B8B8, 0x000000, 0x000000,
}
