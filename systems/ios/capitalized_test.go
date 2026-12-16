package ios

import "testing"

func TestCapitalized(t *testing.T) {
	for in, want := range map[string]string{
		"hello world":       "Hello World",
		"ÉLAN vital":        "Élan Vital",
		"two  spaces\nline": "Two  Spaces\nLine",
		"":                  "",
		"once upon a TIME":  "Once Upon A Time",
	} {
		if got := capitalized(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
