package ios

// Layout: views get -layoutSubviews (and their controllers
// -viewWillLayoutSubviews / -viewDidLayoutSubviews) when they first appear
// in a window, after -setNeedsLayout and after their size changes; the pass
// runs each frame before drawing, or at once for -layoutIfNeeded.

func init() { extraRegistrations = append(extraRegistrations, registerLayout) }

func registerLayout(m *Machine) {
	o := m.objc
	view := o.hosts["UIView"]
	view.inst["setNeedsLayout"] = func(m *Machine, self, sel uint32) {
		if vs, ok := o.state[self].(*viewState); ok {
			vs.needLayout = true
		}
	}
	view.inst["layoutIfNeeded"] = func(m *Machine, self, sel uint32) { m.layoutView(self, 0) }
	o.hosts["CALayer"].inst["setNeedsLayout"] = func(m *Machine, self, sel uint32) {
		if l := o.layerOf(self); l.view != 0 {
			if vs, ok := o.state[l.view].(*viewState); ok {
				vs.needLayout = true
			}
		}
	}
	o.hosts["CALayer"].inst["layoutIfNeeded"] = func(m *Machine, self, sel uint32) {
		if l := o.layerOf(self); l.view != 0 {
			m.layoutView(l.view, 0)
		}
	}
	vc := o.hosts["UIViewController"]
	vc.inst["viewWillLayoutSubviews"] = func(m *Machine, self, sel uint32) {}
	vc.inst["viewDidLayoutSubviews"] = func(m *Machine, self, sel uint32) {}
}

// layoutView lays out a view if it needs it, then its subviews.
func (m *Machine) layoutView(v uint32, depth int) {
	o := m.objc
	if v == 0 || depth > 64 || m.Halt != "" {
		return
	}
	vs, ok := o.state[v].(*viewState)
	if !ok {
		return
	}
	if !vs.laidOut || vs.needLayout {
		vs.laidOut, vs.needLayout = true, false
		if vs.controller != 0 {
			o.msgSend(vs.controller, "viewWillLayoutSubviews")
		}
		o.msgSend(v, "layoutSubviews")
		if vs.controller != 0 {
			o.msgSend(vs.controller, "viewDidLayoutSubviews")
		}
	}
	for _, s := range append([]uint32(nil), vs.l.sublayers...) {
		if sl := o.layerOf(s); sl.view != 0 {
			m.layoutView(sl.view, depth+1)
		}
	}
}

// layoutPass lays out every window.
func (m *Machine) layoutPass() {
	for _, w := range append([]uint32(nil), m.ui.windows...) {
		m.layoutView(w, 0)
	}
}
