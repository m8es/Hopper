package ui

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"leapemu/emu"
)

// TestSweep starts every game in a Hopper folder, one after another, the
// way the Games page does, and runs each for a while at normal speed. It is the
// check to run after a change: which games start, keep running, show a
// picture and make sound, and how that compares with an earlier sweep.
//
// It only runs when HOPPER_SWEEP names a folder holding Firmware and
// Cartridges (a Hopper folder). Storage is fresh, in a temporary folder, so
// the owner's saved games are not touched.
//
//	HOPPER_SWEEP_ONLY  a regular expression on "console/file" (e.g. "^didj/")
//	HOPPER_SWEEP_SECS  seconds of each game's sound to collect (default 20;
//	                   the game runs about this long)
//	HOPPER_SWEEP_BOOT  real seconds of turbo first, to get past start-up
//	                   (default 0; sound is only kept at normal speed)
//	HOPPER_SWEEP_WALL  longest real time for one game (default 90 s)
//	HOPPER_SWEEP_SKIP, HOPPER_SWEEP_MAX  run only part of the list (the
//	                   results file is added to, so a long sweep can be
//	                   run in parts)
//	HOPPER_SWEEP_OUT   write the results there (tab-separated)
//	HOPPER_SWEEP_BASE  an earlier HOPPER_SWEEP_OUT: report what changed
//	HOPPER_SWEEP_LOG   a folder: the console log of a game that switched off
//	                   (GL calls a game made that Hopper does not draw are
//	                   always noted, as "gl missing: …");
//	                   HOPPER_SWEEP_LOGALL a folder: every game's console log
//	HOPPER_SWEEP_STORAGE  start each console from a copy of the folder's own
//	                   Storage (profiles made, set-up done) instead of none;
//	                   the folder's Storage is only read
//	HOPPER_SWEEP_TURBO seconds of turbo after the sound, to measure how fast
//	                   the game can run (the session's speed, 1 = real time)
//	HOPPER_SWEEP_SHOTS a folder: each game's last picture
//	HOPPER_SWEEP_WAV   a folder: each game's sound
//	HOPPER_SWEEP_PLAY  seconds of play after start-up, in turbo, to get past
//	                   the menus: random taps away from the screen's edges
//	                   (LeapPad2), random presses of A and the arrows (Didj,
//	                   Explorer and Explorer games on the LeapPad2), the same
//	                   for every run of a game; HOPPER_SWEEP_PLAYSHOT=n saves
//	                   a picture every n seconds of it to HOPPER_SWEEP_SHOTS;
//	                   HOPPER_SWEEP_KEYS=Up,Up,A,… are pressed first, 1.5 s
//	                   apart (a fixed way through a console's menus)
//	HOPPER_SWEEP_NOTAP no taps (by default the middle of the screen is
//	                   tapped every half second, so tablets don't switch
//	                   off for want of input); HOPPER_SWEEP_TAPAT=x,y taps
//	                   there instead (in the console's own pixels)
//
// Each game's load is the host processor time it took (all threads) for
// each second of the console's time, at normal speed: 1.0 is one whole core
// of the PC running the sweep. A game with a high load is the first to
// stutter on a slower PC. Speed is the console's time over real time.
//
// The sound check counts what can be heard as a fault: clipped samples,
// clicks (a jump of more than half the range between two samples, with
// quiet on both sides) and the longest stretch of exact silence after the
// sound began (a gap).
func TestSweep(t *testing.T) {
	root := os.Getenv("HOPPER_SWEEP")
	if root == "" {
		t.Skip("HOPPER_SWEEP not set")
	}
	secs := envFloat("HOPPER_SWEEP_SECS", 20)
	boot := time.Duration(envFloat("HOPPER_SWEEP_BOOT", 0) * float64(time.Second))
	skip, most := int(envFloat("HOPPER_SWEEP_SKIP", 0)), int(envFloat("HOPPER_SWEEP_MAX", 1e9))
	wall := time.Duration(envFloat("HOPPER_SWEEP_WALL", 90) * float64(time.Second))
	var only *regexp.Regexp
	if s := os.Getenv("HOPPER_SWEEP_ONLY"); s != "" {
		only = regexp.MustCompile(s)
	}
	dir := t.TempDir()
	for _, sub := range []string{"Firmware", "Cartridges"} {
		if err := os.Symlink(filepath.Join(root, sub), filepath.Join(dir, sub)); err != nil {
			t.Fatal(err)
		}
	}
	a := NewApp(dir, 1)
	a.OpenPlay = func(string) { a.PlayOpen = true }
	a.OpenFolder = func(string) {}
	a.OpenURL = func(string) {}
	list, _ := a.scanList(nil, false)

	var out []sweepResult
	n := 0
	copied := map[string]bool{}
	for _, g := range list {
		key := g.sys.ID + "/" + g.file
		if g.file == "" || only != nil && !only.MatchString(key) {
			continue
		}
		if n++; n <= skip || n > skip+most {
			continue
		}
		if os.Getenv("HOPPER_SWEEP_STORAGE") != "" && !copied[g.sys.Folder] {
			copied[g.sys.Folder] = true
			if err := copyTree(filepath.Join(root, "Storage", g.sys.Folder), filepath.Join(dir, "Storage", g.sys.Folder)); err != nil {
				t.Logf("%s: storage not copied: %v", g.sys.Folder, err)
			}
		}
		r := sweepOne(a, g, secs, boot, wall)
		t.Log(r.line())
		out = append(out, r)
		if p := os.Getenv("HOPPER_SWEEP_OUT"); p != "" { // each as it comes
			f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err == nil {
				_, err = f.WriteString(r.line() + "\n")
				f.Close()
			}
			if err != nil {
				t.Error(err)
			}
		}
	}
	if p := os.Getenv("HOPPER_SWEEP_BASE"); p != "" {
		base, err := readSweep(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range out {
			if why := r.worseThan(base[r.key]); why != "" {
				t.Errorf("%s: %s", r.key, why)
			}
		}
	}
}

type sweepResult struct {
	key     string
	status  string // ok, crash, failed, off, skipped
	audio   float64
	peak    int
	rmsDB   float64
	clipped int
	clicks  int
	gapMs   int
	lit     float64 // share of the picture that is not black
	pic     string  // fingerprint of the last picture
	wall    time.Duration
	load    float64
	speed   float64
	turbo   float64
	note    string
}

func (r sweepResult) line() string {
	return fmt.Sprintf("%s\t%s\taudio %.1fs\tpeak %d\trms %.1f dB\tclipped %d\tclicks %d\tgap %d ms\tlit %.2f\tpic %s\twall %.1fs\tload %.2f\tspeed %.2f\tturbo %.2f\t%s",
		r.key, r.status, r.audio, r.peak, r.rmsDB, r.clipped, r.clicks, r.gapMs, r.lit, r.pic, r.wall.Seconds(), r.load, r.speed, r.turbo, r.note)
}

func readSweep(path string) (map[string]sweepResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	m := map[string]sweepResult{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), "\t")
		if len(p) < 10 {
			continue
		}
		var r sweepResult
		r.key, r.status = p[0], p[1]
		fmt.Sscanf(p[2], "audio %fs", &r.audio)
		fmt.Sscanf(p[3], "peak %d", &r.peak)
		fmt.Sscanf(p[5], "clipped %d", &r.clipped)
		fmt.Sscanf(p[6], "clicks %d", &r.clicks)
		fmt.Sscanf(p[8], "lit %f", &r.lit)
		m[r.key] = r
	}
	return m, sc.Err()
}

// worseThan says how r is worse than an earlier result, or "".
func (r sweepResult) worseThan(old sweepResult) string {
	switch {
	case old.key == "":
		return ""
	case old.status == "ok" && r.status != "ok":
		return "was ok, now " + r.status + " " + r.note
	case old.peak > 500 && r.peak < 100:
		return fmt.Sprintf("sound gone (peak %d, was %d)", r.peak, old.peak)
	case old.lit > 0.05 && r.lit < 0.01:
		return fmt.Sprintf("picture went black (lit %.2f, was %.2f)", r.lit, old.lit)
	case r.clipped > old.clipped+100 || r.clicks > old.clicks+5:
		return fmt.Sprintf("sound worse (clipped %d, was %d; clicks %d, was %d)", r.clipped, old.clipped, r.clicks, old.clicks)
	}
	return ""
}

func sweepOne(a *App, g *game, secs float64, boot, wall time.Duration) (r sweepResult) {
	r.key = g.sys.ID + "/" + g.file
	t0 := time.Now()
	defer func() {
		if p := recover(); p != nil {
			r.status, r.note = "crash", fmt.Sprint(p)
		}
		if a.Sess != nil {
			a.Sess.Stop()
			a.Sess = nil
		}
		r.wall = time.Since(t0)
	}()
	if g.sys.ID == "vflash" && strings.EqualFold(filepath.Ext(g.file), ".7z") {
		r.status, r.note = "skipped", "a packed disc (the Games page unpacks it first)"
		return
	}
	a.Launch(g.sys.ID, g.file, g.title)
	if a.Sess == nil {
		r.status = "failed"
		a.probAt = time.Time{}
		if p := a.problems(); len(p) > 0 {
			r.note = p[0] // the newest
		}
		return
	}
	s := a.Sess
	// a tap in the middle of the screen now and then, as a child would:
	// tablets switch themselves off after a few minutes without input,
	// and in turbo those minutes pass in seconds
	var lastTap time.Time
	tap := func() {
		if os.Getenv("HOPPER_SWEEP_NOTAP") != "" || time.Since(lastTap) < 500*time.Millisecond {
			return
		}
		lastTap = time.Now()
		w, h := s.NativeSize()
		x, y := w/2, h/2
		if at := os.Getenv("HOPPER_SWEEP_TAPAT"); at != "" {
			fmt.Sscanf(at, "%d,%d", &x, &y)
		}
		s.Touch(x, y, true)
		time.Sleep(30 * time.Millisecond)
		s.Touch(x, y, false)
	}
	if boot > 0 { // in turbo, consoles drop their sound
		s.SetTurbo(true)
		for time.Since(t0) < boot && s.Crash() == "" {
			tap()
			time.Sleep(20 * time.Millisecond)
		}
		s.SetTurbo(false)
		s.PullAudio(make([]byte, 1<<20))
	}
	if ps := envFloat("HOPPER_SWEEP_PLAY", 0); ps > 0 {
		sweepPlay(s, r.key, time.Duration(ps*float64(time.Second)), envFloat("HOPPER_SWEEP_PLAYSHOT", 0))
	}
	var pcm []int16
	buf := make([]byte, 1<<16)
	want := int(secs * emu.AudioRate)
	var offSince time.Time
	cpu0, w0 := cpuTime(), time.Now()
	for len(pcm)/2 < want && time.Since(t0) < wall {
		n := s.PullAudio(buf)
		for i := 0; i+1 < n; i += 2 {
			pcm = append(pcm, int16(binary.LittleEndian.Uint16(buf[i:])))
		}
		if c := s.Crash(); c != "" {
			r.status, r.note = "crash", c
			break
		}
		// a console may switch itself off and on again (a tablet
		// restarting after it installs something): off only counts once
		// it has stayed off for a few seconds
		if !s.PoweredOff() {
			offSince = time.Time{}
		} else if offSince.IsZero() {
			offSince = time.Now()
		} else if time.Since(offSince) > 4*time.Second {
			r.status, r.note = "off", fmt.Sprintf("%s (normal: %v)", s.OffReason(), s.OffNormal())
			if d := os.Getenv("HOPPER_SWEEP_LOG"); d != "" {
				name := strings.NewReplacer("/", "_", " ", "_").Replace(r.key) + ".log"
				os.WriteFile(filepath.Join(d, name), []byte(strings.Join(s.Console(5000), "\n")), 0o644)
			}
			break
		}
		if n == 0 {
			tap()
			time.Sleep(5 * time.Millisecond)
		}
	}
	// GL calls the game made that Hopper does not draw (logged once each)
	var missing []string
	for _, l := range s.Console(5000) {
		if i := strings.Index(l, "gles: not implemented: "); i >= 0 {
			missing = append(missing, strings.TrimSpace(l[i+len("gles: not implemented: "):]))
		}
	}
	if len(missing) > 0 {
		r.note = strings.TrimSpace(r.note + " gl missing: " + strings.Join(missing, ", "))
	}
	if d := os.Getenv("HOPPER_SWEEP_LOGALL"); d != "" {
		name := strings.NewReplacer("/", "_", " ", "_").Replace(r.key) + ".log"
		os.WriteFile(filepath.Join(d, name), []byte(strings.Join(s.Console(5000), "\n")), 0o644)
	}
	if r.status == "" {
		r.status = "ok"
		if ts := envFloat("HOPPER_SWEEP_TURBO", 0); ts > 0 {
			// how fast it can go: turbo for a while, the session's own
			// measure of speed at the end (1 = real time)
			s.SetTurbo(true)
			end := time.Now().Add(time.Duration(ts * float64(time.Second)))
			for time.Now().Before(end) {
				tap()
				time.Sleep(20 * time.Millisecond)
			}
			r.turbo = s.Speed()
			s.SetTurbo(false)
		}
	}
	r.audio = float64(len(pcm)/2) / emu.AudioRate
	if r.audio > 0.5 {
		// host processor time for each second of the console's time (all
		// threads; 1.0 is a whole core of this PC), and how fast it ran
		r.load = (cpuTime() - cpu0).Seconds() / r.audio
		r.speed = r.audio / time.Since(w0).Seconds()
	}
	if d := os.Getenv("HOPPER_SWEEP_WAV"); d != "" && len(pcm) > 0 {
		writeWAV(filepath.Join(d, strings.NewReplacer("/", "_", " ", "_").Replace(r.key)+".wav"), pcm)
	}
	r.peak, r.rmsDB, r.clipped, r.clicks, r.gapMs = soundFaults(pcm)
	if pix, w, h, _, _ := s.Frame(); len(pix) >= w*h*4 && w*h > 0 {
		lit := 0
		for i := 0; i < w*h; i++ {
			if pix[4*i] > 16 || pix[4*i+1] > 16 || pix[4*i+2] > 16 {
				lit++
			}
		}
		r.lit = float64(lit) / float64(w*h)
		f := fnv.New64a()
		f.Write(pix[:w*h*4])
		r.pic = strconv.FormatUint(f.Sum64()&0xffffff, 16)
		if d := os.Getenv("HOPPER_SWEEP_SHOTS"); d != "" {
			img := image.NewRGBA(image.Rect(0, 0, w, h))
			copy(img.Pix, pix[:w*h*4])
			for i := 3; i < len(img.Pix); i += 4 {
				img.Pix[i] = 255
			}
			if f, err := os.Create(filepath.Join(d, strings.NewReplacer("/", "_", " ", "_").Replace(r.key)+".png")); err == nil {
				png.Encode(f, img)
				f.Close()
			}
		}
	}
	return
}

// sweepPlay plays a game blindly for a while, in turbo, as a child poking
// at it would, so that the sweep sees more than its menus.
func sweepPlay(s *emu.Session, key string, d time.Duration, shotEvery float64) {
	h := fnv.New64a()
	h.Write([]byte(key))
	seed := h.Sum64()
	rnd := func(n int) int { // xorshift: the same presses every run
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		return int(seed % uint64(n))
	}
	press := func(name string) bool {
		if s.IsDidj() {
			s.DidjButton(name, true)
			time.Sleep(60 * time.Millisecond)
			s.DidjButton(name, false)
			return true
		}
		if s.ExplorerButton(name, true) {
			time.Sleep(60 * time.Millisecond)
			s.ExplorerButton(name, false)
			return true
		}
		return false
	}
	buttons := []string{"A", "A", "A", "A", "Left", "Right", "Up", "Down", "Right", "Up"}
	shotDir := os.Getenv("HOPPER_SWEEP_SHOTS")
	s.SetTurbo(true)
	defer s.SetTurbo(false)
	// a fixed way into a game first (the Didj's menus), at a calm pace
	if keys := os.Getenv("HOPPER_SWEEP_KEYS"); keys != "" {
		for _, k := range strings.Split(keys, ",") {
			press(strings.TrimSpace(k))
			time.Sleep(1500 * time.Millisecond)
		}
	}
	t0, nextShot, n := time.Now(), shotEvery, 0
	for time.Since(t0) < d && s.Crash() == "" && !s.PoweredOff() {
		// buttons where there are any, and taps too (Explorer games on the
		// LeapPad2 take both)
		if rnd(3) == 0 || !press(buttons[rnd(len(buttons))]) {
			w, h := s.NativeSize()
			// away from the edges, where games keep their way out
			x := w*3/20 + rnd(w*7/10)
			y := h/4 + rnd(h*13/20)
			s.Touch(x, y, true)
			time.Sleep(40 * time.Millisecond)
			s.Touch(x, y, false)
		}
		time.Sleep(250 * time.Millisecond)
		if shotEvery > 0 && shotDir != "" && time.Since(t0).Seconds() >= nextShot {
			nextShot += shotEvery
			n++
			if pix, w, h, _, _ := s.Frame(); len(pix) >= w*h*4 && w*h > 0 {
				img := image.NewRGBA(image.Rect(0, 0, w, h))
				copy(img.Pix, pix[:w*h*4])
				for i := 3; i < len(img.Pix); i += 4 {
					img.Pix[i] = 255
				}
				name := strings.NewReplacer("/", "_", " ", "_").Replace(key) + fmt.Sprintf("_p%02d.png", n)
				if f, err := os.Create(filepath.Join(shotDir, name)); err == nil {
					png.Encode(f, img)
					f.Close()
				}
			}
		}
	}
}

// soundFaults measures interleaved 16-bit stereo.
func soundFaults(pcm []int16) (peak int, rmsDB float64, clipped, clicks, gapMs int) {
	var sum float64
	started, run, longest := false, 0, 0
	for i, v := range pcm {
		x := int(v)
		if x < 0 {
			x = -x
		}
		peak = max(peak, x)
		sum += float64(v) * float64(v)
		if x >= 32767 {
			clipped++
		}
		if i >= 4 && i+4 < len(pcm) {
			j := int(pcm[i]) - int(pcm[i-2])
			if j > 16384 || j < -16384 {
				// a click stands out from both sides
				if abs(int(pcm[i-4])-int(pcm[i-2])) < 4096 && abs(int(pcm[i+2])-int(pcm[i])) < 4096 {
					clicks++
				}
			}
		}
		if i&1 == 0 { // left channel: silence runs
			if v == 0 && pcm[i+1] == 0 {
				run++
			} else {
				if started {
					longest = max(longest, run)
				}
				started, run = true, 0
			}
		}
	}
	if len(pcm) > 0 {
		rmsDB = 20 * math.Log10(math.Sqrt(sum/float64(len(pcm)))/32768+1e-9)
	}
	return peak, rmsDB, clipped, clicks, longest * 1000 / emu.AudioRate
}

func envFloat(name string, def float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(name), 64); err == nil {
		return v
	}
	return def
}

// copyTree copies the folder from into to.
func copyTree(from, to string) error {
	return filepath.Walk(from, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		if fi.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if !fi.Mode().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o644)
	})
}

func writeWAV(path string, pcm []int16) {
	b := make([]byte, 44+2*len(pcm))
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*len(pcm)))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 2)
	binary.LittleEndian.PutUint32(b[24:], emu.AudioRate)
	binary.LittleEndian.PutUint32(b[28:], emu.AudioRate*4)
	binary.LittleEndian.PutUint16(b[32:], 4)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*len(pcm)))
	for i, v := range pcm {
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(v))
	}
	os.WriteFile(path, b, 0o644)
}
