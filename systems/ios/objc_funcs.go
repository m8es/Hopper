package ios

// The runtime's C functions (libobjc).

func registerObjC(m *Machine) {
	o := m.objc
	m.Register("_objc_msgSend", func(m *Machine) {
		self := m.CPU.R[0]
		if self == 0 {
			m.CPU.R[1] = 0
			return
		}
		o.send(o.isa(self))
	})
	// struct objc_super { id receiver; Class cls; }
	m.Register("_objc_msgSendSuper2", func(m *Machine) { // cls is the current class
		sup := m.CPU.R[0]
		m.CPU.R[0] = m.r32(sup)
		o.send(m.r32(m.r32(sup+4) + clsSuper))
	})
	m.Register("_objc_msgSendSuper", func(m *Machine) { // cls is the superclass
		sup := m.CPU.R[0]
		m.CPU.R[0] = m.r32(sup)
		o.send(m.r32(sup + 4))
	})
	// struct returns: r0 is the result buffer, self and _cmd follow
	stret := func(super, super2 bool) HostFunc {
		return func(m *Machine) {
			c := m.CPU
			buf, self, sel := c.R[0], c.R[1], c.R[2]
			var start uint32
			if super || super2 {
				sup := self
				self = m.r32(sup)
				start = m.r32(sup + 4)
				if super2 {
					start = m.r32(start + clsSuper)
				}
			} else {
				if self == 0 {
					return // the buffer stays as the caller left it (zeroed by convention)
				}
				start = o.isa(self)
			}
			name := o.selName(sel)
			im, ok := o.lookup(start, name, sel)
			if !ok {
				o.forward(self, start, name)
				return
			}
			if im.guest != 0 {
				c.R[1] = self
				c.Jump(im.guest)
				return
			}
			// host struct-returning methods take the buffer as m.Arg(0)
			// after shifting: call with r0=buf, then self/sel in r1/r2
			hostStret(m, im.host, buf, self, sel)
		}
	}
	m.Register("_objc_msgSend_stret", stret(false, false))
	m.Register("_objc_msgSendSuper_stret", stret(true, false))
	m.Register("_objc_msgSendSuper2_stret", stret(false, true))

	m.Register("_objc_getClass", func(m *Machine) { m.Ret(o.classByName(m.cstring(m.Arg(0)))) })
	m.Register("_objc_lookUpClass", func(m *Machine) { m.Ret(o.classByName(m.cstring(m.Arg(0)))) })
	m.Register("_NSClassFromString", func(m *Machine) { m.Ret(o.classByName(o.str(m.Arg(0)))) })
	m.Register("_NSStringFromClass", func(m *Machine) {
		if m.Arg(0) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(o.autorelease(o.newString(o.className(m.Arg(0)))))
	})
	m.Register("_NSSelectorFromString", func(m *Machine) { m.Ret(o.sel(o.str(m.Arg(0)))) })
	m.Register("_NSStringFromSelector", func(m *Machine) { m.Ret(o.autorelease(o.newString(o.selName(m.Arg(0))))) })
	m.Register("_sel_registerName", func(m *Machine) { m.Ret(o.sel(m.cstring(m.Arg(0)))) })
	m.Register("_sel_getUid", func(m *Machine) { m.Ret(o.sel(m.cstring(m.Arg(0)))) })
	m.Register("_sel_getName", func(m *Machine) { m.Ret(m.Arg(0)) })
	m.Register("_object_getClass", func(m *Machine) {
		if m.Arg(0) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(o.isa(m.Arg(0)))
	})
	m.Register("_object_getClassName", func(m *Machine) {
		m.Ret(m.r32(m.r32(o.isa(m.Arg(0))+clsData)&^3 + roName))
	})
	m.Register("_class_getName", func(m *Machine) {
		if h := o.hostByCl[m.Arg(0)]; h != nil {
			m.Ret(m.r32(m.r32(h.cls+clsData)&^3 + roName))
			return
		}
		m.Ret(m.r32(m.r32(m.Arg(0)+clsData)&^3 + roName))
	})
	m.Register("_class_getSuperclass", func(m *Machine) { m.Ret(m.r32(m.Arg(0) + clsSuper)) })
	m.Register("_class_respondsToSelector", func(m *Machine) {
		m.Ret(b2w(o.respondsTo(m.Arg(0), o.selName(m.Arg(1)))))
	})
	m.Register("_objc_retain", func(m *Machine) { m.Ret(o.retain(m.Arg(0))) })
	m.Register("_objc_release", func(m *Machine) { o.release(m.Arg(0)) })
	m.Register("_objc_autorelease", func(m *Machine) { m.Ret(o.autorelease(m.Arg(0))) })
	m.Register("_objc_retainAutorelease", func(m *Machine) { m.Ret(o.autorelease(o.retain(m.Arg(0)))) })
	m.Register("_objc_retainAutoreleasedReturnValue", func(m *Machine) { m.Ret(o.retain(m.Arg(0))) })
	m.Register("_objc_autoreleaseReturnValue", func(m *Machine) { m.Ret(o.autorelease(m.Arg(0))) })
	m.Register("_objc_autoreleasePoolPush", func(m *Machine) { m.Ret(o.pushPool()) })
	m.Register("_objc_autoreleasePoolPop", func(m *Machine) { o.popPool(m.Arg(0)) })
	m.Register("_objc_storeStrong", func(m *Machine) {
		p, v := m.Arg(0), m.Arg(1)
		old := m.r32(p)
		o.retain(v)
		m.w32(p, v)
		o.release(old)
	})
	m.Register("_objc_setProperty", func(m *Machine) {
		// (self, _cmd, offset, newValue, atomic, copy)
		self, off, v, cp := m.Arg(0), m.Arg(2), m.Arg(3), m.Arg(5)
		if cp != 0 && v != 0 {
			v, _ = o.msgSend(v, "copy")
		} else {
			o.retain(v)
		}
		old := m.r32(self + off)
		m.w32(self+off, v)
		o.release(old)
	})
	m.Register("_objc_getProperty", func(m *Machine) {
		// (self, _cmd, offset, atomic)
		m.Ret(m.r32(m.Arg(0) + m.Arg(2)))
	})
	m.Register("_objc_copyStruct", func(m *Machine) {
		copy(m.bytes(m.Arg(0), m.Arg(2)), m.bytes(m.Arg(1), m.Arg(2)))
	})
	m.Register("_objc_setAssociatedObject", func(m *Machine) {
		obj, key, v := m.Arg(0), m.Arg(1), m.Arg(2)
		if o.assoc[obj] == nil {
			o.assoc[obj] = map[uint32]uint32{}
		}
		o.retain(v)
		o.release(o.assoc[obj][key])
		o.assoc[obj][key] = v
	})
	m.Register("_objc_getAssociatedObject", func(m *Machine) { m.Ret(o.assoc[m.Arg(0)][m.Arg(1)]) })
	m.Register("_objc_enumerationMutation", func(m *Machine) { m.stop("a collection changed while it was being enumerated") })
	m.Register("_objc_sync_enter", func(m *Machine) { m.Ret(0) })
	m.Register("_objc_sync_exit", func(m *Machine) { m.Ret(0) })
	m.Register("_objc_exception_throw", func(m *Machine) {
		m.stop("the app threw an Objective-C exception: " + o.describe(m.Arg(0)))
	})
	m.Register("_objc_exception_rethrow", func(m *Machine) { m.stop("the app rethrew an Objective-C exception") })
	m.Register("_objc_begin_catch", func(m *Machine) { m.Ret(m.r32(m.Arg(0))) })
	m.Register("_objc_end_catch", func(m *Machine) {})
	m.Register("_objc_terminate", func(m *Machine) { m.stop("objc_terminate") })
	m.Register("_class_getInstanceMethod", func(m *Machine) { m.Ret(o.methodHandle(m.Arg(0), m.Arg(1))) })
	m.Register("_class_getClassMethod", func(m *Machine) { m.Ret(o.methodHandle(m.r32(m.Arg(0)), m.Arg(1))) })
	m.Register("_method_getImplementation", func(m *Machine) { m.Ret(m.r32(m.Arg(0) + 8)) })
	m.Register("_class_getMethodImplementation", func(m *Machine) {
		im, ok := o.lookup(m.Arg(0), o.selName(m.Arg(1)), m.Arg(1))
		if ok && im.guest != 0 {
			m.Ret(im.guest)
			return
		}
		m.Ret(m.stubFor("_objc_msgSend")) // calling it sends the message
	})
	m.Register("_method_exchangeImplementations", func(m *Machine) {
		a, b := m.Arg(0), m.Arg(1)
		ia, ib := m.r32(a+8), m.r32(b+8)
		m.w32(a+8, ib)
		m.w32(b+8, ia)
		o.methods = map[uint32]map[string]impl{}
		o.flushCache()
	})
	m.Register("_class_addMethod", func(m *Machine) {
		cls, sel, imp := m.Arg(0), m.Arg(1), m.Arg(2)
		own := o.ownMethods(cls)
		name := o.selName(sel)
		if _, ok := own[name]; ok {
			m.Ret(0)
			return
		}
		own[name] = impl{guest: imp, owner: cls}
		o.flushCache()
		m.Ret(1)
	})
	m.Register("_class_replaceMethod", func(m *Machine) {
		cls, sel, imp := m.Arg(0), m.Arg(1), m.Arg(2)
		own := o.ownMethods(cls)
		name := o.selName(sel)
		old := own[name]
		own[name] = impl{guest: imp, owner: cls}
		o.flushCache()
		m.Ret(old.guest)
	})
}

// methodHandle returns a Method (method_t-like: name, types, imp) for a
// selector, or 0.
func (o *objcRuntime) methodHandle(cls, sel uint32) uint32 {
	name := o.selName(sel)
	im, ok := o.lookup(cls, name, sel)
	if !ok {
		return 0
	}
	h := o.m.malloc(12)
	o.m.w32(h, sel)
	imp := im.guest
	if imp == 0 {
		imp = o.m.stubFor("_objc_msgSend")
	}
	o.m.w32(h+8, imp)
	return h
}

// hostStret calls a struct-returning host method: the method sees self and
// _cmd in r0/r1 and the result buffer through m.StretBuf.
func hostStret(m *Machine, f Method, buf, self, sel uint32) {
	c := m.CPU
	saved := c.R
	// shift the arguments down so m.Arg(2) is the first real argument
	c.R[0], c.R[1], c.R[2] = self, sel, saved[3]
	sp := c.R[13]
	c.R[3] = m.r32(sp)
	c.R[13] = sp + 4
	m.stretBuf = buf
	f(m, self, sel)
	m.stretBuf = 0
	c.R = saved
}

func b2w(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}
