package emu

import (
	"testing"
	"time"
)

// A controller's triggers pedal as far as they are pressed and its stick
// steers as far as it leans; the keyboard's keys still win when held.
func TestBikeAnalog(t *testing.T) {
	run := func(k *bikeKeys) (int, int) {
		now := time.Now()
		var pedal, steer int
		for i := 0; i < 240; i++ { // four seconds: settled
			b := k.state(now.Add(time.Duration(i) * time.Second / 60))
			pedal, steer = b.Pedal, b.Steer
		}
		return pedal, steer
	}
	type want struct{ pedal, steer int }
	for _, c := range []struct {
		name string
		set  func(k *bikeKeys)
		want
	}{
		{"nothing", func(k *bikeKeys) {}, want{0, 0}},
		{"full throttle", func(k *bikeKeys) { k.throttle = 1 }, want{30, 0}},
		{"half throttle", func(k *bikeKeys) { k.throttle = 0.5 }, want{15, 0}},
		{"full reverse", func(k *bikeKeys) { k.reverse = 1 }, want{-15, 0}},
		{"throttle, lean left", func(k *bikeKeys) { k.throttle, k.lean = 1, -1 }, want{30, -4}},
		{"light throttle, half lean", func(k *bikeKeys) { k.throttle, k.lean = 0.2, 0.5 }, want{6, 2}},
		{"the key held: its speed", func(k *bikeKeys) { k.pedal, k.throttle = true, 1 }, want{20, 0}},
		{"the stick leaning: its turn", func(k *bikeKeys) { k.steerR, k.lean = true, -0.5 }, want{0, -2}},
	} {
		k := &bikeKeys{}
		c.set(k)
		if p, s := run(k); p != c.pedal || s != c.steer {
			t.Errorf("%s: pedal %d steer %d, want %d and %d", c.name, p, s, c.pedal, c.steer)
		}
	}
}

// A button pressed and let go between two frames still reaches the game,
// for one frame.
func TestBikeTap(t *testing.T) {
	var k bikeKeys
	now := time.Now()
	k.state(now)
	k.left, k.tapLeft = true, true // as SmartCycleButton("hleft", true)
	k.left = false                 // and let go before the frame
	if b := k.state(now.Add(time.Second / 60)); !b.Left {
		t.Fatal("a tap of the handlebar button was lost")
	}
	if b := k.state(now.Add(2 * time.Second / 60)); b.Left {
		t.Fatal("a tap lasted more than a frame")
	}
}
