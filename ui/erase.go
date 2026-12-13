package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/emu"
)

// Resetting progress. A game's progress is what Hopper keeps for it alone:
// the moment it was closed in ("Continue"), its own save file next to the
// console's storage (named after the game, e.g. the cartridge's EEPROM) and,
// for iOS apps, the app's own folder. A console's progress is all of that for
// every game, its save-state slots and the console's own memory (the flash or
// card the console keeps its profiles and its games' saves in), which the
// console rebuilds from its firmware the next time it is turned on, as if new.
// Games that save inside the console's own memory (the tablets, the MobiGo 2
// and the Explorer family) can only be reset with the whole console.
//
// Nothing is deleted outright: the files are moved into Storage\<console>\
// Erased\<date and time>, so a mistake can be undone by moving them back.

// eraseArm is the erase button that was clicked once: a second click within
// a few seconds erases.
type eraseArm struct {
	key string
	at  time.Time
}

func (a *App) storageFolder(sysID string) string {
	sys, _ := emu.SystemByID(sysID)
	if sys.Folder == "" {
		return "LeapPad2"
	}
	return sys.Folder
}

// emuSafeName is how the emulator cores turn a game's name into a file name.
func emuSafeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r < 32 {
			return '_'
		}
		return r
	}, s)
}

// gameSaveFiles lists the files that hold a game's saves.
func (a *App) gameSaveFiles(sysID, cart string) []string {
	var out []string
	if p := a.resumePath(sysID, cart); fileExists(p) {
		out = append(out, p)
	}
	if cart == "" {
		return out
	}
	stem := strings.TrimSuffix(cart, filepath.Ext(cart))
	names := map[string]bool{stem: true, emuSafeName(stem): true, safeFileName(stem): true}
	dir := filepath.Join(a.Dir, "Storage", a.storageFolder(sysID))
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if names[saveStem(n)] {
			out = append(out, filepath.Join(dir, n))
		}
	}
	if sysID == "ios" || sysID == "smartcycle" || sysID == "leapfrogapps" || sysID == "innotabapps" {
		if sys, ok := emu.SystemByID(sysID); ok {
			dirOf := emu.IOSSaveDir
			if sysID == "smartcycle" || sysID == "leapfrogapps" || sysID == "innotabapps" {
				dirOf = emu.SmartCycleSaveDir // the game's own folder (its package name)
			}
			if d := dirOf(dir, filepath.Join(a.cartDirOf(sys), cart)); d != "" && fileExists(d) {
				out = append(out, d)
			}
		}
	}
	return out
}

// saveStem is a save file's name without its extensions (a game's EEPROM
// and its backup copy: "Game.eeprom", "Game.eeprom.bak").
func saveStem(n string) string {
	n = strings.TrimSuffix(n, ".bak")
	return strings.TrimSuffix(n, filepath.Ext(n))
}

// consoleMemory lists the files of a console's own memory: what it keeps its
// profiles, settings and games' saves in. Each is made again from the
// firmware when it is missing. The console's name and identity stay.
var consoleMemory = map[string][]string{
	"leappad2":      {"internal-storage.nand", "internal-storage.nand.bak", "internal-storage.nand.content-installed", "internal-storage.nand.system-version"},
	"clickstart":    {"profiles.bin", "profiles.bin.bak"},
	"mobigo2":       {"nand.bin", "nand.bin.bak"},
	"vreader":       {"card.bin"},
	"ixl":           {"card.bin", "base.bin", "child.txt"},
	"didj":          {"flash.nand", "flash.nand.bak"},
	"explorer":      {"flash.nand", "flash.nand.bak", "setup.ok"},
	"innotab2":      {"changes.bin"},
	"beena":         {"SD card.img"},
	"pixter":        {"Save chip.bin"},
	"pixterclassic": {"EEPROM.bin", "Flash.bin"},
	"pixtermulti":   {"Save chip.bin"},
}

// consoleSaveFiles lists every save of a console that belongs to a game or a
// save slot: the States folder and the per-game save files.
func (a *App) consoleSaveFiles(sysID string) []string {
	var out []string
	dir := filepath.Join(a.Dir, "Storage", a.storageFolder(sysID))
	states, _ := os.ReadDir(filepath.Join(dir, "States"))
	for _, e := range states {
		if !e.IsDir() {
			out = append(out, filepath.Join(dir, "States", e.Name()))
		}
	}
	names := map[string]bool{}
	for _, g := range a.games {
		if g.sys.ID == sysID && g.file != "" {
			stem := strings.TrimSuffix(g.file, filepath.Ext(g.file))
			names[stem], names[emuSafeName(stem)], names[safeFileName(stem)] = true, true, true
		}
	}
	mem := map[string]bool{}
	for _, n := range consoleMemory[sysID] {
		mem[n] = true
	}
	if sysID == "explorer" {
		mem[emu.ExplorerSetupFile] = true
	}
	ents, _ := os.ReadDir(dir) // one directory read, not one per game
	for _, e := range ents {
		n := e.Name()
		switch {
		case e.IsDir():
			if (sysID == "ios" || sysID == "smartcycle" || sysID == "leapfrogapps" || sysID == "innotabapps") && n != "States" && n != "Erased" { // an app's own folder
				out = append(out, filepath.Join(dir, n))
			}
		case names[saveStem(n)] || mem[n]:
			out = append(out, filepath.Join(dir, n))
		}
	}
	return out
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// moveToErased moves files into the console's Erased folder, keeping their
// place under the console's storage folder. It returns how many were moved.
func (a *App) moveToErased(sysID string, files []string) (int, string, error) {
	base := filepath.Join(a.Dir, "Storage", a.storageFolder(sysID))
	dest := filepath.Join(base, "Erased", time.Now().Format("2006-01-02 150405"))
	n := 0
	for _, f := range files {
		rel, err := filepath.Rel(base, f)
		if err != nil || strings.HasPrefix(rel, "..") {
			rel = filepath.Base(f)
		}
		to := filepath.Join(dest, rel)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return n, dest, err
		}
		if err := renameRetry(f, to); err != nil {
			return n, dest, err
		}
		n++
	}
	return n, dest, nil
}

// eraseClick handles a click on a "Reset progress" button: the first click
// arms it, a second one within five seconds resets.
func (a *App) eraseClick(key, what, sysID string, files func() []string, running bool) {
	if running {
		a.toast("Close " + what + " first, then reset its progress")
		return
	}
	if a.eraseArmed.key != key || time.Since(a.eraseArmed.at) > 5*time.Second {
		a.eraseArmed = eraseArm{key, time.Now()}
		if strings.HasPrefix(key, "sys:") {
			a.toast("Click \"Reset progress\" again to reset every game of " + what + " and its memory, as if new")
		} else {
			a.toast("Click \"Reset progress\" again to start " + what + " over from the beginning")
		}
		return
	}
	a.eraseArmed = eraseArm{}
	fs := files()
	cart := strings.TrimPrefix(key, "game:")
	if !strings.HasPrefix(key, "game:") {
		cart = ""
	}
	mem := a.consoleSaved(sysID, cart)
	// The two MobiGos share their cartridges, and each game has a card under
	// both: a game's reset clears it on the other one too.
	twin := mobiGoTwin(sysID)
	var twinFiles []string
	twinMem := false
	if twin != "" && cart != "" {
		twinFiles = a.gameSaveFiles(twin, filepath.Base(cart))
		twinMem = a.consoleSaved(twin, cart)
	}
	if len(fs) == 0 && !mem && len(twinFiles) == 0 && !twinMem {
		a.toast(what + " has no progress to reset yet")
		return
	}
	n, dest, err := 0, "", error(nil)
	if len(fs) > 0 {
		n, dest, err = a.moveToErased(sysID, fs)
	}
	if err == nil && mem {
		err = a.eraseConsoleSaved(sysID, cart)
	}
	if err == nil && len(twinFiles) > 0 {
		var tn int
		var td string
		tn, td, err = a.moveToErased(twin, twinFiles)
		if n == 0 {
			dest = td
		}
		n += tn
	}
	if err == nil && twinMem {
		err = a.eraseConsoleSaved(twin, cart)
	}
	if err == nil && mem {
		// another game's "Continue" moment holds the console's memory as it
		// was, with these saves: continuing it would bring them back
		err = a.dropMemoryResumes("mobigo2", &n, &dest)
	}
	if err == nil && twinMem {
		err = a.dropMemoryResumes(twin, &n, &dest)
	}
	mem = mem || twinMem
	if err != nil {
		a.fail("resetting progress", err.Error())
		return
	}
	note := ""
	switch {
	case mem && cart != "":
		note = "; its save in the console's memory is cleared when the console is next turned on"
	case mem:
		note = "; the games' saves in the console's memory are cleared when it is next turned on"
	case cart != "" && (sysID == "mobigo2" || twin == "mobigo2"):
		// the MobiGo 2's memory is looked at per game: this one had nothing there
	case cart != "" && len(consoleMemory[sysID]) > 0:
		note = " (saves kept in the console's own memory are reset from the console's tile)"
	}
	if n == 0 {
		a.toast(fmt.Sprintf("Reset the progress of %s%s", what, note))
		return
	}
	a.toast(fmt.Sprintf("Reset the progress of %s: %d file(s) moved to %s%s", what, n, dest, note))
}

// consoleSaved reports whether a game (cart, a path; "" for every game) has
// saves inside the console's own memory that Hopper can reset on their own:
// the MobiGo 2's. For a whole console this also covers the saves its
// firmware's memory starts with, which it goes back to.
func (a *App) consoleSaved(sysID, cart string) bool {
	if sysID != "mobigo2" {
		return false
	}
	sys, _ := emu.SystemByID(sysID)
	st := filepath.Join(a.Dir, "Storage", a.storageFolder(sysID))
	fw := filepath.Join(a.Dir, "Firmware", sys.Folder)
	if cart == "" {
		return emu.MobiGoHasSaves(st, fw)
	}
	return emu.MobiGoGameSaved(st, fw, cart)
}

// eraseConsoleSaved has those saves cleared the next time the console is
// turned on.
func (a *App) eraseConsoleSaved(sysID, cart string) error {
	return emu.EraseMobiGoSave(filepath.Join(a.Dir, "Storage", a.storageFolder(sysID)), cart)
}

func (a *App) eraseArmedFor(key string) bool {
	return a.eraseArmed.key == key && time.Since(a.eraseArmed.at) <= 5*time.Second
}

// drawResetButton draws the "Reset progress" button: grey, red once armed
// (the next click resets).
func (a *App) drawResetButton(c *Canvas, x, y, w int, armed bool, fn func(), over *[]hit) {
	h := a.px(34)
	label := "Reset progress"
	bg, fg := Color(cCard), Color(cInk)
	if a.hover(x, y, w, h) {
		bg = cHover
	}
	if armed {
		label, bg, fg = "Click again to reset", cWarnFg, cCard
	}
	c.Outline(x, y, w, h, a.px(10), a.px(1), cLine, bg)
	f := a.F.Strong
	if f.Width(label) > w-a.px(12) {
		f = a.F.Small
	}
	c.Text(f, x+(w-f.Width(label))/2, y+(h-f.Height())/2, fitText(f, label, w-a.px(8)), fg)
	*over = append(*over, hit{x, y, w, h, fn})
}

// eraseRunningSaves is the play window's "Reset progress" button: a first click
// asks, a second (within five seconds) switches the console off, moves the
// game's saves to the Erased folder and starts the game again from scratch.
func (a *App) eraseRunningSaves() {
	if a.Sess == nil || a.runCart == "" {
		return
	}
	sysID, cart, title := a.runSys, a.runCart, a.playTitle
	key := "play:" + sysID + ":" + cart
	if !a.eraseArmedFor(key) {
		a.eraseArmed = eraseArm{key, time.Now()}
		a.toast("Click \"Reset progress: sure?\" to start " + title + " over from the beginning")
		return
	}
	a.eraseArmed = eraseArm{}
	if a.saving {
		a.toast("Still busy with the last save or load")
		return
	}
	a.endSessionFor(sysID) // the same console next: no "Continue" moment is saved
	n, dest, err := 0, "", error(nil)
	mem := false
	for _, id := range []string{sysID, mobiGoTwin(sysID)} {
		if id == "" || err != nil {
			continue
		}
		if files := a.gameSaveFiles(id, cart); len(files) > 0 {
			var k int
			var d string
			k, d, err = a.moveToErased(id, files)
			if n == 0 {
				dest = d
			}
			n += k
		}
		if sys, ok := emu.SystemByID(id); ok && err == nil {
			if p := filepath.Join(a.cartDirOf(sys), cart); a.consoleSaved(id, p) {
				mem, err = true, a.eraseConsoleSaved(id, p)
				if err == nil {
					err = a.dropMemoryResumes(id, &n, &dest)
				}
			}
		}
	}
	a.Launch(sysID, cart, title)
	switch {
	case err != nil:
		a.fail("resetting progress", err.Error())
	case mem:
		a.toast("Reset the progress of " + title + " and started it again; its save in the console's memory was cleared")
	case n == 0:
		a.toast(title + " had no progress of its own to reset; it was started again. (Saves kept in the console's own memory are reset from the console's tile.)")
	default:
		a.toast(fmt.Sprintf("Reset the progress of %s and started it again: %d file(s) moved to %s", title, n, dest))
	}
}

// mobiGoTwin is the other MobiGo for a MobiGo (they share their cartridges),
// or "" for any other console.
func mobiGoTwin(sysID string) string {
	switch sysID {
	case "mobigo":
		return "mobigo2"
	case "mobigo2":
		return "mobigo"
	}
	return ""
}

// dropMemoryResumes moves a console's "Continue" moments to its Erased
// folder: each holds the console's memory as it was when it was taken, so
// continuing one after a game's saves were cleared there would bring them
// back. It adds to the count and folder of files moved.
func (a *App) dropMemoryResumes(sysID string, n *int, dest *string) error {
	dir := filepath.Join(a.Dir, "Storage", a.storageFolder(sysID), "States")
	fs, _ := filepath.Glob(filepath.Join(dir, "resume-*.state"))
	if len(fs) == 0 {
		return nil
	}
	k, d, err := a.moveToErased(sysID, fs)
	if *n == 0 {
		*dest = d
	}
	*n += k
	return err
}

// renameRetry is os.Rename tried again for up to two seconds: on Windows a
// file a sync program (OneDrive) or a just-closed game still has open makes
// a folder's move fail for a moment with "Access is denied".
func renameRetry(from, to string) error {
	var err error
	for i := 0; i < 10; i++ {
		if err = os.Rename(from, to); err == nil || os.IsNotExist(err) {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}
