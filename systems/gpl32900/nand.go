package gpl32900

import (
	"encoding/binary"
	"io"
	"os"
)

// The NAND controller (0x93008000, line 50): it runs command descriptors
// from memory. Chip select 1 is the internal NAND (none on an eMMC
// InnoTab 2), chip select 2 the cartridge slot. Cartridges are ROM chips
// with small pages (512 bytes and 16 spare) read without ECC, as VTech's
// driver reads them; a cartridge dump holds each page followed by its
// spare bytes.
//
// A descriptor is eight words (from VTech's GPL kernel sources):
// 0: type<<28 | chip<<24 | status<<16 | cmd0<<8 | cmd1; 1: payload length
// <<16 | spare length; 2: interrupt mask<<16 | status; 3: owner<<31 |
// end<<30 | last<<29 | spare on<<28 | address cycles-1 <<24 | addr4<<16 |
// addr3<<8 | addr2; 4: addr1<<24 | addr0<<16 | next (byte offset from the
// first); 5: payload address; 6: spare address; 7: spare sector layout.
// Types: 1 auto read (large pages), 0xd auto read (small pages; manual
// "spare write" otherwise), 2 write, 3 erase, 4 read status, 7 manual
// command, 8 manual address, 0xa manual data read.

const (
	nandBase = 0x93008000
	nandIRQ  = 50
	bchBase  = 0x9300A000
)

// NANDPage and NANDSpare are a cartridge chip's page and spare sizes.
const (
	NANDPage  = 512
	NANDSpare = 16
)

type nandChip struct {
	id    [6]byte
	data  io.ReaderAt // pages with their spare bytes
	pages int64
}

type nandc struct {
	csr, descBA, intSts, intMsk, acTiming uint32
	regs                                  [0x40]uint32
	chips                                 [2]*nandChip // internal, cartridge
	lastCmd                               byte
	irqMask                               uint32
}

func (m *Machine) nandRead(off uint32) uint32 {
	n := &m.nand
	switch off {
	case 0x00:
		return n.csr &^ 1 // never busy
	case 0x04:
		return n.descBA
	case 0x08:
		return n.acTiming
	case 0x40:
		return n.intMsk
	case 0x44:
		return n.intSts
	case 0xc4:
		return 0xc0 // the chip's status: ready, not write-protected
	case 0xc8:
		return 1
	}
	if off < 0x100 {
		return n.regs[off/4]
	}
	return 0
}

func (m *Machine) nandWrite(off, v uint32) {
	n := &m.nand
	if nandTrace {
		m.note("[nand] t=%.3f W %02x <= %x pc=%08x\n", float64(m.NowNS)/1e9, off, v, m.CPU.R[15])
	}
	switch off {
	case 0x00:
		n.csr = v
		if v&1 != 0 {
			m.nandRun()
		}
	case 0x04:
		n.descBA = v
	case 0x08:
		n.acTiming = v
	case 0x40:
		n.intMsk = v
	case 0x44:
		n.intSts &^= v
	default:
		if off < 0x100 {
			n.regs[off/4] = v
		}
	}
	m.nandIRQ()
}

func (m *Machine) nandIRQ() {
	n := &m.nand
	m.SetIRQ(nandIRQ, n.intSts&(n.irqMask|n.intMsk) != 0)
}

func (m *Machine) ramWord(a uint32) uint32 {
	if uint64(a)+4 > uint64(len(m.RAM)) {
		return 0
	}
	return binary.LittleEndian.Uint32(m.RAM[a:])
}

// nandRun carries out the descriptors from DESC_BA.
func (m *Machine) nandRun() {
	n := &m.nand
	base := n.descBA
	at := base
	n.irqMask = 0
	manual := false
	rb := uint32(0)
	for guard := 0; guard < 64; guard++ {
		if uint64(at)+32 > uint64(len(m.RAM)) {
			break
		}
		var w [8]uint32
		for i := range w {
			w[i] = m.ramWord(at + uint32(i)*4)
		}
		if w[3]>>31 == 0 { // not owned by the controller
			break
		}
		if nandTrace {
			m.note("[nand] t=%.3f desc %08x: %08x %08x %08x %08x %08x %08x %08x %08x\n", float64(m.NowNS)/1e9, at, w[0], w[1], w[2], w[3], w[4], w[5], w[6], w[7])
		}
		typ := w[0] >> 28
		cs := int(w[0]>>24&0xf) - 1
		var chip *nandChip
		if cs >= 0 && cs < 2 {
			chip = n.chips[cs]
		}
		payLen, spareLen := w[1]>>16, w[1]&0xffff
		pay, spare := w[5], w[6]
		n.irqMask |= w[2] >> 16
		page := func() int64 { // small pages: column, then three or four page bytes
			return int64(w[4]>>24) | int64(w[3]&0xff)<<8 | int64(w[3]>>8&0xff)<<16 | int64(w[3]>>16&0xff)<<24
		}
		switch {
		case typ == 7:
			manual = true
			n.lastCmd = byte(w[0] >> 8)
			if cs >= 0 && cs < 4 {
				// the chip is ready again: its R/B line, and the first one,
				// which VTech's driver waits on for either chip
				rb |= 1<<12 | 1<<(12+cs)
			}
		case typ == 8:
		case typ == 0xa: // manual data read
			buf := m.dmaSpan(pay, payLen)
			switch {
			case n.lastCmd == 0x90 && chip != nil:
				for i := range buf {
					buf[i] = chip.id[i%len(chip.id)]
				}
			default:
				for i := range buf {
					buf[i] = 0xff
				}
			}
		case typ == 4: // read status: ready, not write-protected
			if uint64(at)+4 <= uint64(len(m.RAM)) {
				binary.LittleEndian.PutUint32(m.RAM[at:], w[0]&^(0xff<<16)|0xc0<<16)
			}
		case typ == 1 || typ == 0xd && !manual: // read a page
			p := page()
			if typ == 1 { // large pages: two column bytes first
				p = int64(w[3]&0xff) | int64(w[3]>>8&0xff)<<8 | int64(w[3]>>16&0xff)<<16
			}
			m.nandReadPage(chip, p, pay, payLen, spare, spareLen)
		}
		// the controller hands the descriptor back
		if uint64(at)+16 <= uint64(len(m.RAM)) {
			binary.LittleEndian.PutUint32(m.RAM[at+12:], w[3]&^(1<<31))
		}
		if w[3]>>30&1 != 0 { // the last one
			break
		}
		at = base + w[4]&0xffff
	}
	n.intSts |= 1 | 2 | 8 | rb // done, end, no more descriptors
	m.nandIRQ()
}

// dmaSpan is n bytes of memory at a, or a scratch buffer when that is out
// of range.
func (m *Machine) dmaSpan(a, n uint32) []byte {
	if uint64(a)+uint64(n) > uint64(len(m.RAM)) {
		if n > 1<<22 {
			return nil // a wild length: nothing (callers check)
		}
		return make([]byte, n)
	}
	return m.RAM[a : a+n]
}

func (m *Machine) nandReadPage(chip *nandChip, p int64, pay, payLen, spare, spareLen uint32) {
	buf := m.dmaSpan(pay, payLen)
	sp := m.dmaSpan(spare, spareLen)
	if chip == nil || p < 0 || p >= chip.pages {
		for i := range buf {
			buf[i] = 0xff
		}
		for i := range sp {
			sp[i] = 0xff
		}
		return
	}
	var pg [NANDPage + NANDSpare]byte
	chip.data.ReadAt(pg[:], p*(NANDPage+NANDSpare))
	n := copy(buf, pg[:NANDPage])
	for i := n; i < len(buf); i++ {
		buf[i] = 0xff
	}
	n = copy(sp, pg[NANDPage:])
	for i := n; i < len(sp); i++ {
		sp[i] = 0xff
	}
}

// InsertCartridge puts a cartridge dump (pages of 512 bytes, each followed
// by its 16 spare bytes) in the slot; nil takes it out. The chip answers
// as GeneralPlus's ROM chips do: 1 Gbit (InnoTab cartridges) or 512 Mbit
// (V.Reader books).
func (m *Machine) InsertCartridge(r io.ReaderAt, size int64) {
	if r == nil {
		m.nand.chips[1] = nil
		m.gpio.In[2] |= 1 << 7 // card detect (GPC7) high: empty
		return
	}
	c := &nandChip{data: r, pages: size / (NANDPage + NANDSpare)}
	c.id = [6]byte{0xc2, 0x79, 0xff, 0xff, 0xff, 0xff}
	if c.pages <= 131072 {
		c.id[1] = 0x76
	}
	m.nand.chips[1] = c
	m.gpio.In[2] &^= 1 << 7 // low: a cartridge is in
}

var nandTrace = os.Getenv("NANDTRACE") != ""
