package emu

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/systems/spg2xx"
)

// Plug & Play TV games: JAKKS Pacific's joystick games, each a whole
// console in the controller. The SPG2xx ones run on the ClickStart's chip
// core with the JAKKS board's wiring, behind the same session the
// ClickStart uses (save states and rewind included), without its mouse
// pointer or keyboard.

// The controller, as the games read it on port A (pressed = 1). The
// directions are the same on every game; the buttons are wired one of two
// ways: the digital joysticks (Batman, Fantastic Four, most) and the
// analog-stick controllers (the Star Wars games), told apart by whether
// the game reads the stick (spg2xx.Machine.AnalogPad).
const (
	pnpRight = 1 << 12
	pnpLeft  = 1 << 13
	pnpDown  = 1 << 14
	pnpUp    = 1 << 15
)

var (
	pnpDigital = map[string]uint16{"a": 1 << 11, "b": 1 << 9, "c": 1 << 10, "menu": 1 << 8}
	pnpAnalog  = map[string]uint16{"a": 1 << 10, "b": 1 << 11, "c": 1 << 9, "menu": 1 << 5}
)

// StartPlugNPlay starts the game in the ROM file at path; memFile keeps its
// save memory.
func StartPlugNPlay(path, memFile string) (*Session, error) {
	rom, err := loadWords(path)
	if err != nil {
		return nil, err
	}
	m := spg2xx.NewJAKKS(rom)
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: spg2xx.ScreenW, nativeH: spg2xx.ScreenH}
	s.cs = &clickCore{m: m, pix: make([]byte, spg2xx.ScreenW*spg2xx.ScreenH*4), wantX: -1, started: time.Now(),
		memFile: memFile, store: &s.store, pnp: true}
	s.cartName = filepath.Base(path)
	if memFile != "" {
		if b, err := os.ReadFile(memFile); err == nil && len(b) == 1024 {
			m.SetEEPROM(b)
		}
	}
	m.AudioOut = func(pcm []int16) {
		b := s.cs.pcm[:0]
		for _, v := range pcm {
			b = append(b, byte(v), byte(v>>8))
		}
		s.cs.pcm = b
		s.audioIn(b)
	}
	go s.clickLoop()
	return s, nil
}

// IsPlugNPlay reports whether this session is a Plug & Play TV game.
func (s *Session) IsPlugNPlay() bool { return s.cs != nil && s.cs.pnp }

// PlugNPlayButton presses or releases a controller input: "up", "down",
// "left", "right", "a", "b", "c" or "menu".
func (s *Session) PlugNPlayButton(name string, down bool) {
	if !s.IsPlugNPlay() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.cs.m
	bit := map[string]uint16{"up": pnpUp, "down": pnpDown, "left": pnpLeft, "right": pnpRight}[name]
	if bit == 0 {
		btns := pnpDigital
		if m.AnalogPad() {
			btns = pnpAnalog
		}
		if bit = btns[name]; bit == 0 {
			return
		}
	}
	if down {
		m.PortIn[0] |= bit
	} else {
		m.PortIn[0] &^= bit
	}
}

// PlugNPlayGameOK reports whether the file at path looks like a Plug & Play
// game ROM Hopper can run: a ROM image of 1 to 8 MB.
func PlugNPlayGameOK(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bin", ".u1", ".u2", ".u3", ".u4", ".u5":
	default:
		return false
	}
	return fi.Size() >= 1<<20 && fi.Size() <= 8<<20
}
