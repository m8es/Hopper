package emu

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/systems/vflash"
)

// vflashCore is a running V.Flash.
type vflashCore struct {
	m      *vflash.Machine
	disc   *os.File
	pix    []byte
	picGen uint64
	frames uint64
	shown  int // graphics frames shown so far
	keys   map[string]bool
}

// VFlashFirmware finds the V.Flash boot ROM (a 2 MB file) in dir.
func VFlashFirmware(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", errors.New("the folder " + dir + " does not exist yet: put the V.Flash boot ROM (a 2 MB file such as 70004.bin) in it")
	}
	for _, e := range ents {
		if fi, err := e.Info(); err == nil && !e.IsDir() && fi.Size() == 2<<20 {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", errors.New("no V.Flash boot ROM (a 2 MB file such as 70004.bin) was found in " + dir)
}

// VFlashDiscFile is the raw disc image a V.Flash game file names: a .bin
// itself, or the .bin a .cue lists.
func VFlashDiscFile(path string) string {
	if !strings.EqualFold(filepath.Ext(path), ".cue") {
		return path
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return path
	}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(strings.ToUpper(l), "FILE ") {
			continue
		}
		l = l[5:]
		if i := strings.LastIndexByte(l, ' '); i > 0 {
			l = strings.TrimSpace(l[:i]) // the type (BINARY)
		}
		return filepath.Join(filepath.Dir(path), strings.Trim(l, `"`))
	}
	return path
}

// StartVFlash turns on a V.Flash with the boot ROM in fwDir and the disc
// image at disc.
func StartVFlash(fwDir, disc string) (*Session, error) {
	romPath, err := VFlashFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	rom, err := os.ReadFile(romPath)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(VFlashDiscFile(disc))
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	d, err := vflash.NewDisc(f, fi.Size())
	if err == nil {
		var m *vflash.Machine
		if m, err = vflash.New(rom, d); err == nil {
			c := &vflashCore{m: m, disc: f, keys: map[string]bool{}}
			s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
				frameCh: make(chan struct{}, 1), nativeW: vflash.ScreenW, nativeH: vflash.ScreenH}
			s.vf = c
			s.cartName = filepath.Base(disc)
			go s.vflashLoop()
			return s, nil
		}
	}
	f.Close()
	return nil, err
}

func (s *Session) vflashLoop() {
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
		c := s.vf
		if !paused && !s.off {
			if s.guard(c.m.RunFrame) {
				c.frames++
				if snd := c.m.TakeSound(); len(snd) > 0 && !turbo {
					pcm := make([]byte, 2*len(snd))
					for i, v := range snd {
						pcm[2*i], pcm[2*i+1] = byte(v), byte(uint16(v)>>8)
					}
					s.audioIn(pcm)
				}
				if n := c.m.Frames(); n != c.shown {
					c.shown = n
					s.fmu.Lock()
					c.draw()
					s.fmu.Unlock()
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

func (c *vflashCore) draw() {
	if len(c.pix) != vflash.ScreenW*vflash.ScreenH*4 {
		c.pix = make([]byte, vflash.ScreenW*vflash.ScreenH*4)
	}
	c.m.Screen(c.pix)
	c.picGen++
}

func (s *Session) vflashFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.vf
	w, h = vflash.ScreenW, vflash.ScreenH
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

func (s *Session) vflashStop() {
	close(s.stop)
	<-s.done
	s.mu.Lock()
	s.vf.disc.Close()
	s.mu.Unlock()
}

func (s *Session) vflashUptime() time.Duration { return time.Duration(s.vf.frames) * time.Second / 60 }

// IsVFlash reports whether this session is a V.Flash.
func (s *Session) IsVFlash() bool { return s.vf != nil }

// VFlashButton presses or lets go of a controller button: "up", "down",
// "left", "right" (the stick), "enter", "red", "yellow", "green", "blue",
// "exit", "help" or "lr".
func (s *Session) VFlashButton(name string, down bool) {
	if s.vf == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.vf
	c.keys[name] = down
	p := &c.m.Pad
	p.X, p.Y = 0, 0
	if c.keys["left"] {
		p.X -= 127
	}
	if c.keys["right"] {
		p.X += 127
	}
	if c.keys["up"] {
		p.Y += 127
	}
	if c.keys["down"] {
		p.Y -= 127
	}
	p.Keys = 0
	for n, bit := range map[string]uint16{"enter": vflash.BtnEnter, "red": vflash.BtnRed, "yellow": vflash.BtnYellow,
		"green": vflash.BtnGreen, "blue": vflash.BtnBlue, "exit": vflash.BtnExit, "help": vflash.BtnHelp, "lr": vflash.BtnLR} {
		if c.keys[n] {
			p.Keys |= bit
		}
	}
}

// VFlashDiscOK checks that a file is a raw V.Flash disc image (or a .cue
// naming one).
func VFlashDiscOK(path string) bool {
	f, err := os.Open(VFlashDiscFile(path))
	if err != nil {
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	d, err := vflash.NewDisc(f, fi.Size())
	if err != nil {
		return false
	}
	_, _, err = d.Lookup("0SYSTEM/BOOT.BIN")
	return err == nil
}

func (s *Session) vflashSave(path, version string, done func(error)) bool {
	s.mu.Lock()
	if s.off {
		s.mu.Unlock()
		return false
	}
	c := s.vf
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

func (s *Session) vflashLoad(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := vflash.ReadState(f, false)
	if err != nil {
		return "", err
	}
	var info StateInfo
	json.Unmarshal(st.Meta, &info)
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.Cart != s.cartName {
		return "", fmt.Errorf("this state belongs to %s; start that disc first", info.Cart)
	}
	if err := s.vf.m.RestoreState(st); err != nil {
		return "", err
	}
	s.fmu.Lock()
	s.vf.draw()
	s.fmu.Unlock()
	s.setOff(false)
	return info.Cart, nil
}

// readVFlashStateInfo reads a V.Flash save state's description and picture.
func readVFlashStateInfo(f *os.File) (*StateInfo, bool) {
	st, err := vflash.ReadState(f, true)
	if err != nil {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(st.Meta, info)
	info.ThumbW, info.ThumbH, info.Thumb = st.ThumbW, st.ThumbH, st.Thumb
	return info, true
}
