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
	for !m.CPU.Halted && m.Bus.Cycles < end {
		before := m.Bus.Cycles
		m.step()
		if m.Bus.Cycles < before { // a system reset restarts the count
			end = m.Bus.Cycles + n/4
		}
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
