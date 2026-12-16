package ios

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"unicode"
)

// NSArray, NSDictionary, NSSet, NSNumber, NSData, NSNull, NSValue and
// NSCharacterSet.

type nsArray struct {
	items   []uint32
	mutable bool
}

type nsDict struct {
	keys    []uint32 // in insertion order
	vals    map[string]uint32
	keyObj  map[string]uint32
	mutable bool
}

type nsNumber struct {
	kind byte // 'i' integer, 'f' floating, 'b' bool
	i    int64
	f    float64
}

type nsData struct {
	buf     uint32 // guest bytes (so bytes/mutableBytes pointers stay valid)
	n, cap  uint32
	mutable bool
}

type nsValue struct{ b []byte }

func (o *objcRuntime) newArray(items []uint32, mutable bool) uint32 {
	cls := "NSArray"
	if mutable {
		cls = "NSMutableArray"
	}
	p := o.alloc(o.hosts[cls].cls)
	for _, it := range items {
		o.retain(it)
	}
	o.state[p] = &nsArray{items: append([]uint32(nil), items...), mutable: mutable}
	return p
}

func (o *objcRuntime) array(obj uint32) *nsArray {
	a, _ := o.state[obj].(*nsArray)
	if a == nil {
		a = &nsArray{}
		if obj != 0 && o.isKindName(obj, "NSArray") {
			o.state[obj] = a
		}
	}
	return a
}

// keyOf gives a lookup key with NSString and NSNumber equality.
func (o *objcRuntime) keyOf(obj uint32) string {
	if obj == 0 {
		return "nil"
	}
	if o.isKindName(obj, "NSString") {
		return "s:" + o.str(obj)
	}
	if n, ok := o.state[obj].(*nsNumber); ok {
		if n.kind == 'f' && n.f != math.Trunc(n.f) {
			return "n:" + strconv.FormatFloat(n.f, 'g', -1, 64)
		}
		return "n:" + strconv.FormatInt(n.int(), 10)
	}
	if v, ok := o.state[obj].(*nsValue); ok { // NSValues are equal by contents
		return fmt.Sprintf("v:%x", v.b)
	}
	return fmt.Sprintf("p:%x", obj)
}

func (n *nsNumber) int() int64 {
	if n.kind == 'f' {
		return int64(n.f)
	}
	return n.i
}

func (n *nsNumber) float() float64 {
	if n.kind == 'f' {
		return n.f
	}
	return float64(n.i)
}

func (o *objcRuntime) newDict(mutable bool) (uint32, *nsDict) {
	cls := "NSDictionary"
	if mutable {
		cls = "NSMutableDictionary"
	}
	p := o.alloc(o.hosts[cls].cls)
	d := &nsDict{vals: map[string]uint32{}, keyObj: map[string]uint32{}, mutable: mutable}
	o.state[p] = d
	return p, d
}

func (o *objcRuntime) dict(obj uint32) *nsDict {
	d, _ := o.state[obj].(*nsDict)
	if d == nil {
		d = &nsDict{vals: map[string]uint32{}, keyObj: map[string]uint32{}}
		if obj != 0 && o.isKindName(obj, "NSDictionary") {
			o.state[obj] = d
		}
	}
	return d
}

func (o *objcRuntime) dictSet(d *nsDict, k, v uint32) {
	key := o.keyOf(k)
	if old, ok := d.vals[key]; ok {
		o.release(old)
	} else {
		ck := k
		if o.isKindName(k, "NSString") {
			ck, _ = o.msgSend(k, "copy")
		} else {
			o.retain(k)
		}
		d.keys = append(d.keys, ck)
		d.keyObj[key] = ck
	}
	d.vals[key] = o.retain(v)
}

func (o *objcRuntime) dictGet(obj, k uint32) uint32 {
	return o.dict(obj).vals[o.keyOf(k)]
}

func (o *objcRuntime) dictRemove(d *nsDict, k uint32) {
	key := o.keyOf(k)
	v, ok := d.vals[key]
	if !ok {
		return
	}
	o.release(v)
	delete(d.vals, key)
	ko := d.keyObj[key]
	delete(d.keyObj, key)
	for i, x := range d.keys {
		if x == ko {
			d.keys = append(d.keys[:i:i], d.keys[i+1:]...)
			break
		}
	}
	o.release(ko)
}

func (o *objcRuntime) newNumber(n nsNumber) uint32 {
	p := o.alloc(o.hosts["NSNumber"].cls)
	nn := n
	o.state[p] = &nn
	return p
}

func (o *objcRuntime) number(obj uint32) *nsNumber {
	n, _ := o.state[obj].(*nsNumber)
	if n == nil {
		if obj != 0 && o.isKindName(obj, "NSString") {
			v, _ := strconv.ParseFloat(o.str(obj), 64)
			return &nsNumber{kind: 'f', f: v}
		}
		return &nsNumber{kind: 'i'}
	}
	return n
}

func (o *objcRuntime) newData(b []byte, mutable bool) uint32 {
	cls := "NSData"
	if mutable {
		cls = "NSMutableData"
	}
	p := o.alloc(o.hosts[cls].cls)
	d := &nsData{mutable: mutable}
	o.state[p] = d
	o.dataSetBytes(d, b)
	return p
}

func (o *objcRuntime) dataSetBytes(d *nsData, b []byte) {
	if uint32(len(b)) > d.cap {
		nb := o.m.malloc(uint32(len(b)) + 16)
		if d.buf != 0 {
			o.m.free(d.buf)
		}
		d.buf, d.cap = nb, uint32(len(b))+16
	}
	copy(o.m.RAM[d.buf:], b)
	d.n = uint32(len(b))
}

func (o *objcRuntime) dataBytes(obj uint32) []byte {
	d, _ := o.state[obj].(*nsData)
	if d == nil || d.n == 0 {
		return nil
	}
	return o.m.RAM[d.buf : d.buf+d.n]
}

// charSet turns an NSCharacterSet into a Go predicate.
func (o *objcRuntime) charSet(obj uint32) func(rune) bool {
	if f, ok := o.state[obj].(func(rune) bool); ok {
		return f
	}
	return unicode.IsSpace
}

func registerCollections(m *Machine) {
	o := m.objc
	arr := o.defineHost("NSArray", "NSObject", 4)
	marr := o.defineHost("NSMutableArray", "NSArray", 4)
	dict := o.defineHost("NSDictionary", "NSObject", 4)
	mdict := o.defineHost("NSMutableDictionary", "NSDictionary", 4)
	num := o.defineHost("NSNumber", "NSObject", 4)
	o.defineHost("NSDecimalNumber", "NSNumber", 4)
	data := o.defineHost("NSData", "NSObject", 4)
	mdata := o.defineHost("NSMutableData", "NSData", 4)
	null := o.defineHost("NSNull", "NSObject", 4)
	val := o.defineHost("NSValue", "NSObject", 4)
	set := o.defineHost("NSSet", "NSObject", 4)
	o.defineHost("NSMutableSet", "NSSet", 4)
	cs := o.defineHost("NSCharacterSet", "NSObject", 4)
	o.defineHost("NSMutableCharacterSet", "NSCharacterSet", 4)

	auto := o.autorelease
	// ---- NSArray ----
	isMutCls := func(self uint32) bool { return self == marr.cls || o.isKind(self+0, 0) }
	_ = isMutCls
	mutClass := func(cls uint32) bool {
		for c, n := cls, 0; c != 0 && n < 50; c, n = m.r32(c+clsSuper), n+1 {
			if c == marr.cls || c == mdict.cls || c == mdata.cls || c == o.hosts["NSMutableSet"].cls {
				return true
			}
		}
		return false
	}
	arr.class["array"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(nil, mutClass(self)))) }
	arr.class["arrayWithCapacity:"] = arr.class["array"]
	arr.class["arrayWithObject:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray([]uint32{m.Arg(2)}, mutClass(self))))
	}
	nilTerminated := func(start int) []uint32 {
		var out []uint32
		for i := start; i < start+10000; i++ {
			v := m.Arg(i)
			if v == 0 {
				break
			}
			out = append(out, v)
		}
		return out
	}
	arr.class["arrayWithObjects:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray(nilTerminated(2), mutClass(self))))
	}
	arr.class["arrayWithObjects:count:"] = func(m *Machine, self, sel uint32) {
		var items []uint32
		for i := uint32(0); i < m.Arg(3); i++ {
			items = append(items, m.r32(m.Arg(2)+4*i))
		}
		m.Ret(auto(o.newArray(items, mutClass(self))))
	}
	arr.class["arrayWithArray:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray(o.array(m.Arg(2)).items, mutClass(self))))
	}
	arr.class["arrayWithContentsOfFile:"] = func(m *Machine, self, sel uint32) {
		v := m.plistObject(o.str(m.Arg(2)), mutClass(self))
		if v != 0 && !o.isKindName(v, "NSArray") {
			o.release(v)
			v = 0
		}
		m.Ret(auto(v))
	}
	initArr := func(self uint32, items []uint32) uint32 {
		mut := mutClass(o.isa(self))
		for _, it := range items {
			o.retain(it)
		}
		o.state[self] = &nsArray{items: append([]uint32(nil), items...), mutable: mut}
		return self
	}
	arr.inst["init"] = func(m *Machine, self, sel uint32) { m.Ret(initArr(self, nil)) }
	arr.inst["initWithCapacity:"] = arr.inst["init"]
	arr.inst["initWithArray:"] = func(m *Machine, self, sel uint32) { m.Ret(initArr(self, o.array(m.Arg(2)).items)) }
	arr.inst["initWithObjects:"] = func(m *Machine, self, sel uint32) { m.Ret(initArr(self, nilTerminated(2))) }
	arr.inst["initWithObjects:count:"] = func(m *Machine, self, sel uint32) {
		var items []uint32
		for i := uint32(0); i < m.Arg(3); i++ {
			items = append(items, m.r32(m.Arg(2)+4*i))
		}
		m.Ret(initArr(self, items))
	}
	arr.inst["initWithContentsOfFile:"] = func(m *Machine, self, sel uint32) {
		v := m.plistObject(o.str(m.Arg(2)), mutClass(o.isa(self)))
		if v == 0 {
			m.free(self)
			m.Ret(0)
			return
		}
		m.Ret(initArr(self, o.array(v).items))
		o.release(v)
	}
	arr.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		for _, it := range o.array(self).items {
			o.release(it)
		}
		delete(o.state, self)
		m.free(self)
	}
	arr.inst["count"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(len(o.array(self).items))) }
	arr.inst["objectAtIndex:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		if i := m.Arg(2); i < uint32(len(a.items)) {
			m.Ret(a.items[i])
			return
		}
		m.stop(fmt.Sprintf("objectAtIndex: %d past the end of an array of %d", m.Arg(2), len(a.items)))
	}
	arr.inst["lastObject"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		if len(a.items) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(a.items[len(a.items)-1])
	}
	arr.inst["firstObject"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		if len(a.items) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(a.items[0])
	}
	indexOf := func(self, v uint32, identical bool) uint32 {
		k := o.keyOf(v)
		for i, it := range o.array(self).items {
			if it == v || !identical && o.keyOf(it) == k {
				return uint32(i)
			}
			if !identical && k[0] == 'p' && o.isa(it) != o.isa(v) {
				continue
			}
			if !identical && k[0] == 'p' && o.respondsTo(o.isa(it), "isEqual:") && o.hostByCl[o.isa(it)] == nil {
				if r, _ := o.msgSend(it, "isEqual:", v); r&0xff != 0 {
					return uint32(i)
				}
			}
		}
		return 0x7fffffff
	}
	arr.inst["indexOfObject:"] = func(m *Machine, self, sel uint32) { m.Ret(indexOf(self, m.Arg(2), false)) }
	arr.inst["indexOfObjectIdenticalTo:"] = func(m *Machine, self, sel uint32) { m.Ret(indexOf(self, m.Arg(2), true)) }
	arr.inst["containsObject:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(indexOf(self, m.Arg(2), false) != 0x7fffffff)) }
	arr.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) {
		if a := o.array(self); a.mutable {
			m.Ret(o.newArray(a.items, false))
			return
		}
		m.Ret(o.retain(self))
	}
	arr.inst["mutableCopyWithZone:"] = func(m *Machine, self, sel uint32) { m.Ret(o.newArray(o.array(self).items, true)) }
	arr.inst["arrayByAddingObject:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray(append(append([]uint32(nil), o.array(self).items...), m.Arg(2)), false)))
	}
	arr.inst["arrayByAddingObjectsFromArray:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray(append(append([]uint32(nil), o.array(self).items...), o.array(m.Arg(2)).items...), false)))
	}
	arr.inst["subarrayWithRange:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self).items
		lo := min(m.Arg(2), uint32(len(a)))
		hi := min(lo+m.Arg(3), uint32(len(a)))
		m.Ret(auto(o.newArray(a[lo:hi], false)))
	}
	arr.inst["objectEnumerator"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newEnumerator(o.array(self).items)))
	}
	arr.inst["reverseObjectEnumerator"] = func(m *Machine, self, sel uint32) {
		a := o.array(self).items
		r := make([]uint32, len(a))
		for i, x := range a {
			r[len(a)-1-i] = x
		}
		m.Ret(auto(o.newEnumerator(r)))
	}
	// block-based enumeration, searching, filtering and sorting
	enumerate := func(m *Machine, self, blk uint32, reverse bool) {
		items := append([]uint32(nil), o.array(self).items...)
		stop := m.malloc(4)
		m.w32(stop, 0)
		for k := range items {
			i := k
			if reverse {
				i = len(items) - 1 - k
			}
			o.callBlock(blk, items[i], uint32(i), stop)
			if m.r32(stop)&0xff != 0 || m.Halt != "" {
				break
			}
		}
		m.free(stop)
	}
	arr.inst["enumerateObjectsUsingBlock:"] = func(m *Machine, self, sel uint32) { enumerate(m, self, m.Arg(2), false) }
	arr.inst["enumerateObjectsWithOptions:usingBlock:"] = func(m *Machine, self, sel uint32) {
		enumerate(m, self, m.Arg(3), m.Arg(2)&2 != 0)
	}
	passing := func(m *Machine, self, blk uint32, all bool) []int {
		items := append([]uint32(nil), o.array(self).items...)
		stop := m.malloc(4)
		m.w32(stop, 0)
		var out []int
		for i, it := range items {
			r, _ := o.callBlock(blk, it, uint32(i), stop)
			if r&0xff != 0 {
				out = append(out, i)
				if !all {
					break
				}
			}
			if m.r32(stop)&0xff != 0 || m.Halt != "" {
				break
			}
		}
		m.free(stop)
		return out
	}
	arr.inst["indexOfObjectPassingTest:"] = func(m *Machine, self, sel uint32) {
		if r := passing(m, self, m.Arg(2), false); len(r) > 0 {
			m.Ret(uint32(r[0]))
			return
		}
		m.Ret(0x7fffffff) // NSNotFound
	}
	arr.inst["indexesOfObjectsPassingTest:"] = func(m *Machine, self, sel uint32) {
		r := passing(m, self, m.Arg(2), true)
		is, _ := o.msgSend(o.classByName("NSMutableIndexSet"), "indexSet")
		for _, i := range r {
			o.msgSend(is, "addIndex:", uint32(i))
		}
		m.Ret(is)
	}
	predOK := func(pred, obj uint32) bool {
		r, _ := o.msgSend(pred, "evaluateWithObject:", obj)
		return r&0xff != 0
	}
	arr.inst["filteredArrayUsingPredicate:"] = func(m *Machine, self, sel uint32) {
		var out []uint32
		for _, it := range append([]uint32(nil), o.array(self).items...) {
			if predOK(m.Arg(2), it) {
				out = append(out, it)
			}
		}
		m.Ret(auto(o.newArray(out, false)))
	}
	marr.inst["filterUsingPredicate:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		var keep, drop []uint32
		for _, it := range append([]uint32(nil), a.items...) {
			if predOK(m.Arg(2), it) {
				keep = append(keep, it)
			} else {
				drop = append(drop, it)
			}
		}
		a.items = keep
		for _, it := range drop {
			o.release(it)
		}
	}
	sortBy := func(m *Machine, items []uint32, blk uint32) []uint32 {
		out := append([]uint32(nil), items...)
		sort.SliceStable(out, func(i, j int) bool {
			r, _ := o.callBlock(blk, out[i], out[j])
			return int32(r) < 0
		})
		return out
	}
	arr.inst["sortedArrayUsingComparator:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray(sortBy(m, o.array(self).items, m.Arg(2)), false)))
	}
	arr.inst["sortedArrayWithOptions:usingComparator:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray(sortBy(m, o.array(self).items, m.Arg(3)), false)))
	}
	marr.inst["sortUsingComparator:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		a.items = sortBy(m, a.items, m.Arg(2))
	}
	marr.inst["sortWithOptions:usingComparator:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		a.items = sortBy(m, a.items, m.Arg(3))
	}
	// NSPredicate: block predicates
	pred := o.defineHost("NSPredicate", "NSObject", 4)
	type blockPred struct{ blk uint32 }
	pred.class["predicateWithBlock:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(pred.cls)
		o.state[p] = &blockPred{blk: o.copyBlock(m.Arg(2))}
		m.Ret(auto(p))
	}
	pred.class["predicateWithValue:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(pred.cls)
		o.state[p] = m.Arg(2) != 0
		m.Ret(auto(p))
	}
	pred.inst["evaluateWithObject:"] = func(m *Machine, self, sel uint32) {
		switch p := o.state[self].(type) {
		case *blockPred:
			r, _ := o.callBlock(p.blk, m.Arg(2), 0)
			m.Ret(r & 0xff)
		case bool:
			m.Ret(b2w(p))
		default:
			m.Ret(1)
		}
	}
	pred.inst["evaluateWithObject:substitutionVariables:"] = pred.inst["evaluateWithObject:"]
	pred.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if p, ok := o.state[self].(*blockPred); ok {
			o.release(p.blk)
		}
		delete(o.state, self)
		m.free(self)
	}
	arr.inst["makeObjectsPerformSelector:"] = func(m *Machine, self, sel uint32) {
		for _, it := range append([]uint32(nil), o.array(self).items...) {
			o.msgSend(it, o.selName(m.Arg(2)))
		}
	}
	arr.inst["makeObjectsPerformSelector:withObject:"] = func(m *Machine, self, sel uint32) {
		for _, it := range append([]uint32(nil), o.array(self).items...) {
			o.msgSend(it, o.selName(m.Arg(2)), m.Arg(3))
		}
	}
	arr.inst["componentsJoinedByString:"] = func(m *Machine, self, sel uint32) {
		s := ""
		for i, it := range o.array(self).items {
			if i > 0 {
				s += o.str(m.Arg(2))
			}
			s += o.describe(it)
		}
		m.Ret(auto(o.newString(s)))
	}
	sorted := func(m *Machine, self uint32, less func(a, b uint32) bool) {
		items := append([]uint32(nil), o.array(self).items...)
		sort.SliceStable(items, func(i, j int) bool { return less(items[i], items[j]) })
		m.Ret(auto(o.newArray(items, false)))
	}
	arr.inst["sortedArrayUsingSelector:"] = func(m *Machine, self, sel uint32) {
		name := o.selName(m.Arg(2))
		sorted(m, self, func(a, b uint32) bool { r, _ := o.msgSend(a, name, b); return int32(r) < 0 })
	}
	arr.inst["sortedArrayUsingFunction:context:"] = func(m *Machine, self, sel uint32) {
		fn, ctx := m.Arg(2), m.Arg(3)
		sorted(m, self, func(a, b uint32) bool { r, _ := m.Call(fn, a, b, ctx); return int32(r) < 0 })
	}
	arr.inst["sortedArrayUsingDescriptors:"] = func(m *Machine, self, sel uint32) {
		descs := o.array(m.Arg(2)).items
		sorted(m, self, func(a, b uint32) bool {
			for _, d := range descs {
				r := o.compareWithDescriptor(d, a, b)
				if r != 0 {
					return r < 0
				}
			}
			return false
		})
	}
	arr.inst["isEqualToArray:"] = func(m *Machine, self, sel uint32) {
		a, b := o.array(self).items, o.array(m.Arg(2)).items
		if len(a) != len(b) {
			m.Ret(0)
			return
		}
		for i := range a {
			if o.keyOf(a[i]) != o.keyOf(b[i]) {
				m.Ret(0)
				return
			}
		}
		m.Ret(1)
	}
	arr.inst["description"] = func(m *Machine, self, sel uint32) {
		s := "("
		for i, it := range o.array(self).items {
			if i > 0 {
				s += ", "
			}
			s += o.describe(it)
		}
		m.Ret(auto(o.newString(s + ")")))
	}
	arr.inst["writeToFile:atomically:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(m.writeGuestFile(o.str(m.Arg(2)), m.encodePlist(self)) == nil))
	}
	fastEnum := func(m *Machine, items func(self uint32) []uint32) Method {
		// NSFastEnumerationState: state, itemsPtr, mutationsPtr, extra[5]
		return func(m *Machine, self, sel uint32) {
			st, buf, n := m.Arg(2), m.Arg(3), m.Arg(4)
			all := items(self)
			pos := m.r32(st)
			if pos == 0 {
				m.w32(st+8, st+12) // mutations pointer: something that doesn't change
			}
			cnt := uint32(0)
			for cnt < n && pos < uint32(len(all)) {
				m.w32(buf+4*cnt, all[pos])
				cnt++
				pos++
			}
			m.w32(st, pos)
			m.w32(st+4, buf)
			m.Ret(cnt)
		}
	}
	arr.inst["countByEnumeratingWithState:objects:count:"] = fastEnum(m, func(self uint32) []uint32 { return o.array(self).items })
	// mutable
	marr.inst["addObject:"] = func(m *Machine, self, sel uint32) {
		if m.Arg(2) == 0 {
			if m.Lenient {
				m.logOnce("addObject: with nil (ignored)")
				return
			}
			m.stop("addObject: with nil")
			return
		}
		a := o.array(self)
		a.items = append(a.items, o.retain(m.Arg(2)))
	}
	marr.inst["addObjectsFromArray:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		for _, it := range o.array(m.Arg(2)).items {
			a.items = append(a.items, o.retain(it))
		}
	}
	marr.inst["insertObject:atIndex:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		i := min(m.Arg(3), uint32(len(a.items)))
		a.items = append(a.items[:i], append([]uint32{o.retain(m.Arg(2))}, a.items[i:]...)...)
	}
	marr.inst["removeObjectAtIndex:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		if i := m.Arg(2); i < uint32(len(a.items)) {
			v := a.items[i]
			a.items = append(a.items[:i], a.items[i+1:]...)
			o.release(v)
		}
	}
	marr.inst["removeLastObject"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		if n := len(a.items); n > 0 {
			v := a.items[n-1]
			a.items = a.items[:n-1]
			o.release(v)
		}
	}
	marr.inst["removeAllObjects"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		old := a.items
		a.items = nil
		for _, v := range old {
			o.release(v)
		}
	}
	removeObj := func(identical bool) Method {
		return func(m *Machine, self, sel uint32) {
			a := o.array(self)
			k := o.keyOf(m.Arg(2))
			var keep, gone []uint32
			for _, it := range a.items {
				if it == m.Arg(2) || !identical && o.keyOf(it) == k {
					gone = append(gone, it)
				} else {
					keep = append(keep, it)
				}
			}
			a.items = keep
			for _, v := range gone {
				o.release(v)
			}
		}
	}
	marr.inst["removeObject:"] = removeObj(false)
	marr.inst["removeObjectIdenticalTo:"] = removeObj(true)
	marr.inst["removeObjectsInArray:"] = func(m *Machine, self, sel uint32) {
		for _, it := range append([]uint32(nil), o.array(m.Arg(2)).items...) {
			o.msgSend(self, "removeObject:", it)
		}
	}
	marr.inst["replaceObjectAtIndex:withObject:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		if i := m.Arg(2); i < uint32(len(a.items)) {
			old := a.items[i]
			a.items[i] = o.retain(m.Arg(3))
			o.release(old)
		}
	}
	marr.inst["exchangeObjectAtIndex:withObjectAtIndex:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		i, j := m.Arg(2), m.Arg(3)
		if i < uint32(len(a.items)) && j < uint32(len(a.items)) {
			a.items[i], a.items[j] = a.items[j], a.items[i]
		}
	}
	marr.inst["setArray:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		old := a.items
		a.items = nil
		for _, it := range o.array(m.Arg(2)).items {
			a.items = append(a.items, o.retain(it))
		}
		for _, v := range old {
			o.release(v)
		}
	}
	marr.inst["sortUsingSelector:"] = func(m *Machine, self, sel uint32) {
		name := o.selName(m.Arg(2))
		a := o.array(self)
		sort.SliceStable(a.items, func(i, j int) bool { r, _ := o.msgSend(a.items[i], name, a.items[j]); return int32(r) < 0 })
	}
	marr.inst["sortUsingDescriptors:"] = func(m *Machine, self, sel uint32) {
		descs := o.array(m.Arg(2)).items
		a := o.array(self)
		sort.SliceStable(a.items, func(i, j int) bool {
			for _, d := range descs {
				if r := o.compareWithDescriptor(d, a.items[i], a.items[j]); r != 0 {
					return r < 0
				}
			}
			return false
		})
	}

	// ---- NSDictionary ----
	dict.class["dictionary"] = func(m *Machine, self, sel uint32) {
		p, _ := o.newDict(mutClass(self))
		m.Ret(auto(p))
	}
	dict.class["dictionaryWithCapacity:"] = dict.class["dictionary"]
	dict.class["dictionaryWithObject:forKey:"] = func(m *Machine, self, sel uint32) {
		p, d := o.newDict(mutClass(self))
		o.dictSet(d, m.Arg(3), m.Arg(2))
		m.Ret(auto(p))
	}
	pairs := func(start int) (vals, keys []uint32) {
		for i := start; i < start+20000; i += 2 {
			v := m.Arg(i)
			if v == 0 {
				break
			}
			vals = append(vals, v)
			keys = append(keys, m.Arg(i+1))
		}
		return
	}
	dict.class["dictionaryWithObjectsAndKeys:"] = func(m *Machine, self, sel uint32) {
		p, d := o.newDict(mutClass(self))
		vals, keys := pairs(2)
		for i := range vals {
			o.dictSet(d, keys[i], vals[i])
		}
		m.Ret(auto(p))
	}
	dict.class["dictionaryWithObjects:forKeys:"] = func(m *Machine, self, sel uint32) {
		p, d := o.newDict(mutClass(self))
		vals, keys := o.array(m.Arg(2)).items, o.array(m.Arg(3)).items
		for i := range vals {
			if i < len(keys) {
				o.dictSet(d, keys[i], vals[i])
			}
		}
		m.Ret(auto(p))
	}
	dict.class["dictionaryWithObjects:forKeys:count:"] = func(m *Machine, self, sel uint32) {
		p, d := o.newDict(mutClass(self))
		for i := uint32(0); i < m.Arg(4); i++ {
			o.dictSet(d, m.r32(m.Arg(3)+4*i), m.r32(m.Arg(2)+4*i))
		}
		m.Ret(auto(p))
	}
	dict.class["dictionaryWithDictionary:"] = func(m *Machine, self, sel uint32) {
		p, d := o.newDict(mutClass(self))
		src := o.dict(m.Arg(2))
		for _, k := range src.keys {
			o.dictSet(d, k, src.vals[o.keyOf(k)])
		}
		m.Ret(auto(p))
	}
	dict.class["dictionaryWithContentsOfURL:"] = func(m *Machine, self, sel uint32) {
		path := o.urlPath(m.Arg(2))
		v := m.plistObject(path, mutClass(self))
		if v != 0 && !o.isKindName(v, "NSDictionary") {
			o.release(v)
			v = 0
		}
		m.Ret(auto(v))
	}
	dict.class["dictionaryWithContentsOfFile:"] = func(m *Machine, self, sel uint32) {
		v := m.plistObject(o.str(m.Arg(2)), mutClass(self))
		if v != 0 && !o.isKindName(v, "NSDictionary") {
			o.release(v)
			v = 0
		}
		m.Ret(auto(v))
	}
	initDict := func(self uint32) *nsDict {
		d := &nsDict{vals: map[string]uint32{}, keyObj: map[string]uint32{}, mutable: mutClass(o.isa(self))}
		o.state[self] = d
		return d
	}
	dict.inst["init"] = func(m *Machine, self, sel uint32) { initDict(self); m.Ret(self) }
	dict.inst["initWithCapacity:"] = dict.inst["init"]
	dict.inst["initWithDictionary:"] = func(m *Machine, self, sel uint32) {
		d := initDict(self)
		src := o.dict(m.Arg(2))
		for _, k := range src.keys {
			o.dictSet(d, k, src.vals[o.keyOf(k)])
		}
		m.Ret(self)
	}
	dict.inst["initWithObjectsAndKeys:"] = func(m *Machine, self, sel uint32) {
		d := initDict(self)
		vals, keys := pairs(2)
		for i := range vals {
			o.dictSet(d, keys[i], vals[i])
		}
		m.Ret(self)
	}
	dict.inst["initWithObjects:forKeys:"] = func(m *Machine, self, sel uint32) {
		d := initDict(self)
		vals, keys := o.array(m.Arg(2)).items, o.array(m.Arg(3)).items
		for i := range vals {
			if i < len(keys) {
				o.dictSet(d, keys[i], vals[i])
			}
		}
		m.Ret(self)
	}
	dict.inst["initWithContentsOfFile:"] = func(m *Machine, self, sel uint32) {
		v := m.plistObject(o.str(m.Arg(2)), mutClass(o.isa(self)))
		if v == 0 || !o.isKindName(v, "NSDictionary") {
			m.free(self)
			m.Ret(0)
			return
		}
		d := initDict(self)
		src := o.dict(v)
		for _, k := range src.keys {
			o.dictSet(d, k, src.vals[o.keyOf(k)])
		}
		o.release(v)
		m.Ret(self)
	}
	dict.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		d := o.dict(self)
		for _, k := range d.keys {
			o.release(d.vals[o.keyOf(k)])
			o.release(k)
		}
		delete(o.state, self)
		m.free(self)
	}
	dict.inst["count"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(len(o.dict(self).keys))) }
	dict.inst["objectForKey:"] = func(m *Machine, self, sel uint32) { m.Ret(o.dictGet(self, m.Arg(2))) }
	dict.inst["valueForKey:"] = dict.inst["objectForKey:"]
	// enumerateKeysAndObjectsUsingBlock: ^(key, obj, BOOL *stop)
	dict.inst["enumerateKeysAndObjectsUsingBlock:"] = func(m *Machine, self, sel uint32) {
		blk := m.Arg(2)
		keys := append([]uint32(nil), o.dict(self).keys...)
		stop := m.malloc(4)
		m.w32(stop, 0)
		for _, k := range keys {
			v, _ := o.msgSend(self, "objectForKey:", k)
			o.callBlock(blk, k, v, stop)
			if m.Halt != "" || m.r32(stop)&0xff != 0 {
				break
			}
		}
		m.free(stop)
	}
	dict.inst["enumerateKeysAndObjectsWithOptions:usingBlock:"] = func(m *Machine, self, sel uint32) {
		m.CPU.R[2] = m.Arg(3)
		dict.inst["enumerateKeysAndObjectsUsingBlock:"](m, self, sel)
	}
	dict.inst["allKeys"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(o.dict(self).keys, false))) }
	dict.inst["allKeysForObject:"] = func(m *Machine, self, sel uint32) {
		d := o.dict(self)
		var out []uint32
		for _, k := range d.keys {
			v, _ := o.msgSend(self, "objectForKey:", k)
			if eq, _ := o.msgSend(v, "isEqual:", m.Arg(2)); eq&0xff != 0 {
				out = append(out, k)
			}
		}
		m.Ret(auto(o.newArray(out, false)))
	}
	dict.inst["allValues"] = func(m *Machine, self, sel uint32) {
		d := o.dict(self)
		var v []uint32
		for _, k := range d.keys {
			v = append(v, d.vals[o.keyOf(k)])
		}
		m.Ret(auto(o.newArray(v, false)))
	}
	dict.inst["keyEnumerator"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newEnumerator(o.dict(self).keys))) }
	dict.inst["objectEnumerator"] = func(m *Machine, self, sel uint32) {
		d := o.dict(self)
		var v []uint32
		for _, k := range d.keys {
			v = append(v, d.vals[o.keyOf(k)])
		}
		m.Ret(auto(o.newEnumerator(v)))
	}
	dict.inst["countByEnumeratingWithState:objects:count:"] = fastEnum(m, func(self uint32) []uint32 { return o.dict(self).keys })
	dict.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) {
		if !o.dict(self).mutable {
			m.Ret(o.retain(self))
			return
		}
		p, d := o.newDict(false)
		src := o.dict(self)
		for _, k := range src.keys {
			o.dictSet(d, k, src.vals[o.keyOf(k)])
		}
		m.Ret(p)
	}
	dict.inst["mutableCopyWithZone:"] = func(m *Machine, self, sel uint32) {
		p, d := o.newDict(true)
		src := o.dict(self)
		for _, k := range src.keys {
			o.dictSet(d, k, src.vals[o.keyOf(k)])
		}
		m.Ret(p)
	}
	dict.inst["description"] = func(m *Machine, self, sel uint32) {
		d := o.dict(self)
		s := "{"
		for _, k := range d.keys {
			s += " " + o.describe(k) + " = " + o.describe(d.vals[o.keyOf(k)]) + ";"
		}
		m.Ret(auto(o.newString(s + " }")))
	}
	dict.inst["writeToFile:atomically:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(m.writeGuestFile(o.str(m.Arg(2)), m.encodePlist(self)) == nil))
	}
	mdict.inst["setObject:forKey:"] = func(m *Machine, self, sel uint32) {
		if m.Arg(2) == 0 {
			if m.Lenient {
				m.logOnce("setObject:forKey: with nil (ignored)")
				return
			}
			m.stop("setObject:forKey: with nil")
			return
		}
		o.dictSet(o.dict(self), m.Arg(3), m.Arg(2))
	}
	mdict.inst["setValue:forKey:"] = func(m *Machine, self, sel uint32) {
		if m.Arg(2) == 0 {
			o.dictRemove(o.dict(self), m.Arg(3))
			return
		}
		o.dictSet(o.dict(self), m.Arg(3), m.Arg(2))
	}
	mdict.inst["removeObjectForKey:"] = func(m *Machine, self, sel uint32) { o.dictRemove(o.dict(self), m.Arg(2)) }
	mdict.inst["removeAllObjects"] = func(m *Machine, self, sel uint32) {
		d := o.dict(self)
		for _, k := range append([]uint32(nil), d.keys...) {
			o.dictRemove(d, k)
		}
	}
	mdict.inst["addEntriesFromDictionary:"] = func(m *Machine, self, sel uint32) {
		d, src := o.dict(self), o.dict(m.Arg(2))
		for _, k := range src.keys {
			o.dictSet(d, k, src.vals[o.keyOf(k)])
		}
	}

	// ---- NSNumber ----
	mk := func(get func(m *Machine) nsNumber) Method {
		return func(m *Machine, self, sel uint32) { m.Ret(auto(o.newNumber(get(m)))) }
	}
	initN := func(get func(m *Machine) nsNumber) Method {
		return func(m *Machine, self, sel uint32) {
			n := get(m)
			o.state[self] = &n
			m.Ret(self)
		}
	}
	ints := func(signed bool) func(m *Machine) nsNumber {
		return func(m *Machine) nsNumber {
			if signed {
				return nsNumber{kind: 'i', i: int64(int32(m.Arg(2)))}
			}
			return nsNumber{kind: 'i', i: int64(m.Arg(2))}
		}
	}
	small := func(bits uint, signed bool) func(m *Machine) nsNumber {
		return func(m *Machine) nsNumber {
			v := m.Arg(2) & (1<<bits - 1)
			if signed && v&(1<<(bits-1)) != 0 {
				return nsNumber{kind: 'i', i: int64(v) - 1<<bits}
			}
			return nsNumber{kind: 'i', i: int64(v)}
		}
	}
	float := func(m *Machine) nsNumber { return nsNumber{kind: 'f', f: float64(m.ArgF(2))} }
	double := func(m *Machine) nsNumber { return nsNumber{kind: 'f', f: m.ArgD(2)} }
	boolean := func(m *Machine) nsNumber { return nsNumber{kind: 'b', i: int64(b2w(m.Arg(2)&0xff != 0))} }
	ll := func(m *Machine) nsNumber {
		return nsNumber{kind: 'i', i: int64(uint64(m.Arg(2)) | uint64(m.Arg(3))<<32)}
	}
	for name, get := range map[string]func(m *Machine) nsNumber{
		"Int": ints(true), "Integer": ints(true), "Long": ints(true), "UnsignedInt": ints(false),
		"UnsignedInteger": ints(false), "UnsignedLong": ints(false), "Short": small(16, true), "UnsignedShort": small(16, false),
		"Char": small(8, true), "UnsignedChar": small(8, false), "Float": float, "Double": double, "Bool": boolean,
		"LongLong": ll, "UnsignedLongLong": ll,
	} {
		num.class["numberWith"+name+":"] = mk(get)
		num.inst["initWith"+name+":"] = initN(get)
	}
	num.inst["intValue"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(o.number(self).int())) }
	num.inst["integerValue"] = num.inst["intValue"]
	num.inst["unsignedIntValue"] = num.inst["intValue"]
	num.inst["unsignedIntegerValue"] = num.inst["intValue"]
	num.inst["longValue"] = num.inst["intValue"]
	num.inst["unsignedLongValue"] = num.inst["intValue"]
	num.inst["shortValue"] = num.inst["intValue"]
	num.inst["unsignedShortValue"] = num.inst["intValue"]
	num.inst["charValue"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(o.number(self).int()) & 0xff) }
	num.inst["unsignedCharValue"] = num.inst["charValue"]
	num.inst["boolValue"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(o.number(self).float() != 0)) }
	num.inst["longLongValue"] = func(m *Machine, self, sel uint32) { m.Ret64(uint64(o.number(self).int())) }
	num.inst["unsignedLongLongValue"] = num.inst["longLongValue"]
	num.inst["floatValue"] = func(m *Machine, self, sel uint32) { m.RetF(float32(o.number(self).float())) }
	num.inst["doubleValue"] = func(m *Machine, self, sel uint32) { m.RetD(o.number(self).float()) }
	num.inst["stringValue"] = func(m *Machine, self, sel uint32) {
		n := o.number(self)
		if n.kind == 'f' {
			m.Ret(auto(o.newString(strconv.FormatFloat(n.f, 'g', -1, 64))))
			return
		}
		m.Ret(auto(o.newString(strconv.FormatInt(n.i, 10))))
	}
	num.inst["description"] = num.inst["stringValue"]
	num.inst["isEqual:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(o.keyOf(self) == o.keyOf(m.Arg(2)))) }
	num.inst["isEqualToNumber:"] = num.inst["isEqual:"]
	num.inst["hash"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(o.number(self).int())) }
	num.inst["compare:"] = func(m *Machine, self, sel uint32) {
		a, b := o.number(self).float(), o.number(m.Arg(2)).float()
		switch {
		case a < b:
			m.Ret(0xffffffff)
		case a > b:
			m.Ret(1)
		default:
			m.Ret(0)
		}
	}
	num.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) { m.Ret(o.retain(self)) }
	num.inst["objCType"] = func(m *Machine, self, sel uint32) {
		if o.number(self).kind == 'f' {
			m.Ret(m.objc.constCString("d"))
		} else {
			m.Ret(m.objc.constCString("i"))
		}
	}

	// ---- NSNull ----
	var theNull uint32
	null.class["null"] = func(m *Machine, self, sel uint32) {
		if theNull == 0 {
			theNull = o.alloc(null.cls)
			o.refs[theNull] = 1 << 30
		}
		m.Ret(theNull)
	}

	// ---- NSData ----
	data.class["data"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newData(nil, mutClass(self)))) }
	data.class["dataWithCapacity:"] = data.class["data"]
	data.class["dataWithLength:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newData(make([]byte, m.Arg(2)), mutClass(self))))
	}
	data.class["dataWithBytes:length:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newData(append([]byte(nil), m.bytes(m.Arg(2), m.Arg(3))...), mutClass(self))))
	}
	data.class["dataWithBytesNoCopy:length:"] = data.class["dataWithBytes:length:"]
	data.class["dataWithBytesNoCopy:length:freeWhenDone:"] = data.class["dataWithBytes:length:"]
	data.class["dataWithData:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newData(append([]byte(nil), o.dataBytes(m.Arg(2))...), mutClass(self))))
	}
	data.class["dataWithContentsOfFile:"] = func(m *Machine, self, sel uint32) {
		b, err := m.readGuestFile(o.str(m.Arg(2)))
		if err != nil {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newData(b, mutClass(self))))
	}
	data.class["dataWithContentsOfFile:options:error:"] = data.class["dataWithContentsOfFile:"]
	data.class["dataWithContentsOfMappedFile:"] = data.class["dataWithContentsOfFile:"] // the old name
	data.class["dataWithContentsOfURL:"] = func(m *Machine, self, sel uint32) {
		b, err := m.readGuestFile(o.urlPath(m.Arg(2)))
		if err != nil {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newData(b, mutClass(self))))
	}
	initData := func(self uint32, b []byte) uint32 {
		d := &nsData{mutable: mutClass(o.isa(self))}
		o.state[self] = d
		o.dataSetBytes(d, b)
		return self
	}
	data.inst["init"] = func(m *Machine, self, sel uint32) { m.Ret(initData(self, nil)) }
	data.inst["initWithCapacity:"] = data.inst["init"]
	data.inst["initWithLength:"] = func(m *Machine, self, sel uint32) { m.Ret(initData(self, make([]byte, m.Arg(2)))) }
	data.inst["initWithBytes:length:"] = func(m *Machine, self, sel uint32) {
		m.Ret(initData(self, append([]byte(nil), m.bytes(m.Arg(2), m.Arg(3))...)))
	}
	data.inst["initWithBytesNoCopy:length:"] = data.inst["initWithBytes:length:"]
	data.inst["initWithBytesNoCopy:length:freeWhenDone:"] = data.inst["initWithBytes:length:"]
	data.inst["initWithData:"] = func(m *Machine, self, sel uint32) {
		m.Ret(initData(self, append([]byte(nil), o.dataBytes(m.Arg(2))...)))
	}
	data.inst["initWithContentsOfFile:"] = func(m *Machine, self, sel uint32) {
		b, err := m.readGuestFile(o.str(m.Arg(2)))
		if err != nil {
			m.free(self)
			m.Ret(0)
			return
		}
		m.Ret(initData(self, b))
	}
	data.inst["initWithContentsOfMappedFile:"] = data.inst["initWithContentsOfFile:"]
	data.inst["initWithContentsOfFile:options:error:"] = data.inst["initWithContentsOfFile:"]
	data.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if d, ok := o.state[self].(*nsData); ok && d.buf != 0 {
			m.free(d.buf)
		}
		delete(o.state, self)
		m.free(self)
	}
	data.inst["length"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(len(o.dataBytes(self)))) }
	data.inst["bytes"] = func(m *Machine, self, sel uint32) {
		if d, ok := o.state[self].(*nsData); ok {
			m.Ret(d.buf)
			return
		}
		m.Ret(0)
	}
	data.inst["mutableBytes"] = data.inst["bytes"]
	data.inst["getBytes:length:"] = func(m *Machine, self, sel uint32) {
		b := o.dataBytes(self)
		n := min(m.Arg(3), uint32(len(b)))
		copy(m.bytes(m.Arg(2), n), b[:n])
	}
	data.inst["getBytes:range:"] = func(m *Machine, self, sel uint32) {
		b := o.dataBytes(self)
		lo := min(m.Arg(3), uint32(len(b)))
		hi := min(lo+m.Arg(4), uint32(len(b)))
		copy(m.bytes(m.Arg(2), hi-lo), b[lo:hi])
	}
	data.inst["subdataWithRange:"] = func(m *Machine, self, sel uint32) {
		b := o.dataBytes(self)
		lo := min(m.Arg(2), uint32(len(b)))
		hi := min(lo+m.Arg(3), uint32(len(b)))
		m.Ret(auto(o.newData(append([]byte(nil), b[lo:hi]...), false)))
	}
	data.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) {
		m.Ret(o.newData(append([]byte(nil), o.dataBytes(self)...), false))
	}
	data.inst["mutableCopyWithZone:"] = func(m *Machine, self, sel uint32) {
		m.Ret(o.newData(append([]byte(nil), o.dataBytes(self)...), true))
	}
	data.inst["isEqualToData:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(string(o.dataBytes(self)) == string(o.dataBytes(m.Arg(2)))))
	}
	data.inst["writeToFile:atomically:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(m.writeGuestFile(o.str(m.Arg(2)), o.dataBytes(self)) == nil))
	}
	data.inst["writeToFile:options:error:"] = data.inst["writeToFile:atomically:"]
	mdata.inst["appendBytes:length:"] = func(m *Machine, self, sel uint32) {
		d := o.state[self].(*nsData)
		o.dataSetBytes(d, append(append([]byte(nil), o.dataBytes(self)...), m.bytes(m.Arg(2), m.Arg(3))...))
	}
	mdata.inst["appendData:"] = func(m *Machine, self, sel uint32) {
		d := o.state[self].(*nsData)
		o.dataSetBytes(d, append(append([]byte(nil), o.dataBytes(self)...), o.dataBytes(m.Arg(2))...))
	}
	mdata.inst["setLength:"] = func(m *Machine, self, sel uint32) {
		d := o.state[self].(*nsData)
		b := append([]byte(nil), o.dataBytes(self)...)
		for uint32(len(b)) < m.Arg(2) {
			b = append(b, 0)
		}
		o.dataSetBytes(d, b[:m.Arg(2)])
	}
	mdata.inst["increaseLengthBy:"] = func(m *Machine, self, sel uint32) {
		d := o.state[self].(*nsData)
		o.dataSetBytes(d, append(append([]byte(nil), o.dataBytes(self)...), make([]byte, m.Arg(2))...))
	}
	mdata.inst["setData:"] = func(m *Machine, self, sel uint32) {
		o.dataSetBytes(o.state[self].(*nsData), append([]byte(nil), o.dataBytes(m.Arg(2))...))
	}

	// ---- NSValue (structs) ----
	val.class["valueWithBytes:objCType:"] = func(m *Machine, self, sel uint32) {
		n := objcTypeSize(m.cstring(m.Arg(3)))
		p := o.alloc(val.cls)
		o.state[p] = &nsValue{b: append([]byte(nil), m.bytes(m.Arg(2), n)...)}
		m.Ret(auto(p))
	}
	val.class["valueWithPointer:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(val.cls)
		b := make([]byte, 4)
		putLE(b, m.Arg(2))
		o.state[p] = &nsValue{b: b}
		m.Ret(auto(p))
	}
	val.class["valueWithNonretainedObject:"] = val.class["valueWithPointer:"]
	val.inst["getValue:"] = func(m *Machine, self, sel uint32) {
		if v, ok := o.state[self].(*nsValue); ok {
			copy(m.bytes(m.Arg(2), uint32(len(v.b))), v.b)
		}
	}
	val.inst["pointerValue"] = func(m *Machine, self, sel uint32) {
		if v, ok := o.state[self].(*nsValue); ok && len(v.b) >= 4 {
			m.Ret(le32(v.b))
		}
	}
	val.inst["nonretainedObjectValue"] = val.inst["pointerValue"]
	// equal by contents, as dictionary keys too (Unity's DisplayManager
	// keys its screens by valueWithPointer:)
	val.inst["isEqual:"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(o.keyOf(self) == o.keyOf(m.Arg(2)))) }
	val.inst["isEqualToValue:"] = val.inst["isEqual:"]
	val.inst["hash"] = func(m *Machine, self, sel uint32) {
		h := uint32(2166136261)
		for _, c := range []byte(o.keyOf(self)) {
			h = (h ^ uint32(c)) * 16777619
		}
		m.Ret(h)
	}
	// CGPoint, CGSize, CGRect, CGAffineTransform, UIEdgeInsets, NSRange
	structVal := func(n int) Method {
		return func(m *Machine, self, sel uint32) {
			b := make([]byte, 4*n)
			for i := 0; i < n; i++ {
				putLE(b[4*i:], m.Arg(2+i))
			}
			p := o.alloc(val.cls)
			o.state[p] = &nsValue{b: b}
			m.Ret(auto(p))
		}
	}
	val.class["valueWithCGPoint:"] = structVal(2)
	val.class["valueWithCGSize:"] = structVal(2)
	val.class["valueWithCGRect:"] = structVal(4)
	val.class["valueWithUIEdgeInsets:"] = structVal(4)
	val.class["valueWithCGAffineTransform:"] = structVal(6)
	val.class["valueWithCATransform3D:"] = structVal(16)
	val.class["valueWithRange:"] = structVal(2)
	words := func(self uint32, n int) []float32 {
		out := make([]float32, n)
		if v, ok := o.state[self].(*nsValue); ok {
			for i := 0; i < n && 4*i+4 <= len(v.b); i++ {
				out[i] = math.Float32frombits(le32(v.b[4*i:]))
			}
		}
		return out
	}
	val.inst["CGPointValue"] = func(m *Machine, self, sel uint32) { f := words(self, 2); m.retPoint(Point{f[0], f[1]}) }
	val.inst["CGSizeValue"] = func(m *Machine, self, sel uint32) { f := words(self, 2); m.retSize(f[0], f[1]) }
	val.inst["CGRectValue"] = func(m *Machine, self, sel uint32) { f := words(self, 4); m.retRect(Rect{f[0], f[1], f[2], f[3]}) }
	val.inst["UIEdgeInsetsValue"] = func(m *Machine, self, sel uint32) { m.retFloats(words(self, 4)...) }
	val.inst["CGAffineTransformValue"] = func(m *Machine, self, sel uint32) { m.retFloats(words(self, 6)...) }
	val.inst["CATransform3DValue"] = func(m *Machine, self, sel uint32) { m.retFloats(words(self, 16)...) }
	val.inst["rangeValue"] = func(m *Machine, self, sel uint32) {
		if v, ok := o.state[self].(*nsValue); ok && len(v.b) >= 8 {
			m.Ret(le32(v.b))
			m.CPU.R[1] = le32(v.b[4:])
		}
	}

	// ---- NSSet (an array with set semantics) ----
	set.class["set"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newSet(nil, mutClass(self)))) }
	set.class["setWithCapacity:"] = set.class["set"]
	set.class["setWithObject:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newSet([]uint32{m.Arg(2)}, mutClass(self)))) }
	set.class["setWithObjects:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newSet(nilTerminated(2), mutClass(self)))) }
	mset := o.hosts["NSMutableSet"]
	if mset != nil {
		mset.inst["intersectSet:"] = func(m *Machine, self, sel uint32) {
			a := o.array(self)
			var keep []uint32
			for _, it := range a.items {
				if c, _ := o.msgSend(m.Arg(2), "containsObject:", it); c&0xff != 0 {
					keep = append(keep, it)
				} else {
					o.release(it)
				}
			}
			a.items = keep
		}
		mset.inst["minusSet:"] = func(m *Machine, self, sel uint32) {
			a := o.array(self)
			var keep []uint32
			for _, it := range a.items {
				if c, _ := o.msgSend(m.Arg(2), "containsObject:", it); c&0xff == 0 {
					keep = append(keep, it)
				} else {
					o.release(it)
				}
			}
			a.items = keep
		}
	}
	set.class["setWithSet:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newSet(o.array(m.Arg(2)).items, mutClass(self))))
	}
	set.class["setWithArray:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newSet(o.array(m.Arg(2)).items, mutClass(self))))
	}
	set.inst["init"] = func(m *Machine, self, sel uint32) {
		o.state[self] = &nsArray{mutable: mutClass(o.isa(self))}
		m.Ret(self)
	}
	set.inst["initWithCapacity:"] = set.inst["init"]
	for k, v := range map[string]string{"count": "count", "allObjects": "", "anyObject": "firstObject",
		"containsObject:": "containsObject:", "objectEnumerator": "objectEnumerator",
		"countByEnumeratingWithState:objects:count:": "countByEnumeratingWithState:objects:count:",
		"dealloc": "dealloc", "makeObjectsPerformSelector:": "makeObjectsPerformSelector:"} {
		if v == "" {
			continue
		}
		set.inst[k] = arr.inst[v]
	}
	set.inst["allObjects"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(o.array(self).items, false))) }
	set.inst["member:"] = func(m *Machine, self, sel uint32) {
		k := o.keyOf(m.Arg(2))
		for _, it := range o.array(self).items {
			if o.keyOf(it) == k {
				m.Ret(it)
				return
			}
		}
		m.Ret(0)
	}
	set.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) { m.Ret(o.newSet(o.array(self).items, false)) }
	set.inst["mutableCopyWithZone:"] = func(m *Machine, self, sel uint32) { m.Ret(o.newSet(o.array(self).items, true)) }
	mset = o.hosts["NSMutableSet"]
	mset.inst["addObject:"] = func(m *Machine, self, sel uint32) {
		a := o.array(self)
		k := o.keyOf(m.Arg(2))
		for _, it := range a.items {
			if o.keyOf(it) == k {
				return
			}
		}
		a.items = append(a.items, o.retain(m.Arg(2)))
	}
	mset.inst["addObjectsFromArray:"] = func(m *Machine, self, sel uint32) {
		for _, it := range o.array(m.Arg(2)).items {
			o.msgSend(self, "addObject:", it)
		}
	}
	mset.inst["removeObject:"] = marr.inst["removeObject:"]
	mset.inst["removeAllObjects"] = marr.inst["removeAllObjects"]
	mset.inst["unionSet:"] = mset.inst["addObjectsFromArray:"] // (a set's items are an array's)
	mset.inst["setSet:"] = func(m *Machine, self, sel uint32) {
		o.msgSend(self, "removeAllObjects")
		o.msgSend(self, "addObjectsFromArray:", m.Arg(2))
	}
	contains := func(set, it uint32) bool { c, _ := o.msgSend(set, "containsObject:", it); return c&0xff != 0 }
	set.inst["intersectsSet:"] = func(m *Machine, self, sel uint32) {
		for _, it := range o.array(self).items {
			if contains(m.Arg(2), it) {
				m.Ret(1)
				return
			}
		}
		m.Ret(0)
	}
	set.inst["isSubsetOfSet:"] = func(m *Machine, self, sel uint32) {
		for _, it := range o.array(self).items {
			if !contains(m.Arg(2), it) {
				m.Ret(0)
				return
			}
		}
		m.Ret(1)
	}
	set.inst["isEqualToSet:"] = func(m *Machine, self, sel uint32) {
		a, b := o.array(self).items, o.array(m.Arg(2)).items
		if len(a) != len(b) {
			m.Ret(0)
			return
		}
		for _, it := range a {
			if !contains(m.Arg(2), it) {
				m.Ret(0)
				return
			}
		}
		m.Ret(1)
	}
	adding := func(m *Machine, self uint32, more []uint32) {
		items := append([]uint32(nil), o.array(self).items...)
		seen := map[string]bool{}
		for _, it := range items {
			seen[o.keyOf(it)] = true
		}
		for _, it := range more {
			if k := o.keyOf(it); !seen[k] {
				seen[k] = true
				items = append(items, it)
			}
		}
		m.Ret(auto(o.newSet(items, false)))
	}
	set.inst["setByAddingObject:"] = func(m *Machine, self, sel uint32) { adding(m, self, []uint32{m.Arg(2)}) }
	set.inst["setByAddingObjectsFromSet:"] = func(m *Machine, self, sel uint32) { adding(m, self, o.array(m.Arg(2)).items) }
	set.inst["setByAddingObjectsFromArray:"] = set.inst["setByAddingObjectsFromSet:"]

	// ---- NSCharacterSet ----
	mkSet := func(f func(rune) bool) uint32 {
		p := o.alloc(cs.cls)
		o.state[p] = f
		o.refs[p] = 1 << 30
		return p
	}
	sets := map[string]func(rune) bool{
		"whitespaceCharacterSet":           func(r rune) bool { return r == ' ' || r == '\t' },
		"whitespaceAndNewlineCharacterSet": unicode.IsSpace,
		"newlineCharacterSet":              func(r rune) bool { return r == '\n' || r == '\r' },
		"decimalDigitCharacterSet":         unicode.IsDigit,
		"letterCharacterSet":               unicode.IsLetter,
		"alphanumericCharacterSet":         func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) },
		"punctuationCharacterSet":          unicode.IsPunct,
		"uppercaseLetterCharacterSet":      unicode.IsUpper,
		"lowercaseLetterCharacterSet":      unicode.IsLower,
	}
	for name, f := range sets {
		f := f
		var cached uint32
		cs.class[name] = func(m *Machine, self, sel uint32) {
			if cached == 0 {
				cached = mkSet(f)
			}
			m.Ret(cached)
		}
	}
	cs.class["characterSetWithCharactersInString:"] = func(m *Machine, self, sel uint32) {
		chars := o.str(m.Arg(2))
		p := o.alloc(cs.cls)
		o.state[p] = func(r rune) bool {
			for _, c := range chars {
				if c == r {
					return true
				}
			}
			return false
		}
		m.Ret(auto(p))
	}
	cs.inst["invertedSet"] = func(m *Machine, self, sel uint32) {
		f := o.charSet(self)
		p := o.alloc(cs.cls)
		o.state[p] = func(r rune) bool { return !f(r) }
		m.Ret(auto(p))
	}
	cs.inst["characterIsMember:"] = func(m *Machine, self, sel uint32) {
		m.Ret(b2w(o.charSet(self)(rune(m.Arg(2) & 0xffff))))
	}
}

func (o *objcRuntime) newSet(items []uint32, mutable bool) uint32 {
	cls := "NSSet"
	if mutable {
		cls = "NSMutableSet"
	}
	p := o.alloc(o.hosts[cls].cls)
	a := &nsArray{mutable: mutable}
	seen := map[string]bool{}
	for _, it := range items {
		if k := o.keyOf(it); !seen[k] {
			seen[k] = true
			a.items = append(a.items, o.retain(it))
		}
	}
	o.state[p] = a
	return p
}

// enumerators
type nsEnum struct {
	items []uint32
	pos   int
}

func (o *objcRuntime) newEnumerator(items []uint32) uint32 {
	h := o.hosts["NSEnumerator"]
	if h == nil {
		h = o.defineHost("NSEnumerator", "NSObject", 4)
		h.inst["nextObject"] = func(m *Machine, self, sel uint32) {
			e := o.state[self].(*nsEnum)
			if e.pos >= len(e.items) {
				m.Ret(0)
				return
			}
			e.pos++
			m.Ret(e.items[e.pos-1])
		}
		h.inst["allObjects"] = func(m *Machine, self, sel uint32) {
			e := o.state[self].(*nsEnum)
			m.Ret(o.autorelease(o.newArray(e.items[e.pos:], false)))
		}
		h.inst["dealloc"] = func(m *Machine, self, sel uint32) {
			for _, it := range o.state[self].(*nsEnum).items {
				o.release(it)
			}
			delete(o.state, self)
			m.free(self)
		}
	}
	p := o.alloc(h.cls)
	for _, it := range items {
		o.retain(it)
	}
	o.state[p] = &nsEnum{items: append([]uint32(nil), items...)}
	return p
}

// constCString returns a permanent C string (interned).
func (o *objcRuntime) constCString(s string) uint32 {
	key := "cstr:" + s
	if p, ok := o.consts[key]; ok {
		return p
	}
	p := o.m.newCString(s)
	o.consts[key] = p
	return p
}

// objcTypeSize gives the size of an Objective-C type encoding.
func objcTypeSize(t string) uint32 {
	n, _ := typeSize(t, 0)
	return n
}

func typeSize(t string, i int) (uint32, int) {
	if i >= len(t) {
		return 0, i
	}
	for i < len(t) && strings_index("rnNoORV", t[i]) {
		i++
	}
	if i >= len(t) {
		return 0, i
	}
	switch t[i] {
	case 'c', 'C', 'B':
		return 1, i + 1
	case 's', 'S':
		return 2, i + 1
	case 'i', 'I', 'l', 'L', 'f', '@', '#', ':', '*', '^':
		if t[i] == '^' {
			_, j := typeSize(t, i+1)
			return 4, j
		}
		return 4, i + 1
	case 'q', 'Q', 'd':
		return 8, i + 1
	case '{':
		j := i + 1
		for j < len(t) && t[j] != '=' && t[j] != '}' {
			j++
		}
		var total uint32
		if j < len(t) && t[j] == '=' {
			j++
			for j < len(t) && t[j] != '}' {
				var n uint32
				n, j = typeSize(t, j)
				if n >= 4 {
					total = (total + 3) &^ 3
				}
				total += n
			}
		}
		return (total + 3) &^ 3, j + 1
	case '[':
		j := i + 1
		cnt := 0
		for j < len(t) && t[j] >= '0' && t[j] <= '9' {
			cnt = cnt*10 + int(t[j]-'0')
			j++
		}
		n, k := typeSize(t, j)
		return n * uint32(cnt), k + 1
	}
	return 4, i + 1
}

func strings_index(s string, c byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return true
		}
	}
	return false
}

func putLE(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}
func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
