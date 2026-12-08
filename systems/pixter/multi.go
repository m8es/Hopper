package pixter

import "leapemu/core/arm"

// The Pixter Multimedia: a Sharp LH79524 (ARM720T with MMU). Memory as the
// LH79524 user's guide describes it:
//
//	0x20000000  SDRAM (nDCS0)
//	0x40000000  external static memory: nCS0 the console ROM, nCS1-3
//	0x60000000  16 KB internal SRAM
//	0x80000000  boot ROM (not dumped; the console starts from nCS0)
//	0xfffc0000  APB peripherals, 0xffff0000 AHB peripherals
//
// REMAP (RCPC 0xfffe2008 bits 1:0) puts nCS1 (00), SDRAM (01), the
// internal SRAM (10) or nCS0 (11) at address 0.

const (
	mOffROM   = 0
	mROMLen   = 0x400000
	mOffSDRAM = mOffROM + mROMLen
	mSDRAMLen = 0x2000000 // 32 MB
	mOffSRAM  = mOffSDRAM + mSDRAMLen
	mSRAMLen  = 0x4000
	mOffEnd   = mOffSRAM + mSRAMLen
)

// Multi is a Pixter Multimedia.
type Multi struct {
	CPU      *arm.CPU
	ram      []byte
	remap    uint32
	io       map[uint32]uint32
	cart     []byte
	tm       timers
	vic      vic
	lcd      lcd
	adc      adc
	pen      touch
	nd       nand
	bex      xbus // the save memory on the internal BEX bus: data PI0-7, strobes PH0-1
	dma      dmac
	pcm      []int16
	left     int16
	half     bool
	idleFrac uint64
	gpio     [14]gpioPort
	// In is what the board drives onto each port's input pins (ports A
	// to N: index 0 is A).
	In [14]uint8

	Unknown   func(write bool, a, v, pc uint32)
	GPIOWrite func(port int, level uint8) // debugging
	Insns     uint64
}

// NewMulti builds a Pixter Multimedia from its console ROM and a
// cartridge (nil: none).
func NewMulti(rom, cart []byte) *Multi {
	m := &Multi{io: map[uint32]uint32{}, cart: cart}
	for i := range m.In {
		m.In[i] = 0xff // pulled up: the NAND's ready line (PB1) idles high
	}
	m.In[7] &^= 0x80 // PH7 high would be the factory test strap
	m.In[9] &^= 0xf0 // the buttons read 1 when pressed: PJ7-4 and PG1-0
	m.In[6] &^= 0x03
	m.ram = make([]byte, mOffEnd)
	copy(m.ram[mOffROM:mOffROM+mROMLen], rom)
	m.CPU = arm.New(m.ram, 0xf0000000, m)
	m.CPU.SetPageMap(m.pageMap)
	m.Reset()
	return m
}

// Reset is power-on: the console starts from nCS0.
func (m *Multi) Reset() {
	m.remap = 3
	m.tm.reset()
	m.vic.reset()
	m.lcd.cplStride = true
	m.lcd.reset()
	m.adc.reset()
	m.adc.Sample = m.sample
	m.dma = dmac{}
	m.pcm = nil
	m.bex.reset()
	m.CPU.Reset()
	m.CPU.FlushTLB()
}

func (m *Multi) pageMap(pp uint32, write bool) (uint32, bool) {
	if pp < 0x20000000 {
		switch m.remap {
		case 0:
			pp |= 0x44000000
		case 1:
			pp |= 0x20000000
		case 2:
			pp |= 0x60000000
		default:
			pp |= 0x40000000
		}
	}
	switch pp >> 29 {
	case 1: // SDRAM
		return mOffSDRAM + pp&(mSDRAMLen-1), true
	case 2:
		if pp>>26&3 <= 1 && !write { // nCS0, and nCS1 shows the same ROM
			return mOffROM + pp&(mROMLen-1), true
		}
	case 3:
		return mOffSRAM + pp&(mSRAMLen-1), true
	}
	return 0, false
}

// Read is the bus for everything not in memory.
func (m *Multi) Read(a uint32, size int) uint32 {
	switch {
	case a == 0xfffe2008:
		return m.remap
	case a == 0xfffc600c: // SSP status: transmit FIFO empty and not full
		return 0x03
	case a >= 0xfffe1000 && a < 0xfffe1100:
		return m.dma.read(a & 0xff)
	case a >= 0xfffc4000 && a < 0xfffc4100:
		return m.tm.read(a & 0xff)
	case a >= 0xfffc3000 && a < 0xfffc3100:
		return m.adc.read(a & 0xff)
	case a >= 0xfffd9000 && a < 0xfffe0000 && a&0xfff < 0x10:
		i := int(0xfffdf000-(a&^0xfff))>>12*2 + int(a>>2&1)
		p := &m.gpio[i]
		if a&8 != 0 {
			return uint32(p.dir)
		}
		in := m.In[i]
		if i == 8 && m.bex.driving {
			in = m.bex.data
		}
		return uint32(p.out&p.dir | in&^p.dir)
	case a >= 0x4c000000 && a < 0x50000000: // nCS3: the NAND cartridge
		return m.nandRead()
	case a >= 0x48000000 && a < 0x4c000000: // nCS2: nothing (the bus floats high)
		return 0xffffffff
	case a >= 0xfffff000:
		return m.vic.read(a & 0xfff)
	case a >= 0xffff4000 && a < 0xffff4400:
		return m.lcd.read(a & 0x3ff)
	}
	v := m.io[a&^3]
	if m.Unknown != nil {
		m.Unknown(false, a, v, m.CPU.R[15])
	}
	return v
}

// Write is the bus for everything not in memory.
func (m *Multi) Write(a uint32, size int, v uint32) {
	switch {
	case a == 0xfffe2008:
		if m.Unknown != nil {
			m.Unknown(true, a, v, m.CPU.R[15])
		}
		if m.remap != v&3 {
			m.remap = v & 3
			m.CPU.FlushTLB()
		}
		return
	case a >= 0xfffc4000 && a < 0xfffc4100:
		m.tm.write(a&0xff, v)
		m.updateIRQ()
		return
	case a >= 0xfffe1000 && a < 0xfffe1100:
		m.dma.write(a&0xff, v)
		m.updateIRQ()
		if m.Unknown != nil {
			m.Unknown(true, a, v, m.CPU.R[15])
		}
		return
	case a >= 0xfffd9000 && a < 0xfffe0000 && a&0xfff < 0x10:
		i := int(0xfffdf000-(a&^0xfff))>>12*2 + int(a>>2&1)
		if a&8 != 0 {
			m.gpio[i].dir = uint8(v)
		} else {
			m.gpio[i].out = uint8(v)
		}
		if m.GPIOWrite != nil {
			m.GPIOWrite(i, m.gpio[i].out&m.gpio[i].dir|m.In[i]&^m.gpio[i].dir)
		}
		if i == 7 { // PH0-1: the BEX strobes
			lv := func(j int) uint8 { p := m.gpio[j]; return p.out&p.dir | m.In[j]&^p.dir }
			m.bex.strobe(lv(7)&3, lv(8))
		}
		return
	case a >= 0x4c000000 && a < 0x50000000:
		m.nandWrite(uint8(v))
		return
	case a >= 0xfffc3000 && a < 0xfffc3100:
		m.adc.write(a&0xff, v)
		if m.Unknown != nil {
			m.Unknown(true, a, v, m.CPU.R[15])
		}
		return
	case a >= 0xfffff000:
		m.vic.write(a&0xfff, v)
		m.updateIRQ()
		return
	case a >= 0xffff4000 && a < 0xffff4400:
		m.lcd.write(a&0x3ff, v)
		return
	}
	m.io[a&^3] = v
	if m.Unknown != nil {
		m.Unknown(true, a, v, m.CPU.R[15])
	}
}

// MultiClk is the LH79524's system clock: an 11.2896 MHz crystal times 7.
// The sound codec (TLV320DAC26) is set up over SPI with its PLL off and
// Q = 14, so it runs at MCLK/(128*14); with MCLK the SSP clock (system
// clock / 2) that is exactly 22050 Hz.
const MultiClk = 79027200

const multiClocksPerInsn = 2

// Run runs about n instructions.
func (m *Multi) Run(n int) {
	for n > 0 {
		k := min(n, 256)
		r := m.CPU.Run(k)
		if r <= 0 {
			r = k
		}
		m.Insns += uint64(r)
		n -= r
		m.tm.advance(uint64(r) * multiClocksPerInsn)
		m.audioRun(uint64(r) * multiClocksPerInsn)
		m.updateIRQ()
	}
}

func (m *Multi) updateIRQ() {
	m.vic.raw = m.vic.raw&^0xf00070 | m.tm.pending() | m.dma.pending()
	m.CPU.IRQLine = m.vic.irqLine()
	m.CPU.FIQLine = m.vic.fiq() != 0
}

// The NAND cartridge on nCS3, 8 bits wide: CLE is PB6 and ALE is PB7,
// ready on PB1. With none in, the bus reads 0xff. The dumps are small-page
// NAND: 512-byte pages, each followed by its 16 spare bytes.
type nand struct {
	cmd    uint8
	addr   []uint8
	ptr    int // byte offset in the dump being read
	idPos  int
	status bool
}

func (m *Multi) nandLines() (cle, ale bool) {
	pb := m.gpio[1]
	lv := pb.out&pb.dir | m.In[1]&^pb.dir
	return lv&0x40 != 0, lv&0x80 != 0
}

func (m *Multi) nandRead() uint32 {
	if m.cart == nil {
		return 0xff
	}
	n := &m.nd
	switch {
	case n.cmd == 0x90:
		// Samsung small-page parts by size: 32 MB 0x75, 64 MB 0x76,
		// 128 MB 0x79.
		dev := uint8(0x75)
		switch size := len(m.cart) / 528 * 512; {
		case size > 64<<20:
			dev = 0x79
		case size > 32<<20:
			dev = 0x76
		}
		id := []uint8{0xec, dev, 0xa5, 0xbd}
		v := uint32(0xff)
		if n.idPos < len(id) {
			v = uint32(id[n.idPos])
		}
		n.idPos++
		return v
	case n.status:
		return 0xc0 // ready, not write-protected
	}
	if n.ptr >= 0 && n.ptr < len(m.cart) {
		v := m.cart[n.ptr]
		n.ptr++
		return uint32(v)
	}
	return 0xff
}

func (m *Multi) nandWrite(v uint8) {
	if m.cart == nil {
		return
	}
	n := &m.nd
	cle, ale := m.nandLines()
	switch {
	case cle:
		n.cmd = v
		n.addr = n.addr[:0]
		n.idPos = 0
		n.status = v == 0x70
		if v == 0xff {
			n.ptr = 0
		}
	case ale:
		n.addr = append(n.addr, v)
		if n.cmd == 0x00 || n.cmd == 0x01 || n.cmd == 0x50 {
			col := 0
			if len(n.addr) > 0 {
				col = int(n.addr[0])
			}
			switch n.cmd {
			case 0x01:
				col += 256
			case 0x50:
				col += 512
			}
			page := 0
			for i := 1; i < len(n.addr); i++ {
				page |= int(n.addr[i]) << (8 * (i - 1))
			}
			n.ptr = page*528 + col
		}
	}
}

// MultiScreen is the Pixter Multimedia's LCD size.
const MultiScreenW, MultiScreenH = 160, 160

// Frame renders the screen as RGBA.
func (m *Multi) Frame(dst []byte) { m.lcd.render(dst, MultiScreenW, MultiScreenH, m.read8, m.read16) }

func (m *Multi) read8(a uint32) byte {
	if o, ok := m.pageMap(a&^0xfff, false); ok {
		return m.ram[o+a&0xfff]
	}
	return 0
}

func (m *Multi) read16(a uint32) uint16 { return uint16(m.read8(a)) | uint16(m.read8(a+1))<<8 }

// Touch reports the stylus at (x, y) of the screen, or up.
func (m *Multi) Touch(x, y int, down bool) {
	m.pen = touch{down, min(max(x, 0), MultiScreenW-1), min(max(y, 0), MultiScreenH-1)}
}

// sample answers an ADC conversion. The firmware's touch banks: low
// word 0x15 measures X, 0xa2 Y; 0x1080 senses the pen (the firmware
// takes a reading under 341 as touched).
func (m *Multi) sample(hw, lw uint32) uint16 {
	switch lw & 0xffff {
	case 0x15:
		if !m.pen.down {
			return 0x3ff
		}
		return uint16(0x3c0 - m.pen.x*0x380/(MultiScreenW-1))
	case 0xa2:
		if !m.pen.down {
			return 0x3ff
		}
		return uint16(0x40 + m.pen.y*0x380/(MultiScreenH-1))
	case 0x1080: // pen sense: under 341 is touched
		if m.pen.down {
			return 0x40
		}
		return 0x3ff
	case 0x04:
		return 0
	}
	return 0x200
}

// MultiButtons are the button names, in the order of their bits: the
// firmware reads PJ4-PJ7 as bits 0-3 and PG0-PG1 as bits 4-5 (the
// directions are as the main menu's cursor moves; A selects).
var MultiButtons = []string{"right", "down", "left", "up", "a", "b"}

// Button presses or releases button n (0-5).
func (m *Multi) Button(n int, down bool) {
	port, bit := 9, uint8(0x10)<<n
	if n >= 4 {
		port, bit = 6, 1<<(n-4)
	}
	if down {
		m.In[port] |= bit
	} else {
		m.In[port] &^= bit
	}
}

// RunFrame runs a 60th of a second.
func (m *Multi) RunFrame() { m.Run(MultiClk / multiClocksPerInsn / 60) }

// Flash is the save memory (on the internal BEX bus, as the Color's).
func (m *Multi) Flash() []byte { return m.bex.flash }

// SetFlash loads the save memory.
func (m *Multi) SetFlash(b []byte) {
	copy(m.bex.flash, b)
	m.bex.Dirty = false
}

// FlashDirty reports writes since the last call.
func (m *Multi) FlashDirty() bool {
	d := m.bex.Dirty
	m.bex.Dirty = false
	return d
}
