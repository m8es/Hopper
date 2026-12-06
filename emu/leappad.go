package emu

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"leapemu/systems/leappad"
)

// The original LeapPad (1999-2004) behind the same Session as the other
// consoles. It has no screen: Hopper shows the open book from page pictures
// the owner supplies, one picture per spread, in a folder named after the
// cartridge file next to it (Cartridges\LeapPad\<name>\). Touching the
// picture is touching the page with the pen; turning the page is the "page"
// buttons (then touch GO, as on the real LeapPad).

const (
	padW, padH = 1600, 1250 // the picture Hopper draws: the open book
)

type padCore struct {
	m       *leappad.Machine
	pages   []image.Image
	names   []string
	cur     int
	pix     []byte
	picGen  uint64
	dirty   bool // the picture must be redrawn
	frames  uint64
	eeFile  string
	pagesAt string
	rect    image.Rectangle // where the page picture is drawn

	showAreas bool            // outline the book's touch areas on the picture
	areas     []leappad.Shape // as last found
	areasAt   uint64          // frame at which to look for them again (0: not due)
	penWas    bool
	areasBusy bool // being looked for
	speaking  bool // the book is saying something (shown, as it can't be heard yet)
	spreadSeq int  // the book's spread changes already followed
	tapLeft   int  // frames left of a tap Hopper makes (PadGo)

	goSpots map[string]leappad.GoSpot // where GO is for each spread (found by trying the book's margin buttons)
	goTries int
	goBusy  bool

	penShown bool    // draw the pen on the picture
	penDown  bool    // touching (else hovering just after a touch)
	penX     float64 // where, in picture pixels
	penY     float64
	penFade  int // frames the pen stays after it is lifted
}

// LeapPadPagesDir is where the page pictures of the cartridge at cartPath go.
func LeapPadPagesDir(cartPath string) string {
	return strings.TrimSuffix(cartPath, filepath.Ext(cartPath))
}

// FindLeapPadBase looks through the files in dir (the LeapPad's firmware
// folder) for a base unit ROM dump (the LFC speech codebook at 0x900) and
// returns it. Failing that it returns, as codebook, a valid codebook found
// anywhere in another dump (a Leapster BIOS holds the same one).
func FindLeapPadBase(dir string) (rom, codebook []byte, name string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, ""
	}
	var cb []byte
	var cbName string
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Size() < leappad.CodebookOffset+leappad.CodebookSize || info.Size() > 64<<20 {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if leappad.ValidCodebook(b[leappad.CodebookOffset:]) && len(b) <= 4<<20 {
			return b, nil, e.Name()
		}
		if cb == nil {
			for off := 0; off+leappad.CodebookSize <= len(b); off += 0x10 {
				if leappad.ValidCodebook(b[off:]) {
					cb, cbName = b[off:off+leappad.CodebookSize], e.Name()
					break
				}
			}
		}
	}
	return nil, cb, cbName
}

// StartLeapPad starts the LeapPad with the book cartridge at path; storageDir
// keeps the LeapPad's memory (pen calibration and saved progress);
// firmwareDir may hold the base unit's ROM, for the speech codebook.
func StartLeapPad(path, storageDir string, firmwareDir ...string) (*Session, error) {
	cart, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !isLeapPadCart(cart) {
		return nil, errors.New(filepath.Base(path) + " is not a LeapPad book cartridge")
	}
	m := leappad.New(cart)
	if len(firmwareDir) > 0 {
		if rom, cb, _ := FindLeapPadBase(firmwareDir[0]); rom != nil {
			m.UseBaseROM(rom)
		} else {
			m.Codebook = cb
		}
	}
	c := &padCore{m: m, pagesAt: LeapPadPagesDir(path), dirty: true}
	if err := os.MkdirAll(storageDir, 0o755); err == nil {
		c.eeFile = filepath.Join(storageDir, safeName(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))+".eeprom")
		if b, err := os.ReadFile(c.eeFile); err == nil && len(b) == len(m.EE.Data) {
			copy(m.EE.Data, b)
		}
	}
	c.loadPages()
	c.loadAlign()
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: padW, nativeH: padH}
	s.lp = c
	s.cartName = filepath.Base(path)
	go s.padLoop()
	return s, nil
}

// loadAlign reads align.txt from the pictures folder, if there is one: five
// numbers (AX LeftX RightX AY Y, see leappad.PenGeom) for scans framed
// differently from a whole flat spread with its margins.
func (c *padCore) loadAlign() {
	b, err := os.ReadFile(filepath.Join(c.pagesAt, "align.txt"))
	if err != nil {
		return
	}
	var g leappad.PenGeom
	// an optional sixth number moves the right page (leappad.PenGeom.RightDY)
	if n, _ := fmt.Sscan(string(b), &g.AX, &g.LeftX, &g.RightX, &g.AY, &g.Y, &g.RightDY); n >= 5 && g.AX > 0 && g.AY > 0 {
		c.m.Geom = g
	}
}

// loadPages reads the page pictures, in file name order.
func (c *padCore) loadPages() {
	ents, err := os.ReadDir(c.pagesAt)
	if err != nil {
		return
	}
	var names []string
	for _, e := range ents {
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".png", ".jpg", ".jpeg":
			names = append(names, e.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool { return natLess(names[i], names[j]) })
	c.names = names
	c.pages = make([]image.Image, len(names)) // decoded when first shown
}

// page returns picture i, decoding it if needed (only the one shown is kept).
func (c *padCore) page(i int) image.Image {
	if c.pages[i] == nil {
		for j := range c.pages {
			c.pages[j] = nil
		}
		f, err := os.Open(filepath.Join(c.pagesAt, c.names[i]))
		if err != nil {
			return nil
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			return nil
		}
		c.pages[i] = img
	}
	return c.pages[i]
}

// natLess orders "page 2" before "page 10".
func natLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for a != "" && b != "" {
		if isDigit(a[0]) && isDigit(b[0]) {
			i, j := 0, 0
			for i < len(a) && isDigit(a[i]) {
				i++
			}
			for j < len(b) && isDigit(b[j]) {
				j++
			}
			na, nb := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			a, b = a[i:], b[j:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// draw renders the open book into c.pix.
func (c *padCore) draw() {
	dst := image.NewRGBA(image.Rect(0, 0, padW, padH))
	bg := image.NewUniform(color.RGBA{0x30, 0x34, 0x38, 255})
	draw.Draw(dst, dst.Rect, bg, image.Point{}, draw.Src)
	var img image.Image
	if len(c.pages) > 0 {
		img = c.page(c.cur)
	}
	if img == nil {
		// two blank pages
		pg := image.NewUniform(color.RGBA{0xF4, 0xF1, 0xE8, 255})
		r := image.Rect(60, 60, padW-60, padH-60)
		draw.Draw(dst, r, pg, image.Point{}, draw.Src)
		draw.Draw(dst, image.Rect(padW/2-2, 60, padW/2+2, padH-60), bg, image.Point{}, draw.Src)
		c.rect = r
	} else {
		b := img.Bounds()
		// fit, keeping the shape, with a little room around the book so
		// the symbols at its edges don't touch the frame
		const room = 14
		w, h := padW-2*room, (padW-2*room)*b.Dy()/b.Dx()
		if h > padH-2*room {
			h, w = padH-2*room, (padH-2*room)*b.Dx()/b.Dy()
		}
		r := image.Rect((padW-w)/2, (padH-h)/2, (padW-w)/2+w, (padH-h)/2+h)
		scaleInto(dst, r, img)
		c.rect = r
	}
	// the outlines belong to the spread the book is on: hide them while
	// another page is shown (until GO is touched there)
	if c.showAreas && (c.m.Spread == "" || pageForSpread(c.names, c.m.Spread) < 0 || pageForSpread(c.names, c.m.Spread) == c.cur) {
		c.drawAreas(dst)
	}
	if c.penShown {
		drawPen(dst, c.penX, c.penY, c.penDown)
	}
	c.pix = dst.Pix
	c.picGen++
	c.dirty = false
}

// drawAreas outlines the touch areas on the page picture: rectangles (words,
// buttons) in red, polygons (pictures) in green.
func (c *padCore) drawAreas(dst *image.RGBA) {
	g, r := c.m.Geom, c.rect
	pt := func(right bool, p [2]int) (int, int) {
		fx := g.AX*float64(p[0]) + g.LeftX
		if right {
			fx = g.AX*float64(p[0]) + g.RightX
		}
		fy := g.PageY(right, float64(p[1]))
		return r.Min.X + int(fx*float64(r.Dx())), r.Min.Y + int(fy*float64(r.Dy()))
	}
	red, green := color.RGBA{0xFF, 0x30, 0x30, 255}, color.RGBA{0x30, 0xF0, 0x50, 255}
	for _, sh := range c.areas {
		if !sh.Poly {
			x0, y0 := pt(sh.Right, sh.Pts[0])
			x1, y1 := pt(sh.Right, sh.Pts[1])
			padLine(dst, x0, y0, x1, y0, red)
			padLine(dst, x1, y0, x1, y1, red)
			padLine(dst, x1, y1, x0, y1, red)
			padLine(dst, x0, y1, x0, y0, red)
			continue
		}
		for i := range sh.Pts {
			x0, y0 := pt(sh.Right, sh.Pts[i])
			x1, y1 := pt(sh.Right, sh.Pts[(i+1)%len(sh.Pts)])
			padLine(dst, x0, y0, x1, y1, green)
		}
	}
}

// pageForSpread finds the picture of a spread the book names ("1011" for
// pages 10-11) by the first number in the pictures' file names ("Pages
// 10-11.png", "nemo_p10.jpg"); -1 if none matches.
func pageForSpread(names []string, spread string) int {
	if len(spread) < 2 || len(spread)%2 != 0 {
		return -1
	}
	want, err := strconv.Atoi(spread[:len(spread)/2])
	if err != nil {
		return -1
	}
	for i, n := range names {
		if firstNumber(n) == want {
			return i
		}
	}
	return -1
}

// padLine draws a 2-pixel line.
func padLine(dst *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	dx, dy := x1-x0, y1-y0
	n := max(abs(dx), abs(dy), 1)
	for i := 0; i <= n; i++ {
		x, y := x0+dx*i/n, y0+dy*i/n
		for _, o := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
			if (image.Point{x + o[0], y + o[1]}).In(dst.Rect) {
				dst.SetRGBA(x+o[0], y+o[1], col)
			}
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// scaleInto draws src into r of dst with box filtering when shrinking.
func scaleInto(dst *image.RGBA, r image.Rectangle, src image.Image) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dw, dh := r.Dx(), r.Dy()
	rgba, ok := src.(*image.RGBA)
	if !ok {
		rgba = image.NewRGBA(sb)
		draw.Draw(rgba, sb, src, sb.Min, draw.Src)
	}
	for y := 0; y < dh; y++ {
		y0 := y * sh / dh
		y1 := (y + 1) * sh / dh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < dw; x++ {
			x0 := x * sw / dw
			x1 := (x + 1) * sw / dw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var rr, gg, bb, n int
			for sy := y0; sy < y1; sy++ {
				o := (sy)*rgba.Stride + x0*4
				for sx := x0; sx < x1; sx++ {
					rr += int(rgba.Pix[o])
					gg += int(rgba.Pix[o+1])
					bb += int(rgba.Pix[o+2])
					o += 4
					n++
				}
			}
			d := (r.Min.Y+y)*dst.Stride + (r.Min.X+x)*4
			dst.Pix[d], dst.Pix[d+1], dst.Pix[d+2], dst.Pix[d+3] = byte(rr/n), byte(gg/n), byte(bb/n), 255
		}
	}
}

func (s *Session) padLoop() {
	defer close(s.done)
	const frame = time.Second / 60
	next := time.Now()
	winStart, winFrames := time.Now(), 0
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		iterAt := time.Now()
		s.mu.Lock()
		paused, turbo := s.paused, s.turbo
		c := s.lp
		if !paused && !s.off {
			if c.tapLeft > 0 {
				if c.tapLeft--; c.tapLeft == 0 {
					c.m.PenDown = false
					s.fmu.Lock()
					c.showPenAt(c.penX, c.penY, false)
					s.fmu.Unlock()
				}
			}
			if c.penFade > 0 {
				if c.penFade--; c.penFade == 0 {
					s.fmu.Lock()
					c.penShown, c.dirty = false, true
					s.fmu.Unlock()
				}
			}
			ok := s.guard(func() { c.m.Run(leappad.CPUHz / 60) })
			if ok {
				c.frames++
				if c.showAreas {
					if c.penWas && !c.m.PenDown {
						c.areasAt = c.frames + 60 // the spread may have changed
					}
					if c.areasAt != 0 && c.frames >= c.areasAt && !c.areasBusy {
						c.areasAt, c.areasBusy = 0, true
						st, cart, geom := c.m.CaptureState(), c.m.Cart, c.m.Geom
						go func() {
							a := leappad.TouchAreasOf(cart, geom, st)
							s.fmu.Lock()
							c.areas, c.dirty = a, true
							s.fmu.Unlock()
							s.mu.Lock()
							c.areasBusy = false
							s.mu.Unlock()
						}()
					}
				}
				if c.goSpots == nil && !c.goBusy && c.frames > 300 && c.goTries < 3 {
					c.goBusy = true
					c.goTries++
					st, cart, geom := c.m.CaptureState(), c.m.Cart, c.m.Geom
					go func() {
						z := leappad.GoTargets(cart, geom, st, leappad.TouchAreasOf(cart, geom, st))
						s.mu.Lock()
						c.goSpots, c.goBusy = z, false
						s.mu.Unlock()
					}()
				}
				c.penWas = c.m.PenDown
				if c.m.SpreadSeq != c.spreadSeq {
					c.spreadSeq = c.m.SpreadSeq
					if c.showAreas {
						c.areasAt = c.frames + 45 // the book is on another spread
					}
					if i := pageForSpread(c.names, c.m.Spread); i >= 0 && i != c.cur {
						s.fmu.Lock()
						c.cur, c.dirty = i, true
						s.fmu.Unlock()
					}
				}
				if sp := c.m.Speaking(); sp != c.speaking {
					s.fmu.Lock()
					c.speaking, c.dirty = sp, true
					s.fmu.Unlock()
				}
				if pcm := c.m.TakeAudio(); len(pcm) > 0 && !turbo {
					s.audioIn(pcm)
				}
				s.fmu.Lock()
				if c.dirty {
					c.draw()
				}
				s.fmu.Unlock()
				s.frameDone()
				select {
				case s.frameCh <- struct{}{}:
				default:
				}
				if c.m.EE.Dirty && c.frames%300 == 0 {
					c.saveEE()
				}
			}
		}
		s.mu.Unlock()
		s.pace.busy(time.Since(iterAt))
		if paused || s.off || s.crash != "" {
			time.Sleep(20 * time.Millisecond)
			next = time.Now()
			winStart, winFrames = time.Now(), 0
			continue
		}
		winFrames++
		next = next.Add(frame * s.slowBy())
		now := time.Now()
		if turbo {
			next = now
		} else if d := next.Sub(now); d > 0 {
			s.sleepUntil(next)
		} else if d < -200*time.Millisecond {
			next = now
		}
		if el := time.Since(winStart); el >= time.Second {
			s.mu.Lock()
			s.setSpeed(float64(winFrames) * float64(frame) / float64(el))
			s.mu.Unlock()
			winStart, winFrames = time.Now(), 0
		}
	}
}

func (c *padCore) saveEE() {
	if c.eeFile == "" {
		return
	}
	if err := writeSynced(c.eeFile, c.m.EE.Data); err == nil {
		c.m.EE.Dirty = false
	}
}

func (s *Session) padFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.lp
	if c.pix == nil {
		return nil, padW, padH, false, 0
	}
	if len(s.frame) != len(c.pix) {
		s.frame = make([]byte, len(c.pix))
	}
	if s.fseq != c.picGen || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.picGen
		s.fgen = c.picGen<<1 | 1
	}
	return s.frame, padW, padH, true, s.fgen
}

// padTouch puts the pen on the book at (x, y) of the picture.
func (s *Session) padTouch(x, y int, down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.lp
	s.fmu.Lock()
	r := c.rect
	s.fmu.Unlock()
	if r.Empty() {
		return
	}
	u := float64(x-r.Min.X) / float64(r.Dx())
	v := float64(y-r.Min.Y) / float64(r.Dy())
	if down && (u < 0 || u > 1 || v < 0 || v > 1) {
		down = false
	}
	u, v = clamp01(u), clamp01(v)
	if down {
		u, v = c.snapGo(u, v)
	}
	c.m.PenX, c.m.PenY, c.m.PenDown = u, v, down
	s.fmu.Lock()
	c.showPenAt(float64(x), float64(y), down)
	s.fmu.Unlock()
}

// snapGo moves a touch on or near the GO circle printed on the page onto
// the spot the book answers as GO. The book's GO is a tab at the very edge
// of the page, which scans often cut, while the circle is printed a little
// further in; touching the circle should still work.
func (c *padCore) snapGo(u, v float64) (float64, float64) {
	if c.cur >= len(c.names) || c.goSpots == nil {
		return u, v
	}
	n := firstNumber(c.names[c.cur])
	if n < 0 {
		return u, v
	}
	sp, ok := c.goSpots[fmt.Sprintf("%02d%02d", n, n+1)]
	if !ok {
		return u, v
	}
	g := c.m.Geom
	gx := g.AX*sp.X + g.LeftX
	if sp.Right {
		gx = g.AX*sp.X + g.RightX
	}
	gy := g.PageY(sp.Right, sp.Y)
	if math.Abs(u-gx) < 0.065 && math.Abs(v-gy) < 0.035 {
		return gx, gy
	}
	return u, v
}

// showPenAt puts the pen on the picture at (x, y): touching, or lifted
// just above the page for a moment afterwards.
func (c *padCore) showPenAt(x, y float64, down bool) {
	if down {
		c.penX, c.penY = x, y
	}
	c.penShown, c.penDown = true, down
	if !down {
		c.penFade = 24
	}
	c.dirty = true
}

func clamp01(f float64) float64 {
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

func (s *Session) padStop() {
	close(s.stop)
	<-s.done
	if s.lp.m.EE.Dirty {
		s.lp.saveEE()
	}
}

func (s *Session) padUptime() time.Duration { return time.Duration(s.lp.frames) * time.Second / 60 }

// IsLeapPad reports whether this session is an original LeapPad.
func (s *Session) IsLeapPad() bool { return s.lp != nil }

// TurnPage shows the next (+1) or previous (-1) page picture.
func (s *Session) TurnPage(d int) {
	if s.lp == nil {
		return
	}
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.lp
	if n := len(c.pages); n > 0 {
		c.cur = (c.cur + d + n) % n
		c.dirty = true
	}
}

// PadGo touches GO for the page picture shown: the margin's GO zones go
// down the left page in page order, one per spread (zone n for pages 2n
// and 2n+1), at the spot the book's touch areas put them.
func (s *Session) PadGo() {
	if s.lp == nil {
		return
	}
	s.fmu.Lock()
	c := s.lp
	zone, key := c.cur, ""
	if c.cur < len(c.names) {
		if n := firstNumber(c.names[c.cur]); n >= 0 {
			zone = n / 2
			key = fmt.Sprintf("%02d%02d", n, n+1)
		}
	}
	s.fmu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	g := c.m.Geom
	if sp, ok := c.goSpots[key]; ok {
		fx := g.AX*sp.X + g.LeftX
		if sp.Right {
			fx = g.AX*sp.X + g.RightX
		}
		c.m.PenX, c.m.PenY, c.m.PenDown = fx, g.PageY(sp.Right, sp.Y), true
	} else {
		if c.goSpots != nil {
			// this spread has no GO the book answers (sample pages for other
			// books): look again from here once in case, but don't guess
			if !c.goBusy && c.goTries < 3 {
				c.goSpots = nil
			}
			return
		}
		if zone > 15 {
			return
		}
		y := 86 + 83*float64(zone) // Finding Nemo's spacing
		c.m.PenX, c.m.PenY, c.m.PenDown = g.AX*47+g.LeftX, g.AY*y+g.Y, true
	}
	c.tapLeft = 20 // about a third of a second (later kernels want longer than 0.15 s)
	s.fmu.Lock()
	r := c.rect
	c.showPenAt(float64(r.Min.X)+c.m.PenX*float64(r.Dx()), float64(r.Min.Y)+c.m.PenY*float64(r.Dy()), true)
	s.fmu.Unlock()
}

// firstNumber is the first number in a file name, or -1.
func firstNumber(name string) int {
	name = strings.TrimSuffix(name, filepath.Ext(name))
	j := strings.IndexAny(name, "0123456789")
	if j < 0 {
		return -1
	}
	k := j
	for k < len(name) && isDigit(name[k]) {
		k++
	}
	v, err := strconv.Atoi(name[j:k])
	if err != nil {
		return -1
	}
	return v
}

// PageInfo describes the page picture shown: its name, its number and how
// many there are; the folder the pictures come from.
func (s *Session) PageInfo() (name string, i, n int, folder string) {
	if s.lp == nil {
		return "", 0, 0, ""
	}
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.lp
	if len(c.names) > 0 {
		name = c.names[c.cur]
	}
	return name, c.cur, len(c.pages), c.pagesAt
}

// PadShowAreas turns the touch-area outlines on or off.
func (s *Session) PadShowAreas(on bool) {
	if s.lp == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.lp
	if on {
		c.areasAt = c.frames + 1
	}
	s.fmu.Lock()
	c.showAreas = on
	c.dirty = true
	s.fmu.Unlock()
}

// PadVoiceGuess sets how speech plays: 0 silent, 1 whisper, 2 robot voice
// (see leappad.Machine.SpeechGuess).
func (s *Session) PadVoiceGuess(mode int) {
	if s.lp == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lp.m.SpeechGuess = mode
}

// PadRealVoice reports whether the book's speech plays through the real
// decoder (the base ROM's codebook was found).
func (s *Session) PadRealVoice() bool {
	return s.lp != nil && s.lp.m.Codebook != nil
}

// PadAreasShown reports whether the touch-area outlines are on.
func (s *Session) PadAreasShown() bool {
	if s.lp == nil {
		return false
	}
	s.fmu.Lock()
	defer s.fmu.Unlock()
	return s.lp.showAreas
}

// PadPower switches the LeapPad off and on again (its kernel turns it off
// after a while without a touch, and the power button wakes it).
func (s *Session) PadPower() {
	if s.lp == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lp.m.Reset()
}

// PadLog is the debug text the cartridge's kernel prints on its serial port.
func (s *Session) PadLog() string {
	if s.lp == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.lp.m.Serial)
}

// LeapPadCartOK reports whether the file at path looks like a LeapPad book
// cartridge (it names the LeapPad kernel near its start).
func LeapPadCartOK(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 0x30000)
	n, _ := io.ReadFull(f, b)
	return isLeapPadCart(b[:n])
}

// isLeapPadCart: the cartridge names its kernel near the start ("gToolPad
// ... LeapPad Univ Cart"), or (books whose header holds other data there,
// such as Scooby-Doo and the Disappearing Donuts) its system library
// carries the LeapPad kernel's messages.
func isLeapPadCart(b []byte) bool {
	if len(b) < 0x18000 {
		return false
	}
	if strings.Contains(string(b[0x30:0x80]), "LeapPad") {
		return true
	}
	return len(b) >= 0x30000 && b[0] == 0x02 && strings.Contains(string(b[0x10000:0x30000]), "LeapPad cart\n") &&
		strings.Contains(string(b[0x10000:0x30000]), "LeapPad Classic RIB")
}
