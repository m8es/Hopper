// Package spg2xx emulates the SunPlus SPG2xx family of TV-game chips (the
// LeapFrog ClickStart uses an SPG240): a u'nSP processor, a tile-and-sprite
// picture unit, a 16-channel sound unit and a block of I/O registers, all in
// one 22-bit, word-addressed memory map.
//
//	0x0000-0x27ff  RAM
//	0x2800-0x28ff  picture unit registers
//	0x2900-0x2fff  picture unit memory (line scroll, palette, sprites)
//	0x3000-0x37ff  sound unit
//	0x3d00-0x3dff  I/O: ports, timers, interrupts, serial
//	0x4000-        ROM, selected through chip-select lines
package spg2xx

import (
	"fmt"
	"io"

	"leapemu/core/unsp"
)

const (
	ScreenW = 320
	ScreenH = 240
	// Lines per frame and processor cycles per line (27 MHz, NTSC timing).
	linesPerFrame = 262
	cyclesPerLine = 27000000 / 60 / linesPerFrame
)

type Machine struct {
	CPU  *unsp.CPU
	RAM  [0x2800]uint16
	PPU  [0x800]uint16 // 0x2800-0x2fff
	SPU  [0x800]uint16 // 0x3000-0x37ff
	IO   [0x100]uint16 // 0x3d00-0x3dff
	BIOS []uint16      // internal ROM (chip select 0)
	Cart []uint16      // cartridge ROM, nil when the slot is empty
	// ExtRAM is RAM some JAKKS boards have at the top of the address space
	// (0x3f0000-0x3fffff, where an 8 MB ROM is empty): made when a game
	// first writes there. Saved after the rest of a state.
	ExtRAM []uint16
	s110   *spg110 // an SPG110 board's picture unit (nil on the SPG2xx)

	dmaBusy   bool
	DMA       [4]uint16 // 0x3e00-0x3e03: source low, source high, length, destination
	Line      int
	Frames    uint64
	tmbCount  [2]int
	hzCount   int
	uartRx    []byte
	rxByte    byte
	rxFull    bool
	Pad       Pad
	spu       spu
	AudioOut  func(stereo []int16) // receives each frame's sound, AudioRate Hz interleaved
	frame     [ScreenW * ScreenH * 4]byte
	Debug     io.Writer // logs first access to registers nothing models yet
	seen      map[uint32]bool
	PortIn    [3]uint16 // levels on port A, B, C input pins
	UnknownOp int
	SPUWrites int
	voice     voice
	fiqSel    uint16 // 0x3d2e: which unit drives the fast interrupt (0 = picture unit, 7 = none)
	ee        eeprom
	VoiceLog  func(cmd uint16) // debugging: commands sent to the speech chip
	PortLog   func(reg uint32, v uint16)
	Trap      func() bool // debugging: called after every instruction; true stops the frame
	// Board is BoardJAKKS for a JAKKS Pacific plug-and-play TV game: the game's ROM
	// is all the external memory, the controller is wired to port A
	// (pressed = 1) and there is none of the ClickStart's speech chip,
	// keyboard link or companion chip. The save EEPROM is the same.
	Board     int
	Joy       VJoy // the V.Smile's joystick
	analogPad int  // 1 once a JAKKS game has read an analog joystick (see jakksADC)
}

// Boards the chip is found on.
const (
	BoardClickStart = iota
	BoardJAKKS
)

// IsJAKKS reports whether this is a JAKKS Pacific TV game.
func (m *Machine) IsJAKKS() bool { return m.Board == BoardJAKKS }

// NewJAKKS makes a JAKKS Pacific TV game around its ROM.
func NewJAKKS(rom []uint16) *Machine {
	m := New(rom)
	m.Board = BoardJAKKS
	m.PortIn = [3]uint16{}
	return m
}

func New(bios []uint16) *Machine {
	m := &Machine{BIOS: bios, seen: map[uint32]bool{}}
	m.initCore()
	return m
}

func (m *Machine) initCore() {
	m.CPU = &unsp.CPU{Bus: m}
	m.CPU.Unknown = func(pc uint32, op uint16) {
		m.UnknownOp++
		if m.Debug != nil && m.UnknownOp < 40 {
			fmt.Fprintf(m.Debug, "[cpu] unknown instruction %04x at %06x\n", op, pc)
		}
	}
	m.PortIn = [3]uint16{0xffff, 0xffff, 0xffff}
	m.IO[0x2c], m.IO[0x2d] = 0x1418, 0x1658 // random number generators must not start at zero
	m.ee.reset()
	m.fiqSel = 7
	m.CPU.Reset()
}

func (m *Machine) note(kind string, addr uint32, v uint16) {
	if m.Debug == nil || m.seen[addr<<1|uint32(len(kind)&1)] {
		return
	}
	m.seen[addr<<1|uint32(len(kind)&1)] = true
	fmt.Fprintf(m.Debug, "[io] %s %04x %04x  pc=%06x\n", kind, addr, v, m.CPU.LPC())
}

// rom reads external memory. The upper half of the space (2M words) is
// always the built-in ROM. The lower half is the cartridge when one is in the
// slot, so the console starts from the cartridge's own vectors, and the
// built-in ROM's lower half otherwise. Port B pin 7, when a program drives
// it low, swaps in the other of the two (programs do this from RAM to read
// the other ROM's header).
const extRAMBase = 0x3f0000

func (m *Machine) rom(addr uint32) uint16 {
	if m.Board == BoardTelestory {
		return m.teleRead(addr)
	}
	if m.IsVSmile() {
		return m.vsROM(addr)
	}
	if m.ExtRAM != nil && addr >= extRAMBase {
		return m.ExtRAM[addr-extRAMBase]
	}
	if addr < 0x200000 && m.Board != BoardJAKKS { // the ClickStart's cartridge swap; JAKKS boards have none
		swap := m.IO[0x08]&0x80 != 0 && m.IO[0x07]&0x80 == 0
		if (m.Cart != nil) != swap {
			if m.Cart == nil {
				return 0xffff
			}
			return m.Cart[int(addr)%len(m.Cart)]
		}
	}
	if int(addr) < len(m.BIOS) {
		return m.BIOS[addr]
	}
	return 0
}

func (m *Machine) Read(addr uint32) uint16 {
	addr &= 0x3fffff
	if m.s110 != nil && addr < 0x4000 {
		if addr < 0x1000 {
			return m.RAM[addr]
		}
		a, own := s110Map(addr)
		if own {
			return m.s110Read(a)
		}
		if a == 0x3fff00 {
			return 0
		}
		addr = a
	}
	switch {
	case addr < 0x2800:
		return m.RAM[addr]
	case addr < 0x3000:
		return m.ppuRead(addr)
	case addr < 0x3800:
		return m.spuRead(addr)
	case addr >= 0x3d00 && addr < 0x3e00:
		return m.ioRead(addr)
	case addr >= 0x3e00 && addr < 0x3e04: // memory copy unit; a length of 0 means finished
		if addr == 0x3e02 {
			return 0
		}
		return m.DMA[addr-0x3e00]
	case addr >= 0x4000:
		return m.rom(addr)
	}
	m.note("R?", addr, 0)
	return 0
}

func (m *Machine) Write(addr uint32, v uint16) {
	addr &= 0x3fffff
	if m.s110 != nil && addr < 0x4000 {
		if addr < 0x1000 {
			m.RAM[addr] = v
			return
		}
		a, own := s110Map(addr)
		if own {
			m.s110Write(a, v)
			return
		}
		if a == 0x3fff00 {
			return
		}
		if a >= 0x3000 && a < 0x3080 && a&0xf == 0xe {
			// a channel's pitch: register 14 here, the phase register
			// on the SPG2xx
			m.spuWrite(0x3200+a&0x70|4, v)
		}
		addr = a
	}
	switch {
	case addr < 0x2800:
		m.RAM[addr] = v
	case addr < 0x3000:
		m.ppuWrite(addr, v)
	case addr < 0x3800:
		m.SPUWrites++
		m.spuWrite(addr, v)
	case addr >= 0x3d00 && addr < 0x3e00:
		m.ioWrite(addr, v)
	case addr >= 0x3e00 && addr < 0x3e04:
		m.DMA[addr-0x3e00] = v
		if addr == 0x3e02 && v&0xc000 == 0 && !m.dmaBusy { // writing the length starts the copy
			// A copy that runs into these registers must not start another.
			m.dmaBusy = true
			src := uint32(m.DMA[1]&0x3f)<<16 | uint32(m.DMA[0])
			dst := uint32(m.DMA[3] & 0x3fff)
			for i := uint32(0); i < uint32(v); i++ {
				m.Write((dst+i)&0x3fff, m.Read(src+i))
			}
			src += uint32(v)
			m.DMA[0], m.DMA[1], m.DMA[2] = uint16(src), uint16(src>>16)&0x3f, 0
			m.DMA[3] = uint16((dst + uint32(v)) & 0x3fff)
			m.dmaBusy = false
		}
	case addr >= teleRAMBase && m.Board == BoardTelestory:
		m.ExtRAM[addr-teleRAMBase] = v
	case addr >= extRAMBase && m.Board == BoardJAKKS:
		if m.ExtRAM == nil {
			m.ExtRAM = make([]uint16, 0x400000-extRAMBase)
		}
		m.ExtRAM[addr-extRAMBase] = v
	default:
		m.note("W?", addr, v)
	}
}

// ---- I/O block ----

const (
	irqTMB1 = 0x0001
	irqTMB2 = 0x0002
	irq2Hz  = 0x0004
	irq4Hz  = 0x0008
	irq1024 = 0x0010
	irq2048 = 0x0020
	irq4096 = 0x0040
	irqKey  = 0x0080
	irqUART = 0x0100
	irqTmrB = 0x0400
	irqTmrA = 0x0800
)

func (m *Machine) ioRead(addr uint32) uint16 {
	r := addr & 0xff
	switch r {
	case 0x01, 0x06, 0x0b: // port data: outputs read back, inputs come from the pins
		p := (r - 1) / 5
		dir := m.IO[r+2]
		in := m.PortIn[p]
		if m.IsVSmile() {
			return m.IO[r+1]&dir | m.vsPortIn(p)&^dir
		}
		if p == 2 && m.IsTelestory() && m.Joy.teleNoise {
			in = m.telePortC()
		} else if p == 2 && m.IsJAKKS() {
			if m.ee.out {
				in &^= 1
			} else {
				in |= 1 // the I2C data line idles high
			}
		} else if p == 2 {
			// Port C bits 10-12 talk to a companion chip the BIOS sets up at
			// start: bit 11 is its data line (idle low) and bit 10 a clock
			// the BIOS times its oscillator against.
			in &^= 0x0c00
			half := uint64(1000)
			if m.IsTelestory() && m.Joy.trim != 0 {
				// The books trim the chip's clock (0x78nn) until a half
				// period takes at most 65 turns of a timing loop, and
				// want that within trims 0x15e-0x1c2: the period follows
				// the trim, with 0x190 landing at the limit.
				half = uint64(m.Joy.trim) * 5
			}
			if m.CPU.Cycles/half&1 != 0 {
				in |= 0x0400
			}
			if m.voice.shiftOut&0x80000000 != 0 {
				in |= 0x0800
			}
			if m.ee.out { // the profile memory holds its data line low
				in &^= 1
			}
		}
		return m.IO[r+1]&dir | in&^dir
	case 0x1c: // current scan line
		return uint16(m.Line)
	case 0x21, 0x22, 0x23, 0x20, 0x00, 0x02, 0x03, 0x04, 0x05, 0x07, 0x08, 0x09, 0x0a, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0x33, 0x34, 0x30:
		return m.IO[r]
	case 0x25: // ADC control: conversion always finished
		return m.IO[r] | 0x2000
	case 0x2b: // TV system: 0 = NTSC
		return 0
	case 0x2c, 0x2d: // pseudo-random numbers
		v := m.IO[r]
		m.IO[r] = (v<<1 | (v>>14^v>>13)&1) & 0x7fff
		return v
	case 0x2f: // data segment
		return m.CPU.R[unsp.SR] >> 10
	case 0x31: // UART status: bit 0 receive ready, bit 1 transmit ready
		if m.IsVSmile() {
			return m.vsUartStatus()
		}
		v := uint16(0x0002)
		if m.rxFull {
			v |= 1
		}
		return v
	case 0x36: // UART receive data
		if m.IsVSmile() {
			m.Joy.uStat &^= 0x80 // the buffer is read
		}
		return uint16(m.rxByte)
	case 0x27:
		if m.IsJAKKS() {
			return m.jakksADC()
		}
		if m.IsVSmile() {
			return 0x8fff // conversion done (bit 15), nothing on the inputs
		}
		return 0x0fff // ADC: battery level, full
	case 0x51: // serial memory status: always ready
		return 0x8000
	case 0x50, 0x52, 0x53:
		return m.IO[r]
	case 0x54: // serial memory data
		m.note("sio-rd", addr, m.IO[0x52])
		return 0xffff
	}
	m.note("Rio", addr, m.IO[r])
	return m.IO[r]
}

func (m *Machine) ioWrite(addr uint32, v uint16) {
	r := addr & 0xff
	switch r {
	case 0x22: // interrupt status: write 1 to clear
		m.IO[r] &^= v
		m.updateIRQ()
		return
	case 0x21:
		m.IO[r] = v
		m.updateIRQ()
		return
	case 0x24, 0x28: // watchdog, sleep
		return
	case 0x12, 0x16: // timer A / B count, and the value it reloads
		m.IO[r], m.IO[ioTimerPreload+(r-0x12)/4] = v, v
		return
	case 0x15, 0x19: // timer A / B interrupt clear
		m.IO[0x22] &^= map[uint32]uint16{0x15: irqTmrA, 0x19: irqTmrB}[r]
		m.updateIRQ()
		return
	case 0x2e:
		if m.Debug != nil {
			fmt.Fprintf(m.Debug, "[io] fiq select %d at %06x frame %d\n", v, m.CPU.LPC(), m.Frames)
		}
		m.fiqSel = v & 7
		m.IO[r] = v
		m.updateIRQ()
		return
	case 0x31: // UART status: writing bit 0 acknowledges the received byte
		if m.IsVSmile() {
			m.vsUartStatusWrite(v)
			return
		}
		if v&1 != 0 {
			m.rxFull = false
		}
		return
	case 0x2f:
		m.CPU.R[unsp.SR] = m.CPU.R[unsp.SR]&0x03ff | v<<10
		return
	case 0x50, 0x52, 0x53, 0x54:
		m.IO[r] = v
		if r == 0x52 {
			m.voiceCommand(v)
		} else if r == 0x54 {
			m.voiceData(v)
		}
		return
	case 0x35: // UART transmit
		m.note("uart-tx", addr, v)
		if m.IsVSmile() {
			m.vsUartSend(byte(v))
		}
		return
	case 0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0x11, 0x20, 0x23, 0x30, 0x32, 0x33, 0x34:
		oldOut, oldDir, oldCtrl := m.IO[0x0c], m.IO[0x0d], m.IO[0x30]
		if r == 0x01 || r == 0x06 || r == 0x0b {
			m.IO[r+1] = v // writing the data register sets the output buffer
		}
		m.IO[r] = v
		if r == 0x30 && m.IsVSmile() {
			m.vsUartCtrl(oldCtrl, v)
		}
		if (r == 0x0c || r == 0x0b || r == 0x0d) && m.IsVSmile() {
			m.vsPortCWritten()
		} else if r == 0x0c || r == 0x0b || r == 0x0d {
			out, dir := m.IO[0x0c], m.IO[0x0d]
			if !m.IsJAKKS() {
				m.voicePins(out, dir, oldOut, oldDir)
			}
			m.ee.pins(dir&2 == 0 || out&2 != 0, dir&1 == 0 || out&1 != 0)
		}
		if m.PortLog != nil {
			m.PortLog(r, v)
		}
		if r == 0x23 || r == 0x03 || r == 0x08 || r == 0x0d || r == 0x02 || r == 0x07 || r == 0x0c {
			m.note("Wio", addr, v)
		}
		return
	}
	m.note("Wio", addr, v)
	m.IO[r] = v
}

// UartRx queues a byte arriving on the serial input (keyboard and mouse).
func (m *Machine) UartRx(b ...byte) {
	if len(m.uartRx) < 256 {
		m.uartRx = append(m.uartRx, b...)
	}
}

// uartTick hands the next queued byte to the receiver once the program has
// taken the previous one.
func (m *Machine) uartTick() {
	if m.rxFull || len(m.uartRx) == 0 || m.IO[0x30]&0x40 == 0 {
		return
	}
	m.rxByte, m.uartRx = m.uartRx[0], m.uartRx[1:]
	m.rxFull = true
	if m.IsVSmile() {
		m.vsUartReceived()
		return
	}
	m.IO[0x22] |= irqUART
}

// updateIRQ recomputes the processor's interrupt lines from every source.
func (m *Machine) updateIRQ() {
	var lines uint8
	// Fast interrupt: any sound channel's, and the picture unit's when the
	// program has routed it there (register 0x3d2e = 0).
	fiq := m.SPU[gFIQStat] != 0
	if m.s110 != nil {
		if m.s110IRQ() {
			lines |= 1 << 0
		}
	} else if m.PPU[0x62]&m.PPU[0x63]&7 != 0 {
		if m.fiqSel == 0 {
			fiq = true
		} else {
			lines |= 1 << 0 // picture unit
		}
	}
	m.CPU.FIQLine = fiq
	if m.SPU[gBeat]&0xc000 == 0xc000 {
		lines |= 1 << 4 // sound unit beat
	}
	io := m.IO[0x21] & m.IO[0x22]
	if m.s110 != nil {
		// the SPG110's lines (MAME's notes): timers IRQ 3, UART and keys
		// IRQ 4, the frequency interrupts IRQ 5 and 6
		if io&(irqTmrA|irqTmrB) != 0 {
			lines |= 1 << 3
		}
		if io&(irqUART|irqKey|0x6000) != 0 {
			lines |= 1 << 4
		}
		if io&(irq1024|irq2048|irq4096) != 0 {
			lines |= 1 << 5
		}
		if io&(irqTMB1|irqTMB2|irq2Hz|irq4Hz) != 0 {
			lines |= 1 << 6
		}
		if m.SPU[gBeat]&0xc000 == 0xc000 {
			lines |= 1 << 7
		}
		m.CPU.IRQLines = lines
		return
	}
	if io&(irqTmrA|irqTmrB) != 0 {
		lines |= 1 << 2
	}
	if io&(irqUART|0x6000) != 0 {
		lines |= 1 << 3
	}
	if io&0x1200 != 0 {
		lines |= 1 << 5
	}
	if io&(irq1024|irq2048|irq4096) != 0 {
		lines |= 1 << 6
	}
	if io&(irqTMB1|irqTMB2|irq2Hz|irq4Hz|irqKey) != 0 {
		lines |= 1 << 7
	}
	m.CPU.IRQLines = lines
}

// RunFrame runs the machine for one frame of the picture.
func (m *Machine) RunFrame() {
	if !m.IsJAKKS() && !m.IsVSmile() && !m.IsTelestory() {
		m.sendPad()
	}
	if !m.IsVSmile() {
		m.voiceFrame()
	}
	for line := 0; line < linesPerFrame; line++ {
		m.Line = line
		m.PPU[0x38] = uint16(line)
		target := m.CPU.Cycles + cyclesPerLine
		for m.CPU.Cycles < target {
			m.CPU.Step()
			if m.Trap != nil && m.Trap() {
				return
			}
		}
		if m.s110 != nil {
			m.s110Line(line)
		} else if line >= 1 && line <= ScreenH {
			// Each line is drawn one line-time late: programs that recolour
			// the picture line by line (sky gradients) write a line's colours
			// from an interrupt that this timing would otherwise put too late.
			m.renderLine(line - 1)
		}
		if m.s110 == nil && line == ScreenH {
			m.PPU[0x63] |= 1 // vertical blanking
		}
		if m.s110 == nil && uint16(line) == m.PPU[0x36] && m.PPU[0x62]&2 != 0 {
			m.PPU[0x63] |= 2 // line compare
		}
		// Timebase: 262 lines x 60 frames is close to 15.7 kHz; divide it down.
		m.hzCount++
		st := uint16(0)
		if m.hzCount%4 == 0 {
			st |= irq4096
		}
		if m.hzCount%8 == 0 {
			st |= irq2048
		}
		if m.hzCount%15 == 0 {
			st |= irq1024
		}
		for i, div := range [2][4]int{{1965, 983, 491, 246}, {123, 61, 31, 15}} { // 8-64 Hz, 128-1024 Hz
			m.tmbCount[i]++
			sel := m.IO[0x10] >> (uint(i) * 2) & 3
			if m.tmbCount[i] >= div[sel] {
				m.tmbCount[i] = 0
				st |= irqTMB1 << uint(i)
			}
		}
		if m.hzCount%3930 == 0 {
			st |= irq4Hz
		}
		if m.hzCount%7860 == 0 {
			st |= irq2Hz
		}
		st |= m.timersLine()
		m.IO[0x22] |= st
		m.spuLine()
		if m.IsVSmile() {
			m.joyLine()
		}
		if line&7 == 0 {
			m.uartTick()
		}
		m.updateIRQ()
	}
	m.Frames++
	if m.AudioOut != nil {
		m.AudioOut(m.spu.buf)
	}
	m.spu.buf = m.spu.buf[:0]
}

// jakksADC is the conversion a JAKKS game reads. Controllers with an
// analog joystick have it on ADC channel 0 (left to right) and channel 1 or
// 2 (up to down), which here follow the digital directions; other channels
// read full (the battery). A game that reads the stick marks the machine
// as having one (AnalogPad), which also tells how its buttons are wired.
func (m *Machine) jakksADC() uint16 {
	in := m.PortIn[0]
	axis := func(lo, hi uint16) uint16 {
		switch {
		case in&lo != 0 && in&hi == 0:
			return 0x000
		case in&hi != 0 && in&lo == 0:
			return 0xfff
		}
		return 0x800
	}
	switch ch := m.IO[0x25] >> 4 & 3; ch {
	case 0:
		return axis(1<<13, 1<<12) // left, right
	case 1, 2:
		if ch == 2 { // the Star Wars controllers' stick (channels 0 and 2)
			m.analogPad = 1
		}
		return axis(1<<15, 1<<14) // up, down
	}
	return 0x0fff
}

// AnalogPad reports whether the game has read an analog joystick.
func (m *Machine) AnalogPad() bool { return m.analogPad != 0 }

// Timers A (0x3d12-0x3d15) and B (0x3d16-0x3d19) count up from their
// preloads and interrupt when they wrap. Timer A's rate is its source A
// (32768, 8192 or 4096 Hz, 0x3d13 bits 0-2) gated by source B (bits 3-5:
// 2048, 1024 or 256 Hz, 4 or 2 Hz, or source A itself); timer B runs at
// source C (0x3d17 bits 0-2, the same choices as source A). Their preloads
// and line-rate remainders live in register slots the chip does not use, so
// save states keep them without a new layout.
const (
	ioTimerPreload = 0xfc               // A, then B
	ioTimerAcc     = 0xfe               // A, then B
	lineRate       = linesPerFrame * 60 // lines a second
)

func timerSrc(v uint16) int { return map[uint16]int{2: 32768, 3: 8192, 4: 4096}[v&7] }

func (m *Machine) timersLine() uint16 {
	st := uint16(0)
	if m.IO[0x14]&1 != 0 {
		a := timerSrc(m.IO[0x13])
		if b := []int{2048, 1024, 256, 0, 4, 2, a, 0}[m.IO[0x13]>>3&7]; b < a {
			a = b
		}
		if m.timerTick(0, a) {
			st |= irqTmrA
		}
	}
	if m.IO[0x18]&1 != 0 && m.timerTick(1, timerSrc(m.IO[0x17])) {
		st |= irqTmrB
	}
	return st
}

// timerTick advances timer n by one line at hz; true when it wrapped.
func (m *Machine) timerTick(n uint32, hz int) bool {
	if hz == 0 {
		return false
	}
	data := 0x12 + 4*n
	wrapped := false
	acc := int(m.IO[ioTimerAcc+n]) + hz
	for ; acc >= lineRate; acc -= lineRate {
		if m.IO[data]++; m.IO[data] == 0 {
			m.IO[data] = m.IO[ioTimerPreload+n]
			wrapped = true
		}
	}
	m.IO[ioTimerAcc+n] = uint16(acc)
	return wrapped
}
