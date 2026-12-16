package ios

// UIViewController and its common subclasses.

type vcState struct {
	view      uint32
	presented uint32
	presenter uint32
	parent    uint32
	nav       []uint32 // UINavigationController's stack
	title     uint32
	children  []uint32 // addChildViewController:, retained
}

func registerViewControllers(m *Machine) {
	o := m.objc
	auto := o.autorelease
	vc := o.defineHost("UIViewController", "UIResponder", 4)
	nav := o.defineHost("UINavigationController", "UIViewController", 4)
	st := func(self uint32) *vcState {
		if s, ok := o.state[self].(*vcState); ok {
			return s
		}
		s := &vcState{}
		o.state[self] = s
		return s
	}
	// -init is -initWithNibName:nil bundle:nil, sent so a subclass's
	// override of the designated initializer runs
	vc.inst["init"] = func(m *Machine, self, sel uint32) {
		st(self)
		r, _ := o.msgSend(self, "initWithNibName:bundle:", 0, 0)
		m.Ret(r)
	}
	vc.inst["initWithNibName:bundle:"] = func(m *Machine, self, sel uint32) {
		if m.Arg(2) != 0 {
			m.Log("ios: %s wants nib %s (not loaded)", o.className(o.isa(self)), o.str(m.Arg(2)))
		}
		st(self)
		m.Ret(self)
	}
	vc.inst["initWithCoder:"] = func(m *Machine, self, sel uint32) { st(self); m.Ret(self) }
	vc.inst["view"] = func(m *Machine, self, sel uint32) {
		s := st(self)
		if s.view == 0 && !m.loadingView[self] {
			if m.loadingView == nil {
				m.loadingView = map[uint32]bool{}
			}
			m.loadingView[self] = true // -view inside -loadView doesn't load again
			o.msgSend(self, "loadView")
			delete(m.loadingView, self)
			if s.view == 0 {
				w, h := m.screenSize()
				v := o.alloc(o.hosts["UIView"].cls)
				v, _ = o.msgSend(v, "initWithFrame:", f32w(0), f32w(0), f32w(w), f32w(h))
				o.msgSend(self, "setView:", v)
				o.release(v)
			}
			o.msgSend(self, "viewDidLoad")
		}
		m.Ret(s.view)
	}
	vc.inst["isViewLoaded"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(st(self).view != 0)) }
	// asked in viewWillAppear: and friends (Frozen); Hopper's view changes
	// are immediate, never in the middle of a containment move
	for _, s := range []string{"isMovingToParentViewController", "isMovingFromParentViewController", "isBeingPresented", "isBeingDismissed"} {
		vc.inst[s] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	}
	vc.inst["setView:"] = func(m *Machine, self, sel uint32) {
		s := st(self)
		v := m.Arg(2)
		o.retain(v)
		if s.view != 0 {
			o.viewOf(s.view).controller = 0
			o.release(s.view)
		}
		s.view = v
		if v != 0 {
			o.viewOf(v).controller = self
		}
	}
	vc.inst["loadView"] = func(m *Machine, self, sel uint32) {} // see nib.go
	for _, s := range []string{"viewDidLoad", "viewWillAppear:", "viewDidAppear:", "viewWillDisappear:", "viewDidDisappear:",
		"viewDidUnload", "didReceiveMemoryWarning", "viewWillLayoutSubviews", "viewDidLayoutSubviews",
		"willRotateToInterfaceOrientation:duration:", "didRotateFromInterfaceOrientation:",
		"willAnimateRotationToInterfaceOrientation:duration:", "setWantsFullScreenLayout:", "setModalTransitionStyle:",
		"setModalPresentationStyle:", "setHidesBottomBarWhenPushed:", "setContentSizeForViewInPopover:",
		"willMoveToParentViewController:", "didMoveToParentViewController:", "setDefinesPresentationContext:",
		"setProvidesPresentationContextTransitionStyle:", "setEditing:animated:"} {
		vc.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	vc.inst["shouldAutorotateToInterfaceOrientation:"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	vc.inst["shouldAutorotate"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	// asks UIKit to turn to the device's orientation now: Hopper's device
	// does not turn, and the turn of an app started in portrait comes by itself
	vc.class["attemptRotationToDeviceOrientation"] = func(m *Machine, self, sel uint32) {}
	vc.inst["supportedInterfaceOrientations"] = func(m *Machine, self, sel uint32) { m.Ret(30) }
	vc.inst["interfaceOrientation"] = func(m *Machine, self, sel uint32) { m.Ret(m.ui.orientation) }
	vc.inst["title"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).title) }
	vc.inst["setTitle:"] = func(m *Machine, self, sel uint32) {
		s := st(self)
		o.retain(m.Arg(2))
		o.release(s.title)
		s.title = m.Arg(2)
	}
	vc.inst["navigationController"] = func(m *Machine, self, sel uint32) {
		for p, n := self, 0; p != 0 && n < 50; p, n = st(p).parent, n+1 {
			if o.isKind(p, nav.cls) {
				m.Ret(p)
				return
			}
		}
		m.Ret(0)
	}
	vc.inst["parentViewController"] = func(m *Machine, self, sel uint32) {
		s := st(self)
		if s.parent != 0 {
			m.Ret(s.parent)
			return
		}
		m.Ret(s.presenter)
	}
	vc.inst["presentingViewController"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).presenter) }
	vc.inst["modalViewController"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).presented) }
	vc.inst["presentedViewController"] = vc.inst["modalViewController"]
	vc.inst["navigationItem"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	vc.inst["tabBarItem"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	vc.inst["childViewControllers"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray(st(self).children, false)))
	}
	// The parent keeps its children alive, as UIKit's does: apps often
	// release a child right after adding it.
	vc.inst["addChildViewController:"] = func(m *Machine, self, sel uint32) {
		c := m.Arg(2)
		if c == 0 || c == self {
			return
		}
		cs := st(c)
		if cs.parent == self {
			return
		}
		if cs.parent != 0 {
			o.msgSend(c, "removeFromParentViewController")
		}
		o.msgSend(c, "willMoveToParentViewController:", self)
		s := st(self)
		s.children = append(s.children, o.retain(c))
		cs.parent = self
	}
	vc.inst["removeFromParentViewController"] = func(m *Machine, self, sel uint32) {
		s := st(self)
		p := s.parent
		if p == 0 {
			return
		}
		s.parent = 0
		if ps, ok := o.state[p].(*vcState); ok {
			for i, c := range ps.children {
				if c == self {
					ps.children = append(ps.children[:i:i], ps.children[i+1:]...)
					o.msgSend(self, "didMoveToParentViewController:", 0)
					o.release(self)
					return
				}
			}
		}
	}
	present := func(m *Machine, self, other uint32, completion uint32) {
		s := st(self)
		if other == 0 {
			return
		}
		o.retain(other)
		s.presented = other
		st(other).presenter = self
		v, _ := o.msgSend(other, "view")
		win := m.ui.keyWindow
		if win != 0 && v != 0 {
			w, h := m.screenSize()
			o.layoutForOrientation(v, w, h, m.ui.orientation)
			m.vcAppear(other, false)
			o.msgSend(win, "addSubview:", v)
			m.vcAppear(other, true)
		}
		if completion != 0 {
			m.laterBlocks = append(m.laterBlocks, o.copyBlock(completion))
		}
	}
	vc.inst["presentModalViewController:animated:"] = func(m *Machine, self, sel uint32) { present(m, self, m.Arg(2), 0) }
	vc.inst["presentViewController:animated:completion:"] = func(m *Machine, self, sel uint32) { present(m, self, m.Arg(2), m.Arg(4)) }
	dismiss := func(m *Machine, self uint32, completion uint32) {
		s := st(self)
		target := self
		if s.presented == 0 && s.presenter != 0 {
			target = s.presenter
			s = st(target)
		}
		p := s.presented
		if p == 0 {
			return
		}
		s.presented = 0
		st(p).presenter = 0
		if v := st(p).view; v != 0 {
			m.vcDisappear(p, false)
			o.msgSend(v, "removeFromSuperview")
			m.vcDisappear(p, true)
		}
		o.release(p)
		if completion != 0 {
			m.laterBlocks = append(m.laterBlocks, o.copyBlock(completion))
		}
		_ = target
	}
	vc.inst["dismissModalViewControllerAnimated:"] = func(m *Machine, self, sel uint32) { dismiss(m, self, 0) }
	vc.inst["dismissViewControllerAnimated:completion:"] = func(m *Machine, self, sel uint32) { dismiss(m, self, m.Arg(3)) }
	vc.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if s, ok := o.state[self].(*vcState); ok {
			if s.view != 0 {
				o.viewOf(s.view).controller = 0
				o.release(s.view)
			}
			o.release(s.title)
			for _, c := range s.children {
				if cs, ok := o.state[c].(*vcState); ok && cs.parent == self {
					cs.parent = 0
				}
				o.release(c)
			}
		}
		delete(m.appeared, self) // no disappear calls to a freed controller
		delete(o.state, self)
		m.free(self)
	}

	// UINavigationController: a stack of controllers, the top one's view shown
	nav.inst["initWithRootViewController:"] = func(m *Machine, self, sel uint32) {
		s := st(self)
		s.nav = []uint32{o.retain(m.Arg(2))}
		st(m.Arg(2)).parent = self
		m.Ret(self)
	}
	showTop := func(m *Machine, self uint32) {
		s := st(self)
		v, _ := o.msgSend(self, "view")
		for _, sub := range o.subviews(v) {
			o.msgSend(sub, "removeFromSuperview")
		}
		if n := len(s.nav); n > 0 {
			top := s.nav[n-1]
			tv, _ := o.msgSend(top, "view")
			l := o.layerOf(v)
			o.layerOf(tv).setFrame(l.bounds)
			m.vcAppear(top, false)
			o.msgSend(v, "addSubview:", tv)
			m.vcAppear(top, true)
		}
	}
	nav.inst["viewDidLoad"] = func(m *Machine, self, sel uint32) { showTop(m, self) }
	nav.inst["pushViewController:animated:"] = func(m *Machine, self, sel uint32) {
		s := st(self)
		s.nav = append(s.nav, o.retain(m.Arg(2)))
		st(m.Arg(2)).parent = self
		if s.view != 0 {
			showTop(m, self)
		}
	}
	nav.inst["popViewControllerAnimated:"] = func(m *Machine, self, sel uint32) {
		s := st(self)
		if len(s.nav) <= 1 {
			m.Ret(0)
			return
		}
		top := s.nav[len(s.nav)-1]
		s.nav = s.nav[:len(s.nav)-1]
		if s.view != 0 {
			showTop(m, self)
		}
		m.Ret(auto(top))
	}
	nav.inst["popToRootViewControllerAnimated:"] = func(m *Machine, self, sel uint32) {
		s := st(self)
		for len(s.nav) > 1 {
			o.release(s.nav[len(s.nav)-1])
			s.nav = s.nav[:len(s.nav)-1]
		}
		if s.view != 0 {
			showTop(m, self)
		}
		m.Ret(0)
	}
	nav.inst["topViewController"] = func(m *Machine, self, sel uint32) {
		s := st(self)
		if len(s.nav) == 0 {
			m.Ret(0)
			return
		}
		m.Ret(s.nav[len(s.nav)-1])
	}
	nav.inst["visibleViewController"] = nav.inst["topViewController"]
	nav.inst["viewControllers"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(st(self).nav, false))) }
	for _, s := range []string{"setNavigationBarHidden:", "setNavigationBarHidden:animated:", "setToolbarHidden:", "setToolbarHidden:animated:", "setDelegate:"} {
		nav.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	nav.inst["navigationBar"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
}

// vcAppear sends viewWillAppear: (did=false) or viewDidAppear: (did=true)
// once per appearance.
func (m *Machine) vcAppear(vc uint32, did bool) {
	if vc == 0 {
		return
	}
	if m.appeared == nil {
		m.appeared = map[uint32]bool{}
	}
	if m.appeared[vc] {
		return
	}
	if did {
		m.appeared[vc] = true
		m.objc.msgSend(vc, "viewDidAppear:", 0)
		return
	}
	m.objc.msgSend(vc, "viewWillAppear:", 0)
}

func (m *Machine) vcDisappear(vc uint32, did bool) {
	if vc == 0 || !m.appeared[vc] {
		return
	}
	if did {
		delete(m.appeared, vc)
		m.objc.msgSend(vc, "viewDidDisappear:", 0)
		return
	}
	m.objc.msgSend(vc, "viewWillDisappear:", 0)
}

// syncAppearance gives every view controller whose view has come into a
// visible window its appearance calls (and those that left theirs), as
// UIKit does for child controllers in custom containers.
func (m *Machine) syncAppearance() {
	o := m.objc
	seen := map[uint32]bool{}
	var order []uint32
	var walk func(v uint32, depth int)
	walk = func(v uint32, depth int) {
		if v == 0 || depth > 64 {
			return
		}
		vs, ok := o.state[v].(*viewState)
		if !ok || vs.l.hidden {
			return
		}
		if vs.controller != 0 && !seen[vs.controller] {
			seen[vs.controller] = true
			order = append(order, vs.controller)
		}
		for _, s := range vs.l.sublayers {
			if sl := o.layerOf(s); sl.view != 0 {
				walk(sl.view, depth+1)
			}
		}
	}
	for _, w := range m.ui.windows {
		walk(w, 0)
	}
	// iOS 3 apps put a controller's view straight into the window (no
	// rootViewController); UIKit turned that view to the interface
	// orientation if the controller agreed (Toy Story Read Along 1.0,
	// Three20). Done once, as the controller first appears.
	if o := m.ui.orientation; o == 3 || o == 4 {
		for _, w := range m.ui.windows {
			if m.ui.rootVC[w] != 0 {
				continue
			}
			ws, ok := m.objc.state[w].(*viewState)
			if !ok {
				continue
			}
			for _, sub := range ws.l.sublayers {
				v := m.objc.layerOf(sub).view
				vs, ok := m.objc.state[v].(*viewState)
				if !ok || vs.controller == 0 || m.appeared[vs.controller] || vs.l.affine() != identity {
					continue
				}
				if yes, _ := m.objc.msgSend(vs.controller, "shouldAutorotateToInterfaceOrientation:", o); yes&0xff != 0 {
					sw, sh := m.screenSize()
					m.objc.layoutForOrientation(v, sw, sh, o)
				}
			}
		}
	}
	for _, vc := range order {
		if !m.appeared[vc] {
			m.vcAppear(vc, false)
			m.vcAppear(vc, true)
		}
	}
	if m.ui.turnPending && len(order) > 0 && m.frames >= 30 {
		// As UIKit turns an app started in portrait to the landscape the
		// device is held in. Unity (custom autorotation) answers NO to
		// shouldAutorotate, but records the orientation asked about and
		// sets the status bar to it; the rotation calls, a few frames on,
		// then turn its picture. Sent before its player runs, the picture
		// comes out squeezed. Found by trying (Spider-Man): the picture is
		// upright when the question names the other landscape.
		vc := order[0]
		if m.ui.turnAsked == 0 {
			ask := m.ui.orientation
			switch ask {
			case 3:
				ask = 4
			case 4:
				ask = 3
			}
			o.msgSend(vc, "shouldAutorotateToInterfaceOrientation:", ask)
			m.ui.turnAsked = m.frames
		} else if m.frames >= m.ui.turnAsked+5 {
			m.ui.turnPending = false
			o.msgSend(vc, "willRotateToInterfaceOrientation:duration:", m.ui.orientation, 0, 0)
			o.msgSend(vc, "willAnimateRotationToInterfaceOrientation:duration:", m.ui.orientation, 0, 0)
			o.msgSend(vc, "didRotateFromInterfaceOrientation:", 1)
		}
	}
	for vc := range m.appeared {
		if !seen[vc] {
			m.vcDisappear(vc, false)
			m.vcDisappear(vc, true)
		}
	}
}
