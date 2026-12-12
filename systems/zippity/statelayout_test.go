package zippity

import (
	"bytes"
	"testing"
)

// The save-state layout. If this test fails, a change has altered what a
// state contains and old states would no longer load: undo the layout
// change, or, if it is deliberate, update the value (and say so in the
// changelog).
const zippityLayout uint64 = 0xb51bc0cf12247340

func TestStateLayout(t *testing.T) {
	if got := stateCodec.Signature(testMachine()); got != zippityLayout {
		t.Errorf("Zippity save-state layout changed: %#x (was %#x)", got, zippityLayout)
	}
}

// With the translator on, a state holds the console, not the translator,
// and loads into a machine whose translator is on.
func TestStateWithTranslator(t *testing.T) {
	m := testMachine()
	if !m.UseTranslator() {
		t.Skip("no translator here")
	}
	var b bytes.Buffer
	if err := m.SaveState(&b); err != nil {
		t.Fatal(err)
	}
	if b.Len() > 4096 {
		t.Errorf("a state of an empty machine is %d bytes", b.Len())
	}
	n := testMachine()
	n.UseTranslator()
	if err := n.LoadState(&b); err != nil {
		t.Fatal(err)
	}
}
