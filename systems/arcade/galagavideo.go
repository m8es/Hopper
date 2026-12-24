package arcade

// The picture of Namco's Galaga board: 288 x 224, on a monitor turned on
// its side except for Bosconian's.

const galW, galH = 288, 224

// galROM is what a set's ROMs make: pictures as pens, and colours. A pen of
// 255 is see-through.
type galROM struct {
	wave    []byte
	speech  []byte // Bosconian
	terrain []byte // Xevious
	scenery []byte // Dig Dug: the backgrounds' tiles

	chars, tiles [][64]byte
	sprites      [][256]byte
	dots         [8][16]byte
	charPen      []byte // colour number, then pixel, to pen
	tilePen      []byte
	spritePen    []byte
	pal          [256][4]byte
}

const galClear = 255

// galStar0 is the pen of the first of the 64 star colours, which is black.
const galStar0 = 32

func newGalROM(rs Regions, board int) *galROM {
	r := &galROM{wave: rs["namco"][:0x100], speech: rs["52xx"]}
	proms := rs["proms"]
	bit := func(b []byte, base, n int) byte { return b[base+n>>3] >> (7 - n&7) & 1 }

	// two-bit characters: a pixel's bits are four apart
	two := func(b []byte) [][64]byte {
		l := make([][64]byte, len(b)/16)
		for t := range l {
			for i := range l[t] {
				at := t*16 + i>>3 + (8 - i&4<<1)
				l[t][i] = b[at]>>(7-i&3)&1<<1 | b[at]>>(3-i&3)&1
			}
		}
		return l
	}
	one := func(b []byte, mirror int) [][64]byte {
		l := make([][64]byte, len(b)/8)
		for t := range l {
			for i := range l[t] {
				l[t][i] = bit(b, t*8, i^mirror)
			}
		}
		return l
	}
	// sprites: four columns of four pixels, the top half and then the bottom
	sprites := func(b []byte, n, first, third int) {
		r.sprites = make([][256]byte, n)
		for s := range r.sprites {
			for i := range r.sprites[s] {
				x, y := i&15, i>>4
				at := s*64 + (x>>2+first)&3*8 + y&7 + y>>3*32
				v := b[at]>>(7-x&3)&1<<1 | b[at]>>(3-x&3)&1
				if third != 0 {
					v |= b[third+at] >> (3 - x&3) & 1 << 2
				}
				r.sprites[s][i] = v
			}
		}
	}
	for i := range r.pal {
		r.pal[i][3] = 255
	}
	if board == galXevious {
		g3 := make([]byte, 0xA000)
		copy(g3, rs["gfx3"])
		for i := 0x5000; i < 0x7000; i++ { // the third bit of two sprite sets shares a chip
			g3[i+0x2000] = g3[i] >> 4
		}
		r.chars = one(rs["gfx1"], 0)
		r.tiles = make([][64]byte, 512)
		for t := range r.tiles {
			for i := range r.tiles[t] {
				r.tiles[t][i] = bit(rs["gfx2"], t*8, i)<<1 | bit(rs["gfx2"], 0x1000+t*8, i)
			}
		}
		sprites(g3, 320, 0, 0x5000)
		r.terrain = rs["gfx4"]
		for i := 0; i < 128; i++ {
			for c := 0; c < 3; c++ {
				v := proms[c*256+i]
				r.pal[i][c] = 0x0E*(v&1) + 0x1F*(v>>1&1) + 0x43*(v>>2&1) + 0x8F*(v>>3&1)
			}
		}
		for i := 0; i < 512; i++ {
			r.tilePen = append(r.tilePen, (proms[0x300+i]&15|proms[0x500+i]<<4)&0x7F)
			s := proms[0x700+i]&15 | proms[0x900+i]<<4
			if s&0x80 != 0 {
				r.spritePen = append(r.spritePen, s&0x7F)
			} else {
				r.spritePen = append(r.spritePen, galClear)
			}
		}
		return r
	}

	for i := 0; i < 32; i++ {
		v := proms[i]
		r.pal[i] = [4]byte{
			0x21*(v&1) + 0x47*(v>>1&1) + 0x97*(v>>2&1),
			0x21*(v>>3&1) + 0x47*(v>>4&1) + 0x97*(v>>5&1),
			0x47*(v>>6&1) + 0x97*(v>>7&1), 255}
	}
	level := [4]byte{0, 0x47, 0x97, 0xDE}
	for i := 0; i < 64; i++ {
		r.pal[galStar0+i] = [4]byte{level[i&3], level[i>>2&3], level[i>>4], 255}
	}
	clear := func(v, base byte) byte {
		if v &= 15; v == 15 {
			return galClear
		}
		return v + base
	}
	for i := 0; i < 256; i++ {
		switch board {
		case galBosco: // one PROM for both
			r.charPen = append(r.charPen, clear(proms[0x20+i], 16))
			r.spritePen = append(r.spritePen, clear(proms[0x20+i], 0))
		case galGalaga:
			r.charPen = append(r.charPen, clear(proms[0x20+i], 16))
			r.spritePen = append(r.spritePen, clear(proms[0x120+i], 0))
		case galDigDug:
			r.spritePen = append(r.spritePen, clear(proms[0x20+i], 16))
			r.tilePen = append(r.tilePen, proms[0x120+i]&15)
		}
	}
	switch board {
	case galBosco:
		r.chars = two(rs["gfx1"])
		sprites(rs["gfx2"], 64, 1, 0)
		for d := range r.dots {
			for i := range r.dots[d] {
				r.dots[d][i] = rs["gfx3"][d*16+i] & 7
			}
		}
	case galGalaga:
		r.chars = two(rs["gfx1"])
		sprites(rs["gfx2"], 128, 0, 0)
	case galDigDug:
		r.chars = one(rs["gfx1"], 7)
		r.tiles = two(rs["gfx3"])
		sprites(rs["gfx2"], 256, 0, 0)
		r.scenery = rs["gfx4"]
	}
	return r
}

// --- the stars ---

// galStars is the 05XX: a 16-bit shift register steps with every dot of a
// 256 x 256 field, and some of its states are stars. The field holds a
// step more than the register's cycle, so it drifts by itself, and scrolls
// further by stepping more or fewer times in the blank.
type galStars struct {
	Reg  uint16
	On   bool
	A, B byte // the two sets of stars on show, of four
	X, Y byte // scroll speeds
	Seen []galStar
}

type galStar struct {
	X, Y int16
	Pen  byte
}

const galStarSeed = 0x7FFF

// Lines the register runs before and after the 224 on the screen, by the
// vertical speed.
var (
	galStarsBefore = [8]int{22, 23, 22, 23, 19, 20, 20, 22}
	galStarsAfter  = [8]int{10, 10, 12, 12, 9, 9, 10, 9}
)

func (s *galStars) next() {
	r := s.Reg
	s.Reg = r>>1 | (r^r>>3^r>>5^r>>10)<<15
}

// starControls takes the scroll and the sets for the frame about to be drawn.
func (g *galaga) starControls() {
	s := &g.stars
	switch g.board {
	case galGalaga:
		s.X, s.Y = g.video&7, 0
		s.A, s.B = g.video>>3&1, g.video>>4&1|2
		s.On = g.video&0x20 != 0
	case galBosco:
		s.X, s.Y = g.starCtl&7, g.starCtl>>3&7
		s.A, s.B = g.video>>4&1, g.video>>5&1|2
		s.On = g.starRun
	}
	if !s.On {
		s.Reg = galStarSeed
	}
}

func (s *galStars) frame(board int) {
	s.Seen = s.Seen[:0]
	if !s.On {
		return
	}
	n := galStarsBefore[s.Y]*256 + int(s.X&3)
	if s.X&4 != 0 {
		n -= 4
	}
	for ; n > 0; n-- {
		s.next()
	}
	left, wide := 16, 256 // Galaga's field starts 16 dots in
	if board == galBosco {
		left, wide = 0, 224
	}
	for y := 0; y < galH; y++ {
		for x := 0; x < 256; x++ {
			if r := s.Reg; r&0xFA14 == 0x7800 && x < wide {
				if set := byte(r>>9&2 | r>>8&1); set == s.A || set == s.B {
					c := ^(r>>5&7 | r<<3&0x18 | r<<2&0x20) & 0x3F
					s.Seen = append(s.Seen, galStar{int16(left + x), int16(y), galStar0 + byte(c)})
				}
			}
			s.next()
		}
	}
	for n := galStarsAfter[s.Y] * 256; n > 0; n-- {
		s.next()
	}
}

// --- drawing ---

// galaga.pix is the picture in the board's own orientation, a pen a dot.

func (g *galaga) sprite(num int, col int, x, y int, flipX, flipY bool, x0, x1 int) {
	r := g.rom
	px := &r.sprites[num%len(r.sprites)]
	pens := r.spritePen
	size := 4
	if g.board == galXevious {
		size = 8
	}
	pens = pens[col*size%len(pens):]
	fx, fy := 0, 0
	if flipX {
		fx = 15
	}
	if flipY {
		fy = 15
	}
	for sy := max(0, -y); sy < 16 && y+sy < galH; sy++ {
		for sx := max(0, x0-x); sx < 16 && x+sx < x1; sx++ {
			if p := pens[px[(sy^fy)<<4|sx^fx]]; p != galClear {
				g.pix[(y+sy)*galW+x+sx] = p
			}
		}
	}
}

// fixed is where a tile of the 36 x 28 screen is in its 32 x 32 memory:
// the outer columns are kept in the rows that would be off the screen.
func galFixed(c, r int) int {
	r += 2
	c -= 2
	if c&0x20 != 0 {
		return r + c&0x1F<<5
	}
	return c + r<<5
}

func (g *galaga) Screen(dst []byte) ([]byte, int, int) {
	if g.pix == nil {
		g.pix = make([]byte, galW*galH)
	}
	switch g.board {
	case galBosco:
		g.drawBosco()
	case galGalaga:
		g.drawGalaga()
	case galXevious:
		g.drawXevious()
	case galDigDug:
		g.drawDigDug()
	}
	n := galW * galH * 4
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	if g.board == galBosco {
		for i, p := range g.pix {
			copy(dst[i*4:], g.rom.pal[p][:])
		}
		return dst, galW, galH
	}
	// a quarter turn clockwise
	for y := 0; y < galH; y++ {
		for x := 0; x < galW; x++ {
			copy(dst[(x*galH+galH-1-y)*4:], g.rom.pal[g.pix[y*galW+x]][:])
		}
	}
	return dst, galH, galW
}

func (g *galaga) drawStars() {
	for i := range g.pix {
		g.pix[i] = galStar0
	}
	for _, s := range g.stars.Seen {
		g.pix[int(s.Y)*galW+int(s.X)] = s.Pen
	}
}

func (g *galaga) drawGalaga() {
	r := g.rom
	g.drawStars()
	a, b, c := g.mem(0x8B80, 0x80), g.mem(0x9380, 0x80), g.mem(0x9B80, 0x80)
	for i := 0; i < 0x80; i += 2 {
		x := int(b[i+1]) - 40 + int(c[i+1]&3)<<8
		g.bigSprite(int(a[i]&0x7F), int(a[i+1]&0x3F), x, b[i], c[i], int(c[i]>>2&1), int(c[i]>>3&1), 0, galW)
	}
	vram := g.mem(0x8000, 0x800)
	for row := 0; row < 28; row++ {
		for col := 0; col < 36; col++ {
			at := galFixed(col, row)
			ch := &r.chars[vram[at]&0x7F]
			pens := r.charPen[int(vram[0x400+at]&0x3F)*4:]
			d := g.pix[row*8*galW+col*8:]
			for i, v := range ch {
				if p := pens[v]; p != galClear {
					d[i>>3*galW+i&7] = p
				}
			}
		}
	}
}

// bigSprite draws one of Galaga's and Dig Dug's sprites, of one or two
// tiles each way. yy is its height register, flips its mirrors.
func (g *galaga) bigSprite(num, col, x int, yy, flips byte, wide, tall, x0, x1 int) {
	fx, fy := int(flips&1), int(flips>>1&1)
	y := (257-int(yy)-16*tall)&0xFF - 32
	for j := 0; j <= tall; j++ {
		for i := 0; i <= wide; i++ {
			n := num + (j^tall*fy)*2 + (i ^ wide*fx)
			sx := x + 16*i
			if g.board == galDigDug { // a sprite off one side comes back at the other
				sx &= 0xFF
				g.sprite(n, col, sx+0x100, y+16*j, fx != 0, fy != 0, x0, x1)
			}
			g.sprite(n, col, sx, y+16*j, fx != 0, fy != 0, x0, x1)
		}
	}
}

func (g *galaga) drawDigDug() {
	r := g.rom
	vram := g.mem(0x8000, 0x400)
	for row := 0; row < 28; row++ {
		for col := 0; col < 36; col++ {
			at := galFixed(col, row)
			code := r.scenery[int(g.video&3)<<10|at]
			c := int(code >> 4)
			if g.video&8 != 0 { // the background off: a colour that is all black
				c = 15
			}
			pens := r.tilePen[(c|int(g.video&0x30))*4:]
			t := vram[at]
			pen := t & 15
			if g.video&4 == 0 {
				pen = t>>4&0xE | t>>3&2
			}
			ch := &r.chars[t&0x7F]
			d := g.pix[row*8*galW+col*8:]
			for i, v := range r.tiles[code] {
				p := pens[v]
				if ch[i] != 0 {
					p = pen
				}
				d[i>>3*galW+i&7] = p
			}
		}
	}
	a, b, c := g.mem(0x8B80, 0x80), g.mem(0x9380, 0x80), g.mem(0x9B80, 0x80)
	for i := 0; i < 0x80; i += 2 {
		n, size := int(a[i]), int(a[i]>>7)
		if size != 0 {
			n = n&0xC0 | n&0x3F<<2
		}
		g.bigSprite(n, int(a[i+1]&0x3F), int(b[i+1])-39, b[i], c[i], size, size, 16, 272)
	}
}

// flipped is pixel x, y of a tile, mirrored by the flags: bit 0 across, bit 1 down.
func galFlipped(t *[64]byte, x, y int, flips byte) byte {
	return t[(y^int(flips>>1&1)*7)<<3|x^int(flips&1)*7]
}

func (g *galaga) drawBosco() {
	r := g.rom
	g.drawStars()
	vram := g.mem(0x8000, 0x1000)
	const play, skip = 224, 3 // the playfield's width; the radar hides its last three dots
	for i := 0; i < 12; i += 2 {
		s, a := vram[0x3D4+i:], vram[0xBD4+i:]
		g.sprite(int(s[0]>>2), int(a[1]&0x3F), int(s[1])-2, 224-int(a[0]), s[0]&1 != 0, s[0]&2 != 0, 0, play)
	}
	tile := func(at, x, y int) byte {
		a := vram[0x800+at]
		v := galFlipped(&r.chars[vram[at]], x&7, y&7, a>>6^1)
		return r.charPen[int(a&0x3F)<<2|int(v)]
	}
	for y := 0; y < galH; y++ {
		d := g.pix[y*galW:][:galW]
		ty := (y + 16 + int(g.bscroll[1])) & 0xFF
		for x := 0; x < play; x++ {
			tx := (x + int(g.bscroll[0])) & 0xFF
			if p := tile(0x400|ty>>3<<5|tx>>3, tx, ty); p != galClear {
				d[x] = p
			}
		}
		for x := play; x < galW; x++ {
			ry := y + 16
			if p := tile(ry>>3<<5|x>>3&7, x, ry); p != galClear {
				d[x] = p
			}
		}
	}
	for i := 4; i < 16; i++ { // shots, and the radar's dots
		at := g.radar[i]
		x := int(vram[0x3F0+i]) + int(^at&1)<<8 - 2
		y := 251 - int(vram[0xBF0+i]) - 16
		dot := &r.dots[at>>1&7^7]
		for j, v := range dot { // drawn turned over
			px, py := x+3-j&3, y+3-j>>2
			if v < 4 && px >= 0 && px < galW && py >= 0 && py < galH {
				g.pix[py*galW+px] = 31 - v
			}
		}
	}
	for y := 0; y < galH; y++ {
		d := g.pix[y*galW:][:galW]
		copy(d[play-skip:], d[play:])
		for x := galW - skip; x < galW; x++ {
			d[x] = galStar0
		}
	}
}

func (g *galaga) drawXevious() {
	r := g.rom
	fga, bga := g.mem(0xB000, 0x800), g.mem(0xB800, 0x800)
	fg, bg := g.mem(0xC000, 0x800), g.mem(0xC800, 0x800)
	for y := 0; y < galH; y++ {
		ty := (y + 16 + int(g.scroll[2])) & 0xFF
		d := g.pix[y*galW:][:galW]
		for x := range d {
			tx := (x + 20 + int(g.scroll[0])) & 0x1FF
			at := ty>>3<<6 | tx>>3
			code, a := bg[at], bga[at]
			col := int(a>>2&15) | int(code>>7)<<4 | int(a&3)<<5
			v := galFlipped(&r.tiles[int(a&1)<<8|int(code)], tx&7, ty&7, a>>6)
			d[x] = r.tilePen[col<<2|int(v)]
		}
	}
	a, b, c := g.mem(0xA780, 0x80), g.mem(0x8780, 0x80), g.mem(0x9780, 0x80)
	for i := 0; i < 0x80; i += 2 {
		if a[i+1]&0x40 != 0 {
			continue
		}
		num, col, f := int(a[i]), int(a[i+1]&0x3F), c[i]
		if f&0x80 != 0 {
			num = num&0x3F | 0x100
		}
		fx, fy := f&4 != 0, f&8 != 0
		x := int(b[i+1]) - 40 + int(c[i+1]&1)<<8
		y := 223 - int(b[i])
		wide, tall := int(f&1), int(f>>1&1)
		num &^= wide | tall<<1
		for j := 0; j <= tall; j++ {
			for k := 0; k <= wide; k++ {
				sx, sy := x+16*k, y
				if fx {
					sx = x + 16*(wide-k)
				}
				if (tall != 0 && (j == 0) != fy) || (tall == 0 && wide != 0 && fy) {
					sy -= 16
				}
				g.sprite(num+j*2+k, col, sx, sy, fx, fy, 0, galW)
			}
		}
	}
	for y := 0; y < galH; y++ {
		ty := (y + 18 + int(g.scroll[3])) & 0xFF
		d := g.pix[y*galW:][:galW]
		for x := range d {
			tx := (x + 32 + int(g.scroll[1])) & 0x1FF
			at := ty>>3<<6 | tx>>3
			if a := fga[at]; galFlipped(&r.chars[fg[at]], tx&7, ty&7, a>>6) != 0 {
				d[x] = a&3<<4 | a>>2&15
			}
		}
	}
}
