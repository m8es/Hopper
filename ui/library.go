package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"leapemu/core/sevenz"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"leapemu/emu"
)

// The games library: every cartridge file found in the Cartridges folders,
// grouped by console, each with a title and a picture.

type game struct {
	sys      emu.System
	file     string // file name inside the system's cartridge folder
	path     string
	title    string
	version  string
	mod      time.Time
	art      []byte // RGBA
	aw, ah   int
	boxArt   bool // a picture supplied next to the file (not the cartridge's own small icon)
	readable bool
	status   string // iOS apps: how far the app has been tried
	size     int64
	extra    bool // another dump of a title already shown (hidden unless every version is asked for)
	// lightning: a Leapster Explorer cartridge that needs LeapFrog's
	// Lightning libraries
	lightning bool
}

// dumpCheck is what emu.FileDumpProblem found in a cartridge file as it was
// at mod.
type dumpCheck struct {
	mod time.Time
	why string
}

// dumpNote is the reason a MobiGo or iQuest cartridge file looks badly dumped, or ""
// when it looks fine or has not been checked yet. Files are checked one at a
// time in the background (each is read whole), so a card shows the mark a
// moment after it first appears.
func (a *App) dumpNote(g *game) string {
	check := emu.FileDumpProblem
	switch {
	case !g.readable:
		return ""
	case g.sys.ID == "iquest":
		check = emu.IQuestDumpProblem
	case g.sys.ID != "mobigo" && g.sys.ID != "mobigo2":
		return ""
	}
	a.dumpMu.Lock()
	defer a.dumpMu.Unlock()
	if c, ok := a.dumps[g.path]; ok && c.mod.Equal(g.mod) {
		return c.why
	}
	if !a.dumpBusy {
		a.dumpBusy = true
		path, mod := g.path, g.mod
		go func() {
			why := check(path)
			a.dumpMu.Lock()
			if a.dumps == nil {
				a.dumps = map[string]dumpCheck{}
			}
			a.dumps[path] = dumpCheck{mod, why}
			a.dumpBusy = false
			a.dumpMu.Unlock()
		}()
	}
	return ""
}

// explorerLightning reports whether the Lightning libraries are there for
// the Leapster Explorer, looked up at most every few seconds.
func (a *App) explorerLightning() bool {
	if time.Since(a.exLightAt) > 3*time.Second {
		sys, _ := emu.SystemByID("explorer")
		a.exLight, a.exLightAt = emu.ExplorerHasLightning(filepath.Join(a.Dir, "Firmware", sys.Folder)), time.Now()
	}
	return a.exLight
}

func (a *App) cartDirOf(sys emu.System) string {
	return filepath.Join(a.Dir, "Cartridges", sys.CartFolder())
}

// scanGames refreshes the list, at most every couple of seconds. Files that
// have not changed keep their decoded pictures.
func (a *App) scanGames(force bool) {
	if !force && time.Since(a.gamesAt) < 2*time.Second {
		return
	}
	list, unk := a.scanList(a.oldGames(), a.Set.BeenaJapanese)
	a.applyScan(list, unk)
}

// The Games page looks for games away from the window's thread: opening
// every app package and cartridge to read its name and icon takes seconds
// with a big collection (iOS and Android packages above all), and done
// on the window's thread it left the window "Not responding" at start-up
// and froze it for a moment every couple of seconds after.
type scanResult struct {
	list []*game
	unk  map[string][]string
}

type gameScanner struct {
	mu   sync.Mutex
	busy bool        // a scan is running (window thread only)
	out  *scanResult // a finished scan, not yet shown
	gen  uint64      // scans shown, for the window's redraw stamp
}

// oldGames keys the games listed now, so a scan keeps the ones whose files
// have not changed (and their decoded pictures).
func (a *App) oldGames() map[string]*game {
	old := map[string]*game{}
	for _, g := range a.games {
		old[g.sys.ID+"|"+g.path] = g // two consoles can share a folder
	}
	return old
}

// applyScan shows a scan's result. Window thread.
func (a *App) applyScan(list []*game, unk map[string][]string) {
	markExtraVersions(list)
	a.games, a.unknownFiles, a.gamesAt = list, unk, time.Now()
	a.gamesReady = true
	a.scan.gen++
}

// scanBackground starts a scan on its own goroutine, unless one is running
// or the list is fresh. Window thread.
func (a *App) scanBackground() {
	a.takeScan()
	if a.scan.busy || a.gamesReady && time.Since(a.gamesAt) < 3*time.Second {
		return
	}
	a.scan.busy = true
	old, jp := a.oldGames(), a.Set.BeenaJapanese
	go func() {
		r := &scanResult{}
		defer func() {
			if recover() != nil {
				r = &scanResult{} // shown as no change; the next scan tries again
				r.list = nil
			}
			a.scan.mu.Lock()
			a.scan.out = r
			a.scan.mu.Unlock()
		}()
		r.list, r.unk = a.scanList(old, jp)
	}()
}

// takeScan shows a finished background scan. Window thread (from Tick).
func (a *App) takeScan() {
	a.scan.mu.Lock()
	r := a.scan.out
	a.scan.out = nil
	a.scan.mu.Unlock()
	if r == nil {
		return
	}
	a.scan.busy = false
	if r.list == nil && r.unk == nil {
		a.gamesAt = time.Now() // it failed: keep the list, try again later
		a.gamesReady = true
		return
	}
	a.applyScan(r.list, r.unk)
}

// scanList reads every console's cartridge folder. It may run on any
// goroutine: it reads the App's folders only, and games it keeps from old
// are not changed (a Beena game whose title changes is copied).
func (a *App) scanList(old map[string]*game, beenaJP bool) ([]*game, map[string][]string) {
	cache := a.libCache()
	fresh := newLibCache()
	defer func() { a.keepLibCache(cache, fresh) }()
	var list []*game
	for _, sys := range emu.Systems {
		dir := a.cartDirOf(sys)
		ents, _ := os.ReadDir(dir)
		names := map[string]string{} // lower-case base name -> picture file
		for _, e := range ents {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext == ".png" || ext == ".jpg" || ext == ".jpeg" {
				names[strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))] = e.Name()
			}
		}
		type cartEnt struct {
			name string // inside the folder (a sub-folder's files: "Games/x.apk")
			e    os.DirEntry
		}
		var files []cartEnt
		for _, e := range ents {
			files = append(files, cartEnt{e.Name(), e})
			if e.IsDir() && (sys.ID == "leapfrogapps" || sys.ID == "innotabapps") {
				// LeapFrog apps sorted into folders (Games, E-books)
				sub, _ := os.ReadDir(filepath.Join(dir, e.Name()))
				for _, f := range sub {
					if !f.IsDir() {
						files = append(files, cartEnt{e.Name() + "/" + f.Name(), f})
					}
				}
			}
		}
		for _, ce := range files {
			e := ce.e
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if e.IsDir() || ext == ".txt" || ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".tmp" {
				continue
			}
			fi, err := e.Info()
			if err != nil {
				continue
			}
			p := filepath.Join(dir, filepath.FromSlash(ce.name))
			base := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			pic := names[strings.ToLower(base)]
			if pic != "" {
				pic = filepath.Join(dir, pic)
			} else if sys.ID == "leappad1" || sys.ID == "ltleappad" {
				pic = emu.LeapPadCover(p) // the book's front cover, in its pages folder
			}
			if pic == "" { // a picture Hopper took while it was played
				if cp := a.capturePath(sys, e.Name()); exists(cp) {
					pic = cp
				}
			}
			stamp := fi.ModTime()
			if pic != "" {
				if pf, err := os.Stat(pic); err == nil && pf.ModTime().After(stamp) {
					stamp = pf.ModTime()
				}
			}
			if g := old[sys.ID+"|"+p]; g != nil && g.mod.Equal(stamp) && g.boxArt == (pic != "") {
				if ent, ok := cache.get(sys.ID+"|"+p, fi); ok {
					fresh.put(sys.ID+"|"+p, ent) // kept in the cache too
				}
				if sys.ID == "beena" {
					if t := beenaTitleIn(p, base, beenaJP); t != g.title {
						ng := *g
						ng.title = t
						g = &ng
					}
				}
				list = append(list, g)
				continue
			}
			g := &game{sys: sys, file: ce.name, path: p, title: base, mod: stamp, size: fi.Size()}
			var icon []byte
			key := sys.ID + "|" + p
			if ent, ok := cache.get(key, fi); ok {
				fresh.put(key, ent)
				if ent.Skip {
					continue
				}
				g.title, g.version, g.readable, g.status, g.lightning, icon = ent.Title, ent.Version, ent.Readable, ent.Status, ent.Lightning, ent.Icon
				if sys.ID == "beena" {
					g.title = beenaTitleIn(p, base, beenaJP) // English or Japanese, as set now
				}
			} else {
				// what the file is: opened once, then kept in the library
				// cache until it changes
				probe := func() bool {
					if sys.ID == "didj" {
						if strings.HasPrefix(e.Name(), ".") || ext == ".png" || ext == ".jpg" || ext == ".txt" || ext == ".json" {
							return false
						}
						g.readable = emu.DidjCartOK(p)
						if !g.readable {
							return false
						}
						g.title = emu.DidjCartTitle(p)
					} else if sys.ID == "smartcycle" {
						if ext != ".apk" && ext != ".xapk" {
							return false
						}
						info, err := emu.SmartCycleGameInfo(p)
						if err != nil {
							return false
						}
						g.title, g.version, g.readable, g.status, icon = info.Title, info.Version, info.Playable, info.Status, info.Icon
					} else if sys.ID == "leapfrogapps" || sys.ID == "innotabapps" {
						if ext != ".apk" {
							return false
						}
						info, err := emu.LeapFrogAppFileInfo(p)
						if err != nil || info.Kind == "other" {
							return false // not an app, or one of the tablet's own tools
						}
						g.title, g.version, g.readable, g.status, icon = info.Title, info.Version, info.Playable, info.Status, info.Icon
					} else if sys.ID == "ios" {
						if ext != ".ipa" {
							return false
						}
						info, err := emu.IOSAppInfo(p)
						if err != nil {
							return false
						}
						g.title, g.version, g.readable, g.status, icon = info.Title, info.Version, info.Playable, info.Status, info.Icon
					} else if sys.ID == "leappad1" {
						if ext != ".bin" {
							return false
						}
						g.readable = emu.LeapPadCartOK(p)
					} else if sys.ID == "ltleappad" {
						if ext != ".bin" {
							return false
						}
						g.readable = emu.LittleTouchCartOK(p)
					} else if sys.ID == "beena" {
						if ext != ".bin" {
							return false
						}
						g.readable = emu.BeenaCartOK(p)
						g.title = beenaTitleIn(p, base, beenaJP)
					} else if sys.ID == "vflash" {
						switch ext {
						case ".bin":
							g.readable = emu.VFlashDiscOK(p)
							if !g.readable {
								return false // the boot ROM or another file kept here
							}
						case ".7z": // a packed disc: unpacked when started, unless it already is
							if fileExists(strings.TrimSuffix(p, filepath.Ext(p)) + ".bin") {
								return false
							}
							if g.readable = sevenz.Complete(p); !g.readable {
								g.status = "incomplete download"
							}
						default:
							return false
						}
						g.title = strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
					} else if sys.ID == "pixtermulti" {
						if ext != ".pci" {
							return false
						}
						g.readable = emu.PixterMultiCartOK(p)
						if !g.readable {
							return false
						}
						g.title = emu.PixterMultiCartTitle(e.Name())
					} else if sys.ID == "pixterclassic" {
						if ext != ".pci" {
							return false
						}
						g.readable = emu.PixterClassicCartOK(p)
						if !g.readable {
							return false
						}
						g.title = emu.PixterClassicCartTitle(e.Name())
					} else if sys.ID == "pixter" {
						if ext != ".pci" {
							return false
						}
						g.readable = emu.PixterCartOK(p)
						if !g.readable {
							return false // the console's own ROM, kept here by mistake
						}
						g.title = emu.PixterCartTitle(e.Name())
					} else if sys.ID == "explorer" {
						if ext != ".bin" && ext != ".img" {
							return false
						}
						g.readable = emu.ExplorerCartOK(p)
						g.title = emu.VReaderCartTitle(e.Name())
						if g.readable {
							// the cartridge's own name and icon, as for those kept with the LeapPad2's
							if t, ok := emu.ExplorerGameIn(p, true); ok && t != "" {
								g.title = t
							}
							if info, err := emu.ReadCartInfo(p); err == nil && info.Icon != nil {
								icon = info.Icon
							}
							g.lightning = emu.ExplorerNeedsLightning(p)
						}
					} else if sys.ID == "innotab2" {
						if ext != ".bin" {
							return false
						}
						g.readable = emu.InnoTabCartOK(p)
						g.title = emu.VReaderCartTitle(e.Name())
					} else if sys.ID == "ixl" {
						if ext != ".iso" && ext != ".bin" && ext != ".zip" {
							return false
						}
						g.readable = emu.IXLDiscOK(p)
						if t := emu.IXLDiscTitle(p); t != "" {
							g.title = t
						}
					} else if sys.ID == "vreader" {
						if ext != ".bin" && ext != ".img" { // .img: a plain disk image of the cartridge
							return false
						}
						g.readable = emu.VReaderCartOK(p)
						g.title = emu.VReaderCartTitle(e.Name())
					} else if sys.ID == "mobigo" || sys.ID == "mobigo2" {
						if ext != ".bin" {
							return false
						}
						g.readable = emu.MobiGoCartOK(p)
					} else if sys.ID == "vsmile" || sys.ID == "vsmilemotion" || sys.ID == "vsmilebaby" {
						if !emu.VSmileCartOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "telestory" {
						if !emu.TelestoryBookOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "plugnplay" {
						if !emu.PlugNPlayGameOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "smartv" {
						if !emu.SmarTVCartOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "iquest" {
						if !emu.IQuestCartOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "zippity" {
						if !emu.ZippityCartOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "leapster" {
						if !emu.LeapsterCartOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "pico" {
						if !emu.PicoCartOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "arcade" {
						if !emu.ArcadeGameOK(p) {
							return false
						}
						g.readable = true
						if t := emu.ArcadeTitle(p); t != "" {
							g.title = t
						}
					} else if sys.ID == "nes" {
						if !emu.NESCartOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "flash" {
						if !emu.FlashOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "snes" {
						if !emu.SNESCartOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "gb" {
						if !emu.GBCartOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "gba" {
						if !emu.GBACartOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "gbc" {
						if !emu.GBCCartOK(p) {
							return false
						}
						g.readable = true
					} else if sys.ID == "n64" {
						if !emu.N64CartOK(p) {
							return false
						}
						g.readable = true
						// a .zip's own name is usually the better title
						if t := emu.N64CartTitle(p); t != "" && ext != ".zip" {
							g.title = t
						}
					} else if sys.ID == "clickstart" {
						if ext != ".zip" && ext != ".bin" {
							return false
						}
						if t, err := emu.ClickCartTitle(p); err == nil {
							g.readable = true
							if t != "" {
								g.title = t
							}
						}
					} else if info, err := emu.ReadCartInfo(p); err == nil {
						g.title, g.version, icon, g.readable = info.Title, info.Version, info.Icon, true
					}
					return true
				}
				ok := probe()
				ent := libCacheEnt{Skip: !ok}
				if ok {
					ent.Title, ent.Version, ent.Readable, ent.Status, ent.Lightning, ent.Icon = g.title, g.version, g.readable, g.status, g.lightning, icon
				}
				fresh.put(key, ent.stamped(fi))
				if !ok {
					continue
				}
			}
			if pic != "" {
				if b, err := os.ReadFile(pic); err == nil {
					if g.art, g.aw, g.ah = decodeRGBA(b); g.art != nil {
						g.boxArt = true
					}
				}
			}
			if g.art == nil && icon != nil {
				g.art, g.aw, g.ah = decodeRGBA(icon)
			}
			list = append(list, g)
		}
		if sys.ID == "explorer" {
			list = append(list, a.explorerGamesInLeapPad2(sys, old)...)
		}
	}
	if slices.ContainsFunc(list, func(g *game) bool { return g.sys.ID == "flash" }) {
		go emu.ReadyFlash(filepath.Join(a.Dir, "Storage", "Flash")) // takes seconds the first time
	}
	sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].title) < strings.ToLower(list[j].title) })
	return list, unknownFiles(a, list)
}

// unknownFiles lists, per console, the files in its cartridge folder that
// no console sharing the folder took as a game, so the Games page can say
// why a file put there does not show up.
func unknownFiles(a *App, list []*game) map[string][]string {
	known := map[string]bool{}
	for _, g := range list {
		known[g.path] = true
	}
	out := map[string][]string{}
	for _, sys := range emu.Systems {
		if !sys.Supported {
			continue
		}
		dir := a.cartDirOf(sys)
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			name := e.Name()
			switch strings.ToLower(filepath.Ext(name)) {
			case ".txt", ".png", ".jpg", ".jpeg", ".tmp", ".cue", ".sav", ".json", ".ini", ".db", ".part", ".crdownload":
				continue
			}
			if e.IsDir() || strings.HasPrefix(name, ".") || strings.EqualFold(name, "desktop.ini") || strings.EqualFold(name, "thumbs.db") {
				continue
			}
			p := filepath.Join(dir, name)
			if known[p] {
				continue
			}
			// a .7z disc already unpacked beside its .bin is not lost either
			if strings.EqualFold(filepath.Ext(name), ".7z") && known[strings.TrimSuffix(p, filepath.Ext(p))+".bin"] {
				continue
			}
			out[sys.ID] = append(out[sys.ID], name)
		}
	}
	return out
}

// explorerGamesInLeapPad2 lists the Leapster Explorer games among the
// LeapPad2 cartridges (the LeapPad2 plays the Explorer's cartridges, so they
// are usually kept there): those the Explorer runs, under the Explorer too.
func (a *App) explorerGamesInLeapPad2(sys emu.System, old map[string]*game) []*game {
	lp2, ok := emu.SystemByID("leappad2")
	if !ok {
		return nil
	}
	dir := a.cartDirOf(lp2)
	ents, _ := os.ReadDir(dir)
	var out []*game
	lightning := emu.ExplorerHasLightning(filepath.Join(a.Dir, "Firmware", sys.Folder))
	for _, e := range ents {
		if e.IsDir() || strings.ToLower(filepath.Ext(e.Name())) != ".bin" {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if g := old[sys.ID+"|"+p]; g != nil && g.mod.Equal(fi.ModTime()) {
			out = append(out, g)
			continue
		}
		title, ok := emu.ExplorerGameIn(p, lightning)
		if !ok {
			continue
		}
		g := &game{sys: sys, file: filepath.Join("..", lp2.CartFolder(), e.Name()), path: p, title: title, mod: fi.ModTime(), readable: true}
		if info, err := emu.ReadCartInfo(p); err == nil && info.Icon != nil {
			g.art, g.aw, g.ah = decodeRGBA(info.Icon)
		}
		out = append(out, g)
	}
	return out
}

func decodeRGBA(b []byte) ([]byte, int, int) {
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, 0, 0
	}
	r := img.Bounds()
	if r.Dx() <= 0 || r.Dy() <= 0 || r.Dx() > 4096 || r.Dy() > 4096 {
		return nil, 0, 0
	}
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	// Pictures with transparency sit on the colour of the card's art well.
	draw.Draw(dst, dst.Bounds(), image.NewUniform(wellColour), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, r.Min, draw.Over)
	return dst.Pix, r.Dx(), r.Dy()
}

func (a *App) countGames(sysID string) int {
	n := 0
	for _, g := range a.games {
		if (sysID == "" || g.sys.ID == sysID) && (!g.extra || a.Set.AllVersions) {
			n++
		}
	}
	return n
}

func (a *App) drawLibrary(c *Canvas, x, y, w, h int) {
	a.scanBackground()
	gap := a.px(16)
	headH := a.px(118)
	cols := (w + gap) / (a.px(206) + gap)
	if cols < 2 {
		cols = 2
	}
	cw := (w - (cols-1)*gap) / cols
	artH := cw - a.px(24)
	ch := artH + a.px(118)

	// cards first; the header is painted over whatever scrolls under it
	type card struct {
		sys *emu.System // a console card
		g   *game
	}
	type section struct {
		label string
		cards []card
	}
	var secs []section
	match := func(g *game) bool {
		if g.extra && !a.Set.AllVersions {
			if r := a.rec(g.sys.ID, g.file); r == nil || !r.Fav {
				return false
			}
		}
		return (a.sysTab == "" || g.sys.ID == a.sysTab) && (a.libQuery == "" || strings.Contains(strings.ToLower(g.title), strings.ToLower(a.libQuery)))
	}
	if a.libQuery == "" {
		// what was played last, one row of it
		var rc []card
		for _, g := range a.recentGames(cols) {
			if match(g) {
				rc = append(rc, card{g: g})
			}
		}
		if len(rc) > 0 {
			secs = append(secs, section{"Recently played", rc})
		}
	}
	var cards []card
	for i := range emu.Systems {
		if s := &emu.Systems[i]; a.libQuery == "" && (a.sysTab == "" && s.Supported || a.sysTab == s.ID) {
			cards = append(cards, card{sys: s})
		}
	}
	for pass := 0; pass < 2; pass++ { // favourites first
		for _, g := range a.games {
			r := a.rec(g.sys.ID, g.file)
			if fav := r != nil && r.Fav; match(g) && fav == (pass == 0) {
				cards = append(cards, card{g: g})
			}
		}
	}
	all := "All games and consoles"
	if len(secs) == 0 {
		all = ""
	}
	if a.sysTab != "" && a.libQuery == "" {
		// files put in this console's folder that are not its games
		if u := a.unknownFiles[a.sysTab]; len(u) > 0 {
			sys, _ := emu.SystemByID(a.sysTab)
			what := "file here is"
			if len(u) > 1 {
				what = fmt.Sprintf("%d files here are", len(u))
			}
			secs = append(secs, section{fmt.Sprintf("Not shown: %s not recognised as %s games: %s", what, sys.Name, strings.Join(u, ", ")), nil})
			all = ""
		}
	}
	if !a.gamesReady {
		all = "Looking for your games…"
	}
	secs = append(secs, section{all, cards})
	top := y + headH
	labelH := a.px(34)
	total := 0
	// a first start: no games yet, so say where to begin
	welcomeH := 0
	if len(a.games) == 0 && a.gamesReady && a.sysTab == "" && a.libQuery == "" {
		welcomeH = a.px(200)
		total += welcomeH
	}
	for _, sc := range secs {
		if sc.label != "" {
			total += labelH
		}
		total += (len(sc.cards) + cols - 1) / cols * (ch + gap)
	}
	a.libMax = total - (h - top) + a.px(8)
	if a.libMax < 0 {
		a.libMax = 0
	}
	if a.libScroll > a.libMax {
		a.libScroll = a.libMax
	}
	var over []hit // card targets, added after the header's so the header wins where they overlap
	sy := top - a.libScroll
	a.navCards, a.navView = a.navCards[:0], h-top
	a.cardRects = a.cardRects[:0]
	navRow := 0
	if welcomeH > 0 {
		if sy+welcomeH > top && sy < h {
			bh := welcomeH - gap
			c.Outline(x, sy, w, bh, a.px(14), 1, cLine, cCard)
			c.Text(a.F.Strong, x+a.px(20), sy+a.px(18), "Welcome to Hopper", cInk)
			ty := a.wrap(c, a.F.Body, x+a.px(20), sy+a.px(46), min(w-a.px(40), a.px(760)), "Hopper plays your own cartridges with each console's own system software, which you add once. Start on the Set up page: drop the files you have there, and Hopper works out which console each one is for.", cMuted)
			n := len(a.hits)
			a.button(c, x+a.px(20), max(ty+a.px(10), sy+bh-a.px(56)), 0, "Set up a console", true, func() { a.SetPage(pgFirmware) })
			over = append(over, a.hits[n:]...)
			a.hits = a.hits[:n]
		}
		sy += welcomeH
	}
	for _, sc := range secs {
		if sc.label != "" {
			if sy+labelH > top && sy < h {
				c.Text(a.F.Small, x, sy+a.px(6), fitText(a.F.Small, sc.label, w), cMuted)
			}
			sy += labelH
		}
		for i, cd := range sc.cards {
			cx := x + (i%cols)*(cw+gap)
			cy := sy + (i/cols)*(ch+gap)
			nc := navCard{row: navRow + i/cols, col: i % cols, top: cy - top + a.libScroll, h: ch}
			if cd.sys != nil {
				sys := *cd.sys
				nc.key = "sys:" + sys.ID
				nc.act = func() {
					if a.canContinue(sys.ID, "") {
						a.Continue(sys.ID, "", sys.Name)
					} else {
						a.Launch(sys.ID, "", sys.Name)
					}
				}
			} else {
				g := cd.g
				nc.key, nc.sel = g.path, g.path
				nc.act = func() {
					if a.canContinue(g.sys.ID, g.file) {
						a.Continue(g.sys.ID, g.file, g.title)
					} else {
						a.Launch(g.sys.ID, g.file, g.title)
					}
				}
				nc.fav = func() { a.toggleFav(g) }
			}
			if sc.label == "Recently played" {
				nc.key = "recent:" + nc.key // the same game is further down as well
			}
			a.navCards = append(a.navCards, nc)
			if cy+ch < top || cy > h {
				continue
			}
			if cd.sys != nil {
				a.drawSystemCard(c, cx, cy, cw, ch, artH, *cd.sys, top, &over)
			} else {
				a.drawGameCard(c, cx, cy, cw, ch, artH, cd.g, top, &over)
			}
		}
		sy += (len(sc.cards) + cols - 1) / cols * (ch + gap)
		navRow += (len(sc.cards) + cols - 1) / cols
	}
	a.hits = append(a.hits, over...)
	a.scrollBarAt(c, x+w+a.px(12), top, h-top-a.px(8), &a.libScroll, a.libMax, h-top)

	// header
	c.Fill(x-a.px(32), 0, w+a.px(64), top-a.px(6), cPaper)
	c.Text(a.F.Title, x, y, "Games", cInk)
	a.info(c, x+a.F.Title.Width("Games")+a.px(12), y+(a.F.Title.Height()-a.px(18))/2+a.px(2), "page:Games")
	// search: typing on this page filters the games
	{
		sx := x + a.F.Title.Width("Games") + a.px(48)
		txt, col := "Type to search your games", Color(cMuted)
		if a.libQuery != "" {
			txt, col = "Search: "+a.libQuery+"   (Esc clears)", cInk
		} else if a.Sess != nil {
			txt = "" // the keys are the running game's buttons
		}
		c.Text(a.F.Small, sx, y+(a.F.Title.Height()-a.F.Small.Height())/2+a.px(2), txt, col)
	}
	bx := x + w
	rw := a.F.Strong.Width("Refresh") + a.px(36)
	bx -= rw
	a.button(c, bx, y-a.px(2), rw, "Refresh", false, func() { a.scanGames(true); a.toast("Games list refreshed") })
	if a.sysTab == "leappad1" || a.sysTab == "ltleappad" { // the books known to work, and what of them is here
		tw := a.F.Strong.Width("Working books") + a.px(36)
		bx -= tw + a.px(10)
		a.button(c, bx, y-a.px(2), tw, "Working books", false, a.showBooks)
	}
	if a.hasExtraVersions(a.sysTab) { // one card per title, or every dump
		lbl := "Show all versions"
		if a.Set.AllVersions {
			lbl = "One per title"
		}
		tw := a.F.Strong.Width(lbl) + a.px(36)
		bx -= tw + a.px(10)
		a.button(c, bx, y-a.px(2), tw, lbl, false, func() {
			a.Set.AllVersions = !a.Set.AllVersions
			a.save()
			if a.Set.AllVersions {
				a.toast("Showing every version of each game (revisions and alternative dumps)")
			} else {
				a.toast("Showing one version of each game: the newest revision")
			}
		})
	}
	if a.sysTab == "beena" { // English or original Japanese titles
		lbl := "Japanese titles"
		if a.Set.BeenaJapanese {
			lbl = "English titles"
		}
		tw := a.F.Strong.Width(lbl) + a.px(36)
		bx -= tw + a.px(10)
		a.button(c, bx, y-a.px(2), tw, lbl, false, a.toggleBeenaTitles)
	}
	fw := a.F.Strong.Width("Open games folder") + a.px(36)
	bx -= fw + a.px(10)
	a.button(c, bx, y-a.px(2), fw, "Open games folder", true, func() {
		dir := filepath.Join(a.Dir, "Cartridges")
		if s, ok := emu.SystemByID(a.sysTab); ok {
			dir = a.cartDirOf(s)
		}
		if a.OpenFolder != nil {
			a.OpenFolder(dir)
		}
	})
	// console tabs, on a strip of their own: when they are wider than the
	// page they scroll sideways (mouse wheel over them, or the edge arrows)
	ty := y + a.px(58)
	sh := a.px(40)
	if a.tabStrip == nil || a.tabStrip.W != c.W || a.tabStrip.H != sh {
		a.tabStrip = NewCanvas(c.W, sh)
	}
	st := a.tabStrip
	st.Fill(0, 0, st.W, st.H, cPaper)
	a.tabArea = [4]int{x, ty - a.px(4), w, sh}
	tabsW := 0
	var tabHits []hit
	tx := x - a.tabScroll
	tab := func(id, name string, n int, enabled bool) {
		label := name
		cnt := fmt.Sprintf("%d", n)
		tw := a.F.Strong.Width(label) + a.px(8) + a.F.Small.Width(cnt)
		col := Color(cMuted)
		if a.sysTab == id {
			col = cInk
			st.RoundRect(tx, a.px(34), tw, a.px(3), a.px(1), cSun)
		} else if a.hover(tx, ty-a.px(4), tw, a.px(36)) && a.hover(x, ty-a.px(4), w, a.px(36)) {
			col = cInk
		}
		f := a.F.Body
		if a.sysTab == id {
			f = a.F.Strong
		}
		st.Text(f, tx, a.px(4), label, col)
		st.Text(a.F.Small, tx+a.F.Strong.Width(label)+a.px(8), a.px(8), cnt, cMuted)
		// only the part of the tab inside the page can be clicked
		hx0, hx1 := max(tx, x), min(tx+tw, x+w)
		if hx1 > hx0 {
			tabHits = append(tabHits, hit{hx0, ty - a.px(4), hx1 - hx0, a.px(40), func() { a.sysTab, a.libScroll = id, 0 }})
		}
		tx += tw + a.px(28)
		tabsW += tw + a.px(28)
	}
	tab("", "All games", a.countGames(""), true)
	for _, s := range emu.Systems {
		tab(s.ID, s.Name, a.countGames(s.ID), s.Supported)
	}
	tabsW -= a.px(28)
	a.tabMax = max(0, tabsW-w)
	if a.tabScroll > a.tabMax {
		a.tabScroll = a.tabMax
	}
	// copy the visible part of the strip onto the page, fading the edges
	// where more tabs are hidden
	fade := a.px(36)
	for row := 0; row < sh; row++ {
		dy := ty - a.px(4) + row
		if dy < 0 || dy >= c.H {
			continue
		}
		x0, x1 := max(x, 0), min(x+w, c.W)
		if x1 > x0 {
			copy(c.Pix[(dy*c.W+x0)*4:(dy*c.W+x1)*4], st.Pix[(row*st.W+x0)*4:(row*st.W+x1)*4])
		}
	}
	edge := func(ex int, dir int) { // dir +1: fade grows to the right
		for i := 0; i < fade; i++ {
			al := 255 * (i + 1) / fade
			col := ex + i
			if dir < 0 {
				col = ex - i
			}
			for row := 0; row < sh; row++ {
				c.blend(col, ty-a.px(4)+row, cPaper, al)
			}
		}
	}
	arrow := func(ax int, left bool) {
		r := a.px(13)
		cy := ty + a.px(12)
		c.RoundRect(ax-r, cy-r, 2*r, 2*r, r, cCard)
		// a small triangle pointing the way the tabs go
		th := a.px(5)
		for i := -th; i <= th; i++ {
			l := (th - abs(i)) * 6 / 5
			if left {
				c.Fill(ax+a.px(3)-l, cy+i, l+1, 1, cInk)
			} else {
				c.Fill(ax-a.px(3), cy+i, l+1, 1, cInk)
			}
		}
		step := w * 2 / 3
		if left {
			step = -step
		}
		tabHits = append(tabHits, hit{ax - r, cy - r, 2 * r, 2 * r, func() { a.tabScroll = max(0, min(a.tabMax, a.tabScroll+step)) }})
	}
	if a.tabScroll < a.tabMax {
		edge(x+w-fade, +1)
		arrow(x+w-a.px(13), false)
	}
	if a.tabScroll > 0 {
		edge(x+fade-1, -1)
		arrow(x+a.px(13), true)
	}
	a.hits = append(a.hits, tabHits...)
	c.Fill(x, ty+a.px(40), w, 1, cLine)
}

// cardFrame draws a card's body and reports whether the pointer is on it.
func (a *App) cardFrame(c *Canvas, x, y, w, h int, selected bool, top int) bool {
	hov := a.hover(x, y, w, h) && a.my >= top
	line := Color(cLine)
	if selected {
		line = cSun
	} else if hov {
		line = 0x3F6A7C
	}
	c.Outline(x, y, w, h, a.px(14), a.px(1)+b2i(selected), line, cCard)
	return hov
}

func (a *App) drawSystemCard(c *Canvas, x, y, w, h, artH int, sys emu.System, top int, over *[]hit) {
	sysHov := a.cardFrame(c, x, y, w, h, a.navKey == "sys:"+sys.ID, top)
	defer func() {
		// "Reset progress": every game of this console, its save slots and its
		// memory, at the foot of the picture, above Continue and Restart
		key := "sys:" + sys.ID
		ax, ay, aw := x+a.px(12), y+a.px(12), w-a.px(24)
		ry := ay + artH - a.px(42)
		if (sysHov || a.navKey == "sys:"+sys.ID || a.eraseArmedFor(key)) && sys.Supported && ry > top {
			running := a.Sess != nil && a.runSys == sys.ID
			a.drawResetButton(c, ax+a.px(8), ry, aw-a.px(16), a.eraseArmedFor(key), func() {
				a.eraseClick(key, "the "+sys.Name, sys.ID, func() []string { return a.consoleSaveFiles(sys.ID) }, running)
			}, over)
		}
	}()
	ax, ay, aw := x+a.px(12), y+a.px(12), w-a.px(24)
	c.RoundRect(ax, ay, aw, artH, a.px(10), cDeep)
	// a little picture of the console, in its family's shape
	a.drawConsoleGlyph(c, ax, ay, aw, artH, sys.ID)
	ty := ay + artH + a.px(12)
	c.Text(a.F.Strong, ax, ty, fitText(a.F.Strong, sys.Name, aw), cInk)
	if sys.Supported && !a.systemReady(sys) {
		// what the player needs to know first, in place of the specifications
		c.Text(a.F.Small, ax, ty+a.px(24), fitText(a.F.Small, "Needs firmware: see Set up", aw+a.px(8)), cWarnFg)
	} else {
		c.Text(a.F.Small, ax, ty+a.px(24), fitText(a.F.Small, sys.Screen+", "+sys.Chip, aw+a.px(8)), cMuted)
	}
	by := y + h - a.px(50)
	if !sys.Supported {
		pw := a.F.Small.Width("Planned") + a.px(20)
		c.RoundRect(ax, by+a.px(8), pw, a.px(24), a.px(12), cHover)
		c.Text(a.F.Small, ax+a.px(10), by+a.px(8)+(a.px(24)-a.F.Small.Height())/2, "Planned", cMuted)
		return
	}
	running := a.Sess != nil && a.runSys == sys.ID && a.runCart == ""
	label := "Turn on"
	if running {
		label = "Show"
	}
	btnW := a.px(88)
	if y+h-a.px(50) >= top-a.px(10) {
		n := len(a.hits)
		if !running && a.systemReady(sys) && a.canContinue(sys.ID, "") {
			bw := a.button(c, ax, by, 0, "Continue", true, func() { a.Continue(sys.ID, "", sys.Name) })
			a.button(c, ax+bw+a.px(8), by, aw-bw-a.px(8), "Restart", false, func() { a.Launch(sys.ID, "", sys.Name) })
		} else {
			btnW = a.button(c, ax, by, 0, label, true, func() { a.Launch(sys.ID, "", sys.Name) })
		}
		*over = append(*over, a.hits[n:]...)
		a.hits = a.hits[:n]
	}
	if !a.systemReady(sys) {
		// the card says so above; the (i) after the button explains
		x := ax + btnW + a.px(8)
		n := len(a.hits)
		a.info(c, x, by+a.px(9), "lib:firmware")
		*over = append(*over, a.hits[n:]...)
		a.hits = a.hits[:n]
	}
}

func (a *App) drawGameCard(c *Canvas, x, y, w, h, artH int, g *game, top int, over *[]hit) {
	selected := a.sel == g.path
	a.cardRects = append(a.cardRects, cardRect{x, max(y, top), w, y + h - max(y, top), g})
	hov := a.cardFrame(c, x, y, w, h, selected, top)
	ax, ay, aw := x+a.px(12), y+a.px(12), w-a.px(24)
	c.RoundRect(ax, ay, aw, artH, a.px(10), cDeep)
	if g.art != nil {
		// Fit the picture inside the well. Small cartridge icons are
		// enlarged by at most three times so they do not turn to mush.
		dw, dh := aw, aw*g.ah/g.aw
		if dh > artH {
			dw, dh = artH*g.aw/g.ah, artH
		}
		if !g.boxArt && dw > g.aw*3*int(a.Scale+0.5) {
			dw, dh = g.aw*3*int(a.Scale+0.5), g.ah*3*int(a.Scale+0.5)
		}
		if !g.boxArt {
			dw, dh = dw*82/100, dh*82/100
		}
		c.BlitRGBA(g.art, g.aw, g.ah, ax+(aw-dw)/2, ay+(artH-dh)/2, dw, dh, true)
	} else {
		a.drawCover(c, ax, ay, aw, artH, g)
	}
	ty := ay + artH + a.px(12)
	// title, up to two lines
	lines := wrapTitle(a.F.Strong, g.title, aw, 2)
	for i, l := range lines {
		c.Text(a.F.Strong, ax, ty+i*a.px(22), l, cInk)
	}
	by := y + h - a.px(50)
	playable := g.sys.Supported
	running := a.Sess != nil && a.runSys == g.sys.ID && a.runCart == g.file
	rec := a.rec(g.sys.ID, g.file)
	dump := a.dumpNote(g)
	// favourite: a star in the picture's corner, shown when set or pointed at
	if fav := rec != nil && rec.Fav; (fav || hov) && ay+a.px(34) > top {
		sx, sy := ax+aw-a.px(30), ay+a.px(6)
		c.RoundRect(sx, sy, a.px(24), a.px(24), a.px(12), cCard)
		col := Color(cMuted)
		if fav {
			col = cSun
		}
		drawStar(c, sx+a.px(12), sy+a.px(12), a.px(8), col)
		*over = append(*over, hit{sx - a.px(3), sy - a.px(3), a.px(30), a.px(30), func() { a.toggleFav(g) }})
	}

	if (hov || selected || running) && playable {
		label := "Play"
		if running {
			label = "Show"
		}
		if by >= top-a.px(10) {
			n := len(a.hits)
			bx := ax
			// "Reset progress": at the foot of the picture, above the buttons
			key := "game:" + g.path
			cont := !running && a.canContinue(g.sys.ID, g.file)
			if ry := ay + artH - a.px(42); ry > top {
				a.drawResetButton(c, ax+a.px(8), ry, aw-a.px(16), a.eraseArmedFor(key), func() {
					a.eraseClick(key, g.title, g.sys.ID, func() []string { return a.gameSaveFiles(g.sys.ID, g.file) }, running)
				}, &a.hits)
			}
			if cont {
				bx += a.button(c, bx, by, 0, "Continue", true, func() { a.Continue(g.sys.ID, g.file, g.title) }) + a.px(8)
				a.button(c, bx, by, ax+aw-bx, "Restart", false, func() { a.Launch(g.sys.ID, g.file, g.title) })
			} else {
				a.button(c, bx, by, 0, label, true, func() { a.Launch(g.sys.ID, g.file, g.title) })
			}
			*over = append(*over, a.hits[n:]...)
			a.hits = a.hits[:n]
		}
		if running {
			c.Text(a.F.Small, ax+a.px(84), by+a.px(11), "running", cOkFg)
		}
	} else if t := playedText(rec, time.Now()); t != "" && playable && dump == "" {
		c.Text(a.F.Small, ax, by+a.px(8)+(a.px(24)-a.F.Small.Height())/2, t, cMuted)
	} else {
		badge := "Cartridge"
		if g.sys.ID == "ios" {
			badge = "App"
		}
		if g.sys.ID == "smartcycle" {
			badge = "Game"
		}
		if g.sys.ID == "leapfrogapps" || g.sys.ID == "innotabapps" {
			badge = "App"
			if g.status == "E-book" || g.status == "Game" {
				badge = g.status
			}
		}
		if !playable || a.sysTab == "" {
			// in All games, which console the card starts (consoles that
			// share a cartridge folder list the same file each)
			badge = g.sys.Name
		}
		badge = fitText(a.F.Small, badge, aw-a.px(20))
		pw := a.F.Small.Width(badge) + a.px(20)
		c.RoundRect(ax, by+a.px(8), pw, a.px(24), a.px(12), cHover)
		c.Text(a.F.Small, ax+a.px(10), by+a.px(8)+(a.px(24)-a.F.Small.Height())/2, badge, cInk)
		meta := ""
		switch {
		case (g.sys.ID == "ios" || g.sys.ID == "smartcycle") && playable:
			meta = g.status
		case (g.sys.ID == "leapfrogapps" || g.sys.ID == "innotabapps") && !playable:
			meta = g.status
		case !playable:
			meta = "not playable yet"
		case g.version != "":
			meta = "version " + g.version
		case !g.readable && g.status != "":
			meta = g.status
		case !g.readable:
			meta = "unrecognised file"
		case g.lightning && !a.explorerLightning():
			meta = "needs Lightning"
		}
		col := Color(cMuted)
		if dump != "" {
			meta, col = "damaged dump", cClay
		}
		if room := aw - pw - a.px(10); room > a.px(20) {
			c.Text(a.F.Small, ax+pw+a.px(10), by+a.px(8)+(a.px(24)-a.F.Small.Height())/2, fitText(a.F.Small, meta, room), col)
		}
	}
	// The whole card selects; a second click soon after plays (double-click).
	if y+h > top {
		cy, chh := y, h
		if cy < top {
			chh -= top - cy
			cy = top
		}
		*over = append([]hit{{x, cy, w, chh, func() {
			if a.sel == g.path && time.Since(a.selAt) < 500*time.Millisecond {
				if a.canContinue(g.sys.ID, g.file) {
					a.Continue(g.sys.ID, g.file, g.title)
				} else {
					a.Launch(g.sys.ID, g.file, g.title)
				}
				return
			}
			a.sel, a.selAt = g.path, time.Now()
		}}}, *over...)
	}
}

// wellColour is cDeep as an image colour.
var wellColour = func() color.RGBA {
	v := uint32(cDeep)
	return color.RGBA{uint8(v >> 16 & 255), uint8(v >> 8 & 255), uint8(v & 255), 255}
}()

// systemReady reports whether a system's firmware is in place. The answer
// for the ClickStart is looked up at most every few seconds.
func (a *App) systemReady(sys emu.System) bool {
	switch sys.ID {
	case "mobigo2", "mobigo":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			dir := filepath.Join(a.Dir, "Firmware", sys.Folder)
			var err error
			if sys.ID == "mobigo2" {
				_, _, _, err = emu.MobiGo2Firmware(dir)
			} else {
				_, err = emu.MobiGo1Firmware(dir)
			}
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "didj":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, err := emu.DidjFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "explorer":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, err := emu.ExplorerFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "ixl":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, err := emu.IXLFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "innotab2":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, _, err := emu.InnoTabFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "vreader":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, err := emu.VReaderFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "leapster":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, err := emu.LeapsterFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "iquest":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, err := emu.IQuestFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "zippity":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, err := emu.ZippityFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "vflash":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, err := emu.VFlashFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "pixtermulti":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, err := emu.PixterMultiFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "pixterclassic":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, _, err := emu.PixterClassicFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "pixter":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, _, err := emu.PixterFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "beena":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 3*time.Second {
			_, err := emu.BeenaFirmware(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = err == nil, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "ltleappad":
		if a.mgFwAt[sys.ID].IsZero() || time.Since(a.mgFwAt[sys.ID]) > 10*time.Second {
			ok := emu.LittleTouchBaseThere(filepath.Join(a.Dir, "Firmware", sys.Folder))
			if a.mgFwAt == nil {
				a.mgFwAt, a.mgFwOK = map[string]time.Time{}, map[string]bool{}
			}
			a.mgFwOK[sys.ID], a.mgFwAt[sys.ID] = ok, time.Now()
		}
		return a.mgFwOK[sys.ID]
	case "ios", "smartcycle", "leapfrogapps", "innotabapps", "leappad1", "plugnplay", "telestory", "smartv", "n64", "pico", "nes", "flash", "snes", "gb", "gbc", "gba", "arcade":
		return true // no firmware: Hopper supplies iOS itself; LeapPad books carry their own
	case "vsmile", "vsmilemotion":
		_, err := emu.FindVSmileBIOS(filepath.Join(a.Dir, "Firmware", sys.Folder))
		return err == nil
	case "vsmilebaby":
		_, err := emu.FindVSmileBabyBIOS(filepath.Join(a.Dir, "Firmware", sys.Folder))
		return err == nil
	case "clickstart":
	default:
		return a.fwOK
	}
	if time.Since(a.clickFwAt) > 3*time.Second {
		_, err := emu.FindClickBIOS(filepath.Join(a.Dir, "Firmware", sys.Folder))
		a.clickFwOK, a.clickFwAt = err == nil, time.Now()
	}
	return a.clickFwOK
}

// drawStar fills a five-pointed star of outer radius r centred on (cx, cy).
func drawStar(c *Canvas, cx, cy, r int, col Color) {
	var px, py [10]float64
	for i := 0; i < 10; i++ {
		rad := float64(r)
		if i%2 == 1 {
			rad *= 0.42
		}
		ang := -math.Pi/2 + float64(i)*math.Pi/5
		px[i], py[i] = float64(cx)+rad*math.Cos(ang), float64(cy)+rad*math.Sin(ang)
	}
	for y := cy - r; y <= cy+r; y++ {
		fy := float64(y) + 0.5
		var xs []float64
		for i := 0; i < 10; i++ {
			j := (i + 1) % 10
			if (py[i] <= fy) != (py[j] <= fy) {
				xs = append(xs, px[i]+(fy-py[i])/(py[j]-py[i])*(px[j]-px[i]))
			}
		}
		sort.Float64s(xs)
		for k := 0; k+1 < len(xs); k += 2 {
			if x0, x1 := int(xs[k]+0.5), int(xs[k+1]+0.5); x1 > x0 {
				c.Fill(x0, y, x1-x0, 1, col)
			}
		}
	}
}

type cardRect struct {
	x, y, w, h int
	g          *game
}

// DropFile is called when a file is dropped on the window at (x, y). A PNG
// or JPG dropped on a game's tile becomes that game's picture: it is copied
// next to the game's file under the game's name.
func (a *App) DropFile(path string, x, y int) {
	if a.dropSetup(path) {
		return
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		a.toast("Drop a PNG or JPG picture onto a game to give it that picture")
		return
	}
	if a.page != pgLibrary {
		a.toast("Drop the picture onto a game on the Games page")
		return
	}
	var g *game
	for _, r := range a.cardRects {
		if x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h {
			g = r.g
		}
	}
	if g == nil {
		a.toast("Drop the picture onto a game's tile")
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		a.fail("setting a game's picture", "The picture could not be read: "+err.Error())
		return
	}
	if pix, _, _ := decodeRGBA(b); pix == nil {
		a.toast("That file is not a picture Hopper can read")
		return
	}
	base := strings.TrimSuffix(g.path, filepath.Ext(g.path))
	if strings.EqualFold(path, base+ext) {
		return // it is already this game's picture
	}
	for _, e := range []string{".png", ".jpg", ".jpeg"} { // one picture a game
		os.Remove(base + e)
	}
	if err := os.WriteFile(base+ext, b, 0o644); err != nil {
		a.fail("setting a game's picture", "The picture could not be saved: "+err.Error())
		return
	}
	a.scanGames(true)
	a.recGen++
	a.toast("Picture set for " + g.title)
}

// wrapTitle breaks s into at most n lines no wider than w: at spaces, or
// inside a word too long for a line (file names often have no spaces), and
// ends the last line with "…" when the rest does not fit.
func wrapTitle(f *Font, s string, w, n int) []string {
	var lines []string
	line := ""
	for _, wd := range strings.Fields(s) {
		t := strings.TrimSpace(line + " " + wd)
		if f.Width(t) <= w {
			line = t
			continue
		}
		if line != "" {
			lines = append(lines, line)
		}
		line = ""
		for f.Width(wd) > w { // a word longer than a line: split it
			r := []rune(wd)
			k := len(r)
			for k > 1 && f.Width(string(r[:k])) > w {
				k--
			}
			lines = append(lines, string(r[:k]))
			wd = string(r[k:])
		}
		line = wd
	}
	if line != "" || len(lines) == 0 {
		lines = append(lines, line)
	}
	if len(lines) > n {
		lines = append(lines[:n-1], fitText(f, strings.Join(lines[n-1:], " "), w))
	}
	return lines
}

// beenaTitle is the name a Beena cartridge is listed by: English, or its
// original romanised Japanese title when that is chosen; base (the file
// name) when it is not a known cartridge.
func (a *App) beenaTitle(path, base string) string {
	return beenaTitleIn(path, base, a.Set.BeenaJapanese)
}

func beenaTitleIn(path, base string, japanese bool) string {
	t := emu.BeenaCartTitle(path)
	if japanese {
		t = emu.BeenaJapaneseTitle(path)
	}
	if t == "" {
		return base
	}
	return t
}

// toggleBeenaTitles switches the Beena games between English and their
// original Japanese titles.
func (a *App) toggleBeenaTitles() {
	a.Set.BeenaJapanese = !a.Set.BeenaJapanese
	a.save()
	for _, g := range a.games {
		if g.sys.ID == "beena" {
			g.title = a.beenaTitle(g.path, strings.TrimSuffix(g.file, filepath.Ext(g.file)))
		}
	}
	sort.SliceStable(a.games, func(i, j int) bool { return strings.ToLower(a.games[i].title) < strings.ToLower(a.games[j].title) })
	if a.Set.BeenaJapanese {
		a.toast("Beena games: original Japanese titles")
	} else {
		a.toast("Beena games: English titles")
	}
}

// versionTag matches the No-Intro tags that tell dumps of one title apart:
// (Rev 1), (Alt), (Alt 2), (v1.1) and the like.
var versionTag = regexp.MustCompile(`(?i)\s*\((rev [0-9a-z.]+|alt( [0-9]+)?|v[0-9][0-9.]*|beta|proto)\)`)

// markExtraVersions marks, among the V.Smile family's games, the dumps
// that differ from another only by revision: each title keeps its newest
// revision (a full-size dump over a short one, not an "Alt" dump).
func markExtraVersions(list []*game) {
	best := map[string]*game{}
	for _, g := range list {
		g.extra = false
		switch g.sys.ID {
		case "vsmile", "vsmilemotion", "vsmilebaby":
		default:
			continue
		}
		k := g.sys.ID + "|" + strings.ToLower(versionTag.ReplaceAllString(g.title, ""))
		if b := best[k]; b == nil || versionRank(g) > versionRank(b) {
			if b != nil {
				b.extra = true
			}
			best[k] = g
		} else {
			g.extra = true
		}
	}
}

// versionRank orders a title's dumps: bigger dumps first (a 6 MB dump of an
// 8 MB cartridge is short), then plain over Alt, then the highest revision.
func versionRank(g *game) int64 {
	t := strings.ToLower(g.title)
	r := g.size >> 16 << 16
	if !strings.Contains(t, "(alt") {
		r += 1 << 12
	}
	if i := strings.Index(t, "(rev "); i >= 0 {
		n := 0
		fmt.Sscanf(t[i+5:], "%d", &n)
		r += int64(n) & 0xfff
	}
	return r
}

// hasExtraVersions reports whether a console's tab has dumps that
// markExtraVersions folds away.
func (a *App) hasExtraVersions(sysID string) bool {
	for _, g := range a.games {
		if g.extra && g.sys.ID == sysID {
			return true
		}
	}
	return false
}

// consoleShape is the family a console's picture is drawn from.
func consoleShape(id string) string {
	switch id {
	case "gb", "gbc", "gba", "leapstergs", "explorer", "didj", "mobigo", "mobigo2", "pixter", "pixterclassic", "pixtermulti", "vreader":
		return "handheld"
	case "clickstart", "vsmile", "vsmilemotion", "vsmilebaby", "plugnplay", "smartv", "beena", "vflash", "telestory":
		return "tv"
	case "leappad1", "ltleappad":
		return "book"
	}
	return "tablet"
}

// drawConsoleGlyph draws a simple picture of a console of id's family,
// centred in the well at (ax, ay), aw wide and artH high.
func (a *App) drawConsoleGlyph(c *Canvas, ax, ay, aw, artH int, id string) {
	bw, bh := aw*72/100, aw*40/100
	switch consoleShape(id) {
	case "handheld":
		bw = aw * 78 / 100
		bx, by := ax+(aw-bw)/2, ay+(artH-bh)/2
		c.RoundRect(bx, by, bw, bh, bh/2, cShell)
		c.RoundRect(bx+bw*30/100, by+bh*16/100, bw*40/100, bh*68/100, a.px(4), cDeep)
		d := bh * 30 / 100
		// a cross of a direction pad on the left, a button on the right
		cx, cy, t := bx+bw*15/100, by+bh/2, d*36/100
		c.RoundRect(cx-d/2, cy-t/2, d, t, t/3, cShell2)
		c.RoundRect(cx-t/2, cy-d/2, t, d, t/3, cShell2)
		c.RoundRect(bx+bw-bw*8/100-d, by+(bh-d)/2, d, d, d/2, cShell2)
	case "tv":
		// a television on its stand, with a joystick beside it
		tw, th := aw*58/100, aw*40/100
		tx, ty := ax+aw*12/100, ay+(artH-th)/2-a.px(6)
		c.RoundRect(tx+tw/2-tw/8, ty+th-a.px(2), tw/4, a.px(10), a.px(3), cShell2)
		c.RoundRect(tx+tw/2-tw/4, ty+th+a.px(6), tw/2, a.px(5), a.px(2), cShell2)
		c.RoundRect(tx, ty, tw, th, th*12/100, cShell)
		c.RoundRect(tx+th*9/100, ty+th*9/100, tw-th*18/100, th*82/100, a.px(4), cDeep)
		jw, jh := aw*16/100, aw*12/100
		jx, jy := tx+tw+aw*5/100, ty+th+a.px(11)-jh
		c.RoundRect(jx+jw/2-jw/12, jy-jh*70/100, jw/6, jh*80/100, jw/12, cShell2)
		c.RoundRect(jx+jw/2-jw/6, jy-jh*85/100, jw/3, jw/3, jw/6, cShell)
		c.RoundRect(jx, jy, jw, jh, jh*30/100, cShell)
	case "book":
		// an open book on its base, with the pen beside it
		bw, bh = aw*64/100, aw*42/100
		bx, by := ax+(aw-bw)/2-a.px(6), ay+(artH-bh)/2
		c.RoundRect(bx-a.px(4), by-a.px(4), bw+a.px(8), bh+a.px(8), bh*14/100, cShell)
		pw := bw/2 - a.px(3)
		c.RoundRect(bx, by, pw, bh, a.px(4), cShell2)
		c.RoundRect(bx+bw-pw, by, pw, bh, a.px(4), cShell2)
		for i := 1; i <= 3; i++ { // lines of print
			ly := by + bh*i/5
			c.RoundRect(bx+pw*15/100, ly, pw*70/100, a.px(3), a.px(1), cShell)
			c.RoundRect(bx+bw-pw+pw*15/100, ly, pw*70/100, a.px(3), a.px(1), cShell)
		}
		px := bx + bw + a.px(14)
		c.RoundRect(px, by-a.px(2), a.px(7), bh*85/100, a.px(3), cShell2)
		c.RoundRect(px+a.px(1), by+bh*85/100-a.px(4), a.px(5), a.px(8), a.px(2), cShell)
	default: // a tablet
		bx, by := ax+(aw-bw)/2, ay+(artH-bh)/2
		c.RoundRect(bx, by, bw, bh, bh*22/100, cShell)
		c.RoundRect(bx+bh*10/100, by+bh*10/100, bw-bh*20/100, bh*80/100, bh*16/100, cShell2)
		c.RoundRect(bx+bw*22/100, by+bh*18/100, bw*56/100, bh*64/100, a.px(4), cDeep)
		d := bh * 26 / 100
		c.RoundRect(bx+bw*6/100, by+(bh-d)/2, d, d, d/2, cShell)
		c.RoundRect(bx+bw-bw*6/100-d*7/10, by+(bh-d*7/10)/2, d*7/10, d*7/10, d*35/100, cShell)
	}
}
