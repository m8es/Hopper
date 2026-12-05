package lf1000

import "testing"

// set drives the panel's pins the way the Explorer's touch driver does.
func setPanel(m *Machine, oe, out, pull uint32) {
	m.regs[offGPIO] = out
	m.regs[offGPIO+4] = oe
	m.regs[offGPIO+0x1c] = pull
}

func TestExplorerPanel(t *testing.T) {
	m := NewExplorer()
	x1, y1, x2, y2 := uint32(1)<<panelX1, uint32(1)<<panelY1, uint32(1)<<panelX2, uint32(1)<<panelY2
	// boot check: an undriven end follows the driven one
	setPanel(m, x1, x1, 0)
	if m.pad(0)&x2 == 0 {
		t.Fatal("X2 does not follow X1 high")
	}
	setPanel(m, x1, 0, x2)
	if m.pad(0)&x2 != 0 {
		t.Fatal("X2 does not follow X1 low")
	}
	// touch test state: Y plate grounded, X plate pulled up
	setPanel(m, y1|y2, 0, x1|x2)
	if v := m.panelADC(4); v < 1000 {
		t.Fatalf("untouched panel reads %d", v)
	}
	for _, p := range [][2]int{{63, 73}, {258, 198}, {0, 0}, {319, 239}} {
		m.SetTouch(p[0], p[1], true)
		setPanel(m, y1|y2, 0, x1|x2)
		if v := m.panelADC(4); v > 20 {
			t.Fatalf("touched panel reads %d", v)
		}
		// X position: Y plate driven, read on the X plate
		setPanel(m, y1|y2, y1, x1|x2)
		rx := int(m.panelADC(4)+m.panelADC(6)) / 2
		// Y position: X plate driven, read on the Y plate
		setPanel(m, x1|x2, x1, y1|y2)
		ry := int(m.panelADC(5)+m.panelADC(7)) / 2
		// the system's fallback calibration turns them back into pixels
		sx := (-29676*rx - 170*ry + 25786444) / 65536
		sy := (-632*rx - 26927*ry + 21441222) / 65536
		if d := sx - p[0]; d < -2 || d > 2 {
			t.Errorf("%v: x comes back as %d", p, sx)
		}
		if d := sy - p[1]; d < -2 || d > 2 {
			t.Errorf("%v: y comes back as %d", p, sy)
		}
	}
	m.SetTouch(0, 0, false)
	setPanel(m, y1|y2, 0, x1|x2)
	if v := m.panelADC(4); v < 1000 {
		t.Fatalf("lifted panel reads %d", v)
	}
}
