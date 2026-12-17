// Package lf1000 emulates LeapFrog's LF1000 board (MagicEyes "Pollux" SoC,
// ARM926EJ-S): the Didj. The chip is the LF2000's ancestor and most blocks
// (interrupt controller, timers, UARTs, GPIO, NAND controller, display) are
// the same designs at other addresses; see "Didj hardware notes".
package lf1000

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"time"

	"leapemu/core/arm"
	"leapemu/core/gles"
	"leapemu/systems/lf2000"
)

const (
	RAMSize = 32 << 20 // the Didj's
	// ExplorerRAMSize is the Leapster Explorer's memory: 46 MB for Linux and
	// 18 MB from 0x02E00000 for pictures and video.
	ExplorerRAMSize = 64 << 20
	KernelPhy       = 0x8000
	ATAGPhy         = 0x3000 // the machine description's boot_params
	MachID          = 1235   // ARM-LF1000 (the Didj kernel's machine number)
	// ExplorerMachID is the Leapster Explorer kernel's number for the same
	// board (ARM-LF1000 too, registered later).
	ExplorerMachID = 2028
	// ExplorerBoardID is the board ID Hopper gives a Leapster Explorer: one
	// of those its start-up script takes for "Emerald" (1, 2, 6, 7, A).
	ExplorerBoardID = 0xA
	IOBase          = 0xC0000000
	IOSize          = 0x00020000
	Crystal         = 27000000

	// DefaultCmdline is what the Didj's boot loader (lightning-boot) passes:
	// 18 MB for Linux, the rest of the 32 MB for pictures and 3D.
	DefaultCmdline = "mem=18M init=/sbin/init console=ttyS0,115200 root=31:04 ro rootflags=noatime rootfstype=jffs2 ubi.mtd=Brio ubi.mtd=prg_Brio ubi.mtd=Cartridge ubi.mtd=EXT ubi.mtd=prg_EXT"
)

// Register offsets from IOBase.
const (
	offIC     = 0x0800
	offTimer  = 0x1800
	offDPC    = 0x3000
	offMLC    = 0x4000
	offADC    = 0x5000
	offGPIO   = 0xA000
	offAudio  = 0xD800
	offCLKPWR = 0xF000
	offRTC    = 0xF080
	offMCUS   = 0x15800
	offUART   = 0x16000
	offALIVE  = 0x19000

	nfControl   = offMCUS + 0x74
	nfECCStatus = offMCUS + 0x8C
)

type Machine struct {
	CPU *arm.CPU
	RAM []byte

	NowNS    uint64
	NSPerIns uint64 // virtual ns per instruction (x1024)
	nsFrac   uint64

	intc    intc
	timers  [5]timer
	uarts   [4]uart
	adc     adc
	ssps    [3]ssp
	dma     [8]dmaCh
	dmaNext uint64
	// AudioOut receives 32 kHz 16-bit stereo samples as the system plays them.
	AudioOut func(pcm []byte)
	GPIOIn   [3]uint32 // pad levels of ports A, B, C (buttons are active low)
	Flash    *lf2000.NAND
	Cart     *CartNAND
	ECart    *lf2000.NAND // a Leapster Explorer cartridge (large pages), in place of Cart
	regs     map[uint32]uint32
	seen     map[uint32]bool

	Console io.Writer
	Debug   io.Writer
	Cmdline string
	MachID  uint64 // machine number given to the kernel (MachID unless set)

	conQ      []byte
	conNext   uint64
	vsyncNext uint64
	Vsyncs    uint64

	PowerOffRequested bool
	rtcOff            int64 // the Didj's clock less the host's, in seconds (set by writes)
	GL                *gles.GL
	GLTrace           io.Writer
	glShown           uint64
	swapVsync         uint64
	glAddr            uint32
	ResetRequested    bool
	i2c               *i2cState // the Explorer's I2C buses (nil on the Didj); last, and not saved
}

func New() *Machine { return NewRAM(RAMSize) }

// NewRAM makes a machine with ramSize bytes of memory (RAMSize for a Didj,
// ExplorerRAMSize for a Leapster Explorer).
func NewRAM(ramSize int) *Machine {
	m := &Machine{RAM: make([]byte, ramSize), regs: map[uint32]uint32{}, seen: map[uint32]bool{}}
	m.CPU = arm.New(m.RAM, 0, m)
	m.CPU.V5 = true
	m.CPU.MIDR = 0x41069265     // ARM926EJ-S r0p5
	m.CPU.RamAlias = 0x20000000 // the block-addressed view used for video planes
	m.SetSpeed(390)             // ARM926 at 393 MHz
	for i := range m.timers {
		m.timers[i].m = m
		m.timers[i].irq = []int{4, 11, 15, 21, 43}[i]
	}
	for i := range m.uarts {
		m.uarts[i].m = m
	}
	m.uarts[0].IRQ = 10
	m.adc.m = m
	for i := range m.adc.Channel {
		m.adc.Channel[i] = 0x300
	}
	for i := range m.GPIOIn {
		m.GPIOIn[i] = 0xffffffff
	}
	m.Cmdline = DefaultCmdline
	m.initGL()
	// clocks as the boot loader leaves them (lightning-boot clock.h)
	m.regs[offCLKPWR+4] = 55<<18 | 801<<8 | 0 // PLL0 393.2 MHz
	m.regs[offCLKPWR+8] = 9<<18 | 196<<8 | 2  // PLL1 147 MHz
	return m
}

// SetSpeed sets the virtual CPU speed in million instructions per second.
func (m *Machine) SetSpeed(mips int) { m.NSPerIns = 1024 * 1000 / uint64(mips) }

func (m *Machine) pllHz(n int) uint64 {
	v := m.regs[offCLKPWR+4+uint32(n)*4]
	p, mm, s := (v>>18)&0x3f, (v>>8)&0x3ff, v&0xff
	if p == 0 {
		return 0
	}
	return uint64(Crystal) * uint64(mm) / uint64(p<<s)
}

// LoadKernel takes the Didj's kernel.bin (LeapFrog's container with a boot
// picture and a u-boot uImage), a uImage or a raw kernel image.
func (m *Machine) LoadKernel(img []byte) error {
	if len(img) > 8 && binary.LittleEndian.Uint32(img) == 0x12345678 {
		i := bytes.Index(img, []byte{0x27, 0x05, 0x19, 0x56})
		if i < 0 {
			return fmt.Errorf("no kernel in kernel.bin")
		}
		img = img[i:]
	}
	if len(img) > 64 && binary.BigEndian.Uint32(img) == 0x27051956 {
		n := binary.BigEndian.Uint32(img[12:])
		img = img[64:]
		if int(n) <= len(img) {
			img = img[:n]
		}
	}
	if i := bytes.Index(img, []byte{0x1f, 0x8b, 0x08}); i >= 0 && i < 0x10000 {
		zr, err := gzip.NewReader(bytes.NewReader(img[i:]))
		if err == nil {
			zr.Multistream(false)
			if out, err := io.ReadAll(zr); err == nil || len(out) > 1<<20 {
				img = out
			}
		}
	}
	if len(img) > len(m.RAM)-KernelPhy {
		return fmt.Errorf("kernel too large")
	}
	copy(m.RAM[KernelPhy:], img)
	return nil
}

// Boot sets up the boot tags and starts the kernel.
func (m *Machine) Boot() {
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
	put(0x54410002) // ATAG_MEM
	put(uint32(len(m.RAM)))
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
	if m.MachID == ExplorerMachID && m.regs[offALIVE+0x18] == 0 {
		// what the Explorer's boot loader leaves in the always-on scratch
		// word: boot image PLAY (bits 6-7 = 1), request PLAY (bits 3-5 = 0)
		// and the board ID (bits 8-12), one the system takes for an
		// Explorer ("Emerald")
		m.regs[offALIVE+0x18] = 1<<6 | ExplorerBoardID<<8
	}
	if m.MachID == ExplorerMachID {
		// ADC channel 3 tells the Explorer's power driver what powers it:
		// low (up to 278) is AA batteries; Hopper's default reads as an
		// adapter, which the system takes for a USB cable to a PC
		m.adc.Channel[3] = 0x80
	}
	c.R[0] = 0
	c.R[1] = MachID
	if m.MachID != 0 {
		c.R[1] = uint32(m.MachID)
	}
	c.R[2] = ATAGPhy
	c.R[15] = KernelPhy
}

// Run advances the machine by about ns virtual nanoseconds.
func (m *Machine) Run(ns uint64) {
	end := m.NowNS + ns
	for m.NowNS < end {
		if m.CPU.Halted && !m.CPU.IRQLine {
			next := end
			if m.vsyncNext < next {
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
			n := m.CPU.Run(2000)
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
			m.vsyncNext = m.NowNS + 16666667
			m.Vsyncs++
			m.vsync()
		}
	}
}

func BlockName(off uint32) string {
	switch {
	case off < 0x400:
		return "DMA"
	case off>>11 == 1:
		return "INTC"
	case off>>11 == 3:
		return "TIMER"
	case off>>12 == 3:
		return "DPC"
	case off>>12 == 4:
		return "MLC"
	case off>>12 == 5:
		return "ADC"
	case off >= 0x7800 && off < 0x9000:
		return "SPI"
	case off>>12 == 0xA:
		return "GPIO"
	case off>>11 == 0x18:
		return "PWM"
	case off>>11 == 0x1B:
		return "AUDIO"
	case off>>12 == 0xE:
		return "I2C"
	case off >= 0xF000 && off < 0xF080:
		return "CLKPWR"
	case off >= 0xF080 && off < 0xF100:
		return "RTC"
	case off>>11 == 0x2B:
		return "MCUS"
	case off>>12 == 0x16:
		return "UART"
	case off>>12 == 0x18:
		return "UDC"
	case off>>12 == 0x19:
		return "ALIVE"
	case off>>12 == 0x1A:
		return "GA3D"
	}
	return "?"
}

func (m *Machine) uartAt(off uint32) *uart {
	if off>>12 != 0x16 || off&0x700 != 0 {
		return nil
	}
	return &m.uarts[(off>>11&1)*2+(off>>7&1)]
}

func (m *Machine) Read(addr uint32, size int) uint32 {
	if addr-IOBase < IOSize {
		off := addr - IOBase
		switch {
		case off < 0x400:
			return m.dmaRead(off)
		case off>>11 == 1:
			return m.intc.read(off & 0x7ff)
		case off >= offTimer && off < offTimer+0x280:
			return m.timers[(off-offTimer)>>7].read(off & 0x7f)
		case off>>12 == 0x16:
			if u := m.uartAt(off); u != nil {
				return u.read(off & 0x7f)
			}
		case off>>12 == 5 && off&0xf80 == 0:
			return m.adc.read(off & 0x7f)
		case off>>12 == 0xE && m.i2c != nil && off&0x7ff < 0x100:
			return m.i2c.bus[(off>>11)&1].read(off & 0xff)
		case off >= 0x7800 && off < 0x9000 && off&0x780 == 0:
			return m.ssps[(off-0x7800)>>11].read(off & 0x7f)
		}
		v := m.regs[off&^3] >> ((off & 3) * 8)
		if off>>12 == 0xA && off&0x3c == 0x18 && off&0xfff < 0xc0 { // GPIO pad levels
			port := (off & 0xfff) >> 6
			v = m.pad(port) >> ((off & 3) * 8)
		}
		switch off &^ 3 {
		case nfControl:
			v |= 1<<15 | 1<<9 // ready event pending, chip ready
			if m.MachID == ExplorerMachID {
				v |= 1 << 5 // booted from NAND (the Explorer's kernel asks)
			}
		case nfECCStatus:
			v = 3 // encode and decode finished, no errors
		case offRTC + 4: // RTCCNTREAD
			v = uint32(hostSeconds() + m.rtcOff)
		case offCLKPWR + 0x7c: // PWRMODE: PLL change done at once
			v &^= 1 << 15
		}
		if m.Debug != nil && (!m.seen[off] || m.Trace(off)) {
			m.seen[off] = true
			fmt.Fprintf(m.Debug, "[io] R%d %s+%03x (%08x) = %x  pc=%08x\n", size, BlockName(off), off&0x7ff, addr, v, m.CPU.R[15])
		}
		return v
	}
	if addr&^0x80000000-0x2c000000 < 0x100 {
		return m.nandRead((addr&^0x80000000)-0x2c000000, size)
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
		case off < 0x400:
			m.dmaWrite(off, v, size)
			return
		case off>>11 == 1:
			m.intc.write(m, off&0x7ff, v)
			return
		case off >= offTimer && off < offTimer+0x280:
			m.timers[(off-offTimer)>>7].write(off&0x7f, v)
			return
		case off>>12 == 0x16:
			if u := m.uartAt(off); u != nil {
				u.write(off&0x7f, v)
				return
			}
		case off>>12 == 5 && off&0xf80 == 0:
			m.adc.write(off&0x7f, v)
			return
		case off>>12 == 0xE && m.i2c != nil && off&0x7ff < 0x100:
			m.i2c.bus[(off>>11)&1].write(off&0xff, v)
			return
		case off >= 0x7800 && off < 0x9000 && off&0x780 == 0:
			m.ssps[(off-0x7800)>>11].write(off&0x7f, v, size)
			return
		}
		if m.Debug != nil && (!m.seen[off|0x80000000] || m.Trace(off)) {
			m.seen[off|0x80000000] = true
			fmt.Fprintf(m.Debug, "[io] W%d %s+%03x (%08x) <= %x  pc=%08x\n", size, BlockName(off), off&0x7ff, addr, v, m.CPU.R[15])
		}
		if off>>12 == 0xA && off&0x3c == 0x14 && off&0xfff < 0xc0 { // GPIO interrupt pending: write 1 to clear
			m.regs[off&^3] &^= v << ((off & 3) * 8)
			port := (off & 0xfff) >> 6
			p := m.pad(port)
			m.gpioDetect(port, p) // a level that still holds latches again
			return
		}
		if off>>12 == 0xA && off&0xfff < 0xc0 && (off&0x3c == 0x10 || off&0x3c == 0x08 || off&0x3c == 0x0c) {
			port := (off & 0xfff) >> 6
			p := m.pad(port)
			defer m.gpioDetect(port, p)
		}
		if off&^3 == offDPC+0x8c && off&3 == 0 { // DPCCTRL0: bit 10 pending, write 1 to clear
			pend := m.regs[offDPC+0x8c] & 0x400
			if v&0x400 != 0 {
				pend = 0
			}
			m.regs[offDPC+0x8c] = m.regs[offDPC+0x8c]&^0xffff | v&0xfbff | pend
			m.SetIRQ(0, m.regs[offDPC+0x8c]&0xc00 == 0xc00)
			return
		}
		if m.MachID == ExplorerMachID && (off == offALIVE+0x10 || off == offALIVE+0x14) && size == 4 {
			// the always-on scratch word: +0x10 clears bits, +0x14 sets them
			if off == offALIVE+0x10 {
				m.regs[offALIVE+0x18] &^= v
			} else {
				m.regs[offALIVE+0x18] |= v
			}
			return
		}
		if off == offRTC && size == 4 { // RTCCNTWRITE
			m.rtcOff = int64(v) - hostSeconds()
		}
		if off&^3 == nfControl {
			// bit 15 (event pending) is cleared by writing 1
			v &^= 1 << 15
		}
		sh := (off & 3) * 8
		var mask uint32 = 0xffffffff
		if size == 1 {
			mask = 0xff
		} else if size == 2 {
			mask = 0xffff
		}
		m.regs[off&^3] = m.regs[off&^3]&^(mask<<sh) | (v&mask)<<sh
		return
	}
	if addr&^0x80000000-0x2c000000 < 0x100 {
		m.nandWrite((addr&^0x80000000)-0x2c000000, size, v)
		return
	}
	if m.Debug != nil && !m.seen[addr|1] {
		m.seen[addr|1] = true
		fmt.Fprintf(m.Debug, "[mem] W%d %08x <= %x pc=%08x\n", size, addr, v, m.CPU.R[15])
	}
}

// hostSeconds is the host's clock (Unix seconds), which the Didj's real-time
// clock follows. Without a running clock the Didj's start-up script sets
// the date to 1 January 2008, 01:01, and a user who signs in after about
// 01:02 (some 90 s after switching on) can't start a game: pressing A on
// the game does nothing.
var hostSeconds = func() int64 {
	now := time.Now() // in the PC's own time zone: the Didj and the Explorer have none set
	_, zone := now.Zone()
	return now.Unix() + int64(zone)
}

// Trace, when set, logs every access to the registers it accepts.
var TraceRegs func(off uint32) bool

func (m *Machine) Trace(off uint32) bool { return TraceRegs != nil && TraceRegs(off) }

// vsync starts a display frame: new layer settings take effect (the MLC
// clears the "dirty" bits the driver set to ask for that) and the DPC raises
// its frame interrupt (DPCCTRL0 bit 10 pending, bit 11 enable).
func (m *Machine) vsync() {
	m.regs[offMLC] &^= 1 << 3
	m.regs[offMLC+0x24] &^= 1 << 4
	m.regs[offMLC+0x58] &^= 1 << 4
	m.regs[offMLC+0x7c] &^= 1 << 4
	m.regs[offDPC+0x8c] |= 0x400
	m.SetIRQ(0, m.regs[offDPC+0x8c]&0xc00 == 0xc00)
}

func (m *Machine) gpioIRQ() {
	any := false
	for p := uint32(0); p < 3; p++ {
		if m.regs[offGPIO+0x14+p*0x40]&m.regs[offGPIO+0x10+p*0x40] != 0 {
			any = true
		}
	}
	m.SetIRQ(13, any)
}

// ---- NAND (static bus bank 11: data +0x00, command +0x10, address +0x18) ----

type nandChip interface {
	Command(byte)
	Address(byte)
	GetByte() byte
	PutByte(byte)
}

func (m *Machine) nandSel() nandChip {
	if m.regs[nfControl]&1 == 0 {
		return m.Flash
	}
	if m.ECart != nil {
		return m.ECart
	}
	if m.Cart == nil {
		return nil
	}
	return m.Cart
}

func (m *Machine) nandRead(off uint32, size int) uint32 {
	n := m.nandSel()
	if off != 0 || n == nil {
		return 0
	}
	var v uint32
	for i := 0; i < size; i++ {
		v |= uint32(n.GetByte()) << (8 * uint(i))
	}
	return v
}

func (m *Machine) nandWrite(off uint32, size int, v uint32) {
	n := m.nandSel()
	if n == nil {
		return
	}
	switch off {
	case 0x00:
		for i := 0; i < size; i++ {
			n.PutByte(byte(v >> (8 * uint(i))))
		}
	case 0x10:
		n.Command(byte(v))
	case 0x18:
		n.Address(byte(v))
	}
}

// FlashData reads n bytes of the built-in flash from byte offset off
// (page data only).
func (m *Machine) FlashData(off, n int) []byte {
	out := make([]byte, n)
	ps := m.Flash.PageSize
	for i := 0; i < n; i += ps {
		d := m.Flash.PageData(uint32((off + i) / ps))
		if d == nil {
			for j := i; j < i+ps && j < n; j++ {
				out[j] = 0xff
			}
			continue
		}
		copy(out[i:], d[:ps])
	}
	return out
}

// ExplorerCmdline is the kernel command line Hopper gives a Leapster
// Explorer: 46 MB for Linux (the rest holds pictures and video), the root
// file system on the RFS partition's UBI volume, and the flash partitions
// of the kernel's own table with Bulk ending at 448 MB, where Hopper keeps
// a "Hopper" partition for files it puts on the console (a 512 MB chip),
// then the two copies of the factory data ("MfgData0" and "MfgData1",
// kept in NOR flash on a real Explorer).
const ExplorerCmdline = "mem=46M console=ttyS0,115200 ubi.mtd=RFS root=ubi0:ubi_rfs rootfstype=ubifs rw init=/sbin/init " +
	"mtdparts=lf1000-base:1M(Emerald_Boot),1M(I18n_Screens),8M(Kernel),86M(RFS),352M(Bulk),63M(Hopper),128k(MfgData0),128k(MfgData1)"

// Explorer flash layout (the kernel's partition table, and Hopper's own).
const (
	ExplorerScreens = 0x00100000
	ExplorerKernel  = 0x00200000
	ExplorerRFS     = 0x00a00000
	ExplorerBulk    = 0x06000000
	ExplorerHopper  = 0x1c000000
	ExplorerMfgData = 0x1ff00000 // MfgData0, and MfgData1 128 KB on
	ExplorerFlash   = 0x20000000 // 512 MB
)

// ExplorerFlashID is a 512 MB Micron chip (2K pages, 1-bit ECC).
var ExplorerFlashID = []byte{0x2C, 0xDC, 0x90, 0x95, 0x56}

// NewExplorer makes a Leapster Explorer: the LF1000 board with 64 MB, the
// Explorer kernel's machine number, the boot loader's status word and the
// quirks its kernel relies on.
func NewExplorer() *Machine {
	m := NewRAM(ExplorerRAMSize)
	m.MachID = ExplorerMachID
	m.Cmdline = ExplorerCmdline
	m.i2c = newI2C(m)
	m.CPU.SetStaleSection(0xfc000000, 0xc0000000)
	m.CPU.SetRAMMirror(0x80000000)
	return m
}
