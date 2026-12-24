package snes

import "testing"

func TestInterpolation(t *testing.T) {
	// entries that are known from the chip
	for i, want := range map[int]int32{0: 0, 255: 370, 256: 374, 511: 1305} {
		if interp[i] != want {
			t.Errorf("entry %d is %d, want %d", i, interp[i], want)
		}
	}
	for i := 1; i < len(interp); i++ {
		if interp[i] < interp[i-1] {
			t.Fatalf("falls at %d: the nearest sample counts most", i)
		}
	}
}

// TestBRR checks each of the four filters by what is left of two samples
// after one step of silence.
func TestBRR(t *testing.T) {
	const old, older = 8000, 4000
	for filter, want := range []float64{
		0,
		old * 15.0 / 16,
		old*61.0/32 - older*15.0/16,
		old*115.0/64 - older*13.0/16,
	} {
		a := &APU{}
		a.ram[0] = byte(filter << 2)
		v := &dspVoice{}
		v.buf[10], v.buf[11] = older, old
		a.dsp.decodeBRR(a, v)
		if d := float64(v.buf[0]) - want; d < -8 || d > 8 {
			t.Errorf("filter %d makes %d, want about %.0f", filter, v.buf[0], want)
		}
	}
}
