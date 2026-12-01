package gles

import "math"

// Fog (OpenGL ES 1.1, GL_FOG): worked out per vertex from its distance
// from the eye and blended in per pixel after texturing. Its settings are
// kept beside the GL rather than in it, so the GL's layout (and with it
// save states made before fog was drawn) stays the same.

type fogParams struct {
	mode                uint32 // 0x0800 EXP, 0x0801 EXP2, 0x2601 LINEAR
	density, start, end float32
	color               [4]float32
}

var fogs = map[*GL]*fogParams{}

func (g *GL) fog() *fogParams {
	f := fogs[g]
	if f == nil {
		f = &fogParams{mode: 0x0800, density: 1, end: 1}
		fogs[g] = f
	}
	return f
}

// fogOn is the fog settings while GL_FOG is enabled, else nil.
func (g *GL) fogOn() *fogParams {
	if !g.caps[0x0B60] {
		return nil
	}
	return g.fog()
}

func (g *GL) fogColor() *[4]float32 {
	if f := g.fogOn(); f != nil {
		return &f.color
	}
	return nil
}

// amount is how much fog a point at eye-space z gets (1 - the GL's f).
func (f *fogParams) amount(ez float32) float32 {
	d := float64(ez)
	if d < 0 {
		d = -d
	}
	var k float64
	switch f.mode {
	case 0x2601:
		if f.end == f.start {
			return 0
		}
		k = (float64(f.end) - d) / float64(f.end-f.start)
	case 0x0801:
		x := float64(f.density) * d
		k = math.Exp(-x * x)
	default:
		k = math.Exp(-float64(f.density) * d)
	}
	if k > 1 {
		k = 1
	} else if k < 0 {
		k = 0
	}
	return float32(1 - k)
}

func (g *GL) fogCall(name string, c *call) {
	f := g.fog()
	pname := c.arg(0)
	vector := name == "glFogfv" || name == "glFogxv"
	conv := func(v uint32) float32 {
		if name == "glFogx" || name == "glFogxv" {
			return fx(v)
		}
		return fl(v)
	}
	one := c.arg(1)
	if vector {
		one = c.u32(c.arg(1))
	}
	switch pname {
	case 0x0B65: // GL_FOG_MODE: an enum, given as an int (or a float in glFogf)
		m := one
		if name == "glFogf" || name == "glFogfv" {
			m = uint32(fl(one))
		}
		f.mode = m
	case 0x0B62:
		f.density = conv(one)
	case 0x0B63:
		f.start = conv(one)
	case 0x0B64:
		f.end = conv(one)
	case 0x0B66:
		if vector {
			for i := range f.color {
				f.color[i] = conv(c.u32(c.arg(1) + uint32(4*i)))
			}
		}
	}
}
