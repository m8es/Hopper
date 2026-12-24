package arcade

import (
	"encoding/json"
	"math"
)

// What the AI Player learns by playing. A person who has lost a life to
// something remembers where it came from, and next time has the gun there,
// loaded, and is quicker to act. So does the player: every life lost makes
// a lesson of the place in the game and the spot on the screen where the
// attacker showed up. Nothing here knows which game it is: the game's part
// says what place the player is at, and when a life is lost.

// gunPlace says where in the game the player is, for telling two places
// apart: a position and the direction faced.
type gunPlace struct {
	Pos  [3]float32 `json:"pos"`
	Face [3]float32 `json:"face"`
}

// near is whether two places look the same to the player.
func (a gunPlace) near(b gunPlace) bool {
	return dist(a.Pos, b.Pos) < 6 && a.Face[0]*b.Face[0]+a.Face[1]*b.Face[1]+a.Face[2]*b.Face[2] > 0.97
}

// gunLesson is one danger remembered.
type gunLesson struct {
	Place gunPlace `json:"place"` // where the player was when it showed up
	X     float64  `json:"x"`     // and where on the screen, in screen heights
	Y     float64  `json:"y"`
	Times int      `json:"times"` // lives it has cost
}

// gunLessons is what was learned at one game.
type gunLessons struct {
	List []gunLesson `json:"lessons"`
}

const gunLessonsMax = 400

// add remembers a danger, or that a known one struck again.
func (l *gunLessons) add(at gunPlace, x, y float64) {
	for i := range l.List {
		o := &l.List[i]
		if o.Place.near(at) && math.Hypot(o.X-x, o.Y-y) < 0.25 {
			o.X, o.Y = (o.X+x)/2, (o.Y+y)/2
			o.Times++
			return
		}
	}
	if len(l.List) < gunLessonsMax {
		l.List = append(l.List, gunLesson{at, x, y, 1})
	}
}

// at is the danger that cost the most of those known at a place, or nil.
func (l *gunLessons) at(p gunPlace) *gunLesson {
	var best *gunLesson
	for i := range l.List {
		if o := &l.List[i]; o.Place.near(p) && (best == nil || o.Times > best.Times) {
			best = o
		}
	}
	return best
}

// hurt is told when a life is lost: the attacker was the nearest thing
// seen in the last moments, and the lesson is where it first showed up.
func (p *gunner) hurt() {
	var m *gunMemo
	for _, o := range p.memo {
		if p.tick-o.last < 40 && (m == nil || o.z < m.z || o.z == m.z && o.since > m.since) {
			m = o
		}
	}
	if m != nil {
		p.lessons.add(m.place, m.x, m.y)
	}
}

// Lessons is what the player has learned at this game, to be kept and
// given to Learn another time.
func (a *AutoPlayer) Lessons() []byte {
	b, _ := json.Marshal(&a.gun.lessons)
	return b
}

// Learn gives the player what it learned before.
func (a *AutoPlayer) Learn(b []byte) error {
	var l gunLessons
	if err := json.Unmarshal(b, &l); err != nil {
		return err
	}
	a.gun.lessons = l
	return nil
}
