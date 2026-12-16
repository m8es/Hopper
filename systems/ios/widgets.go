package ios

// UIKit's standard views and controls: the class tree, so app subclasses
// inherit UIView, and enough behaviour for the common ones.

func init() { extraRegistrations = append(extraRegistrations, registerWidgets) }

type control struct {
	targets  []ctlTarget
	enabled  bool
	selected bool
	high     bool
	titles   map[uint32]uint32 // state -> NSString
	images   map[uint32]uint32 // state -> UIImage
	bgImages map[uint32]uint32
	text     uint32 // UILabel text
	font     uint32
	color    uint32
	align    uint32
	lines    int  // UILabel numberOfLines (0 = as many as fit)
	lbMode   int  // UILabel lineBreakMode
	linesSet bool // numberOfLines was set (the default is 1)
	// UITextField
	placeholder uint32
	delegate    uint32
	editing     bool
	image       uint32 // UIImageView image
	hlImage     uint32 // UIImageView highlightedImage
	anims       uint32 // animation images
	value       float32
	on          bool
	min, max    float32
}

type ctlTarget struct {
	target, action uint32
	events         uint32
}

func registerWidgets(m *Machine) {
	o := m.objc
	auto := o.autorelease
	views := [][2]string{
		{"UIControl", "UIView"}, {"UIButton", "UIControl"}, {"UILabel", "UIView"}, {"UIImageView", "UIView"},
		{"UIScrollView", "UIView"}, {"UITableView", "UIScrollView"}, {"UITableViewCell", "UIView"},
		{"UITextView", "UIScrollView"}, {"UITextField", "UIControl"}, {"UISlider", "UIControl"}, {"UISwitch", "UIControl"},
		{"UISegmentedControl", "UIControl"}, {"UIPageControl", "UIControl"}, {"UIActivityIndicatorView", "UIView"},
		{"UIProgressView", "UIView"}, {"UIToolbar", "UIView"}, {"UINavigationBar", "UIView"}, {"UITabBar", "UIView"},
		{"UIWebView", "UIView"}, {"UIAlertView", "UIView"}, {"UIActionSheet", "UIView"}, {"UIPickerView", "UIView"},
		{"UISearchBar", "UIView"}, {"UIDatePicker", "UIControl"}, {"MKMapView", "UIView"}, {"MKPinAnnotationView", "UIView"},
		{"UIPopoverController", "NSObject"}, {"UIBarButtonItem", "NSObject"}, {"UINavigationItem", "NSObject"},
		{"UITabBarController", "UIViewController"}, {"UITableViewController", "UIViewController"},
		{"UIImagePickerController", "UINavigationController"}, {"MFMailComposeViewController", "UINavigationController"},
		{"MPMoviePlayerController", "NSObject"}, {"GKLeaderboardViewController", "UINavigationController"},
		{"GKAchievementViewController", "UINavigationController"}, {"ABPeoplePickerNavigationController", "UINavigationController"},
		{"UISearchDisplayController", "NSObject"}, {"UIAccelerometer", "NSObject"}, {"UIPasteboard", "NSObject"},
		{"UIFont", "NSObject"}, {"UIAccessibilityElement", "NSObject"},
		// iOS 3.2's iPad classes: apps of 2010 test for one to know they are
		// on an iPad (Toy Story Read Along 1.0 picks its iPad/ folder so)
		{"UIDocumentInteractionController", "NSObject"}, {"UISplitViewController", "UIViewController"},
	}
	for _, v := range views {
		o.defineHost(v[0], v[1], 4)
	}
	registerBarItems(m)
	registerPopover(m)
	registerTableView(m)
	registerLabelExtras(m)
	// no camera or photo library: apps hide their photo buttons (Brave)
	o.hosts["UIImagePickerController"].class["isSourceTypeAvailable:"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	o.hosts["UIImagePickerController"].class["availableMediaTypesForSourceType:"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	ctl := o.hosts["UIControl"]
	cs := func(self uint32) *control {
		if c, ok := o.state[self].(*control); ok {
			return c
		}
		c := &control{enabled: true, titles: map[uint32]uint32{}, images: map[uint32]uint32{}, bgImages: map[uint32]uint32{}}
		o.state[self] = c
		return c
	}
	// controls keep their own state beside the view's (stored under the
	// layer object, as the view's slot holds the view state)
	ctlOf := func(self uint32) *control {
		l := o.viewOf(self).l
		if c, ok := o.state[l.self+1].(*control); ok {
			return c
		}
		c := cs(l.self + 1)
		return c
	}
	_ = cs
	defer registerTextField(m, ctlOf)
	ctl.inst["addTarget:action:forControlEvents:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		c.targets = append(c.targets, ctlTarget{m.Arg(2), m.Arg(3), m.Arg(4)})
	}
	ctl.inst["removeTarget:action:forControlEvents:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		keep := c.targets[:0]
		for _, t := range c.targets {
			if m.Arg(2) != 0 && t.target != m.Arg(2) || m.Arg(3) != 0 && t.action != m.Arg(3) {
				keep = append(keep, t)
			}
		}
		c.targets = keep
	}
	ctl.inst["allTargets"] = func(m *Machine, self, sel uint32) {
		var ts []uint32
		for _, t := range ctlOf(self).targets {
			ts = append(ts, t.target)
		}
		m.Ret(auto(o.newSet(ts, false)))
	}
	ctl.inst["sendActionsForControlEvents:"] = func(m *Machine, self, sel uint32) { m.sendActions(self, m.Arg(2), 0) }
	ctl.inst["sendAction:to:forEvent:"] = func(m *Machine, self, sel uint32) {
		o.msgSend(m.Arg(3), o.selName(m.Arg(2)), self, m.Arg(4))
	}
	ctl.inst["isEnabled"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(ctlOf(self).enabled)) }
	ctl.inst["setEnabled:"] = func(m *Machine, self, sel uint32) { ctlOf(self).enabled = m.Arg(2)&0xff != 0 }
	ctl.inst["isSelected"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(ctlOf(self).selected)) }
	ctl.inst["setSelected:"] = func(m *Machine, self, sel uint32) { ctlOf(self).selected = m.Arg(2)&0xff != 0 }
	ctl.inst["isHighlighted"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(ctlOf(self).high)) }
	ctl.inst["setHighlighted:"] = func(m *Machine, self, sel uint32) { ctlOf(self).high = m.Arg(2)&0xff != 0 }
	ctl.inst["state"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		st := uint32(0)
		if c.high {
			st |= 1
		}
		if !c.enabled {
			st |= 2
		}
		if c.selected {
			st |= 4
		}
		m.Ret(st)
	}
	for _, s := range []string{"setContentHorizontalAlignment:", "setContentVerticalAlignment:"} {
		ctl.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	ctl.inst["isTracking"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	ctl.inst["isTouchInside"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	// touches: down, then up inside sends the actions
	ctl.inst["touchesBegan:withEvent:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		if !c.enabled {
			return
		}
		c.high = true
		o.msgSend(self, "setNeedsDisplay")
		m.sendActions(self, 1, m.Arg(3)) // UIControlEventTouchDown
	}
	ctl.inst["touchesMoved:withEvent:"] = func(m *Machine, self, sel uint32) {}
	ctl.inst["touchesEnded:withEvent:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		if !c.enabled {
			return
		}
		c.high = false
		o.msgSend(self, "setNeedsDisplay")
		inside := true
		if t := m.ui.touch; t != nil {
			p := m.screenToLayer(o.layerOf(self), t.loc)
			inside = o.layerOf(self).bounds.contains(p)
		}
		if inside {
			m.sendActions(self, 1<<6, m.Arg(3)) // UIControlEventTouchUpInside
		} else {
			m.sendActions(self, 1<<7, m.Arg(3))
		}
	}
	ctl.inst["touchesCancelled:withEvent:"] = func(m *Machine, self, sel uint32) { ctlOf(self).high = false }

	// UIButton: shows its image or background image for the current state
	btn := o.hosts["UIButton"]
	btn.class["buttonWithType:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		p, _ = o.msgSend(p, "initWithFrame:", 0, 0, 0, 0)
		m.Ret(auto(p))
	}
	pick := func(mm map[uint32]uint32, st uint32) uint32 {
		if v := mm[st]; v != 0 {
			return v
		}
		return mm[0]
	}
	refresh := func(self uint32) {
		c := ctlOf(self)
		st := uint32(0)
		if c.high {
			st = 1
		} else if c.selected {
			st = 4
		}
		img := pick(c.images, st)
		if img == 0 {
			img = pick(c.bgImages, st)
		}
		l := o.viewOf(self).l
		cg := uint32(0)
		if img != 0 {
			cg = o.cgImageOf(img)
		}
		if l.contents != cg {
			o.retain(cg)
			o.release(l.contents)
			l.contents = cg
		}
		if pick(c.images, st) != 0 && pick(c.bgImages, st) == 0 {
			l.contentMode = 4 // centered
		}
	}
	setIn := func(field func(c *control) map[uint32]uint32) Method {
		return func(m *Machine, self, sel uint32) {
			c := ctlOf(self)
			mp := field(c)
			o.retain(m.Arg(2))
			o.release(mp[m.Arg(3)])
			mp[m.Arg(3)] = m.Arg(2)
			refresh(self)
		}
	}
	btn.inst["setImage:forState:"] = setIn(func(c *control) map[uint32]uint32 { return c.images })
	btn.inst["setBackgroundImage:forState:"] = setIn(func(c *control) map[uint32]uint32 { return c.bgImages })
	btn.inst["setTitle:forState:"] = setIn(func(c *control) map[uint32]uint32 { return c.titles })
	btn.inst["imageForState:"] = func(m *Machine, self, sel uint32) { m.Ret(pick(ctlOf(self).images, m.Arg(2))) }
	btn.inst["backgroundImageForState:"] = func(m *Machine, self, sel uint32) { m.Ret(pick(ctlOf(self).bgImages, m.Arg(2))) }
	btn.inst["titleForState:"] = func(m *Machine, self, sel uint32) { m.Ret(pick(ctlOf(self).titles, m.Arg(2))) }
	btn.inst["currentImage"] = func(m *Machine, self, sel uint32) { m.Ret(pick(ctlOf(self).images, 0)) }
	btn.inst["currentTitle"] = func(m *Machine, self, sel uint32) { m.Ret(pick(ctlOf(self).titles, 0)) }
	btn.inst["setHighlighted:"] = func(m *Machine, self, sel uint32) { ctlOf(self).high = m.Arg(2)&0xff != 0; refresh(self) }
	btn.inst["setSelected:"] = func(m *Machine, self, sel uint32) { ctlOf(self).selected = m.Arg(2)&0xff != 0; refresh(self) }
	for _, s := range []string{"setTitleColor:forState:", "setTitleShadowColor:forState:", "setAdjustsImageWhenHighlighted:",
		"setShowsTouchWhenHighlighted:", "setReversesTitleShadowWhenHighlighted:", "setContentEdgeInsets:", "setImageEdgeInsets:",
		"setTitleEdgeInsets:", "setAdjustsImageWhenDisabled:", "setAttributedTitle:forState:"} {
		btn.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	btn.inst["titleLabel"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	btn.inst["imageView"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	btn.inst["buttonType"] = func(m *Machine, self, sel uint32) { m.Ret(0) }

	// UIImageView
	iv := o.hosts["UIImageView"]
	setImage := func(self, img uint32) {
		c := ctlOf(self)
		o.retain(img)
		o.release(c.image)
		c.image = img
		if c.high && c.hlImage != 0 {
			return // the highlighted image is showing
		}
		l := o.viewOf(self).l
		cg := uint32(0)
		if img != 0 {
			cg = o.cgImageOf(img)
		}
		o.retain(cg)
		o.release(l.contents)
		l.contents = cg
	}
	iv.inst["initWithImage:"] = func(m *Machine, self, sel uint32) {
		o.initView(self)
		img := m.Arg(2)
		if b := o.imageBitmap(img); b != nil {
			o.viewOf(self).l.setFrame(Rect{0, 0, float32(b.w), float32(b.h)})
		}
		setImage(self, img)
		o.viewOf(self).l.userInteraction = false
		m.Ret(self)
	}
	iv.inst["initWithFrame:"] = func(m *Machine, self, sel uint32) {
		v := o.initView(self)
		v.l.setFrame(m.argRect(2))
		v.l.userInteraction = false
		m.Ret(self)
	}
	iv.inst["image"] = func(m *Machine, self, sel uint32) { m.Ret(ctlOf(self).image) }
	iv.inst["setImage:"] = func(m *Machine, self, sel uint32) { setImage(self, m.Arg(2)) }
	// a highlighted image shows instead of the image while highlighted
	showIV := func(self uint32) {
		c := ctlOf(self)
		img := c.image
		if c.high && c.hlImage != 0 {
			img = c.hlImage
		}
		l := o.viewOf(self).l
		cg := uint32(0)
		if img != 0 {
			cg = o.cgImageOf(img)
		}
		if l.contents != cg {
			o.retain(cg)
			o.release(l.contents)
			l.contents = cg
		}
	}
	iv.inst["setHighlightedImage:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		o.retain(m.Arg(2))
		o.release(c.hlImage)
		c.hlImage = m.Arg(2)
		showIV(self)
	}
	iv.inst["highlightedImage"] = func(m *Machine, self, sel uint32) { m.Ret(ctlOf(self).hlImage) }
	iv.inst["setHighlighted:"] = func(m *Machine, self, sel uint32) { ctlOf(self).high = m.Arg(2)&0xff != 0; showIV(self) }
	iv.inst["isHighlighted"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(ctlOf(self).high)) }
	iv.inst["setAnimationImages:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		o.retain(m.Arg(2))
		o.release(c.anims)
		c.anims = m.Arg(2)
	}
	iv.inst["animationImages"] = func(m *Machine, self, sel uint32) { m.Ret(ctlOf(self).anims) }
	for _, s := range []string{"setAnimationDuration:", "setAnimationRepeatCount:", "startAnimating", "stopAnimating"} {
		iv.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	iv.inst["isAnimating"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	iv.inst["sizeToFit"] = func(m *Machine, self, sel uint32) {
		if b := o.imageBitmap(ctlOf(self).image); b != nil {
			l := o.viewOf(self).l
			l.bounds.W, l.bounds.H = float32(b.w), float32(b.h)
		}
	}

	// UILabel: text drawing comes with fonts; the text is kept
	lbl := o.hosts["UILabel"]
	lbl.inst["text"] = func(m *Machine, self, sel uint32) { m.Ret(ctlOf(self).text) }
	lbl.inst["setText:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		v, _ := o.msgSend(m.Arg(2), "copy")
		o.release(c.text)
		c.text = v
		o.viewOf(self).l.needsDraw = true
	}
	redraw := func(self uint32) { o.viewOf(self).l.needsDraw = true }
	lbl.inst["font"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		if c.font == 0 {
			c.font = o.retain(m.mkFont(auto(o.newString("Helvetica")), 17))
		}
		m.Ret(c.font)
	}
	lbl.inst["setFont:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		o.retain(m.Arg(2))
		o.release(c.font)
		c.font = m.Arg(2)
		redraw(self)
	}
	lbl.inst["textColor"] = func(m *Machine, self, sel uint32) { m.Ret(ctlOf(self).color) }
	lbl.inst["setTextColor:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		o.retain(m.Arg(2))
		o.release(c.color)
		c.color = m.Arg(2)
		redraw(self)
	}
	lbl.inst["textAlignment"] = func(m *Machine, self, sel uint32) { m.Ret(ctlOf(self).align) }
	lbl.inst["setTextAlignment:"] = func(m *Machine, self, sel uint32) { ctlOf(self).align = m.Arg(2); redraw(self) }
	lbl.inst["numberOfLines"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		if !c.linesSet {
			m.Ret(1)
			return
		}
		m.Ret(uint32(c.lines))
	}
	lbl.inst["setNumberOfLines:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		c.lines, c.linesSet = int(m.Arg(2)), true
		redraw(self)
	}
	lbl.inst["lineBreakMode"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(ctlOf(self).lbMode)) }
	lbl.inst["setLineBreakMode:"] = func(m *Machine, self, sel uint32) { ctlOf(self).lbMode = int(m.Arg(2)) + 1; redraw(self) }
	// drawRect: the text in the label's font and colour, centred vertically
	lbl.inst["drawRect:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		cx := m.currentContext()
		if cx == nil || c.text == 0 {
			return
		}
		fc, size := m.fontOf(c.font)
		col := [4]float32{0, 0, 0, 1}
		if c.color != 0 {
			col, _ = colorOf(o, c.color)
		}
		lines := 1
		if c.linesSet {
			lines = c.lines
		}
		mode := breakTail
		if c.lbMode > 0 {
			mode = c.lbMode - 1
		}
		b := o.viewOf(self).l.bounds
		s := string(utf16Runes(o.strU(c.text)))
		_, h := measureText(fc, size, s, b.W, mode, lines)
		if h > b.H {
			h = b.H
		}
		r := Rect{b.X, b.Y + (b.H-h)/2, b.W, b.H}
		drawTextIn(cx, fc, size, s, r, mode, int(c.align), lines, col)
	}
	lbl.inst["textRectForBounds:limitedToNumberOfLines:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		fc, size := m.fontOf(c.font)
		w, h := measureText(fc, size, string(utf16Runes(o.strU(c.text))), m.ArgF(4), breakWord, int(m.Arg(6)))
		m.retFloats(m.ArgF(2), m.ArgF(3), w, h)
	}
	lbl.inst["sizeThatFits:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		fc, size := m.fontOf(c.font)
		lines := 1
		if c.linesSet {
			lines = c.lines
		}
		wd := m.ArgF(2)
		if lines == 1 {
			wd = 0
		}
		m.retSize(measureText(fc, size, string(utf16Runes(o.strU(c.text))), wd, breakWord, lines))
	}
	for _, s := range []string{"setAdjustsFontSizeToFitWidth:", "setMinimumFontSize:",
		"setShadowColor:", "setShadowOffset:", "setHighlightedTextColor:", "setBaselineAdjustment:", "setMinimumScaleFactor:"} {
		lbl.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	lbl.inst["initWithFrame:"] = func(m *Machine, self, sel uint32) {
		v := o.initView(self)
		v.l.setFrame(m.argRect(2))
		v.l.userInteraction = false
		m.Ret(self)
	}

	// UIScrollView: content offset moves the bounds origin
	sv := o.hosts["UIScrollView"]
	sv.inst["contentOffset"] = func(m *Machine, self, sel uint32) {
		b := o.viewOf(self).l.bounds
		m.retPoint(Point{b.X, b.Y})
	}
	setOff := func(self uint32, p Point) {
		l := o.viewOf(self).l
		l.bounds.X, l.bounds.Y = p.X, p.Y
		if d, ok := o.assoc[self][1]; ok && d != 0 && o.respondsTo(o.isa(d), "scrollViewDidScroll:") {
			o.msgSend(d, "scrollViewDidScroll:", self)
		}
	}
	sv.inst["setContentOffset:"] = func(m *Machine, self, sel uint32) { setOff(self, m.argPoint(2)) }
	sv.inst["setContentOffset:animated:"] = sv.inst["setContentOffset:"]
	sv.inst["contentSize"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		m.retSize(c.min, c.max)
	}
	sv.inst["setContentSize:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		c.min, c.max = m.ArgF(2), m.ArgF(3)
	}
	sv.inst["setDelegate:"] = func(m *Machine, self, sel uint32) {
		if o.assoc[self] == nil {
			o.assoc[self] = map[uint32]uint32{}
		}
		o.assoc[self][1] = m.Arg(2)
	}
	sv.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(o.assoc[self][1]) }
	for _, s := range []string{"setPagingEnabled:", "setScrollEnabled:", "setShowsHorizontalScrollIndicator:",
		"setShowsVerticalScrollIndicator:", "setBounces:", "setAlwaysBounceVertical:", "setAlwaysBounceHorizontal:",
		"setMinimumZoomScale:", "setMaximumZoomScale:", "setZoomScale:", "setZoomScale:animated:", "setDecelerationRate:",
		"setDirectionalLockEnabled:", "setScrollsToTop:", "setContentInset:", "setScrollIndicatorInsets:", "flashScrollIndicators",
		"setDelaysContentTouches:", "setCanCancelContentTouches:", "setBouncesZoom:", "scrollRectToVisible:animated:", "setIndicatorStyle:"} {
		sv.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	sv.inst["zoomScale"] = func(m *Machine, self, sel uint32) { m.RetF(1) }
	sv.inst["isDragging"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	sv.inst["isDecelerating"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	sv.inst["isTracking"] = func(m *Machine, self, sel uint32) { m.Ret(0) }

	// the accelerometer: flat on a table unless leaned (SetTilt).
	// Its delegate hears it at the interval asked.
	acc := o.hosts["UIAccelerometer"]
	accel := o.defineHost("UIAcceleration", "NSObject", 4)
	var sharedAcc, accDelegate uint32
	accEvery, accNext := 0.1, 0.0
	acc.class["sharedAccelerometer"] = func(m *Machine, self, sel uint32) {
		if sharedAcc == 0 {
			sharedAcc = o.alloc(acc.cls)
			o.refs[sharedAcc] = 1 << 30
		}
		m.Ret(sharedAcc)
	}
	acc.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(accDelegate) }
	acc.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { accDelegate = m.Arg(2) }
	acc.inst["updateInterval"] = func(m *Machine, self, sel uint32) { m.RetD(accEvery) }
	acc.inst["setUpdateInterval:"] = func(m *Machine, self, sel uint32) {
		accEvery = min(max(m.ArgD(2), 1.0/100), 1)
	}
	type accState struct{ x, y, z, t float64 }
	accVal := func(f func(a *accState) float64) func(m *Machine, self, sel uint32) {
		return func(m *Machine, self, sel uint32) {
			a, _ := o.state[self].(*accState)
			if a == nil {
				a = &accState{}
			}
			m.RetD(f(a))
		}
	}
	accel.inst["x"] = accVal(func(a *accState) float64 { return a.x })
	accel.inst["y"] = accVal(func(a *accState) float64 { return a.y })
	accel.inst["z"] = accVal(func(a *accState) float64 { return a.z })
	accel.inst["timestamp"] = accVal(func(a *accState) float64 { return a.t })
	m.frameHooks = append(m.frameHooks, func(m *Machine) {
		d := accDelegate
		if d == 0 || sharedAcc == 0 || m.clock() < accNext || !o.respondsTo(o.isa(d), "accelerometer:didAccelerate:") {
			return
		}
		accNext = m.clock() + accEvery
		p := o.alloc(accel.cls)
		x, y, z := m.gravity()
		o.state[p] = &accState{x: x, y: y, z: z, t: m.clock()}
		o.msgSend(d, "accelerometer:didAccelerate:", sharedAcc, p)
		o.release(p)
	})

	// UIFont: a face (the app's own font by name, or a stand-in for
	// Apple's) and a size
	font := o.hosts["UIFont"]
	mkFont := func(name uint32, size float32) uint32 {
		p := o.alloc(font.cls)
		o.retain(name)
		o.state[p] = &fontState{name: name, size: size, face: m.faceFor(o.str(name))}
		return p
	}
	m.mkFont = mkFont
	font.class["fontWithName:size:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(mkFont(m.Arg(2), m.ArgF(3)))) }
	sysFont := func(name string) func(m *Machine, self, sel uint32) {
		return func(m *Machine, self, sel uint32) { m.Ret(auto(mkFont(auto(o.newString(name)), m.ArgF(2)))) }
	}
	font.class["systemFontOfSize:"] = sysFont("Helvetica")
	font.class["boldSystemFontOfSize:"] = sysFont("Helvetica-Bold")
	font.class["italicSystemFontOfSize:"] = sysFont("Helvetica-Oblique")
	font.class["systemFontSize"] = func(m *Machine, self, sel uint32) { m.RetF(14) }
	font.class["labelFontSize"] = func(m *Machine, self, sel uint32) { m.RetF(17) }
	font.class["buttonFontSize"] = func(m *Machine, self, sel uint32) { m.RetF(18) }
	font.class["smallSystemFontSize"] = func(m *Machine, self, sel uint32) { m.RetF(12) }
	font.class["familyNames"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(nil, false))) }
	font.class["fontNamesForFamilyName:"] = font.class["familyNames"]
	fs := func(self uint32) *fontState {
		if f, ok := o.state[self].(*fontState); ok {
			return f
		}
		return &fontState{size: 12, face: face{f: builtins()[0]}}
	}
	font.inst["pointSize"] = func(m *Machine, self, sel uint32) { m.RetF(fs(self).size) }
	font.inst["fontName"] = func(m *Machine, self, sel uint32) { m.Ret(fs(self).name) }
	font.inst["familyName"] = font.inst["fontName"]
	font.inst["lineHeight"] = func(m *Machine, self, sel uint32) { f := fs(self); m.RetF(f.face.lineHeight(f.size)) }
	font.inst["ascender"] = func(m *Machine, self, sel uint32) { f := fs(self); m.RetF(f.face.ascender(f.size)) }
	font.inst["descender"] = func(m *Machine, self, sel uint32) { f := fs(self); m.RetF(f.face.descender(f.size)) }
	font.inst["leading"] = font.inst["lineHeight"]
	font.inst["capHeight"] = func(m *Machine, self, sel uint32) { m.RetF(fs(self).size * 0.7) }
	font.inst["xHeight"] = func(m *Machine, self, sel uint32) { m.RetF(fs(self).size * 0.5) }
	font.inst["fontWithSize:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(mkFont(fs(self).name, m.ArgF(2)))) }

	// measuring and drawing strings (NSString UIKit additions)
	str := o.hosts["NSString"]
	text := func(self uint32) string { return string(utf16Runes(o.strU(self))) }
	str.inst["sizeWithFont:"] = func(m *Machine, self, sel uint32) {
		fc, size := m.fontOf(m.Arg(2))
		m.retSize(measureText(fc, size, text(self), 0, breakWord, 0))
	}
	str.inst["sizeWithFont:constrainedToSize:"] = func(m *Machine, self, sel uint32) {
		fc, size := m.fontOf(m.Arg(2))
		w, h := measureText(fc, size, text(self), m.ArgF(3), breakWord, 0)
		if mh := m.ArgF(4); mh > 0 && h > mh {
			lh := fc.lineHeight(size)
			h = float32(int(mh/lh)) * lh
		}
		m.retSize(w, h)
	}
	str.inst["sizeWithFont:constrainedToSize:lineBreakMode:"] = str.inst["sizeWithFont:constrainedToSize:"]
	str.inst["sizeWithFont:forWidth:lineBreakMode:"] = func(m *Machine, self, sel uint32) {
		fc, size := m.fontOf(m.Arg(2))
		w, h := measureText(fc, size, text(self), m.ArgF(3), int(m.Arg(4)), 1)
		m.retSize(min(w, m.ArgF(3)), h)
	}
	str.inst["sizeWithFont:minFontSize:actualFontSize:forWidth:lineBreakMode:"] = func(m *Machine, self, sel uint32) {
		fc, size := m.fontOf(m.Arg(2))
		if p := m.Arg(4); p != 0 {
			m.w32(p, f32w(size))
		}
		w, h := measureText(fc, size, text(self), 0, breakWord, 1)
		m.retSize(min(w, m.ArgF(5)), h)
	}
	ctxColor := func(m *Machine) (*cgContext, [4]float32) {
		c := m.currentContext()
		if c == nil {
			return nil, [4]float32{}
		}
		return c, c.gs.fill
	}
	str.inst["drawAtPoint:withFont:"] = func(m *Machine, self, sel uint32) {
		c, col := ctxColor(m)
		fc, size := m.fontOf(m.Arg(4))
		x, y := m.ArgF(2), m.ArgF(3)
		w, h := measureText(fc, size, text(self), 0, breakWord, 1)
		if c != nil {
			drawTextIn(c, fc, size, text(self), Rect{x, y, 0, 0}, breakWord, alignLeft, 1, col)
		}
		m.retSize(w, h)
	}
	str.inst["drawAtPoint:forWidth:withFont:lineBreakMode:"] = func(m *Machine, self, sel uint32) {
		c, col := ctxColor(m)
		fc, size := m.fontOf(m.Arg(5))
		x, y, wd := m.ArgF(2), m.ArgF(3), m.ArgF(4)
		mode := int(m.Arg(6))
		w, h := measureText(fc, size, text(self), wd, mode, 1)
		if c != nil {
			drawTextIn(c, fc, size, text(self), Rect{x, y, wd, 0}, mode, alignLeft, 1, col)
		}
		m.retSize(min(w, wd), h)
	}
	inRect := func(m *Machine, self uint32, fontArg int, mode, align int) {
		c, col := ctxColor(m)
		fc, size := m.fontOf(m.Arg(fontArg))
		r := Rect{m.ArgF(2), m.ArgF(3), m.ArgF(4), m.ArgF(5)}
		var w, h float32
		if c != nil {
			w, h = drawTextIn(c, fc, size, text(self), r, mode, align, 0, col)
		} else {
			w, h = measureText(fc, size, text(self), r.W, mode, 0)
		}
		m.retSize(w, h)
	}
	str.inst["drawInRect:withFont:"] = func(m *Machine, self, sel uint32) { inRect(m, self, 6, breakWord, alignLeft) }
	str.inst["drawInRect:withFont:lineBreakMode:"] = func(m *Machine, self, sel uint32) {
		inRect(m, self, 6, int(m.Arg(7)), alignLeft)
	}
	str.inst["drawInRect:withFont:lineBreakMode:alignment:"] = func(m *Machine, self, sel uint32) {
		inRect(m, self, 6, int(m.Arg(7)), int(m.Arg(8)))
	}

	// navigation controller extras
	nav := o.hosts["UINavigationController"]
	nav.inst["setViewControllers:animated:"] = func(m *Machine, self, sel uint32) {
		items := o.array(m.Arg(2)).items
		if len(items) == 0 {
			return
		}
		for _, it := range items {
			o.msgSend(self, "pushViewController:animated:", it, 0)
		}
	}
	nav.inst["setViewControllers:"] = nav.inst["setViewControllers:animated:"]
	// enumerators are fast-enumerable too
	en := o.hosts["NSEnumerator"]
	if en == nil {
		o.newEnumerator(nil)
		en = o.hosts["NSEnumerator"]
	}
	en.inst["countByEnumeratingWithState:objects:count:"] = func(m *Machine, self, sel uint32) {
		e, _ := o.state[self].(*nsEnum)
		st, buf, n := m.Arg(2), m.Arg(3), m.Arg(4)
		if m.r32(st) == 0 {
			m.w32(st+8, st+12)
			m.w32(st, 1)
		}
		cnt := uint32(0)
		for e != nil && cnt < n && e.pos < len(e.items) {
			m.w32(buf+4*cnt, e.items[e.pos])
			e.pos++
			cnt++
		}
		m.w32(st+4, buf)
		m.Ret(cnt)
	}
	md := o.hosts["NSMutableDictionary"]
	md.inst["removeObjectsForKeys:"] = func(m *Machine, self, sel uint32) {
		for _, k := range o.array(m.Arg(2)).items {
			o.dictRemove(o.dict(self), k)
		}
	}
}

// sendActions sends a control's actions for events matching mask.
func (m *Machine) sendActions(view, mask, event uint32) {
	o := m.objc
	l := o.viewOf(view).l
	c, ok := o.state[l.self+1].(*control)
	if !ok {
		return
	}
	for _, t := range append([]ctlTarget(nil), c.targets...) {
		if t.events&mask == 0 {
			continue
		}
		target := t.target
		if target == 0 {
			// nil target: the first responder chain; try the view's controllers
			for v := view; v != 0; v = o.superview(v) {
				if vc := o.viewOf(v).controller; vc != 0 && o.respondsTo(o.isa(vc), o.selName(t.action)) {
					target = vc
					break
				}
			}
			if target == 0 {
				continue
			}
		}
		o.msgSend(target, o.selName(t.action), view, event)
	}
}

// barItem is a UIBarButtonItem's state. Hopper draws no bars, so items only
// keep what they were given, for the app to read back.
type barItem struct{ target, action, view, title uint32 }

// barItems is a UIToolbar's items, kept the same way.
type barItems struct{ items uint32 }

func registerBarItems(m *Machine) {
	o := m.objc
	bbi := o.hosts["UIBarButtonItem"]
	st := func(self uint32) *barItem {
		if b, ok := o.state[self].(*barItem); ok {
			return b
		}
		b := &barItem{}
		o.state[self] = b
		return b
	}
	keep := func(p *uint32, v uint32) { o.retain(v); o.release(*p); *p = v }
	// initWithBarButtonSystemItem:target:action: and the style forms give
	// target and action as their last two arguments
	withTarget := func(ti, ai int) Method {
		return func(m *Machine, self, sel uint32) {
			b := st(self)
			b.target, b.action = m.Arg(ti), m.Arg(ai)
			m.Ret(self)
		}
	}
	bbi.inst["initWithBarButtonSystemItem:target:action:"] = withTarget(3, 4)
	bbi.inst["initWithImage:style:target:action:"] = withTarget(4, 5)
	bbi.inst["initWithTitle:style:target:action:"] = func(m *Machine, self, sel uint32) {
		b := st(self)
		keep(&b.title, m.Arg(2))
		b.target, b.action = m.Arg(4), m.Arg(5)
		m.Ret(self)
	}
	bbi.inst["initWithCustomView:"] = func(m *Machine, self, sel uint32) { keep(&st(self).view, m.Arg(2)); m.Ret(self) }
	bbi.inst["customView"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).view) }
	bbi.inst["setCustomView:"] = func(m *Machine, self, sel uint32) { keep(&st(self).view, m.Arg(2)) }
	bbi.inst["target"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).target) }
	bbi.inst["action"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).action) }
	bbi.inst["setTarget:"] = func(m *Machine, self, sel uint32) { st(self).target = m.Arg(2) }
	bbi.inst["setAction:"] = func(m *Machine, self, sel uint32) { st(self).action = m.Arg(2) }
	bbi.inst["title"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).title) }
	bbi.inst["setTitle:"] = func(m *Machine, self, sel uint32) { keep(&st(self).title, m.Arg(2)) }
	for _, s := range []string{"setEnabled:", "setStyle:", "setWidth:", "setTintColor:", "setImage:"} {
		bbi.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	// text views are not drawn yet; their font is accepted
	o.hosts["UITextView"].inst["setFont:"] = func(m *Machine, self, sel uint32) {}
	tb := o.hosts["UIToolbar"]
	setItems := func(m *Machine, self, sel uint32) {
		b, _ := o.state[self+2].(*barItems) // beside the view's and the control's slots
		if b == nil {
			b = &barItems{}
			o.state[self+2] = b
		}
		keep(&b.items, m.Arg(2))
	}
	tb.inst["setItems:"] = setItems
	tb.inst["setItems:animated:"] = setItems
	tb.inst["items"] = func(m *Machine, self, sel uint32) {
		if b, ok := o.state[self+2].(*barItems); ok {
			m.Ret(b.items)
			return
		}
		m.Ret(0)
	}
	for _, s := range []string{"setBarStyle:", "setTintColor:", "setTranslucent:"} {
		tb.inst[s] = func(m *Machine, self, sel uint32) {}
	}
}
