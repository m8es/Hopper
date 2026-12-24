package ios

import "testing"

func TestSymbolAt(t *testing.T) {
	m := &Machine{libs: []*ELFLib{{Name: "liba.so", Base: 0x1000, Size: 0x1000,
		Exports: map[string]uint32{"first": 0x1100, "second": 0x1201}}}}
	for a, want := range map[uint32]string{
		0x1208: "liba.so second+0x8 (0x208)", // a Thumb function's address is odd
		0x11ff: "liba.so first+0xff (0x1ff)",
		0x0fff: "",
		0x2000: "",
	} {
		if got := m.symbolAt(a); got != want {
			t.Errorf("symbolAt(%#x) = %q, want %q", a, got, want)
		}
	}
}
