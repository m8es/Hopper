package ios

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
	// the picture is w x h (portrait); upright it is h x w
	for y := 0; y < h; y++ {
		src := b.pix[y*w*4 : (y+1)*w*4]
		for x := 0; x < w; x++ {
			var dx, dy int
			if turn < 0 { // clockwise
				dx, dy = h-1-y, x
			} else { // counter-clockwise
				dx, dy = y, w-1-x
			}
			o := (dy*h + dx) * 4
			copy(dst[o:o+4], src[x*4:x*4+4])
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
