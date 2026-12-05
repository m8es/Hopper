package ios

// Blocks (closures). A block is: isa, flags, reserved, invoke, descriptor;
// the descriptor is: reserved, size, then copy and dispose helpers when
// flags has BLOCK_HAS_COPY_DISPOSE.

const (
	blockHasCopyDispose = 1 << 25
	blockIsGlobal       = 1 << 28
)

func (o *objcRuntime) blockClass(name string) uint32 {
	h := o.hosts[name]
	if h == nil {
		h = o.defineHost(name, "NSObject", 4)
		h.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) { m.Ret(o.copyBlock(self)) }
		h.inst["copy"] = h.inst["copyWithZone:"]
		h.inst["dealloc"] = func(m *Machine, self, sel uint32) {
			_ = m
			flags := m.r32(self + 4)
			if flags&blockHasCopyDispose != 0 {
				desc := m.r32(self + 16)
				if dispose := m.r32(desc + 12); dispose != 0 {
					m.Call(dispose, self)
				}
			}
			m.free(self)
		}
		h.inst["release"] = func(m *Machine, self, sel uint32) {
			if o.isa(self) == o.hosts["__NSMallocBlock__"].cls {
				o.release(self)
			}
		}
		h.inst["retain"] = func(m *Machine, self, sel uint32) {
			if o.isa(self) == o.hosts["__NSMallocBlock__"].cls {
				o.retain(self)
			}
			m.Ret(self)
		}
	}
	return h.cls
}

// copyBlock moves a stack block to the heap (or retains a heap one).
func (o *objcRuntime) copyBlock(b uint32) uint32 {
	m := o.m
	if b == 0 {
		return 0
	}
	flags := m.r32(b + 4)
	if flags&blockIsGlobal != 0 {
		return b
	}
	malloc := o.blockClass("__NSMallocBlock__")
	if o.isa(b) == malloc {
		return o.retain(b)
	}
	desc := m.r32(b + 16)
	size := m.r32(desc + 4)
	p := m.malloc(size)
	copy(m.RAM[p:p+size], m.RAM[b:b+size])
	m.w32(p, malloc)
	if flags&blockHasCopyDispose != 0 {
		if cp := m.r32(desc + 8); cp != 0 {
			m.Call(cp, p, b)
		}
	}
	return p
}

// callBlock invokes a block with arguments.
func (o *objcRuntime) callBlock(b uint32, args ...uint32) (uint32, uint32) {
	if b == 0 {
		return 0, 0
	}
	return o.m.Call(o.m.r32(b+12), append([]uint32{b}, args...)...)
}
