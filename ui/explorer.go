package ui

import (
	"fmt"
	"os"
	"path/filepath"

	"leapemu/emu"
)

// The Leapster Explorer's firmware is the set of packages LeapFrog Connect
// downloads for it; Hopper copies the ones it uses into
// Firmware\LeapsterExplorer.

func (a *App) chooseExplorerFolder() {
	if p := a.pickFolder("Choose the folder with your Leapster Explorer packages (Firmware Base.lfp and the language packs)"); p != "" {
		a.run("Looking for the Leapster Explorer packages…", func(say func(string)) (string, error) { return a.addExplorer(p, say) })
	}
}

func (a *App) addExplorer(src string, say func(string)) (string, error) {
	if a.Sess != nil && a.Sess.IsExplorer() {
		return "", fmt.Errorf("turn the Leapster Explorer off first")
	}
	p, err := emu.ExplorerFirmware(src)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(a.Dir, "Firmware", "LeapsterExplorer")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	files := append([]string{p.Base, p.BulkEmpty}, p.Bulk...)
	for _, f := range files {
		say("Copying " + filepath.Base(f) + "…")
		if err := copyFile(f, filepath.Join(dst, filepath.Base(f))); err != nil {
			return "", err
		}
	}
	// a new firmware: the console's storage is made again from it
	store := filepath.Join(a.Dir, "Storage", "LeapsterExplorer")
	for _, n := range []string{"flash.nand", "setup.ok", "setup2.ok"} {
		os.Remove(filepath.Join(store, n))
	}
	return "Leapster Explorer firmware added.", nil
}
