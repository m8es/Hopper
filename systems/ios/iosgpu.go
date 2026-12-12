package ios

import (
	"strings"
	"unsafe"
)

// iOS apps drawn by the PC's graphics card. An app that makes an OpenGL ES
// 2 context (the Unity storybooks) has its GL calls handed to the card as
// the Android games' are (gpu.go). What iOS adds: the app's window is a
// renderbuffer it gets from its CAEAGLLayer (renderbufferStorage:
// fromDrawable:), whose picture goes to the layer at presentRenderbuffer:.
// Apps that only use OpenGL ES 1 stay with Hopper's own drawing, which has
// the fixed-function pipeline the card's context lacks.

func init() { extraRegistrations = append(extraRegistrations, registerIOSGPU) }

type iosDrawable struct {
	layer uint32
	w, h  int
}

// iosGPUExtensionsOff are the iPad's extensions an app is not told of when
// the card draws: their calls are not handed on.
var iosGPUExtensionsOff = []string{
	"GL_APPLE_framebuffer_multisample", "GL_OES_mapbuffer", "GL_OES_vertex_array_object",
}

func registerIOSGPU(m *Machine) {
	o := m.objc
	if o == nil {
		return
	}
	ctxCls := o.hosts["EAGLContext"]
	if ctxCls == nil {
		return
	}
	tried := false
	drawables := map[uint32]*iosDrawable{} // by renderbuffer name
	var readFBO uint32
	var pix []byte

	initWith := ctxCls.inst["initWithAPI:"]
	ctxCls.inst["initWithAPI:"] = func(m *Machine, self, sel uint32) {
		api := m.Arg(2)
		initWith(m, self, sel)
		if api != 2 || !m.UseGPU || tried || m.Android != nil {
			return
		}
		tried = true
		w, h := m.UprightSize()
		if err := m.startGPUSized(w, h); err != nil {
			if m.GPULog != nil {
				m.GPULog("gpu: not used: " + err.Error())
			}
			return
		}
		iosGPUAliases(m)
	}
	ctxCls.inst["initWithAPI:sharegroup:"] = ctxCls.inst["initWithAPI:"]

	storage := ctxCls.inst["renderbufferStorage:fromDrawable:"]
	ctxCls.inst["renderbufferStorage:fromDrawable:"] = func(m *Machine, self, sel uint32) {
		s := m.gpu
		if s == nil {
			storage(m, self, sel)
			return
		}
		rb := s.integer(0x8CA7) // RENDERBUFFER_BINDING
		l := o.layerOf(m.Arg(3))
		if rb == 0 || l == nil {
			m.Ret(0)
			return
		}
		w, h := int(l.bounds.W+0.5), int(l.bounds.H+0.5)
		if w <= 0 || h <= 0 {
			w, h = 1, 1
		}
		s.call("glRenderbufferStorage", "iiii", 0x8D41, 0x8058, uintptr(w), uintptr(h)) // RGBA8
		drawables[rb] = &iosDrawable{layer: m.Arg(3), w: w, h: h}
		m.Ret(1)
	}

	present := ctxCls.inst["presentRenderbuffer:"]
	ctxCls.inst["presentRenderbuffer:"] = func(m *Machine, self, sel uint32) {
		s := m.gpu
		if s == nil {
			present(m, self, sel)
			return
		}
		d := drawables[s.integer(0x8CA7)]
		if d == nil {
			m.Ret(0)
			return
		}
		if readFBO == 0 {
			var name [1]uint32
			s.call("glGenFramebuffers", "ip", 1, uintptr(unsafe.Pointer(&name[0])))
			readFBO = name[0]
		}
		const read = 0x8CA8 // READ_FRAMEBUFFER
		was := s.integer(0x8CAA)
		s.call("glBindFramebuffer", "ii", read, uintptr(readFBO))
		s.call("glFramebufferRenderbuffer", "iiii", read, 0x8CE0, 0x8D41, uintptr(s.integer(0x8CA7)))
		n := d.w * d.h * 4
		if len(pix) < n {
			pix = make([]byte, n)
		}
		s.call("glPixelStorei", "ii", 0x0D05, 1)
		s.call("glReadPixels", "iiiiiip", 0, 0, uintptr(d.w), uintptr(d.h), 0x1908, 0x1401, uintptr(unsafe.Pointer(&pix[0])))
		s.call("glPixelStorei", "ii", 0x0D05, 4)
		s.call("glBindFramebuffer", "ii", read, uintptr(was))
		l := o.layerOf(d.layer)
		if l == nil {
			m.Ret(0)
			return
		}
		bm := l.glImage
		if bm == nil || bm.w != d.w || bm.h != d.h {
			bm = newBitmap(d.w, d.h)
			l.glImage = bm
		}
		bm.opaque = !l.notOpaque
		row := d.w * 4
		for y := 0; y < d.h; y++ { // GL's rows go bottom-up
			dst := bm.pix[(d.h-1-y)*row : (d.h-y)*row]
			copy(dst, pix[y*row:y*row+row])
			if !l.notOpaque {
				for i := 3; i < row; i += 4 {
					dst[i] = 255
				}
			}
		}
		m.Ret(1)
	}
}

// integer is one value of the card's glGetIntegerv.
func (s *gpuState) integer(pname uint32) uint32 {
	var v [4]int32
	s.call("glGetIntegerv", "ip", uintptr(pname), uintptr(unsafe.Pointer(&v[0])))
	return uint32(v[0])
}

// iosGPUAliases hands the OpenGL ES 1 names of the framebuffer calls
// (glBindFramebufferOES and the rest, which apps that also have an ES 1
// path import) to the card's, and hides the extensions whose calls aren't
// handed on.
func iosGPUAliases(m *Machine) {
	for _, base := range []string{"BindFramebuffer", "BindRenderbuffer", "CheckFramebufferStatus", "DeleteFramebuffers",
		"DeleteRenderbuffers", "FramebufferRenderbuffer", "FramebufferTexture2D", "GenFramebuffers", "GenRenderbuffers",
		"GenerateMipmap", "GetFramebufferAttachmentParameteriv", "GetRenderbufferParameteriv", "IsFramebuffer",
		"IsRenderbuffer", "RenderbufferStorage", "BlendEquation", "BlendFuncSeparate", "BlendEquationSeparate"} {
		i, ok := m.importIdx["_gl"+base]
		if !ok || m.imports[i].fn == nil {
			continue
		}
		if _, ok := m.importIdx["_gl"+base+"OES"]; ok {
			m.Register("_gl"+base+"OES", m.imports[i].fn)
		}
	}
	// the iPad's limits, not the card's: an app sizes its work by them
	// (and Wreck-It's story stopped with the card's)
	if i, ok := m.importIdx["_glGetIntegerv"]; ok && m.imports[i].fn != nil {
		orig := m.imports[i].fn
		m.Register("_glGetIntegerv", func(m *Machine) {
			pname, out := m.Arg(0), m.Arg(1)
			if v, ok := iPadGLLimits[pname]; ok && out != 0 {
				m.w32(out, v)
				return
			}
			orig(m)
		})
	}
	i, ok := m.importIdx["_glGetString"]
	if !ok || m.imports[i].fn == nil {
		return
	}
	orig := m.imports[i].fn
	var ext uint32
	m.Register("_glGetString", func(m *Machine) {
		name := m.Arg(0)
		orig(m)
		if name != 0x1F03 || m.CPU.R[0] == 0 {
			return
		}
		if ext == 0 {
			var keep []string
			for _, e := range strings.Fields(m.cstring(m.CPU.R[0])) {
				off := false
				for _, x := range iosGPUExtensionsOff {
					off = off || e == x
				}
				if !off {
					keep = append(keep, e)
				}
			}
			ext = m.newCString(strings.Join(keep, " "))
		}
		m.Ret(ext)
	})
}

// iPadGLLimits are what an iPad's PowerVR SGX 535 answers (Hopper's own
// drawing answers the same).
var iPadGLLimits = map[uint32]uint32{
	0x0D33: 2048, 0x84E8: 2048, 0x851C: 2048, // texture, renderbuffer, cube map sizes
	0x8869: 16,                      // vertex attributes
	0x8872: 8, 0x8B4C: 8, 0x8B4D: 8, // texture image units
	0x8DFB: 128, 0x8DFD: 128, 0x8DFC: 8, // uniform and varying vectors
	0x84FF: 2, // anisotropy
}
