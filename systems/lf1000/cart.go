package lf1000

import (
	"leapemu/systems/lf2000"

	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
)

// Didj cartridges are 64 MB small-page NAND chips (512-byte pages with 16
// spare bytes, 32 pages a block) on bank 1 of the static bus. They hold UBI
// with one volume, "ubi_Cartridge", whose contents are a FAT file system
// (the game's folder). The boot loader records the cartridge's type in bits
// 10-13 of the always-on scratch register; 7, a production cartridge, tells
// the driver to use no ECC, which also puts UBI's headers on whole pages.
//
// Cartridge files come two ways: a raw dump of the chip (page + spare,
// 69,206,016 bytes), used as it is, or the FAT file system alone (what
// copying the volume gives), which is wrapped in UBI here.

const (
	cartPage   = 512
	cartOOB    = 16
	cartPPB    = 32
	cartBlocks = 4096
	cartPEB    = cartPage * cartPPB // 16 KiB
	cartVID    = 512
	cartData   = 1024
	cartLEB    = cartPEB - cartData // 15 KiB
	cartDetect = 18                 // GPIO A18, low = inserted
)

// CartNAND is a small-page NAND chip (READ0/READ1/READOOB addressing).
type CartNAND struct {
	pages  [][]byte // cartPage+cartOOB bytes each; nil = erased
	cmd    byte
	addr   []byte
	out    []byte
	outPos int
	prog   []byte
	progAt uint32
	area   int // column offset chosen by 00 / 01 / 50
}

// NewCartNAND makes a cartridge from a cartridge file.
func NewCartNAND(img []byte) (*CartNAND, error) {
	full := cartPage + cartOOB
	c := &CartNAND{pages: make([][]byte, cartBlocks*cartPPB)}
	switch {
	case len(img) == len(c.pages)*full:
		for p := range c.pages {
			d := img[p*full : (p+1)*full]
			if !allFF(d) {
				c.pages[p] = append([]byte(nil), d...)
			}
		}
	case len(img) > 0 && len(img)%512 == 0 && len(img) <= (cartBlocks-8)*cartLEB:
		if err := c.wrapFAT(img); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("not a Didj cartridge file (expected a 64 MB chip dump or the cartridge's FAT file system)")
	}
	return c, nil
}

func allFF(b []byte) bool {
	for _, x := range b {
		if x != 0xff {
			return false
		}
	}
	return true
}

// ubiCRC is UBI's CRC-32 (start ~0, no final inversion).
func ubiCRC(b []byte) uint32 { return crc32.ChecksumIEEE(b) ^ 0xffffffff }

// wrapFAT lays the FAT image out as UBI volume 0 ("ubi_Cartridge"),
// as LeapFrog's cartridges are built.
func (c *CartNAND) wrapFAT(img []byte) error {
	lebs := (len(img) + cartLEB - 1) / cartLEB
	reserved := 4053
	ec := func() []byte {
		h := make([]byte, 64)
		copy(h, "UBI#")
		h[4] = 1
		binary.BigEndian.PutUint32(h[16:], cartVID)
		binary.BigEndian.PutUint32(h[20:], cartData)
		binary.BigEndian.PutUint32(h[60:], ubiCRC(h[:60]))
		return h
	}
	var sqnum uint64
	vid := func(vol, lnum uint32, internal bool) []byte {
		h := make([]byte, 64)
		copy(h, "UBI!")
		h[4] = 1
		h[5] = 1 // dynamic
		if internal {
			h[7] = 5 // compat: preserve
		}
		binary.BigEndian.PutUint32(h[8:], vol)
		binary.BigEndian.PutUint32(h[12:], lnum)
		sqnum++
		binary.BigEndian.PutUint64(h[40:], sqnum)
		binary.BigEndian.PutUint32(h[60:], ubiCRC(h[:60]))
		return h
	}
	peb := 0
	put := func(hdrVID, data []byte) {
		blk := make([]byte, cartPEB)
		for i := range blk {
			blk[i] = 0xff
		}
		copy(blk, ec())
		copy(blk[cartVID:], hdrVID)
		copy(blk[cartData:], data)
		for p := 0; p < cartPPB; p++ {
			d := blk[p*cartPage : (p+1)*cartPage]
			if allFF(d) {
				continue
			}
			pg := bytes.Repeat([]byte{0xff}, cartPage+cartOOB)
			copy(pg, d)
			c.pages[peb*cartPPB+p] = pg
		}
		peb++
	}
	// the volume table, twice
	// UBI keeps as many records as fit in one block, at most 128
	nrec := min(128, cartLEB/172)
	table := make([]byte, nrec*172)
	for i := 0; i < nrec; i++ {
		r := table[i*172 : (i+1)*172]
		if i == 0 {
			binary.BigEndian.PutUint32(r[0:], uint32(reserved))
			binary.BigEndian.PutUint32(r[4:], 1) // alignment
			r[12] = 1                            // dynamic
			name := "ubi_Cartridge"
			binary.BigEndian.PutUint16(r[14:], uint16(len(name)))
			copy(r[16:], name)
		}
		binary.BigEndian.PutUint32(r[168:], ubiCRC(r[:168]))
	}
	tbl := table
	put(vid(0x7fffefff, 0, true), tbl)
	put(vid(0x7fffefff, 1, true), tbl)
	for l := 0; l < lebs; l++ {
		d := img[l*cartLEB : min((l+1)*cartLEB, len(img))]
		if allFF(d) {
			continue
		}
		put(vid(0, uint32(l), false), d)
	}
	// the remaining blocks are erased but carry an erase counter, as UBI
	// expects of free blocks
	for peb < cartBlocks {
		put(nil, nil)
	}
	return nil
}

func (c *CartNAND) Command(b byte) {
	switch b {
	case 0x00, 0x01, 0x50:
		c.area = map[byte]int{0x00: 0, 0x01: 256, 0x50: cartPage}[b]
		c.addr = c.addr[:0]
	case 0x90, 0x60:
		c.addr = c.addr[:0]
	case 0x80:
		c.addr = c.addr[:0]
		c.prog = nil
	case 0x10, 0xD0:
		// the cartridge is write-protected; programming and erasing do nothing
		c.prog = nil
	case 0xFF:
		c.out, c.area = nil, 0
	}
	c.cmd = b
}

var blankPage = bytes.Repeat([]byte{0xff}, cartPage+cartOOB)

func (c *CartNAND) Address(a byte) {
	c.addr = append(c.addr, a)
	switch c.cmd {
	case 0x90:
		c.out, c.outPos = []byte{0xEC, 0x76, 0x5A, 0x3F}, 0
	case 0x00, 0x01, 0x50:
		if len(c.addr) == 4 {
			row := uint32(c.addr[1]) | uint32(c.addr[2])<<8 | uint32(c.addr[3])<<16
			row %= uint32(len(c.pages))
			// this page, and the next (reading continues into it, as on a
			// real chip); the last buffer is reused
			out := c.out[:0]
			for r := row; r <= row+1 && int(r) < len(c.pages); r++ {
				n := len(out)
				out = append(out, blankPage...)
				if d := c.pages[r]; d != nil {
					copy(out[n:], d)
				}
			}
			c.out = out
			c.outPos = c.area + int(c.addr[0])
		}
	}
}

func (c *CartNAND) GetByte() byte {
	if c.cmd == 0x70 {
		return 0x40 // ready, write-protected
	}
	if c.outPos < len(c.out) {
		b := c.out[c.outPos]
		c.outPos++
		return b
	}
	return 0xff
}

func (c *CartNAND) PutByte(byte) {}

// InsertCart puts a cartridge in the slot (nil takes it out).
func (m *Machine) InsertCart(c *CartNAND) {
	m.Cart = c
	if c != nil {
		m.GPIOIn[0] &^= 1 << cartDetect
		// the boot loader leaves the cartridge type in the always-on
		// scratch register, bits 10-13: 7 is a production cartridge (no ECC)
		if m.MachID != ExplorerMachID {
			m.regs[offALIVE+0x18] = m.regs[offALIVE+0x18]&^(0xf<<10) | 0x7<<10
		}
	} else {
		m.GPIOIn[0] |= 1 << cartDetect
		if m.MachID != ExplorerMachID {
			m.regs[offALIVE+0x18] |= 0xf << 10
		}
	}
	m.gpioDetect(0, m.pad(0)^1<<cartDetect)
}

// ExplorerCartID is the chip Hopper gives Leapster Explorer cartridges: a
// 128 MB Micron NAND with 2 KB pages.
var ExplorerCartID = []byte{0x2C, 0xF1, 0x80, 0x95, 0x02}

// NewExplorerCart makes a Leapster Explorer cartridge from its FAT file
// system (what copying the cartridge gives: 64 or 128 MB). Explorer
// cartridges hold FAT straight on the chip, without UBI, mounted from the
// partition's block device; their pages carry the same software ECC as the
// console's own flash.
func NewExplorerCart(img []byte) (*lf2000.NAND, error) {
	if len(img) < 1<<20 || len(img) > 128<<20 || len(img)%2048 != 0 || len(img) < 512 || img[510] != 0x55 || img[511] != 0xaa {
		return nil, errors.New("not a Leapster Explorer cartridge file (expected the cartridge's FAT file system, 64 or 128 MB)")
	}
	n := lf2000.NewNANDImage(ExplorerCartID, 2048, 64, 64, nil)
	n.Pages = (128 << 20) / 2048
	for off := 0; off < len(img); off += 2048 {
		chunk := img[off : off+2048]
		if !allFF(chunk) {
			n.SetPage(uint32(off/2048), ExplorerPage(chunk))
		}
	}
	n.Dirty = false
	return n, nil
}

// InsertExplorerCart puts a Leapster Explorer cartridge in the slot (nil
// takes it out).
func (m *Machine) InsertExplorerCart(c *lf2000.NAND) {
	m.ECart = c
	m.Cart = nil
	if c != nil {
		m.GPIOIn[0] &^= 1 << cartDetect
	} else {
		m.GPIOIn[0] |= 1 << cartDetect
	}
	m.gpioDetect(0, m.pad(0)^1<<cartDetect)
}
