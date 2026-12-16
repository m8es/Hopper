package ios

import "math"

// The software rasterizer behind gles.go: fixed-function vertex
// transform, near-plane clipping, perspective-correct triangles, texture
// environments, alpha test, depth test and blending.

type glVert struct {
	x, y, z, w float32 // clip space, then window space after divide
	col        [4]float32
	tc         [2][2]float32
	// add is the additive colour of a fragment shader evaluated per vertex
	// (fragProg.perVert): out = T ⊙ col + add
	add [4]float32
	// vary are the varyings of a shader run per pixel (glpixel.go)
	vary []float32
}

// drawUnit is a texture unit's state, flattened for one draw call.
type drawUnit struct {
	t    *glTex
	env  texEnv
	near bool        // nearest sampling
	fast combineFast // GL_COMBINE worked a shorter way, when it can be
}

type drawState struct {
	q         *rasterQueue // where its triangles go (nil: drawn at once)
	premul    bool         // the colour channels are multiplied by alpha (fragProg.premul)
	overOne   bool         // colours may go over 1 (a shader's): GL ES 1 clamps them
	col       *glSurface
	dep       []float32
	units     []drawUnit
	blend     bool
	bs, bd    uint32
	bsa, bda  uint32
	alphaTest bool
	aFunc     uint32
	aRef      float32
	depthTest bool
	dFunc     uint32
	dMask     bool
	cMask     [4]bool
	x0, y0    int // clip box (viewport ∩ scissor ∩ surface)
	x1, y1    int
	cull      bool
	cullBack  bool
	cullFront bool
	ccwFront  bool
	vp        [4]float32
	prog      *fragProg // an ES 2 fragment shader, when not plain texturing
	pix       *pixProg  // or one run at every pixel
	stOn      bool      // stencil test (glstencil.go)
	sten      []uint8
	st        stencilState
}

func (g *glCtx) drawSetup() *drawState {
	col, dep := g.target(g.drawFBO)
	if col == nil || col.w == 0 || len(col.pix) < col.w*col.h*4 {
		return nil
	}
	d := &drawState{col: col, blend: g.enabled[glBLEND], bs: g.blendSrc, bd: g.blendDst, bsa: g.blendSrcA, bda: g.blendDstA,
		alphaTest: g.enabled[glALPHA_TEST], aFunc: g.alphaFunc, aRef: g.alphaRef,
		depthTest: g.enabled[glDEPTH_TEST] && dep != nil, dFunc: g.depthFunc, dMask: g.depthMask, cMask: g.colorMask,
		cull: g.enabled[glCULL_FACE], ccwFront: g.frontFace != 0x0900}
	if d.depthTest || g.depthMask {
		d.dep = dep
	}
	if g.enabled[glSTENCIL_TEST] {
		if sten := g.stencilOf(g.drawFBO); sten != nil {
			d.stOn, d.sten, d.st = true, sten, g.st
		}
	}
	switch g.cullFace {
	case 0x0404:
		d.cullFront = true
	case 0x0408:
		d.cullFront, d.cullBack = true, true
	default:
		d.cullBack = true
	}
	for u := 0; u < 2; u++ {
		if !g.texOn[u] {
			continue
		}
		t := g.share.tex[g.texBound[u]]
		if t == nil || t.w == 0 || len(t.pix) < t.w*t.h*4 {
			continue
		}
		mag := t.magF
		env := simpleEnv(g.env[u])
		d.units = append(d.units, drawUnit{t: t, env: env, near: mag == 0x2600, fast: combinePlan(&env)})
	}
	vp := g.viewport
	d.vp = [4]float32{float32(vp[0]), float32(vp[1]), float32(vp[2]), float32(vp[3])}
	d.x0, d.y0 = max(0, int(vp[0])), max(0, int(vp[1]))
	d.x1, d.y1 = min(col.w, int(vp[0]+vp[2])), min(col.h, int(vp[1]+vp[3]))
	if g.enabled[glSCISSOR_TEST] {
		s := g.scissor
		d.x0, d.y0 = max(d.x0, int(s[0])), max(d.y0, int(s[1]))
		d.x1, d.y1 = min(d.x1, int(s[0]+s[2])), min(d.y1, int(s[1]+s[3]))
	}
	if d.x0 >= d.x1 || d.y0 >= d.y1 {
		return nil
	}
	return d
}

// simpleEnv turns a COMBINE environment that is really MODULATE or
// REPLACE (texture × primary colour, as many 2D engines set it up) into
// that mode, which has a fast path.
func simpleEnv(e texEnv) texEnv {
	if e.mode != 0x8570 || e.scaleRGB != 1 || e.scaleA != 1 {
		return e
	}
	const tex, prim = 0x1702, 0x8577
	pair := func(s [3]uint32, op [3]uint32, want uint32) bool {
		return op[0] == want && op[1] == want && (s[0] == tex && s[1] == prim || s[0] == prim && s[1] == tex)
	}
	switch {
	case e.combRGB == 0x2100 && e.combA == 0x2100 && pair(e.srcRGB, e.opRGB, 0x300) && pair(e.srcA, e.opA, 0x302):
		e.mode = 0x2100
	case e.combRGB == 0x1E01 && e.combA == 0x1E01 && e.srcRGB[0] == tex && e.srcA[0] == tex && e.opRGB[0] == 0x300 && e.opA[0] == 0x302:
		e.mode = 0x1E01
	}
	return e
}

// fetch reads component k of element i of an array.
// GL ES 3's and OES_vertex_half_float's 16-bit floats (Unity's compressed
// vertex channels).
const (
	glHALF_FLOAT     = 0x140B
	glHALF_FLOAT_OES = 0x8D61
)

// halfToFloat widens an IEEE 754 half.
func halfToFloat(h uint16) float32 {
	sign := uint32(h>>15) << 31
	exp := uint32(h>>10) & 0x1f
	man := uint32(h) & 0x3ff
	switch {
	case exp == 0 && man == 0:
		return math.Float32frombits(sign)
	case exp == 0: // subnormal: man × 2^-24
		v := float32(man) / (1 << 24)
		if sign != 0 {
			v = -v
		}
		return v
	case exp == 31:
		return math.Float32frombits(sign | 0x7f800000 | man<<13)
	}
	return math.Float32frombits(sign | (exp+112)<<23 | man<<13)
}

// nullArr reports an array whose address is a null pointer.
func (g *glCtx) nullArr(p *glPointer) bool {
	base := p.ptr
	if p.buffer != 0 {
		if b := g.share.buf[p.buffer]; b != nil {
			base += b.addr
		}
	}
	return base < 0x1000
}

func (m *Machine) fetch(g *glCtx, p *glPointer, i, k int, norm bool) float32 {
	base := p.ptr
	if p.buffer != 0 {
		if b := g.share.buf[p.buffer]; b != nil {
			base += b.addr
		}
	}
	var sz uint32
	switch p.typ {
	case glFLOAT, glFIXED:
		sz = 4
	case glSHORT, glUNSIGNED_SHORT, glHALF_FLOAT, glHALF_FLOAT_OES:
		sz = 2
	default:
		sz = 1
	}
	stride := p.stride
	if stride == 0 {
		stride = sz * uint32(p.size)
	}
	a := base + uint32(i)*stride + uint32(k)*sz
	switch p.typ {
	case glFLOAT:
		return m.f32at(a)
	case glFIXED:
		return float32(int32(m.r32(a))) / 65536
	case glHALF_FLOAT, glHALF_FLOAT_OES:
		return halfToFloat(m.r16(a))
	case glSHORT:
		v := float32(int16(m.r16(a)))
		if norm {
			v /= 32767
		}
		return v
	case glUNSIGNED_SHORT:
		v := float32(m.r16(a))
		if norm {
			v /= 65535
		}
		return v
	case glBYTE:
		v := float32(int8(m.r8(a)))
		if norm {
			v /= 127
		}
		return v
	default:
		v := float32(m.r8(a))
		if norm {
			v /= 255
		}
		return v
	}
}

func xform(mt *[16]float32, x, y, z, w float32) (float32, float32, float32, float32) {
	return mt[0]*x + mt[4]*y + mt[8]*z + mt[12]*w,
		mt[1]*x + mt[5]*y + mt[9]*z + mt[13]*w,
		mt[2]*x + mt[6]*y + mt[10]*z + mt[14]*w,
		mt[3]*x + mt[7]*y + mt[11]*z + mt[15]*w
}

func (m *Machine) glDraw(g *glCtx, mode uint32, idx []int) {
	if g.api >= 2 {
		m.gl2Draw(g, mode, idx)
		return
	}
	if !g.arrays[glVERTEX_ARRAY] {
		return
	}
	// A client array left at a null pointer (no buffer bound) is skipped,
	// as the drivers on the devices do; Gerk titles draw a frame whose
	// buffer was freed for one frame at a scene change.
	if g.nullArr(&g.vtx) || (g.arrays[glCOLOR_ARRAY] && g.nullArr(&g.col)) {
		return
	}
	for u := 0; u < 2; u++ {
		if g.texArr[u] && g.texOn[u] && g.nullArr(&g.tc[u]) {
			return
		}
	}
	d := g.drawSetup()
	if d == nil {
		return
	}
	d.q = m.rq
	mvp := matMul(&g.proj[len(g.proj)-1], &g.mv[len(g.mv)-1])
	maxI := 0
	for _, i := range idx {
		maxI = max(maxI, i)
	}
	if maxI > 1<<20 {
		return
	}
	cache := make([]glVert, maxI+1)
	have := make([]bool, maxI+1)
	vert := func(i int) *glVert {
		if have[i] {
			return &cache[i]
		}
		have[i] = true
		v := &cache[i]
		var p [4]float32 = [4]float32{0, 0, 0, 1}
		for k := 0; k < g.vtx.size && k < 4; k++ {
			p[k] = m.fetch(g, &g.vtx, i, k, false)
		}
		v.x, v.y, v.z, v.w = xform(&mvp, p[0], p[1], p[2], p[3])
		if g.arrays[glCOLOR_ARRAY] {
			norm := g.col.typ != glFLOAT && g.col.typ != glFIXED
			v.col = [4]float32{0, 0, 0, 1}
			for k := 0; k < g.col.size && k < 4; k++ {
				v.col[k] = m.fetch(g, &g.col, i, k, norm)
			}
		} else {
			v.col = g.color
		}
		for u := 0; u < 2; u++ {
			if !g.texArr[u] || !g.texOn[u] {
				continue
			}
			var t [4]float32 = [4]float32{0, 0, 0, 1}
			for k := 0; k < g.tc[u].size && k < 4; k++ {
				t[k] = m.fetch(g, &g.tc[u], i, k, false)
			}
			tm := &g.texMat[u][len(g.texMat[u])-1]
			if *tm != ident16() {
				t[0], t[1], _, t[3] = xform(tm, t[0], t[1], t[2], t[3])
				if t[3] != 0 && t[3] != 1 {
					t[0], t[1] = t[0]/t[3], t[1]/t[3]
				}
			}
			v.tc[u] = [2]float32{t[0], t[1]}
		}
		return v
	}
	// units index the drawState's units, which skip disabled ones
	unitMap := []int{}
	for u := 0; u < 2; u++ {
		if g.texOn[u] && g.share.tex[g.texBound[u]] != nil && g.share.tex[g.texBound[u]].w > 0 {
			unitMap = append(unitMap, u)
		}
	}
	tri := func(a, b, c int) {
		if a > maxI || b > maxI || c > maxI || a < 0 || b < 0 || c < 0 {
			return
		}
		va, vb, vc := *vert(a), *vert(b), *vert(c)
		for k, u := range unitMap {
			if k != u {
				va.tc[k], vb.tc[k], vc.tc[k] = va.tc[u], vb.tc[u], vc.tc[u]
			}
		}
		if glDebug != nil {
			glDebug(g, &va, &vb, &vc, d)
		}
		d.clipTriangle(va, vb, vc)
	}
	n := len(idx)
	switch mode {
	case 4: // TRIANGLES
		for i := 0; i+2 < n; i += 3 {
			tri(idx[i], idx[i+1], idx[i+2])
		}
	case 5: // TRIANGLE_STRIP
		for i := 0; i+2 < n; i++ {
			if i&1 == 0 {
				tri(idx[i], idx[i+1], idx[i+2])
			} else {
				tri(idx[i+1], idx[i], idx[i+2])
			}
		}
	case 6: // TRIANGLE_FAN
		for i := 1; i+1 < n; i++ {
			tri(idx[0], idx[i], idx[i+1])
		}
	case 1, 2, 3:
		lines(mode, idx, func(a, b int) {
			if a < 0 || b < 0 || a > maxI || b > maxI {
				return
			}
			va, vb := *vert(a), *vert(b)
			for k, u := range unitMap {
				if k != u {
					va.tc[k], vb.tc[k] = va.tc[u], vb.tc[u]
				}
			}
			d.line(va, vb)
		})
	case 0: // POINTS: small squares
		s := g.pointSize
		for _, i := range idx {
			if i < 0 || i > maxI {
				continue
			}
			v := *vert(i)
			if v.w <= 0 {
				continue
			}
			cx := (v.x/v.w+1)*d.vp[2]/2 + d.vp[0]
			cy := (v.y/v.w+1)*d.vp[3]/2 + d.vp[1]
			d.rect(cx-s/2, cy-s/2, cx+s/2, cy+s/2, v.z/v.w*0.5+0.5, v.col)
		}
	}
}

// line draws a segment as a quad a pixel wide (GL_LINES and the strips),
// as the hardware draws a line of width 1: VTech's InnoTab layer draws
// its backgrounds a row at a time this way.
func (d *drawState) line(a, b glVert) {
	if a.w <= 0 || b.w <= 0 {
		return
	}
	ax, ay := (a.x/a.w+1)*d.vp[2]/2, (a.y/a.w+1)*d.vp[3]/2
	bx, by := (b.x/b.w+1)*d.vp[2]/2, (b.y/b.w+1)*d.vp[3]/2
	dx, dy := bx-ax, by-ay
	l := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	if l == 0 {
		return
	}
	// half a pixel across the line, and half along at each end so that
	// the end pixels are covered as by GL's diamond rule
	nx, ny := -dy/l*0.5, dx/l*0.5
	ex, ey := dx/l*0.5, dy/l*0.5
	off := func(v glVert, ox, oy float32) glVert {
		v.x += ox * 2 / d.vp[2] * v.w
		v.y += oy * 2 / d.vp[3] * v.w
		return v
	}
	a1, a2 := off(a, nx-ex, ny-ey), off(a, -nx-ex, -ny-ey)
	b1, b2 := off(b, nx+ex, ny+ey), off(b, -nx+ex, -ny+ey)
	d.clipTriangle(a1, b1, b2)
	d.clipTriangle(a1, b2, a2)
}

// lines draws GL_LINES (1), GL_LINE_LOOP (2) and GL_LINE_STRIP (3).
func lines(mode uint32, idx []int, seg func(a, b int)) {
	n := len(idx)
	switch mode {
	case 1:
		for i := 0; i+1 < n; i += 2 {
			seg(idx[i], idx[i+1])
		}
	case 2, 3:
		for i := 0; i+1 < n; i++ {
			seg(idx[i], idx[i+1])
		}
		if mode == 2 && n > 2 {
			seg(idx[n-1], idx[0])
		}
	}
}

// clipTriangle clips against the near plane (and w > 0), then rasterizes.
func (d *drawState) clipTriangle(a, b, c glVert) {
	in := func(v *glVert) bool { return v.z >= -v.w && v.w > 1e-6 }
	if in(&a) && in(&b) && in(&c) {
		d.raster(a, b, c)
		return
	}
	poly := []glVert{a, b, c}
	dist := func(v *glVert) float32 { return min(v.z+v.w, v.w-1e-6) }
	var out []glVert
	for i := range poly {
		p, q := &poly[i], &poly[(i+1)%len(poly)]
		dp, dq := dist(p), dist(q)
		if dp >= 0 {
			out = append(out, *p)
		}
		if (dp >= 0) != (dq >= 0) {
			t := dp / (dp - dq)
			out = append(out, lerpVert(p, q, t))
		}
	}
	for i := 1; i+1 < len(out); i++ {
		d.raster(out[0], out[i], out[i+1])
	}
}

func lerpVert(p, q *glVert, t float32) glVert {
	l := func(a, b float32) float32 { return a + (b-a)*t }
	v := glVert{x: l(p.x, q.x), y: l(p.y, q.y), z: l(p.z, q.z), w: l(p.w, q.w)}
	for k := 0; k < 4; k++ {
		v.col[k] = l(p.col[k], q.col[k])
		v.add[k] = l(p.add[k], q.add[k])
	}
	for u := 0; u < 2; u++ {
		v.tc[u] = [2]float32{l(p.tc[u][0], q.tc[u][0]), l(p.tc[u][1], q.tc[u][1])}
	}
	if p.vary != nil {
		v.vary = make([]float32, len(p.vary))
		for k := range v.vary {
			if k < len(q.vary) {
				v.vary[k] = l(p.vary[k], q.vary[k])
			}
		}
	}
	return v
}

// raster draws one triangle whose vertices are in clip space.
func (d *drawState) raster(a, b, c glVert) {
	var sx, sy, sz, iw [3]float32
	vs := [3]*glVert{&a, &b, &c}
	for i, v := range vs {
		w := 1 / v.w
		// snapped to 1/16 pixel, as GPUs do: a triangle whose corners are
		// in line then has no area at all and draws nothing (unsnapped,
		// rounding leaves it a hairline)
		sx[i] = snap16((v.x*w+1)*d.vp[2]/2 + d.vp[0])
		sy[i] = snap16((v.y*w+1)*d.vp[3]/2 + d.vp[1])
		sz[i] = v.z*w*0.5 + 0.5
		iw[i] = w
	}
	area := (sx[1]-sx[0])*(sy[2]-sy[0]) - (sx[2]-sx[0])*(sy[1]-sy[0])
	if area == 0 || math.IsNaN(float64(area)) {
		return
	}
	if d.cull {
		ccw := area > 0
		front := ccw == d.ccwFront
		if front && d.cullFront || !front && d.cullBack {
			return
		}
	}
	// bounding box
	minx := int(math.Floor(float64(min(sx[0], sx[1], sx[2]))))
	maxx := int(math.Ceil(float64(max(sx[0], sx[1], sx[2]))))
	miny := int(math.Floor(float64(min(sy[0], sy[1], sy[2]))))
	maxy := int(math.Ceil(float64(max(sy[0], sy[1], sy[2]))))
	minx, miny = max(minx, d.x0), max(miny, d.y0)
	maxx, maxy = min(maxx, d.x1), min(maxy, d.y1)
	if minx >= maxx || miny >= maxy {
		return
	}
	if area < 0 {
		// make the winding counter-clockwise for the edge functions
		vs[1], vs[2] = vs[2], vs[1]
		sx[1], sx[2] = sx[2], sx[1]
		sy[1], sy[2] = sy[2], sy[1]
		sz[1], sz[2] = sz[2], sz[1]
		iw[1], iw[2] = iw[2], iw[1]
		area = -area
	}
	inv := 1 / area
	// attribute planes: value/w at each vertex
	nu := len(d.units)
	var col [8]rastAttr
	var tcs [2][2]rastAttr
	// A triangle facing the camera has the same w at its corners; rounding
	// leaves differences of about 1e-7 (Unity's perspective camera on
	// Spider-Man's flat pages), which would cost the affine fast path for
	// nothing. Under 1e-5 of w the texture error stays far below a texel.
	lo, hi := min(iw[0], iw[1], iw[2]), max(iw[0], iw[1], iw[2])
	persp := hi-lo > 1e-5*max(abs32(hi), abs32(lo))
	for i, v := range vs {
		f := float32(1)
		if persp {
			f = iw[i]
		}
		for k := 0; k < 4; k++ {
			col[k].v[i] = v.col[k] * f
			col[4+k].v[i] = v.add[k] * f
		}
		for u := 0; u < nu; u++ {
			tcs[u][0].v[i] = v.tc[u][0] * f
			tcs[u][1].v[i] = v.tc[u][1] * f
		}
	}
	// edge function e_i(x,y) for the edge opposite vertex i
	ex := [3]float32{sy[1] - sy[2], sy[2] - sy[0], sy[0] - sy[1]}
	ey := [3]float32{sx[2] - sx[1], sx[0] - sx[2], sx[1] - sx[0]}
	ec := [3]float32{sx[1]*sy[2] - sx[2]*sy[1], sx[2]*sy[0] - sx[0]*sy[2], sx[0]*sy[1] - sx[1]*sy[0]}
	topLeft := func(i int) bool { return ex[i] > 0 || ex[i] == 0 && ey[i] < 0 }
	tl := [3]bool{topLeft(0), topLeft(1), topLeft(2)}
	if d.pix != nil {
		d.rasterPixel(vs, minx, miny, maxx, maxy, ex, ey, ec, tl, inv, sz, iw, persp)
		return
	}
	// flat color (common for textured quads)
	flatCol := col[0].v[0] == col[0].v[1] && col[0].v[1] == col[0].v[2] && col[1].v[0] == col[1].v[1] && col[1].v[1] == col[1].v[2] &&
		col[2].v[0] == col[2].v[1] && col[2].v[1] == col[2].v[2] && col[3].v[0] == col[3].v[1] && col[3].v[1] == col[3].v[2] && !persp
	if d.prog != nil && d.prog.perVert {
		flatCol = false
	}
	flatZ := sz[0] == sz[1] && sz[1] == sz[2]
	if flatCol && nu <= 1 && d.prog == nil && d.fastOK() {
		var st [2][3]float32
		if nu == 1 {
			st = [2][3]float32{tcs[0][0].v, tcs[0][1].v}
		}
		d.rasterFast(minx, miny, maxx, maxy, ex, ey, ec, tl, inv,
			[4]float32{col[0].v[0], col[1].v[0], col[2].v[0], col[3].v[0]}, st, nu == 1, sz)
		return
	}
	// rows write disjoint pixels, so they can be shared out between CPUs
	d.emit(miny, maxy, (maxx-minx)*(maxy-miny), func(ya, yb int) {
		d.rasterRows(ya, yb, minx, maxx, ex, ey, ec, tl, inv, sz, iw, persp, flatZ, flatCol, &col, &tcs)
	})
}

type rastAttr struct{ v [3]float32 }

// rasterRows is the general rasteriser's work for rows [ya, yb).
func (d *drawState) rasterRows(ya, yb, minx, maxx int, ex, ey, ec [3]float32, tl [3]bool, inv float32, sz, iw [3]float32, persp, flatZ, flatCol bool, col *[8]rastAttr, tcs *[2][2]rastAttr) {
	nu := len(d.units)
	cw := d.col.w
	pix := d.col.pix
	for y := ya; y < yb; y++ {
		py := float32(y) + 0.5
		px0 := float32(minx) + 0.5
		e0 := ex[0]*px0 + ey[0]*py + ec[0]
		e1 := ex[1]*px0 + ey[1]*py + ec[1]
		e2 := ex[2]*px0 + ey[2]*py + ec[2]
		for x := minx; x < maxx; x, e0, e1, e2 = x+1, e0+ex[0], e1+ex[1], e2+ex[2] {
			if e0 < 0 || e1 < 0 || e2 < 0 {
				continue
			}
			if e0 == 0 && !tl[0] || e1 == 0 && !tl[1] || e2 == 0 && !tl[2] {
				continue
			}
			b0, b1, b2 := e0*inv, e1*inv, e2*inv
			z := sz[0]
			if !flatZ {
				// from vertex 0: the weights' sum is 1 only to about
				// 1e-5 (the edge functions are differences of large
				// products), and a perspective scene's depths differ by
				// less than that
				z = sz[0] + b1*(sz[1]-sz[0]) + b2*(sz[2]-sz[0])
			}
			pi := y*cw + x
			if !d.testDepthStencil(pi, z) {
				continue
			}
			w := float32(1)
			if persp {
				w = 1 / (b0*iw[0] + b1*iw[1] + b2*iw[2])
			}
			var frag [4]float32
			if flatCol {
				frag = [4]float32{col[0].v[0], col[1].v[0], col[2].v[0], col[3].v[0]}
			} else {
				for k := 0; k < 4; k++ {
					frag[k] = (b0*col[k].v[0] + b1*col[k].v[1] + b2*col[k].v[2]) * w
				}
			}
			prim := frag
			if d.prog != nil {
				tex := [4]float32{0, 0, 0, 1}
				if nu > 0 {
					s := (b0*tcs[0][0].v[0] + b1*tcs[0][0].v[1] + b2*tcs[0][0].v[2]) * w
					t := (b0*tcs[0][1].v[0] + b1*tcs[0][1].v[1] + b2*tcs[0][1].v[2]) * w
					tex = d.units[0].sample(s, t)
				}
				var out [4]float32
				if d.prog.perVert {
					for k := 0; k < 4; k++ {
						a := (b0*col[4+k].v[0] + b1*col[4+k].v[1] + b2*col[4+k].v[2]) * w
						out[k] = min(max(tex[k]*frag[k]+a, 0), 1)
					}
					if d.prog.alphaCut && out[3] < 0.002 {
						continue // discarded
					}
				} else {
					out = d.prog.eval(tex, frag)
				}
				if !d.fragment(pix[pi*4:pi*4+4], out) {
					continue // alpha test failed: no depth write either
				}
				if d.dep != nil && d.dMask && d.depthTest {
					d.dep[pi] = z
				}
				d.stencilPassed(pi)
				continue
			}
			for u := 0; u < nu; u++ {
				s := (b0*tcs[u][0].v[0] + b1*tcs[u][0].v[1] + b2*tcs[u][0].v[2]) * w
				t := (b0*tcs[u][1].v[0] + b1*tcs[u][1].v[1] + b2*tcs[u][1].v[2]) * w
				frag = d.units[u].apply(frag, prim, s, t)
			}
			if !d.fragment(pix[pi*4:pi*4+4], frag) {
				continue // alpha test failed: no depth write either
			}
			if d.dep != nil && d.dMask && d.depthTest {
				d.dep[pi] = z
			}
			d.stencilPassed(pi)
		}
	}
}

// rect fills an axis-aligned window rectangle with a flat color (points).
func (d *drawState) rect(x0, y0, x1, y1, z float32, col [4]float32) {
	ix0, iy0 := max(int(x0+0.5), d.x0), max(int(y0+0.5), d.y0)
	ix1, iy1 := min(int(x1+0.5), d.x1), min(int(y1+0.5), d.y1)
	if ix0 >= ix1 || iy0 >= iy1 {
		return
	}
	d.emit(iy0, iy1, (ix1-ix0)*(iy1-iy0), func(ya, yb int) {
		for y := ya; y < yb; y++ {
			for x := ix0; x < ix1; x++ {
				pi := y*d.col.w + x
				if !d.testDepthStencil(pi, z) {
					continue
				}
				if d.fragment(d.col.pix[pi*4:pi*4+4], col) {
					d.stencilPassed(pi)
				}
			}
		}
	})
}

func depthPass(f uint32, z, cur float32) bool {
	switch f {
	case 0x0200:
		return false
	case 0x0201:
		return z < cur
	case 0x0202:
		return z == cur
	case 0x0203:
		return z <= cur
	case 0x0204:
		return z > cur
	case 0x0205:
		return z != cur
	case 0x0206:
		return z >= cur
	}
	return true
}

// fragment runs the alpha test and blending, then writes the pixel. It
// reports whether the fragment passed the alpha test.
func (d *drawState) fragment(dst []byte, f [4]float32) bool {
	for k := range f {
		if f[k] < 0 {
			f[k] = 0
		} else if f[k] > 1 {
			f[k] = 1
		}
	}
	if d.premul {
		f[0], f[1], f[2] = f[0]*f[3], f[1]*f[3], f[2]*f[3]
	}
	if d.alphaTest && !depthPass(d.aFunc, f[3], d.aRef) {
		// alpha functions share depth's enum values (NEVER..ALWAYS)
		return false
	}
	if d.blend {
		// the usual modes (alpha and premultiplied alpha, with every
		// channel written), worked directly
		if d.cMask == [4]bool{true, true, true, true} && d.bd == 0x0303 && d.bda == 0x0303 &&
			(d.bs == 0x0302 || d.bs == 1) && (d.bsa == 0x0302 || d.bsa == 1) {
			a := f[3]
			if a <= 0 && d.bs == 0x0302 && d.bsa == 0x0302 {
				return true // nothing to add
			}
			inv := 1 - a
			sc, sa := float32(1), float32(1)
			if d.bs == 0x0302 {
				sc = a
			}
			if d.bsa == 0x0302 {
				sa = a
			}
			dst[0] = clamp8((f[0]*sc + float32(dst[0])/255*inv) * 255)
			dst[1] = clamp8((f[1]*sc + float32(dst[1])/255*inv) * 255)
			dst[2] = clamp8((f[2]*sc + float32(dst[2])/255*inv) * 255)
			dst[3] = clamp8((f[3]*sa + float32(dst[3])/255*inv) * 255)
			return true
		}
		dc := [4]float32{float32(dst[0]) / 255, float32(dst[1]) / 255, float32(dst[2]) / 255, float32(dst[3]) / 255}
		var out [4]float32
		for k := 0; k < 4; k++ {
			sf, df := d.bs, d.bd
			if k == 3 {
				sf, df = d.bsa, d.bda
			}
			out[k] = f[k]*blendFactor(sf, k, f, dc) + dc[k]*blendFactor(df, k, f, dc)
		}
		f = out
	}
	for k := 0; k < 4; k++ {
		if d.cMask[k] {
			dst[k] = clamp8(f[k] * 255)
		}
	}
	return true
}

func blendFactor(fn uint32, k int, s, d [4]float32) float32 {
	switch fn {
	case 0:
		return 0
	case 1:
		return 1
	case 0x0300:
		return s[k]
	case 0x0301:
		return 1 - s[k]
	case 0x0302:
		return s[3]
	case 0x0303:
		return 1 - s[3]
	case 0x0304:
		return d[3]
	case 0x0305:
		return 1 - d[3]
	case 0x0306:
		return d[k]
	case 0x0307:
		return 1 - d[k]
	case 0x0308:
		if k == 3 {
			return 1
		}
		return min(s[3], 1-d[3])
	}
	return 1
}

// sample reads a texture at (s, t) with its wrap and filter modes.
func (u *drawUnit) sample(s, t float32) [4]float32 {
	tx := u.t
	w, h := tx.w, tx.h
	fx := s*float32(w) - 0.5
	fy := t*float32(h) - 0.5
	// the usual case: four texels inside the texture, no wrapping
	if !u.near && fx >= 0 && fy >= 0 && fx < float32(w-1) && fy < float32(h-1) {
		x0, y0 := int(fx), int(fy)
		ax, ay := fx-float32(x0), fy-float32(y0)
		o := (y0*w + x0) * 4
		px := tx.pix[o : o+w*4+8]
		r0, r1 := px[0:4:4], px[4:8:8]
		q := w * 4
		r2, r3 := px[q:q+4:q+4], px[q+4:q+8:q+8]
		w0, w1, w2, w3 := (1-ax)*(1-ay), ax*(1-ay), (1-ax)*ay, ax*ay
		const k = 1.0 / 255
		return [4]float32{
			(float32(r0[0])*w0 + float32(r1[0])*w1 + float32(r2[0])*w2 + float32(r3[0])*w3) * k,
			(float32(r0[1])*w0 + float32(r1[1])*w1 + float32(r2[1])*w2 + float32(r3[1])*w3) * k,
			(float32(r0[2])*w0 + float32(r1[2])*w1 + float32(r2[2])*w2 + float32(r3[2])*w3) * k,
			(float32(r0[3])*w0 + float32(r1[3])*w1 + float32(r2[3])*w2 + float32(r3[3])*w3) * k,
		}
	}
	wrap := func(i, n int, mode uint32) int {
		switch mode {
		case 0x812F: // clamp to edge
			if i < 0 {
				return 0
			}
			if i >= n {
				return n - 1
			}
			return i
		case 0x8370: // mirrored repeat
			p := i % (2 * n)
			if p < 0 {
				p += 2 * n
			}
			if p >= n {
				p = 2*n - 1 - p
			}
			return p
		}
		i %= n
		if i < 0 {
			i += n
		}
		return i
	}
	px := tx.pix
	at := func(x, y int) (float32, float32, float32, float32) {
		o := (wrap(y, h, tx.wrapT)*w + wrap(x, w, tx.wrapS)) * 4
		return float32(px[o]), float32(px[o+1]), float32(px[o+2]), float32(px[o+3])
	}
	var r, g, b, a float32
	if u.near {
		r, g, b, a = at(int(math.Floor(float64(fx+0.5))), int(math.Floor(float64(fy+0.5))))
	} else {
		x0f, y0f := float32(math.Floor(float64(fx))), float32(math.Floor(float64(fy)))
		ax, ay := fx-x0f, fy-y0f
		x0, y0 := int(x0f), int(y0f)
		r0, g0, b0, a0 := at(x0, y0)
		r1, g1, b1, a1 := at(x0+1, y0)
		r2, g2, b2, a2 := at(x0, y0+1)
		r3, g3, b3, a3 := at(x0+1, y0+1)
		w0, w1, w2, w3 := (1-ax)*(1-ay), ax*(1-ay), (1-ax)*ay, ax*ay
		r = r0*w0 + r1*w1 + r2*w2 + r3*w3
		g = g0*w0 + g1*w1 + g2*w2 + g3*w3
		b = b0*w0 + b1*w1 + b2*w2 + b3*w3
		a = a0*w0 + a1*w1 + a2*w2 + a3*w3
	}
	return [4]float32{r / 255, g / 255, b / 255, a / 255}
}

// apply runs one texture environment stage.
func (u *drawUnit) apply(prev, prim [4]float32, s, t float32) [4]float32 {
	tc := u.sample(s, t)
	e := &u.env
	fmtA := u.t.format == 0x1906                           // alpha only
	fmtNoA := u.t.format == 0x1907 || u.t.format == 0x1909 // no alpha
	switch e.mode {
	case 0x1E01: // REPLACE
		if fmtA {
			return [4]float32{prev[0], prev[1], prev[2], tc[3]}
		}
		if fmtNoA {
			return [4]float32{tc[0], tc[1], tc[2], prev[3]}
		}
		return tc
	case 0x2101: // DECAL
		return [4]float32{prev[0]*(1-tc[3]) + tc[0]*tc[3], prev[1]*(1-tc[3]) + tc[1]*tc[3], prev[2]*(1-tc[3]) + tc[2]*tc[3], prev[3]}
	case 0x0BE2: // BLEND
		c := e.color
		return [4]float32{prev[0]*(1-tc[0]) + c[0]*tc[0], prev[1]*(1-tc[1]) + c[1]*tc[1], prev[2]*(1-tc[2]) + c[2]*tc[2], prev[3] * tc[3]}
	case 0x0104: // ADD
		return [4]float32{prev[0] + tc[0], prev[1] + tc[1], prev[2] + tc[2], prev[3] * tc[3]}
	case 0x8570: // COMBINE
		if u.fast.on {
			return u.combineFast(&prev, &prim, &tc)
		}
		return u.combine(prev, prim, tc)
	}
	// MODULATE
	return [4]float32{prev[0] * tc[0], prev[1] * tc[1], prev[2] * tc[2], prev[3] * tc[3]}
}

func (u *drawUnit) combine(prev, prim, tc [4]float32) [4]float32 {
	// (worked without closures: this runs for every pixel of a GL_COMBINE
	// texture, and Planes Fire & Rescue's card screens are made of them)
	e := &u.env
	var rgbArgs, aArgs [3][3]float32
	for i := 0; i < 3; i++ {
		rgbArgs[i] = combineOp(combineSrc(e, e.srcRGB[i], &prev, &prim, &tc), e.opRGB[i], false)
		aArgs[i] = combineOp(combineSrc(e, e.srcA[i], &prev, &prim, &tc), e.opA[i], true)
	}
	rgb := combineFn(e.combRGB, &rgbArgs, 3)
	al := combineFn(e.combA, &aArgs, 1)
	sr, sa := e.scaleRGB, e.scaleA
	if sr == 0 {
		sr = 1
	}
	if sa == 0 {
		sa = 1
	}
	return [4]float32{rgb[0] * sr, rgb[1] * sr, rgb[2] * sr, al[0] * sa}
}

// combineFast is GL_COMBINE's common case, worked out once per draw
// (combinePlan): each of RGB and alpha the first argument or the first two
// multiplied (REPLACE, MODULATE), taken as they are (no ONE_MINUS), no
// scaling. Planes Fire & Rescue's card screens mask with these: a
// texture's colour times the vertex colour, the previous stage's colour
// with the texture's alpha.
type combineFast struct {
	on           bool
	rgbMod, aMod bool     // MODULATE (else REPLACE)
	rgbSrc, aSrc [2]uint8 // 0 the constant, 1 primary, 2 previous, 3 texture
	rgbAlpha     [2]bool  // the RGB argument is the source's alpha
}

func combinePlan(e *texEnv) combineFast {
	if e.mode != 0x8570 || e.scaleRGB != 0 && e.scaleRGB != 1 || e.scaleA != 0 && e.scaleA != 1 {
		return combineFast{}
	}
	idx := func(which uint32) uint8 {
		switch which {
		case 0x8576:
			return 0
		case 0x8577:
			return 1
		case 0x8578:
			return 2
		}
		return 3
	}
	f := combineFast{on: true}
	switch e.combRGB {
	case 0x2100: // MODULATE
		f.rgbMod = true
	case 0x1E01:
	default:
		return combineFast{}
	}
	switch e.combA {
	case 0x2100:
		f.aMod = true
	case 0x1E01:
	default:
		return combineFast{}
	}
	for k := 0; k < 2; k++ {
		switch e.opRGB[k] {
		case 0x0300:
		case 0x0302:
			f.rgbAlpha[k] = true
		default:
			return combineFast{}
		}
		if e.opA[k] != 0x0302 && e.opA[k] != 0x0300 {
			return combineFast{}
		}
		f.rgbSrc[k], f.aSrc[k] = idx(e.srcRGB[k]), idx(e.srcA[k])
	}
	return f
}

func (u *drawUnit) combineFast(prev, prim, tc *[4]float32) [4]float32 {
	f := &u.fast
	src := [4]*[4]float32{&u.env.color, prim, prev, tc}
	var out [4]float32
	a := src[f.rgbSrc[0]]
	if f.rgbAlpha[0] {
		out[0], out[1], out[2] = a[3], a[3], a[3]
	} else {
		out[0], out[1], out[2] = a[0], a[1], a[2]
	}
	if f.rgbMod {
		b := src[f.rgbSrc[1]]
		if f.rgbAlpha[1] {
			out[0], out[1], out[2] = out[0]*b[3], out[1]*b[3], out[2]*b[3]
		} else {
			out[0], out[1], out[2] = out[0]*b[0], out[1]*b[1], out[2]*b[2]
		}
	}
	out[3] = src[f.aSrc[0]][3]
	if f.aMod {
		out[3] *= src[f.aSrc[1]][3]
	}
	return out
}

// combineSrc is a GL_COMBINE source: the constant colour, the primary
// colour, the previous stage's or the texture's.
func combineSrc(e *texEnv, which uint32, prev, prim, tc *[4]float32) *[4]float32 {
	switch which {
	case 0x8576:
		return &e.color
	case 0x8577:
		return prim
	case 0x8578:
		return prev
	}
	return tc
}

// combineOp is a GL_COMBINE operand: the colour, its alpha, or one minus.
func combineOp(v *[4]float32, o uint32, alpha bool) [3]float32 {
	switch o {
	case 0x0301:
		return [3]float32{1 - v[0], 1 - v[1], 1 - v[2]}
	case 0x0302:
		return [3]float32{v[3], v[3], v[3]}
	case 0x0303:
		return [3]float32{1 - v[3], 1 - v[3], 1 - v[3]}
	}
	if alpha {
		return [3]float32{v[3], v[3], v[3]}
	}
	return [3]float32{v[0], v[1], v[2]}
}

// combineFn is the GL_COMBINE function on the first n components.
func combineFn(f uint32, args *[3][3]float32, n int) [3]float32 {
	a, b, c := &args[0], &args[1], &args[2]
	var r [3]float32
	switch f {
	case 0x1E01: // REPLACE
		r = *a
	case 0x0104: // ADD
		for k := 0; k < n; k++ {
			r[k] = a[k] + b[k]
		}
	case 0x8574: // ADD_SIGNED
		for k := 0; k < n; k++ {
			r[k] = a[k] + b[k] - 0.5
		}
	case 0x8575: // INTERPOLATE
		for k := 0; k < n; k++ {
			r[k] = a[k]*c[k] + b[k]*(1-c[k])
		}
	case 0x84E7: // SUBTRACT
		for k := 0; k < n; k++ {
			r[k] = a[k] - b[k]
		}
	case 0x86AE, 0x86AF: // DOT3
		d := 4 * ((a[0]-0.5)*(b[0]-0.5) + (a[1]-0.5)*(b[1]-0.5) + (a[2]-0.5)*(b[2]-0.5))
		for k := 0; k < n; k++ {
			r[k] = d
		}
	default: // MODULATE
		for k := 0; k < n; k++ {
			r[k] = a[k] * b[k]
		}
	}
	return r
}

// glDrawTex draws the bound texture(s) as a window-aligned rectangle
// (GL_OES_draw_texture), using each texture's crop rectangle.
func (m *Machine) glDrawTex(g *glCtx, x, y, z, w, h float32) {
	d := g.drawSetup()
	if d == nil || w <= 0 || h <= 0 {
		return
	}
	m.rq.flush() // drawn at once, after what is queued
	crops := make([][4]float32, len(d.units))
	for i, u := range d.units {
		cr, ok := m.glCrop(u.t)
		if !ok {
			cr = [4]float32{0, 0, float32(u.t.w), float32(u.t.h)}
		}
		crops[i] = cr
	}
	ix0, iy0 := max(int(math.Floor(float64(x))), d.x0), max(int(math.Floor(float64(y))), d.y0)
	ix1, iy1 := min(int(math.Ceil(float64(x+w))), d.x1), min(int(math.Ceil(float64(y+h))), d.y1)
	for py := iy0; py < iy1; py++ {
		for px := ix0; px < ix1; px++ {
			fx, fy := (float32(px)+0.5-x)/w, (float32(py)+0.5-y)/h
			if fx < 0 || fy < 0 || fx >= 1 || fy >= 1 {
				continue
			}
			frag := g.color
			for i := range d.units {
				u := &d.units[i]
				cr := crops[i]
				s := (cr[0] + fx*cr[2]) / float32(u.t.w)
				t := (cr[1] + fy*cr[3]) / float32(u.t.h)
				frag = u.apply(frag, g.color, s, t)
			}
			pi := py*d.col.w + px
			d.fragment(d.col.pix[pi*4:pi*4+4], frag)
		}
	}
}

// glDebug, when set (tests), sees every triangle before it is drawn.
var glDebug func(g *glCtx, a, b, c *glVert, d *drawState)

// snap16 rounds a screen coordinate to the nearest 1/16 pixel.
func snap16(v float32) float32 {
	if v != v || v > 1e7 || v < -1e7 {
		return v
	}
	return float32(math.Round(float64(v)*16)) / 16
}
