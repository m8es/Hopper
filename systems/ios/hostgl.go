package ios

// The PC's own OpenGL, for Android games drawn by its graphics card
// (gpu.go) in place of Hopper's rasteriser. A HostGL is one context,
// current on the thread that made it; every call must come from that
// thread (the caller locks its goroutine to it).

// HostGL is a GL context of the PC's.
type HostGL interface {
	// Proc finds a GL function by name ("glClear"); 0 when the context
	// hasn't got it.
	Proc(name string) uintptr
	// Call calls a function Proc found. sig has a letter for each
	// argument: 'i' an integer or enum, 'l' a size or offset (pointer
	// sized), 'p' a pointer, 'f' a float's bits, 'd' a double's bits.
	Call(proc uintptr, sig string, args ...uintptr) uintptr
	// ES reports an OpenGL ES context (false: desktop OpenGL, whose
	// shaders and a few calls differ).
	ES() bool
	// Info describes the context for the log.
	Info() string
	// Close ends the context.
	Close()
}

// NewHostGL, when the platform has one, makes a context on the calling
// thread. It is nil where Hopper has no way to the graphics card.
var NewHostGL func(log func(string, ...any)) (HostGL, error)
