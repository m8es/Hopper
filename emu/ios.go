package emu

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"leapemu/core/arm"
	"leapemu/systems/ios"
)

// iOS apps (32-bit, armv7) run behind the same Session as the consoles. No
// firmware is involved: Hopper supplies the parts of iOS the apps call on
// itself (systems/ios). Each app is an .ipa in Cartridges\iOS; what an app
// saves goes to Storage\iOS\<bundle ID>.

type iosCore struct {
	m      *ios.Machine
	app    *ios.App
	droid  *ios.AndroidApp // a Smart Cycle game (smartcycle.go) instead of an iOS app
	lf     bool            // the Android app is a LeapFrog tablet app (leapfrogapps.go)
	lfKeys struct {
		mu sync.Mutex
		q  []lfKey
	}
	bike *bikeKeys
	bikeSeat
	touchDown bool
	pix       []byte
	w, h      int
	picGen    uint64
	frames    uint64
	hash      uint64
	// smooth: pictures held back before they are shown (SmoothFrames);
	// ring: the latest, each with when it is due on the screen
	smooth int
	ring   [4]heldFrame
	held   uint64 // pictures put in ring
	shown  uint64 // the one iosFrame last showed, +1
	disp   dispStats
}

// heldFrame is a picture held back to be shown at due (iosFrame).
type heldFrame struct {
	pix  []byte
	w, h int
	due  time.Time
	seq  uint64 // its number, +1
	// in step with the monitor (VsyncLock): the refresh it is due at
	dueTick uint64
	locked  bool
}

// SmoothFrames is how many pictures a Smart Cycle game is kept ahead of
// the screen (0, 1 or 2; HOPPER_SMOOTH overrides it). With them, every
// frame stands for a sixtieth of a second of the game, the game runs that
// many frames ahead, and each picture is shown that many frames later on
// an even beat: a frame that takes up to that much longer than its
// sixtieth is caught up before it is due, and none is dropped. It costs as
// much more delay between the controls and the screen (17 ms a frame).
var SmoothFrames = "0"

func smoothFrames() int {
	v := SmoothFrames
	if e := os.Getenv("HOPPER_SMOOTH"); e != "" {
		v = e
	}
	n, _ := strconv.Atoi(v)
	return max(0, min(n, 2))
}

// IOSApp describes an .ipa for the library.
type IOSApp struct {
	Title, Version, BundleID string
	Status                   string // Playable, In progress, Not working, Not on the list
	Playable                 bool   // worth starting
	Notes                    string
	Icon                     []byte // PNG, possibly Apple's CgBI form (decoded by IOSIcon)
	Encrypted                bool
}

// IOSAppInfo reads an .ipa's name, version and icon, and looks it up on the
// compatibility list.
func IOSAppInfo(path string) (IOSApp, error) {
	a, err := ios.OpenIPA(path)
	if err != nil {
		return IOSApp{}, err
	}
	defer a.Close()
	info := IOSApp{Title: a.Name, Version: a.Version, BundleID: a.BundleID}
	if e, ok := ios.Lookup(a.BundleID); ok {
		info.Status, info.Notes = e.Status.String(), e.Notes
		info.Playable = e.Status >= ios.InProgress
		if e.Name != "" {
			info.Title = e.Name
		}
	} else {
		info.Status, info.Notes = ios.Unknown.String(), "Not tried with Hopper yet; it may stop early."
		info.Playable = true
	}
	if enc, err := a.Encrypted(); err == nil && enc {
		info.Encrypted, info.Playable = true, false
		info.Status, info.Notes = "Encrypted", "This copy is still encrypted by the App Store; only decrypted apps can run."
	}
	if png := a.Icon(); png != nil {
		info.Icon = ios.NormalPNG(png)
	}
	return info, nil
}

// StartIOS starts the app in the .ipa at path; storageDir holds what apps
// save, one folder per app.
func StartIOS(path, storageDir string) (*Session, error) {
	a, err := ios.OpenIPA(path)
	if err != nil {
		if errors.Is(err, zip.ErrFormat) {
			return nil, fmt.Errorf("%s is not an iOS app: an .ipa file is a zip archive, and this file is not one (it may be damaged or only partly downloaded)", filepath.Base(path))
		}
		return nil, fmt.Errorf("%s is not an iOS app Hopper can read (%v)", filepath.Base(path), err)
	}
	if enc, err := a.Encrypted(); err == nil && enc {
		a.Close()
		return nil, errors.New("this app is still encrypted by the App Store; only decrypted copies can run")
	}
	m, err := ios.NewMachine(a)
	if err != nil {
		a.Close()
		return nil, err
	}
	dir := filepath.Join(storageDir, safeName(a.BundleID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.Close()
		return nil, err
	}
	m.StorageDir = dir
	m.Lenient = true // keep going past what isn't there yet
	// as for the Smart Cycle games: the app's processor code translated to
	// the PC's (HOPPER_JIT=0 keeps the interpreter), and an OpenGL ES 2
	// app (the Unity books) drawn by the graphics card (HOPPER_GPU=0 keeps
	// Hopper's own drawing; hopper-gpu.log says what came of it)
	if os.Getenv("HOPPER_JIT") != "0" {
		arm.JITKeepDenormals(os.Getenv("HOPPER_DENORMALS") == "1")
		m.CPU.EnableJIT()
	}
	if os.Getenv("HOPPER_GPU") != "0" {
		m.UseGPU = true
		m.GPULog = gpuLogger("iOS app")
		// the card's finished shader programs are kept for the next run
		ios.ShaderCacheDir = filepath.Join(dir, "ShaderCache")
	}
	c := &iosCore{m: m, app: a}
	w, h := m.UprightSize()
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: w, nativeH: h}
	s.io = c
	s.cartName = filepath.Base(path)
	go s.iosLoop()
	return s, nil
}

func safeName(s string) string {
	if s == "" {
		return "app"
	}
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r < 32 {
			return '_'
		}
		return r
	}, s)
}

// DefaultCores is how many processors a Smart Cycle game gets ("4": its
// helper threads run on three beside the main thread's; up to "8", and
// never more than the PC has but one); HOPPER_CORES overrides it. On the
// owner's PC, Barbie's ride took 15.3 ms a frame with 2, 14.0 with 3 and
// 12.1 with 4.
var DefaultCores = "4"

// helperAfter is how many frames a Smart Cycle game runs on one processor
// before the others start (see iosLoop). Started with the game, about one
// quick start in fifteen stopped in Mono's start-up ("oti"); started at
// frame 10 or later none did (Barbie: 0 of 60 at 10, 0 of 30 at 60;
// SpongeBob, Tech City, Hot Wheels, Blaze: 0 of 12 each at 60). 600 kept
// them off through the first loading screens.
const helperAfter = 60

func (s *Session) iosLoop() {
	defer close(s.done)
	// the graphics card's context belongs to this goroutine's thread
	// (AndroidStart locks it there): it ends here too
	defer s.guard(func() { s.io.m.StopGPU() })
	defer s.guard(func() { s.io.m.StopHelperCore() })
	const frame = time.Second / 60
	next := time.Now()
	winStart, winFrames := time.Now(), 0
	started := false
	helpers, steps := 0, 0  // helper processors still to start, frames run
	var lastStart time.Time // when the previous frame began
	// in step with the monitor (vsyncStep): refreshes a frame lasts, the
	// time that is, and the refresh the next frame begins at
	lockN, lockDt, nextTick := 0, time.Duration(0), uint64(0)
	var gameTime time.Duration // the games' time this second, for the speed
	beat := new(atomic.Int64)
	beat.Store(time.Now().UnixNano())
	go hangWatch(s.stop, beat, s.io.m)
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		iterAt := time.Now()
		due := next // when this frame was meant to start
		startTick := nextTick
		beat.Store(iterAt.UnixNano())
		s.mu.Lock()
		paused, turbo := s.paused, s.turbo
		c := s.io
		if !paused && !s.off {
			m := c.m
			ok := s.guard(func() {
				if !started {
					started = true
					if c.lf {
						if err := m.LeapFrogStart(); err != nil && m.Halt == "" {
							m.Halt = err.Error()
						}
					} else if c.droid != nil {
						cores, _ := strconv.Atoi(DefaultCores)
						if v, err := strconv.Atoi(os.Getenv("HOPPER_CORES")); err == nil && v >= 1 && v <= 8 {
							cores = v
						}
						// one of the PC's processors kept for the rest of
						// Hopper (drawing, sound, the window)
						cores = max(1, min(cores, runtime.NumCPU()-1))
						if cores > 2 {
							// Unity makes a job worker for each processor
							// it is told of but one
							m.AndroidCPUs = cores
						}
						if err := m.AndroidStart(); err != nil && m.Halt == "" {
							m.Halt = err.Error()
						}
						// Unity's helper threads on processors of their
						// own, once the game is past its first second:
						// started at once, about one start in fifteen of the test runs
						// stopped on an assertion in Mono's start-up
						// (generic-sharing.c, 'oti'), which never happened
						// with it started later
						helpers = cores - 1
						c.smooth = smoothFrames()
						c.openSeat()
					} else {
						m.Start()
					}
				}
				// a frame stands for the real time since the last one, so
				// on a PC too slow for 60 frames a second the app's clock
				// and sound still keep real time (with fewer frames)
				dt := frame
				if !lastStart.IsZero() && !turbo && s.slowBy() == 1 {
					dt = iterAt.Sub(lastStart)
					if c.smooth > 0 && iterAt.Sub(due) < time.Duration(c.smooth)*frame {
						// held pictures: a frame is a sixtieth of the
						// game, the time lost to a slow one made up by
						// running the next sooner
						dt = frame
					}
				}
				if lockN > 0 {
					dt = lockDt // exactly the refreshes it will be on the screen
					gameTime += dt
				}
				lastStart = iterAt
				if c.lf {
					c.lfTakeKeys()
					m.LeapFrogStep(dt)
				} else if c.droid != nil {
					if steps++; helpers > 0 && steps >= helperAfter && m.Halt == "" {
						m.StartHelperCores(helpers, m.CPU.JITStats() != "")
						helpers = 0
					}
					for _, k := range c.bike.takeKeys() {
						m.AndroidKey(k.code, k.down, k.kb)
					}
					m.AndroidBike(c.seated(c.bike.state(iterAt), dt))
					m.AndroidStepFor(dt)
				} else {
					m.SetTilt(s.tiltWant[0], s.tiltWant[1]) // the tablet's lean, for its accelerometer
					m.RunFrameFor(dt)
				}
			})
			if ok && m.Halt != "" && s.crash == "" && !s.off {
				// the app stopped: say so in the window (and, unless it
				// closed itself normally, on the Problems page)
				s.setOff(true)
				if strings.HasPrefix(m.Halt, "the app exited (0)") {
					s.offWhy, s.offFine = "The game closed itself. Start it again from Games.", true
				} else {
					s.offWhy = "The game stopped: it ran into something Hopper can't handle yet (" + m.Halt + ")."
				}
			}
			if ok && s.crash == "" {
				var pcm []byte
				s.guard(func() { pcm = m.TakeAudio() })
				if len(pcm) > 0 && !turbo {
					s.audioIn(pcm)
				}
				s.fmu.Lock()
				s.guard(func() {
					if c.droid != nil {
						c.pix, c.w, c.h, _ = m.AndroidFrame(c.pix)
					} else {
						c.pix, c.w, c.h = m.Screen(c.pix)
					}
				})
				s.nativeW, s.nativeH = c.w, c.h
				if (c.smooth > 0 || lockN > 0) && c.droid != nil {
					f := &c.ring[c.held%uint64(len(c.ring))]
					f.pix = append(f.pix[:0], c.pix...)
					f.w, f.h = c.w, c.h
					f.due = due.Add(time.Duration(c.smooth+1) * frame)
					f.locked = lockN > 0
					f.dueTick = startTick + uint64(lockN*(c.smooth+1))
					c.held++
					f.seq = c.held
				}
				c.frames++
				if picChange(c.pix, &c.hash) {
					c.picGen++
				}
				s.fmu.Unlock()
				s.frameDone()
				select {
				case s.frameCh <- struct{}{}:
				default:
				}
			}
		}
		s.mu.Unlock()
		s.pace.busy(time.Since(iterAt))
		if paused || s.off || s.crash != "" {
			lastStart = time.Time{}
			time.Sleep(20 * time.Millisecond)
			next = time.Now()
			winStart, winFrames = time.Now(), 0
			continue
		}
		winFrames++
		// in step with the monitor (Smart Cycle games, iOS and tablet
		// apps alike: their frames stand for the real time they take, so
		// a frame of lockN refreshes is that much of their time): the next
		// frame begins lockN refreshes after this one (at once if it is
		// behind; much further behind, it starts again from the present
		// refresh)
		if n, d := s.vsyncStep(); n > 0 && !turbo && s.slowBy() == 1 {
			cur := s.vb.tick.Load()
			if lockN == 0 || nextTick == 0 {
				nextTick = cur
			}
			nextTick += uint64(n)
			if cur > nextTick+uint64(n*(c.smooth+2)) {
				nextTick = cur + uint64(n)
			}
			lockN, lockDt = n, d
			if s.waitVblanks(nextTick) {
				next = time.Now()
				goto timed
			}
		}
		lockN, nextTick = 0, 0
		next = next.Add(frame * s.slowBy())
		if now := time.Now(); turbo {
			next = now
		} else if d := next.Sub(now); d > 0 {
			s.sleepUntil(next)
		} else if d < -200*time.Millisecond {
			next = now
		}
	timed:
		if el := time.Since(winStart); el >= time.Second {
			s.mu.Lock()
			if gameTime > 0 {
				s.setSpeed(float64(gameTime) / float64(el))
			} else {
				s.setSpeed(float64(winFrames) * float64(frame) / float64(el))
			}
			s.mu.Unlock()
			winStart, winFrames, gameTime = time.Now(), 0, 0
		}
	}
}

func (s *Session) iosFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.io
	if c.pix == nil {
		return nil, s.nativeW, s.nativeH, false, 0
	}
	if c.held > 0 {
		// held pictures: the newest that is due, or (none due yet) the
		// oldest held
		var pick, oldest, last *heldFrame
		now := time.Now()
		for i := range c.ring {
			f := &c.ring[i]
			if f.seq == 0 || f.seq+uint64(len(c.ring)) <= c.held {
				continue // empty, or written over
			}
			isDue := !f.due.After(now)
			if f.locked {
				isDue = f.dueTick <= s.vb.tick.Load()
			}
			if isDue && (pick == nil || f.seq > pick.seq) {
				pick = f
			}
			if oldest == nil || f.seq < oldest.seq {
				oldest = f
			}
			if f.seq == c.shown {
				last = f
			}
		}
		if pick == nil {
			pick = oldest
		}
		if last != nil && pick != nil && pick.seq < last.seq {
			pick = last // never back to an older picture than shown
		}
		if pick != nil {
			if pick.seq != c.shown {
				c.disp.newPicture(s.vb.tick.Load(), pick.locked)
				if len(s.frame) != len(pick.pix) {
					s.frame = make([]byte, len(pick.pix))
				}
				copy(s.frame, pick.pix)
				c.shown = pick.seq
			}
			return s.frame, pick.w, pick.h, true, c.shown<<1 | 1
		}
	}
	if len(s.frame) != len(c.pix) {
		s.frame = make([]byte, len(c.pix))
	}
	if s.fseq != c.picGen || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.picGen
		s.fgen = c.picGen<<1 | 1
	}
	return s.frame, c.w, c.h, true, s.fgen
}

func (s *Session) iosTouch(x, y int, down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.io.m.Halt != "" {
		return
	}
	c := s.io
	if c.droid != nil {
		// Android's touches: down, then moves while held, then up
		act := 2 // ACTION_MOVE
		switch {
		case down && !c.touchDown:
			act = 0
		case !down && c.touchDown:
			act = 1
		case !down:
			return
		}
		c.touchDown = down
		if c.lf {
			kind := map[int]int{0: 0, 1: 2, 2: 1}[act] // down, up, move as LeapFrogTouch names them
			s.guard(func() { c.m.LeapFrogTouch(kind, float64(x), float64(y)) })
			return
		}
		s.guard(func() { c.m.AndroidTouch(act, float32(x), float32(y)) })
		return
	}
	s.guard(func() { s.io.m.TouchUpright(float32(x), float32(y), down) })
}

func (s *Session) iosStop() {
	close(s.stop)
	<-s.done
	if s.io.droid != nil {
		s.io.droid.Close()
	} else {
		s.io.app.Close()
	}
	s.guard(s.io.m.StopRaster)
	s.io.m.CPU.Release()
}

func (s *Session) iosUptime() time.Duration { return time.Duration(s.io.frames) * time.Second / 60 }

// IsApp reports whether this session is one app and nothing around it: an iOS
// app, a Smart Cycle game or a LeapFrog tablet app.
func (s *Session) IsApp() bool { return s.io != nil }

// IsIOS reports whether this session is running an iOS app.
func (s *Session) IsIOS() bool { return s.io != nil && s.io.droid == nil }

// IOSEditing reports whether the iOS app has a text field taking typed
// characters (then the keyboard types instead of pressing buttons).
func (s *Session) IOSEditing() bool {
	if s.io == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.io.m.Editing()
}

// IOSType types a character into the iOS app's text field: 8 is
// Backspace and '\r' is Return.
func (s *Session) IOSType(r rune) {
	if s.io == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.io.m.Halt != "" {
		return
	}
	s.guard(func() { s.io.m.TypeText(r) })
}

func init() {
	// the compatibility list goes under the iOS entry's notes
	for i := range Systems {
		if Systems[i].ID != "ios" {
			continue
		}
		var b strings.Builder
		b.WriteString(Systems[i].Dump)
		for _, e := range ios.Compat {
			b.WriteString("\n• " + e.Name + ": " + e.Status.String())
			if e.Notes != "" {
				b.WriteString(". " + e.Notes)
			}
		}
		Systems[i].Dump = b.String()
	}
}

// IOSSaveDir is the folder that holds an app's own files (its saves) under
// the iOS storage folder, or "" when the app can't be read.
func IOSSaveDir(storageDir, appPath string) string {
	a, err := ios.OpenIPA(appPath)
	if err != nil {
		return ""
	}
	defer a.Close()
	return filepath.Join(storageDir, safeName(a.BundleID))
}

// hangWatch writes hopper-hang.log (beside the program) with where every
// goroutine stands if the app's loop has not come round for 20 seconds:
// a frozen game can then be told apart from a slow one, and its cause
// found (once a run); after two minutes it stops the game with a reason.
func hangWatch(stop chan struct{}, beat *atomic.Int64, m *ios.Machine) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	logged := false
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		stuck := time.Since(time.Unix(0, beat.Load()))
		if stuck < 20*time.Second {
			continue
		}
		if !logged {
			logged = true
			if exe, err := os.Executable(); err == nil {
				buf := make([]byte, 8<<20)
				n := runtime.Stack(buf, true)
				head := time.Now().Format("2006-01-02 15:04:05") + " the app's loop has not come round for 20 s\r\n\r\n" + m.HangReport() + "\r\nevery goroutine:\r\n\r\n"
				os.WriteFile(filepath.Join(filepath.Dir(exe), "hopper-hang.log"), append([]byte(head), buf[:n]...), 0o644)
			}
		}
		// Even a slow PC loads a level in well under this: the game's code
		// is going round in a loop it will not leave (a null pointer a
		// phone would have stopped the app on, say). Stop it with a reason
		// rather than leave the picture frozen.
		if stuck >= hangGiveUp {
			m.GiveUp("the game's code went round in a loop for two minutes without finishing a picture; hopper-hang.log next to Hopper says where")
			return
		}
	}
}

// hangGiveUp is how long the app's loop may go without coming round
// before the hang watcher stops the game.
var hangGiveUp = 2 * time.Minute
