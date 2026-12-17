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
