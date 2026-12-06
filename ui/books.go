package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"leapemu/emu"
)

// The LeapPad's working books: every book checked from cover to cover in
// Hopper, with what of it is in the owner's folder (the cartridge, its page
// pictures, its cover) and a Play button for those that are ready.

type bookArt struct {
	pix  []byte
	w, h int
}

func (a *App) showBooks() {
	a.bookChecks, a.booksAt = nil, time.Time{}
	a.page = pgBooks
}

func (a *App) drawBooks(c *Canvas, x, y, w int) {
	little := a.sysTab == "ltleappad"
	sysID, check := "leappad1", emu.CheckLeapPadBooks
	if little {
		sysID, check = "ltleappad", emu.CheckLittleTouchBooks
	}
	sys, _ := emu.SystemByID(sysID)
	dir := a.cartDirOf(sys)
	if a.bookChecks == nil || time.Since(a.booksAt) > 5*time.Second {
		a.bookChecks, a.booksAt = check(dir, filepath.Join(a.Dir, "Firmware", sys.Folder)), time.Now()
	}
	bw := a.F.Strong.Width("Back to games") + a.px(36)
	a.button(c, x+w-bw, y-a.px(2), bw, "Back to games", false, func() { a.page = pgLibrary })
	title := "Working LeapPad books"
	intro := "These books have been played through in Hopper page by page: every page's words and pictures answer the pen where they are printed, GO works on every spread, and the book reads and plays its games. " +
		"Put the cartridge file in Cartridges\\LeapPad and its page pictures in the folder of the same name next to it."
	if little {
		title = "Working LittleTouch LeapPad books"
		intro = "These books have been played through in Hopper: every page's pictures answer a finger where they are printed, GO works on every spread, and the book talks and sings. " +
			"Put the cartridge file in Cartridges\\LittleTouch and its page pictures in the folder of the same name next to it. They need your LittleTouch's ROM dump in Firmware\\LittleTouch."
	}
	y = a.heading(c, x, y, w-bw-a.px(16), title, intro)
	ready := 0
	for _, ck := range a.bookChecks {
		if ck.Complete {
			ready++
		}
	}
	c.Text(a.F.Small, x, y, fmt.Sprintf("%d of %d ready to play from your folder", ready, len(a.bookChecks)), cMuted)
	y += a.F.Small.Height() + a.px(14)
	rowH := a.px(150)
	for _, ck := range a.bookChecks {
		ck := ck
		a.cardFrame(c, x, y, w, rowH, false, 0)
		// the cover, or an empty well
		aw, ah := a.px(88), rowH-a.px(24)
		ax, ay := x+a.px(12), y+a.px(12)
		c.RoundRect(ax, ay, aw, ah, a.px(8), cDeep)
		if art := a.bookCover(ck.Cover); art != nil {
			dw, dh := aw, aw*art.h/art.w
			if dh > ah {
				dw, dh = ah*art.w/art.h, ah
			}
			c.BlitRGBA(art.pix, art.w, art.h, ax+(aw-dw)/2, ay+(ah-dh)/2, dw, dh, true)
		}
		tx := ax + aw + a.px(18)
		c.Text(a.F.Strong, tx, ay+a.px(4), ck.Book.Title, cInk)
		c.Text(a.F.Small, tx, ay+a.px(32), fmt.Sprintf("%s, %d page pictures", ck.Book.Grade, ck.Book.Spreads), cMuted)
		// what is in the folder: a green dot for each part there, grey if not
		cy := ay + a.px(62)
		cx := tx
		part := func(ok bool, label string) {
			col := Color(0x6B7F86)
			if ok {
				col = cLeaf
			}
			c.RoundRect(cx, cy+a.px(5), a.px(10), a.px(10), a.px(5), col)
			tc := Color(cMuted)
			if ok {
				tc = cInk
			}
			c.Text(a.F.Small, cx+a.px(16), cy, label, tc)
			cx += a.px(16) + a.F.Small.Width(label) + a.px(22)
		}
		part(ck.Cart != "", "Cartridge")
		pg := fmt.Sprintf("Pages %d of %d", min(ck.Pages, ck.Book.Spreads), ck.Book.Spreads)
		part(ck.Cart != "" && ck.Pages >= ck.Book.Spreads, pg)
		part(ck.Cover != "", "Cover")
		if !little {
			part(ck.Aligned, "Touch alignment")
		}
		if ck.Book.NeedROM { // the older books play their sounds from the console's own ROM
			part(ck.ROM, map[bool]string{false: "LeapPad ROM", true: "LittleTouch ROM"}[little])
		}
		// state and Play
		by := ay + ah - a.px(36)
		switch {
		case ck.Complete:
			lbl := "Ready to play"
			lw := a.F.Small.Width(lbl) + a.px(20)
			c.RoundRect(tx, by+a.px(6), lw, a.px(24), a.px(12), cPick)
			c.Text(a.F.Small, tx+a.px(10), by+a.px(6)+(a.px(24)-a.F.Small.Height())/2, lbl, cInk)
		case ck.Cart == "":
			c.Text(a.F.Small, tx, by+a.px(10), "Not in your Cartridges\\"+sys.Folder+" folder", cMuted)
		case !ck.ROM:
			c.Text(a.F.Small, tx, by+a.px(10), map[bool]string{false: "Needs your LeapPad's ROM dump in Firmware\\LeapPad", true: "Needs your LittleTouch's ROM dump in Firmware\\LittleTouch"}[little], cMuted)
		default:
			c.Text(a.F.Small, tx, by+a.px(10), "Plays; add the missing parts for the whole book", cMuted)
		}
		if ck.Cart != "" {
			pw := a.F.Strong.Width("Play") + a.px(44)
			file := filepath.Base(ck.Cart)
			a.button(c, x+w-pw-a.px(14), y+(rowH-a.px(40))/2, pw, "Play", true, func() { a.Launch(sysID, file, ck.Book.Title) })
		}
		y += rowH + a.px(12)
	}
}

// bookCover decodes a cover once, small enough for the list.
func (a *App) bookCover(path string) *bookArt {
	if path == "" {
		return nil
	}
	if a.bookArts == nil {
		a.bookArts = map[string]*bookArt{}
	}
	if art, ok := a.bookArts[path]; ok {
		return art
	}
	var art *bookArt
	if b, err := os.ReadFile(path); err == nil {
		if pix, w, h := decodeRGBA(b); pix != nil {
			art = &bookArt{pix, w, h}
		}
	}
	a.bookArts[path] = art
	return art
}
