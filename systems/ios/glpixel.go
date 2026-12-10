package ios

import (
	"slices"
	"sync"
	"sync/atomic"
)

// Fragment shaders run at every pixel. Most shaders reduce to texel ×
// colour terms (gles2.go) or are run at the corners (perVert); the rest —
// signed-distance text (TextMeshPro), alpha cut-outs, two textures at
// different places — run in their compiled form (glslc.go) per pixel,
// with the varyings interpolated across the triangle and real texture
// lookups.

// pixProg is a fragment shader run per pixel for one draw.
type pixProg struct {
	cubes [glUnits]*glTex // cube maps bound at the draw, by unit
	sh    *glslShader
	fc    *glslProg
	fr    []float32
	vary  [][2]int // per varying: frame offset, components (packed in glVert.vary in this order)
	nv    int      // floats in glVert.vary
	out   int      // gl_FragColor's offset
	tex   map[int]*drawUnit
	g     *glCtx
	// a shader with one texture lookup, at the varying whose floats start
	// at tcAt in glVert.vary (-1: none), on unit texUnit: where its other
	// varyings are the same at a triangle's corners, its colour depends
	// only on the texel, so results are kept by texel (memo) and the
	// shader runs once per distinct texel instead of once per pixel
	// native: the shader done in Go (a known shader, glnative.go); it
	// writes gl_FragColor into the frame and reports false for a discard
	native  func(fr []float32) bool
	tcAt    int
	texUnit int
	memo    map[uint32][4]float32
	memoKey []float32 // the other varyings the memo is for
	texel   [4]float32
	memoOn  bool
	mu      sync.Mutex
	gen     uint32 // counts memo resets: workers' caches of older ones are stale
}

// memoCache is a worker's direct-mapped copy of entries of the memo.
type memoCache [1 << 11]struct {
	key, gen uint32
	out      [4]float32
}

// memoGen numbers memos across programs (0: none), as the caches are shared
var memoGen atomic.Uint32

var memoCaches = sync.Pool{New: func() any { return new(memoCache) }}

// unit is the texture on a unit, as the rasteriser samples it.
func (pp *pixProg) unit(u int) *drawUnit {
	if du, ok := pp.tex[u]; ok {
		return du
	}
	var du *drawUnit
	if u >= 0 && u < glUnits {
		if t := pp.g.share.tex[pp.g.texBound[u]]; t != nil && t.w > 0 && len(t.pix) >= t.w*t.h*4 {
			du = &drawUnit{t: t, near: t.magF == 0x2600}
		}
	}
	pp.tex[u] = du
	return du
}

// pixDebug, when set (tests), counts the pixels each fragment shader is
// run per pixel for; pixDebugSrc keeps their sources.
var (
	pixDebug    map[*glslShader]int
	pixDebugSrc map[*glslShader]string
)

func newPixProg(g *glCtx, p *glProgram, fp *fragProg) *pixProg {
	fc := p.fc
	// its own copy of the uniforms: the program's frame is loaded again
	// for the next draw while this one's triangles may still be queued
	pp := &pixProg{sh: p.fsh, fc: fc, fr: slices.Clone(p.ffr), tex: map[int]*drawUnit{}, g: g, out: fc.globals["gl_FragColor"].off, tcAt: -1}
	for _, gv := range p.fsh.globals {
		if gv.qual != "varying" {
			continue
		}
		n := glslSize(gv.typ)
		if fp.single && gv.name == fp.texFrom && n == 2 {
			pp.tcAt = pp.nv
			pp.texUnit = fp.texUnit
		}
		pp.vary = append(pp.vary, [2]int{fc.globals[gv.name].off, n})
		pp.nv += n
	}
	// every unit's texture now, so that workers only read the map
	for u := 0; u < glUnits; u++ {
		pp.unit(u)
	}
	// this draw's frame says it is this draw's: lookups find its textures
	// even when the draw runs queued after later draws of the program
	id := pixNext.Add(1) & (pixRingN - 1)
	if id == 0 {
		id = pixNext.Add(1) & (pixRingN - 1)
	}
	pixRing[id] = pp
	pp.fr[fc.ctx] = float32(id)
	if fc.texFr == nil { // set once: workers may be reading it
		fc.texFr = func(fr []float32, unit int, coord []float32, out []float32) {
			pixRing[uint32(fr[fc.ctx])&(pixRingN-1)].lookup(unit, coord, out)
		}
	}
	for u := 0; u < glUnits; u++ {
		if t := g.share.tex[g.texCube[u]]; t != nil && t.faces != nil {
			pp.cubes[u] = t
		}
	}
	if fc.cubeFr == nil {
		fc.cubeFr = func(fr []float32, unit int, coord []float32, out []float32) {
			var t *glTex
			if unit >= 0 && unit < glUnits {
				t = pixRing[uint32(fr[fc.ctx])&(pixRingN-1)].cubes[unit]
			}
			c := sampleCube(t, coord[0], coord[1], coord[2])
			copy(out, c[:])
		}
	}
	pp.native = nativeFrag(pp, p.fsh)
	return pp
}

// pixRing holds the pixProgs of recent draws by id (a frame's ctx slot);
// more than a queue holds at once (it is drawn at 8192 triangles).
const pixRingN = 1 << 14

var (
	pixRing [pixRingN]*pixProg
	pixNext atomic.Uint32
)

// lookup samples unit u's texture for the shader.
func (pp *pixProg) lookup(unit int, coord []float32, out []float32) {
	if pp.memoOn {
		copy(out, pp.texel[:])
		return
	}
	var du *drawUnit
	if unit >= 0 && unit < glUnits {
		du = pp.tex[unit]
	}
	if du == nil {
		out[0], out[1], out[2], out[3] = 0, 0, 0, 1
		return
	}
	c := du.sample(coord[0], coord[1])
	copy(out, c[:])
}

// run runs the shader on a frame.
func (pp *pixProg) run(fr []float32) bool {
	if pp.native != nil {
		return pp.native(fr)
	}
	return pp.fc.Run(fr)
}

// rasterPixel draws a triangle (window coordinates already worked out by
// raster) running the shader at each pixel.
func (d *drawState) rasterPixel(vs [3]*glVert, minx, miny, maxx, maxy int, ex, ey, ec [3]float32, tl [3]bool, inv float32, sz, iw [3]float32, persp bool) {
	pp := d.pix
	nv := pp.nv
	if pixDebug != nil {
		pixDebug[pp.sh] += (maxx - minx) * (maxy - miny) / 2
	}
	// varyings over w at each corner
	planes := make([][3]float32, nv)
	for i, v := range vs {
		f := float32(1)
		if persp {
			f = iw[i]
		}
		for k := 0; k < nv && k < len(v.vary); k++ {
			planes[k][i] = v.vary[k] * f
		}
	}
	fr := pp.fr
	cw := d.col.w
	pix := d.col.pix
	// the memo: when every varying but the texture coordinates is the
	// same at the three corners
	var du *drawUnit
	flat := pp.tcAt >= 0
	if flat {
		for k := 0; k < nv && flat; k++ {
			if k >= pp.tcAt && k < pp.tcAt+2 {
				continue
			}
			a, b, c := vs[0].vary[k], vs[1].vary[k], vs[2].vary[k]
			flat = a == b && b == c
		}
		du = pp.unit(pp.texUnit)
		flat = flat && du != nil
	}
	if flat {
		same := len(pp.memoKey) == nv
		for k := 0; k < nv && same; k++ {
			if (k < pp.tcAt || k >= pp.tcAt+2) && pp.memoKey[k] != vs[0].vary[k] {
				same = false
			}
		}
		if !same || pp.memo == nil {
			pp.memo = map[uint32][4]float32{}
			pp.gen = memoGen.Add(1)
			pp.memoKey = append(pp.memoKey[:0], vs[0].vary...)
		}
		// the other varyings, once, in this triangle's own frame
		fr = slices.Clone(fr)
		k := 0
		for _, v := range pp.vary {
			for j := 0; j < v[1]; j++ {
				fr[v[0]+j] = vs[0].vary[k]
				k++
			}
		}
	}
	memo := pp.memo
	gen := pp.gen
	rows := func(ya, yb int) {
		fr := append([]float32(nil), fr...) // each worker its own frame
		var local *memoCache
		if flat {
			local = memoCaches.Get().(*memoCache)
			defer memoCaches.Put(local)
		}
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
				z := sz[0] + b1*(sz[1]-sz[0]) + b2*(sz[2]-sz[0])
				pi := y*cw + x
				if !d.testDepthStencil(pi, z) {
					continue
				}
				w := float32(1)
				if persp {
					w = 1 / (b0*iw[0] + b1*iw[1] + b2*iw[2])
				}
				o := pp.out
				if flat {
					s := (b0*planes[pp.tcAt][0] + b1*planes[pp.tcAt][1] + b2*planes[pp.tcAt][2]) * w
					t := (b0*planes[pp.tcAt+1][0] + b1*planes[pp.tcAt+1][1] + b2*planes[pp.tcAt+1][2]) * w
					texel := du.sample(s, t)
					key := uint32(clamp8(texel[0]*255)) | uint32(clamp8(texel[1]*255))<<8 | uint32(clamp8(texel[2]*255))<<16 | uint32(clamp8(texel[3]*255))<<24
					// each worker's own copy first; the shared memo, and the
					// shader, one worker at a time
					slot := &local[(key*2654435761)>>21]
					out, ok := slot.out, slot.key == key && slot.gen == gen
					if !ok {
						pp.mu.Lock()
						out, ok = memo[key]
						if !ok {
							pp.texel = texel
							pp.memoOn = true
							fr[o], fr[o+1], fr[o+2], fr[o+3] = 0, 0, 0, 0
							if pp.fc.Run(fr) {
								out = [4]float32{fr[o], fr[o+1], fr[o+2], fr[o+3]}
							} else {
								out = [4]float32{-1, -1, -1, -1} // discarded
							}
							pp.memoOn = false
							if len(memo) < 1<<16 {
								memo[key] = out
							}
						}
						pp.mu.Unlock()
						slot.key, slot.gen, slot.out = key, gen, out
					}
					if out[3] < 0 && out[0] < 0 {
						continue
					}
					if !d.fragment(pix[pi*4:pi*4+4], out) {
						continue
					}
					if d.dep != nil && d.dMask && d.depthTest {
						d.dep[pi] = z
					}
					d.stencilPassed(pi)
					continue
				}
				k := 0
				for _, v := range pp.vary {
					for j := 0; j < v[1]; j++ {
						pl := &planes[k]
						fr[v[0]+j] = (b0*pl[0] + b1*pl[1] + b2*pl[2]) * w
						k++
					}
				}
				fr[o], fr[o+1], fr[o+2], fr[o+3] = 0, 0, 0, 0
				if !pp.run(fr) {
					continue // discarded
				}
				out := [4]float32{fr[o], fr[o+1], fr[o+2], fr[o+3]}
				if !d.fragment(pix[pi*4:pi*4+4], out) {
					continue
				}
				if d.dep != nil && d.dMask && d.depthTest {
					d.dep[pi] = z
				}
				d.stencilPassed(pi)
			}
		}
	}
	// rows write disjoint pixels: shared out between CPUs
	d.emit(miny, maxy, (maxx-minx)*(maxy-miny), rows)
}

// sampleCube samples cube map t in direction (x, y, z), as GL picks the
// face (the major axis) and the place on it; black where there is none.
func sampleCube(t *glTex, x, y, z float32) [4]float32 {
	if t == nil || t.faces == nil {
		return [4]float32{0, 0, 0, 1}
	}
	ax, ay, az := abs32(x), abs32(y), abs32(z)
	var face int
	var sc, tc, ma float32
	switch {
	case ax >= ay && ax >= az:
		ma = ax
		if x >= 0 {
			face, sc, tc = 0, -z, -y
		} else {
			face, sc, tc = 1, z, -y
		}
	case ay >= az:
		ma = ay
		if y >= 0 {
			face, sc, tc = 2, x, z
		} else {
			face, sc, tc = 3, x, -z
		}
	default:
		ma = az
		if z >= 0 {
			face, sc, tc = 4, x, -y
		} else {
			face, sc, tc = 5, -x, -y
		}
	}
	f := t.faces[face]
	if f == nil || ma == 0 || f.w == 0 || len(f.pix) < f.w*f.h*4 {
		return [4]float32{0, 0, 0, 1}
	}
	u := drawUnit{t: f, near: t.magF == 0x2600}
	return u.sample((sc/ma+1)/2, (tc/ma+1)/2)
}
