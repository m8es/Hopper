package ui

// Screen effects: a look laid over the enlarged picture.
const (
	EffectOff       = iota
	EffectLCD       // the fine dark grid between a handheld screen's dots
	EffectScanlines // a television's dark lines, for the ClickStart
)

// screenEffect darkens parts of the picture drawn at (x, y, w, h) on c; the
// console's picture is sw x sh dots (as shown, after any turn). Effects
// need room: below twice the console's size nothing is done.
func (a *App) screenEffect(c *Canvas, x, y, w, h, sw, sh int) {
	if a.Set.Effect == EffectOff || sw <= 0 || sh <= 0 || h < 2*sh || w < 2*sw {
		return
	}
	px := c.u32()
	if x < 0 || y < 0 || x+w > c.W || y+h > c.H {
		return
	}
	dim := func(i int, keep uint32) { // keep/256 of the brightness
		v := px[i]
		r, g, b := (v>>16&255)*keep>>8, (v>>8&255)*keep>>8, (v&255)*keep>>8
		px[i] = v&0xff000000 | r<<16 | g<<8 | b
	}
	switch a.Set.Effect {
	case EffectScanlines:
		for j := 0; j < h; j++ {
			if j*sh*2/h%2 == 1 { // the lower half of each of the console's lines
				row := (y+j)*c.W + x
				for i := 0; i < w; i++ {
					dim(row+i, 150)
				}
			}
		}
	case EffectLCD:
		for j := 0; j < h; j++ {
			row := (y+j)*c.W + x
			if (j+1)*sh/h != j*sh/h { // the last row of a dot
				for i := 0; i < w; i++ {
					dim(row+i, 170)
				}
				continue
			}
			for i := 0; i < w; i++ {
				if (i+1)*sw/w != i*sw/w { // the last column of a dot
					dim(row+i, 170)
				}
			}
		}
	}
}
