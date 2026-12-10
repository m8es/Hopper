package ios

import (
	"math/rand"
	"strings"
	"testing"
)

// The Go forms of known shaders give what the shaders do.
func TestNativeFrag(t *testing.T) {
	// as Unity hands it over, precision spliced in after the #
	src := "#precision highp float;\nversion 100\n\n\nuniform sampler2D _ShadowTex;\nuniform sampler2D _FalloffTex;\nvarying highp vec4 xlv_TEXCOORD0;\nvarying highp vec4 xlv_TEXCOORD1;\nvoid main ()\n{\n  lowp vec4 texS_1;\n  lowp vec4 tmpvar_2;\n  tmpvar_2 = texture2DProj (_ShadowTex, xlv_TEXCOORD0);\n  texS_1.xyz = tmpvar_2.xyz;\n  texS_1.w = (1.0 - tmpvar_2.w);\n  lowp vec4 tmpvar_3;\n  tmpvar_3 = mix (vec4(1.0, 1.0, 1.0, 0.0), texS_1, texture2DProj (_FalloffTex, xlv_TEXCOORD1).wwww);\n  gl_FragData[0] = tmpvar_3;\n}\n"
	sh := parseGLSL(src)
	sh.src = src
	fc := compileGLSL(parseGLSL(strings.ReplaceAll(src, "gl_FragData[0]", "gl_FragColor")), true)
	if fc == nil {
		t.Fatal("not compiled:", sh.err, glslCompileErr)
	}
	r := rand.New(rand.NewSource(1))
	mk := func() *glTex {
		tx := &glTex{glSurface: glSurface{w: 4, h: 4, pix: make([]byte, 64)}, magF: 0x2600, minF: 0x2600}
		r.Read(tx.pix)
		for k := 0; k < 64; k += 8 {
			tx.pix[k+3] = 0 // some clear texels
		}
		return tx
	}
	units := map[int]*drawUnit{0: {t: mk(), near: true}, 1: {t: mk(), near: true}}
	pp := &pixProg{fc: fc, tex: units, out: fc.globals["gl_FragColor"].off}
	fc.tex = func(unit int, coord []float32, out []float32) {
		c := units[unit].sample(coord[0], coord[1])
		copy(out, c[:])
	}
	nat := nativeFrag(pp, sh)
	if nat == nil {
		t.Fatal("projector shader not recognised")
	}
	fr := fc.NewFrame()
	g := fc.globals
	fr[g["_ShadowTex"].off], fr[g["_FalloffTex"].off] = 0, 1
	o := pp.out
	for i := 0; i < 200; i++ {
		for _, v := range []string{"xlv_TEXCOORD0", "xlv_TEXCOORD1"} {
			off := g[v].off
			fr[off], fr[off+1], fr[off+2], fr[off+3] = r.Float32()*2, r.Float32()*2, r.Float32(), 0.5+r.Float32()*1.5
		}
		fc.Run(fr)
		want := [4]float32{fr[o], fr[o+1], fr[o+2], fr[o+3]}
		nat(fr)
		for k := 0; k < 4; k++ {
			if d := fr[o+k] - want[k]; d > 1e-5 || d < -1e-5 {
				t.Fatalf("pixel %d: Go form %v, shader %v", i, fr[o:o+4], want)
			}
		}
	}
}

func TestHalfToFloat(t *testing.T) {
	for _, c := range []struct {
		h uint16
		f float32
	}{{0x3c00, 1}, {0xc000, -2}, {0x3555, 0.33325195}, {0x7bff, 65504}, {0x0001, 5.9604645e-08}, {0x8000, 0}, {0x0400, 6.1035156e-05}} {
		if got := halfToFloat(c.h); got != c.f {
			t.Errorf("half %#x: %v, want %v", c.h, got, c.f)
		}
	}
}

// The lightmapped shader's Go form gives what the shader does.
func TestNativeLightmap(t *testing.T) {
	src := "#precision highp float;\nversion 100\n\n\nuniform lowp vec4 unity_FogColor;\nuniform sampler2D unity_Lightmap;\nuniform sampler2D _MainTex;\nvarying highp vec2 xlv_TEXCOORD0;\nvarying highp vec2 xlv_TEXCOORD1;\nvarying lowp float xlv_TEXCOORD2;\nvoid main ()\n{\n  lowp vec4 col_1;\n  lowp vec4 tmpvar_2;\n  tmpvar_2 = texture2D (unity_Lightmap, xlv_TEXCOORD0);\n  col_1.w = tmpvar_2.w;\n  col_1.xyz = (texture2D (_MainTex, xlv_TEXCOORD1) * tmpvar_2).xyz;\n  col_1.xyz = (col_1 * 2.0).xyz;\n  col_1.w = 1.0;\n  col_1.xyz = mix (unity_FogColor.xyz, col_1.xyz, vec3(xlv_TEXCOORD2));\n  gl_FragData[0] = col_1;\n}\n"
	sh := parseGLSL(src)
	sh.src = src
	fc := compileGLSL(parseGLSL(strings.ReplaceAll(src, "gl_FragData[0]", "gl_FragColor")), true)
	if fc == nil {
		t.Fatal("not compiled:", glslCompileErr)
	}
	r := rand.New(rand.NewSource(2))
	mk := func() *glTex {
		tx := &glTex{glSurface: glSurface{w: 4, h: 4, pix: make([]byte, 64)}}
		r.Read(tx.pix)
		return tx
	}
	units := map[int]*drawUnit{0: {t: mk()}, 1: {t: mk()}}
	pp := &pixProg{fc: fc, tex: units, out: fc.globals["gl_FragColor"].off}
	fc.tex = func(unit int, coord []float32, out []float32) {
		c := units[unit].sample(coord[0], coord[1])
		copy(out, c[:])
	}
	nat := nativeFrag(pp, sh)
	if nat == nil {
		t.Fatal("lightmap shader not recognised")
	}
	fr := fc.NewFrame()
	g := fc.globals
	fr[g["unity_Lightmap"].off], fr[g["_MainTex"].off] = 0, 1
	fr[g["unity_FogColor"].off], fr[g["unity_FogColor"].off+1], fr[g["unity_FogColor"].off+2] = 0.3, 0.5, 0.7
	o := pp.out
	for i := 0; i < 200; i++ {
		for _, v := range []string{"xlv_TEXCOORD0", "xlv_TEXCOORD1"} {
			fr[g[v].off], fr[g[v].off+1] = r.Float32()*2-0.5, r.Float32()*2-0.5
		}
		fr[g["xlv_TEXCOORD2"].off] = r.Float32()
		fc.Run(fr)
		want := [4]float32{fr[o], fr[o+1], fr[o+2], fr[o+3]}
		nat(fr)
		for k := 0; k < 4; k++ {
			if d := fr[o+k] - want[k]; d > 1e-5 || d < -1e-5 {
				t.Fatalf("pixel %d: Go form %v, shader %v", i, fr[o:o+4], want)
			}
		}
	}
}

// The fogged projector's Go form gives what the shader does.
func TestNativeProjectorFog(t *testing.T) {
	src := "#verprecision highp float;\nsion 100\n\n\nuniform sampler2D _ShadowTex;\nuniform sampler2D _FalloffTex;\nvarying highp vec4 xlv_TEXCOORD0;\nvarying highp vec4 xlv_TEXCOORD1;\nvarying highp float xlv_TEXCOORD2;\nvoid main ()\n{\n  lowp vec4 res_1;\n  lowp vec4 texS_2;\n  lowp vec4 tmpvar_3;\n  tmpvar_3 = texture2DProj (_ShadowTex, xlv_TEXCOORD0);\n  texS_2.xyz = tmpvar_3.xyz;\n  texS_2.w = (1.0 - tmpvar_3.w);\n  lowp vec4 tmpvar_4;\n  tmpvar_4 = mix (vec4(1.0, 1.0, 1.0, 0.0), texS_2, texture2DProj (_FalloffTex, xlv_TEXCOORD1).wwww);\n  res_1.w = tmpvar_4.w;\n  highp float tmpvar_5;\n  tmpvar_5 = clamp (xlv_TEXCOORD2, 0.0, 1.0);\n  res_1.xyz = mix (vec3(1.0, 1.0, 1.0), tmpvar_4.xyz, vec3(tmpvar_5));\n  gl_FragData[0] = res_1;\n}\n"
	sh := parseGLSL(src)
	sh.src = src
	fc := compileGLSL(parseGLSL(strings.ReplaceAll(src, "gl_FragData[0]", "gl_FragColor")), true)
	r := rand.New(rand.NewSource(3))
	mk := func() *glTex {
		tx := &glTex{glSurface: glSurface{w: 4, h: 4, pix: make([]byte, 64)}}
		r.Read(tx.pix)
		return tx
	}
	units := map[int]*drawUnit{0: {t: mk()}, 1: {t: mk()}}
	pp := &pixProg{fc: fc, tex: units, out: fc.globals["gl_FragColor"].off}
	fc.tex = func(unit int, coord []float32, out []float32) {
		c := units[unit].sample(coord[0], coord[1])
		copy(out, c[:])
	}
	nat := nativeFrag(pp, sh)
	if nat == nil {
		t.Fatal("fogged projector shader not recognised")
	}
	fr := fc.NewFrame()
	g := fc.globals
	fr[g["_ShadowTex"].off], fr[g["_FalloffTex"].off] = 0, 1
	o := pp.out
	for i := 0; i < 200; i++ {
		for _, v := range []string{"xlv_TEXCOORD0", "xlv_TEXCOORD1"} {
			off := g[v].off
			fr[off], fr[off+1], fr[off+2], fr[off+3] = r.Float32()*2, r.Float32()*2, r.Float32(), 0.5+r.Float32()
		}
		fr[g["xlv_TEXCOORD2"].off] = r.Float32()*1.4 - 0.2
		fc.Run(fr)
		want := [4]float32{fr[o], fr[o+1], fr[o+2], fr[o+3]}
		nat(fr)
		for k := 0; k < 4; k++ {
			if d := fr[o+k] - want[k]; d > 1e-5 || d < -1e-5 {
				t.Fatalf("pixel %d: Go form %v, shader %v", i, fr[o:o+4], want)
			}
		}
	}
}
