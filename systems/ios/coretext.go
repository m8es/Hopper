package ios

import (
	"math"
	"unicode"
)

// Core Text: framesetters lay attributed strings out in a path's bounding
// rectangle as lines of runs; frames and lines draw through drawRunes.
// Coordinates follow Core Text: a frame's line origins are relative to
// the path rectangle's origin with y up, the first baseline an ascent
// below the top.

type ctStyle struct {
	fc    face
	size  float32
	color [4]float32
	attrs uint32
}

type ctRun struct {
	start, n int // UTF-16 range in the string
	x, w     float32
	st       ctStyle
	text     []rune
	adv      []float32 // the advance of each UTF-16 unit of the range
	gadv     []float32 // the advance of each glyph (text's runes)
	glyphX   uint32    // guest copies of glyph positions and advances, made on demand
	glyphAdv uint32
}

// offset is the x position, from the line's start, of string index i.
func (r *ctRun) offset(i int) float32 {
	x := r.x
	for k := 0; k < i-r.start && k < len(r.adv); k++ {
		x += r.adv[k]
	}
	return x
}

// glyphSpan is the width of glyphs loc, n (n 0: to the end).
func (r *ctRun) glyphSpan(loc, n int) float32 {
	if n <= 0 {
		n = len(r.gadv) - loc
	}
	var w float32
	for k := loc; k < loc+n && k < len(r.gadv); k++ {
		if k >= 0 {
			w += r.gadv[k]
		}
	}
	return w
}

// span is the width of the run's string range loc, n (n 0: to the end).
func (r *ctRun) span(loc, n int) float32 {
	if n <= 0 {
		n = r.start + r.n - loc
	}
	return r.offset(loc+n) - r.offset(loc)
}


type ctLine struct {
	start, n        int
	runs            []*ctRun
	width           float32
	ascent, descent float32
	leading         float32
	origin          Point
	align           int
	obj             uint32 // the CTLine object
	runObjs         []uint32
}

type ctFrame struct {
	rect  Rect
	lines []*ctLine
	start int
	n     int // characters laid out
}

type ctParagraph struct {
	align                        int // CTTextAlignment: 0 left, 1 right, 2 centre, 3 justified, 4 natural
	lineSpacing, paraSpacing     float32
	paraBefore                   float32
	lineHeightMult               float32
	minLineHeight, maxLineHeight float32
	firstIndent, headIndent      float32
	lineBreak                    int
}

// attrValue finds an attribute by any of its key names.
func (o *objcRuntime) attrValue(dict uint32, names ...string) uint32 {
	if dict == 0 {
		return 0
	}
	d := o.dict(dict)
	if d == nil {
		return 0
	}
	for _, k := range d.keys {
		ks := o.str(k)
		for _, n := range names {
			if ks == n {
				return o.dictGet(dict, k)
			}
		}
	}
	return 0
}

func (m *Machine) ctStyleOf(attrs uint32) ctStyle {
	o := m.objc
	st := ctStyle{color: [4]float32{0, 0, 0, 1}, attrs: attrs}
	st.fc, st.size = m.fontOf(o.attrValue(attrs, "kCTFontAttributeName", "NSFontAttributeName", "NSFont"))
	if c := o.attrValue(attrs, "kCTForegroundColorAttributeName", "NSForegroundColorAttributeName", "NSColor", "CTForegroundColor"); c != 0 {
		if col, ok := cgColor(o, c); ok {
			st.color = col
		} else if col, ok := colorOf(o, c); ok {
			st.color = col
		}
	}
	return st
}

func (m *Machine) ctParagraphOf(attrs uint32) ctParagraph {
	p := ctParagraph{align: 4, lineHeightMult: 1}
	if v := m.objc.attrValue(attrs, "kCTParagraphStyleAttributeName", "NSParagraphStyleAttributeName", "NSParagraphStyle"); v != 0 {
		if ps, ok := m.objc.state[v].(*ctParagraph); ok {
			p = *ps
		}
	}
	return p
}

// ctLayout lays the characters [start, start+n) of an attributed string
// out in rect (Core Text coordinates).
func (m *Machine) ctLayout(as *attrString, start, n int, rect Rect) *ctFrame {
	o := m.objc
	u := o.strU(as.str)
	if n <= 0 || start+n > len(u) {
		n = len(u) - start
	}
	fr := &ctFrame{rect: rect, start: start}
	if n <= 0 {
		return fr
	}
	styleAt := func(i int) (ctStyle, int) { // style and the end of its run
		for _, r := range as.runs {
			if i >= r.start && i < r.start+r.n {
				return m.ctStyleOf(r.attrs), r.start + r.n
			}
		}
		next := len(u)
		for _, r := range as.runs {
			if r.start > i && r.start < next {
				next = r.start
			}
		}
		return m.ctStyleOf(0), next
	}
	// per character: rune, style index, advance
	type ch struct {
		r   rune
		st  int
		adv float32
	}
	var styles []ctStyle
	chars := make([]ch, 0, n)
	for i := start; i < start+n; {
		st, end := styleAt(i)
		styles = append(styles, st)
		si := len(styles) - 1
		for ; i < start+n && i < end; i++ {
			r := rune(u[i])
			chars = append(chars, ch{r: r, st: si})
		}
	}
	for i := range chars {
		st := styles[chars[i].st]
		g := st.fc.f.Glyph(chars[i].r)
		a := float32(st.fc.f.Advance(g))
		if i > 0 && chars[i-1].st == chars[i].st {
			a += float32(st.fc.f.Kern(st.fc.f.Glyph(chars[i-1].r), g))
		}
		chars[i].adv = a * st.fc.scale(st.size)
		if chars[i].r == '\n' || chars[i].r == '\r' || chars[i].r == 0x2028 || chars[i].r == 0x2029 {
			chars[i].adv = 0
		}
	}
	y := rect.H // the top, in Core Text coordinates (origin at the bottom left)
	i := 0
	paraStart := true
	for i < len(chars) {
		para := m.ctParagraphOf(styles[chars[i].st].attrs)
		indent := para.headIndent
		if paraStart {
			indent = para.firstIndent
			y -= para.paraBefore
		}
		width := rect.W - indent
		// take characters while they fit; break at the last space
		j, w, lastSpace := i, float32(0), -1
		hard := false
		for j < len(chars) {
			c := chars[j]
			if c.r == '\n' || c.r == '\r' || c.r == 0x2028 || c.r == 0x2029 {
				hard = true
				break
			}
			if w+c.adv > width && j > i && !unicode.IsSpace(c.r) {
				break
			}
			if unicode.IsSpace(c.r) {
				lastSpace = j
			}
			w += c.adv
			j++
		}
		end := j // exclusive end of the line's characters
		if !hard && j < len(chars) && lastSpace >= i && para.lineBreak != 1 {
			end = lastSpace + 1
		}
		if end == i {
			end = i + 1
		}
		line := &ctLine{start: start + i, align: para.align}
		// runs by style
		x := float32(0)
		for k := i; k < end; {
			sIdx := chars[k].st
			run := &ctRun{start: start + k, x: x, st: styles[sIdx]}
			for k < end && chars[k].st == sIdx {
				if r := chars[k].r; r != '\n' && r != '\r' && r != 0x2028 && r != 0x2029 {
					run.text = append(run.text, r)
					run.gadv = append(run.gadv, chars[k].adv)
				}
				run.w += chars[k].adv
				run.adv = append(run.adv, chars[k].adv)
				k++
			}
			run.n = start + k - run.start
			x += run.w
			line.runs = append(line.runs, run)
			line.ascent = max(line.ascent, run.st.fc.ascender(run.st.size))
			line.descent = max(line.descent, -run.st.fc.descender(run.st.size))
			line.leading = max(line.leading, run.st.fc.lineHeight(run.st.size)-run.st.fc.ascender(run.st.size)+run.st.fc.descender(run.st.size))
		}
		// trailing spaces don't count towards the width
		tw := x
		for k := end - 1; k >= i && unicode.IsSpace(chars[k].r); k-- {
			tw -= chars[k].adv
		}
		line.width = tw
		line.n = start + end - line.start
		if hard && end < len(chars) && end == j {
			line.n++ // the line ends with its newline
			end++
		}
		lh := (line.ascent + line.descent + line.leading) * para.lineHeightMult
		if para.minLineHeight > 0 {
			lh = max(lh, para.minLineHeight)
		}
		if para.maxLineHeight > 0 {
			lh = min(lh, para.maxLineHeight)
		}
		if len(fr.lines) == 0 {
			y -= line.ascent
		} else {
			y -= lh + para.lineSpacing
		}
		if y < -line.descent && len(fr.lines) > 0 && rect.H > 0 {
			break // no room for this line
		}
		ox := indent
		switch para.align {
		case 1:
			ox = rect.W - tw
		case 2:
			ox = indent + (width-tw)/2
		}
		line.origin = Point{ox, y}
		fr.lines = append(fr.lines, line)
		paraStart = hard
		if hard {
			y -= para.paraSpacing
		}
		i = end
	}
	if len(fr.lines) > 0 {
		last := fr.lines[len(fr.lines)-1]
		fr.n = last.start + last.n - start
	}
	return fr
}

// ctDrawLine draws a line with its origin at p (user space of c).
func ctDrawLine(c *cgContext, l *ctLine, p Point) {
	for _, r := range l.runs {
		if len(r.text) > 0 {
			drawRunes(c, r.st.fc, r.st.size, r.text, Point{p.X + r.x, p.Y}, r.st.color)
		}
	}
}

func ctLineBounds(l *ctLine) (w, asc, desc, lead float64) {
	return float64(l.width), float64(l.ascent), float64(l.descent), float64(l.leading)
}

var _ = math.Abs
