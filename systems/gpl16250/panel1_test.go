package gpl16250

import "testing"

// The MobiGo 1 panel: driving one plate and reading the other gives the
// touch position; the driven ends read as the calibration extremes; an
// untouched floating plate reads high, also as a digital input.
func TestMobiGo1Panel(t *testing.T) {
	b := NewBus()
	b.BoardROM = make([]uint16, 1)
	// plate IOE7-IOE8 driven, IOE8 high
	b.setMM(0x7882, 0x0180)
	b.setMM(0x7881, 0x0100)
	check := func(ch uint8, want uint16) {
		t.Helper()
		if v, ok := b.panel1ADC(ch); !ok || v != want {
			t.Errorf("channel %d = %#x, %v; want %#x", ch, v, ok, want)
		}
	}
	check(0, panel1High) // IOE8
	check(1, panel1Low)  // IOE7
	check(2, 0xfff)      // untouched IOE9: pulled up
	if in := b.panel1GPIO(0); in&0x0600 != 0x0600 {
		t.Errorf("untouched IOE9/10 read %#x", in)
	}
	ax, ay := MobiGo1Touch(80, 90)
	b.SetTouch(true, ax, ay)
	check(2, ax)
	check(3, ax)
	if in := b.panel1GPIO(0); ax < 0x800 && in&0x0600 != 0 {
		t.Errorf("touched IOE9/10 read %#x", in)
	}
	// the other plate, IOE10 high
	b.setMM(0x7882, 0x0600)
	b.setMM(0x7881, 0x0400)
	check(0, ay)
	check(3, panel1High)
	check(2, panel1Low)
	// nothing driven: the normal channels
	b.setMM(0x7882, 0)
	if _, ok := b.panel1ADC(0); ok {
		t.Error("panel model with no pin driven")
	}
	// the MobiGo 2 is untouched by all this
	b.BoardROM = nil
	b.setMM(0x7882, 0x0600)
	if _, ok := b.panel1ADC(0); ok {
		t.Error("panel model on a MobiGo 2")
	}
}
