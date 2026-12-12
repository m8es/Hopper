// Package zippity emulates LeapFrog's Zippity (2009): a TV learning system
// on a GeneralPlus GPL32300A (ARM926), with a 256 MB NAND chip holding its
// BIOS, kernel and a FAT volume, game cartridges that are NAND chips too,
// and wireless "Zip" remotes whose receiver talks over a serial line.
//
// What is known comes from the console's own software (see "Zippity
// progress notes" in the project):
//   - RAM: 64 MB at 0, also seen at 0x20000000; on-chip SRAM 64 KB at
//     0xF8000000.
//   - NAND controller at 0xD0900000 (DMA at +0, the chip interface at
//     +0x140..+0x150). GPIO 0xC0000108 bit 4 picks the cartridge (the
//     kernel sets bits 4-5 to 1 or 3 for it, 0 for the console's chip).
//   - A cartridge is a 64 MB NAND chip with 512-byte pages; a dump holds the
//     pages with their 16 spare bytes, 528 bytes each. Its data is a plain
//     FAT16 volume, page n being sector n: the kernel mounts it as drive b:
//     and loads b:\kernel.bin.
//   - The remotes' receiver sends 4-byte packets on the UART at 0xC0060000
//     (3200 baud, IRQ 14): w0 = b0|b1<<8, w1 = w0^1, the 10 buttons in w0
//     bits 3-7 and 11-15.
//   - The PPU at 0xD0500000 is GeneralPlus's (the InnoTab 2's): Hopper draws
//     it with systems/gpl32900's renderer.
//   - Interrupt controller at 0xD0100000: +0x28 pending number (1-32), +0x30
//     mask (bit 32-n masks IRQ n), +0x38 bit 0 lock.
package zippity

import (
	"strings"

	"leapemu/core/arm"
	"leapemu/systems/gpl32900"
)

const (
	RAMSize  = 64 << 20
	ramAlias = 0x20000000
	sramBase = 0xF8000000
	pageSize = 2112 // the console NAND's page with its spare area
	cartPage = 528  // a cartridge page: 512 bytes and 16 spare

	// IRQ numbers (1-32)
	irqTimer = 9
	irqGE    = 12
	irqUART  = 14
	irqDMA   = 24
	irqPPU   = 27

	// InsPerFrame is how many ARM instructions run in a 60th of a second.
	InsPerFrame = 2000000
	timerHz     = 1000 // the kernel's tick (a guess)
)

// Screen size of the PPU's picture.
const (
	ScreenW = 640
	ScreenH = 480
)

// Machine is the whole console.
type Machine struct {
	CPU  *arm.CPU
	RAM  []byte // 64 MB
	SRAM []byte // 64 KB, just after RAM in mem
	mem  []byte
	NAND []byte // the console's NAND, 2112-byte pages
	Cart []byte // the cartridge: 528-byte pages, or nil
	// NANDDirty is set when the system software changes the console's NAND
	// (it copies a cartridge's files into its own storage).
	NANDDirty  bool
	nandBlocks map[int]bool // console NAND blocks written since start
	remote     uint32       // the remote's buttons held

	regs map[uint32]uint32
	pend uint32 // pending IRQ lines, bit n-1 for IRQ n

	// NAND controller
	ncmd              uint32
	nalo, nahi        uint32
	ncur, ncol, npage int

	dmaStat, geStat, ppuStat uint32
	ppu                      [0x8000 / 4]uint32

	// UART: what the system software printed, and bytes waiting from the
	// remotes' receiver
	Log []byte
	rx  []byte

	// Buttons on the console (port A, bit set = pressed): the cartridge
	// switch is CartIn.
	CartIn  bool
	Buttons uint32

	snd    spu
	frames uint64
	pix    []uint32
	pw, ph int
	render *gpl32900.Machine
}

// New makes a Zippity from its NAND dump (2112-byte pages).
func New(nand []byte) *Machine {
	m := &Machine{mem: make([]byte, RAMSize+0x10000), NAND: nand, regs: map[uint32]uint32{}, nandBlocks: map[int]bool{}}
	m.RAM, m.SRAM = m.mem[:RAMSize:RAMSize], m.mem[RAMSize:]
	m.CPU = arm.New(m.RAM, 0, m)
	m.CPU.RamAlias = ramAlias
	m.CPU.V5 = true
	m.boot()
	return m
}

// boot loads the second-stage loader ("Maestro BIOS", NAND pages 64-127)
// at 0 and starts it, as the first stage does.
func (m *Machine) boot() {
	for p := 0; p < 64; p++ {
		o := (64 + p) * pageSize
		if o+2048 <= len(m.NAND) {
			copy(m.RAM[p*2048:], m.NAND[o:o+2048])
		}
	}
	m.CPU.Jump(0)
}

// UseTranslator turns on the ARM translator; false when it cannot be used.
func (m *Machine) UseTranslator() bool { return m.CPU.EnableJIT() }

// runSlice runs n instructions. Code in the SRAM (the loader that copies a
// cartridge's kernel over the system software) runs an instruction at a
// time, and when it jumps back into RAM every translation is forgotten:
// the code there is new.
func (m *Machine) runSlice(n int) {
	for n > 0 && m.CPU.R[15]>>16 == sramBase>>16 {
		m.CPU.Run(1)
		n--
		if m.CPU.R[15]>>16 != sramBase>>16 {
			m.CPU.JITInvalidate(0, RAMSize)
		}
	}
	if n > 0 {
		m.CPU.Run(n)
	}
}

// InsertCart puts a cartridge in (nil takes it out).
func (m *Machine) InsertCart(c []byte) {
	m.Cart = c
	m.CartIn = c != nil
}

func (m *Machine) imask() uint32 {
	v, ok := m.regs[0xD0100030]
	if !ok {
		return 0xFFFFFFFF
	}
	return v
}

func (m *Machine) irqNum() uint32 {
	if m.regs[0xD0100038]&1 != 0 {
		return 0
	}
	mask := m.imask()
	for n := uint32(1); n <= 32; n++ {
		if m.pend&(1<<(n-1)) != 0 && mask&(1<<(32-n)) == 0 {
			return n
		}
	}
	return 0
}

func (m *Machine) sync() { m.CPU.IRQLine = m.irqNum() != 0 }

func (m *Machine) raise(n uint32) {
	m.pend |= 1 << (n - 1)
	m.sync()
}

func (m *Machine) lower(n uint32) {
	m.pend &^= 1 << (n - 1)
	m.sync()
}

// memAt turns a bus address into an offset in mem (past its end: neither
// RAM nor SRAM).
func memAt(a uint32) uint32 {
	if a>>16 == sramBase>>16 {
		return RAMSize + a&0xFFFF
	}
	if a &^= ramAlias; a < RAMSize {
		return a
	}
	return 0xFFFFFFF0
}

// ramOff translates a bus address in RAM (either view) to an offset, or -1.
func ramOff(a uint32) int {
	a &^= ramAlias
	if a < RAMSize {
		return int(a)
	}
	return -1
}

func (m *Machine) Read(addr uint32, size int) uint32 {
	if addr>>16 == sramBase>>16 {
		o := addr & 0xFFFF
		var v uint32
		for i := 0; i < size; i++ {
			v |= uint32(m.SRAM[(o+uint32(i))&0xFFFF]) << (8 * i)
		}
		return v
	}
	if o := ramOff(addr); o >= 0 && o+size <= RAMSize {
		var v uint32
		for i := 0; i < size; i++ {
			v |= uint32(m.RAM[o+i]) << (8 * i)
		}
		return v
	}
	if addr>>15 == 0xD0500000>>15 {
		return m.ppuRead(addr&0x7FFC) >> (8 * (addr & 3))
	}
	switch addr {
	case 0xD0900140: // NAND: b15 ready
		return m.regs[addr] | 0x8000
	case 0xD0900150:
		return m.nandRead(size)
	case 0xD0900000:
		return m.regs[addr] &^ 1 // DMA never busy
	case 0xC00C0004: // ADC status: conversion done, no overrun
		return m.regs[addr]&^0x30 | 0x8000
	case 0xC00C0008: // battery: well above the low-voltage line
		return 0xA000
	case 0xC0000000: // port A inputs, active low: b4 high = cartridge in
		v := m.regs[addr] | 0xFFEF
		if m.CartIn {
			v |= 0x10
		}
		return v &^ (m.Buttons & 0xFFEF)
	case 0xC0000020: // port B inputs: b5 low would be the factory-test strap
		return m.regs[addr] | 0xFFFF
	case 0xC0000040: // b10: the power button, low when held; held while
		// the BIOS starts (it was pressed to switch the console on)
		if strings.Contains(string(m.Log), "Kernel found") {
			return m.regs[addr] | 0x400
		}
		return m.regs[addr] &^ 0x400
	case 0xC0060010: // UART status: b4 receive FIFO empty, b13 receive interrupt
		v := m.regs[addr] &^ (0x10 | 0x2000 | 0x20)
		if len(m.rx) == 0 {
			v |= 0x10
		} else {
			v |= 0x2000
		}
		return v
	case 0xC0060000:
		if len(m.rx) > 0 {
			c := m.rx[0]
			m.rx = m.rx[1:]
			if len(m.rx) == 0 {
				m.lower(irqUART)
			}
			return uint32(c)
		}
		return 0
	case 0xD0100028:
		n := m.irqNum()
		return n
	case 0xD03001FC:
		return m.dmaStat
	case 0xD080007C:
		return m.geStat
	}
	return m.regs[addr]
}

func (m *Machine) Write(addr uint32, size int, v uint32) {
	if addr>>16 == sramBase>>16 {
		o := addr & 0xFFFF
		for i := 0; i < size; i++ {
			m.SRAM[(o+uint32(i))&0xFFFF] = byte(v >> (8 * i))
		}
		return
	}
	if o := ramOff(addr); o >= 0 && o+size <= RAMSize {
		for i := 0; i < size; i++ {
			m.RAM[o+i] = byte(v >> (8 * i))
		}
		return
	}
	if addr>>15 == 0xD0500000>>15 {
		if size < 4 { // a byte or halfword goes into its part of the word
			sh := 8 * (addr & 3)
			mask := uint32(1)<<(8*size) - 1
			v = m.ppu[addr&0x7FFC/4]&^(mask<<sh) | (v&mask)<<sh
		}
		m.ppuWrite(addr&0x7FFC, v)
		return
	}
	m.regs[addr] = v
	switch {
	case addr>>12 == 0xD0300 && addr < 0xD0300100 && addr&0x3F == 0 && v&1 != 0:
		m.dma(addr, v)
		return
	}
	switch addr {
	case 0xD0800000: // 2D engine: done at once (its drawing is not modelled yet)
		if v&1 != 0 {
			m.regs[addr] = v &^ 1
			m.geStat |= 1
			m.raise(irqGE)
		}
	case 0xD080007C:
		if m.geStat &^= v; m.geStat == 0 {
			m.lower(irqGE)
		}
	case 0xD03001FC:
		if m.dmaStat &^= v; m.dmaStat == 0 {
			m.lower(irqDMA)
		}
	case 0xC0020060: // timer: b15 acknowledges its interrupt
		if v&0x8000 != 0 {
			m.lower(irqTimer)
		}
	case 0xD0900000: // NAND DMA: count bytes from the chip into RAM
		if v&1 != 0 {
			dst, n := m.regs[0xD0900004], m.regs[0xD0900008]
			for i := uint32(0); i < n; i++ {
				b := byte(m.nandRead(1))
				if o := ramOff(dst + i); o >= 0 {
					m.RAM[o] = b
				}
			}
			if o := ramOff(dst); o >= 0 {
				m.CPU.JITInvalidate(uint32(o), uint32(o)+n)
			}
			m.regs[addr] = v &^ 1
		}
	case 0xC0060000:
		m.Log = append(m.Log, byte(v))
		if len(m.Log) > 1<<16 {
			m.Log = append(m.Log[:0], m.Log[1<<15:]...)
		}
	case 0xD0900150:
		m.nandWrite(size, v)
	case 0xD0900144:
		if v&0xFF == 0xD0 && m.ncmd == 0x60 {
			m.nandErase()
		}
		m.ncmd, m.ncur = v&0xFF, 0
	case 0xD0900148:
		m.nalo, m.ncur = v, 0
	case 0xD090014C:
		m.nahi, m.ncur = v, 0
		m.ncol, m.npage = int(m.nalo&0xFFFF), int(v)
		if m.onCart() {
			// 512-byte pages: the low address register holds the column
			// byte and the page's low byte, the high one the rest
			m.ncol, m.npage = int(m.nalo&0xFF), int(m.nalo>>8&0xFF|v<<8)
		}
	case 0xD0100030, 0xD0100038:
		m.sync()
	}
}

// onCart reports whether the NAND controller is on the cartridge.
func (m *Machine) onCart() bool { return m.regs[0xC0000108]>>4&1 != 0 }

// The NAND chips' IDs: the console's MT29F2G08 and, for a cartridge, a
// SanDisk (45) 64 MB part with 512-byte pages (device code 76: 4096 blocks
// of 32 pages of 512 + 16 bytes). The kernel treats a 45 76 cartridge as
// its own kind (0x31C14 returns 2), read straight through with no flash
// translation layer; any other chip it expects to carry one.
var (
	consoleNandID = []byte{0x2C, 0xDA, 0x80, 0x15, 0x50}
	cartNandID    = []byte{0x45, 0x76, 0x5A, 0x3F}
)

func (m *Machine) nandRead(size int) uint32 {
	dev := m.regs[0xC0000108] >> 4 & 3
	cart := dev&1 != 0 // 1, and 3 as the kernel also selects it
	if cart {
		dev = 1
	}
	if m.ncmd == 0x90 {
		size = 1
	}
	var v uint32
	for i := 0; i < size; i++ {
		by := byte(0xFF)
		if dev > 1 { // no chip
			m.ncur++
			v |= uint32(by) << (8 * i)
			continue
		}
		switch m.ncmd {
		case 0x70: // status: ready, not protected, passed
			by = 0xE0
		case 0x90:
			id := consoleNandID
			if cart {
				if m.Cart == nil {
					id = nil
				} else {
					id = cartNandID
				}
			}
			if m.ncur < len(id) {
				by = id[m.ncur]
			}
		case 0x30, 0x00, 0x01, 0x50:
			col := m.ncol + m.ncur
			if cart {
				// 512-byte pages: 00 reads from the column, 01 from the
				// second half, 50 from the 16 spare bytes
				switch m.ncmd {
				case 0x01:
					col += 256
				case 0x50:
					col += 512
				}
				if col < cartPage {
					if o := m.npage*cartPage + col; o < len(m.Cart) {
						by = m.Cart[o]
					}
				}
			} else if m.ncmd == 0x50 || m.ncmd == 0x01 {
			} else if o := m.npage*pageSize + col; o < len(m.NAND) {
				by = m.NAND[o]
			}
		}
		m.ncur++
		v |= uint32(by) << (8 * i)
	}
	return v
}

// nandWrite takes data for a page being programmed (command 80) on the
// console's chip; the cartridge cannot be written. Bits only go from 1 to
// 0, as on flash.
func (m *Machine) nandWrite(size int, v uint32) {
	if m.ncmd != 0x80 || m.onCart() {
		return
	}
	m.NANDDirty = true
	m.nandBlocks[m.npage*pageSize/nandBlock] = true
	for i := 0; i < size; i++ {
		if col := m.ncol + m.ncur; col < pageSize {
			if o := m.npage*pageSize + col; o < len(m.NAND) {
				m.NAND[o] &= byte(v >> (8 * i))
			}
		}
		m.ncur++
	}
}

// nandErase erases the console chip's block (64 pages) holding the page
// given with command 60.
func (m *Machine) nandErase() {
	if m.onCart() {
		return
	}
	m.NANDDirty = true
	row := int(m.nalo&0xFFFF | m.nahi<<16)
	m.nandBlocks[row/64] = true
	o := row &^ 63 * pageSize
	for i := o; i < o+64*pageSize && i < len(m.NAND); i++ {
		m.NAND[i] = 0xFF
	}
}

// dma runs a DMA channel at once: n transfers of a byte, or a halfword
// with bit 12 (a word with bit 13), from src to dst (bit 7: the source
// stays put), then marks it done and raises its interrupt. (The bits are
// read from how the system software uses them.)
func (m *Machine) dma(base, ctl uint32) {
	ch := (base >> 6) & 3
	src, dst, n := m.regs[base+4], m.regs[base+8], m.regs[base+12]
	size := uint32(1)
	if ctl&0x2000 != 0 {
		size = 4
	} else if ctl&0x1000 != 0 {
		size = 2
	}
	for i := uint32(0); i < n; i++ {
		s := src
		if ctl&0x80 == 0 {
			s += i * size
		}
		m.Write(dst+i*size, int(size), m.Read(s, int(size)))
	}
	if o := ramOff(dst); o >= 0 {
		m.CPU.JITInvalidate(uint32(o), uint32(o)+n*size)
	}
	m.regs[base] = ctl &^ 3
	m.dmaStat |= 1 << ch
	m.raise(irqDMA)
}

// Remote sends the remotes' receiver a packet with the buttons held (10
// bits; 0 when all are let go).
func (m *Machine) Remote(buttons uint32) {
	w0 := (buttons&0x1F)<<3 | (buttons>>5&0x1F)<<11
	w1 := w0 ^ 1
	m.rx = append(m.rx, byte(w0), byte(w0>>8), byte(w1), byte(w1>>8))
	m.raise(irqUART)
}

// SetRemote sets the remote's buttons held (10 bits) and sends the packet
// when they change; the receiver also repeats it now and then (RunFrame).
func (m *Machine) SetRemote(buttons uint32) {
	if buttons != m.remote {
		m.remote = buttons
		m.Remote(buttons)
	}
}

// timerOn reports whether the kernel has started its tick timer.
func (m *Machine) timerOn() bool { return m.regs[0xC0020040]&0x8000 != 0 }

// RunFrame runs a 60th of a second: the CPU with the timer's ticks, then
// the vertical blank.
func (m *Machine) RunFrame() {
	const slices = timerHz / 60
	for i := 0; i < slices; i++ {
		m.runSlice(InsPerFrame / slices)
		if m.timerOn() {
			m.raise(irqTimer)
		}
	}
	m.spuRun()
	m.frames++
	if m.remote != 0 && m.frames%6 == 0 {
		m.Remote(m.remote) // held buttons keep being sent
	}
	m.vblank()
}

// Frames is how many frames have run.
func (m *Machine) Frames() uint64 { return m.frames }
