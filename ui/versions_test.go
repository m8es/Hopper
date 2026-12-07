package ui

import (
	"testing"

	"leapemu/emu"
)

func TestMarkExtraVersions(t *testing.T) {
	vs := emu.System{ID: "vsmile"}
	mk := func(title string, mb int64) *game { return &game{sys: vs, title: title, size: mb << 20} }
	list := []*game{
		mk("Alphabet Park Adventure (USA)", 8),
		mk("Alphabet Park Adventure (USA) (Alt)", 8),
		mk("Alphabet Park Adventure (USA) (Alt 2)", 6),
		mk("Alphabet Park Adventure (USA) (Rev 1)", 8),
		mk("Alphabet Park Adventure (USA) (Rev 3)", 8),
		mk("Disney's The Lion King - Simba's Big Adventure (USA)", 6),
		mk("Disney's The Lion King - Simba's Big Adventure (USA) (2004)", 8),
		mk("Disney's The Lion King - Simba's Big Adventure (USA) (Alt)", 8),
		mk("Alphabet Park Adventure (Germany)", 8),
		{sys: emu.System{ID: "beena"}, title: "X (Rev 1)"},
		{sys: emu.System{ID: "beena"}, title: "X (Rev 2)"},
	}
	markExtraVersions(list)
	var shown []string
	for _, g := range list {
		if !g.extra {
			shown = append(shown, g.title)
		}
	}
	want := []string{
		"Alphabet Park Adventure (USA) (Rev 3)",
		"Disney's The Lion King - Simba's Big Adventure (USA) (2004)",
		"Disney's The Lion King - Simba's Big Adventure (USA) (Alt)",
		"Alphabet Park Adventure (Germany)",
		"X (Rev 1)", "X (Rev 2)", // only the V.Smile family is folded
	}
	if len(shown) != len(want) {
		t.Fatalf("shown %q", shown)
	}
	for i := range want {
		if shown[i] != want[i] {
			t.Fatalf("shown %q, want %q", shown, want)
		}
	}
}
