package ios

// The stencil buffer: 8 bits a pixel beside the depth buffer. Unity's UI
// masks (a scrolling list, a panel's rounded corners) draw the mask's shape
// into it and then draw only where it was drawn.

const glSTENCIL_TEST = 0x0B90

// stencilState is the stencil part of the GL state.
type stencilState struct {
	fn, ref, valMask    uint32
	sfail, zfail, zpass uint32
	writeMask           uint32
	clear               uint8
}

func defaultStencil() stencilState {
	return stencilState{fn: 0x0207, valMask: 0xff, sfail: 0x1E00, zfail: 0x1E00, zpass: 0x1E00, writeMask: 0xff}
}

// stencilOf is the stencil buffer of a framebuffer, if it has one the size
// of its colour.
func (c *glCtx) stencilOf(fbo uint32) []uint8 {
	f := c.fbos[fbo]
	if f == nil {
		return nil
	}
	col, _ := c.target(fbo)
	if col == nil {
		return nil
	}
	for _, id := range []uint32{f.stencil, f.depth} {
		if rb := c.share.rb[id]; rb != nil && len(rb.sten) == col.w*col.h {
			return rb.sten
		}
	}
	return nil
}

func stencilFuncPass(fn uint32, ref, v uint32) bool {
	switch fn {
	case 0x0200:
		return false
	case 0x0201:
		return ref < v
	case 0x0202:
		return ref == v
	case 0x0203:
		return ref <= v
	case 0x0204:
		return ref > v
	case 0x0205:
		return ref != v
	case 0x0206:
		return ref >= v
	}
	return true
}

func (d *drawState) stencilOp(pi int, op uint32) {
	s := &d.sten[pi]
	v := uint32(*s)
	switch op {
	case 0x1E00: // KEEP
		return
	case 0: // ZERO
		v = 0
	case 0x1E01: // REPLACE
		v = d.st.ref
	case 0x1E02: // INCR
		v = min(v+1, 255)
	case 0x1E03: // DECR
		if v > 0 {
			v--
		}
	case 0x150A: // INVERT
		v = ^v & 0xff
	case 0x8507: // INCR_WRAP
		v = (v + 1) & 0xff
	case 0x8508: // DECR_WRAP
		v = (v - 1) & 0xff
	}
	m := d.st.writeMask & 0xff
	*s = uint8(uint32(*s)&^m | v&m)
}

// testDepthStencil runs the stencil and depth tests for pixel pi at depth
// z. When it reports true the fragment is drawn, and stencilPassed must
// follow if it isn't then discarded.
func (d *drawState) testDepthStencil(pi int, z float32) bool {
	if !d.stOn {
		return !d.depthTest || depthPass(d.dFunc, z, d.dep[pi])
	}
	m := d.st.valMask & 0xff
	if !stencilFuncPass(d.st.fn, d.st.ref&m, uint32(d.sten[pi])&m) {
		d.stencilOp(pi, d.st.sfail)
		return false
	}
	if d.depthTest && !depthPass(d.dFunc, z, d.dep[pi]) {
		d.stencilOp(pi, d.st.zfail)
		return false
	}
	return true
}

// stencilPassed applies the stencil's pass operation to a drawn fragment.
func (d *drawState) stencilPassed(pi int) {
	if d.stOn {
		d.stencilOp(pi, d.st.zpass)
	}
}

func registerStencil(m *Machine, c func() *glCtx) {
	reg := m.Register
	front := func(face uint32) bool { return face == 0x0404 || face == 0x0408 } // FRONT, FRONT_AND_BACK
	reg("_glStencilFunc", func(m *Machine) {
		s := &c().st
		s.fn, s.ref, s.valMask = m.Arg(0), m.Arg(1), m.Arg(2)
	})
	reg("_glStencilFuncSeparate", func(m *Machine) {
		if front(m.Arg(0)) {
			s := &c().st
			s.fn, s.ref, s.valMask = m.Arg(1), m.Arg(2), m.Arg(3)
		}
	})
	reg("_glStencilOp", func(m *Machine) {
		s := &c().st
		s.sfail, s.zfail, s.zpass = m.Arg(0), m.Arg(1), m.Arg(2)
	})
	reg("_glStencilOpSeparate", func(m *Machine) {
		if front(m.Arg(0)) {
			s := &c().st
			s.sfail, s.zfail, s.zpass = m.Arg(1), m.Arg(2), m.Arg(3)
		}
	})
	reg("_glStencilMask", func(m *Machine) { c().st.writeMask = m.Arg(0) })
	reg("_glStencilMaskSeparate", func(m *Machine) {
		if front(m.Arg(0)) {
			c().st.writeMask = m.Arg(1)
		}
	})
	reg("_glClearStencil", func(m *Machine) { c().st.clear = uint8(m.Arg(0)) })
}
