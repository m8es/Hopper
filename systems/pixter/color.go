package pixter

import (
	"encoding/binary"
	"fmt"

	"leapemu/core/arm"
)

// The Pixter Color: a Sharp LH75411 (ARM7TDMI, no cache or MMU) with
// 2 MB of ROM on nCS0 (0x40000000), 128 KB of RAM on nCS1 (0x44000000)
// and the cartridge on nCS2 (0x48000000-0x4bffffff). Internal SRAM sits
// at 0x60000000 and the tightly coupled SRAM at 0x80000000, 16 KB each;
// RCPC remap chooses what address 0 shows. Peripherals are at
// 0xfffc0000 and up.

// Where each memory sits in ram.
const (
	offROM   = 0
	romLen   = 0x200000
	offERAM  = offROM + romLen
	eramLen  = 0x20000
	offISRAM = offERAM + eramLen
	isramLen = 0x4000
	offTCM   = offISRAM + isramLen
	tcmLen   = 0x4000
	offCart  = offTCM + tcmLen
	cartMax  = 0x4000000
)

// Color is a Pixter Color.
type Color struct {
	CPU     *arm.CPU
	ram     []byte
	cartLen uint32
	remap   uint32
	rcpc    [0x100]uint32
	io      map[uint32]uint32 // peripheral registers not modelled yet
	adc     adc
	gpio    [10]gpioPort
	// In is what the board drives onto each GPIO port's input pins
	// (index block*2 + 0 for port A, 1 for B).
	In        [10]uint8
	xbus      xbus
	tm        timers
	vic       vic
	lcd       lcd
	pen       touch
	snd       sound
	Unknown   func(write bool, a uint32, v uint32, pc uint32)
	GPIORead  func(a, v, pc uint32) // debugging
	GPIOWrite func(a, v, pc uint32)
	Insns     uint64
}

// NewColor builds a Pixter Color from the console ROM and a cartridge
// ROM (nil: none).
func NewColor(rom, cart []byte) *Color {
	m := &Color{io: map[uint32]uint32{}}
	for i := range m.In {
		m.In[i] = 0xff
	}
	m.In[gpio4B] &^= 0x40 // high would be the factory test strap
	cl := len(cart)
	if cl > cartMax {
		cl = cartMax
	}
	m.cartLen = uint32(cl)
	m.ram = make([]byte, offCart+cl)
	copy(m.ram[offROM:offROM+romLen], rom)
	copy(m.ram[offCart:], cart[:cl])
	m.CPU = arm.New(m.ram, 0xf0000000, m) // RAM base unused: the page map places everything
	m.CPU.V5 = true                       // misaligned word loads rotate, as on the ARM7
	m.CPU.SetPageMap(m.pageMap)
	m.Reset()
	return m
}

// Reset is power-on.
func (m *Color) Reset() {
	m.remap = 0
	m.adc.reset()
	m.adc.Sample = m.sample
	m.gpio = [10]gpioPort{}
	m.xbus.reset()
	m.tm.reset()
	m.vic.reset()
	m.lcd.reset()
	in, ca := m.snd.inner.tunes, m.snd.cart.tunes
	m.snd = sound{}
	m.SetMelodies(in, ca)
	m.CPU.Reset()
	m.CPU.FlushTLB()
}

func (m *Color) pageMap(pp uint32, write bool) (uint32, bool) {
	region := pp >> 29 // 512 MB segments
	if region == 0 {
		switch m.remap {
		case 0:
			region = 2 // external memory: nCS0 (the ROM)
			pp |= 0x40000000
		case 1:
			region = 4
		default:
			region = 3
		}
	}
	switch region {
	case 2: // 0x40000000 external memory, four 64 MB chip selects
		o := pp & 0x03ffffff
		switch pp >> 26 & 3 {
		case 0: // nCS0: ROM
			if !write {
				return offROM + o&(romLen-1), true
			}
		case 1: // nCS1: RAM
			return offERAM + o&(eramLen-1), true
		case 2: // nCS2: cartridge
			if !write && o < m.cartLen {
				return offCart + o, true
			}
		}
	case 3: // 0x60000000 internal SRAM
		return offISRAM + pp&(isramLen-1), true
	case 4: // 0x80000000 TCM
		return offTCM + pp&(tcmLen-1), true
	}
	return 0, false
}

// Read is the processor's bus for everything not in memory.
func (m *Color) Read(a uint32, size int) uint32 {
	switch {
	case a >= 0xfffe2000 && a < 0xfffe2100: // RCPC
		if a&0xff == 0x08 {
			return m.remap
		}
		return m.rcpc[(a&0xff)/4]
	case a >= 0xfffc3000 && a < 0xfffc3100:
		return m.adc.read(a & 0xff)
	case a >= 0xfffc4000 && a < 0xfffc4100:
		return m.tm.read(a & 0xff)
	case a >= 0xfffdb000 && a < 0xfffe0000 && a&0xfff < 0x10:
		v := m.gpioRead(a)
		if m.GPIORead != nil {
			m.GPIORead(a, v, m.CPU.R[15])
		}
		return v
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

// Write is the processor's bus for everything not in memory.
func (m *Color) Write(a uint32, size int, v uint32) {
	switch {
	case a >= 0xfffe2000 && a < 0xfffe2100:
		if a&0xff == 0x08 {
			if m.remap != v&3 {
				m.remap = v & 3
				m.CPU.FlushTLB()
			}
			return
		}
		m.rcpc[(a&0xff)/4] = v
		return
	case a >= 0xfffc3000 && a < 0xfffc3100:
		m.adc.write(a&0xff, v)
		if m.Unknown != nil {
			m.Unknown(true, a, v, m.CPU.R[15])
		}
		return
	case a >= 0xfffc4000 && a < 0xfffc4100:
		m.tm.write(a&0xff, v)
		if m.Unknown != nil {
			m.Unknown(true, a, v, m.CPU.R[15])
		}
		m.updateIRQ()
		return
	case a >= 0xfffdb000 && a < 0xfffe0000 && a&0xfff < 0x10:
		m.gpioWrite(a, v)
		if m.GPIOWrite != nil {
			m.GPIOWrite(a, v, m.CPU.R[15])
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

// ClocksPerInsn is the system clocks an instruction is taken to cost.
const clocksPerInsn = 2

// InsnHz is the instructions run in a second.
const InsnHz = SysClk / clocksPerInsn

// Run runs about n instructions.
func (m *Color) Run(n int) {
	for n > 0 {
		k := 256
		if k > n {
			k = n
		}
		r := m.CPU.Run(k)
		if r <= 0 {
			r = k // halted: time still passes
		}
		m.Insns += uint64(r)
		n -= r
		m.tm.advance(uint64(r) * clocksPerInsn)
		m.soundAdvance(uint64(r) * clocksPerInsn)
		m.snd.inner.finish(m.snd.clk)
		m.snd.cart.finish(m.snd.clk)
		m.updateIRQ()
	}
}

func (m *Color) updateIRQ() {
	m.vic.raw = m.vic.raw&^0x70 | m.tm.pending()
	m.CPU.IRQLine = m.vic.irqLine()
	m.CPU.FIQLine = m.vic.fiq() != 0
}

var _ = binary.LittleEndian
var _ = fmt.Sprint
