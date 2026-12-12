package ios

import "math"

// OpenGL ES 1's fixed-point ("x") calls, which take 16.16 numbers where
// the "f" calls take floats: each changes its arguments to floats and
// runs the "f" call. LeapFrog's engine draws its whole frame with them.

func init() { extraRegistrations = append(extraRegistrations, registerGLFixed) }

func registerGLFixed(m *Machine) {
	// fx changes arguments [from, to) from fixed to float in place; the
	// stack ones are the caller's argument area, the callee's to use
	fx := func(m *Machine, from, to int) {
		for i := from; i < to; i++ {
			v := math.Float32bits(float32(int32(m.Arg(i))) / 65536)
			if i < 4 {
				m.CPU.R[i] = v
			} else {
				m.w32(m.CPU.R[13]+uint32(i-4)*4, v)
			}
		}
	}
	for _, c := range []struct {
		x, f     string
		from, to int
	}{
		{"glOrthox", "glOrthof", 0, 6},
		{"glFrustumx", "glFrustumf", 0, 6},
		{"glTranslatex", "glTranslatef", 0, 3},
		{"glScalex", "glScalef", 0, 3},
		{"glRotatex", "glRotatef", 0, 4},
		{"glColor4x", "glColor4f", 0, 4},
		{"glClearColorx", "glClearColor", 0, 4},
		{"glNormal3x", "glNormal3f", 0, 3},
		{"glAlphaFuncx", "glAlphaFunc", 1, 2},
		{"glLineWidthx", "glLineWidth", 0, 1},
		{"glPointSizex", "glPointSize", 0, 1},
		{"glClearDepthx", "glClearDepthf", 0, 1},
		{"glDepthRangex", "glDepthRangef", 0, 2},
		{"glPolygonOffsetx", "glPolygonOffset", 0, 2},
		{"glSampleCoveragex", "glSampleCoverage", 0, 1},
	} {
		f, from, to := m.importFn("_"+c.f), c.from, c.to
		h := func(m *Machine) { fx(m, from, to); f(m) }
		m.Register("_"+c.x, h)
		m.Register("_"+c.x+"OES", h)
	}
	// lighting and the rest of ES 1's fixed-function extras, which
	// Hopper's drawing leaves out (as it does their float forms)
	for _, n := range []string{"glMaterialx", "glMaterialxv", "glLightx", "glLightxv", "glLightModelxv", "glTexParameterxv",
		"glPointParameterx", "glPointParameterxv", "glClipPlanex", "glTexEnvxv", "glFogxv"} {
		if _, ok := m.importIdx["_"+n]; !ok || m.imports[m.importIdx["_"+n]].fn == nil {
			m.Register("_"+n, func(m *Machine) {})
		}
	}
	// a matrix of 16 fixed numbers: copy it out as floats
	var tmp uint32
	for _, n := range []string{"LoadMatrix", "MultMatrix"} {
		f := m.importFn("_gl" + n + "f")
		h := func(m *Machine) {
			if tmp == 0 {
				tmp = m.malloc(64)
			}
			p := m.Arg(0)
			for i := uint32(0); i < 16; i++ {
				m.w32(tmp+4*i, math.Float32bits(float32(int32(m.r32(p+4*i)))/65536))
			}
			m.CPU.R[0] = tmp
			f(m)
		}
		m.Register("_gl"+n+"x", h)
		m.Register("_gl"+n+"xOES", h)
	}
}
