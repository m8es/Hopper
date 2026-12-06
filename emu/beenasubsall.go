package emu

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"leapemu/systems/beena"
)

// Making every Beena game's subtitles in the background, while Hopper is
// open: one cartridge after another, straight from the speech in its dump
// (no game needs to run), into the same "<cartridge>.subs.txt" a game's own
// subtitle making writes. The game being played is left to its own maker.
// It uses half the PC's cores at most, at low priority, so whatever is
// being played stays smooth.

// activeBeenaCart is the cartridge a Beena session is running ("" if none).
var activeBeenaCart struct {
	sync.Mutex
	path string
}

func setActiveBeena(p string) {
	activeBeenaCart.Lock()
	activeBeenaCart.path = p
	activeBeenaCart.Unlock()
}

func isActiveBeena(p string) bool {
	activeBeenaCart.Lock()
	defer activeBeenaCart.Unlock()
	return activeBeenaCart.path != "" && strings.EqualFold(activeBeenaCart.path, p)
}

// fileSubs is a cartridge on disk as a subSrc.
type fileSubs struct {
	mu     sync.Mutex
	be     []byte
	voices []beena.Voice
	path   string // its subtitles file
	isDone map[int]bool
}

func (q *fileSubs) lines() int { return len(q.voices) }
func (q *fileSubs) now() int   { return -1 }
func (q *fileSubs) data(i int) []byte {
	v := q.voices[i]
	return q.be[v.Start:v.End]
}
func (q *fileSubs) done(i int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.isDone[i]
}
func (q *fileSubs) add(nums []int, texts []string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var b strings.Builder
	for k, n := range nums {
		if q.isDone[n] {
			continue
		}
		q.isDone[n] = true
		fmt.Fprintf(&b, "%d\t%s\r\n", n, texts[k])
	}
	if f, err := os.OpenFile(q.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		f.WriteString(b.String())
		f.Close()
	}
}

// subsDoneIn reads which lines a subtitles file already covers.
func subsDoneIn(path string) map[int]bool {
	done := map[int]bool{}
	b, err := os.ReadFile(path)
	if err != nil {
		return done
	}
	for _, l := range strings.Split(string(b), "\n") {
		if k, _, ok := strings.Cut(strings.TrimRight(l, "\r"), "\t"); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(k)); err == nil {
				done[n] = true
			}
		}
	}
	return done
}

// BeenaSubsAll is the background maker of all games' subtitles.
type BeenaSubsAll struct {
	mu        sync.Mutex
	cancel    context.CancelFunc
	running   bool
	game      string // the cartridge being worked on
	done, all int    // games finished, games in the folder
	lineJob   *subJob
	err       string
}

// StartBeenaSubsAll starts making the subtitles of every cartridge in
// cartDir that has lines without them. It returns nil if the subtitle tools
// are not there.
func StartBeenaSubsAll(cartDir string) *BeenaSubsAll {
	ffmpeg, cli, model, ok := whisperTools()
	if !ok {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &BeenaSubsAll{cancel: cancel, running: true}
	go b.run(ctx, cartDir, ffmpeg, cli, model)
	return b
}

// Stop ends the background work (what is finished stays written).
func (b *BeenaSubsAll) Stop() {
	if b != nil {
		b.cancel()
	}
}

// Progress: games finished and in all, the game being worked on with its
// lines done and in all, whether it is still working, and why it stopped.
func (b *BeenaSubsAll) Progress() (done, all int, game string, lines, total int, running bool, err string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if j := b.lineJob; j != nil {
		j.mu.Lock()
		lines, total = j.done, j.total
		j.mu.Unlock()
	}
	return b.done, b.all, b.game, lines, total, b.running, b.err
}

func (b *BeenaSubsAll) run(ctx context.Context, dir, ffmpeg, cli, model string) {
	defer func() {
		b.mu.Lock()
		b.running, b.game = false, ""
		b.mu.Unlock()
	}()
	ents, err := os.ReadDir(dir)
	if err != nil {
		b.mu.Lock()
		b.err = err.Error()
		b.mu.Unlock()
		return
	}
	var carts []string
	for _, e := range ents {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".bin") {
			carts = append(carts, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(carts)
	b.mu.Lock()
	b.all = len(carts)
	b.mu.Unlock()
	threads := max(1, min(8, runtime.NumCPU()/2))
	skipped := []string{}
	for pass := 0; pass < 2 && ctx.Err() == nil; pass++ {
		list := carts
		if pass == 1 {
			list = skipped // games that were being played the first time round
		}
		for _, p := range list {
			if ctx.Err() != nil {
				return
			}
			if isActiveBeena(p) {
				if pass == 0 {
					skipped = append(skipped, p)
				}
				continue
			}
			subs := strings.TrimSuffix(p, filepath.Ext(p)) + ".subs.txt"
			done := subsDoneIn(subs)
			cart, err := os.ReadFile(p)
			if err != nil || !BeenaCartOK(p) {
				b.finish()
				continue
			}
			be, voices := beena.CartVoices(cart)
			missing := 0
			for i := range voices {
				if !done[i] {
					missing++
				}
			}
			if missing == 0 {
				b.finish()
				continue
			}
			src := &fileSubs{be: be, voices: voices, path: subs, isDone: done}
			j := &subJob{total: len(voices), done: len(voices) - missing, running: true}
			b.mu.Lock()
			b.game, b.lineJob = p, j
			b.mu.Unlock()
			// stop this game, leaving it to its own maker, if it is started
			gctx, gcancel := context.WithCancel(ctx)
			go func() {
				for gctx.Err() == nil {
					if isActiveBeena(p) {
						gcancel()
						return
					}
					select {
					case <-gctx.Done():
					case <-time.After(2 * time.Second):
					}
				}
			}()
			err = makeSubsFrom(gctx, src, j, ffmpeg, cli, model, threads)
			stoppedForPlay := gctx.Err() != nil && ctx.Err() == nil
			gcancel()
			if err != nil && ctx.Err() == nil {
				b.mu.Lock()
				b.err = filepath.Base(p) + ": " + err.Error()
				b.mu.Unlock()
				return
			}
			if stoppedForPlay {
				if pass == 0 {
					skipped = append(skipped, p)
				}
				continue
			}
			b.finish()
		}
	}
}

func (b *BeenaSubsAll) finish() {
	b.mu.Lock()
	b.done++
	b.mu.Unlock()
}
