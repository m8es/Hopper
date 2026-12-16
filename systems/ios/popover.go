package ios

import "math"

// UIPopoverController (iOS 3.2 to 8, iPad): a view controller's view shown
// in a box beside the rectangle or bar button it points at. Hopper shows
// the content view at that place on the key window, without the arrow and
// border; it stays until the app dismisses it (a tap outside, which on an
// iPad would close it, is passed to what is under it).

type popover struct {
	content  uint32 // the content view controller (retained)
	delegate uint32
	size     [2]float32
	visible  bool
}


// registerPopover is called by registerWidgets, which defines the class.
func registerPopover(m *Machine) {
	o := m.objc
	pc := o.hosts["UIPopoverController"]
	vcCls := o.hosts["UIViewController"]
	if pc == nil || vcCls == nil {
		return
	}
	st := func(self uint32) *popover {
		if p, ok := o.state[self].(*popover); ok {
			return p
		}
		p := &popover{size: [2]float32{320, 480}}
		o.state[self] = p
		return p
	}
	// a view controller's size in a popover (iOS 3.2's name, then iOS 7's)
	sizes := map[uint32][2]float32{}
	setSize := func(m *Machine, self, sel uint32) { sizes[self] = [2]float32{m.ArgF(2), m.ArgF(3)} }
	getSize := func(m *Machine, self, sel uint32) {
		s := sizes[self]
		m.retFloats(s[0], s[1])
	}
	vcCls.inst["setContentSizeForViewInPopover:"] = setSize
	vcCls.inst["contentSizeForViewInPopover"] = getSize
	vcCls.inst["setPreferredContentSize:"] = setSize
	vcCls.inst["preferredContentSize"] = getSize

	setContent := func(m *Machine, self, vc uint32) {
		p := st(self)
		if vc == p.content {
			return
		}
		o.retain(vc)
		if p.content != 0 {
			o.release(p.content)
		}
		p.content = vc
	}
	pc.inst["initWithContentViewController:"] = func(m *Machine, self, sel uint32) {
		setContent(m, self, m.Arg(2))
		m.Ret(self)
	}
	pc.inst["contentViewController"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).content) }
	pc.inst["setContentViewController:"] = func(m *Machine, self, sel uint32) { setContent(m, self, m.Arg(2)) }
	pc.inst["setContentViewController:animated:"] = pc.inst["setContentViewController:"]
	pc.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).delegate) }
	pc.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { st(self).delegate = m.Arg(2) }
	pc.inst["popoverContentSize"] = func(m *Machine, self, sel uint32) {
		s := st(self).size
		m.retFloats(s[0], s[1])
	}
	pc.inst["setPopoverContentSize:"] = func(m *Machine, self, sel uint32) {
		if w, h := m.ArgF(2), m.ArgF(3); w > 0 && h > 0 {
			st(self).size = [2]float32{w, h}
		}
	}
	pc.inst["setPopoverContentSize:animated:"] = pc.inst["setPopoverContentSize:"]
	pc.inst["isPopoverVisible"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(st(self).visible)) }
	pc.inst["popoverArrowDirection"] = func(m *Machine, self, sel uint32) { m.Ret(1) } // up
	pc.inst["passthroughViews"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	pc.inst["setPassthroughViews:"] = func(m *Machine, self, sel uint32) {}

	// present shows the content next to the screen rectangle src, on the
	// window's root view (whose bounds are the interface's, turned for
	// landscape), else on the window.
	present := func(m *Machine, self uint32, src Rect) {
		p := st(self)
		win := m.ui.keyWindow
		if p.content == 0 || win == 0 {
			return
		}
		v, _ := o.msgSend(p.content, "view")
		if v == 0 {
			return
		}
		host := win
		if rvc, _ := o.msgSend(win, "rootViewController"); rvc != 0 {
			if rv, _ := o.msgSend(rvc, "view"); rv != 0 && rv != v {
				host = rv
			}
		} else if ws, ok := o.state[win].(*viewState); ok {
			// no root controller (iOS 3.2 apps): the top view the window
			// holds turned for landscape, if there is one
			for i := len(ws.l.sublayers) - 1; i >= 0; i-- {
				l := o.layerOf(ws.l.sublayers[i])
				if l.view != 0 && l.view != v && l.affine() != identity {
					host = l.view
					break
				}
			}
		}
		hl := o.viewOf(host).l
		a := m.screenToLayer(hl, Point{src.X, src.Y})
		b := m.screenToLayer(hl, Point{src.X + src.W, src.Y + src.H})
		src = Rect{a.X, a.Y, b.X - a.X, b.Y - a.Y}.std()
		sw, sh := hl.bounds.W, hl.bounds.H
		w, h := p.size[0], p.size[1]
		if s, ok := sizes[p.content]; ok && s[0] > 0 && s[1] > 0 {
			w, h = s[0], s[1]
		}
		w, h = min(w, sw), min(h, sh)
		x := min(max(src.X+src.W/2-w/2, 0), sw-w)
		y := src.Y + src.H + 4 // below, else above, else over it
		if y+h > sh {
			if y = src.Y - h - 4; y < 0 {
				y = max(min(src.Y, sh-h), 0)
			}
		}
		f := math.Float32bits
		o.msgSend(v, "setFrame:", f(x), f(y), f(w), f(h))
		if p.visible {
			return
		}
		p.visible = true
		o.retain(self) // shown, it keeps itself, as UIKit does
		m.vcAppear(p.content, false)
		o.msgSend(host, "addSubview:", v)
		m.vcAppear(p.content, true)
	}
	pc.inst["presentPopoverFromRect:inView:permittedArrowDirections:animated:"] = func(m *Machine, self, sel uint32) {
		r := m.argRect(2)
		if in := m.Arg(6); in != 0 {
			l := o.viewOf(in).l
			a := m.layerToScreen(l, Point{r.X, r.Y})
			b := m.layerToScreen(l, Point{r.X + r.W, r.Y + r.H})
			r = Rect{a.X, a.Y, b.X - a.X, b.Y - a.Y}.std()
		}
		present(m, self, r)
	}
	pc.inst["presentPopoverFromBarButtonItem:permittedArrowDirections:animated:"] = func(m *Machine, self, sel uint32) {
		// (where the item sits isn't known here: below the screen's top
		// middle, which present turns into the interface's)
		sw, _ := m.screenSize()
		present(m, self, Rect{sw / 2, 0, 0, 44})
	}
	pc.inst["dismissPopoverAnimated:"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		if !p.visible {
			return
		}
		p.visible = false
		if v, _ := o.msgSend(p.content, "view"); v != 0 {
			m.vcDisappear(p.content, false)
			o.msgSend(v, "removeFromSuperview")
			m.vcDisappear(p.content, true)
		}
		o.release(self)
	}
}
