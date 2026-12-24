package emu

import (
	"errors"
	"fmt"
	"leapemu/core/arm"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"leapemu/systems/ios"
)

// The Fisher-Price Think & Learn Smart Cycle (2015): an exercise bike for
// children that drives Android tablet games over Bluetooth. Each game is
// a Unity app (.apk with its .obb, or an .xapk holding both) in
// Cartridges\SmartCycle; it runs on the iOS runner's machine (systems/ios
// holds the Android side), and the bike is the keyboard or a controller.

// SmartCycleGame describes a game file for the library.
type SmartCycleGame struct {
	Title, Version, Package string
	Icon                    []byte // PNG
	Playable                bool
	Status                  string
}

// smartCycleTitles names the games by package (their own names are
// resources the library doesn't read).
var smartCycleTitles = map[string]string{
	"com.fisherprice.smartcycletechcityGoogle":     "Smart Cycle Tech City",
	"com.fisherprice.smartcyclespongebobGoogle":    "SpongeBob SquarePants",
	"com.fisherprice.smartcyclehotwheelsGoogle":    "Hot Wheels",
	"com.fisherprice.smartcyclebarbieGoogle":       "Barbie Dreamtopia",
	"com.fisherprice.smartcycleblazeGoogle":        "Blaze and the Monster Machines",
	"com.fisherprice.smartcyclebarbiedreamtopia":   "Barbie Dreamtopia",
	"com.fisherprice.smartcycleblazeandthemonster": "Blaze and the Monster Machines",
}

// SmartCycleGameInfo reads a game file's name, version and icon.
func SmartCycleGameInfo(path string) (SmartCycleGame, error) {
	a, err := ios.OpenAndroidApp(path)
	if err != nil {
		return SmartCycleGame{}, err
	}
	defer a.Close()
	g := SmartCycleGame{Title: a.Name, Version: a.Version, Package: a.Package, Playable: true, Status: "In progress"}
	if t := smartCycleTitles[a.Package]; t != "" {
		g.Title = t
	} else if g.Title == a.Package {
		g.Title = prettyPackage(a.Package)
	}
	g.Icon = a.Icon()
	if !a.HasUnity() {
		g.Playable, g.Status = false, "Not a Unity game"
	} else if a.MissingOBB() {
		g.Playable, g.Status = false, "Needs its .obb file"
	}
	return g, nil
}

// prettyPackage makes a readable name of a package name.
func prettyPackage(p string) string {
	n := p[strings.LastIndexByte(p, '.')+1:]
	n = strings.TrimSuffix(strings.TrimSuffix(n, "Google"), "Amazon")
	n = strings.TrimPrefix(n, "smartcycle")
	if n == "" {
		return p
	}
	return "Smart Cycle " + strings.ToUpper(n[:1]) + n[1:]
}

// StartSmartCycle starts a Smart Cycle game; storageDir holds what games
// save, one folder per game.
func StartSmartCycle(path, storageDir string) (*Session, error) {
	a, err := ios.OpenAndroidApp(path)
	if err != nil {
		return nil, fmt.Errorf("%s is not an Android game Hopper can read (%v)", filepath.Base(path), err)
	}
	if !a.HasUnity() {
		a.Close()
		return nil, errors.New("this app is not a Unity game; only the Smart Cycle's Unity games run")
	}
	if a.MissingOBB() {
		a.Close()
		return nil, fmt.Errorf("this is only the game's .apk: most of %s's files come in a separate file, %s, which was not found. Use the .xapk download (it has both), or put the .obb in the same folder as the .apk", filepath.Base(path), a.OBBName())
	}
	dir := filepath.Join(storageDir, safeName(a.Package))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.Close()
		return nil, err
	}
	m, err := ios.NewAndroidMachine(a, dir)
	if err != nil {
		a.Close()
		return nil, err
	}
	m.Lenient = true
	// The games were made for tablets and for Fire TV; as a TV box their
	// menus all work with a remote (the keyboard or a controller here),
	// where on a tablet some need a finger on the button.
	m.AndroidTV = true
	// The games are drawn by the PC's graphics card when it can be used
	// (HOPPER_GPU=0 keeps Hopper's own drawing); what came of it is
	// written to hopper-gpu.log beside the program.
	// The game's processor code is translated to the PC's own where the
	// PC can (HOPPER_JIT=0 keeps the interpreter alone).
	// (HOPPER_DENORMALS=1: numbers too small to be normal are worked out
	// exactly, as the console's processor does, at a quarter less speed.)
	if os.Getenv("HOPPER_JIT") != "0" {
		arm.JITKeepDenormals(os.Getenv("HOPPER_DENORMALS") == "1")
		m.CPU.EnableJIT()
	}
	if os.Getenv("HOPPER_GPU") != "0" {
		m.UseGPU = true
		m.GPULog = gpuLogger("Smart Cycle game")
		// the card's finished shader programs are kept for the next run
		ios.ShaderCacheDir = filepath.Join(dir, "ShaderCache")
		// the game's own errors (Unity's E/ and F/ lines), each once
		gl, seen := m.GPULog, map[string]bool{}
		var mu sync.Mutex
		m.Log = func(format string, args ...any) {
			if strings.HasPrefix(format, "ios: before the abort") || strings.HasPrefix(format, "ios: abort") || strings.HasPrefix(format, "ios:   on its stack") {
				gl(strings.TrimPrefix(fmt.Sprintf(format, args...), "ios: ")) // why it stopped
				return
			}
			if !strings.HasPrefix(format, "android: ") || len(args) == 0 || args[0] != "E" && args[0] != "F" {
				return
			}
			line := fmt.Sprintf(format, args...)
			mu.Lock()
			defer mu.Unlock()
			if seen[line] || len(seen) >= 40 {
				return
			}
			seen[line] = true
			gl("game: " + strings.TrimPrefix(line, "android: "))
		}
	}
	c := &iosCore{m: m, droid: a, bike: &bikeKeys{}}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: 960, nativeH: 600}
	s.io = c
	s.cartName = filepath.Base(path)
	go s.iosLoop()
	return s, nil
}

// bikeKeys is the bike as the player holds it: which controls are down.
type bikeKeys struct {
	pedal, back, fast bool
	steerL, steerR    bool
	joy               [4]bool // up, right, down, left
	left, right, nav  bool
	// pressed since the bike's state was last taken: a key pressed and let
	// go between two frames still counts, for a frame
	tapLeft, tapRight, tapNav bool
	tapJoy                    [4]bool
	// a controller's triggers and stick, as a racing game reads them:
	// how far the right trigger (pedal) and left trigger (pedal
	// backwards) are pressed, 0 to 1, and the stick's lean, -1 to 1
	throttle, reverse, lean float64
	speed, steer            float64 // eased towards what the keys ask
	lastEase                time.Time
	// keys for the menus (the joystick, its button, Back), handed to the
	// app at the next frame
	keyQ []bikeKey
	// mu guards all this: the window and controller threads change it
	// without waiting for the session (a frame holds that for its whole
	// length, and the controller thread waiting on it held up the window's
	// drawing, a stutter while playing on a controller)
	mu sync.Mutex
}

type bikeKey struct {
	code     int
	down, kb bool
}

// takeKeys hands over the menu keys pressed since the last frame.
func (k *bikeKeys) takeKeys() []bikeKey {
	k.mu.Lock()
	defer k.mu.Unlock()
	q := k.keyQ
	k.keyQ = nil
	return q
}

// state eases the pedalling and the handlebar towards the keys (a real
// bike speeds up and turns over a moment) and gives the bike's state.
func (k *bikeKeys) state(now time.Time) ios.Bike {
	k.mu.Lock()
	defer k.mu.Unlock()
	dt := 1.0 / 60
	if !k.lastEase.IsZero() {
		dt = min(now.Sub(k.lastEase).Seconds(), 0.1)
	}
	k.lastEase = now
	target := 0.0
	switch {
	case k.pedal && k.fast:
		target = 30
	case k.pedal:
		target = 20
	case k.back:
		target = -15
	case k.throttle > 0:
		target = 30 * k.throttle // a light press pedals gently, a full one as hard as Shift
	case k.reverse > 0:
		target = -15 * k.reverse
	}
	// about a second to reach speed, less to stop
	rate := 25.0
	if target == 0 {
		rate = 40
	}
	k.speed = approach(k.speed, target, rate*dt)
	steerT := 0.0
	if k.steerL {
		steerT -= 4
	}
	if k.steerR {
		steerT += 4
	}
	if k.lean != 0 {
		steerT = 4 * k.lean // the stick turns the handlebar as far as it leans
	}
	k.steer = approach(k.steer, steerT, 16*dt)
	b := ios.Bike{Pedal: int(k.speed), Steer: int(k.steer + 0.5*sign(k.steer)), Left: k.left || k.tapLeft, Right: k.right || k.tapRight, Nav: k.nav || k.tapNav}
	up, rt, dn, lf := k.joy[0] || k.tapJoy[0], k.joy[1] || k.tapJoy[1], k.joy[2] || k.tapJoy[2], k.joy[3] || k.tapJoy[3]
	k.tapLeft, k.tapRight, k.tapNav, k.tapJoy = false, false, false, [4]bool{}
	switch {
	case up && lf:
		b.Joy = "UP_LEFT"
	case up && rt:
		b.Joy = "UP_RIGHT"
	case dn && lf:
		b.Joy = "DOWN_LEFT"
	case dn && rt:
		b.Joy = "DOWN_RIGHT"
	case up:
		b.Joy = "UP"
	case dn:
		b.Joy = "DOWN"
	case lf:
		b.Joy = "LEFT"
	case rt:
		b.Joy = "RIGHT"
	}
	return b
}

func approach(v, t, d float64) float64 {
	if v < t {
		return min(v+d, t)
	}
	return max(v-d, t)
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// IsSmartCycle reports whether this session is running a Smart Cycle game.
func (s *Session) IsSmartCycle() bool { return s.io != nil && s.io.droid != nil && !s.io.lf }

// SmartCycleButton presses or releases one of the bike's controls:
// "pedal", "back" (pedal backwards), "fast" (pedal hard), "steerleft",
// "steerright", the joystick "up", "down", "left" and "right", "ok" (the
// joystick's button, also the menus' Select), "cancel" (the menus' Back)
// and the handlebar buttons "hleft" and "hright".
func (s *Session) SmartCycleButton(name string, down bool) {
	if !s.IsSmartCycle() {
		return
	}
	k := s.io.bike
	k.mu.Lock()
	defer k.mu.Unlock()
	// the menus' remote: the joystick is its D-pad and its button A;
	// "cancel" is the tablet's (or the TV remote's) Back key, which the
	// games' own Unity screens take as Escape: back one screen (a gamepad's
	// B reaches them only when Android turns an unused B into Back)
	if code := map[string]int{"up": 19, "down": 20, "left": 21, "right": 22, "ok": 96}[name]; code != 0 {
		k.keyQ = append(k.keyQ, bikeKey{code, down, true})
	}
	if name == "cancel" {
		k.keyQ = append(k.keyQ, bikeKey{4, down, false}) // KEYCODE_BACK
	}
	switch name {
	case "pedal":
		k.pedal = down
	case "back":
		k.back = down
	case "fast":
		k.fast = down
	case "steerleft":
		k.steerL = down
	case "steerright":
		k.steerR = down
	case "up":
		k.joy[0] = down
		k.tapJoy[0] = k.tapJoy[0] || down
	case "right":
		k.joy[1] = down
		k.tapJoy[1] = k.tapJoy[1] || down
	case "down":
		k.joy[2] = down
		k.tapJoy[2] = k.tapJoy[2] || down
	case "left":
		k.joy[3] = down
		k.tapJoy[3] = k.tapJoy[3] || down
	case "ok":
		k.nav = down
		k.tapNav = k.tapNav || down
	case "hleft":
		k.left = down
		k.tapLeft = k.tapLeft || down
	case "hright":
		k.right = down
		k.tapRight = k.tapRight || down
	}
}

// SmartCycleAnalog takes a controller's triggers and left stick:
// throttle and reverse (the right and left triggers) from 0 to 1, lean
// from -1 (left) to 1 (right). Small values count as none.
func (s *Session) SmartCycleAnalog(throttle, reverse, lean float64) {
	if !s.IsSmartCycle() {
		return
	}
	dead := func(v, d float64) float64 {
		switch {
		case v > d:
			return min((v-d)/(1-d), 1)
		case v < -d:
			return max((v+d)/(1-d), -1)
		}
		return 0
	}
	k := s.io.bike
	k.mu.Lock()
	k.throttle, k.reverse, k.lean = dead(throttle, 0.08), dead(reverse, 0.08), dead(lean, 0.15)
	k.mu.Unlock()
}

// SmartCycleSpeed is how fast the bike is being pedalled (for the play
// bar's display).
func (s *Session) SmartCycleSpeed() int {
	if !s.IsSmartCycle() {
		return 0
	}
	k := s.io.bike
	k.mu.Lock()
	defer k.mu.Unlock()
	return int(k.speed)
}

// SmartCycleSaveDir is the folder that holds a game's saves under the
// Smart Cycle storage folder, or "" when the game can't be read.
func SmartCycleSaveDir(storageDir, gamePath string) string {
	a, err := ios.OpenAndroidApp(gamePath)
	if err != nil {
		return ""
	}
	defer a.Close()
	return filepath.Join(storageDir, safeName(a.Package))
}

// gpuLogger writes the graphics card's messages to hopper-gpu.log beside
// the program, afresh for each game started.
func gpuLogger(what string) func(string) {
	exe, err := os.Executable()
	if err != nil {
		return func(string) {}
	}
	path := filepath.Join(filepath.Dir(exe), "hopper-gpu.log")
	// should the program die outright (a fault in the graphics driver,
	// say), what Go says about it goes to a file too
	if f, err := os.Create(filepath.Join(filepath.Dir(exe), "hopper-crash.log")); err == nil {
		debug.SetCrashOutput(f, debug.CrashOptions{})
	}
	// (starting and stopping a profile holds the whole program up for a
	// moment, a hitch every 20 seconds, so only when asked for)
	if os.Getenv("HOPPER_PROFILE") == "1" {
		ios.GPUProfile = filepath.Join(filepath.Dir(exe), "hopper-gpu.prof")
	}
	os.WriteFile(path, []byte(time.Now().Format("2006-01-02 15:04:05")+" "+what+" started\r\n"), 0o644)
	lines := 0
	return func(s string) {
		if lines++; lines > 2000 {
			return
		}
		if f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			f.WriteString(strings.ReplaceAll(s, "\n", "\r\n") + "\r\n")
			f.Close()
		}
	}
}
