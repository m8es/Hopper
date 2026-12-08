package lf2000

import "errors"

// Cartridge slot. A LeapPad game cartridge is a NAND chip on bank 1 of the
// static bus holding a FAT file system directly on the flash (no UBI). The
// kernel module lfcart polls the "Cartridge Detect" line (board GPIO C24,
// low = inserted); the hot-plug script then asks the NAND driver to scan the
// chip and mounts /dev/mtdblock7 read-only on /LF/Cart.
//
// Cartridge files are plain dumps of that file system, without the spare
// area. The model presents them as a 2K-page chip and fills in the spare
// area's 1-bit software ECC, which is what the driver expects on such a chip.

const cartDetectPort, cartDetectBit = 2, 24

// eccParity[b] is 1 when b has an odd number of set bits.
var eccParity [256]byte

func init() {
	for i := range eccParity {
		b := i
		b ^= b >> 4
		b ^= b >> 2
		b ^= b >> 1
		eccParity[i] = byte(b & 1)
	}
}

// softECC computes the Linux "nand_ecc" Hamming code over 256 bytes.
func softECC(d []byte) [3]byte {
	var rp [16]byte // rp[2k] covers bytes with index bit k clear, rp[2k+1] those with it set
	// Bit k of the XOR of the odd-parity bytes' indices is rp[2k+1]; with
	// the parity of how many there are, it gives rp[2k].
	var par, idx, odd byte
	for i, b := range d[:256] {
		par ^= b
		if eccParity[b] != 0 {
			idx ^= byte(i)
			odd ^= 1
		}
	}
	for k := uint(0); k < 8; k++ {
		rp[2*k+1] = idx >> k & 1
		rp[2*k] = odd ^ rp[2*k+1]
	}
	var lo, hi byte
	for k := uint(0); k < 8; k++ {
		lo |= rp[k] << k
		hi |= rp[8+k] << k
	}
	c2 := eccParity[par&0xf0]<<7 | eccParity[par&0x0f]<<6 | eccParity[par&0xcc]<<5 |
		eccParity[par&0x33]<<4 | eccParity[par&0xaa]<<3 | eccParity[par&0x55]<<2
	return [3]byte{^hi, ^lo, ^c2&^3 | 3}
}

// NewCartNAND wraps a cartridge file-system dump as a 128 MB, 2K-page chip.
func NewCartNAND(image []byte) (*NAND, error) {
	n := &NAND{ID: []byte{0xEC, 0xF1, 0x00, 0x95, 0x40}, PageSize: 2048, OOBSize: 64, BlockPgs: 64,
		Pages: 1 << 16, data: map[uint32][]byte{}, status: 0x60, ReadOnly: true}
	if len(image) == 0 || len(image) > n.Pages*n.PageSize {
		return nil, errors.New("cartridge file is empty or larger than 128 MB")
	}
	for p := 0; p*n.PageSize < len(image); p++ {
		src := image[p*n.PageSize:]
		if len(src) > n.PageSize {
			src = src[:n.PageSize]
		}
		blank := true
		for _, b := range src {
			if b != 0xff {
				blank = false
				break
			}
		}
		if blank {
			continue
		}
		pg := make([]byte, n.full())
		for i := range pg {
			pg[i] = 0xff
		}
		copy(pg, src)
		for c := 0; c < 8; c++ {
			e := softECC(pg[c*256:])
			copy(pg[n.PageSize+40+c*3:], e[:])
		}
		n.data[uint32(p)] = pg
	}
	return n, nil
}

// InsertCart puts a cartridge in the slot (nil removes it). The firmware
// notices through the detect line within a fraction of a second.
func (m *Machine) InsertCart(c *NAND) {
	m.Cart = c
	if c != nil {
		m.GPIOIn[cartDetectPort] &^= 1 << cartDetectBit
	} else {
		m.GPIOIn[cartDetectPort] |= 1 << cartDetectBit
	}
}

// SoftECC is the Linux "nand_ecc" Hamming code of 256 bytes, as stored in
// a page's spare area.
func SoftECC(d []byte) [3]byte { return softECC(d) }
