package ui

// Pages taller than the window scroll: the page is drawn on a tall scrap
// canvas, its height is measured from what was drawn, and the part in view
// is copied to the window with a scroll bar beside it.

type scrollBar struct {
	x, y, w, h int  // the track
	thumbY     int  // the thumb's top
	thumbH     int  // and height
	max        int  // the furthest the page scrolls
	pos        *int // the page's scroll position
	shown      bool
	drag       bool
	grab       int // where on the thumb it was taken
}

// drawScrolled draws a page through draw, scrolled by *pos, into the window
// to the right of left.
func (a *App) drawScrolled(c *Canvas, left int, pos *int, draw func(pc *Canvas)) {
	if left >= c.W || c.H <= 0 {
		return // a window too narrow to show any of the page
	}
	th := max(c.H*3, a.px(2600), a.tallNeed)
	if a.tall == nil || a.tall.W != c.W || a.tall.H != th {
		a.tall = NewCanvas(c.W, th)
	}
	t := a.tall
	t.Fill(left, 0, t.W-left, t.H, cPaper)
	n0 := len(a.hits)
	my := a.my
	a.my += *pos
	seen := a.tipSeen
	a.tipSeen = false
	draw(t)
	tipHere := a.tipSeen
	a.tipSeen = a.tipSeen || seen
	a.my = my
	// how tall the page turned out: the lowest row that is not background
	bg := uint32(cPaper) | 0xFF000000
	px := t.u32()
	content := 0
scan:
	for y := t.H - 1; y >= 0; y-- {
		row := px[y*t.W+left : (y+1)*t.W]
		for _, v := range row {
			if v != bg {
				content = y + 1 + a.px(28)
				break scan
			}
		}
	}
	if content > t.H && t.H < 1<<15 {
		// The page ran off the scrap canvas (a narrow window wraps it
		// tall): draw on a taller one from the next frame.
		a.tallNeed = t.H * 2 // (part of Stamp, so that frame comes)
	}
	maxPos := max(0, min(content, t.H)-c.H)
	if *pos > maxPos {
		*pos = maxPos
	}
	if *pos < 0 {
		*pos = 0
	}
	s := *pos
	dst := c.u32()
	for y := 0; y < c.H; y++ {
		copy(dst[y*c.W+left:(y+1)*c.W], px[(y+s)*t.W+left:(y+s+1)*t.W])
	}
	// the page's click targets, moved with it
	kept := a.hits[:n0]
	for _, h := range a.hits[n0:] {
		h.y -= s
		if h.y+h.h > 0 && h.y < c.H {
			kept = append(kept, h)
		}
	}
	a.hits = kept
	if tipHere {
		a.tip.y -= s
		if a.tip.y < 0 || a.tip.y > c.H {
			a.tipSeen = seen // its mark has scrolled out of view
		}
	}
	a.scrollBarAt(c, c.W-a.px(14), a.px(8), c.H-a.px(16), pos, maxPos, c.H)
}

// scrollBarAt draws the bar for a view of the given height that can scroll
// to max, and takes the mouse for it.
func (a *App) scrollBarAt(c *Canvas, x, y, h int, pos *int, maxPos, view int) {
	sb := &a.sb
	if maxPos <= 0 {
		sb.shown, sb.drag = false, false
		return
	}
	w := a.px(8)
	thumb := max(a.px(36), h*view/(view+maxPos))
	ty := y + (h-thumb)**pos/maxPos
	sb.x, sb.y, sb.w, sb.h, sb.thumbY, sb.thumbH, sb.max, sb.pos, sb.shown = x, y, w, h, ty, thumb, maxPos, pos, true
	c.RoundRect(x, y, w, h, w/2, cRule)
	col := Color(cLine)
	if sb.drag || a.hover(x-a.px(4), ty, w+a.px(8), thumb) {
		col = cMuted
	}
	c.RoundRect(x, ty, w, thumb, w/2, col)
}

// scrollDown takes a press on the scroll bar; it reports whether it did.
func (a *App) scrollDown(x, y int) bool {
	sb := &a.sb
	if !sb.shown || x < sb.x-a.px(6) || x > sb.x+sb.w+a.px(6) || y < sb.y || y > sb.y+sb.h {
		return false
	}
	sb.grab = sb.thumbH / 2 // a press on the track brings the thumb under the pointer
	if y >= sb.thumbY && y < sb.thumbY+sb.thumbH {
		sb.grab = y - sb.thumbY
	}
	sb.drag = true
	a.scrollMove(y)
	return true
}

func (a *App) scrollMove(y int) {
	sb := &a.sb
	if !sb.drag || sb.pos == nil || sb.h <= sb.thumbH {
		return
	}
	v := (y - sb.grab - sb.y) * sb.max / (sb.h - sb.thumbH)
	*sb.pos = min(max(v, 0), sb.max)
}
