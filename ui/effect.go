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
	switch a.Set.Effect {
	case EffectScanlines:
		for j := 0; j < h; j++ {
			if j*sh*2/h%2 == 1 { // the lower half of each of the console's lines
				row := (y+j)*c.W + x
				dimRow(px[row:row+w], 150)
			}
		}
	case EffectLCD:
		// the last column of each dot, worked out once for every row
		edges := a.fxCols[:0]
		for i := 0; i < w; i++ {
			if (i+1)*sw/w != i*sw/w {
				edges = append(edges, int32(i))
			}
		}
		a.fxCols = edges
		for j := 0; j < h; j++ {
			row := px[(y+j)*c.W+x : (y+j)*c.W+x+w]
			if (j+1)*sh/h != j*sh/h { // the last row of a dot
				dimRow(row, 170)
				continue
			}
			for _, i := range edges {
				row[i] = dimPx(row[i], 170)
			}
		}
	}
}

// dimPx keeps keep/256 of a pixel's brightness.
func dimPx(v, keep uint32) uint32 {
	return v&0xff000000 | (v&0xff00ff*keep>>8)&0xff00ff | (v&0x00ff00*keep>>8)&0x00ff00
}

func dimRow(row []uint32, keep uint32) {
	for i, v := range row {
		row[i] = dimPx(v, keep)
	}
}
