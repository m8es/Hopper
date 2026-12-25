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
	"strconv"
	"strings"
	"sync"

	"leapemu/systems/lf2000"
	"leapemu/systems/nes"
)

// nesCore is a running NES on emu.FrameCore.
type nesCore struct {
	m    *nes.Machine
	save string // where a battery-backed cartridge's RAM is kept

	mu    sync.Mutex
	keys  map[string]bool // keyboard
	pad   byte            // the PC controller's buttons
	padOn bool
	pad2  byte // a second PC controller: player 2

	nesSeat // who else may work the controller (only in some builds)
}

// nesButtons are the controller's buttons by name.
var nesButtons = map[string]byte{
	"a": nes.BtnA, "b": nes.BtnB, "select": nes.BtnSelect, "start": nes.BtnStart,
	"up": nes.BtnUp, "down": nes.BtnDown, "left": nes.BtnLeft, "right": nes.BtnRight,
}

// NESCartOK checks that a file looks like an NES cartridge image (an
// iNES .nes file, or a .zip holding one).
func NESCartOK(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".nes", ".zip":
	default:
		return false
	}
	b, err := readNESFile(path, 16)
	return err == nil && len(b) >= 16 && string(b[:4]) == "NES\x1a"
}

// readNESFile reads the first n bytes of an iNES image (n <= 0: all of
// it), looking inside a .zip if that is what path is.
func readNESFile(path string, n int) ([]byte, error) {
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
		if strings.EqualFold(filepath.Ext(f.Name), ".nes") {
			e = f
			break
		}
	}
	if e == nil {
		return nil, errors.New("no .nes file in the zip")
	}
	if e.UncompressedSize64 > 16<<20 {
		return nil, errors.New("the .nes file in the zip is too big for a cartridge")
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

// StartNES turns on an NES with the cartridge at cart; a battery-backed
// cartridge's RAM is kept in storeDir.
func StartNES(storeDir, cart string) (*Session, error) {
	if cart == "" {
		return nil, errors.New("choose a cartridge: the NES does nothing without one")
	}
	rom, err := readNESFile(cart, 0)
	if err != nil {
		return nil, err
	}
	c, err := nes.ParseINES(rom)
	if err != nil {
		return nil, err
	}
	if _, ok := nes.Supported[c.Mapper]; !ok {
		return nil, errors.New("this cartridge uses mapper " + strconv.Itoa(c.Mapper) + ", which Hopper does not have yet")
	}
	m := nes.NewWithCart(c)
	core := &nesCore{m: m, keys: map[string]bool{}}
	if storeDir != "" && c.Battery {
		os.MkdirAll(storeDir, 0o755)
		core.save = filepath.Join(storeDir, strings.TrimSuffix(filepath.Base(cart), filepath.Ext(cart))+".sav")
		if b, err := os.ReadFile(core.save); err == nil {
			copy(m.Board.WRAM[:], b)
		}
	}
	core.openSeat(storeDir)
	s := StartFrameCore(core, filepath.Base(cart))
	s.nes = core
	return s, nil
}

func (c *nesCore) RunFrame() {
	c.mu.Lock()
	var b byte
	if c.padOn {
		b = c.pad
	}
	for k, on := range c.keys {
		if on {
			b |= nesButtons[k]
		}
	}
	b2 := c.pad2
	b = c.seated(b)
	c.mu.Unlock()
	// a real pad cannot press opposite directions at once; some games
	// misbehave if both arrive
	c.m.Pads[0] = nesNoOpposites(b)
	c.m.Pads[1] = nesNoOpposites(b2)
	c.m.RunFrame()
}

func (c *nesCore) TakeAudio() []byte { return c.m.TakeAudio() }

func (c *nesCore) Screen(dst []byte) ([]byte, int, int) { return c.m.Screen(dst) }

// Button: the play bar's arrows are the d-pad and Home is Start.
func (c *nesCore) Button(b lf2000.Button, down bool) {
	if n := map[lf2000.Button]string{lf2000.BtnUp: "up", lf2000.BtnDown: "down", lf2000.BtnLeft: "left", lf2000.BtnRight: "right", lf2000.BtnHome: "start"}[b]; n != "" {
		c.mu.Lock()
		c.keys[n] = down
		c.mu.Unlock()
	}
}

func (c *nesCore) Touch(x, y int, down bool) {}

func (c *nesCore) Keep() {
	c.keepSeat()
	if c.save == "" || !c.m.WRAMDirty {
		return
	}
	c.m.WRAMDirty = false
	b := append([]byte(nil), c.m.Board.WRAM[:]...)
	writeStateFile(c.save, func(f *os.File) error { _, err := f.Write(b); return err })
}

// IsNES reports whether this session is an NES.
func (s *Session) IsNES() bool { return s.nes != nil }

// NESKey presses or lets go of a controller button by name ("a", "b",
// "select", "start", "up", "down", "left", "right") from the keyboard.
func (s *Session) NESKey(name string, down bool) {
	if s.nes == nil {
		return
	}
	s.nes.mu.Lock()
	s.nes.keys[name] = down
	s.nes.mu.Unlock()
}

// nesNoOpposites lets go of both of a pair of opposite directions.
func nesNoOpposites(b byte) byte {
	if b&(nes.BtnLeft|nes.BtnRight) == nes.BtnLeft|nes.BtnRight {
		b &^= nes.BtnLeft | nes.BtnRight
	}
	if b&(nes.BtnUp|nes.BtnDown) == nes.BtnUp|nes.BtnDown {
		b &^= nes.BtnUp | nes.BtnDown
	}
	return b
}

// NESPad2 sets the second controller from another of the PC's controllers.
func (s *Session) NESPad2(buttons byte) {
	if s.nes == nil {
		return
	}
	s.nes.mu.Lock()
	s.nes.pad2 = buttons
	s.nes.mu.Unlock()
}

// NESPad sets the first controller from the PC's controller (nes.Btn*
// bits); on false, the keyboard alone plays.
func (s *Session) NESPad(on bool, buttons byte) {
	if s.nes == nil {
		return
	}
	s.nes.mu.Lock()
	s.nes.padOn, s.nes.pad = on, buttons
	s.nes.mu.Unlock()
}

// CaptureState takes the machine's state now (as bytes, written out later).
func (c *nesCore) CaptureState(meta []byte) io.WriterTo {
	var buf bytes.Buffer
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(meta)))
	buf.Write(n[:])
	buf.Write(meta)
	c.m.WriteState(&buf)
	return &buf
}

// ReadState reads what CaptureState wrote.
func (c *nesCore) ReadState(r io.Reader) ([]byte, func() error, error) {
	var n [4]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return nil, nil, err
	}
	ln := binary.LittleEndian.Uint32(n[:])
	if ln > 1<<20 {
		return nil, nil, errors.New("not an NES save state")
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

// readNESStateInfo reads an NES save state's description.
func readNESStateInfo(f *os.File) (*StateInfo, bool) {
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
	magic := make([]byte, len("HOPPER-NES-2"))
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != "HOPPER-NES-2" {
		return nil, false
	}
	info := &StateInfo{}
	json.Unmarshal(meta, info)
	return info, true
}
