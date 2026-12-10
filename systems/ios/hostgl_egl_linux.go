//go:build linux && cgo && hostgltest

package ios

// A HostGL over EGL and OpenGL ES on Linux (Mesa), for developing and
// testing gpu.go where there is no Windows: built only with the
// hostgltest tag.

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>

typedef void* (*getdpy_t)(unsigned, void*, const long*);
typedef unsigned (*init_t)(void*, int*, int*);
typedef unsigned (*choose_t)(void*, const int*, void**, int, int*);
typedef unsigned (*bindapi_t)(unsigned);
typedef void* (*mkctx_t)(void*, void*, void*, const int*);
typedef void* (*mkpb_t)(void*, void*, const int*);
typedef unsigned (*mkcur_t)(void*, void*, void*, void*);

static void *egl, *gles, *dpy, *ctx, *surf;

static int hg_init(void) {
	egl = dlopen("libEGL.so.1", RTLD_NOW | RTLD_GLOBAL);
	gles = dlopen("libGLESv2.so.2", RTLD_NOW | RTLD_GLOBAL);
	if (!egl || !gles) return 1;
	dpy = ((getdpy_t)dlsym(egl, "eglGetPlatformDisplay"))(0x31DD, 0, 0);
	int ma, mi;
	if (!dpy || !((init_t)dlsym(egl, "eglInitialize"))(dpy, &ma, &mi)) return 2;
	int at[] = {0x3033, 1, 0x3040, 4, 0x3024, 8, 0x3023, 8, 0x3022, 8, 0x3021, 8, 0x3038};
	void *cfg; int n = 0;
	((choose_t)dlsym(egl, "eglChooseConfig"))(dpy, at, &cfg, 1, &n);
	if (n < 1) return 3;
	((bindapi_t)dlsym(egl, "eglBindAPI"))(0x30A0);
	int ca[] = {0x3098, 2, 0x3038};
	ctx = ((mkctx_t)dlsym(egl, "eglCreateContext"))(dpy, cfg, 0, ca);
	int pa[] = {0x3057, 16, 0x3056, 16, 0x3038};
	surf = ((mkpb_t)dlsym(egl, "eglCreatePbufferSurface"))(dpy, cfg, pa);
	if (!ctx || !((mkcur_t)dlsym(egl, "eglMakeCurrent"))(dpy, surf, surf, ctx)) return 4;
	return 0;
}

static void *hg_proc(const char *name) { return dlsym(gles, name); }

typedef uintptr_t (*fi_t)(uintptr_t, uintptr_t, uintptr_t, uintptr_t, uintptr_t, uintptr_t, uintptr_t, uintptr_t, uintptr_t, uintptr_t);
typedef uintptr_t (*ff_t)(uintptr_t, uintptr_t, uintptr_t, uintptr_t, uintptr_t, uintptr_t, float, float, float, float);

static uintptr_t hg_calli(void *fn, uintptr_t *a) {
	return ((fi_t)fn)(a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7], a[8], a[9]);
}

// integers go in their registers and floats in theirs, each in order
static uintptr_t hg_callf(void *fn, uintptr_t *a, float *f) {
	return ((ff_t)fn)(a[0], a[1], a[2], a[3], a[4], a[5], f[0], f[1], f[2], f[3]);
}
*/
import "C"

import (
	"fmt"
	"math"
	"strings"
	"unsafe"
)

type eglHost struct{}

func init() {
	NewHostGL = func(log func(string, ...any)) (HostGL, error) {
		if r := C.hg_init(); r != 0 {
			return nil, fmt.Errorf("EGL: step %d failed", int(r))
		}
		return eglHost{}, nil
	}
}

func (eglHost) Proc(name string) uintptr {
	cs := C.CString(name)
	defer C.free(unsafe.Pointer(cs))
	return uintptr(C.hg_proc(cs))
}

func (eglHost) Call(proc uintptr, sig string, args ...uintptr) uintptr {
	var a [10]C.uintptr_t
	if !strings.ContainsAny(sig, "fd") {
		for i, v := range args {
			a[i] = C.uintptr_t(v)
		}
		return uintptr(C.hg_calli(unsafe.Pointer(proc), &a[0]))
	}
	var f [4]C.float
	ni, nf := 0, 0
	for i, v := range args {
		if sig[i] == 'f' {
			f[nf] = C.float(math.Float32frombits(uint32(v)))
			nf++
		} else {
			a[ni] = C.uintptr_t(v)
			ni++
		}
	}
	return uintptr(C.hg_callf(unsafe.Pointer(proc), &a[0], &f[0]))
}

func (eglHost) ES() bool     { return true }
func (eglHost) Info() string { return "EGL (test)" }
func (eglHost) Close()       {}
