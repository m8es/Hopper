package gles

import (
	"bytes"
	"math"
	"testing"
)

// TestAsyncSamePixels: drawing on a second core gives exactly the pixels
// drawn at once, across draws whose vertex data is overwritten straight
// after each call, a texture changed between draws, blend and depth state
// changes, big triangles (banded) and small ones, and two frames.
func TestAsyncSamePixels(t *testing.T) {
	render := func(async bool) []byte {
		g := New(160, 120)
		g.SetAsync(async)
		defer g.SetAsync(false)
		m := make(fakeMem, 1<<16)
		call := func(name string, a ...uint32) {
			var r [4]uint32
			copy(r[:], a)
			for i := 4; i < len(a); i++ {
				m.W32(60000+uint32(i-4)*4, a[i])
			}
			g.Call(id(t, name), &r, 60000, m)
		}
		fb := math.Float32bits
		seed := uint32(777)
		rnd := func() uint32 { seed = seed*1664525 + 1013904223; return seed >> 8 }
		call("eglCreateContext")
		call("glMatrixMode", 0x1701)
		call("glLoadIdentity")
		call("glOrthof", fb(0), fb(160), fb(120), fb(0), fb(-1), fb(1))
		call("glMatrixMode", 0x1700)
		for i := 0; i < 16*16*4; i++ {
			m[1000+i] = byte(rnd())
		}
		call("glGenTextures", 2, 900)
		call("glBindTexture", 0x0DE1, 1)
		call("glTexImage2D", 0x0DE1, 0, 0x1908, 16, 16, 0, 0x1908, 0x1401, 1000)
		call("glBindTexture", 0x0DE1, 2)
		call("glTexImage2D", 0x0DE1, 0, 0x1908, 4, 4, 0, 0x1908, 0x1401, 1200)
		call("glBindTexture", 0x0DE1, 1)
		call("glEnable", 0x0DE1)
		call("glEnableClientState", 0x8074)
		call("glEnableClientState", 0x8078)
		call("glEnableClientState", 0x8076)
		call("glVertexPointer", 3, 0x1406, 0, 2000)
		call("glTexCoordPointer", 2, 0x1406, 0, 3000)
		call("glColorPointer", 4, 0x1401, 0, 4000)
		for frame := 0; frame < 2; frame++ {
			call("glClearColor", fb(0.1), fb(0.2), fb(0.3), fb(1))
			call("glClear", 0x4100)
			for tri := 0; tri < 120; tri++ {
				switch tri {
				case 30:
					call("glEnable", 0x0BE2)
					call("glBlendFunc", 0x302, 0x303)
				case 60:
					for i := 0; i < 16*16*4; i++ { // the texture changes between draws
						m[1000+i] = byte(rnd())
					}
					call("glTexSubImage2D", 0x0DE1, 0, 0, 0, 16, 16, 0x1908, 0x1401, 1000)
				case 80:
					call("glEnable", 0x0B71)
				case 45:
					call("glEnable", 0x0C11)
					call("glScissor", 10, 20, 100, 70)
				case 90:
					call("glDisable", 0x0C11)
					call("glViewport", 5, 5, 140, 100)
				case 100:
					call("glDisable", 0x0BE2)
					call("glEnable", 0x0BC0)
					call("glAlphaFunc", 0x0204, fb(0.5))
				case 110:
					call("glDepthMask", 0)
					call("glDepthFunc", 0x0203)
				}
				if tri%7 == 3 { // a second texture now and then
					call("glBindTexture", 0x0DE1, 2)
				} else if tri%7 == 4 {
					call("glBindTexture", 0x0DE1, 1)
				}
				big := tri%10 == 0
				for v := 0; v < 3; v++ {
					x, y := float32(rnd()%1700)/10-5, float32(rnd()%1300)/10-5
					if big {
						x, y = float32(v%2)*200-20, float32(v/2)*200-20
					}
					m.W32(2000+uint32(v)*12, fb(x))
					m.W32(2004+uint32(v)*12, fb(y))
					m.W32(2008+uint32(v)*12, fb(float32(rnd()%200)/100-1))
					m.W32(3000+uint32(v)*8, fb(float32(rnd()%300)/100-1))
					m.W32(3004+uint32(v)*8, fb(float32(rnd()%300)/100-1))
					for k := 0; k < 4; k++ {
						m[4000+v*4+k] = byte(rnd())
					}
				}
				call("glDrawArrays", 4, 0, 3)
				for i := 2000; i < 2036; i++ { // the game reuses its vertex buffer at once
					m[i] = 0
				}
			}
			call("eglSwapBuffers")
		}
		return append([]byte(nil), g.Front...)
	}
	sync, async := render(false), render(true)
	if !bytes.Equal(sync, async) {
		n := 0
		for i := range sync {
			if sync[i] != async[i] {
				n++
			}
		}
		t.Fatalf("%d of %d bytes differ", n, len(sync))
	}
	lit := 0
	for _, b := range sync {
		if b != 0 {
			lit++
		}
	}
	if lit < len(sync)/4 {
		t.Fatalf("too little drawn (%d)", lit)
	}
}
