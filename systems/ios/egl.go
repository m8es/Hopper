package ios

import "sync"

// EGL and the native window, for Android apps: one display, configs that
// describe 8-bit RGBA with depth and stencil, a window surface the size of
// the screen (framebuffer 0 of the current context) and pbuffers.

type eglState struct {
	ctxs    map[uint32]*glCtx
	next    uint32
	cur     uint32 // current context handle
	surfW   int
	surfH   int
	frameMu sync.Mutex
	frame   []byte // the last frame shown, RGBA top-down
	back    []byte // the picture being copied out for the next (rasterWorkers)
	frames  int    // frames shown so far
}

const (
	eglWindow  = 0x500
	eglPbuffer = 0x501
	eglDisplay = 1
	eglSuccess = 0x3000
)

// eglConfigs are the configs offered: 1 with depth and stencil, 2 with
// depth only, 3 without either (all RGBA 8888).
var eglConfigAttrs = map[uint32]func(cfg uint32) uint32{
	0x3020: func(uint32) uint32 { return 32 }, // BUFFER_SIZE
	0x3021: func(uint32) uint32 { return 8 },  // ALPHA_SIZE
	0x3022: func(uint32) uint32 { return 8 },  // BLUE_SIZE
	0x3023: func(uint32) uint32 { return 8 },  // GREEN_SIZE
	0x3024: func(uint32) uint32 { return 8 },  // RED_SIZE
	0x3025: func(c uint32) uint32 { // DEPTH_SIZE
		if c <= 2 {
			return 24
		}
		return 0
	},
	0x3026: func(c uint32) uint32 { // STENCIL_SIZE
		if c == 1 {
			return 8
		}
		return 0
	},
	0x3027: func(uint32) uint32 { return 0x3038 }, // CONFIG_CAVEAT: NONE
	0x3028: func(c uint32) uint32 { return c },    // CONFIG_ID
	0x3029: func(uint32) uint32 { return 0 },      // LEVEL
	0x302C: func(uint32) uint32 { return 4096 },   // MAX_PBUFFER_WIDTH
	0x302A: func(uint32) uint32 { return 4096 },   // MAX_PBUFFER_HEIGHT
	0x302B: func(uint32) uint32 { return 4096 * 4096 },
	0x302D: func(uint32) uint32 { return 1 },      // NATIVE_RENDERABLE
	0x302E: func(uint32) uint32 { return 1 },      // NATIVE_VISUAL_ID: RGBA_8888
	0x302F: func(uint32) uint32 { return 0 },      // NATIVE_VISUAL_TYPE
	0x3031: func(uint32) uint32 { return 0 },      // SAMPLES
	0x3032: func(uint32) uint32 { return 0 },      // SAMPLE_BUFFERS
	0x3033: func(uint32) uint32 { return 5 },      // SURFACE_TYPE: WINDOW | PBUFFER
	0x3034: func(uint32) uint32 { return 0x3038 }, // TRANSPARENT_TYPE: NONE
	0x3039: func(uint32) uint32 { return 1 },      // BIND_TO_TEXTURE_RGB
	0x303A: func(uint32) uint32 { return 1 },      // BIND_TO_TEXTURE_RGBA
	0x303B: func(uint32) uint32 { return 1 },      // MIN_SWAP_INTERVAL
	0x303C: func(uint32) uint32 { return 1 },      // MAX_SWAP_INTERVAL
	0x303D: func(uint32) uint32 { return 0 },      // LUMINANCE_SIZE
	0x303E: func(uint32) uint32 { return 0 },      // ALPHA_MASK_SIZE
	0x303F: func(uint32) uint32 { return 0x308E }, // COLOR_BUFFER_TYPE: RGB
	0x3040: func(uint32) uint32 { return 4 },      // RENDERABLE_TYPE: OPENGL_ES2
	0x3042: func(uint32) uint32 { return 4 },      // CONFORMANT
}

func registerEGL(m *Machine) {
	e := &eglState{ctxs: map[uint32]*glCtx{}, surfW: androidW, surfH: androidH}
	m.egl = e
	reg := m.Register
	ok := func(m *Machine) { m.Ret(1) }
	reg("_eglGetDisplay", func(m *Machine) { m.Ret(eglDisplay) })
	reg("_eglInitialize", func(m *Machine) {
		if p := m.Arg(1); p != 0 {
			m.w32(p, 1)
		}
		if p := m.Arg(2); p != 0 {
			m.w32(p, 4)
		}
		m.Ret(1)
	})
	reg("_eglTerminate", ok)
	reg("_eglGetError", func(m *Machine) { m.Ret(eglSuccess) })
	reg("_eglQueryString", func(m *Machine) {
		m.Ret(m.newCString(map[uint32]string{0x3053: "Android", 0x3054: "1.4 Android META-EGL", 0x3055: "EGL_KHR_image_base EGL_ANDROID_recordable", 0x308D: "OpenGL_ES"}[m.Arg(1)]))
	})
	// configs: those matching the attribute list (depth or stencil asked
	// for rule out the configs without them)
	reg("_eglChooseConfig", func(m *Machine) {
		attrs, out, size, num := m.Arg(1), m.Arg(2), m.Arg(3), m.Arg(4)
		var cands []uint32
		for cfg := uint32(1); cfg <= 3; cfg++ {
			match := true
			for p := attrs; p != 0 && m.r32(p) != 0x3038; p += 8 {
				k, v := m.r32(p), m.r32(p+4)
				f := eglConfigAttrs[k]
				if f == nil || v == 0xffffffff {
					continue
				}
				switch k {
				case 0x3025, 0x3026, 0x3021, 0x3022, 0x3023, 0x3024, 0x3020:
					if f(cfg) < v {
						match = false
					}
				case 0x3031, 0x3032:
					if v > 0 {
						match = false
					}
				}
			}
			if match {
				cands = append(cands, cfg)
			}
		}
		n := uint32(len(cands))
		if out != 0 {
			n = min(n, size)
			for i := uint32(0); i < n; i++ {
				m.w32(out+i*4, cands[i])
			}
		}
		if num != 0 {
			m.w32(num, n)
		}
		m.Ret(1)
	})
	reg("_eglGetConfigs", func(m *Machine) {
		out, size, num := m.Arg(1), m.Arg(2), m.Arg(3)
		n := uint32(3)
		if out != 0 {
			n = min(n, size)
			for i := uint32(0); i < n; i++ {
				m.w32(out+i*4, i+1)
			}
		}
		if num != 0 {
			m.w32(num, n)
		}
		m.Ret(1)
	})
	reg("_eglGetConfigAttrib", func(m *Machine) {
		f := eglConfigAttrs[m.Arg(2)]
		if f == nil {
			m.Ret(0)
			return
		}
		m.w32(m.Arg(3), f(m.Arg(1)))
		m.Ret(1)
	})
	reg("_eglCreateWindowSurface", func(m *Machine) { m.Ret(eglWindow) })
	reg("_eglCreatePbufferSurface", func(m *Machine) { m.Ret(eglPbuffer) })
	reg("_eglDestroySurface", ok)
	reg("_eglSurfaceAttrib", ok)
	reg("_eglQuerySurface", func(m *Machine) {
		v := uint32(0)
		switch m.Arg(2) {
		case 0x3057: // WIDTH
			v = uint32(e.surfW)
		case 0x3056: // HEIGHT
			v = uint32(e.surfH)
		case 0x3028:
			v = 1
		case 0x3086: // RENDER_BUFFER
			v = 0x3084 // BACK_BUFFER
		case 0x3093: // SWAP_BEHAVIOR
			v = 0x3095 // BUFFER_DESTROYED
		}
		m.w32(m.Arg(3), v)
		m.Ret(1)
	})
	reg("_eglCreateContext", func(m *Machine) {
		var share *glShare
		if s := e.ctxs[m.Arg(2)]; s != nil {
			share = s.share
		}
		g := newGLCtx(0, 2, share)
		// framebuffer 0: the window, with depth and stencil
		g.share.nextRB++
		col := g.share.nextRB
		g.share.nextRB++
		dep := g.share.nextRB
		g.share.rb[col] = &glRB{glSurface: glSurface{w: e.surfW, h: e.surfH, pix: make([]byte, e.surfW*e.surfH*4)}}
		g.share.rb[dep] = &glRB{glSurface: glSurface{w: e.surfW, h: e.surfH}, depth: make([]float32, e.surfW*e.surfH),
			sten: make([]uint8, e.surfW*e.surfH), isDep: true}
		g.fbos[0] = &glFBO{color: col, depth: dep}
		e.next++
		h := 0x700 + e.next
		e.ctxs[h] = g
		m.Ret(h)
	})
	reg("_eglDestroyContext", func(m *Machine) { delete(e.ctxs, m.Arg(1)); m.Ret(1) })
	reg("_eglMakeCurrent", func(m *Machine) {
		h := m.Arg(3)
		e.cur = h
		m.glSetCurrent(e.ctxs[h])
		m.Ret(1)
	})
	reg("_eglGetCurrentContext", func(m *Machine) { m.Ret(e.cur) })
	// eglQueryContext(display, context, attribute, &value): engines ask it
	// to tell whether their context still lives
	reg("_eglQueryContext", func(m *Machine) {
		g := e.ctxs[m.Arg(1)]
		if g == nil {
			m.Ret(0)
			return
		}
		v := uint32(1) // EGL_CONFIG_ID: the first config
		switch m.Arg(2) {
		case 0x3097: // EGL_CONTEXT_CLIENT_TYPE
			v = 0x30A0 // EGL_OPENGL_ES_API
		case 0x3098: // EGL_CONTEXT_CLIENT_VERSION
			v = g.api
		case 0x3086: // EGL_RENDER_BUFFER
			v = 0x3084 // EGL_BACK_BUFFER
		}
		if p := m.Arg(3); p != 0 {
			m.w32(p, v)
		}
		m.Ret(1)
	})
	reg("_eglGetCurrentSurface", func(m *Machine) {
		if e.cur == 0 {
			m.Ret(0)
			return
		}
		m.Ret(eglWindow)
	})
	reg("_eglGetCurrentDisplay", func(m *Machine) { m.Ret(eglDisplay) })
	reg("_eglSwapInterval", ok)
	reg("_eglWaitGL", ok)
	reg("_eglWaitNative", ok)
	reg("_eglBindAPI", ok)
	reg("_eglReleaseThread", ok)
	reg("_eglGetProcAddress", func(m *Machine) {
		name := m.cstring(m.Arg(0))
		if i, ok := m.importIdx["_"+name]; ok && m.imports[i].fn != nil {
			m.Ret(m.imports[i].stub)
			return
		}
		m.Ret(0)
	})
	reg("_eglSwapBuffers", func(m *Machine) {
		g := e.ctxs[e.cur]
		if g == nil {
			m.Ret(0)
			return
		}
		col, _ := g.target(0)
		show := func() {
			if col == nil {
				return
			}
			e.frameMu.Lock()
			if len(e.frame) != len(col.pix) {
				e.frame = make([]byte, len(col.pix))
			}
			row := col.w * 4
			for y := 0; y < col.h; y++ { // GL's rows go bottom-up
				copy(e.frame[(col.h-1-y)*row:(col.h-y)*row], col.pix[y*row:(y+1)*row])
			}
			e.frames++
			e.frameMu.Unlock()
		}
		// With the queue's workers the swap doesn't wait for the frame's
		// triangles: copying the picture out is queued behind them, and
		// it is shown once every worker is past that (by the next swap
		// at the latest). Until then the app works on its next frame
		// while the CPUs finish drawing this one.
		if q := m.rq; q != nil && q.async && q.rw != nil && !noAsyncRaster && col != nil {
			if q.after != nil { // the last frame's
				q.flush()
			}
			if len(e.back) != len(col.pix) {
				e.back = make([]byte, len(col.pix))
			}
			next, pix, w, h := e.back, col.pix, col.w, col.h
			q.rw.add(rasterJob{0, h, func(a, b int) {
				row := w * 4
				for y := a; y < b; y++ {
					copy(next[(h-1-y)*row:(h-y)*row], pix[y*row:(y+1)*row])
				}
			}}, w*h)
			q.rw.publish()
			q.afterSeq = q.rw.n
			q.after = func() {
				e.frameMu.Lock()
				e.frame, e.back = e.back, e.frame
				e.frames++
				e.frameMu.Unlock()
			}
		} else {
			m.rq.flush()
			show()
		}
		m.frames++
		m.Ret(1)
	})

	// the native window behind the app's Surface
	reg("_ANativeWindow_fromSurface", func(m *Machine) { m.Ret(0x600) })
	reg("_ANativeWindow_acquire", func(m *Machine) { m.Ret(0) })
	reg("_ANativeWindow_release", func(m *Machine) { m.Ret(0) })
	reg("_ANativeWindow_getWidth", func(m *Machine) { m.Ret(uint32(e.surfW)) })
	reg("_ANativeWindow_getHeight", func(m *Machine) { m.Ret(uint32(e.surfH)) })
	reg("_ANativeWindow_getFormat", func(m *Machine) { m.Ret(1) })
	reg("_ANativeWindow_setBuffersGeometry", func(m *Machine) { m.Ret(0) })
	reg("_ANativeWindow_lock", func(m *Machine) { m.Ret(0xffffffea) })
	// the app's looper never has events of its own (input comes through
	// Java): ALOOPER_POLL_TIMEOUT, else a loop that polls until it gets
	// none never ends
	reg("_ALooper_pollAll", func(m *Machine) { m.Ret(0xfffffffd) })
	reg("_ALooper_pollOnce", func(m *Machine) { m.Ret(0xfffffffd) })
	reg("_ANativeWindow_unlockAndPost", func(m *Machine) { m.Ret(0) })
}

// AndroidFrame copies the last frame the app showed (RGBA, top-down) and
// says how many have been shown.
func (m *Machine) AndroidFrame(dst []byte) ([]byte, int, int, int) {
	e := m.egl
	e.frameMu.Lock()
	defer e.frameMu.Unlock()
	dst = append(dst[:0], e.frame...)
	return dst, e.surfW, e.surfH, e.frames
}
