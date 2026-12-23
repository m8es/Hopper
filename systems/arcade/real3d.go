package arcade

import (
	"encoding/binary"
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

// The Real3D Pro-1000 (Model 3 Step 2.x), drawn in software. The games
// build a scene graph in culling RAM: viewport nodes (from culling address
// 800000) link culling nodes, which carry a matrix or translation and link
// further nodes, pointer lists or models; models are lists of polygons in
// polygon RAM or VROM. Textures sit in an 8 MB texture RAM of two
// 2048x1024 16-bit sheets, uploaded through the texture FIFO (94000000) or
// from VROM through the texture port (90000000).
//
// Memory words are kept as the Real3D sees them: the PowerPC's words with
// their bytes reversed, so culling and polygon RAM (stored as written) and
// VROM are read little-endian.

const (
	r3dTexW = 2048
	r3dTexH = 2048 // two 1024-line sheets
)

type real3d struct {
	fills    sync.WaitGroup // the workers filling the picture
	filling  bool
	nextBand atomic.Int32
	layerEnd [4]int   // each priority's last triangle in tris, plus one
	tex      []uint16 // texture RAM, row-major, sheet 1 below sheet 0

	bgSet    bool // a fogged viewport's colour fills what no polygon covers
	bgCol    uint32
	bgRect   [4]int
	fifo     []uint32
	port     [2]uint32
	cmd      bool // the command port was written this frame
	frameBuf []uint32
	depth    []float32
	cover    []bool // pixels the 3D drew
	polys    []r3dPoly
	tris     []r3dTri

	// the scene in frameBuf, to know when the next one is the same
	was struct {
		polys    []r3dPoly
		tris     []r3dTri
		layerEnd [4]int
		bgSet    bool
		bgCol    uint32
		bgRect   [4]int
	}
	texNew bool // the textures changed since frameBuf was filled
}

func newReal3D() *real3d {
	return &real3d{
		tex:      make([]uint16, r3dTexW*r3dTexH),
		frameBuf: make([]uint32, m3W*m3H),
		depth:    make([]float32, m3W*m3H),
		cover:    make([]bool, m3W*m3H),
	}
}

// Words of the Real3D memories by word address.

func (g *model3) cullWord(a uint32) (uint32, bool) {
	a &= 0xFFFFFF
	switch {
	case a >= 0x800000 && a < 0x840000:
		return binary.LittleEndian.Uint32(g.cullHi[(a&0x3FFFF)*4:]), true
	case a < 0x100000:
		return binary.LittleEndian.Uint32(g.cullLo[a*4:]), true
	}
	return 0, false
}

func (g *model3) cullFloat(a uint32) float32 {
	w, _ := g.cullWord(a)
	return math.Float32frombits(w)
}

func (g *model3) modelWord(a uint32) uint32 {
	a &= 0xFFFFFF
	if a < 0x100000 {
		return binary.LittleEndian.Uint32(g.poly[a*4:])
	}
	if o := int(a) * 4; o+4 <= len(g.vrom) {
		return binary.LittleEndian.Uint32(g.vrom[o:])
	}
	return 0
}

// Textures.

var (
	mipXBase   = []int{0, 1024, 1536, 1792, 1920, 1984, 2016, 2032, 2040, 2044, 2046, 2047}
	mipYBase   = []int{0, 512, 768, 896, 960, 992, 1008, 1016, 1020, 1022, 1023}
	mipDivisor = []int{1, 2, 4, 8, 16, 32, 64, 128, 256, 512, 1024}
)

// The texel order within an 8x8, 8x4 or 8x2 tile.
var (
	decode8x8 = []int{
		1, 0, 5, 4, 9, 8, 13, 12, 3, 2, 7, 6, 11, 10, 15, 14,
		17, 16, 21, 20, 25, 24, 29, 28, 19, 18, 23, 22, 27, 26, 31, 30,
		33, 32, 37, 36, 41, 40, 45, 44, 35, 34, 39, 38, 43, 42, 47, 46,
		49, 48, 53, 52, 57, 56, 61, 60, 51, 50, 55, 54, 59, 58, 63, 62}
	decode8x4 = []int{1, 0, 5, 4, 3, 2, 7, 6, 9, 8, 13, 12, 11, 10, 15, 14,
		17, 16, 21, 20, 19, 18, 23, 22, 25, 24, 29, 28, 27, 26, 31, 30}
	decode8x2 = []int{1, 0, 3, 2, 5, 4, 7, 6, 9, 8, 11, 10, 13, 12, 15, 14}
)

// storeTexture writes one level of a texture from src (16-bit words) and
// returns how many words it used.
func (r *real3d) storeTexture(x0, y0, w, h int, src func(i int) uint16, sixteen, lsb, msb bool) int {
	tx, ty := min(8, w), min(8, h)
	var dec []int
	switch tx {
	case 8:
		dec = decode8x8
	case 4:
		dec = decode8x4
	case 2:
		dec = decode8x2
	default:
		return 0
	}
	used := 0
	if sixteen {
		for y := y0; y < y0+h; y += ty {
			for x := x0; x < x0+w; x += tx {
				for yy := 0; yy < ty; yy++ {
					row := ((y + yy) & (r3dTexH - 1)) * r3dTexW
					for xx := 0; xx < tx; xx++ {
						r.tex[row+(x+xx)&(r3dTexW-1)] = src(used + dec[yy*tx+xx])
					}
				}
				used += tx * ty
			}
		}
		return used
	}
	sel := 0
	if lsb {
		sel |= 1
	}
	if msb {
		sel |= 2
	}
	keep := [4]uint16{0xFFFF, 0xFF00, 0x00FF, 0}[sel]
	step := max(1, tx*ty/2)
	for y := y0; y < y0+h; y += ty {
		for x := x0; x < x0+w; x += tx {
			if sel != 0 {
				for yy := 0; yy < ty; yy++ {
					row := ((y + yy) & (r3dTexH - 1)) * r3dTexW
					for xx := 0; xx < tx; xx++ {
						i := row + (x+xx)&(r3dTexW-1)
						shift := 8 * ((xx & 1) ^ 1)
						idx := (yy^1)*tx + (xx ^ 1) - (tx & 1)
						t := src(used+dec[idx]/2) >> shift & 0xFF
						t |= t << 8
						r.tex[i] = r.tex[i]&keep | t&^keep
					}
				}
			}
			used += step
		}
	}
	return used
}

// upload stores a texture (and its mipmaps) described by header.
// texLog, if set, sees each texture upload (debugging).
var (
	texLog func(header uint32)
	texSrc string
)

func (r *real3d) upload(header uint32, src func(i int) uint16) {
	r.wait() // the picture being filled uses the textures as they are
	r.texNew = true
	if texLog != nil {
		texLog(header)
	}
	x := 32 * int(header&0x3F)
	y := 32 * int(header>>7&0x1F)
	page := int(header >> 20 & 1)
	w := 32 << (header >> 14 & 7)
	h := 32 << (header >> 17 & 7)
	typ := header >> 24 & 0xFF
	sixteen := header>>23&1 != 0
	msb := header>>22&1 != 0
	lsb := header>>21&1 != 0
	off := 0
	at := func(i int) uint16 { return src(off + i) }
	switch typ {
	case 0, 1:
		off += r.storeTexture(x, y+page*1024, w, h, at, sixteen, lsb, msb)
		if typ == 1 {
			return
		}
		fallthrough
	case 2:
		for i := 1; w >= 4 && h >= 4 && i < len(mipDivisor); i++ {
			xp := mipXBase[i] + x/mipDivisor[i]
			yp := mipYBase[i] + y/mipDivisor[i]
			w /= 2
			h /= 2
			off += r.storeTexture(xp, yp+page*1024, w, h, at, sixteen, lsb, msb)
		}
	}
}

// flushFIFO uploads the textures queued in the texture FIFO.
func (r *real3d) flushFIFO() {
	f := r.fifo
	for i := 0; i+2 < len(f); {
		size := (2 + int(f[i])/2) / 4
		if size == 0 {
			break
		}
		base := i + 2
		texSrc = "fifo"
		r.upload(f[i+1], func(k int) uint16 {
			j := base + k/2
			if j >= len(f) {
				return 0
			}
			return uint16(f[j] >> (16 * (k & 1)))
		})
		i += size
	}
	r.fifo = r.fifo[:0]
}

// texturePort takes a write to the VROM texture port: register 0 is a
// word address (in polygon RAM below 100000, else VROM), register 4 the
// texture header, which starts the upload; register 8 is not needed.
func (g *model3) texturePort(reg, v uint32) {
	r := g.r3d
	if g.step == 0x10 {
		// Step 1.0: each write is the VROM word address of a texture
		// record (its length, header and texels), queued as if written to
		// the texture FIFO
		a := int(v & 0xFFFFFF)
		if (a+1)*4 > len(g.vrom) {
			return
		}
		n := (int(binary.LittleEndian.Uint32(g.vrom[a*4:]))/2 + 2) / 4
		if n < 2 || (a+n)*4 > len(g.vrom) || len(r.fifo)+n > 0x40000 {
			return
		}
		for i := 0; i < n; i++ {
			r.fifo = append(r.fifo, binary.LittleEndian.Uint32(g.vrom[(a+i)*4:]))
		}
		return
	}
	switch reg {
	case 0:
		r.port[0] = v
	case 4:
		addr := r.port[0] & 0xFFFFFF
		texSrc = "port"
		r.upload(v, func(k int) uint16 {
			w := g.modelWord(addr + uint32(k/2))
			return uint16(w >> (16 * (k & 1)))
		})
	}
}

// Scene graph traversal and drawing.

type mat4 [16]float32 // column-major

func (m *mat4) mul(n *mat4) { // m = m * n
	var r mat4
	for c := 0; c < 4; c++ {
		for rr := 0; rr < 4; rr++ {
			var s float32
			for k := 0; k < 4; k++ {
				s += m[k*4+rr] * n[c*4+k]
			}
			r[c*4+rr] = s
		}
	}
	*m = r
}

func (m *mat4) apply(x, y, z float32) (float32, float32, float32) {
	return m[0]*x + m[4]*y + m[8]*z + m[12],
		m[1]*x + m[5]*y + m[9]*z + m[13],
		m[2]*x + m[6]*y + m[10]*z + m[14]
}

func (m *mat4) rotate(x, y, z float32) (float32, float32, float32) {
	return m[0]*x + m[4]*y + m[8]*z, m[1]*x + m[5]*y + m[9]*z, m[2]*x + m[6]*y + m[10]*z
}

type r3dAttr struct {
	texX, texY, page int
	alpha            float32
	noCull           bool
}

type r3dView struct {
	x, y, w, h             float32
	l, r, t, b             float32
	sun                    [3]float32
	sunI, amb              float32
	sunClamp               bool
	fogCol                 [3]float32 // the fog colour times its ambient level
	fogStart, fogDens      float32
	spot                   *r3dSpot
	planes                 [8]float32
	matBase                uint32
	lod                    uint32
	coordSys               mat4
	colorTable             uint32
	deferred               []r3dPoly
	stack                  int
	minX, minY, maxX, maxY int
}

type r3dVert struct {
	x, y, z    float32 // view space
	nx, ny, nz float32
	u, v       float32 // texels
	shade      float32
}

type r3dPoly struct {
	v                       [4]r3dVert
	n                       int
	col                     [4]float32
	tex                     bool
	fmt                     int
	tx, ty                  int
	tw, th                  int
	page                    int
	wrapU                   int // 0 repeat, 2 mirror
	wrapV                   int
	smU, smV                bool // the filter blends across the texture's edges
	alphaT                  bool
	texA                    bool
	light                   bool
	fixed                   bool
	invert                  bool
	opaque                  bool
	level                   int
	fogI, fogStart, fogDens float32 // fog: intensity (per polygon), start and density
	fogCol                  [3]float32
	spot                    *r3dSpot
	over                    bool // high priority: over the rest of the layer
}

// render3D draws the scene into r.frameBuf (cover marks drawn pixels).
// It walks the scene and works out its triangles, then leaves filling them
// to other processors: wait, before anything that uses the picture or
// changes the textures.
func (g *model3) render3D() {
	r := g.r3d
	r.wait()
	was := &r.was
	was.polys, r.polys = r.polys, was.polys[:0]
	was.tris, r.tris = r.tris, was.tris[:0]
	was.layerEnd, was.bgSet, was.bgCol, was.bgRect = r.layerEnd, r.bgSet, r.bgCol, r.bgRect
	r.bgSet = false
	for pri := 0; pri < 4; pri++ {
		addr := uint32(0x800000)
		for n := 0; n < 64 && addr&0xFFFFFF != 0; n++ {
			w0, ok := g.cullWord(addr)
			if !ok {
				break
			}
			if int(w0>>3&3) == pri && w0&0x20 == 0 {
				g.drawViewport(addr)
			}
			next, _ := g.cullWord(addr + 1)
			if next == 0x01000000 {
				break
			}
			addr = next
		}
		r.layerEnd[pri] = len(r.tris)
	}
	// the same picture as last time needs no filling again (Daytona USA 2
	// Power Edition holds a huge scene behind its network check)
	if !r.texNew && r.layerEnd == was.layerEnd && r.bgSet == was.bgSet && r.bgCol == was.bgCol &&
		r.bgRect == was.bgRect && slices.Equal(r.tris, was.tris) && slices.Equal(r.polys, was.polys) {
		return
	}
	r.texNew = false
	// fill in horizontal bands, handed out to the processors as they come
	// free (the picture's work is rarely spread evenly)
	const bands = 24
	workers := min(max(runtime.GOMAXPROCS(0)-1, 1), 12)
	r.nextBand.Store(0)
	r.fills.Add(workers)
	r.filling = true
	for range workers {
		go func() {
			defer r.fills.Done()
			for {
				k := int(r.nextBand.Add(1)) - 1
				if k >= bands {
					return
				}
				r.fillBand(m3H*k/bands, m3H*(k+1)/bands)
			}
		}()
	}
	if r3dProbe != nil {
		r.wait()
	}
}

// wait waits for the picture being filled, if any.
func (r *real3d) wait() {
	if r.filling {
		r.fills.Wait()
		r.filling = false
	}
}

// fillBand draws the picture's rows y0 to y1-1.
func (r *real3d) fillBand(y0, y1 int) {
	clear(r.cover[y0*m3W : y1*m3W])
	clear(r.frameBuf[y0*m3W : y1*m3W])
	from := 0
	for _, to := range r.layerEnd {
		tris := r.tris[from:to]
		from = to
		if len(tris) == 0 {
			continue
		}
		// high-priority polygons go over everything else in the layer:
		// drawn after it, on a cleared depth buffer
		overlay := false
		for pass := 0; pass < 2; pass++ {
			clear(r.depth[y0*m3W : y1*m3W])
			for i := range tris {
				t := &tris[i]
				if t.over != (pass == 1) {
					overlay = overlay || pass == 0
					continue
				}
				if t.maxY >= y0 && t.minY < y1 {
					r.raster(t, y0, y1)
				}
			}
			if !overlay {
				break
			}
		}
	}
	if r.bgSet {
		for y := max(r.bgRect[1], y0); y < min(r.bgRect[3], y1); y++ {
			for x := r.bgRect[0]; x < r.bgRect[2]; x++ {
				if o := y*m3W + x; !r.cover[o] {
					r.frameBuf[o], r.cover[o] = r.bgCol, true
				}
			}
		}
	}
}

func (g *model3) drawViewport(addr uint32) {
	cw := func(i uint32) uint32 { w, _ := g.cullWord(addr + i); return w }
	cf := func(i uint32) float32 { return math.Float32frombits(cw(i)) }
	vp := &r3dView{}
	vp.x = float32(cw(0x1A)&0xFFFF) / 16
	vp.y = float32(cw(0x1A)>>16) / 16
	vp.w = float32(cw(0x14)&0xFFFF) / 4
	vp.h = float32(cw(0x14)>>16) / 4
	cv, cwv, io, jo := cf(8), cf(9), cf(10), cf(11)
	if cv == 0 || cwv == 0 {
		return
	}
	vp.l = (0 - jo) / cv
	vp.r = (1 - jo) / cv
	vp.b = -(1 - io) / cwv
	vp.t = -(0 - io) / cwv
	for i := range vp.planes {
		vp.planes[i] = cf(0x0C + uint32(i))
	}
	vp.sun = [3]float32{cf(5), -cf(6), -cf(4)}
	vp.sunI = min(max(cf(7), 0), 1)
	vp.amb = float32(cw(0x24)>>8&0xFF) / 255
	spotCols := [8][3]float32{{0, 0, 0}, {0, 0, 1}, {0, 1, 0}, {0, 1, 1}, {1, 0, 0}, {1, 0, 1}, {1, 1, 0}, {1, 1, 1}}
	vp.spot = &r3dSpot{
		col:    spotCols[cw(0x20)>>11&7],
		fogCol: spotCols[cw(0x20)>>8&7],
		cx:     float32(int16(cw(0x1E))) / 8,
		cy:     float32(int16(cw(0x1D))) / 8,
		rx:     float32(math.Round(2047 / float64(max(1, cw(0x1E)>>16)))),
		ry:     float32(math.Round(2047 / float64(max(1, cw(0x1D)>>16)))),
		start:  1 / cf(0x21),
		extent: cf(0x1F),
		fogAtt: float32(cw(0x24)>>16&0xFF) / 255,
		fogRaw: [3]float32{},
	}
	if vp.spot.col == [3]float32{} && vp.spot.fogCol == [3]float32{} {
		vp.spot = nil
	}
	fc := cw(0x22)
	if vp.spot != nil {
		vp.spot.fogRaw = [3]float32{float32(fc>>16&0xFF) / 255, float32(fc>>8&0xFF) / 255, float32(fc&0xFF) / 255}
	}
	fa := float32(cw(0x25)>>16&0xFF) / 255
	vp.fogCol = [3]float32{float32(fc>>16&0xFF) / 255 * fa, float32(fc>>8&0xFF) / 255 * fa, float32(fc&0xFF) / 255 * fa}
	vp.fogDens = float32(math.Abs(float64(cf(0x23))))
	if !(vp.fogDens < 99999) {
		vp.fogDens = 0
	}
	vp.fogStart = float32(int16(cw(0x25))) / 255
	// the Mars chips' mode word bit 18 lets the sun's light go negative
	vp.sunClamp = g.jtag == nil || g.jtag.devs[5].mode&0x40000 == 0
	vp.matBase = cw(0x16) & 0xFFFFFF
	vp.lod = cw(0x17) & 0xFFFFFF
	if r3dVPLog != nil {
		r3dVPLog(addr, cw(0x20), vp.x, vp.y, vp.w, vp.h, vp.l, vp.r, vp.t, vp.b)
	}
	vp.minX = max(0, int(vp.x))
	vp.minY = max(0, int(vp.y))
	vp.maxX = min(m3W, int(vp.x+vp.w))
	vp.maxY = min(m3H, int(vp.y+vp.h))
	if vp.minX >= vp.maxX || vp.minY >= vp.maxY {
		return
	}
	// a fogged viewport's fog shows wherever no polygon lies (Ocean
	// Hunter's open water): the first such viewport sets the backdrop
	if r := g.r3d; !r.bgSet && (cw(0x26)&0x80 != 0 || vp.fogDens > 0 && vp.fogCol != [3]float32{}) && !r3dNoClear {
		r.bgSet = true
		r.bgCol = uint32(vp.fogCol[0]*255) | uint32(vp.fogCol[1]*255)<<8 | uint32(vp.fogCol[2]*255)<<16
		r.bgRect = [4]int{vp.minX, vp.minY, vp.maxX, vp.maxY}
	}

	// The Real3D's axes (Z, X, Y) to view space, then the coordinate
	// system matrix (or the inverse of the camera's).
	m := mat4{0, 0, -1, 0, 1, 0, 0, 0, 0, -1, 0, 0, 0, 0, 0, 1}
	env := cw(0x15) & 0xFFF
	if env == 0 {
		mm := g.r3dMatrix(vp.matBase, 0)
		m.mul(&mm)
		vp.coordSys = m
	} else {
		vp.coordSys = m
		inv := g.r3dInverse(vp.matBase, env)
		m.mul(&inv)
	}
	vp.coordSys[12], vp.coordSys[13], vp.coordSys[14], vp.coordSys[15] = 0, 0, 0, 1
	if isSub(m[0]) && isSub(m[1]) && isSub(m[2]) {
		return
	}
	g.descendPtr(vp, cw(2), m, r3dAttr{alpha: 1})
	for i := range vp.deferred {
		g.r3d.drawPoly(vp, &vp.deferred[i])
	}
}

func isSub(f float32) bool {
	b := math.Float32bits(f) & 0x7FFFFFFF
	return b != 0 && b < 0x00800000
}

// r3dMatrix is matrix i of the matrix table (12 floats: translation,
// then the 3x3 rows).
func (g *model3) r3dMatrix(base, i uint32) mat4 {
	s := func(k uint32) float32 { return g.cullFloat(base + i*12 + k) }
	return mat4{
		s(3), s(6), s(9), 0,
		s(4), s(7), s(10), 0,
		s(5), s(8), s(11), 0,
		s(0), s(1), s(2), 1,
	}
}

func (g *model3) r3dInverse(base, i uint32) mat4 {
	s := func(k uint32) float32 { return g.cullFloat(base + i*12 + k) }
	var inv mat4
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			inv[c*4+r] = s(uint32(3 + c*3 + r))
		}
	}
	for r := 0; r < 3; r++ {
		inv[12+r] = -(s(uint32(3+r))*s(0) + s(uint32(6+r))*s(1) + s(uint32(9+r))*s(2))
	}
	inv[15] = 1
	return inv
}

func (g *model3) descendPtr(vp *r3dView, p uint32, m mat4, at r3dAttr) {
	if p&0xFFFFFF == 0 {
		return
	}
	switch p >> 24 & 5 {
	case 0:
		g.cullNode(vp, p&0xFFFFFF, m, at)
	case 1:
		g.drawModel(vp, p&0xFFFFFF, &m, at)
	default:
		if r3dNodeLog != nil {
			r3dNodeLog(fmt.Sprintf("  unhandled pointer %08x", p))
		}
	case 4:
		for i := uint32(0); i < 4096; i++ {
			w, ok := g.cullWord((p & 0xFFFFFF) + i)
			if !ok {
				return
			}
			if w&0x01000000 == 0 {
				g.cullNode(vp, w&0xFFFFFF, m, at)
			} else if r3dNodeLog != nil {
				r3dNodeLog(fmt.Sprintf("  list entry skipped %08x", w))
			}
			if w&0x02000000 != 0 {
				return
			}
		}
	}
}

func float16(u uint16) float32 {
	a := uint32(u) << 15
	e := (a & 0x7E000000) >> 25
	if e <= 31 {
		e += 127
	} else {
		e += 127 - 64
	}
	return math.Float32frombits(a&0x80000000 | e<<23 | (a&0x1FFFFFF)>>2)
}

func (g *model3) cullNode(vp *r3dView, addr uint32, m mat4, at r3dAttr) {
	vp.stack++
	defer func() { vp.stack-- }()
	if vp.stack > 4096 { // siblings count too, and a scene can chain hundreds
		return
	}
	w := func(i uint32) uint32 { v, _ := g.cullWord(addr + i); return v }
	if g.step < 0x15 {
		// Step 1.0 culling nodes have no words 1 and 2 (the model scale
		// and texture offset): the rest come two words earlier
		w = func(i uint32) uint32 {
			if i == 1 || i == 2 {
				return 0
			}
			if i > 2 {
				i -= 2
			}
			v, _ := g.cullWord(addr + i)
			return v
		}
	}
	if _, ok := g.cullWord(addr); !ok {
		return
	}
	n0 := w(0)
	if r3dNodeLog != nil {
		r3dNodeLog(fmt.Sprintf("%*snode %06x n0 %08x w1 %08x w3 %08x child %08x sib %08x w9 %08x", vp.stack, "", addr, n0, w(1), w(3), w(7), w(8), w(9)))
	}
	if n0&3 == 0 || n0&0x300 == 0x300 {
		if r3dNodeLog != nil {
			r3dNodeLog("  off")
		}
		return
	}
	child := w(7) & 0x7FFFFFF
	sib := w(8) & 0x1FFFFFF
	matOff := w(3) & 0xFFF
	lodPtr := w(3) >> 12 & 0x7F

	colourNode := n0&7 == 6
	if !colourNode || n0&0x10000000 != 0 {
		if sib&0x1000000 == 0 && sib != 0 {
			g.cullNode(vp, sib, m, at)
		}
	}
	if n0&4 != 0 {
		vp.colorTable = (w(3)>>19 | (w(7)>>28)<<13 | (w(8)>>25)<<17) & 0xFFFFF
	}
	if n2 := w(2); n2&0x8000 != 0 {
		at.texX = 32 * int(n2>>7&0x3F)
		at.texY = 32 * int(n2&0x1F)
		at.page = int(n2 & 0x4000 >> 14)
	}
	if w(1)&2 != 0 {
		at.noCull = true
	}
	if n0&0x10 != 0 {
		t := mat4{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0,
			math.Float32frombits(w(4)), math.Float32frombits(w(5)), math.Float32frombits(w(6)), 1}
		m.mul(&t)
	} else if matOff != 0 {
		mm := g.r3dMatrix(vp.matBase, matOff)
		m.mul(&mm)
	}
	if n0&0x80 != 0 { // reset the rotation, keeping position and scale
		var t mat4 = m
		t[1], t[4] = t[4], t[1]
		t[2], t[8] = t[8], t[2]
		t[6], t[9] = t[9], t[6]
		t[12], t[13], t[14], t[15] = 0, 0, 0, 1
		for c := 0; c < 3; c++ {
			s := float32(math.Sqrt(float64(t[c*4]*t[c*4] + t[c*4+1]*t[c*4+1] + t[c*4+2]*t[c*4+2])))
			if s != 0 {
				t[c*4] /= s
				t[c*4+1] /= s
				t[c*4+2] /= s
			}
		}
		m.mul(&t)
		cs := vp.coordSys
		m.mul(&cs)
	}
	x, y, z := m[12], m[13], m[14]
	cull := float16(uint16(w(9)))
	blendR := float16(uint16(w(9) >> 16))
	p := &vp.planes
	outside := z*p[0]-x*p[1] > cull || z*p[2]+y*p[3] > cull ||
		z*p[4]-x*p[5] > cull || z*p[6]+y*p[7] > cull
	noLod := lodPtr == 0x7F
	scale := float32(math.MaxFloat32)
	if !at.noCull && !noLod {
		if d := float32(math.Sqrt(float64(x*x + y*y + z*z))); d > 0 {
			scale = blendR / d
		}
	}
	lod := func(i int) (del, blend float32) {
		b := vp.lod + lodPtr*8 + uint32(i)*2
		return g.cullFloat(b), g.cullFloat(b + 1)
	}
	del3, _ := lod(3)
	if r3dNoCull {
		outside = false
		scale = float32(math.MaxFloat32)
	}
	if !at.noCull && (outside || !noLod && scale < del3) {
		if r3dNodeLog != nil {
			r3dNodeLog(fmt.Sprintf("  culled outside %v scale %g del3 %g pos %g %g %g cull %g", outside, scale, del3, x, y, z, cull))
		}
		return
	}
	if n0&8 != 0 { // a four-entry LOD table
		ptrs := child
		var sel int
		var list [4]uint32
		for i := range list {
			list[i], _ = g.cullWord(ptrs + uint32(i))
		}
		for sel = 0; sel < 3; sel++ {
			d, _ := lod(sel)
			if scale >= d && list[sel]&0x1000000 != 0 {
				break
			}
		}
		// the chosen level fades into the next as it shrinks
		d, bl := lod(sel)
		na := min(max(bl*(scale-d), 0), 1)
		if na > 31.0/32 {
			na = 1
		} else if na < 1.0/32 {
			na = 0
		}
		draw := func(k int, a float32) {
			if a <= 0 {
				return
			}
			at2 := at
			at2.alpha *= a
			if child&0x01000000 == 0 {
				g.cullNode(vp, list[k]&0xFFFFFF, m, at2)
			} else {
				g.drawModel(vp, list[k]&0xFFFFFF, &m, at2)
			}
		}
		draw(sel, na)
		if na < 1 && sel != 3 {
			draw(sel+1, 1-na)
		}
		return
	}
	if !noLod {
		d, bl := lod(3)
		at.alpha *= min(max(bl*(scale-d), 0), 1)
		if at.alpha < 1.0/32 {
			if r3dNodeLog != nil {
				r3dNodeLog(fmt.Sprintf("  faded scale %g d %g bl %g", scale, d, bl))
			}
			return
		}
	}
	g.descendPtr(vp, child, m, at)
}

// drawModel decodes a model's polygons and draws them.
func (g *model3) drawModel(vp *r3dView, addr uint32, m *mat4, at r3dAttr) {
	var prev [4]r3dVert
	var prevUV [4][2]uint16
	for n := 0; n < 65536; n++ {
		h := func(i uint32) uint32 { return g.modelWord(addr + i) }
		h0, h1, h2, h3, h4, h5, h6 := h(0), h(1), h(2), h(3), h(4), h(5), h(6)
		if h6 == 0 {
			return
		}
		nv := 3
		if h0&0x40 != 0 {
			nv = 4
		}
		var p r3dPoly
		p.n = nv
		uvScale := float32(1.0 / 8)
		if h1&0x40 != 0 {
			uvScale = 1
		}
		p.tex = h6&0x400 != 0
		p.alphaT = h6&0x80000000 != 0
		p.texA = h6&7 != 0
		p.light = h6&0x10000 == 0
		smooth := h1&8 != 0
		p.fixed = h1&0x20 != 0 && !smooth
		p.fmt = int(h6 >> 7 & 7)
		if p.alphaT && p.fmt >= 1 && p.fmt <= 4 {
			p.fmt += 7
		}
		if p.fmt == 7 {
			p.alphaT = false
		}
		tw, th := int(h3>>3&7), int(h3&7)
		if tw >= 6 {
			tw = 0
		}
		if th >= 6 {
			th = 0
		}
		p.tw, p.th = 32<<tw, 32<<th
		p.tx = int(32*((h4&0x1F)<<1|h5>>7&1))&2047 + at.texX
		p.ty = int(32*(h5&0x1F))&2047 + at.texY
		p.page = int(h4&0x40>>6) ^ at.page
		p.invert = h6>>24&0x7F == 2
		// the texture repeats, or mirrors (h2 bits 1 and 0); without the
		// smoothing bits (h3 bits 7 and 6) the filter does not blend across
		// the repeat's edge
		p.smU, p.smV = h3&0x80 != 0, h3&0x40 != 0
		p.wrapU, p.wrapV = 0, 0
		if h2&2 != 0 {
			p.wrapU = 2
		}
		if h2&1 != 0 {
			p.wrapV = 2
		}

		if h1&2 == 0 {
			c := binary.LittleEndian.Uint32(g.poly[((vp.colorTable+h4>>8&0xFFF)&0xFFFFF)*4:])
			p.col = [4]float32{float32(c>>16&0xFF) / 255, float32(c>>8&0xFF) / 255, float32(c&0xFF) / 255, 0}
		} else {
			p.col = [4]float32{float32(h4>>24) / 255, float32(h4>>16&0xFF) / 255, float32(h4>>8&0xFF) / 255, 0}
		}
		if h4&0x80 != 0 {
			// through the translator map the colour counts sixteen times
			// over (Dirt Devils' track and stands)
			for i := range 3 {
				p.col[i] *= 16
			}
		}
		tr := float32(1)
		if h6&0x800000 == 0 {
			tr = float32(h6>>18&0x3F) / 32
		}
		if h0&0x200 != 0 && h0&0x100 == 0 {
			tr /= 2
		}
		p.col[3] = min(tr, 1) * at.alpha
		p.opaque = p.col[3] >= 0.999 && !p.texA && !p.alphaT
		p.fogI = float32(h6>>11&0x1F) / 16
		p.over = h6&0x10 != 0
		p.fogCol, p.fogStart, p.fogDens = vp.fogCol, vp.fogStart, vp.fogDens
		p.spot = vp.spot

		fn := [3]float32{
			float32(int32(h1)>>8) / 4194304,
			float32(int32(h2)>>8) / 4194304,
			float32(int32(h3)>>8) / 4194304,
		}
		j := 0
		var uv [4][2]uint16
		for i := 0; i < 4; i++ {
			if h0&(1<<i) != 0 && j < 4 {
				p.v[j] = prev[i]
				uv[j] = prevUV[i]
				j++
			}
		}
		data := addr + 7
		fix := float32(1.0 / 2048) // vertex positions: 13.11 fixed point
		if g.step < 0x15 {
			fix = 1.0 / 128 // 17.7 on Step 1.0
		}
		for ; j < nv; j++ {
			ix, iy, iz, it := g.modelWord(data), g.modelWord(data+1), g.modelWord(data+2), g.modelWord(data+3)
			data += 4
			mx := float32(int32(ix)>>8) * fix
			my := float32(int32(iy)>>8) * fix
			mz := float32(int32(iz)>>8) * fix
			v := &p.v[j]
			v.x, v.y, v.z = m.apply(mx, my, mz)
			if smooth {
				v.nx, v.ny, v.nz = m.rotate(b2f(ix), b2f(iy), b2f(iz))
			}
			if p.fixed {
				if h0&0x80 != 0 {
					v.shade = float32(ix&0xFF) / 255
				} else {
					v.shade = b2f(ix)
				}
			}
			uv[j] = [2]uint16{uint16(it >> 16), uint16(it)}
		}
		for i := 0; i < 4; i++ {
			p.v[i].u = float32(uv[i][0]) * uvScale
			p.v[i].v = float32(uv[i][1]) * uvScale
		}
		if !smooth {
			nx, ny, nz := m.rotate(fn[0], fn[1], fn[2])
			for i := 0; i < nv; i++ {
				p.v[i].nx, p.v[i].ny, p.v[i].nz = nx, ny, nz
			}
		}
		discard := h0&0x300 == 0x300
		if r3dPolyHook != nil {
			r3dPolyHook(&p, addr, [7]uint32{h0, h1, h2, h3, h4, h5, h6})
		}
		if !discard && p.col[3] > 0 {
			fnx, fny, fnz := m.rotate(fn[0], fn[1], fn[2])
			back := p.v[0].x*fnx+p.v[0].y*fny+p.v[0].z*fnz > 0 && !r3dNoBack
			if back && h1&0x10 != 0 { // double-sided: the back face, normals flipped
				q := p
				for i := 0; i < nv; i++ {
					q.v[i].nx, q.v[i].ny, q.v[i].nz = -q.v[i].nx, -q.v[i].ny, -q.v[i].nz
				}
				g.queuePoly(vp, &q)
			} else if !back {
				g.queuePoly(vp, &p)
			}
		}
		prev = p.v
		prevUV = uv
		if h1&4 != 0 {
			return
		}
		addr += 7 + uint32(nv-popcount4(h0&0xF))*4
	}
}

func popcount4(v uint32) int {
	return int(v&1 + v>>1&1 + v>>2&1 + v>>3&1)
}

func b2f(v uint32) float32 { return (2*float32(int8(v)) + 1) / 255 }

func (g *model3) queuePoly(vp *r3dView, p *r3dPoly) {
	if p.opaque {
		g.r3d.drawPoly(vp, p)
		return
	}
	vp.deferred = append(vp.deferred, *p)
}

// drawPoly shades the vertices, clips to the near plane and fills the
// triangles.
func (r *real3d) drawPoly(vp *r3dView, p *r3dPoly) {
	var vs [4]r3dVert
	var lit [4][3]float32
	for i := 0; i < p.n; i++ {
		vs[i] = p.v[i]
		l := float32(1)
		if p.light {
			var sf float32
			if p.fixed {
				sf = vs[i].shade
			} else {
				nx, ny, nz := vs[i].nx, vs[i].ny, vs[i].nz
				if d := float32(math.Sqrt(float64(nx*nx + ny*ny + nz*nz))); d > 0 {
					nx, ny, nz = nx/d, ny/d, nz/d
				}
				sf = vp.sun[0]*nx + vp.sun[1]*ny + vp.sun[2]*nz
			}
			sf = min(max(sf, -1), 1)
			if vp.sunClamp || p.col[3] < 0.999 {
				sf = max(sf, 0)
			}
			l = sf*vp.sunI + vp.amb
		}
		lit[i] = [3]float32{p.col[0] * l, p.col[1] * l, p.col[2] * l}
	}
	tri := func(a, b, c int) {
		r.clipTri(vp, p, [3]r3dVert{vs[a], vs[b], vs[c]}, [3][3]float32{lit[a], lit[b], lit[c]})
	}
	tri(0, 1, 2)
	if p.n == 4 {
		tri(0, 2, 3)
	}
}

const (
	r3dNear    = 1e-3
	r3dEdgeEps = 1e-4
)

type r3dScr struct {
	x, y, iw float32 // screen position, 1/w
	uw, vw   float32 // u/w, v/w
	r, g, b  float32 // colour/w
}

func (r *real3d) clipTri(vp *r3dView, p *r3dPoly, v [3]r3dVert, c [3][3]float32) {
	// clip to the near plane, then to a guard band a screen wide around
	// the view: a polygon reaching far past the edges (a floor running
	// under the camera) would otherwise project to coordinates too large
	// for the rasterizer to place its edges
	var bufs [2][8]r3dClip // five planes add at most a corner each
	in := bufs[0][:3]
	for i := range in {
		in[i] = r3dClip{v[i], c[i]}
	}
	gw, gh := vp.r-vp.l, vp.t-vp.b
	planes := 5
	if gw <= 0 || gh <= 0 {
		planes = 1
	}
	lg, rg, bg, tg := vp.l-gw, vp.r+gw, vp.b-gh, vp.t+gh
	next := 1
	var ds [8]float32
	for k := 0; k < planes; k++ {
		all := true
		for i := range in {
			q := &in[i].v
			var d float32
			switch k {
			case 0:
				d = -q.z - r3dNear
			case 1:
				d = q.x + lg*q.z
			case 2:
				d = -rg*q.z - q.x
			case 3:
				d = q.y + bg*q.z
			case 4:
				d = -tg*q.z - q.y
			}
			ds[i] = d
			all = all && d >= 0
		}
		if all {
			continue
		}
		out := bufs[next][:0]
		for i := range in {
			bi := i + 1
			if bi == len(in) {
				bi = 0
			}
			a, b := &in[i], &in[bi]
			da, db := ds[i], ds[bi]
			if da >= 0 {
				out = append(out, *a)
			}
			if (da >= 0) != (db >= 0) {
				t := da / (da - db)
				n := r3dClip{}
				n.v.x, n.v.y, n.v.z = lerp32(a.v.x, b.v.x, t), lerp32(a.v.y, b.v.y, t), lerp32(a.v.z, b.v.z, t)
				if k == 0 {
					n.v.z = -r3dNear
				}
				n.v.u, n.v.v = lerp32(a.v.u, b.v.u, t), lerp32(a.v.v, b.v.v, t)
				for j := range n.c {
					n.c[j] = lerp32(a.c[j], b.c[j], t)
				}
				out = append(out, n)
			}
		}
		if len(out) < 3 {
			return
		}
		in = out
		next ^= 1
	}
	var sb [8]r3dScr
	s := sb[:len(in)]
	for i := range in {
		q := &in[i]
		iw := 1 / -q.v.z
		sx := q.v.x * iw
		sy := q.v.y * iw
		s[i] = r3dScr{
			x:  vp.x + (sx-vp.l)/(vp.r-vp.l)*vp.w,
			y:  vp.y + (vp.t-sy)/(vp.t-vp.b)*vp.h,
			iw: iw,
			uw: q.v.u * iw, vw: q.v.v * iw,
			r: q.c[0] * iw, g: q.c[1] * iw, b: q.c[2] * iw,
		}
	}
	for i := 1; i+1 < len(s); i++ {
		r.fill(vp, p, &s[0], &s[i], &s[i+1])
	}
}

// r3dClip is a corner while its polygon is clipped, with its lit colour.
type r3dClip struct {
	v r3dVert
	c [3]float32
}

func lerp32(x, y, t float32) float32 { return x + (y-x)*t }

// r3dTri is a screen triangle waiting to be filled.
type r3dTri struct {
	over                   bool  // its polygon's
	poly                   int32 // in real3d.polys
	a, b, c                r3dScr
	minX, maxX, minY, maxY int
	inv                    float32
}

// fill queues a triangle (with its polygon's mipmap level for it).
func (r *real3d) fill(vp *r3dView, p *r3dPoly, a, b, c *r3dScr) {
	area := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
	if area == 0 || math.IsNaN(float64(area)) {
		return
	}
	minX := max(vp.minX, int(math.Floor(float64(min(a.x, b.x, c.x)))))
	maxX := min(vp.maxX-1, int(math.Ceil(float64(max(a.x, b.x, c.x)))))
	minY := max(vp.minY, int(math.Floor(float64(min(a.y, b.y, c.y)))))
	maxY := min(vp.maxY-1, int(math.Ceil(float64(max(a.y, b.y, c.y)))))
	if minX > maxX || minY > maxY {
		return
	}
	inv := 1 / area
	r.polys = append(r.polys, *p)
	if p.tex {
		// the mipmap level from texels per pixel over the triangle
		ua, va := a.uw/a.iw, a.vw/a.iw
		ub, vb := b.uw/b.iw, b.vw/b.iw
		uc, vc := c.uw/c.iw, c.vw/c.iw
		tarea := math.Abs(float64((ub-ua)*(vc-va) - (vb-va)*(uc-ua)))
		lv := 0
		if ratio := tarea / math.Abs(float64(area)); ratio > 1 {
			lv = int(0.5 * math.Log2(ratio))
		}
		maxLv := 0
		for (p.tw>>maxLv) > 1 && (p.th>>maxLv) > 1 && maxLv < 10 {
			maxLv++
		}
		r.polys[len(r.polys)-1].level = min(lv, maxLv-1)
	}
	r.tris = append(r.tris, r3dTri{over: p.over, poly: int32(len(r.polys) - 1), a: *a, b: *b, c: *c,
		minX: minX, maxX: maxX, minY: minY, maxY: maxY, inv: inv})
}

// raster fills triangle t's rows y0 to y1-1.
func (r *real3d) raster(t *r3dTri, y0, y1 int) {
	p := &r.polys[t.poly]
	a, b, c := t.a, t.b, t.c
	minX, maxX, inv := t.minX, t.maxX, t.inv
	minY, maxY := max(t.minY, y0), min(t.maxY, y1-1)
	d0, d1 := (b.y-c.y)*inv, (c.y-a.y)*inv // the weights' steps along a row
	var sm r3dSampler
	if p.tex {
		sm.init(r, p)
	}
	for y := minY; y <= maxY; y++ {
		py := float32(y) + 0.5
		px0 := float32(minX) + 0.5
		r0 := ((b.x-px0)*(c.y-py) - (b.y-py)*(c.x-px0)) * inv
		r1 := ((c.x-px0)*(a.y-py) - (c.y-py)*(a.x-px0)) * inv
		// the run of the row inside all three edges, give or take a pixel
		lo, hi := minX, maxX
		for _, e := range [3][2]float32{{r0, d0}, {r1, d1}, {1 - r0 - r1, -d0 - d1}} {
			switch {
			case e[1] > 0:
				lo = max(lo, minX+int(math.Floor(float64((-r3dEdgeEps-e[0])/e[1])))-1)
			case e[1] < 0:
				hi = min(hi, minX+int(math.Ceil(float64((-r3dEdgeEps-e[0])/e[1])))+1)
			case e[0] < -r3dEdgeEps:
				hi = lo - 1
			}
		}
		inside := false
		row := y * m3W
		depth := r.depth[row : row+m3W]
		fx := float32(lo-minX) - 1
		for x := lo; x <= hi; x++ {
			fx++
			w0 := r0 + d0*fx
			w1 := r1 + d1*fx
			w2 := 1 - w0 - w1
			if w0 < -r3dEdgeEps || w1 < -r3dEdgeEps || w2 < -r3dEdgeEps { // a hair of overlap: no cracks between neighbours
				if inside {
					break // a triangle's row is one run
				}
				continue
			}
			inside = true
			iw := w0*a.iw + w1*b.iw + w2*c.iw
			if uint(x) >= uint(len(depth)) || iw <= depth[x] {
				continue
			}
			o := row + x
			z := 1 / iw
			cr := (w0*a.r + w1*b.r + w2*c.r) * z
			cg := (w0*a.g + w1*b.g + w2*c.g) * z
			cb := (w0*a.b + w1*b.b + w2*c.b) * z
			ca := p.col[3]
			var fogLobe float32
			if sp := p.spot; sp != nil {
				var lobe float32
				lobe, fogLobe = sp.lobe(float32(x)+0.5, float32(y)+0.5, z)
				if p.light && lobe > 0 {
					cr += p.col[0] * sp.col[0] * lobe
					cg += p.col[1] * sp.col[1] * lobe
					cb += p.col[2] * sp.col[2] * lobe
				}
			}
			if p.tex {
				u := (w0*a.uw + w1*b.uw + w2*c.uw) * z
				v := (w0*a.vw + w1*b.vw + w2*c.vw) * z
				t := sm.at(u, v)
				if p.alphaT {
					if t[3] < r3dAlphaTest {
						continue
					}
					t[3] = 1
				}
				if !p.texA && !p.alphaT {
					t[3] = 1
				}
				if p.invert {
					t[0], t[1], t[2] = 1-t[0], 1-t[1], 1-t[2]
				}
				cr, cg, cb, ca = cr*t[0], cg*t[1], cb*t[2], ca*t[3]
			}
			if ca < 1.0/32 {
				continue
			}
			cr, cg, cb = min(max(cr, 0), 1), min(max(cg, 0), 1), min(max(cb, 0), 1)
			if p.fogI > 0 {
				f := p.fogI * min(max(p.fogStart+z*p.fogDens, 0), 1)
				fc := p.fogCol
				if sp := p.spot; sp != nil && fogLobe > 0 { // the spotlight on the fog
					for k := range fc {
						fc[k] += sp.fogCol[k] * sp.fogAtt * sp.fogRaw[k] * fogLobe
					}
				}
				cr += (fc[0] - cr) * f
				cg += (fc[1] - cg) * f
				cb += (fc[2] - cb) * f
			}
			if ca < 0.999 && r.cover[o] {
				old := r.frameBuf[o]
				or := float32(old&0xFF) / 255
				og := float32(old>>8&0xFF) / 255
				ob := float32(old>>16&0xFF) / 255
				cr = cr*ca + or*(1-ca)
				cg = cg*ca + og*(1-ca)
				cb = cb*ca + ob*(1-ca)
			} else {
				r.depth[o] = iw
			}
			if r3dProbe != nil && x == r3dProbe[0] && y == r3dProbe[1] {
				r3dProbeLog(p, cr, cg, cb, ca)
			}
			r.frameBuf[o] = uint32(cr*255) | uint32(cg*255)<<8 | uint32(cb*255)<<16
			r.cover[o] = true
		}
	}
}

// r3dSpot is a viewport's spotlight: an ellipse on the screen (centre and
// radii in pixels), lit from start on with an inverse-square falloff over
// extent, in a colour; it also lights the fog.
type r3dSpot struct {
	col, fogCol, fogRaw [3]float32
	cx, cy, rx, ry      float32
	start, extent       float32
	fogAtt              float32
}

// lobe is the spotlight's strength at screen (x, y) and distance z, for
// light and for fog.
func (sp *r3dSpot) lobe(x, y, z float32) (light, fog float32) {
	dx, dy := (x-sp.cx)/sp.rx, (y-sp.cy)/sp.ry
	e := max(0, 1-(dx*dx+dy*dy))
	if e == 0 || z < sp.start {
		return 0, 0
	}
	if sp.extent != 0 {
		ext := float32(math.Abs(float64(sp.extent)))
		d := min(sp.start+ext-z, 0)
		q := d/(1+ext) - 1
		light = e / (q * q)
	}
	return light, e
}

// r3dVPLog sees each viewport drawn (debugging).
var r3dVPLog func(addr, w0 uint32, x, y, w, h, l, r, t, b float32)

// r3dNoCull turns off culling by the frustum (debugging).
var r3dNoCull bool

var r3dNoBack bool // debugging: draw back faces too

var r3dNoClear bool // debugging: ignore the viewports' clear bit

// r3dNodeLog and r3dPolyHook trace the scene walk (debugging).
var r3dNodeLog func(string)

var r3dPolyHook func(p *r3dPoly, addr uint32, h [7]uint32)

// Debugging: r3dProbe is a pixel whose writes go to r3dProbeLog.
var (
	r3dProbe    *[2]int
	r3dProbeLog func(p *r3dPoly, r, g, b, a float32)
)

// r3dAlphaTest is the least alpha the alpha test lets through.
const r3dAlphaTest = 32.0 / 255

// r3dSampler samples a triangle's texture bilinearly, on the triangle's
// mipmap level.
type r3dSampler struct {
	tex          []uint16
	inv          float32 // 1 / the level's scale
	tw, th       int
	bx, by, page int
	fmt          int
	mirU, mirV   bool
	edgeU, edgeV bool // the filter does not blend across the texture's edges
	test         bool // texels fainter than r3dAlphaTest will not be drawn
}

func (s *r3dSampler) init(r *real3d, p *r3dPoly) {
	lv := p.level
	s.tex = r.tex
	s.inv = 1 / float32(int(1)<<lv)
	s.tw, s.th = max(p.tw>>lv, 1), max(p.th>>lv, 1)
	s.bx = mipXBase[lv] + p.tx>>lv
	s.by = mipYBase[lv] + p.ty>>lv
	s.page = p.page * 1024
	s.fmt = p.fmt
	s.mirU, s.mirV = p.wrapU == 2, p.wrapV == 2
	s.edgeU, s.edgeV = !p.smU, !p.smV
	s.test = p.alphaT && p.fmt == 0
}

// wrapTexel repeats (or mirrors) a texel's coordinate over a texture's
// size, a power of two.
func wrapTexel(c, size int, mirror bool) int {
	if mirror && c&size != 0 {
		return size - 1 - c&(size-1)
	}
	return c & (size - 1)
}

// at is the colour at (u, v) in level-0 texels.
func (s *r3dSampler) at(u, v float32) [4]float32 {
	u, v = u*s.inv-0.5, v*s.inv-0.5
	xa, ya := int(u), int(v)
	if float32(xa) > u {
		xa--
	}
	if float32(ya) > v {
		ya--
	}
	ax, ay := u-float32(xa), v-float32(ya)
	xb, yb := xa+1, ya+1
	// without smoothing, a pair of texels across the texture's edge
	// both take the texel on the sample's own side
	if s.edgeU && xb&(s.tw-1) == 0 {
		if ax < 0.5 {
			xb = xa
		} else {
			xa = xb
		}
	}
	if s.edgeV && yb&(s.th-1) == 0 {
		if ay < 0.5 {
			yb = ya
		} else {
			ya = yb
		}
	}
	ca := (s.bx + wrapTexel(xa, s.tw, s.mirU)) & 2047
	ra := ((s.by+wrapTexel(ya, s.th, s.mirV))&1023 + s.page) * r3dTexW
	if ax == 0 && ay == 0 {
		return texColour(s.fmt, uint32(s.tex[ra+ca]))
	}
	cb := (s.bx + wrapTexel(xb, s.tw, s.mirU)) & 2047
	rb := ((s.by+wrapTexel(yb, s.th, s.mirV))&1023 + s.page) * r3dTexW
	t00, t10, t01, t11 := s.tex[ra+ca], s.tex[ra+cb], s.tex[rb+ca], s.tex[rb+cb]
	if t00 == t10 && t00 == t01 && t00 == t11 {
		return texColour(s.fmt, uint32(t00))
	}
	if s.fmt == 0 { // 15-bit colour, the commonest
		a := float32(1)
		if (t00|t10|t01|t11)&0x8000 != 0 {
			if t00&t10&t01&t11&0x8000 != 0 {
				a = 0
			} else {
				a00, a10 := float32(1-t00>>15), float32(1-t10>>15)
				a01, a11 := float32(1-t01>>15), float32(1-t11>>15)
				top, bot := a00+(a10-a00)*ax, a01+(a11-a01)*ax
				a = top + (bot-top)*ay
			}
			if s.test && a < r3dAlphaTest {
				return [4]float32{} // not drawn, whatever its colour
			}
		}
		mix := func(c00, c10, c01, c11 uint16) float32 {
			p, q := tex5[c00&0x1F], tex5[c01&0x1F]
			p += (tex5[c10&0x1F] - p) * ax
			q += (tex5[c11&0x1F] - q) * ax
			return p + (q-p)*ay
		}
		return [4]float32{mix(t00>>10, t10>>10, t01>>10, t11>>10), mix(t00>>5, t10>>5, t01>>5, t11>>5), mix(t00, t10, t01, t11), a}
	}
	c00, c10 := texColour(s.fmt, uint32(t00)), texColour(s.fmt, uint32(t10))
	c01, c11 := texColour(s.fmt, uint32(t01)), texColour(s.fmt, uint32(t11))
	var o [4]float32
	for k := range o {
		top := c00[k] + (c10[k]-c00[k])*ax
		bot := c01[k] + (c11[k]-c01[k])*ax
		o[k] = top + (bot-top)*ay
	}
	return o
}

// The texel fields' values, 0 to 1.
var tex4, tex5, tex8 = texScale(15), texScale(31), texScale(255)

func texScale(top int) (t [256]float32) {
	for i := 0; i <= top; i++ {
		t[i] = float32(i) / float32(top)
	}
	return t
}

func texLum(x float32) [4]float32 {
	if x == 1 {
		return [4]float32{x, x, x, 0}
	}
	return [4]float32{x, x, x, 1}
}

func texColour(f int, v uint32) [4]float32 {
	switch f {
	case 0:
		return [4]float32{tex5[v>>10&0x1F], tex5[v>>5&0x1F], tex5[v&0x1F], float32(1 - v>>15&1)}
	case 1:
		x := tex4[v&0xF]
		return [4]float32{x, x, x, tex4[v>>4&0xF]}
	case 2:
		x := tex4[v>>4&0xF]
		return [4]float32{x, x, x, tex4[v&0xF]}
	case 3:
		x := tex4[v>>8&0xF]
		return [4]float32{x, x, x, tex4[v>>12&0xF]}
	case 4:
		x := tex4[v>>12&0xF]
		return [4]float32{x, x, x, tex4[v>>8&0xF]}
	case 5:
		return texLum(tex8[v&0xFF])
	case 6:
		return texLum(tex8[v>>8&0xFF])
	case 7:
		return [4]float32{tex4[v>>12&0xF], tex4[v>>8&0xF], tex4[v>>4&0xF], tex4[v&0xF]}
	case 8, 9, 10, 11:
		return texLum(tex4[v>>(4*uint(f-8))&0xF])
	}
	return [4]float32{1, 1, 1, 1}
}
