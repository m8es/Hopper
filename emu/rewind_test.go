package emu

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestRewinder(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	state := make([]byte, 100003)
	var copies [][]byte
	var r rewinder
	capture := func(dst []byte) []byte { return append(dst, state...) }
	for f := 0; f < rewindEvery*40; f++ {
		for k := 0; k < 20; k++ {
			state[rng.Intn(len(state))] = byte(rng.Int())
		}
		if f == rewindEvery*10 {
			state = append(state, 1, 2, 3, 4, 5) // sizes may change
		}
		if f == rewindEvery*20 {
			state = state[:90001]
		}
		r.tick(capture)
		if r.atCur {
			copies = append(copies, append([]byte(nil), state...))
		}
	}
	if len(copies) != 40 || r.size > 400000 {
		t.Fatalf("%d copies, %d bytes of differences", len(copies), r.size)
	}
	for i := len(copies) - 1; i >= 0; i-- {
		got := r.back()
		if !bytes.Equal(got, copies[i]) {
			t.Fatalf("copy %d came back wrong", i)
		}
	}
	if r.back() != nil {
		t.Fatal("went back past the first copy")
	}
	// running on from an old copy keeps a consistent history
	state = append(state[:0], copies[0]...)
	for f := 0; f < rewindEvery*2; f++ {
		state[f]++
		r.tick(capture)
	}
	want := append([]byte(nil), copies[0]...)
	for f := 0; f < rewindEvery; f++ {
		want[f]++
	}
	// the machine is at the newest copy, so the first step back is the one before
	if !bytes.Equal(r.back(), want) || !bytes.Equal(r.back(), copies[0]) || r.back() != nil {
		t.Fatal("history after running on is wrong")
	}
}
