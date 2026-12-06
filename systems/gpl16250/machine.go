package gpl16250

import (
	"errors"
	"fmt"
)

// Model tells the MobiGo generations apart.
type Model int

const (
	MobiGo2 Model = iota // internal ROM + SPI NOR + NAND
	MobiGo1              // external 8 MiB NOR
)

// Machine is a complete MobiGo.
type Machine struct {
	Bus   *Bus
	CPU   *CPU
	Video *Video
	Audio *Audio
	Model Model

	clockGen uint64
	segClock uint64
	wait     struct { // a TV game's wait loop as last seen
		pc            uint32
		regs          [16]uint32
		writes, reads uint64
	}
}

// Firmware is the set of images a machine boots from.
type Firmware struct {
	InternalROM []byte // MobiGo 2: 128 KiB
	SPI         []byte // MobiGo 2: 2 MiB
	NAND        []byte // MobiGo 2: 132 MiB (with spare areas)
	BoardROM    []byte // MobiGo 1: 2 or 8 MiB NOR
	Cart        []byte // optional cartridge
}

func bytesToWords(b []byte) []uint16 {
	w := make([]uint16, len(b)/2)
	for i := range w {
		w[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return w
}

// New builds a machine from firmware images and powers it on.
func New(fw Firmware) (*Machine, error) {
	b := NewBus()
	m := &Machine{Bus: b}
	if len(fw.BoardROM) != 0 {
		if len(fw.BoardROM) != 0x200000 && len(fw.BoardROM) != 0x800000 {
			return nil, errors.New("the MobiGo 1 ROM must be 2 MiB or 8 MiB")
		}
		m.Model = MobiGo1
		b.BoardROM = bytesToWords(fw.BoardROM)
	} else {
		if len(fw.InternalROM) != 0x20000 {
			return nil, fmt.Errorf("the internal ROM must be 128 KiB (it is %d bytes)", len(fw.InternalROM))
		}
		if len(fw.SPI) == 0 && len(fw.NAND) != 138412032 && len(fw.NAND)%528 == 0 {
			// a TV game on a small-page NAND (JAKKS' later games): the
			// boot ROM loads the game from the flash
			m.Model = MobiGo2
			b.InternalROM = bytesToWords(fw.InternalROM)
			b.NAND.Bytes = fw.NAND
			b.NAND.Small = 1
			b.TV = 1
			// 32 MB of SDRAM (chip select 1 is set up 16M words long);
			// Star Wars and the Disney Ultimotion game use it all
			b.SDRAM = make([]uint16, 4*sdramWords)
			for i := range b.SDRAM {
				b.SDRAM[i] = 0xffff
			}
			goto built
		}
		if len(fw.SPI) != 0x200000 {
			return nil, fmt.Errorf("the SPI image must be 2 MiB (it is %d bytes)", len(fw.SPI))
		}
		if len(fw.NAND) != 138412032 {
			return nil, fmt.Errorf("the NAND image must be 132 MiB (it is %d bytes)", len(fw.NAND))
		}
		b.InternalROM = bytesToWords(fw.InternalROM)
		b.SPI.Bytes = fw.SPI
		b.NAND.Bytes = fw.NAND
	}
built:
	if len(fw.Cart) != 0 {
		b.CartMem = bytesToWords(fw.Cart)
	}
	m.CPU = newCPU(b)
	m.Video = newVideo()
	m.Audio = newAudio()
	m.CPU.ResetCore(uint32(b.Read(0x00fff7)))
	m.segClock = b.SystemClockHz()
	m.clockGen = b.ClockChangeGeneration
	return m, nil
}

// Step runs one instruction and the work that follows it.
func (m *Machine) Step() {
	defer m.CPU.catch()
	m.step()
}

// RunCycles runs until the bus clock has advanced by at least n cycles (or the
// processor stops).
func (m *Machine) RunCycles(n uint64) {
	defer m.CPU.catch()
	end := m.Bus.Cycles + n
	c := m.CPU
	for !c.Halted && m.Bus.Cycles < end {
		before := m.Bus.Cycles
		pc := c.LPC()
		m.step()
		if m.Bus.Cycles < before { // a system reset restarts the count
			end = m.Bus.Cycles + n/4
		}
		if to := c.LPC(); to < pc && pc-to < 32 && !NoIdleSkip {
			if pc-to < 16 {
				m.idleSkip(to, end)
			}
			if m.Bus.TV != 0 {
				m.waitLoop(to, end)
			}
		}
	}
}

// waitLoop recognises a TV game waiting for an interrupt: a short loop
// that comes round to pc again with every register the same, having
// written nothing and read no device register, cannot change anything
// until an interrupt or another event, so the clock goes to the next one.
func (m *Machine) waitLoop(pc uint32, end uint64) {
	c, b := m.CPU, m.Bus
	w := &m.wait
	if w.pc != pc || w.regs != c.R || w.writes != b.writes || w.reads != b.mmioReads {
		w.pc, w.regs, w.writes, w.reads = pc, c.R, b.writes, b.mmioReads
		return
	}
	b.updatePeriodicEvents(false)
	to := end
	if t := b.nextPeriodicEventCycles; t != 0 && t < to {
		to = t
	}
	if t := m.Audio.NextMixCycle; t > b.Cycles && t < to {
		to = t
	}
	if b.PPUGoPending && b.PPUGoDueCycles > b.Cycles && b.PPUGoDueCycles < to {
		to = b.PPUGoDueCycles
	}
	if to > b.Cycles {
		b.Cycles = to
	}
	w.pc = 0 // look again from the next round
}

// NoIdleSkip turns idle-loop skipping off (to compare against).
var NoIdleSkip bool

// idleLoop is the MobiGo firmware's wait for an interrupt: it reads a
// 32-bit counter in RAM until an interrupt handler makes it non-zero.
//
//	R4 = #addr; DS = 0; R3 = D:[R4++]; R4 = D:[R4]
//	CMP R4,#0; JNE out; CMP R3,#0; JE loop
var idleLoop = [...]uint16{0x990c, 0, 0xfe00, 0x96f4, 0x98e4, 0x4840, 0x4e02, 0x4640, 0x5e49}

// idleSkip is called when the processor jumps back to pc. If pc starts the
// idle loop and the counter it waits on is still zero, nothing can change
// until the next timer, sound or picture event, so the clock goes straight
// there (or to end) instead of running the loop thousands of times.
func (m *Machine) idleSkip(pc uint32, end uint64) {
	b := m.Bus
	if b.ReadCode(pc) != idleLoop[0] {
		return
	}
	for i := 2; i < len(idleLoop); i++ {
		if b.ReadCode(pc+uint32(i)) != idleLoop[i] {
			return
		}
	}
	addr := uint32(b.ReadCode(pc + 1))
	if addr >= 0x2800 || b.Read(addr) != 0 || b.Read(addr+1) != 0 { // RAM only, and still waiting
		return
	}
	b.updatePeriodicEvents(false)
	to := end
	if t := b.nextPeriodicEventCycles; t != 0 && t < to {
		to = t
	}
	if t := m.Audio.NextMixCycle; t > b.Cycles && t < to {
		to = t
	}
	if b.PPUGoPending && b.PPUGoDueCycles > b.Cycles && b.PPUGoDueCycles < to {
		to = b.PPUGoDueCycles
	}
	if to > b.Cycles {
		b.Cycles = to
	}
}

func (m *Machine) step() {
	c, b := m.CPU, m.Bus
	if c.Halted {
		return
	}
	c.step()
	if b.ClockChangeGeneration != m.clockGen {
		// The clock-writing instruction ran under the old clock.
		m.Audio.pump(b, m.segClock)
		m.segClock = b.SystemClockHz()
		m.clockGen = b.ClockChangeGeneration
	} else if b.Cycles >= m.Audio.NextMixCycle {
		m.Audio.pump(b, b.SystemClockHz())
	}
	if b.SystemResetRequested {
		if b.SystemResetPreserveMem {
			b.SystemResetRequested = false
			b.SystemResetPreserveMem = false
		} else {
			b.SystemReset()
			b.applyBoardSettings()
			m.Audio.resetTimeline(b)
		}
		c.ResetCore(uint32(b.Read(0x00fff7)))
		m.segClock = b.SystemClockHz()
		m.clockGen = b.ClockChangeGeneration
		return
	}
	if b.PPUGoPending && b.Cycles >= b.PPUGoDueCycles {
		m.Video.renderPPUToFramebuffer(b)
	}
}

// Asleep reports that the console has switched itself off (power key, or
// the firmware's idle time-out).
func (m *Machine) Asleep() bool { return m.Bus.PoweroffRequested || m.Bus.SleepRequested }

// Wake turns the console back on, as its power key does: a system reset with
// memory and flash kept.
func (m *Machine) Wake() {
	b := m.Bus
	b.SystemReset()
	b.applyBoardSettings()
	m.Audio.resetTimeline(b)
	m.CPU.ResetCore(uint32(b.Read(0x00fff7)))
	m.segClock = b.SystemClockHz()
	m.clockGen = b.ClockChangeGeneration
}
