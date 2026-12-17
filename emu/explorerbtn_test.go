package emu

import (
	"testing"

	"leapemu/systems/lf2000"
)

// TestExplorerButtonQueue: Explorer buttons on the LeapPad2 are touched one
// at a time, each for at least exHoldNS, with exGapNS between them.
func TestExplorerButtonQueue(t *testing.T) {
	s := &Session{m: &lf2000.Machine{}}
	s.exWin = [4]int{16, 16, 320, 240}
	var log []string
	touched := ""
	step := func(ms int) {
		for i := 0; i < ms; i++ {
			s.m.NowNS += 1e6
			s.mu.Lock()
			s.exPump()
			s.mu.Unlock()
			now := ""
			if s.exCur != nil {
				now = s.exCur.name
			}
			if now != touched {
				if now == "" {
					log = append(log, "up")
				} else {
					log = append(log, now)
				}
				touched = now
			}
		}
	}
	// a tap shorter than a reading still touches for exHoldNS
	s.ExplorerButton("A", true)
	s.ExplorerButton("A", false)
	if s.exCur == nil || s.exCur.name != "A" {
		t.Fatal("A not touched")
	}
	touched = "A"
	step(79)
	if s.exCur == nil {
		t.Fatal("A let go too soon")
	}
	step(2)
	if s.exCur != nil {
		t.Fatal("A still touched")
	}
	// hold A, tap B: A, up, B, up, A again
	step(100)
	log = nil
	s.ExplorerButton("A", true)
	touched = "A"
	step(200)
	s.ExplorerButton("B", true)
	step(5)
	s.ExplorerButton("B", false)
	step(400)
	want := []string{"up", "B", "up", "A"}
	if len(log) != len(want) {
		t.Fatalf("got %v, want %v", log, want)
	}
	for i := range want {
		if log[i] != want[i] {
			t.Fatalf("got %v, want %v", log, want)
		}
	}
	s.ExplorerButton("A", false)
	step(200)
	if s.exCur != nil || len(s.exQueue) != 0 {
		t.Fatalf("left %v %d", s.exCur, len(s.exQueue))
	}
}
