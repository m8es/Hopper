package emu

import (
	"testing"
	"time"
)

// Held pictures are shown when due, newest due first, never going back.
func TestIOSHeldFrames(t *testing.T) {
	c := &iosCore{pix: []byte{0}, smooth: 2}
	s := &Session{io: c}
	now := time.Now()
	put := func(v byte, due time.Duration) {
		f := &c.ring[c.held%uint64(len(c.ring))]
		f.pix = []byte{v}
		f.w, f.h = 1, 1
		f.due = now.Add(due)
		c.held++
		f.seq = c.held
	}
	show := func() byte { pix, _, _, _, _ := s.iosFrame(); return pix[0] }
	put(1, time.Hour) // nothing due yet: the oldest
	if v := show(); v != 1 {
		t.Fatalf("first: %d", v)
	}
	put(2, -time.Millisecond)
	put(3, -time.Microsecond)
	put(4, time.Hour)
	if v := show(); v != 3 {
		t.Fatalf("newest due: %d, want 3", v)
	}
	put(5, time.Hour) // overwrites 1
	if v := show(); v != 3 {
		t.Fatalf("still 3: %d", v)
	}
}
