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

// Unity's fixed-function emulation: two combiner stages in their own blocks,
// each declaring a local named texture; the second samples its unit but
// only scales the first stage's result by a constant.
func TestGLSLUnityTwoStages(t *testing.T) {
	m := &Machine{}
	p := testProgram(t, `attribute vec4 a_pos; attribute vec4 a_col; attribute vec2 a_uv0; attribute vec2 a_uv1;
varying lowp vec4 v_color; varying highp vec2 v_texCoord0; varying highp vec2 v_texCoord1;
void main() { v_color = a_col; v_texCoord0 = a_uv0; v_texCoord1 = a_uv1; gl_Position = a_pos; }`, `
varying lowp vec4 v_color;
varying highp vec2 v_texCoord0;
uniform sampler2D u_sampler0;
uniform mediump vec4 _glesTextureEnvColor0;
varying highp vec2 v_texCoord1;
uniform sampler2D u_sampler1;
uniform mediump vec4 _glesTextureEnvColor1;

void main()
{
    lowp vec4 color = v_color;
    {
        /* Combiner 0 */
        lowp vec4 texture = texture2D(u_sampler0, v_texCoord0);
        lowp vec4 prev = v_color;
        color.rgb = (texture).rgb * (v_color).rgb;
        color.a = (texture).a * (v_color).a;
    }
    {
        /* Combiner 1 */
        lowp vec4 texture = texture2D(u_sampler1, v_texCoord1);
        lowp vec4 prev = color;
        color.rgb = (prev).rgb * (_glesTextureEnvColor1).rgb * float(2.0);
        color.a = (prev).a * (_glesTextureEnvColor1).a;
    }
    gl_FragColor = color;
}`)
	setUniform(p, "u_sampler1", 1)
	setUniform(p, "_glesTextureEnvColor1", 0.5, 0.5, 0.5, 1)
	fp := m.fragFor(p)
	if !fp.ok || fp.texFrom != "v_texCoord0" {
		t.Fatalf("two stages: %+v", fp)
	}
	out := fp.eval([4]float32{0.2, 0.4, 0.6, 0.5}, [4]float32{1, 1, 1, 1})
	want := [4]float32{0.2, 0.4, 0.6, 0.5}
	for i := range out {
		if d := out[i] - want[i]; d > 1e-4 || d < -1e-4 {
			t.Fatalf("two stages give %v, want %v (terms %v)", out, want, fp.terms)
		}
	}
}

// A varying copied whole, kept in a local or swizzled still reaches the
// output (they used to read as zero), and texture coordinates kept in a local
// still find their varying.
func TestGLSLVaryingCopies(t *testing.T) {
	vs := `attribute vec4 a_pos; attribute vec4 a_col; attribute vec2 a_uv;
varying lowp vec4 v_color; varying highp vec2 v_uv;
void main() { v_color = a_col; v_uv = a_uv; gl_Position = a_pos; }`
	hdr := "precision mediump float; varying lowp vec4 v_color; varying highp vec2 v_uv; uniform sampler2D s;\n"
	tex := [4]float32{0.5, 0.25, 1, 0.5}
	col := [4]float32{0.5, 1, 0.5, 0.8}
	for _, c := range []struct {
		body string
		want [4]float32
	}{
		{"void main() { gl_FragColor = v_color; }", col},
		{"void main() { vec4 c = v_color; c.a *= 0.5; gl_FragColor = c; }", [4]float32{0.5, 1, 0.5, 0.4}},
		{"void main() { gl_FragColor = vec4(v_color.rgb, 1.0); }", [4]float32{0.5, 1, 0.5, 1}},
		{"void main() { vec2 uv = v_uv; gl_FragColor = texture2D(s, uv); }", tex},
		{"void main() { vec4 c = texture2D(s, v_uv); gl_FragColor = vec4(c.rgb * v_color.rgb, c.a); }", [4]float32{0.25, 0.25, 0.5, 0.5}},
	} {
		m := &Machine{}
		p := testProgram(t, vs, hdr+c.body)
		fp := m.fragFor(p)
		var cv [4]float32
		for i, s := range fp.cSlots {
			cv[i] = col[s[len(s)-1]-'0']
		}
		out := fp.eval(tex, cv)
		for i := range out {
			if d := out[i] - c.want[i]; !fp.ok || d > 1e-4 || d < -1e-4 {
				t.Fatalf("%s: ok %v gives %v, want %v", c.body, fp.ok, out, c.want)
			}
		}
	}
}

// A movie shader samples three planes (Y, Cr, Cb) at the same coordinates on
// three units. Each gets a channel of one combined texture, which is built
// from the planes at their own sizes.
func TestGLSLYUVPlanes(t *testing.T) {
	m := &Machine{}
	p := testProgram(t, `attribute vec4 v; attribute vec4 uv; varying highp vec2 xlv_TEXCOORD0;
void main() { gl_Position = v; xlv_TEXCOORD0 = uv.xy; }`, `
varying highp vec2 xlv_TEXCOORD0;
uniform sampler2D _YTex;
uniform highp vec4 _TintColor;
uniform sampler2D _CrTex;
uniform sampler2D _CbTex;
void main ()
{
	mediump vec4 rgbVec;
	mediump vec4 yuvVec;
	lowp vec4 tmpvar_1;
	tmpvar_1.w = 1.0;
	tmpvar_1.x = texture2D (_YTex, xlv_TEXCOORD0).x;
	tmpvar_1.y = texture2D (_CrTex, xlv_TEXCOORD0).y;
	tmpvar_1.z = texture2D (_CbTex, xlv_TEXCOORD0).z;
	yuvVec = tmpvar_1;
	rgbVec.x = dot (vec4(1.16438, 0.0, 1.59603, -0.870785), yuvVec);
	rgbVec.y = dot (vec4(1.16438, -0.391762, -0.812969, 0.529594), yuvVec);
	rgbVec.z = dot (vec4(1.16438, 2.01723, 0.0, -1.08139), yuvVec);
	rgbVec.w = 1.0;
	gl_FragColor = rgbVec * _TintColor;
}`)
	setUniform(p, "_YTex", 0)
	setUniform(p, "_CrTex", 1)
	setUniform(p, "_CbTex", 2)
	setUniform(p, "_TintColor", 1, 1, 1, 1)
	fp := m.fragFor(p)
	if !fp.ok || fp.comp == nil {
		t.Fatalf("not combined: %+v", fp)
	}
	if want := [4]texSrc{{0, 0}, {1, 1}, {2, 2}, {-1, 0}}; *fp.comp != want {
		t.Fatalf("channels %v, want %v", *fp.comp, want)
	}
	y, cr, cb := float32(0.5), float32(0.25), float32(0.75)
	out := fp.eval([4]float32{y, cr, cb, 1}, [4]float32{1, 1, 1, 1})
	want := [4]float32{
		1.16438*y + 1.59603*cb - 0.870785,
		1.16438*y - 0.391762*cr - 0.812969*cb + 0.529594,
		1.16438*y + 2.01723*cr - 1.08139,
		1,
	}
	for i := range out {
		if d := out[i] - want[i]; d > 1e-4 || d < -1e-4 {
			t.Fatalf("got %v, want %v", out, want)
		}
	}

	// the combined texture: a 4×2 luma plane and 2×1 chroma planes
	plane := func(w, h int, v ...byte) *glTex {
		tx := &glTex{glSurface: glSurface{w: w, h: h}}
		for _, b := range v {
			tx.pix = append(tx.pix, b, b, b, 255)
		}
		return tx
	}
	g := &glCtx{share: &glShare{tex: map[uint32]*glTex{
		1: plane(4, 2, 10, 20, 30, 40, 50, 60, 70, 80),
		2: plane(2, 1, 100, 110),
		3: plane(2, 1, 200, 210),
	}}}
	g.texBound[0], g.texBound[1], g.texBound[2] = 1, 2, 3
	ct := g.combine(fp.comp)
	if ct == nil || ct.w != 4 || ct.h != 2 {
		t.Fatalf("combined texture %+v", ct)
	}
	texel := func(x, y int) [4]byte {
		i := (y*4 + x) * 4
		return [4]byte(ct.pix[i : i+4])
	}
	if got := texel(0, 0); got != [4]byte{10, 100, 200, 255} {
		t.Errorf("texel 0,0 = %v", got)
	}
	if got := texel(3, 1); got != [4]byte{80, 110, 210, 255} {
		t.Errorf("texel 3,1 = %v", got)
	}
}
