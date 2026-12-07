package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/emu"
)

// Erasing saves. A game's saves are the files Hopper keeps for it alone: the
// moment it was closed in ("Continue") and its own save file next to the
// console's storage (named after the game, e.g. the cartridge's EEPROM). A
// console's saves are all of those for its games plus its save-state slots.
// Games that save inside the console's own memory (the tablets and the
// Explorer family) keep those saves there; the console's own menus erase them.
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
		if names[strings.TrimSuffix(n, filepath.Ext(n))] {
			out = append(out, filepath.Join(dir, n))
		}
	}
	return out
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
	ents, _ := os.ReadDir(dir) // one directory read, not one per game: this runs while the card is pointed at
	for _, e := range ents {
		if n := e.Name(); !e.IsDir() && names[strings.TrimSuffix(n, filepath.Ext(n))] {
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
		if err := os.Rename(f, to); err != nil {
			return n, dest, err
		}
		n++
	}
	return n, dest, nil
}

// eraseClick handles a click on an erase button: the first click arms it,
// a second one within five seconds erases.
func (a *App) eraseClick(key, what, sysID string, files func() []string, running bool) {
	if running {
		a.toast("Close " + what + " first, then erase its saves")
		return
	}
	if a.eraseArmed.key != key || time.Since(a.eraseArmed.at) > 5*time.Second {
		a.eraseArmed = eraseArm{key, time.Now()}
		a.toast("Click the red button again to erase the saves of " + what)
		return
	}
	a.eraseArmed = eraseArm{}
	fs := files()
	if len(fs) == 0 {
		a.toast(what + " has no saves to erase")
		return
	}
	n, dest, err := a.moveToErased(sysID, fs)
	if err != nil {
		a.fail("erasing saves", err.Error())
		return
	}
	a.toast(fmt.Sprintf("Erased %d save file(s) of %s. A copy is kept in %s", n, what, dest))
}

func (a *App) eraseArmedFor(key string) bool {
	return a.eraseArmed.key == key && time.Since(a.eraseArmed.at) <= 5*time.Second
}

// drawEraseButton draws the small round erase button (a bin) and registers
// its click.
func (a *App) drawEraseButton(c *Canvas, x, y int, armed bool, fn func(), over *[]hit) {
	d := a.px(24)
	bg, fg := Color(cCard), Color(cMuted)
	if armed {
		bg, fg = cWarnFg, cCard
	}
	c.RoundRect(x, y, d, d, d/2, bg)
	// the bin: lid, body and two slots
	c.RoundRect(x+d*28/100, y+d*26/100, d*44/100, d*8/100, d*4/100, fg)
	c.RoundRect(x+d*44/100, y+d*20/100, d*12/100, d*8/100, d*3/100, fg)
	c.RoundRect(x+d*33/100, y+d*38/100, d*34/100, d*40/100, d*5/100, fg)
	c.RoundRect(x+d*42/100, y+d*44/100, d*5/100, d*28/100, d*2/100, bg)
	c.RoundRect(x+d*53/100, y+d*44/100, d*5/100, d*28/100, d*2/100, bg)
	*over = append(*over, hit{x - a.px(3), y - a.px(3), d + a.px(6), d + a.px(6), fn})
}

// eraseRunningSaves is the play window's "Erase saves" button: a first click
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
		a.toast("Click \"Erase saves: sure?\" to erase the saves of " + title + " and start it again")
		return
	}
	a.eraseArmed = eraseArm{}
	if a.saving {
		a.toast("Still busy with the last save or load")
		return
	}
	a.endSessionFor(sysID) // the same console next: no "Continue" moment is saved
	files := a.gameSaveFiles(sysID, cart)
	n, dest, err := 0, "", error(nil)
	if len(files) > 0 {
		n, dest, err = a.moveToErased(sysID, files)
	}
	a.Launch(sysID, cart, title)
	switch {
	case err != nil:
		a.fail("erasing saves", err.Error())
	case n == 0:
		a.toast(title + " has no save file of its own; it was started again. (Games that save in the console's own memory are erased from the console's menus.)")
	default:
		a.toast(fmt.Sprintf("Erased %d save file(s) of %s and started it again. A copy is kept in %s", n, title, dest))
	}
}
