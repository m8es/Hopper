package emu

import (
	"testing"
	"time"
)

// A 60 Hz console locks to monitors whose refreshes divide its frame
// (60, 59.94, 120, 240 Hz) and keeps its own time on the others.
func TestRefreshesPerFrame(t *testing.T) {
	const frame = time.Second / 60
	for _, c := range []struct {
		hz   float64
		n    int
		lock bool
	}{{60, 1, true}, {59.94, 1, true}, {120, 2, true}, {119.88, 2, true}, {240, 4, true},
		{144, 0, false}, {165, 0, false}, {75, 0, false}, {50, 0, false}, {100, 0, false}} {
		s := &Session{}
		for i := uint64(0); i < 20; i++ {
			s.VblankCount(1000+i, c.hz, time.Now())
		}
		n, ok := s.refreshesPerFrame(frame)
		if ok != c.lock || ok && n != c.n {
			t.Errorf("%v Hz: %d refreshes, locked %v; want %d, %v", c.hz, n, ok, c.n, c.lock)
		}
	}
	if _, ok := (&Session{}).refreshesPerFrame(frame); ok {
		t.Error("locked with no refreshes seen")
	}
}

// Locked, each frame starts when the monitor has gone on by its number of
// refreshes; not locked, it keeps the frame's time by the clock.
func TestFramePacerWait(t *testing.T) {
	const frame = time.Second / 60
	s := &Session{stop: make(chan struct{})}
	var count uint64 = 1000
	refresh := func() { count++; s.VblankCount(count, 120, time.Now()) }
	for i := 0; i < 10; i++ {
		refresh()
	}
	var p framePacer
	stop := make(chan bool)
	go func() { // a 120 Hz monitor
		tk := time.NewTicker(time.Second / 120)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
				refresh()
			}
		}
	}()
	p.wait(s, frame, false) // the first locks on
	start := s.vb.tick.Load()
	for i := 0; i < 6; i++ {
		p.wait(s, frame, false)
	}
	close(stop)
	if got := s.vb.tick.Load() - start; got < 12 || got > 13 {
		t.Errorf("6 frames at 120 Hz took %d refreshes, want 12", got)
	}
	// no refreshes coming: the clock keeps time
	s2 := &Session{stop: make(chan struct{})}
	var p2 framePacer
	t0 := time.Now()
	for i := 0; i < 6; i++ {
		p2.wait(s2, frame, false)
	}
	if el := time.Since(t0); el < 95*time.Millisecond || el > 160*time.Millisecond {
		t.Errorf("6 frames by the clock took %v, want 100 ms", el)
	}
}
