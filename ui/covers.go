package ui

import (
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"leapemu/emu"
)

// A game's card shows, in order: a picture put next to its file by the
// player, a picture Hopper took while the game was played (below), the
// cartridge's own icon, or a cover drawn from the game's title.
//
// Hopper's own pictures are kept in the data folder's Storage\Pictures, one
// folder per console, named after the game's file. Taking one: from 8 s to
// 3 min after the game itself starts (not the console's menus), every few seconds, the screen is scored by how
// many colours it shows; the most colourful one so far is kept. That skips
// the console's logos and loading screens for the game's title or play.

// capturePath is where Hopper keeps its picture of a game.
func (a *App) capturePath(sys emu.System, file string) string {
	return filepath.Join(a.Dir, "Storage", "Pictures", sys.Folder, filepath.Base(file)+".png")
}

// coverCapture is the picture being chosen for the running game.
type coverCapture struct {
	key   string // system and cartridge it is for
	score int    // of the picture saved
	next  time.Time
	saved time.Time
	tries int
	from  time.Duration // console uptime when the game itself started (-1: not yet)
}

// screenScore is how colourful a screen is: the distinct colours among a
// sample of its pixels, low when one colour covers most of it (a logo on a
// plain background).
func screenScore(pix []byte, w, h int) int {
	if w <= 0 || h <= 0 || len(pix) < w*h*4 {
		return 0
	}
	cols := map[uint32]int{}
	n := 0
	for y := 0; y < h; y += 3 {
		for x := 0; x < w; x += 3 {
			i := (y*w + x) * 4
			// near colours count as one: 5 bits a channel
			k := uint32(pix[i]>>3)<<10 | uint32(pix[i+1]>>3)<<5 | uint32(pix[i+2]>>3)
			cols[k]++
			n++
		}
	}
	// noise (a screen of garbage while a game sets up) has many colours
	// too, but real pictures are mostly smooth from one pixel to the next
	smooth, pairs := 0, 0
	for y := 0; y < h; y += 2 {
		for x := 0; x+1 < w; x += 2 {
			i := (y*w + x) * 4
			d := 0
			for k := 0; k < 3; k++ {
				d += abs(int(pix[i+k]) - int(pix[i+4+k]))
			}
			if d < 24 {
				smooth++
			}
			pairs++
		}
	}
	if smooth*100 < pairs*60 {
		return 0
	}
	most := 0
	for _, c := range cols {
		most = max(most, c)
	}
	if most*100 > n*55 { // mostly one colour
		return 0
	}
	return len(cols)
}

// captureTick looks at the running game's screen now and then and keeps
// its most colourful picture for the game's card. Called while the play
// window draws.
func (a *App) captureTick() {
	s := a.Sess
	if s == nil || a.runCart == "" || s.Paused() {
		return
	}
	sys, ok := emu.SystemByID(a.runSys)
	if !ok {
		return
	}
	key := a.runSys + "|" + a.runCart
	cc := &a.cover
	if cc.key != key {
		*cc = coverCapture{key: key, from: -1}
		// a picture of the player's own, next to the file, is never replaced
		base := strings.TrimSuffix(filepath.Join(a.cartDirOf(sys), a.runCart), filepath.Ext(a.runCart))
		for _, e := range []string{".png", ".jpg", ".jpeg"} {
			if exists(base + e) {
				cc.tries = -1
			}
		}
		if exists(a.capturePath(sys, a.runCart)) {
			cc.score = 1 // an older picture: a better one replaces it
		}
	}
	if cc.tries < 0 || time.Now().Before(cc.next) {
		return
	}
	cc.next = time.Now().Add(4 * time.Second)
	up := s.Uptime()
	if !s.PlayingCart() { // the console's own menus: not the game's picture
		cc.from = -1
		return
	}
	if cc.from < 0 {
		cc.from = up
	}
	if up-cc.from < 8*time.Second || up-cc.from > 3*time.Minute || up < 12*time.Second {
		return
	}
	pix, w, h, _, _ := s.Frame()
	score := screenScore(pix, w, h)
	cc.tries++
	if score <= cc.score*11/10 || score < 24 {
		return // not clearly better than the one kept
	}
	if !cc.saved.IsZero() && time.Since(cc.saved) < 15*time.Second && score < cc.score*2 {
		return // a little better only: wait, a better one may come
	}
	rot, rw, rh := a.viewRot(), w, h
	if rot&1 != 0 {
		rw, rh = h, w
	}
	img, _, _ := rotateRGBA(pix, w, h, rot, nil)
	c := NewCanvas(rw, rh)
	c.blit32(img, rw, rh, 0, 0)
	p := a.capturePath(sys, a.runCart)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if os.WriteFile(p+".tmp", c.PNG(), 0o644) == nil && os.Rename(p+".tmp", p) == nil {
		cc.score, cc.saved = score, time.Now()
		a.gamesAt = time.Time{} // the card picks it up
	}
}

// coverColours are the backgrounds of drawn covers.
var coverColours = []Color{0x2E6F95, 0x7A4E9C, 0xB0533C, 0x2F8F6B, 0xA8742A, 0x3C5DA8, 0x9C3F6E, 0x4E7F2E}

// drawCover draws a cover for a game that has no picture: a colour picked
// by its title, its initials large, and the console's shape small below.
func (a *App) drawCover(c *Canvas, ax, ay, aw, artH int, g *game) {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(g.title)))
	col := coverColours[h.Sum32()%uint32(len(coverColours))]
	c.RoundRect(ax, ay, aw, artH, a.px(10), col)
	// a lighter band across the top, like a box's title strip
	c.Fill(ax+a.px(10), ay+artH*16/100, aw-a.px(20), a.px(2), 0xFFFFFF)
	init := initials(g.title)
	f := a.F.Title
	c.Text(f, ax+(aw-f.Width(init))/2, ay+artH*34/100, init, 0xFFFFFF)
	name := fitText(a.F.Small, g.sys.Name, aw-a.px(24))
	c.Text(a.F.Small, ax+(aw-a.F.Small.Width(name))/2, ay+artH-a.px(30), name, 0xE6EEF0)
}

// initials are up to three capital letters for a title: the first letters
// of its main words, skipping catalogue numbers and small words.
func initials(title string) string {
	small := map[string]bool{"the": true, "and": true, "of": true, "a": true, "an": true, "to": true, "in": true, "us": true, "uk": true, "alt": true, "dump": true}
	var out []rune
	for _, w := range strings.FieldsFunc(title, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		r := []rune(w)
		if small[strings.ToLower(w)] || !unicode.IsLetter(r[0]) {
			continue
		}
		out = append(out, unicode.ToUpper(r[0]))
		// CamelCase file names (BubbleGuppies): each capital starts a word
		for _, x := range r[1:] {
			if unicode.IsUpper(x) && len(out) < 3 {
				out = append(out, x)
			}
		}
		if len(out) >= 3 {
			break
		}
	}
	if len(out) > 3 {
		out = out[:3]
	}
	if len(out) == 0 {
		return "?"
	}
	return string(out)
}
