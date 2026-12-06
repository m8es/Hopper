package ios

// UIWebView: there is no web engine, but apps mostly show local pages of
// formatted text in one (licence agreements, credits, help). Those are
// laid out here from their HTML and simple CSS — paragraphs, headings,
// line breaks, bold and italic, colours, sizes, alignment — drawn with
// Hopper's fonts and scrolled by dragging. Scripts, images and links are
// not handled.

import (
	"html"
	"path"
	"strconv"
	"strings"
)

type webStyle struct {
	color   [4]float32
	size    float32
	bold    bool
	italic  bool
	serif   bool
	align   int // 0 left, 1 centre, 2 right
	marginB float32
	hasMarg bool
	indent  float32
}

type webPiece struct {
	text  []rune
	st    webStyle
	space bool // a space comes before it
}

type webBlock struct {
	pieces []webPiece
	st     webStyle
	br     bool // a line break, not a paragraph
}

type webLine struct {
	y     float32 // top
	base  float32 // baseline, from the top of the page
	items []webItem
}

type webItem struct {
	x  float32
	pc webPiece
}

type webView struct {
	blocks   []webBlock
	bg       [4]float32
	hasBg    bool
	lines    []webLine
	layoutW  float32
	height   float32
	scroll   float32
	touchY   float32
	delegate uint32
	loaded   bool
}

type cssRule struct {
	sel   string // "tag", ".cls", "tag.cls"
	spec  int
	decls map[string]string
}

func parseCSS(s string) []cssRule {
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			break
		}
		j := strings.Index(s[i+2:], "*/")
		if j < 0 {
			s = s[:i]
			break
		}
		s = s[:i] + s[i+2+j+2:]
	}
	var rules []cssRule
	for {
		i := strings.IndexByte(s, '{')
		if i < 0 {
			break
		}
		j := strings.IndexByte(s[i:], '}')
		if j < 0 {
			break
		}
		sels, body := s[:i], s[i+1:i+j]
		s = s[i+j+1:]
		decls := map[string]string{}
		for _, d := range strings.Split(body, ";") {
			if k := strings.IndexByte(d, ':'); k > 0 {
				decls[strings.ToLower(strings.TrimSpace(d[:k]))] = strings.TrimSpace(d[k+1:])
			}
		}
		for _, sel := range strings.Split(sels, ",") {
			f := strings.Fields(strings.ToLower(sel))
			if len(f) == 0 {
				continue
			}
			last := f[len(f)-1] // descendant selectors: the last part only
			spec := 1
			if strings.Contains(last, ".") {
				spec = 10
				if !strings.HasPrefix(last, ".") {
					spec = 11
				}
			}
			rules = append(rules, cssRule{sel: last, spec: spec, decls: decls})
		}
	}
	return rules
}

var cssNamed = map[string][3]float32{
	"black": {0, 0, 0}, "white": {1, 1, 1}, "red": {1, 0, 0}, "green": {0, 0.5, 0}, "blue": {0, 0, 1},
	"yellow": {1, 1, 0}, "gray": {0.5, 0.5, 0.5}, "grey": {0.5, 0.5, 0.5}, "silver": {0.75, 0.75, 0.75},
	"navy": {0, 0, 0.5}, "maroon": {0.5, 0, 0}, "purple": {0.5, 0, 0.5}, "orange": {1, 0.65, 0},
	"teal": {0, 0.5, 0.5}, "lime": {0, 1, 0}, "aqua": {0, 1, 1}, "fuchsia": {1, 0, 1}, "olive": {0.5, 0.5, 0},
}

func cssColor(v string) ([4]float32, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if c, ok := cssNamed[v]; ok {
		return [4]float32{c[0], c[1], c[2], 1}, true
	}
	if strings.HasPrefix(v, "#") {
		h := v[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) == 6 {
			if n, err := strconv.ParseUint(h, 16, 32); err == nil {
				return [4]float32{float32(n>>16&255) / 255, float32(n>>8&255) / 255, float32(n&255) / 255, 1}, true
			}
		}
		return [4]float32{}, false
	}
	if strings.HasPrefix(v, "rgb") {
		i, j := strings.IndexByte(v, '('), strings.IndexByte(v, ')')
		if i < 0 || j < i {
			return [4]float32{}, false
		}
		p := strings.Split(v[i+1:j], ",")
		if len(p) < 3 {
			return [4]float32{}, false
		}
		c := [4]float32{0, 0, 0, 1}
		for k := 0; k < len(p) && k < 4; k++ {
			x := strings.TrimSpace(p[k])
			f, _ := strconv.ParseFloat(strings.TrimSuffix(x, "%"), 64)
			if strings.HasSuffix(x, "%") {
				f = f * 255 / 100
			}
			if k < 3 {
				c[k] = float32(f / 255)
			} else {
				c[3] = float32(f)
			}
		}
		return c, true
	}
	return [4]float32{}, false
}

// cssLength reads a length in CSS pixels (points on iOS); em is relative
// to cur.
func cssLength(v string, cur float32) (float32, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	unit := 1.0
	switch {
	case strings.HasSuffix(v, "px"):
		v = v[:len(v)-2]
	case strings.HasSuffix(v, "pt"):
		v, unit = v[:len(v)-2], 4.0/3
	case strings.HasSuffix(v, "em"):
		v, unit = v[:len(v)-2], float64(cur)
	case strings.HasSuffix(v, "%"):
		v, unit = v[:len(v)-1], float64(cur)/100
	}
	switch v {
	case "small":
		return 13, true
	case "medium":
		return 16, true
	case "large":
		return 18, true
	case "x-large":
		return 24, true
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, false
	}
	return float32(f * unit), true
}

func (st *webStyle) apply(decls map[string]string) {
	for k, v := range decls {
		lv := strings.ToLower(v)
		switch k {
		case "color":
			if c, ok := cssColor(v); ok {
				st.color = c
			}
		case "font-size":
			if n, ok := cssLength(v, st.size); ok && n > 0 {
				st.size = n
			}
		case "font-weight":
			n, _ := strconv.Atoi(lv)
			st.bold = lv == "bold" || lv == "bolder" || n >= 600
		case "font-style":
			st.italic = lv == "italic" || lv == "oblique"
		case "font-family":
			st.serif = isSerif(lv)
		case "text-align":
			switch lv {
			case "center":
				st.align = 1
			case "right":
				st.align = 2
			default:
				st.align = 0
			}
		case "margin-bottom":
			if n, ok := cssLength(v, st.size); ok {
				st.marginB, st.hasMarg = n, true
			}
		case "margin":
			f := strings.Fields(v)
			b := ""
			switch len(f) {
			case 1, 2:
				b = f[0]
			case 3, 4:
				b = f[2]
			}
			if n, ok := cssLength(b, st.size); ok {
				st.marginB, st.hasMarg = n, true
			}
		case "font":
			for _, t := range strings.Fields(strings.ReplaceAll(v, ",", " ")) {
				lt := strings.ToLower(t)
				switch {
				case lt == "bold":
					st.bold = true
				case lt == "italic":
					st.italic = true
				case lt[0] >= '0' && lt[0] <= '9':
					if i := strings.IndexByte(lt, '/'); i > 0 {
						lt = lt[:i]
					}
					if n, ok := cssLength(lt, st.size); ok && n > 0 {
						st.size = n
					}
				default:
					if isSerif(lt) {
						st.serif = true
					} else if lt == "helvetica" || lt == "arial" || lt == "sans-serif" || lt == "verdana" {
						st.serif = false
					}
				}
			}
		}
	}
}

func isSerif(family string) bool {
	family = strings.ToLower(family)
	if strings.Contains(family, "sans") {
		return false
	}
	for _, s := range serifFamilies {
		if strings.Contains(family, s) {
			return true
		}
	}
	return false
}

type htmlTok struct {
	tag     string // lower case; "" for text
	closing bool
	attrs   map[string]string
	text    string
}

func tokenizeHTML(s string) []htmlTok {
	var out []htmlTok
	for len(s) > 0 {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			out = append(out, htmlTok{text: s})
			break
		}
		if i > 0 {
			out = append(out, htmlTok{text: s[:i]})
		}
		s = s[i:]
		if strings.HasPrefix(s, "<!--") {
			j := strings.Index(s, "-->")
			if j < 0 {
				break
			}
			s = s[j+3:]
			continue
		}
		j := strings.IndexByte(s, '>')
		if j < 0 {
			break
		}
		body := s[1:j]
		s = s[j+1:]
		t := htmlTok{attrs: map[string]string{}}
		if strings.HasPrefix(body, "/") {
			t.closing = true
			body = body[1:]
		}
		body = strings.TrimSuffix(strings.TrimSpace(body), "/")
		n := strings.IndexAny(body, " \t\r\n")
		if n < 0 {
			n = len(body)
		}
		t.tag = strings.ToLower(body[:n])
		rest := body[n:]
		for {
			rest = strings.TrimLeft(rest, " \t\r\n")
			if rest == "" {
				break
			}
			k := strings.IndexAny(rest, "= \t\r\n")
			if k < 0 {
				t.attrs[strings.ToLower(rest)] = ""
				break
			}
			name := strings.ToLower(rest[:k])
			rest = strings.TrimLeft(rest[k:], " \t\r\n")
			if !strings.HasPrefix(rest, "=") {
				t.attrs[name] = ""
				continue
			}
			rest = strings.TrimLeft(rest[1:], " \t\r\n")
			var val string
			if len(rest) > 0 && (rest[0] == '"' || rest[0] == '\'') {
				q := rest[0]
				e := strings.IndexByte(rest[1:], q)
				if e < 0 {
					val, rest = rest[1:], ""
				} else {
					val, rest = rest[1:1+e], rest[2+e:]
				}
			} else {
				e := strings.IndexAny(rest, " \t\r\n")
				if e < 0 {
					e = len(rest)
				}
				val, rest = rest[:e], rest[e:]
			}
			t.attrs[name] = html.UnescapeString(val)
		}
		if t.tag == "" {
			continue
		}
		if !t.closing && (t.tag == "script" || t.tag == "style" || t.tag == "title") {
			e := strings.Index(strings.ToLower(s), "</"+t.tag)
			inner := s
			if e >= 0 {
				inner = s[:e]
				s = s[e:]
			} else {
				s = ""
			}
			if t.tag == "style" {
				t.text = inner
				out = append(out, t)
			}
			continue
		}
		out = append(out, t)
	}
	return out
}

var webBlockTags = map[string]bool{"p": true, "div": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"li": true, "tr": true, "table": true, "ul": true, "ol": true, "blockquote": true, "center": true, "hr": true, "body": true,
	"dt": true, "dd": true, "dl": true, "section": true, "article": true, "header": true, "footer": true, "pre": true}

// parsePage turns HTML (and its style sheets, read through load) into
// blocks of styled text.
func parsePage(src string, load func(href string) string) (blocks []webBlock, bg [4]float32, hasBg bool) {
	toks := tokenizeHTML(src)
	var rules []cssRule
	for _, t := range toks {
		if t.tag == "style" && !t.closing {
			rules = append(rules, parseCSS(t.text)...)
		}
		if t.tag == "link" && strings.Contains(strings.ToLower(t.attrs["rel"]), "stylesheet") && load != nil {
			rules = append(rules, parseCSS(load(t.attrs["href"]))...)
		}
	}
	styleFor := func(parent webStyle, t htmlTok) webStyle {
		st := parent
		st.hasMarg = false
		switch t.tag {
		case "b", "strong", "th":
			st.bold = true
		case "i", "em", "cite":
			st.italic = true
		case "h1":
			st.size, st.bold = parent.size*2, true
		case "h2":
			st.size, st.bold = parent.size*1.5, true
		case "h3":
			st.size, st.bold = parent.size*1.17, true
		case "h4", "h5", "h6":
			st.bold = true
		case "small":
			st.size = parent.size * 0.83
		case "big":
			st.size = parent.size * 1.2
		case "center":
			st.align = 1
		case "li", "blockquote", "dd":
			st.indent = parent.indent + 20
		case "font":
			if c, ok := cssColor(t.attrs["color"]); ok {
				st.color = c
			}
			if f := t.attrs["face"]; f != "" {
				st.serif = isSerif(f)
			}
			if sz, err := strconv.Atoi(t.attrs["size"]); err == nil {
				st.size = []float32{10, 10, 13, 16, 18, 24, 32, 48}[min(max(sz, 0), 7)]
			}
		}
		if a := strings.ToLower(t.attrs["align"]); a != "" {
			st.apply(map[string]string{"text-align": a})
		}
		classes := strings.Fields(strings.ToLower(t.attrs["class"]))
		for _, spec := range []int{1, 10, 11} {
			for _, r := range rules {
				if r.spec != spec {
					continue
				}
				ok := false
				switch spec {
				case 1:
					ok = r.sel == t.tag || r.sel == "*"
				default:
					tag, cls, _ := strings.Cut(r.sel, ".")
					if spec == 11 && tag != t.tag {
						break
					}
					for _, c := range classes {
						if c == cls {
							ok = true
						}
					}
				}
				if ok {
					st.apply(r.decls)
				}
			}
		}
		if s := t.attrs["style"]; s != "" {
			rs := parseCSS("x{" + s + "}")
			if len(rs) > 0 {
				st.apply(rs[0].decls)
			}
		}
		return st
	}

	base := webStyle{color: [4]float32{0, 0, 0, 1}, size: 16, serif: true}
	stack := []webStyle{base}
	tags := []string{""}
	cur := &webBlock{st: base}
	space := false
	flush := func(br bool) {
		if len(cur.pieces) > 0 || br {
			cur.br = br && len(cur.pieces) == 0
			blocks = append(blocks, *cur)
		}
		cur = &webBlock{st: stack[len(stack)-1]}
		space = false
	}
	for _, t := range toks {
		top := stack[len(stack)-1]
		switch {
		case t.tag == "":
			txt := html.UnescapeString(t.text)
			words := strings.FieldsFunc(txt, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' })
			lead := len(txt) > 0 && strings.ContainsRune(" \t\r\n", rune(txt[0]))
			trail := len(txt) > 0 && strings.ContainsRune(" \t\r\n", rune(txt[len(txt)-1]))
			if len(words) == 0 {
				if lead {
					space = true
				}
				continue
			}
			for i, w := range words {
				sp := space || lead || i > 0
				if len(cur.pieces) == 0 {
					sp = false
				}
				cur.pieces = append(cur.pieces, webPiece{text: []rune(w), st: top, space: sp})
				lead = false
				space = false
			}
			space = trail
		case t.tag == "br":
			if len(cur.pieces) == 0 {
				blocks = append(blocks, webBlock{st: top, br: true})
			} else {
				flush(false)
				blocks[len(blocks)-1].br = true // ends a line, not a paragraph
			}
		case t.tag == "body" && !t.closing:
			st := styleFor(top, t)
			if c, ok := cssColor(t.attrs["bgcolor"]); ok {
				bg, hasBg = c, true
			}
			for _, r := range rules {
				if r.sel == "body" || r.sel == "html" {
					if v, ok := r.decls["background-color"]; ok {
						if c, ok := cssColor(v); ok {
							bg, hasBg = c, true
						}
					}
					if v, ok := r.decls["background"]; ok {
						if c, ok := cssColor(strings.Fields(v + " x")[0]); ok {
							bg, hasBg = c, true
						}
					}
				}
			}
			stack = append(stack, st)
			tags = append(tags, t.tag)
			cur.st = st
		case t.tag == "style" || t.tag == "link" || t.tag == "meta" || t.tag == "img" || t.tag == "input":
		case t.closing:
			if webBlockTags[t.tag] {
				flush(false)
			}
			for i := len(tags) - 1; i > 0; i-- {
				if tags[i] == t.tag {
					stack, tags = stack[:i], tags[:i]
					break
				}
			}
			if webBlockTags[t.tag] {
				cur.st = stack[len(stack)-1]
			}
		default:
			st := styleFor(top, t)
			if webBlockTags[t.tag] {
				flush(false)
				cur.st = st
			}
			if t.tag == "hr" {
				continue
			}
			if t.tag == "li" {
				cur.pieces = append(cur.pieces, webPiece{text: []rune("•"), st: st})
			}
			stack = append(stack, st)
			tags = append(tags, t.tag)
		}
	}
	flush(false)
	return blocks, bg, hasBg
}

func (m *Machine) webFace(st webStyle) face {
	name := "Helvetica"
	if st.serif {
		name = "Times New Roman"
	}
	if st.bold {
		name += " Bold"
	}
	if st.italic {
		name += " Italic"
	}
	return m.faceFor(name)
}

// layoutPage breaks the blocks into lines for a page width.
func (m *Machine) layoutPage(w *webView, width float32) {
	const pad = 8
	w.lines = w.lines[:0]
	y := float32(pad)
	for _, b := range w.blocks {
		if b.br && len(b.pieces) == 0 {
			fc := m.webFace(b.st)
			y += fc.lineHeight(b.st.size)
			continue
		}
		left := pad + b.st.indent
		avail := width - left - pad
		var line []webItem
		var lw float32
		emit := func() {
			if len(line) == 0 {
				return
			}
			var asc, desc float32
			for _, it := range line {
				fc := m.webFace(it.pc.st)
				asc = max(asc, fc.ascender(it.pc.st.size))
				desc = max(desc, -fc.descender(it.pc.st.size))
			}
			shift := float32(0)
			switch b.st.align {
			case 1:
				shift = (avail - lw) / 2
			case 2:
				shift = avail - lw
			}
			for i := range line {
				line[i].x += shift
			}
			w.lines = append(w.lines, webLine{y: y, base: y + asc, items: line})
			y += (asc + desc) * 1.15
			line, lw = nil, 0
		}
		for _, pc := range b.pieces {
			fc := m.webFace(pc.st)
			pw := fc.width(pc.text, pc.st.size)
			sw := float32(0)
			if pc.space && len(line) > 0 {
				sw = fc.width([]rune{' '}, pc.st.size)
			}
			if len(line) > 0 && lw+sw+pw > avail {
				emit()
				sw = 0
			}
			line = append(line, webItem{x: left + lw + sw, pc: pc})
			lw += sw + pw
		}
		emit()
		if !b.br {
			if b.st.hasMarg {
				y += b.st.marginB
			} else {
				y += b.st.size * 0.8
			}
		}
	}
	w.height = y + pad
	w.layoutW = width
}

func init() { extraRegistrations = append(extraRegistrations, registerWebView) }

func registerWebView(m *Machine) {
	o := m.objc
	web := o.hosts["UIWebView"]
	if web == nil {
		return
	}
	webs := map[uint32]*webView{} // o.state holds the view's own state
	get := func(self uint32) *webView {
		if w, ok := webs[self]; ok {
			return w
		}
		w := &webView{}
		webs[self] = w
		return w
	}
	if d := o.hosts["UIView"].inst["dealloc"]; d != nil {
		web.inst["dealloc"] = func(m *Machine, self, sel uint32) {
			delete(webs, self)
			d(m, self, sel)
		}
	}
	show := func(m *Machine, self uint32, src, dir string) {
		w := get(self)
		w.blocks, w.bg, w.hasBg = parsePage(src, func(href string) string {
			if href == "" || strings.Contains(href, "://") {
				return ""
			}
			p := href
			if !strings.HasPrefix(p, "/") {
				p = path.Join(dir, p)
			}
			b, err := m.readGuestFile(p)
			if err != nil {
				return ""
			}
			return string(b)
		})
		w.lines, w.layoutW, w.scroll, w.loaded = nil, 0, 0, true
		o.viewOf(self).l.needsDraw = true
		if d := w.delegate; d != 0 {
			for _, s := range []string{"webViewDidStartLoad:", "webViewDidFinishLoad:"} {
				if r, _ := o.msgSend(d, "respondsToSelector:", o.sel(s)); r != 0 {
					o.retain(self)
					o.retain(d)
					m.later = append(m.later, delayed{at: m.clock() + 0.05, target: d, sel: s, arg: self})
				}
			}
		}
	}
	web.inst["loadRequest:"] = func(m *Machine, self, sel uint32) {
		w := get(self)
		req := m.Arg(2)
		if d := w.delegate; d != 0 {
			if r, _ := o.msgSend(d, "respondsToSelector:", o.sel("webView:shouldStartLoadWithRequest:navigationType:")); r != 0 {
				if ok, _ := o.msgSend(d, "webView:shouldStartLoadWithRequest:navigationType:", self, req, 5); ok&0xff == 0 {
					return
				}
			}
		}
		u, _ := o.msgSend(req, "URL")
		if fu, _ := o.msgSend(u, "isFileURL"); fu&0xff == 0 {
			// no network: the load fails, as when offline
			if d := w.delegate; d != 0 {
				if r, _ := o.msgSend(d, "respondsToSelector:", o.sel("webView:didFailLoadWithError:")); r != 0 {
					e, _ := o.msgSend(o.hosts["NSError"].cls, "errorWithDomain:code:userInfo:", o.autorelease(o.newString("NSURLErrorDomain")), uint32(0xfffffc0f), 0) // -1009
					o.retain(self)
					o.retain(d)
					o.retain(e)
					m.later = append(m.later, delayed{at: m.clock() + 0.1, target: d, sel: "webView:didFailLoadWithError:", arg: self, arg2: e, nargs: 2})
				}
			}
			return
		}
		p, _ := o.msgSend(u, "path")
		ps := o.str(p)
		if ps == "" {
			return
		}
		b, err := m.readGuestFile(ps)
		if err != nil {
			return
		}
		show(m, self, string(b), path.Dir(ps))
	}
	web.inst["loadHTMLString:baseURL:"] = func(m *Machine, self, sel uint32) {
		dir := ""
		if u := m.Arg(3); u != 0 {
			p, _ := o.msgSend(u, "path")
			dir = o.str(p)
		}
		show(m, self, string(utf16Runes(o.strU(m.Arg(2)))), dir)
	}
	web.inst["loadData:MIMEType:textEncodingName:baseURL:"] = func(m *Machine, self, sel uint32) {
		dir := ""
		if u := m.Arg(5); u != 0 {
			p, _ := o.msgSend(u, "path")
			dir = o.str(p)
		}
		show(m, self, string(o.dataBytes(m.Arg(2))), dir)
	}
	web.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { get(self).delegate = m.Arg(2) }
	web.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(get(self).delegate) }
	web.inst["drawRect:"] = func(m *Machine, self, sel uint32) {
		w := get(self)
		cx := m.currentContext()
		if cx == nil || !w.loaded {
			return
		}
		b := o.viewOf(self).l.bounds
		if w.hasBg {
			bg := w.bg
			bg[3] *= cx.gs.alpha
			fillRect(cx.bm, b, cx.gs.ctm, bg, cx.gs.clip)
		}
		if w.layoutW != b.W {
			m.layoutPage(w, b.W)
		}
		for _, ln := range w.lines {
			top := ln.y - w.scroll
			if top > b.H || top+60 < 0 {
				continue
			}
			for _, it := range ln.items {
				drawRunes(cx, m.webFace(it.pc.st), it.pc.st.size, it.pc.text, Point{b.X + it.x, b.Y + ln.base - w.scroll}, it.pc.st.color)
			}
		}
	}
	touchY := func(m *Machine, self uint32) (float32, bool) {
		t, _ := o.msgSend(m.Arg(2), "anyObject")
		ts, ok := o.state[t].(*touchState)
		if !ok {
			return 0, false
		}
		return m.screenToLayer(o.viewOf(self).l, ts.loc).Y, true
	}
	web.inst["touchesBegan:withEvent:"] = func(m *Machine, self, sel uint32) {
		if y, ok := touchY(m, self); ok {
			get(self).touchY = y
		}
	}
	web.inst["touchesMoved:withEvent:"] = func(m *Machine, self, sel uint32) {
		y, ok := touchY(m, self)
		if !ok {
			return
		}
		w := get(self)
		b := o.viewOf(self).l.bounds
		w.scroll -= y - w.touchY
		w.touchY = y
		w.scroll = max(0, min(w.scroll, w.height-b.H))
		o.viewOf(self).l.needsDraw = true
	}
	web.inst["touchesEnded:withEvent:"] = func(m *Machine, self, sel uint32) {}
	web.inst["touchesCancelled:withEvent:"] = web.inst["touchesEnded:withEvent:"]
	web.inst["isLoading"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
}
