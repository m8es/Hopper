package emu

import (
	"encoding/binary"
	"math"
	"testing"
)

func resampleTone(hz float64, chunks []int) []int16 {
	r := newSincResampler(48000, 32000)
	var out []int16
	k := 0
	for _, n := range chunks {
		in := make([]int16, 2*n)
		for i := 0; i < n; i++ {
			v := int16(10000 * math.Sin(2*math.Pi*hz*float64(k)/48000))
			in[2*i], in[2*i+1] = v, -v
			k++
		}
		b := r.process(in)
		for i := 0; i+1 < len(b); i += 2 {
			out = append(out, int16(binary.LittleEndian.Uint16(b[i:])))
		}
	}
	return out
}

func peakOf(s []int16, from int) (p int) {
	for i := from; i < len(s); i += 2 {
		p = max(p, int(math.Abs(float64(s[i]))))
	}
	return
}

// A tone in the pass band comes through at its level and in chunks as in
// one piece; one above the new rate's limit is removed, not folded down.
func TestSincResampler(t *testing.T) {
	whole := resampleTone(1000, []int{48000})
	parts := resampleTone(1000, []int{100, 7, 3000, 1, 44892})
	if len(whole) < 2*31900 || len(whole) != len(parts) {
		t.Fatalf("%d and %d samples", len(whole), len(parts))
	}
	for i := range whole {
		if whole[i] != parts[i] {
			t.Fatalf("sample %d: %d in one piece, %d in chunks", i, whole[i], parts[i])
		}
	}
	if p := peakOf(whole, 2000); p < 9800 || p > 10100 {
		t.Errorf("1 kHz peak %d, want about 10000", p)
	}
	// the right channel is the left's negative
	if whole[4001] != -whole[4000] && whole[4001] != -whole[4000]-1 && whole[4001] != -whole[4000]+1 {
		t.Errorf("channels %d %d", whole[4000], whole[4001])
	}
	if p := peakOf(resampleTone(20000, []int{48000}), 2000); p > 100 {
		t.Errorf("20 kHz came through at %d", p)
	}
}

// Up from a lower rate (the V.Reader's and the InnoTab's) keeps a tone too.
func TestSincResamplerUp(t *testing.T) {
	r := newSincResampler(22050, 32000)
	in := make([]int16, 2*22050)
	for i := 0; i < 22050; i++ {
		v := int16(10000 * math.Sin(2*math.Pi*1000*float64(i)/22050))
		in[2*i], in[2*i+1] = v, v
	}
	b := r.process(in)
	if n := len(b) / 4; n < 31900 || n > 32000 {
		t.Fatalf("%d samples", n)
	}
	var s []int16
	for i := 0; i+1 < len(b); i += 2 {
		s = append(s, int16(binary.LittleEndian.Uint16(b[i:])))
	}
	if p := peakOf(s, 2000); p < 9800 || p > 10200 {
		t.Errorf("peak %d", p)
	}
}
