package ios

import "strings"

// Some shaders that must run per pixel are common enough (Unity's own,
// the same in every game) to be worth doing in Go: they are recognised by
// their source, with spaces and the version and precision lines left out.

// unityProjector is Unity's Projector/Multiply (a blob shadow under a
// character): the shadow texture where the falloff texture lets it fall,
// multiplied into what is drawn.
const unityProjector = `uniformsampler2D_ShadowTex;uniformsampler2D_FalloffTex;varyinghighpvec4xlv_TEXCOORD0;varyinghighpvec4xlv_TEXCOORD1;voidmain(){lowpvec4texS_1;lowpvec4tmpvar_2;tmpvar_2=texture2DProj(_ShadowTex,xlv_TEXCOORD0);texS_1.xyz=tmpvar_2.xyz;texS_1.w=(1.0-tmpvar_2.w);lowpvec4tmpvar_3;tmpvar_3=mix(vec4(1.0,1.0,1.0,0.0),texS_1,texture2DProj(_FalloffTex,xlv_TEXCOORD1).wwww);gl_FragData[0]=tmpvar_3;}`

// unityProjectorFog is Projector/Multiply with fog: fogged to white, as
// a multiplied pass fades away.
const unityProjectorFog = `uniformsampler2D_ShadowTex;uniformsampler2D_FalloffTex;varyinghighpvec4xlv_TEXCOORD0;varyinghighpvec4xlv_TEXCOORD1;varyinghighpfloatxlv_TEXCOORD2;voidmain(){lowpvec4res_1;lowpvec4texS_2;lowpvec4tmpvar_3;tmpvar_3=texture2DProj(_ShadowTex,xlv_TEXCOORD0);texS_2.xyz=tmpvar_3.xyz;texS_2.w=(1.0-tmpvar_3.w);lowpvec4tmpvar_4;tmpvar_4=mix(vec4(1.0,1.0,1.0,0.0),texS_2,texture2DProj(_FalloffTex,xlv_TEXCOORD1).wwww);res_1.w=tmpvar_4.w;highpfloattmpvar_5;tmpvar_5=clamp(xlv_TEXCOORD2,0.0,1.0);res_1.xyz=mix(vec3(1.0,1.0,1.0),tmpvar_4.xyz,vec3(tmpvar_5));gl_FragData[0]=res_1;}`

// unityLightmapFog is Unity's unlit lightmapped shader with fog (Legacy
// Shaders/Lightmapped/VertexLit's mobile form): texture × lightmap × 2,
// fogged; most of a lightmapped 3D world.
const unityLightmapFog = `uniformlowpvec4unity_FogColor;uniformsampler2Dunity_Lightmap;uniformsampler2D_MainTex;varyinghighpvec2xlv_TEXCOORD0;varyinghighpvec2xlv_TEXCOORD1;varyinglowpfloatxlv_TEXCOORD2;voidmain(){lowpvec4col_1;lowpvec4tmpvar_2;tmpvar_2=texture2D(unity_Lightmap,xlv_TEXCOORD0);col_1.w=tmpvar_2.w;col_1.xyz=(texture2D(_MainTex,xlv_TEXCOORD1)*tmpvar_2).xyz;col_1.xyz=(col_1*2.0).xyz;col_1.w=1.0;col_1.xyz=mix(unity_FogColor.xyz,col_1.xyz,vec3(xlv_TEXCOORD2));gl_FragData[0]=col_1;}`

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
	sample := func(fr []float32, s int, x, y float32) [4]float32 {
		u := int(fr[s])
		if u < 0 || u >= glUnits || pp.tex[u] == nil {
			return [4]float32{0, 0, 0, 1}
		}
		return pp.tex[u].sample(x, y)
	}
	switch glslKey(sh.src) {
	case unityLightmapFog:
		lm, main := g["unity_Lightmap"].off, g["_MainTex"].off
		tc0, tc1, fog, fc := g["xlv_TEXCOORD0"].off, g["xlv_TEXCOORD1"].off, g["xlv_TEXCOORD2"].off, g["unity_FogColor"].off
		o := pp.out
		return func(fr []float32) bool {
			l := sample(fr, lm, fr[tc0], fr[tc0+1])
			t := sample(fr, main, fr[tc1], fr[tc1+1])
			f := fr[fog]
			for k := 0; k < 3; k++ {
				c := t[k] * l[k] * 2
				fr[o+k] = fr[fc+k] + (c-fr[fc+k])*f
			}
			fr[o+3] = 1
			return true
		}
	case unityProjector, unityProjectorFog:
		fogOff := -1
		if v, ok := g["xlv_TEXCOORD2"]; ok && glslKey(sh.src) == unityProjectorFog {
			fogOff = v.off
		}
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
			fr[o+3] = (1 - s[3]) * f
			if fogOff >= 0 {
				f *= min(max(fr[fogOff], 0), 1) // the fog takes the colour back towards white
			}
			fr[o] = 1 + (s[0]-1)*f
			fr[o+1] = 1 + (s[1]-1)*f
			fr[o+2] = 1 + (s[2]-1)*f
			return true
		}
	}
	return nil
}

// noNativeFrag turns the Go forms off (tests compare).
var noNativeFrag bool
