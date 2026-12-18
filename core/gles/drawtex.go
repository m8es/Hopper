package gles

import "sync"

// OES_draw_texture: glDrawTex*OES draws the bound texture's crop rectangle
// (set with glTexParameter*v and GL_TEXTURE_CROP_RECT_OES) as a screen
// rectangle, through the usual per-fragment stages. Crop rectangles are kept
// beside the textures, outside the saved state (games set them before they
// draw).

const cropRectOES = 0x8B9D

var (
	cropMu sync.Mutex
	crops  = map[*texture][4]float32{}
)

func setCrop(t *texture, r [4]float32) {
	cropMu.Lock()
	crops[t] = r
	cropMu.Unlock()
}

func cropOf(t *texture) ([4]float32, bool) {
	cropMu.Lock()
	r, ok := crops[t]
	cropMu.Unlock()
	return r, ok
}

// drawTex draws a w x h rectangle at window position (x, y) (bottom-left
// origin), depth z in 0..1.
func (g *GL) drawTex(x, y, z, w, h float32) {
	t := g.tex[g.bound]
	if t == nil || t.w == 0 || w <= 0 || h <= 0 || !g.caps[0xde1] {
		return
	}
	cr, ok := cropOf(t)
	if !ok {
		cr = [4]float32{0, 0, float32(t.w), float32(t.h)}
	}
	vp := g.vp
	cx := func(px float32) float32 { return (px-float32(vp[0]))/(float32(vp[2])*0.5) - 1 }
	cy := func(py float32) float32 { return (py-float32(vp[1]))/(float32(vp[3])*0.5) - 1 }
	if z < 0 {
		z = 0
	} else if z > 1 {
		z = 1
	}
	zc := z*2 - 1
	s0, t0 := cr[0]/float32(t.w), cr[1]/float32(t.h)
	s1, t1 := (cr[0]+cr[2])/float32(t.w), (cr[1]+cr[3])/float32(t.h)
	col := g.cur
	v := func(px, py, s, tt float32) vert {
		return vert{x: cx(px), y: cy(py), z: zc, w: 1, r: col[0], g: col[1], b: col[2], a: col[3], s: s, t: tt}
	}
	a := v(x, y, s0, t0)
	b := v(x+w, y, s1, t0)
	c := v(x+w, y+h, s1, t1)
	d := v(x, y+h, s0, t1)
	g.rastOpt(a, b, c, t, true) // never culled
	g.rastOpt(a, c, d, t, true)
}

// BoundTexture returns the bound texture's size and RGBA pixels (for
// debugging tools; the slice must not be changed).
func (g *GL) BoundTexture() (w, h int, pix []byte) {
	g.Flush()
	if t := g.tex[g.bound]; t != nil {
		return t.w, t.h, t.pix
	}
	return 0, 0, nil
}
