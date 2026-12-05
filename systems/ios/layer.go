package ios

import "math"

// Core Animation layers, and the UIKit views built on them.
//
// Every UIView has a CALayer; geometry lives in the layer, as on iOS. A
// view is the layer's delegate. Layers are composited into the screen
// image by render.go.

type layer struct {
	self            uint32 // the CALayer object
	view            uint32 // its UIView, if any
	bounds          Rect
	position        Point
	anchor          Point
	transform       [16]float32 // CATransform3D (only the 2D part is used to draw)
	opacity         float32
	hidden          bool
	clips           bool
	bg              [4]float32 // background color (RGBA, 0..1)
	hasBG           bool
	contents        uint32 // CGImage
	sublayers       []uint32
	super           uint32
	needsDraw       bool
	drawn           *bitmap // what drawRect:/drawInContext: produced
	cornerRad       float32
	borderW         float32
	borderC         [4]float32
	contentsGravity string
	eagl            bool // a CAEAGLLayer: shows an OpenGL renderbuffer
	notOpaque       bool // setOpaque:NO was called: OpenGL output keeps its alpha
	glImage         *bitmap
	name            uint32
	zPos            float32
	contentsRect    Rect
	userInteraction bool
	tag             int32
	contentMode     uint32
	multipleTouch   bool
	exclusiveTouch  bool
}

func ident16() [16]float32 {
	return [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
}

func (l *layer) affine() Affine {
	t := l.transform
	return Affine{A: t[0], B: t[1], C: t[4], D: t[5], TX: t[12], TY: t[13]}
}

func (l *layer) setAffine(a Affine) {
	l.transform = ident16()
	l.transform[0], l.transform[1], l.transform[4], l.transform[5], l.transform[12], l.transform[13] = a.A, a.B, a.C, a.D, a.TX, a.TY
}

// frame derives the frame from bounds, position, anchor and transform.
func (l *layer) frame() Rect {
	w, h := l.bounds.W, l.bounds.H
	t := l.affine()
	pts := []Point{{0, 0}, {w, 0}, {0, h}, {w, h}}
	var r Rect
	for i, p := range pts {
		q := Point{p.X - l.anchor.X*w, p.Y - l.anchor.Y*h}
		q = Affine{A: t.A, B: t.B, C: t.C, D: t.D}.apply(q)
		q.X += l.position.X + t.TX
		q.Y += l.position.Y + t.TY
		if i == 0 {
			r = Rect{q.X, q.Y, 0, 0}
		} else {
			r = r.union(Rect{q.X, q.Y, 0.0001, 0.0001})
			if r.W < 0.001 {
				r.W = 0
			}
		}
	}
	if t == identity {
		return Rect{l.position.X - l.anchor.X*w, l.position.Y - l.anchor.Y*h, w, h}
	}
	return r
}

func (l *layer) setFrame(f Rect) {
	f = f.std()
	l.bounds.W, l.bounds.H = f.W, f.H
	l.position = Point{f.X + l.anchor.X*f.W, f.Y + l.anchor.Y*f.H}
}

func (o *objcRuntime) newLayerState(obj uint32) *layer {
	l := &layer{self: obj, anchor: Point{0.5, 0.5}, transform: ident16(), opacity: 1, userInteraction: true}
	o.state[obj] = l
	return l
}

// layerOf returns a layer's state (for a CALayer) or its view's layer's.
func (o *objcRuntime) layerOf(obj uint32) *layer {
	if l, ok := o.state[obj].(*layer); ok {
		return l
	}
	if v, ok := o.state[obj].(*viewState); ok {
		return v.l
	}
	if obj != 0 && o.isKindName(obj, "UIView") {
		return o.initView(obj).l
	}
	if obj != 0 && o.isKindName(obj, "CALayer") {
		return o.newLayerState(obj)
	}
	return &layer{transform: ident16(), anchor: Point{0.5, 0.5}}
}

type viewState struct {
	l          *layer
	controller uint32 // view controller owning it as its view
	gestures   []uint32
	autoresize uint32
	laidOut    bool // has had a layout pass
	needLayout bool // setNeedsLayout since
}

// initView gives a view object its layer (and state) if it has none.
func (o *objcRuntime) initView(view uint32) *viewState {
	if v, ok := o.state[view].(*viewState); ok {
		return v
	}
	lcls := o.hosts["CALayer"].cls
	if r, _ := o.msgSend(o.isa(view), "layerClass"); r != 0 {
		lcls = r
	}
	lobj := o.alloc(lcls)
	l := o.newLayerState(lobj)
	l.view = view
	if o.isKind(lobj, o.classByName("CAEAGLLayer")) {
		l.eagl = true
	}
	v := &viewState{l: l, autoresize: 0}
	o.state[view] = v
	return v
}

func (o *objcRuntime) viewOf(view uint32) *viewState {
	if v, ok := o.state[view].(*viewState); ok {
		return v
	}
	return o.initView(view)
}

func colorOf(o *objcRuntime, c uint32) ([4]float32, bool) {
	if c == 0 {
		return [4]float32{}, false
	}
	if col, ok := o.state[c].(*uiColor); ok {
		return col.rgba, true
	}
	return [4]float32{}, false
}

type uiColor struct {
	rgba    [4]float32
	pattern uint32 // pattern image
}

func (o *objcRuntime) newColor(r, g, b, a float32) uint32 {
	p := o.alloc(o.hosts["UIColor"].cls)
	o.state[p] = &uiColor{rgba: [4]float32{r, g, b, a}}
	return p
}

func registerLayers(m *Machine) {
	o := m.objc
	auto := o.autorelease
	cal := o.defineHost("CALayer", "NSObject", 4)
	o.defineHost("CAEAGLLayer", "CALayer", 4)
	o.defineHost("CATiledLayer", "CALayer", 4)
	o.defineHost("CATextLayer", "CALayer", 4)
	o.defineHost("CAGradientLayer", "CALayer", 4)
	o.defineHost("CAShapeLayer", "CALayer", 4)
	view := o.defineHost("UIView", "UIResponder", 4)
	win := o.defineHost("UIWindow", "UIView", 4)
	color := o.defineHost("UIColor", "NSObject", 4)

	// ---- CALayer ----
	cal.class["layer"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(self)
		o.newLayerState(p)
		r, _ := o.msgSend(p, "init")
		m.Ret(auto(r))
	}
	cal.inst["init"] = func(m *Machine, self, sel uint32) {
		if _, ok := o.state[self].(*layer); !ok {
			l := o.newLayerState(self)
			l.eagl = o.isKind(self, o.classByName("CAEAGLLayer"))
		}
		m.Ret(self)
	}
	lay := func(self uint32) *layer { return o.layerOf(self) }
	cal.inst["bounds"] = func(m *Machine, self, sel uint32) { m.retRect(lay(self).bounds) }
	cal.inst["setBounds:"] = func(m *Machine, self, sel uint32) { lay(self).bounds = m.argRect(2) }
	cal.inst["frame"] = func(m *Machine, self, sel uint32) { m.retRect(lay(self).frame()) }
	cal.inst["setFrame:"] = func(m *Machine, self, sel uint32) { lay(self).setFrame(m.argRect(2)) }
	cal.inst["position"] = func(m *Machine, self, sel uint32) { m.retPoint(lay(self).position) }
	cal.inst["setPosition:"] = func(m *Machine, self, sel uint32) { lay(self).position = m.argPoint(2) }
	cal.inst["anchorPoint"] = func(m *Machine, self, sel uint32) { m.retPoint(lay(self).anchor) }
	cal.inst["setAnchorPoint:"] = func(m *Machine, self, sel uint32) { lay(self).anchor = m.argPoint(2) }
	cal.inst["zPosition"] = func(m *Machine, self, sel uint32) { m.RetF(lay(self).zPos) }
	cal.inst["setZPosition:"] = func(m *Machine, self, sel uint32) { lay(self).zPos = m.ArgF(2) }
	cal.inst["opacity"] = func(m *Machine, self, sel uint32) { m.RetF(lay(self).opacity) }
	cal.inst["setOpacity:"] = func(m *Machine, self, sel uint32) { lay(self).opacity = m.ArgF(2) }
	cal.inst["isHidden"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(lay(self).hidden)) }
	cal.inst["setHidden:"] = func(m *Machine, self, sel uint32) { lay(self).hidden = m.Arg(2)&0xff != 0 }
	cal.inst["masksToBounds"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(lay(self).clips)) }
	cal.inst["setMasksToBounds:"] = func(m *Machine, self, sel uint32) { lay(self).clips = m.Arg(2)&0xff != 0 }
	cal.inst["transform"] = func(m *Machine, self, sel uint32) { m.retFloats(lay(self).transform[:]...) }
	cal.inst["setTransform:"] = func(m *Machine, self, sel uint32) {
		l := lay(self)
		for i := range l.transform {
			l.transform[i] = m.ArgF(2 + i)
		}
	}
	cal.inst["affineTransform"] = func(m *Machine, self, sel uint32) { m.retAffine(lay(self).affine()) }
	cal.inst["setAffineTransform:"] = func(m *Machine, self, sel uint32) { lay(self).setAffine(m.argAffine(2)) }
	cal.inst["contents"] = func(m *Machine, self, sel uint32) { m.Ret(lay(self).contents) }
	cal.inst["setContents:"] = func(m *Machine, self, sel uint32) {
		l := lay(self)
		o.retain(m.Arg(2))
		o.release(l.contents)
		l.contents = m.Arg(2)
	}
	cal.inst["contentsRect"] = func(m *Machine, self, sel uint32) { m.retRect(lay(self).contentsRect) }
	cal.inst["setContentsRect:"] = func(m *Machine, self, sel uint32) { lay(self).contentsRect = m.argRect(2) }
	cal.inst["setContentsGravity:"] = func(m *Machine, self, sel uint32) { lay(self).contentsGravity = o.str(m.Arg(2)) }
	cal.inst["setContentsScale:"] = func(m *Machine, self, sel uint32) {}
	cal.inst["contentsScale"] = func(m *Machine, self, sel uint32) { m.RetF(1) }
	cal.inst["setBackgroundColor:"] = func(m *Machine, self, sel uint32) {
		// a CGColorRef
		l := lay(self)
		l.bg, l.hasBG = cgColor(o, m.Arg(2))
	}
	cal.inst["setCornerRadius:"] = func(m *Machine, self, sel uint32) { lay(self).cornerRad = m.ArgF(2) }
	cal.inst["cornerRadius"] = func(m *Machine, self, sel uint32) { m.RetF(lay(self).cornerRad) }
	cal.inst["setBorderWidth:"] = func(m *Machine, self, sel uint32) { lay(self).borderW = m.ArgF(2) }
	cal.inst["setBorderColor:"] = func(m *Machine, self, sel uint32) { lay(self).borderC, _ = cgColor(o, m.Arg(2)) }
	for _, s := range []string{"setShadowOpacity:", "setShadowRadius:", "setShadowOffset:", "setShadowColor:", "setShadowPath:",
		"setShouldRasterize:", "setRasterizationScale:", "setEdgeAntialiasingMask:", "setDoubleSided:", "setOpaque:",
		"setNeedsLayout", "layoutIfNeeded", "setSublayerTransform:", "setMinificationFilter:", "setMagnificationFilter:",
		"setDrawableProperties:", "setLevelsOfDetail:", "setLevelsOfDetailBias:", "setTileSize:", "setName:",
		"removeAllAnimations", "setDelegate:", "setMask:", "setStyle:", "setActions:", "setGeometryFlipped:",
		"setFillMode:", "setSpeed:", "setTimeOffset:", "setBeginTime:"} {
		cal.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	cal.inst["setOpaque:"] = func(m *Machine, self, sel uint32) { lay(self).notOpaque = m.Arg(2) == 0 }
	cal.inst["isOpaque"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(!lay(self).notOpaque)) }
	cal.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(lay(self).view) }
	cal.inst["sublayers"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(lay(self).sublayers, false))) }
	cal.inst["superlayer"] = func(m *Machine, self, sel uint32) { m.Ret(lay(self).super) }
	cal.inst["addSublayer:"] = func(m *Machine, self, sel uint32) { o.insertSublayer(self, m.Arg(2), -1) }
	cal.inst["insertSublayer:atIndex:"] = func(m *Machine, self, sel uint32) { o.insertSublayer(self, m.Arg(2), int(int32(m.Arg(3)))) }
	cal.inst["insertSublayer:below:"] = func(m *Machine, self, sel uint32) {
		o.insertSublayer(self, m.Arg(2), indexIn(lay(self).sublayers, m.Arg(3)))
	}
	cal.inst["insertSublayer:above:"] = func(m *Machine, self, sel uint32) {
		i := indexIn(lay(self).sublayers, m.Arg(3))
		if i >= 0 {
			i++
		}
		o.insertSublayer(self, m.Arg(2), i)
	}
	cal.inst["removeFromSuperlayer"] = func(m *Machine, self, sel uint32) { o.removeFromSuperlayer(self) }
	cal.inst["setNeedsDisplay"] = func(m *Machine, self, sel uint32) { lay(self).needsDraw = true }
	cal.inst["setNeedsDisplayInRect:"] = cal.inst["setNeedsDisplay"]
	cal.inst["display"] = func(m *Machine, self, sel uint32) { m.drawLayer(lay(self)) }
	cal.inst["removeAnimationForKey:"] = func(m *Machine, self, sel uint32) {}
	cal.inst["animationForKey:"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	cal.inst["presentationLayer"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	cal.inst["modelLayer"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	cal.inst["renderInContext:"] = func(m *Machine, self, sel uint32) { m.renderLayerInto(lay(self), m.Arg(2)) }
	cal.inst["convertPoint:toLayer:"] = func(m *Machine, self, sel uint32) {
		p := m.layerToScreen(lay(self), m.argPoint(2))
		if to := m.Arg(4); to != 0 {
			p = m.screenToLayer(lay(to), p)
		}
		m.retPoint(p)
	}
	cal.inst["convertPoint:fromLayer:"] = func(m *Machine, self, sel uint32) {
		p := m.argPoint(2)
		if from := m.Arg(4); from != 0 {
			p = m.layerToScreen(lay(from), p)
		}
		m.retPoint(m.screenToLayer(lay(self), p))
	}
	cal.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if l, ok := o.state[self].(*layer); ok {
			for _, s := range l.sublayers {
				if sl, ok := o.state[s].(*layer); ok {
					sl.super = 0
				}
				o.release(s)
			}
			o.release(l.contents)
		}
		delete(o.state, self)
		m.free(self)
	}

	// ---- UIView ----
	view.class["layerClass"] = func(m *Machine, self, sel uint32) { m.Ret(cal.cls) }
	view.class["areAnimationsEnabled"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	for _, s := range []string{"beginAnimations:context:", "setAnimationDuration:", "setAnimationDelegate:",
		"setAnimationCurve:", "setAnimationDelay:", "setAnimationBeginsFromCurrentState:", "setAnimationRepeatCount:",
		"setAnimationRepeatAutoreverses:", "setAnimationTransition:forView:cache:", "setAnimationsEnabled:",
		"setAnimationWillStartSelector:", "setAnimationStartDate:"} {
		view.class[s] = func(m *Machine, self, sel uint32) {}
	}
	view.class["setAnimationDidStopSelector:"] = func(m *Machine, self, sel uint32) { m.ui.animStopSel = m.Arg(2) }
	view.class["setAnimationDelegate:"] = func(m *Machine, self, sel uint32) { m.ui.animDelegate = m.Arg(2) }
	view.class["beginAnimations:context:"] = func(m *Machine, self, sel uint32) {
		m.ui.animDepth++
		if m.ui.animDepth == 1 {
			m.ui.animID, m.ui.animCtx, m.ui.animDelegate, m.ui.animStopSel = m.Arg(2), m.Arg(3), 0, 0
		}
	}
	view.class["commitAnimations"] = func(m *Machine, self, sel uint32) {
		if m.ui.animDepth > 0 {
			m.ui.animDepth--
		}
		// animations finish at once; tell the delegate on the next frame
		if m.ui.animDepth == 0 && m.ui.animDelegate != 0 && m.ui.animStopSel != 0 {
			d, s := m.ui.animDelegate, o.selName(m.ui.animStopSel)
			o.retain(d)
			m.later = append(m.later, delayed{at: m.clock(), target: d, sel: s, arg: m.ui.animID, arg2: 1, arg3: m.ui.animCtx, nargs: 3})
		}
	}
	animBlocks := func(dur, anim, done int) Method {
		return func(m *Machine, self, sel uint32) {
			if anim >= 0 && m.Arg(anim) != 0 {
				o.callBlock(m.Arg(anim))
			}
			if done >= 0 && m.Arg(done) != 0 {
				b := o.copyBlock(m.Arg(done))
				m.laterBlocks = append(m.laterBlocks, b)
			}
		}
	}
	// (duration is a double: two words)
	view.class["animateWithDuration:animations:"] = animBlocks(2, 4, -1)
	view.class["animateWithDuration:animations:completion:"] = animBlocks(2, 4, 5)
	view.class["animateWithDuration:delay:options:animations:completion:"] = animBlocks(2, 7, 8)
	view.class["transitionWithView:duration:options:animations:completion:"] = animBlocks(3, 6, 7)
	view.class["transitionFromView:toView:duration:options:completion:"] = func(m *Machine, self, sel uint32) {
		from, to := m.Arg(2), m.Arg(3)
		if sup := o.superview(from); sup != 0 {
			o.msgSend(sup, "addSubview:", to)
			o.msgSend(from, "removeFromSuperview")
		}
		if b := m.Arg(7); b != 0 {
			m.laterBlocks = append(m.laterBlocks, o.copyBlock(b))
		}
	}
	vinit := func(self uint32, f Rect) {
		v := o.initView(self)
		v.l.setFrame(f)
	}
	view.inst["init"] = func(m *Machine, self, sel uint32) {
		r, _ := o.msgSend(self, "initWithFrame:", 0, 0, 0, 0)
		m.Ret(r)
	}
	view.inst["initWithFrame:"] = func(m *Machine, self, sel uint32) {
		if m.Trace {
			m.Log("ios:   frame %v", m.argRect(2))
		}
		vinit(self, m.argRect(2))
		m.Ret(self)
	}
	view.inst["initWithCoder:"] = func(m *Machine, self, sel uint32) { vinit(self, Rect{}); m.Ret(self) }
	vl := func(self uint32) *layer { return o.viewOf(self).l }
	view.inst["layer"] = func(m *Machine, self, sel uint32) { m.Ret(vl(self).self) }
	view.inst["frame"] = func(m *Machine, self, sel uint32) { m.retRect(vl(self).frame()) }
	view.inst["setFrame:"] = func(m *Machine, self, sel uint32) {
		l := vl(self)
		old := l.bounds
		l.setFrame(m.argRect(2))
		if old.W != l.bounds.W || old.H != l.bounds.H {
			o.resized(self, old)
		}
	}
	view.inst["bounds"] = func(m *Machine, self, sel uint32) { m.retRect(vl(self).bounds) }
	view.inst["setBounds:"] = func(m *Machine, self, sel uint32) {
		l := vl(self)
		old := l.bounds
		l.bounds = m.argRect(2)
		if old.W != l.bounds.W || old.H != l.bounds.H {
			o.resized(self, old)
		}
	}
	view.inst["center"] = func(m *Machine, self, sel uint32) { m.retPoint(vl(self).position) }
	view.inst["setCenter:"] = func(m *Machine, self, sel uint32) { vl(self).position = m.argPoint(2) }
	view.inst["transform"] = func(m *Machine, self, sel uint32) { m.retAffine(vl(self).affine()) }
	view.inst["setTransform:"] = func(m *Machine, self, sel uint32) { vl(self).setAffine(m.argAffine(2)) }
	view.inst["alpha"] = func(m *Machine, self, sel uint32) { m.RetF(vl(self).opacity) }
	view.inst["setAlpha:"] = func(m *Machine, self, sel uint32) { vl(self).opacity = m.ArgF(2) }
	view.inst["isHidden"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(vl(self).hidden)) }
	view.inst["setHidden:"] = func(m *Machine, self, sel uint32) { vl(self).hidden = m.Arg(2)&0xff != 0 }
	view.inst["clipsToBounds"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(vl(self).clips)) }
	view.inst["setClipsToBounds:"] = func(m *Machine, self, sel uint32) { vl(self).clips = m.Arg(2)&0xff != 0 }
	view.inst["tag"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(vl(self).tag)) }
	view.inst["setTag:"] = func(m *Machine, self, sel uint32) { vl(self).tag = int32(m.Arg(2)) }
	view.inst["isUserInteractionEnabled"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(vl(self).userInteraction)) }
	view.inst["setUserInteractionEnabled:"] = func(m *Machine, self, sel uint32) { vl(self).userInteraction = m.Arg(2)&0xff != 0 }
	view.inst["isMultipleTouchEnabled"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(vl(self).multipleTouch)) }
	view.inst["setMultipleTouchEnabled:"] = func(m *Machine, self, sel uint32) { vl(self).multipleTouch = m.Arg(2)&0xff != 0 }
	view.inst["isExclusiveTouch"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(vl(self).exclusiveTouch)) }
	view.inst["setExclusiveTouch:"] = func(m *Machine, self, sel uint32) { vl(self).exclusiveTouch = m.Arg(2)&0xff != 0 }
	view.inst["contentMode"] = func(m *Machine, self, sel uint32) { m.Ret(vl(self).contentMode) }
	view.inst["setContentMode:"] = func(m *Machine, self, sel uint32) { vl(self).contentMode = m.Arg(2) }
	view.inst["backgroundColor"] = func(m *Machine, self, sel uint32) {
		l := vl(self)
		if !l.hasBG {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newColor(l.bg[0], l.bg[1], l.bg[2], l.bg[3])))
	}
	view.inst["setBackgroundColor:"] = func(m *Machine, self, sel uint32) {
		l := vl(self)
		l.bg, l.hasBG = colorOf(o, m.Arg(2))
		if c, ok := o.state[m.Arg(2)].(*uiColor); ok && c.pattern != 0 {
			o.retain(c.pattern)
			l.contents = c.pattern
		}
	}
	for _, s := range []string{"setOpaque:", "setAutoresizesSubviews:", "setContentScaleFactor:", "setClearsContextBeforeDrawing:",
		"setNeedsLayout", "layoutIfNeeded", "setAccessibilityLabel:", "setIsAccessibilityElement:", "setAccessibilityTraits:",
		"setAccessibilityHint:", "setContentStretch:", "setTranslatesAutoresizingMaskIntoConstraints:",
		"setNeedsUpdateConstraints", "setAccessibilityViewIsModal:", "endEditing:"} {
		view.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	view.inst["setOpaque:"] = func(m *Machine, self, sel uint32) { vl(self).notOpaque = m.Arg(2) == 0 }
	view.inst["isOpaque"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(!vl(self).notOpaque)) }
	view.inst["contentScaleFactor"] = func(m *Machine, self, sel uint32) { m.RetF(1) }
	view.inst["autoresizingMask"] = func(m *Machine, self, sel uint32) { m.Ret(o.viewOf(self).autoresize) }
	view.inst["setAutoresizingMask:"] = func(m *Machine, self, sel uint32) { o.viewOf(self).autoresize = m.Arg(2) }
	view.inst["superview"] = func(m *Machine, self, sel uint32) { m.Ret(o.superview(self)) }
	view.inst["subviews"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newArray(o.subviews(self), false))) }
	view.inst["window"] = func(m *Machine, self, sel uint32) {
		for v, n := self, 0; v != 0 && n < 200; v, n = o.superview(v), n+1 {
			if o.isKind(v, win.cls) {
				m.Ret(v)
				return
			}
		}
		m.Ret(0)
	}
	addSub := func(self, sub uint32, idx int) {
		if sub == 0 || sub == self {
			return
		}
		old := o.superview(sub)
		o.retain(sub)
		if old != 0 {
			o.msgSend(sub, "willMoveToSuperview:", self)
			o.removeFromSuperlayer(vl(sub).self)
		} else {
			o.msgSend(sub, "willMoveToSuperview:", self)
		}
		o.insertSublayer(vl(self).self, vl(sub).self, idx)
		o.release(sub)
		o.msgSend(sub, "didMoveToSuperview")
		o.msgSend(self, "didAddSubview:", sub)
		if o.windowOf(self) != 0 {
			o.msgSend(sub, "didMoveToWindow")
		}
	}
	view.inst["addSubview:"] = func(m *Machine, self, sel uint32) { addSub(self, m.Arg(2), -1) }
	view.inst["insertSubview:atIndex:"] = func(m *Machine, self, sel uint32) { addSub(self, m.Arg(2), int(int32(m.Arg(3)))) }
	view.inst["insertSubview:belowSubview:"] = func(m *Machine, self, sel uint32) {
		addSub(self, m.Arg(2), indexIn(vl(self).sublayers, vl(m.Arg(3)).self))
	}
	view.inst["insertSubview:aboveSubview:"] = func(m *Machine, self, sel uint32) {
		i := indexIn(vl(self).sublayers, vl(m.Arg(3)).self)
		if i >= 0 {
			i++
		}
		addSub(self, m.Arg(2), i)
	}
	view.inst["removeFromSuperview"] = func(m *Machine, self, sel uint32) {
		sup := o.superview(self)
		if sup == 0 {
			return
		}
		o.msgSend(sup, "willRemoveSubview:", self)
		o.msgSend(self, "willMoveToSuperview:", 0)
		o.retain(self)
		o.removeFromSuperlayer(vl(self).self)
		o.msgSend(self, "didMoveToSuperview")
		o.autorelease(self)
	}
	view.inst["bringSubviewToFront:"] = func(m *Machine, self, sel uint32) {
		l := vl(self)
		sl := vl(m.Arg(2)).self
		if i := indexIn(l.sublayers, sl); i >= 0 {
			l.sublayers = append(append(l.sublayers[:i:i], l.sublayers[i+1:]...), sl)
		}
	}
	view.inst["sendSubviewToBack:"] = func(m *Machine, self, sel uint32) {
		l := vl(self)
		sl := vl(m.Arg(2)).self
		if i := indexIn(l.sublayers, sl); i >= 0 {
			l.sublayers = append([]uint32{sl}, append(l.sublayers[:i:i], l.sublayers[i+1:]...)...)
		}
	}
	view.inst["exchangeSubviewAtIndex:withSubviewAtIndex:"] = func(m *Machine, self, sel uint32) {
		l := vl(self)
		i, j := int(m.Arg(2)), int(m.Arg(3))
		if i < len(l.sublayers) && j < len(l.sublayers) {
			l.sublayers[i], l.sublayers[j] = l.sublayers[j], l.sublayers[i]
		}
	}
	view.inst["viewWithTag:"] = func(m *Machine, self, sel uint32) { m.Ret(o.viewWithTag(self, int32(m.Arg(2)))) }
	view.inst["isDescendantOfView:"] = func(m *Machine, self, sel uint32) {
		for v, n := self, 0; v != 0 && n < 200; v, n = o.superview(v), n+1 {
			if v == m.Arg(2) {
				m.Ret(1)
				return
			}
		}
		m.Ret(0)
	}
	for _, s := range []string{"willMoveToSuperview:", "didMoveToSuperview", "didAddSubview:", "willRemoveSubview:",
		"didMoveToWindow", "willMoveToWindow:", "layoutSubviews", "drawRect:"} {
		view.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	view.inst["setNeedsDisplay"] = func(m *Machine, self, sel uint32) { vl(self).needsDraw = true }
	view.inst["setNeedsDisplayInRect:"] = view.inst["setNeedsDisplay"]
	view.inst["sizeThatFits:"] = func(m *Machine, self, sel uint32) {
		l := vl(self)
		m.retSize(l.bounds.W, l.bounds.H)
	}
	view.inst["sizeToFit"] = func(m *Machine, self, sel uint32) {}
	view.inst["nextResponder"] = func(m *Machine, self, sel uint32) {
		if vc := o.viewOf(self).controller; vc != 0 {
			m.Ret(vc)
			return
		}
		if sup := o.superview(self); sup != 0 {
			m.Ret(sup)
			return
		}
		m.Ret(m.ui.app)
	}
	view.inst["convertPoint:toView:"] = func(m *Machine, self, sel uint32) {
		p := m.layerToScreen(vl(self), m.argPoint(2))
		if to := m.Arg(4); to != 0 {
			p = m.screenToLayer(vl(to), p)
		}
		m.retPoint(p)
	}
	view.inst["convertPoint:fromView:"] = func(m *Machine, self, sel uint32) {
		p := m.argPoint(2)
		if from := m.Arg(4); from != 0 {
			p = m.layerToScreen(vl(from), p)
		}
		m.retPoint(m.screenToLayer(vl(self), p))
	}
	view.inst["convertRect:toView:"] = func(m *Machine, self, sel uint32) {
		r := m.argRect(2)
		a := m.layerToScreen(vl(self), Point{r.X, r.Y})
		b := m.layerToScreen(vl(self), Point{r.X + r.W, r.Y + r.H})
		if to := m.Arg(6); to != 0 {
			a, b = m.screenToLayer(vl(to), a), m.screenToLayer(vl(to), b)
		}
		m.retRect(Rect{a.X, a.Y, b.X - a.X, b.Y - a.Y}.std())
	}
	view.inst["convertRect:fromView:"] = func(m *Machine, self, sel uint32) {
		r := m.argRect(2)
		a, b := Point{r.X, r.Y}, Point{r.X + r.W, r.Y + r.H}
		if from := m.Arg(6); from != 0 {
			a, b = m.layerToScreen(vl(from), a), m.layerToScreen(vl(from), b)
		}
		a, b = m.screenToLayer(vl(self), a), m.screenToLayer(vl(self), b)
		m.retRect(Rect{a.X, a.Y, b.X - a.X, b.Y - a.Y}.std())
	}
	view.inst["pointInside:withEvent:"] = func(m *Machine, self, sel uint32) {
		l := vl(self)
		m.Ret(b2w(l.bounds.contains(m.argPoint(2))))
	}
	view.inst["hitTest:withEvent:"] = func(m *Machine, self, sel uint32) { m.Ret(m.hitTest(self, m.argPoint(2), m.Arg(4))) }
	view.inst["gestureRecognizers"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newArray(o.viewOf(self).gestures, false)))
	}
	view.inst["addGestureRecognizer:"] = func(m *Machine, self, sel uint32) {
		v := o.viewOf(self)
		v.gestures = append(v.gestures, o.retain(m.Arg(2)))
		if g, ok := o.state[m.Arg(2)].(*gesture); ok {
			g.view = self
		}
	}
	view.inst["removeGestureRecognizer:"] = func(m *Machine, self, sel uint32) {
		v := o.viewOf(self)
		if i := indexIn(v.gestures, m.Arg(2)); i >= 0 {
			v.gestures = append(v.gestures[:i:i], v.gestures[i+1:]...)
			o.release(m.Arg(2))
		}
	}
	view.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if v, ok := o.state[self].(*viewState); ok {
			for _, s := range append([]uint32(nil), v.l.sublayers...) {
				if sl, ok := o.state[s].(*layer); ok && sl.view != 0 {
					o.msgSend(sl.view, "removeFromSuperview")
				}
			}
			for _, g := range v.gestures {
				o.release(g)
			}
			v.l.view = 0
			o.release(v.l.self)
		}
		delete(o.state, self)
		m.free(self)
	}

	// ---- UIWindow ----
	win.inst["makeKeyAndVisible"] = func(m *Machine, self, sel uint32) {
		m.ui.keyWindow = self
		if indexIn(m.ui.windows, self) < 0 {
			m.ui.windows = append(m.ui.windows, o.retain(self))
		}
		vl(self).hidden = false
	}
	win.inst["makeKeyWindow"] = func(m *Machine, self, sel uint32) {
		m.ui.keyWindow = self
		if indexIn(m.ui.windows, self) < 0 {
			m.ui.windows = append(m.ui.windows, o.retain(self))
		}
	}
	win.inst["isKeyWindow"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(m.ui.keyWindow == self)) }
	win.inst["setWindowLevel:"] = func(m *Machine, self, sel uint32) {}
	win.inst["rootViewController"] = func(m *Machine, self, sel uint32) { m.Ret(m.ui.rootVC[self]) }
	win.inst["setRootViewController:"] = func(m *Machine, self, sel uint32) {
		if m.ui.rootVC == nil {
			m.ui.rootVC = map[uint32]uint32{}
		}
		old := m.ui.rootVC[self]
		vc := m.Arg(2)
		o.retain(vc)
		m.ui.rootVC[self] = vc
		if old != 0 {
			if ov, _ := o.msgSend(old, "view"); ov != 0 {
				o.msgSend(ov, "removeFromSuperview")
			}
			o.release(old)
		}
		if vc != 0 {
			v, _ := o.msgSend(vc, "view")
			if v != 0 {
				w, h := m.screenSize()
				o.layoutForOrientation(v, w, h, m.ui.orientation)
				m.vcAppear(vc, false)
				o.msgSend(self, "addSubview:", v)
				m.vcAppear(vc, true)
			}
		}
	}
	win.inst["screen"] = func(m *Machine, self, sel uint32) { s, _ := o.msgSend(o.hosts["UIScreen"].cls, "mainScreen"); m.Ret(s) }
	win.inst["setScreen:"] = func(m *Machine, self, sel uint32) {}
	win.inst["sendEvent:"] = func(m *Machine, self, sel uint32) { m.ui.deliverEvent(m.Arg(2)) }
	win.inst["nextResponder"] = func(m *Machine, self, sel uint32) { m.Ret(m.ui.app) }

	// ---- UIColor ----
	rgb := func(r, g, b, a float32) Method {
		return func(m *Machine, self, sel uint32) { m.Ret(auto(o.newColor(r, g, b, a))) }
	}
	for name, c := range map[string][4]float32{"blackColor": {0, 0, 0, 1}, "whiteColor": {1, 1, 1, 1}, "clearColor": {0, 0, 0, 0},
		"redColor": {1, 0, 0, 1}, "greenColor": {0, 1, 0, 1}, "blueColor": {0, 0, 1, 1}, "grayColor": {.5, .5, .5, 1},
		"lightGrayColor": {2. / 3, 2. / 3, 2. / 3, 1}, "darkGrayColor": {1. / 3, 1. / 3, 1. / 3, 1}, "yellowColor": {1, 1, 0, 1},
		"orangeColor": {1, .5, 0, 1}, "purpleColor": {.5, 0, .5, 1}, "brownColor": {.6, .4, .2, 1}, "cyanColor": {0, 1, 1, 1},
		"magentaColor": {1, 0, 1, 1}, "groupTableViewBackgroundColor": {.85, .87, .9, 1}, "lightTextColor": {1, 1, 1, .6},
		"darkTextColor": {0, 0, 0, 1}, "scrollViewTexturedBackgroundColor": {.4, .4, .45, 1}, "viewFlipsideBackgroundColor": {.12, .12, .14, 1}} {
		color.class[name] = rgb(c[0], c[1], c[2], c[3])
	}
	color.class["colorWithRed:green:blue:alpha:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(o.newColor(m.ArgF(2), m.ArgF(3), m.ArgF(4), m.ArgF(5))))
	}
	color.class["colorWithWhite:alpha:"] = func(m *Machine, self, sel uint32) {
		w := m.ArgF(2)
		m.Ret(auto(o.newColor(w, w, w, m.ArgF(3))))
	}
	color.class["colorWithHue:saturation:brightness:alpha:"] = func(m *Machine, self, sel uint32) {
		r, g, b := hsv(m.ArgF(2), m.ArgF(3), m.ArgF(4))
		m.Ret(auto(o.newColor(r, g, b, m.ArgF(5))))
	}
	color.class["colorWithPatternImage:"] = func(m *Machine, self, sel uint32) {
		p := o.alloc(color.cls)
		img := o.cgImageOf(m.Arg(2))
		o.retain(img)
		o.state[p] = &uiColor{rgba: [4]float32{1, 1, 1, 1}, pattern: img}
		m.Ret(auto(p))
	}
	color.class["colorWithCGColor:"] = func(m *Machine, self, sel uint32) {
		c, _ := cgColor(o, m.Arg(2))
		m.Ret(auto(o.newColor(c[0], c[1], c[2], c[3])))
	}
	color.inst["initWithRed:green:blue:alpha:"] = func(m *Machine, self, sel uint32) {
		o.state[self] = &uiColor{rgba: [4]float32{m.ArgF(2), m.ArgF(3), m.ArgF(4), m.ArgF(5)}}
		m.Ret(self)
	}
	color.inst["initWithWhite:alpha:"] = func(m *Machine, self, sel uint32) {
		w := m.ArgF(2)
		o.state[self] = &uiColor{rgba: [4]float32{w, w, w, m.ArgF(3)}}
		m.Ret(self)
	}
	color.inst["colorWithAlphaComponent:"] = func(m *Machine, self, sel uint32) {
		c, _ := colorOf(o, self)
		m.Ret(auto(o.newColor(c[0], c[1], c[2], m.ArgF(2))))
	}
	color.inst["CGColor"] = func(m *Machine, self, sel uint32) {
		c, _ := colorOf(o, self)
		m.Ret(o.autorelease(m.newCGColor(c)))
	}
	color.inst["set"] = func(m *Machine, self, sel uint32) { m.setCurrentColors(self, true, true) }
	color.inst["setFill"] = func(m *Machine, self, sel uint32) { m.setCurrentColors(self, true, false) }
	color.inst["setStroke"] = func(m *Machine, self, sel uint32) { m.setCurrentColors(self, false, true) }
	color.inst["getRed:green:blue:alpha:"] = func(m *Machine, self, sel uint32) {
		c, _ := colorOf(o, self)
		for i := 0; i < 4; i++ {
			if p := m.Arg(2 + i); p != 0 {
				m.setF32(p, c[i])
			}
		}
		m.Ret(1)
	}
	color.inst["isEqual:"] = func(m *Machine, self, sel uint32) {
		a, _ := colorOf(o, self)
		b, ok := colorOf(o, m.Arg(2))
		m.Ret(b2w(ok && a == b))
	}
	color.inst["copyWithZone:"] = func(m *Machine, self, sel uint32) { m.Ret(o.retain(self)) }

	// display links
	dl := o.defineHost("CADisplayLink", "NSObject", 4)
	dl.class["displayLinkWithTarget:selector:"] = func(m *Machine, self, sel uint32) {
		m.Ret(auto(m.newDisplayLink(m.Arg(2), m.Arg(3))))
	}
	dl.inst["addToRunLoop:forMode:"] = func(m *Machine, self, sel uint32) {
		if indexIn(m.ui.displayLinks, self) < 0 {
			m.ui.displayLinks = append(m.ui.displayLinks, o.retain(self))
		}
	}
	dl.inst["removeFromRunLoop:forMode:"] = func(m *Machine, self, sel uint32) { m.removeDisplayLink(self) }
	dl.inst["invalidate"] = func(m *Machine, self, sel uint32) { m.removeDisplayLink(self) }
	dl.inst["setFrameInterval:"] = func(m *Machine, self, sel uint32) {
		if d, ok := o.state[self].(*displayLink); ok {
			d.interval = max(1, int(m.Arg(2)))
		}
	}
	dl.inst["frameInterval"] = func(m *Machine, self, sel uint32) {
		if d, ok := o.state[self].(*displayLink); ok {
			m.Ret(uint32(d.interval))
		}
	}
	dl.inst["setPaused:"] = func(m *Machine, self, sel uint32) {
		if d, ok := o.state[self].(*displayLink); ok {
			d.paused = m.Arg(2)&0xff != 0
		}
	}
	dl.inst["isPaused"] = func(m *Machine, self, sel uint32) {
		d, ok := o.state[self].(*displayLink)
		m.Ret(b2w(ok && d.paused))
	}
	dl.inst["timestamp"] = func(m *Machine, self, sel uint32) { m.RetD(m.clock()) }
	dl.inst["duration"] = func(m *Machine, self, sel uint32) { m.RetD(1.0 / 60) }
}

type displayLink struct {
	target   uint32
	sel      string
	interval int
	paused   bool
}

func (m *Machine) newDisplayLink(target, sel uint32) uint32 {
	o := m.objc
	p := o.alloc(o.hosts["CADisplayLink"].cls)
	o.retain(target)
	o.state[p] = &displayLink{target: target, sel: o.selName(sel), interval: 1}
	return p
}

func (m *Machine) removeDisplayLink(p uint32) {
	if i := indexIn(m.ui.displayLinks, p); i >= 0 {
		m.ui.displayLinks = append(m.ui.displayLinks[:i:i], m.ui.displayLinks[i+1:]...)
		m.objc.release(p)
	}
}

func (m *Machine) fireDisplayLinks() {
	for _, p := range append([]uint32(nil), m.ui.displayLinks...) {
		if m.Halt != "" {
			return
		}
		d, ok := m.objc.state[p].(*displayLink)
		if !ok || d.paused || m.frames%d.interval != 0 {
			continue
		}
		m.objc.msgSend(d.target, d.sel, p)
	}
	// Completion blocks queued by these (chained animations) run next frame.
	bs := m.laterBlocks
	m.laterBlocks = nil
	for _, b := range bs {
		m.objc.callBlock(b, 1)
		m.objc.release(b)
	}
}

func indexIn(list []uint32, v uint32) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return -1
}

func (o *objcRuntime) insertSublayer(parent, child uint32, idx int) {
	if child == 0 {
		return
	}
	pl, cl := o.layerOf(parent), o.layerOf(child)
	// A superview keeps its subviews alive, as UIKit's does: the layer and
	// the view it belongs to are both held.
	o.retain(child)
	o.retain(cl.view)
	if cl.super != 0 {
		o.removeFromSuperlayer(child)
	}
	if idx < 0 || idx > len(pl.sublayers) {
		pl.sublayers = append(pl.sublayers, child)
	} else {
		pl.sublayers = append(pl.sublayers[:idx], append([]uint32{child}, pl.sublayers[idx:]...)...)
	}
	cl.super = parent
}

func (o *objcRuntime) removeFromSuperlayer(child uint32) {
	cl := o.layerOf(child)
	if cl.super == 0 {
		return
	}
	pl := o.layerOf(cl.super)
	if i := indexIn(pl.sublayers, child); i >= 0 {
		pl.sublayers = append(pl.sublayers[:i:i], pl.sublayers[i+1:]...)
	}
	cl.super = 0
	v := cl.view
	o.release(child)
	o.release(v)
}

func (o *objcRuntime) superview(view uint32) uint32 {
	l := o.layerOf(view)
	if l.super == 0 {
		return 0
	}
	return o.layerOf(l.super).view
}

func (o *objcRuntime) subviews(view uint32) []uint32 {
	var out []uint32
	for _, s := range o.layerOf(view).sublayers {
		if v := o.layerOf(s).view; v != 0 {
			out = append(out, v)
		}
	}
	return out
}

func (o *objcRuntime) windowOf(view uint32) uint32 {
	for v, n := view, 0; v != 0 && n < 200; v, n = o.superview(v), n+1 {
		if o.isKindName(v, "UIWindow") {
			return v
		}
	}
	return 0
}

func (o *objcRuntime) viewWithTag(view uint32, tag int32) uint32 {
	if o.layerOf(view).tag == tag {
		return view
	}
	for _, s := range o.subviews(view) {
		if r := o.viewWithTag(s, tag); r != 0 {
			return r
		}
	}
	return 0
}

// resized applies autoresizing masks to a view's subviews and asks it to
// lay them out.
func (o *objcRuntime) resized(view uint32, old Rect) {
	nb := o.layerOf(view).bounds
	dw, dh := nb.W-old.W, nb.H-old.H
	for _, s := range o.subviews(view) {
		mask := o.viewOf(s).autoresize
		if mask == 0 {
			continue
		}
		l := o.layerOf(s)
		f := l.frame()
		flexes := func(lo, size, hi uint32, d float32, pos, ext *float32) {
			n := float32(0)
			for _, b := range []uint32{lo, size, hi} {
				if mask&b != 0 {
					n++
				}
			}
			if n == 0 {
				return
			}
			share := d / n
			if mask&lo != 0 {
				*pos += share
			}
			if mask&size != 0 {
				*ext += share
			}
		}
		flexes(1, 2, 4, dw, &f.X, &f.W)
		flexes(8, 16, 32, dh, &f.Y, &f.H)
		ob := l.bounds
		l.setFrame(f)
		if ob.W != l.bounds.W || ob.H != l.bounds.H {
			o.resized(s, ob)
		}
	}
	if vs, ok := o.state[view].(*viewState); ok {
		vs.needLayout = true
	}
}

// layoutForOrientation sizes a root view for the interface orientation,
// rotating it as UIKit does for landscape.
func (o *objcRuntime) layoutForOrientation(v uint32, w, h float32, orient uint32) {
	l := o.layerOf(v)
	old := l.bounds
	switch orient {
	case 3, 4: // landscape
		l.bounds = Rect{0, 0, h, w}
		l.position = Point{w / 2, h / 2}
		ang := float64(math.Pi / 2)
		if orient == 4 {
			ang = -ang
		}
		c, s := float32(math.Cos(ang)), float32(math.Sin(ang))
		l.setAffine(Affine{A: c, B: s, C: -s, D: c})
	default:
		l.bounds = Rect{0, 0, w, h}
		l.position = Point{w / 2, h / 2}
		l.setAffine(identity)
	}
	if old.W != l.bounds.W || old.H != l.bounds.H {
		o.resized(v, old)
	}
}

func hsv(h, s, v float32) (float32, float32, float32) {
	if s <= 0 {
		return v, v, v
	}
	hh := math.Mod(float64(h)*6, 6)
	i := int(hh)
	f := float32(hh) - float32(i)
	p, q, t := v*(1-s), v*(1-s*f), v*(1-s*(1-f))
	switch i {
	case 0:
		return v, t, p
	case 1:
		return q, v, p
	case 2:
		return p, v, t
	case 3:
		return p, q, v
	case 4:
		return t, p, v
	}
	return v, p, q
}
