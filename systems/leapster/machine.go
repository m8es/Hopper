// Package leapster is LeapFrog's Leapster (2003): an ARCtangent-A5 with
// the BaseROM at 0x40000000, the cartridge at 0x80000000 and RAM below,
// a 160x160 colour LCD, sound and a touch screen. Its hardware is worked
// out from what the BaseROM does; unknown registers are recorded.
package leapster

import (
	"encoding/binary"
	"errors"

	"leapemu/core/arc"
)

// Machine is a Leapster.
type Machine struct {
	CPU  *arc.CPU
	BIOS []byte
	Cart []byte
	RAM  []byte // 0x02000000-0x03FFFFFF (sized generously until known)
	DRAM []byte // 0x3C000000: 2 MB

	IO map[uint32]uint32 // registers as last written

	// Seen counts unknown accesses (address | 1<<31 for writes).
	Seen map[uint32]int
	// Trace, if set, sees every access outside ROM and RAM.
	Trace func(write bool, a, v uint32, size int)

	timers    [2]cmpTimer
	timerAt   uint64 // CPU cycle of the next timer match (0: none)
	tickLoad  uint32
	tickAt    uint64
	tickFired bool
	tickCtl   uint32 // the tick's control register
	tickDue   uint64 // CPU cycle at which the tick wraps (0: never)

	next uint64 // CPU cycle of the earliest device event (0: none)

	// Frame is the picture last sent to the LCD (0xRRGGBB, 160x160).
	Frame      []uint32
	FrameCount int
	lcdBusy    bool
	lcdAt      uint64

	snd sound

	// Buttons are the GPIO input bits (at 0x0180004C) held low by
	// pressed buttons.
	Buttons uint32

	// Console collects what is sent out of the serial ports (debug text).
	Console []byte

	// EEPROM is the save memory behind the serial controller
	// (0x01800030); nil until first written: erased (0xFF).
	EEPROM []byte
}

// Step runs one instruction and the devices.
func (m *Machine) Step() int {
	n := m.CPU.Step()
	if m.next != 0 && m.CPU.Cycles >= m.next {
		m.events()
	}
	return n
}

// events runs the devices whose time has come and works out the next.
func (m *Machine) events() {
	now := m.CPU.Cycles
	if m.tickDue != 0 && now >= m.tickDue {
		m.updateTick()
	}
	if m.lcdBusy && now >= m.lcdAt {
		m.updateLCD()
	}
	if m.snd.next != 0 && now >= m.snd.next {
		m.updateSound()
	}
	if m.timerAt != 0 && now >= m.timerAt {
		m.updateTimers()
	}
	m.plan()
}

// plan works out the next device event.
func (m *Machine) plan() {
	m.tickDue = 0
	if m.tickCtl&3 == 3 && !m.tickFired {
		m.tickDue = (m.tickAt + uint64(0x1000000-m.tickLoad)) * cpuPerTick
	}
	next := uint64(0)
	for _, t := range [...]uint64{m.tickDue, m.timerAt, m.snd.next} {
		if t != 0 && (next == 0 || t < next) {
			next = t
		}
	}
	if m.lcdBusy && (next == 0 || m.lcdAt < next) {
		next = m.lcdAt
	}
	m.next = next
}

const (
	ramBase  = 0x02000000
	ramSize  = 0x02000000
	biosBase = 0x40000000
	dramBase = 0x3C000000
	dramSize = 0x00200000
	cartBase = 0x80000000
)

// New makes a Leapster from its BaseROM and a cartridge (may be nil).
func New(bios, cart []byte) (*Machine, error) {
	if len(bios) < 0x1000 {
		return nil, errors.New("not a Leapster BaseROM")
	}
	m := &Machine{BIOS: bios, Cart: cart, RAM: make([]byte, ramSize), DRAM: make([]byte, dramSize), IO: map[uint32]uint32{}, Seen: map[uint32]int{}}
	m.timers = [2]cmpTimer{{base: timerBase, irq: 30}, {base: timer2, irq: 26}}
	m.CPU = arc.New(m)
	m.CPU.Reset()
	return m, nil
}

func (m *Machine) mem(a uint32, n int) []byte {
	switch {
	case a >= biosBase && a < biosBase+uint32(len(m.BIOS)):
		o := a - biosBase
		if int(o)+n <= len(m.BIOS) {
			return m.BIOS[o:]
		}
	case a < uint32(len(m.BIOS)) && a < 0x100000: // the reset mirror at 0
		if int(a)+n <= len(m.BIOS) {
			return m.BIOS[a:]
		}
	case a >= ramBase && a < ramBase+ramSize:
		o := a - ramBase
		if int(o)+n <= len(m.RAM) {
			return m.RAM[o:]
		}
	case a >= dramBase && a < dramBase+dramSize:
		o := a - dramBase
		if int(o)+n <= len(m.DRAM) {
			return m.DRAM[o:]
		}
	case a >= cartBase && m.Cart != nil && a < cartBase+uint32(len(m.Cart)):
		o := a - cartBase
		if int(o)+n <= len(m.Cart) {
			return m.Cart[o:]
		}
	}
	return nil
}

func (m *Machine) Read8(a uint32) uint8 {
	if b := m.mem(a, 1); b != nil {
		return b[0]
	}
	return uint8(m.ioRead(a, 1))
}

func (m *Machine) Read16(a uint32) uint16 {
	if b := m.mem(a, 2); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return uint16(m.ioRead(a, 2))
}

func (m *Machine) Read32(a uint32) uint32 {
	if b := m.mem(a, 4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return m.ioRead(a, 4)
}

func (m *Machine) writable(a uint32) bool { return a >= ramBase && a < ramBase+ramSize }

func (m *Machine) dram(a uint32, n uint32) []byte {
	if a >= dramBase && a+n <= dramBase+dramSize {
		return m.DRAM[a-dramBase:]
	}
	return nil
}

func (m *Machine) Write8(a uint32, v uint8) {
	if d := m.dram(a, 1); d != nil {
		d[0] = v
		return
	}
	if m.writable(a) {
		m.RAM[a-ramBase] = v
		return
	}
	m.ioWrite(a, uint32(v), 1)
}

func (m *Machine) Write16(a uint32, v uint16) {
	if d := m.dram(a, 2); d != nil {
		binary.LittleEndian.PutUint16(d, v)
		return
	}
	if m.writable(a) && a+1 < ramBase+ramSize {
		binary.LittleEndian.PutUint16(m.RAM[a-ramBase:], v)
		return
	}
	m.ioWrite(a, uint32(v), 2)
}

func (m *Machine) Write32(a uint32, v uint32) {
	if d := m.dram(a, 4); d != nil {
		binary.LittleEndian.PutUint32(d, v)
		return
	}
	if m.writable(a) && a+3 < ramBase+ramSize {
		binary.LittleEndian.PutUint32(m.RAM[a-ramBase:], v)
		return
	}
	m.ioWrite(a, v, 4)
}

// Clocks: the processor runs at 96 MHz, the timers at 16 MHz.
const (
	CPUHz      = 96000000
	TimerHz    = 16000000
	cpuPerTick = CPUHz / TimerHz
)

// The compare timers (timers.go).
const (
	timerBase = 0x0180D800
	timer2    = 0x0180D400
)

// GPIO input pins and the two UARTs (data at +0x10, status at +0x14:
// bit 5 receive empty, bit 7 ready to send).
const (
	blk80   = 0x01800080 // unknown block: the BIOS waits for bit 8 of +0x28
	gpioIn2 = 0x0180004C // the buttons (polled on the tick)
	gpioIn  = 0x01809004
	uartIRQ = 27
	uartA   = 0x0180D500
	uartB   = 0x0180D600
)

// The system tick: a 24-bit up-counter at 0x0180D084 (control at +4: bit
// 0 runs it, bit 1 lets it interrupt) that raises line 25 when it wraps.
const (
	tickCount = 0x0180D084
	tickCtrl  = 0x0180D088
	tickIRQ   = 25
)

func (m *Machine) ticks() uint64 { return m.CPU.Cycles / cpuPerTick }

// tickValue is the tick counter now.
func (m *Machine) tickValue() uint32 {
	if m.tickCtl&1 == 0 {
		return m.tickLoad
	}
	return uint32(uint64(m.tickLoad)+m.ticks()-m.tickAt) & 0xFFFFFF
}

// updateTick raises the tick interrupt when the counter has wrapped.
func (m *Machine) updateTick() {
	if m.tickCtl&3 != 3 {
		return
	}
	if m.ticks()-m.tickAt >= uint64(0x1000000-m.tickLoad) && !m.tickFired {
		m.tickFired = true
		m.CPU.Raise(tickIRQ, true)
	}
}

func (m *Machine) ioRead(a uint32, size int) uint32 {
	v := m.ioValue(a)
	m.Seen[a]++
	if m.Trace != nil {
		m.Trace(false, a, v, size)
	}
	return v
}

func (m *Machine) ioValue(a uint32) uint32 {
	if t := m.timerFor(a); t != nil {
		return m.timerRead(t, a)
	}
	switch a {
	case tickCount:
		return m.tickValue()
	case gpioIn:
		// inputs idle high (pulled up); bit 26 low: a cartridge is in
		v := uint32(0xFFFFFFFF)
		if m.Cart != nil {
			v &^= 1 << 26
		}
		return v
	case uartA + 0x14, uartB + 0x14:
		return 0xE0 // receive empty, transmitter empty and ready
	case 0x01800010, 0x01800014:
		return 0 // delay counters: already run down
	case gpioIn2:
		// GPIO inputs, idle high: the buttons pull theirs low (Buttons),
		// and bit 11 low asks the cartridge to power down (the power
		// switch, or a low battery)
		return 0xFFFFFFFF &^ m.Buttons
	case blk80 + 0x28:
		return m.IO[a] | 0x100 // ready
	}
	return m.IO[a]
}

func (m *Machine) ioWrite(a, v uint32, size int) {
	m.ioStore(a, v, size)
	m.plan()
}

func (m *Machine) ioStore(a, v uint32, size int) {
	if t := m.timerFor(a); t != nil {
		m.timerWrite(t, a, v)
	}
	switch a {
	case tickCount:
		m.tickLoad, m.tickAt, m.tickFired = v&0xFFFFFF, m.ticks(), false
	case sndCmd:
		m.soundCommand(v)
	case uartA + 0x10, uartB + 0x10:
		if len(m.Console) < 1<<20 {
			m.Console = append(m.Console, byte(v))
		}
	case uartA + 0x14, uartB + 0x14:
		// bit 6 asks for an interrupt while the transmitter is empty,
		// which here it always is
		m.IO[a] = v
		m.CPU.Raise(uartIRQ, m.IO[uartA+0x14]&0x40 != 0 || m.IO[uartB+0x14]&0x40 != 0)
	case blk80:
		m.IO[a] &^= v // write 1 to clear
		if v&(1<<16) != 0 {
			m.CPU.Raise(sndDoneIRQ, false)
		}
		if v&(1<<18) != 0 {
			m.CPU.Raise(sndCmdIRQ, false)
		}
		if v&(1<<14) != 0 {
			m.CPU.Raise(lcdIRQ, false)
		}
		m.Seen[a|1<<31]++
		if m.Trace != nil {
			m.Trace(true, a, v, size)
		}
		return
	case lcdDMA:
		if v&1 != 0 {
			m.IO[a] = v
			m.startLCDDMA()
		}
	case lcdDMA + 0x18:
		m.IO[a] = 0
		m.CPU.Raise(lcdIRQ, false)
		m.Seen[a|1<<31]++
		if m.Trace != nil {
			m.Trace(true, a, v, size)
		}
		return
	case 0x01800034:
		if v != 0 {
			m.serialTransfer()
		}
	case tickCtrl:
		if v&1 != 0 && m.tickCtl&1 == 0 {
			m.tickAt = m.ticks()
		}
		m.tickCtl = v
		m.CPU.Raise(tickIRQ, false) // writing the control acknowledges
		if m.tickFired {
			// the counter carried on past its wrap: keep counting from there
			m.tickLoad, m.tickAt, m.tickFired = m.tickValue(), m.ticks(), false
		}
	}
	m.IO[a] = v
	m.Seen[a|1<<31]++
	if m.Trace != nil {
		m.Trace(true, a, v, size)
	}
}

// The serial controller at 0x01800030 talks to the save EEPROM:
//
//	+0x30 command: the byte address in bits 16 up, the data byte to
//	      write in bits 0-7, device and length bits in 8-15
//	+0x34 start (the BaseROM writes 1 to read, 2 to write)
//	+0x38 the byte read
//	+0x3C mode: 3 read, 2 write
//
// Bit 7 of the pending register at 0x01800080 says the transfer is done.
const eepromSize = 0x10000

func (m *Machine) serialTransfer() {
	cmd := m.IO[0x01800030]
	a := (cmd >> 16) % eepromSize
	if m.IO[0x0180003C] == 2 {
		if m.EEPROM == nil {
			m.EEPROM = make([]byte, eepromSize)
			for i := range m.EEPROM {
				m.EEPROM[i] = 0xFF
			}
		}
		m.EEPROM[a] = byte(cmd)
	} else {
		v := uint32(0xFF)
		if m.EEPROM != nil {
			v = uint32(m.EEPROM[a])
		}
		m.IO[0x01800038] = v
	}
	m.IO[blk80] |= 0x80 // done at once
}

// FrameCycles is one 60th of a second of the processor.
const FrameCycles = CPUHz / 60

// RunFrame runs the machine for a 60th of a second.
func (m *Machine) RunFrame() {
	end := m.CPU.Cycles + FrameCycles
	for m.CPU.Cycles < end {
		if m.CPU.Sleeping && m.CPU.Pending == 0 {
			// asleep until the next device event
			to := end
			if m.next != 0 && m.next < to {
				to = m.next
			}
			if to > m.CPU.Cycles+4 {
				m.CPU.Skip(uint32(to - m.CPU.Cycles))
				if m.next != 0 && m.CPU.Cycles >= m.next {
					m.events()
				}
				continue
			}
		}
		m.Step()
	}
}

// CodeAt lets the processor fetch instructions straight from memory.
func (m *Machine) CodeAt(a uint32) ([]byte, uint32) {
	switch {
	case a >= cartBase && a-cartBase < uint32(len(m.Cart)):
		return m.Cart, cartBase
	case a >= biosBase && a-biosBase < uint32(len(m.BIOS)):
		return m.BIOS, biosBase
	case a >= dramBase && a-dramBase < dramSize:
		return m.DRAM, dramBase
	case a >= ramBase && a-ramBase < ramSize:
		return m.RAM, ramBase
	case a < uint32(len(m.BIOS)) && a < 0x100000:
		return m.BIOS[:min(len(m.BIOS), 0x100000)], 0
	}
	return nil, 0
}
