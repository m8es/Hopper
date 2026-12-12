package emu

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/core/arm"
	"leapemu/systems/ios"
)

// LeapFrog's Android tablets (LeapPad Epic, Platinum, Ultra, Academy):
// their games and e-books are Android apps (.apk) built on LeapFrog's own
// engine. Each is an .apk in Cartridges\LeapFrogApps (or a folder inside
// it, such as Games and E-books); it runs on the iOS runner's machine
// (systems/ios holds the Android side and leapfrog.go the engine's side).

// LeapFrogApp describes an app file for the library.
type LeapFrogApp struct {
	Title, Version, Package string
	Kind                    string // "game", "ebook" or "other"
	Icon                    []byte // PNG
	Playable                bool
	Status                  string
}

// LeapFrogAppFileInfo reads an app file's name, kind and picture.
func LeapFrogAppFileInfo(path string) (LeapFrogApp, error) {
	info, err := ios.ReadLeapFrogAppInfo(path)
	if err != nil {
		return LeapFrogApp{}, err
	}
	g := LeapFrogApp{Title: info.Title, Version: info.Version, Package: info.Package, Kind: info.Kind, Icon: info.Icon,
		Playable: true, Status: "In progress"}
	switch {
	case strings.HasPrefix(info.Package, "com.vtech.innotab."):
		g.Status = "Game"
		if info.Kind == "ebook" {
			g.Status = "E-book"
		}
		if !info.Engine {
			g.Playable, g.Status = false, "Not a native app (not yet)"
		}
	case !strings.HasPrefix(info.Package, "com.leapfrog."):
		g.Playable, g.Status = false, "Not a LeapFrog app"
	case !info.Engine:
		g.Playable, g.Status = false, "Made with another engine (not yet)"
	case info.Kind == "ebook":
		g.Status = "E-book"
	case info.Kind == "game":
		g.Status = "Game"
	}
	return g, nil
}

// StartLeapFrogApp starts a LeapFrog tablet app; storageDir holds what the
// apps save (one folder per app, and the tablet's own LeapFrog folder).
func StartLeapFrogApp(path, storageDir string) (*Session, error) {
	a, err := ios.OpenAndroidApp(path)
	if err != nil {
		return nil, fmt.Errorf("%s is not an app Hopper can read (%v)", filepath.Base(path), err)
	}
	if !a.IsInnoTabApp() && (!a.IsLeapFrogApp() || !a.LeapFrogEngine()) {
		a.Close()
		return nil, errors.New("this app is not built on an engine Hopper runs yet")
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
	if os.Getenv("HOPPER_JIT") != "0" {
		arm.JITKeepDenormals(os.Getenv("HOPPER_DENORMALS") == "1")
		m.CPU.EnableJIT()
	}
	// Apps that draw with OpenGL ES 2 (VTech's InnoTab layer, Frima's
	// IceWave, LeapFrog's titles that ask for it) are drawn by the PC's
	// graphics card when it can be used; ES 1 apps keep Hopper's own
	// drawing. HOPPER_GPU=0 keeps Hopper's own for all.
	if os.Getenv("HOPPER_GPU") != "0" {
		m.UseGPU = true
		m.GPULog = gpuLogger("tablet app " + a.Package)
		// the card's finished shader programs are kept for the next run
		ios.ShaderCacheDir = filepath.Join(dir, "ShaderCache")
	}
	c := &iosCore{m: m, droid: a, lf: true, bike: &bikeKeys{}}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: 1024, nativeH: 600}
	s.io = c
	s.cartName = filepath.Base(path)
	go s.iosLoop()
	return s, nil
}

// IsLeapFrogApp reports whether this session is running a LeapFrog tablet
// app.
func (s *Session) IsLeapFrogApp() bool { return s.io != nil && s.io.lf }

// AppTurns is how many quarter turns clockwise the app asks its picture be
// given (an InnoTab title made for holding the tablet upright), 0 for none.
func (s *Session) AppTurns() int {
	if s.io == nil || !s.io.lf || s.io.m == nil {
		return 0
	}
	return s.io.m.AppTurns()
}

// lfButtons are the tablet's controls by name: the joystick's directions
// and A and B are bits of LeapFrog's button word (Brio's kButton...), the
// others buttons of their own.
var lfButtons = map[string]uint32{"up": 0x1, "down": 0x2, "right": 0x4, "left": 0x8, "a": 0x10, "b": 0x20}

// LeapFrogButton presses or lets go of one of the tablet's controls: "up",
// "down", "left", "right", "a", "b", "hint", "pause", "back" or "home"
// (Home closes the app, as on the tablet).
func (s *Session) LeapFrogButton(name string, down bool) {
	if !s.IsLeapFrogApp() {
		return
	}
	s.io.lfKeys.mu.Lock()
	s.io.lfKeys.q = append(s.io.lfKeys.q, lfKey{name, down})
	s.io.lfKeys.mu.Unlock()
}

// lfTakeKeys hands the controls pressed since the last frame to the app.
func (c *iosCore) lfTakeKeys() {
	c.lfKeys.mu.Lock()
	q := c.lfKeys.q
	c.lfKeys.q = nil
	c.lfKeys.mu.Unlock()
	for _, k := range q {
		if bit, ok := lfButtons[k.name]; ok {
			switch k.name {
			case "a", "b":
				c.m.LeapFrogButton(strings.ToUpper(k.name), k.down, 0)
			default:
				c.m.LeapFrogButton("Joystick", k.down, int(bit))
			}
			continue
		}
		switch k.name {
		case "hint":
			c.m.LeapFrogButton("Hint", k.down, 0)
		case "pause":
			c.m.LeapFrogButton("Pause", k.down, 0)
		case "back":
			c.m.LeapFrogButton("Back", k.down, 0)
		case "home":
			c.m.LeapFrogButton("Home", k.down, 0)
		}
	}
}

type lfKey struct {
	name string
	down bool
}
