package gles

import "math"

// Points and lines (GL_POINTS, GL_LINES, GL_LINE_STRIP, GL_LINE_LOOP).
// Each is drawn as a screen-aligned quad of two triangles: a point
// glPointSize pixels square (smaller or larger with distance, by
// glPointParameter's attenuation), a line glLineWidth pixels wide. With
// GL_POINT_SPRITE_OES on and GL_COORD_REPLACE_OES set, a point's texture
// runs 0..1 across it (t = 0 at the top), else the vertex's own. Points and
// lines are never culled. The settings are kept beside the GL, like
// culling's; only the calling core reads them (the quads are made there).
// Before 17 Dec 2026 points and lines were not drawn at all.

type primState struct {
	pointSize    float32
	sizeMin      float32
	sizeMax      float32
	atten        [3]float32 // constant, linear, quadratic
	coordReplace bool
	lineWidth    float32
}

var primStates = map[*GL]*primState{}

func primOf(g *GL) *primState {
	p := primStates[g]
	if p == nil {
		p = &primState{pointSize: 1, sizeMax: 64, atten: [3]float32{1, 0, 0}, lineWidth: 1}
		primStates[g] = p
	}
	return p
}

// primCall handles the point and line settings.
func (g *GL) primCall(name string, c *call) (uint32, bool) {
	a0, a1 := c.a[0], c.a[1]
	p := func() *primState { return primOf(g) }
	param := func(pname uint32, vals func(i int) float32) {
		switch pname {
		case 0x8126: // GL_POINT_SIZE_MIN
			p().sizeMin = vals(0)
		case 0x8127: // GL_POINT_SIZE_MAX
			p().sizeMax = vals(0)
		case 0x8129: // GL_POINT_DISTANCE_ATTENUATION
			for i := range p().atten {
				p().atten[i] = vals(i)
			}
		} // GL_POINT_FADE_THRESHOLD_SIZE: not drawn
	}
	switch name {
	case "glPointSize":
		p().pointSize = fl(a0)
	case "glPointSizex":
		p().pointSize = fx(a0)
	case "glLineWidth":
		p().lineWidth = fl(a0)
	case "glLineWidthx":
		p().lineWidth = fx(a0)
	case "glPointParameterf":
		param(a0, func(int) float32 { return fl(a1) })
	case "glPointParameterx":
		param(a0, func(int) float32 { return fx(a1) })
	case "glPointParameterfv", "glPointParameterxv":
		conv := fl
		if name == "glPointParameterxv" {
			conv = fx
		}
		param(a0, func(i int) float32 { return conv(c.u32(a1 + uint32(4*i))) })
	default:
		return 0, false
	}
	return 0, true
}

// texEnvSprite handles glTexEnv(GL_POINT_SPRITE_OES, GL_COORD_REPLACE_OES, v).
func (g *GL) texEnvSprite(pname uint32, v float32) {
	if pname == 0x8862 {
		primOf(g).coordReplace = v != 0
	}
}

func (p *primState) settings() primState {
	if p == nil {
		return primState{pointSize: 1, sizeMax: 64, atten: [3]float32{1, 0, 0}, lineWidth: 1}
	}
	return *p
}

// drawPoints draws vertices vs as points; eyeDist(i) is vertex i's distance
// from the eye (for attenuation).
func (g *GL) drawPoints(vs []vert, eyeDist func(i int) float32, tex *texture) {
	ps := primStates[g].settings()
	sprite := g.caps[0x8861] && ps.coordReplace
	vp := g.scaled(g.vp)
	for i, v := range vs {
		if v.w <= 1e-5 {
			continue // the centre is behind the eye: the point is clipped
		}
		size := ps.pointSize
		if a := ps.atten; a != [3]float32{1, 0, 0} {
			d := eyeDist(i)
			if q := a[0] + a[1]*d + a[2]*d*d; q > 0 {
				size *= float32(math.Sqrt(float64(1 / q)))
			}
		}
		if size < ps.sizeMin {
			size = ps.sizeMin
		}
		if ps.sizeMax > 0 && size > ps.sizeMax {
			size = ps.sizeMax
		}
		if size < 1 {
			size = 1
		}
		size *= float32(g.Scale)
		// half the size in clip units (2 pixels of NDC per viewport size)
		hx, hy := size*v.w/float32(vp[2]), size*v.w/float32(vp[3])
		corner := func(dx, dy, s, t float32) vert {
			c := v
			c.x += dx * hx
			c.y += dy * hy
			if sprite {
				c.s, c.t = s, t
			}
			return c
		}
		// GL y up: (-1,+1) is the top left, where a sprite's t is 0
		tl, tr := corner(-1, 1, 0, 0), corner(1, 1, 1, 0)
		bl, br := corner(-1, -1, 0, 1), corner(1, -1, 1, 1)
		g.clipTriOpt(bl, br, tr, tex, true)
		g.clipTriOpt(bl, tr, tl, tex, true)
	}
}

// drawLine draws the line from a to b.
func (g *GL) drawLine(a, b vert, tex *texture) {
	const eps = 1e-5
	if a.w <= eps && b.w <= eps {
		return
	}
	// clip against the near plane first, so both ends have a screen place
	if a.w <= eps {
		a = lerpV(a, b, (eps-a.w)/(b.w-a.w))
	} else if b.w <= eps {
		b = lerpV(b, a, (eps-b.w)/(a.w-b.w))
	}
	vp := g.scaled(g.vp)
	ax, ay := a.x/a.w*float32(vp[2]), a.y/a.w*float32(vp[3]) // in half-pixels
	bx, by := b.x/b.w*float32(vp[2]), b.y/b.w*float32(vp[3])
	dx, dy := bx-ax, by-ay
	l := float32(math.Hypot(float64(dx), float64(dy)))
	if l == 0 {
		return
	}
	width := primStates[g].settings().lineWidth
	if width < 1 {
		width = 1
	}
	width *= float32(g.Scale)
	// the normal, half the width long, in half-pixels (NDC*size)
	nx, ny := -dy/l*width, dx/l*width
	off := func(v vert, s float32) vert {
		v.x += s * nx * v.w / float32(vp[2])
		v.y += s * ny * v.w / float32(vp[3])
		return v
	}
	a0, a1, b0, b1 := off(a, 0.5), off(a, -0.5), off(b, 0.5), off(b, -0.5)
	g.clipTriOpt(a0, a1, b1, tex, true)
	g.clipTriOpt(a0, b1, b0, tex, true)
}
