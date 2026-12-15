package ios

import (
	"math"
	"strings"
)

// Attributed strings, CATextLayer and the Core Text calls apps make while
// setting text up. The text and its attributes are kept; drawing text
// needs fonts, which come later.

type attrRun struct {
	start, n int
	attrs    uint32 // NSDictionary
}

type attrString struct {
	str     uint32 // NSMutableString holding the characters
	runs    []attrRun
	mutable bool
}

type textLayerState struct {
	str, font, color uint32
	size             float32
	wrapped          bool
	align            uint32
}

func init() { extraRegistrations = append(extraRegistrations, registerText) }

func registerText(m *Machine) {
	o := m.objc
	auto := o.autorelease
	as := o.defineHost("NSAttributedString", "NSObject", 4)
	mas := o.defineHost("NSMutableAttributedString", "NSAttributedString", 4)
	get := func(self uint32) *attrString {
		if a, ok := o.state[self].(*attrString); ok {
			return a
		}
		a := &attrString{str: o.newStringU(nil, true)}
		o.state[self] = a
		return a
	}
	length := func(a *attrString) int { return len(o.strU(a.str)) }
	initWith := func(self, s, attrs uint32) {
		a := get(self)
		a.mutable = o.isKind(self, mas.cls)
		if st, ok := o.state[a.str].(*nsString); ok {
			st.u = append([]uint16(nil), o.strU(s)...)
		}
		a.runs = nil
		if attrs != 0 {
			a.runs = []attrRun{{0, length(a), o.retain(attrs)}}
		}
	}
	as.inst["initWithString:"] = func(m *Machine, self, sel uint32) { initWith(self, m.Arg(2), 0); m.Ret(self) }
	as.inst["initWithString:attributes:"] = func(m *Machine, self, sel uint32) { initWith(self, m.Arg(2), m.Arg(3)); m.Ret(self) }
	as.inst["initWithAttributedString:"] = func(m *Machine, self, sel uint32) {
		src := get(m.Arg(2))
		initWith(self, src.str, 0)
		a := get(self)
		for _, r := range src.runs {
			a.runs = append(a.runs, attrRun{r.start, r.n, o.retain(r.attrs)})
		}
		m.Ret(self)
	}
	as.inst["init"] = func(m *Machine, self, sel uint32) { initWith(self, 0, 0); m.Ret(self) }
	as.inst["string"] = func(m *Machine, self, sel uint32) { m.Ret(get(self).str) }
	as.inst["mutableString"] = as.inst["string"]
	as.inst["length"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(length(get(self)))) }
	as.inst["copy"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(as.cls)
		o.msgSend(p, "initWithAttributedString:", self)
		m.Ret(p)
	}
	as.inst["mutableCopy"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(mas.cls)
		o.msgSend(p, "initWithAttributedString:", self)
		m.Ret(p)
	}
	at := func(a *attrString, i int) (uint32, int, int) {
		for _, r := range a.runs {
			if i >= r.start && i < r.start+r.n {
				return r.attrs, r.start, r.n
			}
		}
		return 0, 0, length(a)
	}
	as.inst["attributesAtIndex:effectiveRange:"] = func(m *Machine, self, sel uint32) {
		d, s, n := at(get(self), int(m.Arg(2)))
		if p := m.Arg(3); p != 0 {
			m.w32(p, uint32(s))
			m.w32(p+4, uint32(n))
		}
		if d == 0 {
			d, _ = o.newDict(false)
			d = auto(d)
		}
		m.Ret(d)
	}
	as.inst["attribute:atIndex:effectiveRange:"] = func(m *Machine, self, sel uint32) {
		d, s, n := at(get(self), int(m.Arg(3)))
		if p := m.Arg(4); p != 0 {
			m.w32(p, uint32(s))
			m.w32(p+4, uint32(n))
		}
		if d == 0 {
			m.Ret(0)
			return
		}
		m.Ret(o.dictGet(d, m.Arg(2)))
	}
	as.inst["attributedSubstringFromRange:"] = func(m *Machine, self, sel uint32) {
		a := get(self)
		u := o.strU(a.str)
		s, n := int(m.Arg(2)), int(m.Arg(3))
		if s > len(u) {
			s = len(u)
		}
		if s+n > len(u) {
			n = len(u) - s
		}
		p := o.alloc(as.cls)
		initWith(p, o.newStringU(append([]uint16(nil), u[s:s+n]...), false), 0)
		m.Ret(auto(p))
	}
	as.inst["isEqualToAttributedString:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(string(utf16Bytes(o.strU(get(self).str))) == string(utf16Bytes(o.strU(get(m.Arg(2)).str)))))
	}
	as.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if a, ok := o.state[self].(*attrString); ok {
			o.release(a.str)
			for _, r := range a.runs {
				o.release(r.attrs)
			}
		}
		delete(o.state, self)
		m.free(self)
	}
	// mutation: attributes are stored per run; setting attributes on a
	// range replaces the runs it covers
	setRange := func(a *attrString, s, n int, attrs uint32) {
		var out []attrRun
		for _, r := range a.runs {
			if r.start+r.n <= s || r.start >= s+n {
				out = append(out, r)
				continue
			}
			if r.start < s {
				out = append(out, attrRun{r.start, s - r.start, o.retain(r.attrs)})
			}
			if r.start+r.n > s+n {
				out = append(out, attrRun{s + n, r.start + r.n - (s + n), o.retain(r.attrs)})
			}
			o.release(r.attrs)
		}
		if attrs != 0 && n > 0 {
			out = append(out, attrRun{s, n, o.retain(attrs)})
		}
		a.runs = out
	}
	merged := func(a *attrString, s int, extra func(d *nsDict)) uint32 {
		base, _, _ := at(a, s)
		p, d := o.newDict(true)
		if base != 0 {
			for _, k := range o.dict(base).keys {
				o.dictSet(d, k, o.dictGet(base, k))
			}
		}
		extra(d)
		return auto(p)
	}
	mas.inst["setAttributes:range:"] = func(m *Machine, self, sel uint32) {
		setRange(get(self), int(m.Arg(3)), int(m.Arg(4)), m.Arg(2))
	}
	mas.inst["addAttribute:value:range:"] = func(m *Machine, self, sel uint32) {
		a := get(self)
		k, v, s, n := m.Arg(2), m.Arg(3), int(m.Arg(4)), int(m.Arg(5))
		setRange(a, s, n, merged(a, s, func(d *nsDict) { o.dictSet(d, k, v) }))
	}
	mas.inst["addAttributes:range:"] = func(m *Machine, self, sel uint32) {
		a := get(self)
		add, s, n := m.Arg(2), int(m.Arg(3)), int(m.Arg(4))
		setRange(a, s, n, merged(a, s, func(d *nsDict) {
			for _, k := range o.dict(add).keys {
				o.dictSet(d, k, o.dictGet(add, k))
			}
		}))
	}
	mas.inst["removeAttribute:range:"] = func(m *Machine, self, sel uint32) {
		a := get(self)
		k, s, n := m.Arg(2), int(m.Arg(3)), int(m.Arg(4))
		setRange(a, s, n, merged(a, s, func(d *nsDict) { o.dictRemove(d, k) }))
	}
	replace := func(a *attrString, s, n int, u []uint16) {
		st, ok := o.state[a.str].(*nsString)
		if !ok {
			return
		}
		if s > len(st.u) {
			s = len(st.u)
		}
		if s+n > len(st.u) {
			n = len(st.u) - s
		}
		st.u = append(append(append([]uint16(nil), st.u[:s]...), u...), st.u[s+n:]...)
		d := len(u) - n
		for i := range a.runs {
			r := &a.runs[i]
			if r.start >= s+n {
				r.start += d
			} else if r.start+r.n > s {
				r.n += d
				if r.n < 0 {
					r.n = 0
				}
			}
		}
	}
	mas.inst["replaceCharactersInRange:withString:"] = func(m *Machine, self, sel uint32) {
		replace(get(self), int(m.Arg(2)), int(m.Arg(3)), o.strU(m.Arg(4)))
	}
	mas.inst["deleteCharactersInRange:"] = func(m *Machine, self, sel uint32) {
		replace(get(self), int(m.Arg(2)), int(m.Arg(3)), nil)
	}
	mas.inst["appendAttributedString:"] = func(m *Machine, self, sel uint32) {
		a, b := get(self), get(m.Arg(2))
		base := length(a)
		replace(a, base, 0, o.strU(b.str))
		for _, r := range b.runs {
			a.runs = append(a.runs, attrRun{base + r.start, r.n, o.retain(r.attrs)})
		}
	}
	mas.inst["insertAttributedString:atIndex:"] = func(m *Machine, self, sel uint32) {
		a, b := get(self), get(m.Arg(2))
		at := int(m.Arg(3))
		replace(a, at, 0, o.strU(b.str))
		for _, r := range b.runs {
			a.runs = append(a.runs, attrRun{at + r.start, r.n, o.retain(r.attrs)})
		}
	}
	mas.inst["setAttributedString:"] = func(m *Machine, self, sel uint32) {
		a, b := get(self), get(m.Arg(2))
		replace(a, 0, length(a), o.strU(b.str))
		for _, r := range a.runs {
			o.release(r.attrs)
		}
		a.runs = nil
		for _, r := range b.runs {
			a.runs = append(a.runs, attrRun{r.start, r.n, o.retain(r.attrs)})
		}
	}
	mas.inst["replaceCharactersInRange:withAttributedString:"] = func(m *Machine, self, sel uint32) {
		a, b := get(self), get(m.Arg(4))
		s, n := int(m.Arg(2)), int(m.Arg(3))
		setRange(a, s, n, 0)
		replace(a, s, n, o.strU(b.str))
		for _, r := range b.runs {
			a.runs = append(a.runs, attrRun{s + r.start, r.n, o.retain(r.attrs)})
		}
	}
	str := o.hosts["NSString"]
	str.inst["componentsSeparatedByCharactersInSet:"] = func(m *Machine, self, sel uint32) {
		in := o.charSet(m.Arg(2))
		u := o.strU(self)
		var parts []uint32
		st := 0
		for i := 0; i <= len(u); i++ {
			if i == len(u) || in(rune(u[i])) {
				parts = append(parts, auto(o.newStringU(append([]uint16(nil), u[st:i]...), false)))
				st = i + 1
			}
		}
		m.Ret(auto(o.newArray(parts, false)))
	}
	mas.inst["beginEditing"] = func(m *Machine, self, sel uint32) {}
	mas.inst["endEditing"] = func(m *Machine, self, sel uint32) {}

	// Core Text: fonts are UIFonts; other objects are placeholders
	reg := m.Register
	reg("_CTFontCreateWithName", func(m *Machine) {
		f, _ := o.msgSend(o.hosts["UIFont"].cls, "fontWithName:size:", m.Arg(0), m.Arg(1))
		m.Ret(o.retain(f))
	})
	// font descriptors: a name and size; asked for its file (kCTFontURLAttribute)
	// it gives the stand-in system font's
	type fontDesc struct {
		name uint32
		size float32
	}
	descType := o.defineHost("__CTFontDescriptor", "NSObject", 4)
	reg("_CTFontDescriptorCreateWithNameAndSize", func(m *Machine) {
		name, size := m.Arg(0), math.Float32frombits(m.Arg(1))
		d := o.alloc(descType.cls)
		o.state[d] = &fontDesc{name: o.retain(name), size: size}
		m.Ret(d)
	})
	reg("_CTFontDescriptorCopyAttribute", func(m *Machine) {
		d, _ := o.state[m.Arg(0)].(*fontDesc)
		if d == nil {
			m.Ret(0)
			return
		}
		switch a := o.str(m.Arg(1)); {
		case strings.Contains(a, "URL"):
			m.Ret(o.newURL(sysFontPath(o.str(d.name)), true))
		case strings.Contains(a, "Size"):
			m.Ret(o.newNumber(nsNumber{kind: 'f', f: float64(d.size)}))
		case strings.Contains(a, "Name"):
			m.Ret(o.retain(d.name))
		default:
			m.Ret(0)
		}
	})
	reg("_CTFontCreateWithFontDescriptor", func(m *Machine) {
		d, _ := o.state[m.Arg(0)].(*fontDesc)
		if d == nil {
			m.Ret(0)
			return
		}
		size := m.Arg(1)
		if math.Float32frombits(size) == 0 {
			size = math.Float32bits(d.size)
		}
		f, _ := o.msgSend(o.hosts["UIFont"].cls, "fontWithName:size:", d.name, size)
		m.Ret(o.retain(f))
	})
	reg("_CTFontCreateCopyWithAttributes", func(m *Machine) {
		f, _ := o.msgSend(m.Arg(0), "fontWithSize:", m.Arg(1))
		m.Ret(o.retain(f))
	})
	reg("_CTFontGetSize", func(m *Machine) { r, _ := o.msgSend(m.Arg(0), "pointSize"); m.Ret(r) })
	reg("_CTFontGetAscent", func(m *Machine) { r, _ := o.msgSend(m.Arg(0), "ascender"); m.RetD(float64(f32of(r))) })
	reg("_CTFontGetDescent", func(m *Machine) { r, _ := o.msgSend(m.Arg(0), "descender"); m.RetD(-float64(f32of(r))) })
	reg("_CTFontGetLeading", func(m *Machine) { m.RetD(0) })
	reg("_CTFontCopyFamilyName", func(m *Machine) { r, _ := o.msgSend(m.Arg(0), "fontName"); m.Ret(o.retain(r)) })
	reg("_CTFontCopyPostScriptName", m.importFn("_CTFontCopyFamilyName"))
	reg("_CTFontCopyFullName", m.importFn("_CTFontCopyFamilyName"))
	placeholder := o.defineHost("__CTObject", "NSObject", 4)
	newCT := func(state any) uint32 {
		p := o.alloc(placeholder.cls)
		o.state[p] = state
		return p
	}
	type framesetter struct{ as uint32 }
	reg("_CTParagraphStyleCreate", func(m *Machine) {
		ps := &ctParagraph{align: 4, lineHeightMult: 1}
		for i := uint32(0); i < m.Arg(1); i++ {
			e := m.Arg(0) + 12*i
			spec, size, val := m.r32(e), m.r32(e+4), m.r32(e+8)
			if val == 0 {
				continue
			}
			f := func() float32 {
				if size >= 4 {
					return m.f32at(val)
				}
				return 0
			}
			switch spec {
			case 0:
				ps.align = int(m.r8(val))
			case 1:
				ps.firstIndent = f()
			case 2:
				ps.headIndent = f()
			case 6:
				ps.lineBreak = int(m.r8(val))
			case 7:
				if v := f(); v > 0 {
					ps.lineHeightMult = v
				}
			case 8:
				ps.maxLineHeight = f()
			case 9:
				ps.minLineHeight = f()
			case 10, 15:
				ps.lineSpacing = f()
			case 11:
				ps.paraSpacing = f()
			case 12:
				ps.paraBefore = f()
			}
		}
		m.Ret(newCT(ps))
	})
	reg("_CTFramesetterCreateWithAttributedString", func(m *Machine) {
		m.Ret(newCT(&framesetter{as: o.retain(m.Arg(0))}))
	})
	asOf := func(p uint32) *attrString {
		if fs, ok := o.state[p].(*framesetter); ok {
			p = fs.as
		}
		if a, ok := o.state[p].(*attrString); ok {
			return a
		}
		return get(p)
	}
	pathRect := func(p uint32) Rect {
		ps, ok := o.state[p].(*cgPath)
		if !ok || len(ps.subs) == 0 {
			return Rect{}
		}
		x0, y0 := float32(math.Inf(1)), float32(math.Inf(1))
		x1, y1 := -x0, -y0
		for _, sub := range ps.subs {
			for _, q := range sub {
				x0, y0, x1, y1 = min(x0, q.X), min(y0, q.Y), max(x1, q.X), max(y1, q.Y)
			}
		}
		return Rect{x0, y0, x1 - x0, y1 - y0}
	}
	frameOf := func(p uint32) *ctFrame {
		if f, ok := o.state[p].(*ctFrame); ok {
			return f
		}
		return &ctFrame{}
	}
	lineOf := func(p uint32) *ctLine {
		if l, ok := o.state[p].(*ctLine); ok {
			return l
		}
		return &ctLine{}
	}
	lineObj := func(l *ctLine) uint32 {
		if l.obj == 0 {
			l.obj = newCT(l)
			o.refs[l.obj] = 1 << 30
		}
		return l.obj
	}
	// (framesetter, CFRange{loc, len}, path, attributes)
	reg("_CTFramesetterCreateFrame", func(m *Machine) {
		r := pathRect(m.Arg(3))
		m.Ret(newCT(m.ctLayout(asOf(m.Arg(0)), int(m.Arg(1)), int(m.Arg(2)), r)))
	})
	reg("_CTFrameDraw", func(m *Machine) {
		fr, c := frameOf(m.Arg(0)), o.ctx(m.Arg(1))
		if c == nil {
			return
		}
		for _, l := range fr.lines {
			ctDrawLine(c, l, Point{fr.rect.X + l.origin.X, fr.rect.Y + l.origin.Y})
		}
	})
	reg("_CTFrameGetLines", func(m *Machine) {
		fr := frameOf(m.Arg(0))
		var items []uint32
		for _, l := range fr.lines {
			items = append(items, lineObj(l))
		}
		m.Ret(auto(o.newArray(items, false)))
	})
	// (frame, CFRange, CGPoint *origins)
	reg("_CTFrameGetLineOrigins", func(m *Machine) {
		fr := frameOf(m.Arg(0))
		s, n, p := int(m.Arg(1)), int(m.Arg(2)), m.Arg(3)
		if n == 0 {
			n = len(fr.lines) - s
		}
		for i := 0; i < n && s+i < len(fr.lines); i++ {
			if s+i >= 0 {
				m.setF32(p+uint32(8*i), fr.lines[s+i].origin.X)
				m.setF32(p+uint32(8*i)+4, fr.lines[s+i].origin.Y)
			}
		}
	})
	// CFRange results (8 bytes) come back through a buffer in r0, so the
	// object is the second argument
	retRange := func(m *Machine, loc, n int) {
		m.w32(m.Arg(0), uint32(loc))
		m.w32(m.Arg(0)+4, uint32(n))
	}
	reg("_CTFrameGetVisibleStringRange", func(m *Machine) {
		fr := frameOf(m.Arg(1))
		retRange(m, fr.start, fr.n)
	})
	reg("_CTFrameGetStringRange", m.importFn("_CTFrameGetVisibleStringRange"))
	reg("_CTFrameGetPath", func(m *Machine) { m.Ret(0) })
	reg("_CTFramesetterSuggestFrameSizeWithConstraints", func(m *Machine) {
		// (result*, framesetter, CFRange{loc,len}, attrs, CGSize constraints, CFRange* fit)
		p := m.Arg(0)
		cw, chh := m.ArgF(5), m.ArgF(6)
		if cw <= 0 || cw > 1e6 {
			cw = 1e6
		}
		fr := m.ctLayout(asOf(m.Arg(1)), int(m.Arg(2)), int(m.Arg(3)), Rect{0, 0, cw, 1e6})
		var w, h float32
		for _, l := range fr.lines {
			w = max(w, l.width)
			h = max(h, 1e6-l.origin.Y+l.descent)
		}
		if chh > 0 && h > chh {
			h = chh
		}
		m.setF32(p, float32(math.Ceil(float64(w))))
		m.setF32(p+4, float32(math.Ceil(float64(h))))
		if fit := m.r32(m.CPU.R[13] + 8); fit != 0 {
			m.w32(fit, uint32(fr.start))
			m.w32(fit+4, uint32(fr.n))
		}
		m.Ret(p)
	})
	reg("_CTLineCreateWithAttributedString", func(m *Machine) {
		fr := m.ctLayout(asOf(m.Arg(0)), 0, 0, Rect{0, 0, 1e9, 0})
		l := &ctLine{}
		if len(fr.lines) > 0 {
			l = fr.lines[0]
			for _, more := range fr.lines[1:] { // one line, whatever its newlines
				for _, r := range more.runs {
					r.x += l.width
					l.runs = append(l.runs, r)
				}
				l.width += more.width
				l.n += more.n
			}
			l.origin = Point{}
		}
		p := newCT(l)
		l.obj = p
		m.Ret(p)
	})
	reg("_CTLineDraw", func(m *Machine) {
		l, c := lineOf(m.Arg(0)), o.ctx(m.Arg(1))
		if c != nil {
			ctDrawLine(c, l, c.textPos)
		}
	})
	reg("_CTLineGetTypographicBounds", func(m *Machine) {
		l := lineOf(m.Arg(0))
		w, a, d, ld := ctLineBounds(l)
		for i, v := range []float64{a, d, ld} {
			if p := m.Arg(1 + i); p != 0 {
				m.setF32(p, float32(v))
			}
		}
		m.RetD(w)
	})
	// the ink bounds, taken as the typographic box (CGRect returned
	// through r0)
	reg("_CTLineGetImageBounds", func(m *Machine) {
		buf, l := m.Arg(0), lineOf(m.Arg(1))
		w, a, d, _ := ctLineBounds(l)
		for i, v := range []float32{0, float32(-d), float32(w), float32(a + d)} {
			m.setF32(buf+uint32(4*i), v)
		}
	})
	reg("_CTLineGetStringRange", func(m *Machine) {
		l := lineOf(m.Arg(1))
		retRange(m, l.start, l.n)
	})
	reg("_CTLineGetGlyphCount", func(m *Machine) {
		n := 0
		for _, r := range lineOf(m.Arg(0)).runs {
			n += len(r.text)
		}
		m.Ret(uint32(n))
	})
	// CGFloat CTLineGetOffsetForStringIndex(line, index, CGFloat *secondary):
	// CGFloat is a float on armv7, returned in r0
	reg("_CTLineGetOffsetForStringIndex", func(m *Machine) {
		l, idx := lineOf(m.Arg(0)), int(m.Arg(1))
		var x float32
		for _, r := range l.runs {
			if idx >= r.start && idx < r.start+r.n {
				x = r.offset(idx)
				break
			}
			if idx >= r.start+r.n {
				x = r.x + r.w
			}
		}
		if p := m.Arg(2); p != 0 {
			m.setF32(p, x)
		}
		m.RetF(x)
	})
	reg("_CTLineGetStringIndexForPosition", func(m *Machine) {
		// the point is a CGPoint passed by value: x in r1, y in r2
		l, x := lineOf(m.Arg(0)), m.ArgF(1)
		idx := l.start
		for _, r := range l.runs {
			if x >= r.x && x < r.x+r.w {
				idx = r.start
				for k, a := range r.adv {
					if x < r.offset(r.start+k)+a/2 {
						break
					}
					idx = r.start + k + 1
				}
				break
			}
			if x >= r.x+r.w {
				idx = r.start + r.n
			}
		}
		m.Ret(uint32(idx))
	})
	reg("_CTLineGetGlyphRuns", func(m *Machine) {
		l := lineOf(m.Arg(0))
		if l.runObjs == nil {
			for _, r := range l.runs {
				p := newCT(r)
				o.refs[p] = 1 << 30
				l.runObjs = append(l.runObjs, p)
			}
		}
		m.Ret(auto(o.newArray(l.runObjs, false)))
	})
	runOf := func(p uint32) *ctRun {
		if r, ok := o.state[p].(*ctRun); ok {
			return r
		}
		return &ctRun{}
	}
	reg("_CTRunGetAttributes", func(m *Machine) {
		r := runOf(m.Arg(0))
		if r.st.attrs == 0 {
			d, _ := o.newDict(false)
			m.Ret(auto(d))
			return
		}
		m.Ret(r.st.attrs)
	})
	reg("_CTRunGetStringRange", func(m *Machine) {
		r := runOf(m.Arg(1))
		retRange(m, r.start, r.n)
	})
	reg("_CTRunGetGlyphCount", func(m *Machine) { m.Ret(uint32(len(runOf(m.Arg(0)).text))) })
	// double CTRunGetTypographicBounds(run, CFRange (r1, r2), *ascent, *descent, *leading)
	reg("_CTRunGetTypographicBounds", func(m *Machine) {
		r := runOf(m.Arg(0))
		vals := []float32{r.st.fc.ascender(r.st.size), -r.st.fc.descender(r.st.size), 0}
		for i, v := range vals {
			if p := m.Arg(3 + i); p != 0 {
				m.setF32(p, v)
			}
		}
		m.RetD(float64(r.glyphSpan(int(m.Arg(1)), int(m.Arg(2)))))
	})
	// CGRect CTRunGetImageBounds(run, context, CFRange): the rect is returned
	// through r0, so the run is r1 and the range r3 and the stack
	reg("_CTRunGetImageBounds", func(m *Machine) {
		buf, r := m.Arg(0), runOf(m.Arg(1))
		loc, n := int(m.Arg(3)), int(m.Arg(4))
		a, d := r.st.fc.ascender(r.st.size), -r.st.fc.descender(r.st.size)
		x := r.x
		for k := 0; k < loc && k < len(r.gadv); k++ {
			x += r.gadv[k]
		}
		for i, v := range []float32{x, -d, r.glyphSpan(loc, n), a + d} {
			m.setF32(buf+uint32(4*i), v)
		}
	})
	// glyph positions and advances, as guest arrays of CGPoint/CGSize that
	// live as long as the run
	glyphArrays := func(m *Machine, r *ctRun) {
		if r.glyphX != 0 || len(r.gadv) == 0 {
			return
		}
		n := uint32(len(r.gadv))
		r.glyphX, r.glyphAdv = m.malloc(8*n), m.malloc(8*n)
		x := r.x
		for i, a := range r.gadv {
			m.setF32(r.glyphX+uint32(8*i), x)
			m.setF32(r.glyphX+uint32(8*i)+4, 0)
			m.setF32(r.glyphAdv+uint32(8*i), a)
			m.setF32(r.glyphAdv+uint32(8*i)+4, 0)
			x += a
		}
	}
	reg("_CTRunGetPositionsPtr", func(m *Machine) {
		r := runOf(m.Arg(0))
		glyphArrays(m, r)
		m.Ret(r.glyphX)
	})
	reg("_CTRunGetAdvancesPtr", func(m *Machine) {
		r := runOf(m.Arg(0))
		glyphArrays(m, r)
		m.Ret(r.glyphAdv)
	})
	// CTRunGetPositions(run, CFRange (r1, r2), CGPoint *buffer); same for advances
	copyGlyphs := func(src func(r *ctRun) uint32) HostFunc {
		return func(m *Machine) {
			r := runOf(m.Arg(0))
			glyphArrays(m, r)
			loc, n := int(m.Arg(1)), int(m.Arg(2))
			if n <= 0 {
				n = len(r.gadv) - loc
			}
			if loc < 0 || n <= 0 || loc+n > len(r.gadv) || m.Arg(3) == 0 {
				return
			}
			copy(m.bytes(m.Arg(3), uint32(8*n)), m.bytes(src(r)+uint32(8*loc), uint32(8*n)))
		}
	}
	reg("_CTRunGetPositions", copyGlyphs(func(r *ctRun) uint32 { return r.glyphX }))
	reg("_CTRunGetAdvances", copyGlyphs(func(r *ctRun) uint32 { return r.glyphAdv }))
	reg("_CTRunGetStringIndicesPtr", func(m *Machine) { m.Ret(0) })
	reg("_CTRunDraw", func(m *Machine) {
		r, c := runOf(m.Arg(0)), o.ctx(m.Arg(1))
		if c != nil && len(r.text) > 0 {
			drawRunes(c, r.st.fc, r.st.size, r.text, Point{c.textPos.X + r.x, c.textPos.Y}, r.st.color)
		}
	})
	for _, n := range []string{"_CTTypesetterCreateWithAttributedString", "_CTRunDelegateCreate"} {
		reg(n, func(m *Machine) { m.Ret(newCT(nil)) })
	}

	// CALayer names and CATextLayer
	cal := o.hosts["CALayer"]
	cal.inst["name"] = func(m *Machine, self, sel uint32) { m.Ret(o.layerOf(self).name) }
	cal.inst["setName:"] = func(m *Machine, self, sel uint32) {
		l := o.layerOf(self)
		v, _ := o.msgSend(m.Arg(2), "copy")
		o.release(l.name)
		l.name = v
	}
	tl := o.hosts["CATextLayer"]
	tst := func(self uint32) *textLayerState {
		key := self + 2 // beside the layer's own state
		if t, ok := o.state[key].(*textLayerState); ok {
			return t
		}
		t := &textLayerState{size: 36, wrapped: false}
		o.state[key] = t
		return t
	}
	setObj := func(field func(t *textLayerState) *uint32) Method {
		return func(m *Machine, self, sel uint32) {
			p := field(tst(self))
			o.retain(m.Arg(2))
			o.release(*p)
			*p = m.Arg(2)
			o.layerOf(self).needsDraw = true
		}
	}
	getObj := func(field func(t *textLayerState) *uint32) Method {
		return func(m *Machine, self, sel uint32) { m.Ret(*field(tst(self))) }
	}
	strF := func(t *textLayerState) *uint32 { return &t.str }
	fontF := func(t *textLayerState) *uint32 { return &t.font }
	colF := func(t *textLayerState) *uint32 { return &t.color }
	tl.inst["setString:"], tl.inst["string"] = setObj(strF), getObj(strF)
	tl.inst["setFont:"], tl.inst["font"] = setObj(fontF), getObj(fontF)
	tl.inst["setForegroundColor:"], tl.inst["foregroundColor"] = setObj(colF), getObj(colF)
	tl.inst["setFontSize:"] = func(m *Machine, self, sel uint32) { tst(self).size = m.ArgF(2) }
	tl.inst["fontSize"] = func(m *Machine, self, sel uint32) { m.RetF(tst(self).size) }
	tl.inst["setWrapped:"] = func(m *Machine, self, sel uint32) { tst(self).wrapped = m.Arg(2)&255 != 0 }
	tl.inst["isWrapped"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(tst(self).wrapped)) }
	tl.inst["wrapped"] = tl.inst["isWrapped"]
	tl.inst["setAlignmentMode:"] = func(m *Machine, self, sel uint32) {}
	tl.inst["setTruncationMode:"] = func(m *Machine, self, sel uint32) {}
	tl.inst["alignmentMode"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
}

func f32of(w uint32) float32 { return math.Float32frombits(w) }

func utf16Bytes(u []uint16) []byte {
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return b
}
