package ios

// A small GLSL ES 1.00 interpreter for OpenGL ES 2 apps. Vertex shaders
// run per vertex. Fragment shaders run once per draw call, symbolically:
// every number is a sum of terms T·C, where T is 1 or a component of the
// sampled texel and C is 1 or a component of the interpolated colour
// varyings. Most 2D shaders (texture × colour × alpha, tinting,
// premultiplying) come out in that form, and the rasterizer then
// evaluates the terms per pixel. Shaders that do more (texel squared,
// branches on a texel, several textures) are drawn by their nearest
// fixed-function equivalent.

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// sym is a number as terms: w[a*5+b] is the weight of T_a·C_b, with
// T_0 = C_0 = 1.
type sym struct {
	// k is the value when t is nil (a plain number, the common case);
	// otherwise t holds every weight. t is never changed once made.
	k   float32
	t   *[25]float32
	bad bool // not of that form
}

func symConst(f float32) sym { return sym{k: f} }

func (s sym) isConst() bool {
	if s.t == nil {
		return !s.bad
	}
	for i := 1; i < 25; i++ {
		if s.t[i] != 0 {
			return false
		}
	}
	return !s.bad
}

func (s sym) val() float32 {
	if s.t == nil {
		return s.k
	}
	return s.t[0]
}

// weights gives all 25 weights.
func (s sym) weights() (w [25]float32) {
	if s.t == nil {
		w[0] = s.k
		return
	}
	return *s.t
}

// with gives s with weight i set to x.
func (s sym) with(i int, x float32) sym {
	w := s.weights()
	w[i] = x
	return sym{t: &w, bad: s.bad}
}

func symAdd(a, b sym, k float32) sym {
	if a.t == nil && b.t == nil {
		return sym{k: a.k + k*b.k, bad: a.bad || b.bad}
	}
	w, bw := a.weights(), b.weights()
	for i := range w {
		w[i] += k * bw[i]
	}
	return sym{t: &w, bad: a.bad || b.bad}
}

func symMul(a, b sym) sym {
	bad := a.bad || b.bad
	if a.t == nil && b.t == nil {
		return sym{k: a.k * b.k, bad: bad}
	}
	if b.isConst() {
		a, b = b, a
	}
	if a.isConst() {
		k := a.val()
		w := b.weights()
		for i := range w {
			w[i] *= k
		}
		return sym{t: &w, bad: bad}
	}
	aw, bw := a.weights(), b.weights()
	var r [25]float32
	for i, x := range aw {
		if x == 0 {
			continue
		}
		ai, bi := i/5, i%5
		for j, y := range bw {
			if y == 0 {
				continue
			}
			aj, bj := j/5, j%5
			if ai != 0 && aj != 0 || bi != 0 && bj != 0 {
				bad = true
				continue
			}
			r[(ai+aj)*5+bi+bj] += x * y
		}
	}
	return sym{t: &r, bad: bad}
}

// glslVal is a value: a type and its components (column-major for
// matrices).
type glslVal struct {
	typ  string
	c    []sym
	from string // the varying it was read from, unchanged
}

func glslSize(t string) int {
	switch t {
	case "vec2", "ivec2", "bvec2":
		return 2
	case "vec3", "ivec3", "bvec3":
		return 3
	case "vec4", "ivec4", "bvec4", "mat2":
		return 4
	case "mat3":
		return 9
	case "mat4":
		return 16
	case "void":
		return 0
	}
	return 1
}

func vecType(n int) string {
	if n <= 1 {
		return "float"
	}
	return "vec" + strconv.Itoa(n)
}

func newVal(t string) *glslVal { return &glslVal{typ: t, c: make([]sym, glslSize(t))} }

func (v *glslVal) copy() *glslVal {
	r := &glslVal{typ: v.typ, c: append([]sym(nil), v.c...), from: v.from}
	return r
}

// ---- parsing ----

type glslNode struct {
	kind string // num, id, bin, un, post, call, field, index, assign, cond, decl, block, if, for, ret, expr, discard, brk, cont
	op   string
	name string
	typ  string
	num  float64
	kids []*glslNode
}

type glslFunc struct {
	ret    string
	params []glslParam
	body   *glslNode
}

type glslParam struct{ typ, name, qual string }

type glslGlobal struct {
	qual, typ, name string
	init            *glslNode
	arr             int
}

type glslShader struct {
	src     string // as given (fast paths recognise some shaders by it)
	globals []glslGlobal
	funcs   map[string]*glslFunc
	err     string
}

var glslTypes = map[string]bool{"void": true, "float": true, "int": true, "bool": true, "vec2": true, "vec3": true, "vec4": true,
	"ivec2": true, "ivec3": true, "ivec4": true, "bvec2": true, "bvec3": true, "bvec4": true, "mat2": true, "mat3": true, "mat4": true,
	"sampler2D": true, "samplerCube": true}

var glslQuals = map[string]bool{"attribute": true, "uniform": true, "varying": true, "const": true, "in": true, "out": true,
	"inout": true, "highp": true, "mediump": true, "lowp": true, "invariant": true, "precise": true}

// glslPrecision is a default-precision statement, which Hopper has no use
// for. Unity on Android splices "precision highp float;" into fragment
// shaders, at times in the middle of a word ("uniprecision highp
// float;\nform"): taking it out wherever it is mends those.
var glslPrecision = regexp.MustCompile(`precision\s+(lowp|mediump|highp)\s+(float|int|sampler2D|samplerCube)\s*;\n?`)

func glslPreprocess(src string) string {
	src = glslPrecision.ReplaceAllString(src, "")
	// comments
	var b strings.Builder
	for i := 0; i < len(src); i++ {
		if strings.HasPrefix(src[i:], "//") {
			for i < len(src) && src[i] != '\n' {
				i++
			}
			b.WriteByte('\n')
			continue
		}
		if strings.HasPrefix(src[i:], "/*") {
			j := strings.Index(src[i+2:], "*/")
			if j < 0 {
				break
			}
			b.WriteString(strings.Repeat("\n", strings.Count(src[i:i+2+j], "\n")))
			i += j + 3
			continue
		}
		b.WriteByte(src[i])
	}
	defs := map[string]string{"GL_ES": "1", "GL_FRAGMENT_PRECISION_HIGH": "1"}
	var out strings.Builder
	var stack []bool // emitting?
	on := func() bool {
		for _, s := range stack {
			if !s {
				return false
			}
		}
		return true
	}
	for _, line := range strings.Split(b.String(), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") {
			f := strings.Fields(strings.TrimSpace(t[1:]))
			if len(f) == 0 {
				continue
			}
			arg := ""
			if len(f) > 1 {
				arg = f[1]
			}
			switch f[0] {
			case "ifdef":
				_, ok := defs[arg]
				stack = append(stack, ok)
			case "ifndef":
				_, ok := defs[arg]
				stack = append(stack, !ok)
			case "if":
				expr := strings.Join(f[1:], " ")
				ok := expr != "0"
				if strings.HasPrefix(expr, "defined") {
					n := strings.Trim(strings.TrimPrefix(expr, "defined"), "() ")
					_, ok = defs[n]
				}
				stack = append(stack, ok)
			case "else":
				if len(stack) > 0 {
					stack[len(stack)-1] = !stack[len(stack)-1]
				}
			case "endif":
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			case "define":
				if on() && arg != "" {
					defs[arg] = strings.Join(f[2:], " ")
				}
			}
			out.WriteByte('\n')
			continue
		}
		if on() {
			out.WriteString(line)
		}
		out.WriteByte('\n')
	}
	s := out.String()
	for k, v := range defs {
		if v != "" && k != "GL_ES" && k != "GL_FRAGMENT_PRECISION_HIGH" {
			s = replaceIdent(s, k, v)
		}
	}
	return s
}

func replaceIdent(s, id, with string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, id)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		pre := i == 0 || !isIdentByte(s[i-1])
		post := i+len(id) >= len(s) || !isIdentByte(s[i+len(id)])
		b.WriteString(s[:i])
		if pre && post {
			b.WriteString(with)
		} else {
			b.WriteString(id)
		}
		s = s[i+len(id):]
	}
}

func isIdentByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func glslLex(s string) []string {
	var toks []string
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case isIdentByte(c) && !(c >= '0' && c <= '9'):
			j := i
			for j < len(s) && isIdentByte(s[j]) {
				j++
			}
			toks = append(toks, s[i:j])
			i = j
		case c >= '0' && c <= '9' || c == '.' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9':
			j := i
			for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.' || s[j] == 'e' || s[j] == 'E' ||
				(s[j] == '-' || s[j] == '+') && (s[j-1] == 'e' || s[j-1] == 'E') || s[j] == 'x' || s[j] >= 'a' && s[j] <= 'f' && strings.HasPrefix(s[i:], "0x")) {
				j++
			}
			toks = append(toks, s[i:j])
			i = j
		default:
			two := ""
			if i+1 < len(s) {
				two = s[i : i+2]
			}
			switch two {
			case "==", "!=", "<=", ">=", "&&", "||", "+=", "-=", "*=", "/=", "++", "--", "^^":
				toks = append(toks, two)
				i += 2
			default:
				toks = append(toks, string(c))
				i++
			}
		}
	}
	return toks
}

type glslParser struct {
	t []string
	p int
}

func (p *glslParser) peek() string {
	if p.p < len(p.t) {
		return p.t[p.p]
	}
	return ""
}
func (p *glslParser) peekAt(k int) string {
	if p.p+k < len(p.t) {
		return p.t[p.p+k]
	}
	return ""
}
func (p *glslParser) next() string { s := p.peek(); p.p++; return s }
func (p *glslParser) accept(s string) bool {
	if p.peek() == s {
		p.p++
		return true
	}
	return false
}
func (p *glslParser) expect(s string) {
	if !p.accept(s) {
		panic("glsl: expected " + s + " at " + p.peek())
	}
}

func parseGLSL(src string) (sh *glslShader) {
	sh = &glslShader{funcs: map[string]*glslFunc{}}
	defer func() {
		if r := recover(); r != nil {
			sh.err = toString(r)
		}
	}()
	p := &glslParser{t: glslLex(glslPreprocess(src))}
	for p.peek() != "" {
		if p.accept(";") {
			continue
		}
		if p.accept("precision") {
			for p.next() != ";" {
			}
			continue
		}
		var quals []string
		for glslQuals[p.peek()] {
			quals = append(quals, p.next())
		}
		if p.peek() == "struct" {
			panic("glsl: structs are not supported")
		}
		typ := p.next()
		name := p.next()
		if p.accept("(") {
			f := &glslFunc{ret: typ}
			for !p.accept(")") {
				pq := ""
				for glslQuals[p.peek()] {
					q := p.next()
					if q == "out" || q == "inout" {
						pq = q
					}
				}
				pt := p.next()
				if pt == "void" && p.peek() == ")" {
					continue
				}
				pn := ""
				if p.peek() != "," && p.peek() != ")" {
					pn = p.next()
				}
				f.params = append(f.params, glslParam{typ: pt, name: pn, qual: pq})
				p.accept(",")
			}
			if p.accept(";") {
				if _, ok := sh.funcs[name]; !ok {
					sh.funcs[name] = f
				}
				continue
			}
			f.body = p.block()
			sh.funcs[name] = f
			continue
		}
		qual := ""
		for _, q := range quals {
			if q == "attribute" || q == "uniform" || q == "varying" || q == "const" {
				qual = q
			}
		}
		for {
			g := glslGlobal{qual: qual, typ: typ, name: name}
			if p.accept("[") {
				n, _ := strconv.Atoi(p.next())
				g.arr = n
				p.expect("]")
			}
			if p.accept("=") {
				g.init = p.expr()
			}
			sh.globals = append(sh.globals, g)
			if !p.accept(",") {
				break
			}
			name = p.next()
		}
		p.expect(";")
	}
	if sh.funcs["main"] == nil || sh.funcs["main"].body == nil {
		sh.err = "glsl: no main"
	}
	return sh
}

func toString(r any) string {
	if s, ok := r.(string); ok {
		return s
	}
	if e, ok := r.(error); ok {
		return e.Error()
	}
	return "glsl: error"
}

func (p *glslParser) block() *glslNode {
	p.expect("{")
	n := &glslNode{kind: "block"}
	for !p.accept("}") {
		if p.peek() == "" {
			panic("glsl: unexpected end")
		}
		n.kids = append(n.kids, p.stmt())
	}
	return n
}

func (p *glslParser) isDeclStart() bool {
	t := p.peek()
	if glslQuals[t] {
		return true
	}
	return glslTypes[t] && p.peekAt(1) != "(" && p.peekAt(1) != ""
}

func (p *glslParser) decl() *glslNode {
	for glslQuals[p.peek()] {
		p.next()
	}
	typ := p.next()
	n := &glslNode{kind: "block", op: "decls"}
	for {
		d := &glslNode{kind: "decl", typ: typ, name: p.next()}
		if p.accept("[") {
			panic("glsl: local arrays are not supported")
		}
		if p.accept("=") {
			d.kids = []*glslNode{p.assign()}
		}
		n.kids = append(n.kids, d)
		if !p.accept(",") {
			break
		}
	}
	return n
}

func (p *glslParser) stmt() *glslNode {
	switch p.peek() {
	case "{":
		return p.block()
	case ";":
		p.next()
		return &glslNode{kind: "block"}
	case "if":
		p.next()
		p.expect("(")
		c := p.expr()
		p.expect(")")
		n := &glslNode{kind: "if", kids: []*glslNode{c, p.stmt()}}
		if p.accept("else") {
			n.kids = append(n.kids, p.stmt())
		}
		return n
	case "for":
		p.next()
		p.expect("(")
		var init, cond, step *glslNode
		if !p.accept(";") {
			if p.isDeclStart() {
				init = p.decl()
			} else {
				init = &glslNode{kind: "expr", kids: []*glslNode{p.expr()}}
			}
			p.expect(";")
		}
		if !p.accept(";") {
			cond = p.expr()
			p.expect(";")
		}
		if !p.accept(")") {
			step = p.expr()
			p.expect(")")
		}
		return &glslNode{kind: "for", kids: []*glslNode{init, cond, step, p.stmt()}}
	case "while":
		p.next()
		p.expect("(")
		c := p.expr()
		p.expect(")")
		return &glslNode{kind: "for", kids: []*glslNode{nil, c, nil, p.stmt()}}
	case "return":
		p.next()
		n := &glslNode{kind: "ret"}
		if !p.accept(";") {
			n.kids = []*glslNode{p.expr()}
			p.expect(";")
		}
		return n
	case "discard":
		p.next()
		p.expect(";")
		return &glslNode{kind: "discard"}
	case "break":
		p.next()
		p.expect(";")
		return &glslNode{kind: "brk"}
	case "continue":
		p.next()
		p.expect(";")
		return &glslNode{kind: "cont"}
	}
	if p.isDeclStart() {
		n := p.decl()
		p.expect(";")
		return n
	}
	n := &glslNode{kind: "expr", kids: []*glslNode{p.expr()}}
	p.expect(";")
	return n
}

func (p *glslParser) expr() *glslNode {
	n := p.assign()
	for p.accept(",") {
		n = &glslNode{kind: "bin", op: ",", kids: []*glslNode{n, p.assign()}}
	}
	return n
}

func (p *glslParser) assign() *glslNode {
	l := p.cond()
	switch op := p.peek(); op {
	case "=", "+=", "-=", "*=", "/=":
		p.next()
		return &glslNode{kind: "assign", op: op, kids: []*glslNode{l, p.assign()}}
	}
	return l
}

func (p *glslParser) cond() *glslNode {
	c := p.binary(0)
	if p.accept("?") {
		a := p.assign()
		p.expect(":")
		b := p.assign()
		return &glslNode{kind: "cond", kids: []*glslNode{c, a, b}}
	}
	return c
}

var glslPrec = [][]string{{"||"}, {"^^"}, {"&&"}, {"==", "!="}, {"<", ">", "<=", ">="}, {"+", "-"}, {"*", "/"}}

func (p *glslParser) binary(level int) *glslNode {
	if level == len(glslPrec) {
		return p.unary()
	}
	l := p.binary(level + 1)
	for {
		op := p.peek()
		found := false
		for _, o := range glslPrec[level] {
			if o == op {
				found = true
			}
		}
		if !found {
			return l
		}
		p.next()
		l = &glslNode{kind: "bin", op: op, kids: []*glslNode{l, p.binary(level + 1)}}
	}
}

func (p *glslParser) unary() *glslNode {
	switch op := p.peek(); op {
	case "-", "+", "!", "++", "--":
		p.next()
		return &glslNode{kind: "un", op: op, kids: []*glslNode{p.unary()}}
	}
	return p.postfix()
}

func (p *glslParser) postfix() *glslNode {
	n := p.primary()
	for {
		switch {
		case p.accept("."):
			n = &glslNode{kind: "field", name: p.next(), kids: []*glslNode{n}}
		case p.accept("["):
			i := p.expr()
			p.expect("]")
			n = &glslNode{kind: "index", kids: []*glslNode{n, i}}
		case p.peek() == "++" || p.peek() == "--":
			n = &glslNode{kind: "post", op: p.next(), kids: []*glslNode{n}}
		default:
			return n
		}
	}
}

func (p *glslParser) primary() *glslNode {
	t := p.next()
	if t == "(" {
		n := p.expr()
		p.expect(")")
		return n
	}
	if t == "" {
		panic("glsl: unexpected end")
	}
	if t[0] >= '0' && t[0] <= '9' || t[0] == '.' {
		s := strings.TrimRight(t, "fFuU")
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			if i, err2 := strconv.ParseInt(s, 0, 64); err2 == nil {
				f = float64(i)
			}
		}
		return &glslNode{kind: "num", num: f}
	}
	if t == "true" || t == "false" {
		return &glslNode{kind: "num", num: map[bool]float64{true: 1, false: 0}[t == "true"]}
	}
	if p.accept("(") {
		n := &glslNode{kind: "call", name: t}
		for !p.accept(")") {
			n.kids = append(n.kids, p.assign())
			p.accept(",")
		}
		return n
	}
	return &glslNode{kind: "id", name: t}
}

// ---- running ----

type glslRun struct {
	sh      *glslShader
	scopes  []map[string]*glslVal
	globals map[string]*glslVal
	frag    bool
	// fragment-side symbolic inputs
	cSlots  []string // varying components bound to C1..C4: "name.k"
	texFrom string   // the varying used for texture coordinates
	texUnit int      // the sampler's unit
	usesTex bool
	// texUnits are the units sampled, in order, when a shader samples
	// several at the same coordinates (a YUV movie's three planes).
	// isolate > 0 makes only lookup isolate-1 give the texture's value and
	// the others zero; -1 makes them all zero.
	texUnits   []int
	isolate    int
	discard    bool
	unsure     bool // something could not be followed exactly
	multiTex   bool // a second lookup at other coordinates
	texLookups int  // the texture lookups the shader makes
	steps      int
}

type glslReturn struct{ v *glslVal }
type glslBreak struct{ cont bool }

func (r *glslRun) lookup(name string) *glslVal {
	for i := len(r.scopes) - 1; i >= 0; i-- {
		if v, ok := r.scopes[i][name]; ok {
			return v
		}
	}
	if v, ok := r.globals[name]; ok {
		return v
	}
	return nil
}

func (r *glslRun) call(name string, args []*glslVal) *glslVal {
	f := r.sh.funcs[name]
	if f == nil || f.body == nil {
		return nil
	}
	sc := map[string]*glslVal{}
	for i, p := range f.params {
		if i < len(args) && p.name != "" {
			sc[p.name] = r.convert(args[i], p.typ)
		}
	}
	saved := r.scopes
	r.scopes = []map[string]*glslVal{sc}
	var ret *glslVal
	func() {
		defer func() {
			if x := recover(); x != nil {
				if rv, ok := x.(glslReturn); ok {
					ret = rv.v
					return
				}
				panic(x)
			}
		}()
		r.exec(f.body)
	}()
	for i, p := range f.params {
		if (p.qual == "out" || p.qual == "inout") && i < len(args) && p.name != "" {
			copy(args[i].c, sc[p.name].c)
		}
	}
	r.scopes = saved
	if ret == nil {
		ret = newVal(f.ret)
	}
	return r.convert(ret, f.ret)
}

func (r *glslRun) convert(v *glslVal, typ string) *glslVal {
	if v == nil {
		return newVal(typ)
	}
	if v.typ == typ || glslSize(typ) != len(v.c) {
		out := v.copy()
		if glslSize(typ) == len(v.c) {
			out.typ = typ
		}
		return out
	}
	out := v.copy()
	out.typ = typ
	return out
}

func (r *glslRun) truth(v *glslVal) bool {
	if len(v.c) == 0 {
		return false
	}
	if !v.c[0].isConst() {
		r.unsure = true
		return true
	}
	return v.c[0].val() != 0
}

func (r *glslRun) exec(n *glslNode) {
	if n == nil {
		return
	}
	r.steps++
	if r.steps > 200000 {
		panic("glsl: too many steps")
	}
	switch n.kind {
	case "block":
		if n.op == "decls" {
			for _, k := range n.kids {
				r.exec(k)
			}
			return
		}
		r.scopes = append(r.scopes, map[string]*glslVal{})
		for _, k := range n.kids {
			r.exec(k)
		}
		r.scopes = r.scopes[:len(r.scopes)-1]
	case "decl":
		v := newVal(n.typ)
		if len(n.kids) > 0 {
			// a varying stays one (texture coordinates kept in a local);
			// its colour terms are bound when it is changed or used
			v = r.convert(r.eval(n.kids[0]), n.typ)
		}
		r.scopes[len(r.scopes)-1][n.name] = v
	case "expr":
		r.eval(n.kids[0])
	case "if":
		if r.truth(r.eval(n.kids[0])) {
			r.exec(n.kids[1])
		} else if len(n.kids) > 2 {
			r.exec(n.kids[2])
		}
	case "for":
		r.scopes = append(r.scopes, map[string]*glslVal{})
		r.exec(n.kids[0])
		for i := 0; i < 1000; i++ {
			if n.kids[1] != nil && !r.truth(r.eval(n.kids[1])) {
				break
			}
			brk := false
			func() {
				defer func() {
					if x := recover(); x != nil {
						if b, ok := x.(glslBreak); ok {
							brk = !b.cont
							return
						}
						panic(x)
					}
				}()
				r.exec(n.kids[3])
			}()
			if brk {
				break
			}
			if n.kids[2] != nil {
				r.eval(n.kids[2])
			}
		}
		r.scopes = r.scopes[:len(r.scopes)-1]
	case "ret":
		var v *glslVal
		if len(n.kids) > 0 {
			v = r.eval(n.kids[0])
		}
		panic(glslReturn{v})
	case "discard":
		r.discard = true
		panic(glslReturn{nil})
	case "brk":
		panic(glslBreak{})
	case "cont":
		panic(glslBreak{cont: true})
	}
}

var swizIdx = map[byte]int{'x': 0, 'y': 1, 'z': 2, 'w': 3, 'r': 0, 'g': 1, 'b': 2, 'a': 3, 's': 0, 't': 1, 'p': 2, 'q': 3}

// lvalue: the value and component indexes an assignment target names.
func (r *glslRun) lvalue(n *glslNode) (*glslVal, []int) {
	switch n.kind {
	case "id":
		v := r.lookup(n.name)
		if v == nil {
			panic("glsl: unknown " + n.name)
		}
		idx := make([]int, len(v.c))
		for i := range idx {
			idx[i] = i
		}
		return v, idx
	case "field":
		v, base := r.lvalue(n.kids[0])
		var idx []int
		for i := 0; i < len(n.name); i++ {
			k := swizIdx[n.name[i]]
			if k < len(base) {
				idx = append(idx, base[k])
			}
		}
		return v, idx
	case "index":
		v, base := r.lvalue(n.kids[0])
		k := int(r.eval(n.kids[1]).c[0].val())
		if strings.HasPrefix(v.typ, "mat") && len(base) == len(v.c) {
			dim := map[string]int{"mat2": 2, "mat3": 3, "mat4": 4}[v.typ]
			return v, base[k*dim : k*dim+dim]
		}
		if k < len(base) {
			return v, base[k : k+1]
		}
	}
	panic("glsl: not assignable")
}

func (r *glslRun) eval(n *glslNode) *glslVal {
	switch n.kind {
	case "num":
		return &glslVal{typ: "float", c: []sym{symConst(float32(n.num))}}
	case "id":
		v := r.lookup(n.name)
		if v == nil {
			panic("glsl: unknown " + n.name)
		}
		return r.read(n.name, v)
	case "field":
		v := r.eval(n.kids[0])
		var c []sym
		for i := 0; i < len(n.name); i++ {
			k := swizIdx[n.name[i]]
			if k < len(v.c) {
				c = append(c, v.c[k])
			} else {
				c = append(c, symConst(0))
			}
		}
		out := &glslVal{typ: vecType(len(c)), c: c}
		if v.from != "" && n.name == "xy"[:min(2, len(n.name))] && len(n.name) <= 2 {
			out.from = v.from
		} else if v.from != "" { // a varying's colour components, those used
			for i := range out.c {
				if k := swizIdx[n.name[i]]; k < len(v.c) {
					out.c[i] = r.bindSlot(v.from, k)
				}
			}
		}
		return out
	case "index":
		v := r.eval(n.kids[0])
		k := int(r.eval(n.kids[1]).c[0].val())
		if strings.HasPrefix(v.typ, "mat") {
			dim := map[string]int{"mat2": 2, "mat3": 3, "mat4": 4}[v.typ]
			if k >= 0 && k < dim {
				return &glslVal{typ: vecType(dim), c: append([]sym(nil), v.c[k*dim:k*dim+dim]...)}
			}
		}
		if k >= 0 && k < len(v.c) {
			return &glslVal{typ: "float", c: []sym{v.c[k]}}
		}
		return newVal("float")
	case "assign":
		rv := r.bindColour(r.eval(n.kids[1]))
		if n.op != "=" {
			cur := r.eval(n.kids[0])
			rv = r.arith(n.op[:1], cur, rv)
		}
		v, idx := r.lvalue(n.kids[0])
		if v.from != "" { // a local holding a varying, changed in part
			v.c = r.bindColour(v).c
		}
		if len(rv.c) == 1 && len(idx) > 1 {
			for _, i := range idx {
				v.c[i] = rv.c[0]
			}
		} else {
			for j, i := range idx {
				if j < len(rv.c) {
					v.c[i] = rv.c[j]
				}
			}
		}
		v.from = ""
		return rv
	case "cond":
		if r.truth(r.eval(n.kids[0])) {
			return r.eval(n.kids[1])
		}
		return r.eval(n.kids[2])
	case "un":
		v := r.eval(n.kids[0])
		switch n.op {
		case "-":
			out := v.copy()
			out.from = ""
			for i := range out.c {
				out.c[i] = symMul(symConst(-1), out.c[i])
			}
			return out
		case "!":
			b := r.truth(v)
			return &glslVal{typ: "bool", c: []sym{symConst(map[bool]float32{true: 0, false: 1}[b])}}
		case "++", "--":
			k := float32(1)
			if n.op == "--" {
				k = -1
			}
			lv, idx := r.lvalue(n.kids[0])
			for _, i := range idx {
				lv.c[i] = symAdd(lv.c[i], symConst(k), 1)
			}
			return r.eval(n.kids[0])
		}
		return v
	case "post":
		old := r.eval(n.kids[0])
		k := float32(1)
		if n.op == "--" {
			k = -1
		}
		lv, idx := r.lvalue(n.kids[0])
		for _, i := range idx {
			lv.c[i] = symAdd(lv.c[i], symConst(k), 1)
		}
		return old
	case "bin":
		if n.op == "," {
			r.eval(n.kids[0])
			return r.eval(n.kids[1])
		}
		if n.op == "&&" || n.op == "||" {
			a := r.truth(r.eval(n.kids[0]))
			if n.op == "&&" && !a || n.op == "||" && a {
				return &glslVal{typ: "bool", c: []sym{symConst(map[bool]float32{true: 1, false: 0}[a])}}
			}
			b := r.truth(r.eval(n.kids[1]))
			return &glslVal{typ: "bool", c: []sym{symConst(map[bool]float32{true: 1, false: 0}[b])}}
		}
		return r.arith(n.op, r.eval(n.kids[0]), r.eval(n.kids[1]))
	case "call":
		var args []*glslVal
		for _, k := range n.kids {
			args = append(args, r.eval(k))
		}
		return r.builtin(n.name, args)
	}
	panic("glsl: can't evaluate " + n.kind)
}

// read gives a variable's value; in a fragment shader, reading a varying
// binds its components to colour inputs.
func (r *glslRun) read(name string, v *glslVal) *glslVal {
	out := v.copy()
	if r.frag && v.from == "varying:"+name {
		out.from = name
		// symbolic C inputs, bound lazily when used in arithmetic
	}
	return out
}

// bindColour turns a varying's value into C terms (the first time each
// component is used in arithmetic).
func (r *glslRun) bindColour(v *glslVal) *glslVal {
	if !r.frag || v.from == "" {
		return v
	}
	out := v.copy()
	out.from = ""
	for k := range out.c {
		out.c[k] = r.bindSlot(v.from, k)
	}
	return out
}

// bindSlot is component k of varying name as a colour input.
func (r *glslRun) bindSlot(name string, k int) sym {
	slot := name + "." + strconv.Itoa(k)
	idx := -1
	for i, s := range r.cSlots {
		if s == slot {
			idx = i
		}
	}
	var s sym
	if idx < 0 {
		if len(r.cSlots) >= 4 {
			r.unsure = true
			return s
		}
		r.cSlots = append(r.cSlots, slot)
		idx = len(r.cSlots) - 1
	}
	s = s.with(1+idx, 1) // T_0·C_(idx+1)
	return s
}

func (r *glslRun) arith(op string, a, b *glslVal) *glslVal {
	a, b = r.bindColour(a), r.bindColour(b)
	switch op {
	case "==", "!=", "<", ">", "<=", ">=":
		res := true
		if op == "==" || op == "!=" {
			eq := len(a.c) == len(b.c)
			for i := range a.c {
				if i < len(b.c) {
					if !a.c[i].isConst() || !b.c[i].isConst() {
						r.unsure = true
					}
					eq = eq && a.c[i].val() == b.c[i].val()
				}
			}
			res = eq == (op == "==")
		} else {
			if !a.c[0].isConst() || !b.c[0].isConst() {
				r.unsure = true
			}
			x, y := a.c[0].val(), b.c[0].val()
			switch op {
			case "<":
				res = x < y
			case ">":
				res = x > y
			case "<=":
				res = x <= y
			case ">=":
				res = x >= y
			}
		}
		return &glslVal{typ: "bool", c: []sym{symConst(map[bool]float32{true: 1, false: 0}[res])}}
	}
	am, bm := strings.HasPrefix(a.typ, "mat"), strings.HasPrefix(b.typ, "mat")
	if op == "*" && (am || bm) {
		return matMulVal(a, b)
	}
	n := max(len(a.c), len(b.c))
	typ := a.typ
	if len(b.c) > len(a.c) {
		typ = b.typ
	}
	out := &glslVal{typ: typ, c: make([]sym, n)}
	get := func(v *glslVal, i int) sym {
		if len(v.c) == 1 {
			return v.c[0]
		}
		if i < len(v.c) {
			return v.c[i]
		}
		return symConst(0)
	}
	for i := 0; i < n; i++ {
		x, y := get(a, i), get(b, i)
		switch op {
		case "+":
			out.c[i] = symAdd(x, y, 1)
		case "-":
			out.c[i] = symAdd(x, y, -1)
		case "*":
			out.c[i] = symMul(x, y)
		case "/":
			if y.isConst() && y.val() != 0 {
				out.c[i] = symMul(x, symConst(1/y.val()))
			} else if x.isConst() && y.isConst() {
				out.c[i] = symConst(0)
			} else {
				out.c[i] = x
				out.c[i].bad = true
			}
		}
	}
	return out
}

// allConst reports whether every component of v is a plain number.
func allConst(v *glslVal) bool {
	for i := range v.c {
		if !v.c[i].isConst() {
			return false
		}
	}
	return true
}

func matMulVal(a, b *glslVal) *glslVal {
	dim := func(v *glslVal) int {
		switch v.typ {
		case "mat2":
			return 2
		case "mat3":
			return 3
		case "mat4":
			return 4
		}
		return len(v.c)
	}
	am, bm := strings.HasPrefix(a.typ, "mat"), strings.HasPrefix(b.typ, "mat")
	if allConst(a) && allConst(b) {
		// plain numbers (a vertex shader's usual case): no symbolic terms
		f := func(v *glslVal, i int) float32 { return v.c[i].val() }
		cst := func(out *glslVal, i int, x float32) { out.c[i] = symConst(x) }
		switch {
		case am && bm:
			d := dim(a)
			out := newVal(a.typ)
			for col := 0; col < d; col++ {
				for row := 0; row < d; row++ {
					var x float32
					for k := 0; k < d; k++ {
						x += f(a, k*d+row) * f(b, col*d+k)
					}
					cst(out, col*d+row, x)
				}
			}
			return out
		case am:
			d := dim(a)
			out := newVal(vecType(d))
			for row := 0; row < d; row++ {
				var x float32
				for k := 0; k < d && k < len(b.c); k++ {
					x += f(a, k*d+row) * f(b, k)
				}
				cst(out, row, x)
			}
			return out
		}
	}
	switch {
	case am && bm:
		d := dim(a)
		out := newVal(a.typ)
		for col := 0; col < d; col++ {
			for row := 0; row < d; row++ {
				s := symConst(0)
				for k := 0; k < d; k++ {
					s = symAdd(s, symMul(a.c[k*d+row], b.c[col*d+k]), 1)
				}
				out.c[col*d+row] = s
			}
		}
		return out
	case am:
		d := dim(a)
		out := newVal(vecType(d))
		for row := 0; row < d; row++ {
			s := symConst(0)
			for k := 0; k < d && k < len(b.c); k++ {
				s = symAdd(s, symMul(a.c[k*d+row], b.c[k]), 1)
			}
			out.c[row] = s
		}
		return out
	default: // vector * matrix
		d := dim(b)
		out := newVal(vecType(d))
		for col := 0; col < d; col++ {
			s := symConst(0)
			for k := 0; k < d && k < len(a.c); k++ {
				s = symAdd(s, symMul(a.c[k], b.c[col*d+k]), 1)
			}
			out.c[col] = s
		}
		return out
	}
}

func (r *glslRun) builtin(name string, args []*glslVal) *glslVal {
	if f := r.sh.funcs[name]; f != nil {
		return r.call(name, args)
	}
	flat := func() []sym {
		var c []sym
		for _, a := range args {
			a = r.bindColour(a)
			c = append(c, a.c...)
		}
		return c
	}
	cons := func(n int, typ string) *glslVal {
		c := flat()
		out := &glslVal{typ: typ, c: make([]sym, n)}
		if len(c) == 1 {
			for i := range out.c {
				out.c[i] = c[0]
			}
			return out
		}
		copy(out.c, c)
		return out
	}
	switch name {
	case "float", "int", "bool":
		c := flat()
		if len(c) == 0 {
			return newVal("float")
		}
		v := c[0]
		if name == "bool" && v.isConst() {
			v = symConst(map[bool]float32{true: 1, false: 0}[v.val() != 0])
		}
		if name == "int" && v.isConst() {
			v = symConst(float32(math.Trunc(float64(v.val()))))
		}
		return &glslVal{typ: name, c: []sym{v}}
	case "vec2", "ivec2", "bvec2":
		return cons(2, "vec2")
	case "vec3", "ivec3", "bvec3":
		return cons(3, "vec3")
	case "vec4", "ivec4", "bvec4":
		return cons(4, "vec4")
	case "mat2", "mat3", "mat4":
		d := map[string]int{"mat2": 2, "mat3": 3, "mat4": 4}[name]
		c := flat()
		out := newVal(name)
		if len(c) == 1 {
			for i := 0; i < d; i++ {
				out.c[i*d+i] = c[0]
			}
			return out
		}
		if len(args) == 1 && strings.HasPrefix(args[0].typ, "mat") {
			sd := map[string]int{"mat2": 2, "mat3": 3, "mat4": 4}[args[0].typ]
			for i := 0; i < d; i++ {
				for j := 0; j < d; j++ {
					if i < sd && j < sd {
						out.c[i*d+j] = args[0].c[i*sd+j]
					} else if i == j {
						out.c[i*d+j] = symConst(1)
					}
				}
			}
			return out
		}
		copy(out.c, c)
		return out
	case "texture2D", "texture2DProj", "texture2DLod", "textureCube":
		if !r.frag {
			return &glslVal{typ: "vec4", c: []sym{symConst(1), symConst(1), symConst(1), symConst(1)}}
		}
		r.texLookups++
		if len(args) > 1 {
			unit := 0
			if len(args[0].c) > 0 {
				unit = int(args[0].c[0].val())
			}
			if r.usesTex && r.texFrom == args[1].from && r.texFrom != "" {
				// the same coordinates: perhaps another unit
				i := slices.Index(r.texUnits, unit)
				if i < 0 {
					i = len(r.texUnits)
					r.texUnits = append(r.texUnits, unit)
				}
				if r.isolate != 0 && r.isolate != i+1 {
					return &glslVal{typ: "vec4", c: []sym{symConst(0), symConst(0), symConst(0), symConst(0)}}
				}
			}
			if r.usesTex && r.texFrom != args[1].from {
				// a second texture lookup: only one is drawn. Its value is
				// marked, so the shader is approximate only if it is used
				// (Unity's two-stage combiners sample both units even when
				// the second stage ignores its texture).
				r.multiTex = true
				out := newVal("vec4")
				for k := range out.c {
					out.c[k].bad = true
				}
				return out
			}
			if !r.usesTex {
				r.texFrom = args[1].from
				if r.texFrom == "" {
					r.unsure = true
				}
				r.usesTex = true
				r.texUnit = unit
				r.texUnits = []int{unit}
				if r.isolate != 0 && r.isolate != 1 {
					return &glslVal{typ: "vec4", c: []sym{symConst(0), symConst(0), symConst(0), symConst(0)}}
				}
			}
		}
		out := newVal("vec4")
		for k := 0; k < 4; k++ {
			out.c[k] = out.c[k].with((1+k)*5, 1)
		}
		return out
	}
	// componentwise math
	a := make([]*glslVal, len(args))
	for i := range args {
		a[i] = r.bindColour(args[i])
	}
	if len(a) == 0 {
		return newVal("float")
	}
	n := 0
	for _, x := range a {
		n = max(n, len(x.c))
	}
	get := func(v *glslVal, i int) sym {
		if len(v.c) == 1 {
			return v.c[0]
		}
		if i < len(v.c) {
			return v.c[i]
		}
		return symConst(0)
	}
	out := &glslVal{typ: a[0].typ, c: make([]sym, n)}
	if len(a[0].c) < n {
		out.typ = vecType(n)
	}
	unary := func(f func(float64) float64) *glslVal {
		for i := range out.c {
			x := get(a[0], i)
			if !x.isConst() {
				r.unsure = true
				out.c[i] = x
				continue
			}
			out.c[i] = symConst(float32(f(float64(x.val()))))
		}
		return out
	}
	switch name {
	case "mix":
		if len(a) < 3 {
			break
		}
		for i := range out.c {
			x, y, t := get(a[0], i), get(a[1], i), get(a[2], i)
			out.c[i] = symAdd(symMul(x, symAdd(symConst(1), t, -1)), symMul(y, t), 1)
		}
		return out
	case "clamp", "min", "max":
		for i := range out.c {
			x := get(a[0], i)
			if !x.isConst() {
				out.c[i] = x // texel and colour values stay in 0..1 anyway
				continue
			}
			v := x.val()
			switch name {
			case "clamp":
				if len(a) >= 3 {
					v = max(get(a[1], i).val(), min(v, get(a[2], i).val()))
				}
			case "min":
				if len(a) >= 2 {
					v = min(v, get(a[1], i).val())
				}
			case "max":
				if len(a) >= 2 {
					v = max(v, get(a[1], i).val())
				}
			}
			out.c[i] = symConst(v)
		}
		return out
	case "dot":
		if len(a) < 2 {
			break
		}
		s := symConst(0)
		for i := 0; i < len(a[0].c); i++ {
			s = symAdd(s, symMul(get(a[0], i), get(a[1], i)), 1)
		}
		return &glslVal{typ: "float", c: []sym{s}}
	case "length":
		s := float64(0)
		for _, x := range a[0].c {
			if !x.isConst() {
				r.unsure = true
			}
			s += float64(x.val() * x.val())
		}
		return &glslVal{typ: "float", c: []sym{symConst(float32(math.Sqrt(s)))}}
	case "normalize":
		s := float64(0)
		for _, x := range a[0].c {
			if !x.isConst() {
				r.unsure = true
			}
			s += float64(x.val() * x.val())
		}
		l := float32(math.Sqrt(s))
		for i := range out.c {
			if l != 0 {
				out.c[i] = symConst(get(a[0], i).val() / l)
			}
		}
		return out
	case "abs":
		return unary(math.Abs)
	case "sqrt":
		return unary(math.Sqrt)
	case "inversesqrt":
		return unary(func(x float64) float64 { return 1 / math.Sqrt(x) })
	case "sin":
		return unary(math.Sin)
	case "cos":
		return unary(math.Cos)
	case "tan":
		return unary(math.Tan)
	case "floor":
		return unary(math.Floor)
	case "ceil":
		return unary(math.Ceil)
	case "fract":
		return unary(func(x float64) float64 { return x - math.Floor(x) })
	case "exp":
		return unary(math.Exp)
	case "log":
		return unary(math.Log)
	case "sign":
		return unary(func(x float64) float64 {
			if x > 0 {
				return 1
			} else if x < 0 {
				return -1
			}
			return 0
		})
	case "radians":
		return unary(func(x float64) float64 { return x * math.Pi / 180 })
	case "pow":
		for i := range out.c {
			x, y := get(a[0], i), get(a[1], i)
			if y.isConst() && y.val() == 1 {
				out.c[i] = x
				continue
			}
			if !x.isConst() || !y.isConst() {
				r.unsure = true
				out.c[i] = x
				continue
			}
			out.c[i] = symConst(float32(math.Pow(float64(x.val()), float64(y.val()))))
		}
		return out
	case "mod":
		for i := range out.c {
			x, y := get(a[0], i), get(a[1], i)
			if !x.isConst() || !y.isConst() || y.val() == 0 {
				r.unsure = true
				out.c[i] = x
				continue
			}
			v := float64(x.val())
			d := float64(y.val())
			out.c[i] = symConst(float32(v - d*math.Floor(v/d)))
		}
		return out
	case "lessThan", "lessThanEqual", "greaterThan", "greaterThanEqual", "equal", "notEqual":
		if len(a) < 2 {
			break
		}
		for i := range out.c {
			x, y := get(a[0], i), get(a[1], i)
			if !x.isConst() || !y.isConst() {
				r.unsure = true
				out.c[i] = symConst(1)
				continue
			}
			var b bool
			switch name {
			case "lessThan":
				b = x.val() < y.val()
			case "lessThanEqual":
				b = x.val() <= y.val()
			case "greaterThan":
				b = x.val() > y.val()
			case "greaterThanEqual":
				b = x.val() >= y.val()
			case "equal":
				b = x.val() == y.val()
			default:
				b = x.val() != y.val()
			}
			out.c[i] = symConst(map[bool]float32{true: 1, false: 0}[b])
		}
		out.typ = "b" + vecType(n)
		return out
	case "any", "all":
		res := name == "all"
		for _, x := range a[0].c {
			if !x.isConst() {
				r.unsure = true
				continue
			}
			if (x.val() != 0) != res {
				res = !res
				break
			}
		}
		return &glslVal{typ: "bool", c: []sym{symConst(map[bool]float32{true: 1, false: 0}[res])}}
	case "not":
		for i := range out.c {
			x := get(a[0], i)
			if !x.isConst() {
				r.unsure = true
				out.c[i] = x
				continue
			}
			out.c[i] = symConst(map[bool]float32{true: 0, false: 1}[x.val() != 0])
		}
		return out
	case "step":
		for i := range out.c {
			e, x := get(a[0], i), get(a[1], i)
			if !x.isConst() || !e.isConst() {
				r.unsure = true
				out.c[i] = symConst(1)
				continue
			}
			out.c[i] = symConst(map[bool]float32{true: 1, false: 0}[x.val() >= e.val()])
		}
		return out
	case "smoothstep":
		for i := range out.c {
			e0, e1, x := get(a[0], i), get(a[1], i), get(a[2], i)
			if !x.isConst() {
				r.unsure = true
				out.c[i] = x
				continue
			}
			t := (x.val() - e0.val()) / (e1.val() - e0.val())
			t = max(0, min(1, t))
			out.c[i] = symConst(t * t * (3 - 2*t))
		}
		return out
	}
	r.unsure = true
	return newVal(vecType(n))
}
