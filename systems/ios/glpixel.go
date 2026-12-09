package ios

// Fragment shaders run at every pixel. Most shaders reduce to texel ×
// colour terms (gles2.go) or are run at the corners (perVert); the rest —
// signed-distance text (TextMeshPro), alpha cut-outs, two textures at
// different places — run in their compiled form (glslc.go) per pixel,
// with the varyings interpolated across the triangle and real texture
// lookups.

// pixProg is a fragment shader run per pixel for one draw.
type pixProg struct {
	fc   *glslProg
	fr   []float32
	vary [][2]int // per varying: frame offset, components (packed in glVert.vary in this order)
	nv   int      // floats in glVert.vary
	out  int      // gl_FragColor's offset
	tex  map[int]*drawUnit
	g    *glCtx
}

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

func newPixProg(g *glCtx, p *glProgram) *pixProg {
	fc := p.fc
	pp := &pixProg{fc: fc, fr: p.ffr, tex: map[int]*drawUnit{}, g: g, out: fc.globals["gl_FragColor"].off}
	for _, gv := range p.fsh.globals {
		if gv.qual != "varying" {
			continue
		}
		n := glslSize(gv.typ)
		pp.vary = append(pp.vary, [2]int{fc.globals[gv.name].off, n})
		pp.nv += n
	}
	fc.tex = func(unit int, coord []float32, out []float32) {
		du := pp.unit(unit)
		if du == nil {
			out[0], out[1], out[2], out[3] = 0, 0, 0, 1
			return
		}
		c := du.sample(coord[0], coord[1])
		copy(out, c[:])
	}
	return pp
}

// rasterPixel draws a triangle (window coordinates already worked out by
// raster) running the shader at each pixel.
func (d *drawState) rasterPixel(vs [3]*glVert, minx, miny, maxx, maxy int, ex, ey, ec [3]float32, tl [3]bool, inv float32, sz, iw [3]float32, persp bool) {
	pp := d.pix
	nv := pp.nv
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
	for y := miny; y < maxy; y++ {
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
			k := 0
			for _, v := range pp.vary {
				for j := 0; j < v[1]; j++ {
					pl := &planes[k]
					fr[v[0]+j] = (b0*pl[0] + b1*pl[1] + b2*pl[2]) * w
					k++
				}
			}
			o := pp.out
			fr[o], fr[o+1], fr[o+2], fr[o+3] = 0, 0, 0, 0
			if !pp.fc.Run(fr) {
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
