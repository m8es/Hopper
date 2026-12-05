package ios

import "math"

// CATransform3D functions. A CATransform3D is 16 floats, row-major, for
// row vectors (p' = p·M); functions returning one take a result pointer in
// r0, and a transform argument fills 16 argument words.

type t3d [16]float32

func t3dMul(a, b *t3d) t3d {
	var r t3d
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			var s float32
			for k := 0; k < 4; k++ {
				s += a[i*4+k] * b[k*4+j]
			}
			r[i*4+j] = s
		}
	}
	return r
}

func t3dRotation(angle, x, y, z float32) t3d {
	l := float32(math.Sqrt(float64(x*x + y*y + z*z)))
	if l == 0 {
		return t3d(ident16())
	}
	x, y, z = x/l, y/l, z/l
	s, c := float32(math.Sin(float64(angle))), float32(math.Cos(float64(angle)))
	k := 1 - c
	return t3d{
		x*x*k + c, x*y*k + z*s, x*z*k - y*s, 0,
		y*x*k - z*s, y*y*k + c, y*z*k + x*s, 0,
		z*x*k + y*s, z*y*k - x*s, z*z*k + c, 0,
		0, 0, 0, 1}
}

func t3dInvert(a t3d) (t3d, bool) {
	// Gauss-Jordan on a 4x4
	var m [4][8]float64
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			m[i][j] = float64(a[i*4+j])
		}
		m[i][4+i] = 1
	}
	for c := 0; c < 4; c++ {
		p := c
		for r := c + 1; r < 4; r++ {
			if math.Abs(m[r][c]) > math.Abs(m[p][c]) {
				p = r
			}
		}
		if math.Abs(m[p][c]) < 1e-12 {
			return a, false
		}
		m[c], m[p] = m[p], m[c]
		d := m[c][c]
		for j := range m[c] {
			m[c][j] /= d
		}
		for r := 0; r < 4; r++ {
			if r != c && m[r][c] != 0 {
				f := m[r][c]
				for j := range m[r] {
					m[r][j] -= f * m[c][j]
				}
			}
		}
	}
	var r t3d
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			r[i*4+j] = float32(m[i][4+j])
		}
	}
	return r, true
}

func init() { extraRegistrations = append(extraRegistrations, registerCA3D) }

func registerCA3D(m *Machine) {
	reg := m.Register
	argT := func(m *Machine, i int) t3d {
		var t t3d
		for k := range t {
			t[k] = m.ArgF(i + k)
		}
		return t
	}
	ret := func(m *Machine, t t3d) {
		p := m.Arg(0)
		for k, v := range t {
			m.setF32(p+uint32(k)*4, v)
		}
		m.Ret(p)
	}
	tr := func(x, y, z float32) t3d { t := t3d(ident16()); t[12], t[13], t[14] = x, y, z; return t }
	sc := func(x, y, z float32) t3d { t := t3d(ident16()); t[0], t[5], t[10] = x, y, z; return t }
	reg("_CATransform3DMakeTranslation", func(m *Machine) { ret(m, tr(m.ArgF(1), m.ArgF(2), m.ArgF(3))) })
	reg("_CATransform3DMakeScale", func(m *Machine) { ret(m, sc(m.ArgF(1), m.ArgF(2), m.ArgF(3))) })
	reg("_CATransform3DMakeRotation", func(m *Machine) { ret(m, t3dRotation(m.ArgF(1), m.ArgF(2), m.ArgF(3), m.ArgF(4))) })
	reg("_CATransform3DTranslate", func(m *Machine) {
		t, d := argT(m, 1), tr(m.ArgF(17), m.ArgF(18), m.ArgF(19))
		ret(m, t3dMul(&d, &t))
	})
	reg("_CATransform3DScale", func(m *Machine) {
		t, d := argT(m, 1), sc(m.ArgF(17), m.ArgF(18), m.ArgF(19))
		ret(m, t3dMul(&d, &t))
	})
	reg("_CATransform3DRotate", func(m *Machine) {
		t, d := argT(m, 1), t3dRotation(m.ArgF(17), m.ArgF(18), m.ArgF(19), m.ArgF(20))
		ret(m, t3dMul(&d, &t))
	})
	reg("_CATransform3DConcat", func(m *Machine) {
		a, b := argT(m, 1), argT(m, 17)
		ret(m, t3dMul(&a, &b))
	})
	reg("_CATransform3DInvert", func(m *Machine) { r, _ := t3dInvert(argT(m, 1)); ret(m, r) })
	reg("_CATransform3DIsIdentity", func(m *Machine) { m.Ret(b2w(argT(m, 0) == t3d(ident16()))) })
	reg("_CATransform3DEqualToTransform", func(m *Machine) { m.Ret(b2w(argT(m, 0) == argT(m, 16))) })
	reg("_CATransform3DIsAffine", func(m *Machine) {
		t := argT(m, 0)
		m.Ret(b2w(t[2] == 0 && t[3] == 0 && t[6] == 0 && t[7] == 0 && t[8] == 0 && t[9] == 0 && t[10] == 1 && t[11] == 0 && t[14] == 0 && t[15] == 1))
	})
	reg("_CATransform3DMakeAffineTransform", func(m *Machine) {
		t := t3d(ident16())
		t[0], t[1], t[4], t[5], t[12], t[13] = m.ArgF(1), m.ArgF(2), m.ArgF(3), m.ArgF(4), m.ArgF(5), m.ArgF(6)
		ret(m, t)
	})
	reg("_CATransform3DGetAffineTransform", func(m *Machine) {
		t := argT(m, 1)
		p := m.Arg(0)
		for k, v := range []float32{t[0], t[1], t[4], t[5], t[12], t[13]} {
			m.setF32(p+uint32(k)*4, v)
		}
		m.Ret(p)
	})
}
