package upd7759

import "testing"

// TestSpeech plays a silence, a block of four samples and the end, handing
// the chip a byte each time it asks.
func TestSpeech(t *testing.T) {
	c := New()
	c.Run(1000)
	if c.Busy() || c.Asked {
		t.Fatal("it speaks unasked")
	}
	c.SetMD(true)
	//               the preface                   silence, 4 at rate 10, the end
	data := []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x01, 0x89, 0x03, 0x77, 0xFF, 0x00, 0x00}
	var levels []int32
	n := 0
	for i := 0; c.Busy() && i < 10000; i++ {
		c.Run(1)
		if c.Asked {
			c.Asked = false
			if n < len(data) {
				c.Write(data[n])
			}
			n++
		}
		if l := len(levels); l == 0 || levels[l-1] != c.Sample {
			levels = append(levels, c.Sample)
		}
	}
	if c.Busy() {
		t.Fatal("it doesn't end")
	}
	// 7 goes up, F down, by 10, 19, 33 and 64 as the steps grow
	want := []int32{0, 10, 29, -4, -68, 0}
	if len(levels) != len(want) {
		t.Fatal(levels)
	}
	for i := range want {
		if levels[i] != want[i] {
			t.Fatal(levels)
		}
	}
	c.SetMD(false)
	c.SetMD(true)
	c.SetReset(true)
	if c.Busy() {
		t.Error("a reset doesn't stop it")
	}
}
