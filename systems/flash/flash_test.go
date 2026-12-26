package flash_test

import (
	"bytes"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"leapemu/systems/flash"
	"leapemu/systems/flash/flashtest"
)

func start(t *testing.T, o flash.Options) *flash.Machine {
	t.Helper()
	o.Seed, o.Start = 1, time.Unix(1e9, 0)
	m, err := flash.New(flashtest.Movie(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	return m
}

func run(m *flash.Machine, ticks int) (sound []byte) {
	for range ticks {
		sound = append(sound, m.RunTick(false)...)
	}
	return sound
}

func at(m *flash.Machine, x, y int) [4]byte {
	w, _ := m.Size()
	pix, _ := m.Picture(nil)
	return [4]byte(pix[(y*w+x)*4:])
}

var (
	red   = [4]byte{255, 0, 0, 255}
	white = [4]byte{255, 255, 255, 255}
)

func TestPicture(t *testing.T) {
	m := start(t, flash.Options{})
	if w, h := m.Size(); w != 200 || h != 100 || m.FPS() != 30 {
		t.Fatalf("%dx%d, %v frames a second", w, h, m.FPS())
	}
	if n := len(run(m, 60)); n != flash.SampleRate*4 {
		t.Errorf("a second has %d bytes of sound", n)
	}
	for _, p := range []struct {
		x, y int
		c    [4]byte
	}{{9, 50, white}, {10, 40, red}, {29, 59, red}, {30, 50, white}, {20, 60, white}} {
		if c := at(m, p.x, p.y); c != p.c {
			t.Errorf("%d,%d is %v, not %v", p.x, p.y, c, p.c)
		}
	}
	m2 := start(t, flash.Options{Scale: 2})
	run(m2, 10)
	if w, h := m2.Size(); w != 400 || h != 200 || at(m2, 21, 81) != red || at(m2, 19, 81) != white {
		t.Errorf("at twice the size: %dx%d", w, h)
	}
}

func TestKeysAndStage(t *testing.T) {
	m := start(t, flash.Options{})
	run(m, 60)
	m.Key(39, true)
	run(m, 20)
	m.Key(39, false)
	run(m, 20)
	if v := m.Values("_root.box._x", "_root.nothing"); len(v) != 2 || v[0] != "60" || v[1] != "undefined" {
		t.Errorf("the box is at %q", v)
	}
	if l := m.Members("_root"); !slices.ContainsFunc(l, func(s string) bool { return strings.HasPrefix(s, "box=") }) {
		t.Errorf("the movie holds %q", l)
	}
	if l := m.Members("_root.nothing"); l != nil {
		t.Errorf("nothing holds %q", l)
	}
	var box *flash.Thing
	for _, s := range m.Stage() {
		if s.Name == "box" {
			box = &s
		}
	}
	if box == nil || box.Kind != "MovieClip" || box.X0 != 60 || box.Y0 != 40 || box.X1 != 80 || box.Y1 != 60 || box.Alpha != 1 {
		t.Errorf("on the stage: %+v", box)
	}
}

// A saved moment goes on as the first time, also on another machine and
// after a trip through a file.
func TestStates(t *testing.T) {
	m := start(t, flash.Options{})
	run(m, 30)
	m.Key(39, true)
	run(m, 5)
	s := m.Snapshot(nil)
	var file bytes.Buffer
	if _, err := s.WriteTo(&file); err != nil {
		t.Fatal(err)
	}
	c, err := m.Copy()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sound := run(m, 40)
	pix, _ := m.Picture(nil)
	same := func(what string, m *flash.Machine) {
		t.Helper()
		if !bytes.Equal(run(m, 40), sound) {
			t.Errorf("%s: the sound is another", what)
		}
		if p, _ := m.Picture(nil); !bytes.Equal(p, pix) {
			t.Errorf("%s: the picture is another", what)
		}
	}
	same("a copy", c)
	if err := m.Restore(s); err != nil {
		t.Fatal(err)
	}
	same("gone back", m)
	r, err := flash.ReadState(&file)
	if err != nil {
		t.Fatal(err)
	}
	big := start(t, flash.Options{Scale: 2})
	if err := big.Restore(r); err != nil {
		t.Fatal(err)
	}
	same("from a file, on a machine with a bigger picture", big)
}

func TestSaves(t *testing.T) {
	m := start(t, flash.Options{})
	run(m, 60)
	saves, changed := m.Saves(true)
	if !changed || len(saves) != 1 {
		t.Fatalf("saved %d things, changed: %v", len(saves), changed)
	}
	if _, changed := m.Saves(false); changed {
		t.Error("nothing new was saved, but it says so")
	}
	n := m.Values("_root.n")[0]
	again := start(t, flash.Options{Saves: saves})
	run(again, 2)
	if v := again.Values("_root.so.data.n")[0]; v == "undefined" || v == "1" || v == "2" {
		t.Errorf("after %s frames were saved, the next run starts at %s", n, v)
	}
}

func TestNoMovie(t *testing.T) {
	if _, err := flash.New([]byte("GIF89a, not Flash"), flash.Options{}); err == nil {
		t.Error("a picture was taken for a movie")
	}
	if _, err := flash.New([]byte("CWS\x08\x00\x01\x00\x00 broken"), flash.Options{}); err == nil {
		t.Error("a broken movie was started")
	}
}

// A movie of Flash 8 or older is told a version of one digit; a newer one the
// real one.
func TestVersion(t *testing.T) {
	for swf, want := range map[byte]string{8: "LNX 9,", 9: "LNX 32,"} {
		movie := flashtest.Movie()
		movie[3] = swf
		m, err := flash.New(movie, flash.Options{Seed: 1, Start: time.Unix(1e9, 0)})
		if err != nil {
			t.Fatal(err)
		}
		run(m, 5)
		if v := m.Values("_root.$version"); len(v) != 1 || !strings.HasPrefix(v[0], want) {
			t.Errorf("a movie of Flash %d is told %q", swf, v)
		}
		m.Close()
	}
}

// A list of XML nodes has the attributes of the nodes in it.
func TestAttributesInLists(t *testing.T) {
	var log []string
	m, err := flash.New(flashtest.Movie3(), flash.Options{Seed: 1, Start: time.Unix(1e9, 0), Log: func(s string) { log = append(log, s) }})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	run(m, 4)
	if v := m.Values("_root.list", "_root.node", "_root.child", "_root.none"); !slices.Equal(v, []string{"true", "true", "true", "false"}) {
		t.Errorf("in a list, in a node, a child, one that isn't there: %q", v)
	}
	if !strings.Contains(strings.Join(log, "\n"), "Error #1009") {
		t.Errorf("the log doesn't tell of the error: %q", log)
	}
}

// However short an MP3 is, its length is known.
func TestSoundLength(t *testing.T) {
	for _, frames := range []int{2, 8, 100} {
		m, err := flash.New(flashtest.Sound(), flash.Options{Seed: 1, Start: time.Unix(1e9, 0),
			File: func(string) ([]byte, bool) { return flashtest.Silence(frames), true }})
		if err != nil {
			t.Fatal(err)
		}
		run(m, 10)
		v := m.Values("_root.s.duration")
		if n, _ := strconv.ParseFloat(v[0], 64); math.Abs(n-float64(frames)*1152/44.1) > 1 {
			t.Errorf("%d frames last %q ms", frames, v)
		}
		m.Close()
	}
}
