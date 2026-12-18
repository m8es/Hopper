package gles

import (
	"bytes"
	"math/rand"
	"testing"
)

func spanTris(n int) [][3]vert {
	r := rand.New(rand.NewSource(1))
	out := make([][3]vert, n)
	for i := range out {
		for k := 0; k < 3; k++ {
			w := 0.5 + r.Float32()*3
			out[i][k] = vert{
				x: (r.Float32()*2.4 - 1.2) * w, y: (r.Float32()*2.4 - 1.2) * w, z: (r.Float32()*1.8 - 0.9) * w, w: w,
				r: r.Float32(), g: r.Float32(), b: r.Float32(), a: 1, s: r.Float32(), t: r.Float32(),
			}
		}
		if i%3 == 0 { // thin slivers
			out[i][1].x = out[i][0].x + r.Float32()*0.01
		}
	}
	return out
}

func spanDraw(tris [][3]vert) []byte {
	g := New(160, 120)
	g.caps[0x0B71] = true
	g.depthFn = 0x201
	for i := range g.depth {
		g.depth[i] = 1
	}
	g.vp = [4]int{0, 0, 160, 120}
	g.scissor = g.vp
	tex := &texture{w: 4, h: 4, pix: make([]byte, 64)}
	for i := range tex.pix {
		tex.pix[i] = byte(i * 37)
	}
	for i, t := range tris {
		var tx *texture
		if i%2 == 0 {
			tx = tex
		}
		g.rastNow(t[0], t[1], t[2], tx)
	}
	return append([]byte(nil), g.color...)
}

// TestSpanClipSamePixels: testing only the part of each row near the
// triangle draws exactly what testing the whole box did.
func TestSpanClipSamePixels(t *testing.T) {
	tris := spanTris(3000)
	noSpanClip = true
	want := spanDraw(tris)
	noSpanClip = false
	got := spanDraw(tris)
	if !bytes.Equal(got, want) {
		n := 0
		for i := range got {
			if got[i] != want[i] {
				n++
			}
		}
		t.Fatalf("%d bytes differ", n)
	}
}

func BenchmarkRastGeneral(b *testing.B) {
	tris := spanTris(300)
	for _, off := range []bool{true, false} {
		name := "span"
		if off {
			name = "box"
		}
		b.Run(name, func(b *testing.B) {
			noSpanClip = off
			defer func() { noSpanClip = false }()
			for i := 0; i < b.N; i++ {
				spanDraw(tris)
			}
		})
	}
}
