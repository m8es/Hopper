package emu

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"leapemu/systems/lf2000"
	"leapemu/systems/pico"
)

// picoCore is a running Sega Pico on emu.FrameCore.
type picoCore struct {
	m *pico.Machine

	mu    sync.Mutex
	keys  map[string]bool
	pen   pico.Pen
	page  int
	onPg  bool // the pen is over the Storyware page (Shift held)
	padOn bool
	pad   uint8
}

// picoExts are the cartridge image extensions (a .zip may hold one).
var picoExts = map[string]bool{".md": true, ".bin": true, ".gen": true, ".smd": true}

// PicoCartOK checks that a file looks like a Pico cartridge image (or a
// .zip holding one).
func PicoCartOK(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if !picoExts[ext] && ext != ".zip" {
		return false
	}
	b, err := readPicoROM(path, 0x200)
	return err == nil && len(b) >= 0x200
}

// readPicoROM reads the first n bytes of a cartridge (n <= 0: all of it),
// looking inside a .zip.
func readPicoROM(path string, n int) ([]byte, error) {
	if strings.ToLower(filepath.Ext(path)) != ".zip" {
		if n <= 0 {
			return os.ReadFile(path)
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		b := make([]byte, n)
		k, err := io.ReadFull(f, b)
		if err != nil && err != io.ErrUnexpectedEOF {
			return nil, err
		}
		return b[:k], nil
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	var e *zip.File
	for _, f := range z.File {
		if picoExts[strings.ToLower(filepath.Ext(f.Name))] && (e == nil || f.UncompressedSize64 > e.UncompressedSize64) {
			e = f
		}
	}
	if e == nil {
		return nil, errors.New("no cartridge image in the zip")
	}
	if e.UncompressedSize64 > 16<<20 {
		return nil, errors.New("the image in the zip is too big for a Pico cartridge")
	}
	r, err := e.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if n <= 0 {
		return io.ReadAll(r)
	}
	b := make([]byte, n)
	k, err := io.ReadFull(r, b)
	if err != nil && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	return b[:k], nil
}

// StartPico turns on a Sega Pico with the cartridge at cart.
func StartPico(cart string) (*Session, error) {
	if cart == "" {
		return nil, errors.New("choose a cartridge: the Pico does nothing without one")
	}
	rom, err := readPicoROM(cart, 0)
	if err != nil {
		return nil, err
	}
	m, err := pico.New(rom)
	if err != nil {
		return nil, err
	}
	c := &picoCore{m: m, keys: map[string]bool{}}
	s := StartFrameCore(c, filepath.Base(cart))
	s.pico = c
	return s, nil
}

func (c *picoCore) RunFrame() {
	c.mu.Lock()
	var k uint8
	for name, on := range c.keys {
		if on {
			k |= map[string]uint8{"up": pico.BtnUp, "down": pico.BtnDown, "left": pico.BtnLeft, "right": pico.BtnRight, "red": pico.BtnRed}[name]
		}
	}
	if c.padOn {
		k |= c.pad
	}
	c.m.Keys = k
	pen := c.pen
	pen.OnPage = c.onPg
	c.m.Pen = pen
	c.m.Page = c.page
	c.mu.Unlock()
	c.m.RunFrame()
}

func (c *picoCore) TakeAudio() []byte { return c.m.TakeAudio() }

func (c *picoCore) Screen(dst []byte) ([]byte, int, int) { return c.m.Screen(dst) }

// Button: the play bar's arrows are the direction buttons, Home the red
// button.
func (c *picoCore) Button(b lf2000.Button, down bool) {
	if n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right", lf2000.BtnHome: "red"}[b]; n != "" {
		c.mu.Lock()
		c.keys[n] = down
		c.mu.Unlock()
	}
}

// Touch: the mouse is the pen, on the drawing pad (or the Storyware page
// while Shift is held).
func (c *picoCore) Touch(x, y int, down bool) {
	c.mu.Lock()
	c.pen = pico.Pen{X: x, Y: y, Down: down}
	c.mu.Unlock()
}

func (c *picoCore) Keep() {}

// IsPico reports whether this session is a Sega Pico.
func (s *Session) IsPico() bool { return s.pico != nil }

// PicoKey presses a Pico control by name: "up", "down", "left", "right",
// "red"; "page" turns to the page in n (0 closed, 1-6); "onpage" puts the
// pen over the Storyware page while held.
func (s *Session) PicoKey(name string, down bool, n int) {
	if s.pico == nil {
		return
	}
	c := s.pico
	c.mu.Lock()
	defer c.mu.Unlock()
	switch name {
	case "page":
		if down {
			c.page = n
		}
	case "pagenext":
		if down && c.page < 6 {
			c.page++
		}
	case "pageprev":
		if down && c.page > 0 {
			c.page--
		}
	case "onpage":
		c.onPg = down
	default:
		c.keys[name] = down
	}
}

// PicoPage is the Storyware page now open.
func (s *Session) PicoPage() int {
	if s.pico == nil {
		return 0
	}
	s.pico.mu.Lock()
	defer s.pico.mu.Unlock()
	return s.pico.page
}

// PicoPad sets the buttons from the PC controller (pico.Btn* bits).
func (s *Session) PicoPad(on bool, buttons uint8) {
	if s.pico == nil {
		return
	}
	s.pico.mu.Lock()
	s.pico.padOn, s.pico.pad = on, buttons
	s.pico.mu.Unlock()
}

// CaptureState takes the machine's state now.
func (c *picoCore) CaptureState(meta []byte) io.WriterTo {
	var buf bytes.Buffer
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(meta)))
	buf.Write(n[:])
	buf.Write(meta)
	c.m.WriteState(&buf)
	return &buf
}

// ReadState reads what CaptureState wrote.
func (c *picoCore) ReadState(r io.Reader) ([]byte, func() error, error) {
	var n [4]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return nil, nil, err
	}
	ln := binary.LittleEndian.Uint32(n[:])
	if ln > 1<<20 {
		return nil, nil, errors.New("not a Sega Pico save state")
	}
	meta := make([]byte, ln)
	if _, err := io.ReadFull(r, meta); err != nil {
		return nil, nil, err
	}
	rest, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	return meta, func() error { return c.m.ReadState(bytes.NewReader(rest)) }, nil
}

// readPicoStateInfo reads a Pico save state's description.
func readPicoStateInfo(f *os.File) (*StateInfo, bool) {
	var n [4]byte
	if _, err := io.ReadFull(f, n[:]); err != nil {
		return nil, false
	}
	ln := binary.LittleEndian.Uint32(n[:])
	if ln > 1<<20 {
		return nil, false
	}
	meta := make([]byte, ln)
	if _, err := io.ReadFull(f, meta); err != nil {
		return nil, false
	}
	magic := make([]byte, len("HOPPER-PICO-1"))
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != "HOPPER-PICO-1" {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(meta, info)
	return info, true
}
