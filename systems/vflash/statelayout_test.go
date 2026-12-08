package vflash

import "testing"

// The save-state layout. If this test fails, a change has altered what a
// state contains and old states would no longer load: undo the layout
// change, or, if it is deliberate, update the value (and say so in the
// changelog).
const layout uint64 = 0xc34d5523a2e43e2b

func TestStateLayout(t *testing.T) {
	m := &Machine{regs: map[uint32]uint32{}, gpu: newGPU(nil)}
	if got := stateCodec.Signature(m); got != layout {
		t.Errorf("V.Flash save-state layout changed: %#x (was %#x)", got, layout)
	}
}
