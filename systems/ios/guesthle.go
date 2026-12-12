package ios

// Functions of an Android app's own libraries that Hopper runs in Go in
// place of the app's code: small routines called millions of times, whose
// guest code is slow (VTech's InnoTab layer, libUnitab.so, is built
// without optimisation and in Thumb code, which the translator leaves to
// the interpreter). Each does exactly what the guest code does.
//
// The function's first instructions are replaced with a jump to a host
// stub; the stub returns to the caller.

var guestHLE = map[string]HostFunc{
	// VTEmuRender2D::convertYuvToRgb(y, u, v, r&, g&, b&): BT.601 in
	// 8.8 fixed point, each channel clamped to 0..255
	"_ZN13VTEmuRender2D15convertYuvToRgbEjjjRjS0_S0_": func(m *Machine) {
		r, g, b := vtYUVToRGB(m.Arg(1), m.Arg(2), m.Arg(3))
		m.w32(m.Arg(4), r)
		m.w32(m.Arg(5), g)
		m.w32(m.Arg(6), b)
		m.Ret(0)
	},
	// VTEmuRender2D::convertYuvToRgb(y, u, v): the same as 0xAABBGGRR
	"_ZN13VTEmuRender2D15convertYuvToRgbEjjj": func(m *Machine) {
		r, g, b := vtYUVToRGB(m.Arg(1), m.Arg(2), m.Arg(3))
		m.Ret(r | g<<8 | b<<16 | 0xff000000)
	},
}

func vtYUVToRGB(y, u, v uint32) (r, g, b uint32) {
	clamp := func(x uint32) uint32 {
		switch s := int32(x) >> 8; {
		case s >= 256:
			return 255
		case s < 0:
			return 0
		default:
			return uint32(s)
		}
	}
	r = clamp(v*0x167 + y<<8 - 0xb374)
	g = clamp(y<<8 - u*0x58 - v*0xb7 + 0x876d)
	b = clamp(u*0x1c5 + y<<8 - 0xe2d1)
	return
}

// installGuestHLE puts the jumps in the loaded libraries.
func (m *Machine) installGuestHLE() {
	for _, l := range m.libs {
		for name, fn := range guestHLE {
			a, ok := l.Exports[name]
			if !ok || a == 0 {
				continue
			}
			m.Register("hle:"+name, fn)
			m.jumpTo(a, m.stubFor("hle:"+name))
		}
	}
}

// jumpTo writes, at the start of the function at addr (bit 0 set for
// Thumb code), a jump to target (ARM code).
func (m *Machine) jumpTo(addr, target uint32) {
	if addr&1 == 0 {
		m.w32(addr, 0xe51ff004) // ldr pc, [pc, #-4]
		m.w32(addr+4, target)
		return
	}
	a := addr &^ 1
	if a&2 != 0 {
		m.w16(a, 0xbf00) // nop: the load's literal must be word aligned
		a += 2
	}
	m.w16(a, 0xf8df) // ldr.w pc, [pc, #0]
	m.w16(a+2, 0xf000)
	m.w32(a+4, target)
}
