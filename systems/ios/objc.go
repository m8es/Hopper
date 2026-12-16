package ios

import (
	"fmt"
	"sort"
	"strings"
)

// The Objective-C runtime, for the modern (objc2) 32-bit ABI.
//
// Every class, the app's own and those Hopper implements in Go ("host
// classes": NSObject, NSString, UIView...), has a real class structure in
// guest memory, so the app's code can read isa pointers and subclass host
// classes. Host classes carry no method lists there; their methods are Go
// functions found through hostClass. Host objects keep their Go-side state
// in objcRuntime.state, keyed by address.

// Method is a host method: self and _cmd are r0 and r1; further arguments
// start at m.Arg(2).
type Method func(m *Machine, self, sel uint32)

type hostClass struct {
	name     string
	cls      uint32 // class structure
	meta     uint32 // metaclass structure
	super    string
	inst     map[string]Method // instance methods by selector name
	class    map[string]Method // class methods
	instSize uint32
}

type impl struct {
	guest uint32 // guest IMP, or 0
	types uint32 // guest type encoding (C string), or 0
	host  Method
	owner uint32 // the class it was found in
}

type objcRuntime struct {
	kvo      map[uint32][]*kvoObserver // observed objects (key-value observing)
	kvoBusy  map[kvoBusyKey]bool       // setters being run for KVO
	inStrU   bool                      // strU is asking an object for its UTF8String
	m        *Machine
	hosts    map[string]*hostClass      // by name
	hostByCl map[uint32]*hostClass      // by class or metaclass address
	classes  map[string]uint32          // all classes by name
	selNames map[uint32]string          // selector address -> name
	sels     map[string]uint32          // name -> canonical selector
	cache    map[[2]uint32]impl         // (class, selector) -> implementation
	methods  map[uint32]map[string]impl // guest class -> its own methods (with categories)
	state    map[uint32]any             // host objects' Go state
	refs     map[uint32]int32           // extra retain counts (absent = 1)
	consts   map[string]uint32          // data imports
	pools    [][]uint32                 // autorelease pools
	assoc    map[uint32]map[uint32]uint32
	loaded   bool
	handles  map[uint32]methodRef
	hostImps map[uint32]Method
}

func newObjC(m *Machine) *objcRuntime {
	return &objcRuntime{m: m, hosts: map[string]*hostClass{}, hostByCl: map[uint32]*hostClass{},
		classes: map[string]uint32{}, selNames: map[uint32]string{}, sels: map[string]uint32{},
		cache: map[[2]uint32]impl{}, methods: map[uint32]map[string]impl{}, state: map[uint32]any{},
		refs: map[uint32]int32{}, consts: map[string]uint32{}, assoc: map[uint32]map[uint32]uint32{}}
}

// Class layout (32-bit): isa, superclass, cache, vtable, data.
const (
	clsISA   = 0
	clsSuper = 4
	clsData  = 16
	clsBytes = 20
	// class_ro_t: flags, instanceStart, instanceSize, ivarLayout, name,
	// baseMethods, baseProtocols, ivars, weakIvarLayout, baseProperties
	roFlags    = 0
	roInstSize = 8
	roName     = 16
	roMethods  = 20
	roProtos   = 24
	roIvars    = 28
	roProps    = 36
	roBytes    = 40
	roMeta     = 1
)

// defineHost creates (or returns) a host class. super is the superclass's
// name ("" for a root class).
func (o *objcRuntime) defineHost(name, super string, instSize uint32) *hostClass {
	if h := o.hosts[name]; h != nil {
		return h
	}
	m := o.m
	h := &hostClass{name: name, super: super, inst: map[string]Method{}, class: map[string]Method{}, instSize: instSize}
	var sup *hostClass
	if super != "" {
		sup = o.hosts[super]
		if sup == nil {
			sup = o.defineHost(super, "NSObject", 4)
		}
		if instSize < sup.instSize {
			h.instSize = sup.instSize
		}
	}
	nameP := m.newCString(name)
	mkRO := func(meta bool) uint32 {
		ro := m.malloc(roBytes)
		if meta {
			m.w32(ro+roFlags, roMeta)
			m.w32(ro+roInstSize, clsBytes)
		} else {
			m.w32(ro+roInstSize, h.instSize)
		}
		m.w32(ro+4, 4)
		m.w32(ro+roName, nameP)
		return ro
	}
	h.cls = m.malloc(clsBytes)
	h.meta = m.malloc(clsBytes)
	m.w32(h.cls+clsData, mkRO(false))
	m.w32(h.meta+clsData, mkRO(true))
	m.w32(h.cls+clsISA, h.meta)
	if sup != nil {
		m.w32(h.cls+clsSuper, sup.cls)
		m.w32(h.meta+clsSuper, sup.meta)
		root := sup
		for root.super != "" {
			root = o.hosts[root.super]
		}
		m.w32(h.meta+clsISA, root.meta)
	} else {
		// a root class: its metaclass's superclass is the class itself
		m.w32(h.meta+clsSuper, h.cls)
		m.w32(h.meta+clsISA, h.meta)
	}
	o.hosts[name] = h
	o.hostByCl[h.cls] = h
	o.hostByCl[h.meta] = h
	o.classes[name] = h.cls
	return h
}

// classSymbol resolves _OBJC_CLASS_$_X / _OBJC_METACLASS_$_X imports.
func (o *objcRuntime) classSymbol(sym string) uint32 {
	meta := strings.HasPrefix(sym, "_OBJC_METACLASS_$_")
	name := strings.TrimPrefix(strings.TrimPrefix(sym, "_OBJC_METACLASS_$_"), "_OBJC_CLASS_$_")
	h := o.hosts[name]
	if h == nil {
		// not implemented yet: a placeholder class, so the app links; using
		// it stops with a clear message
		h = o.defineHost(name, "NSObject", 4)
	}
	if meta {
		return h.meta
	}
	return h.cls
}

// constant resolves a data import: a known constant, or a fresh word.
func (o *objcRuntime) constant(sym string) uint32 {
	if p, ok := o.consts[sym]; ok {
		return p
	}
	var p uint32
	if f := constants[sym]; f != nil {
		p = f(o.m)
	} else if looksLikeStringConstant(sym) {
		p = o.m.nsStringVar(strings.TrimPrefix(sym, "_"))
	} else {
		p = o.m.malloc(64) // placeholder; reads as zero
	}
	o.consts[sym] = p
	return p
}

// constants are data imports with real values, keyed by symbol.
var constants = map[string]func(m *Machine) uint32{}

// ---- selectors ----

// sel returns the canonical selector for a name.
func (o *objcRuntime) sel(name string) uint32 {
	if s, ok := o.sels[name]; ok {
		return s
	}
	s := o.m.newCString(name)
	o.sels[name] = s
	o.selNames[s] = name
	return s
}

func (o *objcRuntime) selName(s uint32) string {
	if n, ok := o.selNames[s]; ok {
		return n
	}
	n := o.m.cstring(s)
	o.selNames[s] = n
	if _, ok := o.sels[n]; !ok {
		o.sels[n] = s
	}
	return n
}

// ---- loading the app's classes ----

func (o *objcRuntime) loadImage() error {
	m := o.m
	words := func(seg, name string) []uint32 {
		s, ok := m.Exe.Section(seg, name)
		if !ok {
			return nil
		}
		out := make([]uint32, s.Size/4)
		for i := range out {
			out[i] = m.r32(s.Addr + uint32(i)*4)
		}
		return out
	}
	// selectors: make every reference point at one canonical string
	if s, ok := m.Exe.Section("__DATA", "__objc_selrefs"); ok {
		for a := s.Addr; a < s.Addr+s.Size; a += 4 {
			n := m.cstring(m.r32(a))
			if c, ok := o.sels[n]; ok {
				m.w32(a, c)
			} else {
				o.sels[n] = m.r32(a)
				o.selNames[m.r32(a)] = n
			}
		}
	}
	for _, cls := range words("__DATA", "__objc_classlist") {
		o.classes[o.className(cls)] = cls
	}
	// non-fragile instance variables: a class compiled without knowing its
	// superclass's final size has its ivars slid past it, as the runtime
	// does when it realizes classes
	slid := map[uint32]bool{}
	var slide func(cls uint32, depth int)
	slide = func(cls uint32, depth int) {
		if cls == 0 || slid[cls] || depth > 64 || o.hostByCl[cls] != nil {
			return
		}
		slid[cls] = true
		sup := m.r32(cls + clsSuper)
		if sup == 0 || o.hostByCl[sup] != nil {
			return
		}
		slide(sup, depth+1)
		ro := m.r32(cls+clsData) &^ 3
		sro := m.r32(sup+clsData) &^ 3
		start, superSize := m.r32(ro+4), m.r32(sro+roInstSize)
		if superSize <= start {
			return
		}
		diff := superSize - start
		if l := m.r32(ro + roIvars); l != 0 {
			es, n := m.r32(l), m.r32(l+4)
			for i := uint32(0); i < n && es >= 20; i++ {
				e := l + 8 + i*es
				if offp := m.r32(e); offp != 0 {
					m.w32(offp, m.r32(offp)+diff)
				}
			}
		}
		m.w32(ro+4, start+diff)
		m.w32(ro+roInstSize, m.r32(ro+roInstSize)+diff)
	}
	for _, cls := range words("__DATA", "__objc_classlist") {
		slide(cls, 0)
	}
	for _, cat := range words("__DATA", "__objc_catlist") {
		// category_t: name, cls, instanceMethods, classMethods, protocols, props
		cls := m.r32(cat + 4)
		if cls == 0 {
			continue
		}
		if im := m.r32(cat + 8); im != 0 {
			o.addCategory(cls, im)
		}
		if cm := m.r32(cat + 12); cm != 0 {
			o.addCategory(m.r32(cls+clsISA), cm)
		}
	}
	o.loaded = true
	return nil
}

// runLoads calls the app's +load methods (classes, then categories).
func (o *objcRuntime) runLoads() {
	m := o.m
	if s, ok := m.Exe.Section("__DATA", "__objc_nlclslist"); ok {
		for a := s.Addr; a < s.Addr+s.Size && m.Halt == ""; a += 4 {
			cls := m.r32(a)
			if im, ok := o.ownMethods(m.r32(cls + clsISA))["load"]; ok && im.guest != 0 {
				m.Call(im.guest, cls, o.sel("load"))
			}
		}
	}
	if s, ok := m.Exe.Section("__DATA", "__objc_nlcatlist"); ok {
		for a := s.Addr; a < s.Addr+s.Size && m.Halt == ""; a += 4 {
			cat := m.r32(a)
			cls := m.r32(cat + 4)
			if cm := m.r32(cat + 12); cm != 0 {
				for name, im := range o.methodList(cm) {
					if name == "load" {
						m.Call(im.guest, cls, o.sel("load"))
					}
				}
			}
		}
	}
}

func (o *objcRuntime) className(cls uint32) string {
	if h := o.hostByCl[cls]; h != nil {
		return h.name
	}
	ro := o.m.r32(cls+clsData) &^ 3
	return o.m.cstring(o.m.r32(ro + roName))
}

func (o *objcRuntime) isMeta(cls uint32) bool {
	ro := o.m.r32(cls+clsData) &^ 3
	return o.m.r32(ro+roFlags)&roMeta != 0
}

func (o *objcRuntime) methodList(list uint32) map[string]impl {
	m := o.m
	out := map[string]impl{}
	if list == 0 {
		return out
	}
	ent := m.r32(list) &^ 3
	n := m.r32(list + 4)
	if ent < 12 {
		ent = 12
	}
	for i := uint32(0); i < n && m.Halt == ""; i++ {
		e := list + 8 + i*ent
		name := o.selName(m.r32(e))
		// a list can name a method twice when the linker merged a
		// category into the class: the first (category) entry wins
		if _, dup := out[name]; !dup {
			out[name] = impl{guest: m.r32(e + 8), types: m.r32(e + 4)}
		}
	}
	return out
}

func (o *objcRuntime) addCategory(cls, list uint32) {
	own := o.ownMethods(cls)
	for k, v := range o.methodList(list) {
		v.owner = cls
		own[k] = v
	}
	o.flushCache()
}

// ownMethods returns the methods a class itself defines.
func (o *objcRuntime) ownMethods(cls uint32) map[string]impl {
	if mm, ok := o.methods[cls]; ok {
		return mm
	}
	mm := map[string]impl{}
	if h := o.hostByCl[cls]; h != nil {
		src := h.inst
		if cls == h.meta {
			src = h.class
		}
		for k, f := range src {
			mm[k] = impl{host: f, owner: cls}
		}
	} else {
		ro := o.m.r32(cls+clsData) &^ 3
		for k, v := range o.methodList(o.m.r32(ro + roMethods)) {
			v.owner = cls
			mm[k] = v
		}
	}
	o.methods[cls] = mm
	return mm
}

func (o *objcRuntime) flushCache() { o.cache = map[[2]uint32]impl{} }

// lookup finds a method, starting at class cls.
func (o *objcRuntime) lookup(cls uint32, name string, sel uint32) (impl, bool) {
	key := [2]uint32{cls, sel}
	if im, ok := o.cache[key]; ok {
		return im, true
	}
	for c, n := cls, 0; c != 0 && n < 100; c, n = o.m.r32(c+clsSuper), n+1 {
		if im, ok := o.ownMethods(c)[name]; ok {
			o.cache[key] = im
			return im, true
		}
	}
	return impl{}, false
}

// isa reads an object's class.
func (o *objcRuntime) isa(obj uint32) uint32 { return o.m.r32(obj) }

// ---- messaging ----

// send dispatches a message whose receiver is in r0 and selector in r1,
// looking methods up from class start. It runs host methods at once and
// jumps to guest ones (which return straight to the caller).
func (o *objcRuntime) send(start uint32) {
	m := o.m
	self, sel := m.CPU.R[0], m.CPU.R[1]
	name := o.selName(sel)
	im, ok := o.lookup(start, name, sel)
	if !ok {
		if o.tryForward(self, sel, name) {
			return
		}
		// unknown messages stop the app with the class and selector, the
		// most useful thing to know
		o.forward(self, start, name)
		return
	}
	if im.guest != 0 {
		m.CPU.Jump(im.guest)
		return
	}
	im.host(m, self, sel)
}

func (o *objcRuntime) forward(self, cls uint32, name string) {
	m := o.m
	// -forwardingTargetForSelector: / -respondsToSelector:-style fallbacks
	// aren't modelled; stop with the details.
	kind := "-"
	if o.isMeta(cls) {
		kind = "+"
	}
	key := fmt.Sprintf("%s[%s %s]", kind, o.className(cls), name)
	m.missing[key]++
	if m.Lenient {
		if m.missing[key] == 1 {
			m.Log("ios: missing %s (returning nil)", key)
		}
		m.CPU.R[0], m.CPU.R[1] = 0, 0
		return
	}
	m.stop(fmt.Sprintf("%s[%s %s] is not implemented (called from %#x)", kind, o.className(cls), name, m.CPU.R[14]&^1))
}

// msgSend sends a message from Go and returns r0 (and r1).
func (o *objcRuntime) msgSend(self uint32, name string, args ...uint32) (uint32, uint32) {
	if self == 0 {
		return 0, 0
	}
	sel := o.sel(name)
	im, ok := o.lookup(o.isa(self), name, sel)
	if !ok {
		o.forward(self, o.isa(self), name)
		return 0, 0
	}
	if im.guest != 0 {
		if o.m.Trace {
			o.m.Log("ios: host -> [%s %s] self %#x", o.className(o.isa(self)), name, self)
		}
		return o.m.Call(im.guest, append([]uint32{self, sel}, args...)...)
	}
	c := o.m.CPU
	saved := c.R
	c.R[0], c.R[1] = self, sel
	for i := 0; i < 2 && i < len(args); i++ {
		c.R[2+i] = args[i]
	}
	if len(args) > 2 {
		// host methods with stack arguments read them through m.Arg; give
		// them a stack frame
		sp := (c.R[13] - uint32(len(args)-2)*4) &^ 7
		for i, a := range args[2:] {
			o.m.w32(sp+uint32(i)*4, a)
		}
		c.R[13] = sp
	}
	im.host(o.m, self, sel)
	r0, r1 := c.R[0], c.R[1]
	c.R = saved
	return r0, r1
}

// msgSendStret sends a message whose result is a struct of n bytes (CGRect,
// CGPoint…) from Go: a guest method gets the result buffer in r0, as
// objc_msgSend_stret passes it, and a host method through m.stretBuf.
func (o *objcRuntime) msgSendStret(self uint32, name string, n uint32) []byte {
	out := make([]byte, n)
	if self == 0 || n == 0 {
		return out
	}
	sel := o.sel(name)
	im, ok := o.lookup(o.isa(self), name, sel)
	if !ok {
		o.forward(self, o.isa(self), name)
		return out
	}
	m := o.m
	buf := m.malloc(n)
	if buf == 0 {
		return out
	}
	clear(m.bytes(buf, n))
	if im.guest != 0 {
		m.Call(im.guest, buf, self, sel)
	} else {
		c := m.CPU
		saved := c.R
		c.R[0], c.R[1] = self, sel
		prev := m.stretBuf
		m.stretBuf = buf
		im.host(m, self, sel)
		m.stretBuf = prev
		c.R = saved
	}
	copy(out, m.bytes(buf, n))
	m.free(buf)
	return out
}

// respondsTo reports whether instances (or the class, for a metaclass) of
// cls handle a selector.
func (o *objcRuntime) respondsTo(cls uint32, name string) bool {
	_, ok := o.lookup(cls, name, o.sel(name))
	return ok
}

// classByName looks a class up (app or host).
func (o *objcRuntime) classByName(name string) uint32 {
	if c, ok := o.classes[name]; ok {
		return c
	}
	if h := o.hosts[name]; h != nil {
		return h.cls
	}
	return 0
}

// instanceSize of a class.
func (o *objcRuntime) instanceSize(cls uint32) uint32 {
	if h := o.hostByCl[cls]; h != nil {
		return h.instSize
	}
	ro := o.m.r32(cls+clsData) &^ 3
	return o.m.r32(ro + roInstSize)
}

// alloc makes a zeroed instance of a class.
func (o *objcRuntime) alloc(cls uint32) uint32 {
	n := max(o.instanceSize(cls), 4)
	p := o.m.malloc(n)
	o.m.w32(p, cls)
	return p
}

// isKind reports whether obj's class is cls or a subclass of it.
func (o *objcRuntime) isKind(obj, cls uint32) bool {
	if obj == 0 {
		return false
	}
	for c, n := o.isa(obj), 0; c != 0 && n < 100; c, n = o.m.r32(c+clsSuper), n+1 {
		if c == cls {
			return true
		}
	}
	return false
}

func (o *objcRuntime) isKindName(obj uint32, name string) bool {
	return o.isKind(obj, o.classByName(name))
}

// hostOf finds the nearest host class of an object's class.
func (o *objcRuntime) hostOf(obj uint32) *hostClass {
	for c, n := o.isa(obj), 0; c != 0 && n < 100; c, n = o.m.r32(c+clsSuper), n+1 {
		if h := o.hostByCl[c]; h != nil {
			return h
		}
	}
	return nil
}

// ---- retain counts ----

func (o *objcRuntime) retain(obj uint32) uint32 {
	if obj == 0 {
		return 0
	}
	if r, ok := o.refs[obj]; ok {
		o.refs[obj] = r + 1
	} else {
		o.refs[obj] = 2
	}
	return obj
}

func (o *objcRuntime) retainCount(obj uint32) uint32 {
	if r, ok := o.refs[obj]; ok {
		return uint32(r)
	}
	return 1
}

// release drops a reference and deallocates at zero (through -dealloc, so
// the app's own dealloc methods run).
func (o *objcRuntime) release(obj uint32) {
	if obj == 0 {
		return
	}
	if o.permanent(obj) {
		return
	}
	r, ok := o.refs[obj]
	if !ok {
		r = 1
	}
	r--
	if r > 0 {
		o.refs[obj] = r
		return
	}
	delete(o.refs, obj)
	o.msgSend(obj, "dealloc")
}

// permanent objects (classes, constant strings) ignore retain counts.
func (o *objcRuntime) permanent(obj uint32) bool {
	if o.hostByCl[obj] != nil || o.classes[o.className0(obj)] == obj {
		return true
	}
	if obj < imageLimit {
		return true // in the app image: constant strings, classes
	}
	return false
}

func (o *objcRuntime) className0(obj uint32) string {
	if obj < 0x1000 || obj >= uint32(len(o.m.RAM)) {
		return ""
	}
	return ""
}

// autorelease adds obj to the innermost pool.
func (o *objcRuntime) autorelease(obj uint32) uint32 {
	if obj == 0 {
		return 0
	}
	if len(o.pools) == 0 {
		o.pools = append(o.pools, nil) // the outermost, never drained
	}
	o.pools[len(o.pools)-1] = append(o.pools[len(o.pools)-1], obj)
	return obj
}

func (o *objcRuntime) pushPool() uint32 {
	o.pools = append(o.pools, nil)
	return uint32(len(o.pools))
}

func (o *objcRuntime) popPool(token uint32) {
	for uint32(len(o.pools)) >= token && token > 0 && len(o.pools) > 0 {
		p := o.pools[len(o.pools)-1]
		o.pools = o.pools[:len(o.pools)-1]
		for _, obj := range p {
			o.release(obj)
		}
	}
}

// classNames lists the app's own classes (for the log).
func (o *objcRuntime) classNames() []string {
	var out []string
	for n, c := range o.classes {
		if o.hostByCl[c] == nil {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// looksLikeStringConstant: framework constants named ...Key, ...Notification
// and the like are NSString variables.
func looksLikeStringConstant(sym string) bool {
	s := strings.TrimPrefix(sym, "_")
	if strings.HasPrefix(s, "_") {
		return false
	}
	if strings.HasPrefix(s, "NS") && strings.HasSuffix(s, "Calendar") {
		return true // calendar identifiers
	}
	for _, suf := range []string{"Key", "Notification", "Mode", "Modes", "Domain", "Name", "Property", "Label",
		"Category", "Ambient", "Record", "Exception", "Fade", "Push", "Reveal", "MoveIn", "Forwards", "Video",
		"FromLeft", "FromRight", "FromTop", "FromBottom", "EaseInEaseOut", "EaseOut", "Attribute", "Path", "Value",
		"Code", "Identifier", "Date", "Size", "ErrorKey", "Button", "Link", "Text", "Image", "Search", "RGB565", "RGBA8",
		"Format", "Backing", "Account", "Service", "Generic", "Description", "Group", "Class", "Password", "Limit", "One",
		"Attributes", "Data", "Trait", "Calendar"} {
		if strings.HasSuffix(s, suf) {
			return true
		}
	}
	return false
}

// tryForward runs the app's own forwarding: +resolveInstanceMethod:,
// -forwardingTargetForSelector: and -forwardInvocation:. The message's
// registers are in place (self in r0, _cmd in r1).
func (o *objcRuntime) tryForward(self, sel uint32, name string) bool {
	m := o.m
	if self == 0 {
		return false
	}
	cls := o.isa(self)
	meta := o.isMeta(cls)
	resolver := "resolveInstanceMethod:"
	if meta {
		resolver = "resolveClassMethod:"
	}
	classObj := cls
	if !meta {
		classObj = cls
	}
	if !meta && m.overrides(m.r32(cls+clsISA)|0, resolver) || meta && m.overrides(cls, resolver) {
		target := cls
		if meta {
			target = self
		}
		if r, _ := o.msgSend(target, resolver, sel); r&0xff != 0 {
			if im, ok := o.lookup(cls, name, sel); ok {
				if im.guest != 0 {
					m.CPU.Jump(im.guest)
				} else {
					im.host(m, self, sel)
				}
				return true
			}
		}
	}
	_ = classObj
	if m.overrides(self, "forwardingTargetForSelector:") {
		saved := m.CPU.R
		t, _ := o.msgSend(self, "forwardingTargetForSelector:", sel)
		m.CPU.R = saved
		if t != 0 && t != self {
			m.CPU.R[0] = t
			o.send(o.isa(t))
			return true
		}
	}
	if m.overrides(self, "forwardInvocation:") {
		saved := m.CPU.R
		sigObj, _ := o.msgSend(self, "methodSignatureForSelector:", sel)
		if sigObj == 0 {
			m.CPU.R = saved
			return false
		}
		sig := o.state[sigObj].(*methodSig)
		invObj, _ := o.msgSend(o.hosts["NSInvocation"].cls, "invocationWithMethodSignature:", sigObj)
		v := o.state[invObj].(*invocation)
		// copy the arguments from the registers and stack
		m.CPU.R = saved
		idx := 0
		for i := range v.args {
			n := len(v.args[i])
			if n == 8 && idx%2 == 1 && i < len(sig.args) && (sig.args[i] == "d" || sig.args[i] == "q" || sig.args[i] == "Q") {
				idx++
			}
			for k := 0; k+4 <= n; k += 4 {
				putLE(v.args[i][k:], m.Arg(idx))
				idx++
			}
		}
		o.msgSend(self, "forwardInvocation:", invObj)
		m.CPU.R = saved
		m.CPU.R[0], m.CPU.R[1] = le32(v.ret[0:4]), le32(v.ret[4:8])
		return true
	}
	return false
}

// isClassKind reports whether the class cls is base or a subclass of it.
func (o *objcRuntime) isClassKind(cls, base uint32) bool {
	for c, n := cls, 0; c != 0 && n < 100; c, n = o.m.r32(c+clsSuper), n+1 {
		if c == base {
			return true
		}
	}
	return false
}
