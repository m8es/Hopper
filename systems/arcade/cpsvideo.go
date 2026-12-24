package arcade

import "encoding/binary"

// The picture of the CPS-1 and CPS-2: tiles of 8, 16 and 32 pixels on three
// layers of 64 by 64, and sprites made of blocks of 16 by 16 tiles, with
// the pens 0 to 14 of a palette of 16 (pen 15 is clear).

// cpsBChip is a version of the CPS-B: the addresses of its registers, -1
// for one it doesn't have.
type cpsBChip struct {
	id             int // where it tells its version
	idIs           uint16
	f1, f2, lo, hi int // the multiplier's factors and product
	layers         int // the layers' order, and which are on
	masks          [4]int
	palette        int
	enable         [5]uint16 // the bits that turn on the three layers and two star fields
}

// cpsMapper is a game's PAL: which part of the tile ROMs a tile's number
// means, by the kind of tile. Numbers are in units of 64 bytes.
type cpsMapper struct {
	size   [4]uint32 // the banks'
	ranges []cpsRange
}

type cpsRange struct {
	kinds      uint8 // a bit each: sprites, then layers 1 to 3
	start, end uint32
	bank       int
}

// tile finds a tile's first byte, in units of 64, or -1.
func (m *cpsMapper) tile(kind int, code uint32) int {
	code <<= [4]uint{1, 0, 1, 3}[kind]
	for _, r := range m.ranges {
		if r.kinds>>kind&1 == 0 || code < r.start || code > r.end {
			continue
		}
		base := uint32(0)
		for _, s := range m.size[:r.bank] {
			base += s
		}
		return int(base + code&(m.size[r.bank]-1))
	}
	return -1
}

// cpsPixels turns the tile ROMs into eight pixels a word. The CPS-2's are
// shuffled in each 2 MB.
func cpsPixels(b []byte, shuffled bool) []uint32 {
	if shuffled {
		const bank = 0x200000
		b = b[:len(b)/bank*bank]
		for i := 0; i < len(b); i += bank {
			unshuffle(b[i : i+bank])
		}
	}
	var spread [256]uint32 // a byte's bits, the highest first, to every fourth
	for i := range spread {
		for j := range 8 {
			spread[i] |= uint32(i>>(7-j)&1) << (4 * j)
		}
	}
	p := make([]uint32, len(b)/4)
	for i := range p {
		q := b[4*i:]
		p[i] = spread[q[0]] | spread[q[1]]<<1 | spread[q[2]]<<2 | spread[q[3]]<<3
	}
	return p
}

// unshuffle puts groups of eight bytes back in order: at every level the
// second and third quarters are swapped.
func unshuffle(b []byte) {
	if len(b) == 16 {
		return
	}
	h, q := len(b)/2, len(b)/4
	unshuffle(b[:h])
	unshuffle(b[h:])
	for i := 0; i < q; i += 8 {
		x, y := binary.LittleEndian.Uint64(b[q+i:]), binary.LittleEndian.Uint64(b[h+i:])
		binary.LittleEndian.PutUint64(b[q+i:], y)
		binary.LittleEndian.PutUint64(b[h+i:], x)
	}
}

// cpsColor is a colour of the palette as RGBA: four bits each of
// brightness, red, green and blue.
func cpsColor(v uint16) uint32 {
	bright := 0x0F + uint32(v>>12)*2
	c := func(n uint16) uint32 { return uint32(n&15) * 0x11 * bright / 0x2D }
	return c(v>>8) | c(v>>4)<<8 | c(v)<<16 | 0xFF000000
}

// layerRAM is the video RAM a register of the CPS-A points to, n words
// that start at a multiple of n.
func (g *cps) layerRAM(reg, n int) []uint16 {
	at := int(g.a[reg]) << 7 & 0x1FFFF &^ (n - 1)
	if at+n > len(g.video) {
		at = 0
	}
	return g.video[at : at+n]
}

// copyPalette copies the pages of the palette that the CPS-B asks for. A
// page left out isn't left out of the RAM, unless it comes first.
func (g *cps) copyPalette() {
	at := int(g.a[5]) << 7 & 0x1FFFF &^ 0x1FF
	pages := g.b[g.k.b.palette/2]
	first := true
	for p := range 6 {
		if pages>>p&1 == 0 {
			if !first {
				at += 0x200
			}
			continue
		}
		first = false
		for i := range 0x200 {
			v := uint16(0)
			if at+i < len(g.video) {
				v = g.video[at+i]
			}
			g.palette[p*0x200+i] = v
			g.pens[p*0x200+i] = cpsColor(v)
		}
		at += 0x200
	}
}

// cpsRow is a line being drawn: pens, and for each pixel what the sprites
// need: whether they pass behind it (CPS-1), or the priority they must beat
// (CPS-2).
type cpsRow struct {
	pen  [cpsW]uint16
	over [cpsW]uint8
}

// cpsBlack is the pen of the CPS-2's background, which isn't in the palette.
const cpsBlack = 0xFFFF

// draw draws the lines before to that aren't yet, as the registers stand.
func (g *cps) draw(to int) {
	from := g.drawn
	if to = min(to, cpsVBlank); from >= to {
		return
	}
	g.drawn = to
	b := g.k.b
	ctl := g.b[b.layers/2]
	order := [4]int{int(ctl >> 6 & 3), int(ctl >> 8 & 3), int(ctl >> 10 & 3), int(ctl >> 12 & 3)}
	on := [4]bool{true,
		ctl&b.enable[0] != 0,
		ctl&b.enable[1] != 0 && g.a[0x11]&4 != 0,
		ctl&b.enable[2] != 0 && g.a[0x11]&8 != 0}
	var masks [4]uint16 // the pens of each group of tiles that hide sprites
	for i, r := range b.masks {
		if r >= 0 && !g.two {
			masks[i] = g.b[r/2]
		}
	}
	g.placeSprites(from, to)
	flip := g.a[0x11]&0x8000 != 0
	for y := from; y < to; y++ {
		var row cpsRow
		back := uint16(0xBFF)
		if g.two {
			back = cpsBlack
		}
		for x := range row.pen {
			row.pen[x] = back
		}
		if !g.two {
			g.drawStars(&row, y, ctl)
		}
		for i, l := range order {
			switch {
			case l == 0 && !g.two:
				g.mixSprites(&row, y)
			case l != 0 && on[l]:
				if g.two {
					g.drawLayer(l, y, &row, nil, uint8(g.objReg[2]>>(4*l)&15))
				} else if i < 3 && order[i+1] == 0 {
					g.drawLayer(l, y, &row, &masks, 0)
				} else {
					g.drawLayer(l, y, &row, nil, 0)
				}
			}
		}
		if g.two {
			g.mixSprites(&row, y)
		}
		out := g.pix[(y-cpsTop)*cpsW:][:cpsW]
		if flip {
			out = g.pix[(cpsVBlank-1-y)*cpsW:][:cpsW]
		}
		for x, p := range row.pen {
			c := uint32(0xFF000000)
			if p != cpsBlack {
				c = g.pens[p]
			}
			if flip {
				out[cpsW-1-x] = c
			} else {
				out[x] = c
			}
		}
	}
}

// drawLayer draws a line of layer l. With masks, it notes the pixels that
// sprites pass behind; else it leaves pri.
func (g *cps) drawLayer(l, y int, row *cpsRow, masks *[4]uint16, pri uint8) {
	ram := g.layerRAM(l, 0x2000)
	sx, sy := int(g.a[4+2*l]), int(g.a[5+2*l])
	if l == 2 && g.a[0x11]&1 != 0 { // each line on its own
		sx += int(g.layerRAM(4, 0x400)[(y+int(g.a[0x10]))&0x3FF])
	}
	shift := uint(2 + l) // tiles of 8, 16 or 32 pixels
	size := 1 << shift
	ty := y + sy
	r := ty >> shift & 63
	line := ty & (size - 1)
	x := cpsLeft + sx
	base := uint16(l*0x20) << 4
	for at := -(x & (size - 1)); at < cpsW; at += size {
		c := (x + at) >> shift & 63
		var i int
		switch l {
		case 1:
			i = r&0x1F + c<<5 + r&0x20<<6
		case 2:
			i = r&0x0F + c<<4 + r&0x30<<6
		default:
			i = r&0x07 + c<<3 + r&0x38<<6
		}
		code, attr := uint32(ram[2*i]), ram[2*i+1]
		if l == 3 {
			code &= 0x3FFF
		}
		tile := g.k.mapper.tile(l, code)
		if tile < 0 {
			continue
		}
		ln := line
		if attr&0x40 != 0 {
			ln = size - 1 - ln
		}
		words := size / 8 // in the row, but a tile of 8 has half of 16
		p := tile * 16
		if l == 1 {
			p += ln*2 + c&1
		} else {
			p += ln * words
		}
		if p+words > len(g.gfx) {
			continue
		}
		color := base | attr&0x1F<<4
		var mask uint16
		if masks != nil {
			mask = masks[attr>>7&3]
		}
		for w := range words {
			px := g.gfx[p+w]
			if px == 0xFFFFFFFF {
				continue
			}
			for j := range 8 {
				pen := uint16(px >> (4 * j) & 15)
				if pen == 15 {
					continue
				}
				to := at + 8*w + j
				if attr&0x20 != 0 {
					to = at + size - 1 - 8*w - j
				}
				if uint(to) >= cpsW {
					continue
				}
				row.pen[to] = color | pen
				if masks != nil {
					row.over[to] = uint8(mask >> pen & 1)
				} else {
					row.over[to] = pri
				}
			}
		}
	}
}

// placeSprites draws the sprites for the lines from to to by themselves: of
// two that cross, the CPS-1 shows the one earlier in the list and the CPS-2
// the later.
func (g *cps) placeSprites(from, to int) {
	clear(g.sprites[from*512 : to*512])
	if !g.two {
		for i := 0; i < 0x400; i += 4 {
			o := g.obj[i : i+4]
			if o[3]&0xFF00 == 0xFF00 {
				break
			}
			g.placeSprite(int(o[0]), int(o[1]), uint32(o[2]), o[3], 0, from, to)
		}
		return
	}
	n := 0
	for n < len(g.obj) && g.obj[n+1] < 0x8000 && g.obj[n+3] < 0xFF00 {
		n += 4
	}
	for i := n - 4; i >= 0; i -= 4 {
		o := g.obj[i : i+4]
		x, y := int(o[0]), int(o[1])
		if o[3]&0x80 != 0 {
			x += int(g.objReg[4])
			y += int(g.objReg[5])
		}
		g.placeSprite(x+cpsLeft-int(g.objReg[4]), y+cpsTop-int(g.objReg[5]),
			uint32(o[2])+uint32(o[1]&0x6000)<<3, o[3], uint32(o[0]>>13), from, to)
	}
}

func (g *cps) placeSprite(x, y int, code uint32, attr uint16, pri uint32, from, to int) {
	tile := int(code) // in units of 128 bytes
	if !g.two {
		if tile = g.k.mapper.tile(0, code); tile < 0 {
			return
		}
		tile /= 2
	}
	nx, ny := int(attr>>8&15)+1, int(attr>>12&15)+1
	limit := 0x1FF
	if g.two {
		limit = 0x3FF
	}
	mark := uint32(attr&0x1F)<<4 | pri<<16 | 1<<31
	for j := range ny {
		sy := (y + 16*j) & limit
		if sy >= limit-15 { // off the top by less than a tile
			sy -= limit + 1
		}
		if sy >= to || sy+16 <= from {
			continue
		}
		tj := j
		if attr&0x40 != 0 {
			tj = ny - 1 - j
		}
		for i := range nx {
			sx := (x + 16*i) & limit
			if sx >= limit-15 {
				sx -= limit + 1
			}
			if sx >= cpsLeft+cpsW || sx+16 <= cpsLeft {
				continue
			}
			ti := i
			if attr&0x20 != 0 {
				ti = nx - 1 - i
			}
			p := (tile&^15 + (tile+ti)&15 + 16*tj) * 32
			if p+32 > len(g.gfx) {
				continue
			}
			for ln := max(0, from-sy); ln < min(16, to-sy); ln++ {
				r := ln
				if attr&0x40 != 0 {
					r = 15 - ln
				}
				px := uint64(g.gfx[p+2*r]) | uint64(g.gfx[p+2*r+1])<<32
				if px == 1<<64-1 {
					continue
				}
				out := g.sprites[(sy+ln)*512:][:512]
				for q := range 16 {
					pen := uint32(px >> (4 * q) & 15)
					if pen == 15 {
						continue
					}
					at := sx + q
					if attr&0x20 != 0 {
						at = sx + 15 - q
					}
					if uint(at) < 512 && out[at] == 0 {
						out[at] = mark | pen
					}
				}
			}
		}
	}
}

func (g *cps) mixSprites(row *cpsRow, y int) {
	line := g.sprites[y*512+cpsLeft:][:cpsW]
	for x, s := range line {
		if s == 0 {
			continue
		}
		if g.two && uint8(s>>16&7) <= row.over[x] || !g.two && row.over[x] != 0 {
			continue
		}
		row.pen[x] = uint16(s & 0x1FF)
	}
}

// drawStars draws a line of the two star fields some games' boards have:
// one star at most in each 32 pixels, twinkling.
func (g *cps) drawStars(row *cpsRow, y int, ctl uint16) {
	if len(g.stars) < 0x8000 {
		return
	}
	for f := range 2 {
		if ctl&g.k.b.enable[3+f] == 0 {
			continue
		}
		reg, rom, base := 0x0E, 4, uint16(0xA00)
		if f == 1 {
			reg, rom, base = 0x0C, 0, 0x800
		}
		sx, sy := int(g.a[reg]), int(g.a[reg+1])
		for c := range 16 {
			s := g.stars[8*(c*256+(y+sy)&0xFF)+rom]
			if s&0x1F == 0x0F {
				continue
			}
			n := uint32(16)
			if s&0x80 != 0 {
				n = 15
			}
			x := (c*32-sx+int(s&0x1F))&0x1FF - cpsLeft
			if uint(x) < cpsW {
				row.pen[x] = base + uint16(s&0xE0)>>1 + uint16(g.frames/16%n)
			}
		}
	}
}

func (g *cps) Screen(dst []byte) ([]byte, int, int) {
	const n = cpsW * cpsH * 4
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	if g.k.rotate {
		for y := range cpsH {
			for x := range cpsW {
				binary.LittleEndian.PutUint32(dst[4*((cpsW-1-x)*cpsH+y):], g.pix[y*cpsW+x])
			}
		}
		return dst, cpsH, cpsW
	}
	for i, p := range g.pix {
		binary.LittleEndian.PutUint32(dst[4*i:], p)
	}
	return dst, cpsW, cpsH
}
