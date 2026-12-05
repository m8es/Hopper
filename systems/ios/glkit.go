package ios

// GLKit: GLKView (an OpenGL ES view that makes and presents its own
// framebuffer around each draw), GLKViewController (calls update and
// redraws its view every frame at its preferred rate), GLKTextureLoader
// (image files into textures) and the GLKMatrix4Identity constant.

type glkView struct {
	ctx      uint32
	delegate uint32
	depthFmt uint32
	fbo, rb  uint32
	depth    uint32
	enableSN bool
}

type glkVC struct {
	link     uint32
	paused   bool
	fps      int
	frames   int
	delegate uint32
	last     float64
	first    float64
}

func init() {
	extraRegistrations = append(extraRegistrations, registerGLKit)
	for _, k := range []string{"GLKTextureLoaderOriginBottomLeft", "GLKTextureLoaderApplyPremultiplication",
		"GLKTextureLoaderGenerateMipmaps", "GLKTextureLoaderGrayscaleAsAlpha", "GLKTextureLoaderSRGB"} {
		k := k
		dataSymbols["_"+k] = func(m *Machine) uint32 {
			s := m.objc.newString(k)
			m.objc.refs[s] = 1 << 30
			p := m.malloc(4)
			m.w32(p, s)
			return p
		}
	}

	dataSymbols["_GLKMatrix4Identity"] = func(m *Machine) uint32 {
		p := m.malloc(64)
		for i := 0; i < 4; i++ {
			m.setF32(p+uint32(i*5*4), 1)
		}
		return p
	}
}

func registerGLKit(m *Machine) {
	o := m.objc
	auto := o.autorelease
	view := o.defineHost("GLKView", "UIView", 4)
	vc := o.defineHost("GLKViewController", "UIViewController", 4)
	tl := o.defineHost("GLKTextureLoader", "NSObject", 4)
	ti := o.defineHost("GLKTextureInfo", "NSObject", 4)
	o.defineHost("GLKBaseEffect", "NSObject", 4)
	views := map[uint32]*glkView{}
	gv := func(self uint32) *glkView {
		if v, ok := views[self]; ok {
			return v
		}
		v := &glkView{enableSN: true}
		views[self] = v
		return v
	}
	uiView := o.hosts["UIView"]
	view.class["layerClass"] = func(m *Machine, self, sel uint32) { m.Ret(o.hosts["CAEAGLLayer"].cls) }
	view.inst["initWithFrame:context:"] = func(m *Machine, self, sel uint32) {
		r, _ := o.msgSend(self, "initWithFrame:", m.Arg(2), m.Arg(3), m.Arg(4), m.Arg(5))
		if r != 0 {
			gv(r).ctx = o.retain(m.Arg(6))
		}
		m.Ret(r)
	}
	view.inst["context"] = func(m *Machine, self, sel uint32) { m.Ret(gv(self).ctx) }
	view.inst["setContext:"] = func(m *Machine, self, sel uint32) {
		v := gv(self)
		o.retain(m.Arg(2))
		o.release(v.ctx)
		v.ctx = m.Arg(2)
		v.fbo, v.rb, v.depth = 0, 0, 0
	}
	view.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(gv(self).delegate) }
	view.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { gv(self).delegate = m.Arg(2) }
	view.inst["drawableDepthFormat"] = func(m *Machine, self, sel uint32) { m.Ret(gv(self).depthFmt) }
	view.inst["setDrawableDepthFormat:"] = func(m *Machine, self, sel uint32) { gv(self).depthFmt = m.Arg(2) }
	for _, s := range []string{"setDrawableColorFormat:", "setDrawableStencilFormat:", "setDrawableMultisample:"} {
		view.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	for _, s := range []string{"drawableColorFormat", "drawableStencilFormat", "drawableMultisample"} {
		view.inst[s] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	}
	view.inst["enableSetNeedsDisplay"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(gv(self).enableSN)) }
	view.inst["setEnableSetNeedsDisplay:"] = func(m *Machine, self, sel uint32) { gv(self).enableSN = m.Arg(2) != 0 }
	view.inst["drawableWidth"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(o.viewOf(self).l.bounds.W + 0.5)) }
	view.inst["drawableHeight"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(o.viewOf(self).l.bounds.H + 0.5)) }
	// bind makes (or resizes) the view's framebuffer and binds it.
	bind := func(m *Machine, self uint32) *glCtx {
		v := gv(self)
		if v.ctx == 0 {
			return nil
		}
		o.msgSend(o.hosts["EAGLContext"].cls, "setCurrentContext:", v.ctx)
		g, _ := o.state[v.ctx].(*glCtx)
		if g == nil {
			return nil
		}
		l := o.viewOf(self).l
		w, h := int(l.bounds.W+0.5), int(l.bounds.H+0.5)
		if w <= 0 || h <= 0 {
			return nil
		}
		if v.rb == 0 || g.share.rb[v.rb] == nil {
			g.share.nextRB++
			v.rb = g.share.nextRB
			g.share.rb[v.rb] = &glRB{}
		}
		rb := g.share.rb[v.rb]
		if rb.w != w || rb.h != h {
			rb.w, rb.h = w, h
			rb.pix = make([]byte, w*h*4)
		}
		rb.layer = l.self
		if v.depthFmt != 0 {
			if v.depth == 0 || g.share.rb[v.depth] == nil {
				g.share.nextRB++
				v.depth = g.share.nextRB
				g.share.rb[v.depth] = &glRB{isDep: true}
			}
			d := g.share.rb[v.depth]
			if d.w != w || d.h != h {
				d.w, d.h = w, h
				d.depth = make([]float32, w*h)
			}
		}
		if v.fbo == 0 || g.fbos[v.fbo] == nil {
			g.nextFBO++
			v.fbo = g.nextFBO + 0x4000
			g.fbos[v.fbo] = &glFBO{}
		}
		f := g.fbos[v.fbo]
		f.color, f.depth, f.colorTex = v.rb, v.depth, 0
		g.drawFBO, g.readFBO = v.fbo, v.fbo
		g.viewport = [4]int32{0, 0, int32(w), int32(h)}
		return g
	}
	view.inst["bindDrawable"] = func(m *Machine, self, sel uint32) { bind(m, self) }
	view.inst["display"] = func(m *Machine, self, sel uint32) {
		v := gv(self)
		g := bind(m, self)
		if g == nil {
			return
		}
		b := o.viewOf(self).l.bounds
		if v.delegate != 0 {
			o.msgSend(v.delegate, "glkView:drawInRect:", self, f32w(b.X), f32w(b.Y), f32w(b.W), f32w(b.H))
		} else {
			o.msgSend(self, "drawRect:", f32w(b.X), f32w(b.Y), f32w(b.W), f32w(b.H))
		}
		g.boundRB = v.rb
		o.msgSend(v.ctx, "presentRenderbuffer:", 0x8D41)
	}
	view.inst["deleteDrawable"] = func(m *Machine, self, sel uint32) {}
	view.inst["snapshot"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	view.inst["drawRect:"] = func(m *Machine, self, sel uint32) {}
	view.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if v, ok := views[self]; ok {
			o.release(v.ctx)
			delete(views, self)
		}
		uiView.inst["dealloc"](m, self, sel)
	}

	// GLKViewController
	vcs := map[uint32]*glkVC{}
	uiVC := o.hosts["UIViewController"]
	gc := func(m *Machine, self uint32) *glkVC {
		if c, ok := vcs[self]; ok {
			return c
		}
		c := &glkVC{fps: 30, first: m.clock(), last: m.clock()}
		vcs[self] = c
		c.link = m.newDisplayLink(self, o.sel("_hopperGLKTick:"))
		o.release(self) // the link doesn't keep the controller alive
		m.ui.displayLinks = append(m.ui.displayLinks, c.link)
		return c
	}
	for _, s := range []string{"init", "initWithNibName:bundle:", "initWithCoder:"} {
		base := uiVC.inst[s]
		if base == nil {
			continue
		}
		vc.inst[s] = func(m *Machine, self, sel uint32) {
			gc(m, self)
			base(m, self, sel)
		}
	}
	vc.inst["loadView"] = func(m *Machine, self, sel uint32) {
		w, h := m.screenSize()
		v := o.alloc(view.cls)
		v, _ = o.msgSend(v, "initWithFrame:", 0, 0, f32w(w), f32w(h))
		o.msgSend(self, "setView:", v)
		o.release(v)
	}
	vc.inst["_hopperGLKTick:"] = func(m *Machine, self, sel uint32) {
		c := gc(m, self)
		if c.paused {
			return
		}
		every := max(1, 60/max(1, c.fps))
		if int(m.frames)%every != 0 {
			return
		}
		loaded, _ := o.msgSend(self, "isViewLoaded")
		if loaded == 0 {
			return
		}
		v, _ := o.msgSend(self, "view")
		if v == 0 || o.windowOf(v) == 0 {
			return
		}
		if gvw, ok := views[v]; ok && gvw.delegate == 0 {
			gvw.delegate = self
		}
		if c.delegate != 0 {
			o.msgSend(c.delegate, "glkViewControllerUpdate:", self)
		} else {
			o.msgSend(self, "update")
		}
		if o.isKind(v, view.cls) {
			o.msgSend(v, "display")
		}
		c.frames++
		c.last = m.clock()
	}
	vc.inst["update"] = func(m *Machine, self, sel uint32) {}
	vc.inst["glkView:drawInRect:"] = func(m *Machine, self, sel uint32) {}
	vc.inst["isPaused"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(gc(m, self).paused)) }
	vc.inst["paused"] = vc.inst["isPaused"]
	vc.inst["setPaused:"] = func(m *Machine, self, sel uint32) { gc(m, self).paused = m.Arg(2) != 0 }
	vc.inst["preferredFramesPerSecond"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(gc(m, self).fps)) }
	vc.inst["setPreferredFramesPerSecond:"] = func(m *Machine, self, sel uint32) {
		gc(m, self).fps = max(1, min(60, int(int32(m.Arg(2)))))
	}
	vc.inst["framesPerSecond"] = vc.inst["preferredFramesPerSecond"]
	vc.inst["framesDisplayed"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(gc(m, self).frames)) }
	vc.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(gc(m, self).delegate) }
	vc.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { gc(m, self).delegate = m.Arg(2) }
	vc.inst["timeSinceLastUpdate"] = func(m *Machine, self, sel uint32) {
		c := gc(m, self)
		m.RetD(1 / float64(c.fps))
	}
	vc.inst["timeSinceLastDraw"] = vc.inst["timeSinceLastUpdate"]
	vc.inst["timeSinceFirstResume"] = func(m *Machine, self, sel uint32) { m.RetD(m.clock() - gc(m, self).first) }
	vc.inst["timeSinceLastResume"] = vc.inst["timeSinceFirstResume"]
	for _, s := range []string{"setPauseOnWillResignActive:", "setResumeOnDidBecomeActive:"} {
		vc.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	vc.inst["pauseOnWillResignActive"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	vc.inst["resumeOnDidBecomeActive"] = vc.inst["pauseOnWillResignActive"]
	vc.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if c, ok := vcs[self]; ok {
			o.retain(self) // balance the link's release when it goes
			m.removeDisplayLink(c.link)
			delete(vcs, self)
		}
		uiVC.inst["dealloc"](m, self, sel)
	}

	// GLKTextureLoader
	type texInfo struct{ name, w, h uint32 }
	infos := map[uint32]texInfo{}
	ti.inst["name"] = func(m *Machine, self, sel uint32) { m.Ret(infos[self].name) }
	ti.inst["width"] = func(m *Machine, self, sel uint32) { m.Ret(infos[self].w) }
	ti.inst["height"] = func(m *Machine, self, sel uint32) { m.Ret(infos[self].h) }
	ti.inst["target"] = func(m *Machine, self, sel uint32) { m.Ret(0x0DE1) }
	ti.inst["alphaState"] = func(m *Machine, self, sel uint32) { m.Ret(2) } // premultiplied
	ti.inst["textureOrigin"] = func(m *Machine, self, sel uint32) { m.Ret(1) }
	ti.inst["containsMipmaps"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	optBool := func(opts uint32, key string) bool {
		if opts == 0 {
			return false
		}
		v, _ := o.msgSend(opts, "objectForKey:", auto(o.newString(key)))
		if v == 0 {
			return false
		}
		b, _ := o.msgSend(v, "boolValue")
		return b != 0
	}
	upload := func(m *Machine, bm *bitmap, opts uint32) uint32 {
		if bm == nil || bm.w == 0 {
			return 0
		}
		cur, _ := o.msgSend(o.hosts["EAGLContext"].cls, "currentContext")
		g, _ := o.state[cur].(*glCtx)
		if g == nil {
			return 0
		}
		g.share.nextTex++
		id := g.share.nextTex
		t := &glTex{minF: 0x2601, magF: 0x2601, wrapS: 0x812F, wrapT: 0x812F, format: 0x1908}
		t.w, t.h = bm.w, bm.h
		t.pix = make([]byte, bm.w*bm.h*4)
		flip := optBool(opts, "GLKTextureLoaderOriginBottomLeft")
		row := bm.w * 4
		for y := 0; y < bm.h; y++ {
			sy := y
			if flip {
				sy = bm.h - 1 - y
			}
			copy(t.pix[y*row:y*row+row], bm.pix[sy*row:sy*row+row])
		}
		g.share.tex[id] = t
		g.texBound[g.active] = id
		info := o.alloc(ti.cls)
		infos[info] = texInfo{id, uint32(bm.w), uint32(bm.h)}
		return auto(info)
	}
	setErr := func(m *Machine, p uint32) {
		if p != 0 {
			m.w32(p, 0)
		}
	}
	tl.class["textureWithContentsOfFile:options:error:"] = func(m *Machine, self, sel uint32) {
		b, err := m.readGuestFile(o.str(m.Arg(2)))
		var bm *bitmap
		if err == nil {
			bm, _ = decodeImage(b)
		}
		setErr(m, m.Arg(4))
		m.Ret(upload(m, bm, m.Arg(3)))
	}
	tl.class["textureWithContentsOfURL:options:error:"] = func(m *Machine, self, sel uint32) {
		p, _ := o.msgSend(m.Arg(2), "path")
		b, err := m.readGuestFile(o.str(p))
		var bm *bitmap
		if err == nil {
			bm, _ = decodeImage(b)
		}
		setErr(m, m.Arg(4))
		m.Ret(upload(m, bm, m.Arg(3)))
	}
	tl.class["textureWithContentsOfData:options:error:"] = func(m *Machine, self, sel uint32) {
		bm, _ := decodeImage(o.dataBytes(m.Arg(2)))
		setErr(m, m.Arg(4))
		m.Ret(upload(m, bm, m.Arg(3)))
	}
	tl.class["textureWithCGImage:options:error:"] = func(m *Machine, self, sel uint32) {
		setErr(m, m.Arg(4))
		m.Ret(upload(m, o.imageBitmap(m.Arg(2)), m.Arg(3)))
	}
}
