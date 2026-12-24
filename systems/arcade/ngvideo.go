package arcade

// The Neo Geo's picture: up to 381 sprites, 96 on a line, each a column 16
// pixels wide and up to 32 tiles tall, shrunk by whole lines and columns;
// a sprite can stick to the one before it, so big figures and backgrounds
// are rows of them. Over them lies the fix layer, 40 x 32 characters of 8 x
// 8.
//
// Video RAM, in words: 0000 each sprite's tiles (64 words a sprite), 7000
// the fix layer by columns, 8000 the sprites' shrinking, 8200 their
// heights and y, 8400 their x, 8600 the hardware's own lists.

func (g *neogeo) writeVideo(r uint32, v uint16) {
	switch r {
	case 0:
		g.setVaddr(v)
	case 1:
		g.vram[g.vaddr] = v
		g.setVaddr(g.vaddr&0x8000 | (g.vaddr+g.vstep)&0x7FFF)
	case 2:
		g.vstep = v
	case 3:
		g.animSpeed, g.animOff = uint8(v>>8), v&8 != 0
		g.timerCtl = v & 0xF0
	case 4:
		g.timer = g.timer&0xFFFF | uint32(v)<<16
	case 5:
		g.timer = g.timer&^0xFFFF | uint32(v)
		if g.timerCtl&0x20 != 0 {
			g.startTimer(g.clk)
		}
	case 6:
		if v&1 != 0 {
			g.irqP = false
		}
		if v&2 != 0 {
			g.irqT = false
		}
		if v&4 != 0 {
			g.irqV = false
		}
		g.irq()
	}
}

func (g *neogeo) setVaddr(a uint16) {
	if a&0x8000 != 0 {
		a &= 0x87FF
	}
	g.vaddr, g.vbuf = a, g.vram[a]
}

// ngLevels are a colour's 32 levels, from five resistors a gun: as they are
// and with the dark bit's 8.2K to ground. ngDim is what the switch for a
// dark picture, 150 ohms to ground, leaves of them, in 256ths.
var ngLevels, ngDim = func() (t [2][32]uint8, dim uint32) {
	ohms := [5]float64{3900, 2200, 1000, 470, 220}
	all := 0.0
	for _, r := range ohms {
		all += 1 / r
	}
	for v := range t[0] {
		on := 0.0
		for b, r := range ohms {
			if v>>b&1 != 0 {
				on += 1 / r
			}
		}
		t[0][v] = uint8(255*on/all + 0.5)
		t[1][v] = uint8(255*on/(all+1/8200.0) + 0.5)
	}
	return t, uint32(256 * all / (all + 1/150.0))
}()

// ngColor is a palette word as RGBA: a dark bit, the lowest bits of red,
// green and blue, then their other four bits each.
func ngColor(v uint16) uint32 {
	t := &ngLevels[v>>15]
	r := t[v>>7&0x1E|v>>14&1]
	gr := t[v>>3&0x1E|v>>13&1]
	b := t[v<<1&0x1E|v>>12&1]
	return uint32(r) | uint32(gr)<<8 | uint32(b)<<16 | 0xFF000000
}

// ngOnLine is whether a sprite of so many tiles at y crosses a line.
func ngOnLine(line, y, tiles int) bool {
	if tiles > 32 {
		tiles = 32
	}
	return (line-y)&0x1FF < tiles*16
}

// findSprites lists the line's sprites.
func (g *neogeo) findSprites(line int) {
	g.listed = 0
	y, tiles := 0, 0
	for n := 0; n < 381; n++ {
		v := g.vram[0x8200+n]
		if v&0x40 == 0 {
			y, tiles = 0x200-int(v>>7), int(v&0x3F)
		}
		if tiles == 0 || !ngOnLine(line, y, tiles) {
			continue
		}
		g.list[g.listed] = uint16(n)
		if g.listed++; g.listed == 96 {
			break
		}
	}
}

// ngColumns is which of a sprite's 16 columns are drawn at each width.
var ngColumns = [16]uint16{
	0x0100, 0x0110, 0x1110, 0x1114, 0x5114, 0x5154, 0x5554, 0x5555,
	0x5755, 0x575D, 0xD75D, 0xD7DD, 0xF7DD, 0xF7DF, 0xFFDF, 0xFFFF,
}

// ngSpread puts each bit of a byte in a nibble of its own.
var ngSpread = func() (t [256]uint32) {
	for i := range t {
		for b := range 8 {
			t[i] |= uint32(i>>b&1) << (4 * b)
		}
	}
	return
}()

func (g *neogeo) drawLine(line int) {
	out := g.pix[(line-ngTop)*ngW:][:ngW]
	pens := &g.pens[g.palBank()]
	for i := range out {
		out[i] = pens[0xFFF]
	}
	g.drawSprites(line, out, pens)
	g.drawFix(line, out, pens)
	if g.latch[0] {
		for i, p := range out {
			out[i] = (p&0xFF00FF*ngDim>>8)&0xFF00FF | (p&0xFF00*ngDim>>8)&0xFF00 | 0xFF000000
		}
	}
}

func (g *neogeo) drawSprites(line int, out []uint32, pens *[0x1000]uint32) {
	x, y, tiles, high, wide := 0, 0, 0, 0, 0
	for _, n := range g.list[:g.listed] {
		vc, zc := g.vram[0x8200|int(n)], g.vram[0x8000|int(n)]
		if vc&0x40 != 0 { // beside the last one
			x = (x + wide + 1) & 0x1FF
		} else {
			x = int(g.vram[0x8400|int(n)] >> 7)
			y, tiles, high = 0x200-int(vc>>7), int(vc&0x3F), int(zc&0xFF)
		}
		wide = int(zc >> 8 & 15)
		if x >= ngW && x <= 0x1F0 || tiles == 0 || !ngOnLine(line, y, tiles) {
			continue
		}

		// the line of the full-size sprite: the second half of its 512
		// lines is counted from the bottom
		at := (line - y) & 0x1FF
		row, under := at&0xFF, at&0x100 != 0
		if under {
			row ^= 0xFF
		}
		if tiles > 32 { // it repeats, every other time upside down
			row %= 2 * (high + 1)
			if row > high {
				row = 2*(high+1) - 1 - row
				under = !under
			}
		}
		s := int(g.shrink[high<<8|row])
		row, tile := s&15, s>>4
		if under {
			row, tile = row^15, tile^31
		}

		m := g.vram[int(n)<<6|tile<<1:]
		code, attr := uint32(m[0])|uint32(m[1]&0xF0)<<12, m[1]
		if !g.animOff {
			if attr&8 != 0 {
				code = code&^7 | uint32(g.anim&7)
			} else if attr&4 != 0 {
				code = code&^3 | uint32(g.anim&3)
			}
		}
		if attr&2 != 0 {
			row ^= 15
		}
		o := int(code<<7&g.spriteMask) + row*4
		if o+0x44 > len(g.sprites) {
			continue
		}
		planes := func(b []byte) uint32 {
			return ngSpread[b[0]] | ngSpread[b[2]]<<1 | ngSpread[b[1]]<<2 | ngSpread[b[3]]<<3
		}
		p := uint64(planes(g.sprites[o+0x40:o+0x44])) | uint64(planes(g.sprites[o:o+4]))<<32
		if p == 0 {
			continue
		}
		pen := pens[attr>>8<<4:][:16]
		at = x
		for c := ngColumns[wide]; c != 0; c >>= 1 {
			var i uint64
			if attr&1 != 0 {
				i, p = p>>60, p<<4
			} else {
				i, p = p&15, p>>4
			}
			if c&1 == 0 {
				continue
			}
			if px := at & 0x1FF; i != 0 && px < ngW {
				out[px] = pen[i]
			}
			at++
		}
	}
}

func (g *neogeo) drawFix(line int, out []uint32, pens *[0x1000]uint32) {
	gfx, banks := g.sfix, 0
	if g.latch[5] {
		gfx = g.fix
		if len(gfx) > 0x20000 {
			banks = g.cart.fixBanks
		}
	}
	row := line >> 3
	bank := 0
	if banks == 1 { // a bank for each line of characters, set some way above it
		b := 0
		for k, y := 0, 0; y <= (row-2)&31; k, y = k+2, y+1 {
			if g.vram[0x7500+k] == 0x200 && g.vram[0x7580+k]&0xFF00 == 0xFF00 {
				b = int(g.vram[0x7580+k] & 3)
				if y == (row-2)&31 {
					break
				}
				y++
			}
		}
		bank = b ^ 3
	}
	for col := range 40 {
		v := g.vram[0x7000+col<<5+row]
		if banks == 2 { // a bank for each character
			b := g.vram[0x7500+(row-1)&31+32*(col/6)] >> ((5 - col%6) * 2) & 3
			bank = int(b) ^ 3
		}
		o := (bank<<17 | int(v&0xFFF)<<5 | line&7) & (len(gfx) - 1)
		pen := pens[v>>12<<4:][:16]
		px := out[col*8:][:8]
		for i, c := range [4]int{0x10, 0x18, 0, 8} {
			b := gfx[o+c]
			if b&15 != 0 {
				px[2*i] = pen[b&15]
			}
			if b>>4 != 0 {
				px[2*i+1] = pen[b>>4]
			}
		}
	}
}
