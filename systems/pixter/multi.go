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
	CPU   *arm.CPU
	ram   []byte
	remap uint32
	io    map[uint32]uint32
	cart  []byte
	tm    timers
	vic   vic
	lcd   lcd
	adc   adc
	pen   touch
	gpio  [14]gpioPort
	// In is what the board drives onto each port's input pins (ports A
	// to N: index 0 is A).
	In [14]uint8

	Unknown func(write bool, a, v, pc uint32)
	Insns   uint64
}

// NewMulti builds a Pixter Multimedia from its console ROM and a
// cartridge (nil: none).
func NewMulti(rom, cart []byte) *Multi {
	m := &Multi{io: map[uint32]uint32{}, cart: cart}
	for i := range m.In {
		m.In[i] = 0xff // pulled up: the NAND's ready line (PB1) idles high
	}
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
	m.lcd.reset()
	m.adc.reset()
	m.adc.Sample = m.sample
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
		return uint32(p.out&p.dir | m.In[i]&^p.dir)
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
	case a >= 0xfffd9000 && a < 0xfffe0000 && a&0xfff < 0x10:
		i := int(0xfffdf000-(a&^0xfff))>>12*2 + int(a>>2&1)
		if a&8 != 0 {
			m.gpio[i].dir = uint8(v)
		} else {
			m.gpio[i].out = uint8(v)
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

// MultiClk is the LH79524's system clock as the Pixter sets it (assumed).
const MultiClk = 76204800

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
		m.updateIRQ()
	}
}

func (m *Multi) updateIRQ() {
	m.vic.raw = m.vic.raw&^0x70 | m.tm.pending()
	m.CPU.IRQLine = m.vic.irqLine()
	m.CPU.FIQLine = m.vic.fiq() != 0
}

// The NAND cartridge on nCS3, 8 bits wide: CLE is PB6 and ALE is PB7.
// With none in, the bus reads 0xff.
func (m *Multi) nandRead() uint32 { return 0xff }

func (m *Multi) nandWrite(v uint8) {}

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
