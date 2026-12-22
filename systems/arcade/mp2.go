package arcade

// An MPEG-1 audio Layer I/II decoder, for the Model 3 Digital Sound Board's
// music. It follows the method and tables of minimp3 by lieff (public
// domain, CC0: https://github.com/lieff/minimp3): bit allocation and scale
// factors read per frame, samples dequantized per granule, then a DCT-II
// and the 512-tap polyphase synthesis window.
//
// The stream is read from memory by bit position, since a track's frames
// need not start on a byte boundary.

type mp2Decoder struct {
	qmf [15 * 64]float32 // the synthesis filter state
}

type mp2Bits struct {
	b     []byte
	pos   int // in bits
	limit int
}

func (bs *mp2Bits) get(n int) uint32 {
	if n == 0 {
		return 0
	}
	if bs.pos+n > bs.limit {
		bs.pos += n
		return 0
	}
	var v uint32
	for i := 0; i < n; i++ {
		p := bs.pos + i
		v = v<<1 | uint32(bs.b[p>>3]>>(7-uint(p&7))&1)
	}
	bs.pos += n
	return v
}

// mp2Header reads the 4-byte header at bit position pos.
func mp2Header(mem []byte, pos int) (h [4]byte, ok bool) {
	if pos < 0 || (pos+32+7)/8 > len(mem) {
		return h, false
	}
	bs := mp2Bits{b: mem, pos: pos, limit: len(mem) * 8}
	for i := range h {
		h[i] = byte(bs.get(8))
	}
	layer := h[1] >> 1 & 3
	ok = h[0] == 0xFF && h[1]&0xF0 == 0xF0 && layer != 0 && layer != 1 && h[2]>>4 != 15 && h[2]>>2&3 != 3
	return
}

func mp2Kbps(h [4]byte) int {
	tab := [2][15]int{ // Layer II, Layer I (MPEG-1), half rates
		{0, 16, 24, 28, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192},
		{0, 16, 32, 48, 64, 80, 96, 112, 128, 144, 160, 176, 192, 208, 224},
	}
	l := 0
	if h[1]&6 == 6 {
		l = 1
	}
	return 2 * tab[l][h[2]>>4]
}

func mp2Rate(h [4]byte) int { return [3]int{44100, 48000, 32000}[h[2]>>2&3] }

// mp2FrameBytes is a frame's length (with padding), or 0 for free format.
func mp2FrameBytes(h [4]byte) int {
	layer1 := h[1]&6 == 6
	samples := 1152
	if layer1 {
		samples = 384
	}
	n := samples * mp2Kbps(h) * 125 / mp2Rate(h)
	if layer1 {
		n &^= 3
	}
	if n == 0 {
		return 0
	}
	if h[2]&2 != 0 {
		if layer1 {
			n += 4
		} else {
			n++
		}
	}
	return n
}

// mp2Sync finds the first frame at or after bit position pos (searching
// bit by bit, up to max bits), checking that another frame follows it.
func mp2Sync(mem []byte, pos, max int) int {
	for p := pos; p < pos+max; p++ {
		h, ok := mp2Header(mem, p)
		if !ok {
			continue
		}
		n := mp2FrameBytes(h)
		if n == 0 {
			continue
		}
		if h2, ok2 := mp2Header(mem, p+n*8); ok2 && h2[1]&0xFE == h[1]&0xFE && h2[2]&0x0C == h[2]&0x0C {
			return p
		}
	}
	return -1
}

type mp2Scale struct {
	scf         [3 * 64]float32
	total       int
	stereoBands int
	bitalloc    [64]uint8
	scfcod      [64]uint8
}

type mp2Alloc struct{ tabOffset, width, count int }

var mp2BitallocCodes = []uint8{
	0, 17, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16,
	0, 17, 18, 3, 19, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 16,
	0, 17, 18, 3, 19, 4, 5, 16,
	0, 17, 18, 16,
	0, 17, 18, 19, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15,
	0, 17, 18, 3, 19, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14,
	0, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16,
}

var mp2Deq [18 * 3]float32

func init() {
	div := []float32{3, 7, 15, 31, 63, 127, 255, 511, 1023, 2047, 4095, 8191, 16383, 32767, 65535, 3, 5, 9}
	for i, d := range div {
		mp2Deq[i*3] = 9.53674316e-07 / d
		mp2Deq[i*3+1] = 7.56931807e-07 / d
		mp2Deq[i*3+2] = 6.00777173e-07 / d
	}
}

func mp2AllocTable(h [4]byte, sci *mp2Scale) []mp2Alloc {
	mode := int(h[3] >> 6 & 3)
	stereo := 32
	switch mode {
	case 3:
		stereo = 0
	case 1:
		stereo = int(h[3]>>4&3)<<2 + 4
	}
	var alloc []mp2Alloc
	var n int
	if h[1]&6 == 6 { // Layer I
		alloc = []mp2Alloc{{76, 4, 32}}
		n = 32
	} else {
		kbps := mp2Kbps(h)
		if mode != 3 {
			kbps >>= 1
		}
		if kbps == 0 {
			kbps = 192
		}
		alloc = []mp2Alloc{{0, 4, 3}, {16, 4, 8}, {32, 3, 12}, {40, 2, 7}}
		n = 27
		sr := int(h[2] >> 2 & 3)
		if kbps < 56 {
			alloc = []mp2Alloc{{44, 4, 2}, {44, 3, 10}}
			n = 8
			if sr == 2 {
				n = 12
			}
		} else if kbps >= 96 && sr != 1 {
			n = 30
		}
	}
	sci.total = n
	sci.stereoBands = min(stereo, n)
	return alloc
}

func (sci *mp2Scale) read(h [4]byte, bs *mp2Bits) {
	alloc := mp2AllocTable(h, sci)
	k, width, ai := 0, 0, 0
	codes := mp2BitallocCodes
	for i := 0; i < sci.total; i++ {
		if i == k && ai < len(alloc) {
			k += alloc[ai].count
			width = alloc[ai].width
			codes = mp2BitallocCodes[alloc[ai].tabOffset:]
			ai++
		}
		ba := codes[bs.get(width)]
		sci.bitalloc[2*i] = ba
		if i < sci.stereoBands {
			ba = codes[bs.get(width)]
		}
		if sci.stereoBands != 0 {
			sci.bitalloc[2*i+1] = ba
		} else {
			sci.bitalloc[2*i+1] = 0
		}
	}
	layer1 := h[1]&6 == 6
	for i := 0; i < 2*sci.total; i++ {
		switch {
		case sci.bitalloc[i] == 0:
			sci.scfcod[i] = 6
		case layer1:
			sci.scfcod[i] = 2
		default:
			sci.scfcod[i] = uint8(bs.get(2))
		}
	}
	o := 0
	for i := 0; i < 2*sci.total; i++ {
		var s float32
		ba := int(sci.bitalloc[i])
		mask := 0
		if ba != 0 {
			mask = 4 + (19>>sci.scfcod[i])&3
		}
		for m := 4; m != 0; m >>= 1 {
			if mask&m != 0 {
				b := int(bs.get(6))
				s = mp2Deq[ba*3-6+b%3] * float32(uint32(1)<<21>>uint(b/3))
			}
			sci.scf[o] = s
			o++
		}
	}
	for i := sci.stereoBands; i < sci.total; i++ {
		sci.bitalloc[2*i+1] = 0
	}
}

func (sci *mp2Scale) dequantize(gr []float32, bs *mp2Bits, group int) int {
	for j := 0; j < 4; j++ {
		dst := group * j
		choff := 576
		for i := 0; i < 2*sci.total; i++ {
			ba := int(sci.bitalloc[i])
			if ba != 0 {
				if ba < 17 {
					half := 1<<(ba-1) - 1
					for k := 0; k < group; k++ {
						gr[dst+k] = float32(int(bs.get(ba)) - half)
					}
				} else {
					mod := uint32(2<<(ba-17)) + 1
					code := bs.get(int(mod + 2 - mod>>3))
					for k := 0; k < group; k++ {
						gr[dst+k] = float32(int(code%mod) - int(mod/2))
						code /= mod
					}
				}
			}
			dst += choff
			choff = 18 - choff
		}
	}
	return group * 4
}

func (sci *mp2Scale) applyScf(scf []float32, dst []float32) {
	sb := sci.stereoBands * 18
	copy(dst[576+sb:576+sci.total*18], dst[sb:sci.total*18])
	for i := 0; i < sci.total; i++ {
		d := dst[i*18:]
		s := scf[i*6:]
		for k := 0; k < 12; k++ {
			d[k] *= s[0]
			d[k+576] *= s[3]
		}
	}
}

// decode decodes the frame at bit position pos into pcm (interleaved
// stereo, 1152 or 384 pairs); it returns the frame's length in bits and
// the pairs made, or 0, 0 if there is no frame there.
func (d *mp2Decoder) decode(mem []byte, pos int, pcm []int16) (bits, n int) {
	h, ok := mp2Header(mem, pos)
	fb := mp2FrameBytes(h)
	if !ok || fb == 0 {
		return 0, 0
	}
	bs := mp2Bits{b: mem, pos: pos + 32, limit: min(pos+fb*8, len(mem)*8)}
	if h[1]&1 == 0 {
		bs.get(16) // CRC
	}
	nch := 2
	if h[3]&0xC0 == 0xC0 {
		nch = 1
	}
	group := 3
	if h[1]&6 == 6 {
		group = 1
	}
	var sci mp2Scale
	sci.read(h, &bs)
	var gr [576 * 2]float32
	var out [384 * 2]int16
	i := 0
	for igr := 0; igr < 3; igr++ {
		i += sci.dequantize(gr[i:], &bs, group)
		if i == 12 {
			i = 0
			sci.applyScf(sci.scf[igr:], gr[:])
			d.synthGranule(gr[:], 12, nch, out[:])
			for k := 0; k < 384; k++ {
				l := out[k*nch]
				r := out[k*nch+nch-1]
				pcm[2*(n+k)] = l
				pcm[2*(n+k)+1] = r
			}
			n += 384
			gr = [576 * 2]float32{}
		}
		if bs.pos > bs.limit {
			return fb * 8, n
		}
	}
	return fb * 8, n
}

// --- synthesis ---

var mp2Sec = [24]float32{
	10.19000816, 0.50060302, 0.50241929, 3.40760851, 0.50547093, 0.52249861, 2.05778098, 0.51544732,
	0.56694406, 1.48416460, 0.53104258, 0.64682180, 1.16943991, 0.55310392, 0.78815460, 0.97256821,
	0.58293498, 1.06067765, 0.83934963, 0.62250412, 1.72244716, 0.74453628, 0.67480832, 5.10114861,
}

func mp2DCT2(gr []float32, n int) {
	for k := 0; k < n; k++ {
		var t [4][8]float32
		y := gr[k:]
		for i := 0; i < 8; i++ {
			x0, x1 := y[i*18], y[(15-i)*18]
			x2, x3 := y[(16+i)*18], y[(31-i)*18]
			t0, t1 := x0+x3, x1+x2
			t2 := (x1 - x2) * mp2Sec[3*i]
			t3 := (x0 - x3) * mp2Sec[3*i+1]
			t[0][i] = t0 + t1
			t[1][i] = (t0 - t1) * mp2Sec[3*i+2]
			t[2][i] = t3 + t2
			t[3][i] = (t3 - t2) * mp2Sec[3*i+2]
		}
		for i := 0; i < 4; i++ {
			x := &t[i]
			x0, x1, x2, x3, x4, x5, x6, x7 := x[0], x[1], x[2], x[3], x[4], x[5], x[6], x[7]
			xt := x0 - x7
			x0 += x7
			x7 = x1 - x6
			x1 += x6
			x6 = x2 - x5
			x2 += x5
			x5 = x3 - x4
			x3 += x4
			x4 = x0 - x3
			x0 += x3
			x3 = x1 - x2
			x1 += x2
			x[0] = x0 + x1
			x[4] = (x0 - x1) * 0.70710677
			x5 = x5 + x6
			x6 = (x6 + x7) * 0.70710677
			x7 = x7 + xt
			x3 = (x3 + x4) * 0.70710677
			x5 -= x7 * 0.198912367
			x7 += x5 * 0.382683432
			x5 -= x7 * 0.198912367
			x0 = xt - x6
			xt += x6
			x[1] = (xt + x7) * 0.50979561
			x[2] = (x4 + x3) * 0.54119611
			x[3] = (x0 - x5) * 0.60134488
			x[5] = (x0 + x5) * 0.89997619
			x[6] = (x4 - x3) * 1.30656302
			x[7] = (xt - x7) * 2.56291556
		}
		o := 0
		for i := 0; i < 7; i++ {
			y[o+0*18] = t[0][i]
			y[o+1*18] = t[2][i] + t[3][i] + t[3][i+1]
			y[o+2*18] = t[1][i] + t[1][i+1]
			y[o+3*18] = t[2][i+1] + t[3][i] + t[3][i+1]
			o += 4 * 18
		}
		y[o+0*18] = t[0][7]
		y[o+1*18] = t[2][7] + t[3][7]
		y[o+2*18] = t[1][7]
		y[o+3*18] = t[3][7]
	}
}

func mp2PCM(s float32) int16 {
	if s >= 32766.5 {
		return 32767
	}
	if s <= -32767.5 {
		return -32768
	}
	v := int32(s + 0.5) // truncates toward zero
	if v < 0 {
		v--
	}
	return int16(v)
}

var mp2Win = [15 * 16]float32{
	-1, 26, -31, 208, 218, 401, -519, 2063, 2000, 4788, -5517, 7134, 5959, 35640, -39336, 74992,
	-1, 24, -35, 202, 222, 347, -581, 2080, 1952, 4425, -5879, 7640, 5288, 33791, -41176, 74856,
	-1, 21, -38, 196, 225, 294, -645, 2087, 1893, 4063, -6237, 8092, 4561, 31947, -43006, 74630,
	-1, 19, -41, 190, 227, 244, -711, 2085, 1822, 3705, -6589, 8492, 3776, 30112, -44821, 74313,
	-1, 17, -45, 183, 228, 197, -779, 2075, 1739, 3351, -6935, 8840, 2935, 28289, -46617, 73908,
	-1, 16, -49, 176, 228, 153, -848, 2057, 1644, 3004, -7271, 9139, 2037, 26482, -48390, 73415,
	-2, 14, -53, 169, 227, 111, -919, 2032, 1535, 2663, -7597, 9389, 1082, 24694, -50137, 72835,
	-2, 13, -58, 161, 224, 72, -991, 2001, 1414, 2330, -7910, 9592, 70, 22929, -51853, 72169,
	-2, 11, -63, 154, 221, 36, -1064, 1962, 1280, 2006, -8209, 9750, -998, 21189, -53534, 71420,
	-2, 10, -68, 147, 215, 2, -1137, 1919, 1131, 1692, -8491, 9863, -2122, 19478, -55178, 70590,
	-3, 9, -73, 139, 208, -29, -1210, 1870, 970, 1388, -8755, 9935, -3300, 17799, -56778, 69679,
	-3, 8, -79, 132, 200, -57, -1283, 1817, 794, 1095, -8998, 9966, -4533, 16155, -58333, 68692,
	-4, 7, -85, 125, 189, -83, -1356, 1759, 605, 814, -9219, 9959, -5818, 14548, -59838, 67629,
	-4, 7, -91, 117, 177, -106, -1428, 1698, 402, 545, -9416, 9916, -7154, 12980, -61289, 66494,
	-5, 6, -97, 111, 163, -127, -1498, 1634, 185, 288, -9585, 9838, -8540, 11455, -62684, 65290,
}

// synthPair makes the two outputs that need no butterfly (positions 0 and
// 16 of each 32), from z (a window into lins).
func synthPair(pcm []int16, at, nch int, lins []float32, z int) {
	zz := func(k int) float32 { return lins[z+k*64] }
	a := (zz(14) - zz(0)) * 29
	a += (zz(1) + zz(13)) * 213
	a += (zz(12) - zz(2)) * 459
	a += (zz(3) + zz(11)) * 2037
	a += (zz(10) - zz(4)) * 5153
	a += (zz(5) + zz(9)) * 6574
	a += (zz(8) - zz(6)) * 37489
	a += zz(7) * 75038
	pcm[at] = mp2PCM(a)
	z += 2
	a = zz(14) * 104
	a += zz(12) * 1567
	a += zz(10) * 9727
	a += zz(8) * 64019
	a += zz(6) * -9975
	a += zz(4) * -45
	a += zz(2) * 146
	a += zz(0) * -5
	pcm[at+16*nch] = mp2PCM(a)
}

// synth makes 64 output samples per channel from two subband sample
// columns (xl at gr[x], xr 576 further), lins at base.
func synth(gr []float32, x int, pcm []int16, dst int, nch int, lins []float32, base int) {
	xr := x + 576*(nch-1)
	dl, dr := dst, dst+nch-1
	zlin := base + 15*64
	lins[zlin+4*15] = gr[x+18*16]
	lins[zlin+4*15+1] = gr[xr+18*16]
	lins[zlin+4*15+2] = gr[x]
	lins[zlin+4*15+3] = gr[xr]
	lins[zlin+4*31] = gr[x+1+18*16]
	lins[zlin+4*31+1] = gr[xr+1+18*16]
	lins[zlin+4*31+2] = gr[x+1]
	lins[zlin+4*31+3] = gr[xr+1]

	synthPair(pcm, dr, nch, lins, base+4*15+1)
	synthPair(pcm, dr+32*nch, nch, lins, base+4*15+64+1)
	synthPair(pcm, dl, nch, lins, base+4*15)
	synthPair(pcm, dl+32*nch, nch, lins, base+4*15+64)

	for i := 14; i >= 0; i-- {
		lins[zlin+4*i] = gr[x+18*(31-i)]
		lins[zlin+4*i+1] = gr[xr+18*(31-i)]
		lins[zlin+4*i+2] = gr[x+1+18*(31-i)]
		lins[zlin+4*i+3] = gr[xr+1+18*(31-i)]
		lins[zlin+4*(i+16)] = gr[x+1+18*(1+i)]
		lins[zlin+4*(i+16)+1] = gr[xr+1+18*(1+i)]
		lins[zlin+4*(i-16)+2] = gr[x+18*(1+i)]
		lins[zlin+4*(i-16)+3] = gr[xr+18*(1+i)]
		var a, b [4]float32
		w := (14 - i) * 16
		for k := 0; k < 8; k++ {
			w0, w1 := mp2Win[w+2*k], mp2Win[w+2*k+1]
			vz := zlin + 4*i - k*64
			vy := zlin + 4*i - (15-k)*64
			for j := 0; j < 4; j++ {
				z, y := lins[vz+j], lins[vy+j]
				switch {
				case k == 0:
					b[j] = z*w1 + y*w0
					a[j] = z*w0 - y*w1
				case k&1 == 1:
					b[j] += z*w1 + y*w0
					a[j] += y*w1 - z*w0
				default:
					b[j] += z*w1 + y*w0
					a[j] += z*w0 - y*w1
				}
			}
		}
		pcm[dr+(15-i)*nch] = mp2PCM(a[1])
		pcm[dr+(17+i)*nch] = mp2PCM(b[1])
		pcm[dl+(15-i)*nch] = mp2PCM(a[0])
		pcm[dl+(17+i)*nch] = mp2PCM(b[0])
		pcm[dr+(47-i)*nch] = mp2PCM(a[3])
		pcm[dr+(49+i)*nch] = mp2PCM(b[3])
		pcm[dl+(47-i)*nch] = mp2PCM(a[2])
		pcm[dl+(49+i)*nch] = mp2PCM(b[2])
	}
}

func (d *mp2Decoder) synthGranule(gr []float32, nbands, nch int, pcm []int16) {
	for i := 0; i < nch; i++ {
		mp2DCT2(gr[576*i:], nbands)
	}
	lins := make([]float32, (18+15)*64)
	copy(lins, d.qmf[:])
	for i := 0; i < nbands; i += 2 {
		synth(gr, i, pcm, 32*nch*i, nch, lins, i*64)
	}
	if nch == 1 {
		for i := 0; i < 15*64; i += 2 {
			d.qmf[i] = lins[nbands*64+i]
		}
	} else {
		copy(d.qmf[:], lins[nbands*64:nbands*64+15*64])
	}
}
