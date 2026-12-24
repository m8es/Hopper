package emu

import (
	"regexp"
	"strings"

	"leapemu/fatfs"
	"leapemu/systems/w55va91"
)

// The iXL is held upright for its menus, its music, its notepad and its
// stories, and turned on its side for its games, photo album and art
// studio. It has no sensor for it: its programs just draw their pictures
// that way (a spinning picture tells the child to turn it). ixlTurner
// follows which one is on, so that Hopper can turn its picture along.
type ixlTurner struct {
	turns int    // quarter turns to the right the picture needs
	at    uint64 // when it was last looked at (console time)
	swf   string // the Flash game or story last looked up
	wide  bool   // it is drawn for the iXL on its side
}

// TVP, the menu program of system 2.2.1.27, keeps the application that is
// open in a variable: 0 stories, 1 games, 2 notepad, 3 art studio, 4 music,
// 5 photos. Another says that its own menus are up; it changes as the
// spinning picture comes to rest, on the way in and on the way out.
const (
	tvpCodeEnd = 0x109afc // tells this version from others
	tvpApp     = 0x13774c
	tvpMenus   = 0x11fca8
	tvpGames   = 1
	tvpArt     = 3
	tvpPhotos  = 5
)

const ixlTurnEvery = 50e6 // look twenty times a second

func (t *ixlTurner) step(m *w55va91.Machine) {
	if m.NowNS >= t.at && m.NowNS-t.at < ixlTurnEvery {
		return
	}
	t.at = m.NowNS
	tvp := m.FindProcess("TVP")
	if tvp == nil || tvp.CodeEnd() != tvpCodeEnd {
		return
	}
	wide := false
	if tvp.Word(tvpMenus) == 0 {
		switch tvp.Word(tvpApp) {
		case tvpArt, tvpPhotos:
			wide = true
		case tvpGames:
			// nearly all games are; the Flash player's command line says which
			// one this is, once it has started
			wide = true
			if p := m.FindProcess("saplayer"); p != nil {
				if a := p.Args(); len(a) > 0 {
					wide = t.swfWide(m, a[len(a)-1])
				}
			}
		}
	}
	t.turns = 1
	if wide {
		t.turns = 0
	}
}

var ixlGamePath = regexp.MustCompile(`(?i)/(Titles/[^/]+)/Games/Game([1-9])/`)

// swfWide reports whether the game at path (as the console names it) is
// drawn for the iXL on its side: it is unless its title.xml says otherwise.
func (t *ixlTurner) swfWide(m *w55va91.Machine, path string) bool {
	if path == t.swf {
		return t.wide
	}
	t.swf, t.wide = path, true
	g := ixlGamePath.FindStringSubmatch(path)
	if g == nil {
		return true
	}
	f, err := fatfs.Open(m.SDImage())
	if err != nil {
		return true
	}
	for _, dir := range []string{g[1], "NAND1-2/" + g[1]} {
		if b, err := f.ReadFile(dir + "/title.xml"); err == nil {
			tag := "<game" + g[2] + "landscape>"
			_, v, ok := strings.Cut(strings.ToLower(string(b)), tag)
			t.wide = !ok || !strings.HasPrefix(strings.TrimSpace(v), "false")
			break
		}
	}
	return t.wide
}

// IXLTurns is how many quarter turns to the right the iXL's picture needs
// to be the right way up for what is on it.
func (s *Session) IXLTurns() int {
	if !s.IsIXL() {
		return 0
	}
	s.fmu.Lock()
	defer s.fmu.Unlock()
	return s.vr.ixlTurn.turns
}
