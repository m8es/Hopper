package pixter

import "testing"

// The save-state layouts. If this test fails, a change has altered what a
// state contains and old states would no longer load: undo the layout
// change, or, if it is deliberate, update the value (and say so in the
// changelog).
const (
	colorLayout   uint64 = 0x1faecb066f903818
	classicLayout uint64 = 0x9607e67798af20a2
	multiLayout   uint64 = 0x5574c92018c46fdb
)

func TestStateLayout(t *testing.T) {
	c := NewColor(make([]byte, romLen), nil)
	if got := stateCodec.Signature(c); got != colorLayout {
		t.Errorf("Pixter Color save-state layout changed: %#x (was %#x)", got, colorLayout)
	}
	cl := NewClassic(make([]byte, 0x8000), nil, 2048)
	if got := classicCodec.Signature(cl); got != classicLayout {
		t.Errorf("Pixter save-state layout changed: %#x (was %#x)", got, classicLayout)
	}
	m := NewMulti(make([]byte, mROMLen), nil)
	if got := multiCodec.Signature(m); got != multiLayout {
		t.Errorf("Pixter Multimedia save-state layout changed: %#x (was %#x)", got, multiLayout)
	}
}
