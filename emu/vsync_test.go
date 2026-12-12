package emu

import (
	"testing"
	"time"
)

// The refresh period is learnt from Vblank, and a frame lasts the fewest
// refreshes that keep the game at 75 frames a second or below.
func TestVsyncStep(t *testing.T) {
	for _, c := range []struct {
		hz float64
		n  int
	}{{60, 1}, {59.94, 1}, {75, 1}, {120, 2}, {144, 2}, {165, 3}, {240, 4}, {360, 5}} {
		s := &Session{}
		p := time.Duration(float64(time.Second) / c.hz)
		base := time.Now().Add(-100 * p)
		for i := 0; i < 100; i++ {
			s.Vblank(base.Add(time.Duration(i) * p))
		}
		n, d := s.vsyncStep()
		if n != c.n || d < time.Duration(c.n)*p-time.Microsecond || d > time.Duration(c.n)*p+time.Microsecond {
			t.Errorf("%v Hz: %d refreshes, %v; want %d", c.hz, n, d, c.n)
		}
	}
	s := &Session{} // no refreshes seen: the session keeps its own time
	if n, _ := s.vsyncStep(); n != 0 {
		t.Errorf("no refreshes: %d", n)
	}
}
