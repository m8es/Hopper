package emu

import (
	"encoding/binary"
	"testing"
)

// Stretched pulls take ratio times as much sound as they give, without a
// jump between pulls; ratio 1 is a plain copy.
func TestPullAudioStretched(t *testing.T) {
	ramp := func(n int) []byte { // left = i, right = -i
		b := make([]byte, n*4)
		for i := 0; i < n; i++ {
			binary.LittleEndian.PutUint16(b[i*4:], uint16(int16(i)))
			binary.LittleEndian.PutUint16(b[i*4+2:], uint16(-int16(i)))
		}
		return b
	}
	s := &Session{}
	s.abuf = ramp(10000)
	dst := make([]byte, 400)
	if n := s.PullAudio(dst); n != 400 || binary.LittleEndian.Uint16(dst[396:]) != uint16(99) {
		t.Fatalf("plain pull: %d bytes, last left %d", n, int16(binary.LittleEndian.Uint16(dst[396:])))
	}
	// faster: 1000 frames out take 1005 in, the ramp's slope 1.005 and
	// continuous across pulls
	s = &Session{}
	s.abuf = ramp(10000)
	var got []int16
	for k := 0; k < 10; k++ {
		n := s.PullAudioStretched(dst, 1.005)
		for i := 0; i < n/4; i++ {
			got = append(got, int16(binary.LittleEndian.Uint16(dst[i*4:])))
			if r := int16(binary.LittleEndian.Uint16(dst[i*4+2:])); r != -got[len(got)-1] {
				t.Fatalf("right channel %d, left %d", r, got[len(got)-1])
			}
		}
	}
	if len(got) != 1000 {
		t.Fatalf("%d frames out, want 1000", len(got))
	}
	for i := 1; i < len(got); i++ {
		if d := got[i] - got[i-1]; d < 0 || d > 2 {
			t.Fatalf("frame %d: %d after %d", i, got[i], got[i-1])
		}
	}
	if used := 10000 - len(s.abuf)/4; used < 1004 || used > 1006 {
		t.Errorf("1000 frames out used %d in, want 1005", used)
	}
	// slower, and never past what is there
	s = &Session{}
	s.abuf = ramp(50)
	big := make([]byte, 4*100)
	if n := s.PullAudioStretched(big, 0.995); n/4 > 50 || n == 0 {
		t.Errorf("from 50 frames gave %d", n/4)
	}
}
