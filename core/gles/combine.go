package gles

// Texture environment beyond the mode: GL_COMBINE (the programmable
// combiner of OpenGL ES 1.1) and the constant colour that it and GL_BLEND
// use. Kept beside the GL, like culling, so its layout and save states stay
// the same; a draw handed to the second core takes a copy. Until 17 Dec
// 2026 both modes were drawn as GL_MODULATE and glTexEnvfv was ignored
// (Clam Prix tints its racers with combine and a constant colour).

type combineState struct {
	color            [4]float32 // GL_TEXTURE_ENV_COLOR
	rgbFn, aFn       uint32     // GL_COMBINE_RGB, GL_COMBINE_ALPHA
	srcRGB, srcA     [3]uint32  // GL_SRCn_RGB, GL_SRCn_ALPHA
	opRGB, opA       [3]uint32  // GL_OPERANDn_RGB, GL_OPERANDn_ALPHA
	scaleRGB, scaleA float32    // GL_RGB_SCALE, GL_ALPHA_SCALE
}

var combineDefaults = combineState{
	rgbFn: 0x2100, aFn: 0x2100,
	srcRGB: [3]uint32{0x1702, 0x8578, 0x8576}, srcA: [3]uint32{0x1702, 0x8578, 0x8576},
	opRGB: [3]uint32{0x300, 0x300, 0x302}, opA: [3]uint32{0x302, 0x302, 0x302},
	scaleRGB: 1, scaleA: 1,
}

var combines = map[*GL]*combineState{}

func combineOf(g *GL) *combineState {
	c := combines[g]
	if c == nil {
		d := combineDefaults
		c = &d
		combines[g] = c
	}
	return c
}

// combineSettings are g's settings (the defaults if never set), without
// adding an entry.
func (g *GL) combineSettings() *combineState {
	if q := g.aq; q != nil && q.snap {
		return &q.comb
	}
	if c := combines[g]; c != nil {
		return c
	}
	return &combineDefaults
}

// texEnvParam sets one texture-environment value other than the mode;
// v is the value as a float (an enum's number for enums).
func (g *GL) texEnvParam(pname uint32, v float32) {
	c := combineOf(g)
	e := uint32(v)
	switch {
	case pname == 0x8571:
		c.rgbFn = e
	case pname == 0x8572:
		c.aFn = e
	case pname == 0x8573:
		c.scaleRGB = v
	case pname == 0x0D1C:
		c.scaleA = v
	case pname >= 0x8580 && pname <= 0x8582:
		c.srcRGB[pname-0x8580] = e
	case pname >= 0x8588 && pname <= 0x858A:
		c.srcA[pname-0x8588] = e
	case pname >= 0x8590 && pname <= 0x8592:
		c.opRGB[pname-0x8590] = e
	case pname >= 0x8598 && pname <= 0x859A:
		c.opA[pname-0x8598] = e
	}
}

// texEnvVector handles glTexEnv{f,x,i}v: kind is 'f', 'x' or 'i'.
func (g *GL) texEnvVector(c *call, kind byte, pname, ptr uint32) {
	val := func(i int) float32 {
		w := c.u32(ptr + uint32(i)*4)
		switch kind {
		case 'f':
			return fl(w)
		case 'x':
			return fx(w)
		}
		return float32(int32(w))
	}
	switch pname {
	case 0x2201: // GL_TEXTURE_ENV_COLOR
		var col [4]float32
		for i := range col {
			v := val(i)
			if kind == 'i' { // integers span the whole range
				v = float32(float64(int32(c.u32(ptr+uint32(i)*4))) / 2147483647)
			}
			col[i] = clamp8(v)
		}
		if !c.bad {
			combineOf(g).color = col
		}
	case 0x2200:
		g.setTexEnvMode(uint32(val(0)))
	default:
		if v := val(0); !c.bad {
			g.texEnvParam(pname, v)
		}
	}
}

func (g *GL) setTexEnvMode(v uint32) {
	switch v {
	case 0x2100, 0x1E01, 0x2101, 0x0BE2, 0x0104, 0x8570:
		g.texEnv = v
	} // anything else is an error on the real driver and changes nothing
}

// combineArg is one argument of the combiner.
func combineArg(src, op uint32, prim, tc *[4]float32, k *[4]float32, alpha bool) [3]float32 {
	var s *[4]float32
	switch src {
	case 0x1702, 0x84C0: // texture, texture unit 0
		s = tc
	case 0x8576: // constant
		s = k
	default: // primary colour, previous (unit 0: the same)
		s = prim
	}
	var r [3]float32
	switch op {
	case 0x300: // SRC_COLOR
		if alpha {
			r = [3]float32{s[3], s[3], s[3]}
		} else {
			r = [3]float32{s[0], s[1], s[2]}
		}
	case 0x301: // ONE_MINUS_SRC_COLOR
		if alpha {
			r = [3]float32{1 - s[3], 1 - s[3], 1 - s[3]}
		} else {
			r = [3]float32{1 - s[0], 1 - s[1], 1 - s[2]}
		}
	case 0x303: // ONE_MINUS_SRC_ALPHA
		r = [3]float32{1 - s[3], 1 - s[3], 1 - s[3]}
	default: // SRC_ALPHA
		r = [3]float32{s[3], s[3], s[3]}
	}
	return r
}

func combineFn(fn uint32, a, b, c [3]float32, n int) [3]float32 {
	var r [3]float32
	for i := 0; i < n; i++ {
		switch fn {
		case 0x1E01: // replace
			r[i] = a[i]
		case 0x0104: // add
			r[i] = a[i] + b[i]
		case 0x8574: // add signed
			r[i] = a[i] + b[i] - 0.5
		case 0x8575: // interpolate
			r[i] = a[i]*c[i] + b[i]*(1-c[i])
		case 0x84E7: // subtract
			r[i] = a[i] - b[i]
		case 0x86AE, 0x86AF: // dot3
			d := 4 * ((a[0]-0.5)*(b[0]-0.5) + (a[1]-0.5)*(b[1]-0.5) + (a[2]-0.5)*(b[2]-0.5))
			return [3]float32{d, d, d}
		default: // modulate
			r[i] = a[i] * b[i]
		}
	}
	return r
}

// texEnvApply works out a fragment's colour from its primary colour and
// texel by the texture environment.
func (g *GL) texEnvApply(prim, tc [4]float32) [4]float32 {
	switch g.texEnv {
	case 0x1E01: // replace
		return tc
	case 0x2101: // decal
		for i := 0; i < 3; i++ {
			prim[i] = prim[i]*(1-tc[3]) + tc[i]*tc[3]
		}
		return prim
	case 0x0104: // add
		for i := 0; i < 3; i++ {
			prim[i] += tc[i]
		}
		prim[3] *= tc[3]
		return prim
	case 0x0BE2: // blend with the constant colour
		k := g.combineSettings().color
		for i := 0; i < 3; i++ {
			prim[i] = prim[i]*(1-tc[i]) + k[i]*tc[i]
		}
		prim[3] *= tc[3]
		return prim
	case 0x8570:
		cs := g.combineSettings()
		k := cs.color
		var arg [3][3]float32
		for i := range arg {
			arg[i] = combineArg(cs.srcRGB[i], cs.opRGB[i], &prim, &tc, &k, false)
		}
		rgb := combineFn(cs.rgbFn, arg[0], arg[1], arg[2], 3)
		var out [4]float32
		for i := 0; i < 3; i++ {
			out[i] = clamp8(rgb[i] * cs.scaleRGB)
		}
		if cs.rgbFn == 0x86AF { // DOT3_RGBA: alpha too
			out[3] = out[0]
			return out
		}
		for i := range arg {
			arg[i] = combineArg(cs.srcA[i], cs.opA[i], &prim, &tc, &k, true)
		}
		a := combineFn(cs.aFn, arg[0], arg[1], arg[2], 1)
		out[3] = clamp8(a[0] * cs.scaleA)
		return out
	}
	for i := 0; i < 4; i++ { // modulate
		prim[i] *= tc[i]
	}
	return prim
}

// setParam sets a texture's filter or wrap mode. Values the GL does not
// have are errors that change nothing (before 17 Dec 2026 any value but
// GL_LINEAR turned filtering off: Clam Prix, putting back a filter it had
// failed to read, made its whole track blocky).
func (t *texture) setParam(pname, v uint32) {
	switch pname {
	case 0x2800: // magnification
		switch v {
		case 0x2600, 0x2601:
			t.linear = v == 0x2601
		}
	case 0x2802, 0x2803: // wrap S, T
		switch v {
		case 0x2901, 0x812F, 0x2900: // repeat, clamp to edge, clamp
			if pname == 0x2802 {
				t.clampS = v != 0x2901
			} else {
				t.clampT = v != 0x2901
			}
		}
	}
}

// param is what glGetTexParameter reads back.
func (t *texture) param(pname uint32) (uint32, bool) {
	wrap := func(clamp bool) uint32 {
		if clamp {
			return 0x812F
		}
		return 0x2901
	}
	switch pname {
	case 0x2800, 0x2801: // magnification, minification (kept as one)
		if t.linear {
			return 0x2601, true
		}
		return 0x2600, true
	case 0x2802:
		return wrap(t.clampS), true
	case 0x2803:
		return wrap(t.clampT), true
	case 0x8191: // generate mipmap
		return 0, true
	}
	return 0, false
}
