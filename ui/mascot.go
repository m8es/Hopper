package ui

// Hopper's mascot: a small frog, drawn from circles so it stays crisp at any
// size. It is Hopper's own design.

// drawFrog draws the mascot in a square of side s with its top-left at x, y.
func drawFrog(c *Canvas, x, y, s int) {
	u := func(f float64) int { return int(f*float64(s) + 0.5) }
	const (
		skin  Color = 0x4FB85C
		shade Color = 0x3C9A49
		belly Color = 0xD9F2B4
		dark  Color = 0x12303A
	)
	disc := func(cx, cy, r float64, col Color) {
		d := u(2 * r)
		c.RoundRect(x+u(cx-r), y+u(cy-r), d, d, d/2, col)
	}
	// eye domes behind the head
	disc(0.27, 0.27, 0.20, skin)
	disc(0.73, 0.27, 0.20, skin)
	// head: a wide rounded shape
	c.RoundRect(x+u(0.04), y+u(0.30), u(0.92), u(0.62), u(0.31), skin)
	// chin shading and pale belly patch
	c.RoundRect(x+u(0.27), y+u(0.73), u(0.46), u(0.15), u(0.075), belly)
	// eyes: white, with pupils glancing up and to the side
	disc(0.27, 0.27, 0.135, 0xFFFFFF)
	disc(0.73, 0.27, 0.135, 0xFFFFFF)
	disc(0.30, 0.25, 0.07, dark)
	disc(0.76, 0.25, 0.07, dark)
	disc(0.325, 0.225, 0.022, 0xFFFFFF)
	disc(0.785, 0.225, 0.022, 0xFFFFFF)
	// smile: a dark crescent, made by covering the top of a disc with skin
	c.RoundRect(x+u(0.27), y+u(0.47), u(0.46), u(0.19), u(0.095), dark)
	c.RoundRect(x+u(0.23), y+u(0.42), u(0.54), u(0.18), u(0.09), skin)
	// nostrils and a sun-coloured freckle on each cheek
	disc(0.44, 0.44, 0.016, shade)
	disc(0.56, 0.44, 0.016, shade)
	disc(0.15, 0.58, 0.04, cSun)
	disc(0.85, 0.58, 0.04, cSun)
}

// IconPNG returns the application icon: the mascot on a rounded tile.
func IconPNG(size int) []byte {
	c := NewCanvas(size, size)
	c.Fill(0, 0, size, size, cPine)
	c.RoundRect(0, 0, size, size, size*22/100, cPaper)
	pad := size * 12 / 100
	drawFrog(c, pad, pad-size*2/100, size-2*pad)
	return c.PNG()
}
