package emu

import (
	"testing"

	"leapemu/systems/leapster"
)

// Save files: new ones hold the cartridge's chip and then the console's;
// old ones (one mixed chip) are split, the calibration staying with the
// console.
func TestSplitLeapsterSave(t *testing.T) {
	n := leapster.EEPROMSize
	b := make([]byte, 2*n)
	b[0x205], b[n+0x205] = 1, 2
	cart, cons := splitLeapsterSave(b)
	if cart[0x205] != 1 || cons[0x205] != 2 || len(cart) != n || len(cons) != n {
		t.Fatal("two-chip file not split")
	}
	old := leapster.DefaultEEPROM()
	old[0x200] = 7
	cart, cons = splitLeapsterSave(old)
	if cart[0] != 0xFF || cart[0x200] != 7 || cons[4] != old[4] {
		t.Fatal("old file not split")
	}
}
