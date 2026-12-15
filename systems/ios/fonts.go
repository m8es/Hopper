package ios

import (
	_ "embed"
	"encoding/binary"
	"math"
	"path"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"

	"leapemu/ttf"
)

// Fonts and text drawing. Apps' own fonts (TrueType files in the bundle)
// are used by name; Apple's system fonts are stood in for by the Liberation
// fonts, whose letters have the widths of Helvetica/Arial and Times, so
// lines break where they would on an iPad.

//go:embed fonts/LiberationSans-Regular.ttf
var ttfSans []byte

//go:embed fonts/LiberationSans-Bold.ttf
var ttfSansBold []byte

//go:embed fonts/LiberationSerif-Regular.ttf
var ttfSerif []byte

//go:embed fonts/LiberationSerif-Bold.ttf
var ttfSerifBold []byte

var (
	builtinOnce  sync.Once
	builtinFaces [4]*ttf.Font // sans, sans bold, serif, serif bold
)

func builtins() [4]*ttf.Font {
	builtinOnce.Do(func() {
		for i, b := range [][]byte{ttfSans, ttfSansBold, ttfSerif, ttfSerifBold} {
			builtinFaces[i], _ = ttf.Parse(b)
		}
	})
	return builtinFaces
}

// face is a font to draw with: an outline font, and a slant for fonts
// asked for in italic when only an upright one is at hand.
type face struct {
	f    *ttf.Font
	skew float32
}

// fontState is a UIFont's state.
type fontState struct {
	name uint32
	size float32
	face face
}

func normFontName(s string) string {
	s = strings.ToLower(s)
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '_' {
			return -1
		}
		return r
	}, s)
}

// appFonts loads the TrueType fonts in the app's bundle, by their names.
func (m *Machine) appFonts() map[string]*ttf.Font {
	if m.fontsByName != nil {
		return m.fontsByName
	}
	m.fontsByName = map[string]*ttf.Font{}
	if m.App == nil {
		return m.fontsByName
	}
	for _, f := range m.App.Files() {
		ext := strings.ToLower(path.Ext(f))
		if ext != ".ttf" && ext != ".otf" && ext != ".ttc" {
			continue
		}
		b, err := m.App.ReadFile(f)
		if err != nil {
			continue
		}
		ft, err := ttf.Parse(b)
		if err != nil {
			continue // OpenType CFF outlines are not read
		}
		for _, n := range []string{ft.PSName, ft.Name, strings.TrimSuffix(path.Base(f), path.Ext(f))} {
			if n != "" {
				m.fontsByName[normFontName(n)] = ft
			}
		}
		if ft.Family != "" {
			if _, ok := m.fontsByName[normFontName(ft.Family)]; !ok || !ft.Bold && !ft.Italic {
				m.fontsByName[normFontName(ft.Family)] = ft
			}
		}
	}
	return m.fontsByName
}

var serifFamilies = []string{"times", "georgia", "palatino", "baskerville", "didot", "cochin", "bodoni",
	"hoefler", "garamond", "americantypewriter", "courier", "bookman", "charter", "serif", "minion", "caslon"}

// builtinIndex picks the stand-in system font for a font name (an index
// into builtins) and whether it is asked for in italic.
func builtinIndex(n string) (i int, italic bool) {
	n = normFontName(n)
	bold := strings.Contains(n, "bold") || strings.Contains(n, "heavy") || strings.Contains(n, "black") ||
		strings.Contains(n, "semibold") || strings.Contains(n, "medium")
	italic = strings.Contains(n, "italic") || strings.Contains(n, "oblique")
	if sans := strings.ReplaceAll(n, "sansserif", "sans"); true {
		for _, s := range serifFamilies {
			if strings.Contains(sans, s) {
				i = 2
				break
			}
		}
	}
	if bold {
		i++
	}
	return i, italic
}

// faceFor picks the face for a font name.
func (m *Machine) faceFor(name string) face {
	if f, ok := m.appFonts()[normFontName(name)]; ok {
		return face{f: f}
	}
	i, italic := builtinIndex(name)
	fc := face{f: builtins()[i]}
	if italic {
		fc.skew = 0.2
	}
	return fc
}

// The stand-in system fonts are also files, for apps that open a system
// font's file themselves: Unity finds it through the font descriptor's
// kCTFontURLAttribute, reads it with FreeType and keeps it only if its
// family is the one asked for. So each name asked for gets its own file:
// the stand-in with its name table saying that name.
const sysFontDir = "/System/Library/Fonts/Cache/"

// sysFontPath is the file of the stand-in for a font name.
func sysFontPath(name string) string {
	return sysFontDir + strings.NewReplacer("/", "_", "\x00", "").Replace(name) + ".ttf"
}

var (
	sysFontMu    sync.Mutex
	sysFontCache = map[string][]byte{}
)

// systemFontFile gives a stand-in font file's bytes.
func systemFontFile(p string) ([]byte, bool) {
	if !strings.HasPrefix(p, sysFontDir) || !strings.HasSuffix(p, ".ttf") || strings.Contains(p[len(sysFontDir):], "/") {
		return nil, false
	}
	name := strings.TrimSuffix(p[len(sysFontDir):], ".ttf")
	if name == "" {
		return nil, false
	}
	sysFontMu.Lock()
	defer sysFontMu.Unlock()
	if b, ok := sysFontCache[name]; ok {
		return b, true
	}
	i, _ := builtinIndex(name)
	sub := "Regular"
	if i%2 == 1 {
		sub = "Bold"
	}
	b := renameTTF([][]byte{ttfSans, ttfSansBold, ttfSerif, ttfSerifBold}[i], name, sub)
	if b == nil {
		return nil, false
	}
	sysFontCache[name] = b
	return b, true
}

// renameTTF gives a copy of a TrueType font whose name table names it
// family (with the subfamily sub); nil if the font can't be read.
func renameTTF(b []byte, family, sub string) []byte {
	be := binary.BigEndian
	if len(b) < 12 {
		return nil
	}
	n := int(be.Uint16(b[4:]))
	if len(b) < 12+16*n {
		return nil
	}
	full := family
	if sub != "Regular" {
		full += " " + sub
	}
	ps := strings.ReplaceAll(family, " ", "") + "-" + sub
	// the name table: Mac Roman and Windows Unicode records for family,
	// subfamily, full name and PostScript name
	ids := []struct {
		id uint16
		s  string
	}{{1, family}, {2, sub}, {4, full}, {6, ps}}
	var recs, store []byte
	rec := func(plat, enc, lang, id uint16, data []byte) {
		recs = be.AppendUint16(recs, plat)
		recs = be.AppendUint16(recs, enc)
		recs = be.AppendUint16(recs, lang)
		recs = be.AppendUint16(recs, id)
		recs = be.AppendUint16(recs, uint16(len(data)))
		recs = be.AppendUint16(recs, uint16(len(store)))
		store = append(store, data...)
	}
	for _, x := range ids {
		var mac []byte
		for _, r := range x.s {
			if r < 0x80 {
				mac = append(mac, byte(r))
			} else {
				mac = append(mac, '?')
			}
		}
		rec(1, 0, 0, x.id, mac)
	}
	for _, x := range ids {
		var w []byte
		for _, u := range utf16.Encode([]rune(x.s)) {
			w = be.AppendUint16(w, u)
		}
		rec(3, 1, 0x409, x.id, w)
	}
	name := be.AppendUint16(nil, 0)
	name = be.AppendUint16(name, uint16(len(recs)/12))
	name = be.AppendUint16(name, uint16(6+len(recs)))
	name = append(append(name, recs...), store...)

	out := append([]byte(nil), b[:12+16*n]...)
	for i := 0; i < n; i++ {
		r := out[12+16*i:]
		off, ln := be.Uint32(r[8:]), be.Uint32(r[12:])
		data := name
		if string(r[:4]) != "name" {
			if uint64(off)+uint64(ln) > uint64(len(b)) {
				return nil
			}
			data = b[off : off+ln]
		}
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		be.PutUint32(r[8:], uint32(len(out)))
		be.PutUint32(r[12:], uint32(len(data)))
		out = append(out, data...)
	}
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	return out
}

// fontOf is the face and size of a UIFont (or the system font at 17).
func (m *Machine) fontOf(font uint32) (face, float32) {
	if f, ok := m.objc.state[font].(*fontState); ok && f.face.f != nil {
		size := f.size
		if size <= 0 {
			size = 17
		}
		return f.face, size
	}
	return face{f: builtins()[0]}, 17
}

// metrics, in points at size
func (fc face) scale(size float32) float32 { return size / float32(fc.f.UnitsPerEm) }
func (fc face) ascender(size float32) float32 {
	return float32(fc.f.Ascent) * fc.scale(size)
}
func (fc face) descender(size float32) float32 { // negative
	return float32(fc.f.Descent) * fc.scale(size)
}
func (fc face) lineHeight(size float32) float32 {
	return float32(fc.f.Ascent-fc.f.Descent+fc.f.LineGap) * fc.scale(size)
}

// width is the advance of s at size.
func (fc face) width(s []rune, size float32) float32 {
	var w float32
	prev := -1
	for _, r := range s {
		g := fc.f.Glyph(r)
		if prev >= 0 {
			w += float32(fc.f.Kern(prev, g))
		}
		w += float32(fc.f.Advance(g))
		prev = g
	}
	return w * fc.scale(size)
}

// line breaking modes (UILineBreakMode / NSLineBreakMode)
const (
	breakWord = iota
	breakChar
	breakClip
	breakHead
	breakTail
	breakMiddle
)

// layoutText breaks s into lines no wider than width (0 = no limit), at
// most maxLines (0 = no limit), truncating the last with "…" for the
// truncating modes.
func (fc face) layoutText(s string, size, width float32, maxLines, mode int) [][]rune {
	var lines [][]rune
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		rs := []rune(para)
		if width <= 0 || mode == breakClip && maxLines == 1 {
			lines = append(lines, rs)
			continue
		}
		for len(rs) > 0 {
			// the longest prefix that fits, ending at a space if one can
			n := len(rs)
			if fc.width(rs, size) > width {
				lo, hi := 1, len(rs)
				for lo < hi { // largest count that fits
					mid := (lo + hi + 1) / 2
					if fc.width(rs[:mid], size) <= width {
						lo = mid
					} else {
						hi = mid - 1
					}
				}
				n = lo
				if mode != breakChar {
					for k := n; k > 0; k-- {
						if unicode.IsSpace(rs[k]) || k < len(rs) && unicode.IsSpace(rs[k-1]) {
							n = k
							break
						}
					}
				}
			}
			line := rs[:n]
			for len(line) > 0 && unicode.IsSpace(line[len(line)-1]) {
				line = line[:len(line)-1]
			}
			lines = append(lines, line)
			rs = rs[n:]
			for len(rs) > 0 && unicode.IsSpace(rs[0]) {
				rs = rs[1:]
			}
		}
	}
	if maxLines > 0 && len(lines) > maxLines {
		last := append([]rune(nil), lines[maxLines-1]...)
		lines = lines[:maxLines]
		if mode == breakTail || mode == breakWord && maxLines == 1 {
			for len(last) > 0 && fc.width(append(append([]rune(nil), last...), '…'), size) > width && width > 0 {
				last = last[:len(last)-1]
			}
			last = append(last, '…')
		}
		lines[maxLines-1] = last
	}
	if width > 0 && (mode == breakTail || mode == breakMiddle || mode == breakHead) {
		for i, l := range lines {
			if fc.width(l, size) > width {
				for len(l) > 0 && fc.width(append(append([]rune(nil), l...), '…'), size) > width {
					l = l[:len(l)-1]
				}
				lines[i] = append(l, '…')
			}
		}
	}
	return lines
}

// glyph masks, by font, glyph, pixel size (quarter pixels) and quarter-
// pixel offset
type glyphKey struct {
	f       *ttf.Font
	g       int
	size4   int
	sub     int
	skew100 int
}

var (
	glyphMu    sync.Mutex
	glyphCache = map[glyphKey]ttf.Mask{}
)

func glyphMask(fc face, g int, px float32, sub int) ttf.Mask {
	k := glyphKey{fc.f, g, int(px*4 + 0.5), sub, int(fc.skew * 100)}
	glyphMu.Lock()
	defer glyphMu.Unlock()
	if mk, ok := glyphCache[k]; ok {
		return mk
	}
	if len(glyphCache) > 20000 {
		glyphCache = map[glyphKey]ttf.Mask{}
	}
	mk := fc.f.Draw(g, float32(k.size4)/4, float32(sub)/4, 1, fc.skew)
	glyphCache[k] = mk
	return mk
}

// drawRunes draws a line of text with its baseline starting at p (user
// space of c), in colour col. Glyphs are drawn upright in device space at
// the size the context's transform gives them.
func drawRunes(c *cgContext, fc face, size float32, rs []rune, p Point, col [4]float32) {
	t := c.gs.ctm
	sc := float32(math.Sqrt(math.Abs(float64(t.A*t.D - t.B*t.C))))
	if sc == 0 || fc.f == nil {
		return
	}
	px := size * sc
	if px < 1 || px > 1000 {
		return
	}
	col[3] *= c.gs.alpha
	clip := Rect{0, 0, float32(c.bm.w), float32(c.bm.h)}
	if c.gs.clip.W > 0 && c.gs.clip.H > 0 {
		clip = c.gs.clip
	}
	x0, y0 := int(math.Max(0, math.Floor(float64(clip.X)))), int(math.Max(0, math.Floor(float64(clip.Y))))
	x1 := int(math.Min(float64(c.bm.w), math.Ceil(float64(clip.X+clip.W))))
	y1 := int(math.Min(float64(c.bm.h), math.Ceil(float64(clip.Y+clip.H))))
	pr, pg, pb, pa := col[0]*col[3], col[1]*col[3], col[2]*col[3], col[3]
	var adv float32
	prev := -1
	usc := fc.scale(size)
	for _, r := range rs {
		g := fc.f.Glyph(r)
		if prev >= 0 {
			adv += float32(fc.f.Kern(prev, g)) * usc
		}
		prev = g
		d := t.apply(Point{p.X + adv, p.Y})
		adv += float32(fc.f.Advance(g)) * usc
		if r == ' ' || r == '\t' {
			continue
		}
		ix := int(math.Floor(float64(d.X)))
		sub := int((d.X - float32(ix)) * 4)
		iy := int(math.Round(float64(d.Y)))
		mk := glyphMask(fc, g, px, sub)
		for j := 0; j < mk.H; j++ {
			y := iy + mk.Y + j
			if y < y0 || y >= y1 {
				continue
			}
			row := mk.Alpha[j*mk.W : (j+1)*mk.W]
			for i, a := range row {
				x := ix + mk.X + i
				if a == 0 || x < x0 || x >= x1 {
					continue
				}
				f := float32(a) / 255
				c.bm.over(y*c.bm.stride+x*4, pr*f, pg*f, pb*f, pa*f)
			}
		}
	}
}

// text alignment (NSTextAlignment as UIKit numbers it)
const (
	alignLeft = iota
	alignCenter
	alignRight
	alignJustified
	alignNatural
)

// drawTextIn draws s inside r (user space) from the top, wrapped, aligned.
// It returns the size used.
func drawTextIn(c *cgContext, fc face, size float32, s string, r Rect, mode, align, maxLines int, col [4]float32) (float32, float32) {
	lines := fc.layoutText(s, size, r.W, maxLines, mode)
	lh := fc.lineHeight(size)
	asc := fc.ascender(size)
	var wmax float32
	for i, l := range lines {
		top := r.Y + float32(i)*lh
		if r.H > 0 && top+lh > r.Y+r.H+lh*0.25 && i > 0 {
			break
		}
		w := fc.width(l, size)
		wmax = max(wmax, w)
		x := r.X
		switch align {
		case alignCenter:
			x += (r.W - w) / 2
		case alignRight:
			x += r.W - w
		}
		if c != nil {
			drawRunes(c, fc, size, l, Point{x, top + asc}, col)
		}
	}
	h := float32(len(lines)) * lh
	if r.H > 0 && h > r.H {
		h = float32(int(r.H/lh)) * lh
	}
	return wmax, h
}

// measureText is the size s takes wrapped to width (0: one line each).
func measureText(fc face, size float32, s string, width float32, mode, maxLines int) (float32, float32) {
	lines := fc.layoutText(s, size, width, maxLines, mode)
	var w float32
	for _, l := range lines {
		w = max(w, fc.width(l, size))
	}
	return float32(math.Ceil(float64(w))), float32(math.Ceil(float64(float32(len(lines)) * fc.lineHeight(size))))
}

// utf16Runes decodes UTF-16 (surrogate pairs included).
func utf16Runes(u []uint16) []rune { return utf16.Decode(u) }

// systemFont is a stand-in system font file for an iOS app (Android apps
// have their own fonts).
func (m *Machine) systemFont(p string) ([]byte, bool) {
	if m.Android != nil {
		return nil, false
	}
	return systemFontFile(path.Clean(p))
}
