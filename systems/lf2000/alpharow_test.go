package lf2000

import (
	"math/rand"
	"testing"
)

// TestAlphaRow checks the 32-bit alpha row against the general loop's sums.
func TestAlphaRow(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	const w = 40
	for _, m := range []int{255, 136, 0} {
		for _, swap := range []bool{false, true} {
			for _, lr := range [][2]int{{0, w - 1}, {-5, 30}, {10, w + 7}} {
				left, right := lr[0], lr[1]
				row := make([]byte, (right-left+1)*4)
				rng.Read(row)
				for i := 3; i < len(row); i += 16 {
					row[i] = 0
				}
				for i := 7; i < len(row); i += 20 {
					row[i] = 255
				}
				out := make([]byte, w*4)
				rng.Read(out)
				want := append([]byte(nil), out...)
				for x := left; x <= right && x < w; x++ {
					if x < 0 {
						continue
					}
					p := row[(x-left)*4:]
					b, g, r, a := int(p[0]), int(p[1]), int(p[2]), int(p[3])
					if swap {
						r, b = b, r
					}
					d := want[x*4:]
					if m != 255 {
						a = a * m / 255
					}
					if a >= 255 {
						d[0], d[1], d[2] = byte(r), byte(g), byte(b)
					} else if a > 0 {
						d[0] = byte((r*a + int(d[0])*(255-a)) / 255)
						d[1] = byte((g*a + int(d[1])*(255-a)) / 255)
						d[2] = byte((b*a + int(d[2])*(255-a)) / 255)
					}
				}
				alphaRow(out, row, left, right, w, m, swap)
				if string(out) != string(want) {
					t.Fatalf("m %d swap %v span %v: differs", m, swap, lr)
				}
			}
		}
	}
}
