package emu

import "testing"

// A console's finished frames are counted by the refreshes between them.
func TestConsolePicture(t *testing.T) {
	s := &Session{}
	s.consolePicture() // no refreshes counted yet: ignored
	for _, tick := range []uint64{10, 11, 12, 14, 15, 30} {
		s.vb.tick.Store(tick)
		s.consolePicture()
	}
	d := s.cdisp.d
	if d.pictures != 6 || d.hist[1] != 3 || d.hist[2] != 1 || d.hist[8] != 1 {
		t.Fatalf("pictures %d, hist %v", d.pictures, d.hist)
	}
}
