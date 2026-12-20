package ui

import "testing"

func TestRebinding(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	if a.keyFor("shake") != 0x77 || a.padFor("home") != padStart {
		t.Fatal("defaults wrong")
	}
	// Rebind shake to the key Home uses: Home loses it.
	a.capKey = "shake"
	if !a.KeyEvent(0x24, true, false) || a.capKey != "" {
		t.Fatal("capture did not take the key")
	}
	if a.keyFor("shake") != 0x24 || a.keyFor("home") != 0 {
		t.Errorf("shake=%#x home=%#x", a.keyFor("shake"), a.keyFor("home"))
	}
	// Esc during capture keeps the binding; Delete clears it.
	a.capKey = "shake"
	a.KeyEvent(0x1B, true, false)
	if a.keyFor("shake") != 0x24 {
		t.Error("Esc changed the binding")
	}
	a.capKey = "shake"
	a.KeyEvent(0x2E, true, false)
	if a.keyFor("shake") != 0 {
		t.Error("Delete did not clear the binding")
	}
	// Bindings survive a restart.
	a.setKey("pause", 'P')
	b := NewApp(a.Dir, 1)
	if b.keyFor("pause") != 'P' || b.keyFor("shake") != 0 || b.keyFor("up") != 0x26 {
		t.Error("bindings were not saved and reloaded")
	}
	// Controller: capture the next button pressed; the old owner loses it.
	b.capPad = "shake"
	b.PadState(PadInput{Connected: true})
	b.PadState(PadInput{Connected: true, Buttons: 1 << padStart})
	if b.capPad != "" || b.padFor("shake") != padStart || b.padFor("home") != -1 {
		t.Errorf("pad capture: shake=%d home=%d", b.padFor("shake"), b.padFor("home"))
	}
	// An emulator action from the controller is queued for the window thread.
	b.setPad("rotate", padY)
	rot := b.Set.Rotate
	b.PadState(PadInput{Connected: true})
	b.PadState(PadInput{Connected: true, Buttons: 1 << padY})
	if b.Set.Rotate != rot {
		t.Error("rotate ran on the controller thread")
	}
	b.Tick()
	if b.Set.Rotate != rot {
		t.Error("with nothing running the controller chooses games; it must not rotate the picture")
	}
	if b.page != pgLibrary {
		t.Error("the controller did not bring up the Games page")
	}
	// Unbound keys are not swallowed.
	if b.KeyEvent('J', true, false) {
		t.Error("an unbound key was reported as used")
	}
}

// TestPlayerPadNoSession: readings for players 2 to 4 with nothing
// running, or for a player out of range, are ignored.
func TestPlayerPadNoSession(t *testing.T) {
	b := NewApp(t.TempDir(), 1)
	b.PlayerPadState(1, PadInput{Connected: true, Buttons: 1 << padA})
	b.PlayerPadState(0, PadInput{Connected: true})
	b.PlayerPadState(4, PadInput{Connected: true})
}
