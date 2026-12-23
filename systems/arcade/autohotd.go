package arcade

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// The AI Player at The House of the Dead: it finds the characters in the
// game's own data and works the cabinet's controls. How it shoots is in
// autogun.go, which any light-gun game can share.

// CanAutoPlay is whether the AI Player knows the game with this title.
func CanAutoPlay(title string) bool {
	for _, n := range []string{"hotd", "hotdo"} {
		if sets[n].Title == title {
			return true
		}
	}
	return false
}

// AutoPlay puts the AI Player at the controls of the game g with this
// title, or returns nil if it doesn't know the game. The board is
// embedded, so the player's Game has everything else the board has.
func AutoPlay(title string, g Game) *AutoPlayer {
	b, ok := g.(*model2)
	if !ok || !CanAutoPlay(title) {
		return nil
	}
	seed := uint64(time.Now().UnixNano())
	return &AutoPlayer{model2: b, gun: newGunner(gunHuman, 6, float64(b.gunX)*m2W/m2H, float64(b.gunY), seed)}
}

const (
	targetForget = 20  // frames a character may be out of sight
	startEvery   = 115 // frames between presses of Start
	coinEvery    = 5   // presses of Start to a coin
)

// AutoPlayer is a board with the AI Player at its controls.
type AutoPlayer struct {
	*model2
	gun    *gunner
	eye    m2Watcher
	figs   []m2Figure
	known  []*autoFigure
	nextID int
	tick   int
}

// autoFigure is a character followed from frame to frame.
type autoFigure struct {
	id     int
	fig    m2Figure
	pos    [3]float32 // its middle
	seen   int        // the frame it was last seen
	inView bool
}

// Board is the game without the AI Player.
func (a *AutoPlayer) Board() Game { return a.model2 }

// RunFrame plays one frame. The person's coin, Start, service and test
// switches still work; the gun is the AI Player's.
func (a *AutoPlayer) RunFrame(in Input) {
	play := a.controls()
	play.Coin1 = play.Coin1 || in.Coin1
	play.Coin2, play.Svc, play.Test = in.Coin2, in.Svc, in.Test
	play.P1 |= in.P1 & InStart
	play.P2 = in.P2
	view := viewOf(a.geo)
	a.model2.RunFrame(play)
	a.tick++
	if a.videoCtl&1 == 0 || a.frameNum&1 == 0 { // a new picture was drawn
		a.figs = figures(a.eye.look(a.model2, view))
		a.follow()
	}
}

// follow matches the characters seen now with those known: each to the
// nearest place one was, within its own size.
func (a *AutoPlayer) follow() {
	for _, k := range a.known {
		k.inView = false
	}
	for _, f := range a.figs {
		pos, size := f.middle(), float32(0)
		for _, p := range f.parts {
			size = max(size, dist(p.pos, pos)+p.r)
		}
		var k *autoFigure
		near := size
		for _, o := range a.known {
			if d := dist(o.pos, pos); !o.inView && d < near {
				k, near = o, d
			}
		}
		if k == nil {
			a.nextID++
			k = &autoFigure{id: a.nextID}
			a.known = append(a.known, k)
		}
		k.fig, k.pos, k.seen, k.inView = f, pos, a.tick, true
	}
	a.known = slices.DeleteFunc(a.known, func(k *autoFigure) bool { return a.tick-k.seen > targetForget })
}

// targets are the characters whose head is on the screen, for the gunner.
func (a *AutoPlayer) targets() []gunTarget {
	var l []gunTarget
	for _, k := range a.known {
		h := &k.fig.parts[k.fig.head]
		if !k.inView || !h.onScreen() {
			continue
		}
		// the body is the part nearest the middle
		b := h
		for i := range k.fig.parts {
			if p := &k.fig.parts[i]; dist(p.pos, k.pos) < dist(b.pos, k.pos) {
				b = p
			}
		}
		l = append(l, gunTarget{id: k.id, headX: float64(h.sx) / m2H, headY: float64(h.sy) / m2H,
			bodyX: float64(b.sx) / m2H, bodyY: float64(b.sy) / m2H, r: float64(h.sr) / m2H, z: float64(k.pos[2])})
	}
	return l
}

// controls decides the next frame's input.
func (a *AutoPlayer) controls() Input {
	in := Input{Stick: true}
	// Start joins the game and continues it
	switch p := a.tick % startEvery; {
	case p < 6:
		in.Coin1 = a.tick/startEvery%coinEvery == 0
	case p >= 30 && p < 36:
		in.P1 |= InStart
	}
	act := a.gun.play(a.targets())
	if act.trigger {
		in.P1 |= InB1
	}
	if act.reload {
		in.P1 |= InB2
	}
	const edge = 0.03 // nearer the edge a shot counts as off the screen
	x := min(max(act.x*m2H/m2W, edge), 1-edge)
	y := min(max(act.y, edge), 1-edge)
	in.StickX = int16(x*65536 - 32768)
	in.StickY = int16((1-y)*65536 - 32768)
	return in
}

// Mark is a character the AI Player sees: its head on the screen.
type Mark struct {
	X, Y, R float32
	Aimed   bool
}

// Marks are the characters in the last picture (for tests).
func (a *AutoPlayer) Marks() []Mark {
	var l []Mark
	for _, k := range a.known {
		if h := &k.fig.parts[k.fig.head]; k.inView && h.onScreen() {
			l = append(l, Mark{h.sx, h.sy, h.sr, k.id == a.gun.cur})
		}
	}
	return l
}

// Describe lists the last picture's objects and characters (for tests).
func (a *AutoPlayer) Describe() string {
	var b strings.Builder
	fmt.Fprintf(&b, "frame %d: %d objects, %d characters, %d shots\n", a.tick, len(a.eye.objs), len(a.figs), a.gun.shots)
	for i, f := range a.figs {
		fmt.Fprintf(&b, " character %d, z %.2f\n", i, f.middle()[2])
		for k, p := range f.parts {
			tag := ""
			if k == f.head {
				tag = " head"
			}
			fmt.Fprintf(&b, "  %07x at %.2f %.2f %.2f r %.2f, screen %.0f,%.0f%s\n", p.addr, p.pos[0], p.pos[1], p.pos[2], p.r, p.sx, p.sy, tag)
		}
	}
	return b.String()
}
