package ios

import "strings"

// Some shaders that must run per pixel are common enough (Unity's own,
// the same in every game) to be worth doing in Go: they are recognised by
// their source, with spaces and the version and precision lines left out.

// unityProjector is Unity's Projector/Multiply (a blob shadow under a
// character): the shadow texture where the falloff texture lets it fall,
// multiplied into what is drawn.
const unityProjector = `uniformsampler2D_ShadowTex;uniformsampler2D_FalloffTex;varyinghighpvec4xlv_TEXCOORD0;varyinghighpvec4xlv_TEXCOORD1;voidmain(){lowpvec4texS_1;lowpvec4tmpvar_2;tmpvar_2=texture2DProj(_ShadowTex,xlv_TEXCOORD0);texS_1.xyz=tmpvar_2.xyz;texS_1.w=(1.0-tmpvar_2.w);lowpvec4tmpvar_3;tmpvar_3=mix(vec4(1.0,1.0,1.0,0.0),texS_1,texture2DProj(_FalloffTex,xlv_TEXCOORD1).wwww);gl_FragData[0]=tmpvar_3;}`

// glslKey is a shader's source without spaces, version or precision.
func glslKey(src string) string {
	var b strings.Builder
	for _, c := range src {
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			b.WriteRune(c)
		}
	}
	k := b.String()
	for _, cut := range []string{"precisionhighpfloat;", "precisionmediumpfloat;", "#version100"} {
		k = strings.ReplaceAll(k, cut, "")
	}
	return k
}

// nativeFrag returns a Go form of a known fragment shader, or nil.
func nativeFrag(pp *pixProg, sh *glslShader) func(fr []float32) bool {
	if sh == nil || sh.src == "" || noNativeFrag {
		return nil
	}
	g := pp.fc.globals
	switch glslKey(sh.src) {
	case unityProjector:
		shadow, falloff := g["_ShadowTex"].off, g["_FalloffTex"].off
		tc0, tc1 := g["xlv_TEXCOORD0"].off, g["xlv_TEXCOORD1"].off
		o := pp.out
		lookup := func(fr []float32, s, tc int) [4]float32 {
			u := int(fr[s])
			if u < 0 || u >= glUnits || pp.tex[u] == nil {
				return [4]float32{0, 0, 0, 1}
			}
			x, y, q := fr[tc], fr[tc+1], fr[tc+3]
			if q != 0 {
				x, y = x/q, y/q
			}
			return pp.tex[u].sample(x, y)
		}
		return func(fr []float32) bool {
			f := lookup(fr, falloff, tc1)[3]
			if f == 0 {
				fr[o], fr[o+1], fr[o+2], fr[o+3] = 1, 1, 1, 0
				return true
			}
			s := lookup(fr, shadow, tc0)
			fr[o] = 1 + (s[0]-1)*f
			fr[o+1] = 1 + (s[1]-1)*f
			fr[o+2] = 1 + (s[2]-1)*f
			fr[o+3] = (1 - s[3]) * f
			return true
		}
	}
	return nil
}

// noNativeFrag turns the Go forms off (tests compare).
var noNativeFrag bool
