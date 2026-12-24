package arcade

// kabuki takes the Z80 program of a CPS-1 with QSound out of the encryption
// of its processor, a Z80 with a key kept by a battery (called Kabuki): the
// opcodes and the rest of the bytes, which are encrypted apart. Only the
// first 32 KB are. The key is two orders in which pairs of bits are
// swapped, what is added to the address, and what the byte is XORed with.
func kabuki(rom []byte, key [4]uint32) (ops, data []byte) {
	data = append([]byte(nil), rom...)
	ops = append([]byte(nil), rom[:0x8000]...)
	for a, v := range ops {
		ops[a] = kabukiByte(v, key, uint32(a)+key[2])
		data[a] = kabukiByte(v, key, uint32(a^0x1FC0)+key[2]+1)
	}
	return
}

func kabukiByte(b byte, key [4]uint32, sel uint32) byte {
	// swap swaps the two bits of each pair whose bit of sel is set; the
	// key's digits tell which bit, from the lowest pair up or down
	swap := func(b byte, order, sel uint32, down bool) byte {
		for i := range 4 {
			d := i
			if down {
				d = 3 - i
			}
			if sel>>(order>>(4*d)&7)&1 != 0 {
				lo := byte(1) << (2 * i)
				b = b&^(3*lo) | b&lo<<1 | b>>1&lo
			}
		}
		return b
	}
	left := func(b byte) byte { return b<<1 | b>>7 }
	lo, hi := sel&0xFF, sel>>8&0xFF
	b = left(swap(b, key[0]&0xFFFF, lo, false))
	b = left(swap(b, key[0]>>16, lo, true) ^ byte(key[3]))
	b = left(swap(b, key[1]&0xFFFF, hi, true))
	return swap(b, key[1]>>16, hi, false)
}
