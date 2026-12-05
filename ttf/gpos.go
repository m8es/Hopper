package ttf

// Pair kerning from the GPOS table's "kern" feature (pair adjustment
// lookups, formats 1 and 2, also through extension lookups): OpenType
// fonts keep their kerning here rather than in a kern table. Only the
// first glyph's x advance change is used, which is what horizontal text
// needs.

import "sort"

type pairSub struct {
	b   []byte // the subtable
	cov []byte // coverage table
	fmt int
	vf1 int
	vf2 int
}

func coverageIndex(c []byte, g int) int {
	switch u16(c, 0) {
	case 1:
		n := u16(c, 2)
		i := sort.Search(n, func(i int) bool { return u16(c, 4+2*i) >= g })
		if i < n && u16(c, 4+2*i) == g {
			return i
		}
	case 2:
		n := u16(c, 2)
		i := sort.Search(n, func(i int) bool { return u16(c, 4+6*i+2) >= g })
		if i < n {
			r := 4 + 6*i
			if s := u16(c, r); g >= s && g <= u16(c, r+2) {
				return u16(c, r+4) + g - s
			}
		}
	}
	return -1
}

func classOf(cd []byte, g int) int {
	switch u16(cd, 0) {
	case 1:
		start, n := u16(cd, 2), u16(cd, 4)
		if g >= start && g < start+n {
			return u16(cd, 6+2*(g-start))
		}
	case 2:
		n := u16(cd, 2)
		i := sort.Search(n, func(i int) bool { return u16(cd, 4+6*i+2) >= g })
		if i < n {
			r := 4 + 6*i
			if g >= u16(cd, r) && g <= u16(cd, r+2) {
				return u16(cd, r+4)
			}
		}
	}
	return 0
}

func bits(v int) int {
	n := 0
	for ; v != 0; v &= v - 1 {
		n++
	}
	return n
}

// xAdvance reads the XAdvance field of a value record with format vf.
func xAdvance(b []byte, o, vf int) int {
	if vf&4 == 0 {
		return 0
	}
	return i16(b, o+2*bits(vf&3))
}

func (f *Font) parseGPOS() {
	g := f.tables["GPOS"]
	if len(g) < 10 {
		return
	}
	defer func() { recover() }()
	fl, ll := u16(g, 6), u16(g, 8)
	want := map[int]bool{}
	for i, n := 0, u16(g, fl); i < n; i++ {
		r := fl + 2 + 6*i
		if string(g[r:r+4]) != "kern" {
			continue
		}
		ft := fl + u16(g, r+4)
		for k, m := 0, u16(g, ft+2); k < m; k++ {
			want[u16(g, ft+4+2*k)] = true
		}
	}
	for li := 0; li < u16(g, ll); li++ {
		if !want[li] {
			continue
		}
		lt := ll + u16(g, ll+2+2*li)
		typ, ns := u16(g, lt), u16(g, lt+4)
		for s := 0; s < ns; s++ {
			st := lt + u16(g, lt+6+2*s)
			sub := g[st:]
			if typ == 9 { // extension
				if u16(sub, 2) != 2 {
					continue
				}
				sub = sub[u32(sub, 4):]
			} else if typ != 2 {
				continue
			}
			p := pairSub{b: sub, cov: sub[u16(sub, 2):], fmt: u16(sub, 0), vf1: u16(sub, 4), vf2: u16(sub, 6)}
			if p.fmt == 1 || p.fmt == 2 {
				f.pairs = append(f.pairs, p)
			}
		}
	}
}

// gposKern is the x advance change for glyph a followed by b, in font
// units, from the first subtable that covers the pair.
func (f *Font) gposKern(a, b int) (int, bool) {
	for _, p := range f.pairs {
		ci := coverageIndex(p.cov, a)
		if ci < 0 {
			continue
		}
		s := p.b
		r1, r2 := 2*bits(p.vf1), 2*bits(p.vf2)
		switch p.fmt {
		case 1:
			if ci >= u16(s, 8) {
				continue
			}
			ps := u16(s, 10+2*ci)
			n := u16(s, ps)
			rec := 2 + r1 + r2
			i := sort.Search(n, func(i int) bool { return u16(s, ps+2+i*rec) >= b })
			if i < n && u16(s, ps+2+i*rec) == b {
				return xAdvance(s, ps+2+i*rec+2, p.vf1), true
			}
		case 2:
			c1 := classOf(s[u16(s, 8):], a)
			c2 := classOf(s[u16(s, 10):], b)
			n1, n2 := u16(s, 12), u16(s, 14)
			if c1 >= n1 || c2 >= n2 {
				continue
			}
			o := 16 + (c1*n2+c2)*(r1+r2)
			return xAdvance(s, o, p.vf1), true
		}
	}
	return 0, false
}
