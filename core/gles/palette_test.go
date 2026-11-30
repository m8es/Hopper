package gles

import (
	"math"
	"testing"
)

// A vertex weighted half and half between two palette matrices (one moving
// it right by 10, one by 20) ends up 15 to the right.
func TestMatrixPalette(t *testing.T) {
	g := New(64, 32)
	m := make(fakeMem, 4096)
	do := func(name string, a ...uint32) {
		var r [4]uint32
		copy(r[:], a)
		for i := 4; i < len(a); i++ {
			m.W32(3000+uint32(i-4)*4, a[i])
		}
		if _, ok := g.Call(id(t, name), &r, 3000, m); !ok {
			t.Fatalf("%s faulted", name)
		}
	}
	f := math.Float32bits
	do("eglCreateContext")
	do("glMatrixMode", paletteCap)
	do("glCurrentPaletteMatrixOES", 0)
	do("glLoadIdentity")
	do("glTranslatef", f(10), 0, 0)
	do("glCurrentPaletteMatrixOES", 1)
	do("glLoadIdentity")
	do("glTranslatef", f(20), 0, 0)
	do("glMatrixMode", 0x1700)
	do("glEnable", paletteCap)
	copy(m[100:], []byte{0, 1})
	m.W32(200, f(0.5))
	m.W32(204, f(0.5))
	do("glEnableClientState", matrixIndexArr)
	do("glEnableClientState", weightArr)
	do("glMatrixIndexPointerOES", 2, 0x1401, 0, 100)
	do("glWeightPointerOES", 2, 0x1406, 0, 200)
	skin := g.skinned(&call{m: m})
	if skin == nil {
		t.Fatal("palette not in use")
	}
	if p := skin(0, [4]float32{1, 2, 3, 1}, nil); p != [4]float32{16, 2, 3, 1} {
		t.Fatalf("got %v, want [16 2 3 1]", p)
	}
	// The model-view matrix itself was not touched.
	if g.stacks[0][len(g.stacks[0])-1] != ident() {
		t.Fatal("model-view changed")
	}
}

// Settings made with texture unit 1 selected must not change unit 0.
func TestTextureUnits(t *testing.T) {
	g := New(16, 16)
	m := make(fakeMem, 4096)
	do := func(name string, a ...uint32) {
		var r [4]uint32
		copy(r[:], a)
		if _, ok := g.Call(id(t, name), &r, 3000, m); !ok {
			t.Fatalf("%s faulted", name)
		}
	}
	do("eglCreateContext")
	do("glBindTexture", 0x0DE1, 5)
	do("glEnable", 0x0DE1)
	do("glTexCoordPointer", 2, 0x1406, 0, 100)
	do("glEnableClientState", 0x8078)
	do("glActiveTexture", 0x84C1)
	do("glClientActiveTexture", 0x84C1)
	do("glDisable", 0x0DE1)
	do("glBindTexture", 0x0DE1, 9)
	do("glTexCoordPointer", 2, 0x1406, 0, 200)
	bound, on, ta := g.unit0()
	if bound != 5 || !on || ta.ptr != 100 || !ta.on {
		t.Fatalf("unit 0 changed: bound=%d on=%v ptr=%d", bound, on, ta.ptr)
	}
	do("glActiveTexture", 0x84C0)
	do("glClientActiveTexture", 0x84C0)
	if g.bound != 5 || !g.caps[0x0DE1] || g.ta.ptr != 100 {
		t.Fatal("unit 0 not restored on selecting it")
	}
}
