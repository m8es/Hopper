package arcade

import "encoding/binary"

// The System 16's picture. Behind is a layer of tiles that fills the
// screen, before it another and then the text; sprites go between them by
// their priority. Both layers are windows on four pages of 64 by 32 tiles,
// chosen from the tile RAM.

// s16Levels is what 5 bits of a color make of the monitor's 255, through
// resistors of 3.9K, 2K, 1K, 500 and 250 ohms; a shadow or a highlight adds
// one of 470 to ground or to the supply.
var s16Levels = func() (l [3][32]uint32) {
	r := [5]float64{3900, 2000, 1000, 500, 250}
	sum := 0.0
	for _, v := range r {
		sum += 1 / v
	}
	for v := range 32 {
		on := 0.0
		for i := range r {
			if v>>i&1 != 0 {
				on += 1 / r[i]
			}
		}
		const x = 1.0 / 470
		l[0][v] = uint32(on/sum*255 + 0.5)
		l[1][v] = uint32(on/(sum+x)*255 + 0.5)
		l[2][v] = uint32((on+x)/(sum+x)*255 + 0.5)
	}
	return l
}()

// s16Color is a color of the palette, plain, in shadow or lit.
func s16Color(v uint16, light int) uint32 {
	l := &s16Levels[light]
	r := v&15<<1 | v>>12&1
	g := v>>4&15<<1 | v>>13&1
	b := v>>8&15<<1 | v>>14&1
	return 0xFF<<24 | l[b]<<16 | l[g]<<8 | l[r]
}

// latchVideo takes the 16B's scroll registers, which only count from the
// next picture on.
func (g *sys16) latchVideo() {
	for i := range 4 {
		g.regsV[i] = g.text[0x740+i]
		g.regsV[4+i] = g.text[0x748+i]
		g.regsV[8+i] = g.text[0x74C+i]
	}
}

// s16Scan is a line of the picture being put together.
type s16Scan struct {
	pen  [s16W]uint16
	mark [s16W]uint8 // which sprites it hides: a bit above their priority
}

func (g *sys16) draw() {
	if !g.show {
		for i := range g.pix {
			g.pix[i] = 0xFF << 24
		}
		return
	}
	var pens [3][0x800]uint32
	for i, v := range g.palette {
		pens[0][i] = s16Color(v, 0)
		pens[1][i] = s16Color(v, 1+int(v>>15))
	}
	var spr [s16W * s16H]uint16 // color, pixel, and priority from bit 10; 0 is none
	if g.k.board == s16A {
		g.drawSpritesA(&spr)
	} else {
		g.drawSpritesB(&spr)
	}
	var row s16Scan
	for y := range s16H {
		if g.k.board == s16A {
			g.drawLayerA(&row, y, 1)
			g.drawLayerA(&row, y, 0)
		} else {
			g.drawLayerB(&row, y, 1)
			g.drawLayerB(&row, y, 0)
		}
		g.drawText(&row, y)
		out := g.pix[y*s16W:][:s16W]
		for x, s := range spr[y*s16W:][:s16W] {
			p := int(row.pen[x])
			switch {
			case s == 0 || 1<<(s>>10&3) <= row.mark[x]:
				out[x] = pens[0][p]
			case s&0x3F0 == 0x3F0: // it only darkens or lights what is there
				out[x] = pens[1][p]
			default:
				out[x] = pens[0][0x400|s&0x3FF]
			}
		}
	}
}

// put draws a run of a layer: from column x to end, from the line sy of the
// four pages and the column sx on.
func (g *sys16) put(row *s16Scan, back bool, pages uint16, x, end, sx, sy int) {
	sx, sy = sx&0x3FF, sy&0x1FF
	marks := [2]uint8{2, 4}
	if back {
		marks = [2]uint8{1, 2}
	}
	for x < end {
		page := int(pages>>(4*(sy>>8<<1|sx>>9))) & 15
		if g.k.board == s16A {
			page &= 7
		}
		d := g.tile[page<<11|sy&0xF8<<3|sx>>3&0x3F]
		code, color, high := int(d&0x1FFF), d>>6&0x7F, d>>15
		if g.k.board == s16A {
			code, color, high = int(d>>1&0x1000|d&0xFFF), d>>5&0x7F, d>>12&1
		} else {
			code = int(g.bank[code>>12])<<12 | code&0xFFF
		}
		at := code<<6 | sy&7<<3
		for n := sx & 7; n < 8 && x < end; n++ {
			var p byte
			if at+n < len(g.tiles) {
				p = g.tiles[at+n]
			}
			if p != 0 {
				row.pen[x], row.mark[x] = color<<3|uint16(p), marks[high]
			} else if back {
				row.pen[x], row.mark[x] = color<<3, 0
			}
			x++
			sx = (sx + 1) & 0x3FF
		}
	}
}

// drawLayerA draws a line of a layer of the 16A: 0 is the front one.
func (g *sys16) drawLayerA(row *s16Scan, y, n int) {
	p := g.text[0x74F-n]
	pages := p>>4&0x0707 | p<<4&0x7070
	h, v := int(g.text[0x7FC+n]&0x1FF), int(g.text[0x792+n]&0xFF)
	if g.ppi[2]&2 == 0 {
		h = int(g.text[0x7C0+y>>3<<1+n] & 0x1FF)
	}
	if g.ppi[2]&4 != 0 {
		g.put(row, n == 1, pages, 0, s16W, 0xC8-h, y+v)
		return
	}
	for x := 0; x < s16W; x += 16 {
		v = int(g.text[0x798+x>>4<<1+n] & 0xFF)
		g.put(row, n == 1, pages, x, x+16, x+0xC8-h, y+v)
	}
}

// drawLayerB draws a line of a layer of the 16B. Each eight lines can have
// their own column, or go by the other two sets of registers.
func (g *sys16) drawLayerB(row *s16Scan, y, n int) {
	pages, v, h := g.regsV[n], g.regsV[4+n], g.regsV[8+n]
	mine := g.text[0x7C0+n<<5+y>>3]
	columns := v&0x8000 != 0
	if h&0x8000 != 0 {
		h = mine
	}
	if mine&0x8000 != 0 {
		pages, v, h, columns = g.regsV[n+2], g.regsV[6+n], g.regsV[10+n], false
	}
	if !columns {
		g.put(row, n == 1, pages, 0, s16W, 0xC0-int(h), y+int(v))
		return
	}
	for x := -8; x < s16W; x += 16 {
		v := int(g.text[0x78B+n<<5+(x+8)>>4])
		from := max(x, 0)
		g.put(row, n == 1, pages, from, min(x+16, s16W), from+0xC0-int(h), y+v)
	}
}

// drawText draws a line of the text, which doesn't move.
func (g *sys16) drawText(row *s16Scan, y int) {
	for c := range s16W / 8 {
		d := g.text[y>>3<<6|c+24]
		code, color, high := int(d&0x1FF), d>>9&7, d>>15
		if g.k.board == s16A {
			code, color, high = int(d&0xFF), d>>8&7, d>>11&1
		} else {
			code |= int(g.bank[0]) << 12
		}
		at := code<<6 | y&7<<3
		if at+8 > len(g.tiles) {
			continue
		}
		for n, p := range g.tiles[at : at+8] {
			if p != 0 {
				row.pen[c*8+n], row.mark[c*8+n] = color<<3|uint16(p), 4<<high
			}
		}
	}
}

// drawSpritesA draws the 16A's sprites, each over the ones before it. The
// chip writes the address it got to back to the last word.
func (g *sys16) drawSpritesA(dst *[s16W * s16H]uint16) {
	banks := len(g.sprites) / 0x8000
	for i := 0; i < len(g.spr); i += 8 {
		s := g.spr[i:][:8]
		bottom, top := int(s[0]>>8), int(s[0]&0xFF)
		if bottom > 0xF0 {
			return
		}
		addr := s[3]
		s[7] = addr
		if banks == 0 {
			continue
		}
		data := g.sprites[int(s[4]>>4&7)%banks*0x8000:][:0x8000]
		look := s[4]>>8&0x3F<<4 | s[4]&3<<10
		for y := top + 1; y <= bottom; y++ {
			addr += s[2]
			if y >= s16H {
				continue
			}
			// a carry out of the address turns the sprite around, and games
			// count on it
			s[7] = s16Line(dst[y*s16W:][:s16W], data, addr, addr&0x8000 != 0, int(s[1]&0x1FF)-0xBD, 0, look)
		}
	}
}

// drawSpritesB draws the 16B's sprites.
func (g *sys16) drawSpritesB(dst *[s16W * s16H]uint16) {
	banks := len(g.sprites) / 0x10000
	for i := 0; i < len(g.spr); i += 8 {
		s := g.spr[i:][:8]
		if s[2]&0x8000 != 0 {
			return
		}
		bottom, top := int(s[0]>>8), int(s[0]&0xFF)
		addr := s[3]
		s[7] = addr
		bank := int(s[4] >> 8 & 15)
		if g.k.board == s16B5358 || g.k.board == s16B5358S { // it decodes a line for each chip
			switch bank {
			case 0, 14:
				bank = 0
			case 13:
				bank = 1
			case 11:
				bank = 2
			case 7:
				bank = 3
			default:
				continue
			}
		}
		if s[2]&0x4000 != 0 || top >= bottom || banks == 0 {
			continue
		}
		data := g.sprites[bank%banks*0x10000:][:0x10000]
		pitch := uint16(int16(int8(s[2])))
		s[5] &= 0x3FF
		for y := top; y < bottom; y++ {
			addr += pitch
			if s[5] += s[5] >> 5 & 0x1F << 10; s[5]&0x8000 != 0 { // smaller: a line is left out
				addr += pitch
				s[5] &= 0x7FFF
			}
			if y < s16H {
				s[7] = s16Line(dst[y*s16W:][:s16W], data, addr, s[2]&0x100 != 0, int(s[1]&0x1FF)-0xB8, int(s[5]&0x1F), s[4]&0xFF<<4)
			}
		}
	}
}

// s16Line draws a line of a sprite: words of four pixels, until one ends in
// 15. The picture is shrunk by leaving out zoom of every 64 pixels.
func s16Line(dst, data []uint16, addr uint16, back bool, x, zoom int, look uint16) uint16 {
	step := uint16(1)
	if back {
		step = 0xFFFF
	}
	acc := 4 * zoom
	for from := x; ; addr += step {
		w := data[int(addr)&(len(data)-1)]
		for n := range 4 {
			shift := 12 - 4*n
			if back {
				shift = 4 * n
			}
			p := w >> shift & 15
			if acc = acc&0x3F + zoom; acc < 0x40 {
				if p != 0 && p != 15 && uint(x) < uint(len(dst)) {
					dst[x] = look | p
				}
				x++
			}
			if n == 3 && p == 15 {
				return addr
			}
		}
		if x-from >= 511 {
			return addr
		}
	}
}

func (g *sys16) Screen(dst []byte) ([]byte, int, int) {
	const n = s16W * s16H * 4
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	for i, p := range g.pix {
		binary.LittleEndian.PutUint32(dst[4*i:], p)
	}
	return dst, s16W, s16H
}
