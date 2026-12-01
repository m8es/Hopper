package ui

import (
	"time"

	"leapemu/emu"
)

// Choosing a game with a controller alone: while nothing is running, the
// direction pad (or left stick) moves a highlight over the Games page, A
// starts what is highlighted, Y makes it a favourite and the bumpers change
// console. The controller's own buttons are used, not the bindings: those
// belong to the games.

type navCard struct {
	key      string // a game's path, or "sys:" and a console's id
	sel      string // the game's path, for the highlight
	row, col int
	top, h   int // position in the list, before scrolling
	act      func()
	fav      func()
}

// XInput's button bits.
const (
	xUp, xDown, xLeft, xRight = 0x0001, 0x0002, 0x0004, 0x0008
	xLB, xRB                  = 0x0100, 0x0200
	xA, xY                    = 0x1000, 0x8000
)

// padNav turns a controller reading into moves on the Games page (padMu is
// held; the moves are carried out by Tick on the interface's own thread).
func (a *App) padNav(in PadInput, now time.Time) {
	const dead = 16000
	bits := in.Buttons & (xUp | xDown | xLeft | xRight | xLB | xRB | xA | xY)
	if in.LY > dead {
		bits |= xUp
	}
	if in.LY < -dead {
		bits |= xDown
	}
	if in.LX < -dead {
		bits |= xLeft
	}
	if in.LX > dead {
		bits |= xRight
	}
	pressed := bits &^ a.navBits
	// a direction held down repeats
	if dirs := bits & (xUp | xDown | xLeft | xRight); dirs != 0 && dirs == a.navBits&(xUp|xDown|xLeft|xRight) {
		if now.After(a.navRepeat) {
			pressed |= dirs
			a.navRepeat = now.Add(140 * time.Millisecond)
		}
	} else if dirs != 0 {
		a.navRepeat = now.Add(420 * time.Millisecond)
	}
	a.navBits = bits
	for _, m := range []struct {
		bit uint16
		id  string
	}{{xUp, "nav:up"}, {xDown, "nav:down"}, {xLeft, "nav:left"}, {xRight, "nav:right"}, {xA, "nav:go"}, {xY, "nav:fav"}, {xLB, "nav:prev"}, {xRB, "nav:next"}} {
		if pressed&m.bit != 0 {
			a.queue = append(a.queue, m.id)
		}
	}
}

// navigate carries out one controller move.
func (a *App) navigate(what string) {
	a.recGen++
	if a.page != pgLibrary {
		a.page = pgLibrary // the controller always lands on the games
		return
	}
	if what == "prev" || what == "next" {
		tabs := []string{""}
		for _, s := range emu.Systems {
			tabs = append(tabs, s.ID)
		}
		i := 0
		for k, id := range tabs {
			if id == a.sysTab {
				i = k
			}
		}
		if what == "next" {
			i = (i + 1) % len(tabs)
		} else {
			i = (i + len(tabs) - 1) % len(tabs)
		}
		a.sysTab, a.libScroll, a.navKey = tabs[i], 0, ""
		return
	}
	cards := a.navCards
	if len(cards) == 0 {
		return
	}
	i := -1
	for k := range cards {
		if cards[k].key == a.navKey {
			i = k
		}
	}
	if i < 0 {
		i = 0 // the first press only shows the highlight
		what = ""
	}
	switch what {
	case "left":
		if i > 0 {
			i--
		}
	case "right":
		if i < len(cards)-1 {
			i++
		}
	case "up", "down":
		want := cards[i].row - 1
		if what == "down" {
			want = cards[i].row + 1
		}
		best := -1
		for k := range cards {
			if cards[k].row == want && (best < 0 || abs(cards[k].col-cards[i].col) < abs(cards[best].col-cards[i].col)) {
				best = k
			}
		}
		if best >= 0 {
			i = best
		}
	case "go":
		cards[i].act()
		return
	case "fav":
		if cards[i].fav != nil {
			cards[i].fav()
		}
		return
	}
	nc := cards[i]
	a.navKey = nc.key
	a.sel = nc.sel
	// keep it in view
	if nc.top-a.px(40) < a.libScroll {
		a.libScroll = max(0, nc.top-a.px(40))
	}
	if bottom := nc.top + nc.h + a.px(12); bottom > a.libScroll+a.navView {
		a.libScroll = bottom - a.navView
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
