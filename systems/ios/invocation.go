package ios

import "strings"

// NSMethodSignature and NSInvocation, and -methodSignatureForSelector:.

type methodSig struct {
	ret  string
	args []string // including self and _cmd
}

type invocation struct {
	sig    *methodSig
	sigObj uint32
	args   [][]byte // argument bytes (index 0 target, 1 selector)
	ret    []byte
	retain bool
}

// parseTypes splits an Objective-C type encoding ("v12@0:4@8") into the
// return type and argument types (offsets dropped).
func parseTypes(enc string) (string, []string) {
	var parts []string
	i := 0
	for i < len(enc) {
		start := i
		_, j := typeSize(enc, i)
		if j <= i {
			j = i + 1
		}
		parts = append(parts, enc[start:j])
		i = j
		for i < len(enc) && (enc[i] >= '0' && enc[i] <= '9' || enc[i] == '-') {
			i++
		}
	}
	if len(parts) == 0 {
		return "v", nil
	}
	return parts[0], parts[1:]
}

func (o *objcRuntime) newSignature(enc string) uint32 {
	ret, args := parseTypes(enc)
	p := o.alloc(o.hosts["NSMethodSignature"].cls)
	o.state[p] = &methodSig{ret: ret, args: args}
	return p
}

// signatureFor finds a method's type encoding (guest methods carry one;
// host methods are taken to use objects throughout).
func (o *objcRuntime) signatureFor(cls uint32, name string) (string, bool) {
	sel := o.sel(name)
	im, ok := o.lookup(cls, name, sel)
	if !ok {
		return "", false
	}
	if im.guest != 0 && im.owner != 0 {
		if t := o.guestTypes(im.owner, name); t != "" {
			return t, true
		}
	}
	n := strings.Count(name, ":")
	return "@8@0:4" + strings.Repeat("@", n), true
}

// guestTypes reads the type string of a method in an app class's lists.
func (o *objcRuntime) guestTypes(cls uint32, name string) string {
	m := o.m
	if o.hostByCl[cls] != nil {
		return ""
	}
	ro := m.r32(cls+clsData) &^ 3
	list := m.r32(ro + roMethods)
	if list == 0 {
		return ""
	}
	ent := m.r32(list) &^ 3
	if ent < 12 {
		ent = 12
	}
	n := m.r32(list + 4)
	for i := uint32(0); i < n; i++ {
		e := list + 8 + i*ent
		if o.selName(m.r32(e)) == name {
			return m.cstring(m.r32(e + 4))
		}
	}
	return ""
}

func registerInvocation(m *Machine) {
	o := m.objc
	auto := o.autorelease
	sigc := o.defineHost("NSMethodSignature", "NSObject", 4)
	inv := o.defineHost("NSInvocation", "NSObject", 4)
	obj := o.hosts["NSObject"]
	msig := func(m *Machine, self, sel uint32) {
		cls := o.isa(self)
		t, ok := o.signatureFor(cls, o.selName(m.Arg(2)))
		if !ok {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newSignature(t)))
	}
	obj.inst["methodSignatureForSelector:"] = msig
	obj.class["methodSignatureForSelector:"] = msig
	obj.class["instanceMethodSignatureForSelector:"] = func(m *Machine, self, sel uint32) {
		t, ok := o.signatureFor(self, o.selName(m.Arg(2)))
		if !ok {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newSignature(t)))
	}
	sigc.class["signatureWithObjCTypes:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newSignature(m.cstring(m.Arg(2)))))
	}
	sg := func(p uint32) *methodSig {
		if s, ok := o.state[p].(*methodSig); ok {
			return s
		}
		return &methodSig{ret: "v"}
	}
	sigc.inst["numberOfArguments"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(len(sg(self).args))) }
	sigc.inst["methodReturnLength"] = func(m *Machine, self, sel uint32) {
		if sg(self).ret == "v" {
			m.Ret(0)
			return
		}
		m.Ret(objcTypeSize(sg(self).ret))
	}
	sigc.inst["methodReturnType"] = func(m *Machine, self, sel uint32) { m.Ret(o.constCString(sg(self).ret)) }
	sigc.inst["getArgumentTypeAtIndex:"] = func(m *Machine, self, sel uint32) {
		a := sg(self).args
		if i := int(m.Arg(2)); i < len(a) {
			m.Ret(o.constCString(a[i]))
			return
		}
		m.Ret(o.constCString("@"))
	}
	sigc.inst["frameLength"] = func(m *Machine, self, sel uint32) {
		n := uint32(0)
		for _, a := range sg(self).args {
			n += (objcTypeSize(a) + 3) &^ 3
		}
		m.Ret(n)
	}
	sigc.inst["isOneway"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	m.Register("_method_getNumberOfArguments", func(m *Machine) {
		_, args := parseTypes(m.cstring(m.r32(m.Arg(0) + 4)))
		m.Ret(uint32(len(args)))
	})
	m.Register("_method_getArgumentType", func(m *Machine) {
		_, args := parseTypes(m.cstring(m.r32(m.Arg(0) + 4)))
		t := "@"
		if i := int(m.Arg(1)); i < len(args) {
			t = args[i]
		}
		buf, n := m.Arg(2), int(m.Arg(3))
		if n > 0 {
			b := m.bytes(buf, uint32(n))
			copy(b, t)
			if len(t) < n {
				b[len(t)] = 0
			} else {
				b[n-1] = 0
			}
		}
	})

	iv := func(p uint32) *invocation {
		if s, ok := o.state[p].(*invocation); ok {
			return s
		}
		return &invocation{sig: &methodSig{ret: "v"}}
	}
	inv.class["invocationWithMethodSignature:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(inv.cls)
		s := sg(m.Arg(2))
		v := &invocation{sig: s, sigObj: o.retain(m.Arg(2)), args: make([][]byte, max(2, len(s.args)))}
		for i := range v.args {
			sz := uint32(4)
			if i < len(s.args) {
				sz = max(objcTypeSize(s.args[i]), 4)
			}
			v.args[i] = make([]byte, sz)
		}
		v.ret = make([]byte, max(objcTypeSize(s.ret), 8))
		o.state[p] = v
		m.Ret(auto(p))
	}
	inv.inst["methodSignature"] = func(m *Machine, self, sel uint32) { m.Ret(iv(self).sigObj) }
	setWord := func(v *invocation, i int, w uint32) {
		for len(v.args) <= i {
			v.args = append(v.args, make([]byte, 4))
		}
		putLE(v.args[i], w)
	}
	inv.inst["setTarget:"] = func(m *Machine, self, sel uint32) { setWord(iv(self), 0, m.Arg(2)) }
	inv.inst["target"] = func(m *Machine, self, sel uint32) { m.Ret(le32(iv(self).args[0])) }
	inv.inst["setSelector:"] = func(m *Machine, self, sel uint32) { setWord(iv(self), 1, m.Arg(2)) }
	inv.inst["selector"] = func(m *Machine, self, sel uint32) { m.Ret(le32(iv(self).args[1])) }
	inv.inst["setArgument:atIndex:"] = func(m *Machine, self, sel uint32) {
		v := iv(self)
		i := int(m.Arg(3))
		for len(v.args) <= i {
			v.args = append(v.args, make([]byte, 4))
		}
		copy(v.args[i], m.bytes(m.Arg(2), uint32(len(v.args[i]))))
		if v.retain && i >= 2 && i < len(v.sig.args) && strings.HasPrefix(v.sig.args[i], "@") {
			o.retain(le32(v.args[i]))
		}
	}
	inv.inst["getArgument:atIndex:"] = func(m *Machine, self, sel uint32) {
		v := iv(self)
		if i := int(m.Arg(3)); i < len(v.args) {
			copy(m.bytes(m.Arg(2), uint32(len(v.args[i]))), v.args[i])
		}
	}
	inv.inst["retainArguments"] = func(m *Machine, self, sel uint32) {
		v := iv(self)
		if v.retain {
			return
		}
		v.retain = true
		o.retain(le32(v.args[0]))
		for i := 2; i < len(v.args) && i < len(v.sig.args); i++ {
			if strings.HasPrefix(v.sig.args[i], "@") {
				o.retain(le32(v.args[i]))
			}
		}
	}
	inv.inst["argumentsRetained"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(iv(self).retain)) }
	invoke := func(m *Machine, self, target uint32) {
		v := iv(self)
		selName := o.selName(le32(v.args[1]))
		var words []uint32
		for i := 2; i < len(v.args); i++ {
			b := v.args[i]
			if len(b) == 8 && len(words)%2 == 1 && i < len(v.sig.args) && (v.sig.args[i] == "d" || v.sig.args[i] == "q" || v.sig.args[i] == "Q") {
				words = append(words, 0) // doubles go in an even register pair
			}
			for k := 0; k+4 <= len(b); k += 4 {
				words = append(words, le32(b[k:]))
			}
		}
		if target == 0 {
			return
		}
		r0, r1 := o.msgSend(target, selName, words...)
		putLE(v.ret[0:4], r0)
		putLE(v.ret[4:8], r1)
	}
	inv.inst["invoke"] = func(m *Machine, self, sel uint32) { invoke(m, self, le32(iv(self).args[0])) }
	inv.inst["invokeWithTarget:"] = func(m *Machine, self, sel uint32) { invoke(m, self, m.Arg(2)) }
	inv.inst["getReturnValue:"] = func(m *Machine, self, sel uint32) {
		v := iv(self)
		n := objcTypeSize(v.sig.ret)
		if n == 0 || v.sig.ret == "v" {
			return
		}
		copy(m.bytes(m.Arg(2), n), v.ret)
	}
	inv.inst["setReturnValue:"] = func(m *Machine, self, sel uint32) {
		v := iv(self)
		copy(v.ret, m.bytes(m.Arg(2), max(objcTypeSize(v.sig.ret), 4)))
	}
	inv.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if v, ok := o.state[self].(*invocation); ok {
			if v.retain {
				o.release(le32(v.args[0]))
				for i := 2; i < len(v.args) && i < len(v.sig.args); i++ {
					if strings.HasPrefix(v.sig.args[i], "@") {
						o.release(le32(v.args[i]))
					}
				}
			}
			o.release(v.sigObj)
		}
		delete(o.state, self)
		m.free(self)
	}
}

func init() { extraRegistrations = append(extraRegistrations, registerInvocation) }
