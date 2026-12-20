package n64

import (
	"encoding/binary"
)

// RDP is the Reality Display Processor: it takes 64-bit commands (from
// RDRAM, or from the RSP's data memory) and draws triangles and rectangles
// into the colour image, with textures from its 4 KB texture memory
// (TMEM), the colour combiner, the blender and the Z buffer. Drawn in
// software, a pixel at a time.
type RDP struct {
	m *Machine

	tmem [0x1000]byte

	other   uint64 // set other modes
	combine uint64

	fillColor, fogColor, blendColor, primColor, envColor [4]int32 // r, g, b, a (fill: raw)
	fillRaw                                              uint32
	primZ, primDZ                                        uint32
	primLOD                                              int32
	keyCenter, keyScale                                  [3]int32
	convert                                              [6]int32

	sxh, syh, sxl, syl int32 // scissor (10.2)

	colorAddr, colorWidth, colorSize, colorFmt uint32
	zAddr                                      uint32
	texAddr, texWidth, texSize, texFmt         uint32

	tiles [8]tile

	cmdBuf []uint64

	mux    [2]combMux // the combine mode decoded (for muxFor)
	muxFor uint64
	muxOK  bool
}

type tile struct {
	fmt, size, line, tmem, pal   uint32
	ct, mt, cs, ms               bool
	maskT, shiftT, maskS, shiftS uint32
	sl, tl, sh, th               int32 // 10.2
}

func (d *RDP) reset() {
	m := d.m
	*d = RDP{m: m}
}

// Run takes the commands from DP_CURRENT to DP_END.
func (d *RDP) Run() {
	m := d.m
	if m.dpStatus&2 != 0 { // frozen
		return
	}
	for m.dpCur < m.dpEnd {
		var w uint64
		if m.dpStatus&1 != 0 { // from DMEM
			w = binary.BigEndian.Uint64(m.DMEM[m.dpCur&0xFF8:])
		} else if int(m.dpCur)+8 <= len(m.RDRAM) {
			w = binary.BigEndian.Uint64(m.RDRAM[m.dpCur:])
		}
		m.dpCur += 8
		d.cmdBuf = append(d.cmdBuf, w)
		need := cmdLen[d.cmdBuf[0]>>56&0x3F]
		if len(d.cmdBuf) >= need {
			d.command(d.cmdBuf)
			d.cmdBuf = d.cmdBuf[:0]
		}
	}
	m.dpStatus |= 0x80 // ready
}

// cmdLen is each command's length in 64-bit words.
var cmdLen [64]int

func init() {
	for i := range cmdLen {
		cmdLen[i] = 1
	}
	for i := 8; i < 16; i++ {
		n := 4
		if i&4 != 0 {
			n += 8
		}
		if i&2 != 0 {
			n += 8
		}
		if i&1 != 0 {
			n += 2
		}
		cmdLen[i] = n
	}
	cmdLen[0x24], cmdLen[0x25] = 2, 2
}

func (d *RDP) command(c []uint64) {
	w := c[0]
	switch w >> 56 & 0x3F {
	case 0x08, 0x09, 0x0A, 0x0B, 0x0C, 0x0D, 0x0E, 0x0F:
		d.triangle(c)
	case 0x24, 0x25:
		d.texRect(c[0], c[1], w>>56&0x3F == 0x25)
	case 0x29: // sync full
		d.m.raise(miDP)
	case 0x2A: // key GB
		d.keyCenter[1], d.keyScale[1] = int32(w>>24&0xFF), int32(w>>16&0xFF)
		d.keyCenter[2], d.keyScale[2] = int32(w>>8&0xFF), int32(w&0xFF)
	case 0x2B:
		d.keyCenter[0], d.keyScale[0] = int32(w>>8&0xFF), int32(w&0xFF)
	case 0x2C:
		for i := 0; i < 6; i++ {
			d.convert[i] = int32(int64(w<<(10+9*uint(i))) >> 55)
		}
	case 0x2D:
		d.sxh, d.syh = int32(w>>44&0xFFF), int32(w>>32&0xFFF)
		d.sxl, d.syl = int32(w>>12&0xFFF), int32(w&0xFFF)
	case 0x2E:
		d.primZ, d.primDZ = uint32(w>>16&0xFFFF), uint32(w&0xFFFF)
	case 0x2F:
		d.other = w
	case 0x30:
		d.loadTLUT(w)
	case 0x32:
		t := &d.tiles[w>>24&7]
		t.sl, t.tl = int32(w>>44&0xFFF), int32(w>>32&0xFFF)
		t.sh, t.th = int32(w>>12&0xFFF), int32(w&0xFFF)
	case 0x33:
		d.loadBlock(w)
	case 0x34:
		d.loadTile(w)
	case 0x35:
		t := &d.tiles[w>>24&7]
		t.fmt, t.size = uint32(w>>53&7), uint32(w>>51&3)
		t.line, t.tmem = uint32(w>>41&0x1FF), uint32(w>>32&0x1FF)
		t.pal = uint32(w >> 20 & 15)
		t.ct, t.mt = w>>19&1 != 0, w>>18&1 != 0
		t.maskT, t.shiftT = uint32(w>>14&15), uint32(w>>10&15)
		t.cs, t.ms = w>>9&1 != 0, w>>8&1 != 0
		t.maskS, t.shiftS = uint32(w>>4&15), uint32(w&15)
	case 0x36:
		d.fillRect(w)
	case 0x37:
		d.fillRaw = uint32(w)
	case 0x38:
		d.fogColor = rgba32(uint32(w))
	case 0x39:
		d.blendColor = rgba32(uint32(w))
	case 0x3A:
		d.primColor = rgba32(uint32(w))
		d.primLOD = int32(w >> 32 & 0xFF)
	case 0x3B:
		d.envColor = rgba32(uint32(w))
	case 0x3C:
		d.combine = w
	case 0x3D:
		d.texFmt, d.texSize = uint32(w>>53&7), uint32(w>>51&3)
		d.texWidth, d.texAddr = uint32(w>>32&0x3FF)+1, uint32(w&0xFFFFFF)
	case 0x3E:
		d.zAddr = uint32(w & 0xFFFFFF)
	case 0x3F:
		d.colorFmt, d.colorSize = uint32(w>>53&7), uint32(w>>51&3)
		d.colorWidth, d.colorAddr = uint32(w>>32&0x3FF)+1, uint32(w&0xFFFFFF)
	}
}

func rgba32(v uint32) [4]int32 {
	return [4]int32{int32(v >> 24), int32(v >> 16 & 0xFF), int32(v >> 8 & 0xFF), int32(v & 0xFF)}
}

func (d *RDP) cycleType() uint64 { return d.other >> 52 & 3 }

// --- memory ---

func (d *RDP) rd8(a uint32) byte {
	a &= 0xFFFFFF
	if int(a) < len(d.m.RDRAM) {
		return d.m.RDRAM[a]
	}
	return 0
}

func (d *RDP) rd16(a uint32) uint16 { return uint16(d.rd8(a))<<8 | uint16(d.rd8(a+1)) }

func (d *RDP) wr8(a uint32, v byte) {
	a &= 0xFFFFFF
	if int(a) < len(d.m.RDRAM) {
		d.m.RDRAM[a] = v
	}
}

func (d *RDP) wr16(a uint32, v uint16) {
	a &= 0xFFFFFF
	if int(a)+2 <= len(d.m.RDRAM) {
		binary.BigEndian.PutUint16(d.m.RDRAM[a:], v)
	}
}

func (d *RDP) wr32(a uint32, v uint32) {
	a &= 0xFFFFFF
	if int(a)+4 <= len(d.m.RDRAM) {
		binary.BigEndian.PutUint32(d.m.RDRAM[a:], v)
	}
}

// --- texture loading ---

func (d *RDP) loadTLUT(w uint64) {
	t := &d.tiles[w>>24&7]
	sl, tl := uint32(w>>44&0xFFF)>>2, uint32(w>>32&0xFFF)>>2
	sh := uint32(w>>12&0xFFF) >> 2
	n := sh - sl + 1
	src := d.texAddr + (tl*d.texWidth+sl)*2
	base := t.tmem * 8
	for i := uint32(0); i < n && i < 256; i++ {
		v := d.rd16(src + i*2)
		for k := uint32(0); k < 4; k++ { // each entry four times, as the hardware does
			o := (base + i*8 + k*2) & 0xFFF
			d.tmem[o], d.tmem[o+1] = byte(v>>8), byte(v)
		}
	}
}

func (d *RDP) loadBlock(w uint64) {
	t := &d.tiles[w>>24&7]
	sl, tl := uint32(w>>44&0xFFF), uint32(w>>32&0xFFF)
	sh, dxt := uint32(w>>12&0xFFF), uint32(w&0xFFF)
	t.sl, t.tl, t.sh, t.th = int32(sl<<2), int32(tl<<2), int32(sh<<2), int32(dxt)
	bpp := texelBits(d.texSize)
	bytes := ((sh-sl+1)*bpp + 7) / 8
	src := d.texAddr + (tl*d.texWidth+sl)*bpp/8
	words := (bytes + 7) / 8
	base := t.tmem * 8
	acc := uint32(0)
	for i := uint32(0); i < words; i++ {
		odd := (acc>>11)&1 != 0
		for k := uint32(0); k < 8; k++ {
			o := base + i*8 + k
			if odd {
				o ^= 4
			}
			if d.texSize == 3 { // 32-bit: red/green in the low half, blue/alpha in the high
				continue
			}
			d.tmem[o&0xFFF] = d.rd8(src + i*8 + k)
		}
		if d.texSize == 3 {
			for k := uint32(0); k < 8; k += 4 {
				o := base + i*4 + k/2
				if odd {
					o ^= 4
				}
				p := src + i*8 + k
				d.tmem[o&0x7FF], d.tmem[(o+1)&0x7FF] = d.rd8(p), d.rd8(p+1)
				d.tmem[0x800|o&0x7FF], d.tmem[0x800|(o+1)&0x7FF] = d.rd8(p+2), d.rd8(p+3)
			}
		}
		acc += dxt
	}
}

func (d *RDP) loadTile(w uint64) {
	t := &d.tiles[w>>24&7]
	sl, tl := uint32(w>>44&0xFFF), uint32(w>>32&0xFFF)
	sh, th := uint32(w>>12&0xFFF), uint32(w&0xFFF)
	t.sl, t.tl, t.sh, t.th = int32(sl), int32(tl), int32(sh), int32(th)
	sl, tl, sh, th = sl>>2, tl>>2, sh>>2, th>>2
	bpp := texelBits(d.texSize)
	base := t.tmem * 8
	for y := tl; y <= th; y++ {
		row := base + (y-tl)*t.line*8
		if d.texSize == 3 {
			for x := sl; x <= sh; x++ {
				p := d.texAddr + (y*d.texWidth+x)*4
				o := row + (x-sl)*2
				if (y-tl)&1 != 0 {
					o ^= 4
				}
				d.tmem[o&0x7FF], d.tmem[(o+1)&0x7FF] = d.rd8(p), d.rd8(p+1)
				d.tmem[0x800|o&0x7FF], d.tmem[0x800|(o+1)&0x7FF] = d.rd8(p+2), d.rd8(p+3)
			}
			continue
		}
		n := ((sh-sl+1)*bpp + 7) / 8
		src := d.texAddr + (y*d.texWidth+sl)*bpp/8
		for i := uint32(0); i < n; i++ {
			o := row + i
			if (y-tl)&1 != 0 {
				o ^= 4
			}
			d.tmem[o&0xFFF] = d.rd8(src + i)
		}
	}
}

func texelBits(size uint32) uint32 { return 4 << size }

// --- texture sampling ---

// texel reads texel (s, t) of tile tn (whole texels, after wrapping) as
// r, g, b, a.
func (d *RDP) texel(tn uint32, s, t int32) [4]int32 {
	tl := &d.tiles[tn&7]
	s, t = wrapCoord(s, tl.maskS, tl.ms, tl.cs, tl.sl, tl.sh), wrapCoord(t, tl.maskT, tl.mt, tl.ct, tl.tl, tl.th)
	base := tl.tmem*8 + uint32(t)*tl.line*8
	odd := uint32(t&1) * 4
	tlut := d.other>>47&1 != 0
	switch tl.size {
	case 0: // 4-bit
		o := (base + uint32(s)/2) ^ odd
		b := d.tmem[o&0xFFF]
		v := b >> 4
		if s&1 != 0 {
			v = b & 15
		}
		if tlut {
			return d.palette(tl.pal<<4 | uint32(v))
		}
		switch tl.fmt {
		case 3: // IA4
			i := int32(v>>1) * 255 / 7
			return [4]int32{i, i, i, int32(v&1) * 255}
		default: // I4, and CI4 without the palette
			i := int32(v) * 17
			return [4]int32{i, i, i, i}
		}
	case 1: // 8-bit
		o := (base + uint32(s)) ^ odd
		v := d.tmem[o&0xFFF]
		if tlut {
			return d.palette(uint32(v))
		}
		switch tl.fmt {
		case 3: // IA8
			i := int32(v>>4) * 17
			return [4]int32{i, i, i, int32(v&15) * 17}
		default: // I8, and CI8 without the palette: the index as it is
			i := int32(v)
			return [4]int32{i, i, i, i}
		}
	case 2: // 16-bit
		o := (base + uint32(s)*2) ^ odd
		v := uint16(d.tmem[o&0xFFF])<<8 | uint16(d.tmem[(o+1)&0xFFF])
		if tlut { // any format: the high byte is a palette index
			return d.palette(uint32(v >> 8))
		}
		if tl.fmt == 3 { // IA16
			i := int32(v >> 8)
			return [4]int32{i, i, i, int32(v & 0xFF)}
		}
		return rgba16(v)
	default: // 32-bit: split halves
		// each half holds 16 bits a texel, addressed like a 16-bit
		// texture (rows of line words); odd rows swap 32-bit words
		o := (base + uint32(s)*2) ^ odd
		rg := uint16(d.tmem[o&0x7FF])<<8 | uint16(d.tmem[(o+1)&0x7FF])
		ba := uint16(d.tmem[0x800|o&0x7FF])<<8 | uint16(d.tmem[0x800|(o+1)&0x7FF])
		return [4]int32{int32(rg >> 8), int32(rg & 0xFF), int32(ba >> 8), int32(ba & 0xFF)}
	}
}

func (d *RDP) palette(i uint32) [4]int32 {
	o := (0x800 + (i&0xFF)*8) & 0xFFF
	v := uint16(d.tmem[o])<<8 | uint16(d.tmem[o+1])
	if d.other>>46&1 != 0 { // IA16
		c := int32(v >> 8)
		return [4]int32{c, c, c, int32(v & 0xFF)}
	}
	return rgba16(v)
}

func rgba16(v uint16) [4]int32 {
	r, g, b := int32(v>>11&31), int32(v>>6&31), int32(v>>1&31)
	return [4]int32{r<<3 | r>>2, g<<3 | g>>2, b<<3 | b>>2, int32(v&1) * 255}
}

// wrapCoord wraps, mirrors or clamps a texel coordinate (lo, hi in 10.2).
func wrapCoord(v int32, mask uint32, mirror, clamp bool, lo, hi int32) int32 {
	if clamp || mask == 0 {
		max := (hi - lo) >> 2
		if clamp {
			if v < 0 {
				v = 0
			} else if v > max {
				v = max
			}
		}
	}
	if mask != 0 {
		m := int32(1)<<mask - 1
		if mirror && v&(m+1) != 0 {
			v = m - v&m
		} else {
			v &= m
		}
	}
	if v < 0 {
		v = 0
	}
	return v
}

// sample takes the texture at s, t (10.5 texel coordinates, before the
// tile's shift and origin) from tile tn: one texel, or four blended.
func (d *RDP) sample(tn uint32, s, t int32) [4]int32 {
	tl := &d.tiles[tn&7]
	s = shiftCoord(s, tl.shiftS) - tl.sl<<3
	t = shiftCoord(t, tl.shiftT) - tl.tl<<3
	if d.other>>45&1 == 0 || d.cycleType() >= 2 { // point sampling
		return d.texel(tn, s>>5, t>>5)
	}
	s -= 16
	t -= 16
	s0, t0 := s>>5, t>>5
	fs, ft := s&31, t&31
	// The RDP filters from three texels, not four: the triangle of the
	// 2x2 square that the sample point falls in.
	b, c := d.texel(tn, s0+1, t0), d.texel(tn, s0, t0+1)
	var out [4]int32
	if fs+ft < 32 {
		a := d.texel(tn, s0, t0)
		for i := 0; i < 4; i++ {
			out[i] = a[i] + (fs*(b[i]-a[i])+ft*(c[i]-a[i])+16)>>5
		}
	} else {
		e := d.texel(tn, s0+1, t0+1)
		for i := 0; i < 4; i++ {
			out[i] = e[i] + ((32-fs)*(c[i]-e[i])+(32-ft)*(b[i]-e[i])+16)>>5
		}
	}
	return out
}

func shiftCoord(v int32, sh uint32) int32 {
	switch {
	case sh == 0:
		return v
	case sh <= 10:
		return v >> sh
	}
	return v << (16 - sh)
}

// --- the pixel pipeline ---

type pixel struct {
	shade   [4]int32
	tex0    [4]int32
	tex1    [4]int32
	z       uint32
	lodFrac int32 // with texture LOD on, the LOD fraction + 1 (1..256); 0: off (the input reads 255)
}

func clamp8(v int32) int32 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// Combiner inputs, as indices into the table combineCycle fills: the
// numbers the hardware's mux fields name are turned into these once, when
// a combine mode is set.
const (
	ciComb = iota
	ciTex0
	ciTex1
	ciPrim
	ciShade
	ciEnv
	ciOne
	ciZero
	ciKeyCenter
	ciKeyScale
	ciCombA // a colour of one input's alpha, five of them
	ciTex0A
	ciTex1A
	ciPrimA
	ciShadeA
	ciEnvA
	ciPrimLOD
	ciLODFrac
	ciCount
)

type combMux struct{ a, b, c, d, aa, ba, ca, da uint8 }

func muxRGB(n uint64, which int) uint8 {
	if n < 6 {
		return uint8(n)
	}
	switch which {
	case 0: // A
		if n == 6 {
			return ciOne
		}
	case 1: // B
		if n == 6 {
			return ciKeyCenter
		}
	case 2: // C
		switch {
		case n == 6:
			return ciKeyScale
		case n >= 7 && n <= 12:
			return uint8(ciCombA + (n - 7))
		case n == 13:
			return ciLODFrac
		case n == 14:
			return ciPrimLOD
		}
	case 3: // D
		if n == 6 {
			return ciOne
		}
	}
	return ciZero
}

func muxA(n uint64, isC bool) uint8 {
	switch {
	case n == 0 && isC:
		return ciLODFrac
	case n == 0:
		return ciComb
	case n < 6:
		return uint8(n)
	case n == 6 && isC:
		return ciPrimLOD
	case n == 6:
		return ciOne
	}
	return ciZero
}

// muxes decodes the combine mode for both cycles.
func (d *RDP) muxes() [2]combMux {
	w := d.combine
	if d.muxFor == w && d.muxOK {
		return d.mux
	}
	dec := func(aR, cR, aA, cA, bR, dR, bA, dA uint64) combMux {
		return combMux{muxRGB(aR, 0), muxRGB(bR, 1), muxRGB(cR, 2), muxRGB(dR, 3),
			muxA(aA, false), muxA(bA, false), muxA(cA, true), muxA(dA, false)}
	}
	d.mux = [2]combMux{
		dec(w>>52&15, w>>47&31, w>>44&7, w>>41&7, w>>28&15, w>>15&7, w>>12&7, w>>9&7),
		dec(w>>37&15, w>>32&31, w>>21&7, w>>18&7, w>>24&15, w>>6&7, w>>3&7, w&7),
	}
	d.muxFor, d.muxOK = w, true
	return d.mux
}

// lodTiles picks the two tiles a pixel samples with texture LOD on, and
// the fraction between them, from the texel step lod (10.5) and the
// primitive's base tile tn and maximum level.
func (d *RDP) lodTiles(tn, maxLevel uint32, lod int32) (t0, t1 uint32, frac int32) {
	detail := d.other>>50&1 != 0
	sharpen := d.other>>49&1 != 0
	if lod > 0x7FFF {
		lod = 0x7FFF
	}
	magnify := lod < 32
	var level uint32
	distant := false
	if magnify {
		if detail || sharpen {
			frac = lod << 3 & 0xFF
		}
	} else {
		for l := lod >> 6; l > 0; l >>= 1 {
			level++
		}
		if level >= maxLevel {
			level, distant, frac = maxLevel, true, 0xFF
		} else {
			frac = (lod << 3 >> level) & 0xFF
		}
	}
	if detail {
		if magnify {
			return tn & 7, (tn + 1) & 7, frac
		}
		t0 = (tn + level + 1) & 7
	} else {
		t0 = (tn + level) & 7
	}
	t1 = (t0 + 1) & 7
	if distant || magnify && !detail {
		t1 = t0
	}
	return t0, t1, frac
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// combInput is one combiner input.
func (d *RDP) combInput(n uint8, p *pixel, comb *[4]int32) [4]int32 {
	switch n {
	case ciComb:
		return *comb
	case ciTex0:
		return p.tex0
	case ciTex1:
		return p.tex1
	case ciPrim:
		return d.primColor
	case ciShade:
		return p.shade
	case ciEnv:
		return d.envColor
	case ciOne:
		return [4]int32{255, 255, 255, 255}
	case ciKeyCenter:
		return [4]int32{d.keyCenter[0], d.keyCenter[1], d.keyCenter[2], 0}
	case ciKeyScale:
		return [4]int32{d.keyScale[0], d.keyScale[1], d.keyScale[2], 0}
	case ciLODFrac:
		f := p.lodFrac - 1
		if p.lodFrac == 0 {
			f = 255
		}
		return [4]int32{f, f, f, f}
	case ciPrimLOD:
		l := d.primLOD
		return [4]int32{l, l, l, l}
	case ciZero:
		return [4]int32{}
	}
	x := d.combInput(n-ciCombA, p, comb)[3] // an input's alpha
	return [4]int32{x, x, x, x}
}

// combineCycle runs one cycle of the colour combiner: (A - B) * C + D.
func (d *RDP) combineCycle(p *pixel, comb [4]int32, cycle int) [4]int32 {
	mx := &d.mux[cycle]
	if d.muxFor != d.combine || !d.muxOK {
		d.muxes()
	}
	a, b := d.combInput(mx.a, p, &comb), d.combInput(mx.b, p, &comb)
	c, e := d.combInput(mx.c, p, &comb), d.combInput(mx.d, p, &comb)
	var out [4]int32
	for i := 0; i < 3; i++ {
		out[i] = clamp8((a[i]-b[i])*(c[i]+c[i]>>7)>>8 + e[i])
	}
	ca := d.combInput(mx.ca, p, &comb)[3]
	out[3] = clamp8((d.combInput(mx.aa, p, &comb)[3]-d.combInput(mx.ba, p, &comb)[3])*(ca+ca>>7)>>8 + d.combInput(mx.da, p, &comb)[3])
	return out
}

func (d *RDP) readColor(x, y uint32) [4]int32 {
	if d.colorSize == 3 {
		a := d.colorAddr + (y*d.colorWidth+x)*4
		return [4]int32{int32(d.rd8(a)), int32(d.rd8(a + 1)), int32(d.rd8(a + 2)), int32(d.rd8(a + 3))}
	}
	if d.colorSize == 1 { // 8-bit: one intensity byte a pixel
		b := int32(d.rd8(d.colorAddr + y*d.colorWidth + x))
		return [4]int32{b, b, b, 255}
	}
	v := d.rd16(d.colorAddr + (y*d.colorWidth+x)*2)
	c := rgba16(v)
	return c
}

func (d *RDP) writeColor(x, y uint32, c [4]int32) {
	if d.colorSize == 3 {
		d.wr32(d.colorAddr+(y*d.colorWidth+x)*4, uint32(c[0])<<24|uint32(c[1])<<16|uint32(c[2])<<8|uint32(c[3]))
		return
	}
	if d.colorSize == 1 {
		d.wr8(d.colorAddr+y*d.colorWidth+x, byte(c[0]))
		return
	}
	v := uint16(c[0]>>3)<<11 | uint16(c[1]>>3)<<6 | uint16(c[2]>>3)<<1
	if c[3] >= 128 || d.other>>8&3 != 0 {
		v |= 1
	}
	d.wr16(d.colorAddr+(y*d.colorWidth+x)*2, v)
}

// shadePixel runs the combiner, the tests and the blender for one pixel
// and writes it.
func (d *RDP) shadePixel(x, y uint32, p *pixel) {
	o := d.other
	two := d.cycleType() == 1
	if o>>4&1 != 0 && d.zAddr != 0 { // Z compare
		old := zDecompress(d.rd16(d.zAddr + (y*d.colorWidth+x)*2))
		if o>>10&3 == 3 { // decal: only on (nearly) the same surface
			if p.z > old+0x100 || p.z+0x100 < old {
				return
			}
		} else if p.z > old {
			return
		}
	}
	// one-cycle mode uses the second cycle's combiner settings
	var c [4]int32
	if two {
		// In the second cycle the texel inputs move along one: TEXEL0
		// reads the first cycle's texel 1, and TEXEL1 the next pixel's
		// texel 0 (taken here as this pixel's).
		q := *p
		q.tex0, q.tex1 = p.tex1, p.tex0
		c = d.combineCycle(&q, d.combineCycle(p, [4]int32{}, 0), 1)
	} else {
		c = d.combineCycle(p, [4]int32{}, 1)
	}
	if o&1 != 0 { // alpha compare
		th := d.blendColor[3]
		if o>>1&1 != 0 {
			th = 128
		}
		if c[3] < th || c[3] == 0 {
			return
		}
	}
	if o>>12&1 != 0 && o>>14&1 == 0 && c[3] < 32 {
		// coverage times alpha (cvg_times_alpha), without forced
		// blending: an alpha this low leaves the pixel no coverage at
		// all, and an uncovered pixel is not written (Mario Kart 64's
		// karts, Paper Mario's characters). alpha_cvg_select alone only
		// makes the blender take coverage as its alpha: GoldenEye draws
		// its levels that way with the fog amount in the shade alpha.
		return
	}
	if o>>5&1 != 0 && d.zAddr != 0 {
		d.wr16(d.zAddr+(y*d.colorWidth+x)*2, zCompress(p.z))
	}
	out := d.blend(x, y, c, p, 0)
	if two {
		out = d.blend(x, y, out, p, 1)
	}
	d.writeColor(x, y, out)
}

func (d *RDP) blend(x, y uint32, in [4]int32, p *pixel, cycle int) [4]int32 {
	o := d.other
	sh := uint(30 - 2*cycle)
	pm, am, mm, bm := o>>sh&3, o>>(sh-4)&3, o>>(sh-8)&3, o>>(sh-12)&3
	forceBlend := o>>14&1 != 0
	var mem [4]int32
	if pm == 1 || mm == 1 || bm == 1 {
		mem = d.readColor(x, y)
	}
	col := func(n uint64) [4]int32 {
		switch n {
		case 0:
			return in
		case 1:
			return mem
		case 2:
			return d.blendColor
		}
		return d.fogColor
	}
	var a int32
	switch am {
	case 0:
		a = in[3]
	case 1:
		a = d.fogColor[3]
	case 2:
		a = p.shade[3]
	}
	var b int32
	switch bm {
	case 0:
		b = 255 - a
	case 1:
		b = 255 // memory coverage: full
	case 2:
		b = 255
	}
	// Without force blend, the last cycle passes the pixel through (no
	// coverage is modelled); the first of two cycles always blends.
	if !forceBlend && (cycle == 1 || d.cycleType() != 1) {
		return col(pm)
	}
	P, M := col(pm), col(mm)
	sum := a + b
	if sum == 0 {
		return P
	}
	var out [4]int32
	if sum == 255 { // the usual a and 1-a: /255 as a multiply
		for i := 0; i < 3; i++ {
			out[i] = clamp8(((P[i]*a+M[i]*b)*257 + 0x8000) >> 16)
		}
	} else {
		for i := 0; i < 3; i++ {
			out[i] = clamp8((P[i]*a + M[i]*b) / sum)
		}
	}
	out[3] = in[3]
	return out
}

// --- rectangles ---

func (d *RDP) scissor(x0, y0, x1, y1 int32) (int32, int32, int32, int32) {
	if x0 < d.sxh {
		x0 = d.sxh
	}
	if y0 < d.syh {
		y0 = d.syh
	}
	if x1 > d.sxl {
		x1 = d.sxl
	}
	if y1 > d.syl {
		y1 = d.syl
	}
	return x0, y0, x1, y1
}

func (d *RDP) fillRect(w uint64) {
	xl, yl := int32(w>>44&0xFFF), int32(w>>32&0xFFF)
	xh, yh := int32(w>>12&0xFFF), int32(w&0xFFF)
	ct := d.cycleType()
	if ct >= 2 { // copy and fill include the right and bottom edges
		xl += 4
		yl += 4
	}
	xh, yh, xl, yl = d.scissor(xh, yh, xl, yl)
	var p pixel // one for the whole rectangle: a pixel a time on the heap was slow
	for y := yh >> 2; y < yl>>2; y++ {
		for x := xh >> 2; x < xl>>2; x++ {
			if x < 0 || y < 0 || uint32(x) >= d.colorWidth {
				continue
			}
			if ct == 3 {
				d.fillPixel(uint32(x), uint32(y))
				continue
			}
			// rectangles have no shade colour: it reads black, opaque
			p = pixel{shade: rectShade, z: d.primZ << 3 & 0x3FFFF}
			d.shadePixel(uint32(x), uint32(y), &p)
			if PixHook != nil {
				q := p
				PixHook(d, &q, uint32(x), uint32(y))
			}
		}
	}
}

// rectShade is the shade input of rectangles. Their colour is black
// (Duke Nukem 64 mixes prim and shade by the texel for its menus and HUD)
// but their alpha full (Bio F.R.E.A.K.S. copies its last frame under the
// pause menu with the shade's alpha as coverage).
var rectShade = [4]int32{0, 0, 0, 255}

func (d *RDP) texRect(w0, w1 uint64, flip bool) {
	xl, yl := int32(w0>>44&0xFFF), int32(w0>>32&0xFFF)
	tn := uint32(w0 >> 24 & 7)
	xh, yh := int32(w0>>12&0xFFF), int32(w0&0xFFF)
	s, t := int32(int16(w1>>48)), int32(int16(w1>>32))
	dsdx, dtdy := int32(int16(w1>>16)), int32(int16(w1))
	ct := d.cycleType()
	if ct >= 2 {
		xl += 4
		yl += 4
		if ct == 2 {
			dsdx >>= 2
		}
	}
	x0, y0, x1, y1 := d.scissor(xh, yh, xl, yl)
	var p pixel
	for y := y0 >> 2; y < y1>>2; y++ {
		for x := x0 >> 2; x < x1>>2; x++ {
			if x < 0 || y < 0 || uint32(x) >= d.colorWidth {
				continue
			}
			dx, dy := x-xh>>2, y-yh>>2
			// s, t are 10.5; the steps 5.10
			ss := s + (dsdx*dx)>>5
			tt := t + (dtdy*dy)>>5
			if flip {
				ss = s + (dsdx*dy)>>5
				tt = t + (dtdy*dx)>>5
			}
			tex := d.sample(tn, ss, tt)
			if ct == 2 { // copy: the texel as it is
				if d.other&1 != 0 && tex[3] == 0 {
					continue
				}
				d.writeColor(uint32(x), uint32(y), tex)
				continue
			}
			// rectangles have no shade colour: it reads black, opaque
			p = pixel{shade: rectShade, tex0: tex, tex1: d.sample(tn+1, ss, tt), z: d.primZ << 3 & 0x3FFFF}
			d.shadePixel(uint32(x), uint32(y), &p)
			if PixHook != nil {
				q := p
				PixHook(d, &q, uint32(x), uint32(y))
			}
		}
	}
}

func (d *RDP) fillPixel(x, y uint32) {
	if d.colorSize == 3 {
		d.wr32(d.colorAddr+(y*d.colorWidth+x)*4, d.fillRaw)
		return
	}
	if d.colorSize == 1 { // 8-bit: the fill word's bytes in turn
		d.wr8(d.colorAddr+y*d.colorWidth+x, byte(d.fillRaw>>(24-(x&3)*8)))
		return
	}
	v := uint16(d.fillRaw >> 16)
	if x&1 != 0 {
		v = uint16(d.fillRaw)
	}
	d.wr16(d.colorAddr+(y*d.colorWidth+x)*2, v)
}

// --- triangles ---

func s32(v uint64) int32 { return int32(uint32(v)) }

// attr reads a set of four attribute coefficients (shade or texture): the
// value, its x step, its edge step and its y step, as s15.16.
func attrs(c []uint64) (v, dx, de, dy [4]int32) {
	get := func(hi, lo uint64, i uint) int32 {
		return int32(uint32(hi>>(48-16*i))<<16 | uint32(lo>>(48-16*i))&0xFFFF)
	}
	for i := uint(0); i < 4; i++ {
		v[i] = get(c[0], c[2], i)
		dx[i] = get(c[1], c[3], i)
		de[i] = get(c[4], c[6], i)
		dy[i] = get(c[5], c[7], i)
	}
	return
}

// TriHook, when set, sees every triangle command before it is drawn (for
// debugging tools).
var TriHook func(d *RDP, c []uint64)

func (d *RDP) triangle(c []uint64) {
	var p pixel // reused for every pixel (its address is passed on, so it lives on the heap)
	if TriHook != nil {
		TriHook(d, c)
	}
	w := c[0]
	kind := w >> 56 & 7
	lft := w>>55&1 != 0
	tn := uint32(w >> 48 & 7)
	yl := int32(int64(w<<18) >> 50) // s11.2
	ym := int32(int64(w<<34) >> 50)
	yh := int32(int64(w<<50) >> 50)
	xl, dxl := s32(c[1]>>32), s32(c[1])
	xh, dxh := s32(c[2]>>32), s32(c[2])
	xm, dxm := s32(c[3]>>32), s32(c[3])
	n := 4
	var sh, sdx, sde [4]int32
	var th, tdx, tde, tdy [4]int32
	if kind&4 != 0 {
		sh, sdx, sde, _ = attrs(c[n : n+8])
		n += 8
	}
	if kind&2 != 0 {
		th, tdx, tde, tdy = attrs(c[n : n+8])
		n += 8
	}
	var z, zdx, zde int32
	if kind&1 != 0 {
		z, zdx = s32(c[n]>>32), s32(c[n])
		zde = s32(c[n+1] >> 32)
	}
	persp := d.other>>51&1 != 0
	lodOn := d.other>>48&1 != 0 && kind&2 != 0
	maxLevel := uint32(w >> 51 & 7)
	// edges are given at the first whole scanline at or above yh
	y0 := yh >> 2
	ytop := yh &^ 3
	top, bottom := yh>>2, (yl+3)>>2
	if top < d.syh>>2 {
		top = d.syh >> 2
	}
	if bottom > d.syl>>2 {
		bottom = d.syl >> 2
	}
	for y := top; y < bottom; y++ {
		if y < 0 {
			continue
		}
		dyH := y - y0
		// Edges are walked in quarter lines: XH and XM start at the whole
		// line at or above YH, XL at YM itself. Each row is sampled at
		// its middle, so neighbouring triangles meet without gaps.
		ys := y*4 + 2
		if ys < yh || ys >= yl {
			continue
		}
		eH := int32(int64(xh) + int64(dxh)*int64(ys-ytop)/4)
		var eM int32
		if ys < ym {
			eM = int32(int64(xm) + int64(dxm)*int64(ys-ytop)/4)
		} else {
			eM = int32(int64(xl) + int64(dxl)*int64(ys-ym)/4)
		}
		xH := xh + dxh*dyH // the major edge at the line's top, for attributes
		left, right := eH, eM
		if !lft {
			left, right = eM, eH
		}
		x0, x1 := (left+0x7FFF)>>16, (right+0x7FFF)>>16
		if x0 < d.sxh>>2 {
			x0 = d.sxh >> 2
		}
		if x1 > d.sxl>>2 {
			x1 = d.sxl >> 2
		}
		var sl, tl [4]int32
		for i := 0; i < 4; i++ {
			sl[i] = sh[i] + sde[i]*dyH
			tl[i] = th[i] + tde[i]*dyH
		}
		zl := z + zde*dyH
		for x := x0; x < x1; x++ {
			if x < 0 || uint32(x) >= d.colorWidth {
				continue
			}
			if d.cycleType() == 3 { // fill mode: the fill colour
				d.fillPixel(uint32(x), uint32(y))
				continue
			}
			dx := (x<<16 - xH) >> 8 // 8.8 pixels from the major edge
			p = pixel{}
			if kind&4 != 0 {
				for i := 0; i < 4; i++ {
					p.shade[i] = clamp8((sl[i] + int32(int64(sdx[i])*int64(dx)>>8)) >> 16)
				}
			} else {
				p.shade = d.primColor
			}
			if kind&2 != 0 {
				S := int64(tl[0]) + int64(tdx[0])*int64(dx)>>8
				T := int64(tl[1]) + int64(tdx[1])*int64(dx)>>8
				W := int64(tl[2]) + int64(tdx[2])*int64(dx)>>8
				proj := func(S, T, W int64) (int32, int32) {
					if persp && W != 0 {
						return int32(S * 0x8000 / W), int32(T * 0x8000 / W)
					}
					return int32(S >> 16), int32(T >> 16)
				}
				ss, tt := proj(S, T, W)
				t0, t1 := tn, tn+1
				if lodOn {
					// the level of detail: the larger texel step to the
					// next pixel across or down
					sx, tx := proj(S+int64(tdx[0]), T+int64(tdx[1]), W+int64(tdx[2]))
					sy, ty := proj(S+int64(tdy[0]), T+int64(tdy[1]), W+int64(tdy[2]))
					lod := max(abs32(sx-ss), abs32(tx-tt), abs32(sy-ss), abs32(ty-tt))
					var frac int32
					t0, t1, frac = d.lodTiles(tn, maxLevel, lod)
					p.lodFrac = frac + 1
				}
				p.tex0 = d.sample(t0, ss, tt)
				if d.cycleType() == 1 {
					p.tex1 = d.sample(t1, ss, tt)
				}
			}
			if kind&1 != 0 {
				zz := int64(zl) + int64(zdx)*int64(dx)>>8
				if zz < 0 {
					zz = 0
				}
				p.z = uint32(zz >> 13) // 15.3: 18 bits
				if p.z > 0x3FFFF {
					p.z = 0x3FFFF
				}
				if d.other>>2&1 != 0 {
					p.z = d.primZ << 3 & 0x3FFFF
				}
			}
			d.shadePixel(uint32(x), uint32(y), &p)
			if PixHook != nil {
				q := p
				PixHook(d, &q, uint32(x), uint32(y))
			}
		}
	}
}

// PixHook, when set, sees every triangle pixel after it is shaded.
var PixHook func(d *RDP, p *pixel, x, y uint32)

// The Z buffer holds depth in a 14-bit floating form (3-bit exponent,
// 11-bit mantissa) shifted left by two; the low two bits hold the depth
// slope, which this renderer leaves at zero.
var zShift = [8]uint32{6, 5, 4, 3, 2, 1, 0, 0}
var zAdd = [8]uint32{0, 0x20000, 0x30000, 0x38000, 0x3C000, 0x3E000, 0x3F000, 0x3F800}

func zCompress(z uint32) uint16 {
	z &= 0x3FFFF
	e := uint32(0)
	for e < 7 && z>>(17-e)&1 != 0 {
		e++
	}
	m := (z - zAdd[e]) >> zShift[e] & 0x7FF
	return uint16((e<<11 | m) << 2)
}

func zDecompress(v uint16) uint32 {
	e, m := uint32(v>>13), uint32(v>>2&0x7FF)
	return m<<zShift[e] + zAdd[e]
}
