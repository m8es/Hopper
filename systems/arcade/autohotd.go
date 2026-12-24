package arcade

import (
	"fmt"
	"strings"
	"time"
)

// The AI Player at The House of the Dead: it finds the characters in the
// game's own data and works the cabinet's controls. How it shoots is in
// autogun.go, which any light-gun game can share.

// NewAI makes the AI Player for the game on this board, or returns nil if
// it doesn't know the game.
func (g *model2) NewAI() AI {
	// It reads the game's memory, whose layout is known for the first
	// revision: this is how one of its last routines begins there.
	if !g.hotd || g.Read32(hotdCheck) != hotdCheckIs {
		return nil
	}
	return newAutoPlayer(g)
}

func newAutoPlayer(g *model2) *AutoPlayer {
	a := &AutoPlayer{model2: g}
	a.Seed(uint64(time.Now().UnixNano()))
	return a
}

// Seed starts the player's hand afresh from a number: the same number
// from the same moment plays the same game (for tests).
func (a *AutoPlayer) Seed(n uint64) {
	var l gunLessons
	if a.gun != nil {
		l = a.gun.lessons
	}
	a.gun = newGunner(gunHuman, 6, float64(a.gunX)*m2W/m2H, float64(a.gunY), n)
	a.gun.lessons = l
}

// Where the game keeps things in its work RAM (found by watching it).
const (
	hotdCredits = 0x51E1E8 // coins put in
	hotdTurn    = 0x51E400 // the camera: which way it faces (three rows)
	hotdCamera  = 0x51E424 // and where it is
	hotdState   = 0x51EC04 // player 1: 5 playing, 4 asked to continue
	hotdLives   = 0x51EC10
	hotdRounds  = 0x51EC41 // in the gun (a byte)
	hotdAttack  = 0x51F3E0 // the places enemies attack from: in use, by whom, where
	hotdAttackN = 8
	hotdAttackL = 0x14

	// every thing in the game has a record in a chain; its first word is
	// the routine that moves it
	hotdFirst = 0x550CCC
	hotdNext  = 0x14

	// in a character's record
	hotdPos   = 0x20  // where it stands
	hotdKind  = 0x6C  // 3 for characters (16 bits)
	hotdChest = 0x2D4 // its chest

	hotdCharacter = 3

	hotdMagician  = 0x75520  // the last boss is moved by two routines
	hotdMagician2 = 0x71000  //
	hotdWeak      = 0xEBCB72 // its thigh, which has no armor

	// Chariot's beating heart: a model for each moment of the beat
	hotdHeart    = 0xACCA00
	hotdHeartEnd = 0xACDE80

	hotdSwinging = 0x46880 // the routine of one about to let an iron ball fly
	hotdLifted   = 0x81020 // the routine of a barrel in a thrower's hands

	hotdPlaying = 5

	hotdCheck   = 0x97D10 // Chariot's routine
	hotdCheckIs = 0x88A42060
)

// AutoPlayer is a board with the AI Player at its controls.
type AutoPlayer struct {
	*model2
	gun    *gunner
	eye    m2Watcher
	view   m2View // the geometrizer's state before the frame
	fresh  bool   // a frame was played since the last look
	bodies []hotdBody
	seen   []gunTarget
	were   map[uint32][3]float32 // where things were in the last picture
	tick   int
	state  uint32
	lives  uint32
	asked  bool // the game asked for a coin to continue

	Continues int // how many times the game was continued
}

// hotdBody is a character as drawn: every one is its chest, then its
// head, then the limbs, each followed by its shadow.
type hotdBody struct{ chest, head m2Object }

// Input is what the player does in the next frame.
func (a *AutoPlayer) Input() Input {
	a.look()
	in := a.controls()
	a.view, a.fresh = viewOf(a.geo), true
	return in
}

// RunFrame plays one frame. The person's coin, Start, service and test
// switches still work; the gun is the AI Player's.
func (a *AutoPlayer) RunFrame(in Input) {
	play := a.Input()
	play.Coin1 = play.Coin1 || in.Coin1
	play.Coin2, play.Svc, play.Test = in.Coin2, in.Svc, in.Test
	play.P1 |= in.P1 & InStart
	play.P2 = in.P2
	a.model2.RunFrame(play)
	a.look()
}

// look sees what the last frame brought.
func (a *AutoPlayer) look() {
	if !a.fresh {
		return
	}
	a.fresh = false
	a.tick++
	a.gun.place = gunPlace{a.vec(hotdCamera), a.vec(hotdTurn + 24)}
	if n := a.Read32(hotdLives); n != a.lives {
		if n < a.lives && a.state == hotdPlaying {
			a.gun.hurt()
		}
		a.lives = n
	}
	if s := a.Read32(hotdState); s != a.state {
		switch {
		case s == hotdPlaying-1:
			a.asked = true
		case s == hotdPlaying && a.asked:
			a.Continues++
			a.asked = false
		}
		a.state = s
	}
	if a.videoCtl&1 == 0 || a.frameNum&1 == 0 { // a new picture was drawn
		a.bodies = hotdBodies(a.eye.look(a.model2, a.view), a.bodies[:0])
		a.seen = a.targets(a.view)
	}
}

// hotdBodies finds the characters among the objects drawn.
func hotdBodies(objs []m2Object, l []hotdBody) []hotdBody {
	var c *m2Object
	for i := range objs {
		o := &objs[i]
		if !o.rigid() {
			continue
		}
		// a bone runs along its own first direction, and the head sits at
		// the end of the chest's (a thigh, 4.22 long, is the next longest)
		// or, for Chariot, 4.97 along and 1.09 forward
		if c != nil && o.r > 1.2 && o.r < 5 {
			x, y, z := c.at([3]float32{o.m[9], o.m[10], o.m[11]})
			if x > 4.3 && x < 6 && y > -0.2 && y < 0.2 && z > -0.2 && z < 0.2 && o.r < 2.9 ||
				x > 4.9 && x < 5.05 && y > -1.2 && y < -1 && z > -0.1 && z < 0.1 {
				l = append(l, hotdBody{*c, *o})
			}
		}
		c = o
	}
	return l
}

func (a *AutoPlayer) vec(at uint32) [3]float32 {
	return [3]float32{m2f(a.Read32(at)), m2f(a.Read32(at + 4)), m2f(a.Read32(at + 8))}
}

// fromCamera is a place in the game's world as the camera sees it.
func (a *AutoPlayer) fromCamera(p [3]float32) (q [3]float32) {
	c := a.vec(hotdCamera)
	for i := range q {
		r := a.vec(hotdTurn + uint32(i)*12)
		q[i] = (p[0]-c[0])*r[0] + (p[1]-c[1])*r[1] + (p[2]-c[2])*r[2]
	}
	return
}

// targets are what to shoot, for the gunner: the characters that hold one
// of the places enemies attack from (the people to be rescued never do),
// and whatever else is coming at the player, a thrown axe or something
// dropping from the ceiling.
func (a *AutoPlayer) targets(v m2View) []gunTarget {
	var l []gunTarget
	was := a.were
	a.were = map[uint32][3]float32{}
	// how fast a thing comes nearer by its own movement
	speed := func(who uint32) float32 {
		pos := a.vec(who + hotdPos)
		a.were[who] = pos
		old, ok := was[who]
		if !ok {
			return 0
		}
		return a.fromCamera(old)[2] - a.fromCamera(pos)[2]
	}
	held := map[uint32]bool{}
	for i := uint32(0); i < hotdAttackN; i++ {
		at := hotdAttack + i*hotdAttackL
		who := a.Read32(at + 4)
		if a.Read32(at) != 1 || !hotdRecord(who) || hotdPerson(a.Read32(who)) {
			continue
		}
		held[who] = true
		p := a.fromCamera(a.vec(who + hotdChest))
		if t, ok := a.target(v, who, p, 6); ok {
			if speed(who) > 0.6 || a.Read32(who) == hotdSwinging { // it leaps
				t.z, t.quick = t.z/2, true
			}
			l = append(l, t)
		}
	}
	for i, who := 0, a.Read32(hotdFirst+hotdNext); i < 400 && hotdRecord(who) && who != hotdFirst; i, who = i+1, a.Read32(who+hotdNext) {
		if held[who] || hotdHarmless(a.Read32(who)) {
			continue
		}
		speed := speed(who)
		if f := a.Read32(who); hotdHanging(f) || f == hotdLifted {
			// it holds no place and doesn't come nearer, but it is about to
			at := who + hotdChest
			if f == hotdLifted {
				at = who + hotdPos
			}
			if p := a.fromCamera(a.vec(at)); p[2] < 60 {
				if t, ok := a.target(v, who, p, 6); ok {
					t.z, t.quick = t.z/2, true
					l = append(l, t)
				}
			}
			continue
		}
		// is it on its way here?
		p, q := a.fromCamera(a.vec(who+hotdPos)), a.fromCamera(was[who])
		if p[2] < 3 || speed < 0.15 || speed > 8 || p[2]/speed > 150 {
			continue
		}
		left := p[2] / speed
		if x, y := p[0]+(p[0]-q[0])*left, p[1]+(p[1]-q[1])*left; x*x > 400 || y*y > 400 {
			continue
		}
		if t, ok := a.target(v, who, p, 12); ok {
			t.z, t.quick = t.z/2, true // it doesn't stop to swing first
			l = append(l, t)
		}
	}
	return l
}

// hotdRecord is whether a word can be the address of a thing's record.
func hotdRecord(p uint32) bool { return p >= 0x500000 && p < 0x600000 && p&3 == 0 }

// hotdHarmless is whether the routine that moves a thing (the first word
// of its record) is that of an effect, scenery or a person to be rescued.
func hotdHarmless(f uint32) bool {
	switch {
	case f < 0x3E000, // the game's own tasks and scenery
		f >= 0x42000 && f < 0x52000, // sparks, blood, smoke, a ball on a chain (no shot stops it)
		f == 0x76B70,                // the dead
		f >= 0x95000 && f < 0x97000:
		return true
	}
	return hotdPerson(f)
}

// hotdHanging is whether a routine moves an enemy on the ceiling.
func hotdHanging(f uint32) bool { return f >= 0x5F000 && f < 0x60000 }

// hotdPerson is whether a routine is one that moves people to be rescued.
func hotdPerson(f uint32) bool { return f >= 0x52000 && f < 0x5C000 || f == 0x6DBC0 }

// target is a thing at p, as the camera sees it: aimed at in the head if
// one was drawn within near of there.
func (a *AutoPlayer) target(v m2View, who uint32, p [3]float32, near float32) (gunTarget, bool) {
	t := gunTarget{id: int(who), z: float64(p[2])}
	var b *hotdBody
	f := a.Read32(who)
	chariot := f >= 0x97000 && f < 0x98000
	if chariot {
		near = 15 // twice the size of the others
	}
	if a.Read16(who+hotdKind) != hotdCharacter { // it may be in a character's hands
		near = 0
	}
	for k := range a.bodies {
		q := &a.bodies[k]
		if d := dist(q.chest.pos, p); d < near {
			b, near = q, d
		}
	}
	on := func(x, y float64) bool { return x >= 0 && x < m2W && y >= 0 && y < m2H }
	if b != nil {
		t.headX, t.headY, t.r = float64(b.head.sx), float64(b.head.sy), float64(b.head.sr)*0.8
		t.bodyX, t.bodyY = float64(b.chest.sx), float64(b.chest.sy)
	} else { // not shaped like a person, or its head is gone
		if p[2] < 1 {
			return t, false
		}
		t.headX = float64(float32(a.crtcX) + float32(v.center[0][0]) + p[0]*v.focusX/p[2])
		t.headY = float64(float32(384-v.center[0][1]) + float32(a.crtcY) - p[1]*v.focusY/p[2])
		t.r = float64(2 * v.focusX / p[2])
		t.bodyX, t.bodyY = t.headX, t.headY
	}
	if f == hotdMagician || f == hotdMagician2 { // armored but for some places
		for i := range a.eye.objs {
			if o := &a.eye.objs[i]; o.addr == hotdWeak && dist(o.pos, p) < 25 {
				t.headX, t.headY, t.r = float64(o.sx), float64(o.sy), float64(o.sr)*0.6
				t.bodyX, t.bodyY = t.headX, t.headY
			}
		}
	}
	if chariot { // weak in the chest, and out of its armor in the heart
		t.headX, t.headY = t.bodyX, t.bodyY
		for i := range a.eye.objs {
			if o := &a.eye.objs[i]; o.addr >= hotdHeart && o.addr < hotdHeartEnd && dist(o.pos, p) < 25 {
				t.headX, t.headY, t.r = float64(o.sx), float64(o.sy), float64(o.sr)*0.7
				t.bodyX, t.bodyY = t.headX, t.headY
				break
			}
		}
	}
	if !on(t.headX, t.headY) { // the head is out of the picture
		t.headX, t.headY = t.bodyX, t.bodyY
	}
	if !on(t.headX, t.headY) {
		return t, false
	}
	for _, x := range []*float64{&t.headX, &t.headY, &t.bodyX, &t.bodyY, &t.r} {
		*x /= m2H
	}
	return t, true
}

// controls decides the next frame's input.
func (a *AutoPlayer) controls() Input {
	in := Input{Stick: true}
	playing := a.state == hotdPlaying
	if !playing {
		// join the game, or go on with it: coins, a breath, Start
		switch p := a.tick % 90; {
		case p < 6 && a.Read32(hotdCredits) < 2:
			in.Coin1 = true
		case p >= 60 && p < 66:
			in.P1 |= InStart
		}
	}
	a.gun.rounds = int(a.Read8(hotdRounds))
	act := a.gun.play(a.seen)
	if act.trigger && playing {
		in.P1 |= InB1
	}
	if act.reload && playing {
		in.P1 |= InB2
	}
	const edge = 0.03 // nearer the edge a shot counts as off the screen
	x := min(max(act.x*m2H/m2W, edge), 1-edge)
	y := min(max(act.y, edge), 1-edge)
	in.StickX = int16(x*65536 - 32768)
	in.StickY = int16((1-y)*65536 - 32768)
	return in
}

// Lives is how many lives are left, and whether the game is being played.
func (a *AutoPlayer) Lives() (int, bool) { return int(a.Read32(hotdLives)), a.state == hotdPlaying }

// Mark is an enemy the AI Player sees: where it would aim on the screen.
type Mark struct {
	X, Y, R float32
	Aimed   bool
}

// Marks are the enemies in the last picture (for tests).
func (a *AutoPlayer) Marks() []Mark {
	var l []Mark
	for _, t := range a.seen {
		l = append(l, Mark{float32(t.headX) * m2H, float32(t.headY) * m2H, float32(t.r) * m2H, t.id == a.gun.cur})
	}
	return l
}

// Describe says how the game stands and what the AI Player sees (for
// tests).
func (a *AutoPlayer) Describe() string {
	var b strings.Builder
	fmt.Fprintf(&b, "frame %d: state %d, %d lives, %d rounds, %d credits, %d continues, %d shots, %d characters\n", a.tick, a.state,
		a.Read32(hotdLives), a.Read8(hotdRounds), a.Read32(hotdCredits), a.Continues, a.gun.shots, len(a.bodies))
	for _, t := range a.seen {
		fmt.Fprintf(&b, "  enemy %x, handler %x, z %.1f at %.0f,%.0f\n", t.id, a.Read32(uint32(t.id)), t.z, t.headX*m2H, t.headY*m2H)
	}
	return b.String()
}
