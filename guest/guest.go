// Package guest holds the small replacement libraries installed into the
// emulated system (see gen.py). They contain no LeapFrog code.
package guest

import _ "embed"

//go:embed libEGL.so
var libEGL []byte

//go:embed libGLESv1_CM.so
var libGLES []byte

// DidjGL is the Didj's OpenGL ES stand-in (Base/Brio/lib/libopengles_lite.so
// on its /Didj file system); see didj_gen.py.
//
//go:embed libopengles_lite.so
var DidjGL []byte

// GLFiles are the OpenGL ES stand-ins that forward drawing calls to the
// emulator's software renderer (core/gles).
var GLFiles = map[string][]byte{
	"usr/lib/libEGL.so.1.4":       libEGL,
	"usr/lib/libGLESv1_CM.so.1.1": libGLES,
}

// Files maps a path in the firmware's root file system to its replacement.
var Files = GLFiles

// PointerCal is the touchscreen calibration (tslib "pointercal" format) that
// matches the emulated panel in systems/lf2000/touch.go, so the tablet never
// needs its calibration screen.
const PointerCal = "-36409 0 34588444 0 -22599 20338759 65536"

// Version changes whenever Files or PointerCal change, or the storage update
// step does something new, so storage prepared by an older emulator gets
// updated on its next start. 3: the built-in apps are shown to every profile.
const Version = "3"
