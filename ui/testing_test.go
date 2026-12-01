package ui

import (
	"os"
	"testing"
)

// The Test page: held keys light, clicks in the touch box leave dots, and
// the beep is handed to the speakers ahead of a console's sound.
func TestTestPage(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	a.SetPage(pgTest)
	c := NewCanvas(1180, 740)
	a.Draw(c)
	a.KeyEvent('W', true, false)
	if !a.test.keys['W'] {
		t.Fatal("held key not noted")
	}
	a.KeyEvent('W', false, false)
	if a.test.keys['W'] {
		t.Fatal("released key still held")
	}
	// the touch box, scrolled into view
	a.pgScroll[pgTest] = 400
	a.Draw(c)
	b := a.test.box
	x, y := b[0]+b[2]/2, b[1]-a.test.boxSc+b[3]/4
	a.MouseDown(x, y)
	a.MouseMove(x+20, y+10)
	a.MouseUp(x+20, y+10)
	if len(a.test.dots) != 2 || a.test.dots[0].x != 500 || a.test.down {
		t.Fatalf("dots %+v down %v", a.test.dots, a.test.down)
	}
	a.MouseMove(x+40, y) // not held: no dot
	if len(a.test.dots) != 2 {
		t.Fatal("dot without the button held")
	}
	a.testTone(true, false)
	if a.AudioBuffered() == 0 {
		t.Fatal("no beep queued")
	}
	buf := make([]byte, 4096)
	n := a.PullAudio(buf)
	if n == 0 || buf[2002] != 0 || buf[2003] != 0 {
		t.Fatalf("left-only beep: %d bytes, right %d %d", n, buf[2002], buf[2003])
	}
	if p := os.Getenv("TESTPAGE_PNG"); p != "" {
		a.Draw(c)
		os.WriteFile(p, c.PNG(), 0o644)
	}
}
