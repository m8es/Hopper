package gles

import (
	"math"
	"testing"
)

// A light shining straight at a surface lights it fully; turned away by a
// rotation of the model, the same surface gets only ambient light.
func TestLighting(t *testing.T) {
	g := New(16, 16)
	e := g.lightExt()
	g.caps[capLighting], g.caps[capLight0] = true, true
	e.mAmb, e.mDif = [4]float32{0, 0, 0, 1}, [4]float32{1, 0.5, 0, 1}
	e.sceneAmb = [4]float32{0.1, 0.1, 0.1, 1}
	// light 0 defaults: directional, towards +z in eye space, white diffuse
	c := g.shade(e, [4]float32{0, 0, -5, 1}, [3]float32{0, 0, 1}, [4]float32{1, 1, 1, 1})
	if c[0] != 1 || c[1] != 0.5 || c[2] != 0 {
		t.Fatalf("facing the light: %v", c)
	}
	// rotate the model 90 degrees about x: the normal (0,0,1) turns to (0,-1,0)
	s, co := float32(math.Sin(math.Pi/2)), float32(math.Cos(math.Pi/2))
	rot := mat{1, 0, 0, 0, 0, co, s, 0, 0, -s, co, 0, 0, 0, 0, 1}
	nm := normalMatrix(rot)
	n := [3]float32{nm[0]*0 + nm[1]*0 + nm[2]*1, nm[3]*0 + nm[4]*0 + nm[5]*1, nm[6]*0 + nm[7]*0 + nm[8]*1}
	if math.Abs(float64(n[1]+1)) > 1e-5 || math.Abs(float64(n[2])) > 1e-5 {
		t.Fatalf("rotated normal %v, want (0,-1,0)", n)
	}
	c = g.shade(e, [4]float32{0, 0, -5, 1}, norm3(n), [4]float32{1, 1, 1, 1})
	if c[0] > 0.0001 || c[1] > 0.0001 {
		t.Fatalf("turned away: %v, want no diffuse light", c)
	}
	// a stretched model keeps its normals perpendicular to the surface
	stretch := mat{2, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	nm = normalMatrix(stretch)
	if nm[0] != 0.5 || nm[4] != 1 {
		t.Fatalf("normal matrix of a stretch: %v", nm)
	}
}
