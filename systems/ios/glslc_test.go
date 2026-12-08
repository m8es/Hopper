package ios

import (
	"math"
	"testing"
)

// The compiled form gives what the symbolic evaluator gives for plain
// numbers.
func TestGLSLCompiledMatches(t *testing.T) {
	src := `
attribute vec4 pos;
attribute vec3 nrm;
uniform mat4 mvp;
uniform vec4 lights[2];
varying vec3 col;
varying vec2 uv;
float sq(float x) { return x * x; }
void bump(inout vec3 v, float k) { v += vec3(k); }
void main() {
  vec3 n = normalize(nrm);
  vec3 c = vec3(0.0);
  for (int i = 0; i < 2; i++) {
    c += lights[i].rgb * max(dot(n, vec3(0.0, 1.0, 0.0)), 0.0);
  }
  c.xz = c.zx * 0.5;
  bump(c, sq(0.5));
  col = clamp(c, 0.0, 1.0) + vec3(pos.x > 0.0 ? 0.25 : 0.0);
  uv = pos.xy * 0.5 + 0.5;
  gl_Position = mvp * pos;
}`
	sh := parseGLSL(src)
	if sh.err != "" {
		t.Fatal(sh.err)
	}
	pr := compileGLSL(sh, false)
	if pr == nil {
		t.Fatal("not compiled")
	}
	fr := pr.NewFrame()
	set := func(name string, v ...float32) { copy(fr[pr.globals[name].off:], v) }
	mvp := []float32{2, 0, 0, 0, 0, 3, 0, 0, 0, 0, 1, 0, 1, 1, 0, 1}
	set("mvp", mvp...)
	set("lights", 0.5, 0.25, 1, 0, 0.25, 0.25, 0.25, 0)
	set("pos", 0.5, -0.5, 0.25, 1)
	set("nrm", 0, 2, 0)
	pr.Run(fr)

	r := &glslRun{sh: sh, globals: map[string]*glslVal{}}
	for _, g := range sh.globals {
		r.globals[g.name] = newVal(g.typ)
	}
	r.globals["gl_Position"] = newVal("vec4")
	fill := func(name string, v ...float32) {
		for i := range r.globals[name].c {
			r.globals[name].c[i] = symConst(v[i])
		}
	}
	fill("mvp", mvp...)
	fill("pos", 0.5, -0.5, 0.25, 1)
	fill("nrm", 0, 2, 0)
	// the symbolic evaluator has no uniform arrays: compare the rest by
	// hand
	want := map[string][]float32{
		"gl_Position": {2, -0.5, 0.25, 1},
		"uv":          {0.75, 0.25},
		// c = (0.75,0.5,1.25); c.xz = (1.25,0.75)*0.5; + 0.25; clamp; +0.25
		"col": {0.875 + 0.25, 0.75 + 0.25, 0.625 + 0.25},
	}
	for name, w := range want {
		g := pr.globals[name]
		for i, x := range w {
			if got := fr[g.off+i]; math.Abs(float64(got-x)) > 1e-5 {
				t.Errorf("%s[%d] = %v, want %v", name, i, got, x)
			}
		}
	}
	r.runMain()
	for i, x := range want["gl_Position"] {
		if got := r.globals["gl_Position"].c[i].val(); math.Abs(float64(got-x)) > 1e-5 {
			t.Errorf("symbolic gl_Position[%d] = %v, want %v", i, got, x)
		}
	}
}
