package ui

import (
	"leapemu/emu"
	"os"
	"testing"
	"time"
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

// Typing the iXL child's name on the Set up page.
func TestIXLNameEdit(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	a.SetPage(pgFirmware)
	a.editIXLName()
	if a.ixlName.draft != "Player" {
		t.Fatalf("draft %q", a.ixlName.draft)
	}
	for _, r := range "\b\b\b\b\b\bMia Lu!\r" {
		a.Char(r)
	}
	if a.ixlName.on || emuChild(a) != "Mia Lu" {
		t.Fatalf("saved %q, still editing %v", emuChild(a), a.ixlName.on)
	}
	c := NewCanvas(1180, 740)
	a.editIXLName()
	a.Draw(c)
	if s0 := a.Stamp(); func() uint64 { a.Char('x'); return a.Stamp() }() == s0 {
		t.Error("typing does not change the picture")
	}
	if p := os.Getenv("IXLNAME_PNG"); p != "" {
		a.pgScroll[pgFirmware] = 900
		a.Draw(c)
		os.WriteFile(p, c.PNG(), 0o644)
	}
}

func emuChild(a *App) string { return emu.IXLChildName(a.ixlStorage()) }

// A DeviceFiles folder dropped on the Set up page sets up the iXL.
func TestDropIXLFolder(t *testing.T) {
	src := "/tmp/devfiles/DeviceFiles"
	if _, err := emu.IXLFirmware(src); err != nil {
		t.Skip("no iXL DeviceFiles here")
	}
	a := NewApp(t.TempDir(), 1)
	a.SetPage(pgFirmware)
	a.DropFile(src, 500, 500)
	for i := 0; i < 400; i++ {
		if r, _, _, _ := a.work.get(); !r {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	sys, _ := emu.SystemByID("ixl")
	if _, _, res, failed := a.work.get(); failed || !a.systemReady(sys) {
		t.Fatalf("not set up: %q", res)
	}
}

// Typing the MobiGo 2's name on the Set up page.
func TestMobiGoNameEdit(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	a.SetPage(pgFirmware)
	a.editMobiGoName()
	if a.ixlName.draft != "" || !a.ixlName.mobigo {
		t.Fatalf("draft %q", a.ixlName.draft)
	}
	for _, r := range "m8 es!\r" {
		a.Char(r)
	}
	if a.ixlName.on || emu.MobiGoName(a.mobigoStorage()) != "m8es" {
		t.Fatalf("saved %q, still editing %v", emu.MobiGoName(a.mobigoStorage()), a.ixlName.on)
	}
	a.editMobiGoName()
	if a.ixlName.draft != "m8es" {
		t.Fatalf("draft %q", a.ixlName.draft)
	}
	if p := os.Getenv("MGNAME_PNG"); p != "" {
		a.note = ""
		c := NewCanvas(1180, 740)
		a.Draw(c)
		os.WriteFile(p, c.PNG(), 0o644)
		a.pgScroll[pgFirmware] = 900
		a.Draw(c)
		os.WriteFile(p+"2.png", c.PNG(), 0o644)
	}
	for _, r := range "\b\b\b\b\r" {
		a.Char(r)
	}
	if emu.MobiGoName(a.mobigoStorage()) != "" {
		t.Fatal("empty name not kept as the console's own")
	}
}
