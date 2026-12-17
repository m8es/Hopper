package gles

import (
	"math"
	"testing"
)

// TestTexEnvCombine: GL_COMBINE and GL_BLEND with the constant colour, on
// the calling core and the second one.
func TestTexEnvCombine(t *testing.T) {
	fb := math.Float32bits
	draw := func(async bool, setup func(call func(string, ...uint32), m fakeMem)) [4]byte {
		g := New(8, 8)
		g.SetAsync(async)
		defer g.SetAsync(false)
		m := make(fakeMem, 4096)
		call := func(name string, a ...uint32) {
			var r [4]uint32
			copy(r[:], a)
			for i := 4; i < len(a); i++ {
				m.W32(3000+uint32(i-4)*4, a[i])
			}
			g.Call(id(t, name), &r, 3000, m)
		}
		call("eglCreateContext")
		call("glMatrixMode", 0x1701)
		call("glLoadIdentity")
		call("glOrthof", fb(0), fb(8), fb(0), fb(8), fb(-1), fb(1))
		call("glMatrixMode", 0x1700)
		// a 1x1 texture, texel (0.5, 1, 0, 0.5)
		copy(m[1000:], []byte{128, 255, 0, 128})
		call("glGenTextures", 1, 900)
		n, _ := m.R32(900)
		call("glBindTexture", 0xDE1, n)
		call("glTexImage2D", 0xDE1, 0, 0x1908, 1, 1, 0, 0x1908, 0x1401, 1000)
		call("glTexParameteri", 0xDE1, 0x2801, 0x2600)
		call("glTexParameteri", 0xDE1, 0x2800, 0x2600)
		call("glEnable", 0xDE1)
		setup(call, m)
		for i, v := range []float32{0, 0, 8, 0, 0, 8, 8, 8} {
			m.W32(400+uint32(i)*4, fb(v))
		}
		for i, v := range []float32{0, 0, 1, 0, 0, 1, 1, 1} {
			m.W32(500+uint32(i)*4, fb(v))
		}
		call("glEnableClientState", 0x8074)
		call("glEnableClientState", 0x8078)
		call("glVertexPointer", 2, 0x1406, 0, 400)
		call("glTexCoordPointer", 2, 0x1406, 0, 500)
		call("glColor4f", fb(1), fb(0.5), fb(1), fb(1))
		call("glDrawArrays", 5, 0, 4)
		call("eglSwapBuffers")
		p := g.Front[(4*8+4)*4:]
		return [4]byte{p[0], p[1], p[2], p[3]}
	}
	envColor := func(call func(string, ...uint32), m fakeMem, k [4]float32) {
		for i, v := range k {
			m.W32(600+uint32(i)*4, fb(v))
		}
		call("glTexEnvfv", 0x2300, 0x2201, 600)
	}
	near := func(a, b byte) bool { d := int(a) - int(b); return d >= -2 && d <= 2 }
	for _, c := range []struct {
		name  string
		setup func(call func(string, ...uint32), m fakeMem)
		want  [3]byte
	}{
		{"modulate", func(call func(string, ...uint32), m fakeMem) {}, [3]byte{128, 128, 0}},
		{"combine texture x constant (Clam Prix)", func(call func(string, ...uint32), m fakeMem) {
			envColor(call, m, [4]float32{0.5, 0.5, 1, 1})
			call("glTexEnvx", 0x2300, 0x2200, 0x8570)
			call("glTexEnvx", 0x2300, 0x8571, 0x2100)
			call("glTexEnvx", 0x2300, 0x8580, 0x1702)
			call("glTexEnvx", 0x2300, 0x8581, 0x8576)
		}, [3]byte{64, 128, 0}},
		{"combine replace primary", func(call func(string, ...uint32), m fakeMem) {
			call("glTexEnvx", 0x2300, 0x2200, 0x8570)
			call("glTexEnvx", 0x2300, 0x8571, 0x1E01)
			call("glTexEnvx", 0x2300, 0x8580, 0x8577)
		}, [3]byte{255, 128, 255}},
		{"blend", func(call func(string, ...uint32), m fakeMem) {
			envColor(call, m, [4]float32{0, 0, 1, 1})
			call("glTexEnvx", 0x2300, 0x2200, 0x0BE2)
		}, [3]byte{128, 0, 255}}, // prim*(1-tex) + k*tex
	} {
		for _, async := range []bool{false, true} {
			got := draw(async, c.setup)
			if !near(got[0], c.want[0]) || !near(got[1], c.want[1]) || !near(got[2], c.want[2]) {
				t.Errorf("%s (second core %v): %v, want %v", c.name, async, got[:3], c.want)
			}
		}
	}
}
