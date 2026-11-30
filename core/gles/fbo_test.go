package gles

import (
	"encoding/binary"
	"testing"
)

// Clearing a framebuffer that has a texture attached must change the
// texture and leave the screen alone; copying the screen into a texture
// must put the bottom screen row into texture row 0.
func TestRenderToTexture(t *testing.T) {
	g := New(32, 16)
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
	call("glClearColorx", 0, 0, fx(1), fx(1)) // blue screen
	call("glClear", 0x4000)
	call("glGenTextures", 1, 200)
	tex := binary.LittleEndian.Uint32(m[200:])
	call("glBindTexture", 0x0DE1, tex)
	call("glTexImage2D", 0x0DE1, 0, 0x1908, 8, 8, 0, 0x1908, 0x1401, 0)
	call("glGenFramebuffersOES", 1, 204)
	fb := binary.LittleEndian.Uint32(m[204:])
	call("glBindFramebufferOES", 0x8D40, fb)
	call("glFramebufferTexture2DOES", 0x8D40, 0x8CE0, 0x0DE1, tex, 0)
	if s := call("glCheckFramebufferStatusOES", 0x8D40); s != 0x8CD5 {
		t.Fatalf("status %#x", s)
	}
	call("glClearColorx", fx(1), 0, 0, fx(1)) // red texture
	call("glClear", 0x4000)
	call("glBindFramebufferOES", 0x8D40, 0)
	if p := g.tex[tex].pix[:4]; p[0] != 255 || p[2] != 0 {
		t.Fatalf("texture not drawn into: %v", p)
	}
	if p := g.color[:4]; p[2] != 255 || p[0] != 0 {
		t.Fatalf("screen changed: %v", p)
	}
	if len(g.color) != 32*16*4 || g.W != 32 {
		t.Fatalf("screen buffers not restored")
	}
	// Mark the bottom-left screen pixel green and copy the corner.
	g.color[(15*32)*4+0], g.color[(15*32)*4+1], g.color[(15*32)*4+2] = 0, 255, 0
	call("glCopyTexSubImage2D", 0x0DE1, 0, 0, 0, 0, 0, 2, 2)
	if p := g.tex[tex].pix[:4]; p[1] != 255 || p[0] != 0 {
		t.Fatalf("copy: texture row 0 should be the bottom screen row, got %v", p)
	}
	if p := g.tex[tex].pix[8*4:]; p[2] != 255 {
		t.Fatalf("copy: second row should be blue, got %v", p[:4])
	}
}
