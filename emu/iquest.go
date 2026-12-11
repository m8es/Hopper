package emu

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/systems/iquest"
)

// iquestCore is a running iQuest.
type iquestCore struct {
	m      *iquest.Machine
	pix    []byte
	picGen uint64
	frames uint64
	flash  string // where the storage flash is kept
	saved  time.Time
}

// IQuestFirmware finds the iQuest's system ROM (a 4 MB file) in dir.
func IQuestFirmware(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", errors.New("the folder " + dir + " does not exist yet: put the iQuest's system ROM (a 4 MB .bin file) in it")
	}
	for _, e := range ents {
		if fi, err := e.Info(); err == nil && !e.IsDir() && fi.Size() == 4<<20 {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", errors.New("no iQuest system ROM (a 4 MB .bin file) was found in " + dir)
}

// IQuestCartOK checks that a file looks like an iQuest cartridge dump: a
// .bin of 1 to 8 MB.
func IQuestCartOK(path string) bool {
	if !strings.EqualFold(filepath.Ext(path), ".bin") {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.Size() >= 1<<20 && fi.Size() <= 8<<20
}

// StartIQuest turns on an iQuest with the system ROM in fwDir, its storage
// flash kept in storeDir, and the cartridge at cart (or none).
func StartIQuest(fwDir, storeDir, cart string) (*Session, error) {
	p, err := IQuestFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	rom, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	c := &iquestCore{m: iquest.New(rom), saved: time.Now()}
	c.m.StartAt(iquest.AppMenu) // its own choice is the store demo, which only plays once
	if cart != "" {
		if c.m.Cart, err = os.ReadFile(cart); err != nil {
			return nil, err
		}
		c.m.Reset()
	}
	if storeDir != "" {
		os.MkdirAll(storeDir, 0o755)
		c.flash = filepath.Join(storeDir, "Flash.bin")
		if b, err := os.ReadFile(c.flash); err == nil && len(b) == len(c.m.Flash) {
			copy(c.m.Flash, b)
		}
	}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: iquest.ScreenW, nativeH: iquest.ScreenH}
	s.iq = c
	if cart != "" {
		s.cartName = filepath.Base(cart)
	}
	go s.iquestLoop()
	return s, nil
}

func (s *Session) iquestLoop() {
	defer close(s.done)
	const frame = time.Second / 60
	next := time.Now()
	winStart, winFrames := time.Now(), 0
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		iterAt := time.Now()
		s.mu.Lock()
		paused, turbo := s.paused, s.turbo
		c := s.iq
		if !paused && !s.off {
			if s.guard(c.m.RunFrame) {
				c.frames++
				if pcm := c.m.TakeAudio(); len(pcm) > 0 && !turbo {
					s.audioIn(pcm)
				}
				s.fmu.Lock()
				c.draw()
				s.fmu.Unlock()
				if c.m.FlashDirty && time.Since(c.saved) > 2*time.Second {
					c.saveFlash()
				}
				s.frameDone()
				select {
				case s.frameCh <- struct{}{}:
				default:
				}
			}
		}
		idle := paused || s.off || s.crash != ""
		s.mu.Unlock()
		s.pace.busy(time.Since(iterAt))
		if idle {
			time.Sleep(20 * time.Millisecond)
			next = time.Now()
			winStart, winFrames = time.Now(), 0
			continue
		}
		winFrames++
		next = next.Add(frame * s.slowBy())
		now := time.Now()
		if turbo {
			next = now
		} else if d := next.Sub(now); d > 0 {
			s.sleepUntil(next)
		} else if d < -200*time.Millisecond {
			next = now
		}
		if el := time.Since(winStart); el >= time.Second {
			s.mu.Lock()
			s.setSpeed(float64(winFrames) * float64(frame) / float64(el))
			s.mu.Unlock()
			winStart, winFrames = time.Now(), 0
		}
	}
}

// saveFlash writes the storage flash out when it has changed.
func (c *iquestCore) saveFlash() {
	c.saved = time.Now()
	if c.flash == "" || !c.m.FlashDirty {
		return
	}
	c.m.FlashDirty = false
	b := append([]byte(nil), c.m.Flash...)
	go writeStateFile(c.flash, func(f *os.File) error { _, err := f.Write(b); return err })
}

func (c *iquestCore) draw() {
	if len(c.pix) != iquest.ScreenW*iquest.ScreenH*4 {
		c.pix = make([]byte, iquest.ScreenW*iquest.ScreenH*4)
	}
	c.m.Screen(c.pix)
	c.picGen++
}

func (s *Session) iquestFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.iq
	w, h = iquest.ScreenW, iquest.ScreenH
	if c.pix == nil {
		return nil, w, h, false, 0
	}
	if len(s.frame) != len(c.pix) {
		s.frame = make([]byte, len(c.pix))
	}
	if s.fseq != c.picGen || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.picGen
		s.fgen = c.picGen<<1 | 1
	}
	return s.frame, w, h, true, s.fgen
}

func (s *Session) iquestStop() {
	close(s.stop)
	<-s.done
	s.mu.Lock()
	if c := s.iq; c.flash != "" && c.m.FlashDirty {
		c.m.FlashDirty = false
		writeStateFile(c.flash, func(f *os.File) error { _, err := f.Write(c.m.Flash); return err })
	}
	s.mu.Unlock()
}

func (s *Session) iquestUptime() time.Duration { return time.Duration(s.iq.frames) * time.Second / 60 }

// IsIQuest reports whether this session is an iQuest.
func (s *Session) IsIQuest() bool { return s.iq != nil }

// IQuestKey presses or lets go of an iQuest key: a character of
// iquest.Keys ('A'-'Z' upper case, '0'-'9', '.', ' ', '-', '+'), or "up",
// "down", "left", "right", "enter", "del", "a" (the matrix key the console
// calls a) or "menu". After the console has
// switched itself off, any key turns it on again.
func (s *Session) IQuestKey(name string, down bool) {
	if s.iq == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.iq.m
	if m.Off && down {
		m.Down = [6]byte{}
		m.Reset()
		return
	}
	if ch, ok := map[string]byte{"up": 'u', "down": 'd', "left": 'l', "right": 'r', "enter": '\n', "del": '\b', "a": 'a', "menu": 'm'}[name]; ok {
		m.SetKey(ch, down)
		return
	}
	if len(name) == 1 {
		m.SetKey(name[0], down)
	}
}

func (s *Session) iquestSave(path, version string, done func(error)) bool {
	s.mu.Lock()
	c := s.iq
	st := c.m.CaptureState()
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: float64(c.frames) / 60}
	s.mu.Unlock()
	st.Meta, _ = json.Marshal(info)
	go func() {
		err := writeStateFile(path, func(f *os.File) error { _, err := st.WriteTo(f); return err })
		if done != nil {
			done(err)
		}
	}()
	return true
}

func (s *Session) iquestLoad(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := iquest.ReadState(f)
	if err != nil {
		return "", err
	}
	var info StateInfo
	json.Unmarshal(st.Meta, &info)
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.Cart != s.cartName {
		if info.Cart == "" {
			return "", errors.New("this state was saved without a cartridge; start the iQuest on its own first")
		}
		return "", fmt.Errorf("this state belongs to %s; start that cartridge first", info.Cart)
	}
	if err := s.iq.m.RestoreState(st); err != nil {
		return "", err
	}
	s.fmu.Lock()
	s.iq.draw()
	s.fmu.Unlock()
	s.setOff(false)
	return info.Cart, nil
}

// readIQuestStateInfo reads an iQuest save state's description and picture.
func readIQuestStateInfo(f *os.File) (*StateInfo, bool) {
	st, err := iquest.ReadState(f)
	if err != nil {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(st.Meta, info)
	info.ThumbW, info.ThumbH, info.Thumb = st.ThumbW, st.ThumbH, st.Thumb
	return info, true
}
