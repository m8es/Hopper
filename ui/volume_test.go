package ui

import "testing"

func TestApplyGain(t *testing.T) {
	b := []byte{0x10, 0x00, 0xF0, 0xFF, 0x00, 0x40} // 16, -16, 16384
	applyGain(b, 300)
	want := []byte{0x30, 0x00, 0xD0, 0xFF, 0xFF, 0x7F} // 48, -48, clipped
	if string(b) != string(want) {
		t.Fatalf("% x", b)
	}
}

func TestStepVolume(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	a.runSys = "vreader"
	a.stepVolume(1)
	a.stepVolume(1)
	if v := a.consoleVolume(); v != 150 {
		t.Fatalf("up twice: %d", v)
	}
	for i := 0; i < 20; i++ {
		a.stepVolume(1)
	}
	if v := a.consoleVolume(); v != 400 {
		t.Fatalf("top: %d", v)
	}
	a.runSys = "mobigo"
	if v := a.consoleVolume(); v != 100 {
		t.Fatalf("other console: %d", v)
	}
	a.Set.Volume = 50
	a.runSys = "vreader"
	if g := a.gain(); g != 200 {
		t.Fatalf("gain %d", g)
	}
}
