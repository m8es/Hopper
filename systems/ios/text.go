package ios

import "math"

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
	mk := func(m *Machine) { m.Ret(o.alloc(placeholder.cls)) }
	for _, n := range []string{"_CTParagraphStyleCreate", "_CTFramesetterCreateWithAttributedString", "_CTLineCreateWithAttributedString",
		"_CTTypesetterCreateWithAttributedString", "_CTFramesetterCreateFrame", "_CTRunDelegateCreate"} {
		reg(n, mk)
	}
	for _, n := range []string{"_CTFrameDraw", "_CTLineDraw", "_CTRunDraw"} {
		reg(n, func(m *Machine) {})
	}
	reg("_CTFrameGetLines", func(m *Machine) { m.Ret(auto(o.newArray(nil, false))) })
	reg("_CTLineGetGlyphRuns", m.importFn("_CTFrameGetLines"))
	reg("_CTFrameGetLineOrigins", func(m *Machine) {})
	reg("_CTFramesetterSuggestFrameSizeWithConstraints", func(m *Machine) {
		// (result*, framesetter, CFRange{loc,len}, attrs, CGSize constraints, CFRange* fit)
		p := m.Arg(0)
		m.setF32(p, m.ArgF(5))
		m.setF32(p+4, m.ArgF(6))
		m.Ret(p)
	})
	reg("_CTLineGetTypographicBounds", func(m *Machine) { m.RetD(0) })
	reg("_CTLineGetStringRange", func(m *Machine) { m.Ret64(0) })
	reg("_CTLineGetStringIndexForPosition", func(m *Machine) { m.Ret(0) })
	reg("_CTLineGetOffsetForStringIndex", func(m *Machine) { m.RetD(0) })
	reg("_CTFrameGetVisibleStringRange", func(m *Machine) { m.Ret64(0) })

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
