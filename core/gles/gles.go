// Package gles is a software OpenGL ES 1.1 renderer driven by calls trapped
// from the guest's replacement graphics libraries. It covers the fixed-function
// subset LeapFrog's 2D engine and widgets use: textured, coloured, blended
// triangles with matrix stacks, vertex arrays and buffer objects.
package gles

import (
	"math"
)

// Mem reads and writes guest memory. ok=false means the access faulted; the
// call must then be abandoned without side effects so it can be retried.
type Mem interface {
	R8(a uint32) (uint32, bool)
	R16(a uint32) (uint32, bool)
	R32(a uint32) (uint32, bool)
	W32(a, v uint32) bool
	W8(a, v uint32) bool
}

type mat [16]float32 // column-major

func ident() mat { return mat{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1} }
func (a mat) mul(b mat) (r mat) {
	for c := 0; c < 4; c++ {
		for row := 0; row < 4; row++ {
			var s float32
			for k := 0; k < 4; k++ {
				s += a[k*4+row] * b[c*4+k]
			}
			r[c*4+row] = s
		}
	}
	return
}
func (a mat) apply(x, y, z, w float32) (float32, float32, float32, float32) {
	return a[0]*x + a[4]*y + a[8]*z + a[12]*w, a[1]*x + a[5]*y + a[9]*z + a[13]*w,
		a[2]*x + a[6]*y + a[10]*z + a[14]*w, a[3]*x + a[7]*y + a[11]*z + a[15]*w
}

type texture struct {
	w, h           int
	pix            []byte // RGBA
	linear         bool
	clampS, clampT bool
}

type array struct {
	on     bool
	size   int
	typ    uint32
	stride uint32
	ptr    uint32
	buf    uint32
}

type GL struct {
	W, H    int // size of the drawing buffers: the screen size times Scale
	LW, LH  int // screen size the guest sees
	Scale   int // internal resolution multiplier (1 = native)
	fronts  [2][]byte
	scratch []byte     // guest data read for one call (see call.temp); not part of a state
	nrm     [4]float32 // a vertex's normal while drawing (the first three); not part of a state
	Front   []byte     // last swapped frame, RGBA, top row first, W x H
	Frames  uint64     // number of swaps
	Active  bool       // a context exists
	Log     func(string)
	// NoFastPath forces the general rasteriser (for testing one against the other).
	NoFastPath bool

	color []byte
	depth []float32

	mode           uint32
	stacks         [3][]mat
	vp             [4]int
	scissor        [4]int
	caps           map[uint32]bool
	cur            [4]float32
	clear          [4]float32
	blendS, blendD uint32
	alphaFn        uint32
	alphaRef       float32
	depthFn        uint32
	depthMask      bool
	texEnv         uint32
	unpack         int

	tex             map[uint32]*texture
	bound           uint32
	nextTex         uint32
	bufs            map[uint32][]byte
	arrBuf, elemBuf uint32
	nextBuf         uint32
	va, ca, ta      array
	warned          map[string]bool
	vs              []vert
	aq              *rastQueue // drawing on a second core (async.go); not part of a state
}

type vert struct {
	x, y, z, w float32 // clip space, then screen space (x, y) with w kept
	r, g, b, a float32
	s, t       float32
	fog        float32 // how much of the fog colour (0 = none)
}

func New(w, h int) *GL {
	g := &GL{W: w, H: h, LW: w, LH: h, Scale: 1, Log: func(string) {}}
	g.reset()
	g.allocFronts()
	return g
}

func (g *GL) reset() {
	g.color = make([]byte, g.W*g.H*4)
	g.depth = make([]float32, g.W*g.H)
	for i := range g.stacks {
		g.stacks[i] = []mat{ident()}
	}
	g.mode = 0x1700
	g.vp = [4]int{0, 0, g.LW, g.LH}
	g.scissor = [4]int{0, 0, g.LW, g.LH}
	g.caps = map[uint32]bool{}
	g.cur = [4]float32{1, 1, 1, 1}
	g.blendS, g.blendD = 1, 0
	g.alphaFn, g.depthFn = 0x207, 0x201
	g.depthMask = true
	g.texEnv = 0x2100
	g.unpack = 4
	g.tex = map[uint32]*texture{}
	g.bufs = map[uint32][]byte{}
	g.nextTex, g.nextBuf = 1, 1
	g.warned = map[string]bool{}
	g.va, g.ca, g.ta = array{size: 4, typ: 0x1406}, array{size: 4, typ: 0x1406}, array{size: 4, typ: 0x1406}
}

func fx(v uint32) float32 { return float32(int32(v)) / 65536 }
func fl(v uint32) float32 { return math.Float32frombits(v) }

func (g *GL) top() *mat {
	if p := g.paletteMatrix(); p != nil {
		return p
	}
	s := g.stacks[g.mode-0x1700]
	return &s[len(s)-1]
}

type call struct {
	a       *[4]uint32
	sp      uint32
	m       Mem
	bad     bool
	scratch *[]byte // reused by temp
}

func (c *call) arg(i int) uint32 {
	if i < 4 {
		return c.a[i]
	}
	v, ok := c.m.R32(c.sp + uint32(i-4)*4)
	if !ok {
		c.bad = true
	}
	return v
}

// bytes copies n bytes of guest memory at addr into a new slice, for data
// the GL keeps (buffers, textures).
func (c *call) bytes(addr uint32, n int) []byte {
	if c.bad || n <= 0 {
		return nil
	}
	return c.read(addr, make([]byte, n))
}

// temp is bytes for data only looked at during the call: the slice is
// reused, so it is only good until the next temp.
func (c *call) temp(addr uint32, n int) []byte {
	if c.bad || n <= 0 {
		return nil
	}
	if c.scratch == nil {
		return c.bytes(addr, n)
	}
	if cap(*c.scratch) < n {
		*c.scratch = make([]byte, n)
	}
	return c.read(addr, (*c.scratch)[:n])
}

func (c *call) read(addr uint32, out []byte) []byte {
	n := len(out)
	i := 0
	for ; i < n && (addr+uint32(i))&3 != 0; i++ {
		v, ok := c.m.R8(addr + uint32(i))
		if !ok {
			c.bad = true
			return nil
		}
		out[i] = byte(v)
	}
	for ; i+4 <= n; i += 4 {
		v, ok := c.m.R32(addr + uint32(i))
		if !ok {
			c.bad = true
			return nil
		}
		out[i], out[i+1], out[i+2], out[i+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
	}
	for ; i < n; i++ {
		v, ok := c.m.R8(addr + uint32(i))
		if !ok {
			c.bad = true
			return nil
		}
		out[i] = byte(v)
	}
	return out
}

func (c *call) u32(addr uint32) uint32 {
	if c.bad {
		return 0
	}
	v, ok := c.m.R32(addr)
	if !ok {
		c.bad = true
	}
	return v
}

func (c *call) put32(addr, v uint32) {
	if addr != 0 && !c.bad && !c.m.W32(addr, v) {
		c.bad = true
	}
}

func (c *call) put8(addr, v uint32) {
	if addr != 0 && !c.bad && !c.m.W8(addr, v) {
		c.bad = true
	}
}

// Call performs API function number id. handled=false means a guest memory
// access faulted and the trapping instruction must run again.
func (g *GL) Call(id int, a *[4]uint32, sp uint32, m Mem) (ret uint32, handled bool) {
	if id < 0 || id >= len(Names) {
		return 0, true
	}
	c := &call{a: a, sp: sp, m: m, scratch: &g.scratch}
	name := Names[id]
	if q := g.aq; q != nil {
		if asyncDraws[name] {
			q.begin()
			ret = g.dispatch(name, c)
			q.end()
			return ret, !c.bad
		}
		if !noWait[name] {
			g.Flush()
		}
	}
	ret = g.dispatch(name, c)
	return ret, !c.bad
}

func typeSize(t uint32) int {
	switch t {
	case 0x1400, 0x1401:
		return 1
	case 0x1402, 0x1403:
		return 2
	}
	return 4
}

func (g *GL) dispatch(name string, c *call) uint32 {
	a0, a1, a2, a3 := c.a[0], c.a[1], c.a[2], c.a[3]
	switch name {
	// ---- EGL ----
	case "eglGetDisplay", "eglCreateWindowSurface", "eglCreatePbufferSurface", "eglCreatePixmapSurface",
		"eglGetCurrentDisplay", "eglGetCurrentContext", "eglGetCurrentSurface", "eglBindAPI", "eglSwapInterval",
		"eglWaitGL", "eglWaitClient", "eglWaitNative", "eglDestroySurface", "eglReleaseThread", "eglSurfaceAttrib":
		return 1
	case "eglCreateContext":
		g.finishTarget()
		delete(fboExts, g)
		delete(culls, g)
		delete(combines, g)
		delete(primStates, g)
		delete(palExts, g)
		delete(texExts, g)
		delete(lightExts, g)
		g.reset()
		g.Active = true
		return 1
	case "eglMakeCurrent":
		return 1
	case "eglDestroyContext", "eglTerminate":
		g.Active = false
		return 1
	case "eglInitialize":
		c.put32(a1, 1)
		c.put32(a2, 4)
		return 1
	case "eglChooseConfig":
		c.put32(a2, 1)
		c.put32(c.arg(4), 1)
		return 1
	case "eglGetConfigs":
		c.put32(a1, 1)
		c.put32(a3, 1)
		return 1
	case "eglGetConfigAttrib":
		v := uint32(0)
		switch a2 {
		case 0x3020:
			v = 32
		case 0x3021, 0x3022, 0x3023, 0x3024:
			v = 8
		case 0x3025:
			v = 16
		case 0x3028:
			v = 1
		case 0x3033:
			v = 4
		}
		c.put32(a3, v)
		return 1
	case "eglQuerySurface":
		switch a2 {
		case 0x3057:
			c.put32(a3, uint32(g.LW))
		case 0x3056:
			c.put32(a3, uint32(g.LH))
		default:
			c.put32(a3, 0)
		}
		return 1
	case "eglQueryContext":
		v := uint32(0)
		switch a2 {
		case 0x3028: // config id
			v = 1
		case 0x3097: // client type: OpenGL ES
			v = 0x30A0
		case 0x3098: // client version
			v = 1
		case 0x3086: // render buffer: back buffer
			v = 0x3084
		}
		c.put32(a3, v)
		if !g.Active {
			return 0
		}
		return 1
	case "eglGetError":
		return 0x3000
	case "eglSwapBuffers":
		// Alternate between two front buffers so a reader on another thread
		// is not looking at the one being filled.
		f := g.fronts[(g.Frames+1)&1]
		if e := fboExts[g]; e != nil && e.target != 0 {
			copy(f, e.color) // the screen, not the texture being drawn
		} else {
			copy(f, g.color)
		}
		g.Front = f
		g.Frames++
		return 1

	// ---- state ----
	case "glGetError":
		return 0
	case "glEnable":
		g.caps[a0] = true
	case "glDisable":
		g.caps[a0] = false
	case "glIsEnabled":
		if g.caps[a0] {
			return 1
		}
		return 0
	case "glActiveTexture":
		g.selectUnit(int(a0) - 0x84C0)
	case "glClientActiveTexture":
		g.selectClientUnit(int(a0) - 0x84C0)
	case "glEnableClientState", "glDisableClientState":
		on := name == "glEnableClientState"
		switch a0 {
		case 0x8074:
			g.va.on = on
		case 0x8076:
			g.ca.on = on
		case 0x8078:
			g.ta.on = on
		case normalArr:
			g.lightExt().na.on = on
		case matrixIndexArr:
			g.palExt().mi.on = on
		case weightArr:
			g.palExt().wt.on = on
		}
	case "glClearColor":
		g.clear = [4]float32{fl(a0), fl(a1), fl(a2), fl(a3)}
	case "glClearColorx":
		g.clear = [4]float32{fx(a0), fx(a1), fx(a2), fx(a3)}
	case "glClear":
		g.doClear(a0)
	case "glViewport":
		g.vp = [4]int{int(int32(a0)), int(int32(a1)), int(int32(a2)), int(int32(a3))}
	case "glScissor":
		g.scissor = [4]int{int(int32(a0)), int(int32(a1)), int(int32(a2)), int(int32(a3))}
	case "glBlendFunc":
		g.blendS, g.blendD = a0, a1
	case "glAlphaFunc":
		g.alphaFn, g.alphaRef = a0, fl(a1)
	case "glAlphaFuncx":
		g.alphaFn, g.alphaRef = a0, fx(a1)
	case "glDepthFunc":
		g.depthFn = a0
	case "glDepthMask":
		g.depthMask = a0 != 0
	case "glColor4x":
		g.cur = [4]float32{fx(a0), fx(a1), fx(a2), fx(a3)}
	case "glColor4f":
		g.cur = [4]float32{fl(a0), fl(a1), fl(a2), fl(a3)}
	case "glColor4ub":
		g.cur = [4]float32{float32(a0&255) / 255, float32(a1&255) / 255, float32(a2&255) / 255, float32(a3&255) / 255}
	case "glPixelStorei":
		if a0 == 0x0CF5 && a1 >= 1 && a1 <= 8 {
			g.unpack = int(a1)
		}
	case "glTexEnvx", "glTexEnvi", "glTexEnvf":
		if a0 == 0x8861 { // GL_POINT_SPRITE_OES
			v := float32(int32(a2))
			if name == "glTexEnvf" {
				v = fl(a2)
			}
			g.texEnvSprite(a1, v)
		} else if a1 == 0x2200 {
			v := a2
			if name == "glTexEnvf" {
				v = uint32(fl(a2))
			}
			g.setTexEnvMode(v)
		} else {
			v := float32(int32(a2))
			switch name {
			case "glTexEnvf":
				v = fl(a2)
			case "glTexEnvx":
				if a1 == 0x8573 || a1 == 0x0D1C { // scales are numbers; the rest are enums
					v = fx(a2)
				}
			}
			g.texEnvParam(a1, v)
		}
	case "glTexEnvfv":
		if a0 == 0x8861 {
			v := float32(int32(c.u32(a2)))
			if 'f' == 'f' {
				v = fl(c.u32(a2))
			}
			g.texEnvSprite(a1, v)
		} else {
			g.texEnvVector(c, 'f', a1, a2)
		}
	case "glTexEnvxv":
		if a0 == 0x8861 {
			v := float32(int32(c.u32(a2)))
			if 'x' == 'f' {
				v = fl(c.u32(a2))
			}
			g.texEnvSprite(a1, v)
		} else {
			g.texEnvVector(c, 'x', a1, a2)
		}
	case "glTexEnviv":
		if a0 == 0x8861 {
			v := float32(int32(c.u32(a2)))
			if 'i' == 'f' {
				v = fl(c.u32(a2))
			}
			g.texEnvSprite(a1, v)
		} else {
			g.texEnvVector(c, 'i', a1, a2)
		}
	case "glGetTexEnvxv", "glGetTexEnviv", "glGetTexEnvfv":
		if a1 == 0x2200 {
			v := g.texEnv
			if name == "glGetTexEnvfv" {
				v = math.Float32bits(float32(v))
			}
			c.put32(a2, v)
		}
	case "glGetIntegerv", "glGetFixedv", "glGetFloatv", "glGetBooleanv":
		// State queries. Games read blending and texture state back before
		// drawing text and restore it afterwards, so these must be right.
		// Matrices and the current colour are fractional: written here.
		var fr []float32
		switch a0 {
		case 0x0BA6, 0x0BA7, 0x0BA8: // modelview, projection, texture matrix
			m := g.stacks[a0-0x0BA6][len(g.stacks[a0-0x0BA6])-1]
			fr = m[:]
		case 0x0B00: // current colour
			fr = g.cur[:]
		}
		if fr != nil {
			for i, v := range fr {
				var out uint32
				switch name {
				case "glGetFloatv":
					out = math.Float32bits(v)
				case "glGetFixedv":
					out = uint32(int32(v * 65536))
				case "glGetBooleanv":
					b := uint32(0)
					if v != 0 {
						b = 1
					}
					c.put8(a1+uint32(i), b)
					continue
				default:
					if a0 == 0x0B00 { // colours as integers span the whole range
						out = uint32(int32(float64(v) * 2147483647))
					} else {
						out = uint32(int32(math.Round(float64(v))))
					}
				}
				c.put32(a1+uint32(i)*4, out)
			}
			break
		}
		var vals []int
		switch a0 {
		case 0x0D33: // max texture size
			vals = []int{2048}
		case 0x0BA2: // viewport
			vals = g.vp[:]
		case 0x0C10: // scissor box
			vals = g.scissor[:]
		case 0x8069: // texture binding
			vals = []int{int(g.bound)}
		case 0x84E2, 0x0D31: // texture units, clip planes
			vals = []int{2}
		case 0x0BE1: // blend source factor
			vals = []int{int(g.blendS)}
		case 0x0BE0: // blend destination factor
			vals = []int{int(g.blendD)}
		case 0x0BC1: // alpha test function
			vals = []int{int(g.alphaFn)}
		case 0x0B74: // depth function
			vals = []int{int(g.depthFn)}
		case 0x0B72: // depth writes
			vals = []int{0}
			if g.depthMask {
				vals[0] = 1
			}
		case 0x0BA0: // matrix mode
			vals = []int{int(g.mode)}
			if g.paletteMatrix() != nil {
				vals[0] = paletteCap
			}
		case 0x8842: // palette size
			vals = []int{maxPalette}
		case 0x86A4: // matrices per vertex
			vals = []int{maxVertexUnits}
		case 0x0D50, 0x0D52, 0x0D53, 0x0D54, 0x0D55: // colour bits
			vals = []int{8}
		case 0x0D56: // depth bits
			vals = []int{16}
		case 0x0D3A: // max viewport
			vals = []int{2048, 2048}
		default:
			vals = []int{0}
		}
		for i, v := range vals {
			out := uint32(v)
			switch name {
			case "glGetFloatv":
				out = math.Float32bits(float32(v))
			case "glGetFixedv":
				out = uint32(v << 16)
			case "glGetBooleanv":
				b := uint32(0)
				if v != 0 {
					b = 1
				}
				c.put8(a1+uint32(i), b)
				continue
			}
			c.put32(a1+uint32(i)*4, out)
		}
		if a0 == 0x0BC2 { // alpha test reference
			switch name {
			case "glGetFloatv":
				c.put32(a1, math.Float32bits(g.alphaRef))
			case "glGetFixedv", "glGetIntegerv":
				c.put32(a1, uint32(int32(g.alphaRef*65536)))
			}
		}

	// ---- matrices ----
	case "glMatrixMode":
		if a0 >= 0x1700 && a0 <= 0x1702 {
			g.mode = a0
			if e := palExts[g]; e != nil {
				e.mode = false
			}
		} else if a0 == paletteCap {
			g.palExt().mode = true
		}
	case "glLoadIdentity":
		*g.top() = ident()
	case "glPushMatrix":
		if g.paletteMatrix() != nil {
			break // the palette has no stack
		}
		s := &g.stacks[g.mode-0x1700]
		if len(*s) < 32 {
			*s = append(*s, (*s)[len(*s)-1])
		}
	case "glPopMatrix":
		if g.paletteMatrix() != nil {
			break
		}
		s := &g.stacks[g.mode-0x1700]
		if len(*s) > 1 {
			*s = (*s)[:len(*s)-1]
		}
	case "glLoadMatrixx", "glLoadMatrixf", "glMultMatrixx", "glMultMatrixf":
		raw := c.temp(a0, 64)
		if c.bad {
			return 0
		}
		var mm mat
		for i := 0; i < 16; i++ {
			v := uint32(raw[i*4]) | uint32(raw[i*4+1])<<8 | uint32(raw[i*4+2])<<16 | uint32(raw[i*4+3])<<24
			if name[len(name)-1] == 'x' {
				mm[i] = fx(v)
			} else {
				mm[i] = fl(v)
			}
		}
		if name[2] == 'L' {
			*g.top() = mm
		} else {
			*g.top() = g.top().mul(mm)
		}
	case "glTranslatex", "glTranslatef", "glScalex", "glScalef":
		conv := fx
		if name[len(name)-1] == 'f' {
			conv = fl
		}
		x, y, z := conv(a0), conv(a1), conv(a2)
		mm := ident()
		if name[2] == 'T' {
			mm[12], mm[13], mm[14] = x, y, z
		} else {
			mm[0], mm[5], mm[10] = x, y, z
		}
		*g.top() = g.top().mul(mm)
	case "glRotatex", "glRotatef":
		conv := fx
		if name[len(name)-1] == 'f' {
			conv = fl
		}
		ang, x, y, z := float64(conv(a0))*math.Pi/180, float64(conv(a1)), float64(conv(a2)), float64(conv(a3))
		if l := math.Sqrt(x*x + y*y + z*z); l > 0 {
			x, y, z = x/l, y/l, z/l
			s, co := math.Sin(ang), math.Cos(ang)
			t := 1 - co
			mm := mat{float32(t*x*x + co), float32(t*x*y + s*z), float32(t*x*z - s*y), 0,
				float32(t*x*y - s*z), float32(t*y*y + co), float32(t*y*z + s*x), 0,
				float32(t*x*z + s*y), float32(t*y*z - s*x), float32(t*z*z + co), 0, 0, 0, 0, 1}
			*g.top() = g.top().mul(mm)
		}
	case "glOrthox", "glOrthof", "glFrustumx", "glFrustumf":
		conv := fx
		if name[len(name)-1] == 'f' {
			conv = fl
		}
		l, r, b, t, n, f := conv(a0), conv(a1), conv(a2), conv(a3), conv(c.arg(4)), conv(c.arg(5))
		if c.bad || r == l || t == b || f == n {
			return 0
		}
		var mm mat
		if name[2] == 'O' {
			mm = mat{2 / (r - l), 0, 0, 0, 0, 2 / (t - b), 0, 0, 0, 0, -2 / (f - n), 0,
				-(r + l) / (r - l), -(t + b) / (t - b), -(f + n) / (f - n), 1}
		} else {
			mm = mat{2 * n / (r - l), 0, 0, 0, 0, 2 * n / (t - b), 0, 0,
				(r + l) / (r - l), (t + b) / (t - b), -(f + n) / (f - n), -1, 0, 0, -2 * f * n / (f - n), 0}
		}
		*g.top() = g.top().mul(mm)

	// ---- arrays and buffers ----
	case "glVertexPointer", "glColorPointer", "glTexCoordPointer":
		arr := &g.va
		if name[2] == 'C' {
			arr = &g.ca
		} else if name[2] == 'T' {
			arr = &g.ta
		}
		arr.size, arr.typ, arr.stride, arr.ptr, arr.buf = int(a0), a1, a2, a3, g.arrBuf
	case "glBindBuffer":
		if a0 == 0x8892 {
			g.arrBuf = a1
		} else if a0 == 0x8893 {
			g.elemBuf = a1
		}
	case "glGenBuffers", "glGenTextures":
		for i := uint32(0); i < a0 && i < 4096; i++ {
			if name == "glGenBuffers" {
				c.put32(a1+i*4, g.nextBuf+i)
			} else {
				c.put32(a1+i*4, g.nextTex+i)
			}
		}
		if !c.bad {
			if name == "glGenBuffers" {
				g.nextBuf += a0
			} else {
				g.nextTex += a0
			}
		}
	case "glDeleteBuffers", "glDeleteTextures":
		ids := c.bytes(a1, int(a0)*4)
		if c.bad {
			return 0
		}
		for i := 0; i+4 <= len(ids); i += 4 {
			id := uint32(ids[i]) | uint32(ids[i+1])<<8 | uint32(ids[i+2])<<16 | uint32(ids[i+3])<<24
			if name == "glDeleteBuffers" {
				delete(g.bufs, id)
			} else {
				delete(g.tex, id)
			}
		}
	case "glBufferData":
		id := g.elemBuf
		if a0 == 0x8892 {
			id = g.arrBuf
		}
		if a1 > 1<<28 {
			return 0 // larger than the console's memory
		}
		// Games refill the same buffers every frame: reuse the old storage
		// when it is big enough.
		data := g.bufs[id]
		if cap(data) >= int(a1) {
			data = data[:a1]
		} else {
			data = make([]byte, a1)
		}
		if a2 != 0 && a1 > 0 {
			c.read(a2, data)
		} else {
			clear(data)
		}
		if c.bad {
			return 0
		}
		g.bufs[id] = data
	case "glBufferSubData":
		data := c.temp(a3, int(a2))
		if c.bad {
			return 0
		}
		id := g.arrBuf
		if a0 == 0x8893 {
			id = g.elemBuf
		}
		if b := g.bufs[id]; int(a1)+len(data) <= len(b) {
			copy(b[a1:], data)
		}

	// ---- textures ----
	case "glBindTexture":
		g.bound = a1
		if g.tex[a1] == nil {
			g.tex[a1] = &texture{}
		}
	case "glTexParameteri", "glTexParameterx", "glTexParameterf":
		v := a2
		if name == "glTexParameterf" {
			v = uint32(fl(a2))
		}
		if t := g.tex[g.bound]; t != nil {
			t.setParam(a1, v)
		}
	case "glFogf", "glFogfv", "glFogx", "glFogxv":
		g.fogCall(name, c)
	case "glTexParameteriv", "glTexParameterxv", "glTexParameterfv":
		conv := func(v uint32) float32 {
			switch name {
			case "glTexParameterxv":
				return fx(v)
			case "glTexParameterfv":
				return fl(v)
			}
			return float32(int32(v))
		}
		t := g.tex[g.bound]
		if t == nil {
			return 0
		}
		if a1 == cropRectOES {
			var r [4]float32
			for i := range r {
				r[i] = conv(c.u32(a2 + uint32(4*i)))
			}
			if !c.bad {
				setCrop(t, r)
			}
			return 0
		}
		v := c.u32(a2)
		if c.bad {
			return 0
		}
		if name == "glTexParameterfv" {
			v = uint32(fl(v))
		}
		t.setParam(a1, v)
	case "glGetTexParameteriv", "glGetTexParameterxv", "glGetTexParameterfv":
		// Games save a filter or wrap mode, change it to draw text, and put
		// back what they read (Clam Prix does this every frame).
		t := g.tex[g.bound]
		if t == nil {
			return 0
		}
		if v, ok := t.param(a1); ok {
			if name == "glGetTexParameterfv" {
				v = math.Float32bits(float32(v))
			}
			c.put32(a2, v)
		}
	case "glDrawTexiOES", "glDrawTexsOES", "glDrawTexxOES", "glDrawTexfOES":
		var v [5]float32
		for i := range v {
			x := c.arg(i)
			switch name {
			case "glDrawTexxOES":
				v[i] = fx(x)
			case "glDrawTexfOES":
				v[i] = fl(x)
			case "glDrawTexsOES":
				v[i] = float32(int16(x))
			default:
				v[i] = float32(int32(x))
			}
		}
		if !c.bad {
			g.drawTex(v[0], v[1], v[2], v[3], v[4])
		}
	case "glTexImage2D":
		level, w, h, format, typ, ptr := c.arg(1), int(c.arg(3)), int(c.arg(4)), c.arg(6), c.arg(7), c.arg(8)
		if c.bad || level != 0 || w <= 0 || h <= 0 || w > 4096 || h > 4096 {
			return 0
		}
		t := &texture{w: w, h: h, pix: make([]byte, w*h*4)}
		if old := g.tex[g.bound]; old != nil {
			t.linear, t.clampS, t.clampT = old.linear, old.clampS, old.clampT
		}
		if ptr != 0 {
			if !g.upload(c, t, 0, 0, w, h, format, typ, ptr) {
				return 0
			}
		}
		g.tex[g.bound] = t
	case "glTexSubImage2D":
		level, x, y, w, h, format, typ, ptr := c.arg(1), int(c.arg(2)), int(c.arg(3)), int(c.arg(4)), int(c.arg(5)), c.arg(6), c.arg(7), c.arg(8)
		t := g.tex[g.bound]
		if c.bad || level != 0 || t == nil || x < 0 || y < 0 || x+w > t.w || y+h > t.h {
			return 0
		}
		g.upload(c, t, x, y, w, h, format, typ, ptr)
	case "glCompressedTexImage2D":
		level, ifmt, w, h, size, ptr := int32(c.arg(1)), c.arg(2), int(c.arg(3)), int(c.arg(4)), int(c.arg(6)), c.arg(7)
		etc1 := ifmt == 0x8D64
		if c.bad || level != 0 {
			return 0 // only the base level is kept; mipmaps are not used
		}
		if w <= 0 || h <= 0 || w > 4096 || h > 4096 || size < 0 || size > 64<<20 || (!etc1 && (ifmt < 0x8B90 || ifmt > 0x8B99)) {
			g.warn("compressed texture format " + hex(ifmt))
			return 0
		}
		data := c.bytes(ptr, size)
		if c.bad {
			return 0
		}
		t := &texture{w: w, h: h, pix: make([]byte, w*h*4)}
		if old := g.tex[g.bound]; old != nil {
			t.linear, t.clampS, t.clampT = old.linear, old.clampS, old.clampT
		}
		if etc1 {
			decodeETC1(t, data)
		} else {
			decodePalette(t, ifmt, data)
		}
		g.tex[g.bound] = t

	// ---- drawing ----
	case "glDrawArrays":
		g.draw(c, a0, int(a1), int(a2), 0, 0, false)
	case "glDrawElements":
		g.draw(c, a0, 0, int(a1), a2, a3, true)
	case "glReadPixels":
		// x, y, w, h, format, type, pixels: return RGBA rows bottom-up
		x, y, w, h, ptr := int(a0), int(a1), int(a2), int(a3), c.arg(6)
		for j := 0; j < h && !c.bad; j++ {
			for i := 0; i < w && !c.bad; i++ {
				sx, sy := (x+i)*g.Scale, g.H-1-(y+j)*g.Scale
				var v uint32
				if sx >= 0 && sx < g.W && sy >= 0 && sy < g.H {
					p := g.color[(sy*g.W+sx)*4:]
					v = uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16 | uint32(p[3])<<24
				}
				c.put32(ptr+uint32(j*w+i)*4, v)
			}
		}

	case "glCullFace":
		cullOf(g).mode = a0
	case "glFrontFace":
		cullOf(g).front = a0
	case "glShadeModel", "glHint", "glFlush", "glFinish", "glDepthRangef", "glDepthRangex", "glClearDepthf", "glClearDepthx",
		"glStencilMask", "glStencilFunc", "glStencilOp", "glClearStencil", "glColorMask",
		"glBlendEquationOES":
		// accepted, no effect in this renderer
	default:
		if r, ok := g.fboCall(name, c); ok {
			return r
		}
		if r, ok := g.paletteCall(name, c); ok {
			return r
		}
		if r, ok := g.lightCall(name, c); ok {
			return r
		}
		if r, ok := g.primCall(name, c); ok {
			return r
		}
		g.warn(name)
	}
	return 0
}

func hex(v uint32) string {
	const d = "0123456789abcdef"
	s := ""
	for i := 28; i >= 0; i -= 4 {
		s += string(d[(v>>uint(i))&15])
	}
	return "0x" + s
}

func (g *GL) warn(s string) {
	if !g.warned[s] {
		g.warned[s] = true
		g.Log("gles: not implemented: " + s)
	}
}

func (g *GL) doClear(mask uint32) {
	sc := g.scaled(g.scissor)
	x0, y0, x1, y1 := 0, 0, g.W, g.H
	if g.caps[0x0C11] {
		x0, x1 = sc[0], sc[0]+sc[2]
		y1, y0 = g.H-sc[1], g.H-sc[1]-sc[3]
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
	}
	cb := [4]byte{}
	for i := range cb {
		v := g.clear[i]
		if v < 0 {
			v = 0
		} else if v > 1 {
			v = 1
		}
		cb[i] = byte(v*255 + 0.5)
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if mask&0x4000 != 0 {
				copy(g.color[(y*g.W+x)*4:], cb[:])
			}
			if mask&0x100 != 0 {
				g.depth[y*g.W+x] = 1
			}
		}
	}
}

// upload converts client pixel data into the texture's RGBA store.
func (g *GL) upload(c *call, t *texture, x0, y0, w, h int, format, typ, ptr uint32) bool {
	bpp := 4
	switch {
	case typ == 0x8363 || typ == 0x8033 || typ == 0x8034:
		bpp = 2
	case format == 0x1907:
		bpp = 3
	case format == 0x190A:
		bpp = 2
	case format == 0x1909 || format == 0x1906:
		bpp = 1
	}
	rowLen := (w*bpp + g.unpack - 1) / g.unpack * g.unpack
	data := c.bytes(ptr, rowLen*(h-1)+w*bpp)
	if c.bad {
		return false
	}
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			s := data[j*rowLen+i*bpp:]
			d := t.pix[((y0+j)*t.w+x0+i)*4:]
			switch {
			case typ == 0x8363:
				v := uint32(s[0]) | uint32(s[1])<<8
				d[0], d[1], d[2], d[3] = byte(v>>11<<3|v>>13), byte(v>>5&63<<2|v>>9&3), byte(v&31<<3|v>>2&7), 255
			case typ == 0x8033:
				v := uint32(s[0]) | uint32(s[1])<<8
				d[0], d[1], d[2], d[3] = byte(v>>12*17), byte(v>>8&15*17), byte(v>>4&15*17), byte(v&15*17)
			case typ == 0x8034:
				v := uint32(s[0]) | uint32(s[1])<<8
				d[0], d[1], d[2], d[3] = byte(v>>11<<3), byte(v>>6&31<<3), byte(v>>1&31<<3), byte(v&1*255)
			case format == 0x1908:
				d[0], d[1], d[2], d[3] = s[0], s[1], s[2], s[3]
			case format == 0x1907:
				d[0], d[1], d[2], d[3] = s[0], s[1], s[2], 255
			case format == 0x190A:
				d[0], d[1], d[2], d[3] = s[0], s[0], s[0], s[1]
			case format == 0x1909:
				d[0], d[1], d[2], d[3] = s[0], s[0], s[0], 255
			default: // alpha
				d[0], d[1], d[2], d[3] = 255, 255, 255, s[0]
			}
		}
	}
	return true
}

func decodePalette(t *texture, ifmt uint32, data []byte) {
	bits := 4
	if ifmt >= 0x8B95 {
		bits = 8
	}
	kind := (ifmt - 0x8B90) % 5 // RGB8, RGBA8, 565, RGBA4, 5551
	esz := []int{3, 4, 2, 2, 2}[kind]
	n := 1 << uint(bits)
	if len(data) < n*esz {
		return
	}
	pal := make([][4]byte, n)
	for i := 0; i < n; i++ {
		s := data[i*esz:]
		switch kind {
		case 0:
			pal[i] = [4]byte{s[0], s[1], s[2], 255}
		case 1:
			pal[i] = [4]byte{s[0], s[1], s[2], s[3]}
		case 2:
			v := uint32(s[0]) | uint32(s[1])<<8
			pal[i] = [4]byte{byte(v >> 11 << 3), byte(v >> 5 & 63 << 2), byte(v & 31 << 3), 255}
		case 3:
			v := uint32(s[0]) | uint32(s[1])<<8
			pal[i] = [4]byte{byte(v >> 12 * 17), byte(v >> 8 & 15 * 17), byte(v >> 4 & 15 * 17), byte(v & 15 * 17)}
		default:
			v := uint32(s[0]) | uint32(s[1])<<8
			pal[i] = [4]byte{byte(v >> 11 << 3), byte(v >> 6 & 31 << 3), byte(v >> 1 & 31 << 3), byte(v & 1 * 255)}
		}
	}
	px := data[n*esz:]
	for i := 0; i < t.w*t.h; i++ {
		var idx int
		if bits == 8 {
			if i >= len(px) {
				break
			}
			idx = int(px[i])
		} else {
			if i/2 >= len(px) {
				break
			}
			idx = int(px[i/2]>>uint(4-4*(i&1))) & 15
		}
		copy(t.pix[i*4:], pal[idx][:])
	}
}

func (g *GL) allocFronts() {
	g.fronts[0] = make([]byte, g.W*g.H*4)
	g.fronts[1] = make([]byte, g.W*g.H*4)
	if len(g.Front) == g.W*g.H*4 {
		copy(g.fronts[0], g.Front)
	}
	g.Front = g.fronts[0]
}

// scaled converts a guest rectangle (x, y, w, h) to buffer pixels.
func (g *GL) scaled(r [4]int) [4]int {
	return [4]int{r[0] * g.Scale, r[1] * g.Scale, r[2] * g.Scale, r[3] * g.Scale}
}

// SetScale changes the internal resolution. Drawing state is kept; the
// picture is black until the guest draws its next frame.
func (g *GL) SetScale(n int) {
	g.Flush()
	if n < 1 {
		n = 1
	}
	if n > 4 {
		n = 4
	}
	g.finishTarget()
	if n == g.Scale && len(g.color) == g.W*g.H*4 && len(g.fronts[0]) == g.W*g.H*4 {
		return
	}
	g.Scale, g.W, g.H = n, g.LW*n, g.LH*n
	g.color = make([]byte, g.W*g.H*4)
	g.depth = make([]float32, g.W*g.H)
	for i := range g.depth {
		g.depth[i] = 1
	}
	g.Front = nil
	g.allocFronts()
}

// SetSize changes the size of the surface the guest draws to. The default
// viewport and scissor follow it, as they do for a newly made surface.
func (g *GL) SetSize(w, h int) {
	g.Flush()
	if w < 16 || h < 16 || w > 1024 || h > 1024 || (w == g.LW && h == g.LH) {
		return
	}
	g.finishTarget()
	if g.vp == [4]int{0, 0, g.LW, g.LH} {
		g.vp = [4]int{0, 0, w, h}
	}
	if g.scissor == [4]int{0, 0, g.LW, g.LH} {
		g.scissor = [4]int{0, 0, w, h}
	}
	g.LW, g.LH = w, h
	g.W, g.H = w*g.Scale, h*g.Scale
	g.color = make([]byte, g.W*g.H*4)
	g.depth = make([]float32, g.W*g.H)
	for i := range g.depth {
		g.depth[i] = 1
	}
	g.Front = nil
	g.allocFronts()
}

// AfterRestore rebuilds buffers that are not part of a saved state.
func (g *GL) AfterRestore() {
	g.Flush()
	if g.Scale < 1 {
		g.Scale = 1
	}
	delete(fboExts, g)
	delete(palExts, g)
	delete(texExts, g)
	delete(lightExts, g)
	g.allocFronts()
}
