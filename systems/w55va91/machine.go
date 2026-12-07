// Package w55va91 emulates the VTech V.Reader: a Nuvoton (Winbond) W55VA91
// system-on-chip, an ARM926EJ-S (ARMv5) with 32 MB of memory, running Linux
// 2.6.17.
//
// Found in the V.Reader's own kernel: machine number 1860, peripherals in the
// top megabyte of the address space (0xFFF00000 up, as on Winbond's W90P710
// family), chip ID 0x29550091 in the first register, default command line
// "root=/dev/ram0 console=ttyS0,115200n8 rdinit=/sbin/init mem=32M".
//
// This is the start of the emulation: memory, the processor, the chip ID,
// the serial console, the timer and the interrupt controller. Everything
// else reads as zero, and the first use of each unknown register is logged so
// the next pieces can be found.
package w55va91

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"

	"leapemu/core/arm"
)

const (
	RAMSize   = 32 << 20
	MachineNr = 1860
	ChipID    = 0x29550091
	atagAddr  = 0x100
	kernelAt  = 0x8000

	ioBase   = 0xfff00000
	powerReg = 0xfff0002c // global control: the kernel's power-off writes 2 here
	ipReset  = 0xfff00018 // global control: one reset bit per block, self-clearing (bit 16 audio)
	uartReg  = 0xfff80000
	timReg   = 0xfff81000
	aicReg   = 0xfff83000
)

// Machine is one V.Reader.
type Machine struct {
	CPU     *arm.CPU
	RAM     []byte
	NowNS   uint64
	nsFrac  uint64
	NSPerIn uint64 // nanoseconds per instruction x 1024

	Console io.Writer // serial output
	Debug   io.Writer // first use of each unknown register
	seen    map[uint32]bool
	regs    map[uint32]uint32 // registers without a model yet: remembered

	uart uart
	tim  timers
	aic  aic
	fmi  fmi
	gpio gpio
	adc  adc
	lcd  lcd
	apu  apu

	uniqueKey []byte
	Copies    uint64 // frames the copy engine has moved to the screen
}

// New makes a V.Reader with nothing loaded.
func New() *Machine {
	m := &Machine{RAM: make([]byte, RAMSize), seen: map[uint32]bool{}, regs: map[uint32]uint32{}}
	m.CPU = arm.New(m.RAM, 0, m)
	m.CPU.V5 = true
	m.CPU.MIDR = 0x41069265 // ARM926EJ-S
	m.SetMIPS(200)
	m.aic.m = m
	m.tim.m = m
	m.fmi.m = m
	m.fmi.r = map[uint32]uint32{}
	m.gpio.m = m
	m.adc.m = m
	m.apu.m = m
	m.regs[pllReg] = pllBoot
	m.gpio.r = map[uint32]uint32{}
	return m
}

// SetMIPS sets the emulated processor speed.
func (m *Machine) SetMIPS(n int) { m.NSPerIn = uint64(1024 * 1000 / n) }

// LoadKernel puts the kernel image (linux_kernel.bin from the update card:
// a branch at 0 over 32 KB, the kernel itself at 0x8000) into memory and sets
// up the boot parameters Linux expects from its boot loader.
func (m *Machine) LoadKernel(img []byte, cmdline string) error {
	return m.LoadKernelInitrd(img, cmdline, nil)
}

// initrdAt is where an extra initramfs is placed (it is laid over the
// kernel's built-in one).
const initrdAt = 0x01800000

// LoadKernelInitrd is LoadKernel with an extra initramfs (a cpio archive,
// optionally gzipped) whose files replace or add to the built-in ones.
func (m *Machine) LoadKernelInitrd(img []byte, cmdline string, initrd []byte) error {
	if len(img) < kernelAt+1024 || len(img) > RAMSize/2 {
		return fmt.Errorf("the kernel image is %d bytes; that is not a V.Reader kernel", len(img))
	}
	copy(m.RAM, img)
	patchIdle(m.RAM)
	// The kernel's machine description (number 1860) says where its boot
	// tags are; VTech's says nowhere (0), so Linux would ignore Hopper's.
	// Point it at them.
	desc := make([]byte, 8)
	binary.LittleEndian.PutUint32(desc, MachineNr)
	binary.LittleEndian.PutUint32(desc[4:], 0xfff80000)
	if i := bytes.Index(m.RAM[:len(img)], desc); i >= 0 {
		binary.LittleEndian.PutUint32(m.RAM[i+16:], atagAddr)
	}
	p := uint32(atagAddr)
	put := func(v uint32) { binary.LittleEndian.PutUint32(m.RAM[p:], v); p += 4 }
	put(5)
	put(0x54410001) // ATAG_CORE
	put(0)
	put(4096)
	put(0)
	put(4)
	put(0x54410002) // ATAG_MEM
	put(RAMSize)
	put(0)
	if cmdline != "" {
		b := append([]byte(cmdline), 0)
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		put(uint32(2 + len(b)/4))
		put(0x54410009) // ATAG_CMDLINE
		copy(m.RAM[p:], b)
		p += uint32(len(b))
	}
	if len(initrd) != 0 {
		if initrdAt+len(initrd) > RAMSize {
			return fmt.Errorf("the extra initramfs is too large")
		}
		copy(m.RAM[initrdAt:], initrd)
		put(4)
		put(0x54420005) // ATAG_INITRD2
		put(initrdAt)
		put(uint32(len(initrd)))
	}
	put(0)
	put(0) // ATAG_NONE
	c := m.CPU
	c.Reset()
	c.R[0], c.R[1], c.R[2] = 0, MachineNr, atagAddr
	c.R[15] = kernelAt
	return nil
}

// Run advances the machine by ns nanoseconds of emulated time.
func (m *Machine) Run(ns uint64) {
	end := m.NowNS + ns
	for m.NowNS < end {
		if m.CPU.Halted && !m.CPU.IRQLine {
			next := m.tim.next()
			if f := m.lcd.next; next == 0 || f < next {
				next = f
			}
			if f := m.apu.next(); f != 0 && f < next {
				next = f
			}
			if next == 0 || next > end {
				next = end
			}
			if next <= m.NowNS {
				next = m.NowNS + 1000
			}
			m.NowNS = next
		} else {
			n := m.CPU.Run(2000)
			m.nsFrac += uint64(n) * m.NSPerIn
			m.NowNS += m.nsFrac >> 10
			m.nsFrac &= 1023
		}
		m.tim.update()
		m.lcdTick()
		if m.apu.con&1 != 0 {
			m.apu.advance()
		}
		m.gpio.poll()
	}
}

func (m *Machine) note(kind string, addr, v uint32) {
	if m.Debug == nil || m.seen[addr] {
		return
	}
	m.seen[addr] = true
	fmt.Fprintf(m.Debug, "[io] %s %08x = %08x  pc=%08x\n", kind, addr, v, m.CPU.R[15])
}

// GPUTrace, when set, gets every access to the registers in the 4 KB page
// TracePage (an address >> 12), for tools.
var (
	GPUTrace  io.Writer
	TracePage uint32 = 0xfff04
)

// Read is the processor's view of everything outside RAM.
func (m *Machine) Read(addr uint32, size int) uint32 {
	if GPUTrace != nil && addr>>12 == TracePage {
		fmt.Fprintf(GPUTrace, "R %03x pc=%08x t=%.3f\n", addr&0xfff, m.CPU.R[15], float64(m.NowNS)/1e9)
	}
	switch {
	case addr == ioBase:
		return ChipID
	case addr>>12 == uartReg>>12:
		return m.uart.read(m, addr&0xfff)
	case addr>>12 == timReg>>12:
		return m.tim.read(addr & 0xfff)
	case addr>>12 == aicReg>>12:
		return m.aic.read(addr & 0xfff)
	case addr>>12 == gpioReg>>12:
		return m.gpio.read(addr & 0xfff)
	case addr>>12 == adcReg>>12:
		return m.adc.read(addr & 0xfff)
	case addr == lcdInt:
		return m.lcdRead()
	case addr>>12 == apuReg>>12:
		return m.apu.read(addr & 0xfff)
	case addr>>12 == fmiReg>>12:
		if size == 1 {
			return m.fmi.readByte(addr & 0xfff)
		}
		return m.fmi.read(addr & 0xfff)
	}
	if v, ok := m.readUniqueKey(addr, size); ok {
		return v
	}
	v := m.regs[addr]
	m.note("R", addr, v)
	return v
}

// Write is the processor's view of everything outside RAM.
func (m *Machine) Write(addr uint32, size int, v uint32) {
	if GPUTrace != nil && addr>>12 == TracePage {
		fmt.Fprintf(GPUTrace, "W %03x = %08x pc=%08x t=%.3f\n", addr&0xfff, v, m.CPU.R[15], float64(m.NowNS)/1e9)
	}
	if m.writeUniqueKey(addr, size, v) {
		return
	}
	switch {
	case addr>>12 == uartReg>>12:
		m.uart.write(m, addr&0xfff, v)
		return
	case addr>>12 == timReg>>12:
		m.tim.write(addr&0xfff, v)
		return
	case addr>>12 == aicReg>>12:
		m.aic.write(addr&0xfff, v)
		return
	case addr>>12 == fmiReg>>12:
		m.fmi.write(addr&0xfff, v)
		return
	case addr>>12 == gpioReg>>12:
		m.gpio.write(addr&0xfff, v)
		return
	case addr>>12 == adcReg>>12:
		m.adc.write(addr&0xfff, v)
		return
	case addr == lcdInt:
		m.lcdWrite(v)
		return
	case addr == gpuStartReg:
		m.gpuStart(v)
		return
	case addr == gpuClearReg:
		m.regs[gpuFlagReg] &^= v
		m.aic.update()
		return
	case addr == dmaReg:
		m.dmaWrite(0, v)
		return
	case addr>>12 == apuReg>>12:
		m.apu.write(addr&0xfff, v)
		return
	}
	if addr == ipReset {
		v = 0 // the blocks come out of reset at once
	}
	m.note("W", addr, v)
	m.regs[addr] = v
}

// ---- serial port (16550-like, registers 4 bytes apart) ----

type uart struct {
	ier, lcr, mcr, scr, dll, dlm uint32
	rx                           []byte
}

func (u *uart) read(m *Machine, r uint32) uint32 {
	dlab := u.lcr&0x80 != 0
	switch r {
	case 0x00:
		if dlab {
			return u.dll
		}
		if len(u.rx) > 0 {
			b := u.rx[0]
			u.rx = u.rx[1:]
			return uint32(b)
		}
		return 0
	case 0x04:
		if dlab {
			return u.dlm
		}
		return u.ier
	case 0x08: // interrupt identification
		if u.ier&2 != 0 {
			return 0x02 // transmitter empty
		}
		if u.ier&1 != 0 && len(u.rx) > 0 {
			return 0x04
		}
		return 0x01
	case 0x0c:
		return u.lcr
	case 0x10:
		return u.mcr
	case 0x14: // line status: the transmitter is always ready
		v := uint32(0x60)
		if len(u.rx) > 0 {
			v |= 1
		}
		return v
	case 0x18:
		return 0xb0
	case 0x1c:
		return u.scr
	}
	m.note("R", uartReg+r, 0)
	return 0
}

func (u *uart) write(m *Machine, r, v uint32) {
	dlab := u.lcr&0x80 != 0
	if m.Debug != nil && r != 0 {
		fmt.Fprintf(m.Debug, "[uart] W +%02x = %02x pc=%08x\n", r, v, m.CPU.R[15])
	}
	switch r {
	case 0x00:
		if dlab {
			u.dll = v
		} else if m.Console != nil {
			m.Console.Write([]byte{byte(v)})
		}
	case 0x04:
		if dlab {
			u.dlm = v
		} else {
			u.ier = v
		}
		m.aic.update()
	case 0x08:
	case 0x0c:
		u.lcr = v
	case 0x10:
		u.mcr = v
	case 0x1c:
		u.scr = v
	default:
		m.note("W", uartReg+r, v)
	}
}

// Input queues characters for the serial console.
func (m *Machine) Input(b []byte) { m.uart.rx = append(m.uart.rx, b...); m.aic.update() }

func (u *uart) pending() bool { return u.ier&2 != 0 || u.ier&1 != 0 && len(u.rx) > 0 }

// idleAt is the V.Reader kernel's default_idle: with interrupts masked it
// reads the thread flags and does nothing else (its arch_idle is empty), so
// the processor spins whenever there is no work. Hopper replaces that read
// with the ARM926 wait-for-interrupt, which sleeps until an interrupt is
// raised; then the emulation skips ahead to the next timer event instead of
// running the idle loop.
const idleAt = 0x169cf4

var idleCode = []byte{0x00, 0x30, 0x0f, 0xe1, 0x80, 0x30, 0x83, 0xe3, 0x03, 0xf0, 0x21, 0xe1,
	0x7f, 0x3d, 0xcd, 0xe3, 0x3f, 0x30, 0xc3, 0xe3, 0x00, 0x30, 0x93, 0xe5}

func patchIdle(ram []byte) {
	at := idleAt
	if !(len(ram) >= idleAt+len(idleCode) && bytes.Equal(ram[idleAt:idleAt+len(idleCode)], idleCode)) {
		// another kernel (the iXL's): the same code elsewhere, if it is
		// there once
		end := min(len(ram), 4<<20)
		i := bytes.Index(ram[:end], idleCode)
		if i < 0 || bytes.Contains(ram[i+1:end], idleCode) {
			return
		}
		at = i
	}
	binary.LittleEndian.PutUint32(ram[at+20:], 0xee070f90) // mcr p15, 0, r0, c7, c0, 4
}

// PoweredOff reports that the system has switched the console off.
func (m *Machine) PoweredOff() bool { return m.regs[powerReg]&2 != 0 }
