package gpl32900

import "testing"

// The save-state layout. If this test fails, a change has altered what a
// state contains and old states would no longer load: undo the layout
// change, or, if it is deliberate, update the value (and say so in the
// changelog). The CPU's translator and other non-console fields are left
// out (Transient), so changes to core/arm don't change it.
const stateLayout uint64 = 0x50268ce74f917957

func TestStateLayout(t *testing.T) {
	if got := stateCodec.Signature(&Machine{}); got != stateLayout {
		t.Errorf("InnoTab 2 save-state layout changed: %#x (was %#x)", got, stateLayout)
	}
}
