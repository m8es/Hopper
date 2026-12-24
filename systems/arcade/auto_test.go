package arcade

import (
	"encoding/binary"
	"math"
	"testing"
)

// newTestModel2 is a Model 2 board with empty ROMs, whose program is a
// loop of one instruction.
func newTestModel2(t *testing.T) *model2 {
	t.Helper()
	prog := make([]byte, 0x200000)
	g, err := newModel2(Regions{"prog": prog, "data": make([]byte, 0x2000000), "copro": make([]byte, 0x100000),
		"poly": make([]byte, 0x100000), "tex": make([]byte, 0x100000), "sndcpu": make([]byte, 0x80000),
		"samples": make([]byte, 0x800000)})
	if err != nil {
		t.Fatal(err)
	}
	return g.(*model2)
}

// listWriter writes a display list.
type listWriter struct {
	b []byte
	n int
}

func (l *listWriter) put(v ...uint32) {
	for _, x := range v {
		binary.LittleEndian.PutUint32(l.b[l.n:], x)
		l.n += 4
	}
}

func (l *listWriter) f(v ...float32) {
	for _, x := range v {
		l.put(m2u(x))
	}
}

// quadROM puts a one-polygon square object of half-width h at word a of
// the polygon ROM, and returns its address in a display list.
func quadROM(g *model2, a uint32, h float32) uint32 {
	l := listWriter{b: g.poly, n: int(a) * 4}
	l.f(-h, -h, 0, h, -h, 0)
	l.put(1 | 1<<8 | 1<<10 | 1<<17)
	l.f(0, 0, -1)
	l.f(h, h, 0, -h, h, 0)
	l.put(0)
	l.f(0, 0, 0)
	return 0x00800000 | a
}

// body is a figure as the game draws it: each bone runs along its own
// first direction, here straight up, and has a squashed shadow after it.
// The head is the second bone, 4.46 up from the chest.
func body(l *listWriter, chest, head uint32, x, y, z float32) {
	object := func(addr uint32, m ...float32) {
		l.put(0x0B << 23)
		l.f(m...)
		l.put(0x01<<23, 0, 0, addr, 1)
	}
	bone := func(addr uint32, x, y, z float32) {
		object(addr, 0, 1, 0, -1, 0, 0, 0, 0, 1, x, y, z)
		object(addr, 0, 0, 0, -1, 0, 0, 0, 0, 1, x, -15, z)
	}
	bone(chest, x, y, z)
	bone(head, x, y+4.46, z)
	bone(head, x-3, y+1, z)
	bone(head, x-3, y-2, z)
}

// scene writes a display list with a floor and figures into the buffer.
func scene(g *model2, figures [][3]float32) {
	floor, chest, head := quadROM(g, 0x100, 80), quadROM(g, 0x200, 2.5), quadROM(g, 0x300, 1.4)
	l := listWriter{b: g.buf}
	l.put(0x03<<23, 0, 495<<16|383)
	for i := 0; i < 4; i++ {
		l.put(248<<16 | 192)
	}
	l.put(0x09 << 23)
	l.f(400, 400)
	l.put(0x0B << 23)
	l.f(1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 90)
	l.put(0x01<<23, 0, 0, floor, 1)
	for _, p := range figures {
		body(&l, chest, head, p[0], p[1], p[2])
	}
	l.put(0x0F << 23)
	g.geoRead = 0
}

// TestAutoSeesHeads: the AI Player finds each figure's head where the
// renderer draws that part.
func TestAutoSeesHeads(t *testing.T) {
	g := newTestModel2(t)
	g.crtcX, g.crtcY = 0, 0
	at := [][3]float32{{-8, -5, 30}, {10, -4, 45}}
	scene(g, at)
	view := viewOf(g.geo)
	g.geoParse()
	var w m2Watcher
	l := hotdBodies(w.look(g, view), nil)
	if len(l) != 2 {
		t.Fatalf("%d figures, not 2", len(l))
	}
	for i, b := range l {
		// the head's own polygon: the quad's middle is the bone's origin
		x := 248 + at[i][0]*400/at[i][2]
		y := 192 - (at[i][1]+4.46)*400/at[i][2]
		found := false
		for _, p := range g.geo.polys {
			if _, _, _, _, _, ok := g.preparePoly(&p); !ok || p.n == 0 {
				continue
			}
			var px, py float32
			for k := 0; k < p.n; k++ {
				px += p.v[k].x / float32(p.n)
				py += p.v[k].y / float32(p.n)
			}
			found = found || math.Hypot(float64(px-x), float64(py-y)) < 1
		}
		if !found {
			t.Errorf("no head is drawn at %.1f,%.1f", x, y)
		}
		if math.Hypot(float64(b.head.sx-x), float64(b.head.sy-y)) > 1 {
			t.Errorf("head at %.1f,%.1f, not %.1f,%.1f", b.head.sx, b.head.sy, x, y)
		}
	}
}

// attackers gives the figures at these places records in the game's
// memory, holding places to attack from, moved by the routine f.
func attackers(g *model2, f uint32, at ...[3]float32) {
	for i, v := range []float32{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0} { // the camera
		g.Write32(hotdTurn+uint32(i)*4, m2u(v))
	}
	g.Write32(hotdState, hotdPlaying)
	g.Write32(hotdLives, 3)
	g.Write8(hotdRounds, 6)
	for i, p := range at {
		who := 0x560000 + uint32(i)*0x400
		slot := uint32(hotdAttack + i*hotdAttackL)
		g.Write32(slot, 1)
		g.Write32(slot+4, who)
		g.Write32(who, f)
		for k := range p {
			g.Write32(who+hotdChest+uint32(k)*4, m2u(p[k]))
		}
	}
}

// TestAutoShootsHeads: an enemy attacking is shot in the head.
func TestAutoShootsHeads(t *testing.T) {
	g := newTestModel2(t)
	g.crtcX, g.crtcY = 0, 0
	at := [3]float32{-8, -5, 30}
	scene(g, [][3]float32{at})
	attackers(g, 0x77400, at)
	p := AutoPlay(sets["hotdo"].Title, g)
	if p == nil {
		t.Fatal("the AI Player doesn't know the game")
	}
	p.Seed(1)
	p.gun.skill.HeadShare = 1
	shots, hits, pulled := 0, 0, false
	for i := 0; i < 400; i++ {
		p.RunFrame(Input{})
		was := pulled
		pulled = g.in.P1&InB1 != 0
		if pulled && !was && len(p.Marks()) == 1 {
			m := p.Marks()[0]
			shots++
			if math.Hypot(float64(g.gunX*(m2W-1)-m.X), float64(g.gunY*(m2H-1)-m.Y)) < float64(m.R) {
				hits++
			}
		}
	}
	t.Logf("%d of %d shots on the head", hits, shots)
	if shots < 12 || hits*10 < shots*6 {
		t.Errorf("only %d of %d shots on the head", hits, shots)
	}
	if p.Board() != Game(g) {
		t.Error("the board isn't given back")
	}
}

// TestAutoSparesPeople: someone to be rescued isn't shot at.
func TestAutoSparesPeople(t *testing.T) {
	g := newTestModel2(t)
	at := [3]float32{-8, -5, 30}
	scene(g, [][3]float32{at})
	attackers(g, 0x5B450, at)
	p := AutoPlay(sets["hotdo"].Title, g)
	for i := 0; i < 150; i++ {
		p.RunFrame(Input{})
	}
	if p.gun.shots > 0 {
		t.Errorf("%d shots at a person", p.gun.shots)
	}
}

// TestGunnerIsHuman: a new target isn't shot at once, the aim never jumps,
// the timing varies, and the gun is reloaded after six.
func TestGunnerIsHuman(t *testing.T) {
	first := map[int]bool{}
	for seed := uint64(0); seed < 40; seed++ {
		p := newGunner(gunHuman, 6, 0.65, 0.5, seed)
		tg := []gunTarget{{id: 1, headX: 0.2, headY: 0.3, bodyX: 0.2, bodyY: 0.5, r: 0.04, z: 5}}
		x, y, shot := p.x, p.y, -1
		pulled, since, most := false, 0, 0
		reloads := 0
		wasReload := false
		for f := 0; f < 300; f++ {
			a := p.play(tg)
			if d := math.Hypot(a.x-x, a.y-y); d > 0.15 {
				t.Fatalf("the aim jumps %.2f of the screen in a frame", d)
			}
			x, y = a.x, a.y
			if a.trigger && !pulled {
				if shot < 0 {
					shot = f
				}
				since++
				most = max(most, since)
			}
			pulled = a.trigger
			if a.reload && !wasReload {
				reloads++
				since = 0
			}
			wasReload = a.reload
		}
		if shot < 14 || shot > 90 {
			t.Errorf("seed %d: the first shot is after %d frames", seed, shot)
		}
		first[shot] = true
		if most > 6 || reloads == 0 {
			t.Errorf("seed %d: %d shots without a reload, %d reloads", seed, most, reloads)
		}
	}
	if len(first) < 8 {
		t.Errorf("the first shot has only %d different times in 40 games", len(first))
	}
}

// TestGunnerFollows: most shots at a walking target still hit it.
func TestGunnerFollows(t *testing.T) {
	shots, hits := 0, 0
	for seed := uint64(0); seed < 20; seed++ {
		p := newGunner(gunHuman, 6, 0.65, 0.5, seed)
		pulled := false
		for f := 0; f < 250; f++ {
			x := 0.2 + 0.003*float64(f)
			a := p.play([]gunTarget{{id: 1, headX: x, headY: 0.3, bodyX: x, bodyY: 0.3, r: 0.04, z: 5}})
			if a.trigger && !pulled {
				shots++
				if math.Hypot(a.x-x, a.y-0.3) < 0.04 {
					hits++
				}
			}
			pulled = a.trigger
		}
	}
	t.Logf("%d of %d shots hit", hits, shots)
	if shots < 100 || hits*10 < shots*7 {
		t.Errorf("only %d of %d shots hit", hits, shots)
	}
	if hits == shots {
		t.Error("it never misses")
	}
}

// TestAutoSaveState: a board played by the AI Player is captured and
// restored as the board alone is.
func TestAutoSaveState(t *testing.T) {
	g := newTestModel2(t)
	p := AutoPlay(sets["hotdo"].Title, g)
	s, ok := Game(p).(Snapshotter)
	if !ok {
		t.Fatal("no save states with the AI Player on")
	}
	p.RunFrame(Input{})
	b := s.Snapshot(nil)
	n := g.frameNum
	p.RunFrame(Input{})
	if err := s.Restore(b); err != nil || g.frameNum != n {
		t.Errorf("restored to frame %d, not %d: %v", g.frameNum, n, err)
	}
}
