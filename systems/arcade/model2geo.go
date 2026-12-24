package arcade

import (
	"encoding/binary"
	"math"
	"math/bits"
	"sort"
	"sync"
)

// Model 2's 3D: the geometrizer reads a display list from the geometry
// buffer at each vertical blank (objects from polygon ROM or its own
// RAM, transformed, lit and handed on), and the rasterizer clips,
// z-sorts and draws the polygons front to back with textures, the luma
// tables and the colour tables. Behaviour as MAME documents it (facts),
// our own code.

type m2Vert struct{ x, y, z, u, v float32 }

type m2Plane struct{ nx, ny, nz, dist float32 }

type m2Poly struct {
	v      [8]m2Vert
	n      int
	z      uint16
	th     [4]uint16 // the texture header
	luma   uint32
	texlod int32
	vp     [4]int32
	center [2]int32
	window int
	seq    int
}

// m2Obj is an object the display list drew: its model's address, where its
// origin lies in view, and its polygons.
type m2Obj struct {
	model    uint32
	pos      [3]float32
	rot      [9]float32
	from, to int // in polys
}

type m2TexParam struct {
	diffuse, ambient, specScale float32
	specCtl                     uint32
}

type m2Geo struct {
	mode     uint32
	matrix   [12]float32
	focusX   float32
	focusY   float32
	light    [3]float32
	lod      float32
	coef     [32]float32
	texParam [32]m2TexParam
	polyRAM0 [0x8000]uint32
	polyRAM1 [0x8000]uint32

	// the rasterizer
	cmd       uint32
	cbuf      [32]uint32
	ci        int
	centerSel uint32
	viewport  [4]int32
	center    [4][2]int32
	clip      [4][4]m2Plane
	texRAM    [0x10000]uint16
	logRAM    [0x8000]uint8
	zAdjust   uint32
	polyZ     float32
	window    int
	zClip     uint32
	polys     []m2Poly
	owner     *model2

	watch bool    // keep objs (the AI player looks at them)
	objs  []m2Obj // the objects of the frame's display list
}

func m2f(u uint32) float32 { return math.Float32frombits(u) }
func m2u(f float32) uint32 { return math.Float32bits(f) }

// --- the geometrizer ---

// geoParse runs the display list at the buffer's read address.
func (g *model2) geoParse() {
	ge := g.geo
	ge.polys, ge.objs = ge.polys[:0], ge.objs[:0]
	ge.polyZ = 1e10
	ge.window = 0
	words := len(g.buf) / 4
	rd := func(i int) uint32 { return binary.LittleEndian.Uint32(g.buf[(i%words)*4:]) }
	p := int(g.geoRead&0x1FFFF) / 4
	for n := 0; n < 0x8000 && p < words; n++ {
		op := rd(p)
		p++
		if op&0x80000000 != 0 { // a jump
			p = int(op&0x1FFFF) / 4
			continue
		}
		end := false
		p, end = g.geoCommand(op, p, rd)
		if end {
			break
		}
	}
}

func (g *model2) geoCommand(op uint32, p int, rd func(int) uint32) (int, bool) {
	ge := g.geo
	next := func() uint32 { v := rd(p); p++; return v }
	push := ge.push
	switch op >> 23 & 0x1F {
	case 0x00:
		push(op >> 23)
	case 0x01, 0x11: // object data
		tpa, tha, oba, obc := next(), next(), next(), next()
		push(op >> 23)
		push(tpa)
		push(tha)
		if obc == 0 {
			obc = 0xFFFFF
		}
		from := len(ge.polys)
		g.geoObject(oba, obc, op>>27&1 != 0)
		if ge.watch && len(ge.polys) > from {
			ge.objs = append(ge.objs, m2Obj{model: oba, pos: [3]float32(ge.matrix[9:12]), rot: [9]float32(ge.matrix[:9]), from: from, to: len(ge.polys)})
		}
	case 0x02, 0x12: // direct data
		push(op>>23 - 1)
		push(next())
		push(next())
		for i := 0; i < 6; i++ {
			push(next() >> 8)
		}
		for {
			attr := next()
			if attr&3 == 0 {
				break
			}
			push(attr & 0xFFFFFF)
			push(next() >> 8)
			push(next() >> 8)
			for i := 0; i < 3; i++ {
				push(next() >> 8)
			}
			if attr&1 != 0 {
				for i := 0; i < 3; i++ {
					push(next() >> 8)
				}
			}
		}
		push(0)
	case 0x03, 0x13: // window data
		push(op >> 23)
		ge.window++
		for i := 0; i < 6; i++ {
			y := next()
			push((y&0x0FFF0000)>>4 | y&0xFFF)
		}
	case 0x04: // texture data write
		push(op >> 23)
		push(next())
		n := next()
		push(n)
		for i := uint32(0); i < n; i++ {
			push(next())
		}
	case 0x05, 0x15: // polygon data into the geometrizer's RAM
		a := next()
		n := next()
		ram := &ge.polyRAM0
		if a&0x01000000 != 0 {
			ram = &ge.polyRAM1
		}
		for i := uint32(0); i < n; i++ {
			ram[(a+i)&0x7FFF] = next()
		}
	case 0x06: // texture parameters
		idx := next() >> 2
		n := next()
		for i := uint32(0); i < n; i++ {
			v := next()
			ge.texParam[idx&0x1F] = m2TexParam{diffuse: float32(v & 0xFF), ambient: float32(v >> 8 & 0xFF),
				specCtl: v >> 24 & 0xFF, specScale: float32(v >> 16 & 0xFF)}
			ge.coef[idx&0x1F] = m2f(next())
			idx = (idx + 1) & 0x1F
		}
	case 0x07, 0x17:
		ge.mode = next()
	case 0x08, 0x18:
		push(op >> 23)
		push(next() >> 8)
	case 0x09, 0x19:
		ge.focusX = m2f(next())
		ge.focusY = m2f(next())
	case 0x0A, 0x1A:
		ge.light = [3]float32{m2f(next()), m2f(next()), m2f(next())}
	case 0x0B, 0x1B:
		for i := 0; i < 12; i++ {
			ge.matrix[i] = m2f(next())
		}
	case 0x0C, 0x1C:
		for i := 0; i < 3; i++ {
			ge.matrix[9+i] = m2f(next())
		}
	case 0x0D: // data memory push (not used)
		p += 2
	case 0x0E: // the self test: 32 FIFO words, then checksummed blocks
		p += 32
		blocks := next()
		p += int(blocks) * 3
	case 0x0F, 0x1F:
		push(0xFF000000)
		return p, true
	case 0x10: // dummy
		p++
	case 0x14: // log data write
		push(op >> 23)
		push(next())
		n := next()
		push(n << 2)
		for i := uint32(0); i < n; i++ {
			d := next()
			push(d & 0xFF)
			push(d >> 8 & 0xFF)
			push(d >> 16 & 0xFF)
			push(d >> 24 & 0xFF)
		}
	case 0x16:
		ge.lod = m2f(next())
	case 0x1D: // code upload (debugging)
		p++
		n := next()
		p += int(n) * 3
	case 0x1E:
		p++
	}
	return p, false
}

// geoWord reads an object's word: fast or slow polygon RAM, or ROM.
func (g *model2) geoWord(a uint32) uint32 {
	ge := g.geo
	switch {
	case a&0x01000000 != 0:
		return ge.polyRAM1[a&0x7FFF]
	case a&0x00800000 != 0:
		n := uint32(len(g.poly) / 4)
		return binary.LittleEndian.Uint32(g.poly[(a&(n-1))*4:])
	}
	return ge.polyRAM0[a&0x7FFF]
}

func (ge *m2Geo) xformPoint(x, y, z float32) (float32, float32, float32) {
	m := &ge.matrix
	return x*m[0] + y*m[3] + z*m[6] + m[9], x*m[1] + y*m[4] + z*m[7] + m[10], x*m[2] + y*m[5] + z*m[8] + m[11]
}

func (ge *m2Geo) xformVec(x, y, z float32) (float32, float32, float32) {
	m := &ge.matrix
	return x*m[0] + y*m[3] + z*m[6], x*m[1] + y*m[4] + z*m[7], x*m[2] + y*m[5] + z*m[8]
}

// geoObject transforms and lights an object's polygons (count links).
// Bare objects (command 11h, all of Top Skater's) hold no normals.
func (g *model2) geoObject(a, count uint32, bare bool) {
	ge := g.geo
	normals := ge.mode&2 == 0 && !bare
	spec := ge.mode&1 != 0
	rd := func() float32 { v := m2f(g.geoWord(a)); a++; return v }
	type pt struct{ x, y, z float32 }
	pushPt := func(q pt) {
		ge.push(m2u(q.x*ge.focusX) >> 8)
		ge.push(m2u(q.y*ge.focusY) >> 8)
		ge.push(m2u(q.z) >> 8)
	}
	readPt := func() pt {
		x, y, z := rd(), rd(), rd()
		x, y, z = ge.xformPoint(x, y, z)
		return pt{x, y, z}
	}
	p0 := readPt()
	pushPt(p0)
	p1 := readPt()
	pushPt(p1)
	for i := uint32(0); i < count; i++ {
		attr := g.geoWord(a)
		a++
		// How the next polygon links to this one is in bits 23-24. Bits 8-9,
		// where the rasterizer has it, are a copy that some of Dead or
		// Alive's models have wrong.
		attr = attr&^0x300 | attr>>15&0x300
		ge.push(attr & 0x3FFFF)
		var nx, ny, nz float32
		if !bare {
			nx, ny, nz = rd(), rd(), rd()
		}
		if attr&3 == 0 {
			break
		}
		p2 := readPt()
		if normals {
			nx, ny, nz = ge.xformVec(nx, ny, nz)
		} else { // the normal from the points
			ax, ay, az := p1.x-p0.x, p1.y-p0.y, p1.z-p0.z
			bx, by, bz := p2.x-p0.x, p2.y-p0.y, p2.z-p0.z
			nx, ny, nz = ay*bz-az*by, az*bx-ax*bz, ax*by-ay*bx
			if l := float32(math.Sqrt(float64(nx*nx + ny*ny + nz*nz))); l != 0 {
				nx, ny, nz = nx/l, ny/l, nz/l
			}
		}
		dotl := nx*ge.light[0] + ny*ge.light[1] + nz*ge.light[2]
		dotp := nx*p2.x + ny*p2.y + nz*p2.z
		face := uint32(0x100)
		if dotp >= 0 {
			face = 0
		}
		tp := &ge.texParam[attr>>18&0x1F]
		var lum float32
		if dotl*dotp >= 0 {
			lum = float32(math.Abs(float64(dotl)))
		}
		if spec {
			s := 2*dotl*nz - ge.light[2]
			if s < 0 {
				s = 0
			}
			if tp.specCtl == 0 {
				s = 0
			}
			if tp.specCtl>>1 != 0 {
				s *= s
			}
			if tp.specCtl>>2 != 0 {
				s *= s
			}
			if (tp.specCtl+1)>>3 != 0 {
				s *= s
			}
			lum = lum*tp.diffuse + tp.ambient + s*tp.specScale
		} else {
			lum = lum*tp.diffuse + tp.ambient
		}
		lum = min(max(lum, 0), 255)
		luma := uint32(int32(lum)) + face
		dist := ge.coef[attr>>27] * float32(math.Abs(float64(dotp))) * ge.lod
		ge.push(luma << 15)
		ge.push(m2u(dist) >> 8)
		pushPt(p2)
		var p3 pt
		if attr&1 != 0 {
			p3 = readPt()
			pushPt(p3)
		} else {
			if !bare { // a triangle's fourth point is there, unused
				a += 3
			}
			p3 = p2
		}
		if !normals { // the points the next polygon links to
			switch attr >> 8 & 3 {
			case 0, 2:
				p0, p1 = p2, p3
			case 1:
				p1 = p2
			case 3:
				p0 = p3
			}
		}
	}
	ge.push(0)
}

// --- the rasterizer's input ---

func sext12(v uint32) int32 {
	v &= 0xFFF
	if v&0x800 != 0 {
		return int32(v) - 0x1000
	}
	return int32(v)
}

func (ge *m2Geo) push(in uint32) {
	if ge.cmd == 0 {
		ge.cmd = in & 0x0F
		ge.ci = 0
		if ge.cmd == 1 {
			ge.centerSel = in >> 6 & 3
		}
		return
	}
	if ge.ci < len(ge.cbuf) {
		ge.cbuf[ge.ci] = in
		ge.ci++
	}
	cb := &ge.cbuf
	switch ge.cmd {
	case 0x01: // polygons
		if ge.ci < 9 {
			return
		}
		attr := cb[8]
		if attr&3 == 0 {
			ge.cmd = 0
			return
		}
		if attr&1 != 0 {
			if ge.ci < 17 {
				return
			}
			ge.polygon(4, attr)
		} else {
			if ge.ci < 14 {
				return
			}
			ge.polygon(3, attr)
		}
		ge.ci = 8
	case 0x03: // a window: the viewport and four centres
		if ge.ci < 6 {
			return
		}
		ge.viewport = [4]int32{sext12(cb[0] >> 12), sext12(cb[0]), sext12(cb[1] >> 12), sext12(cb[1])}
		for i := 0; i < 4; i++ {
			cx, cy := sext12(cb[2+i]>>12), sext12(cb[2+i])
			ge.center[i] = [2]int32{cx, cy}
			l := float32(cx - ge.viewport[0])
			r := float32(ge.viewport[2] - cx)
			t := float32(ge.viewport[3] - cy)
			b := float32(cy - ge.viewport[1])
			h := func(a, b float32) float32 { return float32(math.Hypot(float64(a), float64(b))) }
			ge.clip[i][0] = m2Plane{1 / h(1, l), 0, l / h(1, l), 0}
			ge.clip[i][1] = m2Plane{-1 / h(-1, r), 0, r / h(-1, r), 0}
			ge.clip[i][2] = m2Plane{0, -1 / h(-1, t), t / h(-1, t), 0}
			ge.clip[i][3] = m2Plane{0, 1 / h(1, b), b / h(1, b), 0}
		}
		ge.cmd = 0
	case 0x04: // texture or log RAM writes
		if ge.ci < 2 {
			return
		}
		if cb[1] > 0 && ge.ci >= 3 {
			a := cb[0]
			if a&0x800000 != 0 {
				ge.texRAM[a&0xFFFF] = uint16(cb[2])
			} else {
				ge.logRAM[a&0x7FFF] = uint8(cb[2])
			}
			cb[0]++
			cb[1]--
			ge.ci--
		}
		if cb[1] == 0 {
			ge.cmd = 0
		}
	case 0x08:
		ge.zAdjust = cb[0] << 8
		ge.cmd = 0
	default:
		ge.cmd = 0
	}
}

func (ge *m2Geo) texWord(g *model2, a uint32) uint16 {
	if a&0x800000 != 0 {
		return ge.texRAM[a&0xFFFF]
	}
	n := uint32(len(g.tex) / 2)
	return binary.LittleEndian.Uint16(g.tex[(a&(n-1))*2:])
}

// zval converts a float to the 4.12 sort key.
func zval(f float32, adjust uint32) uint16 {
	fp := int32(m2u(f))
	e := (fp>>23)&0xFF - int32(adjust>>23&0xFF)
	m := uint32(fp) & 0x7FFFFF
	m += 0x400
	if m > 0x7FFFFF {
		e++
		m = (m & 0x7FFFFF) >> 1
	}
	m >>= 11
	switch {
	case fp < 0, e < -12:
		return 0
	case e < 0:
		return uint16((m | 0x1000) >> -e)
	case e < 15:
		return uint16((e+1)<<12 | int32(m))
	}
	return 0xFFFF
}

func (ge *m2Geo) polygon(n int, attr uint32) {
	g := ge.owner
	cb := &ge.cbuf
	var v [4]m2Vert
	v[1] = m2Vert{x: m2f(cb[2] << 8), y: m2f(cb[3] << 8), z: m2f(cb[4] << 8)}
	v[0] = m2Vert{x: m2f(cb[5] << 8), y: m2f(cb[6] << 8), z: m2f(cb[7] << 8)}
	v[2] = m2Vert{x: m2f(cb[11] << 8), y: m2f(cb[12] << 8), z: m2f(cb[13] << 8)}
	if n == 4 {
		v[3] = m2Vert{x: m2f(cb[14] << 8), y: m2f(cb[15] << 8), z: m2f(cb[16] << 8)}
	} else {
		cb[14], cb[15], cb[16] = cb[11], cb[12], cb[13]
	}
	minZ, maxZ := v[0].z, v[0].z
	for i := 1; i < n; i++ {
		minZ = min(minZ, v[i].z)
		maxZ = max(maxZ, v[i].z)
	}
	tp := cb[0]
	for i := 0; i < n; i++ {
		v[i].v = float32(ge.texWord(g, tp+uint32(2*i)))
		v[i].u = float32(ge.texWord(g, tp+uint32(2*i+1)))
	}
	cb[0] += uint32(n * 2)
	var th [4]uint16
	for i := range th {
		th[i] = ge.texWord(g, cb[1]+uint32(i))
	}
	tho := int32(attr>>12&0x1F) << 27 >> 27
	cb[1] += uint32(tho * 4)
	luma := cb[9] >> 15 & 0xFF
	texlod := int32(cb[10]>>8&0x7F80) - 0x3F80 + int32(ge.logRAM[cb[10]&0x7FFF])

	cull := false
	if attr>>17&1 == 0 && cb[9]&0x00800000 != 0 { // a back face, not double-sided
		cull = true
	}
	if attr>>8&3 == 0 {
		cull = true
	}
	if ge.zClip != 0xFF && ge.zClip != 0 && int32(1/minZ) > int32(ge.zClip) {
		cull = true
	}
	if maxZ < 0 {
		cull = true
	}
	var z float32
	switch attr >> 10 & 3 {
	case 0:
		z = ge.polyZ
	case 1:
		z = minZ
	case 2:
		z = maxZ
	default:
		z = 1e10
	}
	ge.polyZ = z
	if !cull {
		in := make([]m2Vert, n, 8)
		copy(in, v[:n])
		for i := 0; i < 4 && len(in) > 0; i++ {
			in = clipPoly(in, ge.clip[ge.centerSel][i])
		}
		if len(in) > 2 && len(ge.polys) < 32768 {
			p := m2Poly{n: len(in), z: zval(z, ge.zAdjust), th: th, luma: luma, texlod: texlod,
				vp: ge.viewport, center: ge.center[ge.centerSel], window: ge.window, seq: len(ge.polys)}
			copy(p.v[:], in)
			ge.polys = append(ge.polys, p)
		}
	}
	switch attr >> 8 & 3 { // the points the next polygon links to
	case 0, 2:
		copy(cb[2:8], cb[11:17])
	case 1:
		copy(cb[5:8], cb[11:14])
	case 3:
		copy(cb[2:5], cb[14:17])
	}
}

func clipPoly(v []m2Vert, pl m2Plane) []m2Vert {
	out := make([]m2Vert, 0, 8)
	dot := func(q m2Vert) float32 { return q.x*pl.nx + q.y*pl.ny + q.z*pl.nz }
	cur := v[0]
	cd := dot(cur)
	cin := cd >= pl.dist
	for i := range v {
		nx := v[(i+1)%len(v)]
		nd := dot(nx)
		nin := nd >= pl.dist
		if cin && len(out) < 8 {
			out = append(out, cur)
		}
		if cin != nin && cd == cd && nd == nd && len(out) < 8 {
			s := (pl.dist - cd) / (nd - cd)
			out = append(out, m2Vert{
				x: cur.x + (nx.x-cur.x)*s, y: cur.y + (nx.y-cur.y)*s, z: cur.z + (nx.z-cur.z)*s,
				u: cur.u + (nx.u-cur.u)*s, v: cur.v + (nx.v-cur.v)*s})
		}
		cur, cd, cin = nx, nd, nin
	}
	return out
}

// --- drawing ---

// render3D draws the frame's polygons into rgb (with fill marking the
// pixels drawn): windows from the last, each nearest first.
func (g *model2) render3D(rgb []uint32, fill []bool) {
	ge := g.geo
	order := make([]int, len(ge.polys))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		pa, pb := &ge.polys[order[a]], &ge.polys[order[b]]
		if pa.window != pb.window {
			return pa.window > pb.window
		}
		if pa.z != pb.z {
			return pa.z < pb.z
		}
		return pa.seq > pb.seq
	})
	// prepare each polygon once (projected, its shading worked out), then
	// fill in horizontal bands, one per processor, each in the same order
	type job struct {
		p                      m2Poly
		sh                     *m2Shade
		minX, minY, maxX, maxY int
	}
	jobs := make([]job, 0, len(order))
	for _, i := range order {
		j := job{p: ge.polys[i]}
		if sh, x0, y0, x1, y1, ok := g.preparePoly(&j.p); ok {
			j.sh, j.minX, j.minY, j.maxX, j.maxY = sh, x0, y0, x1, y1
			jobs = append(jobs, j)
		}
	}
	bands := m2Bands()
	var wg sync.WaitGroup
	for k := 0; k < bands; k++ {
		b0, b1 := m2H*k/bands, m2H*(k+1)/bands-1
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				j := &jobs[i]
				y0, y1 := max(j.minY, b0), min(j.maxY, b1)
				if y0 > y1 {
					continue
				}
				for t := 1; t+1 < j.p.n; t++ {
					g.fillTri(&j.p.v[0], &j.p.v[t], &j.p.v[t+1], j.minX, y0, j.maxX, y1, j.sh, rgb, fill)
				}
			}
		}()
	}
	wg.Wait()
}

func (g *model2) palWord(i int) uint16 { return binary.LittleEndian.Uint16(g.pal[(i&0x1FFF)*2:]) }
func (g *model2) xlatByte(i int) uint8 {
	return g.xlat[(i*2)%len(g.xlat)]
}

// preparePoly projects a polygon and works out its shading and its
// window's rectangle on screen; ok is false when nothing is drawn.
func (g *model2) preparePoly(p *m2Poly) (sh *m2Shade, minX, minY, maxX, maxY int, ok bool) {
	xo, yo := float32(g.crtcX), float32(g.crtcY)
	for i := 0; i < p.n; i++ {
		v := &p.v[i]
		w := v.z + 1.17549435e-38
		v.x = xo + float32(p.center[0]) + v.x/w
		v.y = float32(384-p.center[1]) + yo - v.y/w
	}
	kind := p.th[0] >> 13 & 3
	textured := kind&2 != 0
	if textured {
		for i := 0; i < p.n; i++ {
			v := &p.v[i]
			v.z = 1 / (v.z + 1.17549435e-38)
			v.u = v.u * v.z / 8
			v.v = v.v * v.z / 8
		}
	}
	if kind == 1 { // solid and see-through: nothing drawn
		return
	}
	minX = max(int(p.vp[0])+g.crtcX, 0)
	maxX = min(int(p.vp[2])+g.crtcX, m2W-1)
	minY = max(384-int(p.vp[3])+g.crtcY, 0)
	maxY = min(384-int(p.vp[1])+g.crtcY, m2H-1)
	if minX > maxX || minY > maxY {
		return
	}
	return g.newShade(p, textured, kind&1 != 0), minX, minY, maxX, maxY, true
}

type m2Shade struct {
	solid                      uint32 // the colour of an untextured polygon
	textured                   bool
	translucent                bool
	checker                    bool
	lumaBase                   int
	luma                       uint32
	texlod                     int32
	cr, cg, cb                 int // the colour tables' offsets for the base colour
	mirrX, mirrY, wrapX, wrapY bool
	sheet0, sheet1             []byte
	tw, th, tx, ty             int
	utex                       bool
	utexMin                    uint32
	utx, uty                   int
	maxLevel                   int32
}

func (g *model2) newShade(p *m2Poly, textured, transl bool) *m2Shade {
	s := &m2Shade{textured: textured, translucent: transl, checker: p.th[0]>>15&1 != 0,
		lumaBase: int(p.th[1]&0xFF) << 7, luma: p.luma, texlod: p.texlod}
	cbase := int(p.th[3] >> 6 & 0x3FF)
	col := g.palWord(cbase + 0x1000)
	s.cr = int(col&0x1F) << 8
	s.cg = 0x4000/2 + int(col>>5&0x1F)<<8
	s.cb = 0x8000/2 + int(col>>10&0x1F)<<8
	if !textured {
		l := int(p.luma >> 2)
		r := m2Gamma[g.xlatByte(s.cr+l)]
		gg := m2Gamma[g.xlatByte(s.cg+l)]
		b := m2Gamma[g.xlatByte(s.cb+l)]
		s.solid = uint32(r) | uint32(gg)<<8 | uint32(b)<<16
		return s
	}
	t0 := p.th[0]
	s.mirrX, s.mirrY = t0>>8&1 != 0, t0>>9&1 != 0
	s.wrapX = t0>>6&1 != 0 && !s.mirrX
	s.wrapY = t0>>7&1 != 0 && !s.mirrY
	r0, r1 := g.texR[:0x200000], g.texR[0x200000:]
	if p.th[2]&0x1000 != 0 {
		r0, r1 = r1, r0
	}
	s.sheet0, s.sheet1 = r0, r1
	s.tw = 32 << (t0 & 7)
	s.th = 32 << (t0 >> 3 & 7)
	s.tx = 32 * int(p.th[2]&0x3F)
	s.ty = 32 * int(p.th[2]>>6&0x1F)
	s.utex = t0>>12&1 != 0
	s.utexMin = uint32(t0 >> 10 & 3)
	s.utx = int(p.th[2]>>13&1) * 128
	s.uty = int(p.th[2]>>14&3) * 128
	s.maxLevel = int32(30 - bits.LeadingZeros32(uint32(min(s.tw, s.th))))
	return s
}

// texel4 is a 4-bit texel of a sheet (2048x1024, stored 1024x2048).
func texel4(sheet []byte, bx, by, x, y int) uint32 {
	x2, y2 := bx+x, by+y
	if x2 >= 1024 {
		x2 -= 1024
		y2 ^= 1024
	}
	off := (y2/2)*512 + x2/2
	w := binary.LittleEndian.Uint32(sheet[((off>>1)*4)%len(sheet):])
	if off&1 != 0 {
		w >>= 16
	}
	if y&1 == 0 {
		w >>= 8
	}
	if x&1 == 0 {
		w >>= 4
	}
	return w & 0xF
}

func lerp8(x, y uint32, a uint32) uint32 { return (x + ((y-x)*a)>>8) & 0x00FF00FF }

func (s *m2Shade) bilinear(level int32, u, v int32) uint32 {
	var tw, th, tx, ty int
	var sheet []byte
	if level == -1 { // the microtexture
		tw, th, tx, ty = 128, 128, s.utx, s.uty
		sheet = s.sheet1
		u <<= 1 << s.utexMin
		v <<= 1 << s.utexMin
	} else {
		tw, th = s.tw>>level, s.th>>level
		tx = ((s.tx - 2048) >> level) & 2047
		ty = ((s.ty - 1024) >> level) & 1023
		if level&1 != 0 {
			sheet = s.sheet1
		} else {
			sheet = s.sheet0
		}
		u >>= level
		v >>= level
	}
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	if s.mirrX && u&int32(tw<<8) != 0 {
		u = ^u
	}
	if s.mirrY && v&int32(th<<8) != 0 {
		v = ^v
	}
	u -= 0x80
	v -= 0x80
	uf, vf := uint32(u&0xFF), uint32(v&0xFF)
	u0 := uint32(u>>8) & uint32(tw-1)
	u1 := (u0 + 1) & uint32(tw-1)
	v0 := uint32(v>>8) & uint32(th-1)
	v1 := (v0 + 1) & uint32(th-1)
	if !s.wrapX && u1 == 0 {
		if uf >= 0x80 {
			u0, u1, uf = u1, u1+1, 0
		} else {
			u1, u0, uf = u0, u0-1, 0x100
		}
	}
	if !s.wrapY && v1 == 0 {
		if vf >= 0x80 {
			v0, v1, vf = 0, v1+1, 0
		} else {
			v1, v0, vf = v0, v0-1, 0x100
		}
	}
	t00 := texel4(sheet, tx, ty, int(u0), int(v0)) << 4
	t01 := texel4(sheet, tx, ty, int(u1), int(v0)) << 4
	t10 := texel4(sheet, tx, ty, int(u0), int(v1)) << 4
	t11 := texel4(sheet, tx, ty, int(u1), int(v1)) << 4
	if s.translucent {
		for _, t := range []*uint32{&t00, &t01, &t10, &t11} {
			if *t != 0xF0 {
				*t |= 0x00800000
			}
		}
		if t00 == 0xF0 {
			t00 = t01 & 0xFF
		}
		if t01 == 0xF0 {
			t01 = t00 & 0xFF
		}
		if t10 == 0xF0 {
			t10 = t11 & 0xFF
		}
		if t11 == 0xF0 {
			t11 = t10 & 0xFF
		}
	}
	t0x := lerp8(t00, t01, uf)
	t1x := lerp8(t10, t11, uf)
	if s.translucent {
		if t0x == 0xF0 {
			t0x = t1x & 0xFF
		}
		if t1x == 0xF0 {
			t1x = t0x & 0xFF
		}
	}
	return lerp8(t0x, t1x, vf)
}

var m2Log2Frac = [128]uint8{
	0, 2, 5, 8, 11, 14, 16, 19, 22, 25, 27, 30, 33, 35, 38, 40,
	43, 46, 48, 51, 53, 56, 58, 61, 63, 65, 68, 70, 73, 75, 77, 80,
	82, 84, 87, 89, 91, 93, 96, 98, 100, 102, 104, 106, 109, 111, 113, 115,
	117, 119, 121, 123, 125, 127, 129, 132, 134, 136, 138, 140, 141, 143, 145, 147,
	149, 151, 153, 155, 157, 159, 161, 162, 164, 166, 168, 170, 172, 173, 175, 177,
	179, 181, 182, 184, 186, 188, 189, 191, 193, 194, 196, 198, 200, 201, 203, 205,
	206, 208, 209, 211, 213, 214, 216, 218, 219, 221, 222, 224, 225, 227, 229, 230,
	232, 233, 235, 236, 238, 239, 241, 242, 244, 245, 247, 248, 250, 251, 253, 254}

func fastLog2(f float32) int32 {
	if f < 0 {
		return 0
	}
	iv := m2u(f) >> 16
	e := int32(iv>>7) - 127
	return e<<8 | int32(m2Log2Frac[iv&127])
}

// pixel shades one pixel of a textured polygon; ok is false when it is
// see-through.
func (g *model2) texPixel(s *m2Shade, ooz, uoz, voz float32) (uint32, bool) {
	z := 1 / ooz
	mml := -s.texlod + fastLog2(z)
	level := min(max(mml>>7, 0), s.maxLevel)
	u := int32(uoz * z * 256)
	v := int32(voz * z * 256)
	t := s.bilinear(level, u, v)
	if mml > 0 && level < s.maxLevel {
		t2 := s.bilinear(level+1, u, v)
		t = lerp8(t, t2, uint32(mml&127)<<1)
	} else if s.utex && mml < 0 {
		t2 := s.bilinear(-1, u, v)
		t = lerp8(t, t2, uint32(min(-mml>>s.utexMin, 127)))
	}
	if s.translucent {
		if t < 0x00400000 {
			return 0, false
		}
		t &= 0xFF
	}
	luma := uint32(g.luma[((s.lumaBase+int(t>>1))*2)%len(g.luma)]) * s.luma / 256
	luma = min(luma, 0x3F)
	r := m2Gamma[g.xlatByte(s.cr+int(luma))]
	gg := m2Gamma[g.xlatByte(s.cg+int(luma))]
	b := m2Gamma[g.xlatByte(s.cb+int(luma))]
	return uint32(r) | uint32(gg)<<8 | uint32(b)<<16, true
}

// fillTri fills a triangle, the 1/z, u/z and v/z interpolated across the
// screen, pixels sampled at their centres.
func (g *model2) fillTri(a, b, c *m2Vert, minX, minY, maxX, maxY int, s *m2Shade, rgb []uint32, fill []bool) {
	area := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
	if area == 0 || area != area {
		return
	}
	inv := 1 / area
	x0 := max(minX, int(math.Floor(float64(min(a.x, b.x, c.x)))))
	x1 := min(maxX, int(math.Ceil(float64(max(a.x, b.x, c.x)))))
	y0 := max(minY, int(math.Floor(float64(min(a.y, b.y, c.y)))))
	y1 := min(maxY, int(math.Ceil(float64(max(a.y, b.y, c.y)))))
	for y := y0; y <= y1; y++ {
		py := float32(y) + 0.5
		for x := x0; x <= x1; x++ {
			px := float32(x) + 0.5
			w0 := ((b.x-px)*(c.y-py) - (b.y-py)*(c.x-px)) * inv
			w1 := ((c.x-px)*(a.y-py) - (c.y-py)*(a.x-px)) * inv
			w2 := 1 - w0 - w1
			if w0 < 0 || w1 < 0 || w2 < 0 {
				continue
			}
			o := y*m2W + x
			if fill[o] {
				continue
			}
			if s.checker && (x^y)&1 == 0 {
				continue
			}
			if !s.textured {
				rgb[o] = s.solid
				fill[o] = true
				continue
			}
			ooz := w0*a.z + w1*b.z + w2*c.z
			uoz := w0*a.u + w1*b.u + w2*c.u
			voz := w0*a.v + w1*b.v + w2*c.v
			if col, ok := g.texPixel(s, ooz, uoz, voz); ok {
				rgb[o] = col
				fill[o] = true
			}
		}
	}
}
