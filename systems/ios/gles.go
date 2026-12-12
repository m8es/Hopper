package ios

import (
	"math"
)

// OpenGL ES 1.1, drawn in software, and the EAGL classes that put its
// renderbuffers on screen.
//
// Surfaces (textures, renderbuffers) store rows bottom-up, as GL
// addresses them: row 0 is t=0 / window y=0. Colors are kept as GL keeps
// them (not premultiplied unless the app premultiplies).

const (
	glTEXTURE_2D       = 0x0DE1
	glTEXTURE_EXTERNAL = 0x8D65 // GL_TEXTURE_EXTERNAL_OES: Android's video and camera pictures, drawn as 2D textures
	glBLEND            = 0x0BE2
	glALPHA_TEST       = 0x0BC0
	glDEPTH_TEST       = 0x0B71
	glCULL_FACE        = 0x0B44
	glSCISSOR_TEST     = 0x0C11
	glVERTEX_ARRAY     = 0x8074
	glNORMAL_ARRAY     = 0x8075
	glCOLOR_ARRAY      = 0x8076
	glTEXCOORD_ARRAY   = 0x8078
	glARRAY_BUFFER     = 0x8892
	glELEMENT_BUFFER   = 0x8893
	glFLOAT            = 0x1406
	glFIXED            = 0x140C
	glUNSIGNED_BYTE    = 0x1401
	glBYTE             = 0x1400
	glSHORT            = 0x1402
	glUNSIGNED_SHORT   = 0x1403
	glUNSIGNED_INT     = 0x1405
	glMODELVIEW        = 0x1700
	glPROJECTION       = 0x1701
	glTEXTURE          = 0x1702
	glCOLOR_ATTACHMENT = 0x8CE0
	glDEPTH_ATTACHMENT = 0x8D00
)

type glSurface struct {
	w, h int
	pix  []byte // RGBA, rows bottom-up
}

type glTex struct {
	glSurface
	faces              *[6]*glTex // a cube map's faces (+X, -X, +Y, -Y, +Z, -Z)
	format             uint32     // base format: ALPHA, LUMINANCE, ...
	minF, magF         uint32
	wrapS, wrapT       uint32
	pendingCompression bool
}

type glRB struct {
	glSurface
	depth []float32
	sten  []uint8 // stencil, for a format that has it
	isDep bool
	layer uint32 // the CAEAGLLayer it was given by renderbufferStorage:fromDrawable:
}

type glBuf struct {
	addr, size uint32
}

type glFBO struct {
	color, depth uint32 // renderbuffer names
	colorTex     uint32 // or a texture
	stencil      uint32 // the stencil's renderbuffer, when not the depth one
}

type glShare struct {
	tex                      map[uint32]*glTex
	buf                      map[uint32]*glBuf
	rb                       map[uint32]*glRB
	nextTex, nextBuf, nextRB uint32
	nextShader, nextProgram  uint32
}

type glPointer struct {
	size   int
	typ    uint32
	stride uint32
	ptr    uint32 // guest address, or offset into buffer
	buffer uint32
}

type texEnv struct {
	mode             uint32
	color            [4]float32
	combRGB, combA   uint32
	srcRGB, srcA     [3]uint32
	opRGB, opA       [3]uint32
	scaleRGB, scaleA float32
}

// glUnits is how many texture units a context has (GL ES 2 shaders use
// more than the two of GL ES 1).
const glUnits = 8

type glCtx struct {
	obj   uint32
	api   uint32
	share *glShare
	// state
	enabled    map[uint32]bool
	texOn      [glUnits]bool // GL ES 1 uses the first two
	texBound   [glUnits]uint32
	texCube    [glUnits]uint32 // TEXTURE_CUBE_MAP bindings
	env        [glUnits]texEnv
	active     int
	clientAct  int
	arrays     map[uint32]bool
	texArr     [2]bool
	vtx, col   glPointer
	nrm        glPointer
	tc         [2]glPointer
	arrayBuf   uint32
	elemBuf    uint32
	fbos       map[uint32]*glFBO
	nextFBO    uint32
	drawFBO    uint32
	readFBO    uint32
	boundRB    uint32
	clearCol   [4]float32
	clearDepth float32
	viewport   [4]int32
	scissor    [4]int32
	color      [4]float32
	blendSrc   uint32
	blendDst   uint32
	blendSrcA  uint32
	blendDstA  uint32
	alphaFunc  uint32
	alphaRef   float32
	depthFunc  uint32
	depthMask  bool
	st         stencilState
	colorMask  [4]bool
	cullFace   uint32
	frontFace  uint32
	matMode    uint32
	mv, proj   [][16]float32
	texMat     [glUnits][][16]float32
	combined   *glTex // scratch for shaders that sample several units
	unpack     int
	pack       int
	pointSize  float32
	err        uint32
	prog       uint32 // ES 2: the program in use
	attr       [16]glAttrib
	vao        uint32               // the vertex array object bound
	vaos       map[uint32]*vaoState // the state of the others (0: the default)
}

// vaoState is what a vertex array object holds.
type vaoState struct {
	attr          [16]glAttrib
	elemBuf       uint32
	arrays        map[uint32]bool
	texArr        [2]bool
	vtx, col, nrm glPointer
	tc            [2]glPointer
}

func (g *glCtx) saveVAO() *vaoState {
	st := &vaoState{attr: g.attr, elemBuf: g.elemBuf, texArr: g.texArr, vtx: g.vtx, col: g.col, nrm: g.nrm, tc: g.tc,
		arrays: map[uint32]bool{}}
	for k, v := range g.arrays {
		st.arrays[k] = v
	}
	return st
}

func (g *glCtx) loadVAO(st *vaoState) {
	if st == nil {
		st = &vaoState{}
	}
	for i := range g.attr {
		cur := g.attr[i].cur
		g.attr[i] = st.attr[i]
		g.attr[i].cur = cur
	}
	g.elemBuf, g.texArr, g.vtx, g.col, g.nrm, g.tc = st.elemBuf, st.texArr, st.vtx, st.col, st.nrm, st.tc
	g.arrays = map[uint32]bool{}
	for k, v := range st.arrays {
		g.arrays[k] = v
	}
}

func newGLCtx(obj, api uint32, share *glShare) *glCtx {
	if share == nil {
		share = &glShare{tex: map[uint32]*glTex{}, buf: map[uint32]*glBuf{}, rb: map[uint32]*glRB{}}
	}
	c := &glCtx{obj: obj, api: api, share: share, enabled: map[uint32]bool{0x0BD0: true}, arrays: map[uint32]bool{},
		fbos: map[uint32]*glFBO{}, clearDepth: 1, color: [4]float32{1, 1, 1, 1}, blendSrc: 1, blendDst: 0, blendSrcA: 1, blendDstA: 0,
		alphaFunc: 0x0207, depthFunc: 0x0201, depthMask: true, colorMask: [4]bool{true, true, true, true}, cullFace: 0x0405,
		frontFace: 0x0901, matMode: glMODELVIEW, unpack: 4, pack: 4, pointSize: 1, st: defaultStencil()}
	c.mv = [][16]float32{ident16()}
	c.proj = [][16]float32{ident16()}
	for i := range c.texMat {
		c.texMat[i] = [][16]float32{ident16()}
		c.env[i] = texEnv{mode: 0x2100, combRGB: 0x2100, combA: 0x2100, srcRGB: [3]uint32{0x1702, 0x8578, 0x8576},
			srcA: [3]uint32{0x1702, 0x8578, 0x8576}, opRGB: [3]uint32{0x300, 0x300, 0x302}, opA: [3]uint32{0x302, 0x302, 0x302}, scaleRGB: 1, scaleA: 1}
	}
	return c
}

func (c *glCtx) matrix() *[16]float32 {
	switch c.matMode {
	case glPROJECTION:
		return &c.proj[len(c.proj)-1]
	case glTEXTURE:
		s := c.texMat[c.active]
		return &s[len(s)-1]
	}
	return &c.mv[len(c.mv)-1]
}

func matMul(a, b *[16]float32) [16]float32 {
	var r [16]float32
	for col := 0; col < 4; col++ {
		for row := 0; row < 4; row++ {
			var s float32
			for k := 0; k < 4; k++ {
				s += a[k*4+row] * b[col*4+k]
			}
			r[col*4+row] = s
		}
	}
	return r
}

func (c *glCtx) mult(b [16]float32) {
	p := c.matrix()
	*p = matMul(p, &b)
}

// target returns the color surface and depth buffer being drawn to.
func (c *glCtx) target(fbo uint32) (*glSurface, []float32) {
	f := c.fbos[fbo]
	if f == nil {
		return nil, nil
	}
	var col *glSurface
	if f.colorTex != 0 {
		if t := c.share.tex[f.colorTex]; t != nil {
			col = &t.glSurface
		}
	} else if rb := c.share.rb[f.color]; rb != nil {
		col = &rb.glSurface
	}
	var dep []float32
	if rb := c.share.rb[f.depth]; rb != nil && col != nil && len(rb.depth) == col.w*col.h {
		dep = rb.depth
	}
	return col, dep
}

func init() { extraRegistrations = append(extraRegistrations, registerGL) }

const (
	glTEXTURE_CUBE_MAP = 0x8513
	glCUBE_FACE0       = 0x8515 // TEXTURE_CUBE_MAP_POSITIVE_X; the others follow
)

func registerGL(m *Machine) {
	o := m.objc
	m.rq = &rasterQueue{}
	reg := m.Register
	var cur *glCtx
	c := func() *glCtx {
		if cur == nil {
			cur = newGLCtx(0, 1, nil) // calls with no context do nothing visible
		}
		return cur
	}
	both := func(name string, fn HostFunc) {
		reg("_"+name, fn)
		reg("_"+name+"OES", fn)
	}
	m.glSetCurrent = func(g *glCtx) { cur = g }
	m.glTexImage = func(name uint32, rgba []byte, w, h int) {
		g := c()
		t := g.share.tex[name]
		if t == nil {
			t = &glTex{minF: 0x2601, magF: 0x2601, wrapS: 0x812F, wrapT: 0x812F}
			g.share.tex[name] = t
		}
		t.w, t.h, t.format, t.pix = w, h, 0x1908, rgba // a new slice: queued draws keep the old one
	}
	// ---- EAGL ----
	ctxCls := o.defineHost("EAGLContext", "NSObject", 4)
	sg := o.defineHost("EAGLSharegroup", "NSObject", 4)
	ctxOf := func(p uint32) *glCtx { g, _ := o.state[p].(*glCtx); return g }
	ctxCls.inst["initWithAPI:"] = func(m *Machine, self, sel uint32) {
		api := m.Arg(2)
		var share *glShare
		if sel != 0 && o.selName(sel) == "initWithAPI:sharegroup:" && m.Arg(3) != 0 {
			share, _ = o.state[m.Arg(3)].(*glShare)
		}
		if api < 1 || api > 3 {
			o.release(self)
			m.Ret(0)
			return
		}
		g := newGLCtx(self, api, share)
		o.state[self] = g
		m.Ret(self)
	}
	ctxCls.inst["initWithAPI:sharegroup:"] = ctxCls.inst["initWithAPI:"]
	ctxCls.inst["API"] = func(m *Machine, self, sel uint32) {
		if g := ctxOf(self); g != nil {
			m.Ret(g.api)
			return
		}
		m.Ret(1)
	}
	ctxCls.inst["sharegroup"] = func(m *Machine, self, sel uint32) {
		g := ctxOf(self)
		if g == nil {
			m.Ret(0)
			return
		}
		p := o.alloc(sg.cls)
		o.state[p] = g.share
		m.Ret(o.autorelease(p))
	}
	ctxCls.inst["setMultiThreaded:"] = func(m *Machine, self, sel uint32) {}
	ctxCls.inst["isMultiThreaded"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	ctxCls.inst["setDebugLabel:"] = func(m *Machine, self, sel uint32) {}
	var curObj uint32
	ctxCls.class["setCurrentContext:"] = func(m *Machine, self, sel uint32) {
		p := m.Arg(2)
		o.retain(p)
		o.release(curObj)
		curObj = p
		cur = ctxOf(p)
		m.Ret(1)
	}
	ctxCls.class["currentContext"] = func(m *Machine, self, sel uint32) { m.Ret(curObj) }
	ctxCls.inst["renderbufferStorage:fromDrawable:"] = func(m *Machine, self, sel uint32) {
		g := ctxOf(self)
		if g == nil {
			m.Ret(0)
			return
		}
		rb := g.share.rb[g.boundRB]
		if rb == nil {
			m.Ret(0)
			return
		}
		l := o.layerOf(m.Arg(3))
		w, h := int(l.bounds.W+0.5), int(l.bounds.H+0.5)
		if w <= 0 || h <= 0 {
			w, h = 1, 1
		}
		rb.w, rb.h = w, h
		rb.pix = make([]byte, w*h*4)
		rb.isDep = false
		rb.layer = m.Arg(3)
		m.Ret(1)
	}
	ctxCls.inst["presentRenderbuffer:"] = func(m *Machine, self, sel uint32) {
		m.rq.flush()
		g := ctxOf(self)
		if g == nil {
			m.Ret(0)
			return
		}
		rb := g.share.rb[g.boundRB]
		if rb == nil || rb.layer == 0 {
			m.Ret(0)
			return
		}
		l := o.layerOf(rb.layer)
		bm := l.glImage
		if bm == nil || bm.w != rb.w || bm.h != rb.h {
			bm = newBitmap(rb.w, rb.h)
			l.glImage = bm
		}
		row := rb.w * 4
		keepAlpha := l.notOpaque
		for y := 0; y < rb.h; y++ {
			src := rb.pix[y*row : y*row+row]
			dst := bm.pix[(rb.h-1-y)*row : (rb.h-y)*row]
			copy(dst, src)
			if !keepAlpha {
				for i := 3; i < row; i += 4 {
					dst[i] = 255
				}
			}
		}
		m.Ret(1)
	}
	eaglLayer := o.hosts["CAEAGLLayer"]
	eaglLayer.inst["drawableProperties"] = func(m *Machine, self, sel uint32) { m.Ret(0) }

	// ---- state ----
	reg("_glGetError", func(m *Machine) { g := c(); m.Ret(g.err); g.err = 0 })
	reg("_glEnable", func(m *Machine) {
		g := c()
		if t := m.Arg(0); t == glTEXTURE_2D || t == glTEXTURE_EXTERNAL {
			g.texOn[g.active] = true
			return
		}
		g.enabled[m.Arg(0)] = true
	})
	reg("_glDisable", func(m *Machine) {
		g := c()
		if t := m.Arg(0); t == glTEXTURE_2D || t == glTEXTURE_EXTERNAL {
			g.texOn[g.active] = false
			return
		}
		g.enabled[m.Arg(0)] = false
	})
	reg("_glIsEnabled", func(m *Machine) {
		g := c()
		switch v := m.Arg(0); v {
		case glTEXTURE_2D, glTEXTURE_EXTERNAL:
			m.Ret(b2w(g.texOn[g.active]))
		case glTEXCOORD_ARRAY:
			m.Ret(b2w(g.texArr[g.clientAct]))
		case 0x8074, 0x8075, 0x8076: // the vertex, normal and colour arrays
			m.Ret(b2w(g.arrays[v]))
		default:
			m.Ret(b2w(g.enabled[v]))
		}
	})
	reg("_glEnableClientState", func(m *Machine) {
		g := c()
		if m.Arg(0) == glTEXCOORD_ARRAY {
			g.texArr[g.clientAct] = true
			return
		}
		g.arrays[m.Arg(0)] = true
	})
	reg("_glDisableClientState", func(m *Machine) {
		g := c()
		if m.Arg(0) == glTEXCOORD_ARRAY {
			g.texArr[g.clientAct] = false
			return
		}
		g.arrays[m.Arg(0)] = false
	})
	unit := func(v uint32) int {
		if v >= 0x84C0 && v < 0x84C2 {
			return int(v - 0x84C0)
		}
		return 0
	}
	reg("_glActiveTexture", func(m *Machine) {
		if v := m.Arg(0); v >= 0x84C0 && v < 0x84C0+glUnits {
			c().active = int(v - 0x84C0)
		} else {
			c().active = 0
		}
	})
	reg("_glClientActiveTexture", func(m *Machine) { c().clientAct = unit(m.Arg(0)) })
	reg("_glClearColor", func(m *Machine) {
		c().clearCol = [4]float32{m.ArgF(0), m.ArgF(1), m.ArgF(2), m.ArgF(3)}
	})
	reg("_glClearDepthf", func(m *Machine) { c().clearDepth = m.ArgF(0) })
	reg("_glViewport", func(m *Machine) {
		c().viewport = [4]int32{int32(m.Arg(0)), int32(m.Arg(1)), int32(m.Arg(2)), int32(m.Arg(3))}
	})
	reg("_glScissor", func(m *Machine) {
		c().scissor = [4]int32{int32(m.Arg(0)), int32(m.Arg(1)), int32(m.Arg(2)), int32(m.Arg(3))}
	})
	reg("_glColor4f", func(m *Machine) { c().color = [4]float32{m.ArgF(0), m.ArgF(1), m.ArgF(2), m.ArgF(3)} })
	reg("_glColor4ub", func(m *Machine) {
		c().color = [4]float32{float32(m.Arg(0)&255) / 255, float32(m.Arg(1)&255) / 255, float32(m.Arg(2)&255) / 255, float32(m.Arg(3)&255) / 255}
	})
	reg("_glBlendFunc", func(m *Machine) {
		g := c()
		g.blendSrc, g.blendDst = m.Arg(0), m.Arg(1)
		g.blendSrcA, g.blendDstA = m.Arg(0), m.Arg(1)
	})
	reg("_glBlendFuncSeparate", func(m *Machine) {
		g := c()
		g.blendSrc, g.blendDst, g.blendSrcA, g.blendDstA = m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
	})
	reg("_glBlendFuncSeparateOES", m.importFn("_glBlendFuncSeparate"))
	reg("_glAlphaFunc", func(m *Machine) { g := c(); g.alphaFunc, g.alphaRef = m.Arg(0), m.ArgF(1) })
	reg("_glDepthFunc", func(m *Machine) { c().depthFunc = m.Arg(0) })
	reg("_glDepthMask", func(m *Machine) { c().depthMask = m.Arg(0)&255 != 0 })
	reg("_glColorMask", func(m *Machine) {
		c().colorMask = [4]bool{m.Arg(0)&255 != 0, m.Arg(1)&255 != 0, m.Arg(2)&255 != 0, m.Arg(3)&255 != 0}
	})
	reg("_glCullFace", func(m *Machine) { c().cullFace = m.Arg(0) })
	reg("_glFrontFace", func(m *Machine) { c().frontFace = m.Arg(0) })
	reg("_glPointSize", func(m *Machine) { c().pointSize = m.ArgF(0) })
	reg("_glPixelStorei", func(m *Machine) {
		g := c()
		switch m.Arg(0) {
		case 0x0CF5:
			g.unpack = max(int(m.Arg(1)), 1)
		case 0x0D05:
			g.pack = max(int(m.Arg(1)), 1)
		}
	})
	for _, n := range []string{"_glHint", "_glFinish", "_glFlush", "_glShadeModel", "_glLineWidth", "_glPolygonOffset",
		"_glFogf", "_glFogfv", "_glFogx", "_glLightModelf", "_glLightModelfv", "_glLightf", "_glLightfv", "_glMaterialf",
		"_glMaterialfv", "_glNormal3f", "_glDiscardFramebufferEXT", "_glBlendEquationSeparate", "_glBlendEquation", "_glBlendEquationOES",
		"_glDepthRangef", "_glSampleCoverage", "_glLogicOp", "_glClipPlanef", "_glPointParameterf", "_glPointParameterfv",
		"_glTexParameterfv", "_glTexParameteriv", "_glGetTexParameteriv", "_glPointSizePointerOES", "_glLightModelx", "_glFogxv"} {
		reg(n, func(m *Machine) {})
	}
	// ---- matrices ----
	reg("_glMatrixMode", func(m *Machine) { c().matMode = m.Arg(0) })
	reg("_glLoadIdentity", func(m *Machine) { *c().matrix() = ident16() })
	readMat := func(p uint32) [16]float32 {
		var r [16]float32
		for i := range r {
			r[i] = m.f32at(p + uint32(i)*4)
		}
		return r
	}
	reg("_glLoadMatrixf", func(m *Machine) { *c().matrix() = readMat(m.Arg(0)) })
	reg("_glMultMatrixf", func(m *Machine) { c().mult(readMat(m.Arg(0))) })
	reg("_glPushMatrix", func(m *Machine) {
		g := c()
		switch g.matMode {
		case glPROJECTION:
			g.proj = append(g.proj, g.proj[len(g.proj)-1])
		case glTEXTURE:
			s := g.texMat[g.active]
			g.texMat[g.active] = append(s, s[len(s)-1])
		default:
			g.mv = append(g.mv, g.mv[len(g.mv)-1])
		}
	})
	reg("_glPopMatrix", func(m *Machine) {
		g := c()
		switch g.matMode {
		case glPROJECTION:
			if len(g.proj) > 1 {
				g.proj = g.proj[:len(g.proj)-1]
			}
		case glTEXTURE:
			if s := g.texMat[g.active]; len(s) > 1 {
				g.texMat[g.active] = s[:len(s)-1]
			}
		default:
			if len(g.mv) > 1 {
				g.mv = g.mv[:len(g.mv)-1]
			}
		}
	})
	reg("_glOrthof", func(m *Machine) {
		l, r, b, t, n, f := m.ArgF(0), m.ArgF(1), m.ArgF(2), m.ArgF(3), m.ArgF(4), m.ArgF(5)
		c().mult([16]float32{2 / (r - l), 0, 0, 0, 0, 2 / (t - b), 0, 0, 0, 0, -2 / (f - n), 0,
			-(r + l) / (r - l), -(t + b) / (t - b), -(f + n) / (f - n), 1})
	})
	reg("_glFrustumf", func(m *Machine) {
		l, r, b, t, n, f := m.ArgF(0), m.ArgF(1), m.ArgF(2), m.ArgF(3), m.ArgF(4), m.ArgF(5)
		c().mult([16]float32{2 * n / (r - l), 0, 0, 0, 0, 2 * n / (t - b), 0, 0,
			(r + l) / (r - l), (t + b) / (t - b), -(f + n) / (f - n), -1, 0, 0, -2 * f * n / (f - n), 0})
	})
	reg("_glTranslatef", func(m *Machine) {
		x, y, z := m.ArgF(0), m.ArgF(1), m.ArgF(2)
		c().mult([16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, x, y, z, 1})
	})
	reg("_glScalef", func(m *Machine) {
		c().mult([16]float32{m.ArgF(0), 0, 0, 0, 0, m.ArgF(1), 0, 0, 0, 0, m.ArgF(2), 0, 0, 0, 0, 1})
	})
	reg("_glRotatef", func(m *Machine) {
		a := float64(m.ArgF(0)) * math.Pi / 180
		x, y, z := float64(m.ArgF(1)), float64(m.ArgF(2)), float64(m.ArgF(3))
		l := math.Sqrt(x*x + y*y + z*z)
		if l == 0 {
			return
		}
		x, y, z = x/l, y/l, z/l
		s, co := math.Sin(a), math.Cos(a)
		k := 1 - co
		f := func(v float64) float32 { return float32(v) }
		c().mult([16]float32{
			f(x*x*k + co), f(y*x*k + z*s), f(x*z*k - y*s), 0,
			f(x*y*k - z*s), f(y*y*k + co), f(y*z*k + x*s), 0,
			f(x*z*k + y*s), f(y*z*k - x*s), f(z*z*k + co), 0,
			0, 0, 0, 1})
	})
	// ---- queries ----
	strs := map[uint32]uint32{}
	glString := func(id uint32, s string) uint32 {
		if p, ok := strs[id]; ok {
			return p
		}
		p := m.newCString(s)
		strs[id] = p
		return p
	}
	reg("_glGetString", func(m *Machine) {
		g := c()
		switch m.Arg(0) {
		case 0x1F00:
			m.Ret(glString(0x1F00, "Imagination Technologies"))
		case 0x1F01:
			m.Ret(glString(0x1F01, "PowerVR SGX 535"))
		case 0x1F02:
			if g.api >= 2 {
				m.Ret(glString(0x1F02+0x100, "OpenGL ES 2.0 IMGSGX535-63.24"))
				return
			}
			m.Ret(glString(0x1F02, "OpenGL ES-CM 1.1 IMGSGX535-63.24"))
		case 0x1F03:
			m.Ret(glString(0x1F03, "GL_APPLE_framebuffer_multisample GL_APPLE_texture_2D_limited_npot GL_APPLE_texture_format_BGRA8888 "+
				"GL_APPLE_texture_max_level GL_EXT_blend_minmax GL_EXT_discard_framebuffer GL_EXT_read_format_bgra "+
				"GL_EXT_texture_filter_anisotropic GL_EXT_texture_lod_bias GL_IMG_read_format GL_IMG_texture_compression_pvrtc "+
				"GL_OES_blend_equation_separate GL_OES_blend_func_separate GL_OES_blend_subtract GL_OES_compressed_paletted_texture "+
				"GL_OES_depth24 GL_OES_draw_texture GL_OES_fbo_render_mipmap GL_OES_framebuffer_object GL_OES_mapbuffer "+
				"GL_OES_matrix_palette GL_OES_packed_depth_stencil GL_OES_point_size_array GL_OES_point_sprite GL_OES_read_format "+
				"GL_OES_rgb8_rgba8 GL_OES_stencil_wrap GL_OES_stencil8 GL_OES_texture_mirrored_repeat GL_OES_vertex_array_object"))
		case 0x8B8C:
			m.Ret(glString(0x8B8C, "OpenGL ES GLSL ES 1.00"))
		default:
			m.Ret(0)
		}
	})
	ints := func(g *glCtx, pname uint32) []int32 {
		switch pname {
		case 0x0D33, 0x84E8: // max texture / renderbuffer size
			return []int32{2048}
		case 0x0BA2:
			return g.viewport[:]
		case 0x0C10:
			return g.scissor[:]
		case 0x8CA6:
			return []int32{int32(g.drawFBO)}
		case 0x8CA7:
			return []int32{int32(g.boundRB)}
		case 0x84E2:
			return []int32{2}
		case 0x8D57:
			return []int32{4}
		case 0x8069:
			return []int32{int32(g.texBound[g.active])}
		case 0x0BA0:
			return []int32{int32(g.matMode)}
		case 0x0CF5:
			return []int32{int32(g.unpack)}
		case 0x0D05:
			return []int32{int32(g.pack)}
		case 0x0D31, 0x0D32:
			return []int32{8}
		case 0x0D36:
			return []int32{16}
		case 0x0D38, 0x0D39:
			return []int32{2}
		case 0x8894:
			return []int32{int32(g.arrayBuf)}
		case 0x8895:
			return []int32{int32(g.elemBuf)}
		case 0x84E0:
			return []int32{int32(0x84C0 + g.active)}
		case 0x8B9A: // implementation color read type
			return []int32{glUNSIGNED_BYTE}
		case 0x8B9B:
			return []int32{0x1908}
		case 0x86A2: // number of compressed formats
			return []int32{4}
		case 0x86A3:
			return []int32{0x8C00, 0x8C01, 0x8C02, 0x8C03}
		case 0x0D50, 0x0D51, 0x0D52, 0x0D53: // RGBA bits
			return []int32{8}
		case 0x0D56:
			return []int32{24}
		case 0x0D57:
			return []int32{8}
		case 0x8869: // max vertex attribs
			return []int32{16}
		case 0x8872, 0x8B4C, 0x8B4D: // texture image units
			return []int32{8}
		case 0x8DFB, 0x8DFD: // uniform vectors
			return []int32{128}
		case 0x8DFC:
			return []int32{8}
		case 0x84FF: // max anisotropy
			return []int32{2}
		}
		return []int32{0}
	}
	// the write masks: an engine that caches GL's state reads them at
	// start and puts them back before it draws
	masks := func(g *glCtx, pname uint32) ([]int32, bool) {
		switch pname {
		case 0x0C23: // COLOR_WRITEMASK
			var v []int32
			for _, b := range g.colorMask {
				v = append(v, int32(b2w(b)))
			}
			return v, true
		case 0x0B72: // DEPTH_WRITEMASK
			return []int32{int32(b2w(g.depthMask))}, true
		case 0x0B98, 0x8CA5: // STENCIL_WRITEMASK, STENCIL_BACK_WRITEMASK
			return []int32{int32(g.st.writeMask)}, true
		}
		return nil, false
	}
	reg("_glGetIntegerv", func(m *Machine) {
		g := c()
		v, ok := masks(g, m.Arg(0))
		if !ok {
			v = ints(g, m.Arg(0))
		}
		for i, x := range v {
			m.w32(m.Arg(1)+uint32(i)*4, uint32(x))
		}
	})
	reg("_glGetBooleanv", func(m *Machine) {
		g := c()
		if v, ok := masks(g, m.Arg(0)); ok {
			for i, x := range v {
				m.w8(m.Arg(1)+uint32(i), byte(b2w(x != 0)))
			}
			return
		}
		m.w8(m.Arg(1), byte(b2w(g.enabled[m.Arg(0)])))
	})
	reg("_glGetFloatv", func(m *Machine) {
		g := c()
		p := m.Arg(1)
		put := func(fs ...float32) {
			for i, f := range fs {
				m.setF32(p+uint32(i)*4, f)
			}
		}
		switch m.Arg(0) {
		case 0x0BA6:
			mm := g.mv[len(g.mv)-1]
			put(mm[:]...)
		case 0x0BA7:
			mm := g.proj[len(g.proj)-1]
			put(mm[:]...)
		case 0x0BA8:
			s := g.texMat[g.active]
			mm := s[len(s)-1]
			put(mm[:]...)
		case 0x0C22:
			put(g.clearCol[:]...)
		case 0x0B00:
			put(g.color[:]...)
		case 0x84FF:
			put(2)
		case 0x0B11, 0x0B12, 0x846D, 0x846E: // point / line ranges
			put(1, 64)
		default:
			for i, v := range ints(g, m.Arg(0)) {
				m.setF32(p+uint32(i)*4, float32(v))
			}
		}
	})

	// ---- buffers ----
	gen := func(next *uint32, mk func(id uint32)) HostFunc {
		return func(m *Machine) {
			for i := uint32(0); i < m.Arg(0); i++ {
				*next++
				mk(*next)
				m.w32(m.Arg(1)+4*i, *next)
			}
		}
	}
	reg("_glGenBuffers", func(m *Machine) {
		s := c().share
		gen(&s.nextBuf, func(id uint32) { s.buf[id] = &glBuf{} })(m)
	})
	reg("_glDeleteBuffers", func(m *Machine) {
		g := c()
		for i := uint32(0); i < m.Arg(0); i++ {
			id := m.r32(m.Arg(1) + 4*i)
			if b := g.share.buf[id]; b != nil && b.addr != 0 {
				m.free(b.addr)
			}
			delete(g.share.buf, id)
			if g.arrayBuf == id {
				g.arrayBuf = 0
			}
			if g.elemBuf == id {
				g.elemBuf = 0
			}
		}
	})
	reg("_glBindBuffer", func(m *Machine) {
		g := c()
		id := m.Arg(1)
		if id != 0 && g.share.buf[id] == nil {
			g.share.buf[id] = &glBuf{}
		}
		if m.Arg(0) == glELEMENT_BUFFER {
			g.elemBuf = id
		} else {
			g.arrayBuf = id
		}
	})
	bound := func(g *glCtx, target uint32) *glBuf {
		id := g.arrayBuf
		if target == glELEMENT_BUFFER {
			id = g.elemBuf
		}
		return g.share.buf[id]
	}
	reg("_glBufferData", func(m *Machine) {
		b := bound(c(), m.Arg(0))
		if b == nil {
			return
		}
		n := m.Arg(1)
		if b.size < n || b.addr == 0 {
			if b.addr != 0 {
				m.free(b.addr)
			}
			b.addr = m.malloc(max(n, 4))
		}
		b.size = n
		if m.Arg(2) != 0 {
			copy(m.bytes(b.addr, n), m.bytes(m.Arg(2), n))
		} else {
			clear(m.bytes(b.addr, n))
		}
	})
	reg("_glBufferSubData", func(m *Machine) {
		b := bound(c(), m.Arg(0))
		if b == nil || m.Arg(1)+m.Arg(2) > b.size {
			return
		}
		copy(m.bytes(b.addr+m.Arg(1), m.Arg(2)), m.bytes(m.Arg(3), m.Arg(2)))
	})
	reg("_glMapBufferOES", func(m *Machine) {
		if b := bound(c(), m.Arg(0)); b != nil {
			m.Ret(b.addr)
			return
		}
		m.Ret(0)
	})
	reg("_glUnmapBufferOES", func(m *Machine) { m.Ret(1) })
	reg("_glGetBufferParameteriv", func(m *Machine) {
		if b := bound(c(), m.Arg(0)); b != nil && m.Arg(1) == 0x8764 {
			m.w32(m.Arg(2), b.size)
			return
		}
		m.w32(m.Arg(2), 0)
	})
	ptr := func(g *glCtx) glPointer {
		return glPointer{size: int(m.Arg(0)), typ: m.Arg(1), stride: m.Arg(2), ptr: m.Arg(3), buffer: g.arrayBuf}
	}
	reg("_glVertexPointer", func(m *Machine) { g := c(); g.vtx = ptr(g) })
	reg("_glColorPointer", func(m *Machine) { g := c(); g.col = ptr(g) })
	reg("_glTexCoordPointer", func(m *Machine) { g := c(); g.tc[g.clientAct] = ptr(g) })
	reg("_glNormalPointer", func(m *Machine) {
		g := c()
		g.nrm = glPointer{size: 3, typ: m.Arg(0), stride: m.Arg(1), ptr: m.Arg(2), buffer: g.arrayBuf}
	})
	// vertex array objects: each holds the attribute arrays and the
	// element buffer binding. Binding one saves the state into the one bound
	// before and loads its own (the generic attribute values stay with the
	// context, as in GL).
	var nextVAO uint32
	reg("_glGenVertexArraysOES", gen(&nextVAO, func(uint32) {}))
	reg("_glBindVertexArrayOES", func(m *Machine) {
		g := c()
		id := m.Arg(0)
		if id == g.vao {
			return
		}
		if g.vaos == nil {
			g.vaos = map[uint32]*vaoState{}
		}
		g.vaos[g.vao] = g.saveVAO()
		st := g.vaos[id]
		if st == nil {
			st = &vaoState{}
		}
		g.loadVAO(st)
		g.vao = id
	})
	reg("_glIsVertexArrayOES", func(m *Machine) { _, ok := c().vaos[m.Arg(0)]; m.Ret(b2w(ok || m.Arg(0) != 0 && m.Arg(0) <= nextVAO)) })
	reg("_glDeleteVertexArraysOES", func(m *Machine) {
		g := c()
		for i := uint32(0); i < m.Arg(0); i++ {
			id := m.r32(m.Arg(1) + 4*i)
			if id == 0 {
				continue
			}
			if id == g.vao {
				g.loadVAO(g.vaos[0])
				g.vao = 0
			}
			delete(g.vaos, id)
		}
	})

	// ---- textures ----
	reg("_glGenTextures", func(m *Machine) {
		s := c().share
		gen(&s.nextTex, func(id uint32) {
			s.tex[id] = &glTex{minF: 0x2702, magF: 0x2601, wrapS: 0x2901, wrapT: 0x2901}
		})(m)
	})
	reg("_glDeleteTextures", func(m *Machine) {
		g := c()
		for i := uint32(0); i < m.Arg(0); i++ {
			id := m.r32(m.Arg(1) + 4*i)
			delete(g.share.tex, id)
			for u := range g.texBound {
				if g.texBound[u] == id {
					g.texBound[u] = 0
				}
			}
		}
	})
	reg("_glIsTexture", func(m *Machine) { _, ok := c().share.tex[m.Arg(0)]; m.Ret(b2w(ok)) })
	reg("_glBindTexture", func(m *Machine) {
		g := c()
		id := m.Arg(1)
		if id != 0 && g.share.tex[id] == nil {
			g.share.tex[id] = &glTex{minF: 0x2702, magF: 0x2601, wrapS: 0x2901, wrapT: 0x2901}
		}
		if m.Arg(0) == glTEXTURE_CUBE_MAP {
			g.texCube[g.active] = id
			return
		}
		g.texBound[g.active] = id
	})
	curTex := func(g *glCtx) *glTex { return g.share.tex[g.texBound[g.active]] }
	// texFor is the texture a call's target names: the bound 2D texture,
	// the bound cube map (for its parameters), or a face of it (its image)
	texFor := func(g *glCtx, target uint32) *glTex {
		switch {
		case target == glTEXTURE_CUBE_MAP:
			return g.share.tex[g.texCube[g.active]]
		case target >= glCUBE_FACE0 && target < glCUBE_FACE0+6:
			t := g.share.tex[g.texCube[g.active]]
			if t == nil {
				return nil
			}
			if t.faces == nil {
				t.faces = new([6]*glTex)
			}
			f := t.faces[target-glCUBE_FACE0]
			if f == nil {
				f = &glTex{minF: 0x2601, magF: 0x2601, wrapS: 0x812F, wrapT: 0x812F}
				t.faces[target-glCUBE_FACE0] = f
			}
			return f
		}
		return curTex(g)
	}
	texParam := func(m *Machine, v uint32) {
		t := texFor(c(), m.Arg(0))
		if t == nil {
			return
		}
		// queued triangles read these: a change waits for them first
		set := func(p *uint32) {
			if *p != v {
				m.rq.flush()
				*p = v
			}
		}
		switch m.Arg(1) {
		case 0x2801:
			set(&t.minF)
		case 0x2800:
			set(&t.magF)
		case 0x2802:
			set(&t.wrapS)
		case 0x2803:
			set(&t.wrapT)
		}
	}
	reg("_glTexParameteri", func(m *Machine) { texParam(m, m.Arg(2)) })
	reg("_glTexParameterf", func(m *Machine) { texParam(m, uint32(m.ArgF(2))) })
	reg("_glTexParameterx", func(m *Machine) { texParam(m, m.Arg(2)) })
	envSet := func(m *Machine, v uint32, f float32) {
		g := c()
		e := &g.env[g.active]
		if m.Arg(0) != 0x2300 {
			return
		}
		switch p := m.Arg(1); {
		case p == 0x2200:
			e.mode = v
		case p == 0x8571:
			e.combRGB = v
		case p == 0x8572:
			e.combA = v
		case p >= 0x8580 && p <= 0x8582:
			e.srcRGB[p-0x8580] = v
		case p >= 0x8588 && p <= 0x858A:
			e.srcA[p-0x8588] = v
		case p >= 0x8590 && p <= 0x8592:
			e.opRGB[p-0x8590] = v
		case p >= 0x8598 && p <= 0x859A:
			e.opA[p-0x8598] = v
		case p == 0x8573:
			e.scaleRGB = f
		case p == 0x0D1C:
			e.scaleA = f
		}
	}
	// glGetTexEnv{iv,fv,xv}: what glTexEnv set (LeapFrog's engine saves
	// and puts back the mode around its drawing)
	envGet := func(m *Machine, put func(i uint32, v float32, enum bool)) {
		g := c()
		e := &g.env[g.active]
		if m.Arg(0) != 0x2300 {
			return
		}
		switch p := m.Arg(1); {
		case p == 0x2200:
			put(0, float32(e.mode), true)
		case p == 0x2201:
			for i, v := range e.color {
				put(uint32(i), v, false)
			}
		case p == 0x8571:
			put(0, float32(e.combRGB), true)
		case p == 0x8572:
			put(0, float32(e.combA), true)
		case p >= 0x8580 && p <= 0x8582:
			put(0, float32(e.srcRGB[p-0x8580]), true)
		case p >= 0x8588 && p <= 0x858A:
			put(0, float32(e.srcA[p-0x8588]), true)
		case p >= 0x8590 && p <= 0x8592:
			put(0, float32(e.opRGB[p-0x8590]), true)
		case p >= 0x8598 && p <= 0x859A:
			put(0, float32(e.opA[p-0x8598]), true)
		case p == 0x8573:
			put(0, e.scaleRGB, false)
		case p == 0x0D1C:
			put(0, e.scaleA, false)
		}
	}
	reg("_glGetTexEnviv", func(m *Machine) {
		out := m.Arg(2)
		envGet(m, func(i uint32, v float32, enum bool) {
			if !enum && i < 4 && m.Arg(1) == 0x2201 { // colours map [0,1] to the whole int range
				m.w32(out+4*i, uint32(int32(float64(v)*2147483647)))
				return
			}
			m.w32(out+4*i, uint32(int32(v)))
		})
	})
	reg("_glGetTexEnvfv", func(m *Machine) {
		out := m.Arg(2)
		envGet(m, func(i uint32, v float32, _ bool) { m.w32(out+4*i, math.Float32bits(v)) })
	})
	reg("_glGetTexEnvxv", func(m *Machine) {
		out := m.Arg(2)
		envGet(m, func(i uint32, v float32, enum bool) {
			if enum {
				m.w32(out+4*i, uint32(v))
				return
			}
			m.w32(out+4*i, uint32(int32(v*65536)))
		})
	})
	reg("_glTexEnvi", func(m *Machine) { envSet(m, m.Arg(2), float32(m.Arg(2))) })
	reg("_glTexEnvf", func(m *Machine) { envSet(m, uint32(m.ArgF(2)), m.ArgF(2)) })
	reg("_glTexEnvx", func(m *Machine) { envSet(m, m.Arg(2), float32(int32(m.Arg(2)))/65536) })
	reg("_glTexEnvfv", func(m *Machine) {
		g := c()
		if m.Arg(0) == 0x2300 && m.Arg(1) == 0x2201 {
			p := m.Arg(2)
			g.env[g.active].color = [4]float32{m.f32at(p), m.f32at(p + 4), m.f32at(p + 8), m.f32at(p + 12)}
			return
		}
		envSet(m, uint32(m.f32at(m.Arg(2))), m.f32at(m.Arg(2)))
	})
	reg("_glTexEnviv", func(m *Machine) { envSet(m, m.r32(m.Arg(2)), float32(m.r32(m.Arg(2)))) })
	reg("_glTexImage2D", func(m *Machine) {
		g := c()
		t := texFor(g, m.Arg(0))
		if t == nil || m.Arg(1) != 0 {
			return
		}
		w, h := int(m.Arg(3)), int(m.Arg(4))
		format, typ, data := m.Arg(6), m.Arg(7), m.Arg(8)
		t.w, t.h, t.format = w, h, format
		t.pix = make([]byte, w*h*4)
		if data != 0 {
			m.unpackPixels(t.pix, w, 0, 0, w, h, format, typ, data, g.unpack)
		}
	})
	reg("_glTexSubImage2D", func(m *Machine) {
		g := c()
		t := texFor(g, m.Arg(0))
		if t == nil || m.Arg(1) != 0 || m.Arg(8) == 0 {
			return
		}
		x, y, w, h := int(m.Arg(2)), int(m.Arg(3)), int(m.Arg(4)), int(m.Arg(5))
		if x < 0 || y < 0 || x+w > t.w || y+h > t.h {
			return
		}
		m.unpackPixels(t.pix, t.w, x, y, w, h, m.Arg(6), m.Arg(7), m.Arg(8), g.unpack)
	})
	reg("_glCompressedTexImage2D", func(m *Machine) {
		g := c()
		t := texFor(g, m.Arg(0))
		if t == nil || m.Arg(1) != 0 {
			return
		}
		fmt, w, h, size, data := m.Arg(2), int(m.Arg(3)), int(m.Arg(4)), m.Arg(6), m.Arg(7)
		t.w, t.h, t.format = w, h, 0x1908
		switch fmt {
		case 0x8C00, 0x8C01, 0x8C02, 0x8C03:
			t.pix = decodePVRTC(m.bytes(data, size), w, h, fmt == 0x8C01 || fmt == 0x8C03)
			if fmt == 0x8C00 || fmt == 0x8C01 {
				t.format = 0x1907
			}
		default:
			if pix, ok := decodeETC(m.bytes(data, size), w, h, fmt); ok {
				t.pix = pix
				if fmt == 0x8D64 || fmt == 0x9274 || fmt == 0x9275 {
					t.format = 0x1907
				}
				break
			}
			t.pix = make([]byte, w*h*4)
			m.logOnce(fmtSprintf("gl: unsupported compressed texture format %#x", fmt))
		}
	})
	reg("_glCompressedTexSubImage2D", func(m *Machine) {})
	reg("_glCopyTexSubImage2D", func(m *Machine) {
		g := c()
		t := curTex(g)
		src, _ := g.target(g.readFBO)
		if t == nil || src == nil || m.Arg(1) != 0 {
			return
		}
		xo, yo, x, y, w, h := int(m.Arg(2)), int(m.Arg(3)), int(m.Arg(4)), int(m.Arg(5)), int(m.Arg(6)), int(m.Arg(7))
		for j := 0; j < h; j++ {
			for i := 0; i < w; i++ {
				sx, sy, dx, dy := x+i, y+j, xo+i, yo+j
				if sx < 0 || sy < 0 || sx >= src.w || sy >= src.h || dx < 0 || dy < 0 || dx >= t.w || dy >= t.h {
					continue
				}
				copy(t.pix[(dy*t.w+dx)*4:(dy*t.w+dx)*4+4], src.pix[(sy*src.w+sx)*4:])
			}
		}
	})
	reg("_glCopyTexImage2D", func(m *Machine) {
		g := c()
		t := curTex(g)
		if t == nil || m.Arg(1) != 0 {
			return
		}
		w, h := int(m.Arg(5)), int(m.Arg(6))
		t.w, t.h, t.format, t.pix = w, h, 0x1908, make([]byte, w*h*4)
		src, _ := g.target(g.readFBO)
		if src == nil {
			return
		}
		x, y := int(m.Arg(3)), int(m.Arg(4))
		for j := 0; j < h; j++ {
			for i := 0; i < w; i++ {
				sx, sy := x+i, y+j
				if sx >= 0 && sy >= 0 && sx < src.w && sy < src.h {
					copy(t.pix[(j*w+i)*4:(j*w+i)*4+4], src.pix[(sy*src.w+sx)*4:])
				}
			}
		}
	})
	both("glGenerateMipmap", func(m *Machine) {})

	// ---- framebuffers and renderbuffers ----
	both("glGenFramebuffers", func(m *Machine) {
		g := c()
		gen(&g.nextFBO, func(id uint32) { g.fbos[id] = &glFBO{} })(m)
	})
	both("glDeleteFramebuffers", func(m *Machine) {
		g := c()
		for i := uint32(0); i < m.Arg(0); i++ {
			delete(g.fbos, m.r32(m.Arg(1)+4*i))
		}
	})
	both("glBindFramebuffer", func(m *Machine) {
		g := c()
		id := m.Arg(1)
		// Queued triangles keep their own target, so leaving a
		// framebuffer needs no wait for them, but for one that draws to
		// a texture: what samples it next must find it drawn.
		if f := g.fbos[g.drawFBO]; m.rq.rw == nil || f != nil && f.colorTex != 0 {
			m.rq.flush()
		}
		if id != 0 && g.fbos[id] == nil {
			g.fbos[id] = &glFBO{}
		}
		switch m.Arg(0) {
		case 0x8CA8: // READ_FRAMEBUFFER_APPLE
			g.readFBO = id
		case 0x8CA9:
			g.drawFBO = id
		default:
			g.readFBO, g.drawFBO = id, id
		}
	})
	both("glIsFramebuffer", func(m *Machine) { _, ok := c().fbos[m.Arg(0)]; m.Ret(b2w(ok)) })
	both("glGenRenderbuffers", func(m *Machine) {
		s := c().share
		gen(&s.nextRB, func(id uint32) { s.rb[id] = &glRB{} })(m)
	})
	both("glDeleteRenderbuffers", func(m *Machine) {
		g := c()
		for i := uint32(0); i < m.Arg(0); i++ {
			delete(g.share.rb, m.r32(m.Arg(1)+4*i))
		}
	})
	both("glBindRenderbuffer", func(m *Machine) {
		g := c()
		id := m.Arg(1)
		if id != 0 && g.share.rb[id] == nil {
			g.share.rb[id] = &glRB{}
		}
		g.boundRB = id
	})
	both("glIsRenderbuffer", func(m *Machine) { _, ok := c().share.rb[m.Arg(0)]; m.Ret(b2w(ok)) })
	storage := func(g *glCtx, format uint32, w, h int) {
		rb := g.share.rb[g.boundRB]
		if rb == nil || w <= 0 || h <= 0 || w > 4096 || h > 4096 {
			return
		}
		rb.w, rb.h, rb.layer = w, h, 0
		switch format {
		case 0x81A5, 0x81A6, 0x88F0, 0x8D48, 0x81A7: // depth 16/24/32, depth24_stencil8, stencil8
			rb.isDep = true
			rb.depth = make([]float32, w*h)
			rb.pix = nil
			rb.sten = nil
			if format == 0x88F0 || format == 0x8D48 {
				rb.sten = make([]uint8, w*h)
			}
		default:
			rb.isDep = false
			rb.pix = make([]byte, w*h*4)
			rb.depth = nil
		}
	}
	both("glRenderbufferStorage", func(m *Machine) { storage(c(), m.Arg(1), int(m.Arg(2)), int(m.Arg(3))) })
	reg("_glRenderbufferStorageMultisampleAPPLE", func(m *Machine) { storage(c(), m.Arg(2), int(m.Arg(3)), int(m.Arg(4))) })
	reg("_glResolveMultisampleFramebufferAPPLE", func(m *Machine) {
		g := c()
		src, _ := g.target(g.readFBO)
		dst, _ := g.target(g.drawFBO)
		if src != nil && dst != nil && src != dst && src.w == dst.w && src.h == dst.h {
			copy(dst.pix, src.pix)
		}
	})
	both("glGetRenderbufferParameteriv", func(m *Machine) {
		g := c()
		rb := g.share.rb[g.boundRB]
		v := uint32(0)
		if rb != nil {
			switch m.Arg(1) {
			case 0x8D42:
				v = uint32(rb.w)
			case 0x8D43:
				v = uint32(rb.h)
			case 0x8D44:
				v = 0x8058
				if rb.isDep {
					v = 0x81A6
				}
			case 0x8D50, 0x8D51, 0x8D52, 0x8D53:
				v = 8
			case 0x8D54:
				if rb.isDep {
					v = 24
				}
			}
		}
		m.w32(m.Arg(2), v)
	})
	both("glFramebufferRenderbuffer", func(m *Machine) {
		g := c()
		f := g.fbos[g.drawFBO]
		if f == nil {
			return
		}
		switch m.Arg(1) {
		case glCOLOR_ATTACHMENT:
			f.color, f.colorTex = m.Arg(3), 0
		case glDEPTH_ATTACHMENT:
			f.depth = m.Arg(3)
		case 0x8D20: // STENCIL_ATTACHMENT
			f.stencil = m.Arg(3)
		case 0x821A: // DEPTH_STENCIL_ATTACHMENT
			f.depth, f.stencil = m.Arg(3), m.Arg(3)
		}
	})
	both("glFramebufferTexture2D", func(m *Machine) {
		g := c()
		f := g.fbos[g.drawFBO]
		if f == nil {
			return
		}
		if m.Arg(1) == glCOLOR_ATTACHMENT {
			f.colorTex, f.color = m.Arg(3), 0
		}
	})
	both("glCheckFramebufferStatus", func(m *Machine) {
		g := c()
		if col, _ := g.target(g.drawFBO); col == nil || col.w == 0 {
			m.Ret(0x8CD6) // incomplete attachment
			return
		}
		m.Ret(0x8CD5)
	})
	both("glGetFramebufferAttachmentParameteriv", func(m *Machine) {
		g := c()
		f := g.fbos[g.drawFBO]
		v := uint32(0)
		if f != nil {
			switch m.Arg(2) {
			case 0x8CD0: // object type
				if m.Arg(1) == glCOLOR_ATTACHMENT && f.colorTex != 0 {
					v = 0x1702
				} else if m.Arg(1) == glCOLOR_ATTACHMENT && f.color != 0 || m.Arg(1) == glDEPTH_ATTACHMENT && f.depth != 0 {
					v = 0x8D41
				}
			case 0x8CD1:
				if m.Arg(1) == glCOLOR_ATTACHMENT {
					v = f.color | f.colorTex
				} else if m.Arg(1) == glDEPTH_ATTACHMENT {
					v = f.depth
				}
			}
		}
		m.w32(m.Arg(3), v)
	})

	// ---- drawing ----
	reg("_glClear", func(m *Machine) {
		g := c()
		if m.Android != nil && m.Android.IsLeapFrogApp() {
			// A clear stands for a picture's worth of the GPU's time
			// on the app's clock: titles that wait by drawing over and
			// over until the time is up (a LeapFrog transition) would
			// otherwise spin, their drawing costing no time at all.
			m.skew += 2e-3
		}
		col, dep := g.target(g.drawFBO)
		if col == nil {
			return
		}
		x0, y0, x1, y1 := 0, 0, col.w, col.h
		if g.enabled[glSCISSOR_TEST] {
			x0, y0 = max(x0, int(g.scissor[0])), max(y0, int(g.scissor[1]))
			x1, y1 = min(x1, int(g.scissor[0]+g.scissor[2])), min(y1, int(g.scissor[1]+g.scissor[3]))
		}
		mask := m.Arg(0)
		if x0 >= x1 || y0 >= y1 {
			return
		}
		var px [4]byte
		for i := range px {
			px[i] = clamp8(g.clearCol[i] * 255)
		}
		cmask := g.colorMask
		full := cmask == [4]bool{true, true, true, true}
		sten := g.stencilOf(g.drawFBO)
		wm, sclear := uint8(g.st.writeMask), g.st.clear
		doCol := mask&0x4000 != 0
		doSten := mask&0x0400 != 0 && sten != nil && g.st.writeMask&0xff != 0
		doDep := mask&0x0100 != 0 && dep != nil && g.depthMask
		cdep := g.clearDepth
		pix, cw := col.pix, col.w
		rows := func(ya, yb int) {
			if doCol {
				for y := ya; y < yb; y++ {
					row := pix[(y*cw+x0)*4 : (y*cw+x1)*4]
					if full && len(row) >= 4 {
						copy(row, px[:])
						for k := 4; k < len(row); k *= 2 {
							copy(row[k:], row[:k])
						}
						continue
					}
					for i := 0; i+3 < len(row); i += 4 {
						for ch := 0; ch < 4; ch++ {
							if cmask[ch] {
								row[i+ch] = px[ch]
							}
						}
					}
				}
			}
			if doSten {
				for y := ya; y < yb; y++ {
					for x := x0; x < x1; x++ {
						p := &sten[y*cw+x]
						*p = *p&^wm | sclear&wm
					}
				}
			}
			if doDep {
				for y := ya; y < yb; y++ {
					row := dep[y*cw+x0 : y*cw+x1]
					for i := range row {
						row[i] = cdep
					}
				}
			}
		}
		// with the queue's workers a clear takes its place among the
		// triangles (each worker clears its own rows in turn)
		if q := m.rq; q.async && q.rw != nil && !noAsyncRaster {
			q.rw.add(rasterJob{y0, y1, rows}, (x1-x0)*(y1-y0))
			return
		}
		m.rq.flush()
		rows(y0, y1)
	})
	reg("_glDrawArrays", func(m *Machine) {
		g := c()
		first, n := int(m.Arg(1)), int(m.Arg(2))
		if n <= 0 || n > 1<<20 {
			return
		}
		idx := make([]int, n)
		for i := range idx {
			idx[i] = first + i
		}
		m.glDraw(g, m.Arg(0), idx)
	})
	reg("_glDrawElements", func(m *Machine) {
		g := c()
		n, typ, p := int(m.Arg(1)), m.Arg(2), m.Arg(3)
		if n <= 0 || n > 1<<20 {
			return
		}
		if b := g.share.buf[g.elemBuf]; g.elemBuf != 0 && b != nil {
			p += b.addr
		}
		idx := make([]int, n)
		for i := range idx {
			switch typ {
			case glUNSIGNED_BYTE:
				idx[i] = int(m.r8(p + uint32(i)))
			case glUNSIGNED_INT:
				idx[i] = int(m.r32(p + uint32(i)*4))
			default:
				idx[i] = int(m.r16(p + uint32(i)*2))
			}
		}
		m.glDraw(g, m.Arg(0), idx)
	})
	reg("_glReadPixels", func(m *Machine) {
		g := c()
		src, _ := g.target(g.readFBO)
		x, y, w, h, dst := int(m.Arg(0)), int(m.Arg(1)), int(m.Arg(2)), int(m.Arg(3)), m.Arg(6)
		if src == nil || dst == 0 || w <= 0 || h <= 0 {
			return
		}
		bgra := m.Arg(4) == 0x80E1
		stride := (w*4 + g.pack - 1) / g.pack * g.pack
		out := m.bytes(dst, uint32(stride*h))
		for j := 0; j < h; j++ {
			for i := 0; i < w; i++ {
				sx, sy := x+i, y+j
				o := j*stride + i*4
				if o+4 > len(out) {
					return
				}
				if sx < 0 || sy < 0 || sx >= src.w || sy >= src.h {
					continue
				}
				s := src.pix[(sy*src.w+sx)*4:]
				if bgra {
					out[o], out[o+1], out[o+2], out[o+3] = s[2], s[1], s[0], s[3]
				} else {
					copy(out[o:o+4], s[:4])
				}
			}
		}
	})
	// glDrawTexfOES (GL_OES_draw_texture): screen-aligned textured rectangle
	reg("_glDrawTexfOES", func(m *Machine) {
		m.glDrawTex(c(), m.ArgF(0), m.ArgF(1), m.ArgF(2), m.ArgF(3), m.ArgF(4))
	})
	reg("_glDrawTexiOES", func(m *Machine) {
		m.glDrawTex(c(), float32(int32(m.Arg(0))), float32(int32(m.Arg(1))), float32(int32(m.Arg(2))), float32(int32(m.Arg(3))), float32(int32(m.Arg(4))))
	})
	cropRects := map[*glTex][4]float32{}
	reg("_glTexParameteriv", func(m *Machine) {
		g := c()
		if t := curTex(g); t != nil && m.Arg(1) == 0x8B9D { // TEXTURE_CROP_RECT_OES
			p := m.Arg(2)
			cropRects[t] = [4]float32{float32(int32(m.r32(p))), float32(int32(m.r32(p + 4))), float32(int32(m.r32(p + 8))), float32(int32(m.r32(p + 12)))}
		}
	})
	m.glCrop = func(t *glTex) ([4]float32, bool) { r, ok := cropRects[t]; return r, ok }

	registerGLES2(m, c)
	registerStencil(m, c)
}

// unpackPixels converts app pixel data into RGBA rows.
func (m *Machine) unpackPixels(dst []byte, dw, x0, y0, w, h int, format, typ, src uint32, align int) {
	bpp := 4
	switch typ {
	case 0x8363, 0x8033, 0x8034:
		bpp = 2
	default:
		switch format {
		case 0x1906, 0x1909:
			bpp = 1
		case 0x190A:
			bpp = 2
		case 0x1907:
			bpp = 3
		}
	}
	stride := (w*bpp + align - 1) / align * align
	data := m.bytes(src, uint32(stride*(h-1)+w*bpp))
	if len(data) < stride*(h-1)+w*bpp {
		return
	}
	for y := 0; y < h; y++ {
		s := data[y*stride:]
		d := dst[((y0+y)*dw+x0)*4:]
		for x := 0; x < w; x++ {
			var r, g, b, a byte = 0, 0, 0, 255
			switch typ {
			case 0x8363:
				v := uint16(s[x*2]) | uint16(s[x*2+1])<<8
				r, g, b = byte(v>>11)<<3|byte(v>>13), byte(v>>5&63)<<2|byte(v>>9&3), byte(v&31)<<3|byte(v>>2&7)
			case 0x8033:
				v := uint16(s[x*2]) | uint16(s[x*2+1])<<8
				r, g, b, a = byte(v>>12)*17, byte(v>>8&15)*17, byte(v>>4&15)*17, byte(v&15)*17
			case 0x8034:
				v := uint16(s[x*2]) | uint16(s[x*2+1])<<8
				r, g, b = byte(v>>11)<<3|byte(v>>13), byte(v>>6&31)<<3|byte(v>>8&7), byte(v>>1&31)<<3|byte(v>>3&7)
				a = byte(v&1) * 255
			default:
				switch format {
				case 0x1906:
					r, g, b, a = 255, 255, 255, s[x]
				case 0x1909:
					r, g, b = s[x], s[x], s[x]
				case 0x190A:
					r, g, b, a = s[x*2], s[x*2], s[x*2], s[x*2+1]
				case 0x1907:
					r, g, b = s[x*3], s[x*3+1], s[x*3+2]
				case 0x80E1:
					r, g, b, a = s[x*4+2], s[x*4+1], s[x*4], s[x*4+3]
				default:
					r, g, b, a = s[x*4], s[x*4+1], s[x*4+2], s[x*4+3]
				}
			}
			d[x*4], d[x*4+1], d[x*4+2], d[x*4+3] = r, g, b, a
		}
	}
}
