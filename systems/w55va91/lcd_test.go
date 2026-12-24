package w55va91

import "testing"

// The iXL's menu shows 15-bit pictures, its Flash player 16-bit ones.
func TestIXLScreenColours(t *testing.T) {
	was, panel := IXL, Panel
	defer func() { IXL, Panel = was, panel }()
	IXL = true
	Panel = PanelSize{W: 2, H: 1, Stride: 4}
	m := &Machine{RAM: make([]byte, 0x100), regs: map[uint32]uint32{lcdFB: 0x40}}
	put := func(a, b uint16) {
		copy(m.RAM[0x40:], []byte{byte(a), byte(a >> 8), byte(b), byte(b >> 8)})
	}
	px := make([]uint32, 2)
	check := func(what string, a, b uint32) {
		t.Helper()
		if !m.Screen(px) || px[0]&0xf8f8f8 != a || px[1]&0xf8f8f8 != b {
			t.Errorf("%s: %06x, want %06x and %06x", what, px, a, b)
		}
	}
	m.regs[lcdCtl] = 1
	put(0x7c00, 0x03ff)
	check("menu", 0xf80000, 0x00f8f8)
	m.regs[lcdCtl] = 3
	put(0xf800, 0x07ff)
	check("Flash", 0xf80000, 0x00f8f8)
}
