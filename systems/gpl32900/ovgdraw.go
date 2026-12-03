package gpl32900

import (
	"math"
	"sort"
)

// Drawing for the OpenVG engine. A path is OpenVG's own: segment bytes
// (P_OVG path registers 0x180 count, 0x184 segments) and 32-bit float
// coordinates (0x188); it is flattened, taken to the surface by the path
// matrix (0x110), filled with anti-aliasing (four sub-rows a pixel, exact
// coverage along each) and painted with a flat colour or a pattern, through
// the colour transform, over what is there.

type ovgPt struct{ x, y float32 }

// ovgCoordsPer is how many coordinates each OpenVG segment takes.
var ovgCoordsPer = [13]int{0, 2, 2, 1, 1, 4, 6, 2, 4, 5, 5, 5, 5}

// ovgFlatten turns a path into closed polygons in user space.
func ovgFlatten(segs []byte, coord func(i int) float32) [][]ovgPt {
	var polys [][]ovgPt
	var cur []ovgPt
	var sx, sy, px, py, cx, cy float32 // start, pen, last control point
	ci := 0
	finish := func() {
		if len(cur) > 1 {
			polys = append(polys, cur)
		}
		cur = nil
	}
	line := func(x, y float32) {
		if cur == nil {
			cur = []ovgPt{{px, py}}
		}
		cur = append(cur, ovgPt{x, y})
		px, py = x, y
	}
	for _, s := range segs {
		cmd := int(s >> 1 & 15)
		rel := s&1 != 0
		if cmd > 12 {
			break
		}
		n := ovgCoordsPer[cmd]
		var c [6]float32
		for i := 0; i < n; i++ {
			c[i] = coord(ci + i)
		}
		ci += n
		ox, oy := float32(0), float32(0)
		if rel {
			ox, oy = px, py
		}
		switch cmd {
		case 0: // close
			if cur != nil {
				line(sx, sy)
			}
			finish()
			px, py = sx, sy
			cx, cy = px, py
		case 1: // move
			finish()
			px, py = c[0]+ox, c[1]+oy
			sx, sy = px, py
			cx, cy = px, py
		case 2: // line
			line(c[0]+ox, c[1]+oy)
			cx, cy = px, py
		case 3: // horizontal
			line(c[0]+ox, py)
			cx, cy = px, py
		case 4: // vertical
			x := px
			if rel {
				line(x, c[0]+py)
			} else {
				line(x, c[0])
			}
			cx, cy = px, py
		case 5, 7: // quadratic (7: smooth, its control reflected)
			var qx, qy, ex, ey float32
			if cmd == 5 {
				qx, qy, ex, ey = c[0]+ox, c[1]+oy, c[2]+ox, c[3]+oy
			} else {
				qx, qy, ex, ey = 2*px-cx, 2*py-cy, c[0]+ox, c[1]+oy
			}
			x0, y0 := px, py
			const k = 12
			for i := 1; i <= k; i++ {
				t := float32(i) / k
				u := 1 - t
				line(u*u*x0+2*u*t*qx+t*t*ex, u*u*y0+2*u*t*qy+t*t*ey)
			}
			cx, cy = qx, qy
		case 6, 8: // cubic (8: smooth)
			var ax, ay, bx, by, ex, ey float32
			if cmd == 6 {
				ax, ay, bx, by, ex, ey = c[0]+ox, c[1]+oy, c[2]+ox, c[3]+oy, c[4]+ox, c[5]+oy
			} else {
				ax, ay, bx, by, ex, ey = 2*px-cx, 2*py-cy, c[0]+ox, c[1]+oy, c[2]+ox, c[3]+oy
			}
			x0, y0 := px, py
			const k = 16
			for i := 1; i <= k; i++ {
				t := float32(i) / k
				u := 1 - t
				line(u*u*u*x0+3*u*u*t*ax+3*u*t*t*bx+t*t*t*ex, u*u*u*y0+3*u*u*t*ay+3*u*t*t*by+t*t*t*ey)
			}
			cx, cy = bx, by
		default: // arcs: rx ry rotation x y
			ex, ey := c[3]+ox, c[4]+oy
			for _, p := range ovgArc(px, py, c[0], c[1], c[2], ex, ey, cmd == 9 || cmd == 11, cmd >= 11) {
				line(p.x, p.y)
			}
			cx, cy = px, py
		}
	}
	finish()
	return polys
}

// ovgArc flattens an elliptical arc (OpenVG's endpoint form) from (x0,y0)
// to (x1,y1); ccw picks the direction, large the larger arc.
func ovgArc(x0, y0, rx, ry, rotDeg, x1, y1 float32, ccw, large bool) []ovgPt {
	if rx == 0 || ry == 0 {
		return []ovgPt{{x1, y1}}
	}
	rx, ry = float32(math.Abs(float64(rx))), float32(math.Abs(float64(ry)))
	phi := float64(rotDeg) * math.Pi / 180
	cs, sn := math.Cos(phi), math.Sin(phi)
	// into the unit-circle frame
	dx, dy := float64(x0-x1)/2, float64(y0-y1)/2
	xp := (cs*dx + sn*dy) / float64(rx)
	yp := (-sn*dx + cs*dy) / float64(ry)
	d := xp*xp + yp*yp
	if d > 1 { // too small: grow the radii
		s := math.Sqrt(d)
		rx, ry = rx*float32(s), ry*float32(s)
		xp, yp = xp/s, yp/s
		d = 1
	}
	f := math.Sqrt(math.Max(0, (1-d)/d))
	if large == ccw {
		f = -f
	}
	ccx, ccy := f*yp, -f*xp // centre, unit frame (relative to the chord's middle)
	a0 := math.Atan2(yp-ccy, xp-ccx)
	a1 := math.Atan2(-yp-ccy, -xp-ccx)
	da := a1 - a0
	if ccw && da < 0 {
		da += 2 * math.Pi
	} else if !ccw && da > 0 {
		da -= 2 * math.Pi
	}
	mx, my := float64(x0+x1)/2, float64(y0+y1)/2
	n := int(math.Abs(da)/(math.Pi/16)) + 1
	out := make([]ovgPt, 0, n)
	for i := 1; i <= n; i++ {
		a := a0 + da*float64(i)/float64(n)
		ux, uy := (math.Cos(a)+ccx)*float64(rx), (math.Sin(a)+ccy)*float64(ry)
		out = append(out, ovgPt{float32(mx + cs*ux - sn*uy), float32(my + sn*ux + cs*uy)})
	}
	out[len(out)-1] = ovgPt{x1, y1}
	return out
}

func ovgApply(t *[9]float32, p ovgPt) ovgPt {
	w := t[6]*p.x + t[7]*p.y + t[8]
	if w == 0 {
		w = 1
	}
	return ovgPt{(t[0]*p.x + t[1]*p.y + t[2]) / w, (t[3]*p.x + t[4]*p.y + t[5]) / w}
}

func ovgMul(a, b [9]float32) (c [9]float32) {
	for r := 0; r < 3; r++ {
		for col := 0; col < 3; col++ {
			c[r*3+col] = a[r*3]*b[col] + a[r*3+1]*b[3+col] + a[r*3+2]*b[6+col]
		}
	}
	return
}

func ovgInvert(a [9]float32) ([9]float32, bool) {
	det := a[0]*(a[4]*a[8]-a[5]*a[7]) - a[1]*(a[3]*a[8]-a[5]*a[6]) + a[2]*(a[3]*a[7]-a[4]*a[6])
	if det == 0 {
		return a, false
	}
	inv := 1 / det
	return [9]float32{
		(a[4]*a[8] - a[5]*a[7]) * inv, (a[2]*a[7] - a[1]*a[8]) * inv, (a[1]*a[5] - a[2]*a[4]) * inv,
		(a[5]*a[6] - a[3]*a[8]) * inv, (a[0]*a[8] - a[2]*a[6]) * inv, (a[2]*a[3] - a[0]*a[5]) * inv,
		(a[3]*a[7] - a[4]*a[6]) * inv, (a[1]*a[6] - a[0]*a[7]) * inv, (a[0]*a[4] - a[1]*a[3]) * inv,
	}, true
}

// ovgSurface is where the engine draws: RGB565 pixels.
type ovgSurface struct {
	addr, pitch uint32
	w, h        int
}

func (m *Machine) ovgTarget() ovgSurface {
	r := &m.ovg.r
	s := ovgSurface{addr: r[ovgDestPtr/4], w: int(r[ovgXMax/4]), h: int(r[ovgYMax/4])}
	if s.addr == 0 {
		s.addr = r[ovgSurfacePtr/4]
	}
	if s.w <= 0 || s.w > 2048 {
		s.w = 480
	}
	if s.h <= 0 || s.h > 2048 {
		s.h = 272
	}
	s.pitch = uint32(s.w) * 2
	return s
}

// ovgDraw runs a drawing command: a path fill (strokes, gradients and
// images to come).
func (m *Machine) ovgDraw() {
	r := &m.ovg.r
	n := int(r[ovgPathCount/4])
	if n <= 0 || n > 1<<16 {
		return
	}
	segs := m.dmaSpan(r[ovgPathSegs/4], uint32(n))
	cbase := r[ovgPathCoords/4]
	coord := func(i int) float32 { return math.Float32frombits(m.ramWord(cbase + uint32(i)*4)) }
	polys := ovgFlatten(segs, coord)
	if len(polys) == 0 {
		return
	}
	mtx := m.ovgMatrix(0)
	for _, p := range polys {
		for i := range p {
			p[i] = ovgApply(&mtx, p[i])
		}
	}
	sf := m.ovgTarget()
	evenOdd := r[ovgFillRule/4]&1 == 0 // bit 0: VG_NON_ZERO
	shade := m.ovgPaint(mtx)
	mode := r[ovgPaintCon/4] >> 24 & 15
	inside := m.ovgScissor()
	if r[ovgDMACmd/4]&0x100 != 0 {
		// rendering into a mask (A8, one byte a pixel): the path's coverage
		// times the paint's opacity
		ovgFill(polys, sf.w, sf.h, evenOdd, func(x, y int, cov float32) {
			if !inside(x, y) {
				return
			}
			a := sf.addr + uint32(y*sf.w+x)
			if a >= uint32(len(m.RAM)) {
				return
			}
			_, al := shade(x, y)
			v := float32(m.RAM[a])/255*(1-cov) + al*cov
			m.RAM[a] = byte(max(0, min(255, v*255+0.5)))
		})
		return
	}
	var mask []byte
	if r[ovgFillRule/4]&0x100 != 0 { // masking: opacity times the mask
		if a, n := r[ovgMaskPtr/4], uint32(sf.w*sf.h); uint64(a)+uint64(n) <= uint64(len(m.RAM)) {
			mask = m.RAM[a : a+n]
		}
	}
	ovgFill(polys, sf.w, sf.h, evenOdd, func(x, y int, cov float32) {
		if !inside(x, y) {
			return
		}
		a := sf.addr + uint32(y)*sf.pitch + uint32(x)*2
		if uint64(a)+2 > uint64(len(m.RAM)) {
			return
		}
		dst := uint32(m.RAM[a]) | uint32(m.RAM[a+1])<<8
		c, al := shade(x, y)
		if mask != nil {
			al *= float32(mask[y*sf.w+x]) / 255
		}
		if cov <= 0 {
			return
		}
		out := ovgBlend565(mode, dst, c, al, cov)
		m.RAM[a], m.RAM[a+1] = byte(out), byte(out>>8)
	})
}

// ovgPaint gives the colour (0xRRGGBB) and opacity of the paint at a
// surface pixel, after the colour transform.
func (m *Machine) ovgPaint(pathMtx [9]float32) func(x, y int) (uint32, float32) {
	r := &m.ovg.r
	con := r[ovgPaintCon/4]
	ct := m.ovgColorTransform()
	switch con & 7 {
	case 2: // pattern
		pm := m.ovgMatrix(2)
		inv, ok := ovgInvert(ovgMul(pathMtx, pm))
		pw, ph := int(r[0x158/4]), int(r[0x15c/4])
		base := r[ovgPatternAdr/4]
		if !ok || pw <= 0 || ph <= 0 {
			return func(int, int) (uint32, float32) { return 0, 0 }
		}
		read := m.ovgTexel(con)
		tile := con >> 8 & 3
		return func(x, y int) (uint32, float32) {
			p := ovgApply(&inv, ovgPt{float32(x) + 0.5, float32(y) + 0.5})
			ix, iy := int(math.Floor(float64(p.x))), int(math.Floor(float64(p.y)))
			var in bool
			if ix, iy, in = ovgTile(ix, iy, pw, ph, tile); !in {
				return 0, 0 // VG_TILE_FILL: the fill colour, taken as clear
			}
			c, al := read(base, uint32(iy*pw+ix))
			return ct(c, al)
		}
	case 0: // linear gradient
		pm := m.ovgMatrix(2)
		inv, ok := ovgInvert(ovgMul(pathMtx, pm))
		x0, y0 := float32(int32(r[0x1dc/4])), float32(int32(r[0x1e0/4]))
		dx, dy := float32(int32(r[0x1e4/4])), float32(int32(r[0x1e8/4]))
		l2 := dx*dx + dy*dy
		ramp := r[0x1c0/4]
		if !ok || l2 == 0 {
			return func(int, int) (uint32, float32) { return 0, 0 }
		}
		return func(x, y int) (uint32, float32) {
			p := ovgApply(&inv, ovgPt{float32(x) + 0.5, float32(y) + 0.5})
			t := ((p.x-x0)*dx + (p.y-y0)*dy) / l2
			i := uint32(max(0, min(255, int(t*255+0.5)))) // padded at the ends
			c := m.ramWord(ramp + i*4)
			return ct(c>>8, float32(c&0xff)/255)
		}
	default: // flat colour (0xRRGGBBAA)
		c := r[ovgPaintColor/4]
		cc, al := ct(c>>8, float32(c&0xff)/255)
		return func(int, int) (uint32, float32) { return cc, al }
	}
}

// ovgColorTransform is the colour transform (scales 0x2E0-0x2EC in 8.8,
// biases 0x2F0-0x2FC), when the paint control asks for it (bit 24).
func (m *Machine) ovgColorTransform() func(c uint32, a float32) (uint32, float32) {
	r := &m.ovg.r
	if r[ovgFillRule/4]&(1<<16) == 0 { // VG_COLOR_TRANSFORM off
		return func(c uint32, a float32) (uint32, float32) { return c, a }
	}
	var sc, bi [4]float32
	for i := 0; i < 4; i++ {
		sc[i] = float32(int32(r[0x2e0/4+uint32(i)]<<16>>16)) / 256
		bi[i] = float32(int32(r[0x2f0/4+uint32(i)]<<16>>16)) / 256
	}
	return func(c uint32, a float32) (uint32, float32) {
		var out uint32
		for i, sh := range [3]uint{16, 8, 0} {
			v := float32(c>>sh&0xff)/255*sc[i] + bi[i]
			out |= uint32(math.Max(0, math.Min(255, float64(v*255+0.5)))) << sh
		}
		a = a*sc[3] + bi[3]
		return out, float32(math.Max(0, math.Min(1, float64(a))))
	}
}

// ovgBlend565 blends a paint colour (0xRRGGBB) of opacity a into an RGB565
// pixel (which is opaque) by blend mode mode (paint control bits 24-27:
// VG_BLEND_SRC + mode), then weighs the result by the coverage.
func ovgBlend565(mode, dst, src uint32, a, cov float32) uint32 {
	if mode == 1 && a >= 1 && cov >= 1 {
		return to565(src)
	}
	d := rgb565(dst)
	var out uint32
	for _, sh := range [3]uint{16, 8, 0} {
		cd := float32(d>>sh&0xff) / 255
		cs := float32(src>>sh&0xff) / 255 * a // premultiplied
		over := cs + cd*(1-a)
		var v float32
		switch mode {
		case 0, 3: // SRC, SRC_IN (the target being opaque)
			v = cs
		case 2: // DST_OVER
			v = cd
		case 4: // DST_IN
			v = cd * a
		case 5: // MULTIPLY
			v = cd*(1-a) + cs*cd
		case 6: // SCREEN
			v = cs + cd - cs*cd
		case 7: // DARKEN
			v = min(over, cd)
		case 8: // LIGHTEN
			v = max(over, cd)
		case 9: // ADDITIVE
			v = min(1, cs+cd)
		default: // SRC_OVER
			v = over
		}
		v = v*cov + cd*(1-cov)
		out |= uint32(max(0, min(255, v*255+0.5))) << sh
	}
	return to565(out)
}

// ovgFill fills polygons (surface coordinates) on a w×h surface, calling
// put with each touched pixel's coverage (0-1].
func ovgFill(polys [][]ovgPt, w, h int, evenOdd bool, put func(x, y int, cov float32)) {
	type edge struct {
		x0, y0, x1, y1 float32
		dir            int
	}
	var edges []edge
	minY, maxY := float32(h), float32(0)
	for _, p := range polys {
		for i := 0; i < len(p); i++ {
			a, b := p[i], p[(i+1)%len(p)]
			if a.y == b.y {
				continue
			}
			e := edge{a.x, a.y, b.x, b.y, 1}
			if a.y > b.y {
				e = edge{b.x, b.y, a.x, a.y, -1}
			}
			edges = append(edges, e)
			minY = min(minY, e.y0)
			maxY = max(maxY, e.y1)
		}
	}
	if len(edges) == 0 {
		return
	}
	y0, y1 := max(0, int(minY)), min(h-1, int(maxY))
	cov := make([]float32, w+2)
	type cross struct {
		x   float32
		dir int
	}
	var xs []cross
	const sub = 4
	for y := y0; y <= y1; y++ {
		lo, hi := w, -1
		for s := 0; s < sub; s++ {
			sy := float32(y) + (float32(s)+0.5)/sub
			xs = xs[:0]
			for _, e := range edges {
				if sy >= e.y0 && sy < e.y1 {
					xs = append(xs, cross{e.x0 + (sy-e.y0)*(e.x1-e.x0)/(e.y1-e.y0), e.dir})
				}
			}
			if len(xs) < 2 {
				continue
			}
			sort.Slice(xs, func(i, j int) bool { return xs[i].x < xs[j].x })
			wind := 0
			for i := 0; i+1 < len(xs); i++ {
				wind += xs[i].dir
				in := wind != 0
				if evenOdd {
					in = wind&1 != 0
				}
				if !in {
					continue
				}
				a, b := max(0, xs[i].x), min(float32(w), xs[i+1].x)
				if a >= b {
					continue
				}
				ia, ib := int(a), int(b)
				if ia == ib {
					cov[ia] += (b - a) / sub
				} else {
					cov[ia] += (float32(ia+1) - a) / sub
					for x := ia + 1; x < ib; x++ {
						cov[x] += 1.0 / sub
					}
					if ib < w {
						cov[ib] += (b - float32(ib)) / sub
					}
				}
				lo, hi = min(lo, ia), max(hi, min(ib, w-1))
			}
		}
		for x := lo; x <= hi; x++ {
			if c := cov[x]; c > 0 {
				put(x, y, min(c, 1))
				cov[x] = 0
			}
		}
	}
}

// ovgTile maps a pattern coordinate into the pattern by the tiling mode
// (paint control bits 8-9: 0 pad, 1 repeat, 2 reflect, 3 fill), saying
// false for a point outside it under fill.
func ovgTile(x, y, w, h int, mode uint32) (int, int, bool) {
	t := func(v, n int) (int, bool) {
		switch mode {
		case 0:
			return max(0, min(n-1, v)), true
		case 1:
			v %= n
			if v < 0 {
				v += n
			}
			return v, true
		case 2:
			v %= 2 * n
			if v < 0 {
				v += 2 * n
			}
			if v >= n {
				v = 2*n - 1 - v
			}
			return v, true
		}
		return v, v >= 0 && v < n
	}
	x, okx := t(x, w)
	y, oky := t(y, h)
	return x, y, okx && oky
}

// ovgTexel reads pattern pixel i in the format the paint control names
// (bits 18, 22, 28 and 29, as libOpenVG's gpOvgSetPatternPaint sets
// them), giving colour 0xRRGGBB, not premultiplied, and opacity.
func (m *Machine) ovgTexel(con uint32) func(base, i uint32) (uint32, float32) {
	w32 := func(a uint32) uint32 {
		return uint32(m.RAM[a]) | uint32(m.RAM[a+1])<<8 | uint32(m.RAM[a+2])<<16 | uint32(m.RAM[a+3])<<24
	}
	unpre := func(c, a uint32) (uint32, float32) {
		if a == 0 {
			return 0, 0
		}
		if a < 255 {
			var o uint32
			for _, sh := range [3]uint{16, 8, 0} {
				o |= min(255, (c>>sh&0xff)*255/a) << sh
			}
			c = o
		}
		return c, float32(a) / 255
	}
	switch con & 0x30440000 {
	case 0x40000: // RGB565
		return func(b, i uint32) (uint32, float32) {
			a := b + i*2
			return rgb565(uint32(m.RAM[a]) | uint32(m.RAM[a+1])<<8), 1
		}
	case 0x400000: // A8
		return func(b, i uint32) (uint32, float32) { return 0, float32(m.RAM[b+i]) / 255 }
	case 0x10000000: // RGBA8888 (0xRRGGBBAA)
		return func(b, i uint32) (uint32, float32) {
			v := w32(b + i*4)
			return v >> 8, float32(v&0xff) / 255
		}
	case 0: // RGBA8888, premultiplied
		return func(b, i uint32) (uint32, float32) {
			v := w32(b + i*4)
			return unpre(v>>8, v&0xff)
		}
	case 0x30000000: // ARGB8888
		return func(b, i uint32) (uint32, float32) {
			v := w32(b + i*4)
			return v & 0xffffff, float32(v>>24) / 255
		}
	default: // 0x20000000: ARGB8888, premultiplied
		return func(b, i uint32) (uint32, float32) {
			v := w32(b + i*4)
			return unpre(v&0xffffff, v>>24)
		}
	}
}

// ovgScissor reports whether a surface pixel may be drawn: with scissoring
// on (0x028), only inside the rectangles its edge list (0x030, 0x02C
// edges) makes. An edge is two words: x << 16 | top, then bottom << 16 |
// 1 for a left edge (0 for a right one), sorted by x. A pixel is inside
// when, of the edges at or left of it that span its line, more are left
// edges than right ones (the rectangles may overlap).
func (m *Machine) ovgScissor() func(x, y int) bool {
	r := &m.ovg.r
	if r[0x028/4]&1 == 0 {
		return func(int, int) bool { return true }
	}
	type edge struct{ x, y0, y1, d int }
	var es []edge
	n := int(min(r[0x02c/4], 256))
	base := r[0x030/4]
	for i := 0; i < n; i++ {
		w0, w1 := m.ramWord(base+uint32(i)*8), m.ramWord(base+uint32(i)*8+4)
		d := -1
		if w1&1 != 0 {
			d = 1
		}
		es = append(es, edge{int(w0 >> 16), int(w0 & 0xffff), int(w1 >> 16), d})
	}
	return func(x, y int) bool {
		w := 0
		for _, e := range es {
			if e.x <= x && y >= e.y0 && y < e.y1 {
				w += e.d
			}
		}
		return w > 0
	}
}
