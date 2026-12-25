package ui

import "math"

// The tilt pad: a small ring in the play window's bar. Press inside it and
// drag: the console tilts the way the dot is pulled, in any direction (top
// left, top, top right, right...), and further the further it is pulled.
// Letting go sets the console level again. Consoles with a motion sensor
// have it: the LeapPad2 (any angle and strength), two Game Boy Advance cartridges and the MobiGo (its sensor
// model takes eight directions).

// canTilt reports whether the running console has a motion sensor.
func (a *App) canTilt() bool {
	return a.Sess != nil && (a.Sess.IsMobiGo() || a.Sess.GBATilts() || !a.Sess.Upright()) && !a.Sess.IsSmartCycle() && !a.Sess.IsLeapFrogApp()
}

// tiltPadAt moves the pad's dot to the pointer.
func (a *App) tiltPadAt(x, y int) {
	r := float64(a.tiltPad.r)
	if r <= 0 {
		return
	}
	dx, dy := float64(x-a.tiltPad.x)/r, float64(y-a.tiltPad.y)/r
	if l := math.Hypot(dx, dy); l > 1 {
		dx, dy = dx/l, dy/l
	}
	a.tiltPadV = [2]float64{dx, dy}
	a.applyTilt()
}

func (a *App) tiltPadRelease() {
	a.tiltDrag = false
	a.tiltPadV = [2]float64{}
	a.applyTilt()
}

// drawTiltPad draws the pad with its centre at (cx, cy).
func (a *App) drawTiltPad(c *Canvas, cx, cy, r int) {
	a.tiltPad.x, a.tiltPad.y, a.tiltPad.r = cx, cy, r
	line := Color(cLine)
	if a.tiltDrag {
		line = cLeaf
	}
	c.Outline(cx-r, cy-r, 2*r, 2*r, r, 1, line, cCard)
	// eight marks round the edge
	for i := 0; i < 8; i++ {
		an := float64(i) * math.Pi / 4
		mx, my := cx+int(math.Round(math.Cos(an)*float64(r-a.px(4)))), cy+int(math.Round(math.Sin(an)*float64(r-a.px(4))))
		c.Fill(mx-1, my-1, 2, 2, cMuted)
	}
	k := a.px(5)
	dx, dy := a.tiltShown()
	kx, ky := cx+int(dx*float64(r-k-a.px(2))), cy+int(dy*float64(r-k-a.px(2)))
	col := Color(cMuted)
	if dx != 0 || dy != 0 {
		col = cLeaf
	}
	c.RoundRect(kx-k, ky-k, 2*k, 2*k, k, col)
}

// tiltShown is the tilt in force (pad, keys and stick together), as the pad
// shows it: x to the right, y down the screen.
func (a *App) tiltShown() (float64, float64) {
	dx, dy := a.tiltStick[0]+a.tiltPadV[0], a.tiltStick[1]+a.tiltPadV[1]
	for i, d := range [4][2]float64{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
		if a.tiltKeys[i] || a.mgTilt[[4]int{2, 1, 3, 0}[i]] {
			dx, dy = dx+d[0], dy+d[1]
		}
	}
	if l := math.Hypot(dx, dy); l > 1 {
		dx, dy = dx/l, dy/l
	}
	return dx, dy
}

// applyMobiGoTilt gives the MobiGo its tilt: the keys held, or the pad's
// direction as one of eight.
func (a *App) applyMobiGoTilt() {
	keys := a.mgTilt // Home, End, Page Up, Page Down: left, right, up, down
	tk := a.tiltKeys // the tilt actions: up, right, down, left
	keys[0], keys[1], keys[2], keys[3] = keys[0] || tk[3], keys[1] || tk[1], keys[2] || tk[0], keys[3] || tk[2]
	pad := [2]float64{a.tiltPadV[0] + a.tiltStick[0], a.tiltPadV[1] + a.tiltStick[1]}
	want := mobiGoTiltOf(pad, keys)
	for d, on := range want {
		if on != a.mgTiltSent[d] {
			a.mgTiltSent[d] = on
			state := "level again"
			if on {
				state = "tilted"
			}
			a.testSent("MobiGo %s %s", []string{"left", "right", "up", "down"}[d], state)
			a.Sess.MobiGoTilt(d, on)
		}
	}
}

// mobiGoTiltOf is the MobiGo's tilt (left right up down) for the pad's pull
// and the keys held.
func mobiGoTiltOf(pad [2]float64, keys [4]bool) [4]bool {
	want := keys
	if dx, dy := pad[0], pad[1]; math.Hypot(dx, dy) > 0.3 {
		// eight sectors of 45 degrees
		s := (int(math.Round(math.Atan2(dy, dx)/(math.Pi/4))) + 8) % 8 // 0 right, 2 down, 4 left, 6 up
		want[1] = want[1] || s == 7 || s == 0 || s == 1
		want[3] = want[3] || s == 1 || s == 2 || s == 3
		want[0] = want[0] || s == 3 || s == 4 || s == 5
		want[2] = want[2] || s == 5 || s == 6 || s == 7
	}
	return want
}
