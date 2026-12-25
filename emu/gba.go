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

	"leapemu/systems/gba"
	"leapemu/systems/lf2000"
)

// gbaCore is a running Game Boy Advance on emu.FrameCore.
type gbaCore struct {
	m    *gba.Machine
	save string // where the cartridge's saves are kept

	mu    sync.Mutex
	keys  map[string]bool // keyboard
	pad   uint16          // the PC controller's buttons
	padOn bool
	tilt  [2]float64 // how the console is held: right, toward the player
	sun   int        // the light on it, 0 to GBASuns-1

	gbaSeat // who else may work the controller (only in some builds)
}

// GBASuns is how many strengths of sunlight there are to choose from.
const GBASuns = 4

// gbaButtons are the console's buttons by name.
var gbaButtons = map[string]uint16{
	"a": gba.BtnA, "b": gba.BtnB, "l": gba.BtnL, "r": gba.BtnR,
	"select": gba.BtnSelect, "start": gba.BtnStart,
	"up": gba.BtnUp, "down": gba.BtnDown, "left": gba.BtnLeft, "right": gba.BtnRight,
}

// GBACartOK checks that a file looks like a Game Boy Advance cartridge
// image (.gba, or a .zip holding one).
func GBACartOK(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".gba", ".zip":
	default:
		return false
	}
	b, err := readGBAFile(path, gba.HeaderSize)
	return err == nil && gba.HeaderOK(b)
}

// readGBAFile reads a cartridge image, or its first most bytes, looking
// inside a .zip if that is what path is.
func readGBAFile(path string, most int64) ([]byte, error) {
	if strings.ToLower(filepath.Ext(path)) != ".zip" {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, most))
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	for _, f := range z.File {
		if strings.ToLower(filepath.Ext(f.Name)) != ".gba" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(io.LimitReader(r, most))
	}
	return nil, errors.New("no .gba file in the zip")
}

// StartGBA turns on a Game Boy Advance with the cartridge at cart; its saves
// are kept in storeDir.
func StartGBA(storeDir, cart string) (*Session, error) {
	if cart == "" {
		return nil, errors.New("choose a cartridge: the Game Boy Advance does nothing without one")
	}
	rom, err := readGBAFile(cart, gba.MostROM+1)
	if err != nil {
		return nil, err
	}
	c, err := gba.ParseROM(rom)
	if err != nil {
		return nil, err
	}
	m := gba.NewWithCart(c)
	core := &gbaCore{m: m, keys: map[string]bool{}, sun: 2}
	if storeDir != "" && (c.Kind != gba.SaveNone || c.Extras&gba.HasClock != 0) {
		os.MkdirAll(storeDir, 0o755)
		core.save = filepath.Join(storeDir, strings.TrimSuffix(filepath.Base(cart), filepath.Ext(cart))+".sav")
		if b, err := os.ReadFile(core.save); err == nil {
			m.Restore(b)
		}
	}
	core.openSeat(storeDir)
	s := StartFrameCore(core, filepath.Base(cart))
	s.gba = core
	return s, nil
}

func (c *gbaCore) RunFrame() {
	c.mu.Lock()
	var b uint16
	if c.padOn {
		b = c.pad
	}
	for k, on := range c.keys {
		if on {
			b |= gbaButtons[k]
		}
	}
	b = c.seated(b)
	c.m.TiltX, c.m.TiltY = c.tilt[0], c.tilt[1]
	c.m.Light = float64(c.sun) / (GBASuns - 1)
	c.mu.Unlock()
	c.m.Buttons = b
	c.m.RunFrame()
}

func (c *gbaCore) TakeAudio() []byte { return c.m.TakeAudio() }

func (c *gbaCore) Screen(dst []byte) ([]byte, int, int) { return c.m.Screen(dst) }

// Button: the play bar's arrows are the d-pad and Home is Start.
func (c *gbaCore) Button(b lf2000.Button, down bool) {
	if n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right", lf2000.BtnHome: "start"}[b]; n != "" {
		c.mu.Lock()
		c.keys[n] = down
		c.mu.Unlock()
	}
}

func (c *gbaCore) Touch(x, y int, down bool) {}

func (c *gbaCore) Keep() {
	c.keepSeat()
	if c.save == "" || !c.m.SaveUsed {
		return
	}
	c.m.SaveUsed = false
	b := c.m.Kept()
	writeStateFile(c.save, func(f *os.File) error { _, err := f.Write(b); return err })
}

// FrameRate: a handheld's screen isn't a television's.
func (c *gbaCore) FrameRate() float64 { return gba.FrameRate }

// IsGBA reports whether this session is a Game Boy Advance.
func (s *Session) IsGBA() bool { return s.gba != nil }

// GBATilts reports whether the cartridge feels how the console is held.
func (s *Session) GBATilts() bool {
	return s.gba != nil && s.gba.m.Cart.Extras&(gba.HasGyro|gba.HasTilt) != 0
}

// GBASun gives the sunlight on the cartridge's sensor, 0 (none) to
// GBASuns-1, and whether it has one.
func (s *Session) GBASun() (int, bool) {
	if s.gba == nil || s.gba.m.Cart.Extras&gba.HasLight == 0 {
		return 0, false
	}
	s.gba.mu.Lock()
	defer s.gba.mu.Unlock()
	return s.gba.sun, true
}

// SetGBASun sets it.
func (s *Session) SetGBASun(n int) {
	if s.gba == nil {
		return
	}
	s.gba.mu.Lock()
	s.gba.sun = max(0, min(n, GBASuns-1))
	s.gba.mu.Unlock()
}

// GBAKey presses or lets go of a controller button by name ("a", "b", "l", "r",
// "select", "start", "up", "down", "left", "right")
// from the keyboard.
func (s *Session) GBAKey(name string, down bool) {
	if s.gba == nil {
		return
	}
	s.gba.mu.Lock()
	s.gba.keys[name] = down
	s.gba.mu.Unlock()
}

// GBAPad sets the first controller from the PC's controller (gba.Btn*
// bits); on false, the keyboard alone plays.
func (s *Session) GBAPad(on bool, buttons uint16) {
	if s.gba == nil {
		return
	}
	s.gba.mu.Lock()
	s.gba.padOn, s.gba.pad = on, buttons
	s.gba.mu.Unlock()
}

// CaptureState takes the machine's state now (as bytes, written out later).
func (c *gbaCore) CaptureState(meta []byte) io.WriterTo {
	var buf bytes.Buffer
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(meta)))
	buf.Write(n[:])
	buf.Write(meta)
	c.m.WriteState(&buf)
	return &buf
}

// ReadState reads what CaptureState wrote.
func (c *gbaCore) ReadState(r io.Reader) ([]byte, func() error, error) {
	var n [4]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return nil, nil, err
	}
	ln := binary.LittleEndian.Uint32(n[:])
	if ln > 1<<20 {
		return nil, nil, errors.New("not a Game Boy Advance save state")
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

// readGBAStateInfo reads a Game Boy Advance save state's description.
func readGBAStateInfo(f *os.File) (*StateInfo, bool) {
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
	magic := make([]byte, len("HOPPER-GBA-1"))
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != "HOPPER-GBA-1" {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(meta, info)
	return info, true
}
