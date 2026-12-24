package ym2151

import (
	"math"
	"testing"
)

func set(c *Chip, r, v uint8) { c.Write(0, r); c.Write(1, v) }

// tone sets voice 0 to one bare sine at full volume.
func tone(c *Chip, code uint8) {
	set(c, 0x20, 0xC7) // both sides, every operator heard
	set(c, 0x28, code)
	for i := uint8(0); i < 4; i++ {
		set(c, 0x40+8*i, 1)
		set(c, 0x60+8*i, 0x7F)
		set(c, 0x80+8*i, 0x1F)
		set(c, 0xE0+8*i, 0x0F)
	}
	set(c, 0x60, 0)
	set(c, 0x08, 0x08)
}

// A above middle C is 440 Hz with the chip at 3.579545 MHz.
func TestPitch(t *testing.T) {
	c := New()
	tone(c, 0x4A)
	const n = 55930
	cross, peak, last := 0, int32(0), int32(0)
	for range n {
		c.Step()
		if last < 0 && c.Left >= 0 {
			cross++
		}
		last = c.Left
		peak = max(peak, c.Left)
	}
	if cross < 439 || cross > 441 {
		t.Errorf("%d waves a second, want 440", cross)
	}
	if peak < 8100 || peak > 8191 {
		t.Errorf("the peak is %d", peak)
	}
	if c.Right != c.Left {
		t.Error("the sides differ")
	}
}

// The release lets the sound die away.
func TestRelease(t *testing.T) {
	c := New()
	tone(c, 0x4A)
	for range 1000 {
		c.Step()
	}
	set(c, 0x08, 0)
	for range 20000 {
		c.Step()
	}
	if c.Left != 0 {
		t.Errorf("still %d after the key was let go", c.Left)
	}
}

func TestTimers(t *testing.T) {
	c := New()
	set(c, 0x10, 0xFF)
	set(c, 0x11, 0)    // 1020: 4 samples
	set(c, 0x12, 0xFF) // 16 samples
	set(c, 0x14, 0x0F)
	at := func(bit uint8) int {
		for i := 1; i < 100; i++ {
			if c.Step(); c.Read()&bit != 0 {
				return i
			}
		}
		return -1
	}
	if n := at(1); n != 4 || !c.IRQ() {
		t.Errorf("timer A fired after %d samples, want 4", n)
	}
	set(c, 0x14, 0x3F)
	if c.IRQ() {
		t.Error("the interrupt is still on")
	}
	if n := at(2); n != 12 {
		t.Errorf("timer B fired after %d more samples, want 12", n)
	}
}

// Noise is as likely up as down, and loud.
func TestNoise(t *testing.T) {
	c := New()
	set(c, 0x27, 0xC7)
	for i := uint8(0); i < 4; i++ {
		set(c, 0x67+8*i, 0x7F)
	}
	set(c, 0x7F, 0)
	set(c, 0x9F, 0x1F)
	set(c, 0x0F, 0x9F)
	set(c, 0x08, 0x47)
	sum, energy := 0.0, 0.0
	for range 50000 {
		c.Step()
		sum += float64(c.Left)
		energy += float64(c.Left) * float64(c.Left)
	}
	if rms := math.Sqrt(energy / 50000); rms < 1500 || math.Abs(sum/50000) > 100 {
		t.Errorf("rms %.0f, mean %.0f", rms, sum/50000)
	}
}
