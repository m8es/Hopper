package ym3438

import (
	"math"
	"testing"
)

func reg(c *Chip, r, v uint8) {
	c.Write(0, r)
	c.Write(1, v)
}

// A sine from one operator has the right pitch and loudness, comes on with
// its key and fades out after it.
func TestTone(t *testing.T) {
	c := New()
	reg(c, 0xB0, 7) // four operators side by side
	reg(c, 0xB4, 0x80)
	for i := uint8(0); i < 4; i++ {
		reg(c, 0x40+4*i, 0x7F)
	}
	reg(c, 0x40, 0)
	reg(c, 0x30, 1)
	reg(c, 0x50, 31)
	reg(c, 0x80, 0x0F)
	reg(c, 0xA4, 4<<3|1083>>8)
	reg(c, 0xA0, 1083&0xFF)
	reg(c, 0x28, 0xF0)
	rate := 8000000.0 / Clocks
	want := 1083 * rate / math.Exp2(21-4) // the data sheet's formula
	cross, top, was := 0, int32(0), int32(0)
	for i := 0; i < int(rate); i++ {
		c.Step()
		if was < 0 && c.Left >= 0 {
			cross++
		}
		was, top = c.Left, max(top, c.Left)
		if c.Right != 0 {
			t.Fatal("it is on the left only")
		}
	}
	if math.Abs(float64(cross)-want) > 2 {
		t.Errorf("%d Hz, want %.1f", cross, want)
	}
	if top < 5400 || top > 5462 { // a sixth of the whole
		t.Errorf("loudest %d", top)
	}
	reg(c, 0x28, 0)
	for i := 0; i < 5000; i++ {
		c.Step()
	}
	if c.Left != 0 && c.Left != -21 {
		t.Errorf("after the key: %d", c.Left)
	}
}

// 6 dB is eight steps of the total level.
func TestLevel(t *testing.T) {
	o := op{phase: 0xFF << 10}
	a := o.out(0, 0)
	o.tl = 8
	if b := o.out(0, 0); a < 8150 || a > 8191 || b != a>>1 {
		t.Errorf("%d then %d", a, b)
	}
	o.phase = 0x2FF << 10
	if b := o.out(0, 0); b != -(a >> 1) {
		t.Errorf("the other half: %d", b)
	}
}

// Decay goes down to the sustain level and stays there.
func TestEnvelope(t *testing.T) {
	c := New()
	reg(c, 0x50, 31)
	reg(c, 0x60, 20)
	reg(c, 0x80, 0x4F)
	reg(c, 0x28, 0x10)
	for i := 0; i < 60000; i++ {
		c.Step()
	}
	if o := &c.v[0].op[0]; o.state != sustain || o.env < 4<<5 || o.env > 4<<5+8 {
		t.Errorf("state %d at %d", o.state, o.env)
	}
}

func TestTimers(t *testing.T) {
	c := New()
	reg(c, 0x24, 0xFF) // 1024-1020 samples
	reg(c, 0x25, 0)
	reg(c, 0x26, 0xFE) // 2*16
	reg(c, 0x27, 0x0F)
	for i := 1; i <= 32; i++ {
		c.Step()
		want := uint8(0)
		if i >= 4 {
			want |= 1
		}
		if i >= 32 {
			want |= 2
		}
		if c.Read(0) != want {
			t.Fatalf("after %d: %d", i, c.Read(0))
		}
	}
	reg(c, 0x27, 0x1F)
	if c.Read(0) != 2 || !c.IRQ() {
		t.Error("timer A alone should be cleared")
	}
}

func TestDAC(t *testing.T) {
	c := New()
	reg(c, 0x2B, 0x80)
	reg(c, 0x2A, 0xFF)
	c.Step()
	if c.Left < 5300 || c.Left != c.Right {
		t.Errorf("%d %d", c.Left, c.Right)
	}
}

func BenchmarkStep(b *testing.B) {
	c := New()
	for v := uint8(0); v < 7; v++ {
		if v&3 != 3 {
			reg(c, 0x28, 0xF0|v)
		}
	}
	for i := range c.v {
		c.v[i].op[0].ar, c.v[i].op[3].ar = 31, 31
	}
	for i := 0; i < b.N; i++ {
		c.Step()
	}
}
