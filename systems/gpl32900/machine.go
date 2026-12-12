// Package gpl32900 emulates the VTech InnoTab 2: a GeneralPlus GPL32900
// system-on-chip (ARM1176JZF-S) with 64 MB of RAM and an eMMC chip, running
// Linux 2.6.32. The register map comes from VTech's GPL release of the
// kernel (arch/arm/mach-gpl32900); see "InnoTab hardware notes".
package gpl32900

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"leapemu/core/arm"
)

const (
	RAMSize  = 64 << 20
	MachID   = 4098       // GPL32900
	ATAGPhy  = 0x00200100 // the machine description's boot_params
	Crystal  = 27000000
	sramBase = 0xB0000000
	sramSize = 0x8000
)

// Machine is the whole console.
type Machine struct {
	CPU  *arm.CPU
	RAM  []byte
	SRAM []byte

	NowNS    uint64
	NSPerIns uint64 // virtual ns per instruction (x1024)
	nsFrac   uint64
	// delaySkipped: instructions of game delay loops skipped (delay.go),
	// still to be added to the clock
	delaySkipped uint64
	runs         uint32

	vic     [2]vic
	timers  [5]timer
	uarts   [2]uart // UART2 (ttyS0, the console) and UART0
	disp    disp
	sd      [2]sdc
	apbC    apbdma // SD
	apbA    apbdma // sound
	spu     spu    // the sound unit (game sound effects and music)
	gsensor kxtf9  // the tilt sensor
	// SoundRate is the rate the sound plays at (default 48000 Hz, as
	// VTech's mixer sets it).
	SoundRate  int
	audio      []int16 // played since TakeAudio
	audioSpare []int16
	adc        adc
	gpio       gpio
	i2c        i2c
	mcu        mcu
	rtc        rtc
	ppu        ppu
	nand       nandc
	ovg        ovg
	regs       map[uint32]uint32 // registers with no model: kept as written
	seen       map[uint32]bool

	Disk *Disk

	Console io.Writer // the kernel's serial console
	Debug   io.Writer // first use of each register, and other notes
	conQ    []byte
	conLine []byte
	cal     touchCal
	conNext uint64

	Cmdline string
	// InitExtra, set before LoadFromDisk, is shell commands run just before
	// the menu starts (for looking into the system).
	InitExtra string
	// TraceLo and TraceHi: registers in this range with no model are
	// all written to Debug (reads and writes), for working out a device.
	TraceLo, TraceHi uint32
	traceLast        string
	traceRep, traceN int
	tracePoll        map[uint64][2]uint32
	// Clock, when set before LoadFromDisk, is the time at power-on
	// (default: now).
	Clock       time.Time
	kernelEntry uint32
	vsyncNext   uint64
	// Camera, if set, fills pix (w x h, 0xRRGGBB) with the camera's
	// picture and reports whether it did; otherwise a test card shows.
	Camera  func(w, h int, pix []uint32) bool
	camPix  []uint32
	camCell []uint32
	Vsyncs  uint64
	audioAt uint64
	// settings of a renderer (NewRenderer, SetRenderMode), not console
	// state: one pointer, left out of save states (Transient)
	*rend
}

// rend holds what a renderer for another console (the Zippity) sets.
type rend struct {
	xlat func(uint32) uint32 // NewRenderer
	// OnDepth, for a renderer (NewRenderer), draws the sprites of one
	// depth (0-3, back to front) in place of the InnoTab's sprites.
	OnDepth func(pix []uint32, w int, depth uint32)
	// SetRenderMode
	renderW, renderH int
	byteMaps         bool
}

func New() *Machine {
	m := &Machine{RAM: make([]byte, RAMSize), SRAM: make([]byte, sramSize), regs: map[uint32]uint32{}, seen: map[uint32]bool{}, rend: &rend{}}
	m.CPU = arm.New(m.RAM, 0, m)
	m.CPU.OnUndef = m.delayTrapped
	m.CPU.V6 = true
	m.CPU.MIDR = 0x410FB767 // ARM1176JZF-S (the kernel is built for ARMv6)
	m.SetSpeed(400)
	for i := range m.timers {
		m.timers[i].m = m
		m.timers[i].irq = []int{7, 8, 9, 9, 9}[i]
	}
	m.sd[0].m, m.sd[1].m = m, m
	for i := range m.uarts {
		m.uarts[i].m = m
		m.uarts[i].irq = []int{58, 56}[i]
	}
	m.initSCU()
	m.apbC.irqBase, m.apbA.irqBase = 60, 24
	// The clock has kept time on its battery: its "reliable" code is set
	// (0xA3), or the driver resets it to 1970 and the console asks for the
	// date at every start.
	m.rtc.macro[2] = 0xa3
	m.i2c.devs = map[byte]i2cDevice{0x3e: &m.mcu, 0x1e: &m.gsensor}
	for i := range m.gpio.In {
		m.gpio.In[i] = 0xffffffff // pulled up
	}
	m.gpio.In[2] &^= 1 << 1 // GPC1: USB power (no cable)
	for i := range m.adc.Aux {
		m.adc.Aux[i] = 600 // a charged battery, by the start-up's measure (it stops below 291)
	}
	return m
}

// SetSpeed sets the virtual CPU speed in million instructions per second.
func (m *Machine) SetSpeed(mips int) { m.NSPerIns = 1024 * 1000 / uint64(mips) }

// Boot item names in the SPMF package the boot loader reads.
type bootItem struct {
	name      string
	off, size uint32
	load      uint32
}

// LoadFromDisk finds the kernel, its initrd and command line on the disk
// (in the boot package of the first Linux partition, after U-Boot) and
// puts them in memory as the boot loader would.
func (m *Machine) LoadFromDisk(d *Disk, regs []byte) error {
	m.Disk = d
	m.sd[0].card = NewEMMC(d, regs)
	parts, err := d.Partitions()
	if err != nil {
		return err
	}
	for _, p := range parts {
		if p.Type != 0x83 {
			continue
		}
		hdr := make([]byte, 512)
		d.ReadAt(hdr, int64(p.Start)*512)
		if string(hdr[:4]) != "GPAP" {
			continue
		}
		// GPAP: 16-byte entries (flags, load, start sector, sectors); the
		// fourth is the kernel package (an 8 MB area: U-Boot, then SPMF).
		for i := 1; i < 32; i++ {
			e := hdr[16*i:]
			start, n := binary.LittleEndian.Uint32(e[8:]), binary.LittleEndian.Uint32(e[12:])
			if n == 0 || n > 0x10000 {
				continue
			}
			area := make([]byte, int(n)*512)
			d.ReadAt(area, int64(p.Start+start)*512)
			if k := bytes.Index(area, []byte("SPMF")); k >= 0 {
				return m.loadSPMF(area[k:])
			}
		}
	}
	return errors.New("no InnoTab boot package found on the disk")
}

// loadSPMF reads a boot package: "SPMF", then items of (type 1, length
// 28, name[16], offset, size, load address), with offsets counted from
// just after the "SPMF".
func (m *Machine) loadSPMF(b []byte) error {
	b = b[4:]
	var items []bootItem
	for p := 0; p+36 <= len(b) && binary.LittleEndian.Uint32(b[p:]) == 1; p += 36 {
		items = append(items, bootItem{string(bytes.TrimRight(b[p+8:p+24], "\x00")), binary.LittleEndian.Uint32(b[p+24:]), binary.LittleEndian.Uint32(b[p+28:]), binary.LittleEndian.Uint32(b[p+32:])})
	}
	var kernel *bootItem
	for i := range items {
		it := &items[i]
		if int(it.off)+int(it.size) > len(b) {
			return fmt.Errorf("boot package item %s runs past its area", it.name)
		}
		switch it.name {
		case "kernel":
			kernel = it
			copy(m.RAM[it.load:], b[it.off:it.off+it.size])
		case "initrd":
			copy(m.RAM[it.load:], b[it.off:it.off+it.size])
		case "cmdline":
			// a tag list; its ATAG_CMDLINE is the command line
			t := b[it.off : it.off+it.size]
			if i := bytes.Index(t, []byte("console=")); i >= 0 {
				c := t[i:]
				if j := bytes.IndexByte(c, 0); j >= 0 {
					c = c[:j]
				}
				m.Cmdline = string(bytes.ReplaceAll(c, []byte("\n"), []byte(" ")))
				// A release start saves a fast-boot snapshot of memory first,
				// through a VTech driver that needs the CEVA DSP. Any other
				// value than "rel" skips that (the start-up keeps its
				// development folder, which only waits briefly for an SD card).
				m.Cmdline = strings.Replace(m.Cmdline, "vtechBootRel=rel", "vtechBootRel=emu", 1)
			}
		}
	}
	if kernel == nil {
		return errors.New("no kernel in the boot package")
	}
	m.kernelEntry = kernel.load
	return m.patchInitrd()
}

// Boot sets up the boot tags and starts the kernel, as the boot loader
// leaves things.
func (m *Machine) Boot() {
	m.SetClock(uint64(m.bootClock().Unix()))
	c := m.CPU
	c.Reset()
	p := uint32(ATAGPhy)
	put := func(v uint32) { binary.LittleEndian.PutUint32(m.RAM[p:], v); p += 4 }
	put(5)
	put(0x54410001) // ATAG_CORE
	put(0)
	put(4096)
	put(0)
	put(4)
	put(0x54410002) // ATAG_MEM: the kernel's share (mem= on the command line)
	put(RAMSize)
	put(0)
	if m.Cmdline != "" {
		b := append([]byte(m.Cmdline), 0)
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		put(uint32(2 + len(b)/4))
		put(0x54410009)
		copy(m.RAM[p:], b)
		p += uint32(len(b))
	}
	put(0)
	put(0)
	c.R[0] = 0
	c.R[1] = MachID
	c.R[2] = ATAGPhy
	c.R[15] = m.kernelEntry
}

// Run advances the machine by about ns virtual nanoseconds.
func (m *Machine) Run(ns uint64) {
	end := m.NowNS + ns
	for m.NowNS < end {
		if m.CPU.Halted && !m.CPU.IRQLine && !m.CPU.FIQLine {
			next := end
			if m.vsyncNext < next {
				next = m.vsyncNext
			}
			if len(m.conQ) != 0 && m.conNext < next {
				next = m.conNext
			}
			for i := range m.timers {
				if t := m.timers[i].nextEvent(); t != 0 && t < next {
					next = t
				}
			}
			if next <= m.NowNS {
				next = m.NowNS + 1000
			}
			m.NowNS = next
		} else {
			n := uint64(m.CPU.Run(2000)) + m.delaySkipped
			m.delaySkipped = 0
			if m.runs++; m.runs&63 == 0 {
				m.delayFind()
			}
			m.nsFrac += n * m.NSPerIns
			m.NowNS += m.nsFrac >> 10
			m.nsFrac &= 1023
		}
		for i := range m.timers {
			m.timers[i].update()
		}
		if len(m.conQ) != 0 {
			m.pumpConsole()
		}
		m.adcTick()
		if m.NowNS > m.audioAt {
			m.audioTick(m.NowNS - m.audioAt)
			m.spuTick(m.NowNS - m.audioAt)
		}
		m.audioAt = m.NowNS
		if m.NowNS >= m.vsyncNext {
			m.vsyncNext = m.NowNS + 16666667
			m.Vsyncs++
			m.dispFrame()
			if m.Vsyncs&1 == 0 {
				m.csiFrame()
			}
		}
	}
}

// ---- the physical address space outside RAM ----

func (m *Machine) note(format string, a ...interface{}) {
	if m.Debug != nil {
		fmt.Fprintf(m.Debug, format, a...)
	}
}

func (m *Machine) Read(addr uint32, size int) uint32 {
	switch {
	case addr-0x90010000 < 0x1000:
		return m.vic[0].read(addr & 0xfff)
	case addr-0x90020000 < 0x1000:
		return m.vic[1].read(addr & 0xfff)
	case addr-0x90000000 < 0xa0:
		return m.timers[(addr&0xff)>>5].read(addr & 0x1f)
	case addr-dispBase < 0x1000:
		return m.disp.read(addr - dispBase)
	case addr-ppuBase < ppuSize:
		return m.ppuRead(addr - ppuBase)
	case addr-nandBase < 0x1000:
		return m.nandRead(addr - nandBase)
	case addr-ovgBase < ovgSize:
		v := m.ovgRead(addr - ovgBase)
		if m.TraceLo <= addr && addr < m.TraceHi && m.Debug != nil {
			m.trace(fmt.Sprintf("R%d %08x = %08x pc=%08x", size, addr, v, m.CPU.R[15]))
		}
		return v
	case addr-adcBase < 0x20:
		return m.adcRead(addr - adcBase)
	case addr-gpioBase < 0x100:
		return m.gpioRead(addr - gpioBase)
	case addr-i2cBase < 0x20:
		return m.i2cRead(addr - i2cBase)
	case addr-rtcBase < 0x20:
		return m.rtcRead(addr - rtcBase)
	case addr-0x92B0B000 < 0x2000 && addr&0xfff < 0x20:
		return m.sd[(addr>>12)&1^1].read(m, addr&0xff)
	case addr-0x92B00000 < 0x80:
		return m.dmaRead(&m.apbC, addr&0xff)
	case addr-0x93010000 < 0x80:
		return m.dmaRead(&m.apbA, addr&0xff)
	case addr-spuCtrlBase < 0x100, addr-spuChBase < 0x1000:
		return m.spuRead(addr)
	case addr-0x92B06000 < 0x100:
		return m.uarts[0].read(addr & 0xff)
	case addr-0x92B04000 < 0x100:
		return m.uarts[1].read(addr & 0xff)
	case addr-sramBase < sramSize:
		o := addr - sramBase
		switch size {
		case 1:
			return uint32(m.SRAM[o])
		case 2:
			return uint32(binary.LittleEndian.Uint16(m.SRAM[o:]))
		}
		return binary.LittleEndian.Uint32(m.SRAM[o:])
	}
	v := m.regs[addr&^3] >> ((addr & 3) * 8)
	if m.TraceLo <= addr && addr < m.TraceHi && m.Debug != nil {
		// a polling loop: the same read giving the same value is noted
		// a few times only
		k := uint64(addr)<<32 | uint64(m.CPU.R[15])
		if m.tracePoll == nil {
			m.tracePoll = map[uint64][2]uint32{}
		}
		if p := m.tracePoll[k]; p[0] != v || p[1] < 4 {
			if p[0] != v {
				p = [2]uint32{v, 0}
			}
			p[1]++
			m.tracePoll[k] = p
			m.trace(fmt.Sprintf("R%d %08x = %08x pc=%08x", size, addr, v, m.CPU.R[15]))
		}
	}
	if m.Debug != nil && !m.seen[addr] {
		m.seen[addr] = true
		fmt.Fprintf(m.Debug, "[io] R%d %08x = %x  pc=%08x lr=%08x\n", size, addr, v, m.CPU.R[15], m.CPU.R[14])
	}
	return v
}

func (m *Machine) Write(addr uint32, size int, v uint32) {
	switch {
	case addr-0x90010000 < 0x1000:
		m.vic[0].write(m, addr&0xfff, v)
		return
	case addr-0x90020000 < 0x1000:
		m.vic[1].write(m, addr&0xfff, v)
		return
	case addr-0x90000000 < 0xa0:
		m.timers[(addr&0xff)>>5].write(addr&0x1f, v)
		return
	case addr-ppuBase < ppuSize:
		m.ppuWrite(addr-ppuBase, v)
		return
	case addr-nandBase < 0x1000:
		m.nandWrite(addr-nandBase, v)
		return
	case addr-ovgBase < ovgSize:
		if m.TraceLo <= addr && addr < m.TraceHi && m.Debug != nil {
			m.trace(fmt.Sprintf("W%d %08x <= %08x pc=%08x lr=%08x", size, addr, v, m.CPU.R[15], m.CPU.R[14]))
		}
		m.ovgWrite(addr-ovgBase, v)
		return
	case addr == bchBase+0x10: // BCH soft reset: done at once
		return
	case addr-dispBase < 0x1000:
		if m.Debug != nil && !m.seen[addr|1] {
			m.seen[addr|1] = true
			fmt.Fprintf(m.Debug, "[disp] W %03x <= %x  pc=%08x lr=%08x\n", addr-dispBase, v, m.CPU.R[15], m.CPU.R[14])
		}
		m.dispWrite(addr-dispBase, v)
		return
	case addr-0x92B0B000 < 0x2000 && addr&0xfff < 0x20:
		m.sd[(addr>>12)&1^1].write(m, addr&0xff, v)
		return
	case addr-adcBase < 0x20:
		m.adcWrite(addr-adcBase, v)
		return
	case addr-gpioBase < 0x100:
		m.gpioWrite(addr-gpioBase, v)
		return
	case addr-i2cBase < 0x20:
		m.i2cWrite(addr-i2cBase, v)
		return
	case addr-rtcBase < 0x20:
		m.rtcWrite(addr-rtcBase, v)
		return
	case addr-0x92B00000 < 0x80:
		m.dmaWrite(&m.apbC, addr&0xff, v)
		return
	case addr-0x93010000 < 0x80:
		m.dmaWrite(&m.apbA, addr&0xff, v)
		return
	case addr-spuCtrlBase < 0x100, addr-spuChBase < 0x1000:
		m.spuWrite(addr, v)
		return
	case addr-0x92B06000 < 0x100:
		m.uarts[0].write(addr&0xff, v)
		return
	case addr-0x92B04000 < 0x100:
		m.uarts[1].write(addr&0xff, v)
		return
	case addr-sramBase < sramSize:
		o := addr - sramBase
		switch size {
		case 1:
			m.SRAM[o] = byte(v)
		case 2:
			binary.LittleEndian.PutUint16(m.SRAM[o:], uint16(v))
		default:
			binary.LittleEndian.PutUint32(m.SRAM[o:], v)
		}
		return
	}
	if m.TraceLo <= addr && addr < m.TraceHi && m.Debug != nil {
		m.trace(fmt.Sprintf("W%d %08x <= %08x pc=%08x lr=%08x", size, addr, v, m.CPU.R[15], m.CPU.R[14]))
	}
	if m.Debug != nil && !m.seen[addr|1] {
		m.seen[addr|1] = true
		fmt.Fprintf(m.Debug, "[io] W%d %08x <= %x  pc=%08x lr=%08x\n", size, addr, v, m.CPU.R[15], m.CPU.R[14])
	}
	sh := (addr & 3) * 8
	mask := uint32(0xffffffff)
	if size == 1 {
		mask = 0xff
	} else if size == 2 {
		mask = 0xffff
	}
	m.regs[addr&^3] = m.regs[addr&^3]&^(mask<<sh) | (v&mask)<<sh
}

// initSCU sets the clock registers as the boot loader leaves them: a
// 27 MHz crystal and system PLL 27/M*N*R = 384 MHz feeding the ARM; the
// ARM's AHB runs at half that and its APB (the timers' PCLK) at a quarter.
// The kernel's timer divides by the ratio registers, so they must not be 0.
func (m *Machine) initSCU() {
	const scuB = 0x90005000
	m.regs[scuB+0x04] = 4<<16 | 0x800 // SPLL_CFG0: ARM clock = PLL, R = 4
	m.regs[scuB+0x5c] = 96            // SPLL_CFG1: N
	m.regs[scuB+0x60] = 27            // SPLL_CFG2: M
	m.regs[scuB+0xd4] = 1             // ARM_AHB_RATIO: /2
	m.regs[scuB+0xd8] = 1             // ARM_APB_RATIO: /2
}

// PCLK is the ARM APB clock (timers, UART).
func (m *Machine) PCLK() uint64 { return 96000000 }

// DebugState describes the interrupt controllers and timers.
func (m *Machine) DebugState() string {
	s := fmt.Sprintf("vic0 raw=%08x en=%08x sel=%08x  vic1 raw=%08x en=%08x sel=%08x  I=%v F=%v halted=%v\n", m.vic[0].raw, m.vic[0].enable, m.vic[0].sel, m.vic[1].raw, m.vic[1].enable, m.vic[1].sel, m.CPU.I, m.CPU.F, m.CPU.Halted)
	for i, t := range m.timers {
		s += fmt.Sprintf("timer%d ctrl=%x psr=%d load=%d count=%d pend=%v\n", i, t.ctrl, t.psr, t.load, t.count, t.pending)
	}
	return s
}

// bootClock is the time the console's clock shows at power-on: the PC's
// local time (the console has no time zones), or Clock when set.
func (m *Machine) bootClock() time.Time {
	t := m.Clock
	if t.IsZero() {
		t = time.Now()
	}
	_, off := t.Zone()
	return t.UTC().Add(time.Duration(off) * time.Second)
}

// trace notes a register access, once for a run of the same one (a
// polling loop), and stops after a few million.
func (m *Machine) trace(line string) {
	if line == m.traceLast {
		m.traceRep++
		return
	}
	if m.traceRep > 0 {
		fmt.Fprintf(m.Debug, "[tr]   (x%d more)\n", m.traceRep)
	}
	m.traceLast, m.traceRep = line, 0
	if m.traceN++; m.traceN > 3000000 {
		return
	}
	fmt.Fprintf(m.Debug, "[tr] t=%.4f %s\n", float64(m.NowNS)/1e9, line)
}
