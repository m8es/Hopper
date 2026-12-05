package ios

// Touches, gesture recognizers and Core Animation animations.

type gesture struct {
	kind     string // tap, pan, swipe, pinch, longpress, rotation
	view     uint32
	targets  [][2]uint32 // target, selector
	state    uint32
	enabled  bool
	start    Point
	loc      Point
	taps     uint32
	dir      uint32 // swipe direction mask
	delegate uint32
	began    float64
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
			if phase == 3 && m.clock()-gs.began > 0.5 && dx*dx+dy*dy < 100 {
				fire(1)
				fire(3)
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
		"requireGestureRecognizerToFail:", "setMinimumPressDuration:", "setAllowableMovement:", "setScale:", "setRotation:"} {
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

	// ---- Core Animation animations: applied at once ----
	anim := o.defineHost("CAAnimation", "NSObject", 4)
	o.defineHost("CAPropertyAnimation", "CAAnimation", 4)
	basic := o.defineHost("CABasicAnimation", "CAPropertyAnimation", 4)
	o.defineHost("CAKeyframeAnimation", "CAPropertyAnimation", 4)
	o.defineHost("CATransition", "CAAnimation", 4)
	o.defineHost("CAAnimationGroup", "CAAnimation", 4)
	tf := o.defineHost("CAMediaTimingFunction", "NSObject", 4)
	tf.class["functionWithName:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.alloc(tf.cls))) }
	tf.class["functionWithControlPoints::::"] = tf.class["functionWithName:"]
	ct := o.defineHost("CATransaction", "NSObject", 4)
	for _, s := range []string{"begin", "commit", "setDisableActions:", "setAnimationDuration:", "setValue:forKey:",
		"setCompletionBlock:", "flush", "setAnimationTimingFunction:"} {
		ct.class[s] = func(m *Machine, self, sel uint32) {}
	}
	type animState struct {
		props map[string]uint32
	}
	ast := func(self uint32) *animState {
		if a, ok := o.state[self].(*animState); ok {
			return a
		}
		a := &animState{props: map[string]uint32{}}
		o.state[self] = a
		return a
	}
	anim.class["animation"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		ast(p)
		m.Ret(auto(p))
	}
	basic.class["animationWithKeyPath:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		a := ast(p)
		a.props["keyPath"] = o.retain(m.Arg(2))
		m.Ret(auto(p))
	}
	o.hosts["CAKeyframeAnimation"].class["animationWithKeyPath:"] = basic.class["animationWithKeyPath:"]
	for _, k := range []string{"Delegate", "FromValue", "ToValue", "ByValue", "Values", "KeyPath", "Type", "Subtype", "TimingFunction",
		"FillMode", "Animations", "KeyTimes", "Path", "CalculationMode", "TimingFunctions"} {
		key := string(k[0]|0x20) + k[1:]
		anim.inst["set"+k+":"] = func(m *Machine, self, sel uint32) {
			a := ast(self)
			o.retain(m.Arg(2))
			o.release(a.props[key])
			a.props[key] = m.Arg(2)
		}
		anim.inst[key] = func(m *Machine, self, sel uint32) { m.Ret(ast(self).props[key]) }
	}
	for _, s := range []string{"setDuration:", "setRepeatCount:", "setAutoreverses:", "setRemovedOnCompletion:",
		"setBeginTime:", "setCumulative:", "setAdditive:", "setSpeed:", "setTimeOffset:", "setRotationMode:", "setRepeatDuration:"} {
		anim.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	anim.inst["duration"] = func(m *Machine, self, sel uint32) { m.RetD(0.25) }
	anim.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) { m.Ret(o.retain(self)) }
	m.animFinal = func(layerObj, a uint32) {
		st, ok := o.state[a].(*animState)
		if !ok {
			return
		}
		// apply the end value for a few common key paths
		if to := st.props["toValue"]; to != 0 {
			l := o.layerOf(layerObj)
			switch o.str(st.props["keyPath"]) {
			case "opacity":
				l.opacity = float32(o.number(to).float())
			}
		}
		if d := st.props["delegate"]; d != 0 && o.respondsTo(o.isa(d), "animationDidStop:finished:") {
			o.retain(a)
			o.retain(d)
			m.later = append(m.later, delayed{at: m.clock() + 0.25, target: d, sel: "animationDidStop:finished:", arg: a, arg2: 1, nargs: 2})
		}
	}
}

func (m *Machine) addAnimation(layerObj, anim, key uint32) {
	if m.animFinal != nil {
		m.animFinal(layerObj, anim)
	}
}
