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

	cb        []byte // the speech codebook in BIOS
	cbChecked bool

	cartTargets, biosTargets []uint32 // see tableTargets

	changes  uint64            // stores that changed memory, and device writes (see idle)
	clocks   uint64            // reads of the counters that run with time (see idle)
	idleMiss uint              // idle's looks in a row that found the processor busy
	watching bool              // idle is watching a pass round a loop
	watched  map[uint32]uint32 // plain registers written in it, with their values before

	regs  [0x10000]uint32    // 0x01800000-0x0180FFFF as last written (by byte address)
	other map[uint32]*uint32 // registers elsewhere

	// Seen, if set, counts register accesses (address | 1<<31 for
	// writes).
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

	next     uint64 // CPU cycle of the earliest device event (0: none)
	frameEnd uint64

	// Frame is the picture last sent to the LCD (0xRRGGBB, 160x160).
	Frame      []uint32
	FrameCount int
	lcdBusy    bool
	lcdAt      uint64

	snd sound
	adc adc

	// Pen is where the stylus is.
	Pen Pen

	// TouchProbe, if set, gives the touch channel's reading for the panel
	// lines the BaseROM drives (output enables and levels of GPIO bits
	// 20-23).
	TouchProbe func(oe, level uint32) uint16

	// Buttons are the GPIO input bits (at 0x0180004C) held low by
	// pressed buttons.
	Buttons uint32

	// Console collects what is sent out of the serial ports (debug text).
	Console []byte

	// EEPROM is the cartridge's save memory behind the serial controller
	// (0x01800030); nil until first written: erased (0xFF).
	EEPROM []byte
	// ConsoleEEPROM is the console's own save memory (device bits 0x06
	// set): the touch calibration and the first-time set-up. Nil until
	// first written: DefaultEEPROM.
	ConsoleEEPROM []byte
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
	if m.adc.at != 0 && now >= m.adc.at {
		m.updateADC()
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
	for _, t := range [...]uint64{m.tickDue, m.timerAt, m.snd.next, m.adc.at} {
		if t != 0 && (next == 0 || t < next) {
			next = t
		}
	}
	if m.lcdBusy && (next == 0 || m.lcdAt < next) {
		next = m.lcdAt
	}
	m.next = next
	if next != 0 && next < m.CPU.Limit {
		m.CPU.Limit = next // stop Run in time for it
	}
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
	m := &Machine{BIOS: bios, Cart: cart, RAM: make([]byte, ramSize), DRAM: make([]byte, dramSize), other: map[uint32]*uint32{}}
	m.timers = [2]cmpTimer{{base: timerBase, irq: 30}, {base: timer2, irq: 26}}
	m.CPU = arc.New(m)
	// loads and stores in DRAM, and loads from the ROMs, skip the bus
	m.CPU.FastRAM(dramBase, m.DRAM, &m.changes)
	m.CPU.FastROM(biosBase, m.BIOS)
	if len(cart) > 0 {
		m.CPU.FastROM(cartBase, cart)
	}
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

// put16 and put32 store into memory, counting the stores that change it
// (see idle).
func (m *Machine) put16(d []byte, v uint16) {
	if binary.LittleEndian.Uint16(d) != v {
		binary.LittleEndian.PutUint16(d, v)
		m.changes++
	}
}

func (m *Machine) put32(d []byte, v uint32) {
	if binary.LittleEndian.Uint32(d) != v {
		binary.LittleEndian.PutUint32(d, v)
		m.changes++
	}
}

func (m *Machine) Write8(a uint32, v uint8) {
	if d := m.dram(a, 1); d != nil {
		if d[0] != v {
			d[0] = v
			m.changes++
		}
		return
	}
	if m.writable(a) {
		if m.RAM[a-ramBase] != v {
			m.RAM[a-ramBase] = v
			m.changes++
		}
		return
	}
	m.ioWrite(a, uint32(v), 1)
}

func (m *Machine) Write16(a uint32, v uint16) {
	if d := m.dram(a, 2); d != nil {
		m.put16(d, v)
		return
	}
	if m.writable(a) && a+1 < ramBase+ramSize {
		m.put16(m.RAM[a-ramBase:], v)
		return
	}
	m.ioWrite(a, uint32(v), 2)
}

func (m *Machine) Write32(a uint32, v uint32) {
	if d := m.dram(a, 4); d != nil {
		m.put32(d, v)
		return
	}
	if m.writable(a) && a+3 < ramBase+ramSize {
		m.put32(m.RAM[a-ramBase:], v)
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
	blk80   = 0x01800080 // the pending register (write 1 to clear); enables at +4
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
	m.clocks++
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
	if m.Seen != nil {
		m.Seen[a]++
	}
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
	case adcState:
		if len(m.adc.fifo) == 0 {
			return *m.reg(a) | 0x100 // FIFO empty
		}
		return *m.reg(a) &^ 0x100
	case adcFIFO:
		return m.adcPop()
	}
	return (*m.reg(a))
}

func (m *Machine) ioWrite(a, v uint32, size int) {
	if m.watching && m.plainReg(a) {
		// a register with no side effects: idle looks at its value
		// after the pass, not at the write
		if _, seen := m.watched[a]; !seen {
			m.watched[a] = *m.reg(a)
		}
	} else {
		m.changes++
	}
	m.ioStore(a, v, size)
	m.plan()
}

// plainReg reports whether writing register a only stores the value (no
// device acts on the write itself). The games' event loops toggle one
// such register (0x01809008) on every pass.
func (m *Machine) plainReg(a uint32) bool {
	if m.timerFor(a) != nil {
		return false
	}
	switch a {
	case tickCount, sndCmd, adcBase, adcBase + 4, adcBase + 8, adcBase + 12,
		uartA + 0x10, uartB + 0x10, uartA + 0x14, uartB + 0x14, blk80,
		lcdDMA, lcdDMA + 0x18, 0x01800034, tickCtrl:
		return false
	}
	return true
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
	case adcBase, adcBase + 4, adcBase + 8, adcBase + 12:
		*m.reg(a) = v
		m.adcWrite(int(a-adcBase)/4, v)
	case uartA + 0x10, uartB + 0x10:
		if len(m.Console) < 1<<20 {
			m.Console = append(m.Console, byte(v))
		}
	case uartA + 0x14, uartB + 0x14:
		// bit 6 asks for an interrupt while the transmitter is empty,
		// which here it always is
		(*m.reg(a)) = v
		m.CPU.Raise(uartIRQ, (*m.reg(uartA + 0x14))&0x40 != 0 || (*m.reg(uartB + 0x14))&0x40 != 0)
	case blk80:
		(*m.reg(a)) &^= v // write 1 to clear
		if v&(1<<16) != 0 {
			m.CPU.Raise(sndDoneIRQ, false)
		}
		if v&(1<<18) != 0 {
			m.CPU.Raise(sndCmdIRQ, false)
		}
		if v&(1<<14) != 0 {
			m.CPU.Raise(lcdIRQ, false)
		}
		if v&(1<<8) != 0 && len(m.adc.fifo) == 0 {
			m.CPU.Raise(adcIRQ, false)
		}
		if m.Seen != nil {
			m.Seen[a|1<<31]++
		}
		if m.Trace != nil {
			m.Trace(true, a, v, size)
		}
		return
	case lcdDMA:
		if v&1 != 0 {
			(*m.reg(a)) = v
			m.startLCDDMA()
		}
	case lcdDMA + 0x18:
		(*m.reg(a)) = 0
		m.CPU.Raise(lcdIRQ, false)
		if m.Seen != nil {
			m.Seen[a|1<<31]++
		}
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
	(*m.reg(a)) = v
	if m.Seen != nil {
		m.Seen[a|1<<31]++
	}
	if m.Trace != nil {
		m.Trace(true, a, v, size)
	}
}

// The serial controller at 0x01800030 talks to the save EEPROM:
//
//	+0x30 command: the byte address in bits 16 up, the data byte to
//	      write in bits 0-7, device bits in 8-15 (0x26 the console's
//	      chip, which the BaseROM uses; 0x20 the cartridge's)
//	+0x34 start (the BaseROM writes 1 to read, 2 to write)
//	+0x38 the byte read
//	+0x3C mode: 3 read, 2 write
//
// Bit 7 of the pending register at 0x01800080 says the transfer is done.
const eepromSize = 0x10000

func (m *Machine) serialTransfer() {
	cmd := *m.reg(0x01800030)
	a := (cmd >> 16) % eepromSize
	console := cmd>>8&0x06 == 0x06
	if *m.reg(0x0180003C) == 2 {
		if console {
			if m.ConsoleEEPROM == nil {
				m.ConsoleEEPROM = DefaultEEPROM()
			}
			m.ConsoleEEPROM[a] = byte(cmd)
		} else {
			if m.EEPROM == nil {
				m.EEPROM = BlankEEPROM()
			}
			m.EEPROM[a] = byte(cmd)
		}
	} else {
		v := byte(0xFF)
		switch {
		case console && m.ConsoleEEPROM != nil:
			v = m.ConsoleEEPROM[a]
		case console:
			v = defaultEEPROM[a]
		case m.EEPROM != nil:
			v = m.EEPROM[a]
		}
		*m.reg(0x01800038) = uint32(v)
	}
	*m.reg(blk80) |= 0x80 // done at once
}

// BlankEEPROM is an erased cartridge save memory.
func BlankEEPROM() []byte {
	e := make([]byte, eepromSize)
	for i := range e {
		e[i] = 0xFF
	}
	return e
}

// EEPROMSize is the size of each save memory.
const EEPROMSize = eepromSize

// DefaultEEPROM is the console's save memory once it has been set up:
// erased, but for the touch screen's calibration, which the BaseROM keeps
// at 0 and again at 48 (40 bytes and a check byte, the complement of
// their sum). Without it the BaseROM ignores the stylus.
func DefaultEEPROM() []byte {
	return append([]byte(nil), defaultEEPROM...)
}

// FixCalibration puts the default touch calibration into a save EEPROM
// that has no valid one (as early Hopper builds wrote them).
func FixCalibration(e []byte) {
	if len(e) < 96 {
		return
	}
	ok := func(at int) bool {
		var sum byte
		for _, b := range e[at : at+40] {
			sum += b
		}
		return e[at+40] == ^sum
	}
	if !ok(0) && !ok(48) {
		copy(e[:96], defaultEEPROM[:96])
	}
}

var defaultEEPROM = func() []byte {
	e := make([]byte, eepromSize)
	for i := range e {
		e[i] = 0xFF
	}
	// screen X = (A*x + B*y + C) / det for the readings x, y (halved):
	// touchRaw puts the screen's 0..159 at 64..1984, so 32..992 halved
	cal := make([]byte, 40)
	binary.LittleEndian.PutUint16(cal[4:], LCDWidth)
	binary.LittleEndian.PutUint16(cal[6:], LCDHeight)
	for i, v := range []int32{960, 159, 0, -32 * 159, 0, 159, -32 * 159} {
		binary.LittleEndian.PutUint32(cal[8+4*i:], uint32(v))
	}
	binary.LittleEndian.PutUint16(cal[36:], 1)
	var sum byte
	for _, b := range cal {
		sum += b
	}
	for _, at := range []int{0, 48} {
		copy(e[at:], cal)
		e[at+40] = ^sum
	}
	return e
}()

// FrameCycles is one 60th of a second of the processor.
const FrameCycles = CPUHz / 60

// RunFrame runs the machine for a 60th of a second.
func (m *Machine) RunFrame() {
	end := m.CPU.Cycles + FrameCycles
	m.frameEnd = end
	for m.CPU.Cycles < end {
		if m.next != 0 && m.CPU.Cycles >= m.next {
			m.events()
			continue
		}
		until := end
		if m.next != 0 && m.next < end {
			until = m.next
		}
		m.CPU.Limit = min(until, m.CPU.Cycles+idleChunk<<min(m.idleMiss, 4))
		before := m.CPU.Cycles
		m.CPU.Run()
		switch {
		case m.CPU.Cycles == before && m.CPU.Cycles < m.CPU.Limit:
			// asleep (or halted) until the next device event
			m.CPU.Skip(uint32(until - m.CPU.Cycles))
		case m.CPU.Cycles < until:
			m.idle(until)
		}
	}
}

// idleChunk is how long the processor runs before idle looks at it.
const idleChunk = 2000

// idle lets the time up to until pass if the processor is spinning: if one
// more pass round the loop it is in brings it back to the same place with
// the same registers and flags, having changed no memory and written to no
// device, it will go round the same way until an interrupt (or a device
// event) changes something. (A loop that reads a counter, or counts, comes
// back with different registers.) The games' frameworks poll for events
// in such loops, spending most of the processor's time. A loop that reads
// a counter running with time is not idle even if it comes back the same:
// the tick counter moves only every six processor cycles, so a short pass
// can read the same count twice, and skipping ahead then overshoots the
// moment it waits for by up to a whole tick period (Cosmic Math's Flash
// player then broke off drawing and tripped its raster assertion).
func (m *Machine) idle(until uint64) {
	c := m.CPU
	pc, r, st, ch, ck := c.PC, c.R, c.Status32, m.changes, m.clocks
	if m.watched == nil {
		m.watched = map[uint32]uint32{}
	}
	clear(m.watched)
	m.watching = true
	for range idleSteps {
		c.Step()
		if c.PC == pc {
			break
		}
	}
	m.watching = false
	same := true // plain registers written in the pass are back as they were
	for a, v := range m.watched {
		if *m.reg(a) != v {
			same = false
			m.changes++
		}
	}
	if same && c.PC == pc && c.R == r && c.Status32 == st && m.changes == ch && m.clocks == ck && c.Cycles < until {
		c.Skip(uint32(until - c.Cycles))
		m.idleMiss = 0
	} else {
		m.idleMiss++ // busy: look less often (up to every 32000 cycles)
	}
}

// idleSteps bounds the loops idle recognizes.
const idleSteps = 400

// CodeAt lets the processor fetch instructions straight from memory.
func (m *Machine) CodeAt(a uint32) ([]byte, uint32, bool) {
	switch {
	case a >= cartBase && a-cartBase < uint32(len(m.Cart)):
		return m.Cart, cartBase, true
	case a >= biosBase && a-biosBase < uint32(len(m.BIOS)):
		return m.BIOS, biosBase, true
	case a >= dramBase && a-dramBase < dramSize:
		return m.DRAM, dramBase, false
	case a >= ramBase && a-ramBase < ramSize:
		return m.RAM, ramBase, false
	case a < uint32(len(m.BIOS)) && a < 0x100000:
		return m.BIOS[:min(len(m.BIOS), 0x100000)], 0, true
	}
	return nil, 0, false
}

// reg is the register at a (as last written).
func (m *Machine) reg(a uint32) *uint32 {
	if o := a - 0x01800000; o < uint32(len(m.regs)) {
		return &m.regs[o]
	}
	p := m.other[a]
	if p == nil {
		p = new(uint32)
		m.other[a] = p
	}
	return p
}

// regMap lists the registers that are not 0 (for save states).
func (m *Machine) regMap() map[uint32]uint32 {
	r := map[uint32]uint32{}
	for i, v := range m.regs {
		if v != 0 {
			r[0x01800000+uint32(i)] = v
		}
	}
	for a, p := range m.other {
		if *p != 0 {
			r[a] = *p
		}
	}
	return r
}
