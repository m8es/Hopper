package gpl16250

import "testing"

// TestBeatIRQNeedsEnable: the beat counter's interrupt is raised only while
// it is switched on (0x7b85 bit 15) as well as pending (bit 14). Cars 2 on
// the MobiGo switches the beat off with its status still set; raising the
// interrupt anyway made it fire after every instruction, and a list the
// interrupt walks was then caught half written (a crash after a tap while
// loading).
func TestBeatIRQNeedsEnable(t *testing.T) {
	b := NewBus()
	c := newCPU(b)
	b.MMIO[0x7b85-mmioBase] = 0x4000 // pending, switched off
	if l := b.fastIRQLine(); l == 4 {
		t.Fatalf("beat off: irq line %d", l)
	}
	if l := c.pendingIRQLine(); l == 4 {
		t.Fatalf("beat off: pending line %d", l)
	}
	b.MMIO[0x7b85-mmioBase] = 0xc000 // pending and on
	if l := b.fastIRQLine(); l != 4 {
		t.Fatalf("beat on: irq line %d, want 4", l)
	}
	if l := c.pendingIRQLine(); l != 4 {
		t.Fatalf("beat on: pending line %d, want 4", l)
	}
}
