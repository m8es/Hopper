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

// TestTexParamRoundTrip: a filter read back and put back stays the same,
// and a value the GL does not have changes nothing.
func TestTexParamRoundTrip(t *testing.T) {
	g := New(16, 16)
	m := make(fakeMem, 4096)
	call := func(name string, a ...uint32) {
		var r [4]uint32
		copy(r[:], a)
		g.Call(id(t, name), &r, 3000, m)
	}
	call("eglCreateContext")
	call("glBindTexture", 0xDE1, 5)
	call("glTexParameteri", 0xDE1, 0x2800, 0x2601)
	call("glTexParameteri", 0xDE1, 0x2802, 0x812F)
	call("glGetTexParameteriv", 0xDE1, 0x2800, 100)
	call("glGetTexParameteriv", 0xDE1, 0x2802, 104)
	if v, _ := m.R32(100); v != 0x2601 {
		t.Errorf("mag filter read %#x, want GL_LINEAR", v)
	}
	if v, _ := m.R32(104); v != 0x812F {
		t.Errorf("wrap S read %#x, want GL_CLAMP_TO_EDGE", v)
	}
	call("glTexParameteri", 0xDE1, 0x2800, 0x4304c49c) // junk
	if !g.tex[5].linear {
		t.Error("a junk filter value turned filtering off")
	}
	call("glTexParameteri", 0xDE1, 0x2800, 0x2600)
	if g.tex[5].linear {
		t.Error("GL_NEAREST did not turn filtering off")
	}
}
