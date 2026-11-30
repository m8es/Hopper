package w55va91

import "encoding/binary"

// The NAND half of the FMI (from VTech's GPL source, drivers/scsi/
// nuvoton_nand). The V.Reader has two NAND chip selects, switched by GPIO E
// pin 15: high for the built-in flash, low for the cartridge. Hopper has no
// built-in flash (it boots from the update card instead), so only the
// cartridge answers.
//
// Cartridges are "XtraROM" chips (ID 0xC2 0x5A: 64 MB, 512-byte pages plus 16
// spare bytes, 32 pages a block); with vendor 0xC2 the driver checks no ECC.
// Dumps hold 528 bytes a page. The cartridge-detect switch is GPIO C pin 6,
// low with a cartridge in, reported on interrupt 3.
//
//	+0x8A0 SMCSR: bit 0 reset, bit 1 DMA-read a page to DMACSAR2 (+0x408), bit 2
//	       DMA-write (ignored: ROM); bits 6-3 page size and ECC
//	+0x8A8 SMIER bit 0: DMA-done interrupt (shared interrupt 22)
//	+0x8AC SMISR: bit 0 DMA done, bit 10 ready edge (write 1 to clear),
//	       bit 18 ready pin (always 1 here)
//	+0x8B0 SMCMD, +0x8B4 SMADDR (bit 31 marks the last address byte),
//	+0x8B8 SMDATA (one byte a read)
const (
	nandPage     = 512
	nandSpare    = 16
	nandRawPage  = nandPage + nandSpare
	cartDetectC  = 1 << 6
	IRQCartridge = 3
	cartIntBit   = 1 << 6 // GPIO C pin 6 in the interrupt status
)

type nandPort struct {
	csr, ier, isr uint32
	cmd           uint32
	addr          []byte
	pos           int // where SMDATA and DMA read next, in the raw dump
	id            []byte
	status        bool // SMDATA gives the status byte
	cart          []byte
}

// InsertCartridge puts a cartridge dump (528-byte pages) in the slot, or
// takes it out (nil). The console notices at once.
func (m *Machine) InsertCartridge(dump []byte) {
	had := m.fmi.nand.cart != nil
	m.fmi.nand.cart = dump
	// an edge on the switch is only latched once its interrupt is enabled
	// (GPIO C interrupt enable, +0x98 bit 6); a cartridge in from power-on
	// is found by the driver reading the pin
	if had != (dump != nil) && m.gpio.r[0x98]&cartIntBit != 0 {
		m.gpio.isr |= cartIntBit
		m.aic.update()
	}
}

// CartridgeIn reports whether a cartridge is in the slot.
func (m *Machine) CartridgeIn() bool { return m.fmi.nand.cart != nil }

// chip is the dump of the selected chip, nil when nothing answers.
func (f *fmi) chip() []byte {
	if f.m.gpio.r[0x48]&0x8000 != 0 { // GPE15 high: the built-in flash
		return nil
	}
	return f.nand.cart
}

func (f *fmi) nandRead(r uint32) (uint32, bool) {
	n := &f.nand
	switch r {
	case 0x8a0:
		return n.csr, true
	case 0x8a8:
		return n.ier, true
	case 0x8ac:
		return n.isr | 1<<18, true
	case 0x8b8:
		if n.status {
			return 0xc0, true // ready, not write-protected
		}
		if len(n.id) > 0 {
			b := n.id[0]
			n.id = n.id[1:]
			return uint32(b), true
		}
		c := f.chip()
		if c == nil || n.pos < 0 || n.pos >= len(c) {
			n.pos++
			return 0xff, true
		}
		b := c[n.pos]
		n.pos++
		return uint32(b), true
	}
	return 0, false
}

func (f *fmi) nandWrite(r, v uint32) bool {
	n := &f.nand
	switch r {
	case 0x8a0:
		n.csr = v &^ 7
		if v&2 != 0 {
			f.nandDMA()
		}
	case 0x8a8:
		n.ier = v
	case 0x8ac:
		n.isr &^= v
	case 0x8b0:
		n.cmd = v & 0xff
		n.addr = n.addr[:0]
		n.status = n.cmd == 0x70
		switch n.cmd {
		case 0xff: // reset
			n.id = nil
			n.isr |= 1 << 10
		case 0x90:
			n.id = nil
		}
	case 0x8b4:
		n.addr = append(n.addr, byte(v))
		if v&0x80000000 != 0 {
			f.nandAddressed()
		}
	default:
		return false
	}
	f.m.aic.update()
	return true
}

// nandAddressed starts the command once its address is complete.
func (f *fmi) nandAddressed() {
	n := &f.nand
	switch n.cmd {
	case 0x90: // read ID
		if f.chip() != nil {
			n.id = []byte{0xc2, 0x5a, 0x00, 0x00, 0x00}
		} else {
			n.id = []byte{0xff, 0xff, 0xff, 0xff, 0xff}
		}
		return
	case 0x00, 0x01, 0x50: // read: column, then page address bytes
		if len(n.addr) < 2 {
			return
		}
		col := int(n.addr[0])
		page := 0
		for i, b := range n.addr[1:] {
			page |= int(b) << (8 * i)
		}
		base := page * nandRawPage
		switch n.cmd {
		case 0x01:
			col += 256
		case 0x50:
			col = nandPage + col&0xf
		}
		n.pos = base + col
		n.isr |= 1 << 10
	default: // program, erase: a ROM ignores them
		n.isr |= 1 << 10
	}
}

// nandDMA copies a page (from the current position) to memory.
func (f *fmi) nandDMA() {
	n := &f.nand
	c := f.chip()
	ram := f.m.RAM
	dst := int(f.sar)
	if dst+nandPage <= len(ram) {
		for i := 0; i < nandPage; i++ {
			p := n.pos + i
			if c != nil && p >= 0 && p < len(c) {
				ram[dst+i] = c[p]
			} else {
				ram[dst+i] = 0xff
			}
		}
	}
	// the spare bytes land in the redundant-area registers (+0x900...)
	for i := 0; i < nandSpare; i += 4 {
		var w [4]byte
		for k := range w {
			p := n.pos + nandPage + i + k
			w[k] = 0xff
			if c != nil && p >= 0 && p < len(c) {
				w[k] = c[p]
			}
		}
		f.r[0x900+uint32(i)] = binary.LittleEndian.Uint32(w[:])
	}
	n.pos += nandRawPage
	n.isr |= 1 // DMA done
}
