package ui

import (
	"leapemu/emu"
	"os"
	"path/filepath"
	"testing"
)

// The monitor refresh rate is Off until the player picks one: a new
// install and an older settings file holding Auto (0, the old default)
// both start Off; a rate the player picked is kept, Auto included.
func TestRefreshDefaultOff(t *testing.T) {
	defer func(l bool, hz float64) { emu.VsyncLock, emu.RefreshHz = l, hz }(emu.VsyncLock, emu.RefreshHz)
	for _, c := range []struct {
		json string
		want int
		lock bool
	}{
		{"", refreshOff, false},                                       // new install
		{`{"refreshRate":0}`, refreshOff, false},                      // the old default
		{`{"refreshRate":4}`, 4, true},                                // 144 Hz, picked before
		{`{"refreshRate":0,"refreshPicked":true}`, 0, true},           // Auto, picked
		{`{"refreshRate":8,"refreshPicked":true}`, refreshOff, false}, // Off, picked
	} {
		dir := t.TempDir()
		if c.json != "" {
			os.WriteFile(filepath.Join(dir, "settings.json"), []byte(c.json), 0o644)
		}
		a := NewApp(dir, 1)
		if a.Set.RefreshRate != c.want || emu.VsyncLock != c.lock {
			t.Errorf("%q: rate %d (%s), lock %v; want %d, lock %v", c.json, a.Set.RefreshRate, refreshNames[a.Set.RefreshRate], emu.VsyncLock, c.want, c.lock)
		}
	}
}

// Fast mode is on unless the player turned it off.
func TestFastModeSetting(t *testing.T) {
	defer func(was bool) { emu.MMUTranslator = was }(emu.MMUTranslator)
	NewApp(t.TempDir(), 1)
	if !emu.MMUTranslator {
		t.Error("new install: fast mode off")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"fastModeOff":true}`), 0o644)
	NewApp(dir, 1)
	if emu.MMUTranslator {
		t.Error("turned off: still on")
	}
}
