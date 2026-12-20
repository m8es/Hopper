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
	"leapemu/systems/n64"
)

// n64Core is a running Nintendo 64 on emu.FrameCore.
type n64Core struct {
	m    *n64.Machine
	save string // where the cartridge's save memory is kept

	mu    sync.Mutex
	keys  map[string]bool // keyboard
	pad   n64.Pad         // the PC controller
	padOn bool
	more  [3]n64.Pad // more PC controllers: players 2 to 4 (Connected when plugged in)
}

// N64CartOK checks that a file looks like a Nintendo 64 cartridge image
// (or a .zip holding one).
func N64CartOK(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".z64", ".n64", ".v64", ".rom", ".zip":
	default:
		return false
	}
	b, err := readN64Head(path, 4)
	if err != nil || len(b) < 4 {
		return false
	}
	switch uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3]) {
	case 0x80371240, 0x37804012, 0x40123780:
		return true
	}
	return false
}

// n64ZipEntry finds the cartridge image in a .zip: the largest entry
// with a cartridge extension.
func n64ZipEntry(z *zip.ReadCloser) *zip.File {
	var best *zip.File
	for _, f := range z.File {
		switch strings.ToLower(filepath.Ext(f.Name)) {
		case ".z64", ".n64", ".v64", ".rom":
			if best == nil || f.UncompressedSize64 > best.UncompressedSize64 {
				best = f
			}
		}
	}
	return best
}

// readN64Head reads the first n bytes of a cartridge image (n <= 0: all
// of it), looking inside a .zip if that is what path is.
func readN64Head(path string, n int) ([]byte, error) {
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
	e := n64ZipEntry(z)
	if e == nil {
		return nil, errors.New("no cartridge image in the zip")
	}
	r, err := e.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if n <= 0 {
		if e.UncompressedSize64 > 128<<20 {
			return nil, errors.New("the image in the zip is too big for a cartridge")
		}
		return io.ReadAll(r)
	}
	b := make([]byte, n)
	k, err := io.ReadFull(r, b)
	if err != nil && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	return b[:k], nil
}

// N64CartTitle is the name in a cartridge's header.
func N64CartTitle(path string) string {
	b, err := readN64Head(path, 0x40)
	if err != nil || len(b) < 0x40 {
		return ""
	}
	norm, err := n64.NormalizeROM(append(b, make([]byte, 0x1000)...))
	if err != nil {
		return ""
	}
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r >= 0x7F {
			return -1
		}
		return r
	}, string(norm[0x20:0x34])))
	return name
}

// StartN64 turns on a Nintendo 64 with the cartridge at cart; its save
// memory is kept in storeDir.
func StartN64(storeDir, cart string) (*Session, error) {
	if cart == "" {
		return nil, errors.New("choose a cartridge: the Nintendo 64 does nothing without one")
	}
	rom, err := readN64Head(cart, 0)
	if err != nil {
		return nil, err
	}
	m, err := n64.New(rom)
	if err != nil {
		return nil, err
	}
	c := &n64Core{m: m, keys: map[string]bool{}}
	if storeDir != "" {
		os.MkdirAll(storeDir, 0o755)
		c.save = filepath.Join(storeDir, strings.TrimSuffix(filepath.Base(cart), filepath.Ext(cart))+".sav")
		if b, err := os.ReadFile(c.save); err == nil {
			m.Save.Load(b)
		}
	}
	s := StartFrameCore(c, filepath.Base(cart))
	s.n64 = c
	return s, nil
}

func (c *n64Core) RunFrame() {
	c.mu.Lock()
	c.m.Pads[0] = c.input()
	for i, p := range c.more {
		c.m.Pads[1+i] = p
	}
	c.mu.Unlock()
	c.m.RunFrame()
}

func (c *n64Core) TakeAudio() []byte { return c.m.TakeAudio() }

func (c *n64Core) Screen(dst []byte) ([]byte, int, int) { return c.m.Screen(dst) }

// Button: the play bar's arrows lean the stick.
func (c *n64Core) Button(b lf2000.Button, down bool) {
	if n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right", lf2000.BtnHome: "start"}[b]; n != "" {
		c.mu.Lock()
		c.keys[n] = down
		c.mu.Unlock()
	}
}

func (c *n64Core) Touch(x, y int, down bool) {}

func (c *n64Core) Keep() {
	if c.save == "" || !c.m.Save.Dirty {
		return
	}
	c.m.Save.Dirty = false
	b := c.m.Save.Bytes()
	writeStateFile(c.save, func(f *os.File) error { _, err := f.Write(b); return err })
}

// n64Buttons are the controller's buttons by name, as the console reads them.
var n64Buttons = map[string]uint16{
	"a": 0x8000, "b": 0x4000, "z": 0x2000, "start": 0x1000,
	"dup": 0x0800, "ddown": 0x0400, "dleft": 0x0200, "dright": 0x0100,
	"l": 0x0020, "r": 0x0010, "cup": 0x0008, "cdown": 0x0004, "cleft": 0x0002, "cright": 0x0001,
}

// input merges the keyboard and the PC controller into the console's
// first controller.
func (c *n64Core) input() n64.Pad {
	p := n64.Pad{Connected: true}
	if c.padOn {
		p = c.pad
		p.Connected = true
	}
	for k, on := range c.keys {
		if on {
			p.Buttons |= n64Buttons[k]
		}
	}
	if c.keys["left"] {
		p.X = -80
	}
	if c.keys["right"] {
		p.X = 80
	}
	if c.keys["up"] {
		p.Y = 80
	}
	if c.keys["down"] {
		p.Y = -80
	}
	return p
}

// IsN64 reports whether this session is a Nintendo 64.
func (s *Session) IsN64() bool { return s.n64 != nil }

// N64Key presses or lets go of a controller button by name ("a", "b", "z",
// "start", "l", "r", "dup".."dright", "cup".."cright") or leans the stick
// ("up", "down", "left", "right") from the keyboard.
func (s *Session) N64Key(name string, down bool) {
	if s.n64 == nil {
		return
	}
	s.n64.mu.Lock()
	s.n64.keys[name] = down
	s.n64.mu.Unlock()
}

// N64Pad sets the first controller from the PC's controller: buttons as
// the console reads them and the stick (-80..80, up positive); on false,
// the keyboard alone plays.
func (s *Session) N64Pad(on bool, buttons uint16, x, y int8) {
	if s.n64 == nil {
		return
	}
	s.n64.mu.Lock()
	s.n64.padOn = on
	s.n64.pad = n64.Pad{Connected: true, Buttons: buttons, X: x, Y: y}
	s.n64.mu.Unlock()
}

// N64RumblePak puts a Rumble Pak (true) or the Controller Pak (false) in
// controller 1, and reports which is in.
func (s *Session) N64RumblePak(set, on bool) bool {
	if s.n64 == nil {
		return false
	}
	s.n64.mu.Lock()
	defer s.n64.mu.Unlock()
	if set {
		s.n64.m.RumblePak = on
		if !on {
			s.n64.m.Motor = false
		}
	}
	return s.n64.m.RumblePak
}

// N64Motor reports whether controller 1's Rumble Pak is shaking.
func (s *Session) N64Motor() bool {
	if s.n64 == nil {
		return false
	}
	s.n64.mu.Lock()
	defer s.n64.mu.Unlock()
	return s.n64.m.RumblePak && s.n64.m.Motor && !s.Paused()
}

// N64PlayerPad sets controller 2, 3 or 4 (player 1..3) from another of the
// PC's controllers; on false, that controller is unplugged.
func (s *Session) N64PlayerPad(player int, on bool, buttons uint16, x, y int8) {
	if s.n64 == nil || player < 1 || player > 3 {
		return
	}
	s.n64.mu.Lock()
	if on {
		s.n64.more[player-1] = n64.Pad{Connected: true, Buttons: buttons, X: x, Y: y}
	} else {
		s.n64.more[player-1] = n64.Pad{}
	}
	s.n64.mu.Unlock()
}

// CaptureState takes the machine's state now (as bytes, written out later).
func (c *n64Core) CaptureState(meta []byte) io.WriterTo {
	var buf bytes.Buffer
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(meta)))
	buf.Write(n[:])
	buf.Write(meta)
	c.m.WriteState(&buf)
	return &buf
}

// ReadState reads what CaptureState wrote.
func (c *n64Core) ReadState(r io.Reader) ([]byte, func() error, error) {
	var n [4]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return nil, nil, err
	}
	ln := binary.LittleEndian.Uint32(n[:])
	if ln > 1<<20 {
		return nil, nil, errors.New("not a Nintendo 64 save state")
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

// readN64StateInfo reads a Nintendo 64 save state's description.
func readN64StateInfo(f *os.File) (*StateInfo, bool) {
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
	magic := make([]byte, len("HOPPER-N64-1"))
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != "HOPPER-N64-1" {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(meta, info)
	return info, true
}
