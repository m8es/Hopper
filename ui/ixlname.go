package ui

import (
	"path/filepath"

	"leapemu/emu"
)

// Choosing the name of the iXL's first child (the iXL gets its children from
// the PC software; Hopper starts it with one called "Player").

type nameEdit struct {
	on    bool
	draft string
}

func (a *App) ixlStorage() string { return filepath.Join(a.Dir, "Storage", "iXL") }

func (a *App) editIXLName() {
	name := emu.IXLChildName(a.ixlStorage())
	if name == "" {
		name = "Player"
	}
	a.ixlName = nameEdit{true, name}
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
		e.draft = emu.CleanIXLName(e.draft + string(r))
		if r == ' ' && len(e.draft) < 12 {
			e.draft += " " // CleanIXLName trims; keep the space being typed
		}
	}
	return true
}

func (a *App) saveIXLName() {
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

func (a *App) drawIXLName(c *Canvas, x, y, w int) int {
	h := a.px(124)
	c.Outline(x, y, w, h, a.px(12), 1, cLine, cCard)
	c.Text(a.F.Strong, x+a.px(20), y+a.px(16), "The iXL's first child", cInk)
	c.Text(a.F.Small, x+a.px(20), y+a.px(42), "Type a name (up to 12 letters) and press Enter or Save. Esc leaves it as it was.", cMuted)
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
