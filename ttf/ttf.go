// Package ttf reads TrueType fonts (glyf outlines) and OpenType fonts
// with CFF outlines, and draws their glyphs
// as anti-aliased coverage masks. It covers what emulated systems need to
// show text: character mapping (cmap formats 4, 6 and 12), advances, pair
// kerning (kern format 0), simple and composite glyphs.
package ttf

import (
	"encoding/binary"
	"errors"
	"math"
)

// Font is a parsed TrueType font.
type Font struct {
	data       []byte
	tables     map[string][]byte
	UnitsPerEm int
	Ascent     int // hhea, in font units (positive up)
	Descent    int // negative
	LineGap    int
	numGlyphs  int
	numHMetric int
	longLoca   bool
	cmap       func(r rune) int
	kern       map[uint32]int16
	cff        *cffFont // PostScript outlines, when the font has them
	pairs      []pairSub
	Name       string // full name from the name table, if any
	Family     string
	PSName     string
	Bold       bool
	Italic     bool
}

func u16(b []byte, o int) int { return int(binary.BigEndian.Uint16(b[o:])) }
func i16(b []byte, o int) int { return int(int16(binary.BigEndian.Uint16(b[o:]))) }
func u32(b []byte, o int) int { return int(binary.BigEndian.Uint32(b[o:])) }

var errBad = errors.New("ttf: not a TrueType font this reader understands")

// Parse reads a font file (a .ttf, or the first font of a .ttc).
func Parse(data []byte) (f *Font, err error) {
	defer func() {
		if recover() != nil {
			f, err = nil, errBad
		}
	}()
	off := 0
	if len(data) >= 12 && string(data[:4]) == "ttcf" {
		off = u32(data, 12)
	}
	if len(data) < off+12 {
		return nil, errBad
	}
	switch tag := string(data[off : off+4]); tag {
	case "\x00\x01\x00\x00", "true", "OTTO":
	default:
		return nil, errBad
	}
	n := u16(data, off+4)
	f = &Font{data: data, tables: map[string][]byte{}}
	for i := 0; i < n; i++ {
		r := off + 12 + 16*i
		tag := string(data[r : r+4])
		o, l := u32(data, r+8), u32(data, r+12)
		if o+l <= len(data) {
			f.tables[tag] = data[o : o+l]
		}
	}
	head, hhea, maxp := f.tables["head"], f.tables["hhea"], f.tables["maxp"]
	if head == nil || hhea == nil || maxp == nil || f.tables["hmtx"] == nil {
		return nil, errBad
	}
	if c := f.tables["CFF "]; c != nil {
		if f.cff = parseCFF(c); f.cff == nil {
			return nil, errBad
		}
	} else if f.tables["glyf"] == nil || f.tables["loca"] == nil {
		return nil, errBad
	}
	f.UnitsPerEm = u16(head, 18)
	f.longLoca = i16(head, 50) != 0
	mac := u16(head, 44)
	f.Bold, f.Italic = mac&1 != 0, mac&2 != 0
	f.Ascent, f.Descent, f.LineGap = i16(hhea, 4), i16(hhea, 6), i16(hhea, 8)
	f.numHMetric = u16(hhea, 34)
	f.numGlyphs = u16(maxp, 4)
	if f.UnitsPerEm == 0 {
		return nil, errBad
	}
	f.parseCmap()
	f.parseKern()
	f.parseGPOS()
	f.parseName()
	return f, nil
}

func (f *Font) parseCmap() {
	f.cmap = func(rune) int { return 0 }
	c := f.tables["cmap"]
	if c == nil {
		return
	}
	n := u16(c, 2)
	best, bestScore := -1, -1
	for i := 0; i < n; i++ {
		pid, eid, o := u16(c, 4+8*i), u16(c, 6+8*i), u32(c, 8+8*i)
		if o >= len(c) {
			continue
		}
		format := u16(c, o)
		score := -1
		switch {
		case format == 12 && (pid == 3 && eid == 10 || pid == 0):
			score = 3
		case format == 4 && (pid == 3 && eid == 1 || pid == 0):
			score = 2
		case format == 4 || format == 6:
			score = 1
		}
		if score > bestScore {
			best, bestScore = o, score
		}
	}
	if best < 0 {
		return
	}
	t := c[best:]
	switch u16(t, 0) {
	case 4:
		segX2 := u16(t, 6)
		ends, starts, deltas, ranges := 14, 16+segX2, 16+2*segX2, 16+3*segX2
		f.cmap = func(r rune) int {
			if r > 0xFFFF {
				return 0
			}
			lo, hi := 0, segX2/2
			for lo < hi {
				mid := (lo + hi) / 2
				if u16(t, ends+2*mid) < int(r) {
					lo = mid + 1
				} else {
					hi = mid
				}
			}
			if lo >= segX2/2 {
				return 0
			}
			s := u16(t, starts+2*lo)
			if int(r) < s {
				return 0
			}
			d, ro := u16(t, deltas+2*lo), u16(t, ranges+2*lo)
			if ro == 0 {
				return (int(r) + d) & 0xFFFF
			}
			p := ranges + 2*lo + ro + 2*(int(r)-s)
			if p+2 > len(t) {
				return 0
			}
			g := u16(t, p)
			if g == 0 {
				return 0
			}
			return (g + d) & 0xFFFF
		}
	case 6:
		first, count := u16(t, 6), u16(t, 8)
		f.cmap = func(r rune) int {
			i := int(r) - first
			if i < 0 || i >= count {
				return 0
			}
			return u16(t, 10+2*i)
		}
	case 12:
		ng := u32(t, 12)
		f.cmap = func(r rune) int {
			lo, hi := 0, ng
			for lo < hi {
				mid := (lo + hi) / 2
				g := 16 + 12*mid
				switch {
				case int(r) < u32(t, g):
					hi = mid
				case int(r) > u32(t, g+4):
					lo = mid + 1
				default:
					return u32(t, g+8) + int(r) - u32(t, g)
				}
			}
			return 0
		}
	}
}

func (f *Font) parseKern() {
	k := f.tables["kern"]
	if len(k) < 4 || u16(k, 0) != 0 {
		return
	}
	n, o := u16(k, 2), 4
	for i := 0; i < n && o+6 <= len(k); i++ {
		l, cov := u16(k, o+2), u16(k, o+4)
		if cov>>8 == 0 && cov&1 != 0 && o+14 <= len(k) {
			np := u16(k, o+6)
			if f.kern == nil {
				f.kern = map[uint32]int16{}
			}
			for j := 0; j < np && o+14+6*j+6 <= len(k); j++ {
				p := o + 14 + 6*j
				f.kern[uint32(u16(k, p))<<16|uint32(u16(k, p+2))] = int16(i16(k, p+4))
			}
		}
		o += l
	}
}

func (f *Font) parseName() {
	t := f.tables["name"]
	if len(t) < 6 {
		return
	}
	n, so := u16(t, 2), u16(t, 4)
	for i := 0; i < n && 6+12*i+12 <= len(t); i++ {
		r := 6 + 12*i
		pid, id, l, o := u16(t, r), u16(t, r+6), u16(t, r+8), u16(t, r+10)
		if so+o+l > len(t) {
			continue
		}
		b := t[so+o : so+o+l]
		var s string
		if pid == 3 || pid == 0 {
			u := make([]rune, 0, l/2)
			for j := 0; j+1 < len(b); j += 2 {
				u = append(u, rune(u16(b, j)))
			}
			s = string(u)
		} else {
			s = string(b)
		}
		switch id {
		case 1:
			if f.Family == "" || pid == 3 {
				f.Family = s
			}
		case 4:
			if f.Name == "" || pid == 3 {
				f.Name = s
			}
		case 6:
			if f.PSName == "" || pid == 3 {
				f.PSName = s
			}
		}
	}
}

// Glyph returns the glyph index for r (0 when the font lacks it).
func (f *Font) Glyph(r rune) int {
	g := f.cmap(r)
	if g >= f.numGlyphs {
		return 0
	}
	return g
}

// Advance is glyph g's advance width in font units.
func (f *Font) Advance(g int) int {
	h := f.tables["hmtx"]
	if f.numHMetric == 0 {
		return 0
	}
	if g >= f.numHMetric {
		g = f.numHMetric - 1
	}
	if 4*g+2 > len(h) {
		return 0
	}
	return u16(h, 4*g)
}

// Kern is the pair adjustment between glyphs a and b, in font units.
func (f *Font) Kern(a, b int) int {
	if f.kern != nil {
		if k, ok := f.kern[uint32(a)<<16|uint32(b)]; ok {
			return int(k)
		}
	}
	if f.pairs != nil {
		k, _ := f.gposKern(a, b)
		return k
	}
	return 0
}

type point struct {
	x, y float32
	on   bool
}

// outline returns glyph g's contours in font units (y up).
func (f *Font) outline(g int, depth int) [][]point {
	if g < 0 || g >= f.numGlyphs || depth > 8 {
		return nil
	}
	if f.cff != nil {
		return f.cffOutline(g)
	}
	loca, glyf := f.tables["loca"], f.tables["glyf"]
	var s, e int
	if f.longLoca {
		if 4*g+8 > len(loca) {
			return nil
		}
		s, e = u32(loca, 4*g), u32(loca, 4*g+4)
	} else {
		if 2*g+4 > len(loca) {
			return nil
		}
		s, e = 2*u16(loca, 2*g), 2*u16(loca, 2*g+2)
	}
	if e <= s || e > len(glyf) {
		return nil
	}
	b := glyf[s:e]
	nc := i16(b, 0)
	if nc < 0 {
		return f.composite(b, depth)
	}
	ends := make([]int, nc)
	for i := range ends {
		ends[i] = u16(b, 10+2*i)
	}
	np := 0
	if nc > 0 {
		np = ends[nc-1] + 1
	}
	p := 10 + 2*nc
	p += 2 + u16(b, p) // instructions
	flags := make([]byte, np)
	for i := 0; i < np; {
		fl := b[p]
		p++
		flags[i] = fl
		i++
		if fl&8 != 0 {
			r := int(b[p])
			p++
			for ; r > 0 && i < np; r-- {
				flags[i] = fl
				i++
			}
		}
	}
	pts := make([]point, np)
	v := 0
	for i := 0; i < np; i++ {
		switch fl := flags[i]; {
		case fl&2 != 0:
			d := int(b[p])
			p++
			if fl&16 == 0 {
				d = -d
			}
			v += d
		case fl&16 == 0:
			v += i16(b, p)
			p += 2
		}
		pts[i].x = float32(v)
		pts[i].on = flags[i]&1 != 0
	}
	v = 0
	for i := 0; i < np; i++ {
		switch fl := flags[i]; {
		case fl&4 != 0:
			d := int(b[p])
			p++
			if fl&32 == 0 {
				d = -d
			}
			v += d
		case fl&32 == 0:
			v += i16(b, p)
			p += 2
		}
		pts[i].y = float32(v)
	}
	out := make([][]point, 0, nc)
	st := 0
	for _, e := range ends {
		if e >= st && e < np {
			out = append(out, pts[st:e+1])
		}
		st = e + 1
	}
	return out
}

func (f *Font) composite(b []byte, depth int) [][]point {
	var out [][]point
	p := 10
	for {
		fl, g := u16(b, p), u16(b, p+2)
		p += 4
		var dx, dy float32
		if fl&1 != 0 {
			dx, dy = float32(i16(b, p)), float32(i16(b, p+2))
			p += 4
		} else {
			dx, dy = float32(int8(b[p])), float32(int8(b[p+1]))
			p += 2
		}
		a, bb, c, d := float32(1), float32(0), float32(0), float32(1)
		f2 := func(o int) float32 { return float32(i16(b, o)) / 16384 }
		switch {
		case fl&8 != 0:
			a = f2(p)
			d = a
			p += 2
		case fl&0x40 != 0:
			a, d = f2(p), f2(p+2)
			p += 4
		case fl&0x80 != 0:
			a, bb, c, d = f2(p), f2(p+2), f2(p+4), f2(p+6)
			p += 8
		}
		for _, ct := range f.outline(g, depth+1) {
			n := make([]point, len(ct))
			for i, q := range ct {
				n[i] = point{a*q.x + c*q.y + dx, bb*q.x + d*q.y + dy, q.on}
			}
			out = append(out, n)
		}
		if fl&0x20 == 0 {
			break
		}
	}
	return out
}

// Mask is a glyph drawn at some size: W×H coverage values (0-255), placed
// with its top-left at (X, Y) pixels from the pen position on the baseline
// (Y grows downwards).
type Mask struct {
	W, H  int
	X, Y  int
	Alpha []byte
}

// Draw renders glyph g at size pixels per em, shifted right by dx (0..1)
// pixels for sub-pixel placement. Scale x by sx (1 for normal, more for
// stretched text) and slant by skew (x += skew·y, for a fake italic).
func (f *Font) Draw(g int, size, dx, sx, skew float32) Mask {
	ct := f.outline(g, 0)
	if len(ct) == 0 {
		return Mask{}
	}
	sc := size / float32(f.UnitsPerEm)
	// flatten to line segments in pixel space (y down)
	type seg struct{ x0, y0, x1, y1 float32 }
	var segs []seg
	minX, minY := float32(math.MaxFloat32), float32(math.MaxFloat32)
	maxX, maxY := -minX, -minY
	tr := func(p point) (float32, float32) {
		y := -p.y * sc
		return p.x*sc*sx + dx - skew*y, y
	}
	add := func(x0, y0, x1, y1 float32) {
		segs = append(segs, seg{x0, y0, x1, y1})
		minX, maxX = min(minX, x0, x1), max(maxX, x0, x1)
		minY, maxY = min(minY, y0, y1), max(maxY, y0, y1)
	}
	for _, c := range ct {
		n := len(c)
		if n < 2 {
			continue
		}
		// start at an on-curve point (or the midpoint of two off ones)
		start := -1
		for i := range c {
			if c[i].on {
				start = i
				break
			}
		}
		var sx0, sy0 float32
		if start < 0 {
			a, b := c[0], c[1]
			sx0, sy0 = tr(point{(a.x + b.x) / 2, (a.y + b.y) / 2, true})
			start = 0
		} else {
			sx0, sy0 = tr(c[start])
		}
		px, py := sx0, sy0
		var cx, cy float32
		haveCtl := false
		for k := 1; k <= n; k++ {
			q := c[(start+k)%n]
			qx, qy := tr(q)
			if q.on {
				if haveCtl {
					quad(px, py, cx, cy, qx, qy, add)
					haveCtl = false
				} else {
					add(px, py, qx, qy)
				}
				px, py = qx, qy
				continue
			}
			if haveCtl {
				mx, my := (cx+qx)/2, (cy+qy)/2
				quad(px, py, cx, cy, mx, my, add)
				px, py = mx, my
			}
			cx, cy, haveCtl = qx, qy, true
		}
		if haveCtl {
			quad(px, py, cx, cy, sx0, sy0, add)
		} else if px != sx0 || py != sy0 {
			add(px, py, sx0, sy0)
		}
	}
	if len(segs) == 0 {
		return Mask{}
	}
	x0, y0 := int(math.Floor(float64(minX))), int(math.Floor(float64(minY)))
	w, h := int(math.Ceil(float64(maxX)))-x0+1, int(math.Ceil(float64(maxY)))-y0+1
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return Mask{}
	}
	acc := make([]float32, w*h+1)
	for _, s := range segs {
		line(acc, w, h, s.x0-float32(x0), s.y0-float32(y0), s.x1-float32(x0), s.y1-float32(y0))
	}
	alpha := make([]byte, w*h)
	var sum float32
	for i := 0; i < w*h; i++ {
		sum += acc[i]
		a := sum
		if a < 0 {
			a = -a
		}
		if a > 1 {
			a = 1
		}
		alpha[i] = byte(a*255 + 0.5)
	}
	return Mask{W: w, H: h, X: x0, Y: y0, Alpha: alpha}
}

func quad(x0, y0, cx, cy, x1, y1 float32, add func(a, b, c, d float32)) {
	dd := float64(abs32(x0-2*cx+x1) + abs32(y0-2*cy+y1))
	n := int(math.Sqrt(dd*2)) + 1
	if n > 32 {
		n = 32
	}
	px, py := x0, y0
	for i := 1; i <= n; i++ {
		t := float32(i) / float32(n)
		u := 1 - t
		x := u*u*x0 + 2*u*t*cx + t*t*x1
		y := u*u*y0 + 2*u*t*cy + t*t*y1
		add(px, py, x, y)
		px, py = x, y
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// line accumulates a segment's signed area into acc (the font-rs method):
// a later running sum along each row gives the coverage.
func line(acc []float32, w, h int, x0, y0, x1, y1 float32) {
	if y0 == y1 {
		return
	}
	dir := float32(1)
	if y0 > y1 {
		dir = -1
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	dxdy := (x1 - x0) / (y1 - y0)
	x := x0
	if y0 < 0 {
		x -= y0 * dxdy
	}
	ys := int(max(0, y0))
	ye := min(h, int(math.Ceil(float64(y1))))
	for y := ys; y < ye; y++ {
		lin := y * w
		dy := min(float32(y+1), y1) - max(float32(y), y0)
		xnext := x + dxdy*dy
		d := dy * dir
		xa, xb := x, xnext
		if xa > xb {
			xa, xb = xb, xa
		}
		xaf := float32(math.Floor(float64(xa)))
		xai := int(xaf)
		xbc := float32(math.Ceil(float64(xb)))
		if xai < 0 {
			xai, xaf = 0, 0
		}
		if xb-xaf <= 1 || xbc-xaf <= 1 {
			xmf := (x+xnext)/2 - xaf
			if lin+xai < len(acc) {
				acc[lin+xai] += d * (1 - xmf)
			}
			if lin+xai+1 < len(acc) {
				acc[lin+xai+1] += d * xmf
			}
		} else {
			s := 1 / (xb - xa)
			x0f := xa - xaf
			a0 := 0.5 * s * (1 - x0f) * (1 - x0f)
			x1f := xb - xbc + 1
			am := 0.5 * s * x1f * x1f
			if lin+xai < len(acc) {
				acc[lin+xai] += d * a0
			}
			xbi := int(xbc)
			if xbi == xai+2 {
				if lin+xai+1 < len(acc) {
					acc[lin+xai+1] += d * (1 - a0 - am)
				}
			} else {
				a1 := s * (1.5 - x0f)
				if lin+xai+1 < len(acc) {
					acc[lin+xai+1] += d * (a1 - a0)
				}
				for xi := xai + 2; xi < xbi-1; xi++ {
					if lin+xi < len(acc) {
						acc[lin+xi] += d * s
					}
				}
				a2 := a1 + float32(xbi-xai-3)*s
				if lin+xbi-1 < len(acc) {
					acc[lin+xbi-1] += d * (1 - a2 - am)
				}
			}
			if lin+xbi < len(acc) {
				acc[lin+xbi] += d * am
			}
		}
		x = xnext
	}
}
