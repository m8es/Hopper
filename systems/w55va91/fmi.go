package w55va91

import (
	"encoding/binary"
	"fmt"
)

// The FMI (Flash Memory Interface) at 0xFFF09000 holds the SD card port and
// the NAND port, with a DMA engine and a 1 KB buffer between them and memory.
// Register layout as in Nuvoton's W55FA93 family ("SIC"), confirmed against
// the V.Reader's own SD driver (w55va91_sdio.ko):
//
//	+0x000..0x3ff  buffer (the 136-bit R2 response arrives here, byte by byte)
//	+0x400 DMACCSR, +0x408 DMACSAR (memory address), +0x40c DMACBCR
//	+0x800 FMICR, +0x804 FMIIER, +0x808 FMIISR
//	+0x820 SDCR: bit 0 send command, 1 read 48-bit response, 2 read data,
//	       3 write data, 4 read 136-bit response, 14 reset; bits 8-13 command
//	       number; bits 16-23 block count. A bit clears when its step is done.
//	+0x824 SDARG, +0x828 SDIER, +0x82c SDISR (write 1 to clear): bit 0 block
//	       transfer done, 2 response CRC good, 3 data CRC good, 16 card absent
//	+0x830 SDRSP0 = response bits 47..16, +0x834 SDRSP1 = bits 15..8
//	+0x838 SDBLEN (block length - 1), +0x83c SDTMOUT
//
// The FMI interrupt is 22. The card-detect switch is GPIO +0x4C bit 3 (low =
// a card is in), with interrupt 4.

const (
	fmiReg  = 0xfff09000
	gpioReg = 0xfff84000

	IRQFMI  = 22
	IRQGPIO = 4
)

type fmi struct {
	m   *Machine
	buf [0x400]byte
	r   map[uint32]uint32

	sdcr, sdier, sdisr uint32
	rsp0, rsp1         uint32
	sar                uint32

	card sdCard
	nand nandPort
	nlog int
}

// sdCard is an SD card (standard capacity, byte addressing) backed by an image.
type sdCard struct {
	Image []byte
	Dirty bool
	dirty map[int]bool // 64 KiB chunks written since TakeSDChanges
	rca   uint32
	app   bool // the next command is an application command (after CMD55)
	state uint32
	blen  uint32
	addr  uint32 // where the next data transfer starts
	write bool   // the pending data transfer writes
}

// SDChunkBits sets the size of the pieces TakeSDChanges reports (64 KiB).
const SDChunkBits = 16

// TakeSDChanges lists the 64 KiB pieces of the card image written since the
// last call, so they can be saved.
func (m *Machine) TakeSDChanges() []int {
	c := &m.fmi.card
	var out []int
	for k := range c.dirty {
		out = append(out, k)
	}
	c.dirty = nil
	c.Dirty = false
	return out
}

// SDImage is the card image in the slot (changed in place by writes).
func (m *Machine) SDImage() []byte { return m.fmi.card.Image }

// InsertSD puts an SD card image in the slot (nil: empty). The image is
// written in place.
func (m *Machine) InsertSD(img []byte) {
	m.fmi.card = sdCard{Image: img, blen: 512}
}

func (f *fmi) read(r uint32) uint32 {
	switch {
	case r < 0x400:
		return binary.LittleEndian.Uint32(f.buf[r&^3:])
	}
	if v, ok := f.nandRead(r); ok {
		return v
	}
	switch r {
	case 0x408:
		return f.sar
	case 0x820:
		return f.sdcr
	case 0x828:
		return f.sdier
	case 0x82c:
		v := f.sdisr | 1<<7 // bit 7: DAT0 high, the card is never busy
		if f.card.Image == nil {
			v |= 1 << 16
		}
		return v
	case 0x830:
		return f.rsp0
	case 0x834:
		return f.rsp1
	}
	return f.r[r]
}

// readByte serves the driver's byte-wise copy of the R2 response.
func (f *fmi) readByte(r uint32) uint32 {
	if r < 0x400 {
		return uint32(f.buf[r])
	}
	return f.read(r&^3) >> (8 * (r & 3)) & 0xff
}

func (f *fmi) write(r, v uint32) {
	if f.m.Debug != nil && f.nlog < 400 {
		f.nlog++
		fmt.Fprintf(f.m.Debug, "[fmi] W +%03x = %08x pc=%08x\n", r, v, f.m.CPU.R[15])
	}
	if r < 0x400 {
		binary.LittleEndian.PutUint32(f.buf[r&^3:], v)
		return
	}
	if f.nandWrite(r, v) {
		return
	}
	switch r {
	case 0x408:
		f.sar = v
	case 0x820:
		f.sdcr = v
		f.run()
	case 0x800: // FMICR: bit 0 resets the FMI and clears at once
		f.r[r] = v &^ 1
	case 0x400: // DMACCSR: bit 1 resets the DMA engine and clears at once
		f.r[r] = v &^ 2
	case 0x828:
		f.sdier = v
	case 0x82c:
		f.sdisr &^= v
	default:
		f.r[r] = v
	}
	f.m.aic.update()
}

func (f *fmi) pending() bool {
	return f.sdisr&f.sdier&0xffff != 0 || f.nand.isr&f.nand.ier&1 != 0
}

// run carries out whatever the command register asks, at once.
func (f *fmi) run() {
	c := &f.card
	cmd := (f.sdcr >> 8) & 0x3f
	if f.sdcr&(1<<14) != 0 { // reset
		f.sdcr &^= 1 << 14
		return
	}
	f.sdcr &^= 1<<5 | 1<<6 // the 74 and 8 start-up clocks go out at once
	if f.sdcr&1 != 0 {     // command out
		f.sdcr &^= 1
		if c.Image == nil {
			f.sdcr &^= 0x1e // no card: nothing answers
			return
		}
		resp, long := f.command(cmd, f.r[0x824])
		if f.m.Debug != nil && f.nlog < 200 {
			f.nlog++
			fmt.Fprintf(f.m.Debug, "[sd] CMD%d arg=%08x sdcr=%08x -> %08x\n", cmd, f.r[0x824], f.sdcr, resp)
		}
		if f.sdcr&2 != 0 {
			f.rsp0 = uint32(cmd)<<24 | resp>>8
			if cmd == 41 {
				f.rsp0 = 0x3f<<24 | resp>>8 // R3 carries no command number
			}
			f.rsp1 = resp & 0xff
			f.sdcr &^= 2
			f.sdisr |= 1 << 2
		}
		if f.sdcr&(1<<4) != 0 {
			f.buf[0] = 0x3f
			copy(f.buf[1:17], long[:])
			f.sdcr &^= 1 << 4
			f.sdisr |= 1 << 2
		}
	} else if f.sdcr&(1<<4) != 0 && c.Image != nil {
		f.sdcr &^= 1 << 4
	}
	if f.sdcr&(1<<2) != 0 { // data in
		f.transfer(false)
		f.sdcr &^= 1 << 2
	}
	if f.sdcr&(1<<3) != 0 { // data out
		f.transfer(true)
		f.sdcr &^= 1 << 3
	}
}

// transfer moves blocks between the card and memory by DMA.
func (f *fmi) transfer(out bool) {
	c := &f.card
	n := (f.sdcr >> 16) & 0xff
	if n == 0 {
		n = 1
	}
	blen := (f.r[0x838] & 0x7ff) + 1
	ram := f.m.RAM
	for i := uint32(0); i < n; i++ {
		src := int(c.addr) + int(i*blen)
		dst := int(f.sar) + int(i*blen)
		if dst+int(blen) > len(ram) {
			break
		}
		if out {
			if src+int(blen) <= len(c.Image) {
				copy(c.Image[src:], ram[dst:dst+int(blen)])
				c.Dirty = true
				if c.dirty == nil {
					c.dirty = map[int]bool{}
				}
				c.dirty[src>>SDChunkBits] = true
			}
		} else {
			if src+int(blen) <= len(c.Image) {
				copy(ram[dst:dst+int(blen)], c.Image[src:])
			} else {
				for k := 0; k < int(blen); k++ {
					ram[dst+k] = 0xff
				}
			}
		}
	}
	c.addr += n * blen
	f.sdisr |= 1 | 1<<3 // block transfer done, data CRC good
}

// command answers one SD command: a 32-bit payload for 48-bit responses and
// the 128 bits of a long one.
func (f *fmi) command(cmd, arg uint32) (uint32, [16]byte) {
	c := &f.card
	var long [16]byte
	app := c.app
	c.app = false
	status := func() uint32 { return c.state<<9 | 1<<8 } // READY_FOR_DATA
	switch {
	case cmd == 0:
		c.state = 0
		c.rca = 0
	case cmd == 8:
		return arg & 0xfff, long
	case cmd == 55:
		c.app = true
		return status() | 1<<5, long
	case cmd == 41 && app: // ACMD41: powered up, standard capacity, 2.7-3.6 V
		c.state = 1
		return 0x80ff8000, long
	case cmd == 2: // CID
		c.state = 2
		copy(long[:], []byte{0x03, 'H', 'P', 'H', 'O', 'P', 'P', 'R', 0x10, 0x12, 0x34, 0x56, 0x78, 0x01, 0x9b, 0x01})
		return 0, long
	case cmd == 3:
		c.state = 3
		c.rca = 0x1234
		return c.rca<<16 | 0x0500, long
	case cmd == 9: // CSD version 1
		long = csd(uint64(len(c.Image)))
		return 0, long
	case cmd == 7:
		c.state = 4
		return status(), long
	case cmd == 16:
		c.blen = arg
		return status(), long
	case cmd == 17 || cmd == 18:
		c.addr = arg
		c.state = 5
		r := status()
		return r, long
	case cmd == 24 || cmd == 25:
		c.addr = arg
		c.state = 6
		return status(), long
	case cmd == 12:
		r := status()
		c.state = 4
		return r, long
	case cmd == 13:
		return status(), long
	case cmd == 6 && app, cmd == 42 && app, cmd == 51 && app:
		return status(), long
	}
	return status(), long
}

// csd builds a version 1 CSD for an image of n bytes (512-byte blocks).
func csd(n uint64) [16]byte {
	// capacity = (C_SIZE+1) * 2^(C_SIZE_MULT+2) * 2^READ_BL_LEN
	readBL, mult := uint64(9), uint64(7)
	for n > 4096*(1<<(mult+2))<<readBL && readBL < 11 {
		readBL++
	}
	cs := n/((1<<(mult+2))<<readBL) - 1
	if cs > 4095 {
		cs = 4095
	}
	var b [16]byte
	set := func(hi, lo int, v uint64) { // bits hi..lo of the 128-bit register
		for i := lo; i <= hi; i++ {
			if v>>(i-lo)&1 != 0 {
				b[15-i/8] |= 1 << (i % 8)
			}
		}
	}
	set(127, 126, 0)    // CSD version 1
	set(119, 112, 0x0e) // TAAC
	set(111, 104, 0)    // NSAC
	set(103, 96, 0x32)  // TRAN_SPEED 25 MHz
	set(95, 84, 0x5b5)  // CCC
	set(83, 80, readBL)
	set(73, 62, cs)
	set(49, 47, mult)
	set(46, 46, 1)    // ERASE_BLK_EN
	set(45, 39, 0x7f) // SECTOR_SIZE
	set(28, 26, 2)    // R2W_FACTOR
	set(25, 22, 9)    // WRITE_BL_LEN
	set(0, 0, 1)
	return b
}

// gpio is the GPIO block at 0xFFF84000: plain registers, except the
// interrupt status at +0xB8 (write 1 to clear), which raises interrupt 4.
// Only the SD card-detect pin (port +0x4C, bit 3, low = a card is in) is
// modelled.
type gpio struct {
	m        *Machine
	r        map[uint32]uint32
	isr      uint32
	signaled bool            // the card's insertion has been reported
	power    bool            // the power button is held
	keys     [KeyRows]uint32 // keypad: the columns held down in each row
}

// Inputs: port C (+0x2C) bit 0 is the power button, low when pressed, and
// bit 6 the cartridge switch (nand.go); port E (+0x4C) bit 3 is the SD
// card-detect switch, low with a card in, and bits 4-13 are
// the keypad's columns (keypad.go).
const (
	gpioPowerBit = 1 << 0
)

func (g *gpio) read(r uint32) uint32 {
	switch r {
	case 0xb8:
		return g.isr
	case 0x2c:
		v := g.r[r] | gpioPowerBit | cartDetectC
		if g.power {
			v &^= gpioPowerBit
		}
		if g.m.fmi.nand.cart != nil {
			v &^= cartDetectC
		}
		return v
	case 0x3c:
		if IXL {
			// port B pin 2: the iXL's battery monitor, high while the
			// batteries are good
			return g.r[r] | 1<<2
		}
	case 0x4c:
		if IXL {
			return g.r[r] | ixlKeyPins&^g.keys[0]
		}
		v := g.r[r]&^(0x3ff<<4) | 1<<3 | g.columns(false)<<4
		if g.m.fmi.card.Image != nil {
			v &^= 1 << 3
		}
		return v
	}
	return g.r[r]
}

func (g *gpio) write(r, v uint32) {
	if g.m.Debug != nil && r >= 0xb0 {
		fmt.Fprintf(g.m.Debug, "[gpio] W +%03x = %08x pc=%08x\n", r, v, g.m.CPU.R[15])
	}
	if r == 0xb8 {
		g.isr &^= v
		g.m.aic.update()
		return
	}
	g.r[r] = v
}

// poll reports the card's insertion once the SD driver listens for it.
func (g *gpio) poll() {
	if !g.signaled && !IXL && g.m.fmi.card.Image != nil && g.m.aic.imr&(1<<IRQGPIO) != 0 {
		g.signaled = true
		g.isr |= 1 << 19 // the card-detect pin's bit in the interrupt status
		g.m.aic.update()
	}
}

// PowerButton holds or releases the power button. Held for a few seconds,
// the V.Reader switches itself off.
func (m *Machine) PowerButton(down bool) { m.gpio.power = down }
