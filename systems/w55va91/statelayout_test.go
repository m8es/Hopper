package w55va91

import "testing"

// stateLayout pins the save-state layout. If this test fails, a change has
// altered what a state contains and old states would no longer load: undo the
// layout change, or, if it is deliberate, update the value (and say so in the
// changelog).
const stateLayout uint64 = 0x8ad2853fec161bdf

func TestStateLayout(t *testing.T) {
	if got := stateCodec.Signature(New()); got != stateLayout {
		t.Fatalf("save-state layout changed: %#x (was %#x)", got, stateLayout)
	}
}
