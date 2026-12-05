package ios

// UIPageViewController: shows one (or two) child controllers' views; a
// horizontal swipe, or a tap near the left or right edge, asks the data
// source for the next or previous page, as page-curl books expect.

type pageVC struct {
	dataSource, delegate uint32
	vcs                  []uint32
	vertical             bool
	spine                uint32
	doubleSided          bool
}

func init() { extraRegistrations = append(extraRegistrations, registerPageVC) }

func registerPageVC(m *Machine) {
	o := m.objc
	auto := o.autorelease
	pvc := o.defineHost("UIPageViewController", "UIViewController", 4)
	key := func(self uint32) uint32 { return self + 1 }
	st := func(self uint32) *pageVC {
		if p, ok := o.state[key(self)].(*pageVC); ok {
			return p
		}
		p := &pageVC{spine: 1}
		o.state[key(self)] = p
		return p
	}
	var live []uint32 // page controllers that exist
	pvc.inst["initWithTransitionStyle:navigationOrientation:options:"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		p.vertical = m.Arg(3) == 1
		live = append(live, self)
		r, _ := o.msgSend(self, "initWithNibName:bundle:", 0, 0)
		if r == 0 {
			r = self
		}
		m.Ret(r)
	}
	get := func(f func(p *pageVC) uint32) Method {
		return func(m *Machine, self, sel uint32) { m.Ret(f(st(self))) }
	}
	pvc.inst["dataSource"] = get(func(p *pageVC) uint32 { return p.dataSource })
	pvc.inst["delegate"] = get(func(p *pageVC) uint32 { return p.delegate })
	pvc.inst["setDataSource:"] = func(m *Machine, self, sel uint32) { st(self).dataSource = m.Arg(2) }
	pvc.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { st(self).delegate = m.Arg(2) }
	pvc.inst["spineLocation"] = get(func(p *pageVC) uint32 { return p.spine })
	pvc.inst["isDoubleSided"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(st(self).doubleSided)) }
	pvc.inst["setDoubleSided:"] = func(m *Machine, self, sel uint32) { st(self).doubleSided = m.Arg(2)&255 != 0 }
	pvc.inst["navigationOrientation"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(st(self).vertical)) }
	pvc.inst["transitionStyle"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	pvc.inst["viewControllers"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(st(self).vcs, false))) }
	pvc.inst["gestureRecognizers"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(nil, false))) }
	show := func(m *Machine, self uint32, vcs []uint32, forward bool) {
		p := st(self)
		v, _ := o.msgSend(self, "view")
		for _, old := range p.vcs {
			if ov, _ := o.msgSend(old, "view"); ov != 0 {
				o.msgSend(old, "viewWillDisappear:", 0)
				o.msgSend(ov, "removeFromSuperview")
				o.msgSend(old, "viewDidDisappear:", 0)
			}
		}
		prev := p.vcs
		p.vcs = nil
		for _, c := range vcs {
			p.vcs = append(p.vcs, o.retain(c))
		}
		b := o.layerOf(v).bounds
		w := b.W / float32(max(len(vcs), 1))
		for i, c := range vcs {
			cv, _ := o.msgSend(c, "view")
			if cv == 0 {
				continue
			}
			o.layerOf(cv).setFrame(Rect{b.X + float32(i)*w, b.Y, w, b.H})
			o.msgSend(c, "viewWillAppear:", 0)
			o.msgSend(v, "addSubview:", cv)
			o.msgSend(c, "viewDidAppear:", 0)
		}
		for _, c := range prev {
			o.release(c)
		}
		_ = forward
	}
	pvc.inst["setViewControllers:direction:animated:completion:"] = func(m *Machine, self, sel uint32) {
		show(m, self, o.array(m.Arg(2)).items, m.Arg(3) == 0)
		if b := m.Arg(5); b != 0 {
			cb := o.copyBlock(b)
			m.laterBlocks = append(m.laterBlocks, cb)
		}
	}
	// page turning from touches
	turn := func(m *Machine, self uint32, forward bool) {
		p := st(self)
		if p.dataSource == 0 || len(p.vcs) == 0 {
			return
		}
		cur := p.vcs[0]
		sel := "pageViewController:viewControllerBeforeViewController:"
		if forward {
			cur = p.vcs[len(p.vcs)-1]
			sel = "pageViewController:viewControllerAfterViewController:"
		}
		if !o.respondsTo(o.isa(p.dataSource), sel) {
			return
		}
		next, _ := o.msgSend(p.dataSource, sel, self, cur)
		if next == 0 {
			return
		}
		pending := o.newArray([]uint32{next}, false)
		if p.delegate != 0 && o.respondsTo(o.isa(p.delegate), "pageViewController:willTransitionToViewControllers:") {
			o.msgSend(p.delegate, "pageViewController:willTransitionToViewControllers:", self, pending)
		}
		prev := o.newArray(p.vcs, false)
		show(m, self, []uint32{next}, forward)
		if p.delegate != 0 && o.respondsTo(o.isa(p.delegate), "pageViewController:didFinishAnimating:previousViewControllers:transitionCompleted:") {
			o.msgSend(p.delegate, "pageViewController:didFinishAnimating:previousViewControllers:transitionCompleted:", self, 1, prev, 1)
		}
		o.release(pending)
		o.release(prev)
	}
	m.touchEndHooks = append(m.touchEndHooks, func(t *touchState) {
		for _, self := range live {
			if _, ok := o.state[key(self)].(*pageVC); !ok {
				continue
			}
			vs, ok := o.state[self].(*vcState)
			if !ok || vs.view == 0 || o.windowOf(vs.view) == 0 {
				continue
			}
			// the touch must be inside this controller's view
			inside := false
			for v := t.view; v != 0; v = o.superview(v) {
				if v == vs.view {
					inside = true
					break
				}
			}
			if !inside {
				continue
			}
			l := o.layerOf(vs.view)
			a := m.screenToLayer(l, t.from)
			b := m.screenToLayer(l, t.loc)
			dx, dy := b.X-a.X, b.Y-a.Y
			if st(self).vertical {
				dx, dy = dy, dx
			}
			w := l.bounds.W
			if st(self).vertical {
				w = l.bounds.H
			}
			switch {
			case dx < -60 && abs32(dx) > 2*abs32(dy):
				turn(m, self, true)
			case dx > 60 && abs32(dx) > 2*abs32(dy):
				turn(m, self, false)
			case abs32(dx) < 10 && abs32(dy) < 10 && b.X > l.bounds.X+w*0.85:
				turn(m, self, true)
			case abs32(dx) < 10 && abs32(dy) < 10 && b.X < l.bounds.X+w*0.15:
				turn(m, self, false)
			}
			return
		}
	})
}
