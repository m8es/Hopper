package ios

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"runtime"
	"runtime/pprof"
	"sort"
	"strings"
	"time"
	"unsafe"
)

// Android games drawn by the PC's graphics card. The games speak OpenGL ES
// 2; with a HostGL (hostgl.go) their calls are handed on to the PC's own
// OpenGL instead of Hopper's rasteriser: integers and floats as they are,
// pointers as places in the guest's RAM. What differs is done here: the
// window is a framebuffer object the size of the screen (the guest's
// framebuffer 0), read back at each swap; vertex arrays in the app's
// memory are sent as buffers when drawn; compressed textures the card may
// not take are decoded first; and on desktop OpenGL shaders are adapted.

type gpuAttr struct {
	on, client      bool
	size, typ, norm uint32
	stride, ptr     uint32
	buf             uint32 // the buffer it reads from
	lost            bool   // which has been deleted since
}

type gpuState struct {
	h        HostGL
	procs    map[string]uintptr
	w, h0    int
	fbo      uint32 // the host framebuffer that is the guest's 0
	color    uint32
	depth    uint32
	drawFBO  uint32 // guest names
	arrayBuf uint32
	elemBuf  uint32
	attr     [16]gpuAttr
	scratch  [16]uint32 // host buffers for arrays in the app's memory
	elems    map[uint32][]byte
	tmp      []byte
	es       bool
	etc      bool // the card takes ETC1/ETC2 textures compressed
	missing  map[string]bool
	errs     map[string]int
	src      map[uint32]string // shaders' sources, for the log
	cache    *progCache        // finished programs kept between runs (gpucache.go)
	// lines nudged half a pixel (nudgeLines): each vertex shader adds the
	// uniform hopper_nudge to its position; its place in each program
	nudgeLines bool
	nudgeLoc   map[uint32]int32
	log        func(string, ...any)
	frameRead  []byte
	// timing, for the log
	glTime, readTime, stMain, stAll time.Duration
	// reading the picture back a frame late (readLater)
	pboOK                bool
	pbo                  [2]uint32
	pboSize              int
	pboAt                int
	pboAsked             bool
	glCalls, stN, stLogs int
	stAt                 time.Time
	stInsns              uint64
	prof                 *os.File
	// the last frame's end, for the slow-frame lines
	fGL, fRead time.Duration
	fCalls     int
	fInsns     uint64
	fSlow      int
	compiles   int   // shaders compiled and programs linked by the card
	fImp       []int // each import's call count at the last frame's end
	fHelper    uint64
	stHelper   uint64
	stClock    float64
	stSkew     float64
	fBlocks    int
	fTook      time.Duration
}

// gpuSpecs are the calls handed on as they are: name, a letter per
// argument (HostGL.Call's; 'p' a guest pointer), "=" when there is a
// result.
const gpuSpecs = `
ActiveTexture i
AttachShader ii
BindAttribLocation iip
BindRenderbuffer ii
BindTexture ii
BlendColor ffff
BlendEquation i
BlendEquationSeparate ii
BlendFunc ii
BlendFuncSeparate iiii
CheckFramebufferStatus i=
Clear i
ClearColor ffff
ClearStencil i
ColorMask iiii
CopyTexImage2D iiiiiiii
CopyTexSubImage2D iiiiiiii
CreateProgram =
CreateShader i=
CullFace i
DeleteFramebuffers ip
DeleteProgram i
DeleteRenderbuffers ip
DeleteShader i
DeleteTextures ip
DepthFunc i
DepthMask i
DetachShader ii
Disable i
Enable i
Finish
Flush
FramebufferRenderbuffer iiii
FramebufferTexture2D iiiii
FrontFace i
GenBuffers ip
GenerateMipmap i
GenFramebuffers ip
GenRenderbuffers ip
GenTextures ip
GetActiveAttrib iiipppp
GetActiveUniform iiipppp
GetAttachedShaders iipp
GetAttribLocation ip=
GetBooleanv ip
GetBufferParameteriv iip
GetError =
GetFloatv ip
GetFramebufferAttachmentParameteriv iiip
GetProgramiv iip
GetProgramInfoLog iipp
GetRenderbufferParameteriv iip
GetShaderiv iip
GetShaderInfoLog iipp
GetShaderSource iipp
GetTexParameterfv iip
GetTexParameteriv iip
GetUniformfv iip
GetUniformiv iip
GetUniformLocation ip=
GetVertexAttribfv iip
GetVertexAttribiv iip
Hint ii
IsBuffer i=
IsEnabled i=
IsFramebuffer i=
IsProgram i=
IsRenderbuffer i=
IsShader i=
IsTexture i=
LineWidth f
PixelStorei ii
PolygonOffset ff
ReadPixels iiiiiip
ReleaseShaderCompiler
RenderbufferStorage iiii
SampleCoverage fi
Scissor iiii
StencilFunc iii
StencilFuncSeparate iiii
StencilMask i
StencilMaskSeparate ii
StencilOp iii
StencilOpSeparate iiii
TexImage2D iiiiiiiip
TexParameterf iif
TexParameterfv iip
TexParameteri iii
TexParameteriv iip
TexSubImage2D iiiiiiiip
Uniform1f if
Uniform1fv iip
Uniform1i ii
Uniform1iv iip
Uniform2f iff
Uniform2fv iip
Uniform2i iii
Uniform2iv iip
Uniform3f ifff
Uniform3fv iip
Uniform3i iiii
Uniform3iv iip
Uniform4f iffff
Uniform4fv iip
Uniform4i iiiii
Uniform4iv iip
UniformMatrix2fv iiip
UniformMatrix3fv iiip
UniformMatrix4fv iiip
UseProgram i
ValidateProgram i
VertexAttrib1f if
VertexAttrib1fv ip
VertexAttrib2f iff
VertexAttrib2fv ip
VertexAttrib3f ifff
VertexAttrib3fv ip
VertexAttrib4f iffff
VertexAttrib4fv ip
Viewport iiii
`

// hostPtr is the PC's address of a place in the guest's RAM (0 for 0, or
// for one outside it).
func (m *Machine) hostPtr(p uint32) uintptr {
	if p == 0 || int(p) >= len(m.RAM) {
		return 0
	}
	return uintptr(unsafe.Pointer(&m.RAM[p]))
}

func (s *gpuState) proc(name string) uintptr {
	p, ok := s.procs[name]
	if !ok {
		p = s.h.Proc(name)
		s.procs[name] = p
		if p == 0 && !s.missing[name] {
			s.missing[name] = true
			s.log("gpu: the graphics card's OpenGL has no %s", name)
		}
	}
	return p
}

// call calls a host function by name; 0 when the host hasn't got it.
func (s *gpuState) call(name, sig string, args ...uintptr) uintptr {
	p := s.proc(name)
	if p == 0 {
		return 0
	}
	t0 := time.Now()
	r := s.h.Call(p, sig, args...)
	s.glTime += time.Since(t0)
	s.glCalls++
	if name == "glCompileShader" || name == "glLinkProgram" {
		s.compiles++
	}
	s.check(name, args)
	return r
}

// stat adds a frame's times (the app's own frame call, and all of the
// step with its threads) and logs the averages every 300 frames, for the
// first hour or so.
func (s *gpuState) stat(m *Machine, main, all time.Duration) {
	s.stMain += main
	s.stAll += all
	// a frame much slower than a 60th of a second (a hitch) gets a line of
	// its own, with where its time went
	if all > 30*time.Millisecond && s.fSlow < 400 {
		s.fSlow++
		s.log("gpu: slow frame %.0f ms: the game's %.0f (the card's calls %.0f in %d calls, %d shader builds), picture back %.0f, threads %.0f; %dM instructions; most called: %s",
			float64(all)/1e6, float64(main)/1e6, float64(s.glTime-s.fGL)/1e6, s.glCalls-s.fCalls, s.compiles, float64(s.readTime-s.fRead)/1e6, float64(all-main)/1e6, (m.CPU.Insns-s.fInsns)/1e6, s.topCalls(m))
		if nb, took := m.jitWork(); nb > s.fBlocks {
			s.log("gpu:   translating %d new blocks of code took %.0f ms of it", nb-s.fBlocks, float64(took-s.fTook)/1e6)
		}
		if m.helper != nil {
			s.log("gpu:   the helper processors ran %dM instructions in it", (m.helperInsns()-s.fHelper)/1e6)
		}
	}
	s.fHelper = m.helperInsns()
	s.fBlocks, s.fTook = m.jitWork()
	if len(s.fImp) != len(m.imports) {
		s.fImp = make([]int, len(m.imports))
	}
	for i := range m.imports {
		s.fImp[i] = m.imports[i].n
	}
	s.compiles = 0
	s.fGL, s.fRead, s.fCalls, s.fInsns = s.glTime, s.readTime, s.glCalls, m.CPU.Insns
	if s.stAt.IsZero() {
		s.stAt = time.Now() // (the first 300 count from the first frame)
	}
	if s.stN++; s.stN < 300 {
		return
	}
	if s.stLogs++; s.stLogs <= 400 {
		n := time.Duration(s.stN)
		ms := func(d time.Duration) float64 { return float64(d/n) / 1e6 }
		wall := time.Since(s.stAt)
		s.log("gpu: 300 frames in %.1fs (%.0f a second): per frame %.1f ms, the game's frame %.1f (the card's calls %.1f in %d calls, picture back %.1f), threads %.1f; %dM instructions; translator: "+m.CPU.JITStats(),
			wall.Seconds(), 300/wall.Seconds(), ms(s.stAll), ms(s.stMain), ms(s.glTime), s.glCalls/300, ms(s.readTime), ms(s.stAll-s.stMain), (m.CPU.Insns-s.stInsns)/300/1e6)
		s.log("gpu:   the app's clock went on %.1fs (skew %.1fs of it)", m.clock()-s.stClock, m.skew-s.stSkew)
		if c := s.cache; c != nil && c.hits+c.misses > 0 {
			s.log("gpu:   shader programs: %d from the cache on disk, %d built", c.hits, c.misses)
			c.hits, c.misses = 0, 0
		}
		s.stClock, s.stSkew = m.clock(), m.skew
		if h := m.helper; h != nil {
			s.log("gpu:   helper processors (%d): %dM instructions a frame; the main thread waited for them %.1f ms a frame (%d turns) and for the Machine %.1f ms",
				len(h.procs), (m.helperInsns()-s.stHelper)/300/1e6, ms(h.waitT), h.waits/300, ms(h.lockT))
			s.stHelper, h.waitT, h.lockT, h.waits = m.helperInsns(), 0, 0, 0
		}
		if GPUProfile != "" {
			// measuring builds: the instructions the translator most
			// often had to leave to the interpreter in these frames
			if h := m.CPU.NoneHist; len(h) > 0 {
				ws := make([]uint32, 0, len(h))
				for w := range h {
					ws = append(ws, w)
				}
				sort.Slice(ws, func(i, j int) bool { return h[ws[i]] > h[ws[j]] || h[ws[i]] == h[ws[j]] && ws[i] < ws[j] })
				line := "gpu: not translated:"
				for _, w := range ws[:min(48, len(ws))] {
					line += fmt.Sprintf(" %08x*%d", w, h[w]/300)
				}
				s.log("%s", line)
			}
			m.CPU.NoneHist = map[uint32]int{}
		}
	}
	// GPUProfile: a CPU profile of 600 frames in every 1200
	if GPUProfile != "" {
		switch s.stLogs % 4 {
		case 2:
			if f, err := os.Create(GPUProfile + ".tmp"); err == nil {
				s.prof = f
				pprof.StartCPUProfile(f)
			}
		case 0:
			if s.prof != nil {
				pprof.StopCPUProfile()
				s.prof.Close()
				s.prof = nil
				os.Remove(GPUProfile)
				os.Rename(GPUProfile+".tmp", GPUProfile)
			}
		}
	}
	s.stN, s.stMain, s.stAll, s.glTime, s.glCalls, s.readTime = 0, 0, 0, 0, 0, 0
	s.stAt, s.stInsns = time.Now(), m.CPU.Insns
	s.fGL, s.fRead, s.fCalls = 0, 0, 0
}

// topCalls names the imports called most since the last frame's end.
func (s *gpuState) topCalls(m *Machine) string {
	type kc struct {
		i, n int
	}
	var top []kc
	for i := range m.imports {
		if i < len(s.fImp) {
			if d := m.imports[i].n - s.fImp[i]; d > 0 {
				top = append(top, kc{i, d})
			}
		}
	}
	sort.Slice(top, func(a, b int) bool { return top[a].n > top[b].n })
	var b strings.Builder
	for k, t := range top[:min(8, len(top))] {
		if k > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s %d", strings.TrimPrefix(m.imports[t.i].name, "_"), t.n)
	}
	return b.String()
}

// check, when checking is on (GPUCheck), logs the first few GL errors
// each call gives.
func (s *gpuState) check(name string, args []uintptr) {
	if !GPUCheck || name == "glGetError" || s.errs[name] >= 4 {
		return
	}
	if e := s.h.Call(s.proc("glGetError"), ""); e != 0 {
		s.errs[name]++
		s.log("gpu: %s%x gave error %#x", name, args, e)
	}
}

// GPUCheck asks the graphics card for an error after every call (slow:
// for finding what a card refuses).
var GPUCheck bool

// StartGPU has the PC's graphics card draw from now on. The calling
// goroutine is locked to its thread, which must be the one the app's
// code then runs on (GL contexts belong to a thread). On an error
// Hopper's own drawing stays.
func (m *Machine) StartGPU() error {
	e := m.egl
	return m.startGPUSized(e.surfW, e.surfH)
}

// startGPUSized is StartGPU with a window of w by h (framebuffer 0).
func (m *Machine) startGPUSized(w, h int) error {
	runtime.LockOSThread()
	err := m.startGPU(w, h)
	if err != nil {
		runtime.UnlockOSThread()
	}
	return err
}

// startGPU makes the PC's context and takes the app's GL calls over; an
// error leaves Hopper's own drawing in place. It must run on the thread
// the app's code runs on, locked.
func (m *Machine) startGPU(w, h int) error {
	if NewHostGL == nil {
		return fmt.Errorf("no way to the graphics card on this system")
	}
	log := func(f string, a ...any) {
		if m.GPULog != nil {
			m.GPULog(fmt.Sprintf(f, a...))
		}
		if m.Log != nil {
			m.Log(f, a...)
		}
	}
	host, err := NewHostGL(log)
	if err != nil {
		return err
	}
	s := &gpuState{h: host, procs: map[string]uintptr{}, w: w, h0: h, es: host.ES(), missing: map[string]bool{}, errs: map[string]int{}, src: map[uint32]string{},
		elems: map[uint32][]byte{}, log: log}
	str := func(name uint32) string {
		p := s.call("glGetString", "i", uintptr(name))
		if p == 0 {
			return ""
		}
		var b []byte
		for q := (*byte)(unsafe.Pointer(p)); *q != 0 && len(b) < 1<<14; q = (*byte)(unsafe.Add(unsafe.Pointer(q), 1)) {
			b = append(b, *q)
		}
		return string(b)
	}
	log("gpu: %s; %s; %s; %s", host.Info(), str(0x1F00), str(0x1F01), str(0x1F02))
	s.cache = s.newProgCache(host.Info() + "|" + str(0x1F00) + "|" + str(0x1F01) + "|" + str(0x1F02) + "|" + fmt.Sprint(s.nudgeLines))
	// OpenGL ES 3 takes ETC1 and ETC2 textures as they are
	s.etc = s.es && strings.HasPrefix(str(0x1F02), "OpenGL ES 3") && os.Getenv("HOPPER_ETC") != "decode"
	// (HOPPER_READBACK=now: wait for each frame's picture as before)
	s.pboOK = s.proc("glMapBufferRange") != 0 && s.proc("glUnmapBuffer") != 0 && s.proc("glBufferData") != 0 && os.Getenv("HOPPER_READBACK") != "now"
	// the window: colour, and depth with stencil
	var name [1]uint32
	np := uintptr(unsafe.Pointer(&name[0]))
	gen := func(fn string) uint32 { name[0] = 0; s.call(fn, "ip", 1, np); return name[0] }
	s.fbo = gen("glGenFramebuffers")
	s.color = gen("glGenRenderbuffers")
	s.depth = gen("glGenRenderbuffers")
	s.call("glBindRenderbuffer", "ii", 0x8D41, uintptr(s.color))
	s.call("glRenderbufferStorage", "iiii", 0x8D41, 0x8058, uintptr(s.w), uintptr(s.h0)) // RGBA8
	s.call("glBindRenderbuffer", "ii", 0x8D41, uintptr(s.depth))
	s.call("glRenderbufferStorage", "iiii", 0x8D41, 0x88F0, uintptr(s.w), uintptr(s.h0)) // DEPTH24_STENCIL8
	s.call("glBindRenderbuffer", "ii", 0x8D41, 0)
	s.call("glBindFramebuffer", "ii", 0x8D40, uintptr(s.fbo))
	s.call("glFramebufferRenderbuffer", "iiii", 0x8D40, 0x8CE0, 0x8D41, uintptr(s.color))
	s.call("glFramebufferRenderbuffer", "iiii", 0x8D40, 0x8D00, 0x8D41, uintptr(s.depth))
	s.call("glFramebufferRenderbuffer", "iiii", 0x8D40, 0x8D20, 0x8D41, uintptr(s.depth))
	if st := s.call("glCheckFramebufferStatus", "i", 0x8D40); st != 0x8CD5 {
		host.Close()
		return fmt.Errorf("the graphics card wouldn't make the screen's framebuffer (status %#x)", st)
	}
	s.call("glViewport", "iiii", 0, 0, uintptr(s.w), uintptr(s.h0))
	for i := range s.scratch {
		s.scratch[i] = gen("glGenBuffers")
	}
	m.gpu = s
	m.registerGPU()
	return nil
}

// registerGPU points the app's GL calls at the PC's.
func (m *Machine) registerGPU() {
	s := m.gpu
	taken := map[string]bool{}
	reg := func(name string, fn HostFunc) {
		taken["_"+name] = true
		m.Register("_"+name, fn)
	}
	for _, line := range strings.Split(strings.TrimSpace(gpuSpecs), "\n") {
		f := strings.Fields(line)
		name, sig := "gl"+f[0], ""
		if len(f) > 1 {
			sig = f[1]
		}
		ret := strings.HasSuffix(sig, "=")
		sig = strings.TrimSuffix(sig, "=")
		reg(name, func(m *Machine) {
			p := s.proc(name)
			if p == 0 {
				if ret {
					m.Ret(0)
				}
				return
			}
			var a [10]uintptr
			for i := 0; i < len(sig); i++ {
				v := m.Arg(i)
				if sig[i] == 'p' {
					a[i] = m.hostPtr(v)
				} else {
					a[i] = uintptr(v)
				}
			}
			t0 := time.Now()
			r := s.h.Call(p, sig, a[:len(sig)]...)
			s.glTime += time.Since(t0)
			s.glCalls++
			s.check(name, a[:len(sig)])
			if ret {
				m.Ret(uint32(r))
			}
		})
	}
	// half-float textures as OpenGL ES 2 names them (OES_texture_half_float,
	// which androidGLExtensions lists when the card draws): the card takes
	// the type as GL_HALF_FLOAT, with a sized internal format
	half := func(internal, typ uint32) (uintptr, uintptr) {
		if typ == 0x8D61 { // HALF_FLOAT_OES
			typ = 0x140B
			switch internal {
			case 0x1908: // RGBA
				internal = 0x881A // RGBA16F
			case 0x1907: // RGB
				internal = 0x881B // RGB16F
			}
		}
		return uintptr(internal), uintptr(typ)
	}
	reg("glTexImage2D", func(m *Machine) {
		in, typ := half(m.Arg(2), m.Arg(7))
		if m.Arg(6) == 0x80E1 { // BGRA (an iPad's APPLE_texture_format_BGRA8888)
			in = 0x1908 // desktop OpenGL: the picture is RGBA
			if s.es {
				in = 0x80E1 // OpenGL ES (EXT_texture_format_BGRA8888): named the same as the format
			}
		}
		s.call("glTexImage2D", "iiiiiiiip", uintptr(m.Arg(0)), uintptr(m.Arg(1)), in, uintptr(m.Arg(3)), uintptr(m.Arg(4)), uintptr(m.Arg(5)), uintptr(m.Arg(6)), typ, m.hostPtr(m.Arg(8)))
	})
	reg("glTexSubImage2D", func(m *Machine) {
		_, typ := half(0, m.Arg(7))
		s.call("glTexSubImage2D", "iiiiiiiip", uintptr(m.Arg(0)), uintptr(m.Arg(1)), uintptr(m.Arg(2)), uintptr(m.Arg(3)), uintptr(m.Arg(4)), uintptr(m.Arg(5)), uintptr(m.Arg(6)), typ, m.hostPtr(m.Arg(8)))
	})
	sx := func(v uint32) uintptr { return uintptr(int(int32(v))) } // a size or offset
	bindFBO := func(id uint32) uintptr {
		if id == 0 {
			return uintptr(s.fbo)
		}
		return uintptr(id)
	}
	reg("glBindFramebuffer", func(m *Machine) {
		s.drawFBO = m.Arg(1)
		s.call("glBindFramebuffer", "ii", uintptr(m.Arg(0)), bindFBO(m.Arg(1)))
	})
	reg("glGetIntegerv", func(m *Machine) {
		pname, out := m.Arg(0), m.Arg(1)
		if out == 0 {
			return
		}
		switch pname {
		case 0x8CA6: // FRAMEBUFFER_BINDING
			m.w32(out, s.drawFBO)
			return
		case 0x86A2: // NUM_COMPRESSED_TEXTURE_FORMATS
			m.w32(out, 0)
			return
		case 0x86A3: // COMPRESSED_TEXTURE_FORMATS
			return
		}
		s.call("glGetIntegerv", "ip", uintptr(pname), m.hostPtr(out))
	})
	reg("glClearDepthf", func(m *Machine) {
		if s.es {
			s.call("glClearDepthf", "f", uintptr(m.Arg(0)))
			return
		}
		s.call("glClearDepth", "d", uintptr(f64bits(float64(m.ArgF(0)))))
	})
	reg("glDepthRangef", func(m *Machine) {
		if s.es {
			s.call("glDepthRangef", "ff", uintptr(m.Arg(0)), uintptr(m.Arg(1)))
			return
		}
		s.call("glDepthRange", "dd", uintptr(f64bits(float64(m.ArgF(0)))), uintptr(f64bits(float64(m.ArgF(1)))))
	})
	reg("glGetShaderPrecisionFormat", func(m *Machine) {
		// what a phone answers for float: desktop OpenGL may not say
		rng, prec := m.Arg(2), m.Arg(3)
		if m.Arg(1) >= 0x8DF3 { // ints
			m.w32(rng, 31)
			m.w32(rng+4, 30)
			m.w32(prec, 0)
			return
		}
		m.w32(rng, 127)
		m.w32(rng+4, 127)
		m.w32(prec, 23)
	})
	reg("glShaderSource", func(m *Machine) {
		sh, n, strs, lens := m.Arg(0), int(m.Arg(1)), m.Arg(2), m.Arg(3)
		var src strings.Builder
		for i := 0; i < n && i < 1024; i++ {
			p := m.r32(strs + uint32(i)*4)
			if lens != 0 {
				if l := int32(m.r32(lens + uint32(i)*4)); l >= 0 {
					src.Write(m.bytes(p, uint32(l)))
					continue
				}
			}
			src.WriteString(m.cstring(p))
		}
		text := src.String()
		// Unity puts a default precision in at the top, which lands
		// inside or right after the #version directive: it is taken
		// out and put back where it belongs
		prec := ""
		if i := strings.Index(text, "precision highp float;"); i >= 0 && i < 24 {
			j := i + len("precision highp float;")
			if i > 0 && text[i-1] == '#' && j < len(text) && text[j] == '\n' {
				j++ // it came with its own line end, splitting "#version"
			}
			text = text[:i] + text[j:]
			prec = "precision highp float;\n"
		}
		text = versionLine(text, prec)
		if s.nudgeLines {
			text = nudgeShader(text)
		}
		if !s.es {
			text = desktopGLSL(text)
		}
		if len(s.src) < 4096 {
			s.src[sh] = text
		}
		if s.cache != nil {
			s.cache.shader[sh] = &cacheShader{src: text}
		}
		b := append([]byte(text), 0)
		ptr := uintptr(unsafe.Pointer(&b[0]))
		s.call("glShaderSource", "iipp", uintptr(sh), 1, uintptr(unsafe.Pointer(&ptr)), 0)
	})
	// a shader or program the card refuses is logged with its reason
	infoLog := func(get, getLog string, id uint32, pname uintptr) (bool, string) {
		var st int32
		s.call(get, "iip", uintptr(id), pname, uintptr(unsafe.Pointer(&st)))
		if st != 0 {
			return true, ""
		}
		buf := make([]byte, 2048)
		var n int32
		s.call(getLog, "iipp", uintptr(id), uintptr(len(buf)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])))
		return false, string(buf[:max(0, min(int(n), len(buf)))])
	}
	reg("glCompileShader", func(m *Machine) {
		s.call("glCompileShader", "i", uintptr(m.Arg(0)))
		if ok, why := infoLog("glGetShaderiv", "glGetShaderInfoLog", m.Arg(0), 0x8B81); !ok && s.errs["compile"] < 8 {
			s.errs["compile"]++
			s.log("gpu: a shader didn't compile: %s\n%s", why, s.src[m.Arg(0)])
		}
	})
	reg("glLinkProgram", func(m *Machine) {
		delete(s.nudgeLoc, m.Arg(0))
		s.call("glLinkProgram", "i", uintptr(m.Arg(0)))
		if ok, why := infoLog("glGetProgramiv", "glGetProgramInfoLog", m.Arg(0), 0x8B82); !ok && s.errs["link"] < 8 {
			s.errs["link"]++
			s.log("gpu: a program didn't link: %s", why)
		}
	})
	// buffers: which are bound decides what a pointer argument means
	reg("glBindBuffer", func(m *Machine) {
		switch m.Arg(0) {
		case 0x8892:
			s.arrayBuf = m.Arg(1)
		case 0x8893:
			s.elemBuf = m.Arg(1)
		}
		s.call("glBindBuffer", "ii", uintptr(m.Arg(0)), uintptr(m.Arg(1)))
	})
	reg("glDeleteBuffers", func(m *Machine) {
		for i := uint32(0); i < m.Arg(0) && i < 1<<16; i++ {
			id := m.r32(m.Arg(1) + 4*i)
			delete(s.elems, id)
			if s.arrayBuf == id {
				s.arrayBuf = 0
			}
			for j := range s.attr {
				if a := &s.attr[j]; id != 0 && a.buf == id {
					a.lost = true
				}
			}
			if s.elemBuf == id {
				s.elemBuf = 0
			}
		}
		s.call("glDeleteBuffers", "ip", uintptr(m.Arg(0)), m.hostPtr(m.Arg(1)))
	})
	reg("glBufferData", func(m *Machine) {
		target, size, data := m.Arg(0), m.Arg(1), m.Arg(2)
		if int32(size) < 0 || data != 0 && uint64(data)+uint64(size) > uint64(len(m.RAM)) {
			return
		}
		if target == 0x8893 { // indices are kept: a draw may need their range
			b := make([]byte, size)
			if data != 0 {
				copy(b, m.bytes(data, size))
			}
			s.elems[s.elemBuf] = b
		}
		s.call("glBufferData", "ilpi", uintptr(target), sx(size), m.hostPtr(data), uintptr(m.Arg(3)))
		// Unity remembers which buffer an array was pointed at by its number
		// alone. The number of a deleted buffer can come back for a new one:
		// then Unity doesn't point the array again and expects it to read the
		// new one, where the card has let go of the old.
		if target == 0x8892 && s.arrayBuf != 0 && m.Android != nil {
			for i := range s.attr {
				if a := &s.attr[i]; a.lost && !a.client && a.buf == s.arrayBuf {
					a.lost = false
					s.call("glVertexAttribPointer", "iiiiil", uintptr(i), uintptr(a.size), uintptr(a.typ), uintptr(a.norm), uintptr(a.stride), uintptr(a.ptr))
				}
			}
		}
	})
	reg("glBufferSubData", func(m *Machine) {
		target, off, size, data := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
		if int32(size) <= 0 || data == 0 || uint64(data)+uint64(size) > uint64(len(m.RAM)) {
			return
		}
		if target == 0x8893 {
			if b := s.elems[s.elemBuf]; uint64(off)+uint64(size) <= uint64(len(b)) {
				copy(b[off:], m.bytes(data, size))
			}
		}
		s.call("glBufferSubData", "illp", uintptr(target), sx(off), sx(size), m.hostPtr(data))
	})
	reg("glEnableVertexAttribArray", func(m *Machine) {
		if i := m.Arg(0); i < 16 {
			s.attr[i].on = true
		}
		s.call("glEnableVertexAttribArray", "i", uintptr(m.Arg(0)))
	})
	reg("glDisableVertexAttribArray", func(m *Machine) {
		if i := m.Arg(0); i < 16 {
			s.attr[i].on = false
		}
		s.call("glDisableVertexAttribArray", "i", uintptr(m.Arg(0)))
	})
	reg("glVertexAttribPointer", func(m *Machine) {
		i, size, typ, norm, stride, ptr := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3), m.Arg(4), m.Arg(5)
		if i >= 16 {
			return
		}
		a := &s.attr[i]
		a.size, a.typ, a.norm, a.stride, a.ptr = size, typ, norm, stride, ptr
		a.client = s.arrayBuf == 0
		a.buf, a.lost = s.arrayBuf, false
		if a.client {
			return // sent when drawn
		}
		s.call("glVertexAttribPointer", "iiiiil", uintptr(i), uintptr(size), uintptr(typ), uintptr(norm), uintptr(stride), uintptr(ptr))
	})
	reg("glGetVertexAttribPointerv", func(m *Machine) {
		if i := m.Arg(0); i < 16 && m.Arg(2) != 0 {
			m.w32(m.Arg(2), s.attr[i].ptr)
		}
	})
	// arrays in the app's memory go to the card as buffers, n vertices
	clientArrays := func(m *Machine, n int) {
		any := false
		for i := range s.attr {
			a := &s.attr[i]
			if !a.on || !a.client || a.ptr == 0 {
				continue
			}
			any = true
			esz := uint32(4)
			switch a.typ {
			case 0x1400, 0x1401:
				esz = 1
			case 0x1402, 0x1403, 0x8D61, 0x140B:
				esz = 2
			}
			stride := a.stride
			if stride == 0 {
				stride = esz * a.size
			}
			bytes := uint64(max(n-1, 0))*uint64(stride) + uint64(esz*a.size)
			if n <= 0 || uint64(a.ptr)+bytes > uint64(len(m.RAM)) {
				continue
			}
			s.call("glBindBuffer", "ii", 0x8892, uintptr(s.scratch[i]))
			s.call("glBufferData", "ilpi", 0x8892, uintptr(bytes), m.hostPtr(a.ptr), 0x88E0)
			s.call("glVertexAttribPointer", "iiiiil", uintptr(i), uintptr(a.size), uintptr(a.typ), uintptr(a.norm), uintptr(stride), 0)
		}
		if any {
			s.call("glBindBuffer", "ii", 0x8892, uintptr(s.arrayBuf))
		}
	}
	hasClient := func() bool {
		for i := range s.attr {
			if s.attr[i].on && s.attr[i].client {
				return true
			}
		}
		return false
	}
	reg("glDrawArrays", func(m *Machine) {
		first, n := int(int32(m.Arg(1))), int(int32(m.Arg(2)))
		if n <= 0 || first < 0 || n > 1<<24 {
			return
		}
		if hasClient() {
			clientArrays(m, first+n)
		}
		undo := s.nudge(m.Arg(0))
		s.call("glDrawArrays", "iii", uintptr(m.Arg(0)), uintptr(first), uintptr(n))
		undo()
	})
	reg("glDrawElements", func(m *Machine) {
		mode, n, typ, ind := m.Arg(0), int(int32(m.Arg(1))), m.Arg(2), m.Arg(3)
		if n <= 0 || n > 1<<24 {
			return
		}
		isz := uint32(2)
		switch typ {
		case 0x1401:
			isz = 1
		case 0x1405:
			isz = 4
		}
		var idx []byte // the indices, when they are needed or in the app's memory
		if s.elemBuf == 0 {
			if uint64(ind)+uint64(n)*uint64(isz) > uint64(len(m.RAM)) {
				return
			}
			idx = m.bytes(ind, uint32(n)*isz)
		} else if b := s.elems[s.elemBuf]; uint64(ind)+uint64(n)*uint64(isz) <= uint64(len(b)) {
			idx = b[ind : ind+uint32(n)*isz]
		}
		if hasClient() {
			top := 0
			for i := 0; i < n && idx != nil; i++ {
				var v int
				switch isz {
				case 1:
					v = int(idx[i])
				case 2:
					v = int(idx[2*i]) | int(idx[2*i+1])<<8
				default:
					v = int(idx[4*i]) | int(idx[4*i+1])<<8 | int(idx[4*i+2])<<16 | int(idx[4*i+3])<<24
				}
				top = max(top, v)
			}
			clientArrays(m, top+1)
		}
		undo := s.nudge(mode)
		defer undo()
		if s.elemBuf == 0 {
			s.call("glDrawElements", "iiip", uintptr(mode), uintptr(n), uintptr(typ), uintptr(unsafe.Pointer(&idx[0])))
			return
		}
		s.call("glDrawElements", "iiil", uintptr(mode), uintptr(n), uintptr(typ), uintptr(ind))
	})
	reg("glDiscardFramebufferEXT", func(m *Machine) {})
	reg("glCompressedTexImage2D", func(m *Machine) {
		target, level, f, w, h, size, data := m.Arg(0), m.Arg(1), m.Arg(2), int(int32(m.Arg(3))), int(int32(m.Arg(4))), m.Arg(6), m.Arg(7)
		if w <= 0 || h <= 0 || w > 1<<14 || h > 1<<14 || uint64(data)+uint64(size) > uint64(len(m.RAM)) {
			return
		}
		if s.etc && etcSize(w, h, f) == int(size) {
			// handed over compressed: no decoding here, a quarter or
			// less of the data to the card (ETC2's RGB8 reads ETC1 too)
			f2 := f
			if f == 0x8D64 {
				f2 = 0x9274
			}
			for s.h.Call(s.proc("glGetError"), "") != 0 { // older errors are not ours
			}
			b := m.bytes(data, size)
			s.call("glCompressedTexImage2D", "iiiiiiip", uintptr(target), uintptr(level), uintptr(f2), uintptr(w), uintptr(h), 0, uintptr(size), uintptr(unsafe.Pointer(&b[0])))
			if s.h.Call(s.proc("glGetError"), "") == 0 {
				return
			}
			if !s.missing["etc"] {
				s.missing["etc"] = true
				s.log("gpu: the card refused an ETC texture (format %#x); decoding them", f)
			}
			s.etc = false
		}
		var pix []byte
		switch f {
		case 0x8C00, 0x8C01, 0x8C02, 0x8C03:
			pix = decodePVRTC(m.bytes(data, size), w, h, f == 0x8C01 || f == 0x8C03)
		default:
			var ok bool
			if pix, ok = decodeETC(m.bytes(data, size), w, h, f); !ok {
				if k := fmtSprintf("format %#x", f); !s.missing[k] {
					s.missing[k] = true
					s.log("gpu: unsupported compressed texture %s", k)
				}
				pix = make([]byte, w*h*4)
			}
		}
		if len(pix) < w*h*4 {
			return
		}
		s.call("glPixelStorei", "ii", 0x0CF5, 1)
		s.call("glTexImage2D", "iiiiiiiip", uintptr(target), uintptr(level), 0x1908, uintptr(w), uintptr(h), 0, 0x1908, 0x1401, uintptr(unsafe.Pointer(&pix[0])))
		s.call("glPixelStorei", "ii", 0x0CF5, 4)
	})
	reg("glCompressedTexSubImage2D", func(m *Machine) {})
	// the rest of what Hopper's own GL answers would now answer for the
	// wrong pictures: they do nothing, and say so once
	keep := map[string]bool{"_glGetString": true}
	for i := range m.imports {
		im := &m.imports[i]
		if !strings.HasPrefix(im.name, "_gl") || taken[im.name] || keep[im.name] || im.fn == nil {
			continue
		}
		name := im.name
		im.fn = func(m *Machine) {
			if !s.missing[name] {
				s.missing[name] = true
				s.log("gpu: %s is not handed to the graphics card", name[1:])
			}
			m.Ret(0)
		}
	}
	e := m.egl
	if e == nil { // an iOS app: its pictures go out at presentRenderbuffer: (iosgpu.go)
		return
	}
	m.Register("_eglSwapBuffers", func(m *Machine) {
		n := s.w * s.h0 * 4
		if len(s.frameRead) != n {
			s.frameRead = make([]byte, n)
		}
		s.call("glBindFramebuffer", "ii", 0x8D40, uintptr(s.fbo))
		tr := time.Now()
		s.call("glPixelStorei", "ii", 0x0D05, 1)
		have := true
		if s.pboOK {
			have = s.readLater(n)
		} else {
			s.call("glReadPixels", "iiiiiip", 0, 0, uintptr(s.w), uintptr(s.h0), 0x1908, 0x1401, uintptr(unsafe.Pointer(&s.frameRead[0])))
		}
		s.call("glPixelStorei", "ii", 0x0D05, 4)
		s.readTime += time.Since(tr)
		s.call("glBindFramebuffer", "ii", 0x8D40, bindFBO(s.drawFBO))
		if !have { // the first frame of all: its picture comes with the next
			m.frames++
			m.Ret(1)
			return
		}
		e.frameMu.Lock()
		if len(e.frame) != n {
			e.frame = make([]byte, n)
		}
		row := s.w * 4
		for y := 0; y < s.h0; y++ { // GL's rows go bottom-up
			copy(e.frame[(s.h0-1-y)*row:(s.h0-y)*row], s.frameRead[y*row:(y+1)*row])
		}
		e.frames++
		e.frameMu.Unlock()
		m.frames++
		m.Ret(1)
	})
	m.registerProgCache(reg)
}

// readLater asks the card for this frame's picture without waiting for
// it (into a buffer of the card's own) and takes the picture asked for a
// frame ago, which is ready by now: waiting for the card to finish each
// frame before going on cost about 2 ms of every frame. False when no
// picture is there yet, or the card wouldn't hand one over (then this is
// not tried again).
func (s *gpuState) readLater(n int) bool {
	const pack = 0x88EB
	if s.pboSize != n {
		if s.pbo[0] == 0 {
			s.call("glGenBuffers", "ip", 2, uintptr(unsafe.Pointer(&s.pbo[0])))
		}
		for _, b := range s.pbo {
			s.call("glBindBuffer", "ii", pack, uintptr(b))
			s.call("glBufferData", "ilpi", pack, uintptr(n), 0, 0x88E1) // GL_STREAM_READ
		}
		s.pboSize, s.pboAsked = n, false
	}
	s.call("glBindBuffer", "ii", pack, uintptr(s.pbo[s.pboAt]))
	s.call("glReadPixels", "iiiiiip", 0, 0, uintptr(s.w), uintptr(s.h0), 0x1908, 0x1401, 0)
	have := false
	if s.pboAsked {
		s.call("glBindBuffer", "ii", pack, uintptr(s.pbo[1-s.pboAt]))
		if p := s.call("glMapBufferRange", "illi", pack, 0, uintptr(n), 1); p != 0 {
			copy(s.frameRead, unsafe.Slice((*byte)(unsafe.Pointer(p)), n))
			s.call("glUnmapBuffer", "i", pack)
			have = true
		} else {
			// not to be had this way: the old way, now and from now on
			s.pboOK = false
			s.log("gpu: the picture can't be read back later; reading it at once")
			s.call("glBindBuffer", "ii", pack, 0)
			s.call("glReadPixels", "iiiiiip", 0, 0, uintptr(s.w), uintptr(s.h0), 0x1908, 0x1401, uintptr(unsafe.Pointer(&s.frameRead[0])))
			return true
		}
	}
	s.call("glBindBuffer", "ii", pack, 0)
	s.pboAt, s.pboAsked = 1-s.pboAt, true
	return have
}

func f64bits(f float64) uint64 { return *(*uint64)(unsafe.Pointer(&f)) }

// desktopGLSL makes an OpenGL ES shader one desktop OpenGL compiles:
// version 120, where precision is not a word.
func desktopGLSL(src string) string {
	var out strings.Builder
	out.WriteString("#version 120\n#define lowp\n#define mediump\n#define highp\n")
	for _, line := range strings.SplitAfter(src, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#version") || strings.HasPrefix(t, "precision ") {
			out.WriteString("\n")
			continue
		}
		out.WriteString(line)
	}
	return out.String()
}

// StopGPU ends the PC's context (call it on the thread StartGPU ran on).
func (m *Machine) StopGPU() {
	if m.gpu != nil {
		m.gpu.h.Close()
		m.gpu = nil
	}
}

// versionLine puts a shader's opening in the order a strict compiler
// wants: #version on a line of its own, then every #extension, then the
// rest. Unity's fragment shaders arrive as "#version 100precision highp
// float;" with their #extension lines after that (the phones' compilers,
// and Hopper's own, never minded).
func versionLine(src, after string) string {
	var version string
	if i := strings.Index(src, "#version"); i >= 0 && strings.TrimSpace(src[:i]) == "" {
		j := i + len("#version")
		for j < len(src) && src[j] == ' ' {
			j++
		}
		for j < len(src) && src[j] >= '0' && src[j] <= '9' {
			j++
		}
		version, src = src[i:j]+"\n", src[j:]
	}
	var ext, rest strings.Builder
	for _, line := range strings.SplitAfter(src, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#extension") {
			ext.WriteString(strings.TrimSpace(line) + "\n")
			rest.WriteString("\n") // line numbers stay
			continue
		}
		rest.WriteString(line)
	}
	return version + ext.String() + after + rest.String()
}

// GPUProfile, when set, is where CPU profiles of the game running are
// written (test builds: finding what a frame's time goes on).
var GPUProfile string

// jitWork is the blocks translated so far and the time it took, on both
// processors.
func (m *Machine) jitWork() (int, time.Duration) {
	n, d := m.mainCPU().JITWork()
	if h := m.helper; h != nil {
		for _, p := range h.procs {
			n2, d2 := p.c.JITWork()
			n, d = n+n2, d+d2
		}
	}
	return n, d
}

// Lines on the card: an app that draws a picture a row at a time with
// lines along pixel edges (VTech's InnoTab layer) loses rows on a card,
// which picks one side of the edge or the other; Hopper's own drawing
// makes each line a one-pixel quad. With nudgeLines each vertex shader's
// position moves by the uniform hopper_nudge, which is half a pixel while
// lines are drawn and nothing otherwise, so lines land on pixel centres.
var mainRE = regexp.MustCompile(`\bvoid\s+main\s*\(\s*(void)?\s*\)`)

func nudgeShader(src string) string {
	if !strings.Contains(src, "gl_Position") || !mainRE.MatchString(src) {
		return src
	}
	return mainRE.ReplaceAllString(src, "void hopper_main()") +
		"\nuniform highp vec2 hopper_nudge;\nvoid main() { hopper_main(); gl_Position.xy += hopper_nudge * gl_Position.w; }\n"
}

// nudge sets hopper_nudge for a draw of mode, and gives what puts it back.
func (s *gpuState) nudge(mode uint32) func() {
	if !s.nudgeLines || mode < 1 || mode > 3 { // LINES, LINE_LOOP, LINE_STRIP
		return func() {}
	}
	prog := s.integer(0x8B8D) // CURRENT_PROGRAM
	if s.nudgeLoc == nil {
		s.nudgeLoc = map[uint32]int32{}
	}
	loc, ok := s.nudgeLoc[prog]
	if !ok {
		name := append([]byte("hopper_nudge"), 0)
		loc = int32(s.call("glGetUniformLocation", "ip", uintptr(prog), uintptr(unsafe.Pointer(&name[0]))))
		s.nudgeLoc[prog] = loc
	}
	if loc < 0 {
		return func() {}
	}
	var vp [4]int32
	s.call("glGetIntegerv", "ip", 0x0BA2, uintptr(unsafe.Pointer(&vp[0]))) // VIEWPORT
	if vp[2] <= 0 || vp[3] <= 0 {
		return func() {}
	}
	f := func(v float32) uintptr { return uintptr(math.Float32bits(v)) }
	s.call("glUniform2f", "iff", uintptr(loc), f(1/float32(vp[2])), f(1/float32(vp[3])))
	return func() { s.call("glUniform2f", "iff", uintptr(loc), 0, 0) }
}

// startGPUFor starts the card, once, when an Android app (LeapFrog's,
// VTech's) that may use it makes an OpenGL ES 2 context: the card path
// takes OpenGL ES 2 only, so apps drawing with ES 1 keep Hopper's own.
// Such apps get lines nudged onto pixel centres (see nudgeShader).
func (m *Machine) startGPUFor(api uint32) {
	if api < 2 || !m.UseGPU || m.gpu != nil || m.egl.gpuTried {
		return
	}
	m.egl.gpuTried = true
	if err := m.StartGPU(); err != nil {
		if m.GPULog != nil {
			m.GPULog("gpu: not used: " + err.Error())
		}
		return
	}
	m.gpu.nudgeLines = true
}
