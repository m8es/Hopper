package gpl16250

import "testing"

// stateLayout pins the save-state layout. If this test fails, a change has
// altered what a state contains and old states would no longer load: undo the
// layout change, or, if it is deliberate, update the value (and say so in the
// changelog).
const stateLayout uint64 = 0x14c0cf30aa4eb7a0

func TestStateLayout(t *testing.T) {
	m := &Machine{Bus: NewBus(), Video: newVideo(), Audio: newAudio()}
	m.CPU = newCPU(m.Bus)
	if got := Signature(m); got != stateLayout {
		t.Fatalf("save-state layout changed: %#x (was %#x)", got, stateLayout)
	}
}
