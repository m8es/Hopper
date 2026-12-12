package ios

// OpenGL ES 2.0: shader objects, programs, uniforms and vertex
// attributes. Drawing runs the vertex shader per vertex and the fragment
// shader symbolically once per draw (glsl.go), then rasterizes with the
// software rasterizer: the fragment shader's result becomes a per-pixel
// sum of texel × colour terms, or plain fixed-function texturing when it
// reduces to that.

import (
	"encoding/binary"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type glShader struct {
	typ uint32 // 0x8B31 vertex, 0x8B30 fragment
	src string
	sh  *glslShader
}

type glProgram struct {
	vs, fs   uint32
	vsh, fsh *glslShader
	linked   bool
	bound    map[string]uint32 // glBindAttribLocation
	attribs  map[string]uint32
	uniforms map[string]uint32 // name (and name[i]) → location
	uloc     []glUniform       // by location
	cache    map[string]*fragProg
	log      string
	// fragLocs are the locations the fragment shader reads (the cache key);
	// fragSh is the shader they were found for.
	fragLocs []int
	fragSh   *glslShader
	// vc and fc are the shaders compiled for plain numbers (nil when
	// they use something that form doesn't follow), with their frames
	// and uniform loaders
	vc, fc       *glslProg
	vfr, ffr     []float32
	vload, fload func(fr []float32)
	// fragGlobals are reused by per-vertex fragment runs
	fragGlobals   map[string]*glslVal
	fragGlobalsSh *glslShader
}

type glUniform struct {
	name string // the global
	idx  int    // array element
	typ  string
	val  []float32
}

type glAttrib struct {
	on   bool
	p    glPointer
	norm bool
	cur  [4]float32
}

// fragProg is a fragment shader reduced for one draw: out_j is the sum of
// w · T_a · C_b over terms[j].
type fragProg struct {
	terms   [4][]fragTerm
	usesTex bool
	texFrom string
	texUnit int
	cSlots  []string
	discard bool
	ok      bool
	// comp, when set, says the shader samples several units at the same
	// coordinates: T_k (k = 1..4) is channel comp[k-1].ch of the texture on
	// unit comp[k-1].unit (unit -1: unused), drawn from one combined texture.
	comp *[4]texSrc
	// reductions to fixed function
	modulate bool       // out = T ⊙ col, col from the slots/weights below
	plain    bool       // out = col, no texture
	colW     [4]float32 // weight per channel
	colSlot  [4]int     // C index per channel (0 = 1)
	// perVert: the shader does more than the terms can say (lighting with
	// max, dot, pow of its inputs), so it is run at each vertex with that
	// vertex's varyings, leaving only the texture symbolic; out_j is then
	// T_j · col_j + add_j, interpolated across the triangle.
	perVert bool
	skip    bool // per-vertex runs found something they can't follow
	// perPixel: run in compiled form at every pixel (glpixel.go): a shader
	// that isn't a sum of texel × colour terms even at one point
	// (signed-distance text, two textures, discard)
	perPixel bool
	checked  bool // perVert's linearity has been checked
	// alphaCut: drawn per vertex, but a pixel whose alpha comes out (all
	// but) 0 is discarded, as the shader does
	alphaCut bool
	// premul: per vertex as texel × colour, whose colour channels are
	// then multiplied by its alpha at each pixel (Unity's premultiplying
	// sprite and UI shaders: c = tex × col; c.rgb *= c.a)
	premul bool
	// single: the shader reads one texture, once
	single bool
}

type texSrc struct{ unit, ch int }

type fragTerm struct {
	a, b int
	w    float32
}

func reduceFrag(r *glslRun, out []sym) *fragProg {
	fp := &fragProg{usesTex: r.usesTex, texFrom: r.texFrom, texUnit: r.texUnit, cSlots: r.cSlots, discard: r.discard, ok: !r.unsure}
	for j := 0; j < 4 && j < len(out); j++ {
		if out[j].bad {
			fp.ok = false
		}
		for i, w := range out[j].weights() {
			if w != 0 {
				fp.terms[j] = append(fp.terms[j], fragTerm{a: i / 5, b: i % 5, w: w})
			}
		}
	}
	mod, plain := true, true
	for j := 0; j < 4; j++ {
		t := fp.terms[j]
		if len(t) == 0 {
			// a channel that is always 0 (Unity's combiners leave alpha
			// out): modulating by a colour of 0 gives the same
			fp.colW[j], fp.colSlot[j] = 0, 0
			continue
		}
		if len(t) != 1 {
			mod, plain = false, false
			break
		}
		fp.colW[j], fp.colSlot[j] = t[0].w, t[0].b
		if t[0].a != 1+j {
			mod = false
		}
		if t[0].a != 0 {
			plain = false
		}
	}
	fp.modulate = mod && fp.usesTex
	fp.plain = plain
	return fp
}

func registerGLES2(m *Machine, c func() *glCtx) {
	reg := m.Register
	shaders := map[uint32]*glShader{}
	programs := map[uint32]*glProgram{}
	m.glPrograms = programs
	var nextObj uint32 = 0x100
	reg("_glCreateShader", func(m *Machine) {
		nextObj++
		shaders[nextObj] = &glShader{typ: m.Arg(0)}
		m.Ret(nextObj)
	})
	reg("_glShaderSource", func(m *Machine) {
		s := shaders[m.Arg(0)]
		if s == nil {
			return
		}
		n, strs, lens := int(m.Arg(1)), m.Arg(2), m.Arg(3)
		var b strings.Builder
		for i := 0; i < n && i < 64; i++ {
			p := m.r32(strs + uint32(4*i))
			l := -1
			if lens != 0 {
				l = int(int32(m.r32(lens + uint32(4*i))))
			}
			if l < 0 {
				b.WriteString(m.cstring(p))
			} else {
				bs := make([]byte, l)
				for k := range bs {
					bs[k] = m.r8(p + uint32(k))
				}
				b.Write(bs)
			}
		}
		s.src = b.String()
	})
	reg("_glCompileShader", func(m *Machine) {
		if s := shaders[m.Arg(0)]; s != nil {
			// GL ES 2 has one colour output: gl_FragData[0] is gl_FragColor
			s.sh = parseGLSL(strings.ReplaceAll(s.src, "gl_FragData[0]", "gl_FragColor"))
			s.sh.src = s.src
			if pixDebugSrc != nil {
				pixDebugSrc[s.sh] = s.src
			}
			if s.sh.err != "" {
				m.logOnce("gl: shader not understood: " + s.sh.err)
			}
		}
	})
	reg("_glCreateProgram", func(m *Machine) {
		nextObj++
		programs[nextObj] = &glProgram{bound: map[string]uint32{}, attribs: map[string]uint32{}, uniforms: map[string]uint32{},
			cache: map[string]*fragProg{}}
		m.Ret(nextObj)
	})
	reg("_glAttachShader", func(m *Machine) {
		p, s := programs[m.Arg(0)], shaders[m.Arg(1)]
		if p == nil || s == nil {
			return
		}
		if s.typ == 0x8B31 {
			p.vs = m.Arg(1)
		} else {
			p.fs = m.Arg(1)
		}
	})
	reg("_glDetachShader", func(m *Machine) {})
	reg("_glDeleteShader", func(m *Machine) {})
	reg("_glDeleteProgram", func(m *Machine) { delete(programs, m.Arg(0)) })
	reg("_glBindAttribLocation", func(m *Machine) {
		if p := programs[m.Arg(0)]; p != nil {
			p.bound[m.cstring(m.Arg(2))] = m.Arg(1)
		}
	})
	reg("_glLinkProgram", func(m *Machine) {
		p := programs[m.Arg(0)]
		if p == nil {
			return
		}
		p.vsh, p.fsh = nil, nil
		if s := shaders[p.vs]; s != nil {
			p.vsh = s.sh
		}
		if s := shaders[p.fs]; s != nil {
			p.fsh = s.sh
		}
		p.attribs = map[string]uint32{}
		p.uniforms = map[string]uint32{}
		p.uloc = nil
		p.cache = map[string]*fragProg{}
		p.fragLocs = nil
		used := map[uint32]bool{}
		for n, l := range p.bound {
			used[l] = true
			p.attribs[n] = l
		}
		seen := map[string]bool{}
		for _, sh := range []*glslShader{p.vsh, p.fsh} {
			if sh == nil {
				continue
			}
			for _, g := range sh.globals {
				switch g.qual {
				case "attribute":
					if _, ok := p.attribs[g.name]; !ok {
						l := uint32(0)
						for used[l] {
							l++
						}
						used[l] = true
						p.attribs[g.name] = l
					}
				case "uniform":
					if seen[g.name] {
						continue
					}
					seen[g.name] = true
					n := max(g.arr, 1)
					for i := 0; i < n; i++ {
						loc := uint32(len(p.uloc))
						p.uloc = append(p.uloc, glUniform{name: g.name, idx: i, typ: g.typ, val: make([]float32, glslSize(g.typ))})
						if i == 0 {
							p.uniforms[g.name] = loc
						}
						if g.arr > 0 {
							p.uniforms[g.name+"["+strconv.Itoa(i)+"]"] = loc
						}
					}
				}
			}
		}
		p.linked = p.vsh != nil && p.fsh != nil && p.vsh.err == "" && p.fsh.err == ""
		p.vc, p.fc = nil, nil
		if p.linked && !noCompiledGLSL {
			if p.vc = compileGLSL(p.vsh, false); p.vc != nil {
				p.vfr, p.vload = p.vc.NewFrame(), p.vc.uniformLoader(p.vsh, p)
			}
			if p.fc = compileGLSL(p.fsh, true); p.fc != nil {
				p.ffr, p.fload = p.fc.NewFrame(), p.fc.uniformLoader(p.fsh, p)
			}
		}
		if !p.linked {
			p.log = "shader not understood"
		}
	})
	reg("_glUseProgram", func(m *Machine) { c().prog = m.Arg(0) })
	reg("_glValidateProgram", func(m *Machine) {})
	reg("_glReleaseShaderCompiler", func(m *Machine) {})
	reg("_glIsProgram", func(m *Machine) { _, ok := programs[m.Arg(0)]; m.Ret(b2w(ok)) })
	reg("_glIsShader", func(m *Machine) { _, ok := shaders[m.Arg(0)]; m.Ret(b2w(ok)) })

	reg("_glGetAttribLocation", func(m *Machine) {
		p := programs[m.Arg(0)]
		if p == nil {
			m.Ret(0xffffffff)
			return
		}
		if l, ok := p.attribs[m.cstring(m.Arg(1))]; ok {
			m.Ret(l)
			return
		}
		m.Ret(0xffffffff)
	})
	reg("_glGetUniformLocation", func(m *Machine) {
		p := programs[m.Arg(0)]
		if p == nil {
			m.Ret(0xffffffff)
			return
		}
		if l, ok := p.uniforms[m.cstring(m.Arg(1))]; ok {
			m.Ret(l)
			return
		}
		m.Ret(0xffffffff)
	})

	// uniforms
	setU := func(m *Machine, loc uint32, vals []float32) {
		g := c()
		p := programs[g.prog]
		if p == nil || int32(loc) < 0 {
			return
		}
		for int(loc) < len(p.uloc) && len(vals) > 0 {
			u := &p.uloc[loc]
			n := copy(u.val, vals)
			if n == 0 {
				break
			}
			vals = vals[n:]
			loc++
		}
	}
	floats := func(m *Machine, a uint32, n int) []float32 {
		out := make([]float32, n)
		for i := range out {
			out[i] = m.f32at(a + uint32(4*i))
		}
		return out
	}
	ints := func(m *Machine, a uint32, n int) []float32 {
		out := make([]float32, n)
		for i := range out {
			out[i] = float32(int32(m.r32(a + uint32(4*i))))
		}
		return out
	}
	for k := 1; k <= 4; k++ {
		k := k
		reg("_glUniform"+strconv.Itoa(k)+"f", func(m *Machine) {
			v := make([]float32, k)
			for i := range v {
				v[i] = m.ArgF(1 + i)
			}
			setU(m, m.Arg(0), v)
		})
		reg("_glUniform"+strconv.Itoa(k)+"i", func(m *Machine) {
			v := make([]float32, k)
			for i := range v {
				v[i] = float32(int32(m.Arg(1 + i)))
			}
			setU(m, m.Arg(0), v)
		})
		reg("_glUniform"+strconv.Itoa(k)+"fv", func(m *Machine) {
			setU(m, m.Arg(0), floats(m, m.Arg(2), k*int(min(m.Arg(1), 256))))
		})
		reg("_glUniform"+strconv.Itoa(k)+"iv", func(m *Machine) {
			setU(m, m.Arg(0), ints(m, m.Arg(2), k*int(min(m.Arg(1), 256))))
		})
	}
	for d := 2; d <= 4; d++ {
		d := d
		reg("_glUniformMatrix"+strconv.Itoa(d)+"fv", func(m *Machine) {
			n := int(min(m.Arg(1), 64))
			v := floats(m, m.Arg(3), d*d*n)
			if m.Arg(2) != 0 { // transpose
				for k := 0; k < n; k++ {
					b := v[k*d*d : (k+1)*d*d]
					t := append([]float32(nil), b...)
					for i := 0; i < d; i++ {
						for j := 0; j < d; j++ {
							b[i*d+j] = t[j*d+i]
						}
					}
				}
			}
			setU(m, m.Arg(0), v)
		})
	}

	// vertex attributes
	attr := func(i uint32) *glAttrib {
		g := c()
		if i >= uint32(len(g.attr)) {
			return &glAttrib{}
		}
		return &g.attr[i]
	}
	reg("_glEnableVertexAttribArray", func(m *Machine) { attr(m.Arg(0)).on = true })
	reg("_glDisableVertexAttribArray", func(m *Machine) { attr(m.Arg(0)).on = false })
	reg("_glVertexAttribPointer", func(m *Machine) {
		a := attr(m.Arg(0))
		a.p = glPointer{size: int(m.Arg(1)), typ: m.Arg(2), stride: m.Arg(4), ptr: m.Arg(5), buffer: c().arrayBuf}
		a.norm = m.Arg(3) != 0
	})
	for k := 1; k <= 4; k++ {
		k := k
		reg("_glVertexAttrib"+strconv.Itoa(k)+"f", func(m *Machine) {
			a := attr(m.Arg(0))
			a.cur = [4]float32{0, 0, 0, 1}
			for i := 0; i < k; i++ {
				a.cur[i] = m.ArgF(1 + i)
			}
		})
		reg("_glVertexAttrib"+strconv.Itoa(k)+"fv", func(m *Machine) {
			a := attr(m.Arg(0))
			a.cur = [4]float32{0, 0, 0, 1}
			for i := 0; i < k; i++ {
				a.cur[i] = m.f32at(m.Arg(1) + uint32(4*i))
			}
		})
	}

	iv := func(m *Machine) {
		v := uint32(0)
		switch m.Arg(1) {
		case 0x8B81, 0x8B83, 0x8B4F: // compile / validate status, shader type
			v = 1
			if s := shaders[m.Arg(0)]; s != nil && m.Arg(1) == 0x8B81 && s.sh != nil && s.sh.err != "" {
				v = 0
			}
		case 0x8B82: // link status
			v = 1
		case 0x8B86: // active uniforms
			if p := programs[m.Arg(0)]; p != nil {
				v = uint32(len(p.activeUniforms()))
			}
		case 0x8B89: // active attributes
			if p := programs[m.Arg(0)]; p != nil {
				v = uint32(len(p.activeAttribs()))
			}
		case 0x8B87, 0x8B8A: // longest uniform / attribute name, with its NUL
			if p := programs[m.Arg(0)]; p != nil {
				list := p.activeUniforms()
				if m.Arg(1) == 0x8B8A {
					list = p.activeAttribs()
				}
				for _, a := range list {
					v = max(v, uint32(len(a.name)+1))
				}
			}
		}
		m.w32(m.Arg(2), v)
	}
	reg("_glGetShaderiv", iv)
	reg("_glGetProgramiv", iv)
	log := func(m *Machine) {
		if m.Arg(2) != 0 {
			m.w32(m.Arg(2), 0)
		}
		if m.Arg(3) != 0 && m.Arg(1) > 0 {
			m.w8(m.Arg(3), 0)
		}
	}
	reg("_glGetShaderInfoLog", log)
	reg("_glGetProgramInfoLog", log)
	reg("_glGetShaderSource", log)
	// glGetActiveUniform / glGetActiveAttrib(program, index, bufSize,
	// length, size, type, name)
	active := func(m *Machine, list []activeVar) {
		i := int(m.Arg(1))
		if i < 0 || i >= len(list) {
			if c().err == 0 {
				c().err = 0x0501 // GL_INVALID_VALUE
			}
			return
		}
		v := list[i]
		n := min(len(v.name), max(int(m.Arg(2))-1, 0))
		if out := m.Arg(6); out != 0 && m.Arg(2) > 0 {
			copy(m.RAM[out:], v.name[:n])
			m.w8(out+uint32(n), 0)
		}
		if m.Arg(3) != 0 {
			m.w32(m.Arg(3), uint32(n))
		}
		if m.Arg(4) != 0 {
			m.w32(m.Arg(4), uint32(v.size))
		}
		if m.Arg(5) != 0 {
			m.w32(m.Arg(5), glslTypeEnum(v.typ))
		}
	}
	reg("_glGetActiveUniform", func(m *Machine) {
		if p := programs[m.Arg(0)]; p != nil {
			active(m, p.activeUniforms())
		}
	})
	reg("_glGetActiveAttrib", func(m *Machine) {
		if p := programs[m.Arg(0)]; p != nil {
			active(m, p.activeAttribs())
		}
	})
	reg("_glGetVertexAttribiv", func(m *Machine) { m.w32(m.Arg(2), 0) })
	reg("_glGetShaderPrecisionFormat", func(m *Machine) {
		if m.Arg(2) != 0 {
			m.w32(m.Arg(2), 127)
			m.w32(m.Arg(2)+4, 127)
		}
		if m.Arg(3) != 0 {
			m.w32(m.Arg(3), 23)
		}
	})
}

// activeVar is a uniform or attribute as glGetActiveUniform/Attrib report it.
type activeVar struct {
	name string
	typ  string
	size int
}

// activeUniforms lists the program's uniforms, one per variable (an
// array is reported once, as name[0] with its length).
func (p *glProgram) activeUniforms() []activeVar {
	var out []activeVar
	idx := map[string]int{}
	for _, u := range p.uloc {
		if k, ok := idx[u.name]; ok {
			out[k].size++
			continue
		}
		idx[u.name] = len(out)
		out = append(out, activeVar{name: u.name, typ: u.typ, size: 1})
	}
	for i := range out {
		if _, arr := p.uniforms[out[i].name+"[0]"]; arr {
			out[i].name += "[0]"
		}
	}
	return out
}

// activeAttribs lists the vertex shader's attributes in declaration order.
func (p *glProgram) activeAttribs() []activeVar {
	var out []activeVar
	if p.vsh == nil {
		return nil
	}
	for _, g := range p.vsh.globals {
		if g.qual == "attribute" {
			out = append(out, activeVar{name: g.name, typ: g.typ, size: 1})
		}
	}
	return out
}

// glslTypeEnum is the GL enum for a GLSL type name.
func glslTypeEnum(t string) uint32 {
	switch t {
	case "float":
		return 0x1406
	case "int":
		return 0x1404
	case "bool":
		return 0x8B56
	case "vec2":
		return 0x8B50
	case "vec3":
		return 0x8B51
	case "vec4":
		return 0x8B52
	case "ivec2":
		return 0x8B53
	case "ivec3":
		return 0x8B54
	case "ivec4":
		return 0x8B55
	case "bvec2":
		return 0x8B57
	case "bvec3":
		return 0x8B58
	case "bvec4":
		return 0x8B59
	case "mat2":
		return 0x8B5A
	case "mat3":
		return 0x8B5B
	case "mat4":
		return 0x8B5C
	case "sampler2D":
		return 0x8B5E
	case "samplerCube":
		return 0x8B60
	}
	return 0x1406
}

func uniformVal(u *glUniform) *glslVal {
	v := newVal(u.typ)
	for i := range v.c {
		if i < len(u.val) {
			v.c[i] = symConst(u.val[i])
		}
	}
	return v
}

// globalsFor sets up a shader run's globals: uniforms, and zeroed
// everything else.
func (p *glProgram) globalsFor(sh *glslShader, frag bool) map[string]*glslVal {
	gl := map[string]*glslVal{}
	for _, g := range sh.globals {
		switch g.qual {
		case "uniform":
			if loc, ok := p.uniforms[g.name]; ok && int(loc) < len(p.uloc) {
				gl[g.name] = uniformVal(&p.uloc[loc])
			} else {
				gl[g.name] = newVal(g.typ)
			}
		default:
			v := newVal(g.typ)
			if frag && g.qual == "varying" {
				v.from = "varying:" + g.name
			}
			gl[g.name] = v
		}
	}
	if frag {
		gl["gl_FragColor"] = newVal("vec4")
		gl["gl_FragCoord"] = newVal("vec4")
		gl["gl_FrontFacing"] = &glslVal{typ: "bool", c: []sym{symConst(1)}}
		gl["gl_PointCoord"] = newVal("vec2")
		gl["gl_FragDepthEXT"] = newVal("float")
	} else {
		gl["gl_Position"] = newVal("vec4")
		gl["gl_PointSize"] = &glslVal{typ: "float", c: []sym{symConst(1)}}
	}
	return gl
}

func (r *glslRun) runMain() (ok bool) {
	defer func() {
		if x := recover(); x != nil {
			if _, isRet := x.(glslReturn); isRet {
				ok = true
				return
			}
			ok = false
		}
	}()
	r.scopes = []map[string]*glslVal{{}}
	// const and initialised globals
	for _, g := range r.sh.globals {
		if g.init != nil && (g.qual == "const" || g.qual == "") {
			r.globals[g.name] = r.convert(r.eval(g.init), g.typ)
		}
	}
	r.exec(r.sh.funcs["main"].body)
	return true
}

// fragFor reduces the program's fragment shader for its current uniforms.
func (m *Machine) fragFor(p *glProgram) *fragProg {
	// Only the fragment shader's uniforms decide its reduction: the
	// vertex shader's (a matrix that changes every draw) would miss the
	// cache each time.
	if p.fragSh != p.fsh || p.fragLocs == nil {
		p.fragSh, p.fragLocs = p.fsh, []int{}
		names := map[string]bool{}
		for _, g := range p.fsh.globals {
			if g.qual == "uniform" {
				names[g.name] = true
			}
		}
		for i, u := range p.uloc {
			if names[u.name] {
				p.fragLocs = append(p.fragLocs, i)
			}
		}
	}
	var key []byte
	for _, i := range p.fragLocs {
		for _, f := range p.uloc[i].val {
			key = binary.LittleEndian.AppendUint32(key, math.Float32bits(f))
		}
	}
	if fp, ok := p.cache[string(key)]; ok {
		return fp
	}
	r := &glslRun{sh: p.fsh, frag: true, globals: p.globalsFor(p.fsh, true)}
	var fp *fragProg
	if !r.runMain() {
		fp = &fragProg{}
	} else if len(r.texUnits) > 1 {
		fp = p.combinedFrag(r)
	} else {
		fp = reduceFrag(r, r.globals["gl_FragColor"].c)
	}
	switch {
	case !fp.ok && r.sh.err == "" && p.fc != nil && p.vc != nil && fp.discard && !r.multiTex && len(r.texUnits) <= 1:
		// a shader that discards: usually only where the texture is clear
		// (Unity UI's alpha clip), which runs per vertex with that cut
		// made per pixel; the check at its first vertex decides
		fp = &fragProg{usesTex: r.usesTex, texFrom: r.texFrom, texUnit: r.texUnit, perVert: true, ok: true, alphaCut: true,
			single: r.usesTex && r.texLookups == 1}
	case !fp.ok && r.sh.err == "" && p.fc != nil && p.vc != nil && (r.multiTex || fp.discard || len(r.texUnits) > 1):
		fp = &fragProg{usesTex: r.usesTex, texFrom: r.texFrom, texUnit: r.texUnit, perPixel: true, ok: true}
	case !fp.ok && r.sh.err == "" && len(r.texUnits) <= 1 && !fp.discard:
		// run per vertex instead
		fp = &fragProg{usesTex: r.usesTex, texFrom: r.texFrom, texUnit: r.texUnit, perVert: true, ok: true, skip: r.multiTex,
			single: r.usesTex && r.texLookups == 1}
	}
	if !fp.ok {
		m.logOnce("gl: a fragment shader does more than Hopper follows; it is drawn approximately")
	}
	if len(p.cache) > 256 {
		p.cache = map[string]*fragProg{}
	}
	p.cache[string(key)] = fp
	return fp
}

// fragAtVertex runs the fragment shader with one vertex's varyings (the
// texture lookup stays symbolic) and returns the texel factor and the
// additive part per channel.
func (m *Machine) fragAtVertex(p *glProgram, fp *fragProg, vr *glslRun) (mul, add [4]float32) {
	if p.fragGlobals == nil || p.fragGlobalsSh != p.fsh {
		p.fragGlobalsSh = p.fsh
		p.fragGlobals = p.globalsFor(p.fsh, true)
	} else {
		// uniforms may have changed since
		for _, g := range p.fsh.globals {
			if g.qual == "uniform" {
				if loc, ok := p.uniforms[g.name]; ok && int(loc) < len(p.uloc) {
					p.fragGlobals[g.name] = uniformVal(&p.uloc[loc])
				}
			}
		}
	}
	gl := p.fragGlobals
	for _, g := range p.fsh.globals {
		if g.qual != "varying" {
			continue
		}
		v := newVal(g.typ)
		if src := vr.globals[g.name]; src != nil {
			for k := range v.c {
				if k < len(src.c) {
					v.c[k] = symConst(src.c[k].val())
				}
			}
		}
		if g.name == fp.texFrom {
			v.from = "varying:" + g.name
		}
		gl[g.name] = v
	}
	gl["gl_FragColor"] = newVal("vec4")
	r := &glslRun{sh: p.fsh, frag: true, globals: gl}
	if !r.runMain() {
		return [4]float32{1, 1, 1, 1}, [4]float32{}
	}
	out := gl["gl_FragColor"].c
	for j := 0; j < 4 && j < len(out); j++ {
		if out[j].bad || r.unsure {
			// a second texture (a projector's falloff) or the like: not
			// drawn rather than drawn wrongly
			fp.skip = true
		}
		if fp.usesTex {
			mul[j] = out[j].weights()[(j+1)*5]
		}
		add[j] = out[j].weights()[0]
	}
	return
}

// fragAtVertexC is fragAtVertex for a compiled shader: run with every
// texel 0 for the additive part, then with every texel 1 for the factor.
func fragAtVertexC(fc *glslProg, fr []float32, usesTex bool) (mul, add [4]float32) {
	// texels of 1 and ½ (a shader that cuts where alpha is 0 discards at 0)
	pr := fr[fc.probe : fc.probe+5]
	defer clear(pr)
	pr[0], pr[1], pr[2], pr[3], pr[4] = 1, 1, 1, 1, 1
	o := fc.globals["gl_FragColor"].off
	clear(fr[o : o+4])
	fc.Run(fr)
	var one [4]float32
	copy(one[:], fr[o:o+4])
	if !usesTex {
		return mul, one
	}
	pr[1], pr[2], pr[3], pr[4] = 0.5, 0.5, 0.5, 0.5
	clear(fr[o : o+4])
	fc.Run(fr)
	for j := 0; j < 4; j++ {
		mul[j] = 2 * (one[j] - fr[o+j])
		add[j] = one[j] - mul[j]
	}
	return
}

// fragPremulCol is fragPremulC's colour for a shader already known to be
// of that form (one run in place of three).
func fragPremulCol(fc *glslProg, fr []float32) (col [4]float32) {
	pr := fr[fc.probe : fc.probe+5]
	defer clear(pr)
	pr[0], pr[1], pr[2], pr[3], pr[4] = 1, 1, 1, 1, 1
	o := fc.globals["gl_FragColor"].off
	clear(fr[o : o+4])
	if !fc.Run(fr) {
		return col
	}
	col[3] = fr[o+3]
	if col[3] != 0 {
		for j := 0; j < 3; j++ {
			col[j] = fr[o+j] / col[3]
		}
	}
	return col
}

// fragPremulC reports whether a compiled fragment shader's colour is
// texel × colour with its colour channels then multiplied by its alpha, and
// that colour (straight, not premultiplied) at the frame's varyings.
func fragPremulC(fc *glslProg, fr []float32) (col [4]float32, ok bool) {
	o := fc.globals["gl_FragColor"].off
	run := func(t [4]float32) ([4]float32, bool) {
		pr := fr[fc.probe : fc.probe+5]
		defer clear(pr)
		pr[0] = 1
		copy(pr[1:], t[:])
		clear(fr[o : o+4])
		var r [4]float32
		if !fc.Run(fr) {
			return r, false
		}
		copy(r[:], fr[o:o+4])
		return r, true
	}
	one, ok := run([4]float32{1, 1, 1, 1})
	if !ok {
		return col, false
	}
	col[3] = one[3]
	if col[3] != 0 {
		for j := 0; j < 3; j++ {
			col[j] = one[j] / col[3]
		}
	}
	for _, t := range [][4]float32{{0.5, 0.25, 0.75, 0.6}, {0.2, 0.9, 0.4, 0.3}} {
		r, ok := run(t)
		if !ok {
			return col, false
		}
		a := t[3] * col[3]
		for j := 0; j < 4; j++ {
			want := a
			if j < 3 {
				want = t[j] * col[j] * a
			}
			if d := r[j] - want; d > 1e-3 || d < -1e-3 {
				return col, false
			}
		}
	}
	return col, true
}

// fragLinearC reports whether a compiled fragment shader's colour is a
// texel × colour sum at the frame's varyings: with every texel at ½ it is
// halfway between its values at 0 and 1.
//
// With cut (a shader that discards), the probes are ¼, ⅝ and 1, and the
// shader must discard at 0 and nowhere else: its discard is an alpha cut.
func fragLinearC(fc *glslProg, fr []float32, cut bool) bool {
	o := fc.globals["gl_FragColor"].off
	var res [3][4]float32
	pr := fr[fc.probe : fc.probe+5]
	defer clear(pr)
	probes := []float32{0, 0.5, 1}
	if cut {
		probes = []float32{0.25, 0.625, 1}
		pr[0], pr[1], pr[2], pr[3], pr[4] = 1, 0, 0, 0, 0
		clear(fr[o : o+4])
		if fc.Run(fr) {
			return false // not discarded where the texture is clear
		}
	}
	for i, probe := range probes {
		pr[0], pr[1], pr[2], pr[3], pr[4] = 1, probe, probe, probe, probe
		clear(fr[o : o+4])
		if !fc.Run(fr) {
			return false
		}
		copy(res[i][:], fr[o:o+4])
	}
	// the middle probe is a mix of the outer two
	f := (probes[1] - probes[0]) / (probes[2] - probes[0])
	for j := 0; j < 4; j++ {
		if d := res[1][j] - (res[0][j] + f*(res[2][j]-res[0][j])); d > 1e-3 || d < -1e-3 {
			return false
		}
	}
	return true
}

// noCompiledGLSL turns the compiled shader form off (tests compare).
var noCompiledGLSL bool

// combinedFrag reduces a fragment shader that samples several units at the
// same coordinates. Each lookup's part is found by running the shader with
// only that lookup giving its texture; every channel the shader uses then
// gets a channel of one combined texture. That holds when the result is a
// sum over the lookups (no lookup's value multiplies another's), and at
// most four channels are used in all.
func (p *glProgram) combinedFrag(first *glslRun) *fragProg {
	run := func(iso int) *glslRun {
		r := &glslRun{sh: p.fsh, frag: true, globals: p.globalsFor(p.fsh, true), isolate: iso}
		if !r.runMain() {
			return nil
		}
		return r
	}
	approx := func() *fragProg {
		fp := reduceFrag(first, first.globals["gl_FragColor"].c)
		fp.ok = false
		return fp
	}
	units := first.texUnits
	base := run(-1)
	if base == nil || first.unsure {
		return approx()
	}
	out := slices.Clone(base.globals["gl_FragColor"].c)
	var comp [4]texSrc
	for k := range comp {
		comp[k].unit = -1
	}
	used := 0
	for i, u := range units {
		r := run(i + 1)
		if r == nil || !slices.Equal(r.cSlots, first.cSlots) || r.unsure {
			return approx()
		}
		ri := r.globals["gl_FragColor"].c
		for j := range out {
			if j >= len(ri) {
				break
			}
			if ri[j].bad {
				out[j].bad = true
			}
			for a := 1; a < 5; a++ {
				for b := 0; b < 5; b++ {
					w := ri[j].weights()[a*5+b]
					if w == 0 {
						continue
					}
					slot := slices.Index(comp[:], texSrc{u, a - 1}) + 1
					if slot == 0 {
						if used == 4 {
							return approx()
						}
						comp[used] = texSrc{u, a - 1}
						used++
						slot = used
					}
					out[j] = out[j].with(slot*5+b, out[j].weights()[slot*5+b]+w)
				}
			}
		}
	}
	first.texUnit = units[0]
	fp := reduceFrag(first, out)
	fp.comp = &comp
	fp.modulate, fp.plain = false, false
	return fp
}

func (m *Machine) gl2Draw(g *glCtx, mode uint32, idx []int) {
	p := m.glPrograms[g.prog]
	if p == nil || !p.linked {
		if p != nil {
			m.logOnce("gl: drawing with a program that didn't link: " + p.log)
		}
		return
	}
	fp := m.fragFor(p)
	if fp.discard && len(fp.terms[3]) == 0 && !fp.perPixel || fp.skip {
		if gl2Debug != nil {
			gl2Debug(g, fp, nil, -len(idx))
		}
		return
	}
	if fp.comp != nil {
		m.rq.flush() // the combined texture is built over the last one
	}
	d := g.drawSetup2(fp)
	if d != nil {
		d.q = m.rq
	}
	if gl2Debug != nil {
		gl2Debug(g, fp, d, len(idx))
	}
	if d == nil {
		return
	}
	maxI := 0
	for _, i := range idx {
		maxI = max(maxI, i)
	}
	if maxI > 1<<20 {
		return
	}
	// slot k of the colour inputs is component c of varying v
	type slot struct {
		v string
		c int
	}
	var slots []slot
	for _, s := range fp.cSlots {
		i := strings.LastIndexByte(s, '.')
		k, _ := strconv.Atoi(s[i+1:])
		slots = append(slots, slot{s[:i], k})
	}
	vr := &glslRun{sh: p.vsh, globals: p.globalsFor(p.vsh, false)}
	var attrs []struct {
		name string
		a    *glAttrib
	}
	for _, gv := range p.vsh.globals {
		if gv.qual != "attribute" {
			continue
		}
		l := p.attribs[gv.name]
		var a *glAttrib
		if int(l) < len(g.attr) {
			a = &g.attr[l]
		} else {
			a = &glAttrib{cur: [4]float32{0, 0, 0, 1}}
		}
		attrs = append(attrs, struct {
			name string
			a    *glAttrib
		}{gv.name, a})
	}
	cache := make([]glVert, maxI+1)
	have := make([]bool, maxI+1)
	// compiled path
	vc := p.vc
	var vatt []struct {
		off, n int
		a      *glAttrib
	}
	var fcVary [][3]int // fragment offset, vertex offset, size
	pfr := p.ffr
	if vc != nil {
		p.vload(p.vfr)
		for _, at := range attrs {
			gv := vc.globals[at.name]
			vatt = append(vatt, struct {
				off, n int
				a      *glAttrib
			}{gv.off, glslSize(gv.typ), at.a})
		}
		if fp.perVert && p.fc != nil {
			p.fload(pfr)
			for _, gv := range p.fsh.globals {
				if gv.qual != "varying" {
					continue
				}
				if src, ok := vc.globals[gv.name]; ok {
					fcVary = append(fcVary, [3]int{p.fc.globals[gv.name].off, src.off, min(glslSize(gv.typ), glslSize(src.typ))})
				}
			}
		}
	}
	varyingIn := func(vfr []float32, name string) []float32 {
		if vc != nil {
			gv, ok := vc.globals[name]
			if !ok {
				return nil
			}
			return vfr[gv.off : gv.off+glslSize(gv.typ)]
		}
		if vv := vr.globals[name]; vv != nil {
			out := make([]float32, len(vv.c))
			for k := range vv.c {
				out[k] = vv.c[k].val()
			}
			return out
		}
		return nil
	}
	varying := func(name string) []float32 { return varyingIn(p.vfr, name) }
	// the fragment shader's varyings, as places in the vertex frame (-1:
	// one the vertex shader doesn't write)
	var pixVary []int
	if vc != nil {
		for _, gv := range p.fsh.globals {
			if gv.qual != "varying" {
				continue
			}
			n := glslSize(gv.typ)
			src, ok := vc.globals[gv.name]
			for k := 0; k < n; k++ {
				if ok && k < glslSize(src.typ) {
					pixVary = append(pixVary, src.off+k)
				} else {
					pixVary = append(pixVary, -1)
				}
			}
		}
	}
	// shade works vertex i out into v with the vertex frame vfr and the
	// fragment frame pfr (the program's own, or a goroutine's copies)
	shade := func(i int, v *glVert, vfr, pfr []float32) {
		if vc != nil {
			fr := vfr
			for _, at := range vatt {
				cur := at.a.cur
				if !at.a.on && cur == [4]float32{} {
					cur[3] = 1
				}
				for k := 0; k < at.n; k++ {
					f := float32(0)
					switch {
					case at.a.on && k < at.a.p.size:
						f = m.fetch(g, &at.a.p, i, k, at.a.norm)
					case at.a.on:
						if k == 3 {
							f = 1
						}
					case k < 4:
						f = cur[k]
					}
					fr[at.off+k] = f
				}
			}
			pos := vc.globals["gl_Position"].off
			clear(fr[pos : pos+4])
			vc.Run(fr)
			v.x, v.y, v.z, v.w = fr[pos], fr[pos+1], fr[pos+2], fr[pos+3]
		} else {
			for _, at := range attrs {
				val := vr.globals[at.name]
				cur := at.a.cur
				if !at.a.on && cur == [4]float32{} {
					cur[3] = 1
				}
				for k := range val.c {
					f := float32(0)
					switch {
					case at.a.on && k < at.a.p.size:
						f = m.fetch(g, &at.a.p, i, k, at.a.norm)
					case at.a.on:
						if k == 3 {
							f = 1
						}
					case k < 4:
						f = cur[k]
					}
					val.c[k] = symConst(f)
				}
			}
			pos := vr.globals["gl_Position"]
			for k := range pos.c {
				pos.c[k] = symConst(0)
			}
			vr.steps = 0
			vr.runMain()
			v.x, v.y, v.z, v.w = pos.c[0].val(), pos.c[1].val(), pos.c[2].val(), pos.c[3].val()
		}
		// colour inputs
		v.col = [4]float32{1, 1, 1, 1}
		var cs [5]float32
		cs[0] = 1
		for k, s := range slots {
			if vv := varyingIn(vfr, s.v); s.c < len(vv) {
				cs[1+k] = vv[s.c]
			}
		}
		switch {
		case fp.perPixel:
			v.vary = make([]float32, len(pixVary))
			for k, off := range pixVary {
				if off >= 0 {
					v.vary[k] = vfr[off]
				}
			}
		case fp.perVert && vc != nil && p.fc != nil:
			for _, f := range fcVary {
				copy(pfr[f[0]:f[0]+f[2]], vfr[f[1]:f[1]+f[2]])
			}
			if fp.premul {
				v.col = fragPremulCol(p.fc, pfr)
				v.add = [4]float32{}
			} else {
				v.col, v.add = fragAtVertexC(p.fc, pfr, fp.usesTex)
			}
		case fp.perVert:
			v.col, v.add = m.fragAtVertex(p, fp, vr)
		case fp.modulate || fp.plain:
			for j := 0; j < 4; j++ {
				v.col[j] = fp.colW[j] * cs[fp.colSlot[j]]
			}
		default:
			copy(v.col[:], cs[1:])
		}
		if fp.usesTex {
			if tv := varyingIn(vfr, fp.texFrom); len(tv) >= 2 {
				v.tc[0] = [2]float32{tv[0], tv[1]}
			}
		}
	}
	vert := func(i int) *glVert {
		if !have[i] {
			have[i] = true
			shade(i, &cache[i], p.vfr, pfr)
		}
		return &cache[i]
	}
	// a shader run per vertex must be a sum of texel × colour terms there;
	// one that isn't (text drawn from a distance field) runs per pixel
	if fp.perVert && !fp.checked && vc != nil && p.fc != nil && len(idx) > 0 && idx[0] >= 0 && idx[0] <= maxI {
		fp.checked = true
		vert(idx[0])
		for _, f := range fcVary {
			copy(pfr[f[0]:f[0]+f[2]], p.vfr[f[1]:f[1]+f[2]])
		}
		if !fragLinearC(p.fc, pfr, fp.alphaCut) {
			if _, ok := fragPremulC(p.fc, pfr); ok && !fp.alphaCut && fp.single {
				fp.premul = true
			} else {
				fp.perVert, fp.perPixel = false, true
			}
		}
		have[idx[0]] = false
	}
	d.premul = fp.premul
	if fp.perPixel {
		if vc == nil || p.fc == nil {
			return
		}
		p.fload(p.ffr)
		d.pix = newPixProg(g, p, fp)
		d.prog = nil
		d.units = nil
	}
	// a large mesh's vertices are worked out on every CPU first (compiled
	// shaders keep all their state in the frame they are given)
	if nw := min(runtime.NumCPU(), 8); vc != nil && nw > 1 && len(idx) >= vertParallelMin && !noParallelVerts && (!fp.perVert || p.fc != nil) {
		seen := make([]bool, maxI+1)
		var todo []int
		for _, i := range idx {
			if i >= 0 && i <= maxI && !seen[i] && !have[i] {
				seen[i] = true
				todo = append(todo, i)
			}
		}
		if len(todo) >= vertParallelMin {
			var wg sync.WaitGroup
			per := (len(todo) + nw - 1) / nw
			for w := 0; w < nw; w++ {
				part := todo[min(w*per, len(todo)):min((w+1)*per, len(todo))]
				if len(part) == 0 {
					continue
				}
				wg.Add(1)
				go func() {
					defer wg.Done()
					vfr := slices.Clone(p.vfr)
					var ffr []float32
					if pfr != nil {
						ffr = slices.Clone(pfr)
					}
					for _, i := range part {
						shade(i, &cache[i], vfr, ffr)
					}
				}()
			}
			wg.Wait()
			for _, i := range todo {
				have[i] = true
			}
		}
	}
	tri := func(a, b, c int) {
		if a > maxI || b > maxI || c > maxI || a < 0 || b < 0 || c < 0 {
			return
		}
		va, vb, vc := *vert(a), *vert(b), *vert(c)
		if fp.skip {
			return
		}
		if glDebug != nil {
			glDebug(g, &va, &vb, &vc, d)
		}
		d.clipTriangle(va, vb, vc)
	}
	n := len(idx)
	switch mode {
	case 4:
		for i := 0; i+2 < n; i += 3 {
			tri(idx[i], idx[i+1], idx[i+2])
		}
	case 5:
		for i := 0; i+2 < n; i++ {
			if i&1 == 0 {
				tri(idx[i], idx[i+1], idx[i+2])
			} else {
				tri(idx[i+1], idx[i], idx[i+2])
			}
		}
	case 6:
		for i := 1; i+1 < n; i++ {
			tri(idx[0], idx[i], idx[i+1])
		}
	case 1, 2, 3:
		lines(mode, idx, func(a, b int) {
			if a < 0 || b < 0 || a > maxI || b > maxI || fp.skip {
				return
			}
			d.line(*vert(a), *vert(b))
		})
	case 0:
		for _, i := range idx {
			if i < 0 || i > maxI {
				continue
			}
			v := *vert(i)
			if v.w <= 0 {
				continue
			}
			s := float32(1)
			if ps := varying("gl_PointSize"); len(ps) > 0 {
				s = max(1, ps[0])
			}
			cx := (v.x/v.w+1)*d.vp[2]/2 + d.vp[0]
			cy := (v.y/v.w+1)*d.vp[3]/2 + d.vp[1]
			d.rect(cx-s/2, cy-s/2, cx+s/2, cy+s/2, v.z/v.w*0.5+0.5, v.col)
		}
	}
}

// drawSetup2 is drawSetup for a shader draw: the sampler's texture, and
// the reduced fragment program when it isn't plain texturing.
func (g *glCtx) drawSetup2(fp *fragProg) *drawState {
	saveOn := g.texOn
	g.texOn = [glUnits]bool{}
	d := g.drawSetup()
	g.texOn = saveOn
	if d == nil {
		return nil
	}
	d.units = nil
	if fp.usesTex {
		var t *glTex
		if fp.comp != nil {
			t = g.combine(fp.comp)
		} else if u := fp.texUnit; u >= 0 && u < glUnits {
			t = g.share.tex[g.texBound[u]]
		}
		// no texture bound: GL samples black
		if t != nil && t.w > 0 && len(t.pix) >= t.w*t.h*4 {
			env := simpleEnv(texEnv{mode: 0x2100, scaleRGB: 1, scaleA: 1})
			d.units = []drawUnit{{t: t, env: env, near: t.magF == 0x2600}}
		}
	}
	if !fp.modulate && !fp.plain {
		d.prog = fp
	}
	d.overOne = true
	if fp.plain {
		d.units = nil
	}
	return d
}

// combine builds the combined texture of a shader that samples several
// units: channel k of each texel comes from the texture comp[k] names, read
// at the same place (scaled, as the planes of a YUV picture differ in size).
func (g *glCtx) combine(comp *[4]texSrc) *glTex {
	var src [4]*glTex
	var big *glTex
	for k, c := range comp {
		if c.unit < 0 || c.unit >= glUnits {
			continue
		}
		t := g.share.tex[g.texBound[c.unit]]
		if t == nil || t.w == 0 || len(t.pix) < t.w*t.h*4 {
			continue
		}
		src[k] = t
		if big == nil || t.w*t.h > big.w*big.h {
			big = t
		}
	}
	if big == nil {
		return nil
	}
	ct := g.combined
	if ct == nil {
		ct = &glTex{}
		g.combined = ct
	}
	w, h := big.w, big.h
	ct.w, ct.h, ct.format = w, h, 0x1908
	ct.minF, ct.magF, ct.wrapS, ct.wrapT = big.minF, big.magF, big.wrapS, big.wrapT
	if cap(ct.pix) < w*h*4 {
		ct.pix = make([]byte, w*h*4)
	}
	ct.pix = ct.pix[:w*h*4]
	for k := 0; k < 4; k++ {
		t := src[k]
		if t == nil {
			v := byte(0)
			if k == 3 {
				v = 255
			}
			for i := k; i < len(ct.pix); i += 4 {
				ct.pix[i] = v
			}
			continue
		}
		ch := comp[k].ch
		if t.w == w && t.h == h {
			for i := 0; i < w*h; i++ {
				ct.pix[i*4+k] = t.pix[i*4+ch]
			}
			continue
		}
		for y := 0; y < h; y++ {
			row := (y * t.h / h) * t.w
			for x := 0; x < w; x++ {
				ct.pix[(y*w+x)*4+k] = t.pix[(row+x*t.w/w)*4+ch]
			}
		}
	}
	return ct
}

// progColour evaluates a reduced fragment program for one pixel.
func (fp *fragProg) eval(tex, col [4]float32) [4]float32 {
	t := [5]float32{1, tex[0], tex[1], tex[2], tex[3]}
	c := [5]float32{1, col[0], col[1], col[2], col[3]}
	var out [4]float32
	for j := 0; j < 4; j++ {
		var s float32
		for _, tm := range fp.terms[j] {
			s += tm.w * t[tm.a] * c[tm.b]
		}
		out[j] = min(max(s, 0), 1)
	}
	return out
}

// gl2Debug, when set (by tests), sees every ES 2 draw.
var gl2Debug func(g *glCtx, fp *fragProg, d *drawState, n int)

// vertParallelMin is the fewest vertices worth sharing out between CPUs.
const vertParallelMin = 192

// noParallelVerts works every vertex out on the calling goroutine (tests
// compare).
var noParallelVerts bool
