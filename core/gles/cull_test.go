package gles

import (
	"math"
	"testing"
)

// TestCullFace: glCullFace and glFrontFace decide which triangles go, on
// the general and the fast rasteriser and on the second core.
func TestCullFace(t *testing.T) {
	draw := func(front, mode uint32, cull, async, noFast bool, cw bool) bool {
		g := New(32, 32)
		g.NoFastPath = noFast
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
		fb := math.Float32bits
		call("eglCreateContext")
		call("glMatrixMode", 0x1701)
		call("glLoadIdentity")
		call("glOrthof", fb(0), fb(32), fb(0), fb(32), fb(-1), fb(1)) // y up, as GL
		call("glMatrixMode", 0x1700)
		if cull {
			call("glEnable", 0x0B44)
		}
		call("glCullFace", mode)
		call("glFrontFace", front)
		// counter-clockwise in GL space, or clockwise
		pts := []float32{4, 4, 28, 4, 16, 28}
		if cw {
			pts = []float32{4, 4, 16, 28, 28, 4}
		}
		for i, v := range pts {
			m.W32(400+uint32(i)*4, fb(v))
		}
		call("glEnableClientState", 0x8074)
		call("glVertexPointer", 2, 0x1406, 0, 400)
		call("glColor4f", fb(1), fb(1), fb(1), fb(1))
		call("glClearColor", 0, 0, 0, 0)
		call("glClear", 0x4000)
		call("glDrawArrays", 4, 0, 3)
		call("eglSwapBuffers")
		p := g.Front[(16*32+16)*4:]
		return p[0] != 0
	}
	for _, c := range []struct {
		front, mode uint32
		cull, cw    bool
		want        bool
	}{
		{0x0901, 0x0405, false, true, true},  // culling off: both drawn
		{0x0901, 0x0405, true, false, true},  // CCW front, cull back: CCW drawn
		{0x0901, 0x0405, true, true, false},  //   CW culled
		{0x0900, 0x0405, true, true, true},   // CW front: CW drawn
		{0x0900, 0x0405, true, false, false}, //   CCW culled
		{0x0901, 0x0404, true, false, false}, // cull front: CCW culled
		{0x0901, 0x0404, true, true, true},   //   CW drawn
		{0x0901, 0x0408, true, false, false}, // cull both
		{0x0901, 0x0408, true, true, false},
	} {
		for _, async := range []bool{false, true} {
			for _, noFast := range []bool{false, true} {
				if got := draw(c.front, c.mode, c.cull, async, noFast, c.cw); got != c.want {
					t.Errorf("front %#x mode %#x cull %v cw %v async %v general %v: drawn %v, want %v", c.front, c.mode, c.cull, c.cw, async, noFast, got, c.want)
				}
			}
		}
	}
}

// TestCullStrip: a triangle strip's triangles all wind the way its first
// does, so with back faces culled a strip quad is drawn whole (Clam Prix's
// track came out in black wedges when every other one was culled).
func TestCullStrip(t *testing.T) {
	for _, noFast := range []bool{false, true} {
		g := New(32, 32)
		g.NoFastPath = noFast
		m := make(fakeMem, 4096)
		call := func(name string, a ...uint32) {
			var r [4]uint32
			copy(r[:], a)
			for i := 4; i < len(a); i++ {
				m.W32(3000+uint32(i-4)*4, a[i])
			}
			g.Call(id(t, name), &r, 3000, m)
		}
		fb := math.Float32bits
		call("eglCreateContext")
		call("glMatrixMode", 0x1701)
		call("glLoadIdentity")
		call("glOrthof", fb(0), fb(32), fb(0), fb(32), fb(-1), fb(1))
		call("glMatrixMode", 0x1700)
		call("glEnable", 0x0B44)
		// 0 1 / 2 3 zig-zag: the first triangle (0,1,2) is counter-clockwise
		for i, v := range []float32{0, 0, 32, 0, 0, 32, 32, 32} {
			m.W32(400+uint32(i)*4, fb(v))
		}
		call("glEnableClientState", 0x8074)
		call("glVertexPointer", 2, 0x1406, 0, 400)
		call("glColor4f", fb(1), fb(1), fb(1), fb(1))
		call("glClear", 0x4000)
		call("glDrawArrays", 5, 0, 4)
		call("eglSwapBuffers")
		for _, p := range [][2]int{{4, 4}, {27, 27}, {4, 27}, {27, 4}} { // points in both triangles
			if g.Front[(p[1]*32+p[0])*4] == 0 {
				t.Errorf("general %v: (%d,%d) not drawn", noFast, p[0], p[1])
			}
		}
	}
}
