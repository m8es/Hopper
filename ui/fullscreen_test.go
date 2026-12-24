package ui

import (
	"testing"
	"time"
)

// Games open in full screen only when the setting is on, the setting is
// kept, and leaving full screen does not change it.
func TestStartFullscreen(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(dir, 1)
	a.ToggleFullscreen = func() { a.Fullscreen = !a.Fullscreen }
	a.PlayOpened()
	if a.Fullscreen || !a.PlayOpen {
		t.Fatalf("setting off: full screen %v, play window open %v", a.Fullscreen, a.PlayOpen)
	}

	a.Set.StartFullscreen = true
	a.save()
	a = NewApp(dir, 1)
	a.ToggleFullscreen = func() { a.Fullscreen = !a.Fullscreen }
	if !a.Set.StartFullscreen {
		t.Fatal("the setting was not kept")
	}
	a.toast("Arcade: 5 or Backspace a coin, 1 or Enter Start, arrows the joystick, Z X C A S D the buttons")
	a.PlayOpened()
	if !a.Fullscreen {
		t.Fatal("setting on: the game did not open in full screen")
	}
	// the hint, and the toast with it, stays until the toast's own time is up
	hint, note := a.fsHintAt.Add(3*time.Second), a.noteAt.Add(a.noteTime())
	if hint.Before(note) {
		t.Errorf("the hint ends %v before the toast", note.Sub(hint))
	}
	a.KeyEvent(0x1B, true, false) // Esc
	if a.Fullscreen || !a.Set.StartFullscreen {
		t.Errorf("after Esc: full screen %v, setting %v", a.Fullscreen, a.Set.StartFullscreen)
	}
}
