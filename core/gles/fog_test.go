package gles

import (
	"math"
	"testing"
)

// Linear fog: a white quad at eye depth 5 with fog from 0 to 10 in red comes
// out half white, half red.
func TestLinearFog(t *testing.T) {
	g := New(32, 32)
	m := make(fakeMem, 4096)
	call := func(name string, a ...uint32) uint32 {
		var r [4]uint32
		copy(r[:], a)
		for i := 4; i < len(a); i++ {
			m.W32(3000+uint32(i-4)*4, a[i])
		}
		v, ok := g.Call(id(t, name), &r, 3000, m)
		if !ok {
			t.Fatalf("%s faulted", name)
		}
		return v
	}
	f := func(x float32) uint32 { return math.Float32bits(x) }
	call("eglCreateContext")
	call("glMatrixMode", 0x1701)
	call("glLoadIdentity")
	call("glOrthof", f(0), f(32), f(32), f(0), f(0), f(20))
	call("glMatrixMode", 0x1700)
	call("glLoadIdentity")
	pos := []float32{4, 4, -5, 28, 4, -5, 4, 28, -5, 28, 28, -5}
	for i := range pos {
		m.W32(400+uint32(i)*4, f(pos[i]))
	}
	for i, v := range []float32{1, 0, 0, 1} {
		m.W32(600+uint32(i)*4, f(v))
	}
	call("glEnable", 0x0B60)
	call("glFogx", 0x0B65, 0x2601)
	call("glFogf", 0x0B63, f(0))
	call("glFogf", 0x0B64, f(10))
	call("glFogfv", 0x0B66, 600)
	call("glColor4f", f(1), f(1), f(1), f(1))
	call("glEnableClientState", 0x8074)
	call("glVertexPointer", 3, 0x1406, 0, 400)
	call("glDrawArrays", 5, 0, 4)
	call("eglSwapBuffers")
	p := g.Front[(16*32+16)*4:]
	got := [3]byte{p[0], p[1], p[2]}
	if got[0] < 250 || got[1] < 120 || got[1] > 135 || got[2] < 120 || got[2] > 135 {
		t.Fatalf("fogged pixel %v, want about [255 128 128]", got)
	}
}
