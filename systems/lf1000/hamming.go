package lf1000

import "math/bits"

// HammingECC is Linux's software NAND ECC (drivers/mtd/nand/nand_ecc.c)
// for one 256-byte block: 3 bytes, as the Leapster Explorer's kernel keeps
// them in a page's spare area (offsets 40-63, one triple per 256 bytes)
// when its flash chip needs only 1-bit correction. Byte 0 holds the line
// parities rp15..rp8, byte 1 rp7..rp0 and byte 2 the column parities, all
// inverted; an erased block gives FF FF FF.
func HammingECC(block []byte) [3]byte {
	// Line parities: bit k of the XOR of the indices of the bytes with odd
	// parity is the parity over the bytes whose index has bit k set; with
	// the parity of how many such bytes there are, it gives the clear half.
	var rp [16]uint8
	var all, idx, odd byte
	for i, b := range block[:256] {
		all ^= b
		if bits.OnesCount8(b)&1 != 0 {
			idx ^= byte(i)
			odd ^= 1
		}
	}
	for bit := 0; bit < 8; bit++ {
		set := idx >> bit & 1
		rp[2*bit+1], rp[2*bit] = set, odd^set
	}
	inv := func(v byte) byte { return byte(bits.OnesCount8(v)&1) ^ 1 }
	var lo, hi byte
	for k := 0; k < 8; k++ {
		lo |= (rp[k] ^ 1) << k
		hi |= (rp[8+k] ^ 1) << k
	}
	c2 := inv(all&0xf0)<<7 | inv(all&0x0f)<<6 | inv(all&0xcc)<<5 | inv(all&0x33)<<4 |
		inv(all&0xaa)<<3 | inv(all&0x55)<<2 | 3
	return [3]byte{hi, lo, c2}
}

// ExplorerPage makes a 2112-byte page (data and spare) from 2048 bytes of
// data, with the spare area the Explorer's kernel expects: blank, with the
// Hamming ECC at 40-63.
func ExplorerPage(data []byte) []byte {
	p := make([]byte, 2112)
	copy(p, data)
	for i := len(data); i < 2112; i++ {
		p[i] = 0xff
	}
	for k := 0; k < 8; k++ {
		e := HammingECC(p[k*256 : (k+1)*256])
		copy(p[2048+40+3*k:], e[:])
	}
	return p
}

// ExplorerMfgBlock is the factory data block (4 KB, kept in the
// Explorer's NOR flash and read by libMfgData): fields at fixed offsets,
// the locale at 104, and a checksum in the last 4 bytes, each byte of the
// rest XORed into a running value that then has 1 added.
func ExplorerMfgBlock(locale string) []byte {
	b := make([]byte, 4096)
	copy(b[104:112], locale)
	var sum uint32
	for _, x := range b[:4092] {
		sum = (sum ^ uint32(x)) + 1
	}
	b[4092], b[4093], b[4094], b[4095] = byte(sum), byte(sum>>8), byte(sum>>16), byte(sum>>24)
	return b
}
