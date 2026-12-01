package ui

import (
	"fmt"
	"math"
	"sync"
	"time"

	"leapemu/emu"
)

// The Test page: a place to check that Hopper hears the keyboard, the
// controller, tilt and the mouse, that sound plays, and (with a game
// running) what reaches the console.

type testEvent struct {
	at   time.Time
	text string
}

type testState struct {
	mu    sync.Mutex
	keys  map[uint32]bool // keyboard keys held now
	pad   PadInput        // the controller's last reading
	log   []testEvent     // what was sent to the console, newest last
	tone  []byte          // test sound still to play (32 kHz 16-bit stereo)
	dots  []testDot       // touches in the touch box, newest last
	down  bool            // the mouse is held in the touch box
	box   [4]int          // the touch box on the page: x, y, w, h (page coordinates)
	boxSc int             // the page's scroll when the box was drawn
}

type testDot struct {
	x, y int // in the box, 0..1000 of its width and height
	at   time.Time
	drag bool
}

// testKey notes a keyboard key going down or up.
func (a *App) testKey(vk uint32, down bool) {
	t := &a.test
	t.mu.Lock()
	if t.keys == nil {
		t.keys = map[uint32]bool{}
	}
	if down {
		t.keys[vk] = true
	} else {
		delete(t.keys, vk)
	}
	t.mu.Unlock()
}

// testSent records something Hopper passed to the running console.
func (a *App) testSent(format string, args ...any) {
	t := &a.test
	t.mu.Lock()
	t.log = append(t.log, testEvent{time.Now(), fmt.Sprintf(format, args...)})
	if len(t.log) > 40 {
		t.log = t.log[len(t.log)-40:]
	}
	t.mu.Unlock()
}

// testKeySent records a console keyboard key passed on (not repeats).
func (a *App) testKeySent(what, name string, down bool) {
	t := &a.test
	t.mu.Lock()
	n := len(t.log)
	t.mu.Unlock()
	verb := "released"
	if down {
		verb = "pressed"
	}
	text := fmt.Sprintf("%s %s %s", what, name, verb)
	if n > 0 {
		t.mu.Lock()
		last := t.log[n-1].text
		t.mu.Unlock()
		if last == text { // auto-repeat
			return
		}
	}
	a.testSent("%s", text)
}

// testTone queues a short beep: left, right or both speakers.
func (a *App) testTone(left, right bool) {
	const rate, secs, hz = emu.AudioRate, 0.7, 440.0
	n := int(rate * secs)
	pcm := make([]byte, n*4)
	for i := 0; i < n; i++ {
		env := math.Min(1, math.Min(float64(i), float64(n-i))/400) // no clicks at the ends
		v := int16(6000 * env * math.Sin(2*math.Pi*hz*float64(i)/rate))
		if left {
			pcm[i*4], pcm[i*4+1] = byte(v), byte(uint16(v)>>8)
		}
		if right {
			pcm[i*4+2], pcm[i*4+3] = byte(v), byte(uint16(v)>>8)
		}
	}
	a.test.mu.Lock()
	a.test.tone = pcm
	a.test.mu.Unlock()
}

// pullTone hands out the test sound, if any is waiting.
func (a *App) pullTone(dst []byte) (int, bool) {
	t := &a.test
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.tone) == 0 {
		return 0, false
	}
	n := copy(dst, t.tone) &^ 3
	t.tone = t.tone[n:]
	return n, true
}

func (a *App) toneLeft() int {
	a.test.mu.Lock()
	defer a.test.mu.Unlock()
	return len(a.test.tone)
}

// testMouse handles the mouse on the Test page; it reports whether the
// touch box took it. x, y are window coordinates.
func (a *App) testMouse(x, y int, down, move bool) bool {
	if a.page != pgTest {
		return false
	}
	t := &a.test
	t.mu.Lock()
	defer t.mu.Unlock()
	if !down && !move {
		t.down = false
		return false
	}
	bx, by, bw, bh := t.box[0], t.box[1]-t.boxSc, t.box[2], t.box[3]
	in := bw > 0 && x >= bx && y >= by && x < bx+bw && y < by+bh
	if move && !t.down || !move && !in {
		return false
	}
	if !in {
		x, y = min(max(x, bx), bx+bw-1), min(max(y, by), by+bh-1)
	}
	t.down = true
	t.dots = append(t.dots, testDot{(x - bx) * 1000 / bw, (y - by) * 1000 / bh, time.Now(), move})
	if len(t.dots) > 200 {
		t.dots = t.dots[len(t.dots)-200:]
	}
	return true
}

// testStamp changes while the Test page has something moving to show.
func (a *App) testStamp() uint64 {
	if a.page != pgTest {
		return 0
	}
	return uint64(time.Now().UnixNano() / int64(50*time.Millisecond)) // 20 pictures a second
}

func (a *App) drawTest(c *Canvas, x, y, w int) {
	y = a.heading(c, x, y, w, "Test", "Press keys, use your controller, tilt and touch to check that Hopper hears them, and play a sound to check your speakers. With a game running, the last box shows what reached the console.")
	w = min(w, a.px(900))
	gap := a.px(16)
	half := (w - gap) / 2
	stacked := w < a.px(820) // narrow window: the paired boxes go one above the other
	if stacked {
		half = w
	}

	t := &a.test
	t.mu.Lock()
	keys := map[uint32]bool{}
	for k, v := range t.keys {
		keys[k] = v
	}
	log := append([]testEvent(nil), t.log...)
	dots := append([]testDot(nil), t.dots...)
	toneOn := len(t.tone) > 0
	t.mu.Unlock()
	a.padMu.Lock()
	pad, padOn, padBits := a.test.pad, a.padOn, a.padBits
	tiltKeys, tiltStick, padV, mgSent := a.tiltKeys, a.tiltStick, a.tiltPadV, a.mgTiltSent
	a.padMu.Unlock()

	lamp := func(cx, cy int, on bool) {
		r := a.px(6)
		col := Color(0x3A5058)
		if on {
			col = cLeaf
		}
		c.RoundRect(cx-r, cy-r, 2*r, 2*r, r, col)
	}
	card := func(cx, cy, cw, ch int, title string) int {
		c.Outline(cx, cy, cw, ch, a.px(12), 1, cLine, cCard)
		c.Text(a.F.Strong, cx+a.px(18), cy+a.px(14), title, cInk)
		return cy + a.px(14) + a.F.Strong.Height() + a.px(10)
	}

	// ---- keys and buttons: every action, lit while its key or button is held
	rows := 0
	for _, ac := range actions {
		if ac.group != "Emulator" {
			rows++
		}
	}
	rh := a.px(26)
	cols := 2
	if stacked {
		cols = 1
	}
	perCol := (rows + cols - 1) / cols
	ch := a.px(56) + perCol*rh + a.px(10)
	iy := card(x, y, w, ch, "Buttons and keys")
	c.Text(a.F.Small, x+a.px(18)+a.F.Strong.Width("Buttons and keys")+a.px(12), y+a.px(17), "lit while the key or controller button is held", cMuted)
	colW := (w - a.px(36)) / cols
	i := 0
	for _, ac := range actions {
		if ac.group == "Emulator" {
			continue
		}
		cx := x + a.px(18) + (i/perCol)*colW
		cy := iy + (i%perCol)*rh
		k, p := a.keyFor(ac.id), a.padFor(ac.id)
		on := (k != 0 && keys[k]) || (p >= 0 && padBits&(1<<uint(p)) != 0)
		lamp(cx+a.px(6), cy+rh/2-a.px(2), on)
		c.Text(a.F.Small, cx+a.px(22), cy+(rh-a.F.Small.Height())/2-a.px(2), ac.label, cInk)
		bind := keyName(k)
		if ac.id == "touch" {
			bind = "Mouse click"
		}
		if p >= 0 {
			if k == 0 && ac.id != "touch" {
				bind = padName(p)
			} else {
				bind += " / " + padName(p)
			}
		}
		c.Text(a.F.Small, cx+min(a.px(230), colW*45/100), cy+(rh-a.F.Small.Height())/2-a.px(2), bind, cMuted)
		i++
	}
	y += ch + gap

	// ---- controller: connection, sticks, triggers
	ch = a.px(250)
	iy = card(x, y, half, ch, "Controller")
	state, col := "No controller found. Plug one in or switch it on.", cMuted
	if padOn {
		state, col = "Connected", cLeaf
	}
	c.Text(a.F.Small, x+a.px(18), iy, state, col)
	stick := func(cx, cy int, sx, sy int16, label string) {
		r := a.px(46)
		c.Outline(cx-r, cy-r, 2*r, 2*r, r, 1, cLine, cDeep)
		dx, dy := float64(sx)/32768*float64(r-a.px(8)), -float64(sy)/32768*float64(r-a.px(8))
		d := a.px(12)
		c.RoundRect(cx+int(dx)-d/2, cy+int(dy)-d/2, d, d, d/2, cSun)
		c.Text(a.F.Small, cx-a.F.Small.Width(label)/2, cy+r+a.px(6), label, cMuted)
	}
	sy := iy + a.px(78)
	stick(x+a.px(80), sy, pad.LX, pad.LY, "Left stick")
	stick(x+a.px(200), sy, pad.RX, pad.RY, "Right stick")
	bar := func(bx, by int, v uint8, label string) {
		bw, bh := a.px(16), a.px(92)
		c.Outline(bx, by, bw, bh, a.px(4), 1, cLine, cDeep)
		fh := int(v) * (bh - 2) / 255
		if fh > 0 {
			c.Fill(bx+1, by+bh-1-fh, bw-2, fh, cSun)
		}
		c.Text(a.F.Small, bx+bw/2-a.F.Small.Width(label)/2, by+bh+a.px(6), label, cMuted)
	}
	bar(x+a.px(280), sy-a.px(46), pad.LT, "LT")
	bar(x+a.px(330), sy-a.px(46), pad.RT, "RT")
	held := ""
	for b := 0; b < padCount; b++ {
		if padBits&(1<<uint(b)) != 0 && padNames[b] != "" {
			if held != "" {
				held += ", "
			}
			held += padNames[b]
		}
	}
	if held == "" {
		held = "No buttons held"
	}
	c.Text(a.F.Small, x+a.px(18), y+ch-a.px(30), held, cInk)

	// ---- tilt: what the keys, the stick and the on-screen pad add up to
	tx := x + half + gap
	if stacked {
		tx = x
		y += ch + gap
	}
	iy = card(tx, y, half, ch, "Tilt")
	dx, dy := tiltStick[0]+padV[0], tiltStick[1]+padV[1]
	if tiltKeys[1] {
		dx++
	}
	if tiltKeys[3] {
		dx--
	}
	if tiltKeys[2] {
		dy++
	}
	if tiltKeys[0] {
		dy--
	}
	if l := math.Hypot(dx, dy); l > 1 {
		dx, dy = dx/l, dy/l
	}
	r := a.px(58)
	cx, cy := tx+a.px(30)+r, iy+a.px(8)+r
	c.Outline(cx-r, cy-r, 2*r, 2*r, r, 1, cLine, cDeep)
	c.Fill(cx-r+a.px(6), cy, 2*r-a.px(12), 1, cLine)
	c.Fill(cx, cy-r+a.px(6), 1, 2*r-a.px(12), cLine)
	d := a.px(16)
	c.RoundRect(cx+int(dx*float64(r-d))-d/2, cy+int(dy*float64(r-d))-d/2, d, d, d/2, cSun)
	lx := cx + r + a.px(24)
	ly := iy + a.px(4)
	for k, name := range []string{"Away from you", "Right", "Toward you", "Left"} {
		lamp(lx+a.px(6), ly+a.px(8), tiltKeys[k])
		c.Text(a.F.Small, lx+a.px(22), ly, name+" ("+keyName(a.keyFor([]string{"tiltup", "tiltright", "tiltdown", "tiltleft"}[k]))+")", cInk)
		ly += a.px(24)
	}
	note := "The stick tilts while the tilt button is held; dragging the pad beside the game's picture works too."
	if a.Sess != nil && a.Sess.IsMobiGo() {
		on := ""
		for k, n := range []string{"left", "right", "up", "down"} {
			if mgSent[k] {
				if on != "" {
					on += ", "
				}
				on += n
			}
		}
		if on == "" {
			on = "level"
		}
		note = "The MobiGo is tilted: " + on + "."
	}
	a.wrap(c, a.F.Small, lx, ly+a.px(6), tx+half-lx-a.px(16), note, cMuted)
	y += ch + gap

	// ---- touch and mouse
	ch = a.px(250)
	iy = card(x, y, half, ch, "Touch")
	bx, by, bw, bh := x+a.px(18), iy, half-a.px(36), ch-(iy-y)-a.px(40)
	c.Outline(bx, by, bw, bh, a.px(8), 1, cLine, cDeep)
	t.mu.Lock()
	t.box, t.boxSc = [4]int{bx, by, bw, bh}, a.pgScroll[pgTest]
	t.mu.Unlock()
	if len(dots) == 0 {
		msg := "Click or drag here"
		c.Text(a.F.Small, bx+(bw-a.F.Small.Width(msg))/2, by+(bh-a.F.Small.Height())/2, msg, cMuted)
	}
	now := time.Now()
	for _, p := range dots {
		age := now.Sub(p.at)
		if age > 4*time.Second {
			continue
		}
		s := a.px(10)
		if p.drag {
			s = a.px(6)
		}
		col := cSun
		if age > time.Second {
			col = cLeaf
		}
		px, py := bx+p.x*bw/1000, by+p.y*bh/1000
		c.RoundRect(px-s/2, py-s/2, s, s, s/2, col)
	}
	last := "No touch yet"
	if n := len(dots); n > 0 {
		p := dots[n-1]
		last = fmt.Sprintf("Last: %d%% across, %d%% down", p.x/10, p.y/10)
	}
	c.Text(a.F.Small, bx, by+bh+a.px(10), last, cInk)

	// ---- sound
	if stacked {
		y += ch + gap
	}
	iy = card(tx, y, half, ch, "Sound")
	iy = a.wrap(c, a.F.Small, tx+a.px(18), iy, half-a.px(36), "A short beep from the left speaker, the right one, or both. It plays even with no game running.", cMuted) + a.px(8)
	bx = tx + a.px(18)
	bx += a.button(c, bx, iy, 0, "Left", false, func() { a.testTone(true, false) }) + a.px(8)
	bx += a.button(c, bx, iy, 0, "Right", false, func() { a.testTone(false, true) }) + a.px(8)
	a.button(c, bx, iy, 0, "Both", false, func() { a.testTone(true, true) })
	iy += a.px(52)
	switch {
	case a.Set.Mute:
		a.wrap(c, a.F.Small, tx+a.px(18), iy, half-a.px(36), "Sound is switched off on the Settings page.", cWarnFg)
	case toneOn:
		c.Text(a.F.Small, tx+a.px(18), iy, "Playing…", cLeaf)
	}
	y += ch + gap

	// ---- what reached the console
	ch = a.px(70) + 8*a.px(22)
	iy = card(x, y, w, ch, "Sent to the console")
	if a.Sess == nil {
		a.wrap(c, a.F.Small, x+a.px(18), iy, w-a.px(36), "No game is running. Start one, open its window, and the buttons, touches and tilt Hopper passes to the console are listed here.", cMuted)
		return
	}
	c.Text(a.F.Small, x+a.px(18), iy, "Newest first. Keys reach the console while its window is open.", cMuted)
	iy += a.px(24)
	shown := 0
	for k := len(log) - 1; k >= 0 && shown < 8; k-- {
		e := log[k]
		ago := now.Sub(e.at)
		s := fmt.Sprintf("%.1f s ago", ago.Seconds())
		if ago > time.Minute {
			s = fmt.Sprintf("%d min ago", int(ago.Minutes()))
		}
		c.Text(a.F.Small, x+a.px(18), iy, s, cMuted)
		c.Text(a.F.Small, x+a.px(120), iy, e.text, cInk)
		iy += a.px(22)
		shown++
	}
	if shown == 0 {
		c.Text(a.F.Small, x+a.px(18), iy, "Nothing yet.", cMuted)
	}
}
