package emu

import (
	"time"

	"leapemu/systems/w55va91"
)

// ixlPicker taps the iXL menu's up arrow once, the first time the menu
// shows, so that a title started from Hopper (listed just after the
// built-in one) is the one on screen.
type ixlPicker struct {
	want    bool   // a title was started from Hopper and is not picked yet
	seen    int    // frames in a row the menu has been on screen
	release uint64 // when the tap ends (console time), 0 if not tapping
}

// The menu's up and down arrows, on the panel at its right side.
const (
	ixlUpX, ixlUpY     = 280, 36
	ixlDownX, ixlDownY = 280, 203
)

// ixlGiveUp: past this console time the menu is not waited for any longer
// (the child is somewhere else by then).
const ixlGiveUp = uint64(5 * time.Minute)

func (p *ixlPicker) step(m *w55va91.Machine, px []uint32) {
	if p.release != 0 {
		if m.NowNS >= p.release {
			m.Touch(ixlUpX+5, ixlUpY+4, false)
			p.release = 0
		}
		return
	}
	if !p.want {
		return
	}
	if m.NowNS > ixlGiveUp {
		p.want = false
		return
	}
	if !ixlMenuShowing(px, w55va91.Panel.W) {
		p.seen = 0
		return
	}
	// on screen for a moment (half a second) before it takes touches
	if p.seen++; p.seen < 30 {
		return
	}
	p.want = false
	m.Touch(ixlUpX+5, ixlUpY+4, true)
	p.release = m.NowNS + uint64(200*time.Millisecond)
}

// ixlMenuShowing reports whether the screen shows the menu's two yellow
// title arrows.
func ixlMenuShowing(px []uint32, w int) bool {
	yellow := func(x, y int) bool {
		for dy := -1; dy <= 1; dy++ {
			for dx := -2; dx <= 2; dx++ {
				i := (y+dy)*w + x + dx
				if i < 0 || i >= len(px) {
					return false
				}
				v := px[i]
				r, g, b := v>>16&0xff, v>>8&0xff, v&0xff
				if r < 230 || g < 200 || b > 130 {
					return false
				}
			}
		}
		return true
	}
	return yellow(ixlUpX, ixlUpY) && yellow(ixlDownX, ixlDownY)
}
