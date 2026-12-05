package ttf

// OpenType fonts with PostScript outlines ("OTTO", a CFF table): the
// Type 2 charstrings are run to build each glyph's outline, and cubic
// curves are flattened to straight pieces in font units, so drawing works
// the same as for TrueType glyphs.

import "math"

type cffFont struct {
	charStrings [][]byte
	gsubrs      [][]byte
	subrs       [][]byte   // the Private DICT's local subroutines
	fdSubrs     [][][]byte // CID fonts: local subroutines per font DICT
	fdSelect    []byte     // CID fonts: font DICT of each glyph (nil when not CID)
}

// cffIndex reads an INDEX at b[o:], returning its items and the offset
// just past it.
func cffIndex(b []byte, o int) ([][]byte, int) {
	n := u16(b, o)
	if n == 0 {
		return nil, o + 2
	}
	osz := int(b[o+2])
	rd := func(i int) int {
		p := o + 3 + i*osz
		v := 0
		for k := 0; k < osz; k++ {
			v = v<<8 | int(b[p+k])
		}
		return v
	}
	base := o + 3 + (n+1)*osz - 1
	items := make([][]byte, n)
	for i := 0; i < n; i++ {
		s, e := rd(i), rd(i+1)
		items[i] = b[base+s : base+e]
	}
	return items, base + rd(n)
}

// cffDict reads a DICT into operator → operands (two-byte operators are
// 1200+second byte).
func cffDict(b []byte) map[int][]float64 {
	d := map[int][]float64{}
	var ops []float64
	for i := 0; i < len(b); {
		c := int(b[i])
		switch {
		case c <= 21:
			op := c
			i++
			if c == 12 {
				op = 1200 + int(b[i])
				i++
			}
			d[op] = ops
			ops = nil
		case c == 28:
			ops = append(ops, float64(int16(u16(b, i+1))))
			i += 3
		case c == 29:
			ops = append(ops, float64(int32(u32(b, i+1))))
			i += 5
		case c == 30: // real number, packed nibbles
			i++
			s := []byte{}
			for done := false; !done && i < len(b); i++ {
				for _, nb := range []byte{b[i] >> 4, b[i] & 15} {
					switch {
					case nb <= 9:
						s = append(s, '0'+nb)
					case nb == 0xa:
						s = append(s, '.')
					case nb == 0xb:
						s = append(s, 'E')
					case nb == 0xc:
						s = append(s, 'E', '-')
					case nb == 0xe:
						s = append(s, '-')
					case nb == 0xf:
						done = true
					}
					if done {
						break
					}
				}
			}
			ops = append(ops, parseReal(string(s)))
		case c >= 32 && c <= 246:
			ops = append(ops, float64(c-139))
			i++
		case c >= 247 && c <= 250:
			ops = append(ops, float64((c-247)*256+int(b[i+1])+108))
			i += 2
		case c >= 251 && c <= 254:
			ops = append(ops, float64(-(c-251)*256-int(b[i+1])-108))
			i += 2
		default:
			i++
		}
	}
	return d
}

func parseReal(s string) float64 {
	var mant, frac float64
	neg, fdiv, exp, eneg := false, 1.0, 0, false
	i := 0
	if i < len(s) && s[i] == '-' {
		neg = true
		i++
	}
	for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		mant = mant*10 + float64(s[i]-'0')
	}
	if i < len(s) && s[i] == '.' {
		for i++; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
			frac = frac*10 + float64(s[i]-'0')
			fdiv *= 10
		}
	}
	if i < len(s) && s[i] == 'E' {
		i++
		if i < len(s) && s[i] == '-' {
			eneg = true
			i++
		}
		for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
			exp = exp*10 + int(s[i]-'0')
		}
	}
	v := mant + frac/fdiv
	if eneg {
		exp = -exp
	}
	v *= math.Pow(10, float64(exp))
	if neg {
		v = -v
	}
	return v
}

func dictInt(d map[int][]float64, op, k int) (int, bool) {
	v, ok := d[op]
	if !ok || len(v) <= k {
		return 0, false
	}
	return int(v[k]), true
}

func parseCFF(b []byte) *cffFont {
	if len(b) < 4 {
		return nil
	}
	hdr := int(b[2])
	_, o := cffIndex(b, hdr) // names
	tops, o := cffIndex(b, o)
	_, o = cffIndex(b, o) // strings
	gsubrs, _ := cffIndex(b, o)
	if len(tops) == 0 {
		return nil
	}
	top := cffDict(tops[0])
	cs, ok := dictInt(top, 17, 0)
	if !ok {
		return nil
	}
	c := &cffFont{gsubrs: gsubrs}
	c.charStrings, _ = cffIndex(b, cs)
	private := func(d map[int][]float64) [][]byte {
		size, ok1 := dictInt(d, 18, 0)
		off, ok2 := dictInt(d, 18, 1)
		if !ok1 || !ok2 || off+size > len(b) {
			return nil
		}
		pd := cffDict(b[off : off+size])
		if so, ok := dictInt(pd, 19, 0); ok {
			s, _ := cffIndex(b, off+so)
			return s
		}
		return nil
	}
	if _, cid := top[1230]; cid { // ROS: CID-keyed
		fda, ok1 := dictInt(top, 1236, 0)
		fds, ok2 := dictInt(top, 1237, 0)
		if ok1 && ok2 {
			fds2, _ := cffIndex(b, fda)
			for _, fd := range fds2 {
				c.fdSubrs = append(c.fdSubrs, private(cffDict(fd)))
			}
			c.fdSelect = cffFDSelect(b, fds, len(c.charStrings))
		}
	} else {
		c.subrs = private(top)
	}
	return c
}

func cffFDSelect(b []byte, o, n int) []byte {
	sel := make([]byte, n)
	switch b[o] {
	case 0:
		copy(sel, b[o+1:])
	case 3:
		nr := u16(b, o+1)
		for i := 0; i < nr; i++ {
			r := o + 3 + 3*i
			first, fd, next := u16(b, r), b[r+2], u16(b, r+3)
			for g := first; g < next && g < n; g++ {
				sel[g] = fd
			}
		}
	}
	return sel
}

func subrBias(n int) int {
	switch {
	case n < 1240:
		return 107
	case n < 33900:
		return 1131
	}
	return 32768
}

// cffOutline runs glyph g's charstring and returns its contours (all
// points on the curve) in font units.
func (f *Font) cffOutline(g int) [][]point {
	c := f.cff
	if g < 0 || g >= len(c.charStrings) {
		return nil
	}
	subrs := c.subrs
	if c.fdSelect != nil && g < len(c.fdSelect) && int(c.fdSelect[g]) < len(c.fdSubrs) {
		subrs = c.fdSubrs[c.fdSelect[g]]
	}
	var (
		st       []float64
		x, y     float64
		ct       [][]point
		cur      []point
		nstems   int
		haveW    bool
		open     bool
		depth    int
		finished bool
	)
	tol := float64(f.UnitsPerEm) / 256
	closePath := func() {
		if len(cur) > 1 {
			ct = append(ct, cur)
		}
		cur, open = nil, false
	}
	moveTo := func(dx, dy float64) {
		closePath()
		x, y = x+dx, y+dy
		cur = []point{{float32(x), float32(y), true}}
		open = true
	}
	lineTo := func(dx, dy float64) {
		x, y = x+dx, y+dy
		cur = append(cur, point{float32(x), float32(y), true})
	}
	curveTo := func(d1x, d1y, d2x, d2y, d3x, d3y float64) {
		x0, y0 := x, y
		x1, y1 := x0+d1x, y0+d1y
		x2, y2 := x1+d2x, y1+d2y
		x3, y3 := x2+d3x, y2+d3y
		l := math.Hypot(x1-x0, y1-y0) + math.Hypot(x2-x1, y2-y1) + math.Hypot(x3-x2, y3-y2)
		n := int(math.Sqrt(l/tol)) + 1
		if n > 24 {
			n = 24
		}
		for i := 1; i <= n; i++ {
			t := float64(i) / float64(n)
			u := 1 - t
			px := u*u*u*x0 + 3*u*u*t*x1 + 3*u*t*t*x2 + t*t*t*x3
			py := u*u*u*y0 + 3*u*u*t*y1 + 3*u*t*t*y2 + t*t*t*y3
			cur = append(cur, point{float32(px), float32(py), true})
		}
		x, y = x3, y3
	}
	// width: the first stack-clearing operator may carry one extra
	// leading operand
	width := func(even bool) {
		if !haveW {
			haveW = true
			if (len(st)%2 == 1) == even && len(st) > 0 {
				st = st[1:]
			}
		}
	}
	var run func(cs []byte)
	run = func(cs []byte) {
		depth++
		defer func() { depth-- }()
		if depth > 10 {
			return
		}
		for i := 0; i < len(cs) && !finished; {
			b0 := int(cs[i])
			switch {
			case b0 == 28:
				st = append(st, float64(int16(u16(cs, i+1))))
				i += 3
				continue
			case b0 >= 32 && b0 <= 246:
				st = append(st, float64(b0-139))
				i++
				continue
			case b0 >= 247 && b0 <= 250:
				st = append(st, float64((b0-247)*256+int(cs[i+1])+108))
				i += 2
				continue
			case b0 >= 251 && b0 <= 254:
				st = append(st, float64(-(b0-251)*256-int(cs[i+1])-108))
				i += 2
				continue
			case b0 == 255:
				st = append(st, float64(int32(u32(cs, i+1)))/65536)
				i += 5
				continue
			}
			i++
			switch b0 {
			case 1, 3, 18, 23: // hstem vstem hstemhm vstemhm
				width(true)
				nstems += len(st) / 2
				st = st[:0]
			case 19, 20: // hintmask cntrmask
				width(true)
				nstems += len(st) / 2
				st = st[:0]
				i += (nstems + 7) / 8
			case 21: // rmoveto
				width(true)
				if len(st) >= 2 {
					moveTo(st[0], st[1])
				}
				st = st[:0]
			case 22: // hmoveto
				width(false)
				if len(st) >= 1 {
					moveTo(st[0], 0)
				}
				st = st[:0]
			case 4: // vmoveto
				width(false)
				if len(st) >= 1 {
					moveTo(0, st[0])
				}
				st = st[:0]
			case 5: // rlineto
				for k := 0; k+1 < len(st); k += 2 {
					lineTo(st[k], st[k+1])
				}
				st = st[:0]
			case 6, 7: // hlineto vlineto
				h := b0 == 6
				for k := 0; k < len(st); k++ {
					if h {
						lineTo(st[k], 0)
					} else {
						lineTo(0, st[k])
					}
					h = !h
				}
				st = st[:0]
			case 8: // rrcurveto
				for k := 0; k+5 < len(st); k += 6 {
					curveTo(st[k], st[k+1], st[k+2], st[k+3], st[k+4], st[k+5])
				}
				st = st[:0]
			case 24: // rcurveline
				k := 0
				for ; k+5 < len(st)-2; k += 6 {
					curveTo(st[k], st[k+1], st[k+2], st[k+3], st[k+4], st[k+5])
				}
				if k+1 < len(st) {
					lineTo(st[k], st[k+1])
				}
				st = st[:0]
			case 25: // rlinecurve
				k := 0
				for ; k+1 < len(st)-6; k += 2 {
					lineTo(st[k], st[k+1])
				}
				if k+5 < len(st) {
					curveTo(st[k], st[k+1], st[k+2], st[k+3], st[k+4], st[k+5])
				}
				st = st[:0]
			case 26: // vvcurveto
				k := 0
				dx1 := 0.0
				if len(st)%2 == 1 {
					dx1 = st[0]
					k = 1
				}
				for ; k+3 < len(st); k += 4 {
					curveTo(dx1, st[k], st[k+1], st[k+2], 0, st[k+3])
					dx1 = 0
				}
				st = st[:0]
			case 27: // hhcurveto
				k := 0
				dy1 := 0.0
				if len(st)%2 == 1 {
					dy1 = st[0]
					k = 1
				}
				for ; k+3 < len(st); k += 4 {
					curveTo(st[k], dy1, st[k+1], st[k+2], st[k+3], 0)
					dy1 = 0
				}
				st = st[:0]
			case 30, 31: // vhcurveto hvcurveto
				h := b0 == 31
				for k := 0; k+3 < len(st); k += 4 {
					last := 0.0
					if k+5 == len(st) {
						last = st[k+4]
					}
					if h {
						curveTo(st[k], 0, st[k+1], st[k+2], last, st[k+3])
					} else {
						curveTo(0, st[k], st[k+1], st[k+2], st[k+3], last)
					}
					h = !h
				}
				st = st[:0]
			case 10, 29: // callsubr callgsubr
				if len(st) == 0 {
					return
				}
				list := subrs
				if b0 == 29 {
					list = c.gsubrs
				}
				n := int(st[len(st)-1]) + subrBias(len(list))
				st = st[:len(st)-1]
				if n >= 0 && n < len(list) {
					run(list[n])
				}
			case 11: // return
				return
			case 14: // endchar
				width(true)
				closePath()
				finished = true
				return
			case 12:
				if i >= len(cs) {
					return
				}
				e := cs[i]
				i++
				s := st
				switch e {
				case 35: // flex
					if len(s) >= 12 {
						curveTo(s[0], s[1], s[2], s[3], s[4], s[5])
						curveTo(s[6], s[7], s[8], s[9], s[10], s[11])
					}
				case 34: // hflex
					if len(s) >= 7 {
						curveTo(s[0], 0, s[1], s[2], s[3], 0)
						curveTo(s[4], 0, s[5], -s[2], s[6], 0)
					}
				case 36: // hflex1
					if len(s) >= 9 {
						curveTo(s[0], s[1], s[2], s[3], s[4], 0)
						curveTo(s[5], 0, s[6], s[7], s[8], -(s[1] + s[3] + s[7]))
					}
				case 37: // flex1
					if len(s) >= 11 {
						dx := s[0] + s[2] + s[4] + s[6] + s[8]
						dy := s[1] + s[3] + s[5] + s[7] + s[9]
						curveTo(s[0], s[1], s[2], s[3], s[4], s[5])
						if math.Abs(dx) > math.Abs(dy) {
							curveTo(s[6], s[7], s[8], s[9], s[10], -dy)
						} else {
							curveTo(s[6], s[7], s[8], s[9], -dx, s[10])
						}
					}
				}
				st = st[:0]
			default:
				st = st[:0]
			}
		}
	}
	run(c.charStrings[g])
	if open {
		closePath()
	}
	return ct
}
