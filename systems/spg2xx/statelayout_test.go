package spg2xx

import "testing"

// The ClickStart save-state layout since 0.12.1; see the LeapPad2's test.
const stateLayout uint64 = 0xb599668c9c464a06

func TestStateLayoutUnchanged(t *testing.T) {
	if got := stateCodec.Signature(New(make([]uint16, 0x400000))); got != stateLayout {
		t.Fatalf("the ClickStart save-state layout changed (%#x, was %#x): older save states would no longer load", got, stateLayout)
	}
}
