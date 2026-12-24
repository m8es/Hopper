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
	"sync/atomic"
	"time"

	"leapemu/systems/gb"
	"leapemu/systems/lf2000"
)

// gbcCore is a running Game Boy Color on emu.FrameCore.
type gbcCore struct {
	m    *gb.Machine
	save string // where a battery-backed cartridge's RAM is kept

	green atomic.Bool // an original Game Boy's screen in its own green

	mu    sync.Mutex
	keys  map[string]bool // keyboard
	pad   byte            // the PC controller's buttons
	padOn bool

	gbcSeat // who else may work the controller (only in some builds)
}

// gbcButtons are the controller's buttons by name.
var gbcButtons = map[string]byte{
	"a": gb.BtnA, "b": gb.BtnB,
	"select": gb.BtnSelect, "start": gb.BtnStart,
	"up": gb.BtnUp, "down": gb.BtnDown, "left": gb.BtnLeft, "right": gb.BtnRight,
}

// GBCCartOK checks that a file looks like a Game Boy Color cartridge
// image (.gb or .gbc, or a .zip holding one).
func GBCCartOK(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".gb", ".gbc", ".zip":
	default:
		return false
	}
	b, err := readGBCFile(path)
	if err != nil {
		return false
	}
	_, err = gb.ParseROM(b)
	return err == nil
}

// GBCartOK checks that a file looks like an original Game Boy cartridge
// image (.gb, or a .zip holding one); one for the Game Boy Color alone
// isn't.
func GBCartOK(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".gb", ".zip":
	default:
		return false
	}
	b, err := readGBCFile(path)
	if err != nil {
		return false
	}
	c, err := gb.ParseROM(b)
	return err == nil && !c.Only
}

// GameBoyKind is ".gb" or ".gbc" for a cartridge image of the Game Boy or the
// Game Boy Color, itself or in a .zip, and "" for anything else. What its
// file is called decides: many cartridges play on both.
func GameBoyKind(path string) string {
	kind := strings.ToLower(filepath.Ext(path))
	switch kind {
	case ".gb", ".gbc":
	case ".zip":
		z, err := zip.OpenReader(path)
		if err != nil {
			return ""
		}
		kind = ""
		for _, f := range z.File {
			if e := strings.ToLower(filepath.Ext(f.Name)); e == ".gb" || e == ".gbc" {
				kind = e // the one readGBCFile takes
				break
			}
		}
		z.Close()
	default:
		return ""
	}
	if kind == "" || !GBCCartOK(path) {
		return ""
	}
	return kind
}

// readGBCFile reads a cartridge image, looking inside a .zip if that is
// what path is.
func readGBCFile(path string) ([]byte, error) {
	if strings.ToLower(filepath.Ext(path)) != ".zip" {
		st, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if st.Size() > 16<<20 {
			return nil, errors.New("the file is too big for a cartridge")
		}
		return os.ReadFile(path)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	for _, f := range z.File {
		switch strings.ToLower(filepath.Ext(f.Name)) {
		case ".gb", ".gbc":
		default:
			continue
		}
		if f.UncompressedSize64 > 16<<20 {
			return nil, errors.New("the cartridge in the zip is too big")
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(r)
	}
	return nil, errors.New("no .gb or .gbc file in the zip")
}

// StartGBC turns on a Game Boy Color with the cartridge at cart; a
// battery-backed cartridge's RAM is kept in storeDir.
func StartGBC(storeDir, cart string) (*Session, error) {
	if cart == "" {
		return nil, errors.New("choose a cartridge: the Game Boy Color does nothing without one")
	}
	return startGB(storeDir, cart, gb.NewWithCart)
}

// StartGB turns on an original Game Boy.
func StartGB(storeDir, cart string) (*Session, error) {
	if cart == "" {
		return nil, errors.New("choose a cartridge: the Game Boy does nothing without one")
	}
	return startGB(storeDir, cart, gb.NewOriginal)
}

func startGB(storeDir, cart string, console func(*gb.Cart) *gb.Machine) (*Session, error) {
	rom, err := readGBCFile(cart)
	if err != nil {
		return nil, err
	}
	c, err := gb.ParseROM(rom)
	if err != nil {
		return nil, err
	}
	m := console(c)
	core := &gbcCore{m: m, keys: map[string]bool{}}
	if storeDir != "" && c.Battery {
		os.MkdirAll(storeDir, 0o755)
		core.save = filepath.Join(storeDir, strings.TrimSuffix(filepath.Base(cart), filepath.Ext(cart))+".sav")
		if b, err := os.ReadFile(core.save); err == nil {
			core.unpack(b)
		}
	}
	core.openSeat(storeDir)
	s := StartFrameCore(core, filepath.Base(cart))
	s.gbc = core
	return s, nil
}

func (c *gbcCore) RunFrame() {
	c.mu.Lock()
	var b byte
	if c.padOn {
		b = c.pad
	}
	for k, on := range c.keys {
		if on {
			b |= gbcButtons[k]
		}
	}
	b = c.seated(b)
	c.mu.Unlock()
	c.m.Buttons = b
	c.m.Green = c.green.Load()
	c.m.RunFrame()
}

func (c *gbcCore) TakeAudio() []byte { return c.m.TakeAudio() }

func (c *gbcCore) Screen(dst []byte) ([]byte, int, int) { return c.m.Screen(dst) }

// Button: the play bar's arrows are the d-pad and Home is Start.
func (c *gbcCore) Button(b lf2000.Button, down bool) {
	if n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right", lf2000.BtnHome: "start"}[b]; n != "" {
		c.mu.Lock()
		c.keys[n] = down
		c.mu.Unlock()
	}
}

func (c *gbcCore) Touch(x, y int, down bool) {}

func (c *gbcCore) Keep() {
	c.keepSeat()
	if c.save == "" || !c.m.RAMDirty {
		return
	}
	c.m.RAMDirty = false
	b := c.pack()
	writeStateFile(c.save, func(f *os.File) error { _, err := f.Write(b); return err })
}

// FrameRate: a handheld's screen isn't a television's.
func (c *gbcCore) FrameRate() float64 { return gb.FrameRate }

// pack is what the battery keeps: the RAM and, for a cartridge with a
// clock, that and the time now.
func (c *gbcCore) pack() []byte {
	b := append([]byte(nil), c.m.RAM...)
	if c.m.Cart.Clock {
		r := c.m.TimeNow()
		b = append(b, r[:]...)
		b = binary.LittleEndian.AppendUint64(b, uint64(time.Now().Unix()))
	}
	return b
}

// unpack is the other way; the clock went on meanwhile.
func (c *gbcCore) unpack(b []byte) {
	b = b[copy(c.m.RAM, b):]
	if c.m.Cart.Clock && len(b) == 13 {
		copy(c.m.RTC[:], b)
		if gone := time.Now().Unix() - int64(binary.LittleEndian.Uint64(b[5:])); gone > 0 {
			c.m.AddTime(uint64(gone))
		}
	}
}

// IsGBC reports whether this session is a Game Boy Color.
func (s *Session) IsGBC() bool { return s.gbc != nil }

// IsOriginalGB reports whether this session is an original Game Boy, or a
// Game Boy Color with an original's cartridge in.
func (s *Session) IsOriginalGB() bool { return s.gbc != nil && !s.gbc.m.Color }

// GBGreen makes an original Game Boy's picture the green of its own screen,
// or grey.
func (s *Session) GBGreen(on bool) {
	if s.gbc != nil {
		s.gbc.green.Store(on)
	}
}

// GBCKey presses or lets go of a controller button by name ("a", "b",
// "select", "start", "up", "down", "left", "right")
// from the keyboard.
func (s *Session) GBCKey(name string, down bool) {
	if s.gbc == nil {
		return
	}
	s.gbc.mu.Lock()
	s.gbc.keys[name] = down
	s.gbc.mu.Unlock()
}

// GBCPad sets the first controller from the PC's controller (gb.Btn*
// bits); on false, the keyboard alone plays.
func (s *Session) GBCPad(on bool, buttons byte) {
	if s.gbc == nil {
		return
	}
	s.gbc.mu.Lock()
	s.gbc.padOn, s.gbc.pad = on, buttons
	s.gbc.mu.Unlock()
}

// CaptureState takes the machine's state now (as bytes, written out later).
func (c *gbcCore) CaptureState(meta []byte) io.WriterTo {
	var buf bytes.Buffer
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(meta)))
	buf.Write(n[:])
	buf.Write(meta)
	c.m.WriteState(&buf)
	return &buf
}

// ReadState reads what CaptureState wrote.
func (c *gbcCore) ReadState(r io.Reader) ([]byte, func() error, error) {
	var n [4]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return nil, nil, err
	}
	ln := binary.LittleEndian.Uint32(n[:])
	if ln > 1<<20 {
		return nil, nil, errors.New("not a Game Boy Color save state")
	}
	meta := make([]byte, ln)
	if _, err := io.ReadFull(r, meta); err != nil {
		return nil, nil, err
	}
	rest, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	return meta, func() error {
		err := c.m.ReadState(bytes.NewReader(rest))
		if err == nil {
			c.mu.Lock()
			c.reseat()
			c.mu.Unlock()
		}
		return err
	}, nil
}

// readGBCStateInfo reads a Game Boy Color save state's description.
func readGBCStateInfo(f *os.File) (*StateInfo, bool) {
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
	magic := make([]byte, len("HOPPER-GBC-1"))
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != "HOPPER-GBC-1" {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(meta, info)
	return info, true
}
