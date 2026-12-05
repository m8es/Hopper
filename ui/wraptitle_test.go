package ui

import (
	"strings"
	"testing"
)

func TestWrapTitle(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	f := a.F.Strong
	for _, s := range []string{"Madagascar3EuropesMostWanted", "Finding Dory - Mathematical Memories (USA)", "Short", "80-251500 - Spongebob SquarePants - Defending the Secret Formula (US)"} {
		lines := wrapTitle(f, s, 190, 2)
		if len(lines) > 2 {
			t.Fatalf("%q: %d lines", s, len(lines))
		}
		for _, l := range lines {
			if f.Width(l) > 190 {
				t.Fatalf("%q: line %q too wide", s, l)
			}
		}
		t.Logf("%q -> %q", s, strings.Join(lines, " | "))
	}
	if g := fitText(f, "Leapster Explorer", 1000); g != "Leapster Explorer" {
		t.Fatal(g)
	}
}
