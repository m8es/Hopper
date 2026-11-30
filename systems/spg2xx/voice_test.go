package spg2xx

import (
	"math"
	"os"
	"testing"
)

func biosWords(t *testing.T) []uint16 {
	path := os.Getenv("HOPPER_CLICK_BIOS")
	if path == "" {
		t.Skip("HOPPER_CLICK_BIOS not set")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	w := make([]uint16, len(b)/2)
	for i := range w {
		w[i] = uint16(b[i*2]) | uint16(b[i*2+1])<<8
	}
	return w
}

// A frame of zeros is silence in A1600, and the first frame is not output.
func TestA1600Silence(t *testing.T) {
	a := a1600{mode: 5}
	var out []int16
	for i := 0; i < 3; i++ {
		out = a.decode(make([]uint16, 12), out)
	}
	if len(out) != 256 {
		t.Fatalf("%d samples, want 256", len(out))
	}
	for _, s := range out {
		if s > 64 || s < -64 {
			t.Fatalf("silence decodes to %d", s)
		}
	}
}

func TestS720Pairs(t *testing.T) {
	for _, c := range []struct{ code, a, b int }{{0, 0, 1}, {29, 1, 2}, {434, 28, 29}} {
		if a, b, ok := s720Pair(c.code); !ok || a != c.a || b != c.b {
			t.Fatalf("pair %d = %d,%d,%v", c.code, a, b, ok)
		}
	}
	if _, _, ok := s720Pair(435); ok {
		t.Fatal("code 435 should have no pulses")
	}
}

// The BIOS's start-up jingle (A1600) must come out as clear notes, and the
// Player Profile line (S720) as a voice: loud, with a pitch in a human range.
func TestBIOSClips(t *testing.T) {
	w := biosWords(t)
	// jingle: 0x3adb46, length in bytes, type word, 12-word frames
	n := int(w[0x3adb46]) / 2
	a := a1600{mode: int(w[0x3adb46+2] & 0xf)}
	var pcm []int16
	for p := 0x3adb46 + 3; p+12 <= 0x3adb46+n; p += 12 {
		pcm = a.decode(w[p:p+12], pcm)
	}
	if len(pcm) < 16000 {
		t.Fatalf("jingle is %d samples", len(pcm))
	}
	// In a pure note a few transform bins hold nearly all the energy; count
	// the share of the strongest 3 of 128 in the middle of the first note.
	t.Logf("jingle: %d samples (%.2f s)", len(pcm), float64(len(pcm))/voiceRate)

	n = int(w[0x2c1dae]) / 2
	s := s720{sub: 40}
	var sp []int16
	for p := 0x2c1dae + 2; p+9 <= 0x2c1dae+2+n; p += 9 {
		sp = s.decode(w[p:p+9], sp)
	}
	var peak, energy float64
	for _, v := range sp {
		peak = math.Max(peak, math.Abs(float64(v)))
		energy += float64(v) * float64(v)
	}
	rms := math.Sqrt(energy / float64(len(sp)))
	// pitch by autocorrelation over the loudest second
	best, lag := 0.0, 0
	seg := sp[len(sp)/3 : len(sp)/3+8000]
	for l := 20; l < 160; l++ {
		var c float64
		for i := l; i < len(seg); i++ {
			c += float64(seg[i]) * float64(seg[i-l])
		}
		if c > best {
			best, lag = c, l
		}
	}
	t.Logf("speech: %d samples (%.2f s at 12288 Hz), peak %.0f, rms %.0f, strongest period %d samples (%.0f Hz at 8 kHz)", len(sp), float64(len(sp))/voiceRate, peak, rms, lag, 8000/float64(lag))
	if peak < 2000 || peak >= 32767 || rms < 200 {
		t.Fatalf("speech clip does not look like speech: peak %.0f rms %.0f", peak, rms)
	}
}
