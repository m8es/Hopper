package ui

import "testing"

// TestPixelPerfect checks that pixel-perfect enlargement copies each pixel into
// an exact block, turned or not.
func TestPixelPerfect(t *testing.T) {
	const w, h = 5, 3
	src := make([]byte, w*h*4)
	for i := 0; i < w*h; i++ {
		src[4*i], src[4*i+1], src[4*i+2], src[4*i+3] = byte(i*17), byte(i*3), byte(i), 255
	}
	for _, rot := range []int{0, 1} {
		var s scaler
		rw, rh := w, h
		if rot == 1 {
			rw, rh = h, w
		}
		out := s.render(src, w, h, 1, rot, FilterPixel, rw*3, rh*3)
		for y := 0; y < rh*3; y++ {
			for x := 0; x < rw*3; x++ {
				if out[y*rw*3+x] != out[(y/3*3)*rw*3+x/3*3] {
					t.Fatalf("rot %d: pixel %d,%d differs from its block", rot, x, y)
				}
			}
		}
		if out[0] == out[3] && out[3] == out[6] {
			t.Fatalf("rot %d: neighbouring blocks are all the same", rot)
		}
	}
}
