package qsound

import "testing"

func set(c *Chip, r uint8, v uint16) {
	c.Write(0, uint8(v>>8))
	c.Write(1, uint8(v))
	c.Write(2, r)
}

// A voice plays its sample at its rate, loops, and sits where it is put.
func TestVoice(t *testing.T) {
	rom := make([]byte, 0x20000)
	for i := range 0x100 {
		rom[0x10000+0x200+i] = 0x40
	}
	rom[0x10000+0x210] = 0xC0
	c := New(rom)
	set(c, 0x00, 0x8001) // voice 1's bank
	set(c, 0x09, 0x0200)
	set(c, 0x0A, 0x1000) // the samples' own rate
	set(c, 0x0C, 0x0020) // loop the last 32
	set(c, 0x0D, 0x0220)
	set(c, 0x0E, 0x4000)
	set(c, 0x81, 0x0110) // hard left
	if c.Ready() {
		t.Error("ready before the register was taken")
	}
	var dips []int
	for i := range 100 {
		c.Step()
		if c.Right != 0 {
			t.Fatalf("the right side plays: %d", c.Right)
		}
		switch c.Left {
		case 0x4000:
		case -0x4000:
			dips = append(dips, i)
		default:
			t.Fatalf("sample %d is %d", i, c.Left)
		}
	}
	if !c.Ready() {
		t.Error("not ready")
	}
	if len(dips) != 3 || dips[0] != 16 || dips[1] != 48 || dips[2] != 80 {
		t.Errorf("the marked sample came at %v", dips)
	}
}
