package arcade

import (
	"math"
	"math/rand/v2"
)

// The AI Player's hands for light-gun games: which target to go for, and
// how a person's aim and trigger finger get there. Nothing here knows
// which game it is: a game's own part (autohotd.go) says where the
// targets are and passes the trigger on. Places are in screen heights, so
// the same skill suits any screen; times are in frames, about 60 a second.

// gunSkill is how well and in what manner the gunner plays: the numbers
// that practice can change and that carry over to another game.
type gunSkill struct {
	React     float64 // frames from a target's appearing to the aim's starting out
	MoveBase  float64 // frames any movement takes
	MoveBits  float64 // more for each doubling of distance over the target's size
	Scatter   float64 // how far a movement ends from where it was meant, as a part of its length
	Tremor    float64 // the hand's unsteadiness, in screen heights
	HeadShare float64 // the part of targets aimed at in the head
	ShotGap   float64 // frames between shots
	Reload    float64 // frames to notice an empty gun and reload it
	GiveUp    int     // shots at one target before trying another
	Rest      int     // frames that target then comes after all others
}

var gunHuman = gunSkill{React: 11.5, MoveBase: 5, MoveBits: 3.7, Scatter: 0.055, Tremor: 0.0022,
	HeadShare: 0.95, ShotGap: 8.5, Reload: 11, GiveUp: 18, Rest: 170}

// gunTarget is one thing to shoot, as the game's part tells it.
type gunTarget struct {
	id           int // the same from frame to frame
	headX, headY float64
	bodyX, bodyY float64
	r            float64 // the head's radius
	z            float64 // how far away it is, in the game's units
	quick        bool    // it is flying at the player: noticed sooner
}

type gunMemo struct {
	since int // the frame it was first seen
	last  int
	react int // frames before it is noticed
	body  bool
	shots int
	rest  int

	place gunPlace // where the player was when it was first seen
	x, y  float64  // and where it was on the screen
	z     float64  // how far away it is now
}

// gunner is a player holding a gun.
type gunner struct {
	skill  gunSkill
	rnd    *rand.Rand
	clip   int // rounds a full gun holds
	rounds int
	tick   int
	memo   map[int]*gunMemo
	cur    int // the target's id, or -1

	x, y           float64 // where the gun points
	fromX, fromY   float64 // the movement under way: from here
	errX, errY     float64 // and off the target by this much
	bowX, bowY     float64 // its path's bend
	step, steps    int
	near           float64 // how near is taken for on target this time, in radii
	lagX, lagY     float64 // where the hand thinks the target is
	velX, velY     float64
	shakeX, shakeY float64
	place          gunPlace // where in the game the player is
	lessons        gunLessons
	quiet          int       // frames with nothing to shoot
	restX, restY   float64   // where the gun waits meanwhile
	held           gunLesson // the danger awaited
	hurry          bool      // the target is flying at the player
	hold           int       // frames the trigger stays pulled
	wait           int       // frames before it is pulled again
	reload         int       // frames left of a reload
	shots          int
}

const gunAwait = -2 // the gunner's cur while awaiting a remembered danger

type gunAct struct {
	x, y    float64
	trigger bool
	reload  bool
}

func newGunner(skill gunSkill, clip int, x, y float64, seed uint64) *gunner {
	return &gunner{skill: skill, rnd: rand.New(rand.NewPCG(seed, 0x9E3779B97F4A7C15)), clip: clip, rounds: clip,
		memo: map[int]*gunMemo{}, cur: -1, x: x, y: y}
}

// about is n, more or less, as people's timing varies (never under half).
func (p *gunner) about(n float64) int {
	return int(max(n*(1+0.22*p.rnd.NormFloat64()), n/2) + 0.5)
}

// play is one frame: the targets on the screen in, the gun out.
func (p *gunner) play(ts []gunTarget) gunAct {
	p.tick++
	t := p.choose(ts)
	if t == nil {
		p.cur = -1
		if o := p.lessons.at(p.place); o != nil && len(ts) == 0 {
			p.await(o)
		} else if len(ts) == 0 {
			p.idle()
		}
	} else {
		m := p.memo[t.id]
		tx, ty := t.headX, t.headY
		if m.body {
			tx, ty = t.bodyX, t.bodyY
		}
		p.hurry, p.quiet = t.quick, 0
		p.held = gunLesson{}
		if t.id != p.cur {
			p.cur = t.id
			p.lagX, p.lagY, p.velX, p.velY = tx, ty, 0, 0
			p.move(tx, ty, t.r)
		}
		// the eye follows a moving target a little behind, and leads it by
		// the speed it has seen
		px, py := p.lagX, p.lagY
		p.lagX += (tx - p.lagX) * 0.45
		p.lagY += (ty - p.lagY) * 0.45
		p.velX += (p.lagX - px - p.velX) * 0.2
		p.velY += (p.lagY - py - p.velY) * 0.2
		p.toward(p.lagX+p.velX*2.5, p.lagY+p.velY*2.5, t.r)
	}
	// an unsteady hand: noise with a slow drift in it
	p.shakeX += -0.12*p.shakeX + 0.5*p.skill.Tremor*p.rnd.NormFloat64()
	p.shakeY += -0.12*p.shakeY + 0.5*p.skill.Tremor*p.rnd.NormFloat64()
	act := gunAct{x: p.x + p.shakeX, y: p.y + p.shakeY}
	p.finger(t, &act)
	return act
}

// await has the gun ready where a remembered danger shows up.
func (p *gunner) await(o *gunLesson) {
	const r = 0.06
	if p.cur = gunAwait; p.held != *o {
		p.held = *o
		p.move(o.X, o.Y, r)
	}
	p.toward(o.X, o.Y, r)
}

// idle brings the gun back to about the middle when there is nothing to
// shoot, in no hurry.
func (p *gunner) idle() {
	if p.quiet++; p.quiet < 25 {
		return
	}
	if p.quiet == 25 {
		p.restX, p.restY = 0.64+0.08*p.rnd.NormFloat64(), 0.5+0.06*p.rnd.NormFloat64()
		p.move(p.restX, p.restY, 0.1)
		p.steps += p.steps / 2
	}
	p.toward(p.restX, p.restY, 0.1)
}

// choose picks the target: the nearest that has been noticed. The one
// already aimed at is kept unless another is much nearer.
func (p *gunner) choose(ts []gunTarget) *gunTarget {
	var best *gunTarget
	score := math.Inf(1)
	known := p.lessons.at(p.place) // something bad happened here before
	for i := range ts {
		t := &ts[i]
		m := p.memo[t.id]
		if m == nil && t.r > 0.15 { // right in front, all of a sudden
			t.quick = true
		}
		if m == nil {
			m = &gunMemo{since: p.tick, react: p.about(p.skill.React), body: p.rnd.Float64() > p.skill.HeadShare}
			if t.quick {
				m.react /= 2
			}
			if known != nil {
				m.react = m.react * 2 / 5
			}
			m.place, m.x, m.y = p.place, t.headX, t.headY
			p.memo[t.id] = m
		}
		m.last, m.z = p.tick, t.z
		if p.tick-m.since < m.react {
			continue
		}
		z := t.z
		if p.tick < m.rest { // only when there is nothing else
			z += 1e6
		}
		if t.id == p.cur {
			z *= 0.7
		}
		if z < score {
			best, score = t, z
		}
	}
	for id, m := range p.memo {
		if p.tick-m.last > 60 && p.tick >= m.rest {
			delete(p.memo, id)
		}
	}
	return best
}

// move begins a movement to a target of radius r: longer for a target far
// off or small, a little bent, and not ending exactly on it.
func (p *gunner) move(x, y, r float64) {
	d := math.Hypot(x-p.x, y-p.y)
	p.fromX, p.fromY = p.x, p.y
	p.step = 0
	p.steps = max(p.about(p.skill.MoveBase+p.skill.MoveBits*math.Log2(d/max(2*r, 0.01)+1)), 3)
	p.errX = p.skill.Scatter * d * p.rnd.NormFloat64()
	p.errY = p.skill.Scatter * d * p.rnd.NormFloat64()
	if p.hurry { // no time to be careful
		p.steps = max(p.steps*3/5, 3)
	}
	p.steps = max(p.steps, int(d*14)) // as fast as an arm goes
	p.judge()
	bow := 0.06 * p.rnd.NormFloat64()
	p.bowX, p.bowY = -(y-p.y)*bow, (x-p.x)*bow
}

// judge sets how near the target is taken for on it. People judge that
// differently each time, and are now and then too easily pleased: those
// shots miss, and the next look puts the aim right.
func (p *gunner) judge() { p.near = 0.6 * math.Exp(0.9*p.rnd.NormFloat64()) }

// toward carries the gun one frame along its movement, slow at both ends
// (the hand's least jerky path), or keeps it on the target once there. A
// movement that ended off the target is followed by a smaller one.
func (p *gunner) toward(x, y, r float64) {
	if p.step >= p.steps {
		if math.Hypot(p.errX, p.errY) > p.near*r {
			p.move(x, y, r)
		} else {
			p.x, p.y = x+p.errX, y+p.errY
			return
		}
	}
	p.step++
	u := float64(p.step) / float64(p.steps)
	s := u * u * u * (10 + u*(6*u-15))
	b := 4 * s * (1 - s)
	p.x = p.fromX + (x+p.errX-p.fromX)*s + p.bowX*b
	p.y = p.fromY + (y+p.errY-p.fromY)*s + p.bowY*b
}

// finger pulls the trigger when the gun looks to be on the target t, and
// reloads.
func (p *gunner) finger(t *gunTarget, act *gunAct) {
	p.wait--
	ready := p.step >= p.steps && t != nil && math.Hypot(p.errX, p.errY) <= p.near*t.r
	if t != nil && t.quick {
		// shoot as soon as the gun crosses it, and don't stop to reload
		// a gun that isn't empty
		ready = ready || math.Hypot(p.x-t.headX, p.y-t.headY) < 0.7*t.r
		p.wait = min(p.wait, 5)
		if p.reload > 4 && p.rounds > 0 {
			p.reload = 0
		} else if p.reload > 8 {
			p.reload = 8
		}
	}
	switch {
	case p.hold > 0:
		p.hold--
		act.trigger = true
	case p.reload > 0:
		p.reload--
		act.reload = p.reload < 4
		if p.reload == 0 {
			p.rounds, p.wait = p.clip, p.about(p.skill.ShotGap/2)
		}
	case p.rounds == 0 || t == nil && (p.rounds <= p.clip/2 || (p.cur == gunAwait || p.quiet > 15) && p.rounds < p.clip):
		p.reload = 4 + p.about(p.skill.Reload)
	case p.wait <= 0 && ready:
		act.trigger = true
		p.hold = 2 + p.rnd.IntN(3)
		p.wait = max(p.about(p.skill.ShotGap), p.hold+3)
		p.rounds--
		p.shots++
		// the shot kicks the gun a little off, mostly up
		p.errX += 0.25 * t.r * p.rnd.NormFloat64()
		p.errY -= 0.3 * t.r * math.Abs(p.rnd.NormFloat64())
		p.judge()
		m := p.memo[t.id]
		if m.body && m.shots%4 == 3 { // still standing: go for the head
			m.body = false
			p.cur = -1 // a new movement
		}
		if m.shots++; m.shots >= p.skill.GiveUp {
			m.shots, m.rest = 0, p.tick+p.skill.Rest
		}
	}
}
