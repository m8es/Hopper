package gles

import (
	"bytes"
	"math/rand"
	"testing"
)

// TestSolveSpan: working out each row's span (wide triangles) draws
// exactly the pixels that walking to its ends does, for triangles of every
// shape, including slivers, ones off the screen and ones with an edge
// along a row or a column.
func TestSolveSpan(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	draw := func(solveMin int, tris [][3]vert) []byte {
		was := spanSolveMin
		spanSolveMin = solveMin
		defer func() { spanSolveMin = was }()
		g := New(480, 272)
		for i, tr := range tris {
			a, b, c := tr[0], tr[1], tr[2]
			k := float32(i%7) / 7
			for j, v := range []*vert{&a, &b, &c} {
				v.r, v.g, v.b, v.a = k, float32(j)/3, 1-k, 1
			}
			area := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
			if area == 0 {
				continue
			}
			x0, x1 := int(min(a.x, b.x, c.x)), int(max(a.x, b.x, c.x))+1
			y0, y1 := int(min(a.y, b.y, c.y)), int(max(a.y, b.y, c.y))+1
			x0, y0 = max(x0, 0), max(y0, 0)
			x1, y1 = min(x1, 480), min(y1, 272)
			if x1 <= x0 || y1 <= y0 {
				continue
			}
			g.rastFast(&a, &b, &c, area, x0, x1, y0, y1, nil)
		}
		return append([]byte(nil), g.color...)
	}
	coord := func(lim float32) float32 {
		switch r.Intn(4) {
		case 0:
			return float32(r.Intn(int(lim)+40) - 20) // on a pixel edge
		case 1:
			return float32(r.Intn(int(lim))) + 0.5 // on a pixel centre
		}
		return r.Float32()*(lim+80) - 40
	}
	for round := 0; round < 40; round++ {
		var tris [][3]vert
		for i := 0; i < 60; i++ {
			v := [3]vert{{x: coord(480), y: coord(272)}, {x: coord(480), y: coord(272)}, {x: coord(480), y: coord(272)}}
			switch r.Intn(5) {
			case 0: // a sliver
				v[2].x, v[2].y = v[0].x+r.Float32()*2, v[0].y+r.Float32()*2
			case 1: // an edge along a row
				v[1].y = v[0].y
			case 2: // an edge along a column
				v[1].x = v[0].x
			}
			tris = append(tris, v)
		}
		walk, solve := draw(1<<30, tris), draw(0, tris)
		if !bytes.Equal(walk, solve) {
			n := 0
			for i := range walk {
				if walk[i] != solve[i] {
					n++
				}
			}
			t.Fatalf("round %d: %d bytes differ", round, n)
		}
	}
}

// TestSpanTex: the loop for unlit pictures drawn with nearest texels gives
// what the general one does: blending on and off, the alpha test, white
// vertex colours and "replace", texels at the texture's edges, and spans
// that run out of the texture (left to the general loop).
func TestSpanTex(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	tex := &texture{w: 40, h: 24, pix: make([]byte, 40*24*4)}
	for i := range tex.pix {
		tex.pix[i] = byte(r.Intn(256))
		if i%4 == 3 && r.Intn(3) == 0 {
			tex.pix[i] = []byte{0, 255, 128}[r.Intn(3)]
		}
	}
	for _, setup := range []struct {
		blend, alphaTest, replace bool
	}{{true, false, false}, {false, false, false}, {true, true, false}, {true, false, true}, {false, true, true}} {
		draw := func(on bool) []byte {
			was := spanTexOn
			spanTexOn = on
			defer func() { spanTexOn = was }()
			g := New(480, 272)
			for i := range g.color {
				g.color[i] = byte(i * 13)
			}
			if setup.blend {
				g.caps[0x0BE2] = true
				g.blendS, g.blendD = 0x302, 0x303
			}
			if setup.alphaTest {
				g.caps[0x0BC0] = true
				g.alphaFn, g.alphaRef = 0x204, 0.5 // GL_GREATER
			}
			if setup.replace {
				g.texEnv = 0x1E01 // GL_REPLACE
			}
			rr := rand.New(rand.NewSource(5))
			for k := 0; k < 300; k++ {
				x, y := rr.Float32()*500-10, rr.Float32()*290-10
				w, h := rr.Float32()*60+1, rr.Float32()*40+1
				s0, t0 := rr.Float32()*1.2-0.1, rr.Float32()*1.2-0.1
				sw, th := rr.Float32()*0.9, rr.Float32()*0.9
				col := float32(1)
				if setup.replace && k%2 == 0 {
					col = 0.5 // (replace ignores the colour)
				}
				quad := [][3]vert{
					{{x: x, y: y, s: s0, t: t0}, {x: x + w, y: y, s: s0 + sw, t: t0}, {x: x, y: y + h, s: s0, t: t0 + th}},
					{{x: x + w, y: y, s: s0 + sw, t: t0}, {x: x + w, y: y + h, s: s0 + sw, t: t0 + th}, {x: x, y: y + h, s: s0, t: t0 + th}},
				}
				for _, tr := range quad {
					a, b, c := tr[0], tr[1], tr[2]
					for _, v := range []*vert{&a, &b, &c} {
						v.r, v.g, v.b, v.a = col, col, col, col
					}
					area := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
					x0, x1 := max(int(min(a.x, b.x, c.x)), 0), min(int(max(a.x, b.x, c.x))+1, 480)
					y0, y1 := max(int(min(a.y, b.y, c.y)), 0), min(int(max(a.y, b.y, c.y))+1, 272)
					if x1 > x0 && y1 > y0 {
						if !g.rastFast(&a, &b, &c, area, x0, x1, y0, y1, tex) {
							t.Fatalf("%+v: rastFast declined", setup)
						}
					}
				}
			}
			return append([]byte(nil), g.color...)
		}
		if a, b := draw(false), draw(true); !bytes.Equal(a, b) {
			n := 0
			for i := range a {
				if a[i] != b[i] {
					n++
				}
			}
			t.Errorf("%+v: %d bytes differ", setup, n)
		}
	}
}
