// Package vflash emulates VTech's V.Flash (V.Smile Pro in Europe): an
// ARM926 system-on-chip with a CD drive, a 2D/3D graphics processor and a
// DSP for sound. What is known of the hardware was found by running the
// boot ROM and the discs' own BOOT.BIN and following them (see the V.Flash
// notes); the parts no game has been seen to need are left out.
//
// Memory:
//
//	0x00000000  boot ROM (2 MB)
//	0x10000000  SDRAM (32 MB); the graphics processor's texture memory is a
//	            tiled view of it from 0x0FFD0000
//	0x90020000  UARTs (the controllers), 0x900A/0x900C timers
//	0xA1000000  a boot-ROM peripheral, 0xA4000000 number-format converter
//	0xA8000000  2D/3D graphics processor (display lists)
//	0xB8000000  display controller, 0xBC000000 DMA
//	0xC4000000  CD drive (Sony CXD servo by a serial port, and the decoder)
//	0xDC000000  interrupt controller
//
// Not emulated: the DSP (no sound yet) and the 3D triangles.
package vflash

import (
	"encoding/binary"
	"errors"

	"leapemu/core/arm"
)

const (
	ramBase = 0x10000000
	ramSize = 32 << 20
	// FrameInsns is one video frame of the ARM's time (about 200 MHz).
	FrameInsns = 3300000
	// ScreenW and ScreenH are the picture's size (the TV frame).
	ScreenW, ScreenH = 512, 240
	chunk            = 1000
	sectorInsns      = 1000000 // a sector every 1M instructions: a 2x drive
	tickInsns        = 150000  // the OS tick
	freeRunInsns     = 75000   // the free-running counter at 0x900C000C
	dmaInsns         = 3000
	gpuInsns         = 20000 // how long the graphics processor takes over a list
	gpuPixelInsns    = 2     // and for each pixel it draws (fills, sprites, triangles)
	spinReads        = 16    // reads of an unchanged counter that make a wait
)

// Machine is a V.Flash with a disc in.
type Machine struct {
	CPU  *arm.CPU
	ram  []byte
	rom  []byte
	disc *Disc

	disp     [64 << 10]byte // display controller registers
	regs     map[uint32]uint32
	resetReq bool

	cd   cdDrive
	dma  dmaState
	gpu  *gpu
	dsp  gpState
	uart [2]uartState
	spu  spu

	frames, wraps, ticks uint64
	// the free-running counter's last value read, and how often in a row
	frLast  uint32
	frSame  int
	Skipped uint64 // instructions skipped while the game waited (counter or poll loop)
	// poll-loop waits: the loop the last chunk ended in, and the hardware
	// reads made so far (a loop that reads hardware isn't skipped)
	spinLoop  uint32
	hwReads   uint64
	spinReads uint64
	// Pad is the controller: stick (-127..127, up and right positive) and
	// buttons (Btn...).
	Pad struct {
		X, Y int
		Keys uint16
	}
}

// Controller buttons (bits of the controller's report). Green (select)
// and red (back) were found in Spider-Man's menus; the others are guesses.
const (
	BtnEnter  = 1 << 2
	BtnYellow = 1 << 11
	BtnGreen  = 1 << 12
	BtnRed    = 1 << 13
	BtnBlue   = 1 << 14
	BtnExit   = 1 << 3
	BtnHelp   = 1 << 1
	BtnLR     = 1 << 0
)

type dmaState struct {
	due [8]uint64
}

type gpState struct {
	stat uint32
	due  uint64
	acks int
}

type uartState struct {
	rx []byte
}

// New starts a V.Flash with its boot ROM and a disc. The disc's own
// BOOT.BIN (which carries the system software) is loaded, and the boot ROM
// is run from reset with its jump to the system redirected there.
func New(rom []byte, disc *Disc) (*Machine, error) {
	if len(rom) < 0x12000 || len(rom)&(len(rom)-1) != 0 {
		return nil, errors.New("the V.Flash boot ROM should be a 2 MB file")
	}
	boot, err := disc.File("0SYSTEM/BOOT.BIN")
	if err != nil {
		return nil, errors.New("this is not a V.Flash disc: " + err.Error())
	}
	if len(boot) < 0x20 {
		return nil, errors.New("the disc's BOOT.BIN is damaged")
	}
	load := binary.LittleEndian.Uint32(boot[8:])
	if load < ramBase || load+uint32(len(boot)) > ramBase+ramSize {
		return nil, errors.New("the disc's BOOT.BIN loads outside memory")
	}
	m := &Machine{ram: make([]byte, ramSize), rom: append([]byte(nil), rom...), disc: disc, regs: map[uint32]uint32{}}
	copy(m.ram[load-ramBase:], boot)
	// the boot ROM's RAM library (it copies it itself on a cold start too)
	copy(m.ram[0:0x10000], m.rom[0x2000:0x12000])
	// the ROM's start-up ends with ldr pc, [pc, #0xC50] at 0x138: the
	// literal at 0xD90 is its main; the system's entry is BOOT.BIN + 0x10
	binary.LittleEndian.PutUint32(m.rom[0xd90:], load+0x10)
	m.regs[0x900b0000] = 0x100
	m.cd.init()
	m.gpu = newGPU(m.ram)
	c := arm.New(m.ram, ramBase, m)
	c.V5 = true
	c.MIDR = 0x41069265 // ARM926EJ-S
	c.Reset()
	m.CPU = c
	return m, nil
}

// RunFrame runs one video frame.
func (m *Machine) RunFrame() {
	end := m.CPU.Insns + FrameInsns
	for m.CPU.Insns < end {
		m.step()
	}
	m.mixSound()
}

func (m *Machine) step() {
	c := m.CPU
	c.Run(chunk)
	if m.resetReq {
		m.resetReq = false
		c.Reset()
	}
	if w := c.Insns / freeRunInsns / 0x10000; w != m.wraps {
		m.wraps = w
		m.regs[0x900a0030] |= 2 // the free-running counter wrapped
	}
	if t := c.Insns / tickInsns; t != m.ticks {
		m.ticks = t
		m.regs[0x900a0030] |= 1
	}
	if m.cd.spinning && m.cd.focusOn && c.Insns >= m.cd.secDue {
		m.cd.secDue = c.Insns + sectorInsns
		m.deliverSector()
	}
	if f := c.Insns / FrameInsns; f != m.frames {
		m.frames = f
		m.gpu.vblank()
		for port := range m.uart {
			if m.regs[0x90020004+uint32(port)<<16]&1 != 0 && len(m.uart[port].rx) == 0 {
				m.uart[port].rx = append(m.uart[port].rx, joyReport(m.Pad.X, m.Pad.Y, int(m.Pad.Keys))...)
			}
		}
		binary.LittleEndian.PutUint32(m.disp[0:], binary.LittleEndian.Uint32(m.disp[0:])|0xff) // the frame's events
	}
	if m.dsp.acks > 0 && m.dsp.stat&8 == 0 && c.Insns >= m.dsp.due {
		m.dsp.acks--
		m.dsp.due = c.Insns + gpuInsns
		m.dsp.stat = 0xfd00 | m.dsp.stat&0xff | 8
	}
	c.IRQLine = m.irqStatus()&m.irqEnMask() != 0
	m.pollSkip()
}

// pollSkip skips the time a game spends in a loop that only reads RAM
// and branches back (waiting for an interrupt handler to change a word):
// once two chunks in a row end inside the same such loop with no hardware
// read between, nothing can change until the next scheduled event, so the
// clock moves straight to it.
func (m *Machine) pollSkip() {
	c := m.CPU
	start := m.pollLoop(c.R[15])
	if start == 0 || c.IRQLine || m.hwReads != m.spinReads {
		m.spinLoop, m.spinReads = start, m.hwReads
		return
	}
	if start != m.spinLoop {
		m.spinLoop = start
		return
	}
	next := m.nextEvent()
	if next > c.Insns {
		m.Skipped += next - c.Insns
		c.Insns = next
	}
}

// nextEvent is when the next timed thing happens.
func (m *Machine) nextEvent() uint64 {
	t := m.CPU.Insns
	next := (t/tickInsns + 1) * tickInsns
	next = min(next, (t/FrameInsns+1)*FrameInsns)
	next = min(next, (t/(freeRunInsns*0x10000)+1)*freeRunInsns*0x10000)
	if m.cd.spinning && m.cd.focusOn {
		next = min(next, max(m.cd.secDue, t))
	}
	if m.dsp.acks > 0 && m.dsp.stat&8 == 0 {
		next = min(next, max(m.dsp.due, t))
	}
	for _, d := range m.dma.due {
		if d != 0 {
			next = min(next, max(d, t))
		}
	}
	return next
}

// pollLoop reports the start of the poll loop pc is in, or 0. A poll loop
// is up to 8 ARM instructions ending in a conditional branch back to its
// start, with only loads (no write-back, not to the PC) and data
// processing that doesn't write the PC in between: it changes nothing
// but registers, and leaves only when memory changes.
func (m *Machine) pollLoop(pc uint32) uint32 {
	if m.CPU.T || pc < ramBase || pc >= ramBase+ramSize-64 {
		return 0
	}
	word := func(a uint32) uint32 { return binary.LittleEndian.Uint32(m.ram[a-ramBase:]) }
	for i := uint32(0); i < 8; i++ {
		b := pc + 4*i
		w := word(b)
		if w>>28 == 0xe || w>>28 == 0xf || w>>24&0xf != 0xa {
			continue // not a conditional branch without link
		}
		off := int32(w<<8) >> 6
		start := uint32(int32(b) + 8 + off)
		if off >= 0 || start > pc || b-start > 32 {
			return 0
		}
		for a := start; a < b; a += 4 {
			if !pollInsn(word(a)) {
				return 0
			}
		}
		return start
	}
	return 0
}

// pollInsn reports whether x may be in a poll loop: an unconditional load
// with an immediate offset and no write-back, or data processing with an
// immediate or immediate-shifted register, neither writing the PC.
func pollInsn(x uint32) bool {
	if x>>28 != 0xe {
		return false
	}
	rd := x >> 12 & 15
	switch {
	case x>>26&3 == 1: // LDR/LDRB/STR/STRB
		return x>>25&1 == 0 && x>>24&1 == 1 && x>>21&1 == 0 && x>>20&1 == 1 && rd != 15
	case x>>25&7 == 0 && x>>4&1 == 1 && x>>7&1 == 1: // extra loads and stores, multiplies
		return x>>5&3 != 0 && x>>24&1 == 1 && x>>22&1 == 1 && x>>21&1 == 0 && x>>20&1 == 1 && rd != 15
	case x>>26&3 == 0 && (x>>25&1 == 1 || x>>4&1 == 0): // data processing
		if op := x >> 21 & 15; op >= 8 && op <= 11 {
			return x>>20&1 == 1 // TST/TEQ/CMP/CMN (without S it is something else)
		}
		return rd != 15
	}
	return false
}

func (m *Machine) irqEnMask() uint32 { return m.regs[irqEnKey] }

// irqEnKey keeps the interrupt enable mask among the registers (0xDC000008
// sets bits, 0xDC00000C clears them).
const irqEnKey = 0xdc0000fc

func (m *Machine) irqStatus() uint32 {
	v := uint32(0)
	if m.regs[0x900a0030]&m.regs[0x900a0038] != 0 {
		v |= 0x40
	}
	for i := uint32(0); i < 2; i++ {
		if len(m.uart[i].rx) > 0 && m.regs[0x90020004+i<<16]&1 != 0 {
			v |= 2 << i
		}
	}
	if binary.LittleEndian.Uint32(m.disp[0:])&binary.LittleEndian.Uint32(m.disp[4:])&0xff != 0 {
		v |= 0x200000
	}
	if m.dsp.stat&0x3f&m.regs[0xa8000010] != 0 {
		v |= 0x100
	}
	if m.cd.stat&m.regs[0xc4000068] != 0 {
		v |= 0x4000
	}
	m.dmaTick()
	if m.regs[0xbc00001c]&m.regs[0xbc000010] != 0 {
		v |= 0x1000
	}
	return v
}

func (m *Machine) dmaTick() {
	for n := range m.dma.due {
		if m.dma.due[n] != 0 && m.CPU.Insns >= m.dma.due[n] {
			m.dma.due[n] = 0
			m.regs[0xbc00001c] |= 1 << n
			m.regs[0xbc00000c] &^= 1 << n
		}
	}
}

// readTrace, when set (by tests), sees each read outside RAM.
var readTrace func(a uint32)

// Read is the bus outside RAM.
func (m *Machine) Read(a uint32, size int) uint32 {
	if readTrace != nil {
		readTrace(a)
	}
	if a >= 0x80000000 {
		m.hwReads++
	}
	switch {
	case a < 0x01000000:
		return rd(m.rom, a&uint32(len(m.rom)-1), size)
	case a>>24 == 0xb8:
		return rd(m.disp[:], a&uint32(len(m.disp)-1), size)
	case a>>12 == spuBase>>12 && a&0x3c == 0x34:
		m.mixSound()
		return m.regs[a&^3]&0xfff8ffff | m.spuStatus(int(a>>6&63))
	}
	switch a &^ 3 {
	case 0x900b0014:
		return 0x21
	case 0x90020014, 0x90030014:
		if len(m.uart[a>>16&1].rx) > 0 {
			return 0x61
		}
		return 0x60
	case 0x90020000, 0x90030000:
		u := &m.uart[a>>16&1]
		if len(u.rx) > 0 && m.regs[a+0xc]&0x80 == 0 {
			v := u.rx[0]
			u.rx = u.rx[1:]
			return uint32(v)
		}
	case 0x90020008, 0x90030008:
		if len(m.uart[a>>16&1].rx) > 0 && m.regs[a-4]&1 != 0 {
			return 0xc4 // FIFOs on, received data available
		}
		return 0xc1
	case 0xc4000064:
		return m.cd.stat
	case 0xc4000018:
		return m.cdSens()
	case 0x900c000c:
		v := 0xffff - uint32(m.CPU.Insns/freeRunInsns)&0xffff
		// A game waiting for its next frame reads the counter over and over
		// until it changes: rather than run that loop, time moves on to the
		// next count (the game sees the same values, just sooner).
		if v != m.frLast {
			m.frLast, m.frSame = v, 0
		} else if m.frSame++; m.frSame >= spinReads {
			skip := freeRunInsns - m.CPU.Insns%freeRunInsns
			m.CPU.Insns += skip
			m.Skipped += skip
			m.frSame = 0
			v = 0xffff - uint32(m.CPU.Insns/freeRunInsns)&0xffff
			m.frLast = v
		}
		return v
	case 0xdc000000:
		return m.irqStatus() & m.irqEnMask()
	case 0x90090000:
		return uint32(m.CPU.Insns / 1000)
	case 0xa8000000:
		if m.dsp.acks > 0 || m.dsp.stat&8 != 0 {
			return m.regs[0xa8000000]&0xffff | 3<<16 // still working on the last list
		}
	case 0xa8000014:
		return m.dsp.stat
	case 0xa1000010:
		return 1 // the boot-ROM peripheral's command is done
	case 0xbc00000c, 0xbc00001c:
		m.dmaTick()
	}
	return m.regs[a&^3]
}

// writeTrace, when set (by tests), sees each write outside RAM.
var writeTrace func(a, v uint32)

// Write is the bus outside RAM.
func (m *Machine) Write(a uint32, size int, v uint32) {
	if writeTrace != nil {
		writeTrace(a, v)
	}
	switch {
	case a>>24 == 0xb8:
		if a == 0xb8000000 { // display status: write 1 to clear
			binary.LittleEndian.PutUint32(m.disp[0:], binary.LittleEndian.Uint32(m.disp[0:])&^v)
			return
		}
		wr(m.disp[:], a&uint32(len(m.disp)-1), size, v)
		return
	case a>>24 == 0xa4: // number-format converter: write a value, read it back converted
		m.regs[a&^3] = convFormat(a&0xff, v)
		return
	}
	switch a {
	case 0xbc000004: // DMA start: channels at 0x100 + n*0x10 (control, source, destination)
		for n := uint32(0); n < 8; n++ {
			if v>>n&1 == 0 {
				continue
			}
			ctl, src, dst := m.regs[0xbc000100+n*16], m.regs[0xbc000104+n*16], m.regs[0xbc000108+n*16]
			cnt := (ctl & 0x3ff) * 4
			if src >= ramBase && src+cnt <= ramBase+ramSize && dst >= ramBase && dst+cnt <= ramBase+ramSize {
				copy(m.ram[dst-ramBase:dst-ramBase+cnt], m.ram[src-ramBase:src-ramBase+cnt])
			}
			m.regs[0xbc00000c] |= 1 << n // busy until the transfer time has passed
			m.dma.due[n] = m.CPU.Insns + dmaInsns
		}
		return
	case 0xbc00001c: // DMA done: write 1 to clear
		m.regs[a] &^= v
		return
	case 0x900a0008: // software reset
		if v&3 != 0 {
			m.regs[0x900a000c] = v & 3 // the boot ROM reads why
			m.resetReq = true
			return
		}
	case 0x900a0030: // timer status: write 1 to clear
		m.regs[a] &^= v
		return
	case 0xdc000008:
		m.regs[irqEnKey] |= v
	case 0xdc00000c:
		m.regs[irqEnKey] &^= v
	case 0xa8000014: // graphics status: write 1 to clear the low bits
		m.dsp.stat &^= v & 0x3f
		return
	case 0xa8000028: // a display list to run
		if v != 0 {
			d := m.gpu.d3()
			d.work = 0
			m.gpu.run(v, 0)
			// it answers "done" (0xFD) a little later: after the time it
			// takes over the list, longer the more pixels it touched
			cost := uint64(d.work) * gpuPixelInsns
			m.dsp.acks++
			if m.dsp.due == 0 {
				m.dsp.due = m.CPU.Insns + gpuInsns + cost
			} else {
				m.dsp.due += cost
			}
		}
	case 0x90020000, 0x90030000:
		if m.regs[a+0xc]&0x80 == 0 {
			return // sent to the controller: it answers with its reports anyway
		}
	}
	if a>>24 == 0xc4 && m.cdWrite(a, v) {
		return
	}
	if a>>16 == spuBase>>16 {
		m.mixSound()
		m.spuWrite(a, v)
	}
	m.regs[a&^3] = v
}

func rd(b []byte, o uint32, size int) uint32 {
	switch size {
	case 1:
		return uint32(b[o])
	case 2:
		return uint32(binary.LittleEndian.Uint16(b[o&^1:]))
	}
	return binary.LittleEndian.Uint32(b[o&^3:])
}

func wr(b []byte, o uint32, size int, v uint32) {
	switch size {
	case 1:
		b[o] = byte(v)
	case 2:
		binary.LittleEndian.PutUint16(b[o&^1:], uint16(v))
	default:
		binary.LittleEndian.PutUint32(b[o&^3:], v)
	}
}

// convFormat is the converter at 0xA4000000. 0x18 turns a 20.12 fixed-point
// number into the engine's 16-bit float (sign, 6-bit exponent, 9-bit
// mantissa with an implied top bit), 0x1C the reverse. The others are passed
// through until known.
func convFormat(reg, v uint32) uint32 {
	switch reg {
	case 0x18:
		return fixToHalf(int32(v))
	case 0x1c:
		return uint32(halfToFix(uint16(v)))
	}
	return v
}

func halfToFix(h uint16) int32 {
	m := int64(h&0x1ff|0x200) << 3
	sh := int(h>>9&63) - 31
	var r int64
	if sh >= 0 {
		r = m << uint(sh)
	} else {
		r = m >> uint(-sh)
	}
	if h&0x8000 != 0 {
		r = -r
	}
	return int32(r)
}

func fixToHalf(x int32) uint32 {
	if x == 0 {
		return 0
	}
	var sign uint32
	v := int64(x)
	if v < 0 {
		sign, v = 0x8000, -v
	}
	p := 63
	for v>>uint(p)&1 == 0 {
		p--
	}
	var sig int64
	if p >= 12 {
		sig = v >> uint(p-12)
	} else {
		sig = v << uint(12-p)
	}
	e := p + 19
	if e > 63 {
		return sign | 0x7fff
	}
	if e < 0 {
		return sign
	}
	return sign | uint32(e)<<9 | uint32(sig>>3)&0x1ff
}
