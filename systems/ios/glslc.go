package ios

// A compiled, plain-number form of a GLSL shader. The symbolic evaluator
// (glsl.go) works out what a fragment shader does with its inputs; when
// every input is a number (a vertex shader, or a fragment shader run at
// one vertex) this form gives the same result much faster: variables are
// places in one []float32 frame, fixed when the shader is compiled, and
// each expression is a function writing its result to its own place.

import (
	"math"
	"strings"
)

type cVar struct {
	typ string
	off int
	arr int // elements, for arrays
}

// cv is a compiled expression: run (nil when nothing needs doing) leaves
// its value at fr[off : off+n].
type cv struct {
	typ string
	n   int
	off int
	arr int
	run func(fr []float32)
}

// cl is an assignment target: element (fixed, or dyn's value when dyn is
// set) of an array of stride floats from base, components idx of it.
type cl struct {
	base, stride, nel int
	dyn               *cv
	idx               []int
	typ               string
}

const (
	cNext = iota
	cBreak
	cCont
	cRet
	cDiscard
)

type cFunc struct {
	f      *glslFunc
	params []cVar
	ret    cVar
	body   func(fr []float32) int
	busy   bool
}

type glslProg struct {
	size   int
	consts []struct {
		off int
		v   float32
	}
	globals map[string]cVar
	main    func(fr []float32) int
	init    func(fr []float32)
	// tex samples a texture for a lookup: unit, coordinates, result (4)
	tex func(unit int, coord []float32, out []float32)
	// probe is five frame slots: when the first is not 0, every texture2D
	// lookup gives the texel in the other four (the fixed texels a shader
	// is tried with at a vertex, in the frame so that several goroutines
	// can each try their own)
	probe int
	// texFr, when set, does the lookups of frames whose ctx slot is not 0
	// (a frame says whose textures it samples: draws of one program may
	// be queued together, each with its own textures)
	texFr func(fr []float32, unit int, coord []float32, out []float32)
	// cubeFr does textureCube lookups (coord: a direction) the same way
	cubeFr func(fr []float32, unit int, coord []float32, out []float32)
	ctx    int
	// disc is the frame slot set when the shader discarded (in the
	// frame, so that frames can run on several goroutines at once)
	disc int
}

type glslComp struct {
	sh     *glslShader
	p      *glslProg
	scopes []map[string]cVar
	funcs  map[string]*cFunc
	fn     *cFunc // the function being compiled
}

func (c *glslComp) alloc(n int) int {
	o := c.p.size
	c.p.size += max(n, 1)
	return o
}

func (c *glslComp) konst(v float32) int {
	o := c.alloc(1)
	c.p.consts = append(c.p.consts, struct {
		off int
		v   float32
	}{o, v})
	return o
}

func (c *glslComp) lookup(name string) (cVar, bool) {
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if v, ok := c.scopes[i][name]; ok {
			return v, true
		}
	}
	v, ok := c.p.globals[name]
	return v, ok
}

// glslCompileErr is why the last shader wasn't compiled.
var glslCompileErr string

// compileGLSL compiles a parsed shader; nil when it uses something the
// compiled form doesn't follow.
func compileGLSL(sh *glslShader, frag bool) (p *glslProg) {
	if sh == nil || sh.err != "" || sh.funcs["main"] == nil {
		return nil
	}
	defer func() {
		if r := recover(); r != nil {
			glslCompileErr = toString(r)
			p = nil
		}
	}()
	p = &glslProg{globals: map[string]cVar{}}
	c := &glslComp{sh: sh, p: p, funcs: map[string]*cFunc{}}
	p.disc = c.alloc(1)
	p.ctx = c.alloc(1)
	p.probe = c.alloc(5)
	for _, g := range sh.globals {
		n := max(g.arr, 1)
		p.globals[g.name] = cVar{typ: g.typ, off: c.alloc(glslSize(g.typ) * n), arr: g.arr}
	}
	if frag {
		p.globals["gl_FragColor"] = cVar{typ: "vec4", off: c.alloc(4)}
		p.globals["gl_FragCoord"] = cVar{typ: "vec4", off: c.alloc(4)}
		p.globals["gl_FrontFacing"] = cVar{typ: "bool", off: c.konst(1)}
		p.globals["gl_PointCoord"] = cVar{typ: "vec2", off: c.alloc(2)}
		p.globals["gl_FragDepthEXT"] = cVar{typ: "float", off: c.alloc(1)} // written, not used
	} else {
		p.globals["gl_Position"] = cVar{typ: "vec4", off: c.alloc(4)}
		p.globals["gl_PointSize"] = cVar{typ: "float", off: c.alloc(1)}
	}
	var inits []func(fr []float32)
	for _, g := range sh.globals {
		if g.init == nil || g.qual != "const" && g.qual != "" {
			continue
		}
		e := c.expr(g.init)
		dst := p.globals[g.name]
		n := glslSize(g.typ)
		inits = append(inits, func(fr []float32) {
			if e.run != nil {
				e.run(fr)
			}
			bcopy(fr, dst.off, n, e)
		})
	}
	p.init = func(fr []float32) {
		for _, f := range inits {
			f(fr)
		}
	}
	m := c.function("main")
	p.main = func(fr []float32) int {
		fr[p.disc] = 0
		return m.body(fr)
	}
	return p
}

// bcopy copies e's value to dst (n floats), repeating a scalar.
func bcopy(fr []float32, dst, n int, e cv) {
	if e.n == 1 {
		v := fr[e.off]
		for i := 0; i < n; i++ {
			fr[dst+i] = v
		}
		return
	}
	if dst == e.off {
		return
	}
	copy(fr[dst:dst+min(n, e.n)], fr[e.off:e.off+min(n, e.n)])
}

// NewFrame makes a frame for running the program.
func (p *glslProg) NewFrame() []float32 {
	fr := make([]float32, p.size)
	for _, k := range p.consts {
		fr[k.off] = k.v
	}
	return fr
}

// Run runs main; false when the shader discarded.
func (p *glslProg) Run(fr []float32) bool {
	p.init(fr)
	p.main(fr)
	return fr[p.disc] == 0
}

// uniformLoader copies a program's uniform values into a frame.
func (p *glslProg) uniformLoader(sh *glslShader, gp *glProgram) func(fr []float32) {
	type u struct{ off, sz, loc, n int }
	var us []u
	for _, g := range sh.globals {
		if g.qual != "uniform" {
			continue
		}
		loc, ok := gp.uniforms[g.name]
		if !ok {
			continue
		}
		us = append(us, u{p.globals[g.name].off, glslSize(g.typ), int(loc), max(g.arr, 1)})
	}
	return func(fr []float32) {
		for _, x := range us {
			for i := 0; i < x.n && x.loc+i < len(gp.uloc); i++ {
				copy(fr[x.off+i*x.sz:x.off+i*x.sz+x.sz], gp.uloc[x.loc+i].val)
			}
		}
	}
}

func (c *glslComp) function(name string) *cFunc {
	if f := c.funcs[name]; f != nil {
		if f.busy {
			panic("glsl: recursion")
		}
		return f
	}
	gf := c.sh.funcs[name]
	if gf == nil || gf.body == nil {
		panic("glsl: no function " + name)
	}
	f := &cFunc{f: gf, busy: true}
	c.funcs[name] = f
	sc := map[string]cVar{}
	for _, pa := range gf.params {
		v := cVar{typ: pa.typ, off: c.alloc(glslSize(pa.typ))}
		f.params = append(f.params, v)
		if pa.name != "" {
			sc[pa.name] = v
		}
	}
	f.ret = cVar{typ: gf.ret, off: c.alloc(glslSize(gf.ret))}
	saveS, saveF := c.scopes, c.fn
	c.scopes, c.fn = []map[string]cVar{sc}, f
	f.body = c.stmt(gf.body)
	c.scopes, c.fn = saveS, saveF
	f.busy = false
	return f
}

func seq(fs []func(fr []float32) int) func(fr []float32) int {
	switch len(fs) {
	case 0:
		return func(fr []float32) int { return cNext }
	case 1:
		return fs[0]
	}
	return func(fr []float32) int {
		for _, f := range fs {
			if r := f(fr); r != cNext {
				return r
			}
		}
		return cNext
	}
}

func (c *glslComp) stmt(n *glslNode) func(fr []float32) int {
	if n == nil {
		return func(fr []float32) int { return cNext }
	}
	switch n.kind {
	case "block":
		if n.op != "decls" {
			c.scopes = append(c.scopes, map[string]cVar{})
			defer func() { c.scopes = c.scopes[:len(c.scopes)-1] }()
		}
		var fs []func(fr []float32) int
		for _, k := range n.kids {
			fs = append(fs, c.stmt(k))
		}
		return seq(fs)
	case "decl":
		sz := glslSize(n.typ)
		v := cVar{typ: n.typ, off: c.alloc(sz)}
		if len(n.kids) == 0 {
			c.scopes[len(c.scopes)-1][n.name] = v
			return func(fr []float32) int {
				clear(fr[v.off : v.off+sz])
				return cNext
			}
		}
		e := c.expr(n.kids[0])
		c.scopes[len(c.scopes)-1][n.name] = v
		return func(fr []float32) int {
			if e.run != nil {
				e.run(fr)
			}
			bcopy(fr, v.off, sz, e)
			return cNext
		}
	case "expr":
		e := c.expr(n.kids[0])
		if e.run == nil {
			return func(fr []float32) int { return cNext }
		}
		return func(fr []float32) int { e.run(fr); return cNext }
	case "if":
		cond := c.expr(n.kids[0])
		a := c.stmt(n.kids[1])
		b := func(fr []float32) int { return cNext }
		if len(n.kids) > 2 {
			b = c.stmt(n.kids[2])
		}
		return func(fr []float32) int {
			if cond.run != nil {
				cond.run(fr)
			}
			if fr[cond.off] != 0 {
				return a(fr)
			}
			return b(fr)
		}
	case "for":
		c.scopes = append(c.scopes, map[string]cVar{})
		defer func() { c.scopes = c.scopes[:len(c.scopes)-1] }()
		init := c.stmt(n.kids[0])
		var cond, step *cv
		if n.kids[1] != nil {
			e := c.expr(n.kids[1])
			cond = &e
		}
		if n.kids[2] != nil {
			e := c.expr(n.kids[2])
			step = &e
		}
		body := c.stmt(n.kids[3])
		return func(fr []float32) int {
			if r := init(fr); r != cNext {
				return r
			}
			for i := 0; i < 1024; i++ {
				if cond != nil {
					if cond.run != nil {
						cond.run(fr)
					}
					if fr[cond.off] == 0 {
						break
					}
				}
				r := body(fr)
				if r == cBreak {
					break
				}
				if r == cRet || r == cDiscard {
					return r
				}
				if step != nil && step.run != nil {
					step.run(fr)
				}
			}
			return cNext
		}
	case "ret":
		if len(n.kids) == 0 || c.fn == nil {
			return func(fr []float32) int { return cRet }
		}
		e := c.expr(n.kids[0])
		rv := c.fn.ret
		sz := glslSize(rv.typ)
		return func(fr []float32) int {
			if e.run != nil {
				e.run(fr)
			}
			bcopy(fr, rv.off, sz, e)
			return cRet
		}
	case "discard":
		p := c.p
		return func(fr []float32) int { fr[p.disc] = 1; return cDiscard }
	case "brk":
		return func(fr []float32) int { return cBreak }
	case "cont":
		return func(fr []float32) int { return cCont }
	}
	panic("glsl: statement " + n.kind)
}

func runAll(es ...cv) func(fr []float32) {
	var fs []func(fr []float32)
	for _, e := range es {
		if e.run != nil {
			fs = append(fs, e.run)
		}
	}
	switch len(fs) {
	case 0:
		return nil
	case 1:
		return fs[0]
	case 2:
		a, b := fs[0], fs[1]
		return func(fr []float32) { a(fr); b(fr) }
	}
	return func(fr []float32) {
		for _, f := range fs {
			f(fr)
		}
	}
}

func then(a func(fr []float32), b func(fr []float32)) func(fr []float32) {
	if a == nil {
		return b
	}
	return func(fr []float32) { a(fr); b(fr) }
}

func matDim(t string) int {
	switch t {
	case "mat2":
		return 2
	case "mat3":
		return 3
	case "mat4":
		return 4
	}
	return 0
}

func (c *glslComp) expr(n *glslNode) cv {
	switch n.kind {
	case "num":
		return cv{typ: "float", n: 1, off: c.konst(float32(n.num))}
	case "id":
		v, ok := c.lookup(n.name)
		if !ok {
			panic("glsl: unknown " + n.name)
		}
		return cv{typ: v.typ, n: glslSize(v.typ), off: v.off, arr: v.arr}
	case "field":
		b := c.expr(n.kids[0])
		idx := make([]int, len(n.name))
		contig := true
		for i := 0; i < len(n.name); i++ {
			k, ok := swizIdx[n.name[i]]
			if !ok || k >= b.n {
				panic("glsl: swizzle " + n.name)
			}
			idx[i] = k
			if i > 0 && k != idx[i-1]+1 {
				contig = false
			}
		}
		if contig {
			return cv{typ: vecType(len(idx)), n: len(idx), off: b.off + idx[0], run: b.run}
		}
		o := c.alloc(len(idx))
		bo := b.off
		return cv{typ: vecType(len(idx)), n: len(idx), off: o, run: then(b.run, func(fr []float32) {
			for i, k := range idx {
				fr[o+i] = fr[bo+k]
			}
		})}
	case "index":
		b := c.expr(n.kids[0])
		i := c.expr(n.kids[1])
		var et string
		var stride, nel int
		switch {
		case b.arr > 0:
			et, stride, nel = b.typ, glslSize(b.typ), b.arr
		case matDim(b.typ) > 0:
			d := matDim(b.typ)
			et, stride, nel = vecType(d), d, d
		default:
			et, stride, nel = "float", 1, b.n
		}
		if n.kids[1].kind == "num" {
			k := min(max(int(n.kids[1].num), 0), nel-1)
			return cv{typ: et, n: glslSize(et), off: b.off + k*stride, run: b.run}
		}
		sz := glslSize(et)
		o := c.alloc(sz)
		bo, io := b.off, i.off
		return cv{typ: et, n: sz, off: o, run: then(runAll(b, i), func(fr []float32) {
			k := min(max(int(fr[io]), 0), nel-1)
			copy(fr[o:o+sz], fr[bo+k*stride:bo+k*stride+sz])
		})}
	case "assign":
		rhs := n.kids[1]
		if n.op != "=" {
			rhs = &glslNode{kind: "bin", op: n.op[:1], kids: []*glslNode{n.kids[0], n.kids[1]}}
		}
		e := c.expr(rhs)
		l := c.lvalue(n.kids[0])
		// the value is kept: a = b = c, and a target that is also read
		o := c.alloc(e.n)
		eo, en := e.off, e.n
		store := c.storer(l, o, en)
		return cv{typ: e.typ, n: en, off: o, run: then(e.run, func(fr []float32) {
			copy(fr[o:o+en], fr[eo:eo+en])
			store(fr)
		})}
	case "cond":
		k := c.expr(n.kids[0])
		a := c.expr(n.kids[1])
		b := c.expr(n.kids[2])
		sz := max(a.n, b.n)
		o := c.alloc(sz)
		return cv{typ: a.typ, n: sz, off: o, run: func(fr []float32) {
			if k.run != nil {
				k.run(fr)
			}
			if fr[k.off] != 0 {
				if a.run != nil {
					a.run(fr)
				}
				bcopy(fr, o, sz, a)
			} else {
				if b.run != nil {
					b.run(fr)
				}
				bcopy(fr, o, sz, b)
			}
		}}
	case "un":
		switch n.op {
		case "+":
			return c.expr(n.kids[0])
		case "-", "!":
			e := c.expr(n.kids[0])
			o := c.alloc(e.n)
			eo, en := e.off, e.n
			if n.op == "-" {
				return cv{typ: e.typ, n: en, off: o, run: then(e.run, func(fr []float32) {
					for i := 0; i < en; i++ {
						fr[o+i] = -fr[eo+i]
					}
				})}
			}
			return cv{typ: "bool", n: 1, off: o, run: then(e.run, func(fr []float32) { fr[o] = b2f(fr[eo] == 0) })}
		case "++", "--":
			d := float32(1)
			if n.op == "--" {
				d = -1
			}
			return c.expr(&glslNode{kind: "assign", op: "+=", kids: []*glslNode{n.kids[0], {kind: "num", num: float64(d)}}})
		}
	case "post":
		cur := c.expr(n.kids[0])
		o := c.alloc(cur.n)
		co, cn := cur.off, cur.n
		d := 1.0
		if n.op == "--" {
			d = -1
		}
		inc := c.expr(&glslNode{kind: "assign", op: "+=", kids: []*glslNode{n.kids[0], {kind: "num", num: d}}})
		return cv{typ: cur.typ, n: cn, off: o, run: func(fr []float32) {
			if cur.run != nil {
				cur.run(fr)
			}
			copy(fr[o:o+cn], fr[co:co+cn])
			inc.run(fr)
		}}
	case "bin":
		return c.binary(n)
	case "call":
		return c.call(n)
	}
	panic("glsl: can't compile " + n.kind)
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

func (c *glslComp) lvalue(n *glslNode) cl {
	switch n.kind {
	case "id":
		v, ok := c.lookup(n.name)
		if !ok {
			panic("glsl: unknown " + n.name)
		}
		sz := glslSize(v.typ)
		idx := make([]int, sz)
		for i := range idx {
			idx[i] = i
		}
		return cl{base: v.off, stride: sz, nel: max(v.arr, 1), idx: idx, typ: v.typ}
	case "field":
		b := c.lvalue(n.kids[0])
		var idx []int
		for i := 0; i < len(n.name); i++ {
			k, ok := swizIdx[n.name[i]]
			if !ok || k >= len(b.idx) {
				panic("glsl: swizzle " + n.name)
			}
			idx = append(idx, b.idx[k])
		}
		b.idx, b.typ = idx, vecType(len(idx))
		return b
	case "index":
		b := c.lvalue(n.kids[0])
		var et string
		var k int
		dynamic := n.kids[1].kind != "num"
		if !dynamic {
			k = int(n.kids[1].num)
		}
		switch {
		case b.nel > 1 && b.dyn == nil && len(b.idx) == glslSize(b.typ):
			// an array element
			if dynamic {
				e := c.expr(n.kids[1])
				b.dyn = &e
			} else {
				b.base += min(max(k, 0), b.nel-1) * b.stride
			}
			b.nel = 1
			return b
		case matDim(b.typ) > 0 && !dynamic:
			d := matDim(b.typ)
			k = min(max(k, 0), d-1)
			b.idx, et = b.idx[k*d:k*d+d], vecType(d)
		case !dynamic:
			k = min(max(k, 0), len(b.idx)-1)
			b.idx, et = b.idx[k:k+1], "float"
		default:
			panic("glsl: dynamic index of a vector")
		}
		b.typ = et
		return b
	}
	panic("glsl: not assignable")
}

// storer stores n floats from fr[src:] (a scalar repeated) to l.
func (c *glslComp) storer(l cl, src, n int) func(fr []float32) {
	idx, base, stride, nel := l.idx, l.base, l.stride, l.nel
	if l.dyn != nil {
		d := *l.dyn
		nel = max(nel, 1)
		return func(fr []float32) {
			if d.run != nil {
				d.run(fr)
			}
			_ = nel
			b := base + int(fr[d.off])*stride
			for j, i := range idx {
				if b+i < 0 || b+i >= len(fr) {
					return
				}
				if n == 1 {
					fr[b+i] = fr[src]
				} else if j < n {
					fr[b+i] = fr[src+j]
				}
			}
		}
	}
	if n == 1 {
		return func(fr []float32) {
			v := fr[src]
			for _, i := range idx {
				fr[base+i] = v
			}
		}
	}
	return func(fr []float32) {
		for j, i := range idx {
			if j < n {
				fr[base+i] = fr[src+j]
			}
		}
	}
}

func (c *glslComp) binary(n *glslNode) cv {
	switch n.op {
	case ",":
		a, b := c.expr(n.kids[0]), c.expr(n.kids[1])
		b.run = runAll(a, b)
		return b
	case "&&", "||":
		a, b := c.expr(n.kids[0]), c.expr(n.kids[1])
		o := c.alloc(1)
		and := n.op == "&&"
		return cv{typ: "bool", n: 1, off: o, run: func(fr []float32) {
			if a.run != nil {
				a.run(fr)
			}
			x := fr[a.off] != 0
			if x != and {
				fr[o] = b2f(x)
				return
			}
			if b.run != nil {
				b.run(fr)
			}
			fr[o] = b2f(fr[b.off] != 0)
		}}
	}
	a, b := c.expr(n.kids[0]), c.expr(n.kids[1])
	pre := runAll(a, b)
	ao, bo, an, bn := a.off, b.off, a.n, b.n
	switch n.op {
	case "==", "!=":
		o := c.alloc(1)
		eq := n.op == "=="
		return cv{typ: "bool", n: 1, off: o, run: then(pre, func(fr []float32) {
			same := an == bn
			for i := 0; i < min(an, bn); i++ {
				same = same && fr[ao+i] == fr[bo+i]
			}
			fr[o] = b2f(same == eq)
		})}
	case "<", ">", "<=", ">=", "^^":
		o := c.alloc(1)
		var f func(x, y float32) bool
		switch n.op {
		case "<":
			f = func(x, y float32) bool { return x < y }
		case ">":
			f = func(x, y float32) bool { return x > y }
		case "<=":
			f = func(x, y float32) bool { return x <= y }
		case ">=":
			f = func(x, y float32) bool { return x >= y }
		default:
			f = func(x, y float32) bool { return (x != 0) != (y != 0) }
		}
		return cv{typ: "bool", n: 1, off: o, run: then(pre, func(fr []float32) { fr[o] = b2f(f(fr[ao], fr[bo])) })}
	}
	ad, bd := matDim(a.typ), matDim(b.typ)
	if n.op == "*" && (ad > 0 && b.n > 1 || bd > 0 && a.n > 1) {
		switch {
		case ad > 0 && bd > 0:
			d := ad
			o := c.alloc(d * d)
			return cv{typ: a.typ, n: d * d, off: o, run: then(pre, func(fr []float32) {
				var t [16]float32
				for col := 0; col < d; col++ {
					for row := 0; row < d; row++ {
						var x float32
						for k := 0; k < d; k++ {
							x += fr[ao+k*d+row] * fr[bo+col*d+k]
						}
						t[col*d+row] = x
					}
				}
				copy(fr[o:o+d*d], t[:d*d])
			})}
		case ad > 0:
			d := ad
			o := c.alloc(d)
			return cv{typ: vecType(d), n: d, off: o, run: then(pre, func(fr []float32) {
				var t [4]float32
				for row := 0; row < d; row++ {
					var x float32
					for k := 0; k < d && k < bn; k++ {
						x += fr[ao+k*d+row] * fr[bo+k]
					}
					t[row] = x
				}
				copy(fr[o:o+d], t[:d])
			})}
		default:
			d := bd
			o := c.alloc(d)
			return cv{typ: vecType(d), n: d, off: o, run: then(pre, func(fr []float32) {
				var t [4]float32
				for col := 0; col < d; col++ {
					var x float32
					for k := 0; k < d && k < an; k++ {
						x += fr[ao+k] * fr[bo+col*d+k]
					}
					t[col] = x
				}
				copy(fr[o:o+d], t[:d])
			})}
		}
	}
	sz := max(an, bn)
	typ := a.typ
	if bn > an {
		typ = b.typ
	}
	o := c.alloc(sz)
	sa, sb := 1, 1
	if an == 1 {
		sa = 0
	}
	if bn == 1 {
		sb = 0
	}
	var run func(fr []float32)
	switch n.op {
	case "+":
		run = func(fr []float32) {
			for i := 0; i < sz; i++ {
				fr[o+i] = fr[ao+i*sa] + fr[bo+i*sb]
			}
		}
	case "-":
		run = func(fr []float32) {
			for i := 0; i < sz; i++ {
				fr[o+i] = fr[ao+i*sa] - fr[bo+i*sb]
			}
		}
	case "*":
		run = func(fr []float32) {
			for i := 0; i < sz; i++ {
				fr[o+i] = fr[ao+i*sa] * fr[bo+i*sb]
			}
		}
	case "/":
		run = func(fr []float32) {
			for i := 0; i < sz; i++ {
				fr[o+i] = fr[ao+i*sa] / fr[bo+i*sb]
			}
		}
	default:
		panic("glsl: operator " + n.op)
	}
	if an > sz || bn > sz || an != 1 && an != sz || bn != 1 && bn != sz {
		panic("glsl: sizes")
	}
	return cv{typ: typ, n: sz, off: o, run: then(pre, run)}
}

func (c *glslComp) call(n *glslNode) cv {
	name := n.name
	if c.sh.funcs[name] != nil {
		f := c.function(name)
		var pre []func(fr []float32)
		var outs []func(fr []float32)
		for i, k := range n.kids {
			if i >= len(f.params) {
				break
			}
			pv := f.params[i]
			psz := glslSize(pv.typ)
			e := c.expr(k)
			pre = append(pre, func(fr []float32) {
				if e.run != nil {
					e.run(fr)
				}
				bcopy(fr, pv.off, psz, e)
			})
			if q := f.f.params[i].qual; q == "out" || q == "inout" {
				outs = append(outs, c.storer(c.lvalue(k), pv.off, psz))
			}
		}
		rsz := glslSize(f.ret.typ)
		o := c.alloc(rsz)
		ro := f.ret.off
		return cv{typ: f.ret.typ, n: rsz, off: o, run: func(fr []float32) {
			for _, p := range pre {
				p(fr)
			}
			// a function's places are its own: a call from inside it
			// (not allowed in GLSL) would share them
			f.body(fr)
			for _, s := range outs {
				s(fr)
			}
			copy(fr[o:o+rsz], fr[ro:ro+rsz])
		}}
	}
	var args []cv
	for _, k := range n.kids {
		args = append(args, c.expr(k))
	}
	pre := runAll(args...)
	switch name {
	case "float", "int", "bool", "vec2", "vec3", "vec4", "ivec2", "ivec3", "ivec4", "bvec2", "bvec3", "bvec4":
		typ := name
		switch name[0] {
		case 'i', 'b':
			if len(name) > 4 {
				typ = name[1:]
			}
		}
		if name == "int" || name == "bool" {
			typ = name
		}
		sz := glslSize(typ)
		if len(args) == 1 && args[0].n >= sz && name != "int" && name != "bool" {
			// a narrowing or same-size constructor: the first components
			return cv{typ: typ, n: sz, off: args[0].off, run: pre}
		}
		o := c.alloc(sz)
		conv := func(fr []float32) {}
		switch name {
		case "int":
			conv = func(fr []float32) { fr[o] = float32(math.Trunc(float64(fr[o]))) }
		case "bool":
			conv = func(fr []float32) { fr[o] = b2f(fr[o] != 0) }
		}
		return cv{typ: typ, n: sz, off: o, run: then(pre, func(fr []float32) {
			if len(args) == 1 && args[0].n == 1 {
				v := fr[args[0].off]
				for i := 0; i < sz; i++ {
					fr[o+i] = v
				}
				conv(fr)
				return
			}
			k := 0
			for _, a := range args {
				for j := 0; j < a.n && k < sz; j++ {
					fr[o+k] = fr[a.off+j]
					k++
				}
			}
			conv(fr)
		})}
	case "mat2", "mat3", "mat4":
		d := matDim(name)
		o := c.alloc(d * d)
		return cv{typ: name, n: d * d, off: o, run: then(pre, func(fr []float32) {
			clear(fr[o : o+d*d])
			if len(args) == 1 && args[0].n == 1 {
				for i := 0; i < d; i++ {
					fr[o+i*d+i] = fr[args[0].off]
				}
				return
			}
			if len(args) == 1 && matDim(args[0].typ) > 0 {
				sd := matDim(args[0].typ)
				for i := 0; i < d; i++ {
					for j := 0; j < d; j++ {
						if i < sd && j < sd {
							fr[o+i*d+j] = fr[args[0].off+i*sd+j]
						} else if i == j {
							fr[o+i*d+j] = 1
						}
					}
				}
				return
			}
			k := 0
			for _, a := range args {
				for j := 0; j < a.n && k < d*d; j++ {
					fr[o+k] = fr[a.off+j]
					k++
				}
			}
		})}
	case "textureCube", "textureCubeLod", "textureCubeLodEXT":
		o := c.alloc(4)
		p := c.p
		if len(args) < 2 {
			panic("glsl: texture lookup")
		}
		s, t := args[0], args[1]
		return cv{typ: "vec4", n: 4, off: o, run: then(pre, func(fr []float32) {
			var co [3]float32
			copy(co[:], fr[t.off:t.off+min(t.n, 3)])
			if p.cubeFr != nil && fr[p.ctx] != 0 {
				p.cubeFr(fr, int(fr[s.off]), co[:], fr[o:o+4])
				return
			}
			fr[o], fr[o+1], fr[o+2], fr[o+3] = 0, 0, 0, 1
		})}
	case "texture2D", "texture2DProj", "texture2DLod", "texture2DLodEXT", "texture2DProjLod":
		o := c.alloc(4)
		p := c.p
		proj := strings.HasPrefix(name, "texture2DProj")
		if len(args) < 2 {
			panic("glsl: texture lookup")
		}
		s, t := args[0], args[1]
		return cv{typ: "vec4", n: 4, off: o, run: then(pre, func(fr []float32) {
			var co [4]float32
			copy(co[:], fr[t.off:t.off+t.n])
			if proj {
				q := co[t.n-1]
				if q != 0 {
					co[0], co[1] = co[0]/q, co[1]/q
				}
			}
			if fr[p.probe] != 0 {
				copy(fr[o:o+4], fr[p.probe+1:p.probe+5])
				return
			}
			if p.texFr != nil && fr[p.ctx] != 0 {
				p.texFr(fr, int(fr[s.off]), co[:2], fr[o:o+4])
				return
			}
			if p.tex == nil {
				fr[o], fr[o+1], fr[o+2], fr[o+3] = 1, 1, 1, 1
				return
			}
			p.tex(int(fr[s.off]), co[:2], fr[o:o+4])
		})}
	case "dot", "length", "distance":
		o := c.alloc(1)
		a := args[0]
		var b cv
		if len(args) > 1 {
			b = args[1]
		}
		return cv{typ: "float", n: 1, off: o, run: then(pre, func(fr []float32) {
			var s float32
			for i := 0; i < a.n; i++ {
				switch name {
				case "dot":
					s += fr[a.off+i] * fr[b.off+i]
				case "length":
					s += fr[a.off+i] * fr[a.off+i]
				default:
					d := fr[a.off+i] - fr[b.off+i]
					s += d * d
				}
			}
			if name != "dot" {
				s = float32(math.Sqrt(float64(s)))
			}
			fr[o] = s
		})}
	case "lessThan", "lessThanEqual", "greaterThan", "greaterThanEqual", "equal", "notEqual":
		a, b := args[0], args[1]
		o := c.alloc(a.n)
		var f func(x, y float32) bool
		switch name {
		case "lessThan":
			f = func(x, y float32) bool { return x < y }
		case "lessThanEqual":
			f = func(x, y float32) bool { return x <= y }
		case "greaterThan":
			f = func(x, y float32) bool { return x > y }
		case "greaterThanEqual":
			f = func(x, y float32) bool { return x >= y }
		case "equal":
			f = func(x, y float32) bool { return x == y }
		default:
			f = func(x, y float32) bool { return x != y }
		}
		return cv{typ: "b" + vecType(a.n), n: a.n, off: o, run: then(pre, func(fr []float32) {
			for i := 0; i < a.n; i++ {
				fr[o+i] = b2f(f(fr[a.off+i], fr[b.off+i]))
			}
		})}
	case "any", "all", "not":
		a := args[0]
		if name == "not" {
			o := c.alloc(a.n)
			return cv{typ: a.typ, n: a.n, off: o, run: then(pre, func(fr []float32) {
				for i := 0; i < a.n; i++ {
					fr[o+i] = b2f(fr[a.off+i] == 0)
				}
			})}
		}
		o := c.alloc(1)
		all := name == "all"
		return cv{typ: "bool", n: 1, off: o, run: then(pre, func(fr []float32) {
			r := all
			for i := 0; i < a.n; i++ {
				if (fr[a.off+i] != 0) != all {
					r = !all
					break
				}
			}
			fr[o] = b2f(r)
		})}
	case "cross":
		o := c.alloc(3)
		a, b := args[0].off, args[1].off
		return cv{typ: "vec3", n: 3, off: o, run: then(pre, func(fr []float32) {
			x := fr[a+1]*fr[b+2] - fr[a+2]*fr[b+1]
			y := fr[a+2]*fr[b] - fr[a]*fr[b+2]
			z := fr[a]*fr[b+1] - fr[a+1]*fr[b]
			fr[o], fr[o+1], fr[o+2] = x, y, z
		})}
	case "normalize":
		a := args[0]
		o := c.alloc(a.n)
		return cv{typ: a.typ, n: a.n, off: o, run: then(pre, func(fr []float32) {
			var s float32
			for i := 0; i < a.n; i++ {
				s += fr[a.off+i] * fr[a.off+i]
			}
			l := float32(math.Sqrt(float64(s)))
			for i := 0; i < a.n; i++ {
				if l != 0 {
					fr[o+i] = fr[a.off+i] / l
				} else {
					fr[o+i] = 0
				}
			}
		})}
	case "reflect":
		i, nn := args[0], args[1]
		o := c.alloc(i.n)
		return cv{typ: i.typ, n: i.n, off: o, run: then(pre, func(fr []float32) {
			var d float32
			for k := 0; k < i.n; k++ {
				d += fr[i.off+k] * fr[nn.off+k]
			}
			for k := 0; k < i.n; k++ {
				fr[o+k] = fr[i.off+k] - 2*d*fr[nn.off+k]
			}
		})}
	}
	// componentwise
	if len(args) == 0 {
		panic("glsl: call " + name)
	}
	sz := 0
	for _, a := range args {
		sz = max(sz, a.n)
	}
	typ := args[0].typ
	if args[0].n < sz {
		typ = vecType(sz)
	}
	o := c.alloc(sz)
	at := func(fr []float32, a cv, i int) float32 {
		if a.n == 1 {
			return fr[a.off]
		}
		return fr[a.off+i]
	}
	var f1 func(x float64) float64
	switch name {
	case "abs":
		f1 = math.Abs
	case "sqrt":
		f1 = math.Sqrt
	case "inversesqrt":
		f1 = func(x float64) float64 { return 1 / math.Sqrt(x) }
	case "sin":
		f1 = math.Sin
	case "cos":
		f1 = math.Cos
	case "tan":
		f1 = math.Tan
	case "asin":
		f1 = math.Asin
	case "acos":
		f1 = math.Acos
	case "floor":
		f1 = math.Floor
	case "ceil":
		f1 = math.Ceil
	case "fract":
		f1 = func(x float64) float64 { return x - math.Floor(x) }
	case "exp":
		f1 = math.Exp
	case "exp2":
		f1 = math.Exp2
	case "log":
		f1 = math.Log
	case "log2":
		f1 = math.Log2
	case "sign":
		f1 = func(x float64) float64 {
			if x > 0 {
				return 1
			} else if x < 0 {
				return -1
			}
			return 0
		}
	case "radians":
		f1 = func(x float64) float64 { return x * math.Pi / 180 }
	case "degrees":
		f1 = func(x float64) float64 { return x * 180 / math.Pi }
	}
	if f1 != nil {
		a := args[0]
		return cv{typ: typ, n: sz, off: o, run: then(pre, func(fr []float32) {
			for i := 0; i < sz; i++ {
				fr[o+i] = float32(f1(float64(at(fr, a, i))))
			}
		})}
	}
	var f2 func(x, y float32) float32
	switch name {
	case "min":
		f2 = func(x, y float32) float32 { return min(x, y) }
	case "max":
		f2 = func(x, y float32) float32 { return max(x, y) }
	case "pow":
		f2 = func(x, y float32) float32 { return float32(math.Pow(float64(x), float64(y))) }
	case "mod":
		f2 = func(x, y float32) float32 {
			if y == 0 {
				return x
			}
			return x - y*float32(math.Floor(float64(x/y)))
		}
	case "step":
		f2 = func(e, x float32) float32 { return b2f(x >= e) }
	case "atan":
		if len(args) == 1 {
			a := args[0]
			return cv{typ: typ, n: sz, off: o, run: then(pre, func(fr []float32) {
				for i := 0; i < sz; i++ {
					fr[o+i] = float32(math.Atan(float64(at(fr, a, i))))
				}
			})}
		}
		f2 = func(y, x float32) float32 { return float32(math.Atan2(float64(y), float64(x))) }
	}
	if f2 != nil && len(args) >= 2 {
		a, b := args[0], args[1]
		return cv{typ: typ, n: sz, off: o, run: then(pre, func(fr []float32) {
			for i := 0; i < sz; i++ {
				fr[o+i] = f2(at(fr, a, i), at(fr, b, i))
			}
		})}
	}
	if len(args) >= 3 {
		a, b, t := args[0], args[1], args[2]
		var f3 func(x, y, z float32) float32
		switch name {
		case "mix":
			f3 = func(x, y, t float32) float32 { return x*(1-t) + y*t }
		case "clamp":
			f3 = func(x, lo, hi float32) float32 { return min(max(x, lo), hi) }
		case "smoothstep":
			f3 = func(e0, e1, x float32) float32 {
				t := min(max((x-e0)/(e1-e0), 0), 1)
				return t * t * (3 - 2*t)
			}
		}
		if f3 != nil {
			return cv{typ: typ, n: sz, off: o, run: then(pre, func(fr []float32) {
				for i := 0; i < sz; i++ {
					fr[o+i] = f3(at(fr, a, i), at(fr, b, i), at(fr, t, i))
				}
			})}
		}
	}
	panic("glsl: call " + name)
}
