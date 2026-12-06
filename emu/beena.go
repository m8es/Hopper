package emu

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leapemu/systems/beena"
	"leapemu/systems/lf2000"
)

// beenaCore is a running Advanced Pico Beena.
type beenaCore struct {
	m       *beena.Machine
	frames  uint64
	pix     []byte // RGBA of the last picture
	picGen  uint64
	pcmAt   int // output samples already passed on
	resamp  float64
	bookPen bool // the mouse points at the Storyware book's page, not the TV

	packPath string     // the cartridge's English translation pack
	pack     *transPack // as last read
	packMod  time.Time
	packErr  string
	english  bool // draw the pack's English
}

const beenaBIOSCRC = 0x5471aaf8

// BeenaFirmware finds the Beena's BIOS (9h0-0008.bios.ic1, 128 KB) in dir.
func BeenaFirmware(dir string) ([]byte, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, errors.New("the folder " + dir + " does not exist yet: put the Beena's 9h0-0008.bios.ic1 in it")
	}
	var any []byte
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if fi, err := e.Info(); err != nil || fi.Size() != 0x20000 {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if crc32.ChecksumIEEE(b) == beenaBIOSCRC {
			return b, nil
		}
		if strings.Contains(strings.ToLower(e.Name()), "bios") && b[0] == 0xe5 {
			any = b
		}
	}
	if any != nil {
		return any, nil
	}
	return nil, errors.New("no Beena BIOS (9h0-0008.bios.ic1, 128 KB) was found in " + dir)
}

// BeenaCartOK checks that a file looks like a Beena cartridge dump: the
// chip's "edinburgh" in its (byte-swapped) header.
func BeenaCartOK(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var b [0x40]byte
	if _, err := f.Read(b[:]); err != nil {
		return false
	}
	return string(b[0x20:0x28]) == "deniubgr" || string(b[0x20:0x28]) == "edinburg"
}

// StartBeena turns on a Beena with the BIOS in fwDir and the cartridge at
// cart (or none).
func StartBeena(fwDir, cart string) (*Session, error) {
	bios, err := BeenaFirmware(fwDir)
	if err != nil {
		return nil, err
	}
	var c []byte
	if cart != "" {
		if !BeenaCartOK(cart) {
			return nil, errors.New(filepath.Base(cart) + " is not an Advanced Pico Beena cartridge dump")
		}
		if c, err = os.ReadFile(cart); err != nil {
			return nil, err
		}
	}
	bc := &beenaCore{m: beena.New(bios, c)}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), started: time.Now(), speed: 1,
		frameCh: make(chan struct{}, 1), nativeW: beena.ScreenW, nativeH: beena.ScreenH}
	s.bn = bc
	if cart != "" {
		s.cartName = filepath.Base(cart)
		bc.packPath = strings.TrimSuffix(cart, filepath.Ext(cart)) + ".en.txt"
		bc.english = true
		bc.reloadPack()
	}
	go s.beenaLoop()
	return s, nil
}

func (s *Session) beenaLoop() {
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
		c := s.bn
		if !paused && !s.off {
			if s.guard(func() { c.m.RunFrame() }) {
				c.frames++
				if c.packPath != "" && c.frames%120 == 0 {
					c.reloadPack()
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

// audio turns the Beena's new mono samples into the session's 16-bit
// stereo at AudioRate.
func (c *beenaCore) audio() []byte {
	in := c.m.PCM.Out
	c.m.PCM.Out = in[:0]
	if len(in) == 0 {
		return nil
	}
	step := float64(beena.OutRate) / float64(lf2000.AudioRate)
	out := make([]byte, 0, int(float64(len(in))/step+2)*4)
	for ; c.resamp < float64(len(in)); c.resamp += step {
		v := in[int(c.resamp)]
		out = append(out, byte(v), byte(v>>8), byte(v), byte(v>>8))
	}
	c.resamp -= float64(len(in))
	return out
}

func (c *beenaCore) draw() {
	if len(c.pix) != beena.ScreenW*beena.ScreenH*4 {
		c.pix = make([]byte, beena.ScreenW*beena.ScreenH*4)
	}
	for i, p := range c.m.Frame {
		c.pix[i*4], c.pix[i*4+1], c.pix[i*4+2], c.pix[i*4+3] = byte(p>>16), byte(p>>8), byte(p), 255
	}
	if c.english && c.pack != nil {
		c.pack.apply(c.pix, beena.ScreenW, beena.ScreenH)
	}
	c.picGen++
}

func (s *Session) beenaFrame() (pix []byte, w, h int, on bool, gen uint64) {
	s.fmu.Lock()
	defer s.fmu.Unlock()
	c := s.bn
	if c.pix == nil {
		return nil, beena.ScreenW, beena.ScreenH, false, 0
	}
	if len(s.frame) != len(c.pix) {
		s.frame = make([]byte, len(c.pix))
	}
	if s.fseq != c.picGen || s.fgen == 0 {
		copy(s.frame, c.pix)
		s.fseq = c.picGen
		s.fgen = c.picGen<<1 | 1
	}
	return s.frame, beena.ScreenW, beena.ScreenH, true, s.fgen
}

// beenaTouch points the pen at (x, y) of the TV picture.
func (s *Session) beenaTouch(x, y int, down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.bn.m
	m.PenOnBook = s.bn.bookPen
	m.PenX = clamp01(float64(x) / beena.ScreenW)
	m.PenY = clamp01(float64(y) / beena.ScreenH)
	m.PenDown = down
}

func (s *Session) beenaStop() {
	close(s.stop)
	<-s.done
}

func (s *Session) beenaUptime() time.Duration { return time.Duration(s.bn.frames) * time.Second / 60 }

// IsBeena reports whether this session is an Advanced Pico Beena.
func (s *Session) IsBeena() bool { return s.bn != nil }

// BeenaPage opens the Storyware book at page p (0 closed, 1-6).
func (s *Session) BeenaPage(p int) {
	if s.bn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if p < 0 {
		p = 0
	}
	if p > 6 {
		p = 6
	}
	s.bn.m.Page = p
}

// BeenaPageNow is the page the book is open at.
func (s *Session) BeenaPageNow() int {
	if s.bn == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bn.m.Page
}

// BeenaPad presses or releases a button of the left (right false) or right
// pad: "up", "down", "left", "right", "red".
func (s *Session) BeenaPad(right bool, name string, down bool) {
	if s.bn == nil {
		return
	}
	bit := map[string]uint32{"up": 1, "down": 2, "left": 4, "right": 8, "red": 16}[name]
	s.mu.Lock()
	defer s.mu.Unlock()
	p := &s.bn.m.PadLeft
	if right {
		p = &s.bn.m.PadRight
	}
	if down {
		*p |= bit
	} else {
		*p &^= bit
	}
}

// BeenaReset presses the Beena's reset (power off and on).
func (s *Session) BeenaReset() {
	if s.bn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bn.m.Reset()
}

func (s *Session) beenaSave(path, version string, done func(error)) bool {
	s.mu.Lock()
	if s.off {
		s.mu.Unlock()
		return false
	}
	c := s.bn
	st := c.m.CaptureState()
	info := StateInfo{Version: version, Cart: s.cartName, Saved: time.Now(), Uptime: c.beenaSeconds()}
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

func (c *beenaCore) beenaSeconds() float64 { return float64(c.frames) / 60 }

func (s *Session) beenaLoad(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := beena.ReadState(f, false)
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
	if err := s.bn.m.RestoreState(st); err != nil {
		return "", err
	}
	s.fmu.Lock()
	s.bn.draw()
	s.fmu.Unlock()
	s.setOff(false)
	s.amu.Lock()
	s.abuf = s.abuf[:0]
	s.amu.Unlock()
	return info.Cart, nil
}

// readBeenaStateInfo reads a Beena save state's description and thumbnail.
func readBeenaStateInfo(f *os.File) (*StateInfo, bool) {
	st, err := beena.ReadState(f, true)
	if err != nil {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(st.Meta, info)
	info.ThumbW, info.ThumbH, info.Thumb = st.ThumbW, st.ThumbH, st.Thumb
	return info, true
}

// BeenaBookPen makes the mouse point at the open Storyware page (the whole
// picture standing for the page) instead of the TV picture; it reports the
// new setting.
func (s *Session) BeenaBookPen(toggle bool) bool {
	if s.bn == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if toggle {
		s.bn.bookPen = !s.bn.bookPen
	}
	return s.bn.bookPen
}

// reloadPack reads the translation pack again if it has changed.
func (c *beenaCore) reloadPack() {
	fi, err := os.Stat(c.packPath)
	if err != nil {
		c.pack, c.packErr = nil, ""
		return
	}
	if fi.ModTime().Equal(c.packMod) {
		return
	}
	c.packMod = fi.ModTime()
	p, err := loadTransPack(c.packPath)
	if err != nil {
		c.packErr = err.Error()
		return
	}
	c.pack, c.packErr = p, ""
}

// BeenaEnglish switches the translation pack's English on or off (when
// toggle) and reports whether it is on and whether the cartridge has a pack.
func (s *Session) BeenaEnglish(toggle bool) (on, have bool) {
	if s.bn == nil {
		return false, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if toggle {
		s.bn.english = !s.bn.english
	}
	return s.bn.english, s.bn.pack != nil
}

// BeenaCapture saves the picture without English, with its fingerprint in
// the name, in a folder beside the cartridge, for writing a translation
// pack; it returns the file written.
func (s *Session) BeenaCapture() (string, error) {
	if s.bn == nil || s.bn.packPath == "" {
		return "", errors.New("no cartridge")
	}
	s.mu.Lock()
	m := s.bn.m
	pix := make([]byte, beena.ScreenW*beena.ScreenH*4)
	for i, p := range m.Frame {
		pix[i*4], pix[i*4+1], pix[i*4+2], pix[i*4+3] = byte(p>>16), byte(p>>8), byte(p), 255
	}
	dir := strings.TrimSuffix(s.bn.packPath, ".en.txt") + " captures"
	n := s.bn.frames
	s.mu.Unlock()
	h := dhash(pix, beena.ScreenW, beena.ScreenH, 0, 0, beena.ScreenW, beena.ScreenH)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := filepath.Join(dir, fmt.Sprintf("%08d screen %016x.png", n, h))
	f, err := os.Create(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	img := &image.RGBA{Pix: pix, Stride: beena.ScreenW * 4, Rect: image.Rect(0, 0, beena.ScreenW, beena.ScreenH)}
	return name, png.Encode(f, img)
}
