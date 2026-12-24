package multipcm

import "testing"

func entry(rom []byte, n int, start, loop, length int, b ...byte) {
	e := 0x10000 - length
	copy(rom[n*12:], append([]byte{byte(start >> 16), byte(start >> 8), byte(start), byte(loop >> 8), byte(loop),
		byte(e >> 8), byte(e)}, b...))
}

func set(c *Chip, voice uint8, rv ...uint8) {
	c.Write(1, voice)
	for i := 0; i < len(rv); i += 2 {
		c.Write(2, rv[i])
		c.Write(0, rv[i+1])
	}
}

func TestVoice(t *testing.T) {
	rom := make([]byte, 0x4000)
	for i := 0; i < 100; i++ {
		rom[0x1000+i] = 0x40
	}
	for i := 0; i < 150; i += 3 { // 12 bits: 0x123 then -0x100
		copy(rom[0x2000+i:], []byte{0x12, 0x03, 0xF0})
	}
	entry(rom, 1, 0x1000, 50, 100, 0, 0xF0, 0, 0xFF, 0) // instant attack, no decay, instant release
	entry(rom, 2, 0x402000, 0, 100, 0, 0xF0, 0, 0xF4, 0)
	c := New(func(a uint32) uint8 { return rom[a&0x3FFF] })

	set(c, 8, 2, 0, 3, 0x10, 1, 1, 5, 1, 0, 0, 4, 0x80) // number 8 is the eighth voice
	if !c.v[7].on || c.v[7].step != unity {
		t.Fatalf("on %v, step %x", c.v[7].on, c.v[7].step)
	}
	for i := 0; i < 1000; i++ { // past the loop
		c.Step()
	}
	if c.Left < 0x3F00 || c.Left > 0x4000 || c.Left != c.Right {
		t.Errorf("flat: %x %x", c.Left, c.Right)
	}
	set(c, 8, 0, 0x20) // left 6 dB down
	c.Step()
	if r := float64(c.Left) / float64(c.Right); r < 0.49 || r > 0.51 {
		t.Errorf("panned: %x %x", c.Left, c.Right)
	}
	set(c, 8, 0, 0, 5, 16<<1) // glide 6 dB down: some way at first
	c.Step()
	if c.Left < 0x3E00 {
		t.Errorf("gliding: %x", c.Left)
	}
	for i := 0; i < 1000; i++ {
		c.Step()
	}
	if c.Left < 0x1F00 || c.Left > 0x2020 {
		t.Errorf("glided: %x", c.Left)
	}
	set(c, 8, 4, 0)
	c.Step()
	if c.Left != 0 || c.v[7].on {
		t.Error("it should have stopped at once")
	}

	set(c, 0, 2, 0, 3, 0x10, 1, 2, 5, 1, 4, 0x80)
	c.Step()
	if s := [2]int32{c.sample(&c.v[0], 0), c.sample(&c.v[0], 1)}; s != [2]int32{0x1230, -0x1000} {
		t.Errorf("12 bits: %x", s)
	}
	set(c, 0, 4, 0)
	c.Step()
	if !c.v[0].on {
		t.Error("it should fade")
	}
	for i := 0; i < 600000 && c.v[0].on; i++ {
		c.Step()
	}
	if c.v[0].on {
		t.Error("it never faded")
	}
	set(c, 7, 4, 0x80) // no such voice
	for i := range c.v {
		if c.v[i].on {
			t.Error("voice", i)
		}
	}
}

func BenchmarkStep(b *testing.B) {
	rom := make([]byte, 0x20000)
	entry(rom, 0, 0x1000, 0, 0xFFFF, 0x3B, 0xF0, 0, 0xFF, 3)
	c := New(func(a uint32) uint8 { return rom[a&0x1FFFF] })
	for v := uint8(0); v < 32; v++ {
		if v&7 != 7 {
			set(c, v, 3, 0x10, 1, 0, 5, 1, 4, 0x80)
		}
	}
	for i := 0; i < b.N; i++ {
		c.Step()
	}
}
