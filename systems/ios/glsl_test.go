package ios

import "testing"

const testVS = `attribute vec4 position;
attribute vec2 textureCoordinates;
uniform mat4 matrix;
varying vec2 fragmentTextureCoordinates;
void main() {
	gl_Position = matrix * position;
	fragmentTextureCoordinates = textureCoordinates;
}`

const testFS = `#ifdef GL_ES
precision highp float;
#endif
uniform sampler2D texture;
uniform float alpha;
uniform vec4 constantColor;
uniform bool useConstantColor;
varying mediump vec2 fragmentTextureCoordinates;
vec4 setToConstantColor();
void main() {
	vec4 finalColor;
	if (useConstantColor)
		finalColor = setToConstantColor();
	else
		finalColor = texture2D(texture, fragmentTextureCoordinates).rgba;
	gl_FragColor = vec4(alpha*finalColor.r, alpha*finalColor.g, alpha*finalColor.b, alpha*finalColor.a);
}
vec4 setToConstantColor() {
	vec4 imageColor = texture2D(texture, fragmentTextureCoordinates).rgba;
	float resultingAlpha = imageColor.a * constantColor.a;
	return vec4(resultingAlpha*constantColor.r, resultingAlpha*constantColor.g, resultingAlpha*constantColor.b, resultingAlpha);
}`

func testProgram(t *testing.T, vs, fs string) *glProgram {
	p := &glProgram{vsh: parseGLSL(vs), fsh: parseGLSL(fs), uniforms: map[string]uint32{}, attribs: map[string]uint32{}, cache: map[string]*fragProg{}}
	if p.vsh.err != "" || p.fsh.err != "" {
		t.Fatal(p.vsh.err, p.fsh.err)
	}
	for _, sh := range []*glslShader{p.vsh, p.fsh} {
		for _, g := range sh.globals {
			if g.qual == "uniform" {
				if _, ok := p.uniforms[g.name]; !ok {
					p.uniforms[g.name] = uint32(len(p.uloc))
					p.uloc = append(p.uloc, glUniform{name: g.name, typ: g.typ, val: make([]float32, glslSize(g.typ))})
				}
			}
		}
	}
	return p
}

func setUniform(p *glProgram, name string, v ...float32) { copy(p.uloc[p.uniforms[name]].val, v) }

func TestGLSLVertex(t *testing.T) {
	p := testProgram(t, testVS, testFS)
	setUniform(p, "matrix", 2, 0, 0, 0, 0, 3, 0, 0, 0, 0, 1, 0, 10, 20, 0, 1)
	r := &glslRun{sh: p.vsh, globals: p.globalsFor(p.vsh, false)}
	pos := r.globals["position"]
	for i, f := range []float32{1, 1, 0, 1} {
		pos.c[i] = symConst(f)
	}
	r.globals["textureCoordinates"].c[0] = symConst(0.25)
	if !r.runMain() {
		t.Fatal("run failed")
	}
	gp := r.globals["gl_Position"].c
	if gp[0].val() != 12 || gp[1].val() != 23 || gp[3].val() != 1 {
		t.Fatalf("gl_Position = %v %v %v %v", gp[0].val(), gp[1].val(), gp[2].val(), gp[3].val())
	}
	if r.globals["fragmentTextureCoordinates"].c[0].val() != 0.25 {
		t.Fatal("varying not passed")
	}
}

func TestGLSLFragment(t *testing.T) {
	m := &Machine{}
	p := testProgram(t, testVS, testFS)
	setUniform(p, "alpha", 0.5)
	fp := m.fragFor(p)
	if !fp.ok || !fp.modulate || fp.texFrom != "fragmentTextureCoordinates" || fp.colW != [4]float32{0.5, 0.5, 0.5, 0.5} {
		t.Fatalf("plain texture: %+v", fp)
	}
	setUniform(p, "useConstantColor", 1)
	setUniform(p, "constantColor", 1, 0.5, 0, 0.8)
	fp = m.fragFor(p)
	if !fp.ok || fp.modulate {
		t.Fatalf("constant colour: %+v", fp)
	}
	out := fp.eval([4]float32{0.2, 0.3, 0.4, 1}, [4]float32{})
	want := [4]float32{0.4, 0.2, 0, 0.4} // alpha * a*cA * (cR, cG, cB, 1)
	for i := range out {
		if d := out[i] - want[i]; d > 1e-5 || d < -1e-5 {
			t.Fatalf("constant colour gives %v, want %v", out, want)
		}
	}
}

func TestGLSLVaryingColour(t *testing.T) {
	m := &Machine{}
	p := testProgram(t, `attribute vec4 a_pos; attribute vec4 a_col; attribute vec2 a_uv;
varying lowp vec4 v_col; varying vec2 v_uv; uniform mat4 u_mvp;
void main() { v_col = a_col; v_uv = a_uv; gl_Position = u_mvp * a_pos; }`,
		`precision mediump float; varying lowp vec4 v_col; varying vec2 v_uv; uniform sampler2D s;
void main() { gl_FragColor = v_col * texture2D(s, v_uv); }`)
	fp := m.fragFor(p)
	if !fp.ok || !fp.modulate || len(fp.cSlots) != 4 {
		t.Fatalf("varying colour: %+v", fp)
	}
}
