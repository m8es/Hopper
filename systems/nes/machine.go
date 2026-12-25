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

	frame     uint64 // frames run
	apuAt     uint64 // CPU cycles the APU has run
	boardAt   uint64 // CPU cycles the board's counter has run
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
	m.CPU.TwoWrites = true
	m.PPU.palReset()
	m.Reset()
	return m
}

// Reset is the console's reset button.
func (m *Machine) Reset() {
	m.syncAPU()
	m.APU.Reset()
	m.syncPPU()
	m.PPU.Ctrl, m.PPU.Mask, m.PPU.w, m.PPU.buf = 0, 0, false, 0
	m.PPU.nmi = false
	m.CPU.Reset()
	m.CPU.Cycles += 5
	m.setIRQ()
}

// --- the CPU's bus ---

func (m *Machine) read(a uint16) byte {
	switch {
	case a < 0x2000:
		return m.RAM[a&0x7FF]
	case a < 0x4000:
		return m.ppuReadReg(a)
	case a == 0x4015:
		m.syncAPU()
		v := m.APU.Status()
		m.setIRQ()
		return v
	case a == 0x4016 || a == 0x4017:
		i := a - 0x4016
		if m.strobe {
			return m.Pads[i]&1 | 0x40
		}
		v := m.latch[i]&1 | 0x40
		m.latch[i] = m.latch[i]>>1 | 0x80 // after 8 reads: 1s
		return v
	case a < 0x6000:
		if m.Board.Number == 5 {
			m.syncPPU()
		}
		v, ok := m.Board.readLow(a)
		m.setIRQ()
		if ok {
			return v
		}
		return byte(a >> 8) // open bus
	default:
		return m.Board.readPRG(a)
	}
}

// Read is the CPU's read (the m6502 bus).
func (m *Machine) Read(a uint16) byte {
	if b := m.Board; a >= 0x8000 && !b.prgIsRAM[a>>13&3] { // mostly
		return b.PRG[b.prgMap[a>>13&3]+int(a&0x1FFF)]
	}
	if a < 0x2000 {
		return m.RAM[a&0x7FF]
	}
	return m.read(a)
}

// Write is the CPU's write.
func (m *Machine) Write(a uint16, v byte) {
	switch {
	case a < 0x2000:
		m.RAM[a&0x7FF] = v
	case a < 0x4000:
		m.ppuWriteReg(a, v)
	case a == 0x4014:
		m.syncPPU()
		base := uint16(v) << 8
		for i := 0; i < 256; i++ {
			m.PPU.writeOAM(m.read(base + uint16(i)))
		}
		m.CPU.Cycles += 513 + m.CPU.Cycles&1
	case a == 0x4016:
		m.strobe = v&1 != 0
		if m.strobe {
			m.latch = m.Pads
		}
	case a < 0x4018:
		m.syncAPU()
		m.APU.Write(a, v)
		m.setIRQ()
		if a >= 0x4010 {
			m.CPU.Yield() // its next interrupt may come sooner now
		}
	case a < 0x6000:
		m.syncPPU()
		m.Board.writeLow(a, v)
		m.setIRQ()
	default:
		if a < 0x8000 && m.Board.Battery() {
			m.WRAMDirty = true
		}
		if a >= 0x8000 || m.Board.Number == 87 || m.Board.Number == 184 {
			m.syncPPU() // the picture so far is drawn with the banks as they were
			m.syncBoard()
			m.Board.at = m.CPU.Cycles
		}
		m.Board.writePRG(a, v)
		if a >= 0x8000 {
			m.setIRQ()
			if m.Board.Number == 69 {
				m.CPU.Yield()
			}
		}
	}
}

// PCHook, if set, sees the machine between runs of a few CPU cycles
// (for debugging tools).
var PCHook func(m *Machine)

// --- running ---
//
// The CPU leads. The picture processor, the APU and the cartridge's
// counters are brought up to its time when it touches them, and at the
// times when they themselves do something the CPU can feel.

// ppuPhase is how many dots the PPU is ahead of the end of a CPU cycle.
const ppuPhase = 0

func (m *Machine) syncPPU() { m.ppuRun(m.CPU.Cycles*3 + ppuPhase) }

func (m *Machine) syncAPU() {
	if n := m.CPU.Cycles - m.apuAt; int64(n) > 0 {
		m.apuAt += n
		m.APU.Run(m, int(n))
	}
}

func (m *Machine) syncBoard() {
	m.Board.Cycles(int(m.CPU.Cycles - m.boardAt))
	m.boardAt = m.CPU.Cycles
}

func (m *Machine) setIRQ() {
	m.CPU.IRQLine = m.APU.FrameIRQ || m.APU.DMC.IRQ || m.Board.IRQLine()
}

// ReadSample reads a byte for the APU's sample channel.
func (m *Machine) ReadSample(a uint16) byte {
	m.CPU.Cycles += 4
	return m.read(a)
}

// RunFrame runs one frame, up to the end of the picture (just before the
// vertical blank, in which games read the controllers).
func (m *Machine) RunFrame() {
	c, p := m.CPU, &m.PPU
	p.done = false
	for !p.done {
		// an interrupt is taken if it came before an instruction's last
		// cycle, so the CPU runs to a cycle past the event
		n := int(p.until()-ppuPhase+2)/3 - int(c.Cycles) + 1
		n = min(n, m.APU.Until()+1, m.Board.until()+1)
		c.Run(max(n, 1))
		m.syncPPU()
		m.syncAPU()
		m.syncBoard()
		if p.nmi {
			p.nmi = false
			c.NMIPending = true
		}
		m.setIRQ()
		if PCHook != nil {
			PCHook(m)
		}
	}
	m.frame++
}

// --- output ---

// Screen draws the picture (256 x 240 RGBA) into dst.
func (m *Machine) Screen(dst []byte) ([]byte, int, int) {
	if len(dst) != 256*240*4 {
		dst = make([]byte, 256*240*4)
	}
	for i, c := range m.PPU.Frame {
		rgb := colours[m.PPU.Emph[i>>8]>>5][c&0x3F]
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

// colours is the palette for each setting of the three emphasis bits,
// which darken the other colours.
var colours [8][64]uint32

func init() {
	for e := range colours {
		for c, rgb := range palette {
			var ch [3]float64
			for i := range ch { // red, green, blue
				ch[i] = float64(rgb >> (16 - 8*i) & 255)
				if other := e &^ (1 << i); other != 0 && c&15 < 14 {
					if other&(other-1) != 0 {
						ch[i] *= 0.65
					} else {
						ch[i] *= 0.81
					}
				}
			}
			colours[e][c] = uint32(ch[0])<<16 | uint32(ch[1])<<8 | uint32(ch[2])
		}
	}
}

// Colour is the colour of a palette index (6 bits) with the emphasis bits
// of the mask over it, as 0xRRGGBB.
func Colour(i int) uint32 { return colours[i>>13&7][i&0x3F] }
