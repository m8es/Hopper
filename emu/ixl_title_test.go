package emu

import "testing"

func TestIXLSpacedTitle(t *testing.T) {
	for _, c := range []struct{ title, path, want string }{
		{"HandyManny", "/x/Disney Handy Manny (USA) (v2.0.0).bin", "Handy Manny"},
		{"Batman", "/x/Batman - The Brave and the Bold (USA) (v2.0.0).bin", "Batman"},
		{"SpongeBob", "/x/SpongeBob_2.0.0.5.iso", "SpongeBob"},
		{"Cars 2", "/x/Cars2.bin", "Cars 2"},
		{"Dora", "/x/disc.bin", "Dora"},
	} {
		if got := spacedLike(c.title, c.path); got != c.want {
			t.Errorf("spacedLike(%q, %q) = %q, want %q", c.title, c.path, got, c.want)
		}
	}
}
