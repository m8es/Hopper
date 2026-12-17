package gles

// Render-to-texture (OES_framebuffer_object) and copying the screen into a
// texture.
//
// While a framebuffer with a texture attached is bound, drawing goes to a
// buffer the size of that texture instead of the screen; when the screen is
// bound again the buffer is written into the texture. The screen is stored
// top row first and textures bottom row first, so the copy flips it.
//
// This bookkeeping is kept outside the GL struct so that save states made
// by earlier versions still load. It is not saved: a game that was drawing
// into a texture at the moment of saving redraws it on its next frame.

type fbo struct {
	tex uint32 // texture name attached as colour, 0 = none
}

type fboExt struct {
	next   uint32
	fbos   map[uint32]*fbo
	bound  uint32 // 0 = the screen
	target uint32 // texture being drawn into, 0 = the screen
	// the screen's buffers while a texture is the target
	color       []byte
	depth       []float32
	w, h, scale int
	vp, scissor [4]int
	tcolor      []byte
	tdepth      []float32
}

var fboExts = map[*GL]*fboExt{}

func (g *GL) fboExt() *fboExt {
	e := fboExts[g]
	if e == nil {
		e = &fboExt{fbos: map[uint32]*fbo{}}
		fboExts[g] = e
	}
	return e
}

// fboCall handles the framebuffer and copy functions. ok=false means the
// name is not one of them.
func (g *GL) fboCall(name string, c *call) (ret uint32, ok bool) {
	a0, a1, a2, a3 := c.a[0], c.a[1], c.a[2], c.a[3]
	switch name {
	case "glGenFramebuffersOES", "glGenRenderbuffersOES":
		e := g.fboExt()
		for i := uint32(0); i < a0 && i < 64; i++ {
			e.next++
			if name == "glGenFramebuffersOES" {
				e.fbos[e.next] = &fbo{}
			}
			c.put32(a1+i*4, e.next)
		}
	case "glDeleteFramebuffersOES":
		e := g.fboExt()
		for i := uint32(0); i < a0 && i < 64; i++ {
			n, _ := c.m.R32(a1 + i*4)
			if n == e.bound {
				g.bindFBO(0)
			}
			delete(e.fbos, n)
		}
	case "glIsFramebufferOES":
		if g.fboExt().fbos[a0] != nil {
			return 1, true
		}
		return 0, true
	case "glBindFramebufferOES":
		g.bindFBO(a1)
	case "glFramebufferTexture2DOES":
		// (target, attachment, textarget, texture, level)
		e := g.fboExt()
		if f := e.fbos[e.bound]; f != nil && a1 == 0x8CE0 { // colour attachment 0
			f.tex = a3
			g.bindFBO(e.bound) // retarget
		}
	case "glCheckFramebufferStatusOES":
		return 0x8CD5, true // complete
	case "glBindRenderbufferOES", "glDeleteRenderbuffersOES", "glRenderbufferStorageOES",
		"glFramebufferRenderbufferOES", "glGenerateMipmapOES":
		// depth buffers come with every target here; mipmaps are not used
	case "glCopyTexImage2D", "glCopyTexSubImage2D":
		g.copyTex(name == "glCopyTexImage2D", c)
	default:
		return 0, false
	}
	_ = a2
	return 0, true
}

// bindFBO makes framebuffer n current (0 = the screen).
func (g *GL) bindFBO(n uint32) {
	e := g.fboExt()
	g.finishTarget()
	e.bound = n
	f := e.fbos[n]
	if n == 0 || f == nil || f.tex == 0 {
		e.bound = n
		return
	}
	t := g.tex[f.tex]
	if t == nil {
		return
	}
	e.target = f.tex
	e.color, e.depth, e.w, e.h, e.scale = g.color, g.depth, g.W, g.H, g.Scale
	if len(e.tcolor) != t.w*t.h*4 {
		e.tcolor = make([]byte, t.w*t.h*4)
		e.tdepth = make([]float32, t.w*t.h)
	}
	// start from what the texture holds (flipped to top row first)
	for y := 0; y < t.h; y++ {
		copy(e.tcolor[y*t.w*4:(y+1)*t.w*4], t.pix[(t.h-1-y)*t.w*4:(t.h-y)*t.w*4])
	}
	for i := range e.tdepth {
		e.tdepth[i] = 1
	}
	g.color, g.depth, g.W, g.H, g.Scale = e.tcolor, e.tdepth, t.w, t.h, 1
}

// finishTarget writes the drawing into the target texture and puts the
// screen back as the place drawing goes.
func (g *GL) finishTarget() {
	e := fboExts[g]
	if e == nil || e.target == 0 {
		return
	}
	if t := g.tex[e.target]; t != nil && len(t.pix) == g.W*g.H*4 {
		for y := 0; y < g.H; y++ {
			copy(t.pix[(g.H-1-y)*g.W*4:(g.H-y)*g.W*4], g.color[y*g.W*4:(y+1)*g.W*4])
		}
	}
	g.color, g.depth, g.W, g.H, g.Scale = e.color, e.depth, e.w, e.h, e.scale
	e.target = 0
}

// copyTex copies a rectangle of the current drawing buffer into the bound
// texture (glCopyTexImage2D makes a new texture of that size).
func (g *GL) copyTex(whole bool, c *call) {
	var xo, yo, x, y, w, h int
	if whole { // (target, level, internalformat, x, y, w, h, border)
		x, y, w, h = int(int32(c.arg(3))), int(int32(c.arg(4))), int(c.arg(5)), int(c.arg(6))
	} else { // (target, level, xoffset, yoffset, x, y, w, h)
		xo, yo = int(c.arg(2)), int(c.arg(3))
		x, y, w, h = int(int32(c.arg(4))), int(int32(c.arg(5))), int(c.arg(6)), int(c.arg(7))
	}
	if c.bad || c.a[1] != 0 || w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return
	}
	t := g.tex[g.bound]
	if whole {
		nt := &texture{w: w, h: h, pix: make([]byte, w*h*4)}
		if t != nil {
			nt.linear, nt.clampS, nt.clampT = t.linear, t.clampS, t.clampT
		}
		t = nt
		g.tex[g.bound] = t
	}
	if t == nil {
		return
	}
	n := g.Scale
	for j := 0; j < h; j++ {
		ty := yo + j
		sy := g.H - 1 - (y+j)*n // window y counts up from the bottom
		if ty < 0 || ty >= t.h || sy < 0 || sy >= g.H {
			continue
		}
		for i := 0; i < w; i++ {
			tx, sx := xo+i, (x+i)*n
			if tx < 0 || tx >= t.w || sx < 0 || sx >= g.W {
				continue
			}
			copy(t.pix[(ty*t.w+tx)*4:(ty*t.w+tx)*4+4], g.color[(sy*g.W+sx)*4:(sy*g.W+sx)*4+4])
		}
	}
}

// BeforeSave puts the screen back as the drawing buffer so that a save
// state holds the screen; AfterSave carries on drawing into the texture.
func (g *GL) BeforeSave() {
	g.Flush()
	g.finishTarget()
	if e := texExts[g]; e != nil {
		e.resume = g.selectUnit0()
	}
}

// AfterSave resumes drawing into the bound framebuffer's texture.
func (g *GL) AfterSave() {
	g.Flush()
	if e := texExts[g]; e != nil && e.resume != nil {
		e.resume()
		e.resume = nil
	}
	if e := fboExts[g]; e != nil && e.bound != 0 {
		g.bindFBO(e.bound)
	}
}
