package ios

import (
	"testing"

	"leapemu/ttf"
)

// A system font asked for by name is a file whose name table says that
// name (Unity keeps a font file only if its family is the one it asked
// for), with the stand-in's outlines; "Sans Serif" names are sans.
func TestSystemFontFile(t *testing.T) {
	for _, c := range []struct {
		name, family, full string
		bold               bool
	}{
		{"Arial", "Arial", "Arial", false},
		{"Arial Unicode MS", "Arial Unicode MS", "Arial Unicode MS", false},
		{"Helvetica-Bold", "Helvetica-Bold", "Helvetica-Bold Bold", true},
	} {
		b, ok := systemFontFile(sysFontPath(c.name))
		if !ok {
			t.Fatalf("%s: no file", c.name)
		}
		f, err := ttf.Parse(b)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if f.Family != c.family || f.Name != c.full || f.Bold != c.bold {
			t.Errorf("%s: family %q name %q bold %v", c.name, f.Family, f.Name, f.Bold)
		}
		ref, _ := ttf.Parse(ttfSans)
		if c.bold {
			ref, _ = ttf.Parse(ttfSansBold)
		}
		if f.UnitsPerEm != ref.UnitsPerEm || f.Ascent != ref.Ascent {
			t.Errorf("%s: metrics differ from the stand-in", c.name)
		}
	}
	if i, _ := builtinIndex("Microsoft Sans Serif"); i != 0 {
		t.Errorf("Microsoft Sans Serif is face %d, want sans", i)
	}
	if i, _ := builtinIndex("Times New Roman"); i != 2 {
		t.Errorf("Times New Roman is face %d, want serif", i)
	}
	if _, ok := systemFontFile(sysFontDir + "sub/x.ttf"); ok {
		t.Error("a sub-folder path gave a file")
	}
}
