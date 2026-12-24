package ym2610

import "testing"

func set(c *Chip, r uint16, v uint8) {
	bank := uint32(r >> 8 * 2)
	c.Write(bank, uint8(r))
	c.Write(bank|1, v)
}

// crossings counts how often the left output rises through zero in n samples,
// and the highest it gets.
func crossings(c *Chip, n int) (k int, top int32) {
	was := int32(0)
	for range n {
		c.Step()
		if was < 0 && c.Left >= 0 {
			k++
		}
		was, top = c.Left, max(top, c.Left)
	}
	return
}

// A square wave of the SSG is at 8 MHz / 64 / its period.
func TestSquare(t *testing.T) {
	c := New(nil, nil)
	set(c, 0, 125) // 1 kHz
	set(c, 7, 0x3E)
	set(c, 8, 15)
	crossings(c, 5000)
	if k, _ := crossings(c, 55556); k < 995 || k > 1005 {
		t.Errorf("%d Hz, not 1000", k)
	}
	if v := c.Read(1); v != 15 {
		t.Errorf("register 8 reads %d", v)
	}
}

// Every shape of the envelope, by its volume in the middle of its first,
// second and tenth run.
func TestEnvelope(t *testing.T) {
	for shape, want := range map[uint8]string{0: "\\__", 4: "/__", 8: "\\\\\\", 9: "\\__", 10: "\\/\\",
		11: "\\^^", 12: "///", 13: "/^^", 14: "/\\/", 15: "/__"} {
		var s ssg
		s.write(11, 1)
		s.write(13, shape)
		got := ""
		for i := range 32 * 10 {
			if n := i / 32; i%32 == 8 && (n == 0 || n == 1 || n == 8) {
				switch v := s.envelope(); {
				case v == 0:
					got += "_"
				case v == 31:
					got += "^"
				case v < 16:
					got += "/"
				default:
					got += "\\"
				}
			}
			s.clock()
		}
		if got != want {
			t.Errorf("shape %d is %s, not %s", shape, got, want)
		}
	}
}

// ADPCM-A plays from its start to the end of its last page, then says so.
func TestADPCMA(t *testing.T) {
	rom := make([]byte, 0x300)
	for i := range rom {
		rom[i] = 0x08 // up and down
	}
	c := New(rom, nil)
	set(c, 0x101, 63)
	set(c, 0x10A, 0x80|31)
	set(c, 0x112, 1)
	set(c, 0x122, 1)
	set(c, 0x100, 4)
	n := 0
	loud := false
	for ; c.Read(2) == 0 && n < 10000; n++ {
		c.Step()
		loud = loud || c.Left != 0
		if c.Right != 0 {
			t.Fatal("it plays on the right")
		}
	}
	if n < 512*3-3 || n > 512*3+6 || c.Read(2) != 4 || !loud {
		t.Errorf("ended after %d samples with %X, loud %v", n, c.Read(2), loud)
	}
	set(c, 0x1C, 4)
	if c.Read(2) != 0 {
		t.Error("the end can't be cleared")
	}
}

// ADPCM-B plays at its own pitch, and again and again if told.
func TestADPCMB(t *testing.T) {
	c := New(nil, make([]byte, 0x200))
	set(c, 0x15, 0)
	set(c, 0x1A, 0x80) // half speed
	set(c, 0x10, 0x80)
	n := 0
	for ; c.Read(2) == 0 && n < 10000; n++ {
		c.Step()
	}
	if n < 1020 || n > 1028 || c.Read(2) != 0x80 {
		t.Errorf("ended after %d samples with %X", n, c.Read(2))
	}
	set(c, 0x1C, 0x80)
	set(c, 0x1C, 0)
	set(c, 0x10, 0x90)
	for range 5000 {
		c.Step()
	}
	if c.Read(2) != 0 || !c.b.on {
		t.Error("it doesn't repeat")
	}
}

// The FM voices are the second, third, fifth and sixth of a YM2612's.
func TestFM(t *testing.T) {
	for ch := range uint16(6) {
		c := New(nil, nil)
		bank, n := ch/3<<8, ch%3
		for o := range uint16(4) {
			set(c, bank|0x30+o*4+n, 1)
			set(c, bank|0x40+o*4+n, 127)
			set(c, bank|0x50+o*4+n, 31)
			set(c, bank|0x80+o*4+n, 15)
		}
		set(c, bank|0x4C+n, 0)
		set(c, bank|0xB0+n, 7)
		set(c, bank|0xB4+n, 0xC0)
		set(c, bank|0xA4+n, 4<<3|4)
		set(c, bank|0xA0+n, 0)
		set(c, 0x28, 0xF0|uint8(ch/3*4+n))
		k, top := crossings(c, 55556)
		if there := n != 0; there != (k > 200 && top > 3000) {
			t.Errorf("voice %d: %d Hz, %d high", ch+1, k, top)
		}
	}
}

func BenchmarkStep(b *testing.B) {
	c := New(nil, nil)
	for range b.N {
		c.Step()
	}
}
