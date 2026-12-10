//go:build amd64

package ios

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

// The PC's OpenGL on Windows, through opengl32.dll and WGL with no C: a
// hidden window gives a device context, and the context asked for is an
// OpenGL ES one (WGL_EXT_create_context_es2_profile; NVIDIA, AMD and
// Intel drivers have it), which takes the games' calls and shaders as
// they are. Without it the context is desktop OpenGL (gpu.go adapts the
// shaders).
//
// Windows passes the first four arguments in rcx, rdx, r8 and r9, or in
// xmm0-3 for floats, by position. syscall.SyscallN fills only the integer
// registers, so a function with float arguments is called through a few
// bytes of machine code that copy those registers into the xmm ones and
// jump on.

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	opengl32 = syscall.NewLazyDLL("opengl32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pCreateWindowEx    = user32.NewProc("CreateWindowExW")
	pDestroyWindow     = user32.NewProc("DestroyWindow")
	pGetDC             = user32.NewProc("GetDC")
	pReleaseDC         = user32.NewProc("ReleaseDC")
	pChoosePixelFormat = gdi32.NewProc("ChoosePixelFormat")
	pSetPixelFormat    = gdi32.NewProc("SetPixelFormat")
	pWglCreateContext  = opengl32.NewProc("wglCreateContext")
	pWglDeleteContext  = opengl32.NewProc("wglDeleteContext")
	pWglMakeCurrent    = opengl32.NewProc("wglMakeCurrent")
	pWglGetProcAddress = opengl32.NewProc("wglGetProcAddress")
	pVirtualAlloc      = kernel32.NewProc("VirtualAlloc")
)

type pixelFormatDescriptor struct {
	size, version uint16
	flags         uint32
	pixelType     byte
	colorBits     byte
	_             [13]byte
	depthBits     byte
	stencilBits   byte
	auxBuffers    byte
	layerType     byte
	reserved      byte
	layerMask     uint32
	visibleMask   uint32
	damageMask    uint32
}

type wglHost struct {
	hwnd, dc, rc uintptr
	es           bool
	info         string
	code         uintptr // executable memory for the float thunks
	codeUsed     uintptr
	thunks       map[string]uintptr // by function and signature
}

func init() { NewHostGL = newWGLHost }

func newWGLHost(log func(string, ...any)) (h HostGL, err error) {
	defer func() {
		if r := recover(); r != nil {
			h, err = nil, fmt.Errorf("opening OpenGL failed: %v", r)
		}
	}()
	if e := opengl32.Load(); e != nil {
		return nil, errors.New("this PC has no opengl32.dll")
	}
	w := &wglHost{thunks: map[string]uintptr{}}
	cls, _ := syscall.UTF16PtrFromString("STATIC")
	title, _ := syscall.UTF16PtrFromString("Hopper GL")
	const wsPopup = 0x80000000
	w.hwnd, _, _ = pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)), wsPopup, 0, 0, 16, 16, 0, 0, 0, 0)
	if w.hwnd == 0 {
		return nil, errors.New("couldn't make the hidden window for OpenGL")
	}
	w.dc, _, _ = pGetDC.Call(w.hwnd)
	pfd := pixelFormatDescriptor{size: 40, version: 1, flags: 0x4 | 0x20 | 0x1, colorBits: 32, depthBits: 24, stencilBits: 8}
	pf, _, _ := pChoosePixelFormat.Call(w.dc, uintptr(unsafe.Pointer(&pfd)))
	if pf == 0 {
		w.Close()
		return nil, errors.New("no pixel format for OpenGL")
	}
	if ok, _, _ := pSetPixelFormat.Call(w.dc, pf, uintptr(unsafe.Pointer(&pfd))); ok == 0 {
		w.Close()
		return nil, errors.New("couldn't set the pixel format for OpenGL")
	}
	rc0, _, _ := pWglCreateContext.Call(w.dc)
	if rc0 == 0 {
		w.Close()
		return nil, errors.New("the graphics driver gave no OpenGL context")
	}
	if ok, _, _ := pWglMakeCurrent.Call(w.dc, rc0); ok == 0 {
		pWglDeleteContext.Call(rc0)
		w.Close()
		return nil, errors.New("couldn't use the OpenGL context")
	}
	w.rc, w.info = rc0, "desktop OpenGL"
	// an OpenGL ES context, where the driver makes them
	if create := w.wglProc("wglCreateContextAttribsARB"); create != 0 {
		for _, major := range []int32{3, 2} {
			attribs := []int32{0x2091, major, 0x2092, 0, 0x9126, 0x4, 0} // version, ES2 profile bit
			rc, _, _ := syscall.SyscallN(create, w.dc, 0, uintptr(unsafe.Pointer(&attribs[0])))
			if rc == 0 {
				continue
			}
			if ok, _, _ := pWglMakeCurrent.Call(w.dc, rc); ok == 0 {
				pWglDeleteContext.Call(rc)
				pWglMakeCurrent.Call(w.dc, rc0)
				continue
			}
			pWglDeleteContext.Call(rc0)
			w.rc, w.es, w.info = rc, true, fmt.Sprintf("OpenGL ES %d context", major)
			break
		}
	} else {
		log("gpu: the driver has no wglCreateContextAttribsARB")
	}
	if w.Proc("glGenFramebuffers") == 0 || w.Proc("glCreateShader") == 0 {
		w.Close()
		return nil, errors.New("the graphics driver's OpenGL is too old (no shaders or framebuffer objects)")
	}
	return w, nil
}

func (w *wglHost) wglProc(name string) uintptr {
	b := append([]byte(name), 0)
	p, _, _ := pWglGetProcAddress.Call(uintptr(unsafe.Pointer(&b[0])))
	if p <= 3 || p == ^uintptr(0) { // drivers' ways of saying no
		return 0
	}
	return p
}

func (w *wglHost) Proc(name string) uintptr {
	if p := w.wglProc(name); p != 0 {
		return p
	}
	// OpenGL 1.1's functions are opengl32.dll's own
	pr := opengl32.NewProc(name)
	if pr.Find() != nil {
		return 0
	}
	return pr.Addr()
}

func (w *wglHost) Call(proc uintptr, sig string, args ...uintptr) uintptr {
	if strings.ContainsAny(sig, "fd") {
		proc = w.thunk(proc, sig)
		if proc == 0 {
			return 0
		}
	}
	r, _, _ := syscall.SyscallN(proc, args...)
	return r
}

// thunk is code that loads the xmm registers of fn's float arguments
// (among the first four) from the integer ones, then jumps to fn.
func (w *wglHost) thunk(fn uintptr, sig string) uintptr {
	key := fmt.Sprintf("%x %s", fn, sig)
	if t, ok := w.thunks[key]; ok {
		return t
	}
	if w.code == 0 {
		const memCommitReserve, pageExecuteReadWrite = 0x3000, 0x40
		w.code, _, _ = pVirtualAlloc.Call(0, 1<<16, memCommitReserve, pageExecuteReadWrite)
		if w.code == 0 {
			return 0
		}
	}
	var code []byte
	movq := [4][]byte{
		{0x66, 0x48, 0x0F, 0x6E, 0xC1}, // movq xmm0, rcx
		{0x66, 0x48, 0x0F, 0x6E, 0xCA}, // movq xmm1, rdx
		{0x66, 0x49, 0x0F, 0x6E, 0xD0}, // movq xmm2, r8
		{0x66, 0x49, 0x0F, 0x6E, 0xD9}, // movq xmm3, r9
	}
	for i := 0; i < len(sig) && i < 4; i++ {
		if sig[i] == 'f' || sig[i] == 'd' {
			code = append(code, movq[i]...)
		}
	}
	code = append(code, 0x48, 0xB8) // mov rax, fn
	for i := 0; i < 8; i++ {
		code = append(code, byte(fn>>(8*i)))
	}
	code = append(code, 0xFF, 0xE0) // jmp rax
	if w.codeUsed+uintptr(len(code)) > 1<<16 {
		return 0
	}
	t := w.code + w.codeUsed
	copy(unsafe.Slice((*byte)(unsafe.Pointer(t)), len(code)), code)
	w.codeUsed += uintptr(len(code)+15) &^ 15
	w.thunks[key] = t
	return t
}

func (w *wglHost) ES() bool     { return w.es }
func (w *wglHost) Info() string { return w.info }

func (w *wglHost) Close() {
	pWglMakeCurrent.Call(0, 0)
	if w.rc != 0 {
		pWglDeleteContext.Call(w.rc)
		w.rc = 0
	}
	if w.dc != 0 {
		pReleaseDC.Call(w.hwnd, w.dc)
		w.dc = 0
	}
	if w.hwnd != 0 {
		pDestroyWindow.Call(w.hwnd)
		w.hwnd = 0
	}
}
