package ui

import (
	"path/filepath"

	"leapemu/emu"
)

// Choosing the name of the iXL's first child (the iXL gets its children from
// the PC software; Hopper starts it with one called "Player"), or of the
// MobiGo 2's child (Hopper puts it in place of the console's own).

type nameEdit struct {
	on     bool
	draft  string
	mobigo bool // the MobiGo 2's name, not the iXL's
}

func (a *App) mobigoStorage() string { return filepath.Join(a.Dir, "Storage", "MobiGo2") }

func (a *App) editMobiGoName() {
	a.ixlName = nameEdit{true, emu.MobiGoName(a.mobigoStorage()), true}
}

func (e *nameEdit) clean(s string) string {
	if e.mobigo {
		return emu.CleanMobiGoName(s)
	}
	return emu.CleanIXLName(s)
}

func (a *App) ixlStorage() string { return filepath.Join(a.Dir, "Storage", "iXL") }

func (a *App) editIXLName() {
	name := emu.IXLChildName(a.ixlStorage())
	if name == "" {
		name = "Player"
	}
	a.ixlName = nameEdit{true, name, false}
}

// ixlNameKey takes a typed character while the name is being edited; it
// reports whether it did.
func (a *App) ixlNameKey(r rune) bool {
	e := &a.ixlName
	if !e.on || a.page != pgFirmware {
		return false
	}
	switch {
	case r == 8:
		if q := []rune(e.draft); len(q) > 0 {
			e.draft = string(q[:len(q)-1])
		}
	case r == 27:
		e.on = false
	case r == '\r' || r == '\n':
		a.saveIXLName()
	default:
		e.draft = e.clean(e.draft + string(r))
		if r == ' ' && !e.mobigo && len(e.draft) < 12 {
			e.draft += " " // CleanIXLName trims; keep the space being typed
		}
	}
	return true
}

func (a *App) saveIXLName() {
	if a.ixlName.mobigo {
		a.saveMobiGoName()
		return
	}
	if err := emu.SetIXLChildName(a.ixlStorage(), a.ixlName.draft); err != nil {
		a.toast("The name could not be kept: " + err.Error())
		return
	}
	a.ixlName.on = false
	if a.Sess != nil && a.Sess.IsIXL() {
		a.toast("Saved. The iXL uses the new name the next time it starts")
	} else {
		a.toast("Saved. The iXL uses the new name when it starts")
	}
}

func (a *App) saveMobiGoName() {
	name := emu.CleanMobiGoName(a.ixlName.draft)
	if err := emu.SetMobiGoName(a.mobigoStorage(), name); err != nil {
		a.toast("The name could not be kept: " + err.Error())
		return
	}
	a.ixlName.on = false
	when := "when it starts"
	if a.Sess != nil && a.Sess.IsMobiGo() {
		when = "the next time it starts"
	}
	if name == "" {
		a.toast("Saved. The MobiGo 2 keeps its own name " + when)
	} else {
		a.toast("Saved. The MobiGo 2 uses the new name " + when)
	}
}

func (a *App) drawIXLName(c *Canvas, x, y, w int) int {
	h := a.px(124)
	title, hint := "The iXL's first child", "Type a name (up to 12 letters) and press Enter or Save. Esc leaves it as it was."
	if a.ixlName.mobigo {
		title, hint = "The MobiGo 2's name", "Type a name (up to 10 letters or digits) and press Enter or Save. Leave it empty to keep the console's own name."
	}
	c.Outline(x, y, w, h, a.px(12), 1, cLine, cCard)
	c.Text(a.F.Strong, x+a.px(20), y+a.px(16), title, cInk)
	c.Text(a.F.Small, x+a.px(20), y+a.px(42), hint, cMuted)
	fw := min(w-a.px(40), a.px(320))
	fy := y + a.px(68)
	c.Outline(x+a.px(20), fy, fw, a.px(36), a.px(8), 1, cLeaf, cDeep)
	tx := x + a.px(32)
	c.Text(a.F.Body, tx, fy+(a.px(36)-a.F.Body.Height())/2, a.ixlName.draft, cInk)
	cx := tx + a.F.Body.Width(a.ixlName.draft) + a.px(2)
	c.Fill(cx, fy+a.px(8), a.px(2), a.px(20), cSun)
	bx := x + a.px(20) + fw + a.px(12)
	bx += a.button(c, bx, fy-a.px(1), 0, "Save", true, a.saveIXLName) + a.px(8)
	a.button(c, bx, fy-a.px(1), 0, "Cancel", false, func() { a.ixlName.on = false })
	return h
}
