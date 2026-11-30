package gles

import "math"

// Lighting (OpenGL ES 1.1 fixed function): per-vertex colour from up to eight
// lights, the material, and the scene's ambient light, in eye space, with
// attenuation and spot lights; GL_COLOR_MATERIAL takes the ambient and
// diffuse material from the vertex colour.
//
// Kept outside the GL struct, like the other additions, so save states from
// earlier versions still load. Light and material settings are not saved;
// games set them again before drawing lit models.

const (
	capLighting      = 0x0B50
	capColorMaterial = 0x0B57
	capLight0        = 0x4000
	normalArr        = 0x8075
)

type light struct {
	amb, dif, spec   [4]float32
	pos              [4]float32 // eye space
	spotDir          [3]float32 // eye space
	spotExp, spotCut float32
	kc, kl, kq       float32
}

type lightExt struct {
	lights                   [8]light
	mAmb, mDif, mSpec, mEmit [4]float32
	shine                    float32
	sceneAmb                 [4]float32
	normal                   [3]float32 // current normal
	na                       array      // normal array
}

var lightExts = map[*GL]*lightExt{}

func (g *GL) lightExt() *lightExt {
	e := lightExts[g]
	if e == nil {
		e = &lightExt{
			mAmb: [4]float32{0.2, 0.2, 0.2, 1}, mDif: [4]float32{0.8, 0.8, 0.8, 1},
			mSpec: [4]float32{0, 0, 0, 1}, mEmit: [4]float32{0, 0, 0, 1},
			sceneAmb: [4]float32{0.2, 0.2, 0.2, 1}, normal: [3]float32{0, 0, 1},
			na: array{size: 3, typ: 0x1406},
		}
		for i := range e.lights {
			l := &e.lights[i]
			l.amb = [4]float32{0, 0, 0, 1}
			l.pos = [4]float32{0, 0, 1, 0}
			l.spotDir = [3]float32{0, 0, -1}
			l.spotCut, l.kc = 180, 1
			if i == 0 {
				l.dif, l.spec = [4]float32{1, 1, 1, 1}, [4]float32{1, 1, 1, 1}
			} else {
				l.dif, l.spec = [4]float32{0, 0, 0, 1}, [4]float32{0, 0, 0, 1}
			}
		}
		lightExts[g] = e
	}
	return e
}

// lightCall handles lighting, material and normal functions.
func (g *GL) lightCall(name string, c *call) (uint32, bool) {
	a0, a1, a2, a3 := c.a[0], c.a[1], c.a[2], c.a[3]
	conv := fl
	if name[len(name)-1] == 'x' || name[len(name)-2:] == "xv" {
		conv = fx
	}
	vec := func(ptr uint32, n int) (v [4]float32) {
		raw := c.bytes(ptr, n*4)
		if c.bad {
			return
		}
		for i := 0; i < n; i++ {
			v[i] = conv(uint32(raw[i*4]) | uint32(raw[i*4+1])<<8 | uint32(raw[i*4+2])<<16 | uint32(raw[i*4+3])<<24)
		}
		return
	}
	switch name {
	case "glNormal3f", "glNormal3x":
		g.lightExt().normal = [3]float32{conv(a0), conv(a1), conv(a2)}
	case "glNormalPointer": // (type, stride, pointer)
		e := g.lightExt()
		e.na = array{on: e.na.on, size: 3, typ: a0, stride: a1, ptr: a2, buf: g.arrBuf}
	case "glLightf", "glLightx", "glLightfv", "glLightxv":
		i := int(a0) - capLight0
		if i < 0 || i > 7 {
			return 0, true
		}
		l := &g.lightExt().lights[i]
		vector := name[len(name)-1] == 'v'
		one := conv(a2)
		get := func(n int) [4]float32 {
			if vector {
				return vec(a2, n)
			}
			return [4]float32{one}
		}
		mv := g.stacks[0][len(g.stacks[0])-1]
		switch a1 {
		case 0x1200:
			l.amb = get(4)
		case 0x1201:
			l.dif = get(4)
		case 0x1202:
			l.spec = get(4)
		case 0x1203: // position, stored in eye space
			p := get(4)
			x, y, z, w := mv.apply(p[0], p[1], p[2], p[3])
			l.pos = [4]float32{x, y, z, w}
		case 0x1204: // spot direction
			p := get(3)
			x, y, z, _ := mv.apply(p[0], p[1], p[2], 0)
			l.spotDir = [3]float32{x, y, z}
		case 0x1205:
			l.spotExp = get(1)[0]
		case 0x1206:
			l.spotCut = get(1)[0]
		case 0x1207:
			l.kc = get(1)[0]
		case 0x1208:
			l.kl = get(1)[0]
		case 0x1209:
			l.kq = get(1)[0]
		}
	case "glMaterialf", "glMaterialx", "glMaterialfv", "glMaterialxv":
		e := g.lightExt()
		vector := name[len(name)-1] == 'v'
		var v [4]float32
		if vector {
			n := 4
			if a1 == 0x1601 {
				n = 1
			}
			v = vec(a2, n)
		} else {
			v[0] = conv(a2)
		}
		switch a1 {
		case 0x1200:
			e.mAmb = v
		case 0x1201:
			e.mDif = v
		case 0x1202:
			e.mSpec = v
		case 0x1600:
			e.mEmit = v
		case 0x1601:
			e.shine = v[0]
		case 0x1602:
			e.mAmb, e.mDif = v, v
		}
	case "glLightModelf", "glLightModelx", "glLightModelfv", "glLightModelxv":
		if a0 == 0x0B53 && name[len(name)-1] == 'v' { // scene ambient
			g.lightExt().sceneAmb = vec(a1, 4)
		}
	default:
		return 0, false
	}
	_ = a3
	return 0, true
}

// lighting reports whether draws are lit, and the light settings.
func (g *GL) lighting() *lightExt {
	if !g.caps[capLighting] {
		return nil
	}
	return g.lightExt()
}

// normalMatrix is the inverse transpose of the upper 3 x 3 of m.
func normalMatrix(m mat) [9]float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	h, i, k := m[2], m[6], m[10]
	det := a*(e*k-f*i) - b*(d*k-f*h) + c*(d*i-e*h)
	if det == 0 {
		return [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	inv := 1 / det
	// rows of the inverse transpose = columns of the inverse
	return [9]float32{
		(e*k - f*i) * inv, -(d*k - f*h) * inv, (d*i - e*h) * inv,
		-(b*k - c*i) * inv, (a*k - c*h) * inv, -(a*i - b*h) * inv,
		(b*f - c*e) * inv, -(a*f - c*d) * inv, (a*e - b*d) * inv,
	}
}

func norm3(v [3]float32) [3]float32 {
	l := float32(math.Sqrt(float64(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])))
	if l == 0 {
		return v
	}
	return [3]float32{v[0] / l, v[1] / l, v[2] / l}
}

func dot3(a, b [3]float32) float32 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

// shade computes a lit vertex colour. eye is the vertex in eye space, n its
// eye-space normal (normalised), col the vertex colour (used with
// GL_COLOR_MATERIAL).
func (g *GL) shade(e *lightExt, eye [4]float32, n [3]float32, col [4]float32) [4]float32 {
	amb, dif := e.mAmb, e.mDif
	if g.caps[capColorMaterial] {
		amb, dif = col, col
	}
	var out [4]float32
	for k := 0; k < 3; k++ {
		out[k] = e.mEmit[k] + amb[k]*e.sceneAmb[k]
	}
	var v [3]float32
	if eye[3] != 0 {
		v = [3]float32{eye[0] / eye[3], eye[1] / eye[3], eye[2] / eye[3]}
	}
	for i := 0; i < 8; i++ {
		if !g.caps[uint32(capLight0+i)] {
			continue
		}
		l := &e.lights[i]
		var L [3]float32
		att := float32(1)
		if l.pos[3] == 0 {
			L = norm3([3]float32{l.pos[0], l.pos[1], l.pos[2]})
		} else {
			d := [3]float32{l.pos[0]/l.pos[3] - v[0], l.pos[1]/l.pos[3] - v[1], l.pos[2]/l.pos[3] - v[2]}
			dist := float32(math.Sqrt(float64(dot3(d, d))))
			L = norm3(d)
			if q := l.kc + l.kl*dist + l.kq*dist*dist; q > 0 {
				att = 1 / q
			}
			if l.spotCut != 180 {
				sd := norm3(l.spotDir)
				cosA := -dot3(L, sd)
				if cosA < float32(math.Cos(float64(l.spotCut)*math.Pi/180)) {
					att = 0
				} else if l.spotExp != 0 {
					att *= float32(math.Pow(float64(cosA), float64(l.spotExp)))
				}
			}
		}
		if att == 0 {
			continue
		}
		nl := dot3(n, L)
		var spec float32
		if nl > 0 && (l.spec[0] != 0 || l.spec[1] != 0 || l.spec[2] != 0) {
			h := norm3([3]float32{L[0], L[1], L[2] + 1})
			if nh := dot3(n, h); nh > 0 {
				spec = float32(math.Pow(float64(nh), float64(e.shine)))
			}
		}
		if nl < 0 {
			nl = 0
		}
		for k := 0; k < 3; k++ {
			out[k] += att * (amb[k]*l.amb[k] + nl*dif[k]*l.dif[k] + spec*e.mSpec[k]*l.spec[k])
		}
	}
	out[3] = dif[3]
	for k := range out {
		if out[k] < 0 {
			out[k] = 0
		} else if out[k] > 1 {
			out[k] = 1
		}
	}
	return out
}
