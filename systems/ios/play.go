package ios

import (
	"encoding/binary"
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
	b := m.Render()
	w, h := b.w, b.h
	turn := m.Landscape()
	if turn == 0 {
		if cap(dst) < len(b.pix) {
			dst = make([]byte, len(b.pix))
		}
		dst = dst[:len(b.pix)]
		copy(dst, b.pix)
		return dst, w, h
	}
	n := w * h * 4
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	// the picture is w x h (portrait); upright it is h x w. Copy in
	// 32 x 32 blocks so both pictures stay in the cache.
	src := b.pix
	const blk = 32
	for by := 0; by < w; by += blk {
		for bx := 0; bx < h; bx += blk {
			for dy := by; dy < min(by+blk, w); dy++ {
				row := dst[dy*h*4 : (dy+1)*h*4]
				if turn < 0 { // clockwise: upright (dx, dy) = portrait (dy, h-1-dx)
					for dx := bx; dx < min(bx+blk, h); dx++ {
						o := ((h-1-dx)*w + dy) * 4
						binary.LittleEndian.PutUint32(row[dx*4:], binary.LittleEndian.Uint32(src[o:]))
					}
				} else { // counter-clockwise: portrait (w-1-dy, dx)
					for dx := bx; dx < min(bx+blk, h); dx++ {
						o := (dx*w + w - 1 - dy) * 4
						binary.LittleEndian.PutUint32(row[dx*4:], binary.LittleEndian.Uint32(src[o:]))
					}
				}
			}
		}
	}
	return dst, h, w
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
	b, err := a.ReadFile(a.Executable)
	if err != nil {
		return false, err
	}
	_, err = ParseMachO(b)
	if err != nil && strings.Contains(err.Error(), "encrypted") {
		return true, nil
	}
	return false, nil
}

// NormalPNG turns Apple's iPhone-optimised ("CgBI") PNG into an ordinary
// one; other data is returned as it is.
func NormalPNG(b []byte) []byte {
	if p, ok := uncrushPNG(b); ok {
		return p
	}
	return b
}
