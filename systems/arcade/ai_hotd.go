package arcade

import "encoding/binary"

// The AI player for The House of the Dead. It looks at what the game
// itself draws and counts: the display list gives every character as a run
// of body parts, each a model with a place in view, and the player's lives
// and bullets are in RAM. It shoots heads, nearest first, reloads, and puts
// in a coin to continue.

const (
	hotdPlayer = 0x1EC00 // player 1's record in the 1 MB RAM
	hotdState  = hotdPlayer + 0x04
	hotdScore  = hotdPlayer + 0x0C
	hotdLives  = hotdPlayer + 0x10
	hotdShots  = hotdPlayer + 0x41

	hotdPlaying = 5
)

// hotdWeak are the parts to shoot of the bosses, whose heads take no harm.
var hotdWeak = map[uint32]bool{
	0xAB9D52: true,                 // Chariot's chest
	0xE04EF2: true, 0xE01D60: true, // the Hermit's (the spider's) face and body
}

type aiHotdPlayer struct {
	g     *model2
	frame int
	tick  int // frames in the present state
	last  byte
	fire  int // frames until the next trigger pull
	load  int // frames left of a reload
	shots int

	aimed  uint32 // the part shot at
	target uint32 // and whose it is (that character's head)
	score  uint32
	lives  byte

	parts   map[uint32]*aiPart
	friends map[uint32]bool // characters (by head) that cost points when hit
	dull    map[uint32]int  // characters that take shots for nothing: left until this frame
	accused uint32          // hit as points were lost; judged after wait frames
	wait    int
	spared  int // no judging before this frame: a life was just lost

	prev []m2Obj // the last frame's objects
}

// aiPart is what shooting a body part has come to.
type aiPart struct{ shots, gains float32 }

// NewAI makes the game's AI player.
func (g *model2) NewAI() AI {
	if g.hotd {
		return newAIHotd(g)
	}
	return nil
}

func newAIHotd(g *model2) *aiHotdPlayer {
	g.geo.watch = true
	return &aiHotdPlayer{g: g, friends: map[uint32]bool{}, dull: map[uint32]int{}, parts: map[uint32]*aiPart{}}
}

// aiChar is a character on screen.
type aiChar struct {
	head     uint32 // its highest part's model
	x, y     float32
	z        float32
	parts    int
	height   float32
	from, to int
}

func (g *model2) screenBox(o *m2Obj) (x0, y0, x1, y1 float32) {
	x0, y0, x1, y1 = 1e9, 1e9, -1e9, -1e9
	for i := o.from; i < o.to; i++ {
		p := &g.geo.polys[i]
		for k := 0; k < p.n; k++ {
			w := p.v[k].z + 1e-30
			x := float32(int(p.center[0])+g.crtcX) + p.v[k].x/w
			y := float32(384-int(p.center[1])+g.crtcY) - p.v[k].y/w
			x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
		}
	}
	return
}

// characters finds the runs of body parts in the display list.
func (g *model2) characters() []aiChar {
	var out []aiChar
	objs := g.geo.objs
	near := func(a, b *m2Obj) bool {
		dx, dy, dz := a.pos[0]-b.pos[0], a.pos[1]-b.pos[1], a.pos[2]-b.pos[2]
		if dx*dx+dz*dz < 1 { // a part's shadow, on the floor below it
			return true
		}
		return dx*dx+dy*dy+dz*dz < 9*9
	}
	for i := 0; i < len(objs); {
		j := i + 1
		// The next character stands beside this one when a part comes a
		// second time, or lies far from the rest and is of another figure
		// (a figure's models lie together in ROM).
		mx, mz, n := objs[i].pos[0], objs[i].pos[2], float32(1)
	run:
		for j < len(objs) {
			o := &objs[j]
			touch := false
			for k := j - 1; k >= i && !touch; k-- { // some earlier part is close (the next arm starts at the shoulder)
				touch = near(&objs[k], o)
			}
			if !touch {
				break
			}
			if o.model >= 0x800000 {
				other := true
				for k := i; k < j; k++ {
					if objs[k].model == o.model {
						break run
					}
					if d := int(objs[k].model) - int(o.model); d > -0x4000 && d < 0x4000 {
						other = false
					}
				}
				if dx, dz := o.pos[0]-mx/n, o.pos[2]-mz/n; other && n > 6 && dx*dx+dz*dz > 7*7 {
					break
				}
			}
			mx, mz, n = mx+o.pos[0], mz+o.pos[2], n+1
			j++
		}
		if j-i >= 8 {
			c := aiChar{parts: j - i, from: i, to: j}
			top := i
			low := objs[i].pos[1]
			for k := i; k < j; k++ {
				if objs[k].pos[1] > objs[top].pos[1] && objs[k].model >= 0x800000 {
					top = k
				}
				low = min(low, objs[k].pos[1])
			}
			x0, y0, x1, y1 := g.screenBox(&objs[top])
			c.head, c.x, c.y, c.z = objs[top].model, (x0+x1)/2, (y0+y1)/2, objs[top].pos[2]
			c.height = objs[top].pos[1] - low
			out = append(out, c)
		}
		i = j
	}
	return out
}

func (a *aiHotdPlayer) Input() Input {
	g := a.g
	st := g.ram2[hotdState]
	if st != a.last {
		a.last, a.tick = st, 0
	}
	a.tick++
	a.frame++
	switch sc := word(g.ram2, hotdScore); {
	case sc < a.score:
		// points go for hitting a friend, and for being hit (then a life
		// goes too, within a few frames)
		if st == hotdPlaying && a.target != 0 && a.accused == 0 {
			a.accused, a.wait = a.target, 60
		}
		a.score = sc
	case sc > a.score:
		if p := a.parts[a.aimed]; p != nil {
			p.gains++
		}
		a.score = sc
	}
	if l := g.ram2[hotdLives]; l != a.lives || st != hotdPlaying {
		a.lives, a.accused, a.spared = l, 0, a.frame+60
	}
	if a.accused != 0 {
		if a.spared > a.frame {
			a.accused = 0
		} else if a.wait--; a.wait == 0 {
			a.friends[a.accused], a.accused = true, 0
		}
	}
	var in Input
	if st != hotdPlaying { // a coin, then Start
		switch t := a.tick % 120; {
		case t >= 20 && t < 26, t >= 40 && t < 46:
			in.Coin1 = true
		case t >= 70 && t < 76:
			in.P1 = InStart
		}
		return in
	}
	if a.load > 0 {
		if a.load--; a.load >= 4 {
			in.P1 = InB2
		}
		return in
	}
	if g.ram2[hotdShots] == 0 {
		a.load = 8
		return in
	}
	// the nearest character worth shooting, and the best part of it
	var bx, by, bz float32
	var part, who uint32
	cs := g.characters()
	danger := float32(150)
	for _, th := range a.threats(cs) {
		if th.in < danger && a.dull[th.kind] <= a.frame {
			danger, part, who, bx, by = th.in, th.kind, th.kind, th.x, th.y
		}
	}
	flying := part != 0
	far, fpart, fx, fy := false, part, bx, by
	if danger > 50 { // time enough for the zombies first
		far, flying, part = flying, false, 0
	}
	if !flying { // a boss that isn't put together like a person
		for i := range g.geo.objs {
			o := &g.geo.objs[i]
			if !hotdWeak[o.model] || o.pos[2] <= 0 {
				continue
			}
			x0, y0, x1, y1 := g.screenBox(o)
			x, y := (x0+x1)/2, (y0+y1)/2
			if x > 12 && x < m2W-12 && y > 12 && y < m2H-12 {
				part, who, bx, by, bz = o.model, o.model, x, y, 0
				break
			}
		}
	}
	for i := range cs {
		if flying || part != 0 && bz == 0 {
			break
		}
		c := &cs[i]
		if c.z <= 0 || c.height < 3 || a.friends[c.head] || a.dull[c.head] > a.frame || part != 0 && c.z >= bz {
			continue
		}
		best := float32(0)
		var m uint32
		var mx, my float32
		seen := false
		objs := g.geo.objs[c.from:c.to]
		for k := range objs {
			o := &objs[k]
			if o.model < 0x800000 || o.to-o.from < 3 {
				continue
			}
			x0, y0, x1, y1 := g.screenBox(o)
			x, y := (x0+x1)/2, (y0+y1)/2
			if x < 12 || x > m2W-12 || y < 12 || y > m2H-12 {
				continue
			}
			seen = true
			if v := a.worth(o, o.model == c.head); v > best {
				best, m, mx, my = v, o.model, x, y
			}
		}
		if seen && best < 0.015 {
			a.dull[c.head] = a.frame + 240
			for k := range objs { // and another chance after that
				delete(a.parts, objs[k].model)
			}
			continue
		}
		if m != 0 {
			part, who, bx, by, bz = m, c.head, mx, my, c.z
		}
	}
	if part == 0 && far {
		flying, part, who, bx, by = true, fpart, fpart, fx, fy
	}
	if part == 0 {
		if g.ram2[hotdShots] < 4 {
			a.load = 8
		}
		a.fire = 0
		return in
	}
	g.gunX, g.gunY = bx/m2W, by/m2H
	if a.fire--; a.fire <= 0 {
		in.P1 = InB1
		if a.fire < -1 {
			a.fire = 2
			a.shots++
			a.aimed, a.target = part, who
			if a.parts[part] == nil {
				a.parts[part] = &aiPart{}
			}
			a.parts[part].shots++
			if p := a.parts[part]; flying && p.shots > 14 && p.gains == 0 { // not a thing to shoot after all
				a.dull[part], *p = a.frame+600, aiPart{}
			}
		}
	}
	return in
}

// aiThreat is a thing coming at the player.
type aiThreat struct {
	kind uint32 // the family of its models
	x, y float32
	in   float32 // frames until it arrives
}

// threats finds what moves by itself towards the player: thrown axes,
// spores, bats. The camera's own movement is worked out first, from the
// scenery: the change of place that most objects share.
func (a *aiHotdPlayer) threats(cs []aiChar) []aiThreat {
	cur := a.g.geo.objs
	prev := a.prev
	defer func() { a.prev = append(a.prev[:0], cur...) }()
	if len(prev) == 0 {
		return nil
	}
	// objects whose model was there once, then and now
	seen := map[uint32]int{}
	for i := range prev {
		if _, dup := seen[prev[i].model]; dup {
			seen[prev[i].model] = -1
		} else {
			seen[prev[i].model] = i
		}
	}
	type pair struct{ p, c *m2Obj }
	var pairs []pair
	for i := range cur {
		if k, ok := seen[cur[i].model]; ok && k >= 0 && cur[i].model > 0x900000 {
			pairs = append(pairs, pair{&prev[k], &cur[i]})
		}
	}
	apply := func(r *[9]float32, t, p [3]float32) (q [3]float32) {
		for k := range q {
			q[k] = p[0]*r[k] + p[1]*r[3+k] + p[2]*r[6+k] + t[k]
		}
		return
	}
	dist2 := func(p, q [3]float32) float32 {
		x, y, z := p[0]-q[0], p[1]-q[1], p[2]-q[2]
		return x*x + y*y + z*z
	}
	var camR [9]float32
	var camT [3]float32
	most := 0
	for n, pr := range pairs {
		if n >= 16 {
			break
		}
		var r [9]float32 // then's rotation undone, now's done
		for i := range 3 {
			for k := range 3 {
				for j := range 3 {
					r[3*i+k] += pr.p.rot[3*j+i] * pr.c.rot[3*j+k]
				}
			}
		}
		if d := r[0]*r[0] + r[1]*r[1] + r[2]*r[2]; d < 0.98 || d > 1.02 {
			continue // scaled
		}
		t := apply(&r, [3]float32{}, pr.p.pos)
		for k := range t {
			t[k] = pr.c.pos[k] - t[k]
		}
		same := 0
		for _, q := range pairs {
			if dist2(apply(&r, t, q.p.pos), q.c.pos) < 0.01 {
				same++
			}
		}
		if same > most {
			most, camR, camT = same, r, t
		}
	}
	if most < 3 {
		return nil
	}
	var out []aiThreat
	mine := make([]bool, len(cur))
	for _, c := range cs {
		for i := c.from; i < c.to; i++ {
			mine[i] = true
		}
	}
	for i := range cur {
		o := &cur[i]
		if mine[i] || o.model <= 0x800000 || o.model&0xFFF000 == 0x900000 || o.pos[2] < 3 {
			continue
		}
		// the nearest thing of its kind a frame ago (an animated one has a
		// model for each step)
		best, k := float32(9), -1
		for j := range prev {
			if d := int(prev[j].model) - int(o.model); d > 0x2000 || d < -0x2000 {
				continue
			}
			if d := dist2(apply(&camR, camT, prev[j].pos), o.pos); d < best {
				best, k = d, j
			}
		}
		if k < 0 || best < 0.02 {
			continue
		}
		v := [3]float32{o.pos[0] - prev[k].pos[0], o.pos[1] - prev[k].pos[1], o.pos[2] - prev[k].pos[2]}
		if v[2] > -0.15 {
			continue
		}
		in := o.pos[2] / -v[2]
		if mx, my := o.pos[0]+v[0]*in, o.pos[1]+v[1]*in; in > 150 || mx*mx+my*my > 12*12 {
			continue
		}
		x0, y0, x1, y1 := a.g.screenBox(o)
		x, y := (x0+x1)/2, (y0+y1)/2
		if x < 8 || x > m2W-8 || y < 8 || y > m2H-8 {
			continue
		}
		out = append(out, aiThreat{o.model >> 14, x, y, in})
	}
	return out
}

// worth is how good a shot at a part is likely to be: heads first, big
// parts before small ones, and then what shots at it have come to.
func (a *aiHotdPlayer) worth(o *m2Obj, head bool) float32 {
	if hotdWeak[o.model] {
		return 10
	}
	first := 0.08 * min(float32(o.to-o.from)/50, 1)
	if head {
		first = 1
	}
	if p := a.parts[o.model]; p != nil {
		return (first + p.gains) / (1 + p.shots)
	}
	return first
}

func word(b []byte, o int) uint32 { return binary.LittleEndian.Uint32(b[o:]) }
