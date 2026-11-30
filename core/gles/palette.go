package gles

// Matrix palette (OES_matrix_palette): each vertex is placed by a weighted
// sum of up to four "palette" matrices chosen per vertex, which is how
// skinned characters are animated (Pet Pals 2 uses it for its animals).
//
// Like the framebuffer bookkeeping this lives outside the GL struct, so save
// states from earlier versions still load. Palette matrices are not saved;
// games load them again before every skinned draw.

const (
	paletteCap     = 0x8840 // glEnable and glMatrixMode value
	maxPalette     = 32
	matrixIndexArr = 0x8844
	weightArr      = 0x86AD
	maxVertexUnits = 4
)

type palExt struct {
	mode   bool // glMatrixMode(GL_MATRIX_PALETTE_OES) is current
	cur    int
	pal    [maxPalette]mat
	mi, wt array
}

var palExts = map[*GL]*palExt{}

func (g *GL) palExt() *palExt {
	e := palExts[g]
	if e == nil {
		e = &palExt{mi: array{size: 1, typ: 0x1401}, wt: array{size: 1, typ: 0x1406}}
		for i := range e.pal {
			e.pal[i] = ident()
		}
		palExts[g] = e
	}
	return e
}

// paletteCall handles the matrix palette functions.
func (g *GL) paletteCall(name string, c *call) (uint32, bool) {
	a0, a1, a2, a3 := c.a[0], c.a[1], c.a[2], c.a[3]
	switch name {
	case "glCurrentPaletteMatrixOES":
		if a0 < maxPalette {
			g.palExt().cur = int(a0)
		}
	case "glLoadPaletteFromModelViewMatrixOES":
		e := g.palExt()
		e.pal[e.cur] = g.stacks[0][len(g.stacks[0])-1]
	case "glMatrixIndexPointerOES":
		e := g.palExt()
		e.mi = array{on: e.mi.on, size: int(a0), typ: a1, stride: a2, ptr: a3, buf: g.arrBuf}
	case "glWeightPointerOES":
		e := g.palExt()
		e.wt = array{on: e.wt.on, size: int(a0), typ: a1, stride: a2, ptr: a3, buf: g.arrBuf}
	default:
		return 0, false
	}
	return 0, true
}

// paletteMatrix is the matrix that matrix calls change while the palette is
// the current matrix mode, or nil.
func (g *GL) paletteMatrix() *mat {
	if e := palExts[g]; e != nil && e.mode {
		return &e.pal[e.cur]
	}
	return nil
}

// skinned reports whether draws should use the palette, and if so returns a
// function giving vertex ix's eye-space position and (for lighting) the
// weighted normal matrix.
func (g *GL) skinned(c *call) func(ix int, p [4]float32, n *[3]float32) [4]float32 {
	e := palExts[g]
	if e == nil || !g.caps[paletteCap] || !e.mi.on || !e.wt.on {
		return nil
	}
	n := e.mi.size
	if e.wt.size < n {
		n = e.wt.size
	}
	if n > maxVertexUnits {
		n = maxVertexUnits
	}
	return func(ix int, p [4]float32, nrm *[3]float32) [4]float32 {
		mi := g.fetch(c, &e.mi, ix, n, [4]float32{})
		wt := g.fetch(c, &e.wt, ix, n, [4]float32{})
		var out [4]float32
		var nout [3]float32
		for k := 0; k < n; k++ {
			i := int(mi[k])
			if i < 0 || i >= maxPalette || wt[k] == 0 {
				continue
			}
			x, y, z, w := e.pal[i].apply(p[0], p[1], p[2], p[3])
			out[0] += wt[k] * x
			out[1] += wt[k] * y
			out[2] += wt[k] * z
			out[3] += wt[k] * w
			if nrm != nil {
				nx, ny, nz, _ := e.pal[i].apply(nrm[0], nrm[1], nrm[2], 0)
				nout[0] += wt[k] * nx
				nout[1] += wt[k] * ny
				nout[2] += wt[k] * nz
			}
		}
		if nrm != nil {
			*nrm = nout
		}
		return out
	}
}
