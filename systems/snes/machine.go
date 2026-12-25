// Package snes is the Super Nintendo (NTSC): the 5A22 (a 65C816 with
// DMA, timers and arithmetic), the two picture chips, and the sound
// module (an SPC700 with its DSP). Written from public hardware
// documentation; no Nintendo code is included (the sound module's boot
// ROM is replaced by Hopper's own equivalent, see apu.go).
package snes

import (
	"encoding/binary"

	"leapemu/core/w65816"
)

const (
	MasterHz      = 21477272
	AudioRate     = 32000
	lineClocks    = 1364
	linesPerFrame = 262

	// once a line the processor stands still while work RAM is refreshed
	refreshAt     = 536
	refreshClocks = 40
)

// Controller buttons as the console reads them (bit 15 is read first).
const (
	BtnR      = 1 << 4
	BtnL      = 1 << 5
	BtnX      = 1 << 6
	BtnA      = 1 << 7
	BtnRight  = 1 << 8
	BtnLeft   = 1 << 9
	BtnDown   = 1 << 10
	BtnUp     = 1 << 11
	BtnStart  = 1 << 12
	BtnSelect = 1 << 13
	BtnY      = 1 << 14
	BtnB      = 1 << 15
)

// Machine is a Super Nintendo with a cartridge in.
type Machine struct {
	CPU  *w65816.CPU
	WRAM [0x20000]byte
	PPU  PPU
	APU  APU
	Cart *Cart `state:"-"`
	SRAM []byte

	Pads [2]uint16

	clock     uint64 // master clocks since power-on
	lineStart uint64 // when this line began: lineClocks after the one before
	line      int
	mdr       byte // the data bus (open bus)

	nmitimen, wrio   byte
	mulA, mulB       byte
	dividend         uint16
	rddiv, rdmpy     uint16
	htime, vtime     uint16
	memsel           byte
	nmiFlag, irqFlag bool
	vblank, hblank   bool
	autoJoy          [2]uint16
	joyLatch         bool
	joySerial        [2]uint16
	joyBusyUntil     uint64
	wmaddr           uint32
	hdmaen           byte
	dma              [8]DMAChannel
	irqFired         bool // the H/V IRQ already fired this line
	SRAMDirty        bool
	nmiLate          int // instructions until an NMI enabled in vblank
	isOBC1           bool
	dsp              *dsp1 // the DSP-1, when the cartridge has one
	sa1              *sa1  // the SA-1, when the cartridge has one
	gsu              *superFX
	cx4              *cx4 // the Cx4, when the cartridge has one
	frames           uint64
}

// DMAChannel is one of the eight DMA/HDMA channels ($43x0-$43xF).
type DMAChannel struct {
	Ctrl, BAddr byte
	A1T         uint16 // A-bus address
	A1B         byte   // its bank
	DAS         uint16 // byte count, or HDMA's indirect address
	DASB        byte   // HDMA's indirect bank
	A2A         uint16 // HDMA's table address
	NLTR        byte   // HDMA's line counter
	Unused      byte
	hdmaDone    bool
	hdmaDo      bool
}

// New makes a Super Nintendo with the cartridge image rom.
func New(rom []byte) (*Machine, error) {
	c, err := ParseROM(rom)
	if err != nil {
		return nil, err
	}
	return NewWithCart(c), nil
}

// NewWithCart makes a Super Nintendo with a cartridge.
func NewWithCart(c *Cart) *Machine {
	if c.Coprocessor() == "OBC1" && len(c.SRAM) < 0x2000 {
		c.SRAM = make([]byte, 0x2000)
	}
	m := &Machine{Cart: c, SRAM: c.SRAM, isOBC1: c.Coprocessor() == "OBC1"}
	if c.Coprocessor() == "DSP" {
		m.dsp = &dsp1{}
	}
	if c.Coprocessor() == "Super FX" {
		m.gsu = newSuperFX(m)
	}
	if c.Coprocessor() == "SA-1" {
		if len(m.SRAM) < 0x800 {
			m.SRAM = make([]byte, 0x800)
			c.SRAM = m.SRAM
		}
		m.sa1 = newSA1(m)
	}
	if c.Coprocessor() == "Cx4" {
		m.cx4 = newCx4()
	}
	m.CPU = w65816.New(m)
	m.APU.reset()
	m.Reset()
	return m
}

// Reset is the console's reset button.
func (m *Machine) Reset() {
	m.nmitimen = 0
	if m.cx4 != nil {
		clock := m.cx4.clock
		*m.cx4 = *newCx4()
		m.cx4.clock = clock
	}
	m.CPU.Reset()
	m.APU.reset()
	m.PPU.inidisp = 0x80
}

// --- the bus ---

func (m *Machine) speed(bank byte, a uint16) uint64 {
	switch {
	case bank >= 0x40 && bank < 0x80:
		return 8
	case bank >= 0xC0:
		if m.memsel&1 != 0 {
			return 6
		}
		return 8
	case a < 0x2000:
		return 8
	case a < 0x4000:
		return 6
	case a < 0x4200:
		return 12
	case a < 0x6000:
		return 6
	case a < 0x8000:
		return 8
	case bank >= 0x80 && m.memsel&1 != 0:
		return 6
	}
	return 8
}

// Idle is an internal CPU cycle.
func (m *Machine) Idle() { m.clock += 6 }

// Read is the CPU's read.
func (m *Machine) Read(a uint32) byte {
	bank, off := byte(a>>16), uint16(a)
	m.clock += m.speed(bank, off)
	v, ok := m.read(bank, off)
	if ok {
		m.mdr = v
	}
	return m.mdr
}

func (m *Machine) read(bank byte, off uint16) (byte, bool) {
	if m.gsu != nil {
		if v, ok := m.gsu.snesRead(bank, off); ok {
			return v, true
		}
	}
	if m.sa1 != nil {
		if m.sa1.conv1 {
			switch {
			case bank&0x7F >= 0x40 && bank&0x7F < 0x50 && bank < 0x80:
				return m.sa1.conv1Read(uint32(bank&0x0F)<<16 | uint32(off)), true
			case bank&0x40 == 0 && off >= 0x6000 && off < 0x8000:
				return m.sa1.conv1Read(uint32(m.sa1.sbm&0x1F)<<13 | uint32(off-0x6000)), true
			}
		}
		if v, ok := m.sa1.snesRead(bank, off); ok {
			return v, true
		}
	}
	if m.cx4 != nil {
		if cx4At(bank, off) {
			return m.cx4Read(off), true
		}
		if bank&0x78 == 0x70 && off < 0x8000 && bank < 0x80 {
			return 0, true // where such a cartridge could have its RAM
		}
	}
	if m.dsp != nil {
		if sr, ok := m.dspAt(bank, off); ok {
			if sr {
				return m.dsp.readSR(), true
			}
			return m.dsp.readDR(), true
		}
	}
	if bank == 0x7E || bank == 0x7F {
		return m.WRAM[uint32(bank&1)<<16|uint32(off)], true
	}
	if bank&0x40 == 0 { // system banks 00-3F, 80-BF
		switch {
		case off < 0x2000:
			return m.WRAM[off], true
		case off >= 0x2100 && off < 0x2200:
			return m.readB(byte(off))
		case off == 0x4016 || off == 0x4017:
			i := off - 0x4016
			v := byte(m.joySerial[i]>>15) | m.mdr&0xFC
			m.joySerial[i] = m.joySerial[i]<<1 | 1
			return v, true
		case off >= 0x4200 && off < 0x4400:
			return m.readCPUReg(off)
		case off >= 0x6000 && off < 0x8000:
			if m.isOBC1 && bank&0x7F < 0x40 {
				return m.obcRead(off), true
			}
			if m.Cart.HiROM && bank&0x7F >= 0x20 && len(m.SRAM) > 0 {
				return m.SRAM[(uint32(bank&0x1F)<<13|uint32(off-0x6000))%uint32(len(m.SRAM))], true
			}
			return 0, false
		case off >= 0x8000:
			return m.rom(bank, off), true
		}
		return 0, false
	}
	// banks 40-7D, C0-FF
	if !m.Cart.HiROM && bank&0x7F >= 0x70 && off < 0x8000 {
		if len(m.SRAM) > 0 {
			return m.SRAM[(uint32(bank&0x0F)<<15|uint32(off))%uint32(len(m.SRAM))], true
		}
		return 0, false
	}
	return m.rom(bank, off), true
}

func (m *Machine) rom(bank byte, off uint16) byte {
	r := m.Cart.ROM
	var o uint32
	switch {
	case m.Cart.ExHiROM:
		o = uint32(bank&0x3F)<<16 | uint32(off)
		if bank < 0x80 {
			o += 0x400000
		}
	case m.Cart.HiROM:
		o = uint32(bank&0x3F)<<16 | uint32(off)
	default:
		o = uint32(bank&0x7F)<<15 | uint32(off&0x7FFF)
	}
	if o >= uint32(len(r)) {
		o = mirror(o, uint32(len(r)))
	}
	return r[o]
}

// mirror finds the byte of a cartridge of the given size that an address
// past its end shows. A size that is no power of two comes from two chips, a
// big and a small one, and only the small one repeats behind the big one.
// Mega Man X (1 MB and 512 KB) compares bank 40 with bank 00 and takes the
// player's upgrades away when they differ.
func mirror(o, size uint32) uint32 {
	var base uint32
	for bit := uint32(1) << 31; o >= size; bit >>= 1 {
		if o&bit == 0 {
			continue
		}
		o -= bit
		if size > bit {
			size -= bit
			base += bit
		}
	}
	return base + o
}

// Write is the CPU's write.
func (m *Machine) Write(a uint32, v byte) {
	bank, off := byte(a>>16), uint16(a)
	m.clock += m.speed(bank, off)
	m.mdr = v
	m.write(bank, off, v)
}

func (m *Machine) write(bank byte, off uint16, v byte) {
	if m.gsu != nil && m.gsu.snesWrite(bank, off, v) {
		return
	}
	if m.sa1 != nil && m.sa1.snesWrite(bank, off, v) {
		return
	}
	if m.cx4 != nil && cx4At(bank, off) {
		m.cx4Write(off, v)
		return
	}
	if m.dsp != nil {
		if sr, ok := m.dspAt(bank, off); ok {
			if !sr {
				m.dsp.writeDR(v)
			}
			return
		}
	}
	if bank == 0x7E || bank == 0x7F {
		m.WRAM[uint32(bank&1)<<16|uint32(off)] = v
		return
	}
	if bank&0x40 == 0 {
		switch {
		case off < 0x2000:
			m.WRAM[off] = v
		case off >= 0x2100 && off < 0x2200:
			m.writeB(byte(off), v)
		case off == 0x4016:
			on := v&1 != 0
			if m.joyLatch && !on {
				m.joySerial = m.Pads
			}
			m.joyLatch = on
		case off >= 0x4200 && off < 0x4400:
			m.writeCPUReg(off, v)
		case off >= 0x6000 && off < 0x8000:
			if m.isOBC1 && bank&0x7F < 0x40 {
				m.obcWrite(off, v)
				return
			}
			if m.Cart.HiROM && bank&0x7F >= 0x20 && len(m.SRAM) > 0 {
				m.SRAM[(uint32(bank&0x1F)<<13|uint32(off-0x6000))%uint32(len(m.SRAM))] = v
				m.SRAMDirty = true
			}
		}
		return
	}
	if !m.Cart.HiROM && bank&0x7F >= 0x70 && off < 0x8000 && len(m.SRAM) > 0 {
		m.SRAM[(uint32(bank&0x0F)<<15|uint32(off))%uint32(len(m.SRAM))] = v
		m.SRAMDirty = true
	}
}

// readB and writeB are the B bus ($21xx): the picture chips, the sound
// module's ports and the WRAM port.
func (m *Machine) readB(r byte) (byte, bool) {
	switch {
	case r >= 0x34 && r < 0x40:
		if r == 0x37 {
			m.latchCounters()
			return m.mdr, true
		}
		return m.PPU.read(r, m.mdr), true
	case r >= 0x40 && r < 0x80:
		m.syncAPU()
		return m.APU.port[r&3], true
	case r == 0x80:
		v := m.WRAM[m.wmaddr]
		m.wmaddr = (m.wmaddr + 1) & 0x1FFFF
		return v, true
	}
	return 0, false
}

func (m *Machine) writeB(r byte, v byte) {
	switch {
	case r < 0x34:
		m.PPU.write(r, v)
	case r >= 0x40 && r < 0x80:
		m.syncAPU()
		m.APU.in[r&3] = v
	case r == 0x80:
		m.WRAM[m.wmaddr] = v
		m.wmaddr = (m.wmaddr + 1) & 0x1FFFF
	case r == 0x81:
		m.wmaddr = m.wmaddr&0x1FF00 | uint32(v)
	case r == 0x82:
		m.wmaddr = m.wmaddr&0x100FF | uint32(v)<<8
	case r == 0x83:
		m.wmaddr = m.wmaddr&0x0FFFF | uint32(v&1)<<16
	}
}

func (m *Machine) hpos() uint64 { return m.clock - m.lineStart }

func (m *Machine) latchCounters() {
	h, line := m.hpos(), m.line
	if h >= lineClocks { // the instruction began on the line before
		h, line = h-lineClocks, (line+1)%linesPerFrame
	}
	m.PPU.latchH = uint16(h / 4)
	m.PPU.latchV = uint16(line)
	m.PPU.counterLatched = true
}

func (m *Machine) readCPUReg(off uint16) (byte, bool) {
	switch {
	case off == 0x4210:
		v := byte(2) | m.mdr&0x70
		if m.nmiFlag {
			v |= 0x80
		}
		m.nmiFlag = false
		return v, true
	case off == 0x4211:
		v := m.mdr & 0x7F
		if m.irqFlag {
			v |= 0x80
		}
		m.irqFlag = false
		m.CPU.IRQLine = false
		return v, true
	case off == 0x4212:
		v := m.mdr & 0x3E
		if m.vblank {
			v |= 0x80
		}
		if h := m.hpos() % lineClocks; h >= 1096 || h < 4 {
			v |= 0x40
		}
		if m.clock < m.joyBusyUntil {
			v |= 1
		}
		return v, true
	case off == 0x4213:
		return m.wrio, true
	case off == 0x4214:
		return byte(m.rddiv), true
	case off == 0x4215:
		return byte(m.rddiv >> 8), true
	case off == 0x4216:
		return byte(m.rdmpy), true
	case off == 0x4217:
		return byte(m.rdmpy >> 8), true
	case off >= 0x4218 && off < 0x4220:
		i := (off - 0x4218) / 2
		if i >= 2 {
			return 0, true
		}
		if off&1 == 0 {
			return byte(m.autoJoy[i]), true
		}
		return byte(m.autoJoy[i] >> 8), true
	case off >= 0x4300 && off < 0x4380:
		return m.dmaRead(off), true
	}
	return 0, false
}

func (m *Machine) writeCPUReg(off uint16, v byte) {
	switch off {
	case 0x4200:
		if v&0x80 != 0 && m.nmitimen&0x80 == 0 && m.nmiFlag {
			// an NMI enabled in vblank comes after the next instruction
			// (The Terminator stores its copy of $4200 there, and its
			// handler rewrites $4200 from that copy)
			m.nmiLate = 2
		}
		m.nmitimen = v
		if v&0x30 == 0 {
			m.irqFlag = false
			m.CPU.IRQLine = false
		}
	case 0x4201:
		if m.wrio&0x80 != 0 && v&0x80 == 0 {
			m.latchCounters()
		}
		m.wrio = v
	case 0x4202:
		m.mulA = v
	case 0x4203:
		m.mulB = v
		m.rdmpy = uint16(m.mulA) * uint16(v)
		m.rddiv = uint16(v)
	case 0x4204:
		m.dividend = m.dividend&0xFF00 | uint16(v)
	case 0x4205:
		m.dividend = m.dividend&0x00FF | uint16(v)<<8
	case 0x4206:
		if v == 0 {
			m.rddiv, m.rdmpy = 0xFFFF, m.dividend
		} else {
			m.rddiv, m.rdmpy = m.dividend/uint16(v), m.dividend%uint16(v)
		}
	case 0x4207:
		m.htime = m.htime&0x100 | uint16(v)
	case 0x4208:
		m.htime = m.htime&0xFF | uint16(v&1)<<8
	case 0x4209:
		m.vtime = m.vtime&0x100 | uint16(v)
	case 0x420A:
		m.vtime = m.vtime&0xFF | uint16(v&1)<<8
	case 0x420B:
		m.runDMA(v)
	case 0x420C:
		m.hdmaen = v
	case 0x420D:
		m.memsel = v
	default:
		if off >= 0x4300 && off < 0x4380 {
			m.dmaWrite(off, v)
		}
	}
}

// --- running ---

// syncAPU runs the sound module up to the CPU's time.
func (m *Machine) syncAPU() { m.APU.runTo(m.clock) }

// runCPU runs the CPU until the master clock reaches t.
func (m *Machine) runCPU(t uint64) {
	for m.clock < t {
		m.checkIRQ()
		before := m.clock
		if m.sa1 != nil {
			m.CPU.IRQLine = m.irqFlag || m.sa1.snesIRQ()
		}
		if m.gsu != nil {
			m.CPU.IRQLine = m.irqFlag || m.gsu.snesIRQ()
		}
		if m.cx4 != nil && !m.cx4.irqOff {
			m.cx4Sync()
			m.CPU.IRQLine = m.irqFlag || m.cx4.irq
		}
		if m.nmiLate > 0 {
			if m.nmiLate--; m.nmiLate == 0 {
				m.CPU.NMI = true
			}
		}
		m.CPU.Step()
		if m.clock == before {
			m.clock += 6
		}
		if m.sa1 != nil {
			m.sa1.runTo(m.clock)
		}
		if m.gsu != nil {
			m.gsu.runTo(m.clock)
		}
	}
}

// checkIRQ raises the H/V timer IRQ when its moment has come.
func (m *Machine) checkIRQ() {
	mode := m.nmitimen >> 4 & 3
	if mode == 0 || m.irqFired {
		return
	}
	hit := false
	switch mode {
	case 1: // H only: every line at HTIME
		hit = m.hpos() >= uint64(m.htime)*4
	case 2: // V only: at the start of line VTIME
		hit = m.line == int(m.vtime)
	case 3:
		hit = m.line == int(m.vtime) && m.hpos() >= uint64(m.htime)*4
	}
	if hit {
		m.irqFired = true
		m.irqFlag = true
		m.CPU.IRQLine = true
	}
}

// RunFrame runs one frame (262 lines). Every line is lineClocks long,
// wherever its last instruction ended: what that instruction (or a long
// DMA) took of the next line is missing there. So a frame is always as
// long as the console's, and so is its sound.
func (m *Machine) RunFrame() {
	for line := 0; line < linesPerFrame; line++ {
		m.line = line
		if m.sa1 != nil {
			m.sa1.line(line)
		}
		m.irqFired = false
		if m.irqFlag {
			m.CPU.IRQLine = true
		}
		switch {
		case line == 0:
			m.vblank = false
			m.nmiFlag = false
			m.PPU.obsRange, m.PPU.obsTime = false, false
			m.hdmaInit()
		case line >= 1 && line <= 224:
			m.PPU.renderLine(line - 1)
		case line == 225:
			m.vblank = true
			m.nmiFlag = true
			if m.PPU.inidisp&0x80 == 0 {
				m.PPU.oamaddr = m.PPU.oamReload
			}
			if m.nmitimen&0x80 != 0 {
				// the NMI is taken after the next instruction, so a
				// loop polling $4210 can see the flag before the
				// handler reads it (Super Tennis waits that way)
				m.nmiLate = 2
			}
			if m.nmitimen&1 != 0 {
				m.autoJoy = m.Pads
				// that clocked all sixteen buttons out of the pads: from then
				// on $4016 reads 1s, by which Super Mario All-Stars knows
				// that there is a pad in port 1
				m.joySerial = [2]uint16{0xFFFF, 0xFFFF}
				m.joyBusyUntil = m.clock + 3*lineClocks
			}
		}
		m.runCPU(m.lineStart + refreshAt)
		m.clock += refreshClocks
		m.runCPU(m.lineStart + 1096)
		if line < 225 {
			m.hdmaLine()
		}
		m.runCPU(m.lineStart + lineClocks)
		if m.htime < lineClocks/4 {
			// the timer runs on under a DMA or a long instruction
			m.checkIRQ()
		}
		m.APU.runTo(m.clock)
		m.lineStart += lineClocks
	}
	m.frames++
}

// Screen draws the picture into dst: 512 x 448 RGBA, each line twice and
// each pixel as two half-pixels, so the hi-res modes (Secret of Mana's
// text, Kirby's Dream Course) keep their detail and the picture its shape.
func (m *Machine) Screen(dst []byte) ([]byte, int, int) {
	const w, h = 512, 224
	if len(dst) != w*h*2*4 {
		dst = make([]byte, w*h*2*4)
	}
	for y := 0; y < h; y++ {
		line := dst[y*2*w*4 : (y*2+1)*w*4]
		for x, c := range m.PPU.Frame[y*w : y*w+w] {
			binary.LittleEndian.PutUint32(line[x*4:], c)
		}
		copy(dst[(y*2+1)*w*4:(y*2+2)*w*4], line)
	}
	return dst, w, h * 2
}

// TakeAudio is the sound since the last call: 32 kHz 16-bit stereo.
func (m *Machine) TakeAudio() []byte {
	s := m.APU.samples
	m.APU.samples = m.APU.samples[:0]
	out := make([]byte, len(s)*2)
	for i, v := range s {
		binary.LittleEndian.PutUint16(out[i*2:], uint16(v))
	}
	return out
}

// dspAt reports whether bank:off is the DSP-1's (sr: its status register,
// else its data register): on HiROM boards \$6000-\$6FFF (data) and
// \$7000-\$7FFF (status) in banks \$00-\$1F; on LoROM boards \$8000-\$BFFF
// and \$C000-\$FFFF in banks \$30-\$3F (with their \$80 mirrors).
func (m *Machine) dspAt(bank byte, off uint16) (sr, ok bool) {
	b := bank & 0x7F
	if m.Cart.HiROM {
		if b < 0x20 && off >= 0x6000 && off < 0x8000 {
			return off >= 0x7000, true
		}
		return false, false
	}
	if b >= 0x30 && b < 0x40 && off >= 0x8000 {
		return off >= 0xC000, true
	}
	return false, false
}
