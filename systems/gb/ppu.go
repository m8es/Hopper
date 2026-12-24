package gb

import "math/bits"

// PPU is the picture's part of the console. A line is drawn up to the
// present dot whenever something it depends on is about to change, so games
// that change colours or scrolling within a line come out right.
type PPU struct {
	LCDC, STAT, SCY, SCX, LYC, WY, WX byte
	BGP, OBP0, OBP1                   byte
	BGPI, OBPI, OPRI                  byte
	BGPal, OBPal                      [64]byte

	Line    int32 // 0 to 153
	LY      byte  // as the game reads it
	Mode    byte
	Next    uint64 // when Mode changes
	LineAt  uint64 // when the line began
	DrawLen uint64 // how long mode 3 lasts on this line
	StatWas bool   // the STAT interrupt's line
	Skip    bool   // the first picture after the screen came on isn't shown
	X       int32  // drawn so far on this line
	WLine   int32  // the window's own line
	WSeen   bool   // WY has been reached in this picture
	WDrawn  bool   // the window is on this line

	Sprites [Width]uint16 // this line's: the colour's number, 1 to 3, and above it the attributes
}

const (
	spanScan  = 80  // dots in mode 2
	drawLag   = 12  // dots of mode 3 before the first pixel
	drawLeast = 172 // dots in mode 3
)

func (m *Machine) ppuReset() {
	p := &m.PPU
	p.LCDC, p.BGP = 0x91, 0xFC
	for i := range p.BGPal {
		p.BGPal[i], p.OBPal[i] = 0xFF, 0xFF
	}
	if !m.Color { // an old cartridge: shades of grey, by the same palettes
		p.OPRI = 1
	}
	p.Mode, p.Line = 1, 144
	p.LY = 144
	p.LineAt = m.Clock
	p.Next = m.Clock + lineClocks
	if !m.Color { // the original is let go of near the end of a picture
		p.Line, p.LY = 153, 0
		p.LineAt = m.Clock - 396
		p.Next = p.LineAt + lineClocks
		m.bootPicture()
	}
}

// ppuEvent goes on to the next mode.
func (m *Machine) ppuEvent() {
	p := &m.PPU
	if p.LCDC&0x80 == 0 { // off, but time passes as if it weren't
		p.Next += frameClocks
		m.VBlanked = true
		if !m.quiet {
			m.blank()
		}
		return
	}
	switch p.Mode {
	case 2:
		p.Mode = 3
		p.X = 0
		m.beginLine()
		p.Next = p.LineAt + spanScan + p.DrawLen
	case 3:
		m.drawTo(Width)
		if p.WDrawn {
			p.WLine++
		}
		p.Mode = 0
		p.Next = p.LineAt + lineClocks
		m.copyBlock()
	case 0:
		m.nextLine()
		if p.Line == Height {
			p.Mode = 1
			m.IF |= irqVBlank
			if !m.quiet {
				if p.Skip {
					m.blank()
				} else {
					m.Picture = m.draw
				}
			}
			p.Skip = false
			m.VBlanked = true
			if p.STAT&0x20 != 0 && !p.StatWas { // mode 2's interrupt comes here too
				m.IF |= irqStat
			}
			p.Next = p.LineAt + lineClocks
		} else {
			p.Mode = 2
			p.Next = p.LineAt + spanScan
		}
	case 1:
		switch {
		case p.Line == 153 && p.LY == 153: // which reads 0 almost at once
			p.LY = 0
			p.Next = p.LineAt + lineClocks
		case p.Line == 153:
			m.nextLine()
			p.WLine, p.WSeen = 0, false
			p.Mode = 2
			p.Next = p.LineAt + spanScan
		default:
			m.nextLine()
			p.Next = p.LineAt + lineClocks
			if p.Line == 153 {
				p.Next = p.LineAt + 4
			}
		}
	}
	m.statCheck()
}

func (m *Machine) nextLine() {
	p := &m.PPU
	if p.Line++; p.Line == frameLines {
		p.Line = 0
	}
	p.LY = byte(p.Line)
	p.LineAt += lineClocks
}

// statCheck asks for the STAT interrupt when one of its causes begins.
func (m *Machine) statCheck() {
	p := &m.PPU
	on := false
	if p.LCDC&0x80 != 0 {
		on = p.STAT&0x40 != 0 && p.LY == p.LYC || p.Mode < 3 && p.STAT>>(3+p.Mode)&1 != 0
	}
	if on && !p.StatWas {
		m.IF |= irqStat
	}
	p.StatWas = on
}

func (m *Machine) ppuRead(a uint16) byte {
	p := &m.PPU
	switch a {
	case 0xFF40:
		return p.LCDC
	case 0xFF41:
		v := p.STAT&0x78 | 0x80
		if p.LCDC&0x80 != 0 {
			v |= p.Mode
		}
		same := p.LY == p.LYC
		if p.LCDC&0x80 == 0 && !m.Color {
			same = m.LYSame
		}
		if same {
			v |= 4
		}
		return v
	case 0xFF42:
		return p.SCY
	case 0xFF43:
		return p.SCX
	case 0xFF44:
		return p.LY
	case 0xFF45:
		return p.LYC
	case 0xFF47:
		return p.BGP
	case 0xFF48:
		return p.OBP0
	case 0xFF49:
		return p.OBP1
	case 0xFF4A:
		return p.WY
	case 0xFF4B:
		return p.WX
	case 0xFF68:
		return p.BGPI | 0x40
	case 0xFF69:
		return p.BGPal[p.BGPI&63]
	case 0xFF6A:
		return p.OBPI | 0x40
	case 0xFF6B:
		return p.OBPal[p.OBPI&63]
	}
	return 0xFF
}

func (m *Machine) ppuWrite(a uint16, v byte) {
	p := &m.PPU
	m.ppuSync()
	switch a {
	case 0xFF40:
		was := p.LCDC
		p.LCDC = v
		switch {
		case was&0x80 != 0 && v&0x80 == 0:
			m.LYSame = p.LY == p.LYC // nothing compares them while it is off (Mr. Do! waits for this)
			p.Line, p.LY, p.Mode = 0, 0, 0
			p.WLine, p.WSeen = 0, false
			p.Next = m.Clock + frameClocks
			m.plan()
			if m.HOn {
				m.copyBlock()
			}
			m.statCheck()
		case was&0x80 == 0 && v&0x80 != 0:
			p.Line, p.LY, p.Mode = 0, 0, 2
			p.WLine, p.WSeen = 0, false
			p.LineAt = m.Clock
			p.Next = p.LineAt + spanScan
			p.Skip = true
			m.plan()
			m.statCheck()
		}
	case 0xFF41:
		if !m.Color {
			m.statGlitch()
		}
		p.STAT = v & 0x78
		m.statCheck()
	case 0xFF42:
		p.SCY = v
	case 0xFF43:
		p.SCX = v
	case 0xFF45:
		p.LYC = v
		m.statCheck()
	case 0xFF47:
		p.BGP = v
	case 0xFF48:
		p.OBP0 = v
	case 0xFF49:
		p.OBP1 = v
	case 0xFF4A:
		p.WY = v
	case 0xFF4B:
		p.WX = v
	case 0xFF68:
		p.BGPI = v & 0xBF
	case 0xFF69:
		p.BGPal[p.BGPI&63] = v
		if p.BGPI&0x80 != 0 {
			p.BGPI = 0x80 | (p.BGPI+1)&63
		}
	case 0xFF6A:
		p.OBPI = v & 0xBF
	case 0xFF6B:
		p.OBPal[p.OBPI&63] = v
		if p.OBPI&0x80 != 0 {
			p.OBPI = 0x80 | (p.OBPI+1)&63
		}
	}
}

// --- drawing ---

// blank is the screen while it is off.
func (m *Machine) blank() {
	for i := range m.Picture {
		m.Picture[i] = 0x7FFF
	}
}

// beginLine looks for the line's sprites and works out how long drawing
// takes.
func (m *Machine) beginLine() {
	p := &m.PPU
	if p.LY == p.WY {
		p.WSeen = true
	}
	p.WDrawn = false
	p.DrawLen = drawLeast + uint64(p.SCX&7)
	if p.LCDC&0x20 != 0 && p.WSeen && p.WX < 167 && (m.Color || p.LCDC&1 != 0) {
		p.DrawLen += 6
	}
	if !m.quiet {
		p.Sprites = [Width]uint16{}
	}
	if p.LCDC&2 == 0 {
		return
	}
	h := 8
	if p.LCDC&4 != 0 {
		h = 16
	}
	var (
		found [10]int
		n     int
	)
	for i := 0; i < 40 && n < 10; i++ {
		if y := int(p.Line) + 16 - int(m.OAM[i*4]); y >= 0 && y < h {
			found[n] = i
			n++
			if x := m.OAM[i*4+1]; x < 168 { // the background waits while it is fetched
				p.DrawLen += 11 - uint64(min((x+p.SCX)&7, 5))
			}
		}
	}
	if m.quiet {
		return
	}
	if p.OPRI&1 != 0 { // the leftmost is in front
		for i := 1; i < n; i++ {
			for j := i; j > 0 && m.OAM[found[j]*4+1] < m.OAM[found[j-1]*4+1]; j-- {
				found[j], found[j-1] = found[j-1], found[j]
			}
		}
	}
	for _, i := range found[:n] {
		o := m.OAM[i*4 : i*4+4]
		x, tile, attr := int(o[1])-8, int(o[2]), o[3]
		y := int(p.Line) + 16 - int(o[0])
		if attr&0x40 != 0 {
			y = h - 1 - y
		}
		if h == 16 {
			tile &^= 1
		}
		at := tile*16 + y*2
		if m.Color && attr&8 != 0 {
			at += 0x2000
		}
		lo, hi := m.VRAM[at], m.VRAM[at+1]
		if attr&0x20 != 0 {
			lo, hi = bits.Reverse8(lo), bits.Reverse8(hi)
		}
		for k := 0; k < 8; k++ {
			c := lo>>(7-k)&1 | hi>>(7-k)&1<<1
			if sx := x + k; c != 0 && sx >= 0 && sx < Width && p.Sprites[sx] == 0 {
				p.Sprites[sx] = uint16(attr)<<8 | uint16(c)
			}
		}
	}
}

// ppuSync draws up to the present dot.
func (m *Machine) ppuSync() {
	p := &m.PPU
	if p.Mode != 3 || p.LCDC&0x80 == 0 || m.quiet {
		return
	}
	d := int64(m.Clock-p.LineAt) - spanScan - drawLag
	if d <= 0 {
		return
	}
	m.drawTo(int32(min(d*Width/int64(p.DrawLen-drawLag), Width)))
}

func color(pal *[64]byte, n int) uint16 {
	return (uint16(pal[n*2]) | uint16(pal[n*2+1])<<8) & 0x7FFF
}

var greys = [4]uint16{0x7FFF, 0x56B5, 0x294A, 0}

// greens are the four shades on the original's own screen, lightest first.
var greens = [4][3]uint32{{0x9B, 0xBC, 0x0F}, {0x77, 0x9A, 0x1C}, {0x30, 0x62, 0x30}, {0x0F, 0x38, 0x0F}}

// drawTo draws the line's pixels up to x1.
func (m *Machine) drawTo(x1 int32) {
	p := &m.PPU
	if p.X >= x1 {
		return
	}
	if m.quiet {
		p.X = x1
		if p.LCDC&0x20 != 0 && p.WSeen && p.WX < 167 {
			p.WDrawn = true
		}
		return
	}
	row := m.draw[int(p.Line)*Width : int(p.Line+1)*Width]
	window := p.LCDC&0x20 != 0 && p.WSeen && (m.Color || p.LCDC&1 != 0)
	var (
		tileX        = -1 // what the bytes below are of: the column, or that and 256 for the window's
		lo, hi, attr byte
	)
	for x := int(p.X); x < int(x1); x++ {
		var bx, by, col int
		base := 0x1800
		if window && x+7 >= int(p.WX) {
			p.WDrawn = true
			bx, by = x+7-int(p.WX), int(p.WLine)
			if p.LCDC&0x40 != 0 {
				base = 0x1C00
			}
			col = bx>>3 | 256
		} else {
			bx, by = (x+int(p.SCX))&255, (int(p.Line)+int(p.SCY))&255
			if p.LCDC&8 != 0 {
				base = 0x1C00
			}
			col = bx >> 3
		}
		if col != tileX {
			tileX = col
			at := base + by>>3<<5 + bx>>3
			tile := int(m.VRAM[at])
			attr = 0
			if m.Color {
				attr = m.VRAM[at+0x2000]
			}
			if p.LCDC&0x10 == 0 {
				tile = 256 + int(int8(tile))
			}
			y := by & 7
			if attr&0x40 != 0 {
				y = 7 - y
			}
			d := tile*16 + y*2
			if attr&8 != 0 {
				d += 0x2000
			}
			lo, hi = m.VRAM[d], m.VRAM[d+1]
			if attr&0x20 != 0 {
				lo, hi = bits.Reverse8(lo), bits.Reverse8(hi)
			}
		}
		k := 7 - bx&7
		c := int(lo>>k&1 | hi>>k&1<<1)
		s := p.Sprites[x]
		sc, sa := int(s&3), byte(s>>8)
		if m.Color {
			front := sc != 0 && (p.LCDC&1 == 0 || c == 0 || (attr|sa)&0x80 == 0)
			if front {
				row[x] = color(&p.OBPal, int(sa&7)*4+sc)
			} else {
				row[x] = color(&p.BGPal, int(attr&7)*4+c)
			}
			continue
		}
		if p.LCDC&1 == 0 { // no background: all of it colour 0, whatever shade that is
			c = 0
		}
		if sc != 0 && (sa&0x80 == 0 || c == 0) {
			pal := p.OBP0
			if sa&0x10 != 0 {
				pal = p.OBP1
			}
			row[x] = greys[pal>>(sc*2)&3]
		} else {
			row[x] = greys[p.BGP>>(c*2)&3]
		}
	}
	p.X = x1
}

// Screen draws the picture (RGBA) into dst, with the colours as the
// console's own screen shows them, which mixes them a little.
func (m *Machine) Screen(dst []byte) ([]byte, int, int) {
	if len(dst) != Width*Height*4 {
		dst = make([]byte, Width*Height*4)
	}
	for i, c := range m.Picture {
		r, g, b := uint32(c&31), uint32(c>>5&31), uint32(c>>10&31)
		if m.Color {
			r, g, b = r*26+g*4+b*2, g*24+b*8, r*6+g*4+b*22 // 0 to 992
			r, g, b = r*255/992, g*255/992, b*255/992
		} else if m.Green {
			s := greens[3-(r+5)/10]
			r, g, b = s[0], s[1], s[2]
		} else {
			r, g, b = r*255/31, g*255/31, b*255/31
		}
		dst[i*4], dst[i*4+1], dst[i*4+2], dst[i*4+3] = byte(r), byte(g), byte(b), 255
	}
	return dst, Width, Height
}
