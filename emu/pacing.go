package emu

import (
	"os"
	"time"
)

// framePacer keeps a console's frames in time, for a loop that runs one
// frame of the console per turn. When the monitor's refreshes are known
// and a frame lasts a whole number of them (a 60 Hz console on a 60, 120
// or 240 Hz monitor), each frame starts on a refresh, so every picture
// stays up for the same number of refreshes; otherwise frames go by the
// clock. A console's own loop calls wait once a frame; a new console
// needs nothing more for smooth pictures.
type framePacer struct {
	next time.Time
	tick uint64 // the refresh the next frame starts on; 0 when not locked
}

// lockTolerance is how far a frame may be from a whole number of the
// monitor's refreshes and still be locked to them: the console then runs
// that much fast or slow (the sound keeps up through audio stretching,
// see PullAudioStretched). 59.94 Hz monitors are 0.1% off 60.
const lockTolerance = 0.006

// refreshesPerFrame is how many of the monitor's refreshes a frame of
// length frame lasts, when that is close to a whole number.
func (s *Session) refreshesPerFrame(frame time.Duration) (int, bool) {
	if !VsyncLock || os.Getenv("HOPPER_VSYNC") == "0" {
		return 0, false
	}
	p := time.Duration(s.vb.period.Load())
	if p <= 0 || time.Since(time.Unix(0, s.vb.last.Load())) > 100*time.Millisecond || !refreshesBelievable(p) {
		return 0, false
	}
	n := int((frame + p/2) / p)
	if n < 1 {
		return 0, false
	}
	off := float64(time.Duration(n)*p-frame) / float64(frame)
	if off > lockTolerance || off < -lockTolerance {
		return 0, false
	}
	return n, true
}

// wait waits until the next frame should start. turbo runs frames back
// to back; a console that has fallen far behind starts again from now
// rather than racing to catch up.
func (p *framePacer) wait(s *Session, frame time.Duration, turbo bool) {
	if !turbo && s.slowBy() == 1 {
		if n, ok := s.refreshesPerFrame(frame); ok {
			cur := s.vb.tick.Load()
			if p.tick == 0 {
				p.tick = cur
			}
			p.tick += uint64(n)
			if cur > p.tick+uint64(2*n) {
				p.tick = cur + uint64(n)
			}
			if s.waitVblanks(p.tick) {
				p.next = time.Now()
				return
			}
		}
	}
	p.tick = 0
	if p.next.IsZero() {
		p.next = time.Now()
	}
	p.next = p.next.Add(frame * s.slowBy())
	now := time.Now()
	if turbo {
		p.next = now
	} else if d := p.next.Sub(now); d > 0 {
		s.sleepUntil(p.next)
	} else if d < -200*time.Millisecond {
		p.next = now // too slow to keep up; don't try to catch up
	}
}

// reset forgets the pacing (after a pause): the next frame starts now.
func (p *framePacer) reset() { p.next, p.tick = time.Now(), 0 }
