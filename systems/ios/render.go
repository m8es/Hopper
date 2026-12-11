package ios

import (
	"math"
	"strings"
)

// UIImage, UIGraphics, drawing views and compositing the layer tree into
// the screen image.

type uiImage struct {
	cg    uint32 // CGImage
	scale float32
}

func (o *objcRuntime) newUIImage(cg uint32) uint32 {
	p := o.alloc(o.hosts["UIImage"].cls)
	o.state[p] = &uiImage{cg: cg, scale: 1}
	return p
}

// imageCache keeps decoded bundle images (apps load the same ones often).
type imageCacheEntry struct{ cg uint32 }

func (m *Machine) loadImageFile(p string) uint32 {
	if m.imageCache == nil {
		m.imageCache = map[string]uint32{}
	}
	if cg, ok := m.imageCache[p]; ok {
		return cg
	}
	b, err := m.readGuestFile(p)
	if err != nil {
		return 0
	}
	bm, err := decodeImage(b)
	if err != nil {
		if m.Trace {
			m.Log("ios: %s: %v", p, err)
		}
		return 0
	}
	cg := m.newCGImage(bm)
	m.objc.refs[cg] = 1 << 30
	m.imageCache[p] = cg
	return cg
}

// findImage resolves imageNamed: names (with or without extension, @2x,
// ~ipad variants) inside the bundle.
func (m *Machine) findImage(name string) string {
	base := m.bundlePath() + "/"
	if strings.HasPrefix(name, "/") {
		base = ""
	}
	ext := ""
	if i := strings.LastIndexByte(name, '.'); i > strings.LastIndexByte(name, '/') {
		name, ext = name[:i], name[i:]
	}
	exts := []string{ext}
	if ext == "" {
		exts = []string{".png", ".jpg", ".jpeg", ".gif"}
	}
	for _, e := range exts {
		for _, v := range []string{"~ipad", "", "@2x~ipad", "@2x", "~iphone"} {
			p := base + name + v + e
			if ok, dir, _, _ := m.stat(p); ok && !dir {
				return p
			}
		}
	}
	return ""
}

func (m *Machine) setCurrentColors(color uint32, fill, stroke bool) {
	c := m.currentContext()
	if c == nil {
		return
	}
	col, _ := colorOf(m.objc, color)
	if fill {
		c.gs.fill = col
	}
	if stroke {
		c.gs.stroke = col
	}
}

func (m *Machine) currentContext() *cgContext {
	if n := len(m.ctxStack); n > 0 {
		return m.objc.ctx(m.ctxStack[n-1])
	}
	return nil
}

func registerImages(m *Machine) {
	o := m.objc
	auto := o.autorelease
	img := o.defineHost("UIImage", "NSObject", 4)
	img.class["imageNamed:"] = func(m *Machine, self, sel uint32) {
		p := m.findImage(o.str(m.Arg(2)))
		if p == "" {
			m.Ret(0)
			return
		}
		cg := m.loadImageFile(p)
		if cg == 0 {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newUIImage(cg)))
	}
	fromFile := func(m *Machine, path string) uint32 {
		cg := m.loadImageFile(path)
		if cg == 0 {
			return 0
		}
		return o.newUIImage(cg)
	}
	img.class["imageWithContentsOfFile:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(fromFile(m, o.str(m.Arg(2))))) }
	img.class["imageWithCGImage:"] = func(m *Machine, self, sel uint32) { m.Ret(auto(o.newUIImage(o.retain(m.Arg(2))))) }
	img.class["imageWithCGImage:scale:orientation:"] = img.class["imageWithCGImage:"]
	img.class["imageWithData:"] = func(m *Machine, self, sel uint32) {
		bm, err := decodeImage(o.dataBytes(m.Arg(2)))
		if err != nil {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newUIImage(m.newCGImage(bm))))
	}
	img.inst["initWithContentsOfFile:"] = func(m *Machine, self, sel uint32) {
		cg := m.loadImageFile(o.str(m.Arg(2)))
		if cg == 0 {
			m.free(self)
			m.Ret(0)
			return
		}
		o.state[self] = &uiImage{cg: cg, scale: 1}
		m.Ret(self)
	}
	img.inst["initWithCGImage:"] = func(m *Machine, self, sel uint32) {
		o.state[self] = &uiImage{cg: o.retain(m.Arg(2)), scale: 1}
		m.Ret(self)
	}
	img.inst["initWithData:"] = func(m *Machine, self, sel uint32) {
		bm, err := decodeImage(o.dataBytes(m.Arg(2)))
		if err != nil {
			m.free(self)
			m.Ret(0)
			return
		}
		o.state[self] = &uiImage{cg: m.newCGImage(bm), scale: 1}
		m.Ret(self)
	}
	img.inst["CGImage"] = func(m *Machine, self, sel uint32) { m.Ret(o.cgImageOf(self)) }
	img.inst["size"] = func(m *Machine, self, sel uint32) {
		if b := o.imageBitmap(self); b != nil {
			m.retSize(float32(b.w), float32(b.h))
			return
		}
		m.retSize(0, 0)
	}
	img.inst["scale"] = func(m *Machine, self, sel uint32) { m.RetF(1) }
	img.inst["imageOrientation"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	img.inst["stretchableImageWithLeftCapWidth:topCapHeight:"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	img.inst["resizableImageWithCapInsets:"] = func(m *Machine, self, sel uint32) { m.Ret(self) }
	draw := func(m *Machine, self uint32, r Rect, alpha float32) {
		c := m.currentContext()
		src := o.imageBitmap(self)
		if c == nil || src == nil {
			return
		}
		t := Affine{A: r.W / float32(src.w), D: r.H / float32(src.h), TX: r.X, TY: r.Y}.concat(c.gs.ctm)
		drawBitmap(c.bm, src, t, alpha*c.gs.alpha, c.gs.clip)
	}
	img.inst["drawInRect:"] = func(m *Machine, self, sel uint32) { draw(m, self, m.argRect(2), 1) }
	img.inst["drawInRect:blendMode:alpha:"] = func(m *Machine, self, sel uint32) { draw(m, self, m.argRect(2), m.ArgF(7)) }
	img.inst["drawAtPoint:"] = func(m *Machine, self, sel uint32) {
		if b := o.imageBitmap(self); b != nil {
			p := m.argPoint(2)
			draw(m, self, Rect{p.X, p.Y, float32(b.w), float32(b.h)}, 1)
		}
	}
	img.inst["drawAtPoint:blendMode:alpha:"] = func(m *Machine, self, sel uint32) {
		if b := o.imageBitmap(self); b != nil {
			p := m.argPoint(2)
			draw(m, self, Rect{p.X, p.Y, float32(b.w), float32(b.h)}, m.ArgF(5))
		}
	}
	img.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if s, ok := o.state[self].(*uiImage); ok {
			o.release(s.cg)
		}
		delete(o.state, self)
		m.free(self)
	}

	// UIGraphics image contexts
	begin := func(m *Machine, w, h float32) {
		bm := newBitmap(int(math.Ceil(float64(w))), int(math.Ceil(float64(h))))
		m.ctxStack = append(m.ctxStack, m.newContext(bm, true))
		m.imageCtx = append(m.imageCtx, true)
	}
	m.Register("_UIGraphicsBeginImageContext", func(m *Machine) { begin(m, m.ArgF(0), m.ArgF(1)) })
	m.Register("_UIGraphicsBeginImageContextWithOptions", func(m *Machine) { begin(m, m.ArgF(0), m.ArgF(1)) })
	m.Register("_UIGraphicsGetCurrentContext", func(m *Machine) {
		if n := len(m.ctxStack); n > 0 {
			m.Ret(m.ctxStack[n-1])
			return
		}
		m.Ret(0)
	})
	m.Register("_UIGraphicsGetImageFromCurrentImageContext", func(m *Machine) {
		c := m.currentContext()
		if c == nil {
			m.Ret(0)
			return
		}
		bm := newBitmap(c.bm.w, c.bm.h)
		copy(bm.pix, c.bm.pix)
		m.Ret(auto(o.newUIImage(m.newCGImage(bm))))
	})
	m.Register("_UIGraphicsEndImageContext", func(m *Machine) {
		if n := len(m.ctxStack); n > 0 {
			o.release(m.ctxStack[n-1])
			m.ctxStack = m.ctxStack[:n-1]
			m.imageCtx = m.imageCtx[:n-1]
		}
	})
	m.Register("_UIGraphicsPushContext", func(m *Machine) {
		m.ctxStack = append(m.ctxStack, o.retain(m.Arg(0)))
		m.imageCtx = append(m.imageCtx, false)
	})
	m.Register("_UIGraphicsPopContext", m.importFn("_UIGraphicsEndImageContext"))
	m.Register("_UIRectFill", func(m *Machine) {
		if c := m.currentContext(); c != nil {
			col := c.gs.fill
			col[3] *= c.gs.alpha
			fillRect(c.bm, m.argRect(0).std(), c.gs.ctm, col, c.gs.clip)
		}
	})
	m.Register("_UIRectFrame", func(m *Machine) {
		if c := m.currentContext(); c != nil {
			c.path = [][]Point{rectPath(c, m.argRect(0).std())}
			strokePath(c)
			c.path = nil
		}
	})
	m.Register("_UIImagePNGRepresentation", func(m *Machine) {
		b := o.imageBitmap(m.Arg(0))
		if b == nil {
			m.Ret(0)
			return
		}
		m.Ret(auto(o.newData(encodePNG(b), false)))
	})
	m.Register("_UIImageJPEGRepresentation", m.importFn("_UIImagePNGRepresentation"))
	m.Register("_UIImageWriteToSavedPhotosAlbum", func(m *Machine) {})
}

// drawLayer runs a layer's drawing code (drawRect: or drawInContext:)
// into its own bitmap.
func (m *Machine) drawLayer(l *layer) {
	o := m.objc
	l.needsDraw = false
	// an app's -display (or its view's -displayLayer:) draws the layer;
	// when it calls super's -display we come back here and draw normally
	if !m.inDisplay[l.self] {
		if m.overrides(l.self, "display") || l.view != 0 && m.overrides(l.view, "displayLayer:") {
			if m.inDisplay == nil {
				m.inDisplay = map[uint32]bool{}
			}
			m.inDisplay[l.self] = true
			if m.overrides(l.self, "display") {
				o.msgSend(l.self, "display")
			} else {
				o.msgSend(l.view, "displayLayer:", l.self)
			}
			delete(m.inDisplay, l.self)
			return
		}
	}
	w, h := int(math.Ceil(float64(l.bounds.W))), int(math.Ceil(float64(l.bounds.H)))
	if m.Trace {
		m.Log("ios: drawLayer %s %dx%d", o.className(o.isa(l.self)), w, h)
	}
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return
	}
	target := l.view
	sel := "drawRect:"
	if target == 0 || !m.overrides(target, "drawRect:") {
		if m.overrides(l.self, "drawInContext:") {
			target, sel = l.self, "drawInContext:"
		} else if l.view != 0 && m.overrides(l.view, "drawLayer:inContext:") {
			target, sel = l.view, "drawLayer:inContext:"
		} else if target == 0 || !o.respondsTo(o.isa(target), "drawRect:") || o.hostOf(target) == nil {
			return
		}
	}
	bm := newBitmap(w, h)
	ctx := m.newContext(bm, true)
	c := o.ctx(ctx)
	c.gs.ctm = Affine{A: 1, D: 1, TX: -l.bounds.X, TY: -l.bounds.Y}
	m.ctxStack = append(m.ctxStack, ctx)
	m.imageCtx = append(m.imageCtx, false)
	switch sel {
	case "drawRect:":
		o.msgSend(target, sel, f32w(l.bounds.X), f32w(l.bounds.Y), f32w(l.bounds.W), f32w(l.bounds.H))
	case "drawInContext:":
		o.msgSend(target, sel, ctx)
	default:
		o.msgSend(target, sel, l.self, ctx)
	}
	m.ctxStack = m.ctxStack[:len(m.ctxStack)-1]
	m.imageCtx = m.imageCtx[:len(m.imageCtx)-1]
	o.release(ctx)
	l.drawn = bm
}

func f32w(f float32) uint32 { return math.Float32bits(f) }

// overrides reports whether the app's own class (not a host class) defines
// a method.
func (m *Machine) overrides(obj uint32, name string) bool {
	o := m.objc
	im, ok := o.lookup(o.isa(obj), name, o.sel(name))
	return ok && im.guest != 0
}

// layerMatrix is the transform from a layer's own coordinates to its
// superlayer's.
func layerMatrix(l *layer) Affine {
	t := l.affine()
	// move the anchor point to the origin, transform, then to position;
	// bounds origin shifts the content
	ax := l.bounds.X + l.anchor.X*l.bounds.W
	ay := l.bounds.Y + l.anchor.Y*l.bounds.H
	return Affine{A: 1, D: 1, TX: -ax, TY: -ay}.concat(Affine{A: t.A, B: t.B, C: t.C, D: t.D}).concat(Affine{A: 1, D: 1, TX: l.position.X + t.TX, TY: l.position.Y + t.TY})
}

// toScreen is the transform from a layer's coordinates to the screen's.
func (m *Machine) toScreen(l *layer) Affine {
	t := identity
	for cur, n := l, 0; cur != nil && n < 200; n++ {
		t = t.concat(layerMatrix(cur))
		if cur.super == 0 {
			break
		}
		cur = m.objc.layerOf(cur.super)
	}
	return t
}

func (m *Machine) layerToScreen(l *layer, p Point) Point { return m.toScreen(l).apply(p) }
func (m *Machine) screenToLayer(l *layer, p Point) Point { return m.toScreen(l).invert().apply(p) }

// Render composites every window into the screen image (portrait, in
// points; the caller rotates for landscape apps).
func (m *Machine) Render() *bitmap {
	w, h := m.screenSize()
	if m.screen == nil || m.screen.w != int(w) || m.screen.h != int(h) {
		m.screen = newBitmap(int(w), int(h))
	}
	m.renderInto(m.screen, identity)
	return m.screen
}

// renderInto draws the windows into s, placed by t (the screen's own
// coordinates when t is the identity).
func (m *Machine) renderInto(s *bitmap, t Affine) {
	// opaque black, by doubling copies
	if len(s.pix) >= 4 {
		s.pix[0], s.pix[1], s.pix[2], s.pix[3] = 0, 0, 0, 255
		for k := 4; k < len(s.pix); k *= 2 {
			copy(s.pix[k:], s.pix[:k])
		}
	}
	for _, win := range m.ui.windows {
		l := m.objc.layerOf(win)
		if l.hidden {
			continue
		}
		m.renderLayer(s, l, t, 1, Rect{})
	}
}

func (m *Machine) renderLayer(dst *bitmap, l *layer, parent Affine, alpha float32, clip Rect) {
	if pl := m.presentLayer(l); pl != nil {
		if l.needsDraw || l.drawn == nil && l.view != 0 && m.overrides(l.view, "drawRect:") {
			m.drawLayer(l)
		}
		pl.drawn, pl.needsDraw = l.drawn, false
		l = pl
	}
	if l.hidden || l.opacity <= 0 {
		return
	}
	alpha *= l.opacity
	t := layerMatrix(l).concat(parent)
	if l.needsDraw || l.drawn == nil && l.view != 0 && m.overrides(l.view, "drawRect:") {
		m.drawLayer(l)
	}
	b := l.bounds
	if l.clips {
		a, c := t.apply(Point{b.X, b.Y}), t.apply(Point{b.X + b.W, b.Y + b.H})
		r := Rect{min(a.X, c.X), min(a.Y, c.Y), float32(math.Abs(float64(c.X - a.X))), float32(math.Abs(float64(c.Y - a.Y)))}
		if clip.W > 0 || clip.H > 0 {
			r = r.intersect(clip)
			if math.IsInf(float64(r.X), 1) {
				return
			}
		}
		clip = r
	}
	if l.hasBG && l.bg[3] > 0 {
		col := l.bg
		col[3] *= alpha
		fillRect(dst, b, t, col, clip)
	}
	if l.eagl && l.glImage != nil {
		src := l.glImage
		st := Affine{A: b.W / float32(src.w), D: b.H / float32(src.h), TX: b.X, TY: b.Y}.concat(t)
		drawBitmap(dst, src, st, alpha, clip)
	}
	if l.contents != 0 {
		if src := m.objc.imageBitmap(l.contents); src != nil {
			r := contentsRect(l, src)
			st := Affine{A: r.W / float32(src.w), D: r.H / float32(src.h), TX: r.X, TY: r.Y}.concat(t)
			drawBitmap(dst, src, st, alpha, clip)
		}
	}
	if l.drawn != nil {
		st := Affine{A: 1, D: 1, TX: b.X, TY: b.Y}.concat(t)
		drawBitmap(dst, l.drawn, st, alpha, clip)
	}
	for _, s := range l.sublayers {
		m.renderLayer(dst, m.objc.layerOf(s), Affine{A: 1, D: 1, TX: 0, TY: 0}.concat(t), alpha, clip)
	}
}

// contentsRect places a layer's image per its gravity / the view's content
// mode.
func contentsRect(l *layer, src *bitmap) Rect {
	b := l.bounds
	iw, ih := float32(src.w), float32(src.h)
	mode := l.contentMode
	switch l.contentsGravity {
	case "center":
		mode = 4
	case "resizeAspect":
		mode = 1
	case "resizeAspectFill":
		mode = 2
	case "resize":
		mode = 0
	}
	switch mode {
	case 1, 2: // aspect fit / fill
		sx, sy := b.W/iw, b.H/ih
		s := min(sx, sy)
		if mode == 2 {
			s = max(sx, sy)
		}
		w, h := iw*s, ih*s
		return Rect{b.X + (b.W-w)/2, b.Y + (b.H-h)/2, w, h}
	case 4: // center
		return Rect{b.X + (b.W-iw)/2, b.Y + (b.H-ih)/2, iw, ih}
	case 5: // top
		return Rect{b.X + (b.W-iw)/2, b.Y, iw, ih}
	case 7: // left
		return Rect{b.X, b.Y + (b.H-ih)/2, iw, ih}
	case 9: // top left
		return Rect{b.X, b.Y, iw, ih}
	}
	return b
}

// renderLayerInto draws a layer tree into a CGContext (renderInContext:).
func (m *Machine) renderLayerInto(l *layer, ctx uint32) {
	c := m.objc.ctx(ctx)
	saved := l.position
	savedT := l.transform
	// draw in the layer's own coordinates
	l.position = Point{l.anchor.X * l.bounds.W, l.anchor.Y * l.bounds.H}
	l.transform = ident16()
	m.renderLayer(c.bm, l, c.gs.ctm, 1, c.gs.clip)
	l.position, l.transform = saved, savedT
	m.flushContext(c)
}

// hitTest finds the deepest view under a point (in the view's coordinates).
func (m *Machine) hitTest(view uint32, p Point, event uint32) uint32 {
	o := m.objc
	l := o.layerOf(view)
	if l.hidden || !l.userInteraction || l.opacity < 0.01 {
		return 0
	}
	if r, _ := o.msgSend(view, "pointInside:withEvent:", f32w(p.X), f32w(p.Y), event); r&0xff == 0 {
		return 0
	}
	subs := o.subviews(view)
	for i := len(subs) - 1; i >= 0; i-- {
		s := subs[i]
		sl := o.layerOf(s)
		q := layerMatrix(sl).invert().apply(p)
		var hit uint32
		if m.overrides(s, "hitTest:withEvent:") {
			hit, _ = o.msgSend(s, "hitTest:withEvent:", f32w(q.X), f32w(q.Y), event)
		} else {
			hit = m.hitTest(s, q, event)
		}
		if hit != 0 {
			return hit
		}
	}
	return view
}
