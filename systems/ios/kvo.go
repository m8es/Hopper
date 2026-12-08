package ios

// Key-value observing: observers registered with
// -addObserver:forKeyPath:options:context: are told of changes made
// through the observed object's setters (setKey:), through
// -setValue:forKey: and through -didChangeValueForKey:, as UIKit's
// automatic notifications do.

import (
	"strings"
	"unicode"
)

type kvoObserver struct {
	observer uint32
	path     string // the key path as registered
	key      string // its first key: the one whose setter is watched
	options  uint32 // NSKeyValueObservingOptions
	context  uint32
	old      uint32 // the value before a change, while one is in progress
}

type kvoBusyKey struct {
	obj uint32
	key string
}

func init() { extraRegistrations = append(extraRegistrations, registerKVO) }

func registerKVO(m *Machine) {
	o := m.objc
	obj := o.hosts["NSObject"]
	obj.inst["addObserver:forKeyPath:options:context:"] = func(m *Machine, self, sel uint32) {
		path := o.str(m.Arg(3))
		if path == "" || m.Arg(2) == 0 {
			return
		}
		key, _, _ := strings.Cut(path, ".")
		ob := &kvoObserver{observer: m.Arg(2), path: path, key: key, options: m.Arg(4), context: m.Arg(5)}
		if o.kvo == nil {
			o.kvo = map[uint32][]*kvoObserver{}
			o.kvoBusy = map[kvoBusyKey]bool{}
		}
		o.kvo[self] = append(o.kvo[self], ob)
		if ob.options&4 != 0 { // NSKeyValueObservingOptionInitial
			o.kvoNotify(self, ob, false)
		}
	}
	remove := func(m *Machine, self uint32, withContext bool) {
		path := o.str(m.Arg(3))
		list := o.kvo[self]
		for i := len(list) - 1; i >= 0; i-- {
			ob := list[i]
			if ob.observer == m.Arg(2) && ob.path == path && (!withContext || ob.context == m.Arg(4)) {
				list = append(list[:i], list[i+1:]...)
				break // one registration at a time, the latest first
			}
		}
		if len(list) == 0 {
			delete(o.kvo, self)
		} else {
			o.kvo[self] = list
		}
	}
	obj.inst["removeObserver:forKeyPath:"] = func(m *Machine, self, sel uint32) { remove(m, self, false) }
	obj.inst["removeObserver:forKeyPath:context:"] = func(m *Machine, self, sel uint32) { remove(m, self, true) }
	if _, ok := obj.inst["valueForKeyPath:"]; !ok {
		obj.inst["valueForKeyPath:"] = func(m *Machine, self, sel uint32) {
			v := self
			for _, k := range strings.Split(o.str(m.Arg(2)), ".") {
				if v == 0 {
					break
				}
				v, _ = o.msgSend(v, "valueForKey:", o.autorelease(o.newString(k)))
			}
			m.Ret(v)
		}
	}
	obj.inst["observationInfo"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	obj.inst["setObservationInfo:"] = func(m *Machine, self, sel uint32) {}
	obj.class["automaticallyNotifiesObserversForKey:"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	// manual notifications
	obj.inst["willChangeValueForKey:"] = func(m *Machine, self, sel uint32) {
		key := o.str(m.Arg(2))
		for _, ob := range o.kvo[self] {
			if ob.key == key && ob.options&2 != 0 {
				ob.old = o.kvoValue(self, ob.path)
			}
		}
	}
	obj.inst["didChangeValueForKey:"] = func(m *Machine, self, sel uint32) {
		key := o.str(m.Arg(2))
		if o.kvoBusy[kvoBusyKey{self, key}] {
			return // the setter's own automatic notification follows
		}
		for _, ob := range append([]*kvoObserver(nil), o.kvo[self]...) {
			if ob.key == key {
				o.kvoNotify(self, ob, true)
			}
		}
	}
}

// kvoSetter runs a message to an observed object when it is the setter of
// an observed key: the setter, then the observers' notifications. It
// reports whether it handled the message (r0 and r1 hold self and _cmd).
func (o *objcRuntime) kvoSetter(self uint32) bool {
	m := o.m
	name := o.selName(m.CPU.R[1])
	var key string
	switch {
	case name == "setValue:forKey:":
		key = o.str(m.CPU.R[3])
	case strings.HasPrefix(name, "set") && strings.HasSuffix(name, ":") && strings.Count(name, ":") == 1 && len(name) > 4:
		k := []rune(name[3 : len(name)-1])
		k[0] = unicode.ToLower(k[0])
		key = string(k)
	default:
		return false
	}
	var obs []*kvoObserver
	for _, ob := range o.kvo[self] {
		if ob.key == key {
			obs = append(obs, ob)
		}
	}
	bk := kvoBusyKey{self, key}
	if len(obs) == 0 || o.kvoBusy[bk] {
		return false
	}
	for _, ob := range obs {
		if ob.options&2 != 0 { // NSKeyValueObservingOptionOld
			ob.old = o.kvoValue(self, ob.path)
		}
	}
	// the setter, with all of its arguments
	c := m.CPU
	args := []uint32{c.R[2], c.R[3], m.Arg(4), m.Arg(5), m.Arg(6), m.Arg(7)}
	o.kvoBusy[bk] = true
	o.msgSend(self, name, args...)
	delete(o.kvoBusy, bk)
	for _, ob := range obs {
		o.kvoNotify(self, ob, true)
	}
	return true
}

// kvoValue reads a key path's value as an object (nil as NSNull).
func (o *objcRuntime) kvoValue(self uint32, path string) uint32 {
	v, _ := o.msgSend(self, "valueForKeyPath:", o.autorelease(o.newString(path)))
	if v == 0 {
		v, _ = o.msgSend(o.classByName("NSNull"), "null")
	}
	return o.retain(v)
}

// kvoNotify sends one observer its -observeValueForKeyPath:ofObject:change:context:.
func (o *objcRuntime) kvoNotify(self uint32, ob *kvoObserver, setting bool) {
	if !o.respondsTo(o.isa(ob.observer), "observeValueForKeyPath:ofObject:change:context:") {
		return
	}
	d, dd := o.newDict(false)
	o.dictSet(dd, o.autorelease(o.newString("NSKeyValueChangeKindKey")), o.autorelease(o.newNumber(nsNumber{kind: 'i', i: 1})))
	if ob.options&1 != 0 { // New
		v := o.kvoValue(self, ob.path)
		o.dictSet(dd, o.autorelease(o.newString("NSKeyValueChangeNewKey")), v)
		o.release(v)
	}
	if ob.options&2 != 0 && setting && ob.old != 0 { // Old
		o.dictSet(dd, o.autorelease(o.newString("NSKeyValueChangeOldKey")), ob.old)
		o.release(ob.old)
		ob.old = 0
	}
	o.msgSend(ob.observer, "observeValueForKeyPath:ofObject:change:context:", o.autorelease(o.newString(ob.path)), self, o.autorelease(d), ob.context)
}
