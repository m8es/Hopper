package arcade

// The Sega 315-5881 security chip's decryption: a stream cipher in counter
// mode over a 16-bit block cipher (two four-round Feistel networks), with
// an optional decompression stage. Translated to Go from MAME's
// 315-5881_crypt.cpp, by Andreas Naive, Olivier Galibert and David
// Haywood, used under the BSD 3-Clause License:
//
//   Copyright (c) Andreas Naive, Olivier Galibert, David Haywood.
//   Redistribution and use in source and binary forms, with or without
//   modification, are permitted provided that the following conditions
//   are met: (1) redistributions of source code must retain the above
//   copyright notice, this list of conditions and the following
//   disclaimer; (2) redistributions in binary form must reproduce the
//   above copyright notice, this list of conditions and the following
//   disclaimer in the documentation and/or other materials provided with
//   the distribution; (3) neither the name of the copyright holders nor
//   the names of contributors may be used to endorse or promote products
//   derived from this software without specific prior written permission.
//   THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
//   "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES ARE DISCLAIMED.

type cryptSbox struct {
	table   [64]uint8
	inputs  [6]int // input bit positions; -1 means only the key
	outputs [2]int
}

const (
	cryptBufferSize = 2
	cryptLineSize   = 512
	cryptCompressed = 0x20000
)

type crypt5881 struct {
	key  uint32
	read func(addr uint32) uint16 // the encrypted stream, by 16-bit word

	buffer, line, linePrev [cryptLineSize]byte
	addr                   uint32
	subkey, hist           uint16
	header                 uint32
	ready                  bool
	firstRead              bool

	bufPos, linePos, lineSize, bufBit, bufBit2 int
	buf2                                       [2]byte
	buf2a                                      uint16
	blockSize, blockPos, blockLines            int
	doneComp                                   int
}

func bit(v uint32, n int) uint32 { return v >> uint(n) & 1 }

func feistel(input int, sb *[4]cryptSbox, subkeys uint32) int {
	result := 0
	for m := 0; m < 4; m++ {
		aux := 0
		for k := 0; k < 6; k++ {
			if sb[m].inputs[k] != -1 {
				aux |= int(bit(uint32(input), sb[m].inputs[k])) << k
			}
		}
		aux = int(sb[m].table[(uint32(aux)^subkeys)&0x3F])
		for k := 0; k < 2; k++ {
			result |= int(bit(uint32(aux), k)) << sb[m].outputs[k]
		}
		subkeys >>= 6
	}
	return result
}

// bitswap16 builds a word whose bit 15-i is v's bit b[i].
func bitswap16(v uint32, b ...int) uint32 {
	var r uint32
	for i, n := range b {
		r |= bit(v, n) << uint(15-i)
	}
	return r
}

func blockDecrypt(gameKey uint32, seqKey, counter, data uint16) uint16 {
	var fn1, fn2 [4]uint32
	sched := func(sub *[4]uint32, pos int) { sub[pos/24] ^= 1 << uint(pos%24) }
	for _, s := range cryptFn1GameKey {
		if bit(gameKey, s[0]) != 0 {
			sched(&fn1, s[1])
		}
	}
	for _, s := range cryptFn2GameKey {
		if bit(gameKey, s[0]) != 0 {
			sched(&fn2, s[1])
		}
	}
	for _, s := range cryptFn1SeqKey {
		if bit(uint32(seqKey), s[0]) != 0 {
			sched(&fn1, s[1])
		}
	}
	for j := 0; j < 16; j++ {
		if bit(uint32(seqKey), j) != 0 {
			sched(&fn2, cryptFn2SeqKey[j])
		}
	}
	aux := int(bitswap16(uint32(counter), 5, 12, 14, 13, 9, 3, 6, 4, 8, 1, 15, 11, 0, 7, 10, 2))
	B := aux >> 8
	A := aux&0xFF ^ feistel(B, &cryptFn1Sboxes[0], fn1[0])
	B ^= feistel(A, &cryptFn1Sboxes[1], fn1[1])
	A ^= feistel(B, &cryptFn1Sboxes[2], fn1[2])
	B ^= feistel(A, &cryptFn1Sboxes[3], fn1[3])
	middle := B<<8 | A
	for j := 0; j < 16; j++ {
		if bit(uint32(middle), j) != 0 {
			sched(&fn2, cryptFn2Middle[j])
		}
	}
	aux = int(bitswap16(uint32(data), 14, 3, 8, 12, 13, 7, 15, 4, 6, 2, 9, 5, 11, 0, 1, 10))
	B = aux >> 8
	A = aux&0xFF ^ feistel(B, &cryptFn2Sboxes[0], fn2[0])
	B ^= feistel(A, &cryptFn2Sboxes[1], fn2[1])
	A ^= feistel(B, &cryptFn2Sboxes[2], fn2[2])
	B ^= feistel(A, &cryptFn2Sboxes[3], fn2[3])
	aux = B<<8 | A
	return uint16(bitswap16(uint32(aux), 15, 7, 6, 14, 13, 12, 5, 4, 3, 2, 11, 10, 9, 1, 0, 8))
}

func (c *crypt5881) setAddrLow(v uint16) {
	c.addr = c.addr&0xFFFF0000 | uint32(v)
	c.ready = false
}

func (c *crypt5881) setAddrHigh(v uint16) {
	c.addr = c.addr&0xFFFF | uint32(v)<<16
	c.ready = false
	c.bufBit, c.bufBit2 = 7, 15
}

func (c *crypt5881) setSubkey(v uint16) {
	c.subkey = v
	c.ready = false
}

func (c *crypt5881) get16() uint16 {
	enc := c.read(c.addr)
	dec := blockDecrypt(c.key, c.subkey, uint16(c.addr), enc)
	res := dec&3 | c.hist&0xFFFC
	c.hist = dec
	c.addr++
	return res
}

func (c *crypt5881) start() {
	c.blockPos = 0
	c.doneComp = 0
	c.bufPos = cryptBufferSize
	if c.bufBit2 < 14 {
		c.header = uint32(c.buf2a&3) << 16
	} else {
		c.hist = 0
		c.header = uint32(c.get16()) << 16
	}
	c.header |= uint32(c.get16())
	c.blockLines = int(c.header&0xFF) + 1
	blocky := int(c.header>>8&0x1FF) + 1
	c.blockSize = c.blockLines * blocky
	if c.header&cryptCompressed != 0 {
		c.lineSize = blocky
		c.linePos = c.lineSize
		c.bufBit, c.bufBit2 = 7, 15
	}
	c.ready = true
}

func (c *crypt5881) fill() {
	for i := 0; i != cryptBufferSize; i += 2 {
		v := c.get16()
		c.buffer[i] = byte(v)
		c.buffer[i+1] = byte(v >> 8)
		c.blockPos += 2
		if c.header&cryptCompressed == 0 && c.blockPos == c.blockSize {
			c.start()
		}
	}
	c.bufPos = 0
}

func (c *crypt5881) compressedBit() int {
	if c.bufBit2 == 15 {
		c.bufBit2 = 0
		c.buf2a = c.get16()
		c.buf2[0] = byte(c.buf2a)
		c.buf2[1] = byte(c.buf2a >> 8)
		c.bufPos = 0
	} else {
		c.bufBit2++
	}
	res := int(c.buf2[(c.bufPos&1)^1]>>uint(c.bufBit)) & 1
	c.bufBit--
	if c.bufBit == -1 {
		c.bufBit = 7
		c.bufPos++
	}
	return res
}

func (c *crypt5881) lineFill() {
	c.line, c.linePrev = c.linePrev, c.line
	lp, lc := &c.linePrev, &c.line
	c.linePos = 0
	for i := 0; i != c.lineSize; {
		slot := 0
		if i != 0 {
			if i < c.lineSize-7 {
				slot = 1
			} else {
				slot = i&7 + 1
			}
		}
		tmp := uint32(0)
		for tmp&0x80 == 0 {
			tmp = uint32(cryptTrees[slot][c.compressedBit()][tmp])
		}
		if tmp == 0xFF {
			continue
		}
		count := int(tmp&7) + 1
		if tmp&0x40 != 0 {
			offset := [4]int{0, 1, 0, -1}[(tmp&0x18)>>3]
			for j := 0; j != count; j++ {
				lc[i^1] = lp[((i+offset)%c.lineSize)^1]
				i++
			}
		} else {
			var b byte
			for k := 0; k < 8; k++ {
				b = b<<1 | byte(c.compressedBit())
			}
			for j := 0; j != count; j++ {
				lc[i^1] = b
				i++
			}
		}
	}
	c.blockPos++
	if c.blockLines == c.blockPos {
		c.doneComp = 1
	}
}

// decrypt returns the next 16-bit word of the stream.
func (c *crypt5881) decrypt() uint16 {
	if !c.ready {
		c.start()
	}
	var b []byte
	if c.header&cryptCompressed != 0 {
		if c.linePos == c.lineSize {
			if c.doneComp == 1 {
				c.start()
			}
			c.lineFill()
		}
		b = c.line[c.linePos:]
		c.linePos += 2
	} else {
		if c.bufPos == cryptBufferSize {
			c.fill()
		}
		b = c.buffer[c.bufPos:]
		c.bufPos += 2
	}
	return uint16(b[0])<<8 | uint16(b[1])
}
