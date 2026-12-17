package gles

import (
	"math"
	"testing"
)

// TestGetMatrix: games read the modelview matrix back (Clam Prix builds
// its kart's skinning matrices from it), so glGet* must return it.
func TestGetMatrix(t *testing.T) {
	g := New(16, 16)
	m := make(fakeMem, 4096)
	call := func(name string, a ...uint32) {
		var r [4]uint32
		copy(r[:], a)
		g.Call(id(t, name), &r, 3000, m)
	}
	fb := math.Float32bits
	call("eglCreateContext")
	call("glMatrixMode", 0x1700)
	call("glLoadIdentity")
	call("glTranslatef", fb(1.5), fb(-2), fb(3))
	call("glGetFixedv", 0x0BA6, 100)
	want := []int32{1 << 16, 0, 0, 0, 0, 1 << 16, 0, 0, 0, 0, 1 << 16, 0, 3 << 15, -2 << 16, 3 << 16, 1 << 16}
	for i, w := range want {
		if v, _ := m.R32(100 + uint32(i)*4); int32(v) != w {
			t.Errorf("fixed [%d] = %#x, want %#x", i, v, w)
		}
	}
	call("glGetFloatv", 0x0BA6, 200)
	if v, _ := m.R32(200 + 12*4); math.Float32frombits(v) != 1.5 {
		t.Errorf("float [12] = %v, want 1.5", math.Float32frombits(v))
	}
	call("glColor4f", fb(0.5), fb(1), fb(0), fb(1))
	call("glGetFixedv", 0x0B00, 300)
	if v, _ := m.R32(300); v != 0x8000 {
		t.Errorf("current colour red = %#x, want 0x8000", v)
	}
}
