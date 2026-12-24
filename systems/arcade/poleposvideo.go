package arcade

// The picture of Namco's Pole Position board, 256 x 224: the scenery in the
// top half, the road in the bottom, zoomed sprites over them and the text
// over all. It is drawn a line at a time as the monitor is.

const (
	ppW, ppH = 256, 224
	ppTop    = 16 // the first line that shows
)

// Where the video memory's parts are, in words.
const (
	ppSprites = 0x000
	ppRoad    = 0x800
	ppText    = 0xC00
	ppView    = 0x1000
)

// ppROM is what a set's ROMs make. A colour of 255 is see-through.
type ppROM struct {
	wave, engine, speech []byte
	text, view           [][64]byte
	small                [][256]byte
	big                  [][1024]byte
	road                 []byte // control, and two of bits
	zoom                 []byte // the sprite line for each line, by height
	textCol, viewCol     []byte // by colour number and pixel
	spriteCol, roadCol   []byte
	slope                [256]uint16 // the road's place on each line
	pal                  [128][4]byte
}

func newPPROM(rs Regions) *ppROM {
	r := &ppROM{
		wave: rs["namco"], engine: rs["engine"], speech: rs["52xx"],
		road: rs["gfx5"], zoom: rs["gfx6"],
	}
	// two bits a pixel, four apart in a byte
	two := func(b byte, x int) byte { return b>>(7-x&3)&1<<1 | b>>(3-x&3)&1 }
	chars := func(b []byte) [][64]byte {
		l := make([][64]byte, len(b)/16)
		for t := range l {
			for i := range l[t] {
				l[t][i] = two(b[t*16+i&4<<1+i>>3], i)
			}
		}
		return l
	}
	r.text, r.view = chars(rs["gfx1"]), chars(rs["gfx2"])
	b := rs["gfx3"]
	r.small = make([][256]byte, len(b)/128)
	for t := range r.small {
		for i := range r.small[t] {
			at := t*64 + i>>2
			r.small[t][i] = two(b[at], i)<<2 | two(b[len(b)/2+at], i)
		}
	}
	b = rs["gfx4"]
	b = append(b[:len(b):len(b)], make([]byte, 0x10000-len(b))...)
	r.big = make([][1024]byte, len(b)/512)
	for t := range r.big {
		for i := range r.big[t] {
			at := t*256 + i>>2
			r.big[t][i] = two(b[at], i)<<2 | two(b[len(b)/2+at], i)
		}
	}
	p := rs["proms"]
	for i := range r.pal {
		for c := 0; c < 3; c++ {
			v := p[c<<8|i]
			r.pal[i][c] = 0x0E*(v&1) + 0x1F*(v>>1&1) + 0x43*(v>>2&1) + 0x8F*(v>>3&1)
		}
		r.pal[i][3] = 255
	}
	table := func(b []byte, clear bool) []byte {
		l := make([]byte, len(b))
		for i, v := range b {
			if l[i] = v & 15; clear && l[i] == 15 {
				l[i] = 255
			}
		}
		return l
	}
	r.textCol, r.viewCol = table(p[0x300:0x400], true), table(p[0x400:0x500], false)
	r.roadCol, r.spriteCol = table(p[0x800:0xC00], false), table(p[0xC00:0x1000], true)
	for i := range r.slope {
		r.slope[i] = uint16(p[0x500+i]&15) | uint16(p[0x600+i]&15)<<4 | uint16(p[0x700+i]&15)<<8
	}
	return r
}

// drawLine draws line y of the 264, from the memory as it is now.
func (g *polepos) drawLine(y int) {
	if g.pix == nil {
		g.pix = make([]byte, ppW*ppH)
	}
	dst := g.pix[(y-ppTop)*ppW:][:ppW]
	half := byte(0) // the palette's bottom half is the screen's
	if y < 128 {
		g.viewLine(dst, y)
	} else {
		half = 0x40
		g.roadLine(dst, y)
	}
	g.spriteLine(dst, y, half)

	for col := 0; col < 32; col++ {
		w := g.video[ppText+y>>3*32+col]
		t, c := int(w&0xFF|w>>6&0x100), int(w>>8&0x3F)
		if g.latch&ppAlpha == 0 { // only the Z80 is at work
			t, c = t&0xFF, 0
		}
		row := g.rom.text[t%len(g.rom.text)][y&7<<3:][:8]
		for x, v := range row {
			if v = g.rom.textCol[c<<2|int(v)]; v != 255 {
				dst[col<<3|x] = 0x20 + half + v
			}
		}
	}
}

func (g *polepos) viewLine(dst []byte, y int) {
	for x := range dst {
		at := x + int(g.hscroll)
		w := g.video[ppView+at>>3&63<<4+y>>3]
		t := int(w&0xFF | w>>6&0x100)
		v := g.rom.view[t%len(g.rom.view)][y&7<<3|at&7]
		dst[x] = g.rom.viewCol[int(w>>8&0x3F)<<2|int(v)]
	}
}

// roadLine draws the road: where on it the line is gives its colours, and
// the sideways scroll where in the ROMs its picture is. They hold a colour
// for every eighth pixel and how much it goes up by at each between.
func (g *polepos) roadLine(dst []byte, y int) {
	at := (g.rom.slope[y] + g.vscroll) >> 3 & 0x1FF
	pal := g.rom.roadCol[int(g.video[ppRoad+int(at)]&15)<<6:][:64]
	left := int(g.video[ppRoad+0x380+y&0x7F] & 0x3FF)
	for x := -(left & 7); x < ppW; x += 8 {
		off := left + x
		v, odd := 0, false
		var b1, b2 byte
		if off&0x200 == 0 {
			rom := y&0x7F<<6 | off>>3&0x3F
			c := g.rom.road[rom]
			v, odd = int(c&0x3F), c&0x80 != 0
			b1 = g.rom.road[0x2000|rom]
			b2 = g.rom.road[0x4000|rom&0xFFF|rom&0x1000>>1]
		}
		for i := 0; i < 8; i++ {
			if x+i >= 0 && x+i < ppW {
				dst[x+i] = 0x40 + pal[v&63]
			}
			if i > 0 {
				n := int(b1>>(8-i)&1 | b2>>(8-i)&1<<1)
				if n != 0 && !odd {
					n++
				}
				v += n
			}
		}
	}
}

func (g *polepos) spriteLine(dst []byte, y int, half byte) {
	for i := 0; i < 64; i++ {
		pos, siz := g.video[ppSprites+0x380+i*2:], g.video[ppSprites+0x780+i*2:]
		dy := (y - 1 + int(pos[0])) & 0x1FF // they come a line late
		high := int(siz[0] >> 8 & 0x3F)
		if dy > high {
			continue
		}
		row := int(g.rom.zoom[(dy<<6|high)&(len(g.rom.zoom)-1)] & 31)
		t := int(siz[0] & 0x7F)
		var src []byte
		if siz[0]&0x8000 != 0 {
			src = g.rom.big[t][row<<5:][:32]
		} else {
			src = g.rom.small[t][row>>1<<4:][:16]
		}
		flip := 0
		if siz[0]&0x80 != 0 {
			flip = len(src) - 1
		}
		col := g.rom.spriteCol[int(siz[1]&0x3F)<<4:][:16]
		x, wide, acc := (int(pos[1])-0x40+4)&0x3FF, int(siz[1]>>8&0x3F), 0
		for n := 0; n < 2*len(src); n++ {
			if x < ppW {
				if v := col[src[n>>1^flip]]; v != 255 {
					dst[x] = 0x10 + half + v
				}
			}
			if acc += 1 + wide; acc >= 64 {
				acc -= 64
				x = (x + 1) & 0x3FF
			}
		}
	}
}

func (g *polepos) Screen(dst []byte) ([]byte, int, int) {
	if len(dst) < ppW*ppH*4 {
		dst = make([]byte, ppW*ppH*4)
	}
	dst = dst[:ppW*ppH*4]
	if g.pix == nil {
		g.pix = make([]byte, ppW*ppH)
	}
	for i, v := range g.pix {
		copy(dst[i*4:], g.rom.pal[v&127][:])
	}
	return dst, ppW, ppH
}
