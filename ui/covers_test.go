package ui

import "testing"

func TestInitials(t *testing.T) {
	for in, want := range map[string]string{
		"BubbleGuppies (alt dump)":      "BG",
		"80-252600 - Brave (US)":        "B",
		"The Lion King":                 "LK",
		"Ben10UltimateAlienMindMine":    "BUA",
		"":                              "?",
		"Sesame Street - Elmo and Abby": "SSE",
	} {
		if got := initials(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestScreenScore(t *testing.T) {
	w, h := 60, 60
	flat := make([]byte, w*h*4)
	if screenScore(flat, w, h) != 0 {
		t.Error("a plain screen scored")
	}
	noise := make([]byte, w*h*4)
	x := uint32(1)
	for i := range noise {
		x = x*1103515245 + 12345
		noise[i] = byte(x >> 16)
	}
	if screenScore(noise, w, h) != 0 {
		t.Error("noise scored")
	}
	grad := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			grad[i], grad[i+1], grad[i+2] = byte(x*4), byte(y*4), byte((x+y)*2)
		}
	}
	if screenScore(grad, w, h) < 24 {
		t.Errorf("a picture scored %d", screenScore(grad, w, h))
	}
}
