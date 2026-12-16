package ios

import (
	"fmt"
	"io"
	"math"
	"strings"
)

// The interface the emulator front end uses: start an app, run it a frame
// at a time, read its screen the right way up and send touches.

// Landscape reports whether the app is showing in a landscape orientation,
// and which way: +1 when the screen picture must turn counter-clockwise to
// be upright, -1 clockwise, 0 for portrait.
func (m *Machine) Landscape() int {
	switch m.ui.orientation {
	case 3: // UIInterfaceOrientationLandscapeRight: home button on the right
		return 1
	case 4:
		return -1
	}
	return 0
}

// Screen draws the app and returns its picture upright, as RGBA rows, with
// its size. dst is reused when it is big enough.
func (m *Machine) Screen(dst []byte) ([]byte, int, int) {
	sw, sh := m.screenSize()
	w, h := int(sw), int(sh)
	turn := m.Landscape()
	if turn != 0 {
		w, h = h, w
	}
	if n := w * h * 4; cap(dst) < n {
		dst = make([]byte, n)
	} else {
		dst = dst[:n]
	}
	// the picture is drawn upright at once: a landscape app's views are
	// turned by a quarter, so this turns them back, and a full-screen
	// picture (an OpenGL app's) is copied as it is rather than turned twice
	var t Affine
	switch turn {
	case 0:
		t = identity
	case -1: // clockwise: upright (dx, dy) = portrait (dy, h-1-dx)
		t = Affine{A: 0, B: 1, C: -1, D: 0, TX: sh, TY: 0}
	default: // counter-clockwise: upright (dx, dy) = portrait (w-1-dy, dx)
		t = Affine{A: 0, B: -1, C: 1, D: 0, TX: 0, TY: sw}
	}
	m.renderInto(&bitmap{w: w, h: h, pix: dst}, t)
	return dst, w, h
}

// TouchUpright sends a touch given in the upright picture's coordinates.
func (m *Machine) TouchUpright(x, y float32, down bool) {
	sw, sh := m.screenSize()
	switch m.Landscape() {
	case -1:
		// clockwise: upright (dx, dy) came from portrait (dy, h-1-dx)
		x, y = y, sh-1-x
	case 1:
		// counter-clockwise: from portrait (w-1-dy, dx)
		x, y = sw-1-y, x
	}
	m.Touch(x, y, down)
}

// UprightSize is the size of the upright picture.
func (m *Machine) UprightSize() (int, int) {
	w, h := m.screenSize()
	if m.Landscape() != 0 {
		return int(h), int(w)
	}
	return int(w), int(h)
}

// Encrypted reports whether the app's program is still encrypted by the
// App Store (and so cannot run).
func (a *App) Encrypted() (bool, error) {
	// Only the load commands of the slice Hopper would run are read (the
	// whole executable is tens of MB; the Games page asks this of every app).
	f := a.byName[a.dir+strings.TrimPrefix(a.Executable, "/")]
	if f == nil {
		return false, fmt.Errorf("%s: not in the app", a.Executable)
	}
	r, err := f.Open()
	if err != nil {
		return false, err
	}
	defer r.Close()
	var b []byte
	need := uint64(4096)
	for {
		if uint64(len(b)) < need {
			more := make([]byte, need-uint64(len(b)))
			n, err := io.ReadFull(r, more)
			b = append(b, more[:n]...)
			if err != nil && uint64(len(b)) < need {
				return machoEncrypted(b), nil // the file is shorter: judge what there is
			}
		}
		next, done := machoHeaderNeed(b)
		if done || next <= uint64(len(b)) {
			return machoEncrypted(b), nil
		}
		if next > 1<<30 {
			return false, nil
		}
		need = next
	}
}

// NormalPNG turns Apple's iPhone-optimised ("CgBI") PNG into an ordinary
// one; other data is returned as it is.
func NormalPNG(b []byte) []byte {
	if p, ok := uncrushPNG(b); ok {
		return p
	}
	return b
}

// SetTilt leans the tablet: right and toward (the bottom edge going
// down) are the sines of the lean, as the upright picture is seen.
func (m *Machine) SetTilt(right, toward float64) { m.tilt = [2]float64{right, toward} }

// gravity is what the accelerometer reads, in g along the device's own
// axes (portrait: x to the right, y up, z out of the screen): -1 on z
// when flat, turned by the lean and by the way the app's picture is
// turned upright.
func (m *Machine) gravity() (x, y, z float64) {
	r, d := m.tilt[0], m.tilt[1]
	switch m.Landscape() {
	case 0:
		x, y = r, -d
	case -1: // upright right is the device's up, upright down its right
		x, y = d, r
	default:
		x, y = -d, -r
	}
	z = -math.Sqrt(max(0, 1-x*x-y*y))
	return x, y, z
}
