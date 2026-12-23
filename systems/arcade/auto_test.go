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

// person is the parts of a standing figure, feet at (x, y, z): the head
// is the last but two, and the raised hand after it is higher.
func person(x, y, z float32) (at [][3]float32, head int) {
	for _, p := range [][2]float32{{-.2, .1}, {.2, .1}, {-.2, .3}, {.2, .3}, {-.2, .55}, {.2, .55}, {0, .8}, {0, 1.05},
		{0, 1.3}, {-.3, 1.3}, {-.5, 1.4}, {0, 1.65}, {.3, 1.4}, {.55, 1.8}} {
		at = append(at, [3]float32{x + p[0], y + p[1], z})
	}
	return at, 11
}

// scene writes a display list with a floor and people into the buffer.
func scene(g *model2, floor, part uint32, people [][3]float32) {
	l := listWriter{b: g.buf}
	l.put(0x03<<23, 0, 495<<16|383)
	for i := 0; i < 4; i++ {
		l.put(248<<16 | 192)
	}
	l.put(0x09 << 23)
	l.f(400, 400)
	object := func(addr uint32, p [3]float32) {
		l.put(0x0B << 23)
		l.f(1, 0, 0, 0, 1, 0, 0, 0, 1, p[0], p[1], p[2])
		l.put(0x01<<23, 0, 0, addr, 1)
	}
	for _, p := range people {
		object(floor, [3]float32{0, 0, 10})
		at, _ := person(p[0], p[1], p[2])
		for _, q := range at {
			object(part, q)
		}
	}
	l.put(0x0F << 23)
	g.geoRead = 0
}

// TestAutoSeesPeople: the AI Player finds each character, and its head
// where the renderer draws that part.
func TestAutoSeesPeople(t *testing.T) {
	g := newTestModel2(t)
	g.crtcX, g.crtcY = 0, 0
	floor, part := quadROM(g, 0x100, 8), quadROM(g, 0x200, 0.15)
	people := [][3]float32{{-1.5, -1, 5}, {1, -1, 8}}
	scene(g, floor, part, people)
	view := viewOf(g.geo)
	g.geoParse()
	var w m2Watcher
	figs := figures(w.look(g, view))
	if len(figs) != 2 {
		t.Fatalf("%d characters, not 2", len(figs))
	}
	for i, f := range figs {
		at, head := person(people[i][0], people[i][1], people[i][2])
		if len(f.parts) != len(at) || f.head != head {
			t.Fatalf("character %d has %d parts, head %d", i, len(f.parts), f.head)
		}
		// the renderer's own polygon for that object, in list order: each
		// person is a floor and then the parts
		p := g.geo.polys[i*(len(at)+1)+1+head]
		if _, _, _, _, _, ok := g.preparePoly(&p); !ok {
			t.Fatal("the head isn't drawn")
		}
		var x, y float32
		for k := 0; k < p.n; k++ {
			x += p.v[k].x / float32(p.n)
			y += p.v[k].y / float32(p.n)
		}
		h := f.parts[f.head]
		if math.Abs(float64(x-h.sx)) > 1 || math.Abs(float64(y-h.sy)) > 1 {
			t.Errorf("head at %.1f,%.1f; drawn at %.1f,%.1f", h.sx, h.sy, x, y)
		}
	}
}

// TestAutoPlaysBoard: on a board drawing a person, the AI Player's gun
// ends up shooting its head.
func TestAutoPlaysBoard(t *testing.T) {
	g := newTestModel2(t)
	g.crtcX, g.crtcY = 0, 0
	floor, part := quadROM(g, 0x100, 8), quadROM(g, 0x200, 0.15)
	scene(g, floor, part, [][3]float32{{-1.5, -1, 5}})
	p := AutoPlay(sets["hotd"].Title, g)
	if p == nil {
		t.Fatal("the AI Player doesn't know the game")
	}
	p.gun = newGunner(gunHuman, 6, 0.6, 0.5, 1)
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
	if shots < 15 || hits*10 < shots*6 {
		t.Errorf("%d of %d shots on the head", hits, shots)
	}
	t.Logf("%d of %d shots on the head", hits, shots)
	if p.Board() != Game(g) {
		t.Error("the board isn't given back")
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
	p := AutoPlay(sets["hotd"].Title, g)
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
