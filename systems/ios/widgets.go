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
	image    uint32 // UIImageView image
	anims    uint32 // animation images
	value    float32
	on       bool
	min, max float32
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
	}
	for _, v := range views {
		o.defineHost(v[0], v[1], 4)
	}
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
	iv.inst["setHighlightedImage:"] = func(m *Machine, self, sel uint32) {}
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
	lbl.inst["font"] = func(m *Machine, self, sel uint32) { m.Ret(ctlOf(self).font) }
	lbl.inst["setFont:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		o.retain(m.Arg(2))
		o.release(c.font)
		c.font = m.Arg(2)
	}
	lbl.inst["textColor"] = func(m *Machine, self, sel uint32) { m.Ret(ctlOf(self).color) }
	lbl.inst["setTextColor:"] = func(m *Machine, self, sel uint32) {
		c := ctlOf(self)
		o.retain(m.Arg(2))
		o.release(c.color)
		c.color = m.Arg(2)
	}
	lbl.inst["textAlignment"] = func(m *Machine, self, sel uint32) { m.Ret(ctlOf(self).align) }
	lbl.inst["setTextAlignment:"] = func(m *Machine, self, sel uint32) { ctlOf(self).align = m.Arg(2) }
	for _, s := range []string{"setNumberOfLines:", "setLineBreakMode:", "setAdjustsFontSizeToFitWidth:", "setMinimumFontSize:",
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

	// the accelerometer: flat on a table
	acc := o.hosts["UIAccelerometer"]
	var sharedAcc uint32
	acc.class["sharedAccelerometer"] = func(m *Machine, self, sel uint32) {
		if sharedAcc == 0 {
			sharedAcc = o.alloc(acc.cls)
			o.refs[sharedAcc] = 1 << 30
		}
		m.Ret(sharedAcc)
	}
	acc.inst["setDelegate:"] = func(m *Machine, self, sel uint32) {}
	acc.inst["setUpdateInterval:"] = func(m *Machine, self, sel uint32) {}

	// UIFont: size kept; drawing text comes later
	font := o.hosts["UIFont"]
	type fontState struct {
		name uint32
		size float32
	}
	mkFont := func(name uint32, size float32) uint32 {
		p := o.alloc(font.cls)
		o.retain(name)
		o.state[p] = &fontState{name, size}
		return p
	}
	font.class["fontWithName:size:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(mkFont(m.Arg(2), m.ArgF(3)))) }
	sys := func(m *Machine, self, sel uint32) { m.Ret(auto(mkFont(auto(o.newString("Helvetica")), m.ArgF(2)))) }
	font.class["systemFontOfSize:"] = sys
	font.class["boldSystemFontOfSize:"] = sys
	font.class["italicSystemFontOfSize:"] = sys
	font.class["systemFontSize"] = func(m *Machine, self, sel uint32) { m.RetF(14) }
	font.class["labelFontSize"] = func(m *Machine, self, sel uint32) { m.RetF(17) }
	font.class["buttonFontSize"] = func(m *Machine, self, sel uint32) { m.RetF(18) }
	font.class["familyNames"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(nil, false))) }
	font.class["fontNamesForFamilyName:"] = font.class["familyNames"]
	fs := func(self uint32) *fontState {
		if f, ok := o.state[self].(*fontState); ok {
			return f
		}
		return &fontState{size: 12}
	}
	font.inst["pointSize"] = func(m *Machine, self, sel uint32) { m.RetF(fs(self).size) }
	font.inst["fontName"] = func(m *Machine, self, sel uint32) { m.Ret(fs(self).name) }
	font.inst["familyName"] = font.inst["fontName"]
	font.inst["lineHeight"] = func(m *Machine, self, sel uint32) { m.RetF(fs(self).size * 1.2) }
	font.inst["ascender"] = func(m *Machine, self, sel uint32) { m.RetF(fs(self).size * 0.9) }
	font.inst["descender"] = func(m *Machine, self, sel uint32) { m.RetF(-fs(self).size * 0.25) }
	font.inst["leading"] = font.inst["lineHeight"]
	font.inst["capHeight"] = func(m *Machine, self, sel uint32) { m.RetF(fs(self).size * 0.7) }
	font.inst["xHeight"] = func(m *Machine, self, sel uint32) { m.RetF(fs(self).size * 0.5) }
	font.inst["fontWithSize:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(mkFont(fs(self).name, m.ArgF(2)))) }

	// text measuring (until real fonts): about half the size per character
	str := o.hosts["NSString"]
	measure := func(m *Machine, self, fontObj uint32) (float32, float32) {
		size := fs(fontObj).size
		if size == 0 {
			size = 17
		}
		n := float32(len(o.strU(self)))
		return n * size * 0.5, size * 1.2
	}
	str.inst["sizeWithFont:"] = func(m *Machine, self, sel uint32) { w, h := measure(m, self, m.Arg(2)); m.retSize(w, h) }
	str.inst["sizeWithFont:constrainedToSize:"] = func(m *Machine, self, sel uint32) {
		w, h := measure(m, self, m.Arg(2))
		cw := m.ArgF(3)
		if cw > 0 && w > cw {
			lines := float32(int(w/cw) + 1)
			w, h = cw, h*lines
		}
		m.retSize(w, h)
	}
	str.inst["sizeWithFont:constrainedToSize:lineBreakMode:"] = str.inst["sizeWithFont:constrainedToSize:"]
	str.inst["sizeWithFont:forWidth:lineBreakMode:"] = str.inst["sizeWithFont:"]
	str.inst["sizeWithFont:minFontSize:actualFontSize:forWidth:lineBreakMode:"] = str.inst["sizeWithFont:"]
	for _, s := range []string{"drawAtPoint:withFont:", "drawInRect:withFont:", "drawInRect:withFont:lineBreakMode:",
		"drawInRect:withFont:lineBreakMode:alignment:", "drawAtPoint:forWidth:withFont:lineBreakMode:"} {
		str.inst[s] = func(m *Machine, self, sel uint32) { m.retSize(0, 0) }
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
