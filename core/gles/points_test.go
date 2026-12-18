package gles

import (
	"math"
	"testing"
)

// TestPointsAndLines: points and lines are drawn as quads of their size,
// never culled, on both cores; point sprites take their texture across.
func TestPointsAndLines(t *testing.T) {
	fb := math.Float32bits
	for _, async := range []bool{false, true} {
		g := New(32, 32)
		g.SetAsync(async)
		m := make(fakeMem, 4096)
		call := func(name string, a ...uint32) {
			var r [4]uint32
			copy(r[:], a)
			for i := 4; i < len(a); i++ {
				m.W32(3000+uint32(i-4)*4, a[i])
			}
			g.Call(id(t, name), &r, 3000, m)
		}
		lit := func(x, y int) bool { return g.Front[(y*32+x)*4+1] != 0 }
		px := func(x, y int) [3]byte {
			p := g.Front[(y*32+x)*4:]
			return [3]byte{p[0], p[1], p[2]}
		}
		call("eglCreateContext")
		call("glMatrixMode", 0x1701)
		call("glLoadIdentity")
		call("glOrthof", fb(0), fb(32), fb(0), fb(32), fb(-1), fb(1))
		call("glMatrixMode", 0x1700)
		call("glEnable", 0x0B44)
		call("glCullFace", 0x0408) // cull everything that can be culled
		call("glEnableClientState", 0x8074)
		call("glColor4f", fb(0), fb(1), fb(0), fb(1))

		// a 4-pixel point at (8, 8): screen rows 22..25 (y down), columns 6..9
		for i, v := range []float32{8, 8} {
			m.W32(400+uint32(i)*4, fb(v))
		}
		call("glVertexPointer", 2, 0x1406, 0, 400)
		call("glPointSize", fb(4))
		call("glClear", 0x4000)
		call("glDrawArrays", 0, 0, 1)
		call("eglSwapBuffers")
		if !lit(6, 22) || !lit(9, 25) || lit(5, 23) || lit(10, 23) || lit(7, 21) || lit(7, 26) {
			t.Errorf("async %v: the point is not 4 pixels square at (6..9, 22..25)", async)
		}

		// a line along y = 16.5 from x = 2 to 30, 1 pixel wide: row 15
		for i, v := range []float32{2, 16.5, 30, 16.5} {
			m.W32(400+uint32(i)*4, fb(v))
		}
		call("glClear", 0x4000)
		call("glDrawArrays", 1, 0, 2)
		call("eglSwapBuffers")
		if !lit(3, 15) || !lit(28, 15) || lit(16, 13) || lit(16, 17) {
			t.Errorf("async %v: the line is not one row at y 15", async)
		}

		// a sprite: 2x2 texture red, green / blue, white; 8-pixel point at (16, 16)
		copy(m[1000:], []byte{255, 0, 0, 255, 0, 255, 0, 255, 0, 0, 255, 255, 255, 255, 255, 255})
		call("glGenTextures", 1, 900)
		n, _ := m.R32(900)
		call("glBindTexture", 0xDE1, n)
		call("glTexImage2D", 0xDE1, 0, 0x1908, 2, 2, 0, 0x1908, 0x1401, 1000)
		call("glEnable", 0xDE1)
		call("glEnable", 0x8861)
		call("glTexEnvi", 0x8861, 0x8862, 1)
		call("glTexEnvx", 0x2300, 0x2200, 0x1E01) // replace
		for i, v := range []float32{16, 16} {
			m.W32(400+uint32(i)*4, fb(v))
		}
		call("glPointSize", fb(8))
		call("glClear", 0x4000)
		call("glDrawArrays", 0, 0, 1)
		call("eglSwapBuffers")
		if got := px(13, 13); got != [3]byte{255, 0, 0} {
			t.Errorf("async %v: sprite top left %v, want red", async, got)
		}
		if got := px(18, 18); got != [3]byte{255, 255, 255} {
			t.Errorf("async %v: sprite bottom right %v, want white", async, got)
		}
		g.SetAsync(false)
	}
}

// TestDrawTexNotCulled: glDrawTex rectangles are never culled.
func TestDrawTexNotCulled(t *testing.T) {
	g := New(16, 16)
	m := make(fakeMem, 4096)
	call := func(name string, a ...uint32) {
		var r [4]uint32
		copy(r[:], a)
		for i := 4; i < len(a); i++ {
			m.W32(3000+uint32(i-4)*4, a[i])
		}
		g.Call(id(t, name), &r, 3000, m)
	}
	copy(m[1000:], []byte{255, 255, 255, 255})
	call("eglCreateContext")
	call("glGenTextures", 1, 900)
	n, _ := m.R32(900)
	call("glBindTexture", 0xDE1, n)
	call("glTexImage2D", 0xDE1, 0, 0x1908, 1, 1, 0, 0x1908, 0x1401, 1000)
	call("glEnable", 0xDE1)
	call("glEnable", 0x0B44)
	call("glCullFace", 0x0408)
	call("glDrawTexiOES", 0, 0, 0, 16, 16)
	call("eglSwapBuffers")
	if g.Front[(8*16+8)*4] == 0 {
		t.Error("glDrawTex was culled")
	}
}
