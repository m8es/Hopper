package emu

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/systems/spg2xx"
)

// The Telestory: JAKKS Pacific's TV book reader. Each book cartridge holds
// all the software, so there is no firmware; it runs on the ClickStart's
// SPG2xx core behind the same session. Its narration is coded speech the
// core does not decode yet, so books are silent.

// TelestoryBookOK reports whether path looks like a Telestory book: a .bin
// of 1 to 8 MB, or a .zip holding one.
func TelestoryBookOK(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bin":
		return fi.Size() >= 1<<20 && fi.Size() <= 8<<20
	case ".zip":
		return fi.Size() < 8<<20
	}
	return false
}

// StartTelestory starts the book in the file at path.
func StartTelestory(path string) (*Session, error) {
	rom, err := loadWords(path)
	if err != nil {
		return nil, err
	}
	m := spg2xx.NewTelestory(rom)
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: spg2xx.ScreenW, nativeH: spg2xx.ScreenH}
	s.cs = &clickCore{m: m, pix: make([]byte, spg2xx.ScreenW*spg2xx.ScreenH*4), wantX: -1, started: time.Now(),
		store: &s.store, pnp: true, vs: true}
	s.cartName = filepath.Base(path)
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

// IsTelestory reports whether this session is a Telestory.
func (s *Session) IsTelestory() bool { return s.cs != nil && s.cs.m.IsTelestory() }

var teleButtons = map[string]uint16{"menu": spg2xx.TeleMenu, "read": spg2xx.TeleRead, "red": spg2xx.TeleRed,
	"blue": spg2xx.TeleBlue, "yellow": spg2xx.TeleYellow, "green": spg2xx.TeleGreen,
	"next": spg2xx.TeleNext, "prev": spg2xx.TelePrev}

// TelestoryButton presses or releases "menu", "read", "red", "blue",
// "yellow", "green", "next" or "prev".
func (s *Session) TelestoryButton(name string, down bool) {
	if !s.IsTelestory() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	bit := teleButtons[name]
	if down {
		s.cs.m.PortIn[0] |= bit
	} else {
		s.cs.m.PortIn[0] &^= bit
	}
}
