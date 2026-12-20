package gles

import (
	"math"
	"sync"
)

// noSpanClip turns off the row clipping in rastNow (tests compare both).
var noSpanClip bool

// noBlendShortcut makes rastNow blend the long way (tests compare both).
var noBlendShortcut bool

func (g *GL) fetch(c *call, arr *array, idx int, n int, def [4]float32) [4]float32 {
	out := def
	if !arr.on {
		return out
	}
	sz := typeSize(arr.typ)
	stride := int(arr.stride)
	if stride == 0 {
		stride = sz * arr.size
	}
	off := idx * stride
	var raw []byte
	if arr.buf != 0 {
		b := g.bufs[arr.buf]
		o := int(arr.ptr) + off
		if o < 0 || o+sz*arr.size > len(b) {
			return out
		}
		raw = b[o : o+sz*arr.size]
	} else {
		raw = c.temp(arr.ptr+uint32(off), sz*arr.size)
		if c.bad {
			return out
		}
	}
	for i := 0; i < arr.size && i < n; i++ {
		p := raw[i*sz:]
		switch arr.typ {
		case 0x1400:
			out[i] = float32(int8(p[0]))
		case 0x1401:
			out[i] = float32(p[0])
		case 0x1402:
			out[i] = float32(int16(uint16(p[0]) | uint16(p[1])<<8))
		case 0x1403:
			out[i] = float32(uint16(p[0]) | uint16(p[1])<<8)
		case 0x140C:
			out[i] = fx(uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16 | uint32(p[3])<<24)
		default:
			out[i] = fl(uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16 | uint32(p[3])<<24)
		}
	}
	return out
}

func (g *GL) draw(c *call, prim uint32, first, count int, itype, iptr uint32, indexed bool) {
	if count <= 0 || count > 1<<20 || !g.va.on {
		return
	}
	idx := drawIndexBuf(g, count)
	if indexed {
		isz := 2
		if itype == 0x1401 {
			isz = 1
		}
		var raw []byte
		if g.elemBuf != 0 {
			b := g.bufs[g.elemBuf]
			if int(iptr)+count*isz > len(b) {
				return
			}
			raw = b[iptr:]
		} else {
			raw = c.temp(iptr, count*isz) // made into idx before any other temp
			if c.bad {
				return
			}
		}
		for i := range idx {
			if isz == 1 {
				idx[i] = int(raw[i])
			} else {
				idx[i] = int(raw[i*2]) | int(raw[i*2+1])<<8
			}
		}
	} else {
		for i := range idx {
			idx[i] = first + i
		}
	}
	mv := g.stacks[0][len(g.stacks[0])-1]
	pr := g.stacks[1][len(g.stacks[1])-1]
	tm := g.stacks[2][len(g.stacks[2])-1]
	mvp := pr.mul(mv)
	if cap(g.vs) < count {
		g.vs = make([]vert, count)
	}
	vs := g.vs[:count]
	skin := g.skinned(c)
	bound0, tex0, ta0 := g.unit0()
	lit := g.lighting()
	fog := g.fogOn()
	var nmat [9]float32
	if lit != nil {
		nmat = normalMatrix(mv)
	}
	colScale := float32(1)
	if g.ca.on && (g.ca.typ == 0x1401) {
		colScale = 1.0 / 255
	}
	nrm := (*[3]float32)(g.nrm[:3]) // kept in the GL: the skinning function takes its address
	for i, ix := range idx {
		p := g.fetch(c, &g.va, ix, 4, [4]float32{0, 0, 0, 1})
		col := g.cur
		if g.ca.on {
			col = g.fetch(c, &g.ca, ix, 4, [4]float32{0, 0, 0, 1})
			if g.ca.size < 4 {
				col[3] = 1 / colScale
			}
			for k := range col {
				col[k] *= colScale
			}
		}
		tc := g.fetch(c, ta0, ix, 4, [4]float32{0, 0, 0, 1})
		if c.bad {
			return
		}
		v := &vs[i]
		var eye [4]float32
		*nrm = [3]float32{}
		if lit != nil {
			*nrm = lit.normal
			if lit.na.on {
				f := g.fetch(c, &lit.na, ix, 3, [4]float32{0, 0, 1, 0})
				*nrm = [3]float32{f[0], f[1], f[2]}
			}
		}
		if skin != nil {
			var np *[3]float32
			if lit != nil {
				np = nrm
			}
			eye = skin(ix, p, np)
			v.x, v.y, v.z, v.w = pr.apply(eye[0], eye[1], eye[2], eye[3])
		} else {
			v.x, v.y, v.z, v.w = mvp.apply(p[0], p[1], p[2], p[3])
			if lit != nil {
				x, y, z, w := mv.apply(p[0], p[1], p[2], p[3])
				eye = [4]float32{x, y, z, w}
				*nrm = [3]float32{
					nmat[0]*nrm[0] + nmat[1]*nrm[1] + nmat[2]*nrm[2],
					nmat[3]*nrm[0] + nmat[4]*nrm[1] + nmat[5]*nrm[2],
					nmat[6]*nrm[0] + nmat[7]*nrm[1] + nmat[8]*nrm[2],
				}
			}
		}
		if lit != nil {
			if c.bad {
				return
			}
			col = g.shade(lit, eye, norm3(*nrm), col)
		}
		v.r, v.g, v.b, v.a = col[0], col[1], col[2], col[3]
		s, t, _, q := tm.apply(tc[0], tc[1], tc[2], tc[3])
		if q != 0 && q != 1 {
			s, t = s/q, t/q
		}
		v.s, v.t = s, t
		v.fog = 0
		if fog != nil {
			if lit == nil && skin == nil { // else eye is already worked out
				x, y, z, w := mv.apply(p[0], p[1], p[2], p[3])
				eye = [4]float32{x, y, z, w}
			}
			ez := eye[2]
			if eye[3] != 0 && eye[3] != 1 {
				ez /= eye[3]
			}
			v.fog = fog.amount(ez)
		}
	}
	var tex *texture
	if tex0 {
		if t := g.tex[bound0]; t != nil && t.w > 0 {
			tex = t
		}
	}
	tri := func(a, b, cc int) { g.clipTri(vs[a], vs[b], vs[cc], tex) }
	switch prim {
	case 4:
		for i := 0; i+2 < count; i += 3 {
			tri(i, i+1, i+2)
		}
	case 5:
		// Every other triangle of a strip has its first two corners
		// swapped, so that all of them wind the same way (the GL spec's
		// rule; it matters once back faces are culled).
		for i := 0; i+2 < count; i++ {
			if i&1 == 0 {
				tri(i, i+1, i+2)
			} else {
				tri(i+1, i, i+2)
			}
		}
	case 6:
		for i := 1; i+1 < count; i++ {
			tri(0, i, i+1)
		}
	case 0: // points
		g.drawPoints(vs, func(i int) float32 {
			p := g.fetch(c, &g.va, idx[i], 4, [4]float32{0, 0, 0, 1})
			x, y, z, w := mv.apply(p[0], p[1], p[2], p[3])
			if w != 0 && w != 1 {
				x, y, z = x/w, y/w, z/w
			}
			return float32(math.Sqrt(float64(x*x + y*y + z*z)))
		}, tex)
	case 1: // lines
		for i := 0; i+1 < count; i += 2 {
			g.drawLine(vs[i], vs[i+1], tex)
		}
	case 2, 3: // line loop, line strip
		for i := 0; i+1 < count; i++ {
			g.drawLine(vs[i], vs[i+1], tex)
		}
		if prim == 2 && count > 2 {
			g.drawLine(vs[count-1], vs[0], tex)
		}
	default:
		g.warn("primitive type " + hex(prim))
	}
}

// drawIndexBuf is a reused buffer of n indices for g's draws (kept beside
// the GL, out of its saved layout).
func drawIndexBuf(g *GL, n int) []int {
	idxMu.Lock()
	b := idxBufs[g]
	if cap(b) < n {
		b = make([]int, n)
		idxBufs[g] = b
	}
	idxMu.Unlock()
	return b[:n]
}

var (
	idxMu   sync.Mutex
	idxBufs = map[*GL][]int{}
)

func lerpV(a, b vert, t float32) vert {
	l := func(x, y float32) float32 { return x + (y-x)*t }
	return vert{l(a.x, b.x), l(a.y, b.y), l(a.z, b.z), l(a.w, b.w), l(a.r, b.r), l(a.g, b.g), l(a.b, b.b), l(a.a, b.a), l(a.s, b.s), l(a.t, b.t), l(a.fog, b.fog)}
}

// clipTri clips against the near plane (w > eps) and rasterises the result.
func (g *GL) clipTri(a, b, c vert, tex *texture) { g.clipTriOpt(a, b, c, tex, false) }

func (g *GL) clipTriOpt(a, b, c vert, tex *texture, nocull bool) {
	const eps = 1e-5
	in := [3]vert{a, b, c}
	var out [4]vert
	n := 0
	for i := 0; i < 3; i++ {
		p, q := in[i], in[(i+1)%3]
		pi, qi := p.w > eps, q.w > eps
		if pi {
			out[n] = p
			n++
		}
		if pi != qi {
			t := (eps - p.w) / (q.w - p.w)
			out[n] = lerpV(p, q, t)
			n++
		}
	}
	for i := 1; i+1 < n; i++ {
		g.rastOpt(out[0], out[i], out[i+1], tex, nocull)
	}
}

func clamp8(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// depthPass is cmp with the usual depth tests first, small enough to inline.
func depthPass(fn uint32, a, b float32) bool {
	if fn == 0x201 {
		return a < b
	}
	if fn == 0x203 {
		return a <= b
	}
	return cmp(fn, a, b)
}

func cmp(fn uint32, a, b float32) bool {
	switch fn {
	case 0x200:
		return false
	case 0x201:
		return a < b
	case 0x202:
		return a == b
	case 0x203:
		return a <= b
	case 0x204:
		return a > b
	case 0x205:
		return a != b
	case 0x206:
		return a >= b
	}
	return true
}

func factor(f uint32, s, d *[4]float32) [4]float32 {
	switch f {
	case 0:
		return [4]float32{}
	case 0x300:
		return *s
	case 0x301:
		return [4]float32{1 - s[0], 1 - s[1], 1 - s[2], 1 - s[3]}
	case 0x302:
		return [4]float32{s[3], s[3], s[3], s[3]}
	case 0x303:
		return [4]float32{1 - s[3], 1 - s[3], 1 - s[3], 1 - s[3]}
	case 0x304:
		return [4]float32{d[3], d[3], d[3], d[3]}
	case 0x305:
		return [4]float32{1 - d[3], 1 - d[3], 1 - d[3], 1 - d[3]}
	case 0x306:
		return *d
	case 0x307:
		return [4]float32{1 - d[0], 1 - d[1], 1 - d[2], 1 - d[3]}
	}
	return [4]float32{1, 1, 1, 1}
}

func wrap(i, n int, clamp bool) int {
	if clamp {
		if i < 0 {
			return 0
		}
		if i >= n {
			return n - 1
		}
		return i
	}
	i %= n
	if i < 0 {
		i += n
	}
	return i
}

func (t *texture) sample(s, tt float32) [4]float32 {
	u, v := s*float32(t.w), tt*float32(t.h)
	if !t.linear {
		x, y := wrap(ifloor(u), t.w, t.clampS), wrap(ifloor(v), t.h, t.clampT)
		p := t.pix[(y*t.w+x)*4:]
		return [4]float32{float32(p[0]) / 255, float32(p[1]) / 255, float32(p[2]) / 255, float32(p[3]) / 255}
	}
	u -= 0.5
	v -= 0.5
	x0, y0 := ifloor(u), ifloor(v)
	fx, fy := u-float32(x0), v-float32(y0)
	xa, xb := wrap(x0, t.w, t.clampS), wrap(x0+1, t.w, t.clampS)
	ya, yb := wrap(y0, t.h, t.clampT), wrap(y0+1, t.h, t.clampT)
	p00, p10 := t.pix[(ya*t.w+xa)*4:], t.pix[(ya*t.w+xb)*4:]
	p01, p11 := t.pix[(yb*t.w+xa)*4:], t.pix[(yb*t.w+xb)*4:]
	var o [4]float32
	for i := 0; i < 4; i++ {
		top := float32(p00[i]) + (float32(p10[i])-float32(p00[i]))*fx
		bot := float32(p01[i]) + (float32(p11[i])-float32(p01[i]))*fx
		o[i] = (top + (bot-top)*fy) / 255
	}
	return o
}

func ifloor(f float32) int {
	i := int(f)
	if float32(i) > f {
		i--
	}
	return i
}

func (g *GL) rast(a, b, c vert, tex *texture) { g.rastOpt(a, b, c, tex, false) }

// rastOpt is rast, with face culling skipped if nocull.
func (g *GL) rastOpt(a, b, c vert, tex *texture, nocull bool) {
	if q := g.aq; q != nil && q.on {
		q.cur = append(q.cur, rastJob{a, b, c, tex, nocull})
		return
	}
	g.rastNowOpt(a, b, c, tex, nocull)
}

// rastNow fills a triangle (on the worker when drawing is asynchronous).
func (g *GL) rastNow(a, b, c vert, tex *texture) { g.rastNowOpt(a, b, c, tex, false) }

func (g *GL) rastNowOpt(a, b, c vert, tex *texture, nocull bool) {
	vp, sc := g.scaled(g.vp), g.scaled(g.scissor)
	// perspective divide and viewport transform (framebuffer row 0 = top)
	vs := [3]*vert{&a, &b, &c}
	var iw [3]float32
	for i, v := range vs {
		iw[i] = 1 / v.w
		v.x = float32(vp[0]) + (v.x*iw[i]+1)*0.5*float32(vp[2])
		v.y = float32(g.H) - (float32(vp[1]) + (v.y*iw[i]+1)*0.5*float32(vp[3]))
		v.z = (v.z*iw[i] + 1) * 0.5
	}
	area := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
	if area == 0 {
		return
	}
	if !nocull && g.caps[0x0B44] && g.culled(area) {
		return
	}
	x0, x1 := vp[0], vp[0]+vp[2]
	y0, y1 := g.H-vp[1]-vp[3], g.H-vp[1]
	if g.caps[0x0C11] {
		if sc[0] > x0 {
			x0 = sc[0]
		}
		if sc[0]+sc[2] < x1 {
			x1 = sc[0] + sc[2]
		}
		if g.H-sc[1]-sc[3] > y0 {
			y0 = g.H - sc[1] - sc[3]
		}
		if g.H-sc[1] < y1 {
			y1 = g.H - sc[1]
		}
	}
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > g.W {
		x1 = g.W
	}
	if y1 > g.H {
		y1 = g.H
	}
	minf := func(p, q, r float32) float32 {
		if q < p {
			p = q
		}
		if r < p {
			p = r
		}
		return p
	}
	maxf := func(p, q, r float32) float32 {
		if q > p {
			p = q
		}
		if r > p {
			p = r
		}
		return p
	}
	if bx := ifloor(minf(a.x, b.x, c.x)); bx > x0 {
		x0 = bx
	}
	if by := ifloor(minf(a.y, b.y, c.y)); by > y0 {
		y0 = by
	}
	if bx := ifloor(maxf(a.x, b.x, c.x)) + 1; bx < x1 {
		x1 = bx
	}
	if by := ifloor(maxf(a.y, b.y, c.y)) + 1; by < y1 {
		y1 = by
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	dtest := g.caps[0x0B71]
	persp := iw[0] != iw[1] || iw[1] != iw[2]
	fogC := g.rastFog()
	if fogC == nil && (!dtest || a.z == b.z && b.z == c.z) && !persp && !g.NoFastPath && g.fastBands(&a, &b, &c, area, x0, x1, y0, y1, tex) {
		return
	}
	inv := 1 / area
	blend := g.caps[0x0BE2]
	atest := g.caps[0x0BC0]
	cv := newCover(&a, &b, &c, area)
	flatZ := a.z == b.z && b.z == c.z // exact, as interpolation could drift by a rounding step
	for y := y0; y < y1; y++ {
		py := float64(y) + 0.5
		// Only the part of the row near the triangle is tested (a margin of
		// two pixels each side; at still decides every pixel).
		xs, xe := x0, x1
		if !noSpanClip {
			lo, hi := cv.span(py)
			if l := math.Floor(lo-0.5) - 2; l > float64(xs) {
				xs = int(l)
			}
			if h := math.Floor(hi-0.5) + 3; h < float64(xe) {
				xe = int(h)
			}
		}
		for x := xs; x < xe; x++ {
			in, e0, e1 := cv.at(float64(x)+0.5, py)
			if !in {
				continue
			}
			w0, w1 := float32(e0)*inv, float32(e1)*inv
			w2 := 1 - w0 - w1
			off := y*g.W + x
			z := a.z
			if !flatZ {
				z = w0*a.z + w1*b.z + w2*c.z
			}
			if dtest && !depthPass(g.depthFn, z, g.depth[off]) {
				continue
			}
			q0, q1, q2 := w0, w1, w2
			if persp {
				q0, q1, q2 = w0*iw[0], w1*iw[1], w2*iw[2]
				s := 1 / (q0 + q1 + q2)
				q0, q1, q2 = q0*s, q1*s, q2*s
			}
			src := [4]float32{q0*a.r + q1*b.r + q2*c.r, q0*a.g + q1*b.g + q2*c.g, q0*a.b + q1*b.b + q2*c.b, q0*a.a + q1*b.a + q2*c.a}
			if tex != nil {
				tc := tex.sample(q0*a.s+q1*b.s+q2*c.s, q0*a.t+q1*b.t+q2*c.t)
				if g.texEnv == 0x2100 { // modulate, the usual one, inline
					for i := 0; i < 4; i++ {
						src[i] *= tc[i]
					}
				} else {
					src = g.texEnvApply(src, tc)
				}
			}
			if fogC != nil {
				if f := q0*a.fog + q1*b.fog + q2*c.fog; f > 0 {
					for i := 0; i < 3; i++ {
						src[i] += (fogC[i] - src[i]) * f
					}
				}
			}
			if atest && !cmp(g.alphaFn, src[3], g.alphaRef) {
				continue
			}
			d := g.color[off*4 : off*4+4]
			if blend {
				dst := [4]float32{float32(d[0]) / 255, float32(d[1]) / 255, float32(d[2]) / 255, float32(d[3]) / 255}
				for i := range src {
					src[i] = clamp8(src[i])
				}
				switch {
				case noBlendShortcut:
					sf, df := factor(g.blendS, &src, &dst), factor(g.blendD, &src, &dst)
					for i := 0; i < 4; i++ {
						src[i] = src[i]*sf[i] + dst[i]*df[i]
					}
				case g.blendS == 0x302 && g.blendD == 0x303: // the usual alpha blend, inline
					sa, da := src[3], 1-src[3]
					for i := 0; i < 4; i++ {
						src[i] = src[i]*sa + dst[i]*da
					}
				case g.blendS == 1 && g.blendD == 0x303: // premultiplied
					da := 1 - src[3]
					for i := 0; i < 4; i++ {
						src[i] = src[i]*1 + dst[i]*da
					}
				default:
					sf, df := factor(g.blendS, &src, &dst), factor(g.blendD, &src, &dst)
					for i := 0; i < 4; i++ {
						src[i] = src[i]*sf[i] + dst[i]*df[i]
					}
				}
			}
			d[0], d[1], d[2], d[3] = byte(clamp8(src[0])*255+0.5), byte(clamp8(src[1])*255+0.5), byte(clamp8(src[2])*255+0.5), byte(clamp8(src[3])*255+0.5)
			if dtest && g.depthMask {
				g.depth[off] = z
			}
		}
	}
}
