package ios

// Touches, gesture recognizers and Core Animation animations.

type gesture struct {
	kind          string // tap, pan, swipe, pinch, longpress, rotation
	view          uint32
	targets       [][2]uint32 // target, selector
	state         uint32
	enabled       bool
	start         Point
	loc           Point
	taps          uint32
	dir           uint32 // swipe direction mask
	delegate      uint32
	began         float64
	minPress      float64 // long press: seconds before it begins (0.5)
	moveOK        float32 // long press: allowed movement (10 points)
	longOn        bool    // long press has begun
	pressExplicit bool
}

type touchState struct {
	obj   uint32 // the UITouch
	view  uint32
	loc   Point // screen points
	prev  Point
	phase uint32
	start float64
	moved bool
	from  Point // where it went down (screen points)
	gest  []uint32
}

// Touch delivers a touch on the screen at (x, y) in portrait screen points:
// down starts or moves it, !down ends it.
func (m *Machine) Touch(x, y float32, down bool) {
	if m.Halt != "" || !m.ui.running || len(m.ui.windows) == 0 {
		return
	}
	o := m.objc
	pt := Point{x, y}
	t := m.ui.touch
	switch {
	case down && t == nil:
		win := m.ui.keyWindow
		if win == 0 {
			win = m.ui.windows[len(m.ui.windows)-1]
		}
		wl := o.layerOf(win)
		local := m.screenToLayer(wl, pt)
		view := m.hitTest(win, local, 0)
		if m.Trace {
			m.Log("ios: touch at %v (window %v) hits %s %#x", pt, local, o.className(o.isa(view)), view)
		}
		if view == 0 {
			return
		}
		touch := o.alloc(o.hosts["UITouch"].cls)
		o.refs[touch] = 1 << 30
		t = &touchState{obj: touch, view: view, loc: pt, prev: pt, start: m.clock(), from: pt}
		m.ui.touch = t
		o.state[touch] = t
		// gesture recognizers on the view and its ancestors
		for v, n := view, 0; v != 0 && n < 100; v, n = o.superview(v), n+1 {
			for _, g := range o.viewOf(v).gestures {
				if gs, ok := o.state[g].(*gesture); ok && gs.enabled {
					gs.start, gs.loc, gs.state, gs.began = pt, pt, 0, m.clock()
					t.gest = append(t.gest, g)
				}
			}
		}
		m.sendTouches(t, "touchesBegan:withEvent:")
		m.gestureStep(t, 0)
	case down && t != nil:
		if pt == t.loc {
			return
		}
		t.prev, t.loc, t.phase, t.moved = t.loc, pt, 1, true
		m.sendTouches(t, "touchesMoved:withEvent:")
		m.gestureStep(t, 1)
	case !down && t != nil:
		t.prev, t.loc, t.phase = t.loc, pt, 3
		m.sendTouches(t, "touchesEnded:withEvent:")
		m.gestureStep(t, 3)
		m.ui.touch = nil
		for _, h := range m.touchEndHooks {
			h(t)
		}
	}
}

func (m *Machine) sendTouches(t *touchState, sel string) {
	o := m.objc
	if m.ui.touchClaimed(t) {
		return
	}
	set := o.newSet([]uint32{t.obj}, false)
	ev := o.alloc(o.hosts["UIEvent"].cls)
	o.state[ev] = set
	o.msgSend(t.view, sel, set, ev)
	o.release(set)
	o.free(ev)
}

func (o *objcRuntime) free(p uint32) { delete(o.state, p); o.m.free(p) }

func (u *uiState) touchClaimed(t *touchState) bool { return u.claimed }

// gestureStep advances the recognizers attached to a touch.
func (m *Machine) gestureStep(t *touchState, phase uint32) {
	o := m.objc
	for _, g := range t.gest {
		gs, ok := o.state[g].(*gesture)
		if !ok || !gs.enabled {
			continue
		}
		gs.loc = t.loc
		dx, dy := t.loc.X-gs.start.X, t.loc.Y-gs.start.Y
		fire := func(state uint32) {
			gs.state = state
			for _, tg := range gs.targets {
				o.msgSend(tg[0], o.selName(tg[1]), g)
			}
		}
		switch gs.kind {
		case "tap":
			if phase == 3 && dx*dx+dy*dy < 100 {
				fire(3)
			}
		case "longpress":
			// phase 4 is a frame passing with the finger still down
			minPress, moveOK := gs.minPress, gs.moveOK
			if minPress == 0 && !gs.pressSet() {
				minPress = 0.5
			}
			if moveOK == 0 {
				moveOK = 10
			}
			held := m.clock()-gs.began >= minPress
			switch {
			case gs.longOn && phase == 3:
				gs.longOn = false
				fire(3)
			case gs.longOn && phase == 1:
				fire(2)
			case !gs.longOn && phase != 3 && held && dx*dx+dy*dy <= moveOK*moveOK && gs.state != 5:
				gs.longOn = true
				fire(1)
			case !gs.longOn && phase == 3 && held && dx*dx+dy*dy <= moveOK*moveOK && gs.state != 5:
				fire(1)
				fire(3)
			case !gs.longOn && phase == 1 && dx*dx+dy*dy > moveOK*moveOK:
				gs.state = 5 // failed
			}
		case "pan":
			switch phase {
			case 1:
				if gs.state == 0 && dx*dx+dy*dy > 25 {
					fire(1)
				} else if gs.state == 1 || gs.state == 2 {
					fire(2)
				}
			case 3:
				if gs.state == 1 || gs.state == 2 {
					fire(3)
				}
			}
		case "swipe":
			if phase == 3 {
				var d uint32
				switch {
				case dx > 50 && abs32(dy) < abs32(dx):
					d = 1
				case dx < -50 && abs32(dy) < abs32(dx):
					d = 2
				case dy < -50:
					d = 4
				case dy > 50:
					d = 8
				}
				if d != 0 && (gs.dir == 0 && d == 1 || gs.dir&d != 0) {
					fire(3)
				}
			}
		}
	}
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

func (u *uiState) deliverEvent(ev uint32) {}

func registerEvents(m *Machine) {
	o := m.objc
	auto := o.autorelease
	touch := o.defineHost("UITouch", "NSObject", 4)
	ev := o.defineHost("UIEvent", "NSObject", 4)
	ts := func(self uint32) *touchState {
		if t, ok := o.state[self].(*touchState); ok {
			return t
		}
		return &touchState{}
	}
	conv := func(m *Machine, p Point, view uint32) Point {
		if view == 0 {
			return p
		}
		return m.screenToLayer(o.layerOf(view), p)
	}
	touch.inst["locationInView:"] = func(m *Machine, self, sel uint32) { m.retPoint(conv(m, ts(self).loc, m.Arg(2))) }
	touch.inst["previousLocationInView:"] = func(m *Machine, self, sel uint32) { m.retPoint(conv(m, ts(self).prev, m.Arg(2))) }
	touch.inst["view"] = func(m *Machine, self, sel uint32) { m.Ret(ts(self).view) }
	touch.inst["window"] = func(m *Machine, self, sel uint32) { m.Ret(o.windowOf(ts(self).view)) }
	touch.inst["phase"] = func(m *Machine, self, sel uint32) { m.Ret(ts(self).phase) }
	touch.inst["tapCount"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	touch.inst["timestamp"] = func(m *Machine, self, sel uint32) { m.RetD(m.clock()) }
	touch.inst["gestureRecognizers"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(ts(self).gest, false))) }
	ev.inst["allTouches"] = func(m *Machine, self, sel uint32) { s, _ := o.state[self].(uint32); m.Ret(s) }
	ev.inst["touchesForView:"] = ev.inst["allTouches"]
	ev.inst["touchesForWindow:"] = ev.inst["allTouches"]
	ev.inst["timestamp"] = func(m *Machine, self, sel uint32) { m.RetD(m.clock()) }
	ev.inst["type"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	ev.inst["subtype"] = func(m *Machine, self, sel uint32) { m.Ret(0) }

	gr := o.defineHost("UIGestureRecognizer", "NSObject", 4)
	kinds := map[string]string{"UITapGestureRecognizer": "tap", "UIPanGestureRecognizer": "pan", "UISwipeGestureRecognizer": "swipe",
		"UIPinchGestureRecognizer": "pinch", "UILongPressGestureRecognizer": "longpress", "UIRotationGestureRecognizer": "rotation"}
	for cls := range kinds {
		o.defineHost(cls, "UIGestureRecognizer", 4)
	}
	gst := func(self uint32) *gesture {
		if g, ok := o.state[self].(*gesture); ok {
			return g
		}
		kind := "tap"
		if h := o.hostOf(self); h != nil {
			if k, ok := kinds[h.name]; ok {
				kind = k
			}
		}
		g := &gesture{kind: kind, enabled: true, taps: 1}
		o.state[self] = g
		return g
	}
	gr.inst["initWithTarget:action:"] = func(m *Machine, self, sel uint32) {
		g := gst(self)
		if m.Arg(2) != 0 {
			g.targets = append(g.targets, [2]uint32{m.Arg(2), m.Arg(3)})
		}
		m.Ret(self)
	}
	gr.inst["init"] = func(m *Machine, self, sel uint32) { gst(self); m.Ret(self) }
	gr.inst["setMinimumPressDuration:"] = func(m *Machine, self, sel uint32) {
		g := gst(self)
		g.minPress, g.pressExplicit = m.ArgD(2), true
	}
	gr.inst["minimumPressDuration"] = func(m *Machine, self, sel uint32) {
		g := gst(self)
		if !g.pressExplicit {
			m.RetD(0.5)
			return
		}
		m.RetD(g.minPress)
	}
	gr.inst["setAllowableMovement:"] = func(m *Machine, self, sel uint32) { gst(self).moveOK = m.ArgF(2) }
	gr.inst["addTarget:action:"] = func(m *Machine, self, sel uint32) {
		g := gst(self)
		g.targets = append(g.targets, [2]uint32{m.Arg(2), m.Arg(3)})
	}
	gr.inst["removeTarget:action:"] = func(m *Machine, self, sel uint32) {
		g := gst(self)
		keep := g.targets[:0]
		for _, t := range g.targets {
			if t[0] != m.Arg(2) && m.Arg(2) != 0 {
				keep = append(keep, t)
			}
		}
		g.targets = keep
	}
	gr.inst["view"] = func(m *Machine, self, sel uint32) { m.Ret(gst(self).view) }
	gr.inst["state"] = func(m *Machine, self, sel uint32) { m.Ret(gst(self).state) }
	gr.inst["setEnabled:"] = func(m *Machine, self, sel uint32) { gst(self).enabled = m.Arg(2)&0xff != 0 }
	gr.inst["isEnabled"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(gst(self).enabled)) }
	gr.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { gst(self).delegate = m.Arg(2) }
	gr.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(gst(self).delegate) }
	gr.inst["setNumberOfTapsRequired:"] = func(m *Machine, self, sel uint32) { gst(self).taps = m.Arg(2) }
	gr.inst["setDirection:"] = func(m *Machine, self, sel uint32) { gst(self).dir = m.Arg(2) }
	gr.inst["direction"] = func(m *Machine, self, sel uint32) { m.Ret(gst(self).dir) }
	for _, s := range []string{"setCancelsTouchesInView:", "setDelaysTouchesBegan:", "setDelaysTouchesEnded:",
		"setNumberOfTouchesRequired:", "setMinimumNumberOfTouches:", "setMaximumNumberOfTouches:",
		"requireGestureRecognizerToFail:", "setScale:", "setRotation:"} {
		gr.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	gr.inst["locationInView:"] = func(m *Machine, self, sel uint32) { m.retPoint(conv(m, gst(self).loc, m.Arg(2))) }
	gr.inst["translationInView:"] = func(m *Machine, self, sel uint32) {
		g := gst(self)
		a, b := conv(m, g.start, m.Arg(2)), conv(m, g.loc, m.Arg(2))
		m.retPoint(Point{b.X - a.X, b.Y - a.Y})
	}
	gr.inst["setTranslation:inView:"] = func(m *Machine, self, sel uint32) {
		g := gst(self)
		g.start = g.loc
	}
	gr.inst["velocityInView:"] = func(m *Machine, self, sel uint32) { m.retPoint(Point{}) }
	gr.inst["numberOfTouches"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	gr.inst["scale"] = func(m *Machine, self, sel uint32) { m.RetF(1) }
	gr.inst["rotation"] = func(m *Machine, self, sel uint32) { m.RetF(0) }

}

// pressSet reports whether the app set a minimum press duration (which
// may be zero).
func (g *gesture) pressSet() bool { return g.minPress < 0 || g.minPress > 0 || g.pressExplicit }
