package ios

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf16"
)

// NSObject and NSString: the root of everything else.

// nsString is a host string object's state. Strings are kept as UTF-16, as
// NSString indexes them.
type nsString struct {
	u       []uint16
	mutable bool
	cstr    uint32 // a UTF-8 copy handed to the app, freed with the string
}

func (s *nsString) String() string { return string(utf16.Decode(s.u)) }

func registerFoundationCore(m *Machine) {
	o := m.objc
	obj := o.defineHost("NSObject", "", 4)
	obj.class["alloc"] = func(m *Machine, self, sel uint32) { m.Ret(o.alloc(self)) }
	obj.class["allocWithZone:"] = obj.class["alloc"]
	obj.class["new"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		r, _ := o.msgSend(p, "init")
		m.Ret(r)
	}
	obj.class["class"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	obj.class["superclass"] = func(m *Machine, self, sel uint32) { m.Ret(m.r32(self + clsSuper)) }
	obj.class["initialize"] = func(m *Machine, self, sel uint32) {}
	obj.class["load"] = func(m *Machine, self, sel uint32) {}
	obj.class["instancesRespondToSelector:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(o.respondsTo(self, o.selName(m.Arg(2)))))
	}
	obj.class["isSubclassOfClass:"] = func(m *Machine, self, sel uint32) {
		want := m.Arg(2)
		for c, n := self, 0; c != 0 && n < 100; c, n = m.r32(c+clsSuper), n+1 {
			if c == want {
				m.Ret(1)
				return
			}
		}
		m.Ret(0)
	}
	obj.class["description"] = func(m *Machine, self, sel uint32) {
		m.Ret(o.autorelease(o.newString(o.className(self))))
	}
	obj.inst["init"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	obj.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		delete(o.state, self)
		delete(o.assoc, self)
		m.free(self)
	}
	obj.inst["finalize"] = func(m *Machine, self, sel uint32) {}
	obj.inst["retain"] = func(m *Machine, self, sel uint32) { m.Ret(o.retain(self)) }
	obj.inst["release"] = func(m *Machine, self, sel uint32) { o.release(self) }
	obj.inst["autorelease"] = func(m *Machine, self, sel uint32) { m.Ret(o.autorelease(self)) }
	obj.inst["retainCount"] = func(m *Machine, self, sel uint32) { m.Ret(o.retainCount(self)) }
	obj.inst["class"] = func(m *Machine, self, sel uint32) { m.Ret(o.isa(self)) }
	obj.inst["superclass"] = func(m *Machine, self, sel uint32) { m.Ret(m.r32(o.isa(self) + clsSuper)) }
	obj.inst["self"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	obj.inst["zone"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	obj.inst["hash"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	obj.inst["isEqual:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(self == m.Arg(2))) }
	obj.inst["isKindOfClass:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(o.isKind(self, m.Arg(2)))) }
	obj.inst["isMemberOfClass:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(o.isa(self) == m.Arg(2))) }
	obj.inst["respondsToSelector:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(o.respondsTo(o.isa(self), o.selName(m.Arg(2)))))
	}
	obj.class["respondsToSelector:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(o.respondsTo(o.isa(self), o.selName(m.Arg(2)))))
	}
	obj.inst["conformsToProtocol:"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	obj.class["conformsToProtocol:"] = obj.inst["conformsToProtocol:"]
	obj.inst["description"] = func(m *Machine, self, sel uint32) {
		m.Ret(o.autorelease(o.newString(fmt.Sprintf("<%s: %#x>", o.className(o.isa(self)), self))))
	}
	obj.inst["copy"] = func(m *Machine, self, sel uint32) {
		r, _ := o.msgSend(self, "copyWithZone:", 0)
		m.Ret(r)
	}
	obj.inst["mutableCopy"] = func(m *Machine, self, sel uint32) {
		r, _ := o.msgSend(self, "mutableCopyWithZone:", 0)
		m.Ret(r)
	}
	perform := func(n int) Method {
		return func(m *Machine, self, sel uint32) {
			args := []uint32{}
			for i := 0; i < n; i++ {
				args = append(args, m.Arg(3+i))
			}
			r, _ := o.msgSend(self, o.selName(m.Arg(2)), args...)
			m.Ret(r)
		}
	}
	obj.inst["performSelector:"] = perform(0)
	obj.inst["performSelector:withObject:"] = perform(1)
	obj.inst["performSelector:withObject:withObject:"] = perform(2)
	obj.class["performSelector:"] = perform(0)
	obj.class["performSelector:withObject:"] = perform(1)
	obj.inst["methodForSelector:"] = func(m *Machine, self, sel uint32) {
		im, ok := o.lookup(o.isa(self), o.selName(m.Arg(2)), m.Arg(2))
		if ok && im.guest != 0 {
			m.Ret(im.guest)
			return
		}
		m.Ret(m.stubFor("_objc_msgSend"))
	}
	obj.inst["awakeAfterUsingCoder:"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	// valueForKey: calls the getter; scalar results (by the method's type
	// encoding) come back boxed in NSNumbers, as KVC does
	obj.inst["valueForKey:"] = func(m *Machine, self, sel uint32) {
		key := o.str(m.Arg(2))
		im, ok := o.lookup(o.isa(self), key, o.sel(key))
		if !ok {
			if is := "is" + strings.ToUpper(key[:min(1, len(key))]) + key[min(1, len(key)):]; key != "" {
				if im2, ok2 := o.lookup(o.isa(self), is, o.sel(is)); ok2 {
					key, im, ok = is, im2, true
				}
			}
		}
		// a struct result (a view's frame, a layer's position…) comes back
		// in an NSValue, as KVC does
		var stret uint32
		if ok && im.types != 0 {
			if t := strings.TrimLeft(m.cstring(im.types), "rnNoORV"); strings.HasPrefix(t, "{") {
				stret = objcTypeSize(t)
			}
		} else if ok && im.host != nil {
			stret = hostStructKeys[key] // Hopper's own methods have no type encodings
		}
		if stret > 4 {
			p := o.alloc(o.hosts["NSValue"].cls)
			o.state[p] = &nsValue{b: o.msgSendStret(self, key, stret)}
			m.Ret(o.autorelease(p))
			return
		}
		r, r1 := o.msgSend(self, key)
		if ok && im.types != 0 {
			t := m.cstring(im.types)
			for len(t) > 0 && strings.ContainsRune("rnNoORV", rune(t[0])) {
				t = t[1:]
			}
			if len(t) > 0 {
				switch t[0] {
				case 'c', 'C', 'B':
					m.Ret(o.autorelease(o.newNumber(nsNumber{kind: 'i', i: int64(int8(r))})))
					return
				case 'i', 's', 'l':
					m.Ret(o.autorelease(o.newNumber(nsNumber{kind: 'i', i: int64(int32(r))})))
					return
				case 'I', 'S', 'L':
					m.Ret(o.autorelease(o.newNumber(nsNumber{kind: 'i', i: int64(r)})))
					return
				case 'q', 'Q':
					m.Ret(o.autorelease(o.newNumber(nsNumber{kind: 'i', i: int64(uint64(r) | uint64(r1)<<32)})))
					return
				case 'f':
					m.Ret(o.autorelease(o.newNumber(nsNumber{kind: 'f', f: float64(math.Float32frombits(r))})))
					return
				case 'd':
					m.Ret(o.autorelease(o.newNumber(nsNumber{kind: 'f', f: math.Float64frombits(uint64(r) | uint64(r1)<<32)})))
					return
				}
			}
		}
		m.Ret(r)
	}

	str := o.defineHost("NSString", "NSObject", 4)
	o.defineHost("NSMutableString", "NSString", 4)
	cf := o.defineHost("__NSCFString", "NSMutableString", 4)
	o.defineHost("__NSCFConstantString", "__NSCFString", 16)
	_ = cf
	registerStrings(m, str)
}

// newString makes a host NSString (retain count 1).
func (o *objcRuntime) newString(s string) uint32 {
	p := o.alloc(o.hosts["__NSCFString"].cls)
	o.state[p] = &nsString{u: utf16.Encode([]rune(s))}
	return p
}

func (o *objcRuntime) newStringU(u []uint16, mutable bool) uint32 {
	p := o.alloc(o.hosts["__NSCFString"].cls)
	o.state[p] = &nsString{u: append([]uint16(nil), u...), mutable: mutable}
	return p
}

// strState returns a string object's characters (constant strings in the
// app are read from memory).
func (o *objcRuntime) strU(obj uint32) []uint16 {
	if obj == 0 {
		return nil
	}
	if s, ok := o.state[obj].(*nsString); ok {
		return s.u
	}
	m := o.m
	if o.isa(obj) == o.hosts["__NSCFConstantString"].cls {
		flags, p, n := m.r32(obj+4), m.r32(obj+8), m.r32(obj+12)
		if flags&0x10 != 0 || flags == 0x7d0 { // UTF-16
			u := make([]uint16, n)
			for i := range u {
				u[i] = m.r16(p + uint32(i)*2)
			}
			return u
		}
		return utf16.Encode([]rune(string(m.bytes(p, n))))
	}
	// some other kind of object: use its description
	if !o.inStrU && o.respondsTo(o.isa(obj), "UTF8String") && o.hostOf(obj) != nil && o.hostOf(obj).name != "NSObject" {
		o.inStrU = true // a string object with no contents of ours mustn't loop
		r, _ := o.msgSend(obj, "UTF8String")
		o.inStrU = false
		return utf16.Encode([]rune(m.cstring(r)))
	}
	return nil
}

func (o *objcRuntime) str(obj uint32) string { return string(utf16.Decode(o.strU(obj))) }

// describe gives an object's -description as Go text.
func (o *objcRuntime) describe(obj uint32) string {
	if obj == 0 {
		return "(null)"
	}
	if o.isKindName(obj, "NSString") {
		return o.str(obj)
	}
	d, _ := o.msgSend(obj, "description")
	return o.str(d)
}

// cfConstantStringClass is what the app's constant strings point to.
func init() {
	dataSymbols["___CFConstantStringClassReference"] = func(m *Machine) uint32 {
		return m.objc.hosts["__NSCFConstantString"].cls
	}
}

func cleanSymbol(s string) string { return strings.TrimPrefix(s, "_") }

// hostStructKeys are the struct-valued properties of Hopper's own classes
// (views, layers, scroll views, images) and their sizes, for KVC: their
// getters return through a struct buffer and have no type encoding.
var hostStructKeys = map[string]uint32{
	"frame": 16, "bounds": 16, "center": 8, "position": 8, "anchorPoint": 8,
	"size": 8, "contentSize": 8, "contentOffset": 8, "contentInset": 16,
	"contentsRect": 16, "contentsCenter": 16, "contentStretch": 16,
	"applicationFrame": 16, "scrollIndicatorInsets": 16,
}
