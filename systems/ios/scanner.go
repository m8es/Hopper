package ios

import (
	"math"
	"strconv"
	"unicode"
	"unicode/utf16"
)

// nsScanner is an NSScanner: a string read from scanLocation on, skipping
// the characters to be skipped (white space and new lines unless set)
// before each scan. Strings are compared without regard to case unless
// caseSensitive is set, as on iOS.
type nsScanner struct {
	u        []uint16
	loc      int
	skip     func(rune) bool // nil: skip nothing
	skipObj  uint32          // the NSCharacterSet set by the app (0: the default)
	skipSet  bool            // setCharactersToBeSkipped: was called
	caseSens bool
}

func newScanner(u []uint16) *nsScanner {
	return &nsScanner{u: append([]uint16(nil), u...), skip: unicode.IsSpace}
}

func (s *nsScanner) skipOver() {
	if s.skip == nil {
		return
	}
	for s.loc < len(s.u) && s.skip(rune(s.u[s.loc])) {
		s.loc++
	}
}

// atEnd: only characters to be skipped are left.
func (s *nsScanner) atEnd() bool {
	for i := s.loc; i < len(s.u); i++ {
		if s.skip == nil || !s.skip(rune(s.u[i])) {
			return false
		}
	}
	return true
}

func (s *nsScanner) eq(a, b uint16) bool {
	if a == b {
		return true
	}
	return !s.caseSens && unicode.ToLower(rune(a)) == unicode.ToLower(rune(b))
}

func (s *nsScanner) matchAt(i int, w []uint16) bool {
	if len(w) == 0 || i+len(w) > len(s.u) {
		return false
	}
	for k, c := range w {
		if !s.eq(s.u[i+k], c) {
			return false
		}
	}
	return true
}

// scanString scans w itself; it returns the text as it is in the string.
func (s *nsScanner) scanString(w []uint16) ([]uint16, bool) {
	save := s.loc
	s.skipOver()
	if !s.matchAt(s.loc, w) {
		s.loc = save
		return nil, false
	}
	got := s.u[s.loc : s.loc+len(w)]
	s.loc += len(w)
	return got, true
}

// scanUpToString scans up to w or the end; false if nothing was scanned.
func (s *nsScanner) scanUpToString(w []uint16) ([]uint16, bool) {
	save := s.loc
	s.skipOver()
	start := s.loc
	for s.loc < len(s.u) && !s.matchAt(s.loc, w) {
		s.loc++
	}
	if s.loc == start {
		s.loc = save
		return nil, false
	}
	return s.u[start:s.loc], true
}

// scanSet scans the characters in set (in false: up to the first one).
func (s *nsScanner) scanSet(set func(rune) bool, in bool) ([]uint16, bool) {
	save := s.loc
	s.skipOver()
	start := s.loc
	for s.loc < len(s.u) && set(rune(s.u[s.loc])) == in {
		s.loc++
	}
	if s.loc == start {
		s.loc = save
		return nil, false
	}
	return s.u[start:s.loc], true
}

// scanInt scans a decimal integer, clamped to [lo, hi].
func (s *nsScanner) scanInt(lo, hi int64) (int64, bool) {
	save := s.loc
	s.skipOver()
	i := s.loc
	neg := false
	if i < len(s.u) && (s.u[i] == '-' || s.u[i] == '+') {
		neg = s.u[i] == '-'
		i++
	}
	start := i
	var v int64
	over := false
	for ; i < len(s.u) && s.u[i] >= '0' && s.u[i] <= '9'; i++ {
		if v > (math.MaxInt64-9)/10 {
			over = true
		} else {
			v = v*10 + int64(s.u[i]-'0')
		}
	}
	if i == start {
		s.loc = save
		return 0, false
	}
	s.loc = i
	if neg {
		v = -v
	}
	if over || v > hi {
		if neg {
			return lo, true
		}
		return hi, true
	}
	if v < lo {
		return lo, true
	}
	return v, true
}

// scanHex scans a hexadecimal number, with or without 0x before it.
func (s *nsScanner) scanHex() (uint64, bool) {
	save := s.loc
	s.skipOver()
	i := s.loc
	if i+1 < len(s.u) && s.u[i] == '0' && (s.u[i+1] == 'x' || s.u[i+1] == 'X') && i+2 < len(s.u) && isHex(s.u[i+2]) {
		i += 2
	}
	start := i
	var v uint64
	for ; i < len(s.u) && isHex(s.u[i]); i++ {
		d, _ := strconv.ParseUint(string(rune(s.u[i])), 16, 8)
		if v < 1<<60 {
			v = v<<4 | d
		} else {
			v = math.MaxUint64
		}
	}
	if i == start {
		s.loc = save
		return 0, false
	}
	s.loc = i
	return v, true
}

func isHex(c uint16) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// scanFloat scans a decimal number: [sign] digits [. digits] [e [sign] digits].
func (s *nsScanner) scanFloat() (float64, bool) {
	save := s.loc
	s.skipOver()
	i := s.loc
	digit := func(i int) bool { return i < len(s.u) && s.u[i] >= '0' && s.u[i] <= '9' }
	if i < len(s.u) && (s.u[i] == '-' || s.u[i] == '+') {
		i++
	}
	n := 0
	for ; digit(i); i++ {
		n++
	}
	if i < len(s.u) && s.u[i] == '.' {
		i++
		for ; digit(i); i++ {
			n++
		}
	}
	if n == 0 {
		s.loc = save
		return 0, false
	}
	if i < len(s.u) && (s.u[i] == 'e' || s.u[i] == 'E') {
		j := i + 1
		if j < len(s.u) && (s.u[j] == '-' || s.u[j] == '+') {
			j++
		}
		if digit(j) {
			for i = j; digit(i); i++ {
			}
		}
	}
	text := string(utf16.Decode(s.u[s.loc:i]))
	v, err := strconv.ParseFloat(text, 64)
	if err != nil && v == 0 {
		s.loc = save
		return 0, false
	}
	s.loc = i
	return v, true
}

func registerScanner(m *Machine) {
	o := m.objc
	auto := o.autorelease
	sc := o.defineHost("NSScanner", "NSObject", 4)
	get := func(self uint32) *nsScanner {
		if x, ok := o.state[self].(*nsScanner); ok {
			return x
		}
		x := newScanner(nil)
		o.state[self] = x
		return x
	}
	sc.class["scannerWithString:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(sc.cls)
		o.state[p] = newScanner(o.strU(m.Arg(2)))
		m.Ret(auto(p))
	}
	sc.class["localizedScannerWithString:"] = sc.class["scannerWithString:"]
	sc.inst["initWithString:"] = func(m *Machine, self, sel uint32) {
		o.state[self] = newScanner(o.strU(m.Arg(2)))
		m.Ret(self)
	}
	sc.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if x, ok := o.state[self].(*nsScanner); ok && x.skipObj != 0 {
			o.release(x.skipObj)
		}
		delete(o.state, self)
		delete(o.assoc, self)
		m.free(self)
	}
	sc.inst["string"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newStringU(get(self).u, false))) }
	sc.inst["scanLocation"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(get(self).loc)) }
	sc.inst["setScanLocation:"] = func(m *Machine, self, sel uint32) {
		x := get(self)
		x.loc = min(int(m.Arg(2)), len(x.u))
	}
	sc.inst["isAtEnd"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(get(self).atEnd())) }
	sc.inst["caseSensitive"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(get(self).caseSens)) }
	sc.inst["setCaseSensitive:"] = func(m *Machine, self, sel uint32) { get(self).caseSens = m.Arg(2)&0xff != 0 }
	sc.inst["setCharactersToBeSkipped:"] = func(m *Machine, self, sel uint32) {
		x := get(self)
		if x.skipObj != 0 {
			o.release(x.skipObj)
		}
		x.skipObj, x.skipSet, x.skip = m.Arg(2), true, nil
		if x.skipObj != 0 {
			o.retain(x.skipObj)
			x.skip = o.charSet(x.skipObj)
		}
	}
	sc.inst["charactersToBeSkipped"] = func(m *Machine, self, sel uint32) {
		x := get(self)
		if x.skipSet {
			m.Ret(x.skipObj)
			return
		}
		r, _ := o.msgSend(o.hosts["NSCharacterSet"].cls, "whitespaceAndNewlineCharacterSet")
		m.Ret(r)
	}
	// result writes a scanned string to *into (if not NULL) and returns YES/NO.
	result := func(m *Machine, into uint32, u []uint16, ok bool) {
		if ok && into != 0 {
			m.w32(into, auto(o.newStringU(u, false)))
		}
		m.Ret(b2w(ok))
	}
	sc.inst["scanString:intoString:"] = func(m *Machine, self, sel uint32) {
		u, ok := get(self).scanString(o.strU(m.Arg(2)))
		result(m, m.Arg(3), u, ok)
	}
	sc.inst["scanUpToString:intoString:"] = func(m *Machine, self, sel uint32) {
		u, ok := get(self).scanUpToString(o.strU(m.Arg(2)))
		result(m, m.Arg(3), u, ok)
	}
	sc.inst["scanCharactersFromSet:intoString:"] = func(m *Machine, self, sel uint32) {
		u, ok := get(self).scanSet(o.charSet(m.Arg(2)), true)
		result(m, m.Arg(3), u, ok)
	}
	sc.inst["scanUpToCharactersFromSet:intoString:"] = func(m *Machine, self, sel uint32) {
		u, ok := get(self).scanSet(o.charSet(m.Arg(2)), false)
		result(m, m.Arg(3), u, ok)
	}
	scanInt := func(lo, hi int64, wide bool) func(m *Machine, self, sel uint32) {
		return func(m *Machine, self, sel uint32) {
			v, ok := get(self).scanInt(lo, hi)
			if p := m.Arg(2); ok && p != 0 {
				if wide {
					m.w64(p, uint64(v))
				} else {
					m.w32(p, uint32(v))
				}
			}
			m.Ret(b2w(ok))
		}
	}
	sc.inst["scanInt:"] = scanInt(math.MinInt32, math.MaxInt32, false)
	sc.inst["scanInteger:"] = sc.inst["scanInt:"] // NSInteger is 32-bit on armv7
	sc.inst["scanLongLong:"] = scanInt(math.MinInt64, math.MaxInt64, true)
	sc.inst["scanHexInt:"] = func(m *Machine, self, sel uint32) {
		v, ok := get(self).scanHex()
		if p := m.Arg(2); ok && p != 0 {
			m.w32(p, uint32(min(v, math.MaxUint32)))
		}
		m.Ret(b2w(ok))
	}
	sc.inst["scanHexLongLong:"] = func(m *Machine, self, sel uint32) {
		v, ok := get(self).scanHex()
		if p := m.Arg(2); ok && p != 0 {
			m.w64(p, v)
		}
		m.Ret(b2w(ok))
	}
	sc.inst["scanFloat:"] = func(m *Machine, self, sel uint32) {
		v, ok := get(self).scanFloat()
		if p := m.Arg(2); ok && p != 0 {
			m.w32(p, math.Float32bits(float32(v)))
		}
		m.Ret(b2w(ok))
	}
	sc.inst["scanDouble:"] = func(m *Machine, self, sel uint32) {
		v, ok := get(self).scanFloat()
		if p := m.Arg(2); ok && p != 0 {
			m.w64(p, math.Float64bits(v))
		}
		m.Ret(b2w(ok))
	}
}
