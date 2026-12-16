package ios

import (
	"math"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

func registerStrings(m *Machine, str *hostClass) {
	o := m.objc
	newAuto := func(s string) uint32 { return o.autorelease(o.newString(s)) }
	retStr := func(m *Machine, s string) { m.Ret(newAuto(s)) }
	ms := o.hosts["NSMutableString"]
	// creating
	str.class["string"] = func(m *Machine, self, sel uint32) { m.Ret(o.autorelease(o.newStringU(nil, self == ms.cls))) }
	str.class["stringWithString:"] = func(m *Machine, self, sel uint32) {
		m.Ret(o.autorelease(o.newStringU(o.strU(m.Arg(2)), self == ms.cls)))
	}
	str.class["stringWithUTF8String:"] = func(m *Machine, self, sel uint32) {
		if m.Arg(2) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(o.autorelease(o.newStringU(utf16.Encode([]rune(m.cstring(m.Arg(2)))), self == ms.cls)))
	}
	str.class["stringWithCString:"] = str.class["stringWithUTF8String:"]
	str.class["stringWithCString:encoding:"] = str.class["stringWithUTF8String:"]
	str.class["stringWithFormat:"] = func(m *Machine, self, sel uint32) {
		s := m.cformat(o.str(m.Arg(2)), &varargs{m: m, idx: 3}, true)
		m.Ret(o.autorelease(o.newStringU(utf16.Encode([]rune(s)), self == ms.cls)))
	}
	str.class["stringWithCapacity:"] = func(m *Machine, self, sel uint32) { m.Ret(o.autorelease(o.newStringU(nil, true))) }
	str.class["stringWithContentsOfFile:encoding:error:"] = func(m *Machine, self, sel uint32) {
		b, err := m.readGuestFile(o.str(m.Arg(2)))
		if err != nil {
			m.Ret(0)
			return
		}
		retStr(m, string(b))
	}
	str.class["stringWithContentsOfFile:"] = str.class["stringWithContentsOfFile:encoding:error:"]
	str.class["stringWithContentsOfFile:usedEncoding:error:"] = str.class["stringWithContentsOfFile:encoding:error:"]
	str.class["stringWithCharacters:length:"] = func(m *Machine, self, sel uint32) {
		p, n := m.Arg(2), m.Arg(3)
		u := make([]uint16, n)
		for i := range u {
			u[i] = m.r16(p + uint32(i)*2)
		}
		m.Ret(o.autorelease(o.newStringU(u, self == ms.cls)))
	}
	set := func(self uint32, u []uint16) uint32 {
		mut := o.isKind(self, ms.cls) && o.isa(self) != o.hosts["__NSCFString"].cls || o.isa(self) == ms.cls
		// alloc'd from NSString/NSMutableString: become a host string
		o.state[self] = &nsString{u: append([]uint16(nil), u...), mutable: mut}
		if h := o.hostByCl[o.isa(self)]; h != nil && (h.name == "NSString" || h.name == "NSMutableString") {
			m.w32(self, o.hosts["__NSCFString"].cls)
		}
		return self
	}
	str.inst["init"] = func(m *Machine, self, sel uint32) { m.Ret(set(self, nil)) }
	str.inst["initWithString:"] = func(m *Machine, self, sel uint32) { m.Ret(set(self, o.strU(m.Arg(2)))) }
	str.inst["initWithUTF8String:"] = func(m *Machine, self, sel uint32) {
		m.Ret(set(self, utf16.Encode([]rune(m.cstring(m.Arg(2))))))
	}
	str.inst["initWithCString:encoding:"] = str.inst["initWithUTF8String:"]
	str.inst["initWithFormat:"] = func(m *Machine, self, sel uint32) {
		s := m.cformat(o.str(m.Arg(2)), &varargs{m: m, idx: 3}, true)
		m.Ret(set(self, utf16.Encode([]rune(s))))
	}
	str.inst["initWithFormat:arguments:"] = func(m *Machine, self, sel uint32) {
		s := m.cformat(o.str(m.Arg(2)), &varargs{m: m, va: m.Arg(3)}, true)
		m.Ret(set(self, utf16.Encode([]rune(s))))
	}
	str.inst["initWithCapacity:"] = func(m *Machine, self, sel uint32) { m.Ret(set(self, nil)) }
	str.inst["initWithData:encoding:"] = func(m *Machine, self, sel uint32) {
		m.Ret(set(self, utf16.Encode([]rune(string(o.dataBytes(m.Arg(2)))))))
	}
	str.inst["initWithBytes:length:encoding:"] = func(m *Machine, self, sel uint32) {
		b := m.bytes(m.Arg(2), m.Arg(3))
		if m.Arg(4) == 10 || m.Arg(4) == 0x90000100 { // UTF-16
			u := make([]uint16, len(b)/2)
			for i := range u {
				u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
			}
			m.Ret(set(self, u))
			return
		}
		m.Ret(set(self, utf16.Encode([]rune(string(b)))))
	}
	str.inst["initWithContentsOfFile:encoding:error:"] = func(m *Machine, self, sel uint32) {
		b, err := m.readGuestFile(o.str(m.Arg(2)))
		if err != nil {
			m.Ret(0)
			return
		}
		m.Ret(set(self, utf16.Encode([]rune(string(b)))))
	}
	str.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if s, ok := o.state[self].(*nsString); ok && s.cstr != 0 {
			m.free(s.cstr)
		}
		delete(o.state, self)
		m.free(self)
	}
	// reading
	str.inst["length"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(len(o.strU(self)))) }
	str.inst["characterAtIndex:"] = func(m *Machine, self, sel uint32) {
		u := o.strU(self)
		if i := m.Arg(2); i < uint32(len(u)) {
			m.Ret(uint32(u[i]))
			return
		}
		m.stop("characterAtIndex: past the end of a string")
	}
	str.inst["getCharacters:range:"] = func(m *Machine, self, sel uint32) {
		u := o.strU(self)
		buf, loc, n := m.Arg(2), m.Arg(3), m.Arg(4)
		for i := uint32(0); i < n && loc+i < uint32(len(u)); i++ {
			m.w16(buf+2*i, u[loc+i])
		}
	}
	str.inst["getCharacters:"] = func(m *Machine, self, sel uint32) {
		for i, c := range o.strU(self) {
			m.w16(m.Arg(2)+uint32(2*i), c)
		}
	}
	utf8 := func(m *Machine, self, sel uint32) {
		s := o.str(self)
		if st, ok := o.state[self].(*nsString); ok {
			if st.cstr != 0 {
				m.free(st.cstr)
			}
			st.cstr = m.newCString(s)
			m.Ret(st.cstr)
			return
		}
		// constant strings: the bytes are already in the app (ASCII ones)
		p := m.newCString(s)
		m.Ret(p) // leaks one copy per call; constant strings are rare here
	}
	str.inst["UTF8String"] = utf8
	str.inst["cString"] = utf8
	str.inst["cStringUsingEncoding:"] = utf8
	str.inst["fileSystemRepresentation"] = utf8
	str.inst["getCString:maxLength:encoding:"] = func(m *Machine, self, sel uint32) {
		b := []byte(o.str(self))
		buf, max := m.Arg(2), m.Arg(3)
		if uint32(len(b))+1 > max {
			m.Ret(0)
			return
		}
		copy(m.bytes(buf, uint32(len(b))+1), append(b, 0))
		m.Ret(1)
	}
	str.inst["lengthOfBytesUsingEncoding:"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(len(o.str(self)))) }
	str.inst["maximumLengthOfBytesUsingEncoding:"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(len(o.strU(self)) * 3)) }
	str.inst["description"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	str.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) {
		if s, ok := o.state[self].(*nsString); ok && s.mutable {
			m.Ret(o.newStringU(s.u, false))
			return
		}
		m.Ret(o.retain(self))
	}
	str.inst["mutableCopyWithZone:"] = func(m *Machine, self, sel uint32) { m.Ret(o.newStringU(o.strU(self), true)) }
	str.inst["hash"] = func(m *Machine, self, sel uint32) {
		h := uint32(2166136261)
		for _, c := range o.strU(self) {
			h = (h ^ uint32(c)) * 16777619
		}
		m.Ret(h)
	}
	eq := func(m *Machine, self, sel uint32) {
		other := m.Arg(2)
		if other == 0 || !o.isKindName(other, "NSString") {
			m.Ret(b2w(other == self))
			return
		}
		m.Ret(b2w(o.str(self) == o.str(other)))
	}
	str.inst["isEqual:"] = eq
	str.inst["isEqualToString:"] = eq
	cmp := func(a, b string) uint32 {
		switch {
		case a < b:
			return 0xffffffff
		case a > b:
			return 1
		}
		return 0
	}
	str.inst["compare:"] = func(m *Machine, self, sel uint32) { m.Ret(cmp(o.str(self), o.str(m.Arg(2)))) }
	str.inst["compare:options:"] = func(m *Machine, self, sel uint32) {
		a, b := o.str(self), o.str(m.Arg(2))
		if m.Arg(3)&1 != 0 {
			a, b = strings.ToLower(a), strings.ToLower(b)
		}
		m.Ret(cmp(a, b))
	}
	str.inst["compare:options:range:"] = func(m *Machine, self, sel uint32) { // range: (loc, len) on the stack
		u := o.strU(self)
		lo := min(int(m.Arg(4)), len(u))
		hi := min(lo+int(m.Arg(5)), len(u))
		a, b := string(utf16.Decode(u[lo:hi])), o.str(m.Arg(2))
		if m.Arg(3)&1 != 0 {
			a, b = strings.ToLower(a), strings.ToLower(b)
		}
		m.Ret(cmp(a, b))
	}
	str.inst["caseInsensitiveCompare:"] = func(m *Machine, self, sel uint32) {
		m.Ret(cmp(strings.ToLower(o.str(self)), strings.ToLower(o.str(m.Arg(2)))))
	}
	str.inst["localizedCaseInsensitiveCompare:"] = str.inst["caseInsensitiveCompare:"]
	str.inst["localizedCompare:"] = str.inst["compare:"]
	str.inst["hasPrefix:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(strings.HasPrefix(o.str(self), o.str(m.Arg(2))))) }
	str.inst["hasSuffix:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(strings.HasSuffix(o.str(self), o.str(m.Arg(2))))) }
	// NSRange results come back through the struct buffer
	rangeOf := func(m *Machine, self, needle uint32, opts uint32) {
		h, n := o.strU(self), o.strU(needle)
		hs, ns := string(utf16.Decode(h)), string(utf16.Decode(n))
		if opts&1 != 0 {
			hs, ns = strings.ToLower(hs), strings.ToLower(ns)
		}
		var i int
		if opts&4 != 0 {
			i = strings.LastIndex(hs, ns)
		} else {
			i = strings.Index(hs, ns)
		}
		loc, ln := uint32(0x7fffffff), uint32(0)
		if i >= 0 && len(n) > 0 {
			loc = uint32(len(utf16.Encode([]rune(hs[:i]))))
			ln = uint32(len(n))
		}
		m.retRange(loc, ln)
	}
	str.inst["rangeOfString:"] = func(m *Machine, self, sel uint32) { rangeOf(m, self, m.Arg(2), 0) }
	str.inst["rangeOfString:options:"] = func(m *Machine, self, sel uint32) { rangeOf(m, self, m.Arg(2), m.Arg(3)) }
	str.inst["containsString:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(strings.Contains(o.str(self), o.str(m.Arg(2)))))
	}
	sub := func(u []uint16, a, b uint32) []uint16 {
		if a > uint32(len(u)) {
			a = uint32(len(u))
		}
		if b > uint32(len(u)) {
			b = uint32(len(u))
		}
		if b < a {
			b = a
		}
		return u[a:b]
	}
	str.inst["substringFromIndex:"] = func(m *Machine, self, sel uint32) {
		u := o.strU(self)
		m.Ret(o.autorelease(o.newStringU(sub(u, m.Arg(2), uint32(len(u))), false)))
	}
	str.inst["substringToIndex:"] = func(m *Machine, self, sel uint32) {
		m.Ret(o.autorelease(o.newStringU(sub(o.strU(self), 0, m.Arg(2)), false)))
	}
	str.inst["substringWithRange:"] = func(m *Machine, self, sel uint32) {
		m.Ret(o.autorelease(o.newStringU(sub(o.strU(self), m.Arg(2), m.Arg(2)+m.Arg(3)), false)))
	}
	str.inst["stringByAppendingString:"] = func(m *Machine, self, sel uint32) {
		m.Ret(o.autorelease(o.newStringU(append(append([]uint16(nil), o.strU(self)...), o.strU(m.Arg(2))...), false)))
	}
	str.inst["stringByAppendingFormat:"] = func(m *Machine, self, sel uint32) {
		s := m.cformat(o.str(m.Arg(2)), &varargs{m: m, idx: 3}, true)
		retStr(m, o.str(self)+s)
	}
	str.inst["stringByAppendingPathComponent:"] = func(m *Machine, self, sel uint32) {
		a, b := o.str(self), o.str(m.Arg(2))
		if a == "" {
			retStr(m, b)
			return
		}
		retStr(m, strings.TrimSuffix(a, "/")+"/"+strings.TrimPrefix(b, "/"))
	}
	str.inst["stringByAppendingPathExtension:"] = func(m *Machine, self, sel uint32) {
		retStr(m, o.str(self)+"."+o.str(m.Arg(2)))
	}
	str.inst["stringByDeletingPathExtension"] = func(m *Machine, self, sel uint32) {
		s := o.str(self)
		retStr(m, strings.TrimSuffix(s, path.Ext(s)))
	}
	str.inst["pathExtension"] = func(m *Machine, self, sel uint32) {
		retStr(m, strings.TrimPrefix(path.Ext(o.str(self)), "."))
	}
	str.inst["lastPathComponent"] = func(m *Machine, self, sel uint32) {
		s := strings.TrimSuffix(o.str(self), "/")
		if i := strings.LastIndexByte(s, '/'); i >= 0 {
			s = s[i+1:]
		}
		retStr(m, s)
	}
	str.inst["stringByDeletingLastPathComponent"] = func(m *Machine, self, sel uint32) {
		s := strings.TrimSuffix(o.str(self), "/")
		if i := strings.LastIndexByte(s, '/'); i > 0 {
			retStr(m, s[:i])
		} else if i == 0 {
			retStr(m, "/")
		} else {
			retStr(m, "")
		}
	}
	str.inst["stringByStandardizingPath"] = func(m *Machine, self, sel uint32) { retStr(m, path.Clean(o.str(self))) }
	str.inst["stringByExpandingTildeInPath"] = func(m *Machine, self, sel uint32) {
		retStr(m, strings.Replace(o.str(self), "~", m.homeDir(), 1))
	}
	str.inst["isAbsolutePath"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(strings.HasPrefix(o.str(self), "/"))) }
	str.class["pathWithComponents:"] = func(m *Machine, self, sel uint32) {
		var parts []string
		for _, it := range o.array(m.Arg(2)).items {
			parts = append(parts, o.str(it))
		}
		s := path.Join(parts...)
		if len(parts) > 0 && parts[0] == "/" {
			s = "/" + strings.TrimPrefix(s, "/")
		}
		retStr(m, s)
	}
	str.inst["pathComponents"] = func(m *Machine, self, sel uint32) {
		s := o.str(self)
		var parts []uint32
		if strings.HasPrefix(s, "/") {
			parts = append(parts, newAuto("/"))
		}
		for _, p := range strings.Split(strings.Trim(s, "/"), "/") {
			if p != "" {
				parts = append(parts, newAuto(p))
			}
		}
		m.Ret(o.autorelease(o.newArray(parts, false)))
	}
	str.inst["stringByReplacingOccurrencesOfString:withString:"] = func(m *Machine, self, sel uint32) {
		retStr(m, strings.ReplaceAll(o.str(self), o.str(m.Arg(2)), o.str(m.Arg(3))))
	}
	str.inst["stringByReplacingCharactersInRange:withString:"] = func(m *Machine, self, sel uint32) {
		u := o.strU(self)
		loc, n := int(m.Arg(2)), int(m.Arg(3))
		if loc > len(u) {
			loc = len(u)
		}
		end := min(loc+n, len(u))
		out := append(append(append([]uint16(nil), u[:loc]...), o.strU(m.Arg(4))...), u[end:]...)
		m.Ret(o.autorelease(o.newStringU(out, false)))
	}
	str.inst["stringByReplacingOccurrencesOfString:withString:options:range:"] = str.inst["stringByReplacingOccurrencesOfString:withString:"]
	str.inst["stringByReplacingPercentEscapesUsingEncoding:"] = func(m *Machine, self, sel uint32) {
		s := o.str(self)
		var b []byte
		for i := 0; i < len(s); i++ {
			if s[i] == '%' && i+2 < len(s) {
				if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
					b = append(b, byte(v))
					i += 2
					continue
				}
			}
			b = append(b, s[i])
		}
		retStr(m, string(b))
	}
	str.inst["stringByAddingPercentEscapesUsingEncoding:"] = func(m *Machine, self, sel uint32) {
		var sb strings.Builder
		for _, c := range []byte(o.str(self)) {
			if c <= ' ' || c >= 0x7f || strings.IndexByte("\"%<>[\\]^`{|}#", c) >= 0 {
				sb.WriteString("%" + strings.ToUpper(strconv.FormatUint(uint64(c)|0x100, 16)[1:]))
			} else {
				sb.WriteByte(c)
			}
		}
		retStr(m, sb.String())
	}
	str.inst["componentsSeparatedByString:"] = func(m *Machine, self, sel uint32) {
		var parts []uint32
		for _, p := range strings.Split(o.str(self), o.str(m.Arg(2))) {
			parts = append(parts, newAuto(p))
		}
		m.Ret(o.autorelease(o.newArray(parts, false)))
	}
	str.inst["stringByTrimmingCharactersInSet:"] = func(m *Machine, self, sel uint32) {
		set := o.charSet(m.Arg(2))
		retStr(m, strings.TrimFunc(o.str(self), set))
	}
	str.inst["lowercaseString"] = func(m *Machine, self, sel uint32) { retStr(m, strings.ToLower(o.str(self))) }
	str.inst["uppercaseString"] = func(m *Machine, self, sel uint32) { retStr(m, strings.ToUpper(o.str(self))) }
	str.inst["capitalizedString"] = func(m *Machine, self, sel uint32) { retStr(m, capitalized(o.str(self))) }
	// (the locale changes nothing for these apps)
	str.inst["capitalizedStringWithLocale:"] = str.inst["capitalizedString"]
	str.inst["lowercaseStringWithLocale:"] = str.inst["lowercaseString"]
	str.inst["uppercaseStringWithLocale:"] = str.inst["uppercaseString"]
	num := func(s string) float64 {
		s = strings.TrimSpace(s)
		e := 0
		for e < len(s) && strings.IndexByte("+-0123456789.eE", s[e]) >= 0 {
			e++
		}
		for e > 0 {
			if v, err := strconv.ParseFloat(s[:e], 64); err == nil {
				return v
			}
			e--
		}
		return 0
	}
	str.inst["intValue"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(int32(num(o.str(self))))) }
	str.inst["integerValue"] = str.inst["intValue"]
	str.inst["longLongValue"] = func(m *Machine, self, sel uint32) { m.Ret64(uint64(int64(num(o.str(self))))) }
	str.inst["floatValue"] = func(m *Machine, self, sel uint32) { m.RetF(float32(num(o.str(self)))) }
	str.inst["doubleValue"] = func(m *Machine, self, sel uint32) { m.RetD(num(o.str(self))) }
	str.inst["boolValue"] = func(m *Machine, self, sel uint32) {
		s := strings.TrimLeft(strings.TrimSpace(o.str(self)), "+-0")
		m.Ret(b2w(s != "" && strings.IndexByte("YyTt123456789", s[0]) >= 0))
	}
	str.inst["dataUsingEncoding:"] = func(m *Machine, self, sel uint32) {
		m.Ret(o.autorelease(o.newData([]byte(o.str(self)), false)))
	}
	str.inst["dataUsingEncoding:allowLossyConversion:"] = str.inst["dataUsingEncoding:"]
	str.inst["writeToFile:atomically:encoding:error:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(m.writeGuestFile(o.str(m.Arg(2)), []byte(o.str(self))) == nil))
	}
	str.inst["writeToFile:atomically:"] = str.inst["writeToFile:atomically:encoding:error:"]
	// mutating
	mut := func(self uint32) *nsString {
		s, ok := o.state[self].(*nsString)
		if !ok {
			s = &nsString{mutable: true}
			o.state[self] = s
		}
		return s
	}
	ms.inst["appendString:"] = func(m *Machine, self, sel uint32) {
		s := mut(self)
		s.u = append(s.u, o.strU(m.Arg(2))...)
	}
	ms.inst["appendFormat:"] = func(m *Machine, self, sel uint32) {
		s := mut(self)
		s.u = append(s.u, utf16.Encode([]rune(m.cformat(o.str(m.Arg(2)), &varargs{m: m, idx: 3}, true)))...)
	}
	ms.inst["setString:"] = func(m *Machine, self, sel uint32) { mut(self).u = append([]uint16(nil), o.strU(m.Arg(2))...) }
	ms.inst["insertString:atIndex:"] = func(m *Machine, self, sel uint32) {
		s := mut(self)
		i := min(m.Arg(3), uint32(len(s.u)))
		s.u = append(append(append([]uint16(nil), s.u[:i]...), o.strU(m.Arg(2))...), s.u[i:]...)
	}
	ms.inst["deleteCharactersInRange:"] = func(m *Machine, self, sel uint32) {
		s := mut(self)
		a := min(m.Arg(2), uint32(len(s.u)))
		b := min(a+m.Arg(3), uint32(len(s.u)))
		s.u = append(s.u[:a:a], s.u[b:]...)
	}
	ms.inst["replaceCharactersInRange:withString:"] = func(m *Machine, self, sel uint32) {
		s := mut(self)
		a := min(m.Arg(2), uint32(len(s.u)))
		b := min(a+m.Arg(3), uint32(len(s.u)))
		s.u = append(append(append([]uint16(nil), s.u[:a]...), o.strU(m.Arg(4))...), s.u[b:]...)
	}
	ms.inst["replaceOccurrencesOfString:withString:options:range:"] = func(m *Machine, self, sel uint32) {
		s := mut(self)
		old := string(utf16.Decode(s.u))
		n := strings.Count(old, o.str(m.Arg(2)))
		s.u = utf16.Encode([]rune(strings.ReplaceAll(old, o.str(m.Arg(2)), o.str(m.Arg(3)))))
		m.Ret(uint32(n))
	}
	_ = math.Pi
}

// retRange returns an NSRange through the struct buffer.
func (m *Machine) retRange(loc, n uint32) {
	if m.stretBuf != 0 {
		m.w32(m.stretBuf, loc)
		m.w32(m.stretBuf+4, n)
		return
	}
	m.CPU.R[0], m.CPU.R[1] = loc, n
}

// capitalized is -[NSString capitalizedString]: each word's first letter
// in capitals and the rest in small letters, the spaces and line breaks
// between them kept as they are.
func capitalized(s string) string {
	var b strings.Builder
	start := true
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
			start = true
		case start:
			r, start = unicode.ToTitle(r), false
		default:
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}
