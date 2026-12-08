package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// programFiles are the files Hopper's program is made of, in its folder.
var programFiles = []string{AppName + ".exe", AppName + ".old.exe", AppName + ".ico", AppName + ".download",
	"Uninstall " + AppName + ".exe"}

// UninstallPlan lists what uninstalling removes from this PC: the program's
// files (the whole program folder when nothing else is kept in it) and,
// with deleteData, the data folder with its firmware, games, saves and
// settings. homes are folders that must never be removed whole (the user's
// home, Documents, Desktop): a data folder that is one of them, or holds
// one, or does not look like Hopper's, is refused.
func UninstallPlan(programDir, dataDir string, deleteData bool, homes []string) (whole []string, files []string, err error) {
	clean := func(p string) string {
		if a, err := filepath.Abs(p); err == nil {
			p = a
		}
		return filepath.Clean(p)
	}
	programDir, dataDir = clean(programDir), clean(dataDir)
	same := func(a, b string) bool { return strings.EqualFold(clean(a), clean(b)) }
	within := func(p, dir string) bool { // p is dir or inside it
		rel, err := filepath.Rel(clean(dir), clean(p))
		return err == nil && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel)
	}
	unsafe := func(p string) bool {
		if filepath.Dir(p) == p || len(p) < 6 { // a drive or the root
			return true
		}
		for _, h := range homes {
			if h != "" && within(h, p) { // p is a home folder or above one
				return true
			}
		}
		return false
	}
	if deleteData {
		if unsafe(dataDir) {
			return nil, nil, errors.New("Hopper's folder is " + dataDir + ", which holds more than Hopper: delete what you no longer want from it yourself")
		}
		marked := false
		for _, n := range []string{"settings.json", "Firmware", "Storage", "Cartridges", "portable.txt"} {
			if _, err := os.Stat(filepath.Join(dataDir, n)); err == nil {
				marked = true
			}
		}
		if !marked {
			return nil, nil, errors.New(dataDir + " does not look like Hopper's folder, so it is left alone")
		}
		whole = append(whole, dataDir)
	}
	if deleteData && within(programDir, dataDir) {
		return whole, nil, nil // the program goes with the data folder
	}
	if !same(programDir, dataDir) && !unsafe(programDir) && onlyProgram(programDir) {
		return append(whole, programDir), nil, nil
	}
	for _, n := range programFiles {
		if p := filepath.Join(programDir, n); exists(p) {
			files = append(files, p)
		}
	}
	return whole, files, nil
}

// onlyProgram reports a folder holding nothing but Hopper's program files.
func onlyProgram(dir string) bool {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range ents {
		ok := false
		for _, n := range programFiles {
			if strings.EqualFold(e.Name(), n) {
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// drawUninstall is the Settings page's last part: removing Hopper from this
// PC, keeping or deleting the data folder. Each button asks for a second
// click within five seconds.
func (a *App) drawUninstall(c *Canvas, x, y, w int) int {
	if a.Uninstall == nil {
		return 0
	}
	y0 := y
	y += a.px(18)
	c.Fill(x, y, w, 1, cRule)
	y += a.px(18)
	c.Text(a.F.Strong, x, y, "Uninstall "+AppName, cInk)
	y += a.F.Strong.Height() + a.px(6)
	for _, l := range wrapTitle(a.F.Small, "Removes the program, its shortcuts and its entry in Windows' list of apps, then closes. \"Uninstall and delete everything\" also deletes "+a.Dir+" with your firmware, games, saves and settings; that cannot be undone.", w, 6) {
		c.Text(a.F.Small, x, y, l, cMuted)
		y += a.F.Small.Height() + a.px(3)
	}
	y += a.px(10)
	bx := x
	for _, all := range []bool{false, true} {
		key, label := "uninstall", "Uninstall, keep my files"
		if all {
			key, label = "uninstall-all", "Uninstall and delete everything"
		}
		armed := a.eraseArmedFor(key)
		if armed {
			label = "Click again to " + strings.ToLower(label[:1]) + label[1:]
		}
		all := all
		bw := a.F.Strong.Width(label) + a.px(32)
		h := a.px(38)
		bg, fg := Color(cCard), Color(cInk)
		if a.hover(bx, y, bw, h) {
			bg = cHover
		}
		if armed {
			bg, fg = cClay, cCard
		}
		c.Outline(bx, y, bw, h, a.px(10), a.px(1), cLine, bg)
		c.Text(a.F.Strong, bx+a.px(16), y+(h-a.F.Strong.Height())/2, label, fg)
		a.hits = append(a.hits, hit{bx, y, bw, h, func() {
			if !a.eraseArmedFor(key) {
				a.eraseArmed.key, a.eraseArmed.at = key, time.Now()
				return
			}
			a.eraseArmed.key = ""
			if err := a.Uninstall(all); err != nil {
				a.toast("Hopper was not uninstalled: " + err.Error() + ".")
			}
		}})
		bx += bw + a.px(12)
	}
	y += a.px(38)
	return y - y0
}
