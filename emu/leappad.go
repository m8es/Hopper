package emu

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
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
	goFile  string // where the GO spots found are kept for next time
	goBusy  bool
	goNext  uint64 // frame from which to look for GO again
	goSure  bool   // the spots were confirmed by a second look (or came from Storage)

	penShown bool    // draw the pen on the picture
	penDown  bool    // touching (else hovering just after a touch)
	penX     float64 // where, in picture pixels
	penY     float64
	penFade  int // frames the pen stays after it is lifted

	coverName string  // the front cover's picture ("Cover.png"), if supplied
	closed    bool    // the book is shut: only its front cover shows
	bookShape float64 // width/height of the page pictures (for placing the closed book)
	base      *image.RGBA
	baseKey   string // what base shows (redrawn when it changes)
	out       *image.RGBA
	touchWas  bool // the pen was down at the last touch (for the power button)
	little    bool // a LittleTouch LeapPad: touch switches, no pen
	vol       int  // the LittleTouch's volume buttons: steps below full (0 is full)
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
	little := isLittleTouchCart(cart)
	if little {
		// the LittleTouch's own base ROM starts the machine and launches the book
		var rom []byte
		if len(firmwareDir) > 0 {
			rom = FindLittleTouchBase(firmwareDir[0])
		}
		if rom == nil {
			return nil, errors.New("this is a LittleTouch LeapPad book: put your LittleTouch LeapPad's ROM dump in Firmware\\LittleTouch")
		}
		m.UseLittleTouchBase(rom)
	} else if len(firmwareDir) > 0 {
		if rom, cb, _ := FindLeapPadBase(firmwareDir[0]); rom != nil {
			m.UseBaseROM(rom)
		} else {
			m.Codebook = cb
		}
	}
	c := &padCore{m: m, pagesAt: LeapPadPagesDir(path), dirty: true, little: little}
	if err := os.MkdirAll(storageDir, 0o755); err == nil {
		c.eeFile = filepath.Join(storageDir, safeName(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))+".eeprom")
		if !little {
			c.goFile = filepath.Join(storageDir, fmt.Sprintf("go-%08x-v%d.json", crc32.ChecksumIEEE(cart), goSearchVersion))
			if b, err := os.ReadFile(c.goFile); err == nil {
				var z map[string]leappad.GoSpot
				if json.Unmarshal(b, &z) == nil && len(z) > 0 {
					c.goSpots, c.goSure = z, true // found on an earlier run: GO works from the start
				}
			}
		}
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
			switch coverKind(e.Name()) {
			case 1:
				c.coverName = e.Name()
			case 0:
				names = append(names, e.Name())
			}
		}
	}
	sort.Slice(names, func(i, j int) bool { return natLess(names[i], names[j]) })
	c.names = names
	c.pages = make([]image.Image, len(names)) // decoded when first shown
	c.bookShape = 1.33
	if len(names) > 0 {
		if f, err := os.Open(filepath.Join(c.pagesAt, names[0])); err == nil {
			if cfg, _, err := image.DecodeConfig(f); err == nil && cfg.Height > 0 {
				c.bookShape = float64(cfg.Width) / float64(cfg.Height)
			}
			f.Close()
		}
	}
	c.closed = c.coverName != "" // a book starts shut, showing its cover
}

// coverKind tells a cover picture from the pages: 1 the front cover
// ("Cover.png", "Front cover.jpg"), 2 the back cover, 0 a page.
func coverKind(name string) int {
	n := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
	switch {
	case strings.Contains(n, "back cover"):
		return 2
	case n == "cover" || n == "front cover" || n == "front" || strings.HasPrefix(n, "cover ") || strings.HasPrefix(n, "front cover"):
		return 1
	}
	return 0
}

// LeapPadCover is the front cover picture supplied for the book cartridge at
// cartPath ("" if none).
func LeapPadCover(cartPath string) string {
	dir := LeapPadPagesDir(cartPath)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".png", ".jpg", ".jpeg":
			if coverKind(e.Name()) == 1 {
				return filepath.Join(dir, e.Name())
			}
		}
	}
	return ""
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
		c.pages[i] = asRGBA(img)
	}
	return c.pages[i]
}

// asRGBA converts a decoded picture once, so drawing it is a plain copy.
func asRGBA(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok {
		return r
	}
	b := img.Bounds()
	r := image.NewRGBA(b)
	draw.Draw(r, b, img, b.Min, draw.Src)
	return r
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

// draw renders the console with the book into c.pix. The console and the
// book (or its cover) are drawn once into base, redrawn only when the page
// changes; each frame copies base and adds the outlines and the pen.
func (c *padCore) draw() {
	body, lit, litR := padBody()
	if c.little {
		body, lit, litR = ltBodyImg()
	}
	key := fmt.Sprint(c.cur, c.closed, len(c.pages))
	if c.base == nil || key != c.baseKey {
		c.drawBase(body)
		c.baseKey = key
	}
	if c.out == nil {
		c.out = image.NewRGBA(body.Rect)
	}
	dst := c.out
	copy(dst.Pix, c.base.Pix)
	if c.speaking {
		draw.Draw(dst, litR, lit, litR.Min, draw.Src)
	}
	// the outlines belong to the spread the book is on: hide them while
	// another page is shown (until GO is touched there)
	if !c.closed && c.showAreas && c.little {
		drawLTGrid(dst, c.rect)
	} else if !c.closed && c.showAreas && (c.spreadName() == "" || pageForSpread(c.names, c.spreadName()) < 0 || pageForSpread(c.names, c.spreadName()) == c.cur) {
		c.drawAreas(dst)
	}
	if c.penShown && c.little {
		drawFinger(dst, c.penX, c.penY, c.penDown)
	} else if c.penShown {
		drawPen(dst, c.penX, c.penY, c.penDown)
	}
	c.pix = dst.Pix
	c.picGen++
	c.dirty = false
}

// bookRect is where the open book lies in the tray: as large as fits, keeping
// the page pictures' shape.
func (c *padCore) bookRect() image.Rectangle {
	t := c.tray().Inset(6)
	w, h := t.Dx(), int(float64(t.Dx())/c.bookShape)
	if h > t.Dy() {
		h, w = t.Dy(), int(float64(t.Dy())*c.bookShape)
	}
	x, y := t.Min.X+(t.Dx()-w)/2, t.Min.Y+(t.Dy()-h)/2
	return image.Rect(x, y, x+w, y+h)
}

func (c *padCore) drawBase(body *image.RGBA) {
	if c.base == nil {
		c.base = image.NewRGBA(body.Rect)
	}
	copy(c.base.Pix, body.Pix)
	dst := c.base
	r := c.bookRect()
	c.rect = r
	switch {
	case c.closed:
		c.drawCover(dst, r)
	case len(c.pages) > 0 && c.page(c.cur) != nil:
		scaleOver(dst, r, c.page(c.cur))
	default:
		// two blank pages
		pg := image.NewUniform(color.RGBA{0xF4, 0xF1, 0xE8, 255})
		draw.Draw(dst, r, pg, image.Point{}, draw.Src)
		draw.Draw(dst, image.Rect((r.Min.X+r.Max.X)/2-2, r.Min.Y, (r.Min.X+r.Max.X)/2+2, r.Max.Y), image.NewUniform(color.RGBA{0xC0, 0xB8, 0xA8, 255}), image.Point{}, draw.Src)
	}
	if !c.little {
		drawPadClip(dst)
	}
}

// tray is where the book lies on the console.
func (c *padCore) tray() image.Rectangle {
	if c.little {
		return ltTrayRect()
	}
	return trayRect()
}

// drawCover lays the shut book in the tray: its front cover over where the
// right-hand page lies when open, on the edges of the pages beneath.
func (c *padCore) drawCover(dst *image.RGBA, r image.Rectangle) {
	f, err := os.Open(filepath.Join(c.pagesAt, c.coverName))
	if err != nil {
		return
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		return
	}
	cv := asRGBA(img)
	W, H := float64(r.Dx()), float64(r.Dy())
	x0, y0 := float64(r.Min.X)+0.5*W-6, float64(r.Min.Y)+0.02*H
	h := 0.93 * H
	w := h * float64(cv.Rect.Dx()) / float64(cv.Rect.Dy())
	if max := float64(r.Max.X) + 4 - x0; w > max {
		w = max
	}
	x1, y1 := x0+w, y0+h
	all := dst.Rect
	shape(dst, all, 34, rrect(x0+6, y0+16, x1+10, y1+22, 16), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{0, 0, 0}, 0.5
	})
	// the pages' edges under the cover
	for k := 4; k >= 1; k-- {
		o := float64(k) * 3
		col := [3]float64{240, 234, 218}
		if k%2 == 0 {
			col = [3]float64{206, 198, 180}
		}
		shape(dst, all, 1.2, rrect(x0+2, y0+o, x1+o, y1+o, 10), flat(col))
	}
	cr := image.Rect(int(x0), int(y0), int(x1), int(y1))
	scaleOver(dst, cr, cv)
	// the spiral-bound spine's shadow along the cover's left edge
	shape(dst, all, 1, rrect(x0, y0, x0+14, y1, 2), func(x, y, d float64) ([3]float64, float64) {
		return [3]float64{0, 0, 0}, 0.28 * (1 - (x-x0)/14)
	})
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

// scaleOver draws src into r of dst, box-filtered when shrinking, blended
// over what is there by the picture's own transparency (the pages' shadow).
func scaleOver(dst *image.RGBA, r image.Rectangle, src image.Image) {
	rgba := asRGBA(src) // premultiplied
	sb := rgba.Rect
	sw, sh := sb.Dx(), sb.Dy()
	dw, dh := r.Dx(), r.Dy()
	if dw <= 0 || dh <= 0 || sw <= 0 || sh <= 0 {
		return
	}
	xs0, xs1 := make([]int, dw), make([]int, dw)
	for x := 0; x < dw; x++ {
		xs0[x], xs1[x] = x*sw/dw, max((x+1)*sw/dw, x*sw/dw+1)
	}
	for y := 0; y < dh; y++ {
		if r.Min.Y+y < dst.Rect.Min.Y || r.Min.Y+y >= dst.Rect.Max.Y {
			continue
		}
		y0 := y * sh / dh
		y1 := max((y+1)*sh/dh, y0+1)
		for x := 0; x < dw; x++ {
			if r.Min.X+x < dst.Rect.Min.X || r.Min.X+x >= dst.Rect.Max.X {
				continue
			}
			x0, x1 := xs0[x], xs1[x]
			var rr, gg, bb, aa, n int
			for sy := y0; sy < y1; sy++ {
				o := sy*rgba.Stride + x0*4
				for sx := x0; sx < x1; sx++ {
					rr += int(rgba.Pix[o])
					gg += int(rgba.Pix[o+1])
					bb += int(rgba.Pix[o+2])
					aa += int(rgba.Pix[o+3])
					o += 4
					n++
				}
			}
			d := dst.PixOffset(r.Min.X+x, r.Min.Y+y)
			if aa == 255*n {
				dst.Pix[d], dst.Pix[d+1], dst.Pix[d+2] = byte(rr/n), byte(gg/n), byte(bb/n)
				continue
			}
			inv := 255*n - aa // (1 - alpha) × 255n
			dst.Pix[d] = byte((rr*255 + int(dst.Pix[d])*inv) / (255 * n))
			dst.Pix[d+1] = byte((gg*255 + int(dst.Pix[d+1])*inv) / (255 * n))
			dst.Pix[d+2] = byte((bb*255 + int(dst.Pix[d+2])*inv) / (255 * n))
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
					c.m.Switches = [5]uint16{}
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
				if c.showAreas && !c.little {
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
							if len(a) == 0 && c.areasAt == 0 {
								// the book was still busy (its spread's introduction):
								// look again shortly
								c.areasAt = c.frames + 90
							}
							s.mu.Unlock()
						}()
					}
				}
				// Books list their GO zones about two seconds after starting (the
				// 2001 kernel a few at a time), so look from 3.3 s on, then once
				// more 5 s later to confirm before keeping the spots in Storage.
				look := c.goSpots == nil && c.goTries < 4 || c.goSpots != nil && !c.goSure && c.goTries < 6
				if !c.little && look && !c.goBusy && c.frames > 200 && c.frames >= c.goNext {
					c.goBusy = true
					c.goTries++
					st, cart, geom := c.m.CaptureState(), c.m.Cart, c.m.Geom
					go func() {
						z := leappad.GoTargets(cart, geom, st, leappad.TouchAreasOf(cart, geom, st))
						if bk, ok := bookOf(cart); ok && bk.FirstView > 0 {
							z = renameViews(z, bk.FirstView)
						}
						s.mu.Lock()
						defer s.mu.Unlock()
						c.goBusy = false
						switch {
						case len(z) == 0 && c.goSpots == nil:
							// nothing yet (the book still starting up): look again in a
							// few seconds
							c.goNext = c.frames + 120
						case c.goSpots == nil:
							c.goSpots, c.goNext = z, c.frames+300 // use them now; confirm later
						case len(z) == 0:
							// busy at the moment (speaking): confirm a little later
							if c.goTries < 6 {
								c.goNext = c.frames + 300
							} else {
								c.goSure = true
							}
						default:
							if len(z) >= len(c.goSpots) {
								c.goSpots = z
							}
							c.goSure = true
							if len(c.goSpots) > 0 && c.goFile != "" {
								if b, err := json.Marshal(c.goSpots); err == nil {
									os.WriteFile(c.goFile, b, 0o644)
								}
							}
						}
					}()
				}
				c.penWas = c.m.PenDown
				if c.m.SpreadSeq != c.spreadSeq {
					c.spreadSeq = c.m.SpreadSeq
					if c.showAreas {
						c.areasAt = c.frames + 45 // the book is on another spread
					}
					if i := pageForSpread(c.names, c.spreadName()); !c.little && i >= 0 && (i != c.cur || c.closed) {
						s.fmu.Lock()
						c.cur, c.closed, c.dirty = i, false, true
						s.fmu.Unlock()
					}
				}
				if sp := c.m.Speaking(); sp != c.speaking {
					s.fmu.Lock()
					c.speaking, c.dirty = sp, true
					s.fmu.Unlock()
				}
				if pcm := c.m.TakeAudio(); len(pcm) > 0 && !turbo {
					if c.vol > 0 {
						ltScale(pcm, c.vol)
					}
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

// goSearchVersion is in the name of the file the GO spots are kept in:
// raised when the search changes, so spots found by an older one are not
// used.
const goSearchVersion = 1

// padTouch puts the pen on the book at (x, y) of the picture.
func (s *Session) padTouch(x, y int, down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.lp
	press := down && !c.touchWas
	c.touchWas = down
	if press && (!c.little && onPowerButton(x, y) || c.little && onCircle(x, y, ltPower)) {
		c.m.Reset()
		return
	}
	if c.little && press && onCircle(x, y, ltVolDn) && c.vol < ltVolSteps {
		c.vol++
		return
	}
	if c.little && press && onCircle(x, y, ltVolUp) && c.vol > 0 {
		c.vol--
		return
	}
	s.fmu.Lock()
	r := c.rect
	if c.closed {
		// a shut book: touching it opens it at its first pages
		if press && (image.Point{x, y}).In(c.tray()) {
			c.openBook()
		}
		s.fmu.Unlock()
		return
	}
	s.fmu.Unlock()
	if r.Empty() {
		return
	}
	u := float64(x-r.Min.X) / float64(r.Dx())
	v := float64(y-r.Min.Y) / float64(r.Dy())
	if c.little { // the switch under the finger
		// (the book's own spread names need not match the printed pages,
		// so the picture shown stays the one the reader turned to: GO is
		// touched on the page in front of them)
		c.m.Switches = [5]uint16{}
		if row, col, ok := ltSwitchAt(u, v); ok && down {
			c.m.Switches[row] |= 1 << col
		}
		s.fmu.Lock()
		c.showPenAt(float64(x), float64(y), down)
		s.fmu.Unlock()
		return
	}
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
	switch n := len(c.pages); {
	case c.closed:
		if d > 0 {
			c.openBook()
		}
	case c.coverName != "" && c.cur == 0 && d < 0:
		c.closed, c.dirty = true, true // back past the first pages: shut the book
	case n > 0:
		c.cur = (c.cur + d + n) % n
		c.dirty = true
	}
}

// spreadName is the spread the book is on by its pages ("1011"); the 2001
// kernel names views instead ("v15"), named by pages once GO has been found
// on each spread.
func (c *padCore) spreadName() string {
	s := c.m.Spread
	if v, ok := leappad.ViewOf(s); ok {
		for k, sp := range c.goSpots {
			if sp.View == v {
				return k
			}
		}
		return ""
	}
	return s
}

// openBook opens the shut book at its first pages (fmu held).
func (c *padCore) openBook() {
	c.closed, c.cur, c.dirty = false, 0, true
}

// PadBookClosed reports whether the book is shut, showing its cover.
func (s *Session) PadBookClosed() bool {
	if s.lp == nil {
		return false
	}
	s.fmu.Lock()
	defer s.fmu.Unlock()
	return s.lp.closed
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
	if c.closed { // open the book first; GO is on its pages
		c.openBook()
	}
	if c.little {
		n := -1
		if c.cur < len(c.names) {
			n = firstNumber(c.names[c.cur])
		}
		r := c.rect
		s.fmu.Unlock()
		row, col, ok := ltGoSwitch(n)
		if !ok {
			return
		}
		s.mu.Lock()
		c.m.Switches = [5]uint16{}
		c.m.Switches[row] |= 1 << col
		c.tapLeft = 20
		s.mu.Unlock()
		s.fmu.Lock()
		c.showPenAt(float64(r.Min.X)+(float64(col)+0.5)*float64(r.Dx())/ltCols, float64(r.Min.Y)+(float64(row)+0.5)*float64(r.Dy())/ltRows, true)
		s.fmu.Unlock()
		return
	}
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
	if c.closed {
		name = "Cover"
	} else if len(c.names) > 0 {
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
	if len(b) >= 0x30000 && b[0] == 0x02 && strings.Contains(string(b[0x10000:0x30000]), "LeapPad cart\n") &&
		strings.Contains(string(b[0x10000:0x30000]), "LeapPad Classic RIB") {
		return true
	}
	// the 2000 and 2001 kernels (Mother Goose Songbook, Monsters, Inc.): the
	// books' common start-up code, the kernel's banner beside its copyright
	// and its "LeapPad %d" greeting
	return bytes.HasPrefix(b, padBoot) && bytes.Contains(b[0x10000:0x10400], []byte("Have you copied our ROM?")) &&
		bytes.Contains(b[0x10000:min(len(b), 0x30000)], []byte("LeapPad %d"))
}

// padBoot is how every LeapPad book cartridge starts: its 8051 start-up code.
var padBoot = []byte{0x02, 0x00, 0x03, 0x90, 0xfc, 0x06, 0xe0, 0xf8, 0xa3, 0xe0, 0xf9, 0x90, 0xfc, 0x08, 0xe8, 0xf0}
