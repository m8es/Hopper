package gles

import (
	"math"
	"testing"
)

// A mesh of quads at awkward sub-pixel positions, drawn with additive
// blending, must cover every pixel inside it exactly once: no gaps along the
// shared diagonals and nothing drawn twice. Checked on both rasterisers.
func TestSharedEdgesCoverOnce(t *testing.T) {
	for _, noFast := range []bool{false, true} {
		g := New(96, 64)
		g.NoFastPath = noFast
		m := make(fakeMem, 1<<16)
		call := func(name string, a ...uint32) {
			var r [4]uint32
			copy(r[:], a)
			for i := 4; i < len(a); i++ {
				m.W32(60000+uint32(i-4)*4, a[i])
			}
			if _, ok := g.Call(id(t, name), &r, 60000, m); !ok {
				t.Fatalf("%s faulted", name)
			}
		}
		f := math.Float32bits
		call("eglCreateContext")
		call("glMatrixMode", 0x1701)
		call("glLoadIdentity")
		call("glOrthof", 0, f(96), 0, f(64), f(-1), f(1)) // pixel units
		call("glClearColor", 0, 0, 0, f(1))
		call("glClear", 0x4000)
		call("glEnable", 0x0BE2)
		call("glBlendFunc", 1, 1) // add
		call("glColor4f", f(0.2), f(0.2), f(0.2), f(1))
		// 11 x 7 grid of quads, as triangle pairs, with corners on eighth-pixel
		// steps so that many pixel centres lie exactly on shared diagonals
		var pos []float32
		const nx, ny = 11, 7
		pt := func(i, j int) (float32, float32) {
			x := 8 + 7.5*float32(i) + float32((i*5+j*3)%8)/8
			y := 6 + 7.5*float32(j) + float32((i*3+j*7)%8)/8
			return x, y
		}
		for j := 0; j < ny; j++ {
			for i := 0; i < nx; i++ {
				x0, y0 := pt(i, j)
				x1, y1 := pt(i+1, j)
				x2, y2 := pt(i, j+1)
				x3, y3 := pt(i+1, j+1)
				pos = append(pos, x0, y0, x1, y1, x2, y2, x1, y1, x3, y3, x2, y2)
			}
		}
		for i, v := range pos {
			m.W32(1000+uint32(i)*4, math.Float32bits(v))
		}
		call("glEnableClientState", 0x8074)
		call("glVertexPointer", 2, 0x1406, 0, 1000)
		call("glDrawArrays", 4, 0, uint32(len(pos)/2))
		call("eglSwapBuffers")
		// Inside the mesh (well away from its outer border) every pixel is 51.
		bad := 0
		for y := 8; y < 56; y++ {
			for x := 10; x < 88; x++ {
				if v := g.Front[(y*96+x)*4]; v != 51 {
					bad++
				}
			}
		}
		if bad != 0 {
			t.Errorf("noFast=%v: %d pixels covered zero or two times", noFast, bad)
		}
	}
}
