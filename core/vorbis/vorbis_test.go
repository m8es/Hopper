package vorbis

import (
	"math"
	"math/rand"
	"testing"
)

func TestIMDCT(t *testing.T) {
	d := &decoder{fft: map[int]*fftPlan{}}
	for _, n := range []int{64, 256, 2048} {
		x := make([]float32, n/2)
		for i := range x {
			x[i] = rand.Float32()*2 - 1
		}
		out := make([]float32, n)
		d.imdct(x, out)
		for i := 0; i < n; i++ {
			var s float64
			for k := 0; k < n/2; k++ {
				s += float64(x[k]) * math.Cos(2*math.Pi/float64(n)*(float64(i)+0.5+float64(n)/4)*(float64(k)+0.5))
			}
			if math.Abs(s-float64(out[i])) > 1e-3 {
				t.Fatalf("n %d: y[%d] = %v, want %v", n, i, out[i], s)
			}
		}
	}
}

func TestCodewords(t *testing.T) {
	// the spec's example: lengths 2 4 4 4 4 2 3 3 give
	// 00 0100 0101 0110 0111 10 110 111
	c := &codebook{lengths: []uint8{2, 4, 4, 4, 4, 2, 3, 3}, entries: 8}
	c.buildTree()
	want := []string{"00", "0100", "0101", "0110", "0111", "10", "110", "111"}
	for i, w := range want {
		// read the bits of w (first bit first) LSB-first into a byte
		var b byte
		for j, ch := range w {
			if ch == '1' {
				b |= 1 << j
			}
		}
		r := &bits{b: []byte{b, 0}}
		if got := c.decode(r); got != i {
			t.Errorf("codeword %s: entry %d, want %d", w, got, i)
		}
	}
}
