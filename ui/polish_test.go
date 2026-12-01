package ui

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScreenEffect(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	for _, e := range []int{EffectLCD, EffectScanlines} {
		a.Set.Effect = e
		c := NewCanvas(400, 300)
		c.Fill(0, 0, 400, 300, 0xFFFFFF)
		a.screenEffect(c, 40, 30, 320, 240, 80, 60) // 4x
		px := c.u32()
		dark, out := 0, 0
		for y := 0; y < 300; y++ {
			for x := 0; x < 400; x++ {
				if px[y*400+x]&0xffffff != 0xffffff {
					if x < 40 || y < 30 || x >= 360 || y >= 270 {
						out++
					}
					dark++
				}
			}
		}
		if out != 0 || dark == 0 || dark > 320*240*6/10 {
			t.Fatalf("effect %d: %d darkened, %d outside the picture", e, dark, out)
		}
		// too small a picture is left alone
		c.Fill(0, 0, 400, 300, 0xFFFFFF)
		a.screenEffect(c, 0, 0, 100, 75, 80, 60)
		if c.u32()[10*400+10]&0xffffff != 0xffffff || c.u32()[3*400+3]&0xffffff != 0xffffff {
			t.Fatal("an effect was drawn on a picture too small for it")
		}
	}
}

func TestProblemReport(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	if len(a.problems()) != 0 {
		t.Fatal("a new folder has problems")
	}
	for i := 0; i < 40; i++ {
		a.logProblem("starting the V.Reader", "V.Reader: no V.Reader update card image\nwas found "+strings.Repeat("x", 300))
	}
	a.logProblem("starting a game", "open "+a.Dir+"/Cartridges/x.bin: not found")
	a.logProblem("copying a cartridge", "no tablet found")
	ps := a.problems()
	if len(ps) != 42 || !strings.Contains(ps[0], "copying a cartridge | no tablet found") || !strings.Contains(ps[1], "open (Hopper folder)/Cartridges/x.bin") {
		t.Fatalf("problems: %d, first %q", len(ps), ps[0])
	}
	link := a.reportLink()
	u, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(link, ReportURL+"/new?") || len(link) > 7000 {
		t.Fatalf("link: %v, %d long", err, len(link))
	}
	if q := u.Query(); q.Get("title") != "copying a cartridge: no tablet found" || !strings.Contains(q.Get("body"), Version) {
		t.Fatalf("title %q", q.Get("title"))
	}
	if b, _ := os.ReadFile(a.problemsPath()); strings.Contains(string(b), a.Dir) {
		t.Fatal("the notes hold the data folder's path")
	}
}

func TestTiltPad(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	a.tiltPad.x, a.tiltPad.y, a.tiltPad.r = 100, 100, 20
	// pulled far up and left: full strength, towards the corner
	a.tiltPadAt(60, 60)
	if x, y := a.tiltPadV[0], a.tiltPadV[1]; x > -0.70 || y > -0.70 || x*x+y*y > 1.0001 {
		t.Fatalf("pad %v", a.tiltPadV)
	}
	// the MobiGo's eight directions, clockwise from the right
	want := [8][4]bool{ // left right up down
		{false, true, false, false}, {false, true, false, true}, {false, false, false, true}, {true, false, false, true},
		{true, false, false, false}, {true, false, true, false}, {false, false, true, false}, {false, true, true, false},
	}
	dirs := [8][2]int{{20, 0}, {14, 14}, {0, 20}, {-14, 14}, {-20, 0}, {-14, -14}, {0, -20}, {14, -14}}
	for i, d := range dirs {
		a.tiltPadV = [2]float64{float64(d[0]) / 20, float64(d[1]) / 20}
		got := mobiGoTiltOf(a.tiltPadV, [4]bool{})
		if got != want[i] {
			t.Fatalf("direction %d: %v, want %v", i, got, want[i])
		}
	}
	if mobiGoTiltOf([2]float64{0.1, 0.1}, [4]bool{}) != ([4]bool{}) {
		t.Fatal("a small pull tilts the MobiGo")
	}
}

func TestPlayedText(t *testing.T) {
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		sec  int64
		ago  time.Duration
		want string
	}{
		{20, time.Hour, "under a minute, today"},
		{59 * 60, 16 * time.Hour, "59 min, yesterday"},
		{3*3600 + 5*60, 5 * 24 * time.Hour, "3 h 05 min, 5 days ago"},
		{3600, 90 * 24 * time.Hour, "1 h 00 min, 2 Sep 2026"},
	} {
		if got := playedText(&gameRec{Seconds: c.sec, Last: now.Add(-c.ago)}, now); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
	if playedText(nil, now) != "" || playedText(&gameRec{}, now) != "" {
		t.Error("a game never played has play text")
	}
}

func TestGameRecords(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(dir, 1)
	a.recFor("mobigo2", "a.bin").Fav = true
	a.recFor("mobigo2", "b.bin").Last = time.Now()
	a.saveRecs()
	b := NewApp(dir, 1)
	if r := b.rec("mobigo2", "a.bin"); r == nil || !r.Fav || b.rec("mobigo2", "zzz.bin") != nil {
		t.Fatal("records did not come back")
	}
	if p := b.resumePath("mobigo2", "My: Game?.bin"); !strings.HasSuffix(filepath.ToSlash(p), "Storage/MobiGo2/States/resume-"+safeFileName("My: Game?")+".state") {
		t.Fatal(p)
	}
	if !sameStorage("mobigo2", "mobigo2") || sameStorage("mobigo2", "mobigo") || sameStorage("mobigo2", "") {
		t.Fatal("sameStorage")
	}
}

// A page taller than the window scrolls, its click targets move with it and
// the scroll bar can be dragged to the end.
func TestPageScroll(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	a.SetPage(pgEnh)
	c := NewCanvas(1180, 420)
	a.Draw(c)
	if !a.sb.shown || a.sb.max <= 0 {
		t.Fatalf("the Settings page does not scroll in a 420-pixel window: %+v", a.sb)
	}
	n := len(a.hits)
	a.Wheel(-100000)
	a.Draw(c)
	if a.pgScroll[pgEnh] != a.sb.max {
		t.Fatalf("scrolled to %d of %d", a.pgScroll[pgEnh], a.sb.max)
	}
	for _, h := range a.hits {
		if h.x >= 208 && (h.y >= c.H || h.y+h.h <= 0) {
			t.Fatalf("a click target is outside the window: %+v", h)
		}
	}
	if len(a.hits) == 0 || len(a.hits) == n+100 {
		t.Fatal("no click targets")
	}
	if os.Getenv("UI_SHOTS") != "" {
		os.WriteFile(filepath.Join(os.Getenv("UI_SHOTS"), "scroll.png"), c.PNG(), 0o644)
	}
	// drag the thumb back to the top
	a.MouseDown(a.sb.x+2, a.sb.thumbY+2)
	a.MouseMove(a.sb.x+2, -500)
	a.MouseUp(0, 0)
	a.Draw(c)
	if a.pgScroll[pgEnh] != 0 {
		t.Fatalf("dragged to the top, at %d", a.pgScroll[pgEnh])
	}
	// a page that fits has no bar
	big := NewCanvas(1180, 1400)
	a.Draw(big)
	if a.sb.shown {
		t.Fatal("a scroll bar on a page that fits")
	}
}

// A game with settings of its own gets them while it runs; the others' come
// back afterwards, and the settings file never holds the game's.
func TestOwnSettings(t *testing.T) {
	dir := t.TempDir()
	a := NewApp(dir, 1)
	a.Set.Effect, a.Set.Filter = EffectOff, 0
	a.runSys, a.runCart = "mobigo2", "x.bin"
	a.recFor("mobigo2", "x.bin").Own = &ownSet{Effect: EffectScanlines, Filter: 2, HD: 1, Keys: map[string]uint32{"pause": 'P'}}
	a.ownBegin()
	if a.Set.Effect != EffectScanlines || a.Set.Filter != 2 || a.keyFor("pause") != 'P' {
		t.Fatal("the game's settings did not take over")
	}
	a.Set.Effect = EffectLCD // changed while playing
	a.save()
	if b, _ := os.ReadFile(filepath.Join(dir, "settings.json")); !strings.Contains(string(b), `"effect": 0`) {
		t.Fatalf("the settings file holds the game's values: %s", b)
	}
	a.ownEnd()
	if a.Set.Effect != EffectOff || a.Set.Filter != 0 || a.keyFor("pause") == 'P' {
		t.Fatal("the shared settings did not come back")
	}
	if o := a.rec("mobigo2", "x.bin").Own; o == nil || o.Effect != EffectLCD {
		t.Fatal("the game's changed setting was not kept")
	}
	// another game is untouched
	a.runCart = "y.bin"
	a.ownBegin()
	if a.shared != nil || a.Set.Effect != EffectOff {
		t.Fatal("a game without settings of its own got some")
	}
}

// With nothing running, a controller walks the Games page.
func TestPadNavigation(t *testing.T) {
	a := NewApp(t.TempDir(), 1)
	c := NewCanvas(1180, 740)
	a.SetPage(pgLibrary)
	a.Draw(c)
	if len(a.navCards) < 4 {
		t.Fatalf("%d cards to walk", len(a.navCards))
	}
	press := func(b uint16) {
		a.PadState(PadInput{Connected: true, Buttons: b})
		a.PadState(PadInput{Connected: true})
		a.Tick()
		a.Draw(c)
	}
	press(xRight) // shows the highlight on the first card
	first := a.navKey
	press(xRight)
	second := a.navKey
	press(xLeft)
	if first == "" || second == first || a.navKey != first {
		t.Fatalf("left and right: %q %q %q", first, second, a.navKey)
	}
	press(xRB)
	if a.sysTab == "" {
		t.Fatal("the right bumper did not change console")
	}
	press(xLB)
	if a.sysTab != "" {
		t.Fatal("the left bumper did not go back")
	}
	a.SetPage(pgEnh)
	press(xDown)
	if a.page != pgLibrary {
		t.Fatal("the controller did not go to the Games page")
	}
}

func TestDrawCost(t *testing.T) {
	src := os.Getenv("HOPPER_DATA")
	if src == "" {
		t.Skip("HOPPER_DATA not set")
	}
	a := NewApp(src, 1)
	a.SetPage(pgLibrary)
	c := NewCanvas(1600, 900)
	a.Draw(c)
	t0 := time.Now()
	for i := 0; i < 20; i++ {
		a.Draw(c)
	}
	t.Logf("%d games; one draw of the Games page takes %v", len(a.games), time.Since(t0)/20)
}

// dimPx works on all three colours at once; it must match one at a time.
func TestDimPx(t *testing.T) {
	for _, keep := range []uint32{0, 150, 170, 255} {
		for v := uint32(0); v < 1<<24; v += 9973 {
			v := v | 0xff000000
			r, g, b := (v>>16&255)*keep>>8, (v>>8&255)*keep>>8, (v&255)*keep>>8
			if want := v&0xff000000 | r<<16 | g<<8 | b; dimPx(v, keep) != want {
				t.Fatalf("dimPx(%#x, %d) = %#x, want %#x", v, keep, dimPx(v, keep), want)
			}
		}
	}
}
