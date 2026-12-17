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
	// a late wake-up two refreshes on counts as two, and leaves the rate be
	s := &Session{}
	p := time.Second / 240
	at := time.Now().Add(-102 * p)
	for i := 0; i < 100; i++ {
		s.Vblank(at)
		at = at.Add(p)
	}
	t0 := s.vb.tick.Load()
	s.Vblank(at.Add(p)) // one refresh missed
	if got := s.vb.tick.Load() - t0; got != 2 {
		t.Errorf("missed refresh: %d ticks, want 2", got)
	}
	if n, _ := s.vsyncStep(); n != 4 {
		t.Errorf("after a missed refresh: %d refreshes a frame, want 4", n)
	}
	// a wake-up 0.6 refresh late, then the next on time: 2 refreshes, not 3
	t0 = s.vb.tick.Load()
	at = at.Add(2 * p)
	s.Vblank(at.Add(p * 6 / 10))
	s.Vblank(at.Add(p))
	if got := s.vb.tick.Load() - t0; got != 2 {
		t.Errorf("late wake-up: %d ticks, want 2", got)
	}
	// counted by the compositor: its numbers, whatever the times
	s = &Session{}
	for i := uint64(0); i < 20; i++ {
		s.VblankCount(1000+i*2, 240, time.Now()) // every other refresh seen
	}
	if got := s.vb.tick.Load(); got != 1+19*2 {
		t.Errorf("compositor count: %d ticks, want %d", got, 1+19*2)
	}
	if n, d := s.vsyncStep(); n != 4 || d < 16*time.Millisecond || d > 17*time.Millisecond {
		t.Errorf("compositor count: %d refreshes, %v", n, d)
	}
	s = &Session{} // no refreshes seen: the session keeps its own time
	if n, _ := s.vsyncStep(); n != 0 {
		t.Errorf("no refreshes: %d", n)
	}
}

// With Auto, the play window's monitor's rate as the system reports it
// chooses how many refreshes a frame lasts, as a rate set in Settings
// does; a set rate still comes first.
func TestVsyncStepMonitorHz(t *testing.T) {
	defer SetMonitorHz(0)
	defer func(was float64) { RefreshHz = was }(RefreshHz)
	s := &Session{}
	p := time.Second / 144
	base := time.Now().Add(-100 * p)
	for i := 0; i < 100; i++ {
		s.Vblank(base.Add(time.Duration(i) * p))
	}
	RefreshHz = 0
	if n, _ := s.vsyncStep(); n != 2 {
		t.Errorf("measured 144 Hz: %d refreshes a frame, want 2", n)
	}
	SetMonitorHz(60) // the window's monitor says 60
	if n, _ := s.vsyncStep(); n != 1 {
		t.Errorf("monitor 60 Hz: %d refreshes a frame, want 1", n)
	}
	if MonitorHz() != 60 {
		t.Errorf("MonitorHz %v", MonitorHz())
	}
	RefreshHz = 240 // set in Settings: it wins
	if n, _ := s.vsyncStep(); n != 4 {
		t.Errorf("set 240 Hz: %d refreshes a frame, want 4", n)
	}
}
