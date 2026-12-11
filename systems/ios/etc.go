package ios

import "encoding/binary"

// ETC1 and ETC2 (with EAC alpha): the texture compression of OpenGL ES
// on Android. Each 4×4 block of texels is 64 bits of colour (and, for
// RGBA8_ETC2_EAC, 64 bits of alpha before it). Decoded to RGBA8.

var etcModifiers = [8][4]int{
	{2, 8, -2, -8}, {5, 17, -5, -17}, {9, 29, -9, -29}, {13, 42, -13, -42},
	{18, 60, -18, -60}, {24, 80, -24, -80}, {33, 106, -33, -106}, {47, 183, -47, -183},
}

var etcDistances = [8]int{3, 6, 11, 16, 23, 32, 41, 64}

var eacModifiers = [16][8]int{
	{-3, -6, -9, -15, 2, 5, 8, 14}, {-3, -7, -10, -13, 2, 6, 9, 12}, {-2, -5, -8, -13, 1, 4, 7, 12},
	{-2, -4, -6, -13, 1, 3, 5, 12}, {-3, -6, -8, -12, 2, 5, 7, 11}, {-3, -7, -9, -11, 2, 6, 8, 10},
	{-4, -7, -8, -11, 3, 6, 7, 10}, {-3, -5, -8, -11, 2, 4, 7, 10}, {-2, -6, -8, -10, 1, 5, 7, 9},
	{-2, -5, -8, -10, 1, 4, 7, 9}, {-2, -4, -8, -10, 1, 3, 7, 9}, {-2, -5, -7, -10, 1, 4, 6, 9},
	{-3, -4, -7, -10, 2, 3, 6, 9}, {-1, -2, -3, -10, 0, 1, 2, 9}, {-4, -6, -8, -9, 3, 5, 7, 8},
	{-3, -5, -7, -9, 2, 4, 6, 8},
}

func clamp255(v int) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(v)
}

func ext4(v uint64) int { return int(v<<4 | v) }
func ext5(v uint64) int { return int(v<<3 | v>>2) }
func ext6(v uint64) int { return int(v<<2 | v>>4) }
func ext7(v uint64) int { return int(v<<1 | v>>6) }

// etcColorBlock decodes 64 bits of ETC1/ETC2 colour into out (16 RGBA
// texels, row by row). etc2 allows the T, H and planar modes; punch is
// RGB8_PUNCHTHROUGH_ALPHA1, where the differential bit says opaque.
func etcColorBlock(b uint64, out *[16][4]byte, etc2, punch bool) {
	bit := func(n uint) uint64 { return b >> n & 1 }
	bits := func(hi, lo uint) uint64 { return b >> lo & (1<<(hi-lo+1) - 1) }
	diff := bit(33) == 1
	opaque := true
	if punch {
		opaque, diff = diff, true
	}
	flip := bit(32) == 1
	// pixel index of texel (x, y): msb at bit 16+i, lsb at bit i, i = x*4+y
	index := func(x, y int) int {
		i := uint(x*4 + y)
		return int(bit(16+i)<<1 | bit(i))
	}
	put := func(x, y int, r, g, bl int, a byte) {
		out[y*4+x] = [4]byte{clamp255(r), clamp255(g), clamp255(bl), a}
	}
	if diff && etc2 {
		r, g, bb := int(bits(63, 59)), int(bits(55, 51)), int(bits(47, 43))
		dr, dg, db := int(int8(bits(58, 56)<<5))>>5, int(int8(bits(50, 48)<<5))>>5, int(int8(bits(42, 40)<<5))>>5
		switch {
		case r+dr < 0 || r+dr > 31: // T mode
			c1 := [3]int{ext4(bits(60, 59)<<2 | bits(57, 56)), ext4(bits(55, 52)), ext4(bits(51, 48))}
			c2 := [3]int{ext4(bits(47, 44)), ext4(bits(43, 40)), ext4(bits(39, 36))}
			d := etcDistances[bits(35, 34)<<1|bit(32)]
			paint := [4][3]int{c1, {c2[0] + d, c2[1] + d, c2[2] + d}, c2, {c2[0] - d, c2[1] - d, c2[2] - d}}
			etcPaint(paint, index, put, opaque)
			return
		case g+dg < 0 || g+dg > 31: // H mode
			c1 := [3]int{ext4(bits(62, 59)), ext4(bits(58, 56)<<1 | bit(52)), ext4(bit(51)<<3 | bits(49, 47))}
			c2 := [3]int{ext4(bits(46, 43)), ext4(bits(42, 39)), ext4(bits(38, 35))}
			v1 := bits(62, 59)<<8 | (bits(58, 56)<<1|bit(52))<<4 | (bit(51)<<3 | bits(49, 47))
			v2 := bits(46, 43)<<8 | bits(42, 39)<<4 | bits(38, 35)
			di := bit(34)<<2 | bit(32)<<1
			if v1 >= v2 {
				di |= 1
			}
			d := etcDistances[di]
			paint := [4][3]int{{c1[0] + d, c1[1] + d, c1[2] + d}, {c1[0] - d, c1[1] - d, c1[2] - d},
				{c2[0] + d, c2[1] + d, c2[2] + d}, {c2[0] - d, c2[1] - d, c2[2] - d}}
			etcPaint(paint, index, put, opaque)
			return
		case bb+db < 0 || bb+db > 31: // planar
			ro, go_, bo := ext6(bits(62, 57)), ext7(bit(56)<<6|bits(54, 49)), ext6(bit(48)<<5|bits(44, 43)<<3|bits(41, 39))
			rh, gh, bh := ext6(bits(38, 34)<<1|bit(32)), ext7(bits(31, 25)), ext6(bits(24, 19))
			rv, gv, bv := ext6(bits(18, 13)), ext7(bits(12, 6)), ext6(bits(5, 0))
			for y := 0; y < 4; y++ {
				for x := 0; x < 4; x++ {
					put(x, y, (x*(rh-ro)+y*(rv-ro)+4*ro+2)>>2, (x*(gh-go_)+y*(gv-go_)+4*go_+2)>>2,
						(x*(bh-bo)+y*(bv-bo)+4*bo+2)>>2, 255)
				}
			}
			return
		}
	}
	var base [2][3]int
	if diff {
		r, g, bb := bits(63, 59), bits(55, 51), bits(47, 43)
		dr, dg, db := int(int8(bits(58, 56)<<5))>>5, int(int8(bits(50, 48)<<5))>>5, int(int8(bits(42, 40)<<5))>>5
		base[0] = [3]int{ext5(r), ext5(g), ext5(bb)}
		base[1] = [3]int{ext5(uint64(int(r)+dr) & 31), ext5(uint64(int(g)+dg) & 31), ext5(uint64(int(bb)+db) & 31)}
	} else {
		base[0] = [3]int{ext4(bits(63, 60)), ext4(bits(55, 52)), ext4(bits(47, 44))}
		base[1] = [3]int{ext4(bits(59, 56)), ext4(bits(51, 48)), ext4(bits(43, 40))}
	}
	tables := [2]uint64{bits(39, 37), bits(36, 34)}
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			s := 0
			if flip && y >= 2 || !flip && x >= 2 {
				s = 1
			}
			idx := index(x, y)
			if !opaque && idx == 2 {
				out[y*4+x] = [4]byte{}
				continue
			}
			mod := etcModifiers[tables[s]][idx]
			if !opaque && idx == 0 {
				mod = 0
			}
			c := base[s]
			put(x, y, c[0]+mod, c[1]+mod, c[2]+mod, 255)
		}
	}
}

// etcPaint fills a T- or H-mode block from its four paint colours.
func etcPaint(p [4][3]int, index func(x, y int) int, put func(x, y, r, g, b int, a byte), opaque bool) {
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			i := index(x, y)
			if !opaque && i == 2 {
				put(x, y, 0, 0, 0, 0)
				continue
			}
			put(x, y, p[i][0], p[i][1], p[i][2], 255)
		}
	}
}

// eacAlphaBlock decodes 64 bits of EAC alpha into out's alpha channel.
func eacAlphaBlock(b uint64, out *[16][4]byte) {
	base := int(b >> 56)
	mult := int(b >> 52 & 15)
	tab := &eacModifiers[b>>48&15]
	for i := 0; i < 16; i++ {
		x, y := i/4, i%4
		idx := b >> uint(45-3*i) & 7
		out[y*4+x][3] = clamp255(base + tab[idx]*mult)
	}
}

// decodeETC decodes an ETC1/ETC2 texture of w×h texels in the GL format
// fmt to RGBA8; ok is false for a format it doesn't know.
func decodeETC(data []byte, w, h int, fmt uint32) (pix []byte, ok bool) {
	var blockBytes int
	var alpha, etc2, punch bool
	switch fmt {
	case 0x8D64: // ETC1_RGB8_OES
		blockBytes = 8
	case 0x9274, 0x9275: // COMPRESSED_RGB8_ETC2, SRGB8
		blockBytes, etc2 = 8, true
	case 0x9276, 0x9277: // RGB8_PUNCHTHROUGH_ALPHA1_ETC2, SRGB8
		blockBytes, etc2, punch = 8, true, true
	case 0x9278, 0x9279: // RGBA8_ETC2_EAC, SRGB8_ALPHA8
		blockBytes, etc2, alpha = 16, true, true
	default:
		return nil, false
	}
	pix = make([]byte, w*h*4)
	bw, bh := (w+3)/4, (h+3)/4
	var blk [16][4]byte
	for by := 0; by < bh; by++ {
		for bx := 0; bx < bw; bx++ {
			o := (by*bw + bx) * blockBytes
			if o+blockBytes > len(data) {
				return pix, true
			}
			c := data[o:]
			if alpha {
				etcColorBlock(binary.BigEndian.Uint64(c[8:]), &blk, etc2, punch)
				eacAlphaBlock(binary.BigEndian.Uint64(c), &blk)
			} else {
				etcColorBlock(binary.BigEndian.Uint64(c), &blk, etc2, punch)
			}
			for y := 0; y < 4; y++ {
				py := by*4 + y
				if py >= h {
					break
				}
				for x := 0; x < 4; x++ {
					px := bx*4 + x
					if px >= w {
						break
					}
					copy(pix[(py*w+px)*4:], blk[y*4+x][:])
				}
			}
		}
	}
	return pix, true
}

// etcSize is the byte size of an ETC texture of w×h texels in GL format f,
// or 0 for a format that isn't ETC.
func etcSize(w, h int, f uint32) int {
	blocks := ((w + 3) / 4) * ((h + 3) / 4)
	switch f {
	case 0x8D64, 0x9274, 0x9275, 0x9276, 0x9277:
		return blocks * 8
	case 0x9278, 0x9279:
		return blocks * 16
	}
	return 0
}
