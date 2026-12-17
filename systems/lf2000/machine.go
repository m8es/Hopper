// Package lf2000 emulates the LeapFrog "LF2000" board family (Nexell NXP3200
// SoC): LeapPad 2 ("Valencia"), LeapsterGS ("Lucy") and relatives.
package lf2000

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"time"

	"leapemu/core/arm"
	"leapemu/core/gles"
)

const (
	RAMBase   = 0x80000000
	RAMSize   = 512 << 20
	KernelPhy = 0x80208000
	ATAGPhy   = 0x80200100
	MachID    = 3622
	IOBase    = 0xC0000000
	IOSize    = 0x00100000
)

type Machine struct {
	CPU *arm.CPU
	RAM []byte

	NowNS    uint64 // virtual time
	NSPerIns uint64 // virtual ns per instruction (x1024 fixed point)
	nsFrac   uint64

	intc      intc
	timers    [5]timer
	uarts     [6]uart
	ssps      [3]ssp
	sdhcs     [2]sdhc
	adc       adc
	i2cs      [2]i2c
	dma       [8]dmaCh
	GPIOIn    [4]uint32 // input pad levels per port (buttons are active-low)
	Flash     *NAND     // internal storage
	Cart      *NAND     // cartridge slot (nil = empty)
	NOR       *SPINor
	spi0rx    []byte
	nandReady bool
	// Set by the guest; the session runner acts on them.
	ResetRequested    bool
	PowerOffRequested bool
	PMIC              *RegDev    // LFP100 power and audio chip
	Accel             *RegDev    // BMA222 accelerometer
	CamSensor         [2]*RegDev // Hynix HI-253 camera sensors, rear and front (paged registers)
	camPages          [2][32][256]byte
	// Camera, if set, fills pix (w x h, 0xRRGGBB) with what the camera
	// sees and reports whether it did; otherwise a test card shows.
	Camera func(w, h int, pix []uint32) bool
	camPix []uint32
	// AudioIn, if set, fills buf with recorded sound (16-bit stereo at
	// AudioRate) and reports whether it did; otherwise the microphone hears
	// silence.
	AudioIn func(buf []byte) bool
	regs    map[uint32]uint32
	seen    map[uint32]bool

	conQ           []byte
	conNext        uint64
	vsyncNext      uint64
	touchU, touchV float64
	touchDown      bool
	BoardRev       uint32 // ATAG_REVISION (system_rev)
	Console        io.Writer
	Debug          io.Writer // MMIO trace (nil = off)
	Cmdline        string
	GL             *gles.GL
	GLTrace        io.Writer
	shakeN         uint32
	Gravity        [3]float64 // what the motion sensor feels, in g, along its X, Y, Z axes
	i2cCur         [2]int16   // which device each I2C bus is talking to (for save states)
	shakeTo        uint64
	Vsyncs         uint64           // display frames started since power-on
	AudioOut       func(pcm []byte) // receives 32 kHz 16-bit stereo samples as the firmware plays them
	dmaNext        uint64
	glShown        uint64
	glAddr         uint32     // frame buffer address the last 3D frame was presented into
	HideLayer      int        // debugging: 1 or 2 hides RGB layer 0 or 1
	MLCTrace       io.Writer  // display controller register changes
	rtcOff         int64      // the tablet's clock less the host's, in seconds (set by writes; not kept in states)
	pll            *[2]uint64 // the PLLs' rates, worked out once (nil: not yet, or the clock registers changed); not kept in states
}

// hostSeconds is the host's clock (seconds since 1970 in the PC's own time
// zone, as the tablet has no time zone set and shows its clock as it is),
// which the tablet's real-time clock follows (until 17 Dec 2026 it read 0:
// 1970 at every start).
var hostSeconds = func() int64 {
	now := time.Now()
	_, zone := now.Zone()
	return now.Unix() + int64(zone)
}

func New() *Machine {
	m := &Machine{RAM: make([]byte, RAMSize), regs: map[uint32]uint32{}, seen: map[uint32]bool{}}
	m.CPU = arm.New(m.RAM, RAMBase, m)
	m.CPU.RamAlias = 0x20000000 // the SoC's block-addressed view used for video planes
	m.SetSpeed(200)
	m.initGL()
	for i := range m.timers {
		m.timers[i].m = m
		m.timers[i].irq = []int{4, 11, 15, 21, 43}[i]
	}
	for i := range m.uarts {
		m.uarts[i].m = m
		m.uarts[i].n = i
	}
	m.uarts[0].IRQ = 10
	m.adc.m = m
	m.Flash = NewNAND1G()
	m.NOR = NewSPINor()
	for i := range m.GPIOIn {
		m.GPIOIn[i] = 0xffffffff
	}
	m.PMIC = &RegDev{}
	m.PMIC.Regs[0] = 0x02 // chip id / revision
	m.PMIC.OnWrite = func(reg, val byte) {
		if reg == 1 && val&8 != 0 {
			m.PowerOffRequested = true
		}
	}
	m.Accel = &RegDev{}
	m.Accel.Regs[0] = 0x03 // BMA222
	m.Gravity = [3]float64{0, 0, 1}
	m.Accel.OnRead = func(reg byte) (byte, bool) {
		if reg == 2 || reg == 3 && m.Accel.lastReg() != 2 {
			m.accelSample()
		}
		x, y, z := m.accel()
		switch reg {
		case 2, 4, 6:
			return 1, true // "new data" flag
		case 3:
			return byte(x), true
		case 5:
			return byte(y), true
		case 7:
			return byte(z), true
		}
		return 0, false
	}
	m.GPIOIn[2] &^= 1 << 21 // headphone jack switch (active high): nothing plugged in
	for i := range m.CamSensor {
		i := i
		m.CamSensor[i] = &RegDev{}
		m.CamSensor[i].OnWrite = func(reg, val byte) { m.camSensorWrite(i, reg, val) }
		m.CamSensor[i].OnRead = func(reg byte) (byte, bool) { return m.camSensorRead(i, reg) }
	}
	m.i2cs[0] = i2c{m: m, irq: 32, regs: map[uint32]uint32{}, devs: map[byte]*RegDev{0x66: m.PMIC, 0x20: m.CamSensor[1]}}
	m.i2cs[1] = i2c{m: m, irq: 33, regs: map[uint32]uint32{}, devs: map[byte]*RegDev{0x08: m.Accel, 0x20: m.CamSensor[0]}}
	for i := range m.adc.Channel {
		m.adc.Channel[i] = 0x300
	}
	for i := range m.sdhcs {
		m.sdhcs[i] = sdhc{m: m, regs: map[uint32]uint32{}}
	}
	m.BoardRev = 0x310 // LeapPad 2 "Valencia CIP"
	// CLKPWR power-on values as left by the boot loader
	m.regs[0x1e000] = 0x00000000         // CLKMODE0: CPU = PLL0
	m.regs[0x1e004] = 0x00001110         // CLKMODE1: BCLK = PLL1/1, PCLK /2
	m.regs[0x1e008] = 3<<18 | 275<<8 | 1 // PLL0 = 550 MHz
	m.regs[0x1e00c] = 4<<18 | 128<<8 | 1 // PLL1 = 192 MHz
	return m
}

// SetSpeed sets the virtual CPU speed in million instructions per second.
func (m *Machine) SetSpeed(mips int) { m.NSPerIns = 1024 * 1000 / uint64(mips) }

// pllHz is PLL n's rate. The timers ask for it on every update (thousands
// of times a frame) and the registers live in a map, so the rates are kept
// until the clock registers are written.
func (m *Machine) pllHz(n int) uint64 {
	if m.pll == nil {
		m.pll = &[2]uint64{m.pllHzRegs(0), m.pllHzRegs(1)}
	}
	return m.pll[n&1]
}

func (m *Machine) pllHzRegs(n int) uint64 {
	v := m.regs[0x1e008+uint32(n)*4]
	var p, mm, s uint32
	if n == 0 {
		p, mm, s = (v>>18)&0xff, (v>>8)&0x3ff, v&0xff
	} else {
		p, mm, s = (v>>18)&0x3f, (v>>8)&0x3ff, v&0xff
	}
	if p == 0 {
		return 0
	}
	return uint64(12000000/(p<<s)) * uint64(mm)
}

// LoadKernel accepts a u-boot uImage (zImage payload) or raw decompressed image.
func (m *Machine) LoadKernel(img []byte) error {
	if len(img) > 64 && binary.BigEndian.Uint32(img) == 0x27051956 {
		img = img[64:]
	}
	// zImage: find the gzip stream and decompress so boot is instant
	if i := bytes.Index(img, []byte{0x1f, 0x8b, 0x08, 0x00}); i >= 0 && i < 0x10000 {
		zr, err := gzip.NewReader(bytes.NewReader(img[i:]))
		if err == nil {
			zr.Multistream(false)
			out, err := io.ReadAll(zr)
			if err == nil || len(out) > 1<<20 {
				img = out
			}
		}
	}
	copy(m.RAM[KernelPhy-RAMBase:], img)
	return nil
}

func (m *Machine) Boot(initrd []byte) {
	c := m.CPU
	c.Reset()
	p := uint32(ATAGPhy - RAMBase)
	put := func(v uint32) { binary.LittleEndian.PutUint32(m.RAM[p:], v); p += 4 }
	put(5)
	put(0x54410001)
	put(0)
	put(4096)
	put(0)
	put(4)
	put(0x54410002)
	put(0x04600000)
	put(0x80200000)
	put(3)
	put(0x54410007)
	put(m.BoardRev)
	if len(initrd) > 0 {
		start := uint32(0x88000000 + 240<<20 - uint32((len(initrd)+0xfffff)&^0xfffff))
		copy(m.RAM[start-RAMBase:], initrd)
		put(4)
		put(0x54420005)
		put(start)
		put(uint32(len(initrd)))
	}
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
	c.R[15] = KernelPhy
}

// Run advances the machine by approximately ns virtual nanoseconds.
func (m *Machine) Run(ns uint64) {
	end := m.NowNS + ns
	for m.NowNS < end {
		slice := 2000
		if m.CPU.Halted && !m.CPU.IRQLine {
			// idle: skip to next timer event
			next := end
			if m.regs[0x608c]&0x800 != 0 && m.vsyncNext < next {
				next = m.vsyncNext
			}
			if m.dmaNext != 0 && m.dmaNext < next {
				next = m.dmaNext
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
			n := m.CPU.Run(slice)
			m.nsFrac += uint64(n) * m.NSPerIns
			m.NowNS += m.nsFrac >> 10
			m.nsFrac &= 1023
		}
		for i := range m.timers {
			m.timers[i].update()
		}
		if len(m.conQ) != 0 {
			m.pumpConsole()
		}
		if m.dmaNext != 0 && m.dmaNext <= m.NowNS {
			m.dmaTick()
		}
		if m.NowNS >= m.vsyncNext {
			// 60 Hz frame interrupt from the display controller
			m.vsyncNext = m.NowNS + 16666667
			m.Vsyncs++
			// New display settings take effect at the start of a frame; the
			// display unit then clears the "dirty" bits the driver set to ask
			// for that. Some games wait for them before drawing the next page.
			m.regs[0x8000] &^= 1 << 3
			m.regs[0x8024] &^= 1 << 4
			m.regs[0x8058] &^= 1 << 4
			m.regs[0x807c] &^= 1 << 4
			m.regs[0x608c] |= 0x400
			m.SetIRQ(0, m.regs[0x608c]&0xc00 == 0xc00)
			if m.Vsyncs&1 == 0 {
				m.vipFrame() // the camera: 30 frames a second
			}
		}
	}
}

func (m *Machine) blockName(off uint32) string {
	switch {
	case off < 0x400:
		return "DMA"
	case off>>12 == 0x1:
		return "INTC"
	case off>>12 == 0x3:
		return "TIMER"
	case off>>12 == 0x6:
		return "DPC"
	case off>>12 == 0x8:
		return "MLC"
	case off>>12 == 0xa:
		return "ADC"
	case off>>12 == 0xf, off>>12 == 0x10, off>>12 == 0x11:
		return "SSPSPI"
	case off>>12 == 0x13, off>>12 == 0x19:
		return "SDHC"
	case off>>12 == 0x14:
		return "GPIO"
	case off>>12 == 0x18:
		return "PWM"
	case off>>12 == 0x1b:
		return "AUDIO"
	case off>>12 == 0x1c, off>>12 == 0x1d:
		return "I2C"
	case off>>12 == 0x1e:
		return "CLKPWR"
	case off>>12 == 0x2b:
		return "MCUS"
	case off>>12 >= 0x2c && off>>12 <= 0x2e:
		return "UART"
	case off >= 0x32000 && off < 0x32400:
		return "ALIVE"
	case off >= 0x32400 && off < 0x32800:
		return "RTC"
	case off>>12 == 0x3f:
		return "ECID"
	}
	return "?"
}

func (m *Machine) Read(addr uint32, size int) uint32 {
	if addr-IOBase < IOSize {
		off := addr - IOBase
		switch {
		case off>>12 == 0x1:
			return m.intc.read(off & 0xfff)
		case off>>12 == 0x3 && off&0xfff < 0x280:
			return m.timers[(off&0xfff)>>7].read(off & 0x7f)
		case off>>12 >= 0x2c && off>>12 <= 0x2e && off&0xf00 == 0:
			return m.uarts[(off>>12-0x2c)*2+(off>>7)&1].read(off & 0x7f)
		case off>>12 >= 0xf && off>>12 <= 0x11 && off&0xf80 == 0:
			return m.ssps[off>>12-0xf].read(off & 0x7f)
		case off < 0x400:
			return m.dmaRead(off)
		case off>>12 == 0x1c || off>>12 == 0x1d:
			return m.i2cs[off>>12-0x1c].read(off & 0xfff)
		case off>>12 == 0xa && off&0xf80 == 0:
			return m.adc.read(off & 0x7f)
		case off>>12 == 0x13 && off&0xf00 == 0:
			return m.sdhcs[0].read(off & 0xfc)
		case off>>12 == 0x19 && off&0xf00 == 0:
			return m.sdhcs[1].read(off & 0xfc)
		}
		v := m.regs[off&^3] >> ((off & 3) * 8)
		if off>>12 == 0x14 && off&0x3c == 0x18 && off&0xfff < 0x100 { // GPIO pad status
			port := (off & 0xfff) >> 6
			out, oe := m.regs[0x14000+port*0x40], m.regs[0x14004+port*0x40]
			v = (out&oe | m.GPIOIn[port]&^oe) >> ((off & 3) * 8)
		}
		switch off {
		case 0x32404: // RTCCNTREAD
			v = uint32(hostSeconds() + m.rtcOff)
		case 0x2b07c: // NFCONTROL: bit 15 = ready event pending
			v |= 0x8000 // the chip model finishes every operation at once
		case 0x2b0bc: // NFECCSTATUS: encode and decode finished, no errors
			v = 3
		}
		if off == 0x24010 { // USB OTG GRSTCTL: resets/flushes complete instantly
			v = v&^0x33 | 0x80000000
		}
		if m.Debug != nil && !m.seen[off] {
			m.seen[off] = true
			fmt.Fprintf(m.Debug, "[io] R%d %s+%03x (%08x) = %x  pc=%08x\n", size, m.blockName(off), off&0xfff, addr, v, m.CPU.R[15])
		}
		return v
	}
	if addr-0x2c000000 < 0x100 {
		return m.nandRead(addr-0x2c000000, size)
	}
	if m.Debug != nil && !m.seen[addr] {
		m.seen[addr] = true
		fmt.Fprintf(m.Debug, "[mem] R%d %08x pc=%08x\n", size, addr, m.CPU.R[15])
	}
	return 0
}

func (m *Machine) Write(addr uint32, size int, v uint32) {
	if addr-IOBase < IOSize {
		off := addr - IOBase
		switch {
		case off>>12 == 0x1:
			m.intc.write(m, off&0xfff, v)
			return
		case off>>12 == 0x3 && off&0xfff < 0x280:
			m.timers[(off&0xfff)>>7].write(off&0x7f, v)
			return
		case off>>12 >= 0x2c && off>>12 <= 0x2e && off&0xf00 == 0:
			m.uarts[(off>>12-0x2c)*2+(off>>7)&1].write(off&0x7f, v)
			return
		case off>>12 >= 0xf && off>>12 <= 0x11 && off&0xf80 == 0:
			m.ssps[off>>12-0xf].write(off&0x7f, v, size)
			return
		case off < 0x400:
			m.dmaWrite(off, v)
			return
		case off>>12 == 0x1c || off>>12 == 0x1d:
			m.i2cs[off>>12-0x1c].write(off&0xfff, v)
			return
		case off>>12 == 0xa && off&0xf80 == 0:
			m.adc.write(off&0x7f, v)
			return
		case off>>12 == 0x13 && off&0xf00 == 0:
			m.sdhcs[0].write(off&0xfc, v)
			return
		case off>>12 == 0x19 && off&0xf00 == 0:
			m.sdhcs[1].write(off&0xfc, v)
			return
		case off>>12 == 0x5 && off&0xfff < 0x800:
			m.vipWrite(off, size, v)
			return
		}
		if m.Debug != nil && !m.seen[off|0x80000000] {
			m.seen[off|0x80000000] = true
			fmt.Fprintf(m.Debug, "[io] W%d %s+%03x (%08x) <= %x  pc=%08x\n", size, m.blockName(off), off&0xfff, addr, v, m.CPU.R[15])
		}
		if off == 0x32400 && size == 4 { // RTCCNTWRITE: the clock is set
			m.rtcOff = int64(v) - hostSeconds()
		}
		if m.MLCTrace != nil && off>>12 == 0x8 && m.regs[off] != v {
			fmt.Fprintf(m.MLCTrace, "[mlc] %03x <= %08x (was %08x)\n", off&0xfff, v, m.regs[off])
		}
		if off>>12 == 0x14 && off&0x3c == 0x14 && off&0xfff < 0x100 { // GPIO interrupt pending: write 1 to clear
			m.regs[off&^3] &^= v << ((off & 3) * 8)
			m.gpioIRQ()
			return
		}
		if off>>12 == 0x14 && off&0x3c == 0x10 && off&0xfff < 0x100 { // GPIO interrupt enable
			defer m.gpioIRQ()
		}
		if off == 0x14040 { // GPIO B output: bit 12 is the SPI NOR chip select
			if v&(1<<12) != 0 && m.regs[0x14040]&(1<<12) == 0 {
				m.NOR.Deselect()
				m.spi0rx = m.spi0rx[:0]
			}
		}
		if off == 0x1e068 && m.regs[0x1e064]&8 != 0 {
			m.ResetRequested = true
		}
		if off == 0x2b07c && v&0x8000 != 0 {
			m.nandReady = false
		}
		if off == 0x24014 || off == 0x24004 {
			return // USB status registers are write-1-to-clear; no cable is ever plugged in
		}
		if off == 0x608c { // DPC control: bit 10 = vsync pending (write 1 to clear)
			pend := m.regs[0x608c] & 0x400
			if v&0x400 != 0 {
				pend = 0
			}
			m.regs[0x608c] = m.regs[0x608c]&^0xffff | v&0xfbff | pend
			m.SetIRQ(0, m.regs[0x608c]&0xc00 == 0xc00)
			return
		}
		sh := (off & 3) * 8
		var mask uint32 = 0xffffffff
		if size == 1 {
			mask = 0xff
		} else if size == 2 {
			mask = 0xffff
		}
		m.regs[off&^3] = m.regs[off&^3]&^(mask<<sh) | (v&mask)<<sh
		if off>>8 == 0x1e0 { // clock generator: the PLL rates may change
			m.pll = nil
		}
		return
	}
	if addr-0x2c000000 < 0x100 {
		m.nandWrite(addr-0x2c000000, size, v)
		return
	}
	if m.Debug != nil && !m.seen[addr|1] {
		m.seen[addr|1] = true
		fmt.Fprintf(m.Debug, "[mem] W%d %08x <= %x pc=%08x\n", size, addr, v, m.CPU.R[15])
	}
}

// ---- interrupt controller ----
type intc struct {
	ever  [2]uint32
	mask  [2]uint32 // 1 = masked
	lines [2]uint32
	mode  [2]uint32
}

func (i *intc) read(off uint32) uint32 {
	switch off {
	case 0x10:
		return i.mask[0]
	case 0x14:
		return i.mask[1]
	case 0x18:
		return i.mode[0]
	case 0x1c:
		return i.mode[1]
	case 0x20:
		return i.lines[0] &^ i.mask[0]
	case 0x24:
		return i.lines[1] &^ i.mask[1]
	}
	return 0
}
func (i *intc) write(m *Machine, off, v uint32) {
	switch off {
	case 0x10:
		i.logEnable(m, 0, v)
		i.mask[0] = v
	case 0x14:
		i.logEnable(m, 1, v)
		i.mask[1] = v
	case 0x18:
		i.mode[0] = v
	case 0x1c:
		i.mode[1] = v
	}
	m.updateIRQ()
}

func (i *intc) logEnable(m *Machine, w int, v uint32) {
	if m.Debug == nil {
		return
	}
	nw := ^v &^ i.ever[w]
	for b := 0; b < 32; b++ {
		if nw>>uint(b)&1 != 0 {
			fmt.Fprintf(m.Debug, "[intc] irq %d first enabled, lr=%08x\n", w*32+b, m.CPU.R[14])
		}
	}
	i.ever[w] |= ^v
}

func (m *Machine) updateIRQ() {
	m.CPU.IRQLine = (m.intc.lines[0]&^m.intc.mask[0])|(m.intc.lines[1]&^m.intc.mask[1]) != 0
}

// SetIRQ sets the level of a SoC interrupt line.
func (m *Machine) SetIRQ(n int, level bool) {
	if level {
		m.intc.lines[n>>5] |= 1 << uint(n&31)
	} else {
		m.intc.lines[n>>5] &^= 1 << uint(n&31)
	}
	m.updateIRQ()
}

// ---- timer ----
type timer struct {
	m              *Machine
	irq            int
	count, match   uint32
	ctrl           uint32 // bit5 pend, bit4 inten, bit3 run, 1:0 tclk
	clkenb, clkgen uint32
	lastNS         uint64
	fracNum        uint64
}

func (t *timer) hz() uint64 {
	src := (t.clkgen >> 2) & 7
	div := uint64((t.clkgen>>5)&0xff) + 1
	var base uint64
	if src < 2 {
		base = t.m.pllHz(int(src))
	} else {
		base = t.m.pllHz(1)
	}
	hz := base / div
	switch t.ctrl & 3 {
	case 0:
		hz /= 2
	case 1:
		hz /= 4
	case 2:
		hz /= 8
	}
	return hz
}

func (t *timer) running() bool { return t.ctrl&8 != 0 && t.clkenb&4 != 0 }

func (t *timer) update() {
	now := t.m.NowNS
	if !t.running() {
		t.lastNS = now
		return
	}
	hz := t.hz()
	if hz == 0 {
		t.lastNS = now
		return
	}
	el := now - t.lastNS
	t.lastNS = now
	t.fracNum += el * hz
	ticks := t.fracNum / 1000000000
	t.fracNum %= 1000000000
	if ticks == 0 {
		return
	}
	// distance to match
	dist := uint64(t.match - t.count)
	if t.match < t.count {
		dist = uint64(t.match) + (1 << 32) - uint64(t.count)
	}
	if dist == 0 {
		dist = uint64(t.match) + 1
	}
	if ticks >= dist {
		rem := ticks - dist
		period := uint64(t.match) + 1
		t.count = uint32(rem % period)
		t.ctrl |= 0x20
		t.updIRQ()
	} else {
		t.count += uint32(ticks)
	}
}

func (t *timer) updIRQ() { t.m.SetIRQ(t.irq, t.ctrl&0x30 == 0x30) }

// nextEvent returns the virtual time of the next match interrupt (0 = none).
func (t *timer) nextEvent() uint64 {
	if !t.running() || t.ctrl&0x10 == 0 {
		return 0
	}
	hz := t.hz()
	if hz == 0 {
		return 0
	}
	dist := uint64(t.match - t.count)
	if t.match <= t.count {
		dist = uint64(t.match) + 1 + (1<<32 - uint64(t.count))
		if t.match == t.count {
			dist = uint64(t.match) + 1
		}
	}
	return t.lastNS + (dist*1000000000-t.fracNum+hz-1)/hz
}

func (t *timer) read(off uint32) uint32 {
	switch off {
	case 0:
		t.update()
		return t.count
	case 4:
		return t.match
	case 8:
		return t.ctrl
	case 0x40:
		return t.clkenb
	case 0x44:
		return t.clkgen
	}
	return 0
}
func (t *timer) write(off, v uint32) {
	t.update()
	switch off {
	case 0:
		t.count = v
	case 4:
		t.match = v
	case 8:
		pend := t.ctrl & 0x20
		if v&0x20 != 0 {
			pend = 0
		}
		t.ctrl = v&^0x60 | pend
		t.updIRQ()
	case 0x40:
		t.clkenb = v
	case 0x44:
		t.clkgen = v
	}
}

// ---- UART ----
type uart struct {
	m      *Machine
	n      int
	regs   [0x80]byte
	intcon uint16
	rx     []byte
	IRQ    int
}

func (u *uart) read(off uint32) uint32 {
	switch off &^ 1 {
	case 0x08: // TRSTATUS
		v := uint32(6)
		if len(u.rx) > 0 {
			v |= 1
		}
		return v
	case 0x0c: // FSTATUS
		n := len(u.rx)
		if n > 15 {
			n = 15
		}
		return uint32(n)
	case 0x12:
		if len(u.rx) > 0 {
			b := u.rx[0]
			u.rx = u.rx[1:]
			u.upd()
			return uint32(b)
		}
		return 0
	case 0x18:
		return uint32(u.intcon)
	}
	return uint32(binary.LittleEndian.Uint16(u.regs[off&^1:]))
}

func (u *uart) write(off, v uint32) {
	switch off &^ 1 {
	case 0x10:
		if u.m.Console != nil {
			u.m.Console.Write([]byte{byte(v)})
		}
		u.intcon |= 1 // tx done
		u.upd()
		return
	case 0x18:
		pend := u.intcon & 0xf &^ uint16(v&0xf)
		u.intcon = uint16(v)&0xf0 | pend
		if len(u.rx) > 0 {
			u.intcon |= 2
		}
		u.upd()
		return
	}
	binary.LittleEndian.PutUint16(u.regs[off&^1:], uint16(v))
}

func (u *uart) upd() {
	if len(u.rx) > 0 {
		u.intcon |= 2
	}
	if u.intcon&0x10 != 0 {
		u.intcon |= 1 // transmitter is always ready
	}
	if u.IRQ != 0 {
		u.m.SetIRQ(u.IRQ, (u.intcon>>4)&u.intcon&0xf != 0)
	}
}

// ConsoleInput feeds bytes to the serial console (UART0).
func (m *Machine) ConsoleInput(b []byte) { m.conQ = append(m.conQ, b...) }

func (m *Machine) pumpConsole() {
	u := &m.uarts[0]
	if len(m.conQ) == 0 || len(u.rx) != 0 || m.NowNS < m.conNext {
		return
	}
	u.rx = append(u.rx, m.conQ[0])
	m.conQ = m.conQ[1:]
	m.conNext = m.NowNS + 200000 // paced like a serial line
	u.upd()
}

// AliveRegs returns the always-on scratch registers, which survive a reset.
func (m *Machine) AliveRegs() map[uint32]uint32 {
	out := map[uint32]uint32{}
	for k, v := range m.regs {
		if k >= 0x32000 && k < 0x32400 {
			out[k] = v
		}
	}
	return out
}

// SetAliveRegs restores registers saved by AliveRegs.
func (m *Machine) SetAliveRegs(r map[uint32]uint32) {
	for k, v := range r {
		m.regs[k] = v
	}
}
