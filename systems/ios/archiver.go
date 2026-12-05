package ios

// NSKeyedArchiver and NSKeyedUnarchiver. Property-list objects are stored
// as themselves; other objects through their encodeWithCoder: and
// initWithCoder:, keyed values in a tree. The bytes are Hopper's own
// format (JSON with a marker): an app only reads back what it wrote, so
// they need not match Apple's binary plist layout.

import (
	"bytes"
	"encoding/json"
	"math"
	"time"
)

const archiveMagic = "HOPPER-ARCHIVE-1\n"

type arcNode struct {
	K      string              `json:"k"` // s n i b d t a set m o
	S      string              `json:"s,omitempty"`
	F      float64             `json:"f,omitempty"`
	I      int64               `json:"i,omitempty"`
	D      []byte              `json:"d,omitempty"`
	A      []*arcNode          `json:"a,omitempty"`
	Keys   []*arcNode          `json:"keys,omitempty"`
	Class  string              `json:"c,omitempty"`
	Fields map[string]*arcNode `json:"fields,omitempty"`
	Mut    bool                `json:"mut,omitempty"`
}

type archiverState struct {
	fields map[string]*arcNode
	data   uint32 // initForWritingWithMutableData: target
	seen   map[uint32]bool
}

type unarchiverState struct {
	fields map[string]*arcNode
}

func init() { extraRegistrations = append(extraRegistrations, registerArchiver) }

func registerArchiver(m *Machine) {
	o := m.objc
	auto := o.autorelease
	parent := "NSObject"
	if o.hosts["NSCoder"] != nil {
		parent = "NSCoder"
	}
	ar := o.defineHost("NSKeyedArchiver", parent, 4)
	un := o.defineHost("NSKeyedUnarchiver", parent, 4)

	var encode func(obj uint32, seen map[uint32]bool) *arcNode
	encode = func(obj uint32, seen map[uint32]bool) *arcNode {
		switch {
		case obj == 0:
			return nil
		case o.isKindName(obj, "NSString"):
			return &arcNode{K: "s", S: o.str(obj), Mut: o.isKindName(obj, "NSMutableString")}
		case o.isKindName(obj, "NSNumber"):
			n := o.number(obj)
			switch n.kind {
			case 'b':
				return &arcNode{K: "b", I: n.i}
			case 'f':
				return &arcNode{K: "n", F: n.f}
			}
			return &arcNode{K: "i", I: n.i}
		case o.isKindName(obj, "NSData"):
			return &arcNode{K: "d", D: append([]byte(nil), o.dataBytes(obj)...), Mut: o.isKindName(obj, "NSMutableData")}
		case o.isKindName(obj, "NSDate"):
			return &arcNode{K: "t", F: float64(o.date(obj).UnixNano()) / 1e9}
		case o.isKindName(obj, "NSArray"), o.isKindName(obj, "NSSet"):
			n := &arcNode{K: "a"}
			if o.isKindName(obj, "NSSet") {
				n.K = "set"
			}
			n.Mut = o.array(obj).mutable
			for _, it := range o.array(obj).items {
				n.A = append(n.A, encode(it, seen))
			}
			return n
		case o.isKindName(obj, "NSDictionary"):
			d := o.dict(obj)
			n := &arcNode{K: "m", Mut: o.isKindName(obj, "NSMutableDictionary")}
			for _, k := range d.keys {
				v, _ := o.msgSend(obj, "objectForKey:", k)
				n.Keys = append(n.Keys, encode(k, seen))
				n.A = append(n.A, encode(v, seen))
			}
			return n
		}
		if seen[obj] {
			return nil // a cycle: not followed
		}
		seen[obj] = true
		defer delete(seen, obj)
		cls := o.isa(obj)
		if o.respondsTo(cls, "classForCoder") {
			if c, _ := o.msgSend(obj, "classForCoder"); c != 0 {
				cls = c
			}
		}
		coder := o.alloc(ar.cls)
		st := &archiverState{fields: map[string]*arcNode{}, seen: seen}
		o.state[coder] = st
		o.msgSend(obj, "encodeWithCoder:", coder)
		o.release(coder)
		return &arcNode{K: "o", Class: o.className(cls), Fields: st.fields}
	}
	var decode func(n *arcNode) uint32 // retained
	decode = func(n *arcNode) uint32 {
		if n == nil {
			return 0
		}
		switch n.K {
		case "s":
			if n.Mut {
				s := o.newString(n.S)
				r, _ := o.msgSend(s, "mutableCopy")
				o.release(s)
				return r
			}
			return o.newString(n.S)
		case "n":
			return o.newNumber(nsNumber{kind: 'f', f: n.F})
		case "i":
			return o.newNumber(nsNumber{kind: 'i', i: n.I})
		case "b":
			return o.newNumber(nsNumber{kind: 'b', i: n.I})
		case "d":
			return o.newData(append([]byte(nil), n.D...), n.Mut)
		case "t":
			sec := math.Floor(n.F)
			return o.newDate(time.Unix(int64(sec), int64((n.F-sec)*1e9)))
		case "a", "set":
			items := make([]uint32, len(n.A))
			for i, c := range n.A {
				items[i] = decode(c)
			}
			var p uint32
			if n.K == "set" {
				p = o.newSet(items, n.Mut)
			} else {
				p = o.newArray(items, n.Mut)
			}
			for _, it := range items {
				o.release(it)
			}
			return p
		case "m":
			p, d := o.newDict(n.Mut)
			for i, k := range n.Keys {
				if i >= len(n.A) {
					break
				}
				ko, vo := decode(k), decode(n.A[i])
				if ko != 0 && vo != 0 {
					o.dictSet(d, ko, vo)
				}
				o.release(ko)
				o.release(vo)
			}
			return p
		case "o":
			cls := o.classByName(n.Class)
			if cls == 0 {
				m.Log("ios: NSKeyedUnarchiver: no class %s", n.Class)
				return 0
			}
			coder := o.alloc(un.cls)
			o.state[coder] = &unarchiverState{fields: n.Fields}
			obj := o.alloc(cls)
			obj, _ = o.msgSend(obj, "initWithCoder:", coder)
			if obj != 0 && o.respondsTo(o.isa(obj), "awakeAfterUsingCoder:") {
				if r, _ := o.msgSend(obj, "awakeAfterUsingCoder:", coder); r != 0 && r != obj {
					obj = r
				}
			}
			o.release(coder)
			return obj
		}
		return 0
	}
	toBytes := func(n *arcNode) []byte {
		b, _ := json.Marshal(n)
		return append([]byte(archiveMagic), b...)
	}
	fromBytes := func(b []byte) (*arcNode, bool) {
		if !bytes.HasPrefix(b, []byte(archiveMagic)) {
			return nil, false
		}
		var n arcNode
		if json.Unmarshal(b[len(archiveMagic):], &n) != nil {
			return nil, false
		}
		return &n, true
	}

	// class conveniences
	ar.class["archivedDataWithRootObject:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newData(toBytes(encode(m.Arg(2), map[uint32]bool{})), false)))
	}
	ar.class["archiveRootObject:toFile:"] = func(m *Machine, self, sel uint32) {
		d := auto(o.newData(toBytes(encode(m.Arg(2), map[uint32]bool{})), false))
		r, _ := o.msgSend(d, "writeToFile:atomically:", m.Arg(3), 1)
		m.Ret(r)
	}
	unarchive := func(m *Machine, b []byte) uint32 {
		n, ok := fromBytes(b)
		if !ok {
			if len(b) > 0 {
				m.Log("ios: NSKeyedUnarchiver: data in Apple's format isn't read yet")
			}
			return 0
		}
		return auto(decode(n))
	}
	un.class["unarchiveObjectWithData:"] = func(m *Machine, self, sel uint32) { m.Ret(unarchive(m, o.dataBytes(m.Arg(2)))) }
	un.class["unarchiveObjectWithFile:"] = func(m *Machine, self, sel uint32) {
		b, err := m.readGuestFile(o.str(m.Arg(2)))
		if err != nil {
			m.Ret(0)
			return
		}
		m.Ret(unarchive(m, b))
	}

	// the coder as an object
	ast := func(self uint32) *archiverState {
		if s, ok := o.state[self].(*archiverState); ok {
			return s
		}
		s := &archiverState{fields: map[string]*arcNode{}, seen: map[uint32]bool{}}
		o.state[self] = s
		return s
	}
	ar.inst["initForWritingWithMutableData:"] = func(m *Machine, self, sel uint32) {
		ast(self).data = o.retain(m.Arg(2))
		m.Ret(self)
	}
	ar.inst["finishEncoding"] = func(m *Machine, self, sel uint32) {
		s := ast(self)
		if s.data != 0 {
			b := toBytes(&arcNode{K: "o", Class: "", Fields: s.fields})
			o.msgSend(s.data, "setData:", auto(o.newData(b, false)))
		}
	}
	ar.inst["allowsKeyedCoding"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	put := func(self uint32, key uint32, n *arcNode) { ast(self).fields[o.str(key)] = n }
	ar.inst["encodeObject:forKey:"] = func(m *Machine, self, sel uint32) {
		put(self, m.Arg(3), encode(m.Arg(2), ast(self).seen))
	}
	ar.inst["encodeConditionalObject:forKey:"] = ar.inst["encodeObject:forKey:"]
	ar.inst["encodeRootObject:"] = func(m *Machine, self, sel uint32) {
		ast(self).fields["root"] = encode(m.Arg(2), ast(self).seen)
	}
	ar.inst["encodeObject:"] = ar.inst["encodeRootObject:"]
	for _, s := range []string{"encodeInt:forKey:", "encodeInteger:forKey:", "encodeInt32:forKey:"} {
		ar.inst[s] = func(m *Machine, self, sel uint32) { put(self, m.Arg(3), &arcNode{K: "i", I: int64(int32(m.Arg(2)))}) }
	}
	ar.inst["encodeBool:forKey:"] = func(m *Machine, self, sel uint32) {
		put(self, m.Arg(3), &arcNode{K: "b", I: int64(m.Arg(2) & 0xff)})
	}
	ar.inst["encodeFloat:forKey:"] = func(m *Machine, self, sel uint32) {
		put(self, m.Arg(3), &arcNode{K: "n", F: float64(m.ArgF(2))})
	}
	ar.inst["encodeInt64:forKey:"] = func(m *Machine, self, sel uint32) {
		put(self, m.Arg(4), &arcNode{K: "i", I: int64(uint64(m.Arg(2)) | uint64(m.Arg(3))<<32)})
	}
	ar.inst["encodeDouble:forKey:"] = func(m *Machine, self, sel uint32) {
		put(self, m.Arg(4), &arcNode{K: "n", F: m.ArgD(2)})
	}
	ar.inst["encodeBytes:length:forKey:"] = func(m *Machine, self, sel uint32) {
		put(self, m.Arg(4), &arcNode{K: "d", D: append([]byte(nil), m.bytes(m.Arg(2), m.Arg(3))...)})
	}
	floatsNode := func(fs ...float32) *arcNode {
		n := &arcNode{K: "a"}
		for _, f := range fs {
			n.A = append(n.A, &arcNode{K: "n", F: float64(f)})
		}
		return n
	}
	ar.inst["encodeCGPoint:forKey:"] = func(m *Machine, self, sel uint32) { put(self, m.Arg(4), floatsNode(m.ArgF(2), m.ArgF(3))) }
	ar.inst["encodeCGSize:forKey:"] = ar.inst["encodeCGPoint:forKey:"]
	ar.inst["encodeCGRect:forKey:"] = func(m *Machine, self, sel uint32) {
		put(self, m.Arg(6), floatsNode(m.ArgF(2), m.ArgF(3), m.ArgF(4), m.ArgF(5)))
	}
	ar.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if s, ok := o.state[self].(*archiverState); ok {
			o.release(s.data)
		}
		delete(o.state, self)
		m.free(self)
	}

	ust := func(self uint32) *unarchiverState {
		if s, ok := o.state[self].(*unarchiverState); ok {
			return s
		}
		s := &unarchiverState{fields: map[string]*arcNode{}}
		o.state[self] = s
		return s
	}
	un.inst["initForReadingWithData:"] = func(m *Machine, self, sel uint32) {
		n, ok := fromBytes(o.dataBytes(m.Arg(2)))
		if !ok || n.K != "o" {
			o.release(self)
			m.Ret(0)
			return
		}
		ust(self).fields = n.Fields
		m.Ret(self)
	}
	un.inst["finishDecoding"] = func(m *Machine, self, sel uint32) {}
	un.inst["allowsKeyedCoding"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	get := func(self, key uint32) *arcNode { return ust(self).fields[o.str(key)] }
	un.inst["containsValueForKey:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(get(self, m.Arg(2)) != nil)) }
	un.inst["decodeObjectForKey:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(decode(get(self, m.Arg(2))))) }
	un.inst["decodeObject"] = func(m *Machine, self, sel uint32) { m.Ret(auto(decode(ust(self).fields["root"]))) }
	num := func(n *arcNode) (int64, float64) {
		if n == nil {
			return 0, 0
		}
		if n.K == "n" {
			return int64(n.F), n.F
		}
		return n.I, float64(n.I)
	}
	for _, s := range []string{"decodeIntForKey:", "decodeIntegerForKey:", "decodeInt32ForKey:"} {
		un.inst[s] = func(m *Machine, self, sel uint32) { i, _ := num(get(self, m.Arg(2))); m.Ret(uint32(i)) }
	}
	un.inst["decodeBoolForKey:"] = func(m *Machine, self, sel uint32) { i, _ := num(get(self, m.Arg(2))); m.Ret(b2w(i != 0)) }
	un.inst["decodeInt64ForKey:"] = func(m *Machine, self, sel uint32) { i, _ := num(get(self, m.Arg(2))); m.Ret64(uint64(i)) }
	un.inst["decodeFloatForKey:"] = func(m *Machine, self, sel uint32) { _, f := num(get(self, m.Arg(2))); m.RetF(float32(f)) }
	un.inst["decodeDoubleForKey:"] = func(m *Machine, self, sel uint32) { _, f := num(get(self, m.Arg(2))); m.RetD(f) }
	un.inst["decodeBytesForKey:returnedLength:"] = func(m *Machine, self, sel uint32) {
		n := get(self, m.Arg(2))
		if n == nil || len(n.D) == 0 {
			if m.Arg(3) != 0 {
				m.w32(m.Arg(3), 0)
			}
			m.Ret(0)
			return
		}
		d := auto(o.newData(append([]byte(nil), n.D...), false))
		p, _ := o.msgSend(d, "bytes")
		if m.Arg(3) != 0 {
			m.w32(m.Arg(3), uint32(len(n.D)))
		}
		m.Ret(p)
	}
	floats := func(n *arcNode, k int) []float32 {
		out := make([]float32, k)
		if n != nil {
			for i := 0; i < k && i < len(n.A); i++ {
				out[i] = float32(n.A[i].F)
			}
		}
		return out
	}
	un.inst["decodeCGPointForKey:"] = func(m *Machine, self, sel uint32) { m.retFloats(floats(get(self, m.Arg(2)), 2)...) }
	un.inst["decodeCGSizeForKey:"] = un.inst["decodeCGPointForKey:"]
	un.inst["decodeCGRectForKey:"] = func(m *Machine, self, sel uint32) { m.retFloats(floats(get(self, m.Arg(2)), 4)...) }
}
