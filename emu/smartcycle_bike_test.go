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
	for _, c := range []struct {
		k            bikeKeys
		pedal, steer int
	}{
		{bikeKeys{}, 0, 0},
		{bikeKeys{throttle: 1}, 30, 0},
		{bikeKeys{throttle: 0.5}, 15, 0},
		{bikeKeys{reverse: 1}, -15, 0},
		{bikeKeys{throttle: 1, lean: -1}, 30, -4},
		{bikeKeys{throttle: 0.2, lean: 0.5}, 6, 2},
		{bikeKeys{pedal: true, throttle: 1}, 20, 0}, // the key held: its speed
		{bikeKeys{steerR: true, lean: -0.5}, 0, -2}, // the stick leaning: its turn
	} {
		k := c.k
		if p, s := run(&k); p != c.pedal || s != c.steer {
			t.Errorf("%+v: pedal %d steer %d, want %d and %d", c.k, p, s, c.pedal, c.steer)
		}
	}
}
