package emu

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"leapemu/systems/lf2000"
	"leapemu/systems/pixter"
)

// pixterCore is a running Pixter Color.
type pixterCore struct {
	m       *pixter.Color
	frames  uint64
	pix     []byte // RGBA of the last picture
	picGen  uint64
	resamp  float64
	flash   string // where the save chip is kept
	savedAt uint64 // frame of the last flash write-out
}

// PixterDump reads a .pci file.
func PixterDump(path string) (*pixter.Dump, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return pixter.Parse(b)
}

// PixterFirmware finds the Pixter Color's console ROM (a .pci dump that is
// not a cartridge) in dir. The STN-screen ROM is preferred over the TFT one.
func PixterFirmware(dir string) (*pixter.Dump, string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, "", errors.New("the folder " + dir + " does not exist yet: put the Pixter Color's console ROM (.pci) in it")
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".pci") {
			names = append(names, e.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool { // stn first, tft last
		ti := strings.Contains(strings.ToLower(names[i]), "tft")
		tj := strings.Contains(strings.ToLower(names[j]), "tft")
		if ti != tj {
			return tj
		}
		return names[i] < names[j]
	})
	for _, n := range names {
		if f, err := os.Open(filepath.Join(dir, n)); err == nil {
			kind, cart, err := pixter.Probe(f)
			f.Close()
			if err != nil || kind != pixter.KindColor || cart {
				continue
			}
		}
		d, err := PixterDump(filepath.Join(dir, n))
		if err == nil && d.Kind == pixter.KindColor && !d.IsCart() {
			return d, n, nil
		}
	}
	return nil, "", errors.New("no Pixter Color console ROM (.pci) was found in " + dir)
}

// PixterCartOK checks that a file is a Pixter Color cartridge dump.
func PixterCartOK(path string) bool {
	if !strings.EqualFold(filepath.Ext(path), ".pci") {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	kind, cart, err := pixter.Probe(f)
	return err == nil && kind == pixter.KindColor && cart
}

// PixterCartTitle is a cartridge's name from its file name
// ("PixterColor_Cars_withcode.pci" -> "Cars").
func PixterCartTitle(name string) string {
	t := strings.TrimSuffix(name, filepath.Ext(name))
	t = strings.TrimPrefix(t, "PixterColor_")
	t = strings.TrimSuffix(t, "_withcode")
	return strings.ReplaceAll(t, "_", " ")
}

// StartPixter turns on a Pixter Color with the console ROM in fwDir, its
// save chip kept in storeDir, and the cartridge at cart (or none).
func StartPixter(fwDir, storeDir, cart string) (*Session, error) {
	fw, _, err := PixterFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	var cd *pixter.Dump
	if cart != "" {
		if cd, err = PixterDump(cart); err != nil || !cd.IsCart() {
			return nil, errors.New(filepath.Base(cart) + " is not a Pixter Color cartridge dump")
		}
	}
	var code []byte
	var tunes [][]byte
	if cd != nil {
		code, tunes = cd.Code, cd.Melodies
	}
	pc := &pixterCore{m: pixter.NewColor(fw.Code, code)}
	pc.m.SetMelodies(fw.Melodies, tunes)
	if storeDir != "" {
		os.MkdirAll(storeDir, 0o755)
		pc.flash = filepath.Join(storeDir, "Save chip.bin")
		if b, err := os.ReadFile(pc.flash); err == nil {
			pc.m.SetFlash(b)
		}
	}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: pixter.ScreenW, nativeH: pixter.TouchH}
	s.px = pc
	if cart != "" {
		s.cartName = filepath.Base(cart)
	}
	go s.pixterLoop()
	return s, nil
}

func (s *Session) pixterLoop() {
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
		c := s.px
		if !paused && !s.off {
			if s.guard(func() { c.m.RunFrame() }) {
				c.frames++
				if c.frames%120 == 0 {
					c.saveFlash()
				}
				if pcm := c.audio(); len(pcm) > 0 && !turbo {
					s.audioIn(pcm)
				}
				s.fmu.Lock()
				c.draw()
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

// saveFlash writes the save chip out when the game has changed it.
func (c *pixterCore) saveFlash() {
	if c.flash == "" || !c.m.FlashDirty() {
		return
	}
	tmp := c.flash + ".tmp"
	if err := os.WriteFile(tmp, c.m.Flash(), 0o644); err == nil {
		os.Rename(tmp, c.flash)
	}
}

// audio turns the new mono samples into 16-bit stereo at AudioRate.
func (c *pixterCore) audio() []byte {
	in := c.m.PCM()
	if len(in) == 0 {
		return nil
	}
	step := float64(pixter.OutRate) / float64(lf2000.AudioRate)
	out := make([]byte, 0, int(float64(len(in))/step+2)*4)
	for ; c.resamp < float64(len(in)); c.resamp += step {
		i := int(c.resamp)
		v := int32(in[i])
		if i+1 < len(in) { // linear between neighbours
			f := c.resamp - float64(i)
			v = int32(float64(in[i])*(1-f) + float64(in[i+1])*f)
		}
		out = append(out, byte(v), byte(v>>8), byte(v), byte(v>>8))
	}
	c.resamp -= float64(len(in))
	return out
}

// The picture is the screen with the strip of printed buttons under it
// (the touch panel runs on over them), drawn as a dim band.
func (c *pixterCore) draw() {
	const w, h = pixter.ScreenW, pixter.TouchH
	if len(c.pix) != w*h*4 {
		c.pix = make([]byte, w*h*4)
		for i := pixter.ScreenW * pixter.ScreenH * 4; i < len(c.pix); i += 4 {
			c.pix[i], c.pix[i+1], c.pix[i+2], c.pix[i+3] = 40, 44, 52, 255
		}
		// marks between the button places: the firmware takes the strip
		// as 18-pixel buttons from the left
		for y := pixter.ScreenH + 4; y < h-4; y++ {
			for b := 1; b*18 < w; b++ {
				i := (y*w + b*18) * 4
				c.pix[i], c.pix[i+1], c.pix[i+2] = 90, 96, 108
			}
		}
	}
	c.m.Frame(c.pix[:pixter.ScreenW*pixter.ScreenH*4])
	c.picGen++
}

func (s *Session) pixterFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.px
	if c.pix == nil {
		return nil, pixter.ScreenW, pixter.TouchH, false, 0
	}
	if len(s.frame) != len(c.pix) {
		s.frame = make([]byte, len(c.pix))
	}
	if s.fseq != c.picGen || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.picGen
		s.fgen = c.picGen<<1 | 1
	}
	return s.frame, pixter.ScreenW, pixter.TouchH, true, s.fgen
}

// pixterTouch is the stylus at (x, y) of the picture (the button strip
// included).
func (s *Session) pixterTouch(x, y int, down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.px.m.Touch(x, y, down)
}

func (s *Session) pixterStop() {
	close(s.stop)
	<-s.done
	s.mu.Lock()
	s.px.saveFlash()
	s.mu.Unlock()
}

func (s *Session) pixterUptime() time.Duration { return time.Duration(s.px.frames) * time.Second / 60 }

// IsPixter reports whether this session is a Pixter.
func (s *Session) IsPixter() bool { return s.px != nil }

func (s *Session) pixterSave(path, version string, done func(error)) bool {
	s.mu.Lock()
	if s.off {
		s.mu.Unlock()
		return false
	}
	c := s.px
	st := c.m.CaptureState()
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: float64(c.frames) / 60}
	s.mu.Unlock()
	st.Meta, _ = json.Marshal(info)
	go func() {
		err := func() error {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			f, err := os.Create(path + ".tmp")
			if err != nil {
				return err
			}
			if _, err := st.WriteTo(f); err != nil {
				f.Close()
				os.Remove(path + ".tmp")
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			return os.Rename(path+".tmp", path)
		}()
		if done != nil {
			done(err)
		}
	}()
	return true
}

func (s *Session) pixterLoad(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := pixter.ReadState(f, false)
	if err != nil {
		return "", err
	}
	var info StateInfo
	json.Unmarshal(st.Meta, &info)
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.Cart != s.cartName {
		if info.Cart == "" {
			return "", errors.New("this state was saved with no cartridge in")
		}
		return "", fmt.Errorf("this state belongs to %s; start that cartridge first", info.Cart)
	}
	if err := s.px.m.RestoreState(st); err != nil {
		return "", err
	}
	s.fmu.Lock()
	s.px.draw()
	s.fmu.Unlock()
	s.setOff(false)
	s.amu.Lock()
	s.abuf = s.abuf[:0]
	s.amu.Unlock()
	return info.Cart, nil
}

// readPixterStateInfo reads a Pixter save state's description and picture.
func readPixterStateInfo(f *os.File) (*StateInfo, bool) {
	st, err := pixter.ReadState(f, true)
	if err != nil {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(st.Meta, info)
	info.ThumbW, info.ThumbH, info.Thumb = st.ThumbW, st.ThumbH, st.Thumb
	return info, true
}

// PixterReset presses the reset (turns the console off and on).
func (s *Session) PixterReset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.px.saveFlash()
	s.px.m.Reset()
}
