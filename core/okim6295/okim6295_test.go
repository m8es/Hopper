package okim6295

import "testing"

func TestPhrase(t *testing.T) {
	rom := make([]byte, 0x1000)
	copy(rom[8:], []byte{0, 4, 0, 0, 4, 9}) // phrase 1: 400-409, 20 samples
	for i := range 10 {
		rom[0x400+i] = 0x77 // up, as fast as can be
	}
	c := New(rom)
	c.Write(0x81)
	c.Write(0x20) // the second voice, full volume
	if c.Read() != 0xF2 {
		t.Fatalf("status %02X", c.Read())
	}
	last := int32(0)
	for i := range 20 {
		if c.Read() != 0xF2 {
			t.Fatalf("stopped after %d samples", i)
		}
		if c.Step(); c.Out < last {
			t.Fatalf("sample %d fell from %d to %d", i, last, c.Out)
		}
		last = c.Out
	}
	if last != 32752 { // the 12-bit limit
		t.Errorf("ended at %d", last)
	}
	if c.Read() != 0xF0 {
		t.Errorf("still playing: %02X", c.Read())
	}
	c.Write(0x81)
	c.Write(0x10)
	c.Write(0x08)
	if c.Read() != 0xF0 {
		t.Error("the voice wasn't stopped")
	}
}
