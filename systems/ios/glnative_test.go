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
