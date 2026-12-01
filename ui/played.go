package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"leapemu/emu"
)

// What Hopper remembers about each game: how long it has been played, when
// last, whether it is a favourite; and the state it was closed in, so it
// can be continued. The records are in games.json in Hopper's folder.

type gameRec struct {
	Seconds int64     `json:"secondsPlayed"`
	Last    time.Time `json:"lastPlayed"`
	Fav     bool      `json:"favourite,omitempty"`
	Own     *ownSet   `json:"own,omitempty"` // picture and control settings of its own
}

func recKey(sysID, file string) string { return sysID + "/" + file }

func (a *App) recsPath() string { return filepath.Join(a.Dir, "games.json") }

func (a *App) loadRecs() {
	a.recs = map[string]*gameRec{}
	if b, err := os.ReadFile(a.recsPath()); err == nil {
		json.Unmarshal(b, &a.recs)
	}
	for k, r := range a.recs {
		if r == nil {
			delete(a.recs, k)
		}
	}
}

func (a *App) saveRecs() {
	b, _ := json.MarshalIndent(a.recs, "", "  ")
	if os.WriteFile(a.recsPath()+".tmp", b, 0o644) == nil {
		os.Rename(a.recsPath()+".tmp", a.recsPath())
	}
	a.recGen++
}

func (a *App) rec(sysID, file string) *gameRec {
	if a.recs == nil {
		a.loadRecs()
	}
	return a.recs[recKey(sysID, file)]
}

func (a *App) recFor(sysID, file string) *gameRec {
	if r := a.rec(sysID, file); r != nil {
		return r
	}
	r := &gameRec{}
	a.recs[recKey(sysID, file)] = r
	return r
}

func (a *App) toggleFav(g *game) {
	r := a.recFor(g.sys.ID, g.file)
	r.Fav = !r.Fav
	a.saveRecs()
}

// notePlay adds the time since the game was started (or since the last
// note) to its record. Called when a game ends and every minute meanwhile,
// so little is lost if Hopper is stopped abruptly.
func (a *App) notePlay() {
	if a.Sess == nil || a.playSince.IsZero() {
		return
	}
	now := time.Now()
	r := a.recFor(a.runSys, a.runCart)
	if !a.Sess.Paused() {
		r.Seconds += int64(now.Sub(a.playSince) / time.Second)
	}
	r.Last = now
	a.playSince = now
	a.saveRecs()
}

// playedText says how long and when, briefly: "2 h 10 min, yesterday".
func playedText(r *gameRec, now time.Time) string {
	if r == nil || r.Last.IsZero() {
		return ""
	}
	var d string
	switch m := r.Seconds / 60; {
	case m < 1:
		d = "under a minute"
	case m < 60:
		d = fmt.Sprintf("%d min", m)
	default:
		d = fmt.Sprintf("%d h %02d min", m/60, m%60)
	}
	day := func(t time.Time) time.Time {
		y, mo, dd := t.Date()
		return time.Date(y, mo, dd, 0, 0, 0, 0, t.Location())
	}
	var when string
	switch n := int(day(now).Sub(day(r.Last.In(now.Location()))).Hours()/24 + 0.5); {
	case n <= 0:
		when = "today"
	case n == 1:
		when = "yesterday"
	case n < 31:
		when = fmt.Sprintf("%d days ago", n)
	default:
		when = r.Last.Format("2 Jan 2006")
	}
	return d + ", " + when
}

// recentGames are the games played most recently, newest first.
func (a *App) recentGames(max int) []*game {
	var list []*game
	for _, g := range a.games {
		if r := a.rec(g.sys.ID, g.file); r != nil && !r.Last.IsZero() && g.sys.Supported {
			list = append(list, g)
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		return a.rec(list[i].sys.ID, list[i].file).Last.After(a.rec(list[j].sys.ID, list[j].file).Last)
	})
	if len(list) > max {
		list = list[:max]
	}
	return list
}

// ---- continuing where a game was left ----

// resumePath is where the state a game was closed in is kept: with the
// console's other states (LeapPad2 states share a base file there).
func (a *App) resumePath(sysID, cart string) string {
	sys, _ := emu.SystemByID(sysID)
	folder := sys.Folder
	if folder == "" {
		folder = "LeapPad2"
	}
	name := "(console)"
	if cart != "" {
		name = safeFileName(strings.TrimSuffix(cart, filepath.Ext(cart)))
	}
	return filepath.Join(a.Dir, "Storage", folder, "States", "resume-"+name+".state")
}

func (a *App) canContinue(sysID, cart string) bool {
	_, err := os.Stat(a.resumePath(sysID, cart))
	return err == nil
}

// endSession stops the running console. Before that it notes the play time
// and, if the game had been going for a while, saves the moment so the game
// can be continued.
func (a *App) endSession() { a.endSessionFor("") }

// endSessionFor is endSession when another game is about to start on the
// console with the given id ("" when none is). A state brings the console's
// own storage back with it, so continuing an older game would undo whatever
// a later one saved there: each console therefore keeps one moment to
// continue from, that of the game closed last.
func (a *App) endSessionFor(nextSys string) {
	s := a.Sess
	if s == nil {
		return
	}
	a.notePlay()
	a.ownEnd()
	if !a.Set.NoResume && time.Since(a.playBegan) > 30*time.Second && !sameStorage(a.runSys, nextSys) {
		path := a.resumePath(a.runSys, a.runCart)
		a.bg.add(1)
		if !s.SaveState(path, Version, func(err error) {
			if err != nil {
				a.logProblem("saving where the game was left", err.Error())
			}
			a.bg.add(-1)
		}) {
			a.bg.add(-1)
		}
	}
	s.Stop()
	a.Sess, a.playSince = nil, time.Time{}
	a.recGen++
}

// Continue starts a game and puts it back where it was closed.
func (a *App) Continue(sysID, cart, title string) {
	if a.Sess != nil && a.runSys == sysID && a.runCart == cart {
		a.Launch(sysID, cart, title) // running: just show it
		return
	}
	path := a.resumePath(sysID, cart)
	a.Launch(sysID, cart, title)
	sess := a.Sess
	if sess == nil || a.runSys != sysID || a.runCart != cart || a.saving {
		return
	}
	a.saving = true
	a.toast("Continuing where you left off…")
	dir := a.cartDir()
	go func() {
		_, err := sess.LoadState(path, Version, dir)
		a.padMu.Lock()
		a.saveDone = &saveResult{slot: -1, err: err, load: true, cart: cart}
		a.padMu.Unlock()
	}()
}

func sameStorage(sysA, sysB string) bool {
	a, okA := emu.SystemByID(sysA)
	b, okB := emu.SystemByID(sysB)
	return okA && okB && a.Folder == b.Folder
}

// dropOtherResumes removes the console's saved moments other than the given
// game's, once any write still under way has finished.
func (a *App) dropOtherResumes(sysID, cart string) {
	keep := a.resumePath(sysID, cart)
	go func() {
		a.bg.wait()
		names, _ := filepath.Glob(filepath.Join(filepath.Dir(keep), "resume-*.state"))
		for _, n := range names {
			if n != keep {
				os.Remove(n)
			}
		}
	}()
}

// pending counts background writes; unlike sync.WaitGroup it may be waited
// on while more are being added.
type pending struct {
	mu sync.Mutex
	n  int
}

func (p *pending) add(d int) { p.mu.Lock(); p.n += d; p.mu.Unlock() }

func (p *pending) wait() {
	for {
		p.mu.Lock()
		n := p.n
		p.mu.Unlock()
		if n <= 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}
