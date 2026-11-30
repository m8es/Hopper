package lf2000

import "testing"

// Save states load only into a machine with the same layout. This value is
// the layout since 0.12.1; a change to the Machine, CPU or 3D renderer
// structures alters it and makes every saved state unloadable. If a change
// really needs that, update the value and say so in the changelog.
const stateLayout uint64 = 0xd3838a33e98d039e

func TestStateLayoutUnchanged(t *testing.T) {
	if got := stateCodec.Signature(New()); got != stateLayout {
		t.Fatalf("the save-state layout changed (%#x, was %#x): older save states would no longer load. Keep new fields out of the saved structures, or update stateLayout and note it in the changelog", got, stateLayout)
	}
}
