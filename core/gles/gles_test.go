package gles

import (
	"encoding/binary"
	"math"
	"testing"
)

type fakeMem []byte

func (m fakeMem) R8(a uint32) (uint32, bool)  { return uint32(m[a]), true }
func (m fakeMem) R16(a uint32) (uint32, bool) { return uint32(binary.LittleEndian.Uint16(m[a:])), true }
func (m fakeMem) R32(a uint32) (uint32, bool) { return binary.LittleEndian.Uint32(m[a:]), true }
func (m fakeMem) W32(a, v uint32) bool        { binary.LittleEndian.PutUint32(m[a:], v); return true }
func (m fakeMem) W8(a, v uint32) bool         { m[a] = byte(v); return true }

func id(t *testing.T, name string) int {
	for i, n := range Names {
		if n == name {
			return i
		}
	}
	t.Fatalf("no entry point %s", name)
	return 0
}

// A textured quad drawn with an orthographic projection must land on the
// expected pixels with the texture's colours, and nowhere else.
func TestTexturedQuad(t *testing.T) {
	g := New(64, 32)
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
	fx := func(f float64) uint32 { return uint32(int32(f * 65536)) }
	call("eglCreateContext")
	call("glMatrixMode", 0x1701)
	call("glLoadIdentity")
	call("glOrthox", fx(0), fx(64), fx(32), fx(0), fx(-1), fx(1)) // y down
	call("glMatrixMode", 0x1700)
	call("glLoadIdentity")
	// 2x1 texture: red, blue
	copy(m[100:], []byte{255, 0, 0, 255, 0, 0, 255, 255})
	call("glGenTextures", 1, 200)
	call("glBindTexture", 0x0DE1, binary.LittleEndian.Uint32(m[200:]))
	call("glTexImage2D", 0x0DE1, 0, 0x1908, 2, 1, 0, 0x1908, 0x1401, 100)
	call("glEnable", 0x0DE1)
	// quad from (16,8) to (48,24) as a triangle strip: float positions, float texcoords
	pos := []float32{16, 8, 48, 8, 16, 24, 48, 24}
	tc := []float32{0, 0, 1, 0, 0, 1, 1, 1}
	for i := range pos {
		m.W32(400+uint32(i)*4, math.Float32bits(pos[i]))
		m.W32(500+uint32(i)*4, math.Float32bits(tc[i]))
	}
	call("glEnableClientState", 0x8074)
	call("glEnableClientState", 0x8078)
	call("glVertexPointer", 2, 0x1406, 0, 400)
	call("glTexCoordPointer", 2, 0x1406, 0, 500)
	call("glClearColor", 0, 0, 0, math.Float32bits(1))
	call("glClear", 0x4000)
	call("glDrawArrays", 5, 0, 4)
	call("eglSwapBuffers")
	px := func(x, y int) [3]byte { p := g.Front[(y*64+x)*4:]; return [3]byte{p[0], p[1], p[2]} }
	for _, c := range []struct {
		x, y int
		want [3]byte
	}{{20, 12, [3]byte{255, 0, 0}}, {44, 20, [3]byte{0, 0, 255}}, {16, 8, [3]byte{255, 0, 0}}, {47, 23, [3]byte{0, 0, 255}},
		{15, 12, [3]byte{0, 0, 0}}, {48, 12, [3]byte{0, 0, 0}}, {30, 7, [3]byte{0, 0, 0}}, {30, 24, [3]byte{0, 0, 0}}} {
		if got := px(c.x, c.y); got != c.want {
			t.Errorf("pixel (%d,%d) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
	if g.Frames != 1 {
		t.Errorf("frames = %d", g.Frames)
	}
}

// The integer fast path must draw what the general rasteriser draws.
func TestFastPathMatchesGeneral(t *testing.T) {
	render := func(noFast bool, linear bool, blendS, blendD uint32, depth bool) []byte {
		g := New(96, 64)
		g.NoFastPath = noFast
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
		call("eglCreateContext")
		call("glMatrixMode", 0x1701)
		call("glLoadIdentity")
		call("glOrthof", fb(0), fb(96), fb(64), fb(0), fb(-1), fb(1))
		call("glMatrixMode", 0x1700)
		// 8x8 texture with varied colour and alpha
		seed := uint32(12345)
		rnd := func() uint32 { seed = seed*1664525 + 1013904223; return seed >> 8 }
		for i := 0; i < 8*8*4; i++ {
			m[1000+i] = byte(rnd())
		}
		call("glGenTextures", 1, 900)
		call("glBindTexture", 0x0DE1, 1)
		call("glTexImage2D", 0x0DE1, 0, 0x1908, 8, 8, 0, 0x1908, 0x1401, 1000)
		if linear {
			call("glTexParameteri", 0x0DE1, 0x2800, 0x2601)
		}
		call("glEnable", 0x0DE1)
		call("glEnable", 0x0BE2)
		call("glBlendFunc", blendS, blendD)
		call("glClearColor", fb(0.2), fb(0.4), fb(0.6), fb(1))
		if depth {
			call("glEnable", 0x0B71)
			call("glClear", 0x4100)
		} else {
			call("glClear", 0x4000)
		}
		call("glEnableClientState", 0x8074)
		call("glEnableClientState", 0x8078)
		call("glEnableClientState", 0x8076)
		call("glVertexPointer", 2, 0x1406, 0, 2000)
		call("glTexCoordPointer", 2, 0x1406, 0, 3000)
		call("glColorPointer", 4, 0x1401, 0, 4000)
		for tri := 0; tri < 40; tri++ {
			for v := 0; v < 3; v++ {
				m.W32(2000+uint32(v)*8, fb(float32(rnd()%1100)/10-7))
				m.W32(2004+uint32(v)*8, fb(float32(rnd()%760)/10-6))
				m.W32(3000+uint32(v)*8, fb(float32(rnd()%300)/100-1))
				m.W32(3004+uint32(v)*8, fb(float32(rnd()%300)/100-1))
				for k := 0; k < 4; k++ {
					m[4000+v*4+k] = byte(rnd())
				}
			}
			call("glDrawArrays", 4, 0, 3)
		}
		call("eglSwapBuffers")
		return g.Front
	}
	for _, c := range []struct {
		linear bool
		s, d   uint32
		depth  bool
	}{{false, 0x302, 0x303, false}, {true, 0x302, 0x303, false}, {false, 1, 0x303, false}, {false, 0x302, 1, false}, {true, 1, 0, false},
		{false, 0x302, 0x303, true}, {false, 1, 0, true}} {
		fast, slow := render(false, c.linear, c.s, c.d, c.depth), render(true, c.linear, c.s, c.d, c.depth)
		off, big := 0, 0
		for i := range fast {
			d := int(fast[i]) - int(slow[i])
			if d < 0 {
				d = -d
			}
			if d > 3 {
				off++
			}
			if d > 40 {
				big++
			}
		}
		// A few edge pixels may fall either way between float and fixed
		// stepping, and those errors can carry through later blending.
		if off*100 > len(fast)*3 || big*100 > len(fast) {
			t.Errorf("linear=%v depth=%v blend %#x/%#x: %d of %d channel values differ by more than 3 (%d by more than 40)", c.linear, c.depth, c.s, c.d, off, len(fast), big)
		}
	}
}
